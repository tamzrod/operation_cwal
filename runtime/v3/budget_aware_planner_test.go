package v3

import (
	"testing"
	"time"
)

// Test helper to create a working-set entry with specified properties.
func createTestEntry(id string, category ContextCategory, tokenCost int, mandatory bool) *WorkingSetEntry {
	return &WorkingSetEntry{
		ID:           id,
		Type:         EntryTypeSourceBlock,
		Fingerprint:  ComputeFingerprint("content-" + id),
		SourcePath:   "test/source/" + id,
		Valid:        ValidityValid,
		Order:        0,
		Mandatory:    mandatory,
		TokenCost:    tokenCost,
		Category:     category,
		Loaded:       false,
		AddedAt:      time.Now(),
		UpdatedAt:    time.Now(),
	}
}

// Test helper to create a working set with entries.
func createTestWorkingSet(entries ...*WorkingSetEntry) *WorkingSet {
	ws := NewWorkingSet()
	for _, entry := range entries {
		ws.AddEntry(entry)
	}
	return ws
}

// Test helper to create a delta plan from prior and desired states.
func createTestDeltaPlan(t *testing.T, prior, desired *WorkingSet) *DeltaPlan {
	plan, err := PlanWorkingSetDelta(prior, desired)
	if err != nil {
		t.Fatalf("failed to create delta plan: %v", err)
	}
	return plan
}

// TestBudgetAwarePlanner_BasicLoad tests loading a new entry within budget.
func TestBudgetAwarePlanner_BasicLoad(t *testing.T) {
	// Create prior state (empty) and desired state (one entry).
	prior := createTestWorkingSet()
	desired := createTestWorkingSet(
		createTestEntry("entry-1", CategoryProject, 5000, false),
	)
	
	deltaPlan := createTestDeltaPlan(t, prior, desired)
	
	config := &BudgetAwarePlannerConfig{
		AccountingConfig: &ContextAccountingConfig{
			OperationalTargetTokens:  8000,
			OperationalWarningTokens: 6400,
			ProjectTargetTokens:      20000,
			ProjectWarningTokens:     16000,
			ModelLimit:               128000,
			GenerationReserve:        4000,
		},
		CurrentOperationalUsage: 0,
		CurrentProjectUsage:     0,
	}
	
	plan, err := PlanBudgetAwareExecution(deltaPlan, prior, config)
	if err != nil {
		t.Fatalf("planning failed: %v", err)
	}
	
	if plan.Blocked {
		t.Fatalf("expected plan to not be blocked, got: %s", plan.BlockReason)
	}
	
	if len(plan.Actions) != 1 {
		t.Fatalf("expected 1 action, got %d", len(plan.Actions))
	}
	
	action := plan.Actions[0]
	if action.Operation != OpLoad {
		t.Errorf("expected LOAD operation, got %s", action.Operation)
	}
	
	if action.EntryID != "entry-1" {
		t.Errorf("expected entry-1, got %s", action.EntryID)
	}
	
	if plan.ProjectUsage != 5000 {
		t.Errorf("expected projected project usage 5000, got %d", plan.ProjectUsage)
	}
}

// TestBudgetAwarePlanner_BasicUnload tests unloading an existing entry.
func TestBudgetAwarePlanner_BasicUnload(t *testing.T) {
	// Create prior state (one entry) and desired state (empty).
	prior := createTestWorkingSet(
		createTestEntry("entry-1", CategoryProject, 5000, false),
	)
	desired := createTestWorkingSet()
	
	deltaPlan := createTestDeltaPlan(t, prior, desired)
	
	config := &BudgetAwarePlannerConfig{
		AccountingConfig: &ContextAccountingConfig{
			OperationalTargetTokens:  8000,
			OperationalWarningTokens: 6400,
			ProjectTargetTokens:      20000,
			ProjectWarningTokens:     16000,
			ModelLimit:               128000,
			GenerationReserve:        4000,
		},
		CurrentOperationalUsage: 5000,
		CurrentProjectUsage:     5000,
	}
	
	plan, err := PlanBudgetAwareExecution(deltaPlan, prior, config)
	if err != nil {
		t.Fatalf("planning failed: %v", err)
	}
	
	if plan.Blocked {
		t.Fatalf("expected plan to not be blocked, got: %s", plan.BlockReason)
	}
	
	if len(plan.Actions) != 1 {
		t.Fatalf("expected 1 action, got %d", len(plan.Actions))
	}
	
	action := plan.Actions[0]
	if action.Operation != OpUnload {
		t.Errorf("expected UNLOAD operation, got %s", action.Operation)
	}
	
	if plan.ProjectUsage != 0 {
		t.Errorf("expected projected project usage 0, got %d", plan.ProjectUsage)
	}
}

