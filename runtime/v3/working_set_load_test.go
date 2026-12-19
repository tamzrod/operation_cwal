package v3

import (
	"testing"
	"time"
)

func TestWorkingSetLoadEntry(t *testing.T) {
	ws := NewWorkingSet()

	entry := &WorkingSetEntry{
		ID:          "load-test",
		Fingerprint: ComputeFingerprint("content"),
		Valid:       ValidityValid,
		TokenCost:   100,
		Category:    CategoryProject,
	}

	err := ws.AddEntry(entry)
	if err != nil {
		t.Fatalf("unexpected error adding entry: %v", err)
	}

	// Load the entry
	err = ws.LoadEntry("load-test")
	if err != nil {
		t.Fatalf("unexpected error loading entry: %v", err)
	}

	// Verify entry is loaded
	if !ws.IsEntryLoaded("load-test") {
		t.Error("entry should be loaded after LoadEntry")
	}

	retrieved, _ := ws.GetEntry("load-test")
	if !retrieved.Loaded {
		t.Error("entry.Loaded should be true")
	}

	if retrieved.LoadedAt.IsZero() {
		t.Error("LoadedAt should be set after loading")
	}
}

func TestWorkingSetLoadInvalidEntry(t *testing.T) {
	ws := NewWorkingSet()

	entry := &WorkingSetEntry{
		ID:          "invalid-load",
		Fingerprint: ComputeFingerprint("content"),
		Valid:       ValidityInvalid,
		TokenCost:   100,
		Category:    CategoryProject,
	}

	ws.AddEntry(entry)

	// Attempt to load invalid entry
	err := ws.LoadEntry("invalid-load")
	if err == nil {
		t.Error("expected error when loading invalid entry")
	}

	if ws.IsEntryLoaded("invalid-load") {
		t.Error("invalid entry should not be loaded")
	}
}

func TestWorkingSetLoadStaleEntry(t *testing.T) {
	ws := NewWorkingSet()

	entry := &WorkingSetEntry{
		ID:          "stale-load",
		Fingerprint: ComputeFingerprint("content"),
		Valid:       ValidityStale,
		TokenCost:   100,
		Category:    CategoryProject,
	}

	ws.AddEntry(entry)

	// Attempt to load stale entry
	err := ws.LoadEntry("stale-load")
	if err == nil {
		t.Error("expected error when loading stale entry")
	}

	if ws.IsEntryLoaded("stale-load") {
		t.Error("stale entry should not be loaded")
	}
}

func TestWorkingSetLoadNonexistentEntry(t *testing.T) {
	ws := NewWorkingSet()

	err := ws.LoadEntry("nonexistent")
	if err == nil {
		t.Error("expected error when loading nonexistent entry")
	}
}

func TestWorkingSetUnloadEntry(t *testing.T) {
	ws := NewWorkingSet()

	entry := &WorkingSetEntry{
		ID:          "unload-test",
		Fingerprint: ComputeFingerprint("content"),
		Valid:       ValidityValid,
		TokenCost:   100,
		Category:    CategoryProject,
		Mandatory:   false,
	}

	ws.AddEntry(entry)
	ws.LoadEntry("unload-test")

	// Unload the entry
	err := ws.UnloadEntry("unload-test")
	if err != nil {
		t.Fatalf("unexpected error unloading entry: %v", err)
	}

	// Verify entry is unloaded
	if ws.IsEntryLoaded("unload-test") {
		t.Error("entry should not be loaded after UnloadEntry")
	}

	retrieved, _ := ws.GetEntry("unload-test")
	if retrieved.Loaded {
		t.Error("entry.Loaded should be false after unloading")
	}
}

