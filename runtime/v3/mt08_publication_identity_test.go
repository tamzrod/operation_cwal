package v3

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

// MT08 — publication and consumption identity persistence tests. The MT07
// publication identity (parent, local commit, trusted remote, manifest
// fingerprint) and the consumed action are persisted in the existing .cwal
// store and reconciled against actual Git facts on restart: clean local-ahead
// is distinguished from published and consumed, only proven pending work is
// resumed, and replay, unknown remote or divergence are rejected without
// mutation or inferred success.

// mt08Record builds a complete publication identity record for tests.
func mt08Record(key, parent, local, remote string) *PublicationIdentityRecord {
	return &PublicationIdentityRecord{
		TransitionKey:       key,
		PackageID:           "test-package",
		CheckpointNumber:    145,
		TaskID:              "MT08-TASK",
		ParentSHA:           parent,
		LocalCommitSHA:      local,
		RemoteSHA:           remote,
		ManifestFingerprint: "0123456789abcdef0123456789abcdef0123456789abcdef0123456789abcdef",
		PublishedAt:         time.Now().UTC(),
	}
}

// mt08CommitAll stages and commits everything under root, returning the new
// HEAD SHA.
func mt08CommitAll(t *testing.T, root, message string) string {
	t.Helper()
	mt07RunGit(t, root, "add", "-A")
	mt07RunGit(t, root, "commit", "-m", message)
	return strings.TrimSpace(mt07RunGit(t, root, "rev-parse", "HEAD"))
}

// TestMT08PersistLoadPublicationIdentityRoundTrip proves the record round-trips
// unchanged through the existing .cwal store and that incomplete identity or a
// traversal key fails closed before any write.
func TestMT08PersistLoadPublicationIdentityRoundTrip(t *testing.T) {
	root, _ := mt07FixtureRepo(t)

	record := mt08Record("CP145/MT08-TASK",
		"aaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaa",
		"bbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbb",
		"bbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbb")

	if err := PersistPublicationIdentity(root, record); err != nil {
		t.Fatalf("persist publication identity: %v", err)
	}

	path := filepath.Join(root, ".cwal", "publications", "CP145__MT08-TASK.json")
	if _, err := os.Stat(path); err != nil {
		t.Fatalf("record not persisted at .cwal store path: %v", err)
	}

	loaded, err := LoadPublicationIdentity(root, "CP145/MT08-TASK")
	if err != nil {
		t.Fatalf("load publication identity: %v", err)
	}
	if loaded == nil {
		t.Fatal("loaded record is nil")
	}
	if loaded.TransitionKey != record.TransitionKey || loaded.ParentSHA != record.ParentSHA ||
		loaded.LocalCommitSHA != record.LocalCommitSHA || loaded.RemoteSHA != record.RemoteSHA ||
		loaded.ManifestFingerprint != record.ManifestFingerprint ||
		loaded.CheckpointNumber != record.CheckpointNumber || loaded.TaskID != record.TaskID {
		t.Fatalf("round-trip altered identity: %+v", loaded)
	}

	// Missing record is (nil, nil), never an error.
	missing, err := LoadPublicationIdentity(root, "CP146/OTHER-TASK")
	if err != nil || missing != nil {
		t.Fatalf("missing record must be (nil, nil), got %v, %v", missing, err)
	}

	// Incomplete identity fails closed before any write.
	incomplete := mt08Record("CP145/MT08-TASK", "", record.LocalCommitSHA, record.RemoteSHA)
	if err := PersistPublicationIdentity(root, incomplete); err == nil ||
		!strings.Contains(err.Error(), "blank or malformed commit identity") {
		t.Fatalf("blank parent must fail closed, got %v", err)
	}
	zeroCP := mt08Record("CP145/MT08-TASK", record.ParentSHA, record.LocalCommitSHA, record.RemoteSHA)
	zeroCP.CheckpointNumber = 0
	if err := PersistPublicationIdentity(root, zeroCP); err == nil ||
		!strings.Contains(err.Error(), "default substitution rejected") {
		t.Fatalf("non-positive checkpoint must fail closed, got %v", err)
	}

	// Traversal and malformed keys are rejected.
	for _, bad := range []string{"", "../escape", "a//b", "/lead", "trail/", "key with space"} {
		if _, err := publicationIdentityPath(root, bad); err == nil {
			t.Fatalf("invalid key %q must be rejected", bad)
		}
	}
}

