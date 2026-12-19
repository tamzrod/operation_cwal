package v3

import (
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"testing"
)

// u07ReadAttemptBytes returns the durable bytes of an attempt record.
func u07ReadAttemptBytes(t *testing.T, basePath, attemptID string) []byte {
	t.Helper()
	data, err := os.ReadFile(filepath.Join(basePath, "attempts", attemptID+".json"))
	if err != nil {
		t.Fatalf("failed to read attempt record %s: %v", attemptID, err)
	}
	return data
}

// u07ListAttemptFiles returns the sorted names of durable attempt records.
func u07ListAttemptFiles(t *testing.T, basePath string) []string {
	t.Helper()
	entries, err := os.ReadDir(filepath.Join(basePath, "attempts"))
	if err != nil {
		if os.IsNotExist(err) {
			return nil
		}
		t.Fatalf("failed to read attempts directory: %v", err)
	}
	var names []string
	for _, entry := range entries {
		if !entry.IsDir() && strings.HasSuffix(entry.Name(), ".json") {
			names = append(names, entry.Name())
		}
	}
	return names
}

// u07Register is a bounded registration helper with fixed identity fields.
func u07Register(t *testing.T, ps *ProvenanceStore, attemptID, taskID, writerID, baseline string) (*AttemptProvenance, error) {
	t.Helper()
	return ps.RecordAttemptStart(
		attemptID, taskID, "V3-P001", 171,
		"tamzrod/operation_cwal", "v3-preparation", baseline,
		[]string{"runtime/v3/"}, "U07 test authority", writerID, "", "",
	)
}

// TestU07_FreshMatchingResumeStaleHeadChangedWriter covers the MT16 control
// set on the serialized store: fresh registration succeeds, a matching resume
// is idempotent without mutation, a stale HEAD baseline blocks explicitly and
// a changed writer for the same attempt identity blocks, both without
// mutating durable bytes.
func TestU07_FreshMatchingResumeStaleHeadChangedWriter(t *testing.T) {
	base := t.TempDir()
	ps := NewProvenanceStore(base)

	// MT16 fresh: registration succeeds and persists one IN_PROGRESS record.
	rec, err := u07Register(t, ps, "U07-F", "TASK-A", "writer-a", "sha-base")
	if err != nil {
		t.Fatalf("fresh registration failed: %v", err)
	}
	if rec.Status != "IN_PROGRESS" {
		t.Fatalf("fresh record status = %q, want IN_PROGRESS", rec.Status)
	}
	before := u07ReadAttemptBytes(t, base, "U07-F")

	// Matching resume: same identity returns the existing record unchanged.
	resumed, err := u07Register(t, ps, "U07-F", "TASK-A", "writer-a", "sha-base")
	if err != nil {
		t.Fatalf("matching resume failed: %v", err)
	}
	if resumed.AttemptID != "U07-F" || resumed.WriterID != "writer-a" {
		t.Fatalf("resume returned wrong identity: %+v", resumed)
	}
	if after := u07ReadAttemptBytes(t, base, "U07-F"); string(after) != string(before) {
		t.Fatalf("matching resume mutated durable bytes:\nbefore=%s\nafter=%s", before, after)
	}

	// Stale HEAD: a changed baseline blocks with the explicit reconciliation
	// requirement and never silently resumes as READY.
	if _, err := u07Register(t, ps, "U07-F", "TASK-A", "writer-a", "sha-new"); err == nil ||
		!strings.Contains(err.Error(), "stale baseline") {
		t.Fatalf("stale baseline must block explicitly, got err=%v", err)
	}

	// Changed writer: a conflicting writer for the same attempt identity is
	// rejected without mutation.
	if _, err := u07Register(t, ps, "U07-F", "TASK-A", "writer-x", "sha-base"); err == nil ||
		!strings.Contains(err.Error(), "conflicting identity") {
		t.Fatalf("changed writer must be rejected, got err=%v", err)
	}

	if after := u07ReadAttemptBytes(t, base, "U07-F"); string(after) != string(before) {
		t.Fatalf("blocked attempts mutated durable bytes:\nbefore=%s\nafter=%s", before, after)
	}
	if names := u07ListAttemptFiles(t, base); len(names) != 1 || names[0] != "U07-F.json" {
		t.Fatalf("blocked attempts wrote extra records: %v", names)
	}

	// The store serialization lock file is stable and never unlinked.
	if _, err := os.Stat(filepath.Join(base, attemptStoreLockName)); err != nil {
		t.Fatalf("store lock file missing after operations: %v", err)
	}
}

