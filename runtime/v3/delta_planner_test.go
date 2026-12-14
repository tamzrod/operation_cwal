package v3

import (
	"strings"
	"testing"
	"time"
)

// TestPlanWorkingSetDelta_NoOp verifies that identical snapshots produce all RETAIN actions.
func TestPlanWorkingSetDelta_NoOp(t *testing.T) {
	now := time.Now()
	
	prior := NewWorkingSet()
	desired := NewWorkingSet()
	
	// Add identical entries to both snapshots.
	entry1 := &WorkingSetEntry{
		ID:               "entry-1",
		Type:             EntryTypeSourceBlock,
		Fingerprint:      "fp-abc",
		SourcePath:       "src/file.go",
		DependencyHash:   "dep-xyz",
		Valid:            ValidityValid,
		Order:            1,
		Mandatory:        true,
		TokenCost:        100,
		Category:         CategoryProject,
		MeasurementQuality: QualityVerified,
		AddedAt:          now,
		UpdatedAt:        now,
	}
	
	entry2 := &WorkingSetEntry{
		ID:               "entry-2",
		Type:             EntryTypeDocument,
		Fingerprint:      "fp-def",
		SourcePath:       "docs/readme.md",
		DependencyHash:   "dep-uvw",
		Valid:            ValidityValid,
		Order:            2,
		Mandatory:        false,
		TokenCost:        50,
		Category:         CategoryProject,
		MeasurementQuality: QualityEstimated,
		AddedAt:          now,
		UpdatedAt:        now,
	}
	
	// Add entry1 to both snapshots.
	entry1Prior := *entry1
	entry1Desired := *entry1
	if err := prior.AddEntry(&entry1Prior); err != nil {
		t.Fatalf("failed to add entry1 to prior: %v", err)
	}
	if err := desired.AddEntry(&entry1Desired); err != nil {
		t.Fatalf("failed to add entry1 to desired: %v", err)
	}
	
	// Add entry2 to both snapshots.
	entry2Prior := *entry2
	entry2Desired := *entry2
	if err := prior.AddEntry(&entry2Prior); err != nil {
		t.Fatalf("failed to add entry2 to prior: %v", err)
	}
	if err := desired.AddEntry(&entry2Desired); err != nil {
		t.Fatalf("failed to add entry2 to desired: %v", err)
	}
	
	plan, err := PlanWorkingSetDelta(prior, desired)
	if err != nil {
		t.Fatalf("PlanWorkingSetDelta failed: %v", err)
	}
	
	// All entries should be RETAIN.
	if plan.Summary[DeltaRetain] != 2 {
		t.Errorf("expected 2 RETAIN actions, got %d", plan.Summary[DeltaRetain])
	}
	if plan.HasUnresolved {
		t.Error("expected no unresolved entries")
	}
	
	for _, entry := range plan.Entries {
		if entry.Action != DeltaRetain {
			t.Errorf("entry %s: expected RETAIN, got %s", entry.ID, entry.Action)
		}
	}
}

// TestPlanWorkingSetDelta_Add verifies that entries only in desired produce ADD actions.
func TestPlanWorkingSetDelta_Add(t *testing.T) {
	now := time.Now()
	
	prior := NewWorkingSet()
	desired := NewWorkingSet()
	
	// Add entry only to desired.
	newEntry := &WorkingSetEntry{
		ID:               "new-entry",
		Type:             EntryTypeSourceBlock,
		Fingerprint:      "fp-new",
		SourcePath:       "src/new.go",
		DependencyHash:   "dep-new",
		Valid:            ValidityValid,
		Order:            1,
		Mandatory:        false,
		TokenCost:        200,
		Category:         CategoryProject,
		MeasurementQuality: QualityVerified,
		AddedAt:          now,
		UpdatedAt:        now,
	}
	
	if err := desired.AddEntry(newEntry); err != nil {
		t.Fatalf("failed to add entry to desired: %v", err)
	}
	
	plan, err := PlanWorkingSetDelta(prior, desired)
	if err != nil {
		t.Fatalf("PlanWorkingSetDelta failed: %v", err)
	}
	
	if plan.Summary[DeltaAdd] != 1 {
		t.Errorf("expected 1 ADD action, got %d", plan.Summary[DeltaAdd])
	}
	
	addEntries := plan.GetEntriesByAction(DeltaAdd)
	if len(addEntries) != 1 || addEntries[0].ID != "new-entry" {
		t.Error("expected new-entry to be marked as ADD")
	}
	
	if addEntries[0].PriorEntry != nil {
		t.Error("ADD entry should have nil PriorEntry")
	}
	if addEntries[0].DesiredEntry == nil {
		t.Error("ADD entry should have DesiredEntry")
	}
}

