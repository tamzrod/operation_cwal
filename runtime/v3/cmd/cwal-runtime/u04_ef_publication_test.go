package main

// U04 — external E/F counterexample tests (V3-ROAD-001, CP163 findings E/F).
// Test harness only: no production implementation edits.
// Finding E (S3-05/MT08, MT20 replay): read, check and overwrite in
// ConsumePublicationIdentity are separate and writers share one temporary
// filename, so eight independent API consumers released together against one
// PUBLISHED record can produce duplicate consumption acknowledgements
// (observed [0,1,1,1,1,1,0,1] with six temporary commit errors and two
// successes). Finding F (S3-04/05): consumption accepts any structurally valid
// phase and startup reconciliation does not persist the verified remote before
// marking a committed record consumed, so repeated MT21 push and ls-remote
// kills leave records retaining phase COMMITTED, empty remote_sha and
// consumed_action next-task:MT14-SUCCESSOR across restarts despite remote
// equal to HEAD; separately a single consumer against a PENDING record with
// blank local/remote is accepted (exit 0 equivalent) instead of rejected — an
// API-only check; ordinary pending startup did block.
//
// U17 (CP184): the kill-recovery red baselines are inverted into green
// controls — the unified remote proof now records the PUBLISHED boundary with
// the verified remote SHA under ownership before consumption, so restart after
// a push/ls-remote kill reconciles exactly once and remote equality skips any
// further push. The original red-baseline evidence is archived at CP168.
//
// U18 (CP185): the finding-E duplicate-consumption barrier and the finding-F
// pending-acceptance checks are inverted into green controls — the conditional
// owned claim admits only a proven published identity with a matching action,
// serializes the transition under the publication store lock and returns a
// distinct already-consumed result. The original red-baseline evidence is
// archived at CP168.

import (
	"context"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"sync"
	"testing"
	"time"

	v3 "github.com/tamzrod/operation_cwal/runtime/v3"
)

const (
	u04ProcTimeout = 90 * time.Second
	u04HelperCnt   = 8
)

// u04PublishedRecord is the finding-E record: key k, package P, task T,
// checkpoint 1, parent 40 a characters, local and remote 40 b characters,
// phase PUBLISHED.
func u04PublishedRecord() *v3.PublicationIdentityRecord {
	return &v3.PublicationIdentityRecord{
		TransitionKey:    "k",
		PackageID:        "P",
		TaskID:           "T",
		CheckpointNumber: 1,
		ParentSHA:        strings.Repeat("a", 40),
		LocalCommitSHA:   strings.Repeat("b", 40),
		RemoteSHA:        strings.Repeat("b", 40),
		Phase:            v3.PublicationPhasePublished,
		PublishedAt:      time.Now().UTC(),
	}
}

// TestU04EDuplicateConsumptionBarrierGreenControl is the U18 green control on
// finding E: eight simultaneous consumers released together against one
// PUBLISHED record yield exactly one fresh claim success. The red baseline
// (CP168) archived duplicate consumption acknowledgements ([0,1,1,1,1,1,0,1]
// with six temporary commit errors and two successes) because the read/check/
// overwrite steps were separate and writers shared one temporary filename.
// U18 serializes the conditional transition under the publication store lock
// and replaces the record through a unique same-directory sibling: every
// loser is explicitly blocked (ErrLockBusy) or observes the identical
// completed claim, never a second fresh success, and prior bytes stay stable.
// The original red-baseline evidence is archived at CP168; cross-process
// concurrency is excluded by the exclusive invocation lock (U06), so this
// control races eight consumers under one shared owner through the kernel-
// serialized claim transition.
func TestU04EDuplicateConsumptionBarrierGreenControl(t *testing.T) {
	dir := t.TempDir()
	if err := v3.PersistPublicationIdentity(dir, u04PublishedRecord()); err != nil {
		t.Fatalf("persist publication identity: %v", err)
	}

	owner, err := v3.AcquireInvocationOwnership(dir)
	if err != nil {
		t.Fatalf("acquire invocation ownership: %v", err)
	}
	defer owner.Release()

	type claimResult struct {
		rec     *v3.PublicationIdentityRecord
		claim   v3.PublicationClaimOutcome
		err     error
	}
	results := make([]claimResult, u04HelperCnt)
	start := make(chan struct{})
	var wg sync.WaitGroup
	for i := 0; i < u04HelperCnt; i++ {
		wg.Add(1)
		go func(i int) {
			defer wg.Done()
			<-start
			rec, claim, err := v3.ConsumePublicationIdentity(owner, dir, "k", "next-task:T2")
			results[i] = claimResult{rec: rec, claim: claim, err: err}
		}(i)
	}
	close(start)
	wg.Wait()

	fresh := 0
	for i, res := range results {
		switch {
		case res.err == nil && res.claim == v3.PublicationClaimFresh:
			fresh++
		case res.err == nil && res.claim == v3.PublicationClaimAlreadyConsumed:
			// Idempotent observation of the identical completed claim.
		case errors.Is(res.err, v3.ErrLockBusy):
			// Explicit BLOCKED on the serialized conditional transition.
		default:
			t.Fatalf("consumer %d got non-blocking outcome: err=%v claim=%d", i, res.err, res.claim)
		}
	}
	if fresh != 1 {
		t.Fatalf("exactly one fresh claim success expected, got %d: %+v", fresh, results)
	}

	// Prior bytes stable: the durable record holds exactly the single
	// consumption and no temporary siblings remain.
	after, loadErr := v3.LoadPublicationIdentity(dir, "k")
	if loadErr != nil || after == nil || after.ConsumedAction != "next-task:T2" || after.ConsumedAt.IsZero() {
		t.Fatalf("record must retain the single consumption: %+v err=%v", after, loadErr)
	}
	entries, readErr := os.ReadDir(filepath.Join(dir, ".cwal", "publications"))
	if readErr != nil {
		t.Fatalf("read publications directory: %v", readErr)
	}
	for _, entry := range entries {
		if strings.Contains(entry.Name(), ".tmp") {
			t.Fatalf("temporary sibling left behind: %s", entry.Name())
		}
	}
	t.Logf("U04E GREEN CONTROL: eight simultaneous consumers yielded exactly one fresh success; losers blocked or observed the identical completed claim")
}

