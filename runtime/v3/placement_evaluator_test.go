package v3

import (
	"fmt"
	"testing"
	"time"
)

func TestPlacementEvaluationFramework(t *testing.T) {
	// Create a working set with various entries
	ws := NewWorkingSet()
	
	now := time.Now()
	
	// Add operational entry (stable, mandatory)
	opEntry := &WorkingSetEntry{
		ID:           "op-core",
		Type:         EntryTypeWorkflow,
		Fingerprint:  "abc123",
		SourcePath:   "workflow/v3/state.md",
		Valid:        ValidityValid,
		Order:        1,
		Mandatory:    true,
		TokenCost:    5000,
		Category:     CategoryOperational,
		Loaded:       true,
		AddedAt:      now.Add(-24 * time.Hour),
		UpdatedAt:    now.Add(-1 * time.Hour),
	}
	
	// Add project entry (frequently modified)
	projEntry := &WorkingSetEntry{
		ID:           "proj-source",
		Type:         EntryTypeSourceBlock,
		Fingerprint:  "def456",
		SourcePath:   "runtime/v3/working_set.go",
		Valid:        ValidityValid,
		Order:        2,
		Mandatory:    false,
		TokenCost:    8000,
		Category:     CategoryProject,
		Loaded:       true,
		AddedAt:      now.Add(-12 * time.Hour),
		UpdatedAt:    now.Add(-5 * time.Minute),
	}
	
	// Add document entry (moderately relevant)
	docEntry := &WorkingSetEntry{
		ID:           "doc-roadmap",
		Type:         EntryTypeDocument,
		Fingerprint:  "ghi789",
		SourcePath:   "planning/V3-RUNTIME-FIRST-ROADMAP.md",
		Valid:        ValidityValid,
		Order:        3,
		Mandatory:    false,
		TokenCost:    3000,
		Category:     CategoryProject,
		Loaded:       false,
		AddedAt:      now.Add(-6 * time.Hour),
		UpdatedAt:    now.Add(-2 * time.Hour),
	}
	
	if err := ws.AddEntry(opEntry); err != nil {
		t.Fatalf("Failed to add operational entry: %v", err)
	}
	if err := ws.AddEntry(projEntry); err != nil {
		t.Fatalf("Failed to add project entry: %v", err)
	}
	if err := ws.AddEntry(docEntry); err != nil {
		t.Fatalf("Failed to add document entry: %v", err)
	}
	
	// Create placement context
	context := &PlacementContext{
		TaskType:        TaskTypeImplementation,
		RequiredEntries: []string{"op-core", "proj-source"},
		AccessCounts: map[string]int{
			"op-core":    50,
			"proj-source": 30,
			"doc-roadmap": 10,
		},
		ModificationCounts: map[string]int{
			"op-core":    1,  // Very stable
			"proj-source": 20, // Frequently modified
			"doc-roadmap": 5,  // Moderately stable
		},
		BudgetConstraints: DefaultBudgetConstraints(),
	}
	
	// Test balanced strategy
	evaluator := NewPlacementEvaluator(StrategyBalanced)
	scores, err := evaluator.EvaluateWorkingSet(ws, context)
	if err != nil {
		t.Fatalf("Failed to evaluate working set: %v", err)
	}
	
	if len(scores) != 3 {
		t.Errorf("Expected 3 scores, got %d", len(scores))
	}
	
	// Verify all entries have scores
	scoreMap := make(map[string]*PlacementScore)
	for _, score := range scores {
		scoreMap[score.EntryID] = score
		if score.Score < 0 || score.Score > 1 {
			t.Errorf("Entry %s has invalid score: %f", score.EntryID, score.Score)
		}
		if len(score.Factors) != 6 {
			t.Errorf("Entry %s has %d factors, expected 6", score.EntryID, len(score.Factors))
		}
	}
	
	// Verify mandatory entry scores high on mandatory factor
	opScore := scoreMap["op-core"]
	if opScore == nil {
		t.Fatal("Operational entry not found in scores")
	}
	if opScore.Factors[FactorMandatoryConstraint] != 1.0 {
		t.Errorf("Operational entry mandatory factor = %f, expected 1.0", opScore.Factors[FactorMandatoryConstraint])
	}
	
	// Verify stable entry scores high on modification frequency
	if opScore.Factors[FactorModificationFrequency] < 0.9 {
		t.Errorf("Stable entry modification frequency = %f, expected >= 0.9", opScore.Factors[FactorModificationFrequency])
	}
	
	// Verify frequently modified entry scores low on modification frequency
	projScore := scoreMap["proj-source"]
	if projScore == nil {
		t.Fatal("Project entry not found in scores")
	}
	if projScore.Factors[FactorModificationFrequency] > 0.6 {
		t.Errorf("Frequently modified entry modification frequency = %f, expected <= 0.6", projScore.Factors[FactorModificationFrequency])
	}
}