// TestMT08ReconcileDistinguishesLocalAheadPublishedConsumed proves the restart
// reconciliation: a recorded commit missing from the trusted remote is a clean
// local-ahead; once pushed it is published; once the consumed action is
// recorded it is consumed.
func TestMT08ReconcileDistinguishesLocalAheadPublishedConsumed(t *testing.T) {
	root, _ := mt07FixtureRepo(t)

	// Publish baseline so the remote branch exists.
	baseline := strings.TrimSpace(mt07RunGit(t, root, "rev-parse", "HEAD"))
	mt07RunGit(t, root, "push", "origin", "v3-preparation")

	// Local successor commit, not yet pushed.
	mt07WriteFile(t, root, "runtime/v3/impl.go", "package v3\n\n// MT08 change\n")
	local := mt08CommitAll(t, root, "MT08 successor")

	record := mt08Record("CP145/MT08-TASK", baseline, local, local)
	if err := PersistPublicationIdentity(root, record); err != nil {
		t.Fatalf("persist: %v", err)
	}

	ac := mt07NewCheckpointManager(root)

	rec, err := ac.ReconcilePublicationIdentity(record)
	if err != nil {
		t.Fatalf("reconcile local-ahead: %v", err)
	}
	if rec.Status != PublicationStatusLocalAhead {
		t.Fatalf("unpushed publication must be LOCAL_AHEAD, got %q", rec.Status)
	}

	mt07RunGit(t, root, "push", "origin", "v3-preparation")

	rec, err = ac.ReconcilePublicationIdentity(record)
	if err != nil {
		t.Fatalf("reconcile published: %v", err)
	}
	if rec.Status != PublicationStatusPublished {
		t.Fatalf("pushed publication must be PUBLISHED, got %q", rec.Status)
	}

	record.ConsumedAction = "next-task:MT08-SUCCESSOR"
	record.ConsumedAt = time.Now().UTC()
	if err := PersistPublicationIdentity(root, record); err != nil {
		t.Fatalf("persist consumed: %v", err)
	}

	rec, err = ac.ReconcilePublicationIdentity(record)
	if err != nil {
		t.Fatalf("reconcile consumed: %v", err)
	}
	if rec.Status != PublicationStatusConsumed {
		t.Fatalf("consumed publication must be CONSUMED, got %q", rec.Status)
	}
}

// TestMT08ReconcileRejectsUnknownRemoteAndDivergence proves the negative
// controls: a missing trusted remote branch and a diverged remote both block
// reconciliation explicitly, without mutation (HEAD and the persisted record
// stay exactly as found).
func TestMT08ReconcileRejectsUnknownRemoteAndDivergence(t *testing.T) {
	// Unknown remote: the recorded commit exists locally but the remote branch
	// was never published.
	root, _ := mt07FixtureRepo(t)
	baseline := strings.TrimSpace(mt07RunGit(t, root, "rev-parse", "HEAD"))
	mt07WriteFile(t, root, "runtime/v3/impl.go", "package v3\n\n// MT08 change\n")
	local := mt08CommitAll(t, root, "MT08 successor")

	record := mt08Record("CP145/MT08-TASK", baseline, local, local)
	if err := PersistPublicationIdentity(root, record); err != nil {
		t.Fatalf("persist: %v", err)
	}
	before, err := os.ReadFile(filepath.Join(root, ".cwal", "publications", "CP145__MT08-TASK.json"))
	if err != nil {
		t.Fatalf("read record: %v", err)
	}

	ac := mt07NewCheckpointManager(root)
	_, err = ac.ReconcilePublicationIdentity(record)
	if err == nil || !strings.Contains(err.Error(), "unknown trusted remote") {
		t.Fatalf("missing remote branch must be an unknown remote, got %v", err)
	}
	if head := strings.TrimSpace(mt07RunGit(t, root, "rev-parse", "HEAD")); head != local {
		t.Fatalf("reconciliation must not mutate HEAD: %s -> %s", local, head)
	}
	after, _ := os.ReadFile(filepath.Join(root, ".cwal", "publications", "CP145__MT08-TASK.json"))
	if string(after) != string(before) {
		t.Fatal("reconciliation must not mutate the persisted record")
	}

	// Divergence: the remote carries a commit that local history does not.
	divRoot, remote := mt07FixtureRepo(t)
	divBaseline := strings.TrimSpace(mt07RunGit(t, divRoot, "rev-parse", "HEAD"))
	mt07RunGit(t, divRoot, "push", "origin", "v3-preparation")

	mt07WriteFile(t, divRoot, "runtime/v3/impl.go", "package v3\n\n// local side\n")
	divLocal := mt08CommitAll(t, divRoot, "local successor")

	// A second clone advances the remote independently. The bare remote has an
	// unborn default HEAD, so the clone checks the published branch out
	// explicitly instead of relying on the default checkout.
	clone := filepath.Join(filepath.Dir(divRoot), "clone")
	mt07RunGit(t, filepath.Dir(divRoot), "clone", remote, clone)
	mt07RunGit(t, clone, "fetch", "origin")
	mt07RunGit(t, clone, "checkout", "-b", "v3-preparation", "origin/v3-preparation")
	mt07WriteFile(t, clone, "runtime/v3/impl.go", "package v3\n\n// remote side\n")
	mt07RunGit(t, clone, "config", "user.email", "test@example.com")
	mt07RunGit(t, clone, "config", "user.name", "test")
	mt08CommitAll(t, clone, "remote successor")
	mt07RunGit(t, clone, "push", "origin", "v3-preparation")

	divRecord := mt08Record("CP145/MT08-TASK", divBaseline, divLocal, divLocal)
	divAC := mt07NewCheckpointManager(divRoot)
	_, err = divAC.ReconcilePublicationIdentity(divRecord)
	if err == nil || !strings.Contains(err.Error(), "diverged") {
		t.Fatalf("diverged remote must block reconciliation, got %v", err)
	}
	if head := strings.TrimSpace(mt07RunGit(t, divRoot, "rev-parse", "HEAD")); head != divLocal {
		t.Fatalf("divergence must not mutate HEAD: %s -> %s", divLocal, head)
	}
}

