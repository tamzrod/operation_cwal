package v3

import (
	"context"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

func TestBoundedContinuation_StartContinuation(t *testing.T) {
	tempDir := t.TempDir()
	store := NewProvenanceStore(tempDir)
	validator := NewRecoveryValidator(store, nil)
	bc := NewBoundedContinuation(store, validator)
	
	// Create test input files
	inputFile := filepath.Join(tempDir, "input.go")
	os.WriteFile(inputFile, []byte("package test\n"), 0644)
	
	contCtx := &ContinuationContext{
		TaskID:              "TEST-TASK",
		AttemptID:           "CONT-1",
		PackageID:           "V3-P001",
		Checkpoint:          100,
		Objective:           "Test objective",
		CompletionCondition: "All tests pass",
		InputFiles:          []string{inputFile},
		Scope:               []string{"runtime/v3/"},
		Authority:           "CP59 autonomous execution",
		WriterID:            "test-writer",
		Repository:          "test/repo",
		Branch:              "main",
		BaselineSHA:         "abc123",
		ResourceBudget: ResourceBudget{
			MaxTokens:      20000,
			MaxTimeSeconds: 3600,
			MaxToolCalls:   100,
			MaxRetries:     3,
		},
	}
	
	ctx := context.Background()
	provenance, err := bc.StartContinuation(ctx, contCtx, tempDir)
	if err != nil {
		t.Fatalf("StartContinuation failed: %v", err)
	}
	
	if provenance.AttemptID != "CONT-1" {
		t.Errorf("Expected AttemptID CONT-1, got %s", provenance.AttemptID)
	}
	if provenance.Status != "IN_PROGRESS" {
		t.Errorf("Expected status IN_PROGRESS, got %s", provenance.Status)
	}
}

func TestBoundedContinuation_StartContinuation_Validation(t *testing.T) {
	tempDir := t.TempDir()
	store := NewProvenanceStore(tempDir)
	validator := NewRecoveryValidator(store, nil)
	bc := NewBoundedContinuation(store, validator)
	
	ctx := context.Background()
	
	// Test nil context
	_, err := bc.StartContinuation(ctx, nil, tempDir)
	if err == nil {
		t.Error("Expected error for nil context")
	}
	
	// Test empty task ID
	contCtx := &ContinuationContext{
		TaskID:    "",
		AttemptID: "TEST-1",
		WriterID:  "writer",
	}
	_, err = bc.StartContinuation(ctx, contCtx, tempDir)
	if err == nil {
		t.Error("Expected error for empty task ID")
	}
	
	// Test empty attempt ID
	contCtx = &ContinuationContext{
		TaskID:    "TEST-TASK",
		AttemptID: "",
		WriterID:  "writer",
	}
	_, err = bc.StartContinuation(ctx, contCtx, tempDir)
	if err == nil {
		t.Error("Expected error for empty attempt ID")
	}
	
	// Test empty writer ID
	contCtx = &ContinuationContext{
		TaskID:    "TEST-TASK",
		AttemptID: "TEST-1",
		WriterID:  "",
	}
	_, err = bc.StartContinuation(ctx, contCtx, tempDir)
	if err == nil {
		t.Error("Expected error for empty writer ID")
	}
}

// TestBoundedContinuation_ResumeInterruptedWork pins the blocked path with a
// fresh persisted record (L03-F1 matched control A). ResumeInterruptedWork
// reloads provenance from the store, so aging only the in-memory struct has no
// effect; recovery must be BLOCKED on prior-writer quiescence.
func TestBoundedContinuation_ResumeInterruptedWork(t *testing.T) {
	tempDir := t.TempDir()
	store := NewProvenanceStore(tempDir)
	validator := NewRecoveryValidator(store, nil)
	bc := NewBoundedContinuation(store, validator)

	// Create test files in working directory
	workDir := filepath.Join(tempDir, "workdir")
	os.MkdirAll(filepath.Join(workDir, "runtime/v3"), 0755)

	testFile := filepath.Join(workDir, "runtime/v3/test.go")
	os.WriteFile(testFile, []byte("package v3\n"), 0644)

	// Create state file for authority validation
	stateDir := filepath.Join(workDir, "workflow/v3")
	os.MkdirAll(stateDir, 0755)
	stateContent := `# CWAL V3 State
Package ID: V3-P001

## CURRENT
Task: TEST-TASK
`
	os.WriteFile(filepath.Join(stateDir, "state.md"), []byte(stateContent), 0644)

	// Record an attempt with file fingerprints
	provenance, err := store.RecordAttemptStart(
		"RESUME-1",
		"TEST-TASK",
		"V3-P001",
		100,
		"test/repo",
		"main",
		"baseline",
		[]string{"runtime/v3/"},
		"authority",
		"writer",
		"",
		"",
	)
	if err != nil {
		t.Fatalf("RecordAttemptStart failed: %v", err)
	}

	// Record file fingerprint
	store.RecordFileFingerprint(provenance, testFile)

	// Age only the in-memory struct; the persisted record stays fresh.
	oldTime := time.Now().Add(-2 * time.Hour)
	provenance.LastUpdatedAt = oldTime

	ctx := context.Background()
	result, err := bc.ResumeInterruptedWork(ctx, "RESUME-1", workDir, 1*time.Hour)
	if err != nil {
		t.Fatalf("ResumeInterruptedWork failed: %v", err)
	}

	if result == nil {
		t.Fatal("Result should not be nil")
	}
	if result.Success {
		t.Error("recovery of a non-quiescent attempt must not succeed")
	}
	if result.Outcome != "BLOCKED" {
		t.Errorf("expected outcome BLOCKED, got %q", result.Outcome)
	}
	if !strings.Contains(result.Reason, "not quiescent") {
		t.Errorf("expected quiescence blocker in reason, got %q", result.Reason)
	}
}

// TestBoundedContinuation_ResumeInterruptedWork_QuiescentApproved pins the
// approved path with a persisted record aged beyond the quiescence threshold
// (L03-F1 matched control B). The unchanged in-scope file must be reported as
// attributable work.
func TestBoundedContinuation_ResumeInterruptedWork_QuiescentApproved(t *testing.T) {
	tempDir := t.TempDir()
	store := NewProvenanceStore(tempDir)
	validator := NewRecoveryValidator(store, nil)
	bc := NewBoundedContinuation(store, validator)

	// Create test files in working directory
	workDir := filepath.Join(tempDir, "workdir")
	os.MkdirAll(filepath.Join(workDir, "runtime/v3"), 0755)

	testFile := filepath.Join(workDir, "runtime/v3/test.go")
	os.WriteFile(testFile, []byte("package v3\n"), 0644)

	// Create state file for authority validation
	stateDir := filepath.Join(workDir, "workflow/v3")
	os.MkdirAll(stateDir, 0755)
	stateContent := `# CWAL V3 State
Package ID: V3-P001

## CURRENT
Task: TEST-TASK
`
	os.WriteFile(filepath.Join(stateDir, "state.md"), []byte(stateContent), 0644)

	provenance, err := store.RecordAttemptStart(
		"RESUME-1",
		"TEST-TASK",
		"V3-P001",
		100,
		"test/repo",
		"main",
		"baseline",
		[]string{"runtime/v3/"},
		"authority",
		"writer",
		"",
		"",
	)
	if err != nil {
		t.Fatalf("RecordAttemptStart failed: %v", err)
	}

	// Record the fingerprint under a workingDir-relative key (the convention
	// DetectAttributableWork resolves against), then persist an aged record.
	fingerprint, err := computeFileFingerprint(testFile)
	if err != nil {
		t.Fatalf("computeFileFingerprint failed: %v", err)
	}
	provenance.FileFingerprints["runtime/v3/test.go"] = fingerprint
	provenance.LastUpdatedAt = time.Now().Add(-2 * time.Hour).UTC()
	if err := store.persistProvenance(provenance); err != nil {
		t.Fatalf("persistProvenance failed: %v", err)
	}

	ctx := context.Background()
	result, err := bc.ResumeInterruptedWork(ctx, "RESUME-1", workDir, 1*time.Hour)
	if err != nil {
		t.Fatalf("ResumeInterruptedWork failed: %v", err)
	}

	if !result.Success {
		t.Errorf("expected successful recovery for quiescent record, got outcome %q reason %q", result.Outcome, result.Reason)
	}
	if result.Outcome != "IN_PROGRESS" {
		t.Errorf("expected outcome IN_PROGRESS, got %q", result.Outcome)
	}
	if result.Completed {
		t.Error("recovery approval must not claim completion")
	}
	if len(result.Artifacts) != 1 || result.Artifacts[0] != "runtime/v3/test.go" {
		t.Errorf("expected exactly the attributable file, got %v", result.Artifacts)
	}
}

func TestBoundedContinuation_ResumeInterruptedWork_NonExistent(t *testing.T) {
	tempDir := t.TempDir()
	store := NewProvenanceStore(tempDir)
	validator := NewRecoveryValidator(store, nil)
	bc := NewBoundedContinuation(store, validator)
	
	ctx := context.Background()
	result, err := bc.ResumeInterruptedWork(ctx, "NON-EXISTENT", tempDir, 1*time.Hour)
	if err != nil {
		t.Fatalf("ResumeInterruptedWork failed: %v", err)
	}
	
	if result.Success {
		t.Error("Recovery of non-existent attempt should not succeed")
	}
	if result.Outcome != "BLOCKED" {
		t.Errorf("Expected outcome BLOCKED, got %s", result.Outcome)
	}
}

func TestBoundedContinuation_CompleteContinuation(t *testing.T) {
	tempDir := t.TempDir()
	store := NewProvenanceStore(tempDir)
	validator := NewRecoveryValidator(store, nil)
	bc := NewBoundedContinuation(store, validator)
	
	provenance, err := store.RecordAttemptStart(
		"COMPLETE-1",
		"TEST-TASK",
		"V3-P001",
		100,
		"test/repo",
		"main",
		"baseline",
		[]string{},
		"authority",
		"writer",
		"",
		"",
	)
	if err != nil {
		t.Fatalf("RecordAttemptStart failed: %v", err)
	}
	
	// Test completion
	err = bc.CompleteContinuation(provenance, "COMPLETED", "")
	if err != nil {
		t.Fatalf("CompleteContinuation failed: %v", err)
	}
	if provenance.Status != "COMPLETED" {
		t.Errorf("Expected status COMPLETED, got %s", provenance.Status)
	}
	
	// Test failure
	provenance2, err := store.RecordAttemptStart(
		"COMPLETE-2",
		"TEST-TASK",
		"V3-P001",
		100,
		"test/repo",
		"main",
		"baseline",
		[]string{},
		"authority",
		"writer",
		"",
		"",
	)
	if err != nil {
		t.Fatalf("RecordAttemptStart failed: %v", err)
	}
	
	err = bc.CompleteContinuation(provenance2, "FAILED", "test failure")
	if err != nil {
		t.Fatalf("CompleteContinuation failed: %v", err)
	}
	if provenance2.Status != "FAILED" {
		t.Errorf("Expected status FAILED, got %s", provenance2.Status)
	}
	
	// Test unknown outcome
	err = bc.CompleteContinuation(provenance2, "UNKNOWN", "")
	if err == nil {
		t.Error("Expected error for unknown outcome")
	}
	
	// Test nil provenance
	err = bc.CompleteContinuation(nil, "COMPLETED", "")
	if err == nil {
		t.Error("Expected error for nil provenance")
	}
}

func TestCreateContinuationContext(t *testing.T) {
	contCtx := CreateContinuationContext(
		"TEST-TASK",
		"TEST-ATTEMPT",
		"V3-P001",
		100,
		"Test objective",
		"All tests pass",
		[]string{"file1.go", "file2.go"},
		[]string{"runtime/v3/"},
		"CP59 authority",
		"test-writer",
		"test/repo",
		"main",
		"abc123",
		ResourceBudget{
			MaxTokens:      20000,
			MaxTimeSeconds: 3600,
			MaxToolCalls:   100,
			MaxRetries:     3,
		},
	)
	
	if contCtx.TaskID != "TEST-TASK" {
		t.Errorf("Expected TaskID TEST-TASK, got %s", contCtx.TaskID)
	}
	if contCtx.AttemptID != "TEST-ATTEMPT" {
		t.Errorf("Expected AttemptID TEST-ATTEMPT, got %s", contCtx.AttemptID)
	}
	if len(contCtx.InputFiles) != 2 {
		t.Errorf("Expected 2 input files, got %d", len(contCtx.InputFiles))
	}
	if contCtx.ResourceBudget.MaxTokens != 20000 {
		t.Errorf("Expected MaxTokens 20000, got %d", contCtx.ResourceBudget.MaxTokens)
	}
}

func TestGenerateContinuationPrompt(t *testing.T) {
	provenance := &AttemptProvenance{
		AttemptID:     "TEST-PROMPT-1",
		TaskID:        "TEST-TASK",
		PackageID:     "V3-P001",
		Checkpoint:    100,
		StartedAt:     time.Now().Add(-1 * time.Hour),
		LastUpdatedAt: time.Now(),
	}
	
	report := &AttributableWorkReport{
		AttemptID:         "TEST-PROMPT-1",
		AttributableFiles: []string{"file1.go", "file2.go"},
		DeletedFiles:      []string{"deleted.go"},
		UnattributableFiles: []string{"unrelated.go"},
	}
	
	prompt := GenerateContinuationPrompt(provenance, report)
	
	if prompt == "" {
		t.Error("Generated prompt should not be empty")
	}
	
	// Check for expected content
	expectedContent := []string{
		"Interrupted Work Recovery",
		"TEST-PROMPT-1",
		"TEST-TASK",
		"file1.go",
		"file2.go",
		"deleted.go",
		"unrelated.go",
	}
	
	for _, expected := range expectedContent {
		if !contains(prompt, expected) {
			t.Errorf("Prompt should contain %q", expected)
		}
	}
}