func TestStableOperationalPrefixHypothesis(t *testing.T) {
	ws := NewWorkingSet()
	now := time.Now()
	
	// Add stable operational entry
	stableOp := &WorkingSetEntry{
		ID:          "stable-op",
		Type:        EntryTypeWorkflow,
		Fingerprint: "stable123",
		SourcePath:  "workflow/v3/state.md",
		Valid:       ValidityValid,
		Order:       1,
		Mandatory:   true,
		TokenCost:   5000,
		Category:    CategoryOperational,
		Loaded:      true,
		AddedAt:     now.Add(-48 * time.Hour),
		UpdatedAt:   now.Add(-24 * time.Hour),
	}
	
	// Add frequently modified project entry
	modifiedProj := &WorkingSetEntry{
		ID:          "modified-proj",
		Type:        EntryTypeSourceBlock,
		Fingerprint: "mod456",
		SourcePath:  "runtime/v3/working_set.go",
		Valid:       ValidityValid,
		Order:       2,
		Mandatory:   false,
		TokenCost:   8000,
		Category:    CategoryProject,
		Loaded:      true,
		AddedAt:     now.Add(-1 * time.Hour),
		UpdatedAt:   now.Add(-1 * time.Minute),
	}
	
	ws.AddEntry(stableOp)
	ws.AddEntry(modifiedProj)
	
	context := &PlacementContext{
		TaskType: TaskTypeImplementation,
		AccessCounts: map[string]int{
			"stable-op":    100,
			"modified-proj": 20,
		},
		ModificationCounts: map[string]int{
			"stable-op":    0,  // Never modified
			"modified-proj": 30, // Frequently modified
		},
	}
	
	// Test stable prefix strategy
	evaluator := NewPlacementEvaluator(StrategyStablePrefix)
	scores, err := evaluator.EvaluateWorkingSet(ws, context)
	if err != nil {
		t.Fatalf("Failed to evaluate: %v", err)
	}
	
	// Verify stable entry comes first
	if scores[0].EntryID != "stable-op" {
		t.Errorf("Expected stable-op first with StrategyStablePrefix, got %s", scores[0].EntryID)
	}
	
	// Verify modification frequency factors are correct
	stableScore := findScore(scores, "stable-op")
	modifiedScore := findScore(scores, "modified-proj")
	
	if stableScore.Factors[FactorModificationFrequency] <= modifiedScore.Factors[FactorModificationFrequency] {
		t.Errorf("Stable entry should have higher modification frequency score: stable=%f, modified=%f",
			stableScore.Factors[FactorModificationFrequency],
			modifiedScore.Factors[FactorModificationFrequency])
	}
}

func TestFrequentlyModifiedTailHypothesis(t *testing.T) {
	ws := NewWorkingSet()
	now := time.Now()
	
	// Add stable entry
	stableEntry := &WorkingSetEntry{
		ID:          "stable",
		Type:        EntryTypeDocument,
		Fingerprint: "stable789",
		SourcePath:  "docs/stable.md",
		Valid:       ValidityValid,
		Order:       1,
		Mandatory:   false,
		TokenCost:   2000,
		Category:    CategoryProject,
		Loaded:      true,
		AddedAt:     now.Add(-72 * time.Hour),
		UpdatedAt:   now.Add(-48 * time.Hour),
	}
	
	// Add frequently modified entry
	modifiedEntry := &WorkingSetEntry{
		ID:          "modified",
		Type:        EntryTypeSourceBlock,
		Fingerprint: "mod123",
		SourcePath:  "src/changing.go",
		Valid:       ValidityValid,
		Order:       2,
		Mandatory:   false,
		TokenCost:   5000,
		Category:    CategoryProject,
		Loaded:      true,
		AddedAt:     now.Add(-30 * time.Minute),
		UpdatedAt:   now.Add(-1 * time.Minute),
	}
	
	ws.AddEntry(stableEntry)
	ws.AddEntry(modifiedEntry)
	
	context := &PlacementContext{
		TaskType: TaskTypeImplementation,
		ModificationCounts: map[string]int{
			"stable":   2,
			"modified": 40,
		},
	}
	
	// Test frequently modified tail strategy
	evaluator := NewPlacementEvaluator(StrategyFrequentlyModifiedTail)
	scores, err := evaluator.EvaluateWorkingSet(ws, context)
	if err != nil {
		t.Fatalf("Failed to evaluate: %v", err)
	}
	
	// Verify stable entry comes first (modified entries go to tail)
	if scores[0].EntryID != "stable" {
		t.Errorf("Expected stable first with StrategyFrequentlyModifiedTail, got %s", scores[0].EntryID)
	}
	
	// Verify modified entry is last
	if scores[len(scores)-1].EntryID != "modified" {
		t.Errorf("Expected modified last with StrategyFrequentlyModifiedTail, got %s", scores[len(scores)-1].EntryID)
	}
}

