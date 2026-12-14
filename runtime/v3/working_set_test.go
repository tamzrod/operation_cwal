package v3

import (
	"os"
	"path/filepath"
	"testing"
	"time"
)

func TestWorkingSetEntryCreation(t *testing.T) {
	entry := &WorkingSetEntry{
		ID:                 "test-entry-1",
		Type:               EntryTypeSourceBlock,
		Fingerprint:        ComputeFingerprint("test content"),
		SourcePath:         "runtime/v3/test.go",
		DependencyHash:     ComputeDependencyFingerprint([]string{"dep1", "dep2"}),
		Valid:              ValidityValid,
		Order:              1,
		Mandatory:          false,
		TokenCost:          100,
		Category:           CategoryProject,
		MeasurementQuality: QualityEstimated,
	}

	if entry.ID != "test-entry-1" {
		t.Errorf("expected ID 'test-entry-1', got %s", entry.ID)
	}

	if entry.Type != EntryTypeSourceBlock {
		t.Errorf("expected type EntryTypeSourceBlock, got %d", entry.Type)
	}

	if entry.Fingerprint == "" {
		t.Error("fingerprint should not be empty")
	}

	if entry.TokenCost != 100 {
		t.Errorf("expected token cost 100, got %d", entry.TokenCost)
	}
}

func TestWorkingSetAddEntry(t *testing.T) {
	ws := NewWorkingSet()

	entry := &WorkingSetEntry{
		ID:          "entry-1",
		Type:        EntryTypeICCNode,
		Fingerprint: ComputeFingerprint("icc content"),
		SourcePath:  "workflow/v3/icc/node.md",
		Valid:       ValidityValid,
		Order:       1,
		Mandatory:   true,
		TokenCost:   50,
		Category:    CategoryOperational,
	}

	err := ws.AddEntry(entry)
	if err != nil {
		t.Fatalf("unexpected error adding entry: %v", err)
	}

	retrieved, exists := ws.GetEntry("entry-1")
	if !exists {
		t.Fatal("entry should exist after adding")
	}

	if retrieved.ID != "entry-1" {
		t.Errorf("expected ID 'entry-1', got %s", retrieved.ID)
	}

	if retrieved.AddedAt.IsZero() {
		t.Error("AddedAt should be set")
	}

	if retrieved.UpdatedAt.IsZero() {
		t.Error("UpdatedAt should be set")
	}
}

func TestWorkingSetAddEntryValidation(t *testing.T) {
	ws := NewWorkingSet()

	// Test nil entry
	err := ws.AddEntry(nil)
	if err == nil {
		t.Error("expected error for nil entry")
	}

	// Test empty ID
	entry := &WorkingSetEntry{
		ID:          "",
		Fingerprint: ComputeFingerprint("content"),
	}
	err = ws.AddEntry(entry)
	if err == nil {
		t.Error("expected error for empty ID")
	}

	// Test empty fingerprint
	entry = &WorkingSetEntry{
		ID:          "test-id",
		Fingerprint: "",
	}
	err = ws.AddEntry(entry)
	if err == nil {
		t.Error("expected error for empty fingerprint")
	}
}

func TestWorkingSetRemoveEntry(t *testing.T) {
	ws := NewWorkingSet()

	entry := &WorkingSetEntry{
		ID:          "entry-1",
		Fingerprint: ComputeFingerprint("content"),
		Mandatory:   false,
	}

	err := ws.AddEntry(entry)
	if err != nil {
		t.Fatalf("unexpected error adding entry: %v", err)
	}

	err = ws.RemoveEntry("entry-1")
	if err != nil {
		t.Fatalf("unexpected error removing entry: %v", err)
	}

	_, exists := ws.GetEntry("entry-1")
	if exists {
		t.Error("entry should not exist after removal")
	}
}

func TestWorkingSetRemoveMandatoryEntry(t *testing.T) {
	ws := NewWorkingSet()

	entry := &WorkingSetEntry{
		ID:          "mandatory-entry",
		Fingerprint: ComputeFingerprint("content"),
		Mandatory:   true,
	}

	err := ws.AddEntry(entry)
	if err != nil {
		t.Fatalf("unexpected error adding entry: %v", err)
	}

	err = ws.RemoveEntry("mandatory-entry")
	if err == nil {
		t.Error("expected error when removing mandatory entry")
	}

	// Verify entry still exists
	_, exists := ws.GetEntry("mandatory-entry")
	if !exists {
		t.Error("mandatory entry should still exist after failed removal")
	}
}

