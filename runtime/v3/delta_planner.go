package v3

import (
	"fmt"
	"sort"
)

// DeltaAction represents the action to take for a working-set entry during reconciliation.
type DeltaAction int

const (
	// DeltaAdd indicates the entry exists in desired but not in prior snapshot.
	DeltaAdd DeltaAction = iota
	
	// DeltaRemove indicates the entry exists in prior but not in desired snapshot.
	DeltaRemove
	
	// DeltaRetain indicates the entry exists in both snapshots with identical content and validity.
	DeltaRetain
	
	// DeltaReplace indicates the entry exists in both snapshots but content has changed.
	DeltaReplace
	
	// DeltaRevalidate indicates the entry exists in both snapshots with same content
	// but dependency fingerprint or validity state requires revalidation.
	DeltaRevalidate
	
	// DeltaUnresolved indicates ambiguous state that cannot be safely resolved
	// (e.g., mandatory entry removal requested, uncertain validity).
	DeltaUnresolved
)

// String returns a human-readable representation of the delta action.
func (a DeltaAction) String() string {
	switch a {
	case DeltaAdd:
		return "ADD"
	case DeltaRemove:
		return "REMOVE"
	case DeltaRetain:
		return "RETAIN"
	case DeltaReplace:
		return "REPLACE"
	case DeltaRevalidate:
		return "REVALIDATE"
	case DeltaUnresolved:
		return "UNRESOLVED"
	default:
		return "UNKNOWN"
	}
}

// DeltaEntry represents a single entry in the delta plan with its action and metadata.
type DeltaEntry struct {
	// ID is the stable identifier of the working-set entry.
	ID string
	
	// Action is the delta action to perform.
	Action DeltaAction
	
	// PriorEntry is the entry from the prior snapshot (nil for ADD).
	PriorEntry *WorkingSetEntry
	
	// DesiredEntry is the entry from the desired snapshot (nil for REMOVE).
	DesiredEntry *WorkingSetEntry
	
	// Reason explains why this action was chosen.
	Reason string
	
	// Unresolved indicates whether this entry requires manual resolution.
	Unresolved bool
}

// DeltaPlan represents the complete reconciliation plan between two working-set snapshots.
type DeltaPlan struct {
	// Entries contains all delta entries in deterministic order (sorted by ID).
	Entries []*DeltaEntry
	
	// Summary provides aggregate counts by action type.
	Summary map[DeltaAction]int
	
	// HasUnresolved indicates whether any entry requires manual resolution.
	HasUnresolved bool
	
	// UnresolvedCount is the number of entries requiring manual resolution.
	UnresolvedCount int
}

// PlanWorkingSetDelta computes a deterministic delta plan between prior and desired working-set snapshots.
// This is a pure function that does not mutate input snapshots or produce aliasing.
// Returns an error if either snapshot is nil or contains invalid entries.
func PlanWorkingSetDelta(prior, desired *WorkingSet) (*DeltaPlan, error) {
	if prior == nil {
		return nil, fmt.Errorf("prior snapshot cannot be nil")
	}
	if desired == nil {
		return nil, fmt.Errorf("desired snapshot cannot be nil")
	}
	
	// Extract entries from both snapshots into maps for efficient lookup.
	priorEntries := extractEntries(prior)
	desiredEntries := extractEntries(desired)
	
	// Collect all unique IDs from both snapshots.
	allIDs := collectUniqueIDs(priorEntries, desiredEntries)
	
	// Sort IDs for deterministic ordering.
	sort.Strings(allIDs)
	
	plan := &DeltaPlan{
		Entries: make([]*DeltaEntry, 0, len(allIDs)),
		Summary: make(map[DeltaAction]int),
	}
	
	// Process each ID in deterministic order.
	for _, id := range allIDs {
		priorEntry, inPrior := priorEntries[id]
		desiredEntry, inDesired := desiredEntries[id]
		
		deltaEntry := classifyEntry(id, priorEntry, inPrior, desiredEntry, inDesired)
		
		plan.Entries = append(plan.Entries, deltaEntry)
		plan.Summary[deltaEntry.Action]++
		
		if deltaEntry.Unresolved {
			plan.HasUnresolved = true
			plan.UnresolvedCount++
		}
	}
	
	return plan, nil
}