// TestMT08ConsumePublicationIdentityRejectsReplay proves consumption happens
// exactly once: the first conditional owned claim records the action as a
// fresh success; a conflicting replay is rejected explicitly without mutation,
// and consumption without a recorded publication or with a blank action fails
// closed. U18: this legacy narrow API check uses fabricated SHA fields; the
// serial replay assertion is preserved and supplemented by the real published
// fixture in u18_publication_claim_test.go.
func TestMT08ConsumePublicationIdentityRejectsReplay(t *testing.T) {
	root, _ := mt07FixtureRepo(t)

	owner, err := AcquireInvocationOwnership(root)
	if err != nil {
		t.Fatalf("acquire invocation ownership: %v", err)
	}
	defer owner.Release()

	// No record: consumption fails closed.
	if _, _, err := ConsumePublicationIdentity(owner, root, "CP145/MT08-TASK", "next-task:X"); err == nil ||
		!strings.Contains(err.Error(), "no publication identity recorded") {
		t.Fatalf("consumption without a record must fail closed, got %v", err)
	}

	baseline := strings.TrimSpace(mt07RunGit(t, root, "rev-parse", "HEAD"))
	mt07RunGit(t, root, "push", "origin", "v3-preparation")
	mt07WriteFile(t, root, "runtime/v3/impl.go", "package v3\n\n// MT08 change\n")
	local := mt08CommitAll(t, root, "MT08 successor")

	record := mt08Record("CP145/MT08-TASK", baseline, local, local)
	if err := PersistPublicationIdentity(root, record); err != nil {
		t.Fatalf("persist: %v", err)
	}

	// Blank action is not a successor.
	if _, _, err := ConsumePublicationIdentity(owner, root, "CP145/MT08-TASK", "  "); err == nil ||
		!strings.Contains(err.Error(), "blank") {
		t.Fatalf("blank consumed action must fail closed, got %v", err)
	}

	consumed, outcome, err := ConsumePublicationIdentity(owner, root, "CP145/MT08-TASK", "next-task:MT08-SUCCESSOR")
	if err != nil {
		t.Fatalf("first consumption: %v", err)
	}
	if outcome != PublicationClaimFresh {
		t.Fatalf("first consumption must be a fresh claim success, got outcome %d", outcome)
	}
	if consumed.ConsumedAction != "next-task:MT08-SUCCESSOR" || consumed.ConsumedAt.IsZero() {
		t.Fatalf("consumption not recorded: %+v", consumed)
	}

	path := filepath.Join(root, ".cwal", "publications", "CP145__MT08-TASK.json")
	before, err := os.ReadFile(path)
	if err != nil {
		t.Fatalf("read record: %v", err)
	}

	// Conflicting replay: rejected explicitly without mutation.
	_, _, err = ConsumePublicationIdentity(owner, root, "CP145/MT08-TASK", "next-task:OTHER")
	if err == nil || !strings.Contains(err.Error(), "already consumed") {
		t.Fatalf("conflicting replay must be rejected, got %v", err)
	}
	after, _ := os.ReadFile(path)
	if string(after) != string(before) {
		t.Fatal("rejected replay must not mutate the record")
	}
}