func TestWorkingSetRemoveNonexistentEntry(t *testing.T) {
	ws := NewWorkingSet()

	err := ws.RemoveEntry("nonexistent")
	if err == nil {
		t.Error("expected error when removing nonexistent entry")
	}
}

func TestWorkingSetListEntries(t *testing.T) {
	ws := NewWorkingSet()

	// Add entries in random order
	entries := []*WorkingSetEntry{
		{ID: "entry-3", Fingerprint: ComputeFingerprint("c"), Order: 3},
		{ID: "entry-1", Fingerprint: ComputeFingerprint("a"), Order: 1},
		{ID: "entry-2", Fingerprint: ComputeFingerprint("b"), Order: 2},
	}

	for _, entry := range entries {
		err := ws.AddEntry(entry)
		if err != nil {
			t.Fatalf("unexpected error adding entry: %v", err)
		}
	}

	listed := ws.ListEntries()
	if len(listed) != 3 {
		t.Fatalf("expected 3 entries, got %d", len(listed))
	}

	// Verify order
	if listed[0].ID != "entry-1" {
		t.Errorf("expected first entry to be 'entry-1', got %s", listed[0].ID)
	}
	if listed[1].ID != "entry-2" {
		t.Errorf("expected second entry to be 'entry-2', got %s", listed[1].ID)
	}
	if listed[2].ID != "entry-3" {
		t.Errorf("expected third entry to be 'entry-3', got %s", listed[2].ID)
	}
}

func TestWorkingSetValidateEntry(t *testing.T) {
	tmpDir := t.TempDir()
	
	// Create a test file for validation
	testContent := "test content"
	testPath := filepath.Join(tmpDir, "test.md")
	err := os.WriteFile(testPath, []byte(testContent), 0644)
	if err != nil {
		t.Fatalf("Failed to create test file: %v", err)
	}
	
	ws := NewWorkingSet()

	// Test valid entry
	validEntry := &WorkingSetEntry{
		ID:          "valid-entry",
		Type:        EntryTypeDocument,
		Fingerprint: ComputeFingerprint(testContent),
		SourcePath:  testPath,
		Valid:       ValidityUnknown,
	}
	err = ws.ValidateEntry(validEntry)
	if err != nil {
		t.Errorf("unexpected error for valid entry: %v", err)
	}

	// Test invalid entry
	invalidEntry := &WorkingSetEntry{
		ID:          "invalid-entry",
		Type:        EntryTypeDocument,
		Fingerprint: ComputeFingerprint(testContent),
		SourcePath:  testPath,
		Valid:       ValidityInvalid,
	}
	err = ws.ValidateEntry(invalidEntry)
	if err == nil {
		t.Error("expected error for invalid entry")
	}

	// Test nil entry
	err = ws.ValidateEntry(nil)
	if err == nil {
		t.Error("expected error for nil entry")
	}
}

func TestWorkingSetValidateAll(t *testing.T) {
	tmpDir := t.TempDir()
	
	// Create test files
	validContent := "valid content"
	validPath := filepath.Join(tmpDir, "valid.md")
	err := os.WriteFile(validPath, []byte(validContent), 0644)
	if err != nil {
		t.Fatalf("Failed to create valid file: %v", err)
	}
	
	invalidContent := "invalid content"
	invalidPath := filepath.Join(tmpDir, "invalid.md")
	err = os.WriteFile(invalidPath, []byte(invalidContent), 0644)
	if err != nil {
		t.Fatalf("Failed to create invalid file: %v", err)
	}
	
	ws := NewWorkingSet()

	// Add mix of valid and invalid entries
	validEntry := &WorkingSetEntry{
		ID:          "valid",
		Type:        EntryTypeDocument,
		Fingerprint: ComputeFingerprint(validContent),
		SourcePath:  validPath,
		Valid:       ValidityUnknown,
	}
	invalidEntry := &WorkingSetEntry{
		ID:          "invalid",
		Type:        EntryTypeDocument,
		Fingerprint: ComputeFingerprint(invalidContent),
		SourcePath:  invalidPath,
		Valid:       ValidityInvalid, // Marked as invalid
	}

	ws.AddEntry(validEntry)
	ws.AddEntry(invalidEntry)

	errors := ws.ValidateAll()
	if len(errors) != 1 {
		t.Errorf("expected 1 validation error, got %d", len(errors))
	}

	if _, exists := errors["invalid"]; !exists {
		t.Error("expected error for 'invalid' entry")
	}

	if _, exists := errors["valid"]; exists {
		t.Error("unexpected error for 'valid' entry")
	}
}

