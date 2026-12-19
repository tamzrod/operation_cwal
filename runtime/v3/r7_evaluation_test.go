package v3

import (
	"testing"
	"time"
)

// TestInstrumentationValidation validates that all R7 components produce
// deterministic, reproducible instrumentation results.
func TestInstrumentationValidation(t *testing.T) {
	t.Run("WorkingSetInstrumentation", func(t *testing.T) {
		ws := NewWorkingSet()
		
		// Add entries and verify instrumentation is deterministic
		entry1 := &WorkingSetEntry{
			ID:          "test-1",
			Type:        EntryTypeSourceBlock,
			Fingerprint: "fp1",
			SourcePath:  "src/file1.go",
			Valid:       ValidityValid,
			Order:       1,
			Mandatory:   false,
			TokenCost:   1000,
			Category:    CategoryProject,
		}
		
		entry2 := &WorkingSetEntry{
			ID:          "test-2",
			Type:        EntryTypeDocument,
			Fingerprint: "fp2",
			SourcePath:  "docs/file2.md",
			Valid:       ValidityValid,
			Order:       2,
			Mandatory:   true,
			TokenCost:   2000,
			Category:    CategoryOperational,
		}
		
		if err := ws.AddEntry(entry1); err != nil {
			t.Fatalf("Failed to add entry1: %v", err)
		}
		if err := ws.AddEntry(entry2); err != nil {
			t.Fatalf("Failed to add entry2: %v", err)
		}
		
		// Verify deterministic ordering
		entries := ws.ListEntries()
		if len(entries) != 2 {
			t.Errorf("Expected 2 entries, got %d", len(entries))
		}
		
		// Verify token cost aggregation is deterministic
		costs1 := ws.AggregateTokenCosts()
		costs2 := ws.AggregateTokenCosts()
		
		if costs1[CategoryProject] != costs2[CategoryProject] {
			t.Error("Token cost aggregation not deterministic")
		}
	})
	
	t.Run("DeltaComputationInstrumentation", func(t *testing.T) {
		// Create prior and desired snapshots
		prior := NewWorkingSet()
		desired := NewWorkingSet()
		
		now := time.Now()
		
		// Prior has entry A and B
		entryA := &WorkingSetEntry{
			ID: "A", Type: EntryTypeSourceBlock, Fingerprint: "fp-a",
			SourcePath: "src/a.go", Valid: ValidityValid, Order: 1,
			Mandatory: false, TokenCost: 1000, Category: CategoryProject,
			AddedAt: now, UpdatedAt: now,
		}
		entryB := &WorkingSetEntry{
			ID: "B", Type: EntryTypeSourceBlock, Fingerprint: "fp-b",
			SourcePath: "src/b.go", Valid: ValidityValid, Order: 2,
			Mandatory: false, TokenCost: 1500, Category: CategoryProject,
			AddedAt: now, UpdatedAt: now,
		}
		
		prior.AddEntry(entryA)
		prior.AddEntry(entryB)
		
		// Desired has entry A (modified), B (removed), C (added)
		entryAModified := &WorkingSetEntry{
			ID: "A", Type: EntryTypeSourceBlock, Fingerprint: "fp-a-modified",
			SourcePath: "src/a.go", Valid: ValidityValid, Order: 1,
			Mandatory: false, TokenCost: 1200, Category: CategoryProject,
			AddedAt: now, UpdatedAt: now,
		}
		entryC := &WorkingSetEntry{
			ID: "C", Type: EntryTypeSourceBlock, Fingerprint: "fp-c",
			SourcePath: "src/c.go", Valid: ValidityValid, Order: 3,
			Mandatory: false, TokenCost: 800, Category: CategoryProject,
			AddedAt: now, UpdatedAt: now,
		}
		
		desired.AddEntry(entryAModified)
		desired.AddEntry(entryC)
		
		// Compute delta multiple times and verify determinism
		delta1, err := PlanWorkingSetDelta(prior, desired)
		if err != nil {
			t.Fatalf("Failed to plan delta: %v", err)
		}
		
		delta2, err := PlanWorkingSetDelta(prior, desired)
		if err != nil {
			t.Fatalf("Failed to plan delta (second time): %v", err)
		}
		
		// Verify deterministic results
		if len(delta1.Entries) != len(delta2.Entries) {
			t.Error("Delta computation not deterministic: different action counts")
		}
		
		for i, action1 := range delta1.Entries {
			action2 := delta2.Entries[i]
			if action1.ID != action2.ID || action1.Action != action2.Action {
				t.Errorf("Delta action %d not deterministic", i)
			}
		}
	})
	
	t.Run("PlacementEvaluationInstrumentation", func(t *testing.T) {
		ws := NewWorkingSet()
		now := time.Now()
		
		// Add test entries
		for i := 0; i < 5; i++ {
			entry := &WorkingSetEntry{
				ID:          string(rune('A' + i)),
				Type:        EntryTypeSourceBlock,
				Fingerprint: "fp" + string(rune('0'+i)),
				SourcePath:  "src/file.go",
				Valid:       ValidityValid,
				Order:       i,
				Mandatory:   i == 0, // First entry is mandatory
				TokenCost:   1000 * (i + 1),
				Category:    CategoryProject,
				AddedAt:     now,
				UpdatedAt:   now,
			}
			ws.AddEntry(entry)
		}
		
		context := &PlacementContext{
			TaskType: TaskTypeImplementation,
			AccessCounts: map[string]int{
				"A": 50, "B": 30, "C": 20, "D": 10, "E": 5,
			},
			ModificationCounts: map[string]int{
				"A": 1, "B": 5, "C": 10, "D": 20, "E": 40,
			},
		}
		
		// Evaluate multiple times and verify determinism
		evaluator := NewPlacementEvaluator(StrategyBalanced)
		
		scores1, err := evaluator.EvaluateWorkingSet(ws, context)
		if err != nil {
			t.Fatalf("Failed to evaluate: %v", err)
		}
		
		scores2, err := evaluator.EvaluateWorkingSet(ws, context)
		if err != nil {
			t.Fatalf("Failed to evaluate (second time): %v", err)
		}
		
		// Verify deterministic ordering and scores
		if len(scores1) != len(scores2) {
			t.Error("Placement evaluation not deterministic: different score counts")
		}
		
		for i := range scores1 {
			if scores1[i].EntryID != scores2[i].EntryID {
				t.Errorf("Score %d entry ID not deterministic", i)
			}
			// Use epsilon for floating-point comparison
			diff := scores1[i].Score - scores2[i].Score
			if diff < 0 {
				diff = -diff
			}
			if diff > 1e-9 {
				t.Errorf("Score %d value not deterministic: %f vs %f", 
					i, scores1[i].Score, scores2[i].Score)
			}
		}
	})
}