// TestPlanWorkingSetDelta_Remove verifies that entries only in prior produce REMOVE actions.
func TestPlanWorkingSetDelta_Remove(t *testing.T) {
	now := time.Now()
	
	prior := NewWorkingSet()
	desired := NewWorkingSet()
	
	// Add entry only to prior (non-mandatory).
	oldEntry := &WorkingSetEntry{
		ID:               "old-entry",
		Type:             EntryTypeSourceBlock,
		Fingerprint:      "fp-old",
		SourcePath:       "src/old.go",
		DependencyHash:   "dep-old",
		Valid:            ValidityValid,
		Order:            1,
		Mandatory:        false,
		TokenCost:        150,
		Category:         CategoryProject,
		MeasurementQuality: QualityVerified,
		AddedAt:          now,
		UpdatedAt:        now,
	}
	
	if err := prior.AddEntry(oldEntry); err != nil {
		t.Fatalf("failed to add entry to prior: %v", err)
	}
	
	plan, err := PlanWorkingSetDelta(prior, desired)
	if err != nil {
		t.Fatalf("PlanWorkingSetDelta failed: %v", err)
	}
	
	if plan.Summary[DeltaRemove] != 1 {
		t.Errorf("expected 1 REMOVE action, got %d", plan.Summary[DeltaRemove])
	}
	
	removeEntries := plan.GetEntriesByAction(DeltaRemove)
	if len(removeEntries) != 1 || removeEntries[0].ID != "old-entry" {
		t.Error("expected old-entry to be marked as REMOVE")
	}
	
	if removeEntries[0].PriorEntry == nil {
		t.Error("REMOVE entry should have PriorEntry")
	}
	if removeEntries[0].DesiredEntry != nil {
		t.Error("REMOVE entry should have nil DesiredEntry")
	}
}

// TestPlanWorkingSetDelta_Replace verifies that changed content produces REPLACE actions.
func TestPlanWorkingSetDelta_Replace(t *testing.T) {
	now := time.Now()
	
	prior := NewWorkingSet()
	desired := NewWorkingSet()
	
	// Same entry with different fingerprint.
	priorEntry := &WorkingSetEntry{
		ID:               "entry-1",
		Type:             EntryTypeSourceBlock,
		Fingerprint:      "fp-old",
		SourcePath:       "src/file.go",
		DependencyHash:   "dep-xyz",
		Valid:            ValidityValid,
		Order:            1,
		Mandatory:        false,
		TokenCost:        100,
		Category:         CategoryProject,
		MeasurementQuality: QualityVerified,
		AddedAt:          now,
		UpdatedAt:        now,
	}
	
	desiredEntry := &WorkingSetEntry{
		ID:               "entry-1",
		Type:             EntryTypeSourceBlock,
		Fingerprint:      "fp-new", // Changed fingerprint
		SourcePath:       "src/file.go",
		DependencyHash:   "dep-xyz",
		Valid:            ValidityValid,
		Order:            1,
		Mandatory:        false,
		TokenCost:        120, // Changed token cost
		Category:         CategoryProject,
		MeasurementQuality: QualityVerified,
		AddedAt:          now,
		UpdatedAt:        now,
	}
	
	if err := prior.AddEntry(priorEntry); err != nil {
		t.Fatalf("failed to add entry to prior: %v", err)
	}
	if err := desired.AddEntry(desiredEntry); err != nil {
		t.Fatalf("failed to add entry to desired: %v", err)
	}
	
	plan, err := PlanWorkingSetDelta(prior, desired)
	if err != nil {
		t.Fatalf("PlanWorkingSetDelta failed: %v", err)
	}
	
	if plan.Summary[DeltaReplace] != 1 {
		t.Errorf("expected 1 REPLACE action, got %d", plan.Summary[DeltaReplace])
	}
	
	replaceEntries := plan.GetEntriesByAction(DeltaReplace)
	if len(replaceEntries) != 1 || replaceEntries[0].ID != "entry-1" {
		t.Error("expected entry-1 to be marked as REPLACE")
	}
}