// TestBudgetAwarePlanner_BudgetExceeded tests that planning blocks when budget is exceeded.
func TestBudgetAwarePlanner_BudgetExceeded(t *testing.T) {
	prior := createTestWorkingSet()
	desired := createTestWorkingSet(
		createTestEntry("entry-1", CategoryProject, 25000, false), // Exceeds 20K target
	)
	
	deltaPlan := createTestDeltaPlan(t, prior, desired)
	
	config := &BudgetAwarePlannerConfig{
		AccountingConfig: &ContextAccountingConfig{
			OperationalTargetTokens:  8000,
			OperationalWarningTokens: 6400,
			ProjectTargetTokens:      20000,
			ProjectWarningTokens:     16000,
			ModelLimit:               128000,
			GenerationReserve:        4000,
		},
		CurrentOperationalUsage: 0,
		CurrentProjectUsage:     0,
	}
	
	plan, err := PlanBudgetAwareExecution(deltaPlan, prior, config)
	if err != nil {
		t.Fatalf("planning failed: %v", err)
	}
	
	if !plan.Blocked {
		t.Fatal("expected plan to be blocked due to budget exceeded")
	}
	
	if plan.BlockReason == "" {
		t.Error("expected block reason to be set")
	}
}

// TestBudgetAwarePlanner_MandatoryRetention tests that mandatory entries cannot be unloaded.
func TestBudgetAwarePlanner_MandatoryRetention(t *testing.T) {
	prior := createTestWorkingSet(
		createTestEntry("mandatory-entry", CategoryProject, 5000, true),
	)
	desired := createTestWorkingSet() // Empty desired state
	
	deltaPlan := createTestDeltaPlan(t, prior, desired)
	
	config := &BudgetAwarePlannerConfig{
		AccountingConfig: &ContextAccountingConfig{
			OperationalTargetTokens:  8000,
			OperationalWarningTokens: 6400,
			ProjectTargetTokens:      20000,
			ProjectWarningTokens:     16000,
			ModelLimit:               128000,
			GenerationReserve:        4000,
		},
		CurrentOperationalUsage: 5000,
		CurrentProjectUsage:     5000,
	}
	
	plan, err := PlanBudgetAwareExecution(deltaPlan, prior, config)
	if err != nil {
		t.Fatalf("planning failed: %v", err)
	}
	
	// Delta planner should mark mandatory removal as unresolved.
	if !plan.Blocked {
		t.Fatal("expected plan to be blocked due to mandatory entry")
	}
	
	if len(plan.UnresolvedEntryIDs) == 0 {
		t.Error("expected unresolved entry IDs to be listed")
	}
}

// TestBudgetAwarePlanner_MixedCategories tests planning with multiple categories.
func TestBudgetAwarePlanner_MixedCategories(t *testing.T) {
	prior := createTestWorkingSet()
	desired := createTestWorkingSet(
		createTestEntry("op-entry", CategoryOperational, 3000, false),
		createTestEntry("proj-entry", CategoryProject, 10000, false),
	)
	
	deltaPlan := createTestDeltaPlan(t, prior, desired)
	
	config := &BudgetAwarePlannerConfig{
		AccountingConfig: &ContextAccountingConfig{
			OperationalTargetTokens:  8000,
			OperationalWarningTokens: 6400,
			ProjectTargetTokens:      20000,
			ProjectWarningTokens:     16000,
			ModelLimit:               128000,
			GenerationReserve:        4000,
		},
		CurrentOperationalUsage: 0,
		CurrentProjectUsage:     0,
	}
	
	plan, err := PlanBudgetAwareExecution(deltaPlan, prior, config)
	if err != nil {
		t.Fatalf("planning failed: %v", err)
	}
	
	if plan.Blocked {
		t.Fatalf("expected plan to not be blocked, got: %s", plan.BlockReason)
	}
	
	if plan.OperationalUsage != 3000 {
		t.Errorf("expected projected operational usage 3000, got %d", plan.OperationalUsage)
	}
	
	if plan.ProjectUsage != 10000 {
		t.Errorf("expected projected project usage 10000, got %d", plan.ProjectUsage)
	}
}

