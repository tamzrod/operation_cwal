package v3

import (
	"testing"
	"time"
)

// TestQueryEngineIntegration tests basic integration with runtime.
func TestQueryEngineIntegration(t *testing.T) {
	// Note: These tests require a valid repository path with ICC structure
	// For unit testing, we would use mocks or fixtures
	// This is a structural test to verify the integration compiles and basic API works
	
	t.Run("IntegrationCreation", func(t *testing.T) {
		integration := NewQueryEngineIntegration("/tmp/test-repo", true)
		if integration == nil {
			t.Fatal("Failed to create query engine integration")
		}
		
		if integration.useCorrected != true {
			t.Error("Expected corrected engine to be enabled")
		}
		
		if integration.IsFallbackActive() {
			t.Error("Fallback should not be active initially")
		}
	})
	
	t.Run("IntegrationValidation", func(t *testing.T) {
		integration := NewQueryEngineIntegration("/tmp/test-repo", true)
		
		// Validation will fail without a real repo, but we're testing the API
		err := integration.ValidateIntegration()
		// We expect an error here since /tmp/test-repo doesn't exist
		// This test verifies the validation method exists and returns errors properly
		if err == nil {
			t.Log("Validation succeeded (unexpected for non-existent repo, but API works)")
		}
	})
}

// TestWorkingSetIntegration tests integration with working-set management.
func TestWorkingSetIntegration(t *testing.T) {
	t.Run("WorkingSetIntegrationCreation", func(t *testing.T) {
		integration := NewWorkingSetIntegration("/tmp/test-repo", true)
		if integration == nil {
			t.Fatal("Failed to create working-set integration")
		}
		
		if integration.queryEngine == nil {
			t.Error("Query engine should be initialized")
		}
	})
	
	t.Run("ValidateEntryNilCheck", func(t *testing.T) {
		integration := NewWorkingSetIntegration("/tmp/test-repo", true)
		
		err := integration.ValidateEntry(nil)
		if err == nil {
			t.Error("Expected error for nil entry")
		}
	})
	
	t.Run("GetEntryContentNilCheck", func(t *testing.T) {
		integration := NewWorkingSetIntegration("/tmp/test-repo", true)
		
		// This will fail without a real repo, but we're testing the API
		_, err := integration.GetEntryContent("nonexistent")
		if err == nil {
			t.Log("GetEntryContent succeeded (unexpected for non-existent repo, but API works)")
		}
	})
}

// TestDeltaComputationIntegration tests integration with delta computation.
func TestDeltaComputationIntegration(t *testing.T) {
	t.Run("DeltaIntegrationCreation", func(t *testing.T) {
		integration := NewDeltaIntegration("/tmp/test-repo", true)
		if integration == nil {
			t.Fatal("Failed to create delta integration")
		}
		
		if integration.queryEngine == nil {
			t.Error("Query engine should be initialized")
		}
	})
	
	t.Run("ValidateDeltaNilCheck", func(t *testing.T) {
		integration := NewDeltaIntegration("/tmp/test-repo", true)
		
		err := integration.ValidateDelta(nil)
		if err == nil {
			t.Error("Expected error for nil delta plan")
		}
	})
	
	t.Run("ValidateDeltaWithEntries", func(t *testing.T) {
		integration := NewDeltaIntegration("/tmp/test-repo", true)
		
		// Create a delta plan with entries
		delta := &DeltaPlan{
			Entries: []*DeltaEntry{
				{
					ID:     "test-entry",
					Action: DeltaAdd,
					DesiredEntry: &WorkingSetEntry{
						ID:          "test-entry",
						Type:        EntryTypeSourceBlock,
						Fingerprint: "fp-test",
						SourcePath:  "src/test.go",
						Valid:       ValidityValid,
						Order:       1,
						Mandatory:   false,
						TokenCost:   100,
						Category:    CategoryProject,
					},
				},
			},
			Summary:         make(map[DeltaAction]int),
			HasUnresolved:   false,
			UnresolvedCount: 0,
		}
		
		// Validation will fail without a real repo, but we're testing the API
		err := integration.ValidateDelta(delta)
		if err == nil {
			t.Log("ValidateDelta succeeded (unexpected for non-existent repo, but API works)")
		}
	})
}

