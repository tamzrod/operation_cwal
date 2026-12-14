package v3

import (
	"crypto/sha256"
	"encoding/hex"
	"fmt"
	"time"
)

// WorkingSetEntry represents a single item in the working set with stable identity,
// version tracking, provenance, validity state, and attributable token cost.
type WorkingSetEntry struct {
	// Identity: stable identifier for the entry (ICC node ID or source block identifier)
	ID string
	
	// Type: what kind of content this entry represents
	Type WorkingSetEntryType
	
	// Version/Content fingerprint: hash or version marker for change detection
	Fingerprint string
	
	// Provenance: source/dependency information
	SourcePath     string // ICC node path or source file path
	DependencyHash string // Hash of dependencies this entry relies on
	
	// Validity state
	Valid ValidityState
	
	// Logical membership and order within working set
	Order int
	
	// Mandatory constraints: must-retain flags for critical context
	Mandatory bool
	
	// Attributable token cost
	TokenCost        int
	Category         ContextCategory
	MeasurementQuality MeasurementQuality
	
	// Timestamps
	AddedAt   time.Time
	UpdatedAt time.Time
}

// WorkingSetEntryType classifies the kind of content in a working set entry.
type WorkingSetEntryType int

const (
	// EntryTypeICCNode represents an ICC manifest node
	EntryTypeICCNode WorkingSetEntryType = iota
	
	// EntryTypeSourceBlock represents a source code block or file
	EntryTypeSourceBlock
	
	// EntryTypeDocument represents documentation or reference material
	EntryTypeDocument
	
	// EntryTypeWorkflow represents workflow state, handoff, or authority records
	EntryTypeWorkflow
)

// ValidityState indicates whether an entry is currently valid.
type ValidityState int

const (
	// ValidityUnknown means validity has not been determined
	ValidityUnknown ValidityState = iota
	
	// ValidityValid means the entry is current and verified
	ValidityValid
	
	// ValidityInvalid means the entry is stale or broken
	ValidityInvalid
	
	// ValidityStale means the entry may be outdated but not confirmed invalid
	ValidityStale
)

// ContextCategory classifies tokens as operational or project context.
type ContextCategory int

const (
	// CategoryUnknown means attribution is unavailable
	CategoryUnknown ContextCategory = iota
	
	// CategoryOperational represents CWAL principles, authority, methodology
	CategoryOperational
	
	// CategoryProject represents task-specific source, documents, tool results
	CategoryProject
	
	// CategoryOverhead represents harness/tool schemas and framing
	CategoryOverhead
)

// MeasurementQuality indicates how the token cost was determined.
type MeasurementQuality int

const (
	// QualityUnknown means token cost is not measured
	QualityUnknown MeasurementQuality = iota
	
	// QualityEstimated means token cost is estimated from heuristics
	QualityEstimated
	
	// QualityVerified means token cost is from actual measurement
	QualityVerified
)

// WorkingSet manages a collection of working set entries with validation,
// constraint checking, and token cost aggregation.
type WorkingSet struct {
	entries map[string]*WorkingSetEntry
	maxSize int // Maximum number of entries (optional constraint)
}

// NewWorkingSet creates a new empty working set.
func NewWorkingSet() *WorkingSet {
	return &WorkingSet{
		entries: make(map[string]*WorkingSetEntry),
		maxSize: 0, // No limit by default
	}
}

// AddEntry adds or updates an entry in the working set.
// Returns an error if the entry is invalid or constraints are violated.
func (ws *WorkingSet) AddEntry(entry *WorkingSetEntry) error {
	if entry == nil {
		return fmt.Errorf("entry cannot be nil")
	}
	
	if entry.ID == "" {
		return fmt.Errorf("entry ID cannot be empty")
	}
	
	if entry.Fingerprint == "" {
		return fmt.Errorf("entry fingerprint cannot be empty")
	}
	
	// Check size constraint if set
	if ws.maxSize > 0 && len(ws.entries) >= ws.maxSize {
		// Check if we're updating an existing entry
		if _, exists := ws.entries[entry.ID]; !exists {
			return fmt.Errorf("working set full: cannot add new entry %s (max %d)", entry.ID, ws.maxSize)
		}
	}
	
	// Set timestamps
	now := time.Now()
	if existing, exists := ws.entries[entry.ID]; exists {
		entry.AddedAt = existing.AddedAt
		entry.UpdatedAt = now
	} else {
		entry.AddedAt = now
		entry.UpdatedAt = now
	}
	
	ws.entries[entry.ID] = entry
	return nil
}

