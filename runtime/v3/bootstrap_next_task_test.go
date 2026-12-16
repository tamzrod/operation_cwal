package v3

import (
	"testing"
)

// TestBootstrap_NextTaskSelection_NoQueuedObjectives validates that bootstrap
// handles the case where no queued objectives exist in state.
func TestBootstrap_NextTaskSelection_NoQueuedObjectives(t *testing.T) {
	stateContent := `# CWAL V3 State
Version: 3
Package ID: V3-P001
Execution: ARMED_AUTONOMOUS
Checkpoint: 134

## CURRENT
Task: V3-P001-TEST-TASK
Status: IN_PROGRESS
Package: V3-P001

## Queued objectives
Queue is not execution authority.
`

	selector := NewNextTaskSelector()
	objectives := ExtractQueuedObjectives(stateContent)
	selector.SetQueuedObjectives(objectives)

	state := NewPackageState("V3-P001")
	state.Authority = AuthorityArmedAutonomous
	state.CurrentTask = "V3-P001-TEST-TASK"

	nextTask, err := selector.SelectNext(state)
	if err != nil {
		t.Fatalf("next-task selection failed: %v", err)
	}

	if nextTask != "" {
		t.Fatalf("expected empty next task when no queued objectives, got %q", nextTask)
	}
}

// TestBootstrap_NextTaskSelection_CurrentTaskExcluded validates that the
// current task is excluded from next-task selection.
func TestBootstrap_NextTaskSelection_CurrentTaskExcluded(t *testing.T) {
	stateContent := `# CWAL V3 State
Version: 3
Package ID: V3-P001
Execution: ARMED_AUTONOMOUS
Checkpoint: 134

## CURRENT
Task: R1
Status: IN_PROGRESS
Package: V3-P001

## Queued objectives
- R1 Deterministic task state and authority
- R2 OpenCode API adapter
- R3 Independent watchdog and loop detection
`

	selector := NewNextTaskSelector()
	objectives := ExtractQueuedObjectives(stateContent)
	selector.SetQueuedObjectives(objectives)

	state := NewPackageState("V3-P001")
	state.Authority = AuthorityArmedAutonomous
	state.CurrentTask = "R1"

	nextTask, err := selector.SelectNext(state)
	if err != nil {
		t.Fatalf("next-task selection failed: %v", err)
	}

	if nextTask != "R2" {
		t.Fatalf("expected R2 as next task (excluding current R1), got %q", nextTask)
	}
}

// TestBootstrap_NextTaskSelection_InvalidIdentifiersRejected validates that
// invalid task identifiers are rejected during selection.
func TestBootstrap_NextTaskSelection_InvalidIdentifiersRejected(t *testing.T) {
	stateContent := `# CWAL V3 State
Version: 3
Package ID: V3-P001
Execution: ARMED_AUTONOMOUS
Checkpoint: 134

## CURRENT
Task: R1
Status: IN_PROGRESS
Package: V3-P001

## Queued objectives
- R1 Deterministic task state and authority
- ../invalid/path Traversal attempt
- R2 OpenCode API adapter
`

	selector := NewNextTaskSelector()
	objectives := ExtractQueuedObjectives(stateContent)
	selector.SetQueuedObjectives(objectives)

	state := NewPackageState("V3-P001")
	state.Authority = AuthorityArmedAutonomous
	state.CurrentTask = "R1"

	nextTask, err := selector.SelectNext(state)
	if err != nil {
		t.Fatalf("next-task selection failed: %v", err)
	}

	// Should skip invalid identifier and return R2
	if nextTask != "R2" {
		t.Fatalf("expected R2 (skipping invalid), got %q", nextTask)
	}
}

// TestBootstrap_NextTaskSelection_InsufficientAuthorityBlocks validates that
// insufficient authority prevents next-task selection.
func TestBootstrap_NextTaskSelection_InsufficientAuthorityBlocks(t *testing.T) {
	stateContent := `# CWAL V3 State
Version: 3
Package ID: V3-P001
Execution: READ_ONLY
Checkpoint: 134

## CURRENT
Task: R1
Status: IN_PROGRESS
Package: V3-P001

## Queued objectives
- R2 OpenCode API adapter
`

	selector := NewNextTaskSelector()
	objectives := ExtractQueuedObjectives(stateContent)
	selector.SetQueuedObjectives(objectives)

	state := NewPackageState("V3-P001")
	state.Authority = AuthorityReadOnly // Insufficient for autonomous selection
	state.CurrentTask = "R1"

	nextTask, err := selector.SelectNext(state)
	if err != nil {
		t.Fatalf("next-task selection failed: %v", err)
	}

	if nextTask != "" {
		t.Fatalf("expected empty next task with insufficient authority, got %q", nextTask)
	}
}