// TestBudgetAwarePlanner_UnresolvedBlocks tests that unresolved entries block planning.
func TestBudgetAwarePlanner_UnresolvedBlocks(t *testing.T) {
	prior := createTestWorkingSet(
		createTestEntry("mandatory-entry", CategoryProject, 5000, true),
	)
	desired := createTestWorkingSet() // Empty desired state
	
	deltaPlan := createTestDeltaPlan(t, prior, desired)
	
	config := &BudgetAwarePlannerConfig{
		AccountingConfig: &ContextAccountingConfig{
			OperationalTargetTokens:  8000,
			OperationalWarningTokens: 6400,
			ProjectTargetTokens:      20000,
			ProjectWarningTokens:     16000,
			ModelLimit:               128000,
			GenerationReserve:        4000,
		},
		CurrentOperationalUsage: 5000,
		CurrentProjectUsage:     5000,
	}
	
	plan, err := PlanBudgetAwareExecution(deltaPlan, prior, config)
	if err != nil {
		t.Fatalf("planning failed: %v", err)
	}
	
	if !plan.Blocked {
		t.Fatal("expected plan to be blocked due to unresolved entries")
	}
	
	if len(plan.UnresolvedEntryIDs) == 0 {
		t.Error("expected unresolved entry IDs to be listed")
	}
}

// TestBudgetAwarePlanner_DeterministicOrdering tests that planning produces deterministic results.
func TestBudgetAwarePlanner_DeterministicOrdering(t *testing.T) {
	prior := createTestWorkingSet()
	desired := createTestWorkingSet(
		createTestEntry("entry-c", CategoryProject, 3000, false),
		createTestEntry("entry-a", CategoryProject, 2000, false),
		createTestEntry("entry-b", CategoryProject, 4000, false),
	)
	
	deltaPlan := createTestDeltaPlan(t, prior, desired)
	
	config := &BudgetAwarePlannerConfig{
		AccountingConfig: &ContextAccountingConfig{
			OperationalTargetTokens:  8000,
			OperationalWarningTokens: 6400,
			ProjectTargetTokens:      20000,
			ProjectWarningTokens:     16000,
			ModelLimit:               128000,
			GenerationReserve:        4000,
		},
		CurrentOperationalUsage: 0,
		CurrentProjectUsage:     0,
	}
	
	// Run planning multiple times.
	plan1, err := PlanBudgetAwareExecution(deltaPlan, prior, config)
	if err != nil {
		t.Fatalf("first planning failed: %v", err)
	}
	
	plan2, err := PlanBudgetAwareExecution(deltaPlan, prior, config)
	if err != nil {
		t.Fatalf("second planning failed: %v", err)
	}
	
	// Verify same number of actions.
	if len(plan1.Actions) != len(plan2.Actions) {
		t.Fatalf("expected same number of actions, got %d and %d", len(plan1.Actions), len(plan2.Actions))
	}
	
	// Verify same order.
	for i := range plan1.Actions {
		if plan1.Actions[i].EntryID != plan2.Actions[i].EntryID {
			t.Errorf("action %d: expected entry %s, got %s", i, plan1.Actions[i].EntryID, plan2.Actions[i].EntryID)
		}
		if plan1.Actions[i].Operation != plan2.Actions[i].Operation {
			t.Errorf("action %d: expected operation %s, got %s", i, plan1.Actions[i].Operation, plan2.Actions[i].Operation)
		}
	}
}

