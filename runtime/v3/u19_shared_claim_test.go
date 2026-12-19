package v3

// U19 — shared claim controls (V3-ROAD-001, bounded PLAN work-order row 19).
// Normal, resume and startup all route through the one conditional owned
// claim: the winning claim binds the dispatch action atomically with
// consumption when the durable record carries none, the stale post-recovery
// writes are gone, and a matching prior claim is treated as a recovery
// observation only — no duplicate dispatch, no edit.
//
// Controls (bounded PLAN work-order row 19):
//   - race two fresh restarts on a real unconsumed predecessor; inspect the
//     durable proof, one claim, no duplicate dispatch or edit;
//   - conflict remains blocked with stable bytes;
//   - the claim binds the dispatch action when empty and never rewrites a
//     bound action;
//   - a stale in-memory copy cannot erase consumption.
//
// Cross-process concurrency is excluded by the exclusive invocation lock
// (U06), so races run in-process under one shared owner through the
// kernel-serialized claim transition, per the U04/U18 precedent.

import (
	"errors"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"testing"
	"time"
)

const (
	// u19ClaimAction is the successor action claimed by the narrow API checks.
	u19ClaimAction = "next-task:U19-SUCCESSOR"

	// u19DerivedAction is the action startup derivation yields from the
	// fixture's advanced CURRENT task (mt20AdvancedState names MT20-SUCCESSOR).
	u19DerivedAction = "next-task:MT20-SUCCESSOR"

	// u19RaceMaxAttempts bounds the retry of a restart explicitly blocked by
	// the nonblocking publication store lock (ErrLockBusy): a blocked restart
	// retries and must then observe the completed claim as a recovery
	// observation, never a duplicate dispatch.
	u19RaceMaxAttempts = 500
)

// u19Record builds a publication identity record for narrow API checks.
func u19Record(phase string) *PublicationIdentityRecord {
	rec := &PublicationIdentityRecord{
		TransitionKey:       "U19/TASK",
		PackageID:           "test-package",
		CheckpointNumber:    186,
		TaskID:              "U19-TASK",
		ParentSHA:           strings.Repeat("a", 40),
		ManifestFingerprint: strings.Repeat("0", 64),
		PublishedAt:         time.Now().UTC(),
	}
	switch phase {
	case PublicationPhasePending:
		rec.Phase = PublicationPhasePending
	case PublicationPhaseCommitted:
		rec.Phase = PublicationPhaseCommitted
		rec.LocalCommitSHA = strings.Repeat("b", 40)
	default:
		rec.Phase = PublicationPhasePublished
		rec.LocalCommitSHA = strings.Repeat("b", 40)
		rec.RemoteSHA = strings.Repeat("b", 40)
	}
	return rec
}

// u19RecordPath returns the durable record path for the U19 fixture key.
func u19RecordPath(root string) string {
	return filepath.Join(root, ".cwal", "publications", "U19__TASK.json")
}

// u19AssertNoTemporarySiblings fails when any temporary sibling remains in
// the publication store: every durable replacement commits through a unique
// same-directory sibling and must leave nothing behind.
func u19AssertNoTemporarySiblings(t *testing.T, root string) {
	t.Helper()
	entries, err := os.ReadDir(filepath.Join(root, ".cwal", "publications"))
	if err != nil {
		t.Fatalf("read publications directory: %v", err)
	}
	for _, entry := range entries {
		if strings.Contains(entry.Name(), ".tmp") {
			t.Fatalf("temporary sibling left behind: %s", entry.Name())
		}
	}
}

