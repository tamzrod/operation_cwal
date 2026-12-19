package v3

import (
	"testing"
)

// TestIncrementalPlanner_BasicIncrementalPlanning tests basic incremental planning with state tracking.
func TestIncrementalPlanner_BasicIncrementalPlanning(t *testing.T) {
	planner := NewIncrementalPlanner(5)
	
	// Create initial snapshots.
	prior1 := NewWorkingSet()
	entry1 := &WorkingSetEntry{
		ID:          "entry-1",
		Type:        EntryTypeDocument,
		Fingerprint: ComputeFingerprint("content-1"),
		SourcePath:  "/path/to/file1.md",
		Valid:       ValidityValid,
	}
	prior1.AddEntry(entry1)
	
	desired1 := NewWorkingSet()
	desired1.AddEntry(&WorkingSetEntry{
		ID:          "entry-1",
		Type:        EntryTypeDocument,
		Fingerprint: ComputeFingerprint("content-1"),
		SourcePath:  "/path/to/file1.md",
		Valid:       ValidityValid,
	})
	
	// First planning invocation.
	plan1, err := planner.PlanIncremental(prior1, desired1)
	if err != nil {
		t.Fatalf("First planning failed: %v", err)
	}
	
	if plan1 == nil {
		t.Fatal("Expected non-nil plan")
	}
	
	// Second invocation with same inputs should reuse plan (idempotent).
	plan2, err := planner.PlanIncremental(prior1, desired1)
	if err != nil {
		t.Fatalf("Second planning failed: %v", err)
	}
	
	if plan1 != plan2 {
		t.Error("Expected same plan instance for idempotent replay")
	}
	
	// Verify history was recorded.
	history := planner.GetHistory()
	if len(history) != 1 {
		t.Errorf("Expected 1 history entry, got %d", len(history))
	}
}

// TestIncrementalPlanner_EntryChangeDetection tests detection of entry changes.
func TestIncrementalPlanner_EntryChangeDetection(t *testing.T) {
	planner := NewIncrementalPlanner(5)
	
	// Create initial snapshots.
	prior := NewWorkingSet()
	prior.AddEntry(&WorkingSetEntry{
		ID:          "entry-1",
		Type:        EntryTypeDocument,
		Fingerprint: ComputeFingerprint("content-v1"),
		SourcePath:  "/path/to/file1.md",
		Valid:       ValidityValid,
	})
	
	desired := NewWorkingSet()
	desired.AddEntry(&WorkingSetEntry{
		ID:          "entry-1",
		Type:        EntryTypeDocument,
		Fingerprint: ComputeFingerprint("content-v1"),
		SourcePath:  "/path/to/file1.md",
		Valid:       ValidityValid,
	})
	
	// First planning.
	_, err := planner.PlanIncremental(prior, desired)
	if err != nil {
		t.Fatalf("First planning failed: %v", err)
	}
	
	// Modify the entry (simulate content change).
	desired2 := NewWorkingSet()
	desired2.AddEntry(&WorkingSetEntry{
		ID:          "entry-1",
		Type:        EntryTypeDocument,
		Fingerprint: ComputeFingerprint("content-v2"), // Changed!
		SourcePath:  "/path/to/file1.md",
		Valid:       ValidityValid,
	})
	
	// Second planning should detect the change.
	plan2, err := planner.PlanIncremental(prior, desired2)
	if err != nil {
		t.Fatalf("Second planning failed: %v", err)
	}
	
	// Verify change was tracked.
	tracking := planner.GetChangeTracking()
	record, exists := tracking["entry-1"]
	if !exists {
		t.Fatal("Expected change tracking for entry-1")
	}
	
	if record.ChangeCount != 1 {
		t.Errorf("Expected ChangeCount=1, got %d", record.ChangeCount)
	}
	
	// Verify plan reflects the change.
	hasReplace := false
	for _, entry := range plan2.Entries {
		if entry.ID == "entry-1" && entry.Action == DeltaReplace {
			hasReplace = true
			break
		}
	}
	
	if !hasReplace {
		t.Error("Expected REPLACE action for changed entry")
	}
}

