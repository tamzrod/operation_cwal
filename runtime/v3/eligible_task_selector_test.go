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
Package: V3-P001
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
Package: V3-P001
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
		taskContent := "# " + taskID + "\n\nStatus: IN_PROGRESS\nPackage: V3-P001\n"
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

	taskContent := "# R2\n\nStatus: IN_PROGRESS\nPackage: V3-P001\n"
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
Package: V3-P001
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
Package: V3-P001
`
	taskPath := filepath.Join(tasksDir, "R3.md")
	if err := os.WriteFile(taskPath, []byte(taskContent), 0644); err != nil {
		t.Fatalf("failed to write task record: %v", err)
	}

	// The checked box is a claim, not evidence: R2 must have a concrete
	// completed record in the same package for the dependency to resolve.
	depContent := "# R2 OpenCode API Adapter\n\nStatus: COMPLETED\nPackage: V3-P001\n"
	depPath := filepath.Join(tasksDir, "R2.md")
	if err := os.WriteFile(depPath, []byte(depContent), 0644); err != nil {
		t.Fatalf("failed to write dependency record: %v", err)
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

	state := NewPackageState("V3-P001")
	state.Authority = AuthorityArmedAutonomous

	// Test task without record
	eligibility, err := selector.CheckEligibility(state, "R1")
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

	taskContent := "# R2\n\nStatus: IN_PROGRESS\nPackage: V3-P001\n"
	taskPath := filepath.Join(tasksDir, "R2.md")
	if err := os.WriteFile(taskPath, []byte(taskContent), 0644); err != nil {
		t.Fatalf("failed to write task record: %v", err)
	}

	stateContent := `# CWAL V3 State
Package ID: V3-P001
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

// writeMT03Record writes a concrete task record fixture under the temp root.
func writeMT03Record(t *testing.T, root, taskID, content string) {
	t.Helper()
	tasksDir := filepath.Join(root, "workflow", "v3", "tasks")
	if err := os.MkdirAll(tasksDir, 0755); err != nil {
		t.Fatalf("failed to create tasks directory: %v", err)
	}
	taskPath := filepath.Join(tasksDir, taskID+".md")
	if err := os.WriteFile(taskPath, []byte(content), 0644); err != nil {
		t.Fatalf("failed to write task record %s: %v", taskID, err)
	}
}

// mt03State builds a validated armed package state for selection tests.
func mt03State(currentTask string) *PackageState {
	state := NewPackageState("V3-P001")
	state.Authority = AuthorityArmedAutonomous
	state.CurrentTask = currentTask
	return state
}

// TestEligibleTaskSelector_PrioritySelectionReorderInvariant validates that the
// highest explicit priority wins deterministically even on reordered input.
func TestEligibleTaskSelector_PrioritySelectionReorderInvariant(t *testing.T) {
	tmpDir := t.TempDir()

	writeMT03Record(t, tmpDir, "TASK-A", "# A\n\nStatus: IN_PROGRESS\nPackage: V3-P001\nPriority: 5\n")
	writeMT03Record(t, tmpDir, "TASK-B", "# B\n\nStatus: IN_PROGRESS\nPackage: V3-P001\nPriority: 1\n")
	writeMT03Record(t, tmpDir, "TASK-C", "# C\n\nStatus: IN_PROGRESS\nPackage: V3-P001\n")

	for _, order := range [][]string{
		{"TASK-A", "TASK-B", "TASK-C"},
		{"TASK-C", "TASK-B", "TASK-A"},
		{"TASK-C", "TASK-A", "TASK-B"},
	} {
		selector := NewEligibleTaskSelector(tmpDir)
		selector.SetQueuedObjectives(order)

		nextTask, err := selector.SelectNextEligible(mt03State("CURRENT-TASK"))
		if err != nil {
			t.Fatalf("SelectNextEligible failed: %v", err)
		}
		if nextTask != "TASK-B" {
			t.Fatalf("order %v: expected TASK-B (highest explicit priority), got %q", order, nextTask)
		}
	}
}

