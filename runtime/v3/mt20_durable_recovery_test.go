package v3

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

// MT20 — Durable recovery and predecessor reconciliation (S3-04/S3-05).
//
// S3-04: the publication identity is persisted before the first mutation and
// advanced at every durability boundary (pending, committed, published), so an
// interrupted publisher leaves recoverable evidence at each one. Phase-aware
// validation rejects a record claiming more durability than it reached.
//
// S3-05: startup reconciliation consumes outstanding predecessors exactly once
// from recorded evidence — the recorded dispatch action, or, when none was
// recorded, only the single proven fact that the published state advanced
// CURRENT past the record's own task. An interrupted pre-commit publication, a
// history mismatch, an unknown remote and divergence block explicitly without
// mutation or inferred success.

func mt20Commit(t *testing.T, root, rel, content, message string) string {
	t.Helper()
	mt10WriteFile(t, root, rel, content)
	mt10RunGit(t, root, "add", "-A")
	mt10RunGit(t, root, "commit", "-m", message)
	return strings.TrimSpace(mt10RunGit(t, root, "rev-parse", "HEAD"))
}

// mt20AcquireOwner acquires the invocation ownership for root once per test
// (U17: startup reconciliation reloads and records the published boundary
// under ownership). Release happens at test cleanup; a second acquisition in
// the same process would be denied by the nonblocking lock.
func mt20AcquireOwner(t *testing.T, root string) *InvocationOwnership {
	t.Helper()
	owner, err := AcquireInvocationOwnership(root)
	if err != nil {
		t.Fatalf("acquire invocation ownership: %v", err)
	}
	t.Cleanup(func() { _ = owner.Release() })
	return owner
}

func mt20Record(phase, parent, local, remote, taskID, dispatch string) *PublicationIdentityRecord {
	return &PublicationIdentityRecord{
		TransitionKey:       "CP148/" + taskID,
		PackageID:           "V3-P001",
		CheckpointNumber:    148,
		TaskID:              taskID,
		ParentSHA:           parent,
		LocalCommitSHA:      local,
		RemoteSHA:           remote,
		ManifestFingerprint: strings.Repeat("ab", 32),
		Phase:               phase,
		DispatchAction:      dispatch,
		PublishedAt:         time.Now().UTC(),
	}
}

// mt20AdvancedState returns the fixture state with CURRENT advanced to a
// successor task: the single proven fact startup derivation may rely on.
func mt20AdvancedState() string {
	return strings.Replace(mt10State("ARMED_AUTONOMOUS"), "Task: MT10-TASK", "Task: MT20-SUCCESSOR", 1)
}

// TestMT20PhaseAwareValidationRejectsOverclaimedDurability is the S3-04 unit
// control: each phase rejects identities belonging to a later boundary, and a
// legacy full record (empty phase) still validates as published.
func TestMT20PhaseAwareValidationRejectsOverclaimedDurability(t *testing.T) {
	parent := strings.Repeat("a", 40)
	local := strings.Repeat("b", 40)
	remote := strings.Repeat("c", 40)

	cases := []struct {
		name    string
		record  *PublicationIdentityRecord
		wantErr string
	}{
		{"pending minimal", mt20Record(PublicationPhasePending, parent, "", "", "MT10-TASK", ""), ""},
		{"pending with local", mt20Record(PublicationPhasePending, parent, local, "", "MT10-TASK", ""), "must not carry commit identity"},
		{"pending with remote", mt20Record(PublicationPhasePending, parent, "", remote, "MT10-TASK", ""), "must not carry commit identity"},
		{"committed minimal", mt20Record(PublicationPhaseCommitted, parent, local, "", "MT10-TASK", ""), ""},
		{"committed with remote", mt20Record(PublicationPhaseCommitted, parent, local, remote, "MT10-TASK", ""), "must not carry remote identity"},
		{"committed without local", mt20Record(PublicationPhaseCommitted, parent, "", "", "MT10-TASK", ""), "blank or malformed commit identity"},
		{"published full", mt20Record(PublicationPhasePublished, parent, local, remote, "MT10-TASK", ""), ""},
		{"published without remote", mt20Record(PublicationPhasePublished, parent, local, "", "MT10-TASK", ""), "blank or malformed commit identity"},
		{"legacy full record", mt20Record("", parent, local, remote, "MT10-TASK", ""), ""},
		{"legacy incomplete", mt20Record("", parent, local, "", "MT10-TASK", ""), "blank or malformed commit identity"},
		{"unknown phase", mt20Record("BOGUS", parent, local, remote, "MT10-TASK", ""), "unknown publication identity phase"},
	}
	for _, tc := range cases {
		err := validatePublicationIdentityRecord(tc.record)
		if tc.wantErr == "" {
			if err != nil {
				t.Errorf("%s: unexpected validation error %v", tc.name, err)
			}
			continue
		}
		if err == nil || !strings.Contains(err.Error(), tc.wantErr) {
			t.Errorf("%s: want error containing %q, got %v", tc.name, tc.wantErr, err)
		}
	}
}