// TestU07_ParallelDirectAdmission races eight independent store instances with
// distinct attempt IDs for the same package/CURRENT against one durable store.
// Exactly one admission may register; every loser is explicitly blocked and
// leaves no mutation. A second parallel round against the settled store must
// be fully blocked with byte-identical durable state (compare blocked store
// bytes).
func TestU07_ParallelDirectAdmission(t *testing.T) {
	base := t.TempDir()

	const racers = 8
	type outcome struct {
		attemptID string
		err       error
	}
	results := make([]outcome, racers)

	start := make(chan struct{})
	var wg sync.WaitGroup
	for i := 0; i < racers; i++ {
		wg.Add(1)
		go func(i int) {
			defer wg.Done()
			// Each racer owns a separate store instance so the kernel, not
			// process-local state, decides contention.
			ps := NewProvenanceStore(base)
			attemptID := "U07-PAR-" + string(rune('A'+i))
			<-start
			err := u07RegisterQuiet(ps, attemptID, "TASK-A", "writer-"+string(rune('a'+i)), "sha-base")
			results[i] = outcome{attemptID: attemptID, err: err}
		}(i)
	}
	close(start)
	wg.Wait()

	var winners []outcome
	for _, res := range results {
		if res.err == nil {
			winners = append(winners, res)
			continue
		}
		// Losers are explicitly blocked: either the store lock was busy or
		// writer exclusion rejected the distinct attempt. No other outcome is
		// acceptable.
		if !errors.Is(res.err, ErrLockBusy) && !strings.Contains(res.err.Error(), "writer exclusion") {
			t.Fatalf("racer %s got non-blocking error: %v", res.attemptID, res.err)
		}
	}
	if len(winners) != 1 {
		t.Fatalf("exactly one admission must register, got %d winners: %+v", len(winners), results)
	}

	// Durable state holds exactly the winner's record.
	names := u07ListAttemptFiles(t, base)
	if len(names) != 1 || names[0] != winners[0].attemptID+".json" {
		t.Fatalf("durable store must hold only the winner's record, got %v", names)
	}
	snapshot := map[string]string{}
	for _, name := range names {
		data, err := os.ReadFile(filepath.Join(base, "attempts", name))
		if err != nil {
			t.Fatalf("failed to read %s: %v", name, err)
		}
		snapshot[name] = string(data)
	}

	// Second parallel round: every distinct attempt is blocked and the
	// durable bytes are unchanged (compare blocked store bytes).
	results2 := make([]outcome, racers)
	start2 := make(chan struct{})
	var wg2 sync.WaitGroup
	for i := 0; i < racers; i++ {
		wg2.Add(1)
		go func(i int) {
			defer wg2.Done()
			ps := NewProvenanceStore(base)
			attemptID := "U07-ROUND2-" + string(rune('A'+i))
			<-start2
			err := u07RegisterQuiet(ps, attemptID, "TASK-A", "writer2-"+string(rune('a'+i)), "sha-base")
			results2[i] = outcome{attemptID: attemptID, err: err}
		}(i)
	}
	close(start2)
	wg2.Wait()
	for _, res := range results2 {
		if res.err == nil {
			t.Fatalf("second-round racer %s must be blocked, got success", res.attemptID)
		}
		if !errors.Is(res.err, ErrLockBusy) && !strings.Contains(res.err.Error(), "writer exclusion") {
			t.Fatalf("second-round racer %s got non-blocking error: %v", res.attemptID, res.err)
		}
	}
	names2 := u07ListAttemptFiles(t, base)
	if len(names2) != 1 || names2[0] != winners[0].attemptID+".json" {
		t.Fatalf("second round mutated durable record set: %v", names2)
	}
	for name, want := range snapshot {
		got := u07ReadAttemptBytes(t, base, strings.TrimSuffix(name, ".json"))
		if string(got) != want {
			t.Fatalf("blocked second round mutated %s:\nbefore=%s\nafter=%s", name, want, got)
		}
	}
}

// u07RegisterQuiet is u07Register without the fatal helper, for racers.
func u07RegisterQuiet(ps *ProvenanceStore, attemptID, taskID, writerID, baseline string) error {
	_, err := ps.RecordAttemptStart(
		attemptID, taskID, "V3-P001", 171,
		"tamzrod/operation_cwal", "v3-preparation", baseline,
		[]string{"runtime/v3/"}, "U07 test authority", writerID, "", "",
	)
	return err
}