func TestMandatoryConstraintPreservation(t *testing.T) {
	ws := NewWorkingSet()
	now := time.Now()
	
	// Add mandatory entry with low relevance
	mandatoryLowRel := &WorkingSetEntry{
		ID:          "mandatory-low",
		Type:        EntryTypeWorkflow,
		Fingerprint: "mand123",
		SourcePath:  "workflow/authority.md",
		Valid:       ValidityValid,
		Order:       1,
		Mandatory:   true,
		TokenCost:   1000,
		Category:    CategoryOperational,
		Loaded:      true,
		AddedAt:     now.Add(-24 * time.Hour),
		UpdatedAt:   now.Add(-12 * time.Hour),
	}
	
	// Add non-mandatory entry with high relevance
	optionalHighRel := &WorkingSetEntry{
		ID:          "optional-high",
		Type:        EntryTypeSourceBlock,
		Fingerprint: "opt456",
		SourcePath:  "src/important.go",
		Valid:       ValidityValid,
		Order:       2,
		Mandatory:   false,
		TokenCost:   8000,
		Category:    CategoryProject,
		Loaded:      true,
		AddedAt:     now.Add(-1 * time.Hour),
		UpdatedAt:   now.Add(-5 * time.Minute),
	}
	
	ws.AddEntry(mandatoryLowRel)
	ws.AddEntry(optionalHighRel)
	
	context := &PlacementContext{
		TaskType: TaskTypeImplementation,
		RequiredEntries: []string{"optional-high"}, // Only optional is required
		AccessCounts: map[string]int{
			"mandatory-low":  5,
			"optional-high": 80,
		},
	}
	
	// Test mandatory first strategy
	evaluator := NewPlacementEvaluator(StrategyMandatoryFirst)
	scores, err := evaluator.EvaluateWorkingSet(ws, context)
	if err != nil {
		t.Fatalf("Failed to evaluate: %v", err)
	}
	
	// Verify mandatory entry comes first despite lower relevance
	if scores[0].EntryID != "mandatory-low" {
		t.Errorf("Expected mandatory-low first with StrategyMandatoryFirst, got %s", scores[0].EntryID)
	}
	
	// Verify mandatory factor is correct
	mandScore := findScore(scores, "mandatory-low")
	optScore := findScore(scores, "optional-high")
	
	if mandScore.Factors[FactorMandatoryConstraint] != 1.0 {
		t.Errorf("Mandatory entry factor = %f, expected 1.0", mandScore.Factors[FactorMandatoryConstraint])
	}
	
	if optScore.Factors[FactorMandatoryConstraint] != 0.0 {
		t.Errorf("Optional entry factor = %f, expected 0.0", optScore.Factors[FactorMandatoryConstraint])
	}
}

