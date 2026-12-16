package v3

import (
	"errors"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"testing"
)

// u08Register is a bounded registration helper with fixed identity fields.
func u08Register(t *testing.T, ps *ProvenanceStore, attemptID, writerID string) (*AttemptProvenance, error) {
	t.Helper()
	return ps.RecordAttemptStart(
		attemptID, "TASK-A", "V3-P001", 171,
		"tamzrod/operation_cwal", "v3-preparation", "sha-base",
		[]string{"runtime/v3/"}, "U08 test authority", writerID, "", "",
	)
}

// u08ReadAttemptBytes returns the durable bytes of an attempt record.
func u08ReadAttemptBytes(t *testing.T, basePath, attemptID string) []byte {
	t.Helper()
	data, err := os.ReadFile(filepath.Join(basePath, "attempts", attemptID+".json"))
	if err != nil {
		t.Fatalf("failed to read attempt record %s: %v", attemptID, err)
	}
	return data
}

// TestU08_ExecutionClaimStoreSemantics covers the U08 write-ahead evidence on
// the serialized store: a claim persists exactly once on an IN_PROGRESS record,
// a second claim is an explicit conflict without mutation, a worker result
// requires a prior claim and records exactly once, and claims/results on closed
// or unclaimed records are rejected without mutation.
func TestU08_ExecutionClaimStoreSemantics(t *testing.T) {
	base := t.TempDir()
	ps := NewProvenanceStore(base)

	rec, err := u08Register(t, ps, "U08-CLAIM", "writer-a")
	if err != nil {
		t.Fatalf("registration failed: %v", err)
	}
	if !rec.ExecutionClaimedAt.IsZero() || !rec.WorkerCompletedAt.IsZero() {
		t.Fatalf("fresh registration must carry no claim/result evidence: %+v", rec)
	}

	// First claim persists the write-ahead marker.
	if err := ps.RecordExecutionClaim(rec); err != nil {
		t.Fatalf("first execution claim failed: %v", err)
	}
	if rec.ExecutionClaimedAt.IsZero() {
		t.Fatal("claim timestamp must be set after RecordExecutionClaim")
	}
	durable, err := ps.LoadAttemptProvenance("U08-CLAIM")
	if err != nil {
		t.Fatalf("reload after claim: %v", err)
	}
	if durable.ExecutionClaimedAt.IsZero() || !durable.WorkerCompletedAt.IsZero() {
		t.Fatalf("durable record must hold the claim and no result yet: %+v", durable)
	}
	claimedBytes := u08ReadAttemptBytes(t, base, "U08-CLAIM")

	// Second claim is an explicit conflict with byte-identical durable state.
	err = ps.RecordExecutionClaim(rec)
	if err == nil || !strings.Contains(err.Error(), "execution claim conflict") {
		t.Fatalf("second claim must conflict explicitly, got err=%v", err)
	}
	if after := u08ReadAttemptBytes(t, base, "U08-CLAIM"); string(after) != string(claimedBytes) {
		t.Fatalf("conflicting claim mutated durable bytes:\nbefore=%s\nafter=%s", claimedBytes, after)
	}

	// Worker result after the claim records exactly once.
	if err := ps.RecordWorkerResult(rec, "SUCCESS"); err != nil {
		t.Fatalf("worker result after claim failed: %v", err)
	}
	durable, err = ps.LoadAttemptProvenance("U08-CLAIM")
	if err != nil {
		t.Fatalf("reload after worker result: %v", err)
	}
	if durable.WorkerOutcome != "SUCCESS" || durable.WorkerCompletedAt.IsZero() {
		t.Fatalf("durable record must hold the proven worker result: %+v", durable)
	}
	resultBytes := u08ReadAttemptBytes(t, base, "U08-CLAIM")

	// A second worker result is an explicit conflict without mutation.
	err = ps.RecordWorkerResult(rec, "SUCCESS")
	if err == nil || !strings.Contains(err.Error(), "worker result conflict") {
		t.Fatalf("second worker result must conflict explicitly, got err=%v", err)
	}
	if after := u08ReadAttemptBytes(t, base, "U08-CLAIM"); string(after) != string(resultBytes) {
		t.Fatalf("conflicting worker result mutated durable bytes:\nbefore=%s\nafter=%s", resultBytes, after)
	}

	// Empty outcomes are rejected without mutation.
	err = ps.RecordWorkerResult(rec, "  ")
	if err == nil || !strings.Contains(err.Error(), "worker outcome cannot be empty") {
		t.Fatalf("empty worker outcome must be rejected, got err=%v", err)
	}
	if after := u08ReadAttemptBytes(t, base, "U08-CLAIM"); string(after) != string(resultBytes) {
		t.Fatalf("rejected empty outcome mutated durable bytes:\nbefore=%s\nafter=%s", resultBytes, after)
	}

	// A worker result without a prior claim is rejected on an unclaimed record.
	// Writer exclusion permits only one active attempt per store, so each
	// remaining scenario runs against its own store instance.
	base2 := t.TempDir()
	ps2 := NewProvenanceStore(base2)
	unclaimed, err := u08Register(t, ps2, "U08-UNCLAIMED", "writer-a")
	if err != nil {
		t.Fatalf("registration of unclaimed attempt failed: %v", err)
	}
	unclaimedBytes := u08ReadAttemptBytes(t, base2, "U08-UNCLAIMED")
	err = ps2.RecordWorkerResult(unclaimed, "SUCCESS")
	if err == nil || !strings.Contains(err.Error(), "no execution claim") {
		t.Fatalf("worker result without a claim must be rejected, got err=%v", err)
	}
	if after := u08ReadAttemptBytes(t, base2, "U08-UNCLAIMED"); string(after) != string(unclaimedBytes) {
		t.Fatalf("rejected worker result mutated durable bytes:\nbefore=%s\nafter=%s", unclaimedBytes, after)
	}

	// A claim on a closed record is rejected without mutation.
	base3 := t.TempDir()
	ps3 := NewProvenanceStore(base3)
	closed, err := u08Register(t, ps3, "U08-CLOSED", "writer-a")
	if err != nil {
		t.Fatalf("registration of closed attempt failed: %v", err)
	}
	if err := ps3.MarkAttemptComplete(closed); err != nil {
		t.Fatalf("close attempt: %v", err)
	}
	closedBytes := u08ReadAttemptBytes(t, base3, "U08-CLOSED")
	err = ps3.RecordExecutionClaim(closed)
	if err == nil || !strings.Contains(err.Error(), "not IN_PROGRESS") {
		t.Fatalf("claim on a closed record must be rejected, got err=%v", err)
	}
	if after := u08ReadAttemptBytes(t, base3, "U08-CLOSED"); string(after) != string(closedBytes) {
		t.Fatalf("rejected claim mutated durable bytes:\nbefore=%s\nafter=%s", closedBytes, after)
	}
}

