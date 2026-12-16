package v3

import (
	"os"
	"path/filepath"
	"testing"
)

// TestProvenanceStore_RecordAttemptStart_UniqueIdentity tests that attempt registration
// creates a unique identity and persists it durably.
func TestProvenanceStore_RecordAttemptStart_UniqueIdentity(t *testing.T) {
	tmpDir := t.TempDir()
	store := NewProvenanceStore(tmpDir)
	
	provenance, err := store.RecordAttemptStart(
		"attempt-001",
		"V3-P001-STATE-VALIDATION",
		"V3-P001",
		127,
		"tamzrod/operation_cwal",
		"v3-preparation",
		"eb737edd0f65825610a351fcbc18cb783958873f",
		[]string{"runtime/v3/", "workflow/v3/"},
		"ARMED_AUTONOMOUS",
		"writer-001",
		"session-001",
		"model-001",
	)
	
	if err != nil {
		t.Fatalf("RecordAttemptStart() failed: %v", err)
	}
	
	if provenance.AttemptID != "attempt-001" {
		t.Errorf("Expected attempt ID 'attempt-001', got %q", provenance.AttemptID)
	}
	
	if provenance.Status != "IN_PROGRESS" {
		t.Errorf("Expected status 'IN_PROGRESS', got %q", provenance.Status)
	}
	
	// Verify the record was persisted
	loaded, err := store.LoadAttemptProvenance("attempt-001")
	if err != nil {
		t.Fatalf("LoadAttemptProvenance() failed: %v", err)
	}
	
	if loaded.AttemptID != provenance.AttemptID {
		t.Errorf("Loaded attempt ID mismatch: expected %q, got %q", provenance.AttemptID, loaded.AttemptID)
	}
}

// TestProvenanceStore_RecordAttemptStart_IdempotentReplay tests that replaying the same
// attempt ID is idempotent (returns existing record without error).
func TestProvenanceStore_RecordAttemptStart_IdempotentReplay(t *testing.T) {
	tmpDir := t.TempDir()
	store := NewProvenanceStore(tmpDir)
	
	// First registration
	provenance1, err := store.RecordAttemptStart(
		"attempt-002",
		"V3-P001-STATE-VALIDATION",
		"V3-P001",
		127,
		"tamzrod/operation_cwal",
		"v3-preparation",
		"eb737edd0f65825610a351fcbc18cb783958873f",
		[]string{"runtime/v3/"},
		"ARMED_AUTONOMOUS",
		"writer-001",
		"session-001",
		"model-001",
	)
	
	if err != nil {
		t.Fatalf("First RecordAttemptStart() failed: %v", err)
	}
	
	// Replay with same attempt ID - should be idempotent
	provenance2, err := store.RecordAttemptStart(
		"attempt-002",
		"V3-P001-STATE-VALIDATION",
		"V3-P001",
		127,
		"tamzrod/operation_cwal",
		"v3-preparation",
		"eb737edd0f65825610a351fcbc18cb783958873f",
		[]string{"runtime/v3/"},
		"ARMED_AUTONOMOUS",
		"writer-001",
		"session-001",
		"model-001",
	)
	
	if err != nil {
		t.Fatalf("Replay RecordAttemptStart() failed: %v", err)
	}
	
	// Both should have the same attempt ID
	if provenance1.AttemptID != provenance2.AttemptID {
		t.Errorf("Attempt IDs differ: %q vs %q", provenance1.AttemptID, provenance2.AttemptID)
	}
}

// TestProvenanceStore_RecordAttemptStart_ConflictingIdentity tests that attempting to
// register a different identity with the same attempt ID fails closed.
func TestProvenanceStore_RecordAttemptStart_ConflictingIdentity(t *testing.T) {
	tmpDir := t.TempDir()
	store := NewProvenanceStore(tmpDir)
	
	// First registration
	_, err := store.RecordAttemptStart(
		"attempt-003",
		"V3-P001-STATE-VALIDATION",
		"V3-P001",
		127,
		"tamzrod/operation_cwal",
		"v3-preparation",
		"eb737edd0f65825610a351fcbc18cb783958873f",
		[]string{"runtime/v3/"},
		"ARMED_AUTONOMOUS",
		"writer-001",
		"session-001",
		"model-001",
	)
	
	if err != nil {
		t.Fatalf("First RecordAttemptStart() failed: %v", err)
	}
	
	// Attempt to register with same ID but different task - should fail
	_, err = store.RecordAttemptStart(
		"attempt-003",
		"V3-P001-DIFFERENT-TASK",
		"V3-P001",
		127,
		"tamzrod/operation_cwal",
		"v3-preparation",
		"eb737edd0f65825610a351fcbc18cb783958873f",
		[]string{"runtime/v3/"},
		"ARMED_AUTONOMOUS",
		"writer-001",
		"session-001",
		"model-001",
	)
	
	if err == nil {
		t.Error("RecordAttemptStart() should have failed for conflicting identity")
	}
}