// TestU04ESerialReplayRejectionControl is the required serial control: one
// consumer against a fresh PUBLISHED record succeeds exactly once as a fresh
// claim success (standalone driver exit 0 equivalent); the second serial claim
// with the same action observes the distinct already-consumed result without a
// new dispatch or write, and a conflicting action is rejected explicitly
// without mutation (U18).
func TestU04ESerialReplayRejectionControl(t *testing.T) {
	dir := t.TempDir()
	if err := v3.PersistPublicationIdentity(dir, u04PublishedRecord()); err != nil {
		t.Fatalf("persist publication identity: %v", err)
	}
	owner, err := v3.AcquireInvocationOwnership(dir)
	if err != nil {
		t.Fatalf("acquire invocation ownership: %v", err)
	}
	defer owner.Release()

	first, outcome, err := v3.ConsumePublicationIdentity(owner, dir, "k", "next-task:T2")
	if err != nil || first == nil || first.ConsumedAction != "next-task:T2" {
		t.Fatalf("first serial consumption must succeed: rec=%+v err=%v", first, err)
	}
	if outcome != v3.PublicationClaimFresh {
		t.Fatalf("first serial consumption must be a fresh claim success, got %d", outcome)
	}

	path := filepath.Join(dir, ".cwal", "publications", "k.json")
	before, err := os.ReadFile(path)
	if err != nil {
		t.Fatalf("read record: %v", err)
	}

	// Second serial claim with the same action: distinct already-consumed
	// observation without a new dispatch or write.
	second, outcome, err := v3.ConsumePublicationIdentity(owner, dir, "k", "next-task:T2")
	if err != nil {
		t.Fatalf("serial replay must observe the identical completed claim: %v", err)
	}
	if outcome != v3.PublicationClaimAlreadyConsumed {
		t.Fatalf("serial replay must not be a fresh success, got %d", outcome)
	}
	if second == nil || second.ConsumedAction != "next-task:T2" {
		t.Fatalf("already-consumed observation must return the durable record: %+v", second)
	}
	after, readErr := os.ReadFile(path)
	if readErr != nil {
		t.Fatalf("read record after replay: %v", readErr)
	}
	if string(after) != string(before) {
		t.Fatal("already-consumed observation must not mutate the record")
	}

	// Conflicting action: rejected explicitly without mutation.
	if _, _, err := v3.ConsumePublicationIdentity(owner, dir, "k", "next-task:OTHER"); err == nil ||
		!strings.Contains(err.Error(), "already consumed") {
		t.Fatalf("conflicting serial claim must be rejected: %v", err)
	}
	final, readErr := os.ReadFile(path)
	if readErr != nil {
		t.Fatalf("read record after conflicting claim: %v", readErr)
	}
	if string(final) != string(before) {
		t.Fatal("conflicting claim must not mutate the record")
	}
	t.Logf("U04E serial control: first=fresh replay=already-consumed conflict=rejected")
}

// asExitError adapts errors.As for the local exit-code extraction.
func asExitError(err error, target **exec.ExitError) bool {
	exitErr, ok := err.(*exec.ExitError)
	if ok {
		*target = exitErr
	}
	return ok
}