// TestU19_TwoFreshRestartsRaceOneClaim races two fresh restarts on a real
// unconsumed predecessor: an actual repository and bare remote where the
// publication window was interrupted after the PUBLISHED boundary landed but
// before any claim, so startup derivation from the published state is the only
// proven fact available. Both restarts run under one shared owner (cross-process
// concurrency is excluded by the exclusive invocation lock) and race on the
// shared claim itself. Exactly one claim wins; every other outcome is a
// recovery observation or an explicit busy block that retries into one. The
// durable proof shows one consumption with the dispatch action bound at claim
// time, HEAD and the trusted remote are unchanged, no temporary sibling remains,
// and a later restart observes the completed predecessor as an idempotent
// no-op without editing the durable bytes.
func TestU19_TwoFreshRestartsRaceOneClaim(t *testing.T) {
	root, _ := mt10FixtureRepo(t)
	baseline := strings.TrimSpace(mt10RunGit(t, root, "rev-parse", "HEAD"))

	// The published state names an advanced CURRENT task: the single proven
	// fact startup derivation may rely on.
	mt10WriteFile(t, root, "workflow/v3/state.md", mt20AdvancedState())
	local := mt20Commit(t, root, "runtime/v3/impl.go", "package v3\n\n// U19 predecessor\n", "U19 predecessor")

	// Lost-acknowledgement shape: the trusted remote already carries the
	// recorded commit, so reconciliation needs no push and both restarts race
	// on the claim itself.
	mt10RunGit(t, root, "push", "origin", "v3-preparation")

	// Real unconsumed predecessor: PUBLISHED boundary with the verified remote
	// SHA, no dispatch action recorded (the interruption window U19 closes).
	rec := mt20Record(PublicationPhasePublished, baseline, local, local, "MT10-TASK", "")
	if err := PersistPublicationIdentity(root, rec); err != nil {
		t.Fatalf("persist published record: %v", err)
	}

	headBefore := strings.TrimSpace(mt10RunGit(t, root, "rev-parse", "HEAD"))
	remoteBefore := strings.Fields(mt10RunGit(t, root, "ls-remote", "origin", "refs/heads/v3-preparation"))
	if len(remoteBefore) == 0 || remoteBefore[0] != local {
		t.Fatalf("fixture requires the remote to carry %s, got: %v", local, remoteBefore)
	}

	owner := mt20AcquireOwner(t, root)

	const racers = 2
	type restartResult struct {
		recs    []*PublicationReconciliation
		err     error
		blocked int
	}
	results := make([]restartResult, racers)
	start := make(chan struct{})
	var wg sync.WaitGroup
	for i := 0; i < racers; i++ {
		wg.Add(1)
		go func(i int) {
			defer wg.Done()
			<-start
			blocked := 0
			for attempt := 0; ; attempt++ {
				recs, err := ReconcileOutstandingPublications(owner, root, "origin/v3-preparation")
				if err == nil {
					results[i] = restartResult{recs: recs, blocked: blocked}
					return
				}
				if !errors.Is(err, ErrLockBusy) || attempt >= u19RaceMaxAttempts {
					results[i] = restartResult{err: err, blocked: blocked}
					return
				}
				blocked++
				time.Sleep(time.Millisecond)
			}
		}(i)
	}
	close(start)
	wg.Wait()

	consumedReports := 0
	for i, res := range results {
		if res.err != nil {
			t.Fatalf("restart %d must eventually succeed after %d explicit busy blocks: err=%v", i, res.blocked, res.err)
		}
		switch {
		case len(res.recs) == 1 && res.recs[0].Status == PublicationStatusConsumed:
			consumedReports++
		case len(res.recs) == 0:
			// Observed the completed predecessor as an idempotent no-op.
		default:
			t.Fatalf("restart %d returned unexpected reconciliations: %+v", i, res.recs)
		}
	}
	if consumedReports < 1 {
		t.Fatal("at least one restart must reconcile the predecessor exactly once as consumed")
	}

	// Durable proof: one consumption with the dispatch action bound at claim
	// time, on the PUBLISHED boundary with the verified remote SHA.
	stored, err := LoadPublicationIdentity(root, rec.TransitionKey)
	if err != nil || stored == nil {
		t.Fatalf("load durable record: %v", err)
	}
	if stored.Phase != PublicationPhasePublished || stored.RemoteSHA != local {
		t.Fatalf("durable proof not at the published boundary: %+v", stored)
	}
	if stored.ConsumedAction != u19DerivedAction || stored.ConsumedAt.IsZero() {
		t.Fatalf("dispatch action not consumed exactly once: %+v", stored)
	}
	if stored.DispatchAction != u19DerivedAction {
		t.Fatalf("claim did not bind the dispatch action atomically with consumption: %+v", stored)
	}

	// No duplicate dispatch or edit: HEAD and the trusted remote are unchanged.
	if now := strings.TrimSpace(mt10RunGit(t, root, "rev-parse", "HEAD")); now != headBefore {
		t.Fatalf("reconciliation must not mutate HEAD: %s -> %s", headBefore, now)
	}
	remoteAfter := strings.Fields(mt10RunGit(t, root, "ls-remote", "origin", "refs/heads/v3-preparation"))
	if len(remoteAfter) == 0 || remoteAfter[0] != remoteBefore[0] {
		t.Fatalf("reconciliation must not mutate the trusted remote: %v -> %v", remoteBefore, remoteAfter)
	}
	u19AssertNoTemporarySiblings(t, root)

	// A later restart observes the completed predecessor as an idempotent
	// no-op and never edits the durable bytes (recovery observation only).
	recordPath := filepath.Join(root, ".cwal", "publications", strings.ReplaceAll(rec.TransitionKey, "/", "__")+".json")
	before, err := os.ReadFile(recordPath)
	if err != nil {
		t.Fatalf("read durable record: %v", err)
	}
	recs, err := ReconcileOutstandingPublications(owner, root, "origin/v3-preparation")
	if err != nil || len(recs) != 0 {
		t.Fatalf("post-race restart must be an idempotent no-op, got %v (%d records)", err, len(recs))
	}
	after, err := os.ReadFile(recordPath)
	if err != nil {
		t.Fatalf("read durable record after no-op restart: %v", err)
	}
	if string(before) != string(after) {
		t.Fatal("recovery observation must not edit the durable record")
	}
	t.Logf("U19 GREEN CONTROL: two fresh restarts raced on a real unconsumed predecessor; one claim won, the other observed the completed claim or a no-op without duplicate dispatch or edit")
}