func TestBudgetIntegration(t *testing.T) {
	ws := NewWorkingSet()
	now := time.Now()
	
	// Add entries that would exceed budget if all loaded
	entry1 := &WorkingSetEntry{
		ID:          "entry1",
		Type:        EntryTypeSourceBlock,
		Fingerprint: "e1",
		SourcePath:  "src/file1.go",
		Valid:       ValidityValid,
		Order:       1,
		Mandatory:   false,
		TokenCost:   10000,
		Category:    CategoryProject,
		Loaded:      true,
		AddedAt:     now,
		UpdatedAt:   now,
	}
	
	entry2 := &WorkingSetEntry{
		ID:          "entry2",
		Type:        EntryTypeSourceBlock,
		Fingerprint: "e2",
		SourcePath:  "src/file2.go",
		Valid:       ValidityValid,
		Order:       2,
		Mandatory:   false,
		TokenCost:   15000,
		Category:    CategoryProject,
		Loaded:      false,
		AddedAt:     now,
		UpdatedAt:   now,
	}
	
	ws.AddEntry(entry1)
	ws.AddEntry(entry2)
	
	context := &PlacementContext{
		TaskType: TaskTypeImplementation,
		BudgetConstraints: &BudgetConstraints{
			ProjectTarget:  20000,
			ProjectWarning: 16000,
		},
	}
	
	evaluator := NewPlacementEvaluator(StrategyBalanced)
	scores, err := evaluator.EvaluateWorkingSet(ws, context)
	if err != nil {
		t.Fatalf("Failed to evaluate: %v", err)
	}
	
	// Verify budget constraints are accessible
	if context.BudgetConstraints.ProjectTarget != 20000 {
		t.Errorf("Project target = %d, expected 20000", context.BudgetConstraints.ProjectTarget)
	}
	
	// Verify retrieval cost factor reflects token costs
	e1Score := findScore(scores, "entry1")
	e2Score := findScore(scores, "entry2")
	
	// Lower cost should have higher retrieval score
	if e1Score.Factors[FactorRetrievalCost] <= e2Score.Factors[FactorRetrievalCost] {
		t.Errorf("Lower cost entry should have higher retrieval score: e1=%f, e2=%f",
			e1Score.Factors[FactorRetrievalCost],
			e2Score.Factors[FactorRetrievalCost])
	}
}

func TestCombinedPhysicalLimits(t *testing.T) {
	ws := NewWorkingSet()
	now := time.Now()
	
	// Add entries from different categories
	opEntry := &WorkingSetEntry{
		ID:          "op",
		Type:        EntryTypeWorkflow,
		Fingerprint: "op123",
		SourcePath:  "workflow/state.md",
		Valid:       ValidityValid,
		Order:       1,
		Mandatory:   true,
		TokenCost:   5000,
		Category:    CategoryOperational,
		Loaded:      true,
		AddedAt:     now,
		UpdatedAt:   now,
	}
	
	projEntry := &WorkingSetEntry{
		ID:          "proj",
		Type:        EntryTypeSourceBlock,
		Fingerprint: "proj456",
		SourcePath:  "src/main.go",
		Valid:       ValidityValid,
		Order:       2,
		Mandatory:   false,
		TokenCost:   10000,
		Category:    CategoryProject,
		Loaded:      true,
		AddedAt:     now,
		UpdatedAt:   now,
	}
	
	overheadEntry := &WorkingSetEntry{
		ID:          "overhead",
		Type:        EntryTypeDocument,
		Fingerprint: "oh789",
		SourcePath:  "schemas/tools.json",
		Valid:       ValidityValid,
		Order:       3,
		Mandatory:   false,
		TokenCost:   2000,
		Category:    CategoryOverhead,
		Loaded:      true,
		AddedAt:     now,
		UpdatedAt:   now,
	}
	
	ws.AddEntry(opEntry)
	ws.AddEntry(projEntry)
	ws.AddEntry(overheadEntry)
	
	context := &PlacementContext{
		TaskType: TaskTypeImplementation,
		BudgetConstraints: &BudgetConstraints{
			ProjectTarget:         20000,
			ProjectWarning:        16000,
			OperationalTarget:     10000,
			CombinedPhysicalLimit: 128000,
		},
	}
	
	evaluator := NewPlacementEvaluator(StrategyBalanced)
	scores, err := evaluator.EvaluateWorkingSet(ws, context)
	if err != nil {
		t.Fatalf("Failed to evaluate: %v", err)
	}
	
	// Verify all categories are represented
	categories := make(map[ContextCategory]bool)
	for _, score := range scores {
		entry, _ := ws.GetEntry(score.EntryID)
		categories[entry.Category] = true
	}
	
	if !categories[CategoryOperational] {
		t.Error("Operational category not represented in evaluation")
	}
	if !categories[CategoryProject] {
		t.Error("Project category not represented in evaluation")
	}
	if !categories[CategoryOverhead] {
		t.Error("Overhead category not represented in evaluation")
	}
	
	// Verify combined limit is accessible
	if context.BudgetConstraints.CombinedPhysicalLimit != 128000 {
		t.Errorf("Combined physical limit = %d, expected 128000", context.BudgetConstraints.CombinedPhysicalLimit)
	}
}