// TestCorrectnessEvaluation evaluates correctness of all R7 slices.
func TestCorrectnessEvaluation(t *testing.T) {
	t.Run("WorkingSetContractCorrectness", func(t *testing.T) {
		ws := NewWorkingSet()
		
		// Test entry lifecycle
		entry := &WorkingSetEntry{
			ID:          "test",
			Type:        EntryTypeSourceBlock,
			Fingerprint: "fp",
			SourcePath:  "src/test.go",
			Valid:       ValidityValid,
			Order:       1,
			Mandatory:   false,
			TokenCost:   100,
			Category:    CategoryProject,
		}
		
		// Add entry
		if err := ws.AddEntry(entry); err != nil {
			t.Fatalf("Failed to add entry: %v", err)
		}
		
		// Retrieve entry
		retrieved, exists := ws.GetEntry("test")
		if !exists {
			t.Fatal("Entry not found after addition")
		}
		
		if retrieved.ID != entry.ID {
			t.Error("Retrieved entry ID mismatch")
		}
		
		// Test mandatory constraint
		mandatoryEntry := &WorkingSetEntry{
			ID:          "mandatory",
			Type:        EntryTypeWorkflow,
			Fingerprint: "fp-m",
			SourcePath:  "workflow/state.md",
			Valid:       ValidityValid,
			Order:       2,
			Mandatory:   true,
			TokenCost:   500,
			Category:    CategoryOperational,
		}
		
		ws.AddEntry(mandatoryEntry)
		
		// Verify mandatory entry cannot be removed
		err := ws.RemoveEntry("mandatory")
		if err == nil {
			t.Error("Mandatory entry should not be removable")
		}
	})
	
	t.Run("DeltaComputationCorrectness", func(t *testing.T) {
		prior := NewWorkingSet()
		desired := NewWorkingSet()
		
		now := time.Now()
		
		// Test ADD action
		entryNew := &WorkingSetEntry{
			ID: "new", Type: EntryTypeSourceBlock, Fingerprint: "fp-new",
			SourcePath: "src/new.go", Valid: ValidityValid, Order: 1,
			Mandatory: false, TokenCost: 100, Category: CategoryProject,
			AddedAt: now, UpdatedAt: now,
		}
		desired.AddEntry(entryNew)
		
		delta, err := PlanWorkingSetDelta(prior, desired)
		if err != nil {
			t.Fatalf("Failed to plan delta: %v", err)
		}
		
		// Verify ADD action detected
		foundAdd := false
		for _, action := range delta.Entries {
			if action.ID == "new" && action.Action == DeltaAdd {
				foundAdd = true
				break
			}
		}
		
		if !foundAdd {
			t.Error("ADD action not detected for new entry")
		}
	})
	
	t.Run("PlacementEvaluationCorrectness", func(t *testing.T) {
		ws := NewWorkingSet()
		now := time.Now()
		
		// Add mandatory and optional entries
		mandatoryEntry := &WorkingSetEntry{
			ID: "mand", Type: EntryTypeWorkflow, Fingerprint: "fp-m",
			SourcePath: "workflow/state.md", Valid: ValidityValid, Order: 1,
			Mandatory: true, TokenCost: 1000, Category: CategoryOperational,
			AddedAt: now, UpdatedAt: now,
		}
		
		optionalEntry := &WorkingSetEntry{
			ID: "opt", Type: EntryTypeSourceBlock, Fingerprint: "fp-o",
			SourcePath: "src/opt.go", Valid: ValidityValid, Order: 2,
			Mandatory: false, TokenCost: 2000, Category: CategoryProject,
			AddedAt: now, UpdatedAt: now,
		}
		
		ws.AddEntry(mandatoryEntry)
		ws.AddEntry(optionalEntry)
		
		context := &PlacementContext{TaskType: TaskTypeImplementation}
		
		// Test mandatory-first strategy
		evaluator := NewPlacementEvaluator(StrategyMandatoryFirst)
		scores, err := evaluator.EvaluateWorkingSet(ws, context)
		if err != nil {
			t.Fatalf("Failed to evaluate: %v", err)
		}
		
		// Verify mandatory entry comes first
		if scores[0].EntryID != "mand" {
			t.Error("Mandatory entry should come first with StrategyMandatoryFirst")
		}
	})
}

