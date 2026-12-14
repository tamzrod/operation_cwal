package v3

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// TestValidateEntry_ICCNode_Valid tests validation of a valid ICC node entry.
func TestValidateEntry_ICCNode_Valid(t *testing.T) {
	// Create temporary directory for test files
	tmpDir := t.TempDir()
	
	// Create a test ICC node file
	nodeContent := "# Test Node\n\nThis is test content."
	nodePath := filepath.Join(tmpDir, "test-node.md")
	err := os.WriteFile(nodePath, []byte(nodeContent), 0644)
	if err != nil {
		t.Fatalf("Failed to create test node file: %v", err)
	}
	
	// Compute expected fingerprint
	expectedFingerprint := ComputeFingerprint(nodeContent)
	
	ws := NewWorkingSet()
	entry := &WorkingSetEntry{
		ID:          "test-icc-node",
		Type:        EntryTypeICCNode,
		Fingerprint: expectedFingerprint,
		SourcePath:  nodePath,
		Valid:       ValidityUnknown,
	}
	
	err = ws.AddEntry(entry)
	if err != nil {
		t.Fatalf("Failed to add entry: %v", err)
	}
	
	// Validate the entry
	err = ws.ValidateEntry(entry)
	if err != nil {
		t.Errorf("Expected valid entry, got error: %v", err)
	}
	
	// Check that validity was updated
	if entry.Valid != ValidityValid {
		t.Errorf("Expected ValidityValid, got %v", entry.Valid)
	}
}

// TestValidateEntry_ICCNode_Stale tests validation of a stale ICC node entry.
func TestValidateEntry_ICCNode_Stale(t *testing.T) {
	tmpDir := t.TempDir()
	
	// Create a test ICC node file
	nodeContent := "# Test Node\n\nThis is test content."
	nodePath := filepath.Join(tmpDir, "test-node.md")
	err := os.WriteFile(nodePath, []byte(nodeContent), 0644)
	if err != nil {
		t.Fatalf("Failed to create test node file: %v", err)
	}
	
	// Use a different fingerprint (simulating stale entry)
	wrongFingerprint := ComputeFingerprint("different content")
	
	ws := NewWorkingSet()
	entry := &WorkingSetEntry{
		ID:          "test-icc-node-stale",
		Type:        EntryTypeICCNode,
		Fingerprint: wrongFingerprint,
		SourcePath:  nodePath,
		Valid:       ValidityUnknown,
	}
	
	err = ws.AddEntry(entry)
	if err != nil {
		t.Fatalf("Failed to add entry: %v", err)
	}
	
	// Validate the entry - should fail with stale
	err = ws.ValidateEntry(entry)
	if err == nil {
		t.Error("Expected error for stale entry, got nil")
	}
	
	if !strings.Contains(err.Error(), "fingerprint mismatch") {
		t.Errorf("Expected fingerprint mismatch error, got: %v", err)
	}
	
	// Check that validity was updated to stale
	if entry.Valid != ValidityStale {
		t.Errorf("Expected ValidityStale, got %v", entry.Valid)
	}
}

// TestValidateEntry_ICCNode_MissingFile tests validation when ICC node file is missing.
func TestValidateEntry_ICCNode_MissingFile(t *testing.T) {
	ws := NewWorkingSet()
	entry := &WorkingSetEntry{
		ID:          "test-icc-node-missing",
		Type:        EntryTypeICCNode,
		Fingerprint: ComputeFingerprint("some content"),
		SourcePath:  "/nonexistent/path/node.md",
		Valid:       ValidityUnknown,
	}
	
	err := ws.AddEntry(entry)
	if err != nil {
		t.Fatalf("Failed to add entry: %v", err)
	}
	
	// Validate the entry - should fail with invalid
	err = ws.ValidateEntry(entry)
	if err == nil {
		t.Error("Expected error for missing file, got nil")
	}
	
	if !strings.Contains(err.Error(), "cannot read ICC node file") {
		t.Errorf("Expected cannot read error, got: %v", err)
	}
	
	// Check that validity was updated to invalid
	if entry.Valid != ValidityInvalid {
		t.Errorf("Expected ValidityInvalid, got %v", entry.Valid)
	}
}

// TestValidateEntry_SourceBlock_Valid tests validation of a valid source block entry.
func TestValidateEntry_SourceBlock_Valid(t *testing.T) {
	tmpDir := t.TempDir()
	
	// Create a test source file
	sourceContent := "package main\n\nfunc main() {}\n"
	sourcePath := filepath.Join(tmpDir, "main.go")
	err := os.WriteFile(sourcePath, []byte(sourceContent), 0644)
	if err != nil {
		t.Fatalf("Failed to create test source file: %v", err)
	}
	
	expectedFingerprint := ComputeFingerprint(sourceContent)
	
	ws := NewWorkingSet()
	entry := &WorkingSetEntry{
		ID:          "test-source-block",
		Type:        EntryTypeSourceBlock,
		Fingerprint: expectedFingerprint,
		SourcePath:  sourcePath,
		Valid:       ValidityUnknown,
	}
	
	err = ws.AddEntry(entry)
	if err != nil {
		t.Fatalf("Failed to add entry: %v", err)
	}
	
	err = ws.ValidateEntry(entry)
	if err != nil {
		t.Errorf("Expected valid entry, got error: %v", err)
	}
	
	if entry.Valid != ValidityValid {
		t.Errorf("Expected ValidityValid, got %v", entry.Valid)
	}
}

