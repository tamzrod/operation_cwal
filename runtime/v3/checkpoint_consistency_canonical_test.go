package v3

import (
	"os"
	"path/filepath"
	"testing"
)

// TestValidateCheckpointConsistency_ObjectiveOnlyTaskRecord tests that a task record
// containing only objective/evidence/acceptance (no Status field) passes validation.
func TestValidateCheckpointConsistency_ObjectiveOnlyTaskRecord(t *testing.T) {
	tmpDir := t.TempDir()
	workflowDir := filepath.Join(tmpDir, "workflow", "v3")
	
	stateContent := `# CWAL V3 State
Version: 3
Package ID: V3-P001
Status: TASK_IN_PROGRESS
Execution: ARMED_AUTONOMOUS
Checkpoint: 126

## CURRENT
Task: V3-P001-STATE-VALIDATION
Status: IN_PROGRESS
Attempt: 1
`
	
	tasksDir := filepath.Join(workflowDir, "tasks")
	os.MkdirAll(tasksDir, 0755)
	
	// Task record with only objective/evidence/acceptance - no Status field
	taskContent := `# Canonical V3 state validation and attempt registration

Objective: fix the actual state-only preflight contract before further migration integration.

Acceptance: actual objective-only V3 task fixture passes; exact CURRENT section and canonical task pointer checked.
`
	os.WriteFile(filepath.Join(tasksDir, "V3-P001-STATE-VALIDATION.md"), []byte(taskContent), 0644)
	os.WriteFile(filepath.Join(workflowDir, "state.md"), []byte(stateContent), 0644)
	
	err := ValidateCheckpointConsistency(workflowDir)
	if err != nil {
		t.Errorf("ValidateCheckpointConsistency() failed for objective-only task record: %v", err)
	}
}

// TestValidateCheckpointConsistency_MissingAttempt tests that missing Attempt field is detected.
func TestValidateCheckpointConsistency_MissingAttempt(t *testing.T) {
	tmpDir := t.TempDir()
	workflowDir := filepath.Join(tmpDir, "workflow", "v3")
	
	stateContent := `# CWAL V3 State
Version: 3
Package ID: V3-P001
Status: TASK_IN_PROGRESS
Execution: ARMED_AUTONOMOUS
Checkpoint: 126

## CURRENT
Task: V3-P001-STATE-VALIDATION
Status: IN_PROGRESS
Package: V3-P001
`
	
	tasksDir := filepath.Join(workflowDir, "tasks")
	os.MkdirAll(tasksDir, 0755)
	taskContent := `# Task
Objective: test
`
	os.WriteFile(filepath.Join(tasksDir, "V3-P001-STATE-VALIDATION.md"), []byte(taskContent), 0644)
	os.WriteFile(filepath.Join(workflowDir, "state.md"), []byte(stateContent), 0644)
	
	err := ValidateCheckpointConsistency(workflowDir)
	if err == nil {
		t.Error("ValidateCheckpointConsistency() should have failed for missing Attempt field")
		return
	}
	
	consistencyErr, ok := err.(*CheckpointConsistencyError)
	if !ok {
		t.Errorf("Expected CheckpointConsistencyError, got %T: %v", err, err)
		return
	}
	
	if consistencyErr.Field != "attempt" {
		t.Errorf("Expected field 'attempt', got %q", consistencyErr.Field)
	}
}

// TestValidateCheckpointConsistency_NegativeAttempt tests that negative Attempt is detected.
func TestValidateCheckpointConsistency_NegativeAttempt(t *testing.T) {
	tmpDir := t.TempDir()
	workflowDir := filepath.Join(tmpDir, "workflow", "v3")
	
	stateContent := `# CWAL V3 State
Version: 3
Package ID: V3-P001
Status: TASK_IN_PROGRESS
Execution: ARMED_AUTONOMOUS
Checkpoint: 126

## CURRENT
Task: V3-P001-STATE-VALIDATION
Status: IN_PROGRESS
Attempt: -1
`
	
	tasksDir := filepath.Join(workflowDir, "tasks")
	os.MkdirAll(tasksDir, 0755)
	taskContent := `# Task
Objective: test
`
	os.WriteFile(filepath.Join(tasksDir, "V3-P001-STATE-VALIDATION.md"), []byte(taskContent), 0644)
	os.WriteFile(filepath.Join(workflowDir, "state.md"), []byte(stateContent), 0644)
	
	err := ValidateCheckpointConsistency(workflowDir)
	if err == nil {
		t.Error("ValidateCheckpointConsistency() should have failed for negative Attempt")
		return
	}
}