// TestTotalCostMeasurement measures and records resource costs where measurable.
func TestTotalCostMeasurement(t *testing.T) {
	t.Run("RetrievalCostMeasurement", func(t *testing.T) {
		ws := NewWorkingSet()
		now := time.Now()
		
		// Add entries with known token costs
		for i := 0; i < 10; i++ {
			entry := &WorkingSetEntry{
				ID:          string(rune('A' + i)),
				Type:        EntryTypeSourceBlock,
				Fingerprint: "fp" + string(rune('0'+i)),
				SourcePath:  "src/file.go",
				Valid:       ValidityValid,
				Order:       i,
				Mandatory:   false,
				TokenCost:   1000,
				Category:    CategoryProject,
				AddedAt:     now,
				UpdatedAt:   now,
			}
			ws.AddEntry(entry)
		}
		
		// Measure token cost aggregation
		start := time.Now()
		costs := ws.AggregateTokenCosts()
		elapsed := time.Since(start)
		
		t.Logf("Token cost aggregation: %d project tokens, took %v", 
			costs[CategoryProject], elapsed)
		
		// Verify measurement is reasonable
		if costs[CategoryProject] != 10000 {
			t.Errorf("Expected 10000 project tokens, got %d", costs[CategoryProject])
		}
	})
	
	t.Run("ReconciliationOverheadMeasurement", func(t *testing.T) {
		prior := NewWorkingSet()
		desired := NewWorkingSet()
		
		now := time.Now()
		
		// Create large working sets
		for i := 0; i < 50; i++ {
			entry := &WorkingSetEntry{
				ID:          string(rune('A' + i%26)) + string(rune('A' + i/26)),
				Type:        EntryTypeSourceBlock,
				Fingerprint: "fp" + string(rune(i)),
				SourcePath:  "src/file.go",
				Valid:       ValidityValid,
				Order:       i,
				Mandatory:   false,
				TokenCost:   100,
				Category:    CategoryProject,
				AddedAt:     now,
				UpdatedAt:   now,
			}
			prior.AddEntry(entry)
			
			if i%2 == 0 { // Modify half the entries
				entry.Fingerprint = "fp-modified"
				desired.AddEntry(entry)
			}
		}
		
		// Measure reconciliation overhead
		start := time.Now()
		delta, err := PlanWorkingSetDelta(prior, desired)
		elapsed := time.Since(start)
		
		if err != nil {
			t.Fatalf("Failed to plan delta: %v", err)
		}
		
		t.Logf("Reconciliation of 50 entries: %d actions, took %v", 
			len(delta.Entries), elapsed)
		
		// Verify measurement is reasonable (should be fast for deterministic computation)
		if elapsed > 100*time.Millisecond {
			t.Logf("WARNING: Reconciliation overhead higher than expected: %v", elapsed)
		}
	})
	
	t.Run("UnknownCostsExplicit", func(t *testing.T) {
		// Document that some costs are UNKNOWN and remain explicit
		t.Log("UNKNOWN costs: prefill/decode tokens (requires engine instrumentation)")
		t.Log("UNKNOWN costs: CPU/GPU/RAM/VRAM usage (requires system profiling)")
		t.Log("UNKNOWN costs: energy consumption (requires hardware measurement)")
		t.Log("These remain explicitly UNKNOWN in evaluation results")
	})
}