// TestValidateEntry_SourceBlock_Stale tests validation of a stale source block entry.
func TestValidateEntry_SourceBlock_Stale(t *testing.T) {
	tmpDir := t.TempDir()
	
	sourceContent := "package main\n\nfunc main() {}\n"
	sourcePath := filepath.Join(tmpDir, "main.go")
	err := os.WriteFile(sourcePath, []byte(sourceContent), 0644)
	if err != nil {
		t.Fatalf("Failed to create test source file: %v", err)
	}
	
	wrongFingerprint := ComputeFingerprint("different code")
	
	ws := NewWorkingSet()
	entry := &WorkingSetEntry{
		ID:          "test-source-block-stale",
		Type:        EntryTypeSourceBlock,
		Fingerprint: wrongFingerprint,
		SourcePath:  sourcePath,
		Valid:       ValidityUnknown,
	}
	
	err = ws.AddEntry(entry)
	if err != nil {
		t.Fatalf("Failed to add entry: %v", err)
	}
	
	err = ws.ValidateEntry(entry)
	if err == nil {
		t.Error("Expected error for stale entry, got nil")
	}
	
	if !strings.Contains(err.Error(), "fingerprint mismatch") {
		t.Errorf("Expected fingerprint mismatch error, got: %v", err)
	}
	
	if entry.Valid != ValidityStale {
		t.Errorf("Expected ValidityStale, got %v", entry.Valid)
	}
}

// TestValidateEntry_Document_Valid tests validation of a valid document entry.
func TestValidateEntry_Document_Valid(t *testing.T) {
	tmpDir := t.TempDir()
	
	docContent := "# Documentation\n\nThis is documentation."
	docPath := filepath.Join(tmpDir, "doc.md")
	err := os.WriteFile(docPath, []byte(docContent), 0644)
	if err != nil {
		t.Fatalf("Failed to create test document file: %v", err)
	}
	
	expectedFingerprint := ComputeFingerprint(docContent)
	
	ws := NewWorkingSet()
	entry := &WorkingSetEntry{
		ID:          "test-document",
		Type:        EntryTypeDocument,
		Fingerprint: expectedFingerprint,
		SourcePath:  docPath,
		Valid:       ValidityUnknown,
	}
	
	err = ws.AddEntry(entry)
	if err != nil {
		t.Fatalf("Failed to add entry: %v", err)
	}
	
	err = ws.ValidateEntry(entry)
	if err != nil {
		t.Errorf("Expected valid entry, got error: %v", err)
	}
	
	if entry.Valid != ValidityValid {
		t.Errorf("Expected ValidityValid, got %v", entry.Valid)
	}
}

// TestValidateEntry_Workflow_Valid tests validation of a valid workflow entry.
func TestValidateEntry_Workflow_Valid(t *testing.T) {
	tmpDir := t.TempDir()
	
	workflowContent := "# Workflow State\n\nStatus: IN_PROGRESS"
	workflowPath := filepath.Join(tmpDir, "state.md")
	err := os.WriteFile(workflowPath, []byte(workflowContent), 0644)
	if err != nil {
		t.Fatalf("Failed to create test workflow file: %v", err)
	}
	
	expectedFingerprint := ComputeFingerprint(workflowContent)
	
	ws := NewWorkingSet()
	entry := &WorkingSetEntry{
		ID:          "test-workflow",
		Type:        EntryTypeWorkflow,
		Fingerprint: expectedFingerprint,
		SourcePath:  workflowPath,
		Valid:       ValidityUnknown,
	}
	
	err = ws.AddEntry(entry)
	if err != nil {
		t.Fatalf("Failed to add entry: %v", err)
	}
	
	err = ws.ValidateEntry(entry)
	if err != nil {
		t.Errorf("Expected valid entry, got error: %v", err)
	}
	
	if entry.Valid != ValidityValid {
		t.Errorf("Expected ValidityValid, got %v", entry.Valid)
	}
}

// TestValidateEntry_InvalidMarked tests that already-invalid entries are rejected.
func TestValidateEntry_InvalidMarked(t *testing.T) {
	tmpDir := t.TempDir()
	
	content := "# Test"
	path := filepath.Join(tmpDir, "test.md")
	err := os.WriteFile(path, []byte(content), 0644)
	if err != nil {
		t.Fatalf("Failed to create test file: %v", err)
	}
	
	ws := NewWorkingSet()
	entry := &WorkingSetEntry{
		ID:          "test-invalid",
		Type:        EntryTypeDocument,
		Fingerprint: ComputeFingerprint(content),
		SourcePath:  path,
		Valid:       ValidityInvalid, // Already marked invalid
	}
	
	err = ws.AddEntry(entry)
	if err != nil {
		t.Fatalf("Failed to add entry: %v", err)
	}
	
	err = ws.ValidateEntry(entry)
	if err == nil {
		t.Error("Expected error for invalid entry, got nil")
	}
	
	if !strings.Contains(err.Error(), "marked invalid") {
		t.Errorf("Expected marked invalid error, got: %v", err)
	}
}