// TestBudgetAwarePlanner_IdempotentReplay tests that same inputs produce same plan.
func TestBudgetAwarePlanner_IdempotentReplay(t *testing.T) {
	prior := createTestWorkingSet(
		createTestEntry("entry-1", CategoryProject, 5000, false),
	)
	desired := createTestWorkingSet(
		createTestEntry("entry-1", CategoryProject, 5000, false),
		createTestEntry("entry-2", CategoryProject, 3000, false),
	)
	
	deltaPlan := createTestDeltaPlan(t, prior, desired)
	
	config := &BudgetAwarePlannerConfig{
		AccountingConfig: &ContextAccountingConfig{
			OperationalTargetTokens:  8000,
			OperationalWarningTokens: 6400,
			ProjectTargetTokens:      20000,
			ProjectWarningTokens:     16000,
			ModelLimit:               128000,
			GenerationReserve:        4000,
		},
		CurrentOperationalUsage: 5000,
		CurrentProjectUsage:     5000,
	}
	
	plan1, err := PlanBudgetAwareExecution(deltaPlan, prior, config)
	if err != nil {
		t.Fatalf("first planning failed: %v", err)
	}
	
	plan2, err := PlanBudgetAwareExecution(deltaPlan, prior, config)
	if err != nil {
		t.Fatalf("second planning failed: %v", err)
	}
	
	// Verify identical results.
	if plan1.Blocked != plan2.Blocked {
		t.Error("expected same blocked status")
	}
	
	if plan1.OperationalUsage != plan2.OperationalUsage {
		t.Errorf("expected same operational usage, got %d and %d", plan1.OperationalUsage, plan2.OperationalUsage)
	}
	
	if plan1.ProjectUsage != plan2.ProjectUsage {
		t.Errorf("expected same project usage, got %d and %d", plan1.ProjectUsage, plan2.ProjectUsage)
	}
}

// TestBudgetAwarePlanner_ExecutionOrder tests that unloads come before loads.
func TestBudgetAwarePlanner_ExecutionOrder(t *testing.T) {
	prior := createTestWorkingSet(
		createTestEntry("old-entry", CategoryProject, 5000, false),
	)
	desired := createTestWorkingSet(
		createTestEntry("new-entry", CategoryProject, 8000, false),
	)
	
	deltaPlan := createTestDeltaPlan(t, prior, desired)
	
	config := &BudgetAwarePlannerConfig{
		AccountingConfig: &ContextAccountingConfig{
			OperationalTargetTokens:  8000,
			OperationalWarningTokens: 6400,
			ProjectTargetTokens:      20000,
			ProjectWarningTokens:     16000,
			ModelLimit:               128000,
			GenerationReserve:        4000,
		},
		CurrentOperationalUsage: 0,
		CurrentProjectUsage:     5000,
	}
	
	plan, err := PlanBudgetAwareExecution(deltaPlan, prior, config)
	if err != nil {
		t.Fatalf("planning failed: %v", err)
	}
	
	if plan.Blocked {
		t.Fatalf("expected plan to not be blocked, got: %s", plan.BlockReason)
	}
	
	// Verify unload comes before load.
	foundUnload := false
	for _, action := range plan.Actions {
		if action.Operation == OpUnload {
			foundUnload = true
		} else if action.Operation == OpLoad {
			// If we found a load, unload must have already been seen.
			if !foundUnload {
				t.Error("expected UNLOAD to come before LOAD in execution order")
			}
		}
	}
}

// TestBudgetAwarePlanner_NilInputs tests error handling for nil inputs.
func TestBudgetAwarePlanner_NilInputs(t *testing.T) {
	config := &BudgetAwarePlannerConfig{
		AccountingConfig: &ContextAccountingConfig{
			OperationalTargetTokens:  8000,
			OperationalWarningTokens: 6400,
			ProjectTargetTokens:      20000,
			ProjectWarningTokens:     16000,
			ModelLimit:               128000,
			GenerationReserve:        4000,
		},
	}
	
	// Test nil delta plan.
	_, err := PlanBudgetAwareExecution(nil, createTestWorkingSet(), config)
	if err == nil {
		t.Error("expected error for nil delta plan")
	}
	
	// Test nil current state.
	deltaPlan := createTestDeltaPlan(t, createTestWorkingSet(), createTestWorkingSet())
	_, err = PlanBudgetAwareExecution(deltaPlan, nil, config)
	if err == nil {
		t.Error("expected error for nil current state")
	}
	
	// Test nil config.
	_, err = PlanBudgetAwareExecution(deltaPlan, createTestWorkingSet(), nil)
	if err == nil {
		t.Error("expected error for nil config")
	}
	
	// Test nil accounting config.
	_, err = PlanBudgetAwareExecution(deltaPlan, createTestWorkingSet(), &BudgetAwarePlannerConfig{})
	if err == nil {
		t.Error("expected error for nil accounting config")
	}
}

