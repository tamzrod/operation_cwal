package v3

// L05 finalization guards (V3-ROAD-002-L05-ATTEMPT-1): attempt finalization
// must preserve failure history, prohibit replay of terminal transitions and
// never persist a stale caller snapshot over evidence recorded after the
// caller loaded its copy. Matched controls pin both the corrected behavior
// and the unchanged happy path.

import (
	"os"
	"strings"
	"testing"
)

func l05Register(t *testing.T, ps *ProvenanceStore, attemptID string) *AttemptProvenance {
	t.Helper()
	p, err := ps.RecordAttemptStart(
		attemptID,
		"V3-P001-RECURSIVE-LEARNING",
		"V3-P001",
		200,
		"tamzrod/operation_cwal",
		"v3-preparation",
		"d6eb0736ba09df7e0f34b6ef7f253f1520f0b189",
		[]string{"runtime/v3/"},
		"ARMED_AUTONOMOUS",
		"writer-l05",
		"session-l05",
		"model-l05",
	)
	if err != nil {
		t.Fatalf("RecordAttemptStart() failed: %v", err)
	}
	return p
}

func l05ReadBytes(t *testing.T, ps *ProvenanceStore, attemptID string) string {
	t.Helper()
	data, err := os.ReadFile(ps.provenancePath(attemptID))
	if err != nil {
		t.Fatalf("failed to read durable record: %v", err)
	}
	return string(data)
}

// TestProvenanceStore_FinalizationTerminalImmutable pins L05-F1: terminal
// statuses are immutable. A FAILED attempt cannot be replayed as COMPLETED
// (which would corrupt the terminal record and overwrite failure history), a
// COMPLETED attempt cannot be overwritten as FAILED, and an ABANDONED attempt
// cannot be replayed either. Every rejected transition leaves the durable
// record byte-identical. The positive control pins the unchanged happy path:
// an IN_PROGRESS attempt finalizes exactly once.
func TestProvenanceStore_FinalizationTerminalImmutable(t *testing.T) {
	// Control A: FAILED -> COMPLETED replay is blocked; failure history preserved.
	baseA := t.TempDir()
	psA := NewProvenanceStore(baseA)
	recA := l05Register(t, psA, "L05-GUARD-A")
	if err := psA.MarkAttemptFailed(recA, "first failure reason"); err != nil {
		t.Fatalf("initial MarkAttemptFailed() failed: %v", err)
	}
	beforeA := l05ReadBytes(t, psA, "L05-GUARD-A")
	err := psA.MarkAttemptComplete(recA)
	if err == nil || !strings.Contains(err.Error(), "not IN_PROGRESS") {
		t.Fatalf("FAILED->COMPLETED replay must be rejected with a not-IN_PROGRESS error, got err=%v", err)
	}
	if afterA := l05ReadBytes(t, psA, "L05-GUARD-A"); afterA != beforeA {
		t.Fatalf("rejected terminal replay mutated durable bytes:\nbefore=%s\nafter=%s", beforeA, afterA)
	}
	loadedA, err := psA.LoadAttemptProvenance("L05-GUARD-A")
	if err != nil {
		t.Fatalf("LoadAttemptProvenance() failed: %v", err)
	}
	if loadedA.Status != "FAILED" || loadedA.FailureReason != "first failure reason" {
		t.Fatalf("failure history not preserved: status=%q reason=%q", loadedA.Status, loadedA.FailureReason)
	}

	// Control B: COMPLETED -> FAILED overwrite is blocked.
	baseB := t.TempDir()
	psB := NewProvenanceStore(baseB)
	recB := l05Register(t, psB, "L05-GUARD-B")
	if err := psB.MarkAttemptComplete(recB); err != nil {
		t.Fatalf("initial MarkAttemptComplete() failed: %v", err)
	}
	beforeB := l05ReadBytes(t, psB, "L05-GUARD-B")
	err = psB.MarkAttemptFailed(recB, "late failure after success")
	if err == nil || !strings.Contains(err.Error(), "not IN_PROGRESS") {
		t.Fatalf("COMPLETED->FAILED overwrite must be rejected with a not-IN_PROGRESS error, got err=%v", err)
	}
	if afterB := l05ReadBytes(t, psB, "L05-GUARD-B"); afterB != beforeB {
		t.Fatalf("rejected terminal overwrite mutated durable bytes:\nbefore=%s\nafter=%s", beforeB, afterB)
	}

	// Control C: ABANDONED -> COMPLETED replay is blocked.
	baseC := t.TempDir()
	psC := NewProvenanceStore(baseC)
	recC := l05Register(t, psC, "L05-GUARD-C")
	if err := psC.MarkAttemptAbandoned(recC, "superseded"); err != nil {
		t.Fatalf("initial MarkAttemptAbandoned() failed: %v", err)
	}
	err = psC.MarkAttemptComplete(recC)
	if err == nil || !strings.Contains(err.Error(), "not IN_PROGRESS") {
		t.Fatalf("ABANDONED->COMPLETED replay must be rejected with a not-IN_PROGRESS error, got err=%v", err)
	}

	// Positive control: an IN_PROGRESS attempt finalizes exactly once and the
	// caller's record mirrors the durable state.
	baseD := t.TempDir()
	psD := NewProvenanceStore(baseD)
	recD := l05Register(t, psD, "L05-GUARD-D")
	if err := psD.MarkAttemptComplete(recD); err != nil {
		t.Fatalf("MarkAttemptComplete() on IN_PROGRESS failed: %v", err)
	}
	if recD.Status != "COMPLETED" {
		t.Fatalf("caller record not mirrored: status=%q", recD.Status)
	}
	loadedD, err := psD.LoadAttemptProvenance("L05-GUARD-D")
	if err != nil {
		t.Fatalf("LoadAttemptProvenance() failed: %v", err)
	}
	if loadedD.Status != "COMPLETED" {
		t.Fatalf("durable status mismatch: %q", loadedD.Status)
	}
}