// TestMT20ReconcileNoOutstandingRecordsIsNoOp: with no store (or only consumed
// records) startup reconciliation is a directory scan without any Git operation.
func TestMT20ReconcileNoOutstandingRecordsIsNoOp(t *testing.T) {
	root, _ := mt10FixtureRepo(t)
	owner := mt20AcquireOwner(t, root)

	recs, err := ReconcileOutstandingPublications(owner, root, "origin/v3-preparation")
	if err != nil || len(recs) != 0 {
		t.Fatalf("empty store must reconcile to nothing, got %v (%d records)", err, len(recs))
	}

	head := strings.TrimSpace(mt10RunGit(t, root, "rev-parse", "HEAD"))
	consumed := mt20Record(PublicationPhasePublished, head, head, head, "MT10-TASK", "next-task:MT20-SUCCESSOR")
	consumed.ConsumedAction = "next-task:MT20-SUCCESSOR"
	consumed.ConsumedAt = time.Now().UTC()
	if err := PersistPublicationIdentity(root, consumed); err != nil {
		t.Fatalf("persist consumed record: %v", err)
	}

	recs, err = ReconcileOutstandingPublications(owner, root, "origin/v3-preparation")
	if err != nil || len(recs) != 0 {
		t.Fatalf("consumed records must be idempotent no-ops, got %v (%d records)", err, len(recs))
	}
}

// TestMT20ReconcilePendingRecordBlocksExplicitly: an interrupted pre-commit
// publication blocks with its durable evidence — never re-committed, never
// silently ignored. A moved HEAD is a history mismatch, also explicit.
func TestMT20ReconcilePendingRecordBlocksExplicitly(t *testing.T) {
	root, _ := mt10FixtureRepo(t)
	owner := mt20AcquireOwner(t, root)
	head := strings.TrimSpace(mt10RunGit(t, root, "rev-parse", "HEAD"))

	// HEAD == recorded parent: interrupted before commit.
	pending := mt20Record(PublicationPhasePending, head, "", "", "MT10-TASK", "")
	if err := PersistPublicationIdentity(root, pending); err != nil {
		t.Fatalf("persist pending record: %v", err)
	}
	_, err := ReconcileOutstandingPublications(owner, root, "origin/v3-preparation")
	if err == nil || !strings.Contains(err.Error(), "interrupted publication") || !strings.Contains(err.Error(), "before commit") {
		t.Fatalf("pending record at parent must block before commit, got %v", err)
	}
	if now := strings.TrimSpace(mt10RunGit(t, root, "rev-parse", "HEAD")); now != head {
		t.Fatalf("blocked reconciliation must not mutate HEAD: %s -> %s", head, now)
	}

	// HEAD moved past the recorded parent: history mismatch.
	mt20Commit(t, root, "runtime/v3/impl.go", "package v3\n\n// MT20 move\n", "MT20 move")
	if err := PersistPublicationIdentity(root, pending); err != nil {
		t.Fatalf("re-persist pending record: %v", err)
	}
	_, err = ReconcileOutstandingPublications(owner, root, "origin/v3-preparation")
	if err == nil || !strings.Contains(err.Error(), "does not match repository history") {
		t.Fatalf("pending record with moved HEAD must block on history mismatch, got %v", err)
	}
}