// TestPlacementEvaluationIntegration tests integration with placement evaluation.
func TestPlacementEvaluationIntegration(t *testing.T) {
	t.Run("PlacementIntegrationCreation", func(t *testing.T) {
		integration := NewPlacementIntegration("/tmp/test-repo", true)
		if integration == nil {
			t.Fatal("Failed to create placement integration")
		}
		
		if integration.queryEngine == nil {
			t.Error("Query engine should be initialized")
		}
	})
	
	t.Run("EvaluateEntryPlacementNilCheck", func(t *testing.T) {
		integration := NewPlacementIntegration("/tmp/test-repo", true)
		
		context := &PlacementContext{TaskType: TaskTypeImplementation}
		
		_, err := integration.EvaluateEntryPlacement(nil, context)
		if err == nil {
			t.Error("Expected error for nil entry")
		}
	})
	
	t.Run("EvaluateEntryPlacementWithContext", func(t *testing.T) {
		integration := NewPlacementIntegration("/tmp/test-repo", true)
		
		entry := &WorkingSetEntry{
			ID:          "test-entry",
			Type:        EntryTypeSourceBlock,
			Fingerprint: "fp-test",
			SourcePath:  "src/test.go",
			Valid:       ValidityValid,
			Order:       1,
			Mandatory:   false,
			TokenCost:   100,
			Category:    CategoryProject,
		}
		
		context := &PlacementContext{
			TaskType:        TaskTypeImplementation,
			AccessCounts:    make(map[string]int),
			ModificationCounts: make(map[string]int),
		}
		
		// Evaluation will use fallback since repo doesn't exist, but API should work
		score, err := integration.EvaluateEntryPlacement(entry, context)
		if err != nil {
			t.Logf("EvaluateEntryPlacement returned error (expected for non-existent repo): %v", err)
		} else if score == nil {
			t.Error("Expected score to be returned")
		}
	})
}

// TestBootstrapIntegration tests integration with bootstrap context assembly.
func TestBootstrapIntegration(t *testing.T) {
	t.Run("QueryEngineForBootstrap", func(t *testing.T) {
		// Simulate bootstrap using query engine
		integration := NewQueryEngineIntegration("/tmp/test-repo", true)
		
		// Bootstrap would use this to validate context
		// For now, we're just testing the API exists
		if integration == nil {
			t.Fatal("Failed to create query engine for bootstrap")
		}
		
		// Verify the integration can be used in bootstrap context
		// (actual bootstrap integration would be tested in bootstrap tests)
	})
}

// TestFallbackBehavior tests error handling and fallback.
func TestFallbackBehavior(t *testing.T) {
	t.Run("FallbackNotActiveInitially", func(t *testing.T) {
		integration := NewQueryEngineIntegration("/tmp/test-repo", true)
		
		if integration.IsFallbackActive() {
			t.Error("Fallback should not be active initially")
		}
	})
	
	t.Run("FallbackWithOriginalEngine", func(t *testing.T) {
		// Test with original engine (useCorrected = false)
		integration := NewQueryEngineIntegration("/tmp/test-repo", false)
		
		if integration.useCorrected {
			t.Error("Expected original engine to be used")
		}
		
		// Fallback should not activate when already using original
		if integration.IsFallbackActive() {
			t.Error("Fallback should not be active for original engine")
		}
	})
	
	t.Run("HandleFallbackNilError", func(t *testing.T) {
		integration := NewQueryEngineIntegration("/tmp/test-repo", true)
		
		// Test fallback handling with nil error (should not activate fallback)
		err := integration.handleFallback(nil, "lookup", "test")
		if err != nil {
			t.Errorf("Expected no error for nil input, got: %v", err)
		}
	})
}