// TestValidateCheckpointConsistency_DuplicateAttempt tests that duplicate Attempt fields are detected.
func TestValidateCheckpointConsistency_DuplicateAttempt(t *testing.T) {
	tmpDir := t.TempDir()
	workflowDir := filepath.Join(tmpDir, "workflow", "v3")
	
	stateContent := `# CWAL V3 State
Version: 3
Package ID: V3-P001
Status: TASK_IN_PROGRESS
Execution: ARMED_AUTONOMOUS
Checkpoint: 126

## CURRENT
Task: V3-P001-STATE-VALIDATION
Status: IN_PROGRESS
Attempt: 1
Attempt: 2
`
	
	tasksDir := filepath.Join(workflowDir, "tasks")
	os.MkdirAll(tasksDir, 0755)
	taskContent := `# Task
Objective: test
`
	os.WriteFile(filepath.Join(tasksDir, "V3-P001-STATE-VALIDATION.md"), []byte(taskContent), 0644)
	os.WriteFile(filepath.Join(workflowDir, "state.md"), []byte(stateContent), 0644)
	
	err := ValidateCheckpointConsistency(workflowDir)
	if err == nil {
		t.Error("ValidateCheckpointConsistency() should have failed for duplicate Attempt fields")
		return
	}
}

// TestValidateCheckpointConsistency_MissingCurrentStatus tests that missing CURRENT Status is detected.
func TestValidateCheckpointConsistency_MissingCurrentStatus(t *testing.T) {
	tmpDir := t.TempDir()
	workflowDir := filepath.Join(tmpDir, "workflow", "v3")
	
	stateContent := `# CWAL V3 State
Version: 3
Package ID: V3-P001
Status: TASK_IN_PROGRESS
Execution: ARMED_AUTONOMOUS
Checkpoint: 126

## CURRENT
Task: V3-P001-STATE-VALIDATION
Attempt: 1
`
	
	tasksDir := filepath.Join(workflowDir, "tasks")
	os.MkdirAll(tasksDir, 0755)
	taskContent := `# Task
Objective: test
`
	os.WriteFile(filepath.Join(tasksDir, "V3-P001-STATE-VALIDATION.md"), []byte(taskContent), 0644)
	os.WriteFile(filepath.Join(workflowDir, "state.md"), []byte(stateContent), 0644)
	
	err := ValidateCheckpointConsistency(workflowDir)
	if err == nil {
		t.Error("ValidateCheckpointConsistency() should have failed for missing CURRENT Status")
		return
	}
	
	consistencyErr, ok := err.(*CheckpointConsistencyError)
	if !ok {
		t.Errorf("Expected CheckpointConsistencyError, got %T: %v", err, err)
		return
	}
	
	if consistencyErr.Field != "current_status" {
		t.Errorf("Expected field 'current_status', got %q", consistencyErr.Field)
	}
}

// TestValidateCheckpointConsistency_MissingTaskRecordPath tests that missing Task record path is detected.
func TestValidateCheckpointConsistency_MissingTaskRecordPath(t *testing.T) {
	tmpDir := t.TempDir()
	workflowDir := filepath.Join(tmpDir, "workflow", "v3")
	
	stateContent := `# CWAL V3 State
Version: 3
Package ID: V3-P001
Status: TASK_IN_PROGRESS
Execution: ARMED_AUTONOMOUS
Checkpoint: 126

## CURRENT
Task: V3-P001-STATE-VALIDATION
Status: IN_PROGRESS
Attempt: 1
`
	
	// Create workflow directory and state file, but no task record
	os.MkdirAll(workflowDir, 0755)
	os.WriteFile(filepath.Join(workflowDir, "state.md"), []byte(stateContent), 0644)
	
	err := ValidateCheckpointConsistency(workflowDir)
	if err == nil {
		t.Error("ValidateCheckpointConsistency() should have failed for missing task record")
		return
	}
	
	consistencyErr, ok := err.(*CheckpointConsistencyError)
	if !ok {
		t.Errorf("Expected CheckpointConsistencyError, got %T: %v", err, err)
		return
	}
	
	if consistencyErr.Field != "task_record_exists" {
		t.Errorf("Expected field 'task_record_exists', got %q", consistencyErr.Field)
	}
}