func TestWorkingSetUnloadMandatoryEntry(t *testing.T) {
	ws := NewWorkingSet()

	entry := &WorkingSetEntry{
		ID:          "mandatory-unload",
		Fingerprint: ComputeFingerprint("content"),
		Valid:       ValidityValid,
		TokenCost:   100,
		Category:    CategoryProject,
		Mandatory:   true,
	}

	ws.AddEntry(entry)
	ws.LoadEntry("mandatory-unload")

	// Attempt to unload mandatory entry
	err := ws.UnloadEntry("mandatory-unload")
	if err == nil {
		t.Error("expected error when unloading mandatory entry")
	}

	// Verify entry is still loaded
	if !ws.IsEntryLoaded("mandatory-unload") {
		t.Error("mandatory entry should still be loaded after failed unload")
	}
}

func TestWorkingSetUnloadNonexistentEntry(t *testing.T) {
	ws := NewWorkingSet()

	err := ws.UnloadEntry("nonexistent")
	if err == nil {
		t.Error("expected error when unloading nonexistent entry")
	}
}

func TestWorkingSetGetLoadedEntries(t *testing.T) {
	ws := NewWorkingSet()

	entries := []*WorkingSetEntry{
		{ID: "loaded-1", Fingerprint: ComputeFingerprint("l1"), Valid: ValidityValid, Order: 2, TokenCost: 50, Category: CategoryProject},
		{ID: "loaded-2", Fingerprint: ComputeFingerprint("l2"), Valid: ValidityValid, Order: 1, TokenCost: 75, Category: CategoryProject},
		{ID: "not-loaded", Fingerprint: ComputeFingerprint("nl"), Valid: ValidityValid, Order: 3, TokenCost: 100, Category: CategoryProject},
	}

	for _, entry := range entries {
		ws.AddEntry(entry)
	}

	// Load two entries
	ws.LoadEntry("loaded-1")
	ws.LoadEntry("loaded-2")

	loaded := ws.GetLoadedEntries()
	if len(loaded) != 2 {
		t.Fatalf("expected 2 loaded entries, got %d", len(loaded))
	}

	// Verify order (should be sorted by Order field)
	if loaded[0].ID != "loaded-2" {
		t.Errorf("expected first loaded entry to be 'loaded-2', got %s", loaded[0].ID)
	}
	if loaded[1].ID != "loaded-1" {
		t.Errorf("expected second loaded entry to be 'loaded-1', got %s", loaded[1].ID)
	}
}

func TestWorkingSetIsEntryLoaded(t *testing.T) {
	ws := NewWorkingSet()

	entry := &WorkingSetEntry{
		ID:          "check-loaded",
		Fingerprint: ComputeFingerprint("content"),
		Valid:       ValidityValid,
		TokenCost:   100,
		Category:    CategoryProject,
	}

	ws.AddEntry(entry)

	// Initially not loaded
	if ws.IsEntryLoaded("check-loaded") {
		t.Error("entry should not be loaded initially")
	}

	// Load it
	ws.LoadEntry("check-loaded")

	// Now should be loaded
	if !ws.IsEntryLoaded("check-loaded") {
		t.Error("entry should be loaded after LoadEntry")
	}

	// Nonexistent entry
	if ws.IsEntryLoaded("nonexistent") {
		t.Error("nonexistent entry should not be loaded")
	}
}

func TestWorkingSetCheckLoadBudget(t *testing.T) {
	ws := NewWorkingSet()

	// Test negative token cost
	err := ws.CheckLoadBudget(CategoryProject, -100)
	if err == nil {
		t.Error("expected error for negative token cost")
	}

	// Test within budget
	err = ws.CheckLoadBudget(CategoryProject, 1000)
	if err != nil {
		t.Errorf("unexpected error for within-budget load: %v", err)
	}

	// Test exceeding budget
	err = ws.CheckLoadBudget(CategoryProject, 25000)
	if err == nil {
		t.Error("expected error when exceeding project budget")
	}
}