// TestBudgetAwarePlanner_OperationalBudgetExceeded tests operational budget enforcement.
func TestBudgetAwarePlanner_OperationalBudgetExceeded(t *testing.T) {
	prior := createTestWorkingSet()
	desired := createTestWorkingSet(
		createTestEntry("op-entry", CategoryOperational, 10000, false), // Exceeds 8K target
	)
	
	deltaPlan := createTestDeltaPlan(t, prior, desired)
	
	config := &BudgetAwarePlannerConfig{
		AccountingConfig: &ContextAccountingConfig{
			OperationalTargetTokens:  8000,
			OperationalWarningTokens: 6400,
			ProjectTargetTokens:      20000,
			ProjectWarningTokens:     16000,
			ModelLimit:               128000,
			GenerationReserve:        4000,
		},
		CurrentOperationalUsage: 0,
		CurrentProjectUsage:     0,
	}
	
	plan, err := PlanBudgetAwareExecution(deltaPlan, prior, config)
	if err != nil {
		t.Fatalf("planning failed: %v", err)
	}
	
	if !plan.Blocked {
		t.Fatal("expected plan to be blocked due to operational budget exceeded")
	}
}

// TestBudgetAwarePlanner_ReplaceEntry tests replacing an entry with different content.
func TestBudgetAwarePlanner_ReplaceEntry(t *testing.T) {
	prior := createTestWorkingSet(
		createTestEntry("entry-1", CategoryProject, 5000, false),
	)
	
	// Create desired with same ID but different fingerprint (simulating content change).
	desiredEntry := createTestEntry("entry-1", CategoryProject, 6000, false)
	desiredEntry.Fingerprint = ComputeFingerprint("different-content")
	desired := createTestWorkingSet(desiredEntry)
	
	deltaPlan := createTestDeltaPlan(t, prior, desired)
	
	config := &BudgetAwarePlannerConfig{
		AccountingConfig: &ContextAccountingConfig{
			OperationalTargetTokens:  8000,
			OperationalWarningTokens: 6400,
			ProjectTargetTokens:      20000,
			ProjectWarningTokens:     16000,
			ModelLimit:               128000,
			GenerationReserve:        4000,
		},
		CurrentOperationalUsage: 5000,
		CurrentProjectUsage:     5000,
	}
	
	plan, err := PlanBudgetAwareExecution(deltaPlan, prior, config)
	if err != nil {
		t.Fatalf("planning failed: %v", err)
	}
	
	if plan.Blocked {
		t.Fatalf("expected plan to not be blocked, got: %s", plan.BlockReason)
	}
	
	// Should have a LOAD action for the replaced entry.
	foundLoad := false
	for _, action := range plan.Actions {
		if action.EntryID == "entry-1" && action.Operation == OpLoad {
			foundLoad = true
			break
		}
	}
	
	if !foundLoad {
		t.Error("expected LOAD action for replaced entry")
	}
}

// TestBudgetAwarePlanner_String tests the String method output.
func TestBudgetAwarePlanner_String(t *testing.T) {
	prior := createTestWorkingSet()
	desired := createTestWorkingSet(
		createTestEntry("entry-1", CategoryProject, 5000, false),
	)
	
	deltaPlan := createTestDeltaPlan(t, prior, desired)
	
	config := &BudgetAwarePlannerConfig{
		AccountingConfig: &ContextAccountingConfig{
			OperationalTargetTokens:  8000,
			OperationalWarningTokens: 6400,
			ProjectTargetTokens:      20000,
			ProjectWarningTokens:     16000,
			ModelLimit:               128000,
			GenerationReserve:        4000,
		},
		CurrentOperationalUsage: 0,
		CurrentProjectUsage:     0,
	}
	
	plan, err := PlanBudgetAwareExecution(deltaPlan, prior, config)
	if err != nil {
		t.Fatalf("planning failed: %v", err)
	}
	
	str := plan.String()
	if str == "" {
		t.Error("expected non-empty string representation")
	}
	
	// Test blocked plan string.
	blockedPlan := &BudgetAwarePlan{
		Blocked:            true,
		BlockReason:        "test block",
		UnresolvedEntryIDs: []string{"entry-1"},
	}
	
	blockedStr := blockedPlan.String()
	if blockedStr == "" {
		t.Error("expected non-empty string for blocked plan")
	}
}