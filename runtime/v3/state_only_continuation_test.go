package v3

import (
	"os"
	"path/filepath"
	"testing"
)

// TestStateOnlyContinuationWithoutHandoff verifies that checkpoint consistency
// validation succeeds when handoff.md is absent but state.md is complete.
func TestStateOnlyContinuationWithoutHandoff(t *testing.T) {
	tmpDir := t.TempDir()
	workflowDir := filepath.Join(tmpDir, "workflow", "v2")
	tasksDir := filepath.Join(workflowDir, "tasks")

	if err := os.MkdirAll(tasksDir, 0755); err != nil {
		t.Fatalf("failed to create tasks directory: %v", err)
	}

	// Create state.md with complete checkpoint identity including attempt
	stateContent := `# CWAL V2 State
Version: 2
Package ID: V3-P001
Status: TASK_IN_PROGRESS
Execution: ARMED_AUTONOMOUS
Checkpoint: 117

## CURRENT
Task: V3-P001-TEST-TASK
Status: IN_PROGRESS
Attempt: 1
`

	if err := os.WriteFile(filepath.Join(workflowDir, "state.md"), []byte(stateContent), 0644); err != nil {
		t.Fatalf("failed to write state.md: %v", err)
	}

	// Create task record
	taskContent := `# Test Task
Status: IN_PROGRESS
Attempt: 1
`
	if err := os.WriteFile(filepath.Join(tasksDir, "V3-P001-TEST-TASK.md"), []byte(taskContent), 0644); err != nil {
		t.Fatalf("failed to write task record: %v", err)
	}

	// No handoff.md created - this should succeed for state-only continuation
	err := ValidateCheckpointConsistency(workflowDir)
	if err != nil {
		t.Errorf("expected validation to succeed without handoff.md, got error: %v", err)
	}
}

// TestStateOnlyContinuationWithAttemptExtraction verifies that attempt is
// correctly extracted from state.md CURRENT section.
func TestStateOnlyContinuationWithAttemptExtraction(t *testing.T) {
	tmpDir := t.TempDir()
	workflowDir := filepath.Join(tmpDir, "workflow", "v2")
	tasksDir := filepath.Join(workflowDir, "tasks")

	if err := os.MkdirAll(tasksDir, 0755); err != nil {
		t.Fatalf("failed to create tasks directory: %v", err)
	}

	stateContent := `# CWAL V2 State
Version: 2
Package ID: V3-P001
Status: TASK_IN_PROGRESS
Execution: ARMED_AUTONOMOUS
Checkpoint: 117

## CURRENT
Task: V3-P001-TEST-TASK
Status: IN_PROGRESS
Attempt: 3
`

	if err := os.WriteFile(filepath.Join(workflowDir, "state.md"), []byte(stateContent), 0644); err != nil {
		t.Fatalf("failed to write state.md: %v", err)
	}

	taskContent := `# Test Task
Status: IN_PROGRESS
Attempt: 3
`
	if err := os.WriteFile(filepath.Join(tasksDir, "V3-P001-TEST-TASK.md"), []byte(taskContent), 0644); err != nil {
		t.Fatalf("failed to write task record: %v", err)
	}

	// Extract identity and verify attempt is parsed correctly
	statePath := filepath.Join(workflowDir, "state.md")
	stateContentBytes, err := os.ReadFile(statePath)
	if err != nil {
		t.Fatalf("failed to read state file: %v", err)
	}

	identity, err := extractCheckpointIdentity(string(stateContentBytes))
	if err != nil {
		t.Fatalf("failed to extract checkpoint identity: %v", err)
	}

	if identity.Attempt != 3 {
		t.Errorf("expected attempt 3, got %d", identity.Attempt)
	}

	if identity.CheckpointNumber != 117 {
		t.Errorf("expected checkpoint 117, got %d", identity.CheckpointNumber)
	}

	if identity.CurrentTask != "V3-P001-TEST-TASK" {
		t.Errorf("expected task V3-P001-TEST-TASK, got %s", identity.CurrentTask)
	}
}