// TestPlanWorkingSetDelta_RevalidateDependency verifies that changed dependency fingerprint produces REVALIDATE.
func TestPlanWorkingSetDelta_RevalidateDependency(t *testing.T) {
	now := time.Now()
	
	prior := NewWorkingSet()
	desired := NewWorkingSet()
	
	// Same content, different dependency hash.
	priorEntry := &WorkingSetEntry{
		ID:               "entry-1",
		Type:             EntryTypeSourceBlock,
		Fingerprint:      "fp-same",
		SourcePath:       "src/file.go",
		DependencyHash:   "dep-old",
		Valid:            ValidityValid,
		Order:            1,
		Mandatory:        false,
		TokenCost:        100,
		Category:         CategoryProject,
		MeasurementQuality: QualityVerified,
		AddedAt:          now,
		UpdatedAt:        now,
	}
	
	desiredEntry := &WorkingSetEntry{
		ID:               "entry-1",
		Type:             EntryTypeSourceBlock,
		Fingerprint:      "fp-same", // Same fingerprint
		SourcePath:       "src/file.go",
		DependencyHash:   "dep-new", // Changed dependency
		Valid:            ValidityValid,
		Order:            1,
		Mandatory:        false,
		TokenCost:        100,
		Category:         CategoryProject,
		MeasurementQuality: QualityVerified,
		AddedAt:          now,
		UpdatedAt:        now,
	}
	
	if err := prior.AddEntry(priorEntry); err != nil {
		t.Fatalf("failed to add entry to prior: %v", err)
	}
	if err := desired.AddEntry(desiredEntry); err != nil {
		t.Fatalf("failed to add entry to desired: %v", err)
	}
	
	plan, err := PlanWorkingSetDelta(prior, desired)
	if err != nil {
		t.Fatalf("PlanWorkingSetDelta failed: %v", err)
	}
	
	if plan.Summary[DeltaRevalidate] != 1 {
		t.Errorf("expected 1 REVALIDATE action, got %d", plan.Summary[DeltaRevalidate])
	}
	
	revalidateEntries := plan.GetEntriesByAction(DeltaRevalidate)
	if len(revalidateEntries) != 1 || revalidateEntries[0].ID != "entry-1" {
		t.Error("expected entry-1 to be marked as REVALIDATE")
	}
}

// TestPlanWorkingSetDelta_MandatoryRemovalBlocked verifies that mandatory entries cannot be silently removed.
func TestPlanWorkingSetDelta_MandatoryRemovalBlocked(t *testing.T) {
	now := time.Now()
	
	prior := NewWorkingSet()
	desired := NewWorkingSet()
	
	// Mandatory entry in prior, absent in desired.
	mandatoryEntry := &WorkingSetEntry{
		ID:               "critical-entry",
		Type:             EntryTypeWorkflow,
		Fingerprint:      "fp-critical",
		SourcePath:       "workflow/state.md",
		DependencyHash:   "dep-state",
		Valid:            ValidityValid,
		Order:            1,
		Mandatory:        true, // Mandatory!
		TokenCost:        500,
		Category:         CategoryOperational,
		MeasurementQuality: QualityVerified,
		AddedAt:          now,
		UpdatedAt:        now,
	}
	
	if err := prior.AddEntry(mandatoryEntry); err != nil {
		t.Fatalf("failed to add entry to prior: %v", err)
	}
	
	plan, err := PlanWorkingSetDelta(prior, desired)
	if err != nil {
		t.Fatalf("PlanWorkingSetDelta failed: %v", err)
	}
	
	if plan.Summary[DeltaUnresolved] != 1 {
		t.Errorf("expected 1 UNRESOLVED action for mandatory removal, got %d", plan.Summary[DeltaUnresolved])
	}
	
	unresolvedEntries := plan.GetUnresolvedEntries()
	if len(unresolvedEntries) != 1 || unresolvedEntries[0].ID != "critical-entry" {
		t.Error("expected critical-entry to be marked as UNRESOLVED")
	}
	
	if !plan.HasUnresolved {
		t.Error("expected HasUnresolved to be true")
	}
}