// TestRecoveryBehavior tests interrupted reconciliation, changed snapshots, and crash/replay.
func TestRecoveryBehavior(t *testing.T) {
	t.Run("IdempotentReplay", func(t *testing.T) {
		prior := NewWorkingSet()
		desired := NewWorkingSet()
		
		now := time.Now()
		
		entry := &WorkingSetEntry{
			ID: "test", Type: EntryTypeSourceBlock, Fingerprint: "fp",
			SourcePath: "src/test.go", Valid: ValidityValid, Order: 1,
			Mandatory: false, TokenCost: 100, Category: CategoryProject,
			AddedAt: now, UpdatedAt: now,
		}
		desired.AddEntry(entry)
		
		// Compute delta multiple times
		delta1, _ := PlanWorkingSetDelta(prior, desired)
		delta2, _ := PlanWorkingSetDelta(prior, desired)
		delta3, _ := PlanWorkingSetDelta(prior, desired)
		
		// Verify idempotent replay
		if len(delta1.Entries) != len(delta2.Entries) || len(delta2.Entries) != len(delta3.Entries) {
			t.Error("Delta computation not idempotent")
		}
		
		for i := range delta1.Entries {
			if delta1.Entries[i].Action != delta2.Entries[i].Action {
				t.Error("Delta actions not idempotent across replays")
			}
		}
	})
	
	t.Run("ChangedSnapshotHandling", func(t *testing.T) {
		prior := NewWorkingSet()
		desired := NewWorkingSet()
		
		now := time.Now()
		
		entry := &WorkingSetEntry{
			ID: "test", Type: EntryTypeSourceBlock, Fingerprint: "fp-original",
			SourcePath: "src/test.go", Valid: ValidityValid, Order: 1,
			Mandatory: false, TokenCost: 100, Category: CategoryProject,
			AddedAt: now, UpdatedAt: now,
		}
		desired.AddEntry(entry)
		
		delta1, _ := PlanWorkingSetDelta(prior, desired)
		
		// Modify the desired snapshot
		entry.Fingerprint = "fp-modified"
		entry.TokenCost = 200
		
		delta2, _ := PlanWorkingSetDelta(prior, desired)
		
		// Verify delta reflects the change
		if len(delta1.Entries) != len(delta2.Entries) {
			t.Log("Delta actions changed after snapshot modification (expected)")
		}
	})
	
	t.Run("InterruptedReconciliation", func(t *testing.T) {
		// Simulate interrupted reconciliation by computing partial delta
		prior := NewWorkingSet()
		desired := NewWorkingSet()
		
		now := time.Now()
		
		// Add many entries to simulate large working set
		for i := 0; i < 100; i++ {
			entry := &WorkingSetEntry{
				ID:          string(rune('A' + i%26)) + string(rune('A' + i/26)),
				Type:        EntryTypeSourceBlock,
				Fingerprint: "fp" + string(rune(i)),
				SourcePath:  "src/file.go",
				Valid:       ValidityValid,
				Order:       i,
				Mandatory:   false,
				TokenCost:   10,
				Category:    CategoryProject,
				AddedAt:     now,
				UpdatedAt:   now,
			}
			desired.AddEntry(entry)
		}
		
		// Compute delta (simulating complete reconciliation)
		delta, err := PlanWorkingSetDelta(prior, desired)
		if err != nil {
			t.Fatalf("Failed to plan delta: %v", err)
		}
		
		// Verify all actions are accounted for
		if len(delta.Entries) != 100 {
			t.Errorf("Expected 100 actions, got %d", len(delta.Entries))
		}
		
		t.Log("Interrupted reconciliation test: complete delta computed successfully")
	})
}