// TestStateOnlyContinuationWithAttemptDescription verifies that attempt with
// description (e.g., "1 (registered)") is parsed correctly.
func TestStateOnlyContinuationWithAttemptDescription(t *testing.T) {
	tmpDir := t.TempDir()
	workflowDir := filepath.Join(tmpDir, "workflow", "v2")
	tasksDir := filepath.Join(workflowDir, "tasks")

	if err := os.MkdirAll(tasksDir, 0755); err != nil {
		t.Fatalf("failed to create tasks directory: %v", err)
	}

	stateContent := `# CWAL V2 State
Version: 2
Package ID: V3-P001
Status: TASK_IN_PROGRESS
Execution: ARMED_AUTONOMOUS
Checkpoint: 117

## CURRENT
Task: V3-P001-TEST-TASK
Status: IN_PROGRESS
Attempt: 2 (registered on execution)
`

	if err := os.WriteFile(filepath.Join(workflowDir, "state.md"), []byte(stateContent), 0644); err != nil {
		t.Fatalf("failed to write state.md: %v", err)
	}

	taskContent := `# Test Task
Status: IN_PROGRESS
Attempt: 2
`
	if err := os.WriteFile(filepath.Join(tasksDir, "V3-P001-TEST-TASK.md"), []byte(taskContent), 0644); err != nil {
		t.Fatalf("failed to write task record: %v", err)
	}

	// Extract identity and verify attempt is parsed correctly despite description
	statePath := filepath.Join(workflowDir, "state.md")
	stateContentBytes, err := os.ReadFile(statePath)
	if err != nil {
		t.Fatalf("failed to read state file: %v", err)
	}

	identity, err := extractCheckpointIdentity(string(stateContentBytes))
	if err != nil {
		t.Fatalf("failed to extract checkpoint identity: %v", err)
	}

	if identity.Attempt != 2 {
		t.Errorf("expected attempt 2, got %d", identity.Attempt)
	}
}

// TestStateOnlyContinuationWithStaleHandoff verifies that state-only continuation
// ignores handoff.md entirely (handoff is not part of V3 governance).
func TestStateOnlyContinuationWithStaleHandoff(t *testing.T) {
	tmpDir := t.TempDir()
	workflowDir := filepath.Join(tmpDir, "workflow", "v3")
	tasksDir := filepath.Join(workflowDir, "tasks")

	if err := os.MkdirAll(tasksDir, 0755); err != nil {
		t.Fatalf("failed to create tasks directory: %v", err)
	}

	// State says checkpoint 117
	stateContent := `# CWAL V3 State
Version: 3
Package ID: V3-P001
Status: TASK_IN_PROGRESS
Execution: ARMED_AUTONOMOUS
Checkpoint: 117

## CURRENT
Task: V3-P001-TEST-TASK
Status: IN_PROGRESS
Attempt: 1
`

	if err := os.WriteFile(filepath.Join(workflowDir, "state.md"), []byte(stateContent), 0644); err != nil {
		t.Fatalf("failed to write state.md: %v", err)
	}

	taskContent := `# Test Task
Status: IN_PROGRESS
Attempt: 1
`
	if err := os.WriteFile(filepath.Join(tasksDir, "V3-P001-TEST-TASK.md"), []byte(taskContent), 0644); err != nil {
		t.Fatalf("failed to write task record: %v", err)
	}

	// Handoff says checkpoint 116 (stale) - but should be ignored in state-only continuation
	handoffContent := `# CWAL V3 Handoff
Package ID: V3-P001
Checkpoint: 116
CURRENT: V3-P001-TEST-TASK
Status: IN_PROGRESS
Attempt: 1
`
	if err := os.WriteFile(filepath.Join(workflowDir, "handoff.md"), []byte(handoffContent), 0644); err != nil {
		t.Fatalf("failed to write handoff.md: %v", err)
	}

	// Validation should succeed because state-only continuation ignores handoff.md
	err := ValidateCheckpointConsistency(workflowDir)
	if err != nil {
		t.Errorf("expected validation to succeed (handoff ignored), but got error: %v", err)
	}
}