// TestIncrementalPlanner_WorkingSetGrowth tests efficient handling of working set growth.
func TestIncrementalPlanner_WorkingSetGrowth(t *testing.T) {
	planner := NewIncrementalPlanner(5)
	
	// Initial state: one entry.
	prior := NewWorkingSet()
	prior.AddEntry(&WorkingSetEntry{
		ID:          "entry-1",
		Type:        EntryTypeDocument,
		Fingerprint: ComputeFingerprint("content-1"),
		SourcePath:  "/path/to/file1.md",
		Valid:       ValidityValid,
	})
	
	desired := NewWorkingSet()
	desired.AddEntry(&WorkingSetEntry{
		ID:          "entry-1",
		Type:        EntryTypeDocument,
		Fingerprint: ComputeFingerprint("content-1"),
		SourcePath:  "/path/to/file1.md",
		Valid:       ValidityValid,
	})
	
	// First planning.
	_, err := planner.PlanIncremental(prior, desired)
	if err != nil {
		t.Fatalf("First planning failed: %v", err)
	}
	
	// Growth: add a new entry.
	desired2 := NewWorkingSet()
	desired2.AddEntry(&WorkingSetEntry{
		ID:          "entry-1",
		Type:        EntryTypeDocument,
		Fingerprint: ComputeFingerprint("content-1"),
		SourcePath:  "/path/to/file1.md",
		Valid:       ValidityValid,
	})
	desired2.AddEntry(&WorkingSetEntry{
		ID:          "entry-2", // New entry!
		Type:        EntryTypeDocument,
		Fingerprint: ComputeFingerprint("content-2"),
		SourcePath:  "/path/to/file2.md",
		Valid:       ValidityValid,
	})
	
	// Second planning should handle growth.
	plan2, err := planner.PlanIncremental(prior, desired2)
	if err != nil {
		t.Fatalf("Second planning failed: %v", err)
	}
	
	// Verify ADD action for new entry.
	hasAdd := false
	for _, entry := range plan2.Entries {
		if entry.ID == "entry-2" && entry.Action == DeltaAdd {
			hasAdd = true
			break
		}
	}
	
	if !hasAdd {
		t.Error("Expected ADD action for new entry")
	}
}

// TestIncrementalPlanner_WorkingSetShrinkage tests efficient handling of working set shrinkage.
func TestIncrementalPlanner_WorkingSetShrinkage(t *testing.T) {
	planner := NewIncrementalPlanner(5)
	
	// Initial state: two entries.
	prior := NewWorkingSet()
	prior.AddEntry(&WorkingSetEntry{
		ID:          "entry-1",
		Type:        EntryTypeDocument,
		Fingerprint: ComputeFingerprint("content-1"),
		SourcePath:  "/path/to/file1.md",
		Valid:       ValidityValid,
	})
	prior.AddEntry(&WorkingSetEntry{
		ID:          "entry-2",
		Type:        EntryTypeDocument,
		Fingerprint: ComputeFingerprint("content-2"),
		SourcePath:  "/path/to/file2.md",
		Valid:       ValidityValid,
	})
	
	desired := NewWorkingSet()
	desired.AddEntry(&WorkingSetEntry{
		ID:          "entry-1",
		Type:        EntryTypeDocument,
		Fingerprint: ComputeFingerprint("content-1"),
		SourcePath:  "/path/to/file1.md",
		Valid:       ValidityValid,
	})
	desired.AddEntry(&WorkingSetEntry{
		ID:          "entry-2",
		Type:        EntryTypeDocument,
		Fingerprint: ComputeFingerprint("content-2"),
		SourcePath:  "/path/to/file2.md",
		Valid:       ValidityValid,
	})
	
	// First planning.
	_, err := planner.PlanIncremental(prior, desired)
	if err != nil {
		t.Fatalf("First planning failed: %v", err)
	}
	
	// Shrinkage: remove entry-2.
	desired2 := NewWorkingSet()
	desired2.AddEntry(&WorkingSetEntry{
		ID:          "entry-1",
		Type:        EntryTypeDocument,
		Fingerprint: ComputeFingerprint("content-1"),
		SourcePath:  "/path/to/file1.md",
		Valid:       ValidityValid,
	})
	
	// Second planning should handle shrinkage.
	plan2, err := planner.PlanIncremental(prior, desired2)
	if err != nil {
		t.Fatalf("Second planning failed: %v", err)
	}
	
	// Verify REMOVE action for removed entry.
	hasRemove := false
	for _, entry := range plan2.Entries {
		if entry.ID == "entry-2" && entry.Action == DeltaRemove {
			hasRemove = true
			break
		}
	}
	
	if !hasRemove {
		t.Error("Expected REMOVE action for removed entry")
	}
	
	// Verify tracking was cleaned up.
	tracking := planner.GetChangeTracking()
	if _, exists := tracking["entry-2"]; exists {
		t.Error("Expected tracking cleanup for removed entry")
	}
}

