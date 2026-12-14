package v3

import (
	"os"
	"path/filepath"
	"testing"
)

// TestValidateCheckpointConsistency_CoherentMetadata tests that consistent metadata passes validation.
func TestValidateCheckpointConsistency_CoherentMetadata(t *testing.T) {
	// Create temporary workflow directory structure
	tmpDir := t.TempDir()
	workflowDir := filepath.Join(tmpDir, "workflow", "v3")
	
	// Create state.md with coherent checkpoint identity
	stateContent := `# CWAL V3 State
Version: 3
Package ID: V3-P001
Status: TASK_IN_PROGRESS
Execution: ARMED_AUTONOMOUS
Checkpoint: 85

## CURRENT
Task: V3-P001-R6-CHECKPOINT-CONSISTENCY
Status: IN_PROGRESS
`
	
	// Create task record
	tasksDir := filepath.Join(workflowDir, "tasks")
	os.MkdirAll(tasksDir, 0755)
	taskContent := `# V3-P001-R6-CHECKPOINT-CONSISTENCY

Package: V3-P001
Status: IN_PROGRESS
`
	os.WriteFile(filepath.Join(tasksDir, "V3-P001-R6-CHECKPOINT-CONSISTENCY.md"), []byte(taskContent), 0644)
	
	// Create handoff.md with matching checkpoint
	handoffContent := `# CWAL V3 Handoff
Package ID: V3-P001
Checkpoint: 85
CURRENT: V3-P001-R6-CHECKPOINT-CONSISTENCY
Status: IN_PROGRESS
`
	os.WriteFile(filepath.Join(workflowDir, "handoff.md"), []byte(handoffContent), 0644)
	
	// Write state file
	os.WriteFile(filepath.Join(workflowDir, "state.md"), []byte(stateContent), 0644)
	
	// Validate consistency - should pass
	err := ValidateCheckpointConsistency(workflowDir)
	if err != nil {
		t.Errorf("ValidateCheckpointConsistency() failed for coherent metadata: %v", err)
	}
}

// TestValidateCheckpointConsistency_CheckpointMismatch tests that checkpoint number mismatch is detected.
func TestValidateCheckpointConsistency_CheckpointMismatch(t *testing.T) {
	tmpDir := t.TempDir()
	workflowDir := filepath.Join(tmpDir, "workflow", "v3")
	
	// State says checkpoint 85
	stateContent := `# CWAL V3 State
Checkpoint: 85

## CURRENT
Task: V3-P001-R6-CHECKPOINT-CONSISTENCY
Status: IN_PROGRESS
`
	
	// Task record exists
	tasksDir := filepath.Join(workflowDir, "tasks")
	os.MkdirAll(tasksDir, 0755)
	taskContent := `# V3-P001-R6-CHECKPOINT-CONSISTENCY
Status: IN_PROGRESS
`
	os.WriteFile(filepath.Join(tasksDir, "V3-P001-R6-CHECKPOINT-CONSISTENCY.md"), []byte(taskContent), 0644)
	
	// Handoff says checkpoint 83 (mismatch - CP84-RESUME-LOOP-1 style defect)
	handoffContent := `# CWAL V3 Handoff
Checkpoint: 83
CURRENT: V3-P001-R6-CHECKPOINT-CONSISTENCY
`
	os.WriteFile(filepath.Join(workflowDir, "handoff.md"), []byte(handoffContent), 0644)
	
	os.WriteFile(filepath.Join(workflowDir, "state.md"), []byte(stateContent), 0644)
	
	// Validate consistency - should fail with precise error
	err := ValidateCheckpointConsistency(workflowDir)
	if err == nil {
		t.Error("ValidateCheckpointConsistency() should have failed for checkpoint mismatch")
		return
	}
	
	consistencyErr, ok := err.(*CheckpointConsistencyError)
	if !ok {
		t.Errorf("Expected CheckpointConsistencyError, got %T: %v", err, err)
		return
	}
	
	if consistencyErr.Field != "checkpoint_number" {
		t.Errorf("Expected field 'checkpoint_number', got %q", consistencyErr.Field)
	}
	
	if consistencyErr.Expected != "85" {
		t.Errorf("Expected '85', got %q", consistencyErr.Expected)
	}
	
	if consistencyErr.Actual != "83" {
		t.Errorf("Expected '83', got %q", consistencyErr.Actual)
	}
}