// extractEntries converts a WorkingSet into a map of ID to entry.
// Returns a copy to prevent mutation of the original snapshot.
func extractEntries(ws *WorkingSet) map[string]*WorkingSetEntry {
	entries := make(map[string]*WorkingSetEntry)
	
	for _, entry := range ws.ListEntries() {
		// Create a copy to prevent aliasing.
		entryCopy := *entry
		entries[entry.ID] = &entryCopy
	}
	
	return entries
}

// collectUniqueIDs returns all unique IDs from both entry maps.
func collectUniqueIDs(prior, desired map[string]*WorkingSetEntry) []string {
	idSet := make(map[string]bool)
	ids := make([]string, 0, len(prior)+len(desired))
	
	for id := range prior {
		if !idSet[id] {
			idSet[id] = true
			ids = append(ids, id)
		}
	}
	
	for id := range desired {
		if !idSet[id] {
			idSet[id] = true
			ids = append(ids, id)
		}
	}
	
	return ids
}

// classifyEntry determines the delta action for a single entry based on its presence
// and content in prior and desired snapshots.
func classifyEntry(id string, priorEntry *WorkingSetEntry, inPrior bool, desiredEntry *WorkingSetEntry, inDesired bool) *DeltaEntry {
	delta := &DeltaEntry{
		ID: id,
	}
	
	// Case 1: Entry exists only in desired snapshot → ADD
	if !inPrior && inDesired {
		delta.Action = DeltaAdd
		delta.DesiredEntry = desiredEntry
		delta.Reason = "entry exists in desired but not in prior"
		return delta
	}
	
	// Case 2: Entry exists only in prior snapshot → REMOVE or UNRESOLVED if mandatory
	if inPrior && !inDesired {
		if priorEntry.Mandatory {
			delta.Action = DeltaUnresolved
			delta.PriorEntry = priorEntry
			delta.Unresolved = true
			delta.Reason = "cannot remove mandatory entry; requires manual resolution"
			return delta
		}
		
		delta.Action = DeltaRemove
		delta.PriorEntry = priorEntry
		delta.Reason = "entry exists in prior but not in desired"
		return delta
	}
	
	// Case 3: Entry exists in both snapshots → RETAIN, REPLACE, or REVALIDATE
	delta.PriorEntry = priorEntry
	delta.DesiredEntry = desiredEntry
	
	// Check for content change (fingerprint difference).
	contentChanged := priorEntry.Fingerprint != desiredEntry.Fingerprint
	
	// Check for dependency fingerprint change.
	dependencyChanged := priorEntry.DependencyHash != desiredEntry.DependencyHash
	
	// Check for validity state change or uncertainty.
	validityChanged := priorEntry.Valid != desiredEntry.Valid
	validityUncertain := desiredEntry.Valid == ValidityUnknown || desiredEntry.Valid == ValidityStale
	
	// Check for mandatory constraint downgrade.
	mandatoryDowngrade := priorEntry.Mandatory && !desiredEntry.Mandatory
	
	if contentChanged {
		// Content has changed → REPLACE
		delta.Action = DeltaReplace
		
		// If mandatory entry is being replaced with non-mandatory, that's unresolved.
		if mandatoryDowngrade {
			delta.Action = DeltaUnresolved
			delta.Unresolved = true
			delta.Reason = "mandatory entry would be downgraded to non-mandatory; requires manual resolution"
			return delta
		}
		
		// If mandatory entry has uncertain validity in desired state, mark as unresolved.
		if priorEntry.Mandatory && validityUncertain {
			delta.Action = DeltaUnresolved
			delta.Unresolved = true
			delta.Reason = fmt.Sprintf("mandatory entry content changed but desired validity is uncertain (%s); requires manual resolution", 
				validityStateString(desiredEntry.Valid))
			return delta
		}
		
		delta.Reason = "entry content fingerprint changed"
		return delta
	}
	
	// Content unchanged; check for dependency or validity changes.
	if dependencyChanged {
		delta.Action = DeltaRevalidate
		
		// If mandatory entry has uncertain validity, mark as unresolved.
		if priorEntry.Mandatory && validityUncertain {
			delta.Action = DeltaUnresolved
			delta.Unresolved = true
			delta.Reason = "mandatory entry with changed dependencies and uncertain validity; requires manual resolution"
			return delta
		}
		
		delta.Reason = "entry dependency fingerprint changed"
		return delta
	}
	
	if validityChanged {
		delta.Action = DeltaRevalidate
		
		// If mandatory entry becomes invalid, mark as unresolved.
		if priorEntry.Mandatory && desiredEntry.Valid == ValidityInvalid {
			delta.Action = DeltaUnresolved
			delta.Unresolved = true
			delta.Reason = "mandatory entry would become invalid; requires manual resolution"
			return delta
		}
		
		// If mandatory entry has uncertain validity, mark as unresolved.
		if priorEntry.Mandatory && validityUncertain {
			delta.Action = DeltaUnresolved
			delta.Unresolved = true
			delta.Reason = fmt.Sprintf("mandatory entry validity changed to uncertain state (%s); requires manual resolution", 
				validityStateString(desiredEntry.Valid))
			return delta
		}
		
		delta.Reason = "entry validity state changed"
		return delta
	}
	
	// Check for mandatory constraint upgrade (non-mandatory → mandatory).
	// This is allowed but should be noted.
	if !priorEntry.Mandatory && desiredEntry.Mandatory {
		delta.Action = DeltaRetain
		delta.Reason = "entry unchanged; mandatory constraint upgraded"
		return delta
	}
	
	// No changes detected → RETAIN
	delta.Action = DeltaRetain
	delta.Reason = "entry unchanged in both snapshots"
	return delta
}