// TestU07_BusyStoreLockBlocksExplicitly holds the store serialization lock
// externally and proves both RecordAttemptStart and ReconcileAttempt block
// explicitly with ErrLockBusy and no mutation.
func TestU07_BusyStoreLockBlocksExplicitly(t *testing.T) {
	base := t.TempDir()
	ps := NewProvenanceStore(base)

	// Seed an active attempt so reconciliation has a target.
	if _, err := u07Register(t, ps, "U07-B", "TASK-A", "writer-a", "sha-base"); err != nil {
		t.Fatalf("seed registration failed: %v", err)
	}
	before := u07ReadAttemptBytes(t, base, "U07-B")

	release, err := ps.acquireStoreLock()
	if err != nil {
		t.Fatalf("failed to hold store lock for control: %v", err)
	}

	// A distinct store instance contends on the same durable lock file.
	ps2 := NewProvenanceStore(base)
	if _, err := u07Register(t, ps2, "U07-BLOCKED", "TASK-A", "writer-b", "sha-base"); !errors.Is(err, ErrLockBusy) {
		t.Fatalf("registration under held store lock must block with ErrLockBusy, got err=%v", err)
	}
	if _, err := ps2.ReconcileAttempt("U07-B", "sha-new", "control reason"); !errors.Is(err, ErrLockBusy) {
		t.Fatalf("reconciliation under held store lock must block with ErrLockBusy, got err=%v", err)
	}

	release()

	// After release the same operations succeed: no stale lock state. A
	// distinct CURRENT avoids writer exclusion so the control proves lock
	// release, not exclusion.
	if _, err := u07Register(t, ps2, "U07-AFTER", "TASK-C", "writer-b", "sha-base"); err != nil {
		t.Fatalf("registration after release failed: %v", err)
	}
	reconciled, err := ps2.ReconcileAttempt("U07-B", "sha-new", "control reason")
	if err != nil {
		t.Fatalf("reconciliation after release failed: %v", err)
	}
	if reconciled.BaselineSHA != "sha-new" || reconciled.ReconciliationNote != "control reason" {
		t.Fatalf("reconciliation did not apply: %+v", reconciled)
	}
	if after := u07ReadAttemptBytes(t, base, "U07-B"); string(after) == string(before) {
		t.Fatalf("reconciliation did not mutate the record")
	}
}

// TestU07_OwnedRegistrationValidatesOwnerBeforeWriting proves the owned path
// carried from initializer and continuation: a live owner registers, a nil or
// released owner is rejected with no mutation.
func TestU07_OwnedRegistrationValidatesOwnerBeforeWriting(t *testing.T) {
	base := t.TempDir()
	ps := NewProvenanceStore(base)

	owner, err := AcquireInvocationOwnership(base)
	if err != nil {
		t.Fatalf("failed to acquire invocation ownership: %v", err)
	}

	// Live owner: registration succeeds under ownership.
	rec, err := ps.RecordAttemptStartUnderOwnership(
		owner, "U07-OWN", "TASK-A", "V3-P001", 171,
		"tamzrod/operation_cwal", "v3-preparation", "sha-base",
		[]string{"runtime/v3/"}, "U07 test authority", "writer-a", "", "",
	)
	if err != nil {
		t.Fatalf("owned registration under live owner failed: %v", err)
	}
	if rec.Status != "IN_PROGRESS" {
		t.Fatalf("owned record status = %q, want IN_PROGRESS", rec.Status)
	}
	before := u07ReadAttemptBytes(t, base, "U07-OWN")

	// Released owner: rejected explicitly with no mutation.
	if err := owner.Release(); err != nil {
		t.Fatalf("failed to release owner: %v", err)
	}
	if _, err := ps.RecordAttemptStartUnderOwnership(
		owner, "U07-OWN2", "TASK-A", "V3-P001", 171,
		"tamzrod/operation_cwal", "v3-preparation", "sha-base",
		[]string{"runtime/v3/"}, "U07 test authority", "writer-a", "", "",
	); err == nil || !strings.Contains(err.Error(), "live invocation owner") {
		t.Fatalf("released owner must be rejected, got err=%v", err)
	}

	// Nil owner: rejected explicitly with no mutation.
	if _, err := ps.RecordAttemptStartUnderOwnership(
		nil, "U07-OWN3", "TASK-A", "V3-P001", 171,
		"tamzrod/operation_cwal", "v3-preparation", "sha-base",
		[]string{"runtime/v3/"}, "U07 test authority", "writer-a", "", "",
	); err == nil || !strings.Contains(err.Error(), "live invocation owner") {
		t.Fatalf("nil owner must be rejected, got err=%v", err)
	}

	if names := u07ListAttemptFiles(t, base); len(names) != 1 || names[0] != "U07-OWN.json" {
		t.Fatalf("rejected owned registrations wrote records: %v", names)
	}
	if after := u07ReadAttemptBytes(t, base, "U07-OWN"); string(after) != string(before) {
		t.Fatalf("rejected owned registrations mutated durable bytes")
	}
}