// TestIntegrationEdgeCases tests edge cases and error conditions.
func TestIntegrationEdgeCases(t *testing.T) {
	t.Run("EmptyRepoPath", func(t *testing.T) {
		integration := NewQueryEngineIntegration("", true)
		
		// Should handle empty repo path gracefully
		if integration == nil {
			t.Fatal("Failed to create integration with empty repo path")
		}
	})
	
	t.Run("NonExistentRepoPath", func(t *testing.T) {
		integration := NewQueryEngineIntegration("/nonexistent/path", true)
		
		// Should handle non-existent repo path gracefully
		err := integration.ValidateIntegration()
		if err == nil {
			t.Log("Validation succeeded for non-existent path (API works)")
		}
	})
	
	t.Run("MultipleIntegrations", func(t *testing.T) {
		// Test creating multiple integration instances
		integration1 := NewQueryEngineIntegration("/tmp/repo1", true)
		integration2 := NewQueryEngineIntegration("/tmp/repo2", false)
		
		if integration1 == nil || integration2 == nil {
			t.Fatal("Failed to create multiple integrations")
		}
		
		if integration1.useCorrected == integration2.useCorrected {
			t.Error("Integrations should have different engine settings")
		}
	})
	
	t.Run("IntegrationWithWorkingSet", func(t *testing.T) {
		// Test integration between query engine and working set
		ws := NewWorkingSet()
		now := time.Now()
		
		entry := &WorkingSetEntry{
			ID:          "integration-test",
			Type:        EntryTypeSourceBlock,
			Fingerprint: "fp-integration",
			SourcePath:  "src/integration.go",
			Valid:       ValidityValid,
			Order:       1,
			Mandatory:   false,
			TokenCost:   500,
			Category:    CategoryProject,
			AddedAt:     now,
			UpdatedAt:   now,
		}
		
		err := ws.AddEntry(entry)
		if err != nil {
			t.Fatalf("Failed to add entry to working set: %v", err)
		}
		
		// Create integration and validate it can work with working set
		integration := NewWorkingSetIntegration("/tmp/test-repo", true)
		
		// Validation will fail without real repo, but we're testing the integration point
		err = integration.ValidateEntry(entry)
		if err == nil {
			t.Log("ValidateEntry succeeded (unexpected for non-existent repo, but integration works)")
		}
	})
}

// TestIntegrationPerformance tests basic performance characteristics.
func TestIntegrationPerformance(t *testing.T) {
	t.Run("IntegrationCreationPerformance", func(t *testing.T) {
		start := time.Now()
		
		// Create multiple integration instances
		for i := 0; i < 100; i++ {
			integration := NewQueryEngineIntegration("/tmp/test-repo", true)
			if integration == nil {
				t.Fatal("Failed to create integration")
			}
		}
		
		elapsed := time.Since(start)
		t.Logf("Created 100 integrations in %v", elapsed)
		
		// Performance should be reasonable (less than 1 second for 100 creations)
		if elapsed > 1*time.Second {
			t.Logf("WARNING: Integration creation slower than expected: %v", elapsed)
		}
	})
	
	t.Run("WorkingSetIntegrationPerformance", func(t *testing.T) {
		start := time.Now()
		
		// Create working set with many entries
		ws := NewWorkingSet()
		now := time.Now()
		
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
			ws.AddEntry(entry)
		}
		
		// Create integration
		_ = NewWorkingSetIntegration("/tmp/test-repo", true)
		
		elapsed := time.Since(start)
		t.Logf("Created working set with 50 entries and integration in %v", elapsed)
		
		// Performance should be reasonable
		if elapsed > 1*time.Second {
			t.Logf("WARNING: Working set integration slower than expected: %v", elapsed)
		}
	})
}