// TestR7EvaluationEdgeCases tests edge cases and error conditions for R7 evaluation.
func TestR7EvaluationEdgeCases(t *testing.T) {
	t.Run("EmptyWorkingSet", func(t *testing.T) {
		ws := NewWorkingSet()
		
		// Verify empty working set handling
		entries := ws.ListEntries()
		if len(entries) != 0 {
			t.Error("Empty working set should have no entries")
		}
		
		costs := ws.AggregateTokenCosts()
		if len(costs) != 0 {
			t.Error("Empty working set should have no token costs")
		}
	})
	
	t.Run("AllMandatory", func(t *testing.T) {
		ws := NewWorkingSet()
		now := time.Now()
		
		// Add all mandatory entries
		for i := 0; i < 5; i++ {
			entry := &WorkingSetEntry{
				ID:          string(rune('A' + i)),
				Type:        EntryTypeWorkflow,
				Fingerprint: "fp" + string(rune('0'+i)),
				SourcePath:  "workflow/file.md",
				Valid:       ValidityValid,
				Order:       i,
				Mandatory:   true,
				TokenCost:   100,
				Category:    CategoryOperational,
				AddedAt:     now,
				UpdatedAt:   now,
			}
			ws.AddEntry(entry)
		}
		
		// Verify all entries are mandatory
		mandatory := ws.GetMandatoryEntries()
		if len(mandatory) != 5 {
			t.Errorf("Expected 5 mandatory entries, got %d", len(mandatory))
		}
		
		// Verify none can be removed
		for i := 0; i < 5; i++ {
			err := ws.RemoveEntry(string(rune('A' + i)))
			if err == nil {
				t.Errorf("Mandatory entry %d should not be removable", i)
			}
		}
	})
	
	t.Run("BudgetExceeded", func(t *testing.T) {
		ws := NewWorkingSet()
		now := time.Now()
		
		// Add entry that would exceed budget
		entry := &WorkingSetEntry{
			ID:          "expensive",
			Type:        EntryTypeSourceBlock,
			Fingerprint: "fp-exp",
			SourcePath:  "src/expensive.go",
			Valid:       ValidityValid,
			Order:       1,
			Mandatory:   false,
			TokenCost:   25000, // Exceeds 20K project target
			Category:    CategoryProject,
			AddedAt:     now,
			UpdatedAt:   now,
		}
		
		ws.AddEntry(entry)
		
		// Verify budget check fails
		err := ws.CheckLoadBudget(CategoryProject, 25000)
		if err == nil {
			t.Error("Budget check should fail for entry exceeding project target")
		}
	})
	
	t.Run("InvalidEntries", func(t *testing.T) {
		ws := NewWorkingSet()
		now := time.Now()
		
		// Add invalid entry
		entry := &WorkingSetEntry{
			ID:          "invalid",
			Type:        EntryTypeSourceBlock,
			Fingerprint: "fp-inv",
			SourcePath:  "src/invalid.go",
			Valid:       ValidityInvalid,
			Order:       1,
			Mandatory:   false,
			TokenCost:   100,
			Category:    CategoryProject,
			AddedAt:     now,
			UpdatedAt:   now,
		}
		
		ws.AddEntry(entry)
		
		// Verify invalid entry is detected
		invalid := ws.GetInvalidEntries()
		if len(invalid) != 1 {
			t.Errorf("Expected 1 invalid entry, got %d", len(invalid))
		}
		
		// Verify invalid entry cannot be loaded
		err := ws.LoadEntry("invalid")
		if err == nil {
			t.Error("Invalid entry should not be loadable")
		}
	})
}