func TestWorkingSetCheckConstraints(t *testing.T) {
	ws := NewWorkingSet()

	// Test empty working set
	err := ws.CheckConstraints()
	if err == nil {
		t.Error("expected error for empty working set")
	}

	// Add mandatory entry
	mandatoryEntry := &WorkingSetEntry{
		ID:          "mandatory",
		Fingerprint: ComputeFingerprint("m"),
		Mandatory:   true,
		Valid:       ValidityValid,
	}
	ws.AddEntry(mandatoryEntry)

	err = ws.CheckConstraints()
	if err != nil {
		t.Errorf("unexpected error with valid mandatory entry: %v", err)
	}

	// Mark mandatory entry as invalid
	mandatoryEntry.Valid = ValidityInvalid
	err = ws.CheckConstraints()
	if err == nil {
		t.Error("expected error when mandatory entry is invalid")
	}
}

func TestWorkingSetAggregateTokenCosts(t *testing.T) {
	ws := NewWorkingSet()

	entries := []*WorkingSetEntry{
		{ID: "op-1", Fingerprint: ComputeFingerprint("o1"), Category: CategoryOperational, TokenCost: 100},
		{ID: "op-2", Fingerprint: ComputeFingerprint("o2"), Category: CategoryOperational, TokenCost: 50},
		{ID: "proj-1", Fingerprint: ComputeFingerprint("p1"), Category: CategoryProject, TokenCost: 200},
		{ID: "overhead-1", Fingerprint: ComputeFingerprint("oh1"), Category: CategoryOverhead, TokenCost: 30},
	}

	for _, entry := range entries {
		ws.AddEntry(entry)
	}

	totals := ws.AggregateTokenCosts()

	if totals[CategoryOperational] != 150 {
		t.Errorf("expected operational total 150, got %d", totals[CategoryOperational])
	}

	if totals[CategoryProject] != 200 {
		t.Errorf("expected project total 200, got %d", totals[CategoryProject])
	}

	if totals[CategoryOverhead] != 30 {
		t.Errorf("expected overhead total 30, got %d", totals[CategoryOverhead])
	}
}

func TestWorkingSetGetMandatoryEntries(t *testing.T) {
	ws := NewWorkingSet()

	entries := []*WorkingSetEntry{
		{ID: "mandatory-1", Fingerprint: ComputeFingerprint("m1"), Mandatory: true},
		{ID: "optional-1", Fingerprint: ComputeFingerprint("o1"), Mandatory: false},
		{ID: "mandatory-2", Fingerprint: ComputeFingerprint("m2"), Mandatory: true},
	}

	for _, entry := range entries {
		ws.AddEntry(entry)
	}

	mandatory := ws.GetMandatoryEntries()
	if len(mandatory) != 2 {
		t.Errorf("expected 2 mandatory entries, got %d", len(mandatory))
	}

	for _, entry := range mandatory {
		if !entry.Mandatory {
			t.Errorf("entry %s should be mandatory", entry.ID)
		}
	}
}

func TestWorkingSetGetInvalidEntries(t *testing.T) {
	ws := NewWorkingSet()

	entries := []*WorkingSetEntry{
		{ID: "valid", Fingerprint: ComputeFingerprint("v"), Valid: ValidityValid},
		{ID: "invalid", Fingerprint: ComputeFingerprint("i"), Valid: ValidityInvalid},
		{ID: "stale", Fingerprint: ComputeFingerprint("s"), Valid: ValidityStale},
		{ID: "unknown", Fingerprint: ComputeFingerprint("u"), Valid: ValidityUnknown},
	}

	for _, entry := range entries {
		ws.AddEntry(entry)
	}

	invalid := ws.GetInvalidEntries()
	if len(invalid) != 2 {
		t.Errorf("expected 2 invalid/stale entries, got %d", len(invalid))
	}

	ids := make(map[string]bool)
	for _, entry := range invalid {
		ids[entry.ID] = true
	}

	if !ids["invalid"] {
		t.Error("expected 'invalid' entry in results")
	}
	if !ids["stale"] {
		t.Error("expected 'stale' entry in results")
	}
}