// TestU08_ParallelClaimsSingleWinner races eight independent store instances
// claiming the same registered attempt against one durable store. Exactly one
// claim may win; every loser is explicitly blocked (busy lock or claim
// conflict) and leaves no mutation. A second parallel round against the settled
// store must be fully blocked with byte-identical durable state.
func TestU08_ParallelClaimsSingleWinner(t *testing.T) {
	base := t.TempDir()
	ps := NewProvenanceStore(base)

	if _, err := u08Register(t, ps, "U08-PAR", "writer-a"); err != nil {
		t.Fatalf("registration failed: %v", err)
	}

	const racers = 8
	type outcome struct {
		err error
	}
	results := make([]outcome, racers)

	start := make(chan struct{})
	var wg sync.WaitGroup
	for i := 0; i < racers; i++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			// Each racer owns a separate store instance so the kernel, not
			// process-local state, decides contention.
			racerStore := NewProvenanceStore(base)
			racerRec, err := racerStore.LoadAttemptProvenance("U08-PAR")
			if err != nil {
				results[i] = outcome{err: err}
				return
			}
			<-start
			results[i] = outcome{err: racerStore.RecordExecutionClaim(racerRec)}
		}()
	}
	close(start)
	wg.Wait()

	winners := 0
	for i, res := range results {
		if res.err == nil {
			winners++
			continue
		}
		// Losers are explicitly blocked: either the store lock was busy or the
		// claim conflict rejected the duplicate. No other outcome is acceptable.
		if !errors.Is(res.err, ErrLockBusy) && !strings.Contains(res.err.Error(), "execution claim conflict") {
			t.Fatalf("racer %d got non-blocking error: %v", i, res.err)
		}
	}
	if winners != 1 {
		t.Fatalf("exactly one claim must win, got %d winners", winners)
	}

	durable, err := ps.LoadAttemptProvenance("U08-PAR")
	if err != nil {
		t.Fatalf("reload after race: %v", err)
	}
	if durable.ExecutionClaimedAt.IsZero() {
		t.Fatal("durable record must hold the winning claim")
	}
	settled := u08ReadAttemptBytes(t, base, "U08-PAR")

	// Second parallel round: every claim is blocked and the durable bytes are
	// unchanged (compare blocked store bytes).
	results2 := make([]outcome, racers)
	start2 := make(chan struct{})
	var wg2 sync.WaitGroup
	for i := 0; i < racers; i++ {
		wg2.Add(1)
		go func() {
			defer wg2.Done()
			racerStore := NewProvenanceStore(base)
			racerRec, err := racerStore.LoadAttemptProvenance("U08-PAR")
			if err != nil {
				results2[i] = outcome{err: err}
				return
			}
			<-start2
			results2[i] = outcome{err: racerStore.RecordExecutionClaim(racerRec)}
		}()
	}
	close(start2)
	wg2.Wait()
	for i, res := range results2 {
		if res.err == nil {
			t.Fatalf("second-round racer %d must be blocked, got success", i)
		}
		if !errors.Is(res.err, ErrLockBusy) && !strings.Contains(res.err.Error(), "execution claim conflict") {
			t.Fatalf("second-round racer %d got non-blocking error: %v", i, res.err)
		}
	}
	if after := u08ReadAttemptBytes(t, base, "U08-PAR"); string(after) != string(settled) {
		t.Fatalf("blocked second round mutated durable bytes:\nbefore=%s\nafter=%s", settled, after)
	}
}