// TestU07_ContinuationCarriesOwner proves the continuation context carries the
// invocation owner into registration: an owned context registers under
// ownership, a released owner blocks explicitly, and a nil-owner context still
// admits directly through the serialized store.
func TestU07_ContinuationCarriesOwner(t *testing.T) {
	base := t.TempDir()
	ps := NewProvenanceStore(base)
	bc := NewBoundedContinuation(ps, nil)

	owner, err := AcquireInvocationOwnership(base)
	if err != nil {
		t.Fatalf("failed to acquire invocation ownership: %v", err)
	}

	ownedCtx := &ContinuationContext{
		TaskID:      "TASK-A",
		AttemptID:   "U07-CONT-OWN",
		PackageID:   "V3-P001",
		Checkpoint:  171,
		Repository:  "tamzrod/operation_cwal",
		Branch:      "v3-preparation",
		BaselineSHA: "sha-base",
		Scope:       []string{"runtime/v3/"},
		Authority:   "U07 test authority",
		WriterID:    "writer-a",
		Ownership:   owner,
	}
	if _, err := bc.StartContinuation(t.Context(), ownedCtx, base); err != nil {
		t.Fatalf("owned continuation failed: %v", err)
	}

	// Released owner through the same context blocks explicitly.
	if err := owner.Release(); err != nil {
		t.Fatalf("failed to release owner: %v", err)
	}
	releasedCtx := &ContinuationContext{
		TaskID:      "TASK-A",
		AttemptID:   "U07-CONT-REL",
		PackageID:   "V3-P001",
		Checkpoint:  171,
		Repository:  "tamzrod/operation_cwal",
		Branch:      "v3-preparation",
		BaselineSHA: "sha-base",
		Scope:       []string{"runtime/v3/"},
		Authority:   "U07 test authority",
		WriterID:    "writer-a",
		Ownership:   owner,
	}
	if _, err := bc.StartContinuation(t.Context(), releasedCtx, base); err == nil ||
		!strings.Contains(err.Error(), "live invocation owner") {
		t.Fatalf("released owner through continuation must block, got err=%v", err)
	}

	// Nil-owner context admits directly under the serialized store. Note the
	// distinct task ID: writer exclusion holds for the same package/CURRENT.
	directCtx := &ContinuationContext{
		TaskID:      "TASK-B",
		AttemptID:   "U07-CONT-DIRECT",
		PackageID:   "V3-P001",
		Checkpoint:  171,
		Repository:  "tamzrod/operation_cwal",
		Branch:      "v3-preparation",
		BaselineSHA: "sha-base",
		Scope:       []string{"runtime/v3/"},
		Authority:   "U07 test authority",
		WriterID:    "writer-b",
	}
	if _, err := bc.StartContinuation(t.Context(), directCtx, base); err != nil {
		t.Fatalf("direct continuation failed: %v", err)
	}

	var records []string
	for _, name := range u07ListAttemptFiles(t, base) {
		records = append(records, name)
	}
	if len(records) != 2 {
		t.Fatalf("expected owned and direct records only, got %v", records)
	}
	// The owned record is durable JSON with the carried identity.
	data := u07ReadAttemptBytes(t, base, "U07-CONT-OWN")
	var parsed AttemptProvenance
	if err := json.Unmarshal(data, &parsed); err != nil {
		t.Fatalf("owned continuation record is not valid JSON: %v", err)
	}
	if parsed.AttemptID != "U07-CONT-OWN" || parsed.WriterID != "writer-a" {
		t.Fatalf("owned continuation record identity mismatch: %+v", parsed)
	}
}