// TestEligibleTaskSelector_StableTieHandling validates that equal priorities
// tie-break deterministically by task identifier regardless of input order.
func TestEligibleTaskSelector_StableTieHandling(t *testing.T) {
	tmpDir := t.TempDir()

	writeMT03Record(t, tmpDir, "TASK-B", "# B\n\nStatus: IN_PROGRESS\nPackage: V3-P001\nPriority: 3\n")
	writeMT03Record(t, tmpDir, "TASK-A", "# A\n\nStatus: IN_PROGRESS\nPackage: V3-P001\nPriority: 3\n")

	for _, order := range [][]string{{"TASK-B", "TASK-A"}, {"TASK-A", "TASK-B"}} {
		selector := NewEligibleTaskSelector(tmpDir)
		selector.SetQueuedObjectives(order)

		nextTask, err := selector.SelectNextEligible(mt03State("CURRENT-TASK"))
		if err != nil {
			t.Fatalf("SelectNextEligible failed: %v", err)
		}
		if nextTask != "TASK-A" {
			t.Fatalf("order %v: expected stable tie-break TASK-A, got %q", order, nextTask)
		}
	}
}

// TestEligibleTaskSelector_UnpromotedExcluded validates that records without an
// executable status declaration are not promoted and never selected.
func TestEligibleTaskSelector_UnpromotedExcluded(t *testing.T) {
	tmpDir := t.TempDir()

	writeMT03Record(t, tmpDir, "NO-STATUS", "# No Status\n\nObjective: something.\n")
	writeMT03Record(t, tmpDir, "BAD-STATUS", "# Bad\n\nStatus: TASK_IN_PROGRESS\n")

	selector := NewEligibleTaskSelector(tmpDir)
	selector.SetQueuedObjectives([]string{"NO-STATUS", "BAD-STATUS"})

	nextTask, err := selector.SelectNextEligible(mt03State("CURRENT-TASK"))
	if err != nil {
		t.Fatalf("SelectNextEligible failed: %v", err)
	}
	if nextTask != "" {
		t.Fatalf("expected empty selection for unpromoted records, got %q", nextTask)
	}
}

// TestEligibleTaskSelector_BlockedAndDeferredExcluded validates that blocked
// and deferred records are excluded from selection.
func TestEligibleTaskSelector_BlockedAndDeferredExcluded(t *testing.T) {
	tmpDir := t.TempDir()

	writeMT03Record(t, tmpDir, "BLOCKED-TASK", "# Blocked\n\nStatus: BLOCKED\nPackage: V3-P001\n")
	writeMT03Record(t, tmpDir, "DEFERRED-TASK", "# Deferred\n\nStatus: DEFERRED\nPackage: V3-P001\n")

	selector := NewEligibleTaskSelector(tmpDir)
	selector.SetQueuedObjectives([]string{"BLOCKED-TASK", "DEFERRED-TASK"})

	nextTask, err := selector.SelectNextEligible(mt03State("CURRENT-TASK"))
	if err != nil {
		t.Fatalf("SelectNextEligible failed: %v", err)
	}
	if nextTask != "" {
		t.Fatalf("expected empty selection for blocked/deferred records, got %q", nextTask)
	}
}

// TestEligibleTaskSelector_GatedExcluded validates that unchecked gate items
// exclude a record and checked gates do not.
func TestEligibleTaskSelector_GatedExcluded(t *testing.T) {
	tmpDir := t.TempDir()

	writeMT03Record(t, tmpDir, "GATED-TASK", "# Gated\n\nStatus: IN_PROGRESS\nPackage: V3-P001\n\n## Gates\n- [ ] independent review\n")
	writeMT03Record(t, tmpDir, "OPEN-GATE", "# Open\n\nStatus: IN_PROGRESS\nPackage: V3-P001\n\n## Gates\n- [x] independent review\n")

	selector := NewEligibleTaskSelector(tmpDir)
	selector.SetQueuedObjectives([]string{"GATED-TASK"})

	nextTask, err := selector.SelectNextEligible(mt03State("CURRENT-TASK"))
	if err != nil {
		t.Fatalf("SelectNextEligible failed: %v", err)
	}
	if nextTask != "" {
		t.Fatalf("expected empty selection for gated record, got %q", nextTask)
	}

	selector.SetQueuedObjectives([]string{"GATED-TASK", "OPEN-GATE"})
	nextTask, err = selector.SelectNextEligible(mt03State("CURRENT-TASK"))
	if err != nil {
		t.Fatalf("SelectNextEligible failed: %v", err)
	}
	if nextTask != "OPEN-GATE" {
		t.Fatalf("expected OPEN-GATE with checked gates, got %q", nextTask)
	}
}

