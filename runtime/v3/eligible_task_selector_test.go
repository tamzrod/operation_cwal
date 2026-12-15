package v3

import (
	"os"
	"path/filepath"
	"testing"
)

// TestEligibleTaskSelector_NoTaskRecord validates that roadmap labels without
// concrete task records are not selected as eligible tasks.
func TestEligibleTaskSelector_NoTaskRecord(t *testing.T) {
	tmpDir := t.TempDir()
	
	// Create workflow/v3/tasks directory but no task record for R1
	tasksDir := filepath.Join(tmpDir, "workflow", "v3", "tasks")
	if err := os.MkdirAll(tasksDir, 0755); err != nil {
		t.Fatalf("failed to create tasks directory: %v", err)
	}
	
	selector := NewEligibleTaskSelector(tmpDir)
	selector.SetQueuedObjectives([]string{"R1", "R2"})
	
	state := NewPackageState("V3-P001")
	state.Authority = AuthorityArmedAutonomous
	state.CurrentTask = "CURRENT-TASK"
	
	nextTask, err := selector.SelectNextEligible(state)
	if err != nil {
		t.Fatalf("SelectNextEligible failed: %v", err)
	}
	
	// Should return empty since no task records exist
	if nextTask != "" {
		t.Fatalf("expected empty next task when no task records exist, got %q", nextTask)
	}
}

// TestEligibleTaskSelector_WithTaskRecord validates that objectives with concrete
// task records are selected as eligible.
func TestEligibleTaskSelector_WithTaskRecord(t *testing.T) {
	tmpDir := t.TempDir()
	
	// Create workflow/v3/tasks directory and task record for R2
	tasksDir := filepath.Join(tmpDir, "workflow", "v3", "tasks")
	if err := os.MkdirAll(tasksDir, 0755); err != nil {
		t.Fatalf("failed to create tasks directory: %v", err)
	}
	
	taskContent := `# R2 OpenCode API Adapter

Objective: Implement OpenCode API adapter.

Status: IN_PROGRESS
`
	taskPath := filepath.Join(tasksDir, "R2.md")
	if err := os.WriteFile(taskPath, []byte(taskContent), 0644); err != nil {
		t.Fatalf("failed to write task record: %v", err)
	}
	
	selector := NewEligibleTaskSelector(tmpDir)
	selector.SetQueuedObjectives([]string{"R1", "R2"})
	
	state := NewPackageState("V3-P001")
	state.Authority = AuthorityArmedAutonomous
	state.CurrentTask = "CURRENT-TASK"
	
	nextTask, err := selector.SelectNextEligible(state)
	if err != nil {
		t.Fatalf("SelectNextEligible failed: %v", err)
	}
	
	// Should return R2 since it has a task record
	if nextTask != "R2" {
		t.Fatalf("expected R2 as next eligible task, got %q", nextTask)
	}
}

// TestEligibleTaskSelector_CompletedTaskExcluded validates that completed tasks
// are not selected.
func TestEligibleTaskSelector_CompletedTaskExcluded(t *testing.T) {
	tmpDir := t.TempDir()
	
	// Create workflow/v3/tasks directory and completed task record for R2
	tasksDir := filepath.Join(tmpDir, "workflow", "v3", "tasks")
	if err := os.MkdirAll(tasksDir, 0755); err != nil {
		t.Fatalf("failed to create tasks directory: %v", err)
	}
	
	taskContent := `# R2 OpenCode API Adapter

Objective: Implement OpenCode API adapter.

Status: COMPLETE
`
	taskPath := filepath.Join(tasksDir, "R2.md")
	if err := os.WriteFile(taskPath, []byte(taskContent), 0644); err != nil {
		t.Fatalf("failed to write task record: %v", err)
	}
	
	selector := NewEligibleTaskSelector(tmpDir)
	selector.SetQueuedObjectives([]string{"R2"})
	
	state := NewPackageState("V3-P001")
	state.Authority = AuthorityArmedAutonomous
	state.CurrentTask = "CURRENT-TASK"
	
	nextTask, err := selector.SelectNextEligible(state)
	if err != nil {
		t.Fatalf("SelectNextEligible failed: %v", err)
	}
	
	// Should return empty since R2 is completed
	if nextTask != "" {
		t.Fatalf("expected empty next task when task is completed, got %q", nextTask)
	}
}