// TestMT20ReconcileCommittedRecordResumesPushAndConsumesOnce: a committed
// record whose only proven pending work is the push resumes exactly once and
// consumes the recorded dispatch action; a repeated restart is a no-op.
func TestMT20ReconcileCommittedRecordResumesPushAndConsumesOnce(t *testing.T) {
	root, _ := mt10FixtureRepo(t)
	owner := mt20AcquireOwner(t, root)
	baseline := strings.TrimSpace(mt10RunGit(t, root, "rev-parse", "HEAD"))

	// Local commit carrying an advanced CURRENT state, never pushed.
	mt10WriteFile(t, root, "workflow/v3/state.md", mt20AdvancedState())
	local := mt20Commit(t, root, "runtime/v3/impl.go", "package v3\n\n// MT20 successor\n", "MT20 successor")

	rec := mt20Record(PublicationPhaseCommitted, baseline, local, "", "MT10-TASK", "next-task:MT20-SUCCESSOR")
	if err := PersistPublicationIdentity(root, rec); err != nil {
		t.Fatalf("persist committed record: %v", err)
	}

	recs, err := ReconcileOutstandingPublications(owner, root, "origin/v3-preparation")
	if err != nil || len(recs) != 1 {
		t.Fatalf("committed record must reconcile once, got %v (%d records)", err, len(recs))
	}
	if recs[0].Status != PublicationStatusConsumed {
		t.Fatalf("reconciled status = %q, want %q", recs[0].Status, PublicationStatusConsumed)
	}

	// The resumed push landed and consumption happened exactly once.
	fields := strings.Fields(mt10RunGit(t, root, "ls-remote", "origin", "v3-preparation"))
	if len(fields) == 0 || fields[0] != local {
		t.Fatalf("resumed remote SHA = %q, want recorded commit %q", mt10RunGit(t, root, "ls-remote", "origin", "v3-preparation"), local)
	}
	stored, err := LoadPublicationIdentity(root, rec.TransitionKey)
	if err != nil || stored == nil {
		t.Fatalf("reload record: %v", err)
	}
	// U17: the durable PUBLISHED boundary with the verified remote SHA was
	// recorded under ownership before the consumption claim.
	if stored.Phase != PublicationPhasePublished || stored.RemoteSHA != local {
		t.Fatalf("published boundary not recorded before consumption: %+v", stored)
	}
	if stored.ConsumedAction != "next-task:MT20-SUCCESSOR" || stored.ConsumedAt.IsZero() {
		t.Fatalf("recorded dispatch action not consumed exactly once: %+v", stored)
	}

	recs, err = ReconcileOutstandingPublications(owner, root, "origin/v3-preparation")
	if err != nil || len(recs) != 0 {
		t.Fatalf("repeated restart must be a no-op, got %v (%d records)", err, len(recs))
	}
}

// TestMT20ReconcileDerivesMissingActionFromPublishedState: when the publication
// window was interrupted before the dispatch action was recorded, startup
// derives it only from the published state's advanced CURRENT task.
func TestMT20ReconcileDerivesMissingActionFromPublishedState(t *testing.T) {
	root, _ := mt10FixtureRepo(t)
	owner := mt20AcquireOwner(t, root)
	baseline := strings.TrimSpace(mt10RunGit(t, root, "rev-parse", "HEAD"))

	mt10WriteFile(t, root, "workflow/v3/state.md", mt20AdvancedState())
	local := mt20Commit(t, root, "runtime/v3/impl.go", "package v3\n\n// MT20 successor\n", "MT20 successor")
	mt10RunGit(t, root, "push", "origin", "v3-preparation")

	rec := mt20Record(PublicationPhaseCommitted, baseline, local, "", "MT10-TASK", "")
	if err := PersistPublicationIdentity(root, rec); err != nil {
		t.Fatalf("persist committed record: %v", err)
	}

	recs, err := ReconcileOutstandingPublications(owner, root, "origin/v3-preparation")
	if err != nil || len(recs) != 1 {
		t.Fatalf("published record must reconcile once, got %v (%d records)", err, len(recs))
	}
	stored, _ := LoadPublicationIdentity(root, rec.TransitionKey)
	if stored.ConsumedAction != "next-task:MT20-SUCCESSOR" || stored.ConsumedAt.IsZero() {
		t.Fatalf("derived dispatch action not consumed exactly once: %+v", stored)
	}
}