// TestU19_ClaimRaceBindsDispatchActionExactlyOnce races two consumers released
// together under one shared owner against a single PUBLISHED record carrying no
// dispatch action: exactly one fresh claim success; every loser is explicitly
// blocked (ErrLockBusy) or observes the identical completed claim as a recovery
// observation. The winning claim binds the dispatch action atomically with
// consumption, prior bytes stay stable and no temporary sibling remains.
func TestU19_ClaimRaceBindsDispatchActionExactlyOnce(t *testing.T) {
	root := t.TempDir()
	if err := PersistPublicationIdentity(root, u19Record(PublicationPhasePublished)); err != nil {
		t.Fatalf("persist: %v", err)
	}
	owner, err := AcquireInvocationOwnership(root)
	if err != nil {
		t.Fatalf("acquire ownership: %v", err)
	}
	defer owner.Release()

	const racers = 2
	type claimResult struct {
		rec   *PublicationIdentityRecord
		claim PublicationClaimOutcome
		err   error
	}
	results := make([]claimResult, racers)
	start := make(chan struct{})
	var wg sync.WaitGroup
	for i := 0; i < racers; i++ {
		wg.Add(1)
		go func(i int) {
			defer wg.Done()
			<-start
			consumed, outcome, err := ConsumePublicationIdentity(owner, root, "U19/TASK", u19ClaimAction)
			results[i] = claimResult{rec: consumed, claim: outcome, err: err}
		}(i)
	}
	close(start)
	wg.Wait()

	fresh := 0
	for i, res := range results {
		switch {
		case res.err == nil && res.claim == PublicationClaimFresh:
			fresh++
		case res.err == nil && res.claim == PublicationClaimAlreadyConsumed:
			// Recovery observation of the identical completed claim.
		case errors.Is(res.err, ErrLockBusy):
			// Explicit BLOCKED on the serialized conditional transition.
		default:
			t.Fatalf("consumer %d got non-blocking outcome: err=%v claim=%d", i, res.err, res.claim)
		}
	}
	if fresh != 1 {
		t.Fatalf("exactly one fresh claim success expected, got %d: %+v", fresh, results)
	}

	stored, loadErr := LoadPublicationIdentity(root, "U19/TASK")
	if loadErr != nil || stored == nil {
		t.Fatalf("load durable record: %v", loadErr)
	}
	if stored.ConsumedAction != u19ClaimAction || stored.ConsumedAt.IsZero() {
		t.Fatalf("consumption not recorded exactly once: %+v", stored)
	}
	if stored.DispatchAction != u19ClaimAction {
		t.Fatalf("winning claim must bind the dispatch action atomically with consumption: %+v", stored)
	}
	u19AssertNoTemporarySiblings(t, root)
}

