package v3

import (
	"testing"
	"time"
)

// Test helper to create a working-set entry with specified properties.
func createTestEntry(id string, category ContextCategory, tokenCost int, mandatory bool) *WorkingSetEntry {
	return &WorkingSetEntry{
		ID:          id,
		Type:        EntryTypeSourceBlock,
		Fingerprint: ComputeFingerprint("content-" + id),
		SourcePath:  "test/source/" + id,
		Valid:       ValidityValid,
		Order:       0,
		Mandatory:   mandatory,
		TokenCost:   tokenCost,
		Category:    category,
		Loaded:      false,
		AddedAt:     time.Now(),
		UpdatedAt:   time.Now(),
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

// TestBudgetAwarePlanner_ReplaceNetAccounting verifies that a same-category
// REPLACE is charged under net accounting: the prior version's cost is freed
// as the new version loads, so a replace that fits by net change is not
// blocked and projected usage reflects net membership. Matched controls pin
// that ADD still charges the full cost and that a net-exceeding replace is
// still blocked. L04-F1 regression coverage.
func TestBudgetAwarePlanner_ReplaceNetAccounting(t *testing.T) {
	accounting := &ContextAccountingConfig{
		OperationalTargetTokens:  8000,
		OperationalWarningTokens: 6400,
		ProjectTargetTokens:      20000,
		ProjectWarningTokens:     16000,
		ModelLimit:               128000,
		GenerationReserve:        4000,
	}

	// Scenario: a loaded 6000-token project entry is replaced in place by a
	// 7000-token version. Current project usage 14000 includes the prior.
	// Net change: 14000 - 6000 + 7000 = 15000 <= 20000, so it must fit.
	prior := createTestWorkingSet(createTestEntry("entry-1", CategoryProject, 6000, false))
	desiredEntry := createTestEntry("entry-1", CategoryProject, 7000, false)
	desiredEntry.Fingerprint = ComputeFingerprint("changed-content")
	desired := createTestWorkingSet(desiredEntry)

	config := &BudgetAwarePlannerConfig{
		AccountingConfig:        accounting,
		CurrentOperationalUsage: 0,
		CurrentProjectUsage:     14000,
	}

	plan, err := PlanBudgetAwareExecution(createTestDeltaPlan(t, prior, desired), prior, config)
	if err != nil {
		t.Fatalf("planning failed: %v", err)
	}
	if plan.Blocked {
		t.Errorf("replace fitting by net change (14000-6000+7000=15000 <= 20000) must not be blocked, got: %s", plan.BlockReason)
	}
	if plan.ProjectUsage != 15000 {
		t.Errorf("expected net projected project usage 15000, got %d (prior cost must be freed, not double-counted)", plan.ProjectUsage)
	}

	// Matched control A: adding a new 7000-token entry while retaining the
	// loaded 6000-token prior entry charges the full cost and remains blocked:
	// 14000 + 7000 = 21000 > 20000. (The desired snapshot retains entry-1 so
	// no removal frees its cost; only the ADD is charged.)
	addPrior := createTestWorkingSet(createTestEntry("entry-1", CategoryProject, 6000, false))
	retained := createTestEntry("entry-1", CategoryProject, 6000, false) // same fingerprint: RETAIN
	addDesired := createTestEntry("entry-2", CategoryProject, 7000, false)
	addPlan, err := PlanBudgetAwareExecution(
		createTestDeltaPlan(t, addPrior, createTestWorkingSet(retained, addDesired)), addPrior, config)
	if err != nil {
		t.Fatalf("add planning failed: %v", err)
	}
	if !addPlan.Blocked {
		t.Error("control A: ADD of 7000 onto 14000 must remain blocked (21000 > 20000)")
	}

	// Matched control B: a replace whose net change still exceeds the target
	// remains blocked: 14000 - 6000 + 15000 = 23000 > 20000.
	bigDesired := createTestEntry("entry-1", CategoryProject, 15000, false)
	bigDesired.Fingerprint = ComputeFingerprint("changed-big")
	bigPlan, err := PlanBudgetAwareExecution(
		createTestDeltaPlan(t, prior, createTestWorkingSet(bigDesired)), prior, config)
	if err != nil {
		t.Fatalf("big replace planning failed: %v", err)
	}
	if !bigPlan.Blocked {
		t.Error("control B: replace with net 23000 > 20000 must remain blocked")
	}

	// Category-change replace: the entry leaves operational for project. The
	// prior cost is freed from operational and the new cost charged to project.
	catPrior := createTestWorkingSet(createTestEntry("entry-4", CategoryOperational, 7000, false))
	catDesired := createTestEntry("entry-4", CategoryProject, 7000, false)
	catDesired.Fingerprint = ComputeFingerprint("changed-category")
	catConfig := &BudgetAwarePlannerConfig{
		AccountingConfig:        accounting,
		CurrentOperationalUsage: 7000,
		CurrentProjectUsage:     10000,
	}
	catPlan, err := PlanBudgetAwareExecution(
		createTestDeltaPlan(t, catPrior, createTestWorkingSet(catDesired)), catPrior, catConfig)
	if err != nil {
		t.Fatalf("category-change planning failed: %v", err)
	}
	if catPlan.Blocked {
		t.Errorf("category-change replace must not be blocked (project 10000+7000=17000 <= 20000), got: %s", catPlan.BlockReason)
	}
	if catPlan.OperationalUsage != 0 {
		t.Errorf("expected operational usage to drop to 0 after the entry leaves operational, got %d", catPlan.OperationalUsage)
	}
	if catPlan.ProjectUsage != 17000 {
		t.Errorf("expected projected project usage 17000, got %d", catPlan.ProjectUsage)
	}
}