// TestEligibleTaskSelector_CurrentTaskExcluded validates that the current task
// is excluded from selection.
func TestEligibleTaskSelector_CurrentTaskExcluded(t *testing.T) {
	tmpDir := t.TempDir()
	
	// Create workflow/v3/tasks directory and task records for R1 and R2
	tasksDir := filepath.Join(tmpDir, "workflow", "v3", "tasks")
	if err := os.MkdirAll(tasksDir, 0755); err != nil {
		t.Fatalf("failed to create tasks directory: %v", err)
	}
	
	for _, taskID := range []string{"R1", "R2"} {
		taskContent := "# " + taskID + "\n\nStatus: IN_PROGRESS\n"
		taskPath := filepath.Join(tasksDir, taskID+".md")
		if err := os.WriteFile(taskPath, []byte(taskContent), 0644); err != nil {
			t.Fatalf("failed to write task record %s: %v", taskID, err)
		}
	}
	
	selector := NewEligibleTaskSelector(tmpDir)
	selector.SetQueuedObjectives([]string{"R1", "R2"})
	
	state := NewPackageState("V3-P001")
	state.Authority = AuthorityArmedAutonomous
	state.CurrentTask = "R1"
	
	nextTask, err := selector.SelectNextEligible(state)
	if err != nil {
		t.Fatalf("SelectNextEligible failed: %v", err)
	}
	
	// Should return R2 since R1 is current
	if nextTask != "R2" {
		t.Fatalf("expected R2 (excluding current R1), got %q", nextTask)
	}
}

// TestEligibleTaskSelector_InsufficientAuthority validates that insufficient
// authority prevents task selection.
func TestEligibleTaskSelector_InsufficientAuthority(t *testing.T) {
	tmpDir := t.TempDir()
	
	// Create workflow/v3/tasks directory and task record for R2
	tasksDir := filepath.Join(tmpDir, "workflow", "v3", "tasks")
	if err := os.MkdirAll(tasksDir, 0755); err != nil {
		t.Fatalf("failed to create tasks directory: %v", err)
	}
	
	taskContent := "# R2\n\nStatus: IN_PROGRESS\n"
	taskPath := filepath.Join(tasksDir, "R2.md")
	if err := os.WriteFile(taskPath, []byte(taskContent), 0644); err != nil {
		t.Fatalf("failed to write task record: %v", err)
	}
	
	selector := NewEligibleTaskSelector(tmpDir)
	selector.SetQueuedObjectives([]string{"R2"})
	
	state := NewPackageState("V3-P001")
	state.Authority = AuthorityReadOnly // Insufficient authority
	state.CurrentTask = "CURRENT-TASK"
	
	nextTask, err := selector.SelectNextEligible(state)
	if err != nil {
		t.Fatalf("SelectNextEligible failed: %v", err)
	}
	
	// Should return empty due to insufficient authority
	if nextTask != "" {
		t.Fatalf("expected empty next task with insufficient authority, got %q", nextTask)
	}
}

// TestEligibleTaskSelector_DependenciesNotMet validates that tasks with unmet
// dependencies are not selected.
func TestEligibleTaskSelector_DependenciesNotMet(t *testing.T) {
	tmpDir := t.TempDir()
	
	// Create workflow/v3/tasks directory and task record with unmet dependencies
	tasksDir := filepath.Join(tmpDir, "workflow", "v3", "tasks")
	if err := os.MkdirAll(tasksDir, 0755); err != nil {
		t.Fatalf("failed to create tasks directory: %v", err)
	}
	
	taskContent := `# R3 Independent Watchdog

Objective: Implement independent watchdog.

## Dependencies
- [ ] R2 OpenCode API adapter

Status: IN_PROGRESS
`
	taskPath := filepath.Join(tasksDir, "R3.md")
	if err := os.WriteFile(taskPath, []byte(taskContent), 0644); err != nil {
		t.Fatalf("failed to write task record: %v", err)
	}
	
	selector := NewEligibleTaskSelector(tmpDir)
	selector.SetQueuedObjectives([]string{"R3"})
	
	state := NewPackageState("V3-P001")
	state.Authority = AuthorityArmedAutonomous
	state.CurrentTask = "CURRENT-TASK"
	
	nextTask, err := selector.SelectNextEligible(state)
	if err != nil {
		t.Fatalf("SelectNextEligible failed: %v", err)
	}
	
	// Should return empty since R3 has unmet dependencies
	if nextTask != "" {
		t.Fatalf("expected empty next task with unmet dependencies, got %q", nextTask)
	}
}