// TestMT20ReconcileMissingActionWithoutAdvancedStateBlocks: derivation is only
// allowed from the single proven fact of an advanced CURRENT task; anything
// else requires explicit reconciliation and never consumes.
func TestMT20ReconcileMissingActionWithoutAdvancedStateBlocks(t *testing.T) {
	root, _ := mt10FixtureRepo(t)
	owner := mt20AcquireOwner(t, root)
	baseline := strings.TrimSpace(mt10RunGit(t, root, "rev-parse", "HEAD"))

	// Commit without advancing CURRENT; push it.
	local := mt20Commit(t, root, "runtime/v3/impl.go", "package v3\n\n// MT20 change\n", "MT20 change")
	mt10RunGit(t, root, "push", "origin", "v3-preparation")

	rec := mt20Record(PublicationPhaseCommitted, baseline, local, "", "MT10-TASK", "")
	if err := PersistPublicationIdentity(root, rec); err != nil {
		t.Fatalf("persist committed record: %v", err)
	}

	_, err := ReconcileOutstandingPublications(owner, root, "origin/v3-preparation")
	if err == nil || !strings.Contains(err.Error(), "lacks a recorded dispatch action") {
		t.Fatalf("missing action without advanced state must block, got %v", err)
	}
	stored, _ := LoadPublicationIdentity(root, rec.TransitionKey)
	if stored.ConsumedAction != "" {
		t.Fatalf("blocked reconciliation must not consume: %+v", stored)
	}
}

// TestMT20ReconcileDivergentRemoteBlocksWithoutMutation: a divergent trusted
// remote blocks the predecessor without mutation — no push, no consumption.
func TestMT20ReconcileDivergentRemoteBlocksWithoutMutation(t *testing.T) {
	root, remote := mt10FixtureRepo(t)
	base := filepath.Dir(root)
	baseline := strings.TrimSpace(mt10RunGit(t, root, "rev-parse", "HEAD"))

	// Local: recorded commit L plus an extra local commit M on top.
	mt10WriteFile(t, root, "runtime/v3/impl.go", "package v3\n\n// MT20 recorded\n")
	mt10RunGit(t, root, "add", "-A")
	mt10RunGit(t, root, "commit", "-m", "MT20 recorded")
	local := strings.TrimSpace(mt10RunGit(t, root, "rev-parse", "HEAD"))
	mt10WriteFile(t, root, "runtime/v3/impl.go", "package v3\n\n// MT20 extra\n")
	mt10RunGit(t, root, "add", "-A")
	mt10RunGit(t, root, "commit", "-m", "MT20 extra")
	headM := strings.TrimSpace(mt10RunGit(t, root, "rev-parse", "HEAD"))

	// Remote: a divergent commit R pushed from a second clone.
	mt10AdvanceRemote(t, base, remote, "runtime/v3/other.go", "package v3\n\n// MT20 remote\n")
	remoteFields := strings.Fields(mt10RunGit(t, root, "ls-remote", "origin", "v3-preparation"))
	if len(remoteFields) == 0 {
		t.Fatal("remote branch missing after divergence setup")
	}
	remoteSHA := remoteFields[0]

	rec := mt20Record(PublicationPhaseCommitted, baseline, local, "", "MT10-TASK", "next-task:MT20-SUCCESSOR")
	if err := PersistPublicationIdentity(root, rec); err != nil {
		t.Fatalf("persist committed record: %v", err)
	}

	owner := mt20AcquireOwner(t, root)
	_, err := ReconcileOutstandingPublications(owner, root, "origin/v3-preparation")
	if err == nil || !strings.Contains(err.Error(), "diverged") {
		t.Fatalf("divergent remote must block, got %v", err)
	}

	// No mutation: HEAD, remote and the record are untouched.
	if now := strings.TrimSpace(mt10RunGit(t, root, "rev-parse", "HEAD")); now != headM {
		t.Fatalf("blocked reconciliation must not mutate HEAD: %s -> %s", headM, now)
	}
	nowFields := strings.Fields(mt10RunGit(t, root, "ls-remote", "origin", "v3-preparation"))
	if len(nowFields) == 0 || nowFields[0] != remoteSHA {
		t.Fatalf("blocked reconciliation must not mutate the remote: %q -> %q", remoteSHA, mt10RunGit(t, root, "ls-remote", "origin", "v3-preparation"))
	}
	stored, _ := LoadPublicationIdentity(root, rec.TransitionKey)
	if stored.ConsumedAction != "" {
		t.Fatalf("blocked reconciliation must not consume: %+v", stored)
	}
}