func TestComputeFingerprint(t *testing.T) {
	content := "test content for fingerprinting"
	fingerprint := ComputeFingerprint(content)

	if fingerprint == "" {
		t.Error("fingerprint should not be empty")
	}

	// Same content should produce same fingerprint
	fingerprint2 := ComputeFingerprint(content)
	if fingerprint != fingerprint2 {
		t.Error("same content should produce same fingerprint")
	}

	// Different content should produce different fingerprint
	fingerprint3 := ComputeFingerprint("different content")
	if fingerprint == fingerprint3 {
		t.Error("different content should produce different fingerprint")
	}
}

func TestComputeDependencyFingerprint(t *testing.T) {
	deps1 := []string{"dep-a", "dep-b", "dep-c"}
	deps2 := []string{"dep-c", "dep-b", "dep-a"} // Same deps, different order
	deps3 := []string{"dep-x", "dep-y"}

	fingerprint1 := ComputeDependencyFingerprint(deps1)
	fingerprint2 := ComputeDependencyFingerprint(deps2)
	fingerprint3 := ComputeDependencyFingerprint(deps3)

	if fingerprint1 != fingerprint2 {
		t.Error("same dependencies in different order should produce same fingerprint")
	}

	if fingerprint1 == fingerprint3 {
		t.Error("different dependencies should produce different fingerprint")
	}
}

func TestWorkingSetUpdateEntry(t *testing.T) {
	ws := NewWorkingSet()

	// Add initial entry
	entry := &WorkingSetEntry{
		ID:          "update-test",
		Fingerprint: ComputeFingerprint("v1"),
		TokenCost:   100,
	}
	ws.AddEntry(entry)

	retrieved, _ := ws.GetEntry("update-test")
	originalAddedAt := retrieved.AddedAt

	// Wait a bit to ensure timestamp difference
	time.Sleep(10 * time.Millisecond)

	// Update entry
	updatedEntry := &WorkingSetEntry{
		ID:          "update-test",
		Fingerprint: ComputeFingerprint("v2"),
		TokenCost:   200,
	}
	err := ws.AddEntry(updatedEntry)
	if err != nil {
		t.Fatalf("unexpected error updating entry: %v", err)
	}

	retrieved, _ = ws.GetEntry("update-test")
	if retrieved.TokenCost != 200 {
		t.Errorf("expected updated token cost 200, got %d", retrieved.TokenCost)
	}

	if !retrieved.AddedAt.Equal(originalAddedAt) {
		t.Error("AddedAt should remain unchanged on update")
	}

	if retrieved.UpdatedAt.Before(retrieved.AddedAt) {
		t.Error("UpdatedAt should be after or equal to AddedAt")
	}
}

func TestWorkingSetEntryTypes(t *testing.T) {
	types := []WorkingSetEntryType{
		EntryTypeICCNode,
		EntryTypeSourceBlock,
		EntryTypeDocument,
		EntryTypeWorkflow,
	}

	for _, entryType := range types {
		entry := &WorkingSetEntry{
			ID:          "type-test",
			Type:        entryType,
			Fingerprint: ComputeFingerprint("content"),
		}

		if entry.Type != entryType {
			t.Errorf("expected type %d, got %d", entryType, entry.Type)
		}
	}
}

func TestWorkingSetValidityStates(t *testing.T) {
	states := []ValidityState{
		ValidityUnknown,
		ValidityValid,
		ValidityInvalid,
		ValidityStale,
	}

	for _, state := range states {
		entry := &WorkingSetEntry{
			ID:          "validity-test",
			Fingerprint: ComputeFingerprint("content"),
			Valid:       state,
		}

		if entry.Valid != state {
			t.Errorf("expected validity %d, got %d", state, entry.Valid)
		}
	}
}

func TestWorkingSetContextCategories(t *testing.T) {
	categories := []ContextCategory{
		CategoryUnknown,
		CategoryOperational,
		CategoryProject,
		CategoryOverhead,
	}

	for _, category := range categories {
		entry := &WorkingSetEntry{
			ID:          "category-test",
			Fingerprint: ComputeFingerprint("content"),
			Category:    category,
		}

		if entry.Category != category {
			t.Errorf("expected category %d, got %d", category, entry.Category)
		}
	}
}

func TestWorkingSetMeasurementQuality(t *testing.T) {
	qualities := []MeasurementQuality{
		QualityUnknown,
		QualityEstimated,
		QualityVerified,
	}

	for _, quality := range qualities {
		entry := &WorkingSetEntry{
			ID:                 "quality-test",
			Fingerprint:        ComputeFingerprint("content"),
			MeasurementQuality: quality,
		}

		if entry.MeasurementQuality != quality {
			t.Errorf("expected quality %d, got %d", quality, entry.MeasurementQuality)
		}
	}
}