// TestIncrementalPlanner_IdempotentReplay tests idempotent replay with identical inputs.
func TestIncrementalPlanner_IdempotentReplay(t *testing.T) {
	planner := NewIncrementalPlanner(5)
	
	prior := NewWorkingSet()
	prior.AddEntry(&WorkingSetEntry{
		ID:          "entry-1",
		Type:        EntryTypeDocument,
		Fingerprint: ComputeFingerprint("content"),
		SourcePath:  "/path/to/file.md",
		Valid:       ValidityValid,
	})
	
	desired := NewWorkingSet()
	desired.AddEntry(&WorkingSetEntry{
		ID:          "entry-1",
		Type:        EntryTypeDocument,
		Fingerprint: ComputeFingerprint("content"),
		SourcePath:  "/path/to/file.md",
		Valid:       ValidityValid,
	})
	
	// Multiple invocations with identical inputs.
	plan1, _ := planner.PlanIncremental(prior, desired)
	plan2, _ := planner.PlanIncremental(prior, desired)
	plan3, _ := planner.PlanIncremental(prior, desired)
	
	// All should return the same plan instance.
	if plan1 != plan2 || plan2 != plan3 {
		t.Error("Expected identical plan instances for idempotent replay")
	}
	
	// History should only have one entry (subsequent calls reuse).
	history := planner.GetHistory()
	if len(history) != 1 {
		t.Errorf("Expected 1 history entry, got %d", len(history))
	}
}

// TestIncrementalPlanner_HistoryBounded tests that history is bounded.
func TestIncrementalPlanner_HistoryBounded(t *testing.T) {
	maxHistory := 3
	planner := NewIncrementalPlanner(maxHistory)
	
	// Create multiple different planning scenarios.
	for i := 0; i < 5; i++ {
		prior := NewWorkingSet()
		prior.AddEntry(&WorkingSetEntry{
			ID:          "entry-1",
			Type:        EntryTypeDocument,
			Fingerprint: ComputeFingerprint("content"),
			SourcePath:  "/path/to/file.md",
			Valid:       ValidityValid,
		})
		
		desired := NewWorkingSet()
		desired.AddEntry(&WorkingSetEntry{
			ID:          "entry-1",
			Type:        EntryTypeDocument,
			Fingerprint: ComputeFingerprint(string(rune('a' + i))), // Different each time
			SourcePath:  "/path/to/file.md",
			Valid:       ValidityValid,
		})
		
		_, err := planner.PlanIncremental(prior, desired)
		if err != nil {
			t.Fatalf("Planning %d failed: %v", i, err)
		}
	}
	
	// History should be bounded to maxHistory.
	history := planner.GetHistory()
	if len(history) > maxHistory {
		t.Errorf("Expected history <= %d, got %d", maxHistory, len(history))
	}
}

// TestIncrementalPlanner_Reset tests that Reset clears all state.
func TestIncrementalPlanner_Reset(t *testing.T) {
	planner := NewIncrementalPlanner(5)
	
	prior := NewWorkingSet()
	prior.AddEntry(&WorkingSetEntry{
		ID:          "entry-1",
		Type:        EntryTypeDocument,
		Fingerprint: ComputeFingerprint("content"),
		SourcePath:  "/path/to/file.md",
		Valid:       ValidityValid,
	})
	
	desired := NewWorkingSet()
	desired.AddEntry(&WorkingSetEntry{
		ID:          "entry-1",
		Type:        EntryTypeDocument,
		Fingerprint: ComputeFingerprint("content"),
		SourcePath:  "/path/to/file.md",
		Valid:       ValidityValid,
	})
	
	// First planning.
	_, err := planner.PlanIncremental(prior, desired)
	if err != nil {
		t.Fatalf("First planning failed: %v", err)
	}
	
	// Reset.
	planner.Reset()
	
	// Verify state is cleared.
	if planner.GetLastPlan() != nil {
		t.Error("Expected nil last plan after reset")
	}
	
	history := planner.GetHistory()
	if len(history) != 0 {
		t.Errorf("Expected empty history after reset, got %d entries", len(history))
	}
	
	tracking := planner.GetChangeTracking()
	if len(tracking) != 0 {
		t.Errorf("Expected empty tracking after reset, got %d entries", len(tracking))
	}
}