// TestProvenanceStore_RecordAttemptStart_EmptyFields tests that empty required fields are rejected.
func TestProvenanceStore_RecordAttemptStart_EmptyFields(t *testing.T) {
	tmpDir := t.TempDir()
	store := NewProvenanceStore(tmpDir)
	
	tests := []struct {
		name      string
		attemptID string
		taskID    string
		writerID  string
	}{
		{"empty attempt ID", "", "task-001", "writer-001"},
		{"empty task ID", "attempt-001", "", "writer-001"},
		{"empty writer ID", "attempt-001", "task-001", ""},
	}
	
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			_, err := store.RecordAttemptStart(
				tt.attemptID,
				tt.taskID,
				"V3-P001",
				127,
				"tamzrod/operation_cwal",
				"v3-preparation",
				"eb737edd0f65825610a351fcbc18cb783958873f",
				[]string{"runtime/v3/"},
				"ARMED_AUTONOMOUS",
				tt.writerID,
				"session-001",
				"model-001",
			)
			
			if err == nil {
				t.Errorf("RecordAttemptStart() should have failed for %s", tt.name)
			}
		})
	}
}

// TestProvenanceStore_ListActiveAttempts tests that active attempts are listed correctly.
func TestProvenanceStore_ListActiveAttempts(t *testing.T) {
	tmpDir := t.TempDir()
	store := NewProvenanceStore(tmpDir)
	
	// Register multiple attempts (distinct CURRENT tasks: MT16 writer exclusion
	// blocks a second distinct attempt for the same package/CURRENT while one
	// is active; this test's intent is listing multiple active attempts).
	for i := 1; i <= 3; i++ {
		attemptID := "attempt-" + string(rune('0'+i))
		_, err := store.RecordAttemptStart(
			attemptID,
			"V3-P001-STATE-VALIDATION-"+string(rune('0'+i)),
			"V3-P001",
			127,
			"tamzrod/operation_cwal",
			"v3-preparation",
			"eb737edd0f65825610a351fcbc18cb783958873f",
			[]string{"runtime/v3/"},
			"ARMED_AUTONOMOUS",
			"writer-001",
			"session-001",
			"model-001",
		)
		
		if err != nil {
			t.Fatalf("RecordAttemptStart() failed for %s: %v", attemptID, err)
		}
	}
	
	active, err := store.ListActiveAttempts()
	if err != nil {
		t.Fatalf("ListActiveAttempts() failed: %v", err)
	}
	
	if len(active) != 3 {
		t.Errorf("Expected 3 active attempts, got %d", len(active))
	}
}

// TestProvenanceStore_MarkAttemptComplete tests that marking an attempt complete updates status.
func TestProvenanceStore_MarkAttemptComplete(t *testing.T) {
	tmpDir := t.TempDir()
	store := NewProvenanceStore(tmpDir)
	
	provenance, err := store.RecordAttemptStart(
		"attempt-010",
		"V3-P001-STATE-VALIDATION",
		"V3-P001",
		127,
		"tamzrod/operation_cwal",
		"v3-preparation",
		"eb737edd0f65825610a351fcbc18cb783958873f",
		[]string{"runtime/v3/"},
		"ARMED_AUTONOMOUS",
		"writer-001",
		"session-001",
		"model-001",
	)
	
	if err != nil {
		t.Fatalf("RecordAttemptStart() failed: %v", err)
	}
	
	err = store.MarkAttemptComplete(provenance)
	if err != nil {
		t.Fatalf("MarkAttemptComplete() failed: %v", err)
	}
	
	if provenance.Status != "COMPLETED" {
		t.Errorf("Expected status 'COMPLETED', got %q", provenance.Status)
	}
	
	// Verify persisted
	loaded, err := store.LoadAttemptProvenance("attempt-010")
	if err != nil {
		t.Fatalf("LoadAttemptProvenance() failed: %v", err)
	}
	
	if loaded.Status != "COMPLETED" {
		t.Errorf("Loaded status mismatch: expected 'COMPLETED', got %q", loaded.Status)
	}
}