// TestPlanWorkingSetDelta_UnknownValidity verifies that uncertain validity produces REVALIDATE or UNRESOLVED.
func TestPlanWorkingSetDelta_UnknownValidity(t *testing.T) {
	now := time.Now()
	
	prior := NewWorkingSet()
	desired := NewWorkingSet()
	
	// Entry with unknown validity in desired.
	priorEntry := &WorkingSetEntry{
		ID:               "entry-1",
		Type:             EntryTypeSourceBlock,
		Fingerprint:      "fp-same",
		SourcePath:       "src/file.go",
		DependencyHash:   "dep-same",
		Valid:            ValidityValid,
		Order:            1,
		Mandatory:        false,
		TokenCost:        100,
		Category:         CategoryProject,
		MeasurementQuality: QualityVerified,
		AddedAt:          now,
		UpdatedAt:        now,
	}
	
	desiredEntry := &WorkingSetEntry{
		ID:               "entry-1",
		Type:             EntryTypeSourceBlock,
		Fingerprint:      "fp-same",
		SourcePath:       "src/file.go",
		DependencyHash:   "dep-same",
		Valid:            ValidityUnknown, // Uncertain validity
		Order:            1,
		Mandatory:        false,
		TokenCost:        100,
		Category:         CategoryProject,
		MeasurementQuality: QualityVerified,
		AddedAt:          now,
		UpdatedAt:        now,
	}
	
	if err := prior.AddEntry(priorEntry); err != nil {
		t.Fatalf("failed to add entry to prior: %v", err)
	}
	if err := desired.AddEntry(desiredEntry); err != nil {
		t.Fatalf("failed to add entry to desired: %v", err)
	}
	
	plan, err := PlanWorkingSetDelta(prior, desired)
	if err != nil {
		t.Fatalf("PlanWorkingSetDelta failed: %v", err)
	}
	
	// Should be REVALIDATE due to validity change.
	if plan.Summary[DeltaRevalidate] != 1 {
		t.Errorf("expected 1 REVALIDATE action, got %d", plan.Summary[DeltaRevalidate])
	}
}

// TestPlanWorkingSetDelta_StaleValidity verifies that stale validity produces REVALIDATE.
func TestPlanWorkingSetDelta_StaleValidity(t *testing.T) {
	now := time.Now()
	
	prior := NewWorkingSet()
	desired := NewWorkingSet()
	
	// Entry with stale validity in desired.
	priorEntry := &WorkingSetEntry{
		ID:               "entry-1",
		Type:             EntryTypeSourceBlock,
		Fingerprint:      "fp-same",
		SourcePath:       "src/file.go",
		DependencyHash:   "dep-same",
		Valid:            ValidityValid,
		Order:            1,
		Mandatory:        false,
		TokenCost:        100,
		Category:         CategoryProject,
		MeasurementQuality: QualityVerified,
		AddedAt:          now,
		UpdatedAt:        now,
	}
	
	desiredEntry := &WorkingSetEntry{
		ID:               "entry-1",
		Type:             EntryTypeSourceBlock,
		Fingerprint:      "fp-same",
		SourcePath:       "src/file.go",
		DependencyHash:   "dep-same",
		Valid:            ValidityStale, // Stale validity
		Order:            1,
		Mandatory:        false,
		TokenCost:        100,
		Category:         CategoryProject,
		MeasurementQuality: QualityVerified,
		AddedAt:          now,
		UpdatedAt:        now,
	}
	
	if err := prior.AddEntry(priorEntry); err != nil {
		t.Fatalf("failed to add entry to prior: %v", err)
	}
	if err := desired.AddEntry(desiredEntry); err != nil {
		t.Fatalf("failed to add entry to desired: %v", err)
	}
	
	plan, err := PlanWorkingSetDelta(prior, desired)
	if err != nil {
		t.Fatalf("PlanWorkingSetDelta failed: %v", err)
	}
	
	// Should be REVALIDATE due to validity change.
	if plan.Summary[DeltaRevalidate] != 1 {
		t.Errorf("expected 1 REVALIDATE action, got %d", plan.Summary[DeltaRevalidate])
	}
}