// TestMT08ResumePendingPublicationResumesOnlyProvenWork proves resume
// semantics: a clean local-ahead publication resumes with the push of the
// recorded commit and remote SHA verification without committing; an already
// published publication is idempotent; a moved local HEAD blocks resume
// without mutation.
func TestMT08ResumePendingPublicationResumesOnlyProvenWork(t *testing.T) {
	root, _ := mt07FixtureRepo(t)
	baseline := strings.TrimSpace(mt07RunGit(t, root, "rev-parse", "HEAD"))
	mt07RunGit(t, root, "push", "origin", "v3-preparation")

	mt07WriteFile(t, root, "runtime/v3/impl.go", "package v3\n\n// MT08 change\n")
	local := mt08CommitAll(t, root, "MT08 successor")

	record := mt08Record("CP145/MT08-TASK", baseline, local, local)
	// U17: resume reloads the durable record under ownership, so the fixture
	// persists the record exactly as production does before any resume.
	if err := PersistPublicationIdentity(root, record); err != nil {
		t.Fatalf("persist record: %v", err)
	}
	owner, err := AcquireInvocationOwnership(root)
	if err != nil {
		t.Fatalf("acquire invocation ownership: %v", err)
	}
	defer owner.Release()
	ac := mt07NewCheckpointManager(root)

	// Clean local-ahead: resume pushes the recorded commit and verifies.
	rec, err := ac.ResumePendingPublication(owner, record)
	if err != nil {
		t.Fatalf("resume local-ahead: %v", err)
	}
	if rec.Status != PublicationStatusPublished {
		t.Fatalf("resumed publication must be PUBLISHED, got %q", rec.Status)
	}
	if remote := mt07RemoteSHA(t, root); remote != local {
		t.Fatalf("resume must publish the recorded commit, remote = %q, want %q", remote, local)
	}
	if head := strings.TrimSpace(mt07RunGit(t, root, "rev-parse", "HEAD")); head != local {
		t.Fatalf("resume must not commit: HEAD moved %s -> %s", local, head)
	}

	// Idempotent: an already published publication resumes without mutation.
	rec, err = ac.ResumePendingPublication(owner, record)
	if err != nil || rec.Status != PublicationStatusPublished {
		t.Fatalf("published resume must be idempotent, got %q, %v", rec.Status, err)
	}

	// Moved HEAD: resume blocks without pushing.
	movedRoot, _ := mt07FixtureRepo(t)
	movedBaseline := strings.TrimSpace(mt07RunGit(t, movedRoot, "rev-parse", "HEAD"))
	mt07RunGit(t, movedRoot, "push", "origin", "v3-preparation")
	mt07WriteFile(t, movedRoot, "runtime/v3/impl.go", "package v3\n\n// first\n")
	movedLocal := mt08CommitAll(t, movedRoot, "first successor")
	mt07WriteFile(t, movedRoot, "runtime/v3/impl.go", "package v3\n\n// second\n")
	mt08CommitAll(t, movedRoot, "second successor")

	movedRecord := mt08Record("CP145/MT08-TASK", movedBaseline, movedLocal, movedLocal)
	movedOwner, err := AcquireInvocationOwnership(movedRoot)
	if err != nil {
		t.Fatalf("acquire invocation ownership (moved): %v", err)
	}
	defer movedOwner.Release()
	movedAC := mt07NewCheckpointManager(movedRoot)
	_, err = movedAC.ResumePendingPublication(movedOwner, movedRecord)
	if err == nil || !strings.Contains(err.Error(), "differs from recorded publication commit") {
		t.Fatalf("moved HEAD must block resume, got %v", err)
	}
	if remote := mt07RemoteSHA(t, movedRoot); remote != movedBaseline {
		t.Fatalf("blocked resume must not push, remote = %q, want baseline %q", remote, movedBaseline)
	}
}

// TestMT08ManifestFingerprintIsDeterministic proves the manifest fingerprint
// is a deterministic identity of checkpoint, task and sorted path/fingerprint
// pairs, and that nil manifests fingerprint as empty.
func TestMT08ManifestFingerprintIsDeterministic(t *testing.T) {
	root, _ := mt07FixtureRepo(t)
	mt07WriteFile(t, root, "workflow/v3/state.md", "# State\nCheckpoint: 145\nTask: MT08-TASK\n")
	mt07WriteFile(t, root, "workflow/v3/tasks/MT08-TASK.md", "# Task\nStatus: COMPLETE\nPackage: V3-P001\n")
	mt07WriteFile(t, root, "workflow/v3/checkpoints/CP145.md", "# CP145 successor\n")
	mt07WriteFile(t, root, "runtime/v3/impl.go", "package v3\n\n// MT08 change\n")

	manifest, err := BuildPublicationManifest(root, 145, "MT08-TASK", []string{"runtime/v3/impl.go"})
	if err != nil {
		t.Fatalf("build manifest: %v", err)
	}
	fp := manifest.Fingerprint()
	if fp == "" || fp != manifest.Fingerprint() {
		t.Fatalf("fingerprint must be deterministic, got %q", fp)
	}

	var nilManifest *PublicationManifest
	if nilManifest.Fingerprint() != "" {
		t.Fatal("nil manifest must fingerprint as empty")
	}
}