// TestValidateCheckpointConsistency_MissingTaskRecord tests that missing task record is detected.
func TestValidateCheckpointConsistency_MissingTaskRecord(t *testing.T) {
	tmpDir := t.TempDir()
	workflowDir := filepath.Join(tmpDir, "workflow", "v3")
	os.MkdirAll(workflowDir, 0755)
	
	stateContent := `# CWAL V3 State
Checkpoint: 85

## CURRENT
Task: V3-P001-R6-MISSING-TASK
Status: IN_PROGRESS
`
	
	// No task record created
	
	handoffContent := `# CWAL V3 Handoff
Checkpoint: 85
CURRENT: V3-P001-R6-MISSING-TASK
`
	os.WriteFile(filepath.Join(workflowDir, "handoff.md"), []byte(handoffContent), 0644)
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

// TestValidateCheckpointConsistency_CurrentTaskMismatch tests that CURRENT task mismatch is detected.
func TestValidateCheckpointConsistency_CurrentTaskMismatch(t *testing.T) {
	tmpDir := t.TempDir()
	workflowDir := filepath.Join(tmpDir, "workflow", "v3")
	
	stateContent := `# CWAL V3 State
Checkpoint: 85

## CURRENT
Task: V3-P001-R6-CHECKPOINT-CONSISTENCY
Status: IN_PROGRESS
`
	
	tasksDir := filepath.Join(workflowDir, "tasks")
	os.MkdirAll(tasksDir, 0755)
	taskContent := `# V3-P001-R6-CHECKPOINT-CONSISTENCY
Status: IN_PROGRESS
`
	os.WriteFile(filepath.Join(tasksDir, "V3-P001-R6-CHECKPOINT-CONSISTENCY.md"), []byte(taskContent), 0644)
	
	// Handoff references different task
	handoffContent := `# CWAL V3 Handoff
Checkpoint: 85
CURRENT: V3-P001-R6-DIFFERENT-TASK
`
	os.WriteFile(filepath.Join(workflowDir, "handoff.md"), []byte(handoffContent), 0644)
	os.WriteFile(filepath.Join(workflowDir, "state.md"), []byte(stateContent), 0644)
	
	err := ValidateCheckpointConsistency(workflowDir)
	if err == nil {
		t.Error("ValidateCheckpointConsistency() should have failed for CURRENT task mismatch")
		return
	}
	
	consistencyErr, ok := err.(*CheckpointConsistencyError)
	if !ok {
		t.Errorf("Expected CheckpointConsistencyError, got %T: %v", err, err)
		return
	}
	
	if consistencyErr.Field != "current_task" {
		t.Errorf("Expected field 'current_task', got %q", consistencyErr.Field)
	}
}

// TestValidateCheckpointConsistency_MissingStateFile tests that missing state file is detected.
func TestValidateCheckpointConsistency_MissingStateFile(t *testing.T) {
	tmpDir := t.TempDir()
	workflowDir := filepath.Join(tmpDir, "workflow", "v3")
	
	// No state.md created
	
	err := ValidateCheckpointConsistency(workflowDir)
	if err == nil {
		t.Error("ValidateCheckpointConsistency() should have failed for missing state file")
		return
	}
	
	// Should be a regular error, not CheckpointConsistencyError
	_, ok := err.(*CheckpointConsistencyError)
	if ok {
		t.Error("Expected regular error for missing state file, got CheckpointConsistencyError")
	}
}

// TestValidateCheckpointConsistency_InvalidCheckpointNumber tests that invalid checkpoint number is detected.
func TestValidateCheckpointConsistency_InvalidCheckpointNumber(t *testing.T) {
	tmpDir := t.TempDir()
	workflowDir := filepath.Join(tmpDir, "workflow", "v3")
	
	stateContent := `# CWAL V3 State
Checkpoint: not-a-number

## CURRENT
Task: V3-P001-R6-TEST
Status: IN_PROGRESS
`
	
	os.WriteFile(filepath.Join(workflowDir, "state.md"), []byte(stateContent), 0644)
	
	err := ValidateCheckpointConsistency(workflowDir)
	if err == nil {
		t.Error("ValidateCheckpointConsistency() should have failed for invalid checkpoint number")
		return
	}
}

// TestValidateCheckpointRecordConsistency_MatchingRecord tests that matching checkpoint record passes.
func TestValidateCheckpointRecordConsistency_MatchingRecord(t *testing.T) {
	tmpDir := t.TempDir()
	workflowDir := filepath.Join(tmpDir, "workflow", "v3")
	
	checkpointsDir := filepath.Join(workflowDir, "checkpoints")
	os.MkdirAll(checkpointsDir, 0755)
	
	recordContent := `# CP85 Checkpoint Record
Checkpoint: 85
Package: V3-P001
`
	os.WriteFile(filepath.Join(checkpointsDir, "CP85.md"), []byte(recordContent), 0644)
	
	err := ValidateCheckpointRecordConsistency(workflowDir, 85)
	if err != nil {
		t.Errorf("ValidateCheckpointRecordConsistency() failed for matching record: %v", err)
	}
}

// TestValidateCheckpointRecordConsistency_MismatchedRecord tests that mismatched checkpoint record is detected.
func TestValidateCheckpointRecordConsistency_MismatchedRecord(t *testing.T) {
	tmpDir := t.TempDir()
	workflowDir := filepath.Join(tmpDir, "workflow", "v3")
	
	checkpointsDir := filepath.Join(workflowDir, "checkpoints")
	os.MkdirAll(checkpointsDir, 0755)
	
	// Record says CP84 but we're validating CP85
	recordContent := `# CP84 Checkpoint Record
Checkpoint: 84
`
	os.WriteFile(filepath.Join(checkpointsDir, "CP85.md"), []byte(recordContent), 0644)
	
	err := ValidateCheckpointRecordConsistency(workflowDir, 85)
	if err == nil {
		t.Error("ValidateCheckpointRecordConsistency() should have failed for mismatched record")
		return
	}
	
	consistencyErr, ok := err.(*CheckpointConsistencyError)
	if !ok {
		t.Errorf("Expected CheckpointConsistencyError, got %T: %v", err, err)
		return
	}
	
	if consistencyErr.Field != "checkpoint_number" {
		t.Errorf("Expected field 'checkpoint_number', got %q", consistencyErr.Field)
	}
}

// TestValidateCheckpointRecordConsistency_MissingRecord tests that missing checkpoint record is detected.
func TestValidateCheckpointRecordConsistency_MissingRecord(t *testing.T) {
	tmpDir := t.TempDir()
	workflowDir := filepath.Join(tmpDir, "workflow", "v3")
	
	// No checkpoint record created
	
	err := ValidateCheckpointRecordConsistency(workflowDir, 85)
	if err == nil {
		t.Error("ValidateCheckpointRecordConsistency() should have failed for missing record")
		return
	}
	
	consistencyErr, ok := err.(*CheckpointConsistencyError)
	if !ok {
		t.Errorf("Expected CheckpointConsistencyError, got %T: %v", err, err)
		return
	}
	
	if consistencyErr.Field != "checkpoint_record_exists" {
		t.Errorf("Expected field 'checkpoint_record_exists', got %q", consistencyErr.Field)
	}
}

// TestExtractCheckpointIdentity tests the identity extraction from state content.
func TestExtractCheckpointIdentity(t *testing.T) {
	content := `# CWAL V3 State
Version: 2
Package ID: V3-P001
Status: TASK_IN_PROGRESS
Execution: ARMED_AUTONOMOUS
Checkpoint: 85

## CURRENT
Task: V3-P001-R6-CHECKPOINT-CONSISTENCY
Status: IN_PROGRESS
`
	
	identity, err := extractCheckpointIdentity(content)
	if err != nil {
		t.Fatalf("extractCheckpointIdentity() failed: %v", err)
	}
	
	if identity.CheckpointNumber != 85 {
		t.Errorf("Expected checkpoint 85, got %d", identity.CheckpointNumber)
	}
	
	if identity.CurrentTask != "V3-P001-R6-CHECKPOINT-CONSISTENCY" {
		t.Errorf("Expected task 'V3-P001-R6-CHECKPOINT-CONSISTENCY', got %q", identity.CurrentTask)
	}
	
	if identity.Status != "TASK_IN_PROGRESS" {
		t.Errorf("Expected status 'TASK_IN_PROGRESS', got %q", identity.Status)
	}
}

// TestExtractHandoffCheckpoint tests checkpoint extraction from handoff content.
func TestExtractHandoffCheckpoint(t *testing.T) {
	content := `# CWAL V3 Handoff
Package ID: V3-P001
Checkpoint: 85
Date: 2026-12-14
`
	
	checkpoint, err := extractHandoffCheckpoint(content)
	if err != nil {
		t.Fatalf("extractHandoffCheckpoint() failed: %v", err)
	}
	
	if checkpoint != 85 {
		t.Errorf("Expected checkpoint 85, got %d", checkpoint)
	}
}

// TestExtractRecordCheckpoint tests checkpoint extraction from CP*.md record.
func TestExtractRecordCheckpoint(t *testing.T) {
	tests := []struct {
		name     string
		content  string
		expected int
	}{
		{
			name:     "Checkpoint: format",
			content:  "# Checkpoint Record\nCheckpoint: 85\n",
			expected: 85,
		},
		{
			name:     "CP prefix format",
			content:  "# CP85 Checkpoint\nSome content\n",
			expected: 85,
		},
		{
			name:     "No checkpoint found",
			content:  "# Some Record\nNo checkpoint here\n",
			expected: 0,
		},
	}
	
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			result := extractRecordCheckpoint(tt.content)
			if result != tt.expected {
				t.Errorf("extractRecordCheckpoint() = %d, expected %d", result, tt.expected)
			}
		})
	}
}