// TestProvenanceStore_FinalizationReloadsDurable pins L05-F2: finalization
// reloads the durable record under the store lock, so a stale caller snapshot
// can never erase evidence persisted after the load (execution claim). The
// matched control pins the unchanged path: finalization without a prior claim
// still succeeds.
func TestProvenanceStore_FinalizationReloadsDurable(t *testing.T) {
	// Corrected behavior: claim persisted after the caller loaded its copy;
	// finalization from the stale copy must preserve the claim evidence.
	base := t.TempDir()
	ps := NewProvenanceStore(base)
	l05Register(t, ps, "L05-RELOAD")
	staleCopy, err := ps.LoadAttemptProvenance("L05-RELOAD")
	if err != nil {
		t.Fatalf("stale load failed: %v", err)
	}
	claimer, err := ps.LoadAttemptProvenance("L05-RELOAD")
	if err != nil {
		t.Fatalf("claimer load failed: %v", err)
	}
	if err := ps.RecordExecutionClaim(claimer); err != nil {
		t.Fatalf("RecordExecutionClaim() failed: %v", err)
	}
	if err := ps.MarkAttemptComplete(staleCopy); err != nil {
		t.Fatalf("MarkAttemptComplete() from stale copy failed: %v", err)
	}
	loaded, err := ps.LoadAttemptProvenance("L05-RELOAD")
	if err != nil {
		t.Fatalf("LoadAttemptProvenance() failed: %v", err)
	}
	if loaded.Status != "COMPLETED" {
		t.Fatalf("durable status mismatch: %q", loaded.Status)
	}
	if loaded.ExecutionClaimedAt.IsZero() {
		t.Fatal("execution claim evidence lost by stale-snapshot finalization")
	}
	if staleCopy.ExecutionClaimedAt.IsZero() {
		t.Fatal("caller record not mirrored with durable claim evidence")
	}

	// Matched control: finalization without a prior claim succeeds unchanged.
	base2 := t.TempDir()
	ps2 := NewProvenanceStore(base2)
	rec2 := l05Register(t, ps2, "L05-RELOAD-CONTROL")
	if err := ps2.MarkAttemptFailed(rec2, "plain failure"); err != nil {
		t.Fatalf("MarkAttemptFailed() without prior claim failed: %v", err)
	}
	loaded2, err := ps2.LoadAttemptProvenance("L05-RELOAD-CONTROL")
	if err != nil {
		t.Fatalf("LoadAttemptProvenance() failed: %v", err)
	}
	if loaded2.Status != "FAILED" || loaded2.FailureReason != "plain failure" {
		t.Fatalf("control finalization mismatch: status=%q reason=%q", loaded2.Status, loaded2.FailureReason)
	}
}

// TestProvenanceStore_FinalizationRequiresRegisteredAttempt pins that
// finalization never conjures a record into existence: an unregistered
// in-memory record is rejected with no mutation and no durable file created.
func TestProvenanceStore_FinalizationRequiresRegisteredAttempt(t *testing.T) {
	base := t.TempDir()
	ps := NewProvenanceStore(base)
	unregistered := &AttemptProvenance{
		AttemptID:   "L05-UNREGISTERED",
		TaskID:      "V3-P001-RECURSIVE-LEARNING",
		PackageID:   "V3-P001",
		Checkpoint:  200,
		BaselineSHA: "d6eb0736ba09df7e0f34b6ef7f253f1520f0b189",
		WriterID:    "writer-l05",
		Status:      "IN_PROGRESS",
	}
	err := ps.MarkAttemptComplete(unregistered)
	if err == nil || !strings.Contains(err.Error(), "requires a registered attempt") {
		t.Fatalf("finalization of an unregistered record must be rejected, got err=%v", err)
	}
	if _, statErr := os.Stat(ps.provenancePath("L05-UNREGISTERED")); !os.IsNotExist(statErr) {
		t.Fatal("rejected finalization created a durable record")
	}
}