// TestEligibleTaskSelector_UnauthorizedPackageExcluded validates that records
// declaring a different package are unauthorized and excluded.
func TestEligibleTaskSelector_UnauthorizedPackageExcluded(t *testing.T) {
	tmpDir := t.TempDir()

	writeMT03Record(t, tmpDir, "FOREIGN", "# Foreign\n\nStatus: IN_PROGRESS\nPackage: V3-P002\n")

	selector := NewEligibleTaskSelector(tmpDir)
	selector.SetQueuedObjectives([]string{"FOREIGN"})

	nextTask, err := selector.SelectNextEligible(mt03State("CURRENT-TASK"))
	if err != nil {
		t.Fatalf("SelectNextEligible failed: %v", err)
	}
	if nextTask != "" {
		t.Fatalf("expected empty selection for unauthorized package record, got %q", nextTask)
	}
}

// TestEligibleTaskSelector_MissingDependencyRejectedDespiteCheckedBox validates
// that a checked dependency box without a concrete record is rejected.
func TestEligibleTaskSelector_MissingDependencyRejectedDespiteCheckedBox(t *testing.T) {
	tmpDir := t.TempDir()

	writeMT03Record(t, tmpDir, "GHOST-DEP", "# Ghost\n\nStatus: IN_PROGRESS\nPackage: V3-P001\n\n## Dependencies\n- [x] GHOST-TASK done long ago\n")

	selector := NewEligibleTaskSelector(tmpDir)
	selector.SetQueuedObjectives([]string{"GHOST-DEP"})

	nextTask, err := selector.SelectNextEligible(mt03State("CURRENT-TASK"))
	if err != nil {
		t.Fatalf("SelectNextEligible failed: %v", err)
	}
	if nextTask != "" {
		t.Fatalf("expected empty selection for missing dependency, got %q", nextTask)
	}

	eligibility, err := selector.CheckEligibility(mt03State("CURRENT-TASK"), "GHOST-DEP")
	if err != nil {
		t.Fatalf("CheckEligibility failed: %v", err)
	}
	if eligibility.DependenciesMet {
		t.Fatal("expected DependenciesMet=false for missing dependency with checked box")
	}
}

// TestEligibleTaskSelector_StaleDependencyClaimRejected validates that a
// checked dependency whose record exists but is not completed is rejected.
func TestEligibleTaskSelector_StaleDependencyClaimRejected(t *testing.T) {
	tmpDir := t.TempDir()

	writeMT03Record(t, tmpDir, "STALE-CLAIM", "# Stale\n\nStatus: IN_PROGRESS\nPackage: V3-P001\n\n## Dependencies\n- [x] DEP-TASK finished\n")
	writeMT03Record(t, tmpDir, "DEP-TASK", "# Dep\n\nStatus: IN_PROGRESS\nPackage: V3-P001\n")

	selector := NewEligibleTaskSelector(tmpDir)
	selector.SetQueuedObjectives([]string{"STALE-CLAIM"})

	nextTask, err := selector.SelectNextEligible(mt03State("CURRENT-TASK"))
	if err != nil {
		t.Fatalf("SelectNextEligible failed: %v", err)
	}
	if nextTask != "" {
		t.Fatalf("expected empty selection for stale dependency claim, got %q", nextTask)
	}
}

// TestEligibleTaskSelector_CrossPackageDependencyRejected validates that a
// completed dependency from another package is rejected despite its checked box.
func TestEligibleTaskSelector_CrossPackageDependencyRejected(t *testing.T) {
	tmpDir := t.TempDir()

	writeMT03Record(t, tmpDir, "XPKG-DEP", "# Xpkg\n\nStatus: IN_PROGRESS\nPackage: V3-P001\n\n## Dependencies\n- [x] FOREIGN-DONE finished\n")
	writeMT03Record(t, tmpDir, "FOREIGN-DONE", "# Foreign done\n\nStatus: COMPLETED\nPackage: V3-P002\n")

	selector := NewEligibleTaskSelector(tmpDir)
	selector.SetQueuedObjectives([]string{"XPKG-DEP"})

	nextTask, err := selector.SelectNextEligible(mt03State("CURRENT-TASK"))
	if err != nil {
		t.Fatalf("SelectNextEligible failed: %v", err)
	}
	if nextTask != "" {
		t.Fatalf("expected empty selection for cross-package dependency, got %q", nextTask)
	}
}