// TestProvenanceStore_MarkAttemptFailed tests that marking an attempt failed updates status.
func TestProvenanceStore_MarkAttemptFailed(t *testing.T) {
	tmpDir := t.TempDir()
	store := NewProvenanceStore(tmpDir)
	
	provenance, err := store.RecordAttemptStart(
		"attempt-011",
		"V3-P001-STATE-VALIDATION",
		"V3-P001",
		127,
		"tamzrod/operation_cwal",
		"v3-preparation",
		"eb737edd0f65825610a351fcbc18cb783958873f",
		[]string{"runtime/v3/"},
		"ARMED_AUTONOMOUS",
		"writer-001",
		"session-001",
		"model-001",
	)
	
	if err != nil {
		t.Fatalf("RecordAttemptStart() failed: %v", err)
	}
	
	err = store.MarkAttemptFailed(provenance, "test failure reason")
	if err != nil {
		t.Fatalf("MarkAttemptFailed() failed: %v", err)
	}
	
	if provenance.Status != "FAILED" {
		t.Errorf("Expected status 'FAILED', got %q", provenance.Status)
	}
	
	if provenance.FailureReason != "test failure reason" {
		t.Errorf("Expected failure reason 'test failure reason', got %q", provenance.FailureReason)
	}
}

// TestProvenanceStore_VerifyQuiescence tests quiescence verification.
func TestProvenanceStore_VerifyQuiescence(t *testing.T) {
	tmpDir := t.TempDir()
	store := NewProvenanceStore(tmpDir)
	
	provenance, err := store.RecordAttemptStart(
		"attempt-012",
		"V3-P001-STATE-VALIDATION",
		"V3-P001",
		127,
		"tamzrod/operation_cwal",
		"v3-preparation",
		"eb737edd0f65825610a351fcbc18cb783958873f",
		[]string{"runtime/v3/"},
		"ARMED_AUTONOMOUS",
		"writer-001",
		"session-001",
		"model-001",
	)
	
	if err != nil {
		t.Fatalf("RecordAttemptStart() failed: %v", err)
	}
	
	// Recent attempt should not be quiescent
	isQuiescent := store.VerifyQuiescence(provenance, 3600000000000) // 1 hour
	if isQuiescent {
		t.Error("Recent attempt should not be quiescent")
	}
	
	// Mark as completed - should now be quiescent
	err = store.MarkAttemptComplete(provenance)
	if err != nil {
		t.Fatalf("MarkAttemptComplete() failed: %v", err)
	}
	
	isQuiescent = store.VerifyQuiescence(provenance, 3600000000000)
	if !isQuiescent {
		t.Error("Completed attempt should be quiescent")
	}
}

// TestProvenanceStore_RecordFileFingerprint tests file fingerprint recording.
func TestProvenanceStore_RecordFileFingerprint(t *testing.T) {
	tmpDir := t.TempDir()
	store := NewProvenanceStore(tmpDir)
	
	// Create a test file
	testFile := filepath.Join(tmpDir, "test.txt")
	err := os.WriteFile(testFile, []byte("test content"), 0644)
	if err != nil {
		t.Fatalf("Failed to create test file: %v", err)
	}
	
	provenance, err := store.RecordAttemptStart(
		"attempt-013",
		"V3-P001-STATE-VALIDATION",
		"V3-P001",
		127,
		"tamzrod/operation_cwal",
		"v3-preparation",
		"eb737edd0f65825610a351fcbc18cb783958873f",
		[]string{"runtime/v3/"},
		"ARMED_AUTONOMOUS",
		"writer-001",
		"session-001",
		"model-001",
	)
	
	if err != nil {
		t.Fatalf("RecordAttemptStart() failed: %v", err)
	}
	
	err = store.RecordFileFingerprint(provenance, testFile)
	if err != nil {
		t.Fatalf("RecordFileFingerprint() failed: %v", err)
	}
	
	if len(provenance.FileFingerprints) == 0 {
		t.Error("Expected file fingerprints to be recorded")
	}
}