// TestValidateCheckpointConsistency_UnsafeTaskPath tests that unsafe task paths are rejected.
func TestValidateCheckpointConsistency_UnsafeTaskPath(t *testing.T) {
	tmpDir := t.TempDir()
	workflowDir := filepath.Join(tmpDir, "workflow", "v3")
	
	stateContent := `# CWAL V3 State
Version: 3
Package ID: V3-P001
Status: TASK_IN_PROGRESS
Execution: ARMED_AUTONOMOUS
Checkpoint: 126

## CURRENT
Task: ../../../etc/passwd
Status: IN_PROGRESS
Attempt: 1
`
	
	os.WriteFile(filepath.Join(workflowDir, "state.md"), []byte(stateContent), 0644)
	
	err := ValidateCheckpointConsistency(workflowDir)
	if err == nil {
		t.Error("ValidateCheckpointConsistency() should have failed for unsafe task path")
		return
	}
}

// TestValidateCheckpointConsistency_MissingPackageID tests that missing Package ID is detected.
func TestValidateCheckpointConsistency_MissingPackageID(t *testing.T) {
	tmpDir := t.TempDir()
	workflowDir := filepath.Join(tmpDir, "workflow", "v3")
	
	stateContent := `# CWAL V3 State
Version: 3
Status: TASK_IN_PROGRESS
Execution: ARMED_AUTONOMOUS
Checkpoint: 126

## CURRENT
Task: V3-P001-STATE-VALIDATION
Status: IN_PROGRESS
Attempt: 1
`
	
	tasksDir := filepath.Join(workflowDir, "tasks")
	os.MkdirAll(tasksDir, 0755)
	taskContent := `# Task
Objective: test
`
	os.WriteFile(filepath.Join(tasksDir, "V3-P001-STATE-VALIDATION.md"), []byte(taskContent), 0644)
	os.WriteFile(filepath.Join(workflowDir, "state.md"), []byte(stateContent), 0644)
	
	err := ValidateCheckpointConsistency(workflowDir)
	if err == nil {
		t.Error("ValidateCheckpointConsistency() should have failed for missing Package ID")
		return
	}
}

// TestValidateCheckpointConsistency_MissingExecution tests that missing Execution field is detected.
func TestValidateCheckpointConsistency_MissingExecution(t *testing.T) {
	tmpDir := t.TempDir()
	workflowDir := filepath.Join(tmpDir, "workflow", "v3")
	
	stateContent := `# CWAL V3 State
Version: 3
Package ID: V3-P001
Status: TASK_IN_PROGRESS
Checkpoint: 126

## CURRENT
Task: V3-P001-STATE-VALIDATION
Status: IN_PROGRESS
Attempt: 1
`
	
	tasksDir := filepath.Join(workflowDir, "tasks")
	os.MkdirAll(tasksDir, 0755)
	taskContent := `# Task
Objective: test
`
	os.WriteFile(filepath.Join(tasksDir, "V3-P001-STATE-VALIDATION.md"), []byte(taskContent), 0644)
	os.WriteFile(filepath.Join(workflowDir, "state.md"), []byte(stateContent), 0644)
	
	err := ValidateCheckpointConsistency(workflowDir)
	if err == nil {
		t.Error("ValidateCheckpointConsistency() should have failed for missing Execution field")
		return
	}
}

// TestValidateCheckpointConsistency_InvalidCurrentStatus tests that invalid CURRENT Status is detected.
func TestValidateCheckpointConsistency_InvalidCurrentStatus(t *testing.T) {
	tmpDir := t.TempDir()
	workflowDir := filepath.Join(tmpDir, "workflow", "v3")
	
	stateContent := `# CWAL V3 State
Version: 3
Package ID: V3-P001
Status: TASK_IN_PROGRESS
Execution: ARMED_AUTONOMOUS
Checkpoint: 126

## CURRENT
Task: V3-P001-STATE-VALIDATION
Status: INVALID_STATUS_VALUE
Attempt: 1
`
	
	tasksDir := filepath.Join(workflowDir, "tasks")
	os.MkdirAll(tasksDir, 0755)
	taskContent := `# Task
Objective: test
`
	os.WriteFile(filepath.Join(tasksDir, "V3-P001-STATE-VALIDATION.md"), []byte(taskContent), 0644)
	os.WriteFile(filepath.Join(workflowDir, "state.md"), []byte(stateContent), 0644)
	
	err := ValidateCheckpointConsistency(workflowDir)
	if err == nil {
		t.Error("ValidateCheckpointConsistency() should have failed for invalid CURRENT Status")
		return
	}
}