// TestPlanWorkingSetDelta_DeterministicOrdering verifies that entries are sorted by ID.
func TestPlanWorkingSetDelta_DeterministicOrdering(t *testing.T) {
	now := time.Now()
	
	prior := NewWorkingSet()
	desired := NewWorkingSet()
	
	// Add entries with non-alphabetical IDs.
	ids := []string{"zebra", "apple", "monkey", "banana"}
	for i, id := range ids {
		entry := &WorkingSetEntry{
			ID:               id,
			Type:             EntryTypeSourceBlock,
			Fingerprint:      "fp-" + id,
			SourcePath:       "src/" + id + ".go",
			DependencyHash:   "dep-" + id,
			Valid:            ValidityValid,
			Order:            i + 1,
			Mandatory:        false,
			TokenCost:        100,
			Category:         CategoryProject,
			MeasurementQuality: QualityVerified,
			AddedAt:          now,
			UpdatedAt:        now,
		}
		if err := prior.AddEntry(entry); err != nil {
			t.Fatalf("failed to add entry %s to prior: %v", id, err)
		}
		if err := desired.AddEntry(entry); err != nil {
			t.Fatalf("failed to add entry %s to desired: %v", id, err)
		}
	}
	
	plan, err := PlanWorkingSetDelta(prior, desired)
	if err != nil {
		t.Fatalf("PlanWorkingSetDelta failed: %v", err)
	}
	
	// Verify entries are sorted by ID.
	expectedOrder := []string{"apple", "banana", "monkey", "zebra"}
	for i, entry := range plan.Entries {
		if entry.ID != expectedOrder[i] {
			t.Errorf("entry %d: expected ID %s, got %s", i, expectedOrder[i], entry.ID)
		}
	}
}

// TestPlanWorkingSetDelta_Repeatable verifies that planning the same inputs produces identical results.
func TestPlanWorkingSetDelta_Repeatable(t *testing.T) {
	now := time.Now()
	
	prior := NewWorkingSet()
	desired := NewWorkingSet()
	
	// Add some entries.
	entry1 := &WorkingSetEntry{
		ID:               "entry-1",
		Type:             EntryTypeSourceBlock,
		Fingerprint:      "fp-1",
		SourcePath:       "src/file1.go",
		DependencyHash:   "dep-1",
		Valid:            ValidityValid,
		Order:            1,
		Mandatory:        true,
		TokenCost:        100,
		Category:         CategoryProject,
		MeasurementQuality: QualityVerified,
		AddedAt:          now,
		UpdatedAt:        now,
	}
	
	entry2 := &WorkingSetEntry{
		ID:               "entry-2",
		Type:             EntryTypeSourceBlock,
		Fingerprint:      "fp-2",
		SourcePath:       "src/file2.go",
		DependencyHash:   "dep-2",
		Valid:            ValidityValid,
		Order:            2,
		Mandatory:        false,
		TokenCost:        150,
		Category:         CategoryProject,
		MeasurementQuality: QualityVerified,
		AddedAt:          now,
		UpdatedAt:        now,
	}
	
	if err := prior.AddEntry(entry1); err != nil {
		t.Fatalf("failed to add entry1 to prior: %v", err)
	}
	if err := desired.AddEntry(entry2); err != nil {
		t.Fatalf("failed to add entry2 to desired: %v", err)
	}
	
	// Plan twice.
	plan1, err := PlanWorkingSetDelta(prior, desired)
	if err != nil {
		t.Fatalf("first PlanWorkingSetDelta failed: %v", err)
	}
	
	plan2, err := PlanWorkingSetDelta(prior, desired)
	if err != nil {
		t.Fatalf("second PlanWorkingSetDelta failed: %v", err)
	}
	
	// Verify identical results.
	if len(plan1.Entries) != len(plan2.Entries) {
		t.Errorf("plan length mismatch: %d vs %d", len(plan1.Entries), len(plan2.Entries))
	}
	
	for i := range plan1.Entries {
		if plan1.Entries[i].ID != plan2.Entries[i].ID {
			t.Errorf("entry %d ID mismatch: %s vs %s", i, plan1.Entries[i].ID, plan2.Entries[i].ID)
		}
		if plan1.Entries[i].Action != plan2.Entries[i].Action {
			t.Errorf("entry %d action mismatch: %s vs %s", i, plan1.Entries[i].Action, plan2.Entries[i].Action)
		}
	}
}

