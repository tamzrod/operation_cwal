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
Attempt: 1
`
	
	// Create task record
	tasksDir := filepath.Join(workflowDir, "tasks")
	os.MkdirAll(tasksDir, 0755)
	taskContent := `# V3-P001-R6-CHECKPOINT-CONSISTENCY

Package: V3-P001
Status: IN_PROGRESS
Package: V3-P001
`
	os.WriteFile(filepath.Join(tasksDir, "V3-P001-R6-CHECKPOINT-CONSISTENCY.md"), []byte(taskContent), 0644)
	
	// Create handoff.md with matching checkpoint
	handoffContent := `# CWAL V3 Handoff
Package ID: V3-P001
Checkpoint: 85
CURRENT: V3-P001-R6-CHECKPOINT-CONSISTENCY
Status: IN_PROGRESS
Package: V3-P001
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

// TestValidateCheckpointConsistency_CheckpointMismatch tests that state-only continuation
// ignores handoff.md checkpoint (handoff is not part of V3 governance).
func TestValidateCheckpointConsistency_CheckpointMismatch(t *testing.T) {
	tmpDir := t.TempDir()
	workflowDir := filepath.Join(tmpDir, "workflow", "v3")
	
	// State says checkpoint 85
	stateContent := `# CWAL V3 State
Package ID: V3-P001
Execution: ARMED_AUTONOMOUS
Checkpoint: 85

## CURRENT
Task: V3-P001-R6-CHECKPOINT-CONSISTENCY
Status: IN_PROGRESS
Attempt: 1
`
	
	// Task record exists
	tasksDir := filepath.Join(workflowDir, "tasks")
	os.MkdirAll(tasksDir, 0755)
	taskContent := `# V3-P001-R6-CHECKPOINT-CONSISTENCY
Status: IN_PROGRESS
Package: V3-P001
`
	os.WriteFile(filepath.Join(tasksDir, "V3-P001-R6-CHECKPOINT-CONSISTENCY.md"), []byte(taskContent), 0644)
	
	// Handoff says checkpoint 83 (mismatch) - but should be ignored in state-only continuation
	handoffContent := `# CWAL V3 Handoff
Checkpoint: 83
CURRENT: V3-P001-R6-CHECKPOINT-CONSISTENCY
`
	os.WriteFile(filepath.Join(workflowDir, "handoff.md"), []byte(handoffContent), 0644)
	
	os.WriteFile(filepath.Join(workflowDir, "state.md"), []byte(stateContent), 0644)
	
	// Validate consistency - should succeed because state-only continuation ignores handoff.md
	err := ValidateCheckpointConsistency(workflowDir)
	if err != nil {
		t.Errorf("ValidateCheckpointConsistency() should have succeeded (handoff ignored), got error: %v", err)
	}
}

// TestValidateCheckpointConsistency_MissingTaskRecord tests that missing task record is detected.
func TestValidateCheckpointConsistency_MissingTaskRecord(t *testing.T) {
	tmpDir := t.TempDir()
	workflowDir := filepath.Join(tmpDir, "workflow", "v3")
	os.MkdirAll(workflowDir, 0755)
	
	stateContent := `# CWAL V3 State
Package ID: V3-P001
Execution: ARMED_AUTONOMOUS
Checkpoint: 85

## CURRENT
Task: V3-P001-R6-MISSING-TASK
Status: IN_PROGRESS
Attempt: 1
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

// TestValidateCheckpointConsistency_CurrentTaskMismatch tests that state-only continuation
// ignores handoff.md CURRENT task (handoff is not part of V3 governance).
func TestValidateCheckpointConsistency_CurrentTaskMismatch(t *testing.T) {
	tmpDir := t.TempDir()
	workflowDir := filepath.Join(tmpDir, "workflow", "v3")
	
	stateContent := `# CWAL V3 State
Package ID: V3-P001
Execution: ARMED_AUTONOMOUS
Checkpoint: 85

## CURRENT
Task: V3-P001-R6-CHECKPOINT-CONSISTENCY
Status: IN_PROGRESS
Attempt: 1
`
	
	tasksDir := filepath.Join(workflowDir, "tasks")
	os.MkdirAll(tasksDir, 0755)
	taskContent := `# V3-P001-R6-CHECKPOINT-CONSISTENCY
Status: IN_PROGRESS
Package: V3-P001
`
	os.WriteFile(filepath.Join(tasksDir, "V3-P001-R6-CHECKPOINT-CONSISTENCY.md"), []byte(taskContent), 0644)
	
	// Handoff references different task - but should be ignored in state-only continuation
	handoffContent := `# CWAL V3 Handoff
Checkpoint: 85
CURRENT: V3-P001-R6-DIFFERENT-TASK
`
	os.WriteFile(filepath.Join(workflowDir, "handoff.md"), []byte(handoffContent), 0644)
	os.WriteFile(filepath.Join(workflowDir, "state.md"), []byte(stateContent), 0644)
	
	// Validation should succeed because state-only continuation ignores handoff.md
	err := ValidateCheckpointConsistency(workflowDir)
	if err != nil {
		t.Errorf("ValidateCheckpointConsistency() should have succeeded (handoff ignored), got error: %v", err)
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
Package: V3-P001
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
Version: 3
Package ID: V3-P001
Status: TASK_IN_PROGRESS
Execution: ARMED_AUTONOMOUS
Checkpoint: 85

## CURRENT
Task: V3-P001-R6-CHECKPOINT-CONSISTENCY
Status: IN_PROGRESS
Attempt: 1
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
	
	if identity.Status != "IN_PROGRESS" {
		t.Errorf("Expected status 'IN_PROGRESS', got %q", identity.Status)
	}
	
	if identity.PackageID != "V3-P001" {
		t.Errorf("Expected package ID 'V3-P001', got %q", identity.PackageID)
	}
	
	if identity.Execution != "ARMED_AUTONOMOUS" {
		t.Errorf("Expected execution 'ARMED_AUTONOMOUS', got %q", identity.Execution)
	}
	
	if !identity.HasAttempt || identity.Attempt != 1 {
		t.Errorf("Expected attempt 1, got %d (hasAttempt=%v)", identity.Attempt, identity.HasAttempt)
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