// TestU04FPushKillRecoveryRecordsPublishedBoundary is the U17 green control on
// the real push kill: repeat the MT21 push kill, log mt14ReadRecord immediately
// after mt20AssertRestartReady. The red baseline (CP168) retained phase
// COMMITTED, empty remote_sha and consumed_action next-task:MT14-SUCCESSOR
// across restarts despite remote equal to HEAD; U17's unified remote proof now
// records the PUBLISHED boundary with the verified remote SHA under ownership
// before consumption, so the fresh bootstrap reconciles the record exactly once
// and remote equality skips any further push.
func TestU04FPushKillRecoveryRecordsPublishedBoundary(t *testing.T) {
	u04RunKillRecoveryGreenControl(t, "push")
}

// TestU04FLsRemoteKillRecoveryRecordsPublishedBoundary is the U17 green control
// on the real ls-remote kill with the same observation point.
func TestU04FLsRemoteKillRecoveryRecordsPublishedBoundary(t *testing.T) {
	u04RunKillRecoveryGreenControl(t, "ls-remote")
}

// u04RunKillRecoveryGreenControl drives the real CLI under the MT21 kill wrapper
// for the given POINT (push or ls-remote), then inspects the fresh persisted
// record immediately after restart-ready and across another restart: the
// published boundary is durable with the verified remote SHA, the dispatch
// action is consumed exactly once, the durable bytes are stable across reads
// and restarts, and remote equality skips any further push.
func u04RunKillRecoveryGreenControl(t *testing.T, mode string) {
	t.Helper()
	bin := mt11BuildCLI(t)
	forbidden := mt13InstallCountingFakes(t)
	defer mt13AssertNoForbiddenCalls(t, forbidden)

	root, remote := mt14FixtureRepo(t)
	pushes := mt14InstallPushHook(t, root, remote)
	parent := mt14RemoteSHA(t, root)

	dir := t.TempDir()
	git, err := exec.LookPath("git")
	if err != nil {
		t.Fatalf("look up git: %v", err)
	}
	t.Setenv("U04_GIT", git)
	t.Setenv("U04_DIR", dir)
	t.Setenv("U04_MODE", mode)
	t.Setenv("U04_ROOT", root)
	t.Setenv("PATH", dir+string(os.PathListSeparator)+os.Getenv("PATH"))

	writeScript := func(name, body string) {
		t.Helper()
		if err := os.WriteFile(filepath.Join(dir, name), []byte("#!/bin/sh\nset -eu\n"+body), 0o755); err != nil {
			t.Fatalf("write %s: %v", name, err)
		}
	}
	writeScript("opencode", fmt.Sprintf(`
case "$*" in
 "session export %s")
   if [ ! -f "%s/worker-$PPID" ]; then
     touch "%s/worker-$PPID"
     echo '// managed implementation edit' >> "%s/runtime/v3/impl.go"
   fi
   echo export >> "%s/exports"
   echo '{"info":{"id":"%s","outcome":"succeeded","time":{"idle":1000}},"messages":[]}' ;;
 "api GET /api/session/active")
   echo '{"data":{}}' ;;
 *) echo "$*" >> "$MT13_LOG"; exit 96 ;;
esac
`, mt14Session, dir, dir, root, dir, mt14Session))
	writeScript("git", fmt.Sprintf(`"%s" "$@"
if [ "$U04_MODE" = "$1" ] && [ -f "%s/worker-$PPID" ]; then kill -KILL "$PPID"; fi
`, git, dir))

	ctx, cancel := context.WithTimeout(context.Background(), u04ProcTimeout)
	defer cancel()
	cmd := exec.CommandContext(ctx, bin, mt14ArmedArgs(mt14Attempt1)...)
	cmd.Dir = root
	cmd.WaitDelay = 5 * time.Second
	out, runErr := cmd.CombinedOutput()
	if ctx.Err() != nil {
		t.Fatalf("CLI timed out: %v", ctx.Err())
	}
	exit := 0
	if runErr != nil {
		var exitErr *exec.ExitError
		if ok := asExitError(runErr, &exitErr); ok {
			exit = exitErr.ExitCode()
		} else {
			t.Fatalf("run CLI: %v", runErr)
		}
	}

	// The killed publisher returns -1; the fresh bootstrap must reach READY.
	if exit != -1 {
		t.Fatalf("U17 F-%s: killed process must return -1, got %d\noutput:\n%s", mode, exit, out)
	}
	rec, loadErr := v3.LoadPublicationIdentity(root, mt14TransitionKey)
	if loadErr != nil || rec == nil {
		t.Fatalf("U17 F-%s: durable record missing after kill: %v", mode, loadErr)
	}
	if rec.Phase != v3.PublicationPhaseCommitted || rec.ConsumedAction != "" {
		t.Fatalf("U17 F-%s: pre-restart record = phase %q consumed %q, want COMMITTED/unconsumed", mode, rec.Phase, rec.ConsumedAction)
	}

	// Restore normal Git for independent inspection and recovery.
	t.Setenv("U04_MODE", "inspect")
	if err := os.Remove(filepath.Join(dir, "git")); err != nil {
		t.Fatalf("remove git wrapper: %v", err)
	}

	mt20AssertRestartReady(t, bin, root)

	// The U17 observation point: log mt14ReadRecord immediately after
	// restart-ready. The unified remote proof must have recorded the PUBLISHED
	// boundary with the verified remote SHA before consumption.
	raw := mt14ReadRecord(t, root)
	t.Logf("U17 F-%s record immediately after restart-ready:\n%s", mode, raw)
	after, loadErr := v3.LoadPublicationIdentity(root, mt14TransitionKey)
	if loadErr != nil || after == nil {
		t.Fatalf("reload publication identity: %v", loadErr)
	}
	head := strings.TrimSpace(mt11RunGit(t, root, "rev-parse", "HEAD"))
	if after.Phase != v3.PublicationPhasePublished || after.RemoteSHA != head {
		t.Fatalf("U17 F-%s: phase = %q remote_sha = %q, want PUBLISHED/%s across restart", mode, after.Phase, after.RemoteSHA, head)
	}
	if after.ConsumedAction != mt14SuccessorAction || after.ConsumedAt.IsZero() {
		t.Fatalf("U17 F-%s: consumed = %q at %v, want %q exactly once", mode, after.ConsumedAction, after.ConsumedAt, mt14SuccessorAction)
	}

	// Remote equals HEAD and the durable bytes are stable across two reads.
	if mt14RemoteSHA(t, root) != head {
		t.Fatalf("U17 F-%s: remote %s != HEAD %s", mode, mt14RemoteSHA(t, root), head)
	}
	if head == parent {
		t.Fatalf("U17 F-%s: HEAD did not advance past %s", mode, parent)
	}
	if again := mt14ReadRecord(t, root); again != raw {
		t.Fatalf("U17 F-%s: durable bytes differ between two reads:\n%s", mode, again)
	}

	// Across another restart the record is unchanged and remote equality skips
	// any further push: exactly one accepted push in total.
	mt20AssertRestartReady(t, bin, root)
	if again := mt14ReadRecord(t, root); again != raw {
		t.Fatalf("U17 F-%s: record changed across another restart:\n%s", mode, again)
	}

	if mt14PushCount(t, pushes) != 1 {
		t.Fatalf("U17 F-%s: remote equality must skip the push, expected exactly one accepted push, got %d", mode, mt14PushCount(t, pushes))
	}
	t.Logf("U17 F-%s GREEN CONTROL: exit=-1 bootstrap=0 phase=PUBLISHED remote_sha=%s consumed=%s head=remote=%s pushes=1",
		mode, head, after.ConsumedAction, head)
}