// TestMT20ReconcileUnknownRemoteBlocks: a missing or unreachable remote branch
// is unknown and never dispatches.
func TestMT20ReconcileUnknownRemoteBlocks(t *testing.T) {
	root, _ := mt10FixtureRepo(t)
	baseline := strings.TrimSpace(mt10RunGit(t, root, "rev-parse", "HEAD"))

	local := mt20Commit(t, root, "runtime/v3/impl.go", "package v3\n\n// MT20 change\n", "MT20 change")
	rec := mt20Record(PublicationPhaseCommitted, baseline, local, "", "MT10-TASK", "next-task:MT20-SUCCESSOR")
	if err := PersistPublicationIdentity(root, rec); err != nil {
		t.Fatalf("persist committed record: %v", err)
	}

	owner := mt20AcquireOwner(t, root)
	_, err := ReconcileOutstandingPublications(owner, root, "origin/missing-branch")
	if err == nil || !strings.Contains(err.Error(), "unknown trusted remote") {
		t.Fatalf("unknown remote must block, got %v", err)
	}
	stored, _ := LoadPublicationIdentity(root, rec.TransitionKey)
	if stored.ConsumedAction != "" {
		t.Fatalf("unknown remote must not consume: %+v", stored)
	}
}

// TestMT20DeriveDispatchActionFromPublishedState is the direct unit control for
// the derivation seam: only an advanced CURRENT task at the recorded commit
// yields an action; everything else requires explicit reconciliation.
func TestMT20DeriveDispatchActionFromPublishedState(t *testing.T) {
	root, _ := mt10FixtureRepo(t)

	mt10WriteFile(t, root, "workflow/v3/state.md", mt20AdvancedState())
	sha := mt20Commit(t, root, "runtime/v3/impl.go", "package v3\n\n// MT20 successor\n", "MT20 successor")

	action, err := deriveDispatchActionFromPublishedState(root, &PublicationIdentityRecord{TaskID: "MT10-TASK", LocalCommitSHA: sha})
	if err != nil || action != "next-task:MT20-SUCCESSOR" {
		t.Fatalf("advanced CURRENT must derive next-task action, got %q (%v)", action, err)
	}

	// Same task as the record: no advanced CURRENT.
	if _, err := deriveDispatchActionFromPublishedState(root, &PublicationIdentityRecord{TaskID: "MT20-SUCCESSOR", LocalCommitSHA: sha}); err == nil || !strings.Contains(err.Error(), "explicit reconciliation required") {
		t.Fatalf("unadvanced CURRENT must require explicit reconciliation, got %v", err)
	}

	// Empty commit identity.
	if _, err := deriveDispatchActionFromPublishedState(root, &PublicationIdentityRecord{TaskID: "MT10-TASK"}); err == nil {
		t.Fatal("empty recorded commit must fail derivation")
	}

	// Unreadable state at the recorded commit.
	if _, err := deriveDispatchActionFromPublishedState(root, &PublicationIdentityRecord{TaskID: "MT10-TASK", LocalCommitSHA: strings.Repeat("d", 40)}); err == nil || !strings.Contains(err.Error(), "unreadable") {
		t.Fatalf("unreadable published state must fail derivation, got %v", err)
	}
}

// TestMT20InitializeBlocksOnOutstandingPendingRecord verifies the startup hook
// placement: an outstanding pending predecessor blocks initialization before
// attempt registration, with the explicit reconciliation diagnostic.
func TestMT20InitializeBlocksOnOutstandingPendingRecord(t *testing.T) {
	root, _ := mt10FixtureRepo(t)
	t.Chdir(root)

	head := strings.TrimSpace(mt10RunGit(t, root, "rev-parse", "HEAD"))
	rec := mt20Record(PublicationPhasePending, head, "", "", "MT10-TASK", "")
	if err := PersistPublicationIdentity(root, rec); err != nil {
		t.Fatalf("persist pending record: %v", err)
	}

	_, err := Initialize(mt16Config("MT20-A", "writer-mt20"), execBootstrapCommandRunner{})
	if err == nil || !strings.Contains(err.Error(), "predecessor reconciliation failed") || !strings.Contains(err.Error(), "interrupted publication") {
		t.Fatalf("outstanding pending predecessor must block initialization, got %v", err)
	}

	// Blocked before attempt registration: no attempt record exists.
	if _, statErr := os.Stat(filepath.Join(root, ".cwal", "attempts", "MT20-A.json")); !os.IsNotExist(statErr) {
		t.Fatal("blocked reconciliation must not register an attempt")
	}
}