func TestEdgeCases(t *testing.T) {
	t.Run("EmptyWorkingSet", func(t *testing.T) {
		ws := NewWorkingSet()
		context := &PlacementContext{
			TaskType: TaskTypeImplementation,
		}
		
		evaluator := NewPlacementEvaluator(StrategyBalanced)
		scores, err := evaluator.EvaluateWorkingSet(ws, context)
		if err != nil {
			t.Fatalf("Failed to evaluate empty working set: %v", err)
		}
		
		if len(scores) != 0 {
			t.Errorf("Expected 0 scores for empty working set, got %d", len(scores))
		}
	})
	
	t.Run("AllMandatory", func(t *testing.T) {
		ws := NewWorkingSet()
		now := time.Now()
		
		for i := 0; i < 3; i++ {
			entry := &WorkingSetEntry{
				ID:          fmt.Sprintf("mandatory-%d", i),
				Type:        EntryTypeWorkflow,
				Fingerprint: fmt.Sprintf("fp%d", i),
				SourcePath:  "workflow/file.md",
				Valid:       ValidityValid,
				Order:       i,
				Mandatory:   true,
				TokenCost:   1000,
				Category:    CategoryOperational,
				Loaded:      true,
				AddedAt:     now,
				UpdatedAt:   now,
			}
			ws.AddEntry(entry)
		}
		
		context := &PlacementContext{
			TaskType: TaskTypeImplementation,
		}
		
		evaluator := NewPlacementEvaluator(StrategyMandatoryFirst)
		scores, err := evaluator.EvaluateWorkingSet(ws, context)
		if err != nil {
			t.Fatalf("Failed to evaluate all-mandatory working set: %v", err)
		}
		
		if len(scores) != 3 {
			t.Errorf("Expected 3 scores, got %d", len(scores))
		}
		
		// All should have mandatory factor = 1.0
		for _, score := range scores {
			if score.Factors[FactorMandatoryConstraint] != 1.0 {
				t.Errorf("Entry %s mandatory factor = %f, expected 1.0", score.EntryID, score.Factors[FactorMandatoryConstraint])
			}
		}
	})
	
	t.Run("NilEntry", func(t *testing.T) {
		evaluator := NewPlacementEvaluator(StrategyBalanced)
		context := &PlacementContext{TaskType: TaskTypeImplementation}
		
		_, err := evaluator.EvaluateEntry(nil, context)
		if err == nil {
			t.Error("Expected error for nil entry, got nil")
		}
	})
	
	t.Run("NilContext", func(t *testing.T) {
		ws := NewWorkingSet()
		entry := &WorkingSetEntry{
			ID:          "test",
			Type:        EntryTypeWorkflow,
			Fingerprint: "fp",
			SourcePath:  "file.md",
			Valid:       ValidityValid,
			Order:       0,
			Mandatory:   false,
			TokenCost:   100,
			Category:    CategoryProject,
		}
		ws.AddEntry(entry)
		
		evaluator := NewPlacementEvaluator(StrategyBalanced)
		_, err := evaluator.EvaluateWorkingSet(ws, nil)
		if err == nil {
			t.Error("Expected error for nil context, got nil")
		}
	})
	
	t.Run("InvalidEntry", func(t *testing.T) {
		ws := NewWorkingSet()
		entry := &WorkingSetEntry{
			ID:          "invalid",
			Type:        EntryTypeSourceBlock,
			Fingerprint: "fp",
			SourcePath:  "file.go",
			Valid:       ValidityInvalid,
			Order:       0,
			Mandatory:   false,
			TokenCost:   100,
			Category:    CategoryProject,
		}
		ws.AddEntry(entry)
		
		context := &PlacementContext{TaskType: TaskTypeImplementation}
		evaluator := NewPlacementEvaluator(StrategyBalanced)
		scores, err := evaluator.EvaluateWorkingSet(ws, context)
		if err != nil {
			t.Fatalf("Failed to evaluate invalid entry: %v", err)
		}
		
		// Invalid entry should have low dependency validity score
		score := findScore(scores, "invalid")
		if score.Factors[FactorDependencyValidity] != 0.0 {
			t.Errorf("Invalid entry dependency validity = %f, expected 0.0", score.Factors[FactorDependencyValidity])
		}
	})
}

// Helper function to find a score by entry ID
func findScore(scores []*PlacementScore, entryID string) *PlacementScore {
	for _, score := range scores {
		if score.EntryID == entryID {
			return score
		}
	}
	return nil
}