// TestPlanWorkingSetDelta_NilInputs verifies that nil inputs produce errors.
func TestPlanWorkingSetDelta_NilInputs(t *testing.T) {
	prior := NewWorkingSet()
	desired := NewWorkingSet()
	
	// Nil prior.
	_, err := PlanWorkingSetDelta(nil, desired)
	if err == nil {
		t.Error("expected error for nil prior snapshot")
	}
	
	// Nil desired.
	_, err = PlanWorkingSetDelta(prior, nil)
	if err == nil {
		t.Error("expected error for nil desired snapshot")
	}
	
	// Both nil.
	_, err = PlanWorkingSetDelta(nil, nil)
	if err == nil {
		t.Error("expected error for both nil snapshots")
	}
}

// TestPlanWorkingSetDelta_MandatoryDowngradeBlocked verifies that mandatory to non-mandatory downgrade is unresolved.
func TestPlanWorkingSetDelta_MandatoryDowngradeBlocked(t *testing.T) {
	now := time.Now()
	
	prior := NewWorkingSet()
	desired := NewWorkingSet()
	
	// Mandatory entry in prior, non-mandatory in desired with changed content.
	priorEntry := &WorkingSetEntry{
		ID:               "entry-1",
		Type:             EntryTypeWorkflow,
		Fingerprint:      "fp-old",
		SourcePath:       "workflow/state.md",
		DependencyHash:   "dep-state",
		Valid:            ValidityValid,
		Order:            1,
		Mandatory:        true, // Mandatory in prior
		TokenCost:        500,
		Category:         CategoryOperational,
		MeasurementQuality: QualityVerified,
		AddedAt:          now,
		UpdatedAt:        now,
	}
	
	desiredEntry := &WorkingSetEntry{
		ID:               "entry-1",
		Type:             EntryTypeWorkflow,
		Fingerprint:      "fp-new", // Changed content
		SourcePath:       "workflow/state.md",
		DependencyHash:   "dep-state",
		Valid:            ValidityValid,
		Order:            1,
		Mandatory:        false, // Downgraded to non-mandatory
		TokenCost:        500,
		Category:         CategoryOperational,
		MeasurementQuality: QualityVerified,
		AddedAt:          now,
		UpdatedAt:        now,
	}
	
	if err := prior.AddEntry(priorEntry); err != nil {
		t.Fatalf("failed to add entry to prior: %v", err)
	}
	if err := desired.AddEntry(desiredEntry); err != nil {
		t.Fatalf("failed to add entry to desired: %v", err)
	}
	
	plan, err := PlanWorkingSetDelta(prior, desired)
	if err != nil {
		t.Fatalf("PlanWorkingSetDelta failed: %v", err)
	}
	
	// Debug output
	t.Logf("Plan summary: %+v", plan.Summary)
	for _, entry := range plan.Entries {
		t.Logf("Entry %s: Action=%s, Unresolved=%v, Reason=%s", 
			entry.ID, entry.Action, entry.Unresolved, entry.Reason)
	}
	
	if plan.Summary[DeltaUnresolved] != 1 {
		t.Errorf("expected 1 UNRESOLVED action for mandatory downgrade, got %d", plan.Summary[DeltaUnresolved])
	}
	
	unresolvedEntries := plan.GetUnresolvedEntries()
	if len(unresolvedEntries) != 1 || unresolvedEntries[0].ID != "entry-1" {
		t.Error("expected entry-1 to be marked as UNRESOLVED")
	}
}

// TestPlanWorkingSetDelta_MandatoryBecomesInvalid verifies that mandatory entry becoming invalid is unresolved.
func TestPlanWorkingSetDelta_MandatoryBecomesInvalid(t *testing.T) {
	now := time.Now()
	
	prior := NewWorkingSet()
	desired := NewWorkingSet()
	
	// Mandatory valid entry in prior, mandatory invalid in desired.
	priorEntry := &WorkingSetEntry{
		ID:               "critical-entry",
		Type:             EntryTypeWorkflow,
		Fingerprint:      "fp-critical",
		SourcePath:       "workflow/state.md",
		DependencyHash:   "dep-state",
		Valid:            ValidityValid,
		Order:            1,
		Mandatory:        true,
		TokenCost:        500,
		Category:         CategoryOperational,
		MeasurementQuality: QualityVerified,
		AddedAt:          now,
		UpdatedAt:        now,
	}
	
	desiredEntry := &WorkingSetEntry{
		ID:               "critical-entry",
		Type:             EntryTypeWorkflow,
		Fingerprint:      "fp-critical",
		SourcePath:       "workflow/state.md",
		DependencyHash:   "dep-state",
		Valid:            ValidityInvalid, // Becomes invalid
		Order:            1,
		Mandatory:        true,
		TokenCost:        500,
		Category:         CategoryOperational,
		MeasurementQuality: QualityVerified,
		AddedAt:          now,
		UpdatedAt:        now,
	}
	
	if err := prior.AddEntry(priorEntry); err != nil {
		t.Fatalf("failed to add entry to prior: %v", err)
	}
	if err := desired.AddEntry(desiredEntry); err != nil {
		t.Fatalf("failed to add entry to desired: %v", err)
	}
	
	plan, err := PlanWorkingSetDelta(prior, desired)
	if err != nil {
		t.Fatalf("PlanWorkingSetDelta failed: %v", err)
	}
	
	if plan.Summary[DeltaUnresolved] != 1 {
		t.Errorf("expected 1 UNRESOLVED action for mandatory becoming invalid, got %d", plan.Summary[DeltaUnresolved])
	}
}