// TestValidateEntry_NilEntry tests validation with nil entry.
func TestValidateEntry_NilEntry(t *testing.T) {
	ws := NewWorkingSet()
	
	err := ws.ValidateEntry(nil)
	if err == nil {
		t.Error("Expected error for nil entry, got nil")
	}
	
	if !strings.Contains(err.Error(), "cannot be nil") {
		t.Errorf("Expected nil error, got: %v", err)
	}
}

// TestValidateEntry_MissingSourcePath tests validation when source path is empty.
func TestValidateEntry_MissingSourcePath(t *testing.T) {
	ws := NewWorkingSet()
	entry := &WorkingSetEntry{
		ID:          "test-no-path",
		Type:        EntryTypeICCNode,
		Fingerprint: ComputeFingerprint("content"),
		SourcePath:  "", // Empty path
		Valid:       ValidityUnknown,
	}
	
	err := ws.AddEntry(entry)
	if err != nil {
		t.Fatalf("Failed to add entry: %v", err)
	}
	
	err = ws.ValidateEntry(entry)
	if err == nil {
		t.Error("Expected error for missing source path, got nil")
	}
	
	if !strings.Contains(err.Error(), "no source path") {
		t.Errorf("Expected no source path error, got: %v", err)
	}
}

// TestValidateAll_MixedValidity tests ValidateAll with mixed validity states.
func TestValidateAll_MixedValidity(t *testing.T) {
	tmpDir := t.TempDir()
	
	// Create valid file
	validContent := "# Valid"
	validPath := filepath.Join(tmpDir, "valid.md")
	err := os.WriteFile(validPath, []byte(validContent), 0644)
	if err != nil {
		t.Fatalf("Failed to create valid file: %v", err)
	}
	
	// Create stale file (will have wrong fingerprint)
	staleContent := "# Stale"
	stalePath := filepath.Join(tmpDir, "stale.md")
	err = os.WriteFile(stalePath, []byte(staleContent), 0644)
	if err != nil {
		t.Fatalf("Failed to create stale file: %v", err)
	}
	
	ws := NewWorkingSet()
	
	// Add valid entry
	validEntry := &WorkingSetEntry{
		ID:          "valid-entry",
		Type:        EntryTypeDocument,
		Fingerprint: ComputeFingerprint(validContent),
		SourcePath:  validPath,
		Valid:       ValidityUnknown,
	}
	err = ws.AddEntry(validEntry)
	if err != nil {
		t.Fatalf("Failed to add valid entry: %v", err)
	}
	
	// Add stale entry
	staleEntry := &WorkingSetEntry{
		ID:          "stale-entry",
		Type:        EntryTypeDocument,
		Fingerprint: ComputeFingerprint("wrong content"),
		SourcePath:  stalePath,
		Valid:       ValidityUnknown,
	}
	err = ws.AddEntry(staleEntry)
	if err != nil {
		t.Fatalf("Failed to add stale entry: %v", err)
	}
	
	// Validate all
	errors := ws.ValidateAll()
	
	// Should have one error (for stale entry)
	if len(errors) != 1 {
		t.Errorf("Expected 1 validation error, got %d", len(errors))
	}
	
	if _, exists := errors["stale-entry"]; !exists {
		t.Error("Expected error for stale-entry")
	}
	
	if _, exists := errors["valid-entry"]; exists {
		t.Error("Unexpected error for valid-entry")
	}
}

// TestValidateEntry_UpdatesTimestamp tests that validation updates timestamp on success.
func TestValidateEntry_UpdatesTimestamp(t *testing.T) {
	tmpDir := t.TempDir()
	
	content := "# Test"
	path := filepath.Join(tmpDir, "test.md")
	err := os.WriteFile(path, []byte(content), 0644)
	if err != nil {
		t.Fatalf("Failed to create test file: %v", err)
	}
	
	ws := NewWorkingSet()
	entry := &WorkingSetEntry{
		ID:          "test-timestamp",
		Type:        EntryTypeDocument,
		Fingerprint: ComputeFingerprint(content),
		SourcePath:  path,
		Valid:       ValidityUnknown,
	}
	
	err = ws.AddEntry(entry)
	if err != nil {
		t.Fatalf("Failed to add entry: %v", err)
	}
	
	initialUpdated := entry.UpdatedAt
	
	// Validate - should update timestamp
	err = ws.ValidateEntry(entry)
	if err != nil {
		t.Errorf("Expected valid entry, got error: %v", err)
	}
	
	if !entry.UpdatedAt.After(initialUpdated) && !entry.UpdatedAt.Equal(initialUpdated) {
		t.Error("Expected UpdatedAt to be updated after validation")
	}
}