// TestEligibleTaskSelector_CyclicDependenciesRejected validates that cyclic
// dependencies (mutual and self) exclude every task in or reaching a cycle.
func TestEligibleTaskSelector_CyclicDependenciesRejected(t *testing.T) {
	tmpDir := t.TempDir()

	writeMT03Record(t, tmpDir, "CYCLE-A", "# A\n\nStatus: IN_PROGRESS\nPackage: V3-P001\n\n## Dependencies\n- [x] CYCLE-B linked\n")
	writeMT03Record(t, tmpDir, "CYCLE-B", "# B\n\nStatus: IN_PROGRESS\nPackage: V3-P001\n\n## Dependencies\n- [x] CYCLE-A linked\n")
	writeMT03Record(t, tmpDir, "SELF-DEP", "# Self\n\nStatus: IN_PROGRESS\nPackage: V3-P001\n\n## Dependencies\n- [x] SELF-DEP itself\n")
	writeMT03Record(t, tmpDir, "REACHES-CYCLE", "# Reach\n\nStatus: IN_PROGRESS\nPackage: V3-P001\n\n## Dependencies\n- [x] CYCLE-A linked\n")

	selector := NewEligibleTaskSelector(tmpDir)
	selector.SetQueuedObjectives([]string{"CYCLE-A", "CYCLE-B", "SELF-DEP", "REACHES-CYCLE"})

	nextTask, err := selector.SelectNextEligible(mt03State("CURRENT-TASK"))
	if err != nil {
		t.Fatalf("SelectNextEligible failed: %v", err)
	}
	if nextTask != "" {
		t.Fatalf("expected empty selection for cyclic dependencies, got %q", nextTask)
	}
}

// TestEligibleTaskSelector_MalformedPriorityExcluded validates that malformed
// explicit priority values fail closed.
func TestEligibleTaskSelector_MalformedPriorityExcluded(t *testing.T) {
	tmpDir := t.TempDir()

	writeMT03Record(t, tmpDir, "BAD-PRIORITY", "# Bad\n\nStatus: IN_PROGRESS\nPackage: V3-P001\nPriority: abc\n")
	writeMT03Record(t, tmpDir, "NEG-PRIORITY", "# Neg\n\nStatus: IN_PROGRESS\nPackage: V3-P001\nPriority: -1\n")

	selector := NewEligibleTaskSelector(tmpDir)
	selector.SetQueuedObjectives([]string{"BAD-PRIORITY", "NEG-PRIORITY"})

	nextTask, err := selector.SelectNextEligible(mt03State("CURRENT-TASK"))
	if err != nil {
		t.Fatalf("SelectNextEligible failed: %v", err)
	}
	if nextTask != "" {
		t.Fatalf("expected empty selection for malformed priority records, got %q", nextTask)
	}
}

// TestEligibleTaskSelector_ConflictingStatusExcluded validates that conflicting
// status declarations fail closed.
func TestEligibleTaskSelector_ConflictingStatusExcluded(t *testing.T) {
	tmpDir := t.TempDir()

	writeMT03Record(t, tmpDir, "CONFLICT", "# Conflict\n\nStatus: IN_PROGRESS\nPackage: V3-P001\nStatus: COMPLETE\nPackage: V3-P001\n")

	selector := NewEligibleTaskSelector(tmpDir)
	selector.SetQueuedObjectives([]string{"CONFLICT"})

	nextTask, err := selector.SelectNextEligible(mt03State("CURRENT-TASK"))
	if err != nil {
		t.Fatalf("SelectNextEligible failed: %v", err)
	}
	if nextTask != "" {
		t.Fatalf("expected empty selection for conflicting status declarations, got %q", nextTask)
	}
}
