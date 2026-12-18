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

import (
	"context"
	"fmt"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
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

// TestU04EHelperProcess is the disposable-consumer entry point for finding E:
// it signals ready, blocks on the shared stdin pipe until the writer closes,
// then calls ConsumePublicationIdentity(dir,"k","next-task:T2") once and exits
// 1 on error else 0. Skipped in normal runs.
func TestU04EHelperProcess(t *testing.T) {
	dir := os.Getenv("U04_E_DIR")
	if dir == "" {
		t.Skip("U04 E helper process; not invoked directly")
	}
	idx := os.Getenv("U04_E_IDX")
	if err := os.WriteFile(filepath.Join(dir, "ready-"+idx), []byte("ready\n"), 0o644); err != nil {
		fmt.Fprintf(os.Stderr, "ready signal: %v\n", err)
		os.Exit(1)
	}
	if _, err := io.Copy(io.Discard, os.Stdin); err != nil {
		fmt.Fprintf(os.Stderr, "stdin barrier: %v\n", err)
		os.Exit(1)
	}
	rec, err := v3.ConsumePublicationIdentity(dir, "k", "next-task:T2")
	if err != nil {
		fmt.Fprintf(os.Stderr, "consume: %v\n", err)
		os.Exit(1)
	}
	fmt.Fprintf(os.Stdout, "consumed %s at %s\n", rec.TransitionKey, rec.ConsumedAt.Format(time.RFC3339Nano))
	os.Exit(0)
}

// u04RunBarrierRound starts eight independent helpers against the record in
// dir, releases them together through the shared stdin pipe and returns their
// exit codes plus first-line error excerpts.
func u04RunBarrierRound(t *testing.T, dir string) ([]int, []string) {
	t.Helper()
	bin := os.Args[0]
	r, w, err := os.Pipe()
	if err != nil {
		t.Fatalf("pipe: %v", err)
	}
	defer r.Close()

	var cmds []*exec.Cmd
	for i := 0; i < u04HelperCnt; i++ {
		idx := fmt.Sprintf("%d", i)
		outFile, err := os.Create(filepath.Join(dir, "out-"+idx))
		if err != nil {
			t.Fatalf("create out-%s: %v", idx, err)
		}
		errFile, err := os.Create(filepath.Join(dir, "err-"+idx))
		if err != nil {
			t.Fatalf("create err-%s: %v", idx, err)
		}
		cmd := exec.Command(bin, "-test.run=^TestU04EHelperProcess$")
		cmd.Env = append(os.Environ(), "U04_E_DIR="+dir, "U04_E_IDX="+idx)
		cmd.Stdin = r
		cmd.Stdout = outFile
		cmd.Stderr = errFile
		cmds = append(cmds, cmd)
	}
	for i, cmd := range cmds {
		if err := cmd.Start(); err != nil {
			t.Fatalf("start helper %d: %v", i, err)
		}
	}

	// Wait for all ready signals, then close the writer: every helper unblocks
	// and races ConsumePublicationIdentity against the same record.
	deadline := time.Now().Add(u04ProcTimeout)
	for i := 0; i < u04HelperCnt; i++ {
		readyPath := filepath.Join(dir, fmt.Sprintf("ready-%d", i))
		for {
			if _, err := os.Stat(readyPath); err == nil {
				break
			}
			if time.Now().After(deadline) {
				t.Fatalf("helper %d did not signal ready", i)
			}
			time.Sleep(10 * time.Millisecond)
		}
	}
	w.Close()

	exits := make([]int, u04HelperCnt)
	for i, cmd := range cmds {
		err := cmd.Wait()
		switch {
		case err == nil:
			exits[i] = 0
		default:
			var exitErr *exec.ExitError
			if ok := asExitError(err, &exitErr); ok {
				exits[i] = exitErr.ExitCode()
			} else {
				t.Fatalf("helper %d: %v", i, err)
			}
		}
	}

	var errExcerpts []string
	for i := 0; i < u04HelperCnt; i++ {
		content, _ := os.ReadFile(filepath.Join(dir, fmt.Sprintf("err-%d", i)))
		line := strings.TrimSpace(strings.SplitN(string(content), "\n", 2)[0])
		if line != "" {
			errExcerpts = append(errExcerpts, fmt.Sprintf("[%d] %s", i, line))
		}
	}
	return exits, errExcerpts
}

// TestU04EDuplicateConsumptionBarrierRedBaseline captures finding E: eight
// independent Go helpers importing the candidate module, each blocked on the
// same stdin pipe, released together against one PUBLISHED record. Expected
// exactly one success; the red baseline archives duplicate consumption
// acknowledgements (review observed [0,1,1,1,1,1,0,1] with six temporary
// commit errors and two successes). The exact interleaving is timing
// dependent, so bounded barrier rounds archive every exit vector and require
// at least one round with duplicate wins; every round also proves the
// concurrent check-then-overwrite defect because losers fail on the shared
// temporary filename instead of an already-consumed rejection.
func TestU04EDuplicateConsumptionBarrierRedBaseline(t *testing.T) {
	const maxRounds = 30
	var archive []string
	duplicateWins := 0
	for round := 1; round <= maxRounds; round++ {
		dir := t.TempDir()
		if err := v3.PersistPublicationIdentity(dir, u04PublishedRecord()); err != nil {
			t.Fatalf("persist publication identity: %v", err)
		}
		exits, errExcerpts := u04RunBarrierRound(t, dir)
		successes := 0
		for _, code := range exits {
			if code == 0 {
				successes++
			}
		}
		archive = append(archive, fmt.Sprintf("round %d: exits=%v successes=%d errors:\n%s", round, exits, successes, strings.Join(errExcerpts, "\n")))
		t.Logf("U04E round %d: exits=%v successes=%d", round, exits, successes)
		if successes >= 2 {
			duplicateWins++
			break
		}
	}
	t.Logf("U04E RED BASELINE archive (%d rounds):\n%s", len(archive), strings.Join(archive, "\n"))
	if duplicateWins == 0 {
		t.Fatalf("RED BASELINE E: no barrier round produced duplicate consumption acknowledgements in %d rounds; archive:\n%s", maxRounds, strings.Join(archive, "\n"))
	}
}

// TestU04ESerialReplayRejectionControl is the required serial control: one
// consumer against a fresh PUBLISHED record succeeds exactly once (standalone
// driver exit 0 equivalent); the second serial consumption is rejected
// explicitly without mutation.
func TestU04ESerialReplayRejectionControl(t *testing.T) {
	dir := t.TempDir()
	if err := v3.PersistPublicationIdentity(dir, u04PublishedRecord()); err != nil {
		t.Fatalf("persist publication identity: %v", err)
	}
	first, err := v3.ConsumePublicationIdentity(dir, "k", "next-task:T2")
	if err != nil || first == nil || first.ConsumedAction != "next-task:T2" {
		t.Fatalf("first serial consumption must succeed: rec=%+v err=%v", first, err)
	}
	second, err := v3.ConsumePublicationIdentity(dir, "k", "next-task:T2")
	if err == nil {
		t.Fatalf("serial replay must be rejected without mutation, got %+v", second)
	}
	if !strings.Contains(err.Error(), "already consumed") {
		t.Fatalf("serial replay rejection must name duplicate dispatch: %v", err)
	}
	after, loadErr := v3.LoadPublicationIdentity(dir, "k")
	if loadErr != nil || after == nil || after.ConsumedAction != "next-task:T2" {
		t.Fatalf("record must retain the single consumption: %+v err=%v", after, loadErr)
	}
	t.Logf("U04E serial control: first=consumed replay=rejected(%v)", err)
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

// TestU04FPendingConsumptionAcceptedRedBaseline captures finding F's API-only
// check: repeat E with one consumer against a PENDING record with blank
// local/remote. Expected rejection; observed exit 0 equivalent (acceptance).
// Ordinary pending startup did block; this check exercises the production API
// directly.
func TestU04FPendingConsumptionAcceptedRedBaseline(t *testing.T) {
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

	consumed, err := v3.ConsumePublicationIdentity(dir, "k", "next-task:T2")
	if err != nil {
		t.Fatalf("RED BASELINE F-pending: expected acceptance (exit 0 equivalent), got rejection: %v", err)
	}
	if consumed == nil || consumed.ConsumedAction != "next-task:T2" {
		t.Fatalf("RED BASELINE F-pending: consumption not recorded: %+v", consumed)
	}
	raw, readErr := os.ReadFile(filepath.Join(dir, ".cwal", "publications", "k.json"))
	if readErr != nil {
		t.Fatalf("read persisted record: %v", readErr)
	}
	t.Logf("U04F-pending RED BASELINE: PENDING blank-local/remote consumed instead of rejected; persisted:\n%s", raw)
}
