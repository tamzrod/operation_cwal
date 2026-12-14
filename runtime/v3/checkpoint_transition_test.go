package v3

import (
	"os"
	"os/exec"
	"path/filepath"
	"testing"
)

// TestTransitionCheckpoint_Validation tests that transition validates required files.
func TestTransitionCheckpoint_Validation(t *testing.T) {
	tmpDir := t.TempDir()
	
	// Initialize a git repo for testing
	cmd := exec.Command("git", "init")
	cmd.Dir = tmpDir
	cmd.Run()
	
	req := &CheckpointTransitionRequest{
		WorkflowDir:    filepath.Join(tmpDir, "workflow", "v3"),
		CheckpointNum:  130,
		StatePath:      "workflow/v3/state.md",
		TaskRecordPath: "workflow/v3/tasks/test-task.md",
		CheckpointPath: "workflow/v3/checkpoints/CP130.md",
		CommitMessage:  "test transition",
	}
	
	// Should fail because files don't exist
	err := PrepareCheckpointTransition(tmpDir, req)
	if err == nil {
		t.Error("PrepareCheckpointTransition() should have failed for missing files")
	}
}

// TestTransitionCheckpoint_NilRequest tests that nil request is rejected.
func TestTransitionCheckpoint_NilRequest(t *testing.T) {
	tmpDir := t.TempDir()
	
	err := PrepareCheckpointTransition(tmpDir, nil)
	if err == nil {
		t.Error("PrepareCheckpointTransition() should have failed for nil request")
	}
}

// TestTransitionCheckpoint_DirectoryAsFile tests that directories are rejected.
func TestTransitionCheckpoint_DirectoryAsFile(t *testing.T) {
	tmpDir := t.TempDir()
	
	// Create a directory where a file is expected
	dirPath := filepath.Join(tmpDir, "workflow", "v3")
	os.MkdirAll(dirPath, 0755)
	
	req := &CheckpointTransitionRequest{
		WorkflowDir:    dirPath,
		CheckpointNum:  130,
		StatePath:      "workflow/v3", // This is a directory, not a file
		TaskRecordPath: "workflow/v3/tasks/test-task.md",
		CheckpointPath: "workflow/v3/checkpoints/CP130.md",
		CommitMessage:  "test transition",
	}
	
	err := PrepareCheckpointTransition(tmpDir, req)
	if err == nil {
		t.Error("PrepareCheckpointTransition() should have failed for directory as file")
	}
}

// TestCheckpointTransitionRequest_Structure tests that the request structure is well-formed.
func TestCheckpointTransitionRequest_Structure(t *testing.T) {
	req := &CheckpointTransitionRequest{
		WorkflowDir:    "workflow/v3",
		CheckpointNum:  130,
		StatePath:      "workflow/v3/state.md",
		TaskRecordPath: "workflow/v3/tasks/test-task.md",
		CheckpointPath: "workflow/v3/checkpoints/CP130.md",
		CommitMessage:  "test commit message",
		AdditionalFiles: []string{"runtime/v3/test.go"},
	}
	
	if req.CheckpointNum != 130 {
		t.Errorf("Expected checkpoint 130, got %d", req.CheckpointNum)
	}
	
	if len(req.AdditionalFiles) != 1 {
		t.Errorf("Expected 1 additional file, got %d", len(req.AdditionalFiles))
	}
}

// TestCheckpointTransitionResult_Structure tests that the result structure is well-formed.
func TestCheckpointTransitionResult_Structure(t *testing.T) {
	result := &CheckpointTransitionResult{
		CommitSHA:    "abc123def456",
		PushedTo:     "origin/v3-preparation",
		RemoteSHA:    "abc123def456",
		FilesChanged: []string{"workflow/v3/state.md", "workflow/v3/checkpoints/CP130.md"},
	}
	
	if result.CommitSHA != result.RemoteSHA {
		t.Error("CommitSHA and RemoteSHA should match for successful transition")
	}
	
	if len(result.FilesChanged) != 2 {
		t.Errorf("Expected 2 changed files, got %d", len(result.FilesChanged))
	}
}

// TestCheckpointTransitionError_Error tests error message formatting.
func TestCheckpointTransitionError_Error(t *testing.T) {
	err := &CheckpointTransitionError{
		Stage:   "push",
		Reason:  "failed to push to upstream",
		Details: "network error",
	}
	
	errMsg := err.Error()
	if errMsg == "" {
		t.Error("Error() should return non-empty message")
	}
}

// TestCollectChangedFiles tests that changed files are collected correctly.
func TestCollectChangedFiles(t *testing.T) {
	req := &CheckpointTransitionRequest{
		StatePath:      "workflow/v3/state.md",
		TaskRecordPath: "workflow/v3/tasks/test-task.md",
		CheckpointPath: "workflow/v3/checkpoints/CP130.md",
		AdditionalFiles: []string{"runtime/v3/test.go", "docs/update.md"},
	}
	
	files := collectChangedFiles(req)
	
	expectedCount := 5 // state + task + checkpoint + 2 additional
	if len(files) != expectedCount {
		t.Errorf("Expected %d files, got %d", expectedCount, len(files))
	}
}