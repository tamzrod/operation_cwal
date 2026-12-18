package v3

// U18 — conditional owned consumption claim controls (V3-ROAD-001, CP163
// findings E/F under frozen contract row R7). ConsumePublicationIdentity is a
// conditional owned claim: only a proven published identity (phase PUBLISHED
// or a legacy full record) whose recorded dispatch action matches the claimed
// action may win; pending and committed consumption is never accepted; an
// identical completed claim returns a distinct already-consumed result with no
// new dispatch or write; conflicting actions block without mutation. The
// transition is serialized under the publication store lock and durably
// replaced through a unique same-directory sibling, so prior bytes stay stable
// across every rejection. Legacy narrow API checks use fabricated SHA fields
// (as MT08 does); TestU18_RealPublishedFixtureClaimOnce supplements them with
// a real published fixture whose remote actually carries the recorded commit.

import (
	"errors"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"testing"
	"time"
)

// u18Record builds a publication identity record for narrow API checks.
func u18Record(phase string) *PublicationIdentityRecord {
	rec := &PublicationIdentityRecord{
		TransitionKey:       "U18/TASK",
		PackageID:           "test-package",
		CheckpointNumber:    185,
		TaskID:              "U18-TASK",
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

// u18RecordPath returns the durable record path for the U18 fixture key.
func u18RecordPath(root string) string {
	return filepath.Join(root, ".cwal", "publications", "U18__TASK.json")
}

// TestU18_ClaimRequiresLiveOwner proves the claim is owned: a nil or released
// invocation owner is rejected explicitly with no mutation.
func TestU18_ClaimRequiresLiveOwner(t *testing.T) {
	root := t.TempDir()
	if err := PersistPublicationIdentity(root, u18Record(PublicationPhasePublished)); err != nil {
		t.Fatalf("persist: %v", err)
	}
	before, err := os.ReadFile(u18RecordPath(root))
	if err != nil {
		t.Fatalf("read record: %v", err)
	}

	if _, _, err := ConsumePublicationIdentity(nil, root, "U18/TASK", "next-task:X"); err == nil ||
		!strings.Contains(err.Error(), "live invocation owner") {
		t.Fatalf("nil owner must be rejected, got %v", err)
	}

	owner, err := AcquireInvocationOwnership(root)
	if err != nil {
		t.Fatalf("acquire ownership: %v", err)
	}
	if err := owner.Release(); err != nil {
		t.Fatalf("release ownership: %v", err)
	}
	if _, _, err := ConsumePublicationIdentity(owner, root, "U18/TASK", "next-task:X"); err == nil ||
		!strings.Contains(err.Error(), "live invocation owner") {
		t.Fatalf("released owner must be rejected, got %v", err)
	}

	after, _ := os.ReadFile(u18RecordPath(root))
	if string(after) != string(before) {
		t.Fatal("rejected unowned claims must not mutate the record")
	}
}

// TestU18_ClaimRejectsPendingCommittedBlankConflicting proves the claim
// admits only a proven published identity with a matching action: pending and
// committed records are never accepted, blank actions fail closed, a second
// identical claim returns the distinct already-consumed result without a new
// dispatch or write, and a conflicting action blocks — every rejection leaves
// prior bytes stable.
func TestU18_ClaimRejectsPendingCommittedBlankConflicting(t *testing.T) {
	owner, err := AcquireInvocationOwnership(t.TempDir())
	if err != nil {
		t.Fatalf("acquire ownership: %v", err)
	}
	defer owner.Release()

	// Pending record: never accepted for consumption.
	pendingRoot := t.TempDir()
	if err := PersistPublicationIdentity(pendingRoot, u18Record(PublicationPhasePending)); err != nil {
		t.Fatalf("persist pending: %v", err)
	}
	before, _ := os.ReadFile(u18RecordPath(pendingRoot))
	if _, _, err := ConsumePublicationIdentity(owner, pendingRoot, "U18/TASK", "next-task:X"); err == nil ||
		!strings.Contains(err.Error(), "pending") {
		t.Fatalf("pending consumption must be rejected, got %v", err)
	}
	after, _ := os.ReadFile(u18RecordPath(pendingRoot))
	if string(after) != string(before) {
		t.Fatal("rejected pending claim must not mutate the record")
	}

	// Committed record: not proven published, never accepted.
	committedRoot := t.TempDir()
	if err := PersistPublicationIdentity(committedRoot, u18Record(PublicationPhaseCommitted)); err != nil {
		t.Fatalf("persist committed: %v", err)
	}
	before, _ = os.ReadFile(u18RecordPath(committedRoot))
	if _, _, err := ConsumePublicationIdentity(owner, committedRoot, "U18/TASK", "next-task:X"); err == nil ||
		!strings.Contains(err.Error(), "not proven published") {
		t.Fatalf("committed consumption must be rejected, got %v", err)
	}
	after, _ = os.ReadFile(u18RecordPath(committedRoot))
	if string(after) != string(before) {
		t.Fatal("rejected committed claim must not mutate the record")
	}

	// Blank action: not a successor.
	root := t.TempDir()
	if err := PersistPublicationIdentity(root, u18Record(PublicationPhasePublished)); err != nil {
		t.Fatalf("persist published: %v", err)
	}
	if _, _, err := ConsumePublicationIdentity(owner, root, "U18/TASK", "   "); err == nil ||
		!strings.Contains(err.Error(), "blank") {
		t.Fatalf("blank action must fail closed, got %v", err)
	}

	// First claim wins as a fresh success.
	consumed, outcome, err := ConsumePublicationIdentity(owner, root, "U18/TASK", "next-task:U18-SUCCESSOR")
	if err != nil || outcome != PublicationClaimFresh {
		t.Fatalf("first claim must win fresh: outcome=%d err=%v", outcome, err)
	}
	if consumed.ConsumedAction != "next-task:U18-SUCCESSOR" || consumed.ConsumedAt.IsZero() {
		t.Fatalf("consumption not recorded: %+v", consumed)
	}
	before, _ = os.ReadFile(u18RecordPath(root))

	// Second identical claim: distinct already-consumed result, no write.
	second, outcome, err := ConsumePublicationIdentity(owner, root, "U18/TASK", "next-task:U18-SUCCESSOR")
	if err != nil || outcome != PublicationClaimAlreadyConsumed {
		t.Fatalf("second identical claim must observe already consumed: outcome=%d err=%v", outcome, err)
	}
	if second == nil || second.ConsumedAction != "next-task:U18-SUCCESSOR" {
		t.Fatalf("already-consumed observation must return the durable record: %+v", second)
	}
	after, _ = os.ReadFile(u18RecordPath(root))
	if string(after) != string(before) {
		t.Fatal("already-consumed observation must not mutate the record")
	}

	// Conflicting action: blocked without mutation.
	if _, _, err := ConsumePublicationIdentity(owner, root, "U18/TASK", "next-task:OTHER"); err == nil ||
		!strings.Contains(err.Error(), "already consumed") {
		t.Fatalf("conflicting claim must be rejected, got %v", err)
	}
	final, _ := os.ReadFile(u18RecordPath(root))
	if string(final) != string(before) {
		t.Fatal("conflicting claim must not mutate the record")
	}
}

// TestU18_ClaimMatchesRecordedDispatchAction proves the claimed action must
// match the recorded dispatch action when one was bound at publication time;
// a legacy record without one admits its first non-blank action exactly once.
func TestU18_ClaimMatchesRecordedDispatchAction(t *testing.T) {
	root := t.TempDir()
	rec := u18Record(PublicationPhasePublished)
	rec.DispatchAction = "next-task:BOUND"
	if err := PersistPublicationIdentity(root, rec); err != nil {
		t.Fatalf("persist: %v", err)
	}
	owner, err := AcquireInvocationOwnership(root)
	if err != nil {
		t.Fatalf("acquire ownership: %v", err)
	}
	defer owner.Release()

	before, _ := os.ReadFile(u18RecordPath(root))
	if _, _, err := ConsumePublicationIdentity(owner, root, "U18/TASK", "next-task:UNBOUND"); err == nil ||
		!strings.Contains(err.Error(), "does not match recorded dispatch action") {
		t.Fatalf("unmatched claim action must be rejected, got %v", err)
	}
	after, _ := os.ReadFile(u18RecordPath(root))
	if string(after) != string(before) {
		t.Fatal("rejected unmatched claim must not mutate the record")
	}

	consumed, outcome, err := ConsumePublicationIdentity(owner, root, "U18/TASK", "next-task:BOUND")
	if err != nil || outcome != PublicationClaimFresh {
		t.Fatalf("matching claim action must win fresh: outcome=%d err=%v", outcome, err)
	}
	if consumed.ConsumedAction != "next-task:BOUND" {
		t.Fatalf("bound action not recorded: %+v", consumed)
	}
}

// TestU18_RealPublishedFixtureClaimOnce supplements the legacy narrow API
// checks with a real published fixture: an actual repository and bare remote
// where the trusted remote carries the recorded commit. The claim wins exactly
// once, an identical replay observes already consumed without a new dispatch
// or write, and the durable bytes stay stable.
func TestU18_RealPublishedFixtureClaimOnce(t *testing.T) {
	root, _ := mt07FixtureRepo(t)

	baseline := strings.TrimSpace(mt07RunGit(t, root, "rev-parse", "HEAD"))
	mt07WriteFile(t, root, "runtime/v3/impl.go", "package v3\n\n// U18 successor\n")
	mt07RunGit(t, root, "add", "-A")
	mt07RunGit(t, root, "commit", "-m", "U18 successor")
	local := strings.TrimSpace(mt07RunGit(t, root, "rev-parse", "HEAD"))

	// Publish the successor so the trusted remote actually carries it.
	mt07RunGit(t, root, "push", "origin", "v3-preparation")

	// The trusted remote actually carries the recorded commit: real proof,
	// never a legacy fixture treated as remote equality.
	lsRemote := mt07RunGit(t, root, "ls-remote", "origin", "refs/heads/v3-preparation")
	if !strings.Contains(lsRemote, local) {
		t.Fatalf("real published fixture requires the remote to carry %s, got:\n%s", local, lsRemote)
	}

	rec := &PublicationIdentityRecord{
		TransitionKey:       "U18/REAL",
		PackageID:           "test-package",
		CheckpointNumber:    185,
		TaskID:              "U18-TASK",
		ParentSHA:           baseline,
		LocalCommitSHA:      local,
		RemoteSHA:           local,
		ManifestFingerprint: strings.Repeat("0", 64),
		Phase:               PublicationPhasePublished,
		PublishedAt:         time.Now().UTC(),
	}
	if err := PersistPublicationIdentity(root, rec); err != nil {
		t.Fatalf("persist: %v", err)
	}

	owner, err := AcquireInvocationOwnership(root)
	if err != nil {
		t.Fatalf("acquire ownership: %v", err)
	}
	defer owner.Release()

	path := filepath.Join(root, ".cwal", "publications", "U18__REAL.json")
	consumed, outcome, err := ConsumePublicationIdentity(owner, root, "U18/REAL", "next-task:U18-SUCCESSOR")
	if err != nil || outcome != PublicationClaimFresh {
		t.Fatalf("real published claim must win fresh: outcome=%d err=%v", outcome, err)
	}
	if consumed.ConsumedAction != "next-task:U18-SUCCESSOR" || consumed.ConsumedAt.IsZero() {
		t.Fatalf("consumption not recorded: %+v", consumed)
	}

	before, _ := os.ReadFile(path)
	second, outcome, err := ConsumePublicationIdentity(owner, root, "U18/REAL", "next-task:U18-SUCCESSOR")
	if err != nil || outcome != PublicationClaimAlreadyConsumed {
		t.Fatalf("identical replay must observe already consumed: outcome=%d err=%v", outcome, err)
	}
	if second == nil || second.ConsumedAction != "next-task:U18-SUCCESSOR" {
		t.Fatalf("already-consumed observation must return the durable record: %+v", second)
	}
	after, _ := os.ReadFile(path)
	if string(after) != string(before) {
		t.Fatal("identical replay must not mutate the record")
	}
}

// TestU18_EightSimultaneousConsumersOneFreshSuccess races eight consumers
// released together under one shared owner against a single PUBLISHED record:
// exactly one fresh claim success; every loser is explicitly blocked
// (ErrLockBusy) or observes the identical completed claim; prior bytes stay
// stable and no temporary sibling remains.
func TestU18_EightSimultaneousConsumersOneFreshSuccess(t *testing.T) {
	root := t.TempDir()
	if err := PersistPublicationIdentity(root, u18Record(PublicationPhasePublished)); err != nil {
		t.Fatalf("persist: %v", err)
	}
	owner, err := AcquireInvocationOwnership(root)
	if err != nil {
		t.Fatalf("acquire ownership: %v", err)
	}
	defer owner.Release()

	const racers = 8
	type claimResult struct {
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
			_, claim, err := ConsumePublicationIdentity(owner, root, "U18/TASK", "next-task:U18-SUCCESSOR")
			results[i] = claimResult{claim: claim, err: err}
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
			// Idempotent observation of the identical completed claim.
		case errors.Is(res.err, ErrLockBusy):
			// Explicit BLOCKED on the serialized conditional transition.
		default:
			t.Fatalf("consumer %d got non-blocking outcome: err=%v claim=%d", i, res.err, res.claim)
		}
	}
	if fresh != 1 {
		t.Fatalf("exactly one fresh claim success expected, got %d: %+v", fresh, results)
	}

	reloaded, loadErr := LoadPublicationIdentity(root, "U18/TASK")
	if loadErr != nil || reloaded == nil || reloaded.ConsumedAction != "next-task:U18-SUCCESSOR" {
		t.Fatalf("record must retain the single consumption: %+v err=%v", reloaded, loadErr)
	}
	entries, readErr := os.ReadDir(filepath.Join(root, ".cwal", "publications"))
	if readErr != nil {
		t.Fatalf("read publications directory: %v", readErr)
	}
	for _, entry := range entries {
		if strings.Contains(entry.Name(), ".tmp") {
			t.Fatalf("temporary sibling left behind: %s", entry.Name())
		}
	}
}