// TestPlanWorkingSetDelta_NoMutation verifies that input snapshots are not mutated.
func TestPlanWorkingSetDelta_NoMutation(t *testing.T) {
	now := time.Now()
	
	prior := NewWorkingSet()
	desired := NewWorkingSet()
	
	entry := &WorkingSetEntry{
		ID:               "entry-1",
		Type:             EntryTypeSourceBlock,
		Fingerprint:      "fp-1",
		SourcePath:       "src/file.go",
		DependencyHash:   "dep-1",
		Valid:            ValidityValid,
		Order:            1,
		Mandatory:        false,
		TokenCost:        100,
		Category:         CategoryProject,
		MeasurementQuality: QualityVerified,
		AddedAt:          now,
		UpdatedAt:        now,
	}
	
	if err := prior.AddEntry(entry); err != nil {
		t.Fatalf("failed to add entry to prior: %v", err)
	}
	
	// Record original state.
	originalEntry, _ := prior.GetEntry("entry-1")
	originalFingerprint := originalEntry.Fingerprint
	originalValid := originalEntry.Valid
	
	// Plan delta.
	_, err := PlanWorkingSetDelta(prior, desired)
	if err != nil {
		t.Fatalf("PlanWorkingSetDelta failed: %v", err)
	}
	
	// Verify prior snapshot unchanged.
	afterEntry, exists := prior.GetEntry("entry-1")
	if !exists {
		t.Fatal("entry disappeared from prior after planning")
	}
	
	if afterEntry.Fingerprint != originalFingerprint {
		t.Error("prior entry fingerprint was mutated")
	}
	if afterEntry.Valid != originalValid {
		t.Error("prior entry validity was mutated")
	}
}

// TestDeltaAction_String verifies the string representation of delta actions.
func TestDeltaAction_String(t *testing.T) {
	tests := []struct {
		action   DeltaAction
		expected string
	}{
		{DeltaAdd, "ADD"},
		{DeltaRemove, "REMOVE"},
		{DeltaRetain, "RETAIN"},
		{DeltaReplace, "REPLACE"},
		{DeltaRevalidate, "REVALIDATE"},
		{DeltaUnresolved, "UNRESOLVED"},
		{DeltaAction(999), "UNKNOWN"},
	}
	
	for _, tt := range tests {
		result := tt.action.String()
		if result != tt.expected {
			t.Errorf("DeltaAction(%d).String() = %s, expected %s", tt.action, result, tt.expected)
		}
	}
}

// TestDeltaPlan_String verifies the summary string representation.
func TestDeltaPlan_String(t *testing.T) {
	plan := &DeltaPlan{
		Summary: map[DeltaAction]int{
			DeltaAdd:        2,
			DeltaRemove:     1,
			DeltaRetain:     5,
			DeltaReplace:    3,
			DeltaRevalidate: 1,
		},
		HasUnresolved:   true,
		UnresolvedCount: 2,
	}
	
	result := plan.String()
	
	// Verify key information is present.
	if len(result) == 0 {
		t.Error("expected non-empty summary string")
	}
	
	// Should mention the counts using strings.Contains from stdlib.
	if !strings.Contains(result, "ADD: 2") {
		t.Error("summary should mention ADD count")
	}
	if !strings.Contains(result, "REMOVE: 1") {
		t.Error("summary should mention REMOVE count")
	}
	if !strings.Contains(result, "WARNING") {
		t.Error("summary should mention unresolved warning")
	}
}