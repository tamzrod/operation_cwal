package v3

// Torn-write durability correction (discovered during U10 verification):
// provenance persistence replaces records atomically so concurrent readers
// and restarts never observe a truncated record, and failed persistence
// preserves the last valid record with no leftover siblings.

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"testing"
)

// TestProvenancePersistAtomicUnderConcurrentReads hammers persistence while
// concurrent readers load the record: every read must observe a complete,
// valid record — never a torn or empty file.
func TestProvenancePersistAtomicUnderConcurrentReads(t *testing.T) {
	base := t.TempDir()
	ps := NewProvenanceStore(base)

	record := &AttemptProvenance{
		AttemptID:   "ATOMIC-PERSIST",
		Status:      "IN_PROGRESS",
		PackageID:   "test-package",
		TaskID:      "TASK-A",
		Checkpoint:  174,
		Repository:  "tamzrod/operation_cwal",
		Branch:      "v3-preparation",
		BaselineSHA: "sha-base",
		Scope:       []string{"runtime/v3/"},
		WriterID:    "writer-a",
	}
	if err := ps.persistProvenance(record); err != nil {
		t.Fatalf("initial persist failed: %v", err)
	}

	const writes = 300
	const readers = 4
	var wg sync.WaitGroup
	errCh := make(chan error, writes+readers*writes)

	wg.Add(1)
	go func() {
		defer wg.Done()
		for i := 0; i < writes; i++ {
			record.Authority = fmt.Sprintf("authority-%d", i)
			if err := ps.persistProvenance(record); err != nil {
				errCh <- err
				return
			}
		}
	}()
	for r := 0; r < readers; r++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			for i := 0; i < writes; i++ {
				if _, err := ps.LoadAttemptProvenance("ATOMIC-PERSIST"); err != nil {
					errCh <- err
					return
				}
			}
		}()
	}
	wg.Wait()
	close(errCh)
	for err := range errCh {
		t.Fatalf("concurrent persistence/read observed invalid record: %v", err)
	}

	durable, err := ps.LoadAttemptProvenance("ATOMIC-PERSIST")
	if err != nil {
		t.Fatalf("final load failed: %v", err)
	}
	if durable.AttemptID != "ATOMIC-PERSIST" {
		t.Fatalf("durable record identity changed: %+v", durable)
	}
}

// TestProvenancePersistFailurePreservesRecord verifies that a failed
// persistence leaves the last valid record byte-identical, removes no target
// and leaves no temporary siblings; persistence succeeds after restoration.
func TestProvenancePersistFailurePreservesRecord(t *testing.T) {
	base := t.TempDir()
	ps := NewProvenanceStore(base)

	record := &AttemptProvenance{
		AttemptID:   "ATOMIC-FAIL",
		Status:      "IN_PROGRESS",
		PackageID:   "test-package",
		TaskID:      "TASK-A",
		Checkpoint:  174,
		Repository:  "tamzrod/operation_cwal",
		Branch:      "v3-preparation",
		BaselineSHA: "sha-base",
		Scope:       []string{"runtime/v3/"},
		WriterID:    "writer-a",
	}
	if err := ps.persistProvenance(record); err != nil {
		t.Fatalf("initial persist failed: %v", err)
	}
	path := ps.provenancePath("ATOMIC-FAIL")
	before, err := os.ReadFile(path)
	if err != nil {
		t.Fatalf("failed to read record: %v", err)
	}

	attemptsDir := filepath.Join(base, "attempts")
	if err := os.Chmod(attemptsDir, 0o555); err != nil {
		t.Fatalf("chmod failed: %v", err)
	}
	defer func() { _ = os.Chmod(attemptsDir, 0o755) }()

	record.Status = "ABANDONED"
	if err := ps.persistProvenance(record); err == nil {
		t.Fatalf("persist into non-writable directory must fail")
	}

	after, err := os.ReadFile(path)
	if err != nil {
		t.Fatalf("failed to read record after failure: %v", err)
	}
	if string(before) != string(after) {
		t.Fatalf("failed persistence mutated the durable record")
	}
	entries, err := os.ReadDir(attemptsDir)
	if err != nil {
		t.Fatalf("failed to list attempts dir: %v", err)
	}
	for _, e := range entries {
		if strings.Contains(e.Name(), ".tmp-") {
			t.Fatalf("failed persistence left temporary sibling %q", e.Name())
		}
	}

	if err := os.Chmod(attemptsDir, 0o755); err != nil {
		t.Fatalf("restore chmod failed: %v", err)
	}
	record.Status = "IN_PROGRESS"
	if err := ps.persistProvenance(record); err != nil {
		t.Fatalf("persist after restoration failed: %v", err)
	}
}