// TestIncrementalPlanner_NilInputs tests error handling for nil inputs.
func TestIncrementalPlanner_NilInputs(t *testing.T) {
	planner := NewIncrementalPlanner(5)
	
	prior := NewWorkingSet()
	desired := NewWorkingSet()
	
	// Test nil prior.
	_, err := planner.PlanIncremental(nil, desired)
	if err == nil {
		t.Error("Expected error for nil prior")
	}
	
	// Test nil desired.
	_, err = planner.PlanIncremental(prior, nil)
	if err == nil {
		t.Error("Expected error for nil desired")
	}
}

// TestIncrementalPlanner_MandatoryEntryRemoval tests handling of mandatory entry removal.
func TestIncrementalPlanner_MandatoryEntryRemoval(t *testing.T) {
	planner := NewIncrementalPlanner(5)
	
	prior := NewWorkingSet()
	prior.AddEntry(&WorkingSetEntry{
		ID:          "mandatory-entry",
		Type:        EntryTypeDocument,
		Fingerprint: ComputeFingerprint("content"),
		SourcePath:  "/path/to/file.md",
		Valid:       ValidityValid,
		Mandatory:   true,
	})
	
	desired := NewWorkingSet()
	desired.AddEntry(&WorkingSetEntry{
		ID:          "mandatory-entry",
		Type:        EntryTypeDocument,
		Fingerprint: ComputeFingerprint("content"),
		SourcePath:  "/path/to/file.md",
		Valid:       ValidityValid,
		Mandatory:   true,
	})
	
	// First planning.
	_, err := planner.PlanIncremental(prior, desired)
	if err != nil {
		t.Fatalf("First planning failed: %v", err)
	}
	
	// Try to remove mandatory entry.
	desired2 := NewWorkingSet() // Empty
	
	plan2, err := planner.PlanIncremental(prior, desired2)
	if err != nil {
		t.Fatalf("Second planning failed: %v", err)
	}
	
	// Should be UNRESOLVED, not REMOVE.
	hasUnresolved := false
	for _, entry := range plan2.Entries {
		if entry.ID == "mandatory-entry" && entry.Action == DeltaUnresolved {
			hasUnresolved = true
			break
		}
	}
	
	if !hasUnresolved {
		t.Error("Expected UNRESOLVED action for mandatory entry removal")
	}
}

// TestIncrementalPlanner_ConcurrentAccess tests thread-safe access to planner.
func TestIncrementalPlanner_ConcurrentAccess(t *testing.T) {
	planner := NewIncrementalPlanner(5)
	
	prior := NewWorkingSet()
	prior.AddEntry(&WorkingSetEntry{
		ID:          "entry-1",
		Type:        EntryTypeDocument,
		Fingerprint: ComputeFingerprint("content"),
		SourcePath:  "/path/to/file.md",
		Valid:       ValidityValid,
	})
	
	desired := NewWorkingSet()
	desired.AddEntry(&WorkingSetEntry{
		ID:          "entry-1",
		Type:        EntryTypeDocument,
		Fingerprint: ComputeFingerprint("content"),
		SourcePath:  "/path/to/file.md",
		Valid:       ValidityValid,
	})
	
	// Concurrent reads should not panic.
	done := make(chan bool)
	for i := 0; i < 10; i++ {
		go func() {
			planner.GetHistory()
			planner.GetChangeTracking()
			planner.GetLastPlan()
			done <- true
		}()
	}
	
	// Wait for all goroutines.
	for i := 0; i < 10; i++ {
		<-done
	}
	
	// Planning should still work.
	_, err := planner.PlanIncremental(prior, desired)
	if err != nil {
		t.Errorf("Planning after concurrent access failed: %v", err)
	}
}