// TestU04FPendingConsumptionRejectedGreenControl is the U18 green control on
// finding F's API-only check: one consumer against a PENDING record with blank
// local/remote must be rejected. The red baseline (CP168) observed acceptance
// (exit 0 equivalent); U18 admits only a proven published identity, so pending
// consumption fails closed without mutation. Ordinary pending startup did
// block; this check exercises the production API directly.
func TestU04FPendingConsumptionRejectedGreenControl(t *testing.T) {
	dir := t.TempDir()
	pending := &v3.PublicationIdentityRecord{
		TransitionKey:    "k",
		PackageID:        "P",
		TaskID:           "T",
		CheckpointNumber: 1,
		ParentSHA:        strings.Repeat("a", 40),
		Phase:            v3.PublicationPhasePending,
		PublishedAt:      time.Now().UTC(),
	}
	if err := v3.PersistPublicationIdentity(dir, pending); err != nil {
		t.Fatalf("persist pending publication identity: %v", err)
	}

	owner, err := v3.AcquireInvocationOwnership(dir)
	if err != nil {
		t.Fatalf("acquire invocation ownership: %v", err)
	}
	defer owner.Release()

	rec, _, err := v3.ConsumePublicationIdentity(owner, dir, "k", "next-task:T2")
	if err == nil || !strings.Contains(err.Error(), "pending") {
		t.Fatalf("PENDING consumption must be rejected without mutation, got rec=%+v err=%v", rec, err)
	}

	// Prior bytes stable: the pending record is preserved unchanged.
	after, loadErr := v3.LoadPublicationIdentity(dir, "k")
	if loadErr != nil || after == nil || strings.TrimSpace(after.ConsumedAction) != "" {
		t.Fatalf("rejected pending consumption must not mutate the record: %+v err=%v", after, loadErr)
	}
	t.Logf("U04F-pending GREEN CONTROL: PENDING blank-local/remote rejected; persisted:\n%s", func() string {
		raw, _ := os.ReadFile(filepath.Join(dir, ".cwal", "publications", "k.json"))
		return string(raw)
	}())
}