// RemoveEntry removes an entry from the working set.
// Returns an error if the entry is mandatory and cannot be removed.
func (ws *WorkingSet) RemoveEntry(id string) error {
	entry, exists := ws.entries[id]
	if !exists {
		return fmt.Errorf("entry %s not found", id)
	}
	
	if entry.Mandatory {
		return fmt.Errorf("cannot remove mandatory entry %s", id)
	}
	
	delete(ws.entries, id)
	return nil
}

// GetEntry retrieves an entry by ID.
func (ws *WorkingSet) GetEntry(id string) (*WorkingSetEntry, bool) {
	entry, exists := ws.entries[id]
	return entry, exists
}

// ListEntries returns all entries in order.
func (ws *WorkingSet) ListEntries() []*WorkingSetEntry {
	entries := make([]*WorkingSetEntry, 0, len(ws.entries))
	for _, entry := range ws.entries {
		entries = append(entries, entry)
	}
	
	// Sort by Order field
	for i := 0; i < len(entries); i++ {
		for j := i + 1; j < len(entries); j++ {
			if entries[j].Order < entries[i].Order {
				entries[i], entries[j] = entries[j], entries[i]
			}
		}
	}
	
	return entries
}

// ValidateEntry checks if an entry's fingerprint matches its source content.
// This is a placeholder for actual ICC/source validation logic.
func (ws *WorkingSet) ValidateEntry(entry *WorkingSetEntry) error {
	if entry == nil {
		return fmt.Errorf("entry cannot be nil")
	}
	
	// Check if entry is marked as invalid
	if entry.Valid == ValidityInvalid {
		return fmt.Errorf("entry %s is marked invalid", entry.ID)
	}
	
	// Placeholder: actual validation would check ICC manifest or source file
	// For now, we just verify the fingerprint is non-empty (already checked in AddEntry)
	
	return nil
}

// ValidateAll validates all entries in the working set.
// Returns a map of entry IDs to validation errors.
func (ws *WorkingSet) ValidateAll() map[string]error {
	errors := make(map[string]error)
	
	for id, entry := range ws.entries {
		if err := ws.ValidateEntry(entry); err != nil {
			errors[id] = err
		}
	}
	
	return errors
}

// CheckConstraints verifies that all mandatory constraints are satisfied.
// Returns an error if any constraint is violated.
func (ws *WorkingSet) CheckConstraints() error {
	mandatoryCount := 0
	
	for _, entry := range ws.entries {
		if entry.Mandatory {
			mandatoryCount++
			
			// Mandatory entries must be valid
			if entry.Valid == ValidityInvalid {
				return fmt.Errorf("mandatory entry %s is invalid", entry.ID)
			}
		}
	}
	
	if mandatoryCount == 0 {
		return fmt.Errorf("working set has no mandatory entries")
	}
	
	return nil
}

// AggregateTokenCosts computes total token costs by category.
func (ws *WorkingSet) AggregateTokenCosts() map[ContextCategory]int {
	totals := make(map[ContextCategory]int)
	
	for _, entry := range ws.entries {
		totals[entry.Category] += entry.TokenCost
	}
	
	return totals
}

// GetMandatoryEntries returns all mandatory entries.
func (ws *WorkingSet) GetMandatoryEntries() []*WorkingSetEntry {
	mandatory := make([]*WorkingSetEntry, 0)
	
	for _, entry := range ws.entries {
		if entry.Mandatory {
			mandatory = append(mandatory, entry)
		}
	}
	
	return mandatory
}

// GetInvalidEntries returns all entries marked as invalid or stale.
func (ws *WorkingSet) GetInvalidEntries() []*WorkingSetEntry {
	invalid := make([]*WorkingSetEntry, 0)
	
	for _, entry := range ws.entries {
		if entry.Valid == ValidityInvalid || entry.Valid == ValidityStale {
			invalid = append(invalid, entry)
		}
	}
	
	return invalid
}

// ComputeFingerprint computes a SHA256 fingerprint for content.
// This is a utility function for creating entry fingerprints.
func ComputeFingerprint(content string) string {
	hash := sha256.Sum256([]byte(content))
	return hex.EncodeToString(hash[:])
}

// ComputeDependencyFingerprint computes a fingerprint from dependency information.
func ComputeDependencyFingerprint(dependencies []string) string {
	// Sort dependencies for deterministic hashing
	sorted := make([]string, len(dependencies))
	copy(sorted, dependencies)
	for i := 0; i < len(sorted); i++ {
		for j := i + 1; j < len(sorted); j++ {
			if sorted[j] < sorted[i] {
				sorted[i], sorted[j] = sorted[j], sorted[i]
			}
		}
	}
	
	// Concatenate and hash
	combined := ""
	for _, dep := range sorted {
		combined += dep + "\n"
	}
	
	return ComputeFingerprint(combined)
}