// TestEligibleTaskSelector_DependenciesMet validates that tasks with met
// dependencies are selected.
func TestEligibleTaskSelector_DependenciesMet(t *testing.T) {
	tmpDir := t.TempDir()
	
	// Create workflow/v3/tasks directory and task record with met dependencies
	tasksDir := filepath.Join(tmpDir, "workflow", "v3", "tasks")
	if err := os.MkdirAll(tasksDir, 0755); err != nil {
		t.Fatalf("failed to create tasks directory: %v", err)
	}
	
	taskContent := `# R3 Independent Watchdog

Objective: Implement independent watchdog.

## Dependencies
- [x] R2 OpenCode API adapter

Status: IN_PROGRESS
`
	taskPath := filepath.Join(tasksDir, "R3.md")
	if err := os.WriteFile(taskPath, []byte(taskContent), 0644); err != nil {
		t.Fatalf("failed to write task record: %v", err)
	}
	
	selector := NewEligibleTaskSelector(tmpDir)
	selector.SetQueuedObjectives([]string{"R3"})
	
	state := NewPackageState("V3-P001")
	state.Authority = AuthorityArmedAutonomous
	state.CurrentTask = "CURRENT-TASK"
	
	nextTask, err := selector.SelectNextEligible(state)
	if err != nil {
		t.Fatalf("SelectNextEligible failed: %v", err)
	}
	
	// Should return R3 since dependencies are met
	if nextTask != "R3" {
		t.Fatalf("expected R3 with met dependencies, got %q", nextTask)
	}
}

// TestEligibleTaskSelector_CheckEligibility validates the eligibility check logic.
func TestEligibleTaskSelector_CheckEligibility(t *testing.T) {
	tmpDir := t.TempDir()
	
	// Create workflow/v3/tasks directory
	tasksDir := filepath.Join(tmpDir, "workflow", "v3", "tasks")
	if err := os.MkdirAll(tasksDir, 0755); err != nil {
		t.Fatalf("failed to create tasks directory: %v", err)
	}
	
	selector := NewEligibleTaskSelector(tmpDir)
	
	// Test task without record
	eligibility, err := selector.CheckEligibility("R1")
	if err != nil {
		t.Fatalf("CheckEligibility failed: %v", err)
	}
	
	if eligibility.HasTaskRecord {
		t.Fatal("expected HasTaskRecord=false for missing task record")
	}
	
	if len(eligibility.Blockers) == 0 {
		t.Fatal("expected blockers for missing task record")
	}
	
	if eligibility.IsEligible() {
		t.Fatal("expected IsEligible=false for missing task record")
	}
}

// TestExtractQueuedObjectivesWithEligibility validates filtering of queued
// objectives to only those with concrete task records.
func TestExtractQueuedObjectivesWithEligibility(t *testing.T) {
	tmpDir := t.TempDir()
	
	// Create workflow/v3/tasks directory and task record for R2 only
	tasksDir := filepath.Join(tmpDir, "workflow", "v3", "tasks")
	if err := os.MkdirAll(tasksDir, 0755); err != nil {
		t.Fatalf("failed to create tasks directory: %v", err)
	}
	
	taskContent := "# R2\n\nStatus: IN_PROGRESS\n"
	taskPath := filepath.Join(tasksDir, "R2.md")
	if err := os.WriteFile(taskPath, []byte(taskContent), 0644); err != nil {
		t.Fatalf("failed to write task record: %v", err)
	}
	
	stateContent := `# CWAL V3 State
## Queued objectives
- R1 Deterministic task state and authority
- R2 OpenCode API adapter
- R3 Independent watchdog and loop detection
`
	
	eligible := ExtractQueuedObjectivesWithEligibility(stateContent, tmpDir)
	
	// Should only include R2 since it's the only one with a task record
	if len(eligible) != 1 {
		t.Fatalf("expected 1 eligible objective, got %d: %v", len(eligible), eligible)
	}
	
	if eligible[0] != "R2" {
		t.Fatalf("expected R2 as eligible objective, got %q", eligible[0])
	}
}