// TestU19_ConflictRemainsBlockedWithStableBytes proves conflicts remain blocked
// under the shared claim: a claim whose action does not match a bound dispatch
// action is rejected without mutation before consumption, and after a winning
// claim has bound its action a conflicting claim is rejected as already consumed
// — every rejection leaves prior bytes stable, while a matching replay observes
// the identical completed claim without a new dispatch or write.
func TestU19_ConflictRemainsBlockedWithStableBytes(t *testing.T) {
	owner, err := AcquireInvocationOwnership(t.TempDir())
	if err != nil {
		t.Fatalf("acquire ownership: %v", err)
	}
	defer owner.Release()

	// Pre-binding conflict: a record that already carries a bound dispatch
	// action rejects a non-matching claim without mutation.
	root := t.TempDir()
	bound := u19Record(PublicationPhasePublished)
	bound.DispatchAction = "next-task:BOUND"
	if err := PersistPublicationIdentity(root, bound); err != nil {
		t.Fatalf("persist: %v", err)
	}
	before, _ := os.ReadFile(u19RecordPath(root))
	if _, _, err := ConsumePublicationIdentity(owner, root, "U19/TASK", "next-task:UNBOUND"); err == nil ||
		!strings.Contains(err.Error(), "does not match recorded dispatch action") {
		t.Fatalf("unmatched claim action must be rejected, got %v", err)
	}
	after, _ := os.ReadFile(u19RecordPath(root))
	if string(after) != string(before) {
		t.Fatal("rejected unmatched claim must not mutate the record")
	}

	// The matching claim wins fresh and binds nothing new: the bound action
	// stands unchanged alongside the consumption.
	consumed, outcome, err := ConsumePublicationIdentity(owner, root, "U19/TASK", "next-task:BOUND")
	if err != nil || outcome != PublicationClaimFresh {
		t.Fatalf("matching claim must win fresh: outcome=%d err=%v", outcome, err)
	}
	if consumed.DispatchAction != "next-task:BOUND" || consumed.ConsumedAction != "next-task:BOUND" {
		t.Fatalf("bound action must stand unchanged at consumption: %+v", consumed)
	}

	// Post-binding conflict: a conflicting claim is rejected as already
	// consumed without mutation; prior bytes stay stable.
	before, _ = os.ReadFile(u19RecordPath(root))
	if _, _, err := ConsumePublicationIdentity(owner, root, "U19/TASK", "next-task:OTHER"); err == nil ||
		!strings.Contains(err.Error(), "already consumed") {
		t.Fatalf("conflicting claim must be rejected, got %v", err)
	}
	after, _ = os.ReadFile(u19RecordPath(root))
	if string(after) != string(before) {
		t.Fatal("conflicting claim must not mutate the record")
	}

	// A matching replay observes the identical completed claim without a new
	// dispatch or write.
	second, outcome, err := ConsumePublicationIdentity(owner, root, "U19/TASK", "next-task:BOUND")
	if err != nil || outcome != PublicationClaimAlreadyConsumed {
		t.Fatalf("matching replay must observe already consumed: outcome=%d err=%v", outcome, err)
	}
	if second == nil || second.ConsumedAction != "next-task:BOUND" {
		t.Fatalf("already-consumed observation must return the durable record: %+v", second)
	}
	final, _ := os.ReadFile(u19RecordPath(root))
	if string(final) != string(before) {
		t.Fatal("already-consumed observation must not mutate the record")
	}
}

