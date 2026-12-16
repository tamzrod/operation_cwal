package v3

import (
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

// U09 transition controls: owned read/compare/replace of the publication
// identity record. Legal forward edges survive reload; stale regression,
// changed tuple, corrupt data and failed persistence preserve the earlier
// proof without mutation. The legacy read path is preserved and no new claim
// path is introduced (consumption remains ConsumePublicationIdentity's job).

const u09Key = "CP145/U09-TASK"

const (
	u09ParentSHA   = "aaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaa"
	u09LocalSHA    = "bbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbb"
	u09RemoteSHA   = "cccccccccccccccccccccccccccccccccccccccc"
	u09ManifestFP  = "0123456789abcdef0123456789abcdef0123456789abcdef0123456789abcdef"
	u09PackageID   = "test-package"
	u09TaskID      = "U09-TASK"
	u09Checkpoint  = 145
)

var u09PublishedAt = time.Date(2026, 12, 16, 12, 0, 0, 0, time.UTC)

func u09PendingRecord() *PublicationIdentityRecord {
	return &PublicationIdentityRecord{
		TransitionKey:       u09Key,
		PackageID:           u09PackageID,
		CheckpointNumber:    u09Checkpoint,
		TaskID:              u09TaskID,
		ParentSHA:           u09ParentSHA,
		ManifestFingerprint: u09ManifestFP,
		PublishedAt:         u09PublishedAt,
		Phase:               PublicationPhasePending,
	}
}

func u09Expectation() PublicationIdentityExpectation {
	return PublicationIdentityExpectation{
		ExpectedPhase:       PublicationPhasePending,
		PackageID:           u09PackageID,
		CheckpointNumber:    u09Checkpoint,
		TaskID:              u09TaskID,
		ParentSHA:           u09ParentSHA,
		ManifestFingerprint: u09ManifestFP,
	}
}

func u09RecordPath(t *testing.T, root string) string {
	t.Helper()
	path, err := publicationIdentityPath(root, u09Key)
	if err != nil {
		t.Fatalf("record path: %v", err)
	}
	return path
}

func u09ReadBytes(t *testing.T, root string) []byte {
	t.Helper()
	content, err := os.ReadFile(u09RecordPath(t, root))
	if err != nil {
		t.Fatalf("read durable record: %v", err)
	}
	return content
}

func u09AcquireOwner(t *testing.T, root string) *InvocationOwnership {
	t.Helper()
	owner, err := AcquireInvocationOwnership(root)
	if err != nil {
		t.Fatalf("acquire invocation ownership: %v", err)
	}
	t.Cleanup(func() { _ = owner.Release() })
	return owner
}

func u09PersistPending(t *testing.T, root string) {
	t.Helper()
	if err := PersistPublicationIdentity(root, u09PendingRecord()); err != nil {
		t.Fatalf("persist pending record: %v", err)
	}
}

// TestU09TransitionForwardEdgesSurviveReload proves the two legal forward
// durability edges (PENDING→COMMITTED and COMMITTED→PUBLISHED) each survive a
// reload from disk with the immutable identity, fixed publication time and
// legacy read path unchanged.
func TestU09TransitionForwardEdgesSurviveReload(t *testing.T) {
	root, _ := mt07FixtureRepo(t)
	u09PersistPending(t, root)
	owner := u09AcquireOwner(t, root)

	committed, err := TransitionPublicationIdentity(owner, root, u09Key, u09Expectation(),
		func(record *PublicationIdentityRecord) error {
			record.Phase = PublicationPhaseCommitted
			record.LocalCommitSHA = u09LocalSHA
			return nil
		})
	if err != nil {
		t.Fatalf("PENDING->COMMITTED transition: %v", err)
	}
	if committed.Phase != PublicationPhaseCommitted || committed.LocalCommitSHA != u09LocalSHA {
		t.Fatalf("committed transition not applied: %+v", committed)
	}

	reloaded, err := LoadPublicationIdentity(root, u09Key)
	if err != nil {
		t.Fatalf("reload after commit edge: %v", err)
	}
	if reloaded.Phase != PublicationPhaseCommitted || reloaded.LocalCommitSHA != u09LocalSHA ||
		reloaded.RemoteSHA != "" || reloaded.ParentSHA != u09ParentSHA ||
		reloaded.PackageID != u09PackageID || reloaded.CheckpointNumber != u09Checkpoint ||
		reloaded.TaskID != u09TaskID || reloaded.ManifestFingerprint != u09ManifestFP ||
		!reloaded.PublishedAt.Equal(u09PublishedAt) {
		t.Fatalf("committed edge did not survive reload: %+v", reloaded)
	}

	published, err := TransitionPublicationIdentity(owner, root, u09Key,
		PublicationIdentityExpectation{
			ExpectedPhase:       PublicationPhaseCommitted,
			PackageID:           u09PackageID,
			CheckpointNumber:    u09Checkpoint,
			TaskID:              u09TaskID,
			ParentSHA:           u09ParentSHA,
			ManifestFingerprint: u09ManifestFP,
		},
		func(record *PublicationIdentityRecord) error {
			record.Phase = PublicationPhasePublished
			record.RemoteSHA = u09RemoteSHA
			return nil
		})
	if err != nil {
		t.Fatalf("COMMITTED->PUBLISHED transition: %v", err)
	}
	if published.Phase != PublicationPhasePublished || published.RemoteSHA != u09RemoteSHA {
		t.Fatalf("published transition not applied: %+v", published)
	}

	reloaded, err = LoadPublicationIdentity(root, u09Key)
	if err != nil {
		t.Fatalf("reload after publish edge: %v", err)
	}
	if reloaded.Phase != PublicationPhasePublished || reloaded.ParentSHA != u09ParentSHA ||
		reloaded.LocalCommitSHA != u09LocalSHA || reloaded.RemoteSHA != u09RemoteSHA ||
		!reloaded.PublishedAt.Equal(u09PublishedAt) {
		t.Fatalf("published edge did not survive reload: %+v", reloaded)
	}

	// The legacy write path still round-trips the transitioned record: callers
	// keep working until their migration.
	if err := PersistPublicationIdentity(root, reloaded); err != nil {
		t.Fatalf("legacy persist of transitioned record: %v", err)
	}
	again, err := LoadPublicationIdentity(root, u09Key)
	if err != nil || again.Phase != PublicationPhasePublished {
		t.Fatalf("legacy round-trip after transition: %+v err=%v", again, err)
	}
}

// TestU09TransitionStaleRegressionPreservesProof proves a phase mismatch, a
// backward edge and a same-phase no-op each block explicitly with the durable
// bytes preserved.
func TestU09TransitionStaleRegressionPreservesProof(t *testing.T) {
	root, _ := mt07FixtureRepo(t)
	u09PersistPending(t, root)
	owner := u09AcquireOwner(t, root)

	if _, err := TransitionPublicationIdentity(owner, root, u09Key, u09Expectation(),
		func(record *PublicationIdentityRecord) error {
			record.Phase = PublicationPhaseCommitted
			record.LocalCommitSHA = u09LocalSHA
			return nil
		}); err != nil {
		t.Fatalf("advance to committed: %v", err)
	}
	before := u09ReadBytes(t, root)

	// Stale expectation: durable is COMMITTED but the transition expects PENDING.
	if _, err := TransitionPublicationIdentity(owner, root, u09Key, u09Expectation(),
		func(record *PublicationIdentityRecord) error {
			record.Phase = PublicationPhasePublished
			record.RemoteSHA = u09RemoteSHA
			return nil
		}); err == nil || !strings.Contains(err.Error(), "phase mismatch") {
		t.Fatalf("stale phase expectation must block, got %v", err)
	}

	// Backward edge: COMMITTED back to PENDING.
	if _, err := TransitionPublicationIdentity(owner, root, u09Key,
		PublicationIdentityExpectation{
			ExpectedPhase:       PublicationPhaseCommitted,
			PackageID:           u09PackageID,
			CheckpointNumber:    u09Checkpoint,
			TaskID:              u09TaskID,
			ParentSHA:           u09ParentSHA,
			ManifestFingerprint: u09ManifestFP,
		},
		func(record *PublicationIdentityRecord) error {
			record.Phase = PublicationPhasePending
			record.LocalCommitSHA = ""
			return nil
		}); err == nil || !strings.Contains(err.Error(), "not a legal forward edge") {
		t.Fatalf("backward edge must block, got %v", err)
	}

	// Same-phase no-op: COMMITTED to COMMITTED.
	if _, err := TransitionPublicationIdentity(owner, root, u09Key,
		PublicationIdentityExpectation{
			ExpectedPhase:       PublicationPhaseCommitted,
			PackageID:           u09PackageID,
			CheckpointNumber:    u09Checkpoint,
			TaskID:              u09TaskID,
			ParentSHA:           u09ParentSHA,
			ManifestFingerprint: u09ManifestFP,
		},
		func(record *PublicationIdentityRecord) error {
			record.Phase = PublicationPhaseCommitted
			return nil
		}); err == nil || !strings.Contains(err.Error(), "not a legal forward edge") {
		t.Fatalf("same-phase no-op must block, got %v", err)
	}

	after := u09ReadBytes(t, root)
	if string(before) != string(after) {
		t.Fatal("stale regression attempts must preserve the durable bytes exactly")
	}

	// A legacy full record carries every identity: it has no forward edge.
	legacyRoot, _ := mt07FixtureRepo(t)
	legacy := &PublicationIdentityRecord{
		TransitionKey:       u09Key,
		PackageID:           u09PackageID,
		CheckpointNumber:    u09Checkpoint,
		TaskID:              u09TaskID,
		ParentSHA:           u09ParentSHA,
		LocalCommitSHA:      u09LocalSHA,
		RemoteSHA:           u09RemoteSHA,
		ManifestFingerprint: u09ManifestFP,
		PublishedAt:         u09PublishedAt,
	}
	if err := PersistPublicationIdentity(legacyRoot, legacy); err != nil {
		t.Fatalf("persist legacy record: %v", err)
	}
	legacyOwner := u09AcquireOwner(t, legacyRoot)
	beforeLegacy := u09ReadBytes(t, legacyRoot)
	if _, err := TransitionPublicationIdentity(legacyOwner, legacyRoot, u09Key,
		PublicationIdentityExpectation{
			ExpectedPhase:       "",
			PackageID:           u09PackageID,
			CheckpointNumber:    u09Checkpoint,
			TaskID:              u09TaskID,
			ParentSHA:           u09ParentSHA,
			ManifestFingerprint: u09ManifestFP,
		},
		func(record *PublicationIdentityRecord) error {
			record.Phase = PublicationPhasePublished
			return nil
		}); err == nil || !strings.Contains(err.Error(), "not a legal forward edge") {
		t.Fatalf("legacy full record must have no forward edge, got %v", err)
	}
	if string(beforeLegacy) != string(u09ReadBytes(t, legacyRoot)) {
		t.Fatal("legacy record must be preserved without mutation")
	}
}

// TestU09TransitionChangedTuplePreservesProof proves a changed immutable
// identity tuple — in the expectation or inside the change — blocks with the
// durable bytes preserved.
func TestU09TransitionChangedTuplePreservesProof(t *testing.T) {
	root, _ := mt07FixtureRepo(t)
	u09PersistPending(t, root)
	owner := u09AcquireOwner(t, root)
	before := u09ReadBytes(t, root)

	mutations := []struct {
		name  string
		tweak func(*PublicationIdentityExpectation)
	}{
		{"package", func(e *PublicationIdentityExpectation) { e.PackageID = "other-package" }},
		{"checkpoint", func(e *PublicationIdentityExpectation) { e.CheckpointNumber = u09Checkpoint + 1 }},
		{"task", func(e *PublicationIdentityExpectation) { e.TaskID = "OTHER-TASK" }},
		{"parent", func(e *PublicationIdentityExpectation) { e.ParentSHA = u09LocalSHA }},
		{"manifest", func(e *PublicationIdentityExpectation) { e.ManifestFingerprint = strings.Repeat("ab", 32) }},
	}
	for _, m := range mutations {
		expectation := u09Expectation()
		m.tweak(&expectation)
		if _, err := TransitionPublicationIdentity(owner, root, u09Key, expectation,
			func(record *PublicationIdentityRecord) error {
				record.Phase = PublicationPhaseCommitted
				record.LocalCommitSHA = u09LocalSHA
				return nil
			}); err == nil || !strings.Contains(err.Error(), "immutable identity mismatch") {
			t.Fatalf("changed %s tuple must block, got %v", m.name, err)
		}
	}

	// The change itself may not alter the immutable identity.
	if _, err := TransitionPublicationIdentity(owner, root, u09Key, u09Expectation(),
		func(record *PublicationIdentityRecord) error {
			record.Phase = PublicationPhaseCommitted
			record.LocalCommitSHA = u09LocalSHA
			record.TaskID = "OTHER-TASK"
			return nil
		}); err == nil || !strings.Contains(err.Error(), "immutable identity") {
		t.Fatalf("change altering immutable identity must block, got %v", err)
	}

	after := u09ReadBytes(t, root)
	if string(before) != string(after) {
		t.Fatal("changed-tuple attempts must preserve the durable bytes exactly")
	}
}

// TestU09TransitionCorruptDataPreservesProof proves malformed and invalid
// durable data fail closed with the bytes preserved.
func TestU09TransitionCorruptDataPreservesProof(t *testing.T) {
	root, _ := mt07FixtureRepo(t)
	u09PersistPending(t, root)
	owner := u09AcquireOwner(t, root)

	// Malformed JSON: explicit error, no mutation.
	if err := os.WriteFile(u09RecordPath(t, root), []byte("{not json"), 0o644); err != nil {
		t.Fatalf("inject malformed record: %v", err)
	}
	before := u09ReadBytes(t, root)
	if _, err := TransitionPublicationIdentity(owner, root, u09Key, u09Expectation(),
		func(record *PublicationIdentityRecord) error {
			record.Phase = PublicationPhaseCommitted
			record.LocalCommitSHA = u09LocalSHA
			return nil
		}); err == nil || !strings.Contains(err.Error(), "malformed") {
		t.Fatalf("malformed record must fail closed, got %v", err)
	}
	if string(before) != string(u09ReadBytes(t, root)) {
		t.Fatal("malformed record bytes must be preserved")
	}

	// Well-formed but invalid durable data (PENDING carrying a commit identity):
	// written directly past the persist validation, then rejected before any
	// mutation.
	u09PersistPending(t, root)
	invalid := u09PendingRecord()
	invalid.LocalCommitSHA = u09LocalSHA
	content, err := json.MarshalIndent(invalid, "", "  ")
	if err != nil {
		t.Fatalf("encode invalid record: %v", err)
	}
	if err := os.WriteFile(u09RecordPath(t, root), append(content, '\n'), 0o644); err != nil {
		t.Fatalf("inject invalid record: %v", err)
	}
	before = u09ReadBytes(t, root)
	if _, err := TransitionPublicationIdentity(owner, root, u09Key, u09Expectation(),
		func(record *PublicationIdentityRecord) error {
			record.Phase = PublicationPhaseCommitted
			return nil
		}); err == nil || !strings.Contains(err.Error(), "invalid") {
		t.Fatalf("invalid durable record must fail closed, got %v", err)
	}
	if string(before) != string(u09ReadBytes(t, root)) {
		t.Fatal("invalid record bytes must be preserved")
	}
}

// TestU09TransitionPersistenceFailurePreservesProof proves a failed durable
// replacement stops explicitly with the last valid record intact and no
// temporary sibling left behind; restoring the directory lets the transition
// succeed.
func TestU09TransitionPersistenceFailurePreservesProof(t *testing.T) {
	root, _ := mt07FixtureRepo(t)
	u09PersistPending(t, root)
	owner := u09AcquireOwner(t, root)

	if _, err := TransitionPublicationIdentity(owner, root, u09Key, u09Expectation(),
		func(record *PublicationIdentityRecord) error {
			record.Phase = PublicationPhaseCommitted
			record.LocalCommitSHA = u09LocalSHA
			return nil
		}); err != nil {
		t.Fatalf("advance to committed: %v", err)
	}
	before := u09ReadBytes(t, root)

	dir := filepath.Dir(u09RecordPath(t, root))
	if err := os.Chmod(dir, 0o555); err != nil {
		t.Fatalf("inject persistence fault: %v", err)
	}
	_, err := TransitionPublicationIdentity(owner, root, u09Key,
		PublicationIdentityExpectation{
			ExpectedPhase:       PublicationPhaseCommitted,
			PackageID:           u09PackageID,
			CheckpointNumber:    u09Checkpoint,
			TaskID:              u09TaskID,
			ParentSHA:           u09ParentSHA,
			ManifestFingerprint: u09ManifestFP,
		},
		func(record *PublicationIdentityRecord) error {
			record.Phase = PublicationPhasePublished
			record.RemoteSHA = u09RemoteSHA
			return nil
		})
	os.Chmod(dir, 0o755)
	if err == nil || !strings.Contains(err.Error(), "failed to prepare publication identity replacement") {
		t.Fatalf("failed persistence must stop explicitly, got %v", err)
	}
	if string(before) != string(u09ReadBytes(t, root)) {
		t.Fatal("failed persistence must preserve the last valid record")
	}
	if siblings := u05TempSiblings(t, dir, filepath.Base(u09RecordPath(t, root))); len(siblings) != 0 {
		t.Fatalf("failed persistence must leave no temporary sibling, got %v", siblings)
	}

	// Positive control: with the directory writable again the same transition
	// succeeds and survives reload.
	if _, err := TransitionPublicationIdentity(owner, root, u09Key,
		PublicationIdentityExpectation{
			ExpectedPhase:       PublicationPhaseCommitted,
			PackageID:           u09PackageID,
			CheckpointNumber:    u09Checkpoint,
			TaskID:              u09TaskID,
			ParentSHA:           u09ParentSHA,
			ManifestFingerprint: u09ManifestFP,
		},
		func(record *PublicationIdentityRecord) error {
			record.Phase = PublicationPhasePublished
			record.RemoteSHA = u09RemoteSHA
			return nil
		}); err != nil {
		t.Fatalf("transition after restored directory: %v", err)
	}
	reloaded, err := LoadPublicationIdentity(root, u09Key)
	if err != nil || reloaded.Phase != PublicationPhasePublished || reloaded.RemoteSHA != u09RemoteSHA {
		t.Fatalf("restored transition did not survive reload: %+v err=%v", reloaded, err)
	}
}

// TestU09TransitionRequiresLiveOwner proves the owned gate: nil and released
// owners are rejected with no mutation, and a live owner succeeds.
func TestU09TransitionRequiresLiveOwner(t *testing.T) {
	root, _ := mt07FixtureRepo(t)
	u09PersistPending(t, root)
	before := u09ReadBytes(t, root)

	change := func(record *PublicationIdentityRecord) error {
		record.Phase = PublicationPhaseCommitted
		record.LocalCommitSHA = u09LocalSHA
		return nil
	}

	if _, err := TransitionPublicationIdentity(nil, root, u09Key, u09Expectation(), change); err == nil ||
		!strings.Contains(err.Error(), "live invocation owner") {
		t.Fatalf("nil owner must be rejected, got %v", err)
	}

	released, err := AcquireInvocationOwnership(root)
	if err != nil {
		t.Fatalf("acquire ownership: %v", err)
	}
	if err := released.Release(); err != nil {
		t.Fatalf("release ownership: %v", err)
	}
	if _, err := TransitionPublicationIdentity(released, root, u09Key, u09Expectation(), change); err == nil ||
		!strings.Contains(err.Error(), "live invocation owner") {
		t.Fatalf("released owner must be rejected, got %v", err)
	}

	if string(before) != string(u09ReadBytes(t, root)) {
		t.Fatal("rejected ownership attempts must preserve the durable bytes")
	}

	owner := u09AcquireOwner(t, root)
	if _, err := TransitionPublicationIdentity(owner, root, u09Key, u09Expectation(), change); err != nil {
		t.Fatalf("live owner transition: %v", err)
	}
}

// TestU09TransitionMissingRecordFailsClosed proves a missing record, a blank
// key and a nil change each fail closed without creating any durable record.
func TestU09TransitionMissingRecordFailsClosed(t *testing.T) {
	root, _ := mt07FixtureRepo(t)
	owner := u09AcquireOwner(t, root)

	if _, err := TransitionPublicationIdentity(owner, root, u09Key, u09Expectation(),
		func(record *PublicationIdentityRecord) error {
			record.Phase = PublicationPhaseCommitted
			return nil
		}); err == nil || !strings.Contains(err.Error(), "no publication identity recorded") {
		t.Fatalf("missing record must fail closed, got %v", err)
	}
	if _, err := os.Stat(u09RecordPath(t, root)); !os.IsNotExist(err) {
		t.Fatalf("failed transition must not create a durable record: %v", err)
	}

	if _, err := TransitionPublicationIdentity(owner, root, "  ", u09Expectation(),
		func(record *PublicationIdentityRecord) error { return nil }); err == nil ||
		!strings.Contains(err.Error(), "cannot be blank") {
		t.Fatalf("blank key must fail closed, got %v", err)
	}
	if _, err := TransitionPublicationIdentity(owner, root, u09Key, u09Expectation(), nil); err == nil ||
		!strings.Contains(err.Error(), "one permitted change") {
		t.Fatalf("nil change must fail closed, got %v", err)
	}
}