// TestBootstrap_NextTaskSelection_PriorityMarkersSkipped validates that
// PRIORITY markers are not treated as task identifiers.
func TestBootstrap_NextTaskSelection_PriorityMarkersSkipped(t *testing.T) {
	stateContent := `# CWAL V3 State
Version: 3
Package ID: V3-P001
Execution: ARMED_AUTONOMOUS
Checkpoint: 134

## CURRENT
Task: R5
Status: IN_PROGRESS
Package: V3-P001

## Queued objectives
- PRIORITY: correct R5 scoped publication and actual remote verification
- R6 Resume controlled methodology training
- R7 Selective context and ICC intelligence
`

	selector := NewNextTaskSelector()
	objectives := ExtractQueuedObjectives(stateContent)
	selector.SetQueuedObjectives(objectives)

	state := NewPackageState("V3-P001")
	state.Authority = AuthorityArmedAutonomous
	state.CurrentTask = "R5"

	nextTask, err := selector.SelectNext(state)
	if err != nil {
		t.Fatalf("next-task selection failed: %v", err)
	}

	// Should skip PRIORITY marker and return R6
	if nextTask != "R6" {
		t.Fatalf("expected R6 (skipping PRIORITY), got %q", nextTask)
	}
}

// TestBootstrap_NextTaskSelection_DeterministicOrder validates that selection
// is deterministic and preserves queue order.
func TestBootstrap_NextTaskSelection_DeterministicOrder(t *testing.T) {
	stateContent := `# CWAL V3 State
Version: 3
Package ID: V3-P001
Execution: ARMED_AUTONOMOUS
Checkpoint: 134

## CURRENT
Task: R1
Status: IN_PROGRESS
Package: V3-P001

## Queued objectives
- R2 OpenCode API adapter
- R3 Independent watchdog and loop detection
- R4 Context budget and fresh-session recovery
`

	selector := NewNextTaskSelector()
	objectives := ExtractQueuedObjectives(stateContent)
	selector.SetQueuedObjectives(objectives)

	state := NewPackageState("V3-P001")
	state.Authority = AuthorityArmedAutonomous
	state.CurrentTask = "R1"

	// First selection should return R2
	first, err := selector.SelectNext(state)
	if err != nil {
		t.Fatalf("first next-task selection failed: %v", err)
	}
	if first != "R2" {
		t.Fatalf("expected R2 on first selection, got %q", first)
	}

	// Update current task and select again
	state.CurrentTask = "R2"
	second, err := selector.SelectNext(state)
	if err != nil {
		t.Fatalf("second next-task selection failed: %v", err)
	}
	if second != "R3" {
		t.Fatalf("expected R3 on second selection, got %q", second)
	}
}

// TestBootstrap_NextTaskSelection_AllTasksCurrentOrInvalid validates that
// selection returns empty when all queued tasks are current or invalid.
func TestBootstrap_NextTaskSelection_AllTasksCurrentOrInvalid(t *testing.T) {
	stateContent := `# CWAL V3 State
Version: 3
Package ID: V3-P001
Execution: ARMED_AUTONOMOUS
Checkpoint: 134

## CURRENT
Task: R1
Status: IN_PROGRESS
Package: V3-P001

## Queued objectives
- R1 Deterministic task state and authority
- ../invalid/path Traversal attempt
`

	selector := NewNextTaskSelector()
	objectives := ExtractQueuedObjectives(stateContent)
	selector.SetQueuedObjectives(objectives)

	state := NewPackageState("V3-P001")
	state.Authority = AuthorityArmedAutonomous
	state.CurrentTask = "R1"

	nextTask, err := selector.SelectNext(state)
	if err != nil {
		t.Fatalf("next-task selection failed: %v", err)
	}

	if nextTask != "" {
		t.Fatalf("expected empty next task when all are current or invalid, got %q", nextTask)
	}
}