func TestWorkingSetLoadWithBudgetCheck(t *testing.T) {
	ws := NewWorkingSet()

	// Add entry that would exceed budget
	entry := &WorkingSetEntry{
		ID:          "budget-exceed",
		Fingerprint: ComputeFingerprint("content"),
		Valid:       ValidityValid,
		TokenCost:   25000, // Exceeds 20K target
		Category:    CategoryProject,
	}

	ws.AddEntry(entry)

	// Attempt to load - should fail due to budget
	err := ws.LoadEntry("budget-exceed")
	if err == nil {
		t.Error("expected error when loading entry that exceeds budget")
	}

	if ws.IsEntryLoaded("budget-exceed") {
		t.Error("entry should not be loaded when budget exceeded")
	}
}

func TestWorkingSetLoadMultipleEntriesWithBudget(t *testing.T) {
	ws := NewWorkingSet()

	// Add entries that together would exceed budget
	entry1 := &WorkingSetEntry{
		ID:          "budget-1",
		Fingerprint: ComputeFingerprint("b1"),
		Valid:       ValidityValid,
		TokenCost:   15000,
		Category:    CategoryProject,
	}

	entry2 := &WorkingSetEntry{
		ID:          "budget-2",
		Fingerprint: ComputeFingerprint("b2"),
		Valid:       ValidityValid,
		TokenCost:   10000, // Together would be 25K > 20K
		Category:    CategoryProject,
	}

	ws.AddEntry(entry1)
	ws.AddEntry(entry2)

	// Load first entry - should succeed
	err := ws.LoadEntry("budget-1")
	if err != nil {
		t.Fatalf("unexpected error loading first entry: %v", err)
	}

	// Load second entry - should fail due to budget
	err = ws.LoadEntry("budget-2")
	if err == nil {
		t.Error("expected error when loading second entry that would exceed budget")
	}

	// Verify first is loaded, second is not
	if !ws.IsEntryLoaded("budget-1") {
		t.Error("first entry should be loaded")
	}
	if ws.IsEntryLoaded("budget-2") {
		t.Error("second entry should not be loaded")
	}
}

func TestWorkingSetLoadUnloadLifecycle(t *testing.T) {
	ws := NewWorkingSet()

	entry := &WorkingSetEntry{
		ID:          "lifecycle",
		Fingerprint: ComputeFingerprint("content"),
		Valid:       ValidityValid,
		TokenCost:   100,
		Category:    CategoryProject,
		Mandatory:   false,
	}

	ws.AddEntry(entry)

	// Initial state: not loaded
	if ws.IsEntryLoaded("lifecycle") {
		t.Error("entry should not be loaded initially")
	}

	// Load
	err := ws.LoadEntry("lifecycle")
	if err != nil {
		t.Fatalf("unexpected error loading entry: %v", err)
	}

	retrieved, _ := ws.GetEntry("lifecycle")
	loadTime1 := retrieved.LoadedAt

	// Wait a bit
	time.Sleep(10 * time.Millisecond)

	// Unload
	err = ws.UnloadEntry("lifecycle")
	if err != nil {
		t.Fatalf("unexpected error unloading entry: %v", err)
	}

	// Reload
	err = ws.LoadEntry("lifecycle")
	if err != nil {
		t.Fatalf("unexpected error reloading entry: %v", err)
	}

	retrieved, _ = ws.GetEntry("lifecycle")
	loadTime2 := retrieved.LoadedAt

	// Verify timestamps updated
	if !loadTime2.After(loadTime1) {
		t.Error("LoadedAt should be updated on reload")
	}
}

func TestWorkingSetOperationalCategoryNoBudgetLimit(t *testing.T) {
	ws := NewWorkingSet()

	// Operational context doesn't have the same 20K limit
	entry := &WorkingSetEntry{
		ID:          "operational-large",
		Fingerprint: ComputeFingerprint("content"),
		Valid:       ValidityValid,
		TokenCost:   50000, // Large but operational
		Category:    CategoryOperational,
	}

	ws.AddEntry(entry)

	// Should succeed - no budget limit for operational in this implementation
	err := ws.LoadEntry("operational-large")
	if err != nil {
		t.Errorf("unexpected error loading large operational entry: %v", err)
	}

	if !ws.IsEntryLoaded("operational-large") {
		t.Error("operational entry should be loaded")
	}
}