// validityStateString returns a human-readable representation of a validity state.
func validityStateString(state ValidityState) string {
	switch state {
	case ValidityUnknown:
		return "UNKNOWN"
	case ValidityValid:
		return "VALID"
	case ValidityInvalid:
		return "INVALID"
	case ValidityStale:
		return "STALE"
	default:
		return "UNRECOGNIZED"
	}
}

// GetEntriesByAction returns all delta entries with the specified action.
func (p *DeltaPlan) GetEntriesByAction(action DeltaAction) []*DeltaEntry {
	entries := make([]*DeltaEntry, 0)
	
	for _, entry := range p.Entries {
		if entry.Action == action {
			entries = append(entries, entry)
		}
	}
	
	return entries
}

// GetUnresolvedEntries returns all delta entries that require manual resolution.
func (p *DeltaPlan) GetUnresolvedEntries() []*DeltaEntry {
	entries := make([]*DeltaEntry, 0)
	
	for _, entry := range p.Entries {
		if entry.Unresolved {
			entries = append(entries, entry)
		}
	}
	
	return entries
}

// String returns a human-readable summary of the delta plan.
func (p *DeltaPlan) String() string {
	result := "Delta Plan Summary:\n"
	
	actions := []DeltaAction{DeltaAdd, DeltaRemove, DeltaRetain, DeltaReplace, DeltaRevalidate, DeltaUnresolved}
	for _, action := range actions {
		count := p.Summary[action]
		if count > 0 {
			result += fmt.Sprintf("  %s: %d\n", action.String(), count)
		}
	}
	
	if p.HasUnresolved {
		result += fmt.Sprintf("\nWARNING: %d entries require manual resolution\n", p.UnresolvedCount)
	}
	
	return result
}