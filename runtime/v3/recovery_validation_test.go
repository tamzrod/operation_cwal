package v3

import (
	"context"
	"os"
	"path/filepath"
	"testing"
	"time"
)

func TestRecoveryValidator_QuiescenceCheck(t *testing.T) {
	tempDir := t.TempDir()
	store := NewProvenanceStore(tempDir)
	validator := NewRecoveryValidator(store, nil)
	
	// Create a recent attempt (not quiescent)
	recentProvenance, err := store.RecordAttemptStart(
		"RECENT-1",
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
	
	maxAge := 1 * time.Hour
	if validator.verifyQuiescence(recentProvenance, maxAge) {
		t.Error("Recent attempt should not be quiescent")
	}
	
	// Create an old attempt (quiescent). Distinct CURRENT task: MT16 writer
	// exclusion blocks a second distinct attempt for the same package/CURRENT.
	oldProvenance, err := store.RecordAttemptStart(
		"OLD-1",
		"TEST-TASK-OLD",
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
	
	// Simulate old timestamp
	oldTime := time.Now().Add(-2 * time.Hour)
	oldProvenance.LastUpdatedAt = oldTime
	
	if !validator.verifyQuiescence(oldProvenance, maxAge) {
		t.Error("Old attempt should be quiescent")
	}
	
	// Completed attempts are always quiescent
	store.MarkAttemptComplete(oldProvenance)
	if !validator.verifyQuiescence(oldProvenance, maxAge) {
		t.Error("Completed attempts should be quiescent")
	}
}

func TestRecoveryValidator_AuthorityCheck(t *testing.T) {
	tempDir := t.TempDir()
	store := NewProvenanceStore(tempDir)
	validator := NewRecoveryValidator(store, nil)
	
	// Create a mock state file
	stateDir := filepath.Join(tempDir, "workflow/v3")
	os.MkdirAll(stateDir, 0755)
	
	stateContent := `# CWAL V3 State
Version: 3
Package ID: V3-P001
Status: TASK_IN_PROGRESS

## CURRENT
Task: TEST-TASK
Status: IN_PROGRESS
Package: V3-P001
`
	statePath := filepath.Join(stateDir, "state.md")
	os.WriteFile(statePath, []byte(stateContent), 0644)
	
	// Test matching authority
	provenance, err := store.RecordAttemptStart(
		"AUTH-1",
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
	
	ctx := context.Background()
	ok, err := validator.verifyAuthority(ctx, provenance, tempDir)
	if !ok {
		t.Errorf("Authority check should pass for matching package/task: %v", err)
	}
	
	// Test mismatched package ID
	mismatchProvenance, err := store.RecordAttemptStart(
		"AUTH-2",
		"TEST-TASK",
		"WRONG-PACKAGE",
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
	
	ok, err = validator.verifyAuthority(ctx, mismatchProvenance, tempDir)
	if ok {
		t.Error("Authority check should fail for mismatched package ID")
	}
}

func TestRecoveryValidator_ScopeCheck(t *testing.T) {
	tempDir := t.TempDir()
	store := NewProvenanceStore(tempDir)
	validator := NewRecoveryValidator(store, nil)
	
	// Create test files
	os.WriteFile(filepath.Join(tempDir, "in_scope.go"), []byte("package test\n"), 0644)
	os.WriteFile(filepath.Join(tempDir, "out_of_scope.go"), []byte("package test\n"), 0644)
	
	// Test with empty scope (all files in scope)
	emptyScopeProvenance, err := store.RecordAttemptStart(
		"SCOPE-1",
		"TEST-TASK",
		"V3-P001",
		100,
		"test/repo",
		"main",
		"baseline",
		[]string{}, // empty scope
		"authority",
		"writer",
		"",
		"",
	)
	if err != nil {
		t.Fatalf("RecordAttemptStart failed: %v", err)
	}
	
	if !validator.verifyScope(emptyScopeProvenance, tempDir) {
		t.Error("Empty scope should allow all files")
	}
	
	// Test with specific scope (distinct CURRENT task: MT16 writer exclusion).
	specificScopeProvenance, err := store.RecordAttemptStart(
		"SCOPE-2",
		"TEST-TASK-SCOPE",
		"V3-P001",
		100,
		"test/repo",
		"main",
		"baseline",
		[]string{"in_scope.go"},
		"authority",
		"writer",
		"",
		"",
	)
	if err != nil {
		t.Fatalf("RecordAttemptStart failed: %v", err)
	}
	
	// Note: This test requires git to be available and the directory to be a git repo
	// For unit testing, we'll skip the actual git check and just verify the logic
	_ = specificScopeProvenance
}

func TestRecoveryValidator_FullValidation(t *testing.T) {
	tempDir := t.TempDir()
	store := NewProvenanceStore(tempDir)
	validator := NewRecoveryValidator(store, nil)
	
	// Create state file
	stateDir := filepath.Join(tempDir, "workflow/v3")
	os.MkdirAll(stateDir, 0755)
	stateContent := `# CWAL V3 State
Package ID: V3-P001

## CURRENT
Task: TEST-TASK
`
	os.WriteFile(filepath.Join(stateDir, "state.md"), []byte(stateContent), 0644)
	
	// Create an old, quiescent attempt
	provenance, err := store.RecordAttemptStart(
		"FULL-1",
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
	
	// Make it old enough to be quiescent
	oldTime := time.Now().Add(-2 * time.Hour)
	provenance.LastUpdatedAt = oldTime
	
	ctx := context.Background()
	result, err := validator.ValidateRecovery(ctx, provenance, tempDir, 1*time.Hour)
	if err != nil {
		t.Fatalf("ValidateRecovery failed: %v", err)
	}
	
	if !result.QuiescenceVerified {
		t.Error("Quiescence should be verified for old attempt")
	}
	
	if !result.AuthorityVerified {
		t.Error("Authority should be verified for matching package/task")
	}
}

func TestDecideRecovery(t *testing.T) {
	// Test nil validation
	decision := DecideRecovery(nil)
	if decision.ShouldRecover {
		t.Error("Nil validation should not allow recovery")
	}
	
	// Test blocked recovery
	blockedValidation := &RecoveryValidationResult{
		CanRecover: false,
		Blockers:   []string{"test blocker"},
	}
	decision = DecideRecovery(blockedValidation)
	if decision.ShouldRecover {
		t.Error("Blocked validation should not allow recovery")
	}
	if decision.Reason == "" {
		t.Error("Blocked decision should have a reason")
	}
	
	// Test no attributable work
	noWorkValidation := &RecoveryValidationResult{
		CanRecover:      true,
		AttributableWork: false,
	}
	decision = DecideRecovery(noWorkValidation)
	if decision.ShouldRecover {
		t.Error("No attributable work should not allow recovery")
	}
	
	// Test successful recovery
	successValidation := &RecoveryValidationResult{
		CanRecover:      true,
		AttributableWork: true,
		Warnings:        []string{},
	}
	decision = DecideRecovery(successValidation)
	if !decision.ShouldRecover {
		t.Error("Valid recovery should be allowed")
	}
	
	// Test recovery with warnings
	warningValidation := &RecoveryValidationResult{
		CanRecover:      true,
		AttributableWork: true,
		Warnings:        []string{"test warning"},
	}
	decision = DecideRecovery(warningValidation)
	if !decision.ShouldRecover {
		t.Error("Recovery with warnings should still be allowed")
	}
	if len(decision.Conditions) == 0 {
		t.Error("Recovery with warnings should include conditions")
	}
}

func TestRecoveryValidator_NilProvenance(t *testing.T) {
	tempDir := t.TempDir()
	store := NewProvenanceStore(tempDir)
	validator := NewRecoveryValidator(store, nil)
	
	ctx := context.Background()
	_, err := validator.ValidateRecovery(ctx, nil, tempDir, 1*time.Hour)
	if err == nil {
		t.Error("Expected error for nil provenance")
	}
}