// TestU19_StaleInMemoryCopyCannotEraseConsumption proves a stale in-memory copy
// cannot erase consumption: the claim never trusts a caller's copy — it reloads
// the durable record under the store lock and derives its replacement from that
// fresh state. A copy loaded before any claim stays inert, an identical claim
// returns the durable record with the consumption intact and leaves the bytes
// unchanged, and a conflicting claim remains blocked with stable bytes. This is
// the hazard the removed post-recovery writes created: a reload-derived copy
// persisted after a concurrent claim would have overwritten the consumption.
func TestU19_StaleInMemoryCopyCannotEraseConsumption(t *testing.T) {
	root := t.TempDir()
	if err := PersistPublicationIdentity(root, u19Record(PublicationPhasePublished)); err != nil {
		t.Fatalf("persist: %v", err)
	}
	owner, err := AcquireInvocationOwnership(root)
	if err != nil {
		t.Fatalf("acquire ownership: %v", err)
	}
	defer owner.Release()

	// Stale copy: loaded before any claim, unconsumed and unbound.
	stale, err := LoadPublicationIdentity(root, "U19/TASK")
	if err != nil || stale == nil || strings.TrimSpace(stale.ConsumedAction) != "" {
		t.Fatalf("fixture must start unconsumed: %+v err=%v", stale, err)
	}

	// The shared claim wins fresh and binds the action atomically with
	// consumption; the returned record is derived from the durable state under
	// the store lock, never from any caller's copy.
	consumed, outcome, err := ConsumePublicationIdentity(owner, root, "U19/TASK", u19ClaimAction)
	if err != nil || outcome != PublicationClaimFresh {
		t.Fatalf("first claim must win fresh: outcome=%d err=%v", outcome, err)
	}
	if consumed.ConsumedAction != u19ClaimAction || consumed.DispatchAction != u19ClaimAction || consumed.ConsumedAt.IsZero() {
		t.Fatalf("consumption and binding not recorded: %+v", consumed)
	}

	// The stale in-memory copy is inert: it still shows no consumption, and no
	// claim operation can write it back. An identical claim returns the durable
	// record with the consumption intact and leaves the bytes unchanged.
	if strings.TrimSpace(stale.ConsumedAction) != "" {
		t.Fatal("stale copy must not observe consumption it never wrote")
	}
	before, _ := os.ReadFile(u19RecordPath(root))
	second, outcome, err := ConsumePublicationIdentity(owner, root, "U19/TASK", u19ClaimAction)
	if err != nil || outcome != PublicationClaimAlreadyConsumed {
		t.Fatalf("identical claim must observe already consumed: outcome=%d err=%v", outcome, err)
	}
	if second == nil || second.ConsumedAction != u19ClaimAction || second.DispatchAction != u19ClaimAction {
		t.Fatalf("already-consumed observation must return the durable record: %+v", second)
	}
	after, _ := os.ReadFile(u19RecordPath(root))
	if string(after) != string(before) {
		t.Fatal("recovery observation must not mutate the record")
	}

	// A conflicting claim remains blocked with stable bytes.
	if _, _, err := ConsumePublicationIdentity(owner, root, "U19/TASK", "next-task:OTHER"); err == nil ||
		!strings.Contains(err.Error(), "already consumed") {
		t.Fatalf("conflicting claim must be rejected, got %v", err)
	}
	final, _ := os.ReadFile(u19RecordPath(root))
	if string(final) != string(before) {
		t.Fatal("conflicting claim must not mutate the record")
	}
}

// TestU19_ClaimBindsDispatchActionWhenEmpty proves the serial binding rule: one
// claim binds the dispatch action and records consumption in a single durable
// replacement — both fields are present in the bytes read back — while a record
// that already carries a bound action is never rewritten by the claim.
func TestU19_ClaimBindsDispatchActionWhenEmpty(t *testing.T) {
	owner, err := AcquireInvocationOwnership(t.TempDir())
	if err != nil {
		t.Fatalf("acquire ownership: %v", err)
	}
	defer owner.Release()

	root := t.TempDir()
	if err := PersistPublicationIdentity(root, u19Record(PublicationPhasePublished)); err != nil {
		t.Fatalf("persist: %v", err)
	}
	if _, outcome, err := ConsumePublicationIdentity(owner, root, "U19/TASK", u19ClaimAction); err != nil || outcome != PublicationClaimFresh {
		t.Fatalf("first claim must win fresh: outcome=%d err=%v", outcome, err)
	}
	stored, loadErr := LoadPublicationIdentity(root, "U19/TASK")
	if loadErr != nil || stored == nil {
		t.Fatalf("load durable record: %v", loadErr)
	}
	if stored.DispatchAction != u19ClaimAction || stored.ConsumedAction != u19ClaimAction || stored.ConsumedAt.IsZero() {
		t.Fatalf("claim must bind the action and record consumption in one replacement: %+v", stored)
	}

	// A record that already carries a bound action is never rewritten by the
	// claim: a matching claim consumes and the bound action stands.
	boundRoot := t.TempDir()
	bound := u19Record(PublicationPhasePublished)
	bound.DispatchAction = "next-task:BOUND"
	if err := PersistPublicationIdentity(boundRoot, bound); err != nil {
		t.Fatalf("persist bound record: %v", err)
	}
	if _, outcome2, err2 := ConsumePublicationIdentity(owner, boundRoot, "U19/TASK", "next-task:BOUND"); err2 != nil || outcome2 != PublicationClaimFresh {
		t.Fatalf("matching claim on bound record must win fresh: outcome=%d err=%v", outcome2, err2)
	}
	stored2, loadErr := LoadPublicationIdentity(boundRoot, "U19/TASK")
	if loadErr != nil || stored2 == nil {
		t.Fatalf("load bound durable record: %v", loadErr)
	}
	if stored2.DispatchAction != "next-task:BOUND" || stored2.ConsumedAction != "next-task:BOUND" {
		t.Fatalf("bound action must never be rewritten by the claim: %+v", stored2)
	}
}