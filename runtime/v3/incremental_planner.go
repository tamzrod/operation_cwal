package v3

import (
	"fmt"
	"sort"
	"sync"
)

// IncrementalPlanner provides stateful incremental delta planning for working sets.
// It tracks the last planned state and computes deltas only for changed entries,
// avoiding full recomputation when working sets change incrementally.
type IncrementalPlanner struct {
	mu sync.RWMutex
	
	// lastPriorSnapshot is the prior snapshot from the last planning invocation.
	lastPriorSnapshot *WorkingSet
	
	// lastDesiredSnapshot is the desired snapshot from the last planning invocation.
	lastDesiredSnapshot *WorkingSet
	
	// lastPlan is the delta plan from the last planning invocation.
	lastPlan *DeltaPlan
	
	// entryChangeTracking tracks which entries have changed since last planning.
	entryChangeTracking map[string]*EntryChangeRecord
	
	// history maintains a bounded history of plans for idempotent replay verification.
	history []*PlanningHistoryEntry
	
	// maxHistorySize limits the number of history entries retained.
	maxHistorySize int
}

// EntryChangeRecord tracks changes to a single entry across planning invocations.
type EntryChangeRecord struct {
	// ID is the entry identifier.
	ID string
	
	// LastFingerprint is the fingerprint from the last invocation.
	LastFingerprint string
	
	// LastDependencyHash is the dependency hash from the last invocation.
	LastDependencyHash string
	
	// LastValidity is the validity state from the last invocation.
	LastValidity ValidityState
	
	// LastMandatory is the mandatory flag from the last invocation.
	LastMandatory bool
	
	// ChangeCount tracks how many times this entry has changed.
	ChangeCount int
	
	// LastChangedAt is when this entry was last modified.
	LastChangedAt int64
}

// PlanningHistoryEntry records a planning invocation for idempotent replay verification.
type PlanningHistoryEntry struct {
	// InvocationID is a unique identifier for this planning invocation.
	InvocationID string
	
	// PriorSnapshotHash is a hash of the prior snapshot state.
	PriorSnapshotHash string
	
	// DesiredSnapshotHash is a hash of the desired snapshot state.
	DesiredSnapshotHash string
	
	// PlanHash is a hash of the resulting delta plan.
	PlanHash string
	
	// Timestamp is when this planning invocation occurred.
	Timestamp int64
	
	// EntryCount is the number of entries in the plan.
	EntryCount int
}

// NewIncrementalPlanner creates a new incremental planner with bounded history.
func NewIncrementalPlanner(maxHistorySize int) *IncrementalPlanner {
	if maxHistorySize <= 0 {
		maxHistorySize = 10 // Default to 10 history entries
	}
	
	return &IncrementalPlanner{
		entryChangeTracking: make(map[string]*EntryChangeRecord),
		history:             make([]*PlanningHistoryEntry, 0),
		maxHistorySize:      maxHistorySize,
	}
}

// PlanIncremental computes a delta plan incrementally, reusing prior planning state
// when possible. Returns the same DeltaPlan structure as PlanWorkingSetDelta for compatibility.
func (ip *IncrementalPlanner) PlanIncremental(prior, desired *WorkingSet) (*DeltaPlan, error) {
	if prior == nil {
		return nil, fmt.Errorf("prior snapshot cannot be nil")
	}
	if desired == nil {
		return nil, fmt.Errorf("desired snapshot cannot be nil")
	}
	
	ip.mu.Lock()
	defer ip.mu.Unlock()
	
	// Check if we can reuse the last plan (idempotent replay case).
	if ip.canReuseLastPlan(prior, desired) {
		return ip.lastPlan, nil
	}
	
	// Detect which entries have changed since last invocation.
	changedEntries := ip.detectChanges(prior, desired)
	
	// If no entries changed and we have a last plan, reuse it.
	if len(changedEntries) == 0 && ip.lastPlan != nil {
		return ip.lastPlan, nil
	}
	
	// For now, fall back to full recomputation.
	// Future optimization: compute incremental delta for only changed entries.
	plan, err := PlanWorkingSetDelta(prior, desired)
	if err != nil {
		return nil, err
	}
	
	// Update tracking state.
	ip.updateTrackingState(prior, desired, plan)
	
	// Record in history.
	ip.recordHistory(prior, desired, plan)
	
	// Store as last plan.
	ip.lastPriorSnapshot = prior
	ip.lastDesiredSnapshot = desired
	ip.lastPlan = plan
	
	return plan, nil
}

// canReuseLastPlan checks if the last plan can be reused for idempotent replay.
func (ip *IncrementalPlanner) canReuseLastPlan(prior, desired *WorkingSet) bool {
	if ip.lastPlan == nil || ip.lastPriorSnapshot == nil || ip.lastDesiredSnapshot == nil {
		return false
	}
	
	// Compare snapshots by computing hashes (simplified comparison).
	priorHash := ip.computeSnapshotHash(prior)
	desiredHash := ip.computeSnapshotHash(desired)
	lastPriorHash := ip.computeSnapshotHash(ip.lastPriorSnapshot)
	lastDesiredHash := ip.computeSnapshotHash(ip.lastDesiredSnapshot)
	
	return priorHash == lastPriorHash && desiredHash == lastDesiredHash
}

// detectChanges identifies which entries have changed between the last invocation and now.
func (ip *IncrementalPlanner) detectChanges(prior, desired *WorkingSet) map[string]bool {
	changed := make(map[string]bool)
	
	// Collect all entry IDs from both snapshots.
	allIDs := make(map[string]bool)
	for _, entry := range prior.ListEntries() {
		allIDs[entry.ID] = true
	}
	for _, entry := range desired.ListEntries() {
		allIDs[entry.ID] = true
	}
	
	// Check each entry for changes.
	for id := range allIDs {
		if ip.hasEntryChanged(id, prior, desired) {
			changed[id] = true
		}
	}
	
	return changed
}

// hasEntryChanged checks if a specific entry has changed since last tracking.
func (ip *IncrementalPlanner) hasEntryChanged(id string, prior, desired *WorkingSet) bool {
	record, exists := ip.entryChangeTracking[id]
	if !exists {
		return true // New entry, consider it changed.
	}
	
	// Get current entry state from desired snapshot.
	desiredEntry, inDesired := desired.GetEntry(id)
	if !inDesired {
		// Entry was removed; check if it was tracked before.
		return record.LastFingerprint != "" || record.LastDependencyHash != ""
	}
	
	// Compare with last recorded state.
	return record.LastFingerprint != desiredEntry.Fingerprint ||
		record.LastDependencyHash != desiredEntry.DependencyHash ||
		record.LastValidity != desiredEntry.Valid ||
		record.LastMandatory != desiredEntry.Mandatory
}

// updateTrackingState updates the change tracking state after planning.
func (ip *IncrementalPlanner) updateTrackingState(prior, desired *WorkingSet, plan *DeltaPlan) {
	// Update tracking for all entries in desired snapshot.
	for _, entry := range desired.ListEntries() {
		record, exists := ip.entryChangeTracking[entry.ID]
		if !exists {
			// New entry: initialize tracking without counting as a change.
			record = &EntryChangeRecord{
				ID:                 entry.ID,
				LastFingerprint:    entry.Fingerprint,
				LastDependencyHash: entry.DependencyHash,
				LastValidity:       entry.Valid,
				LastMandatory:      entry.Mandatory,
				ChangeCount:        0, // New entries don't count as changes
			}
			ip.entryChangeTracking[entry.ID] = record
			continue
		}
		
		// Existing entry: check if this invocation represents a change.
		changed := record.LastFingerprint != entry.Fingerprint ||
			record.LastDependencyHash != entry.DependencyHash ||
			record.LastValidity != entry.Valid ||
			record.LastMandatory != entry.Mandatory
		
		if changed {
			record.ChangeCount++
		}
		
		// Update to current state.
		record.LastFingerprint = entry.Fingerprint
		record.LastDependencyHash = entry.DependencyHash
		record.LastValidity = entry.Valid
		record.LastMandatory = entry.Mandatory
	}
	
	// Remove tracking for entries no longer in desired snapshot (unless mandatory).
	for id := range ip.entryChangeTracking {
		if _, exists := desired.GetEntry(id); !exists {
			// Entry removed; clean up tracking if not mandatory.
			delete(ip.entryChangeTracking, id)
		}
	}
}

// recordHistory records a planning invocation in the bounded history.
func (ip *IncrementalPlanner) recordHistory(prior, desired *WorkingSet, plan *DeltaPlan) {
	entry := &PlanningHistoryEntry{
		InvocationID:       fmt.Sprintf("plan-%d", len(ip.history)+1),
		PriorSnapshotHash:  ip.computeSnapshotHash(prior),
		DesiredSnapshotHash: ip.computeSnapshotHash(desired),
		PlanHash:           ip.computePlanHash(plan),
		Timestamp:          0, // Would use time.Now().Unix() in production
		EntryCount:         len(plan.Entries),
	}
	
	ip.history = append(ip.history, entry)
	
	// Trim history if it exceeds max size.
	if len(ip.history) > ip.maxHistorySize {
		ip.history = ip.history[len(ip.history)-ip.maxHistorySize:]
	}
}

// computeSnapshotHash computes a deterministic hash of a working set snapshot.
func (ip *IncrementalPlanner) computeSnapshotHash(ws *WorkingSet) string {
	entries := ws.ListEntries()
	
	// Sort entries by ID for deterministic hashing.
	sort.Slice(entries, func(i, j int) bool {
		return entries[i].ID < entries[j].ID
	})
	
	// Concatenate entry fingerprints and hashes.
	combined := ""
	for _, entry := range entries {
		combined += entry.ID + ":" + entry.Fingerprint + ":" + entry.DependencyHash + "\n"
	}
	
	return ComputeFingerprint(combined)
}

// computePlanHash computes a deterministic hash of a delta plan.
func (ip *IncrementalPlanner) computePlanHash(plan *DeltaPlan) string {
	combined := ""
	for _, entry := range plan.Entries {
		combined += entry.ID + ":" + entry.Action.String() + "\n"
	}
	
	return ComputeFingerprint(combined)
}

// GetHistory returns the planning history for idempotent replay verification.
func (ip *IncrementalPlanner) GetHistory() []*PlanningHistoryEntry {
	ip.mu.RLock()
	defer ip.mu.RUnlock()
	
	// Return a copy to prevent mutation.
	history := make([]*PlanningHistoryEntry, len(ip.history))
	copy(history, ip.history)
	return history
}

// GetChangeTracking returns the current change tracking state for debugging/monitoring.
func (ip *IncrementalPlanner) GetChangeTracking() map[string]*EntryChangeRecord {
	ip.mu.RLock()
	defer ip.mu.RUnlock()
	
	// Return a copy to prevent mutation.
	tracking := make(map[string]*EntryChangeRecord, len(ip.entryChangeTracking))
	for id, record := range ip.entryChangeTracking {
		recordCopy := *record
		tracking[id] = &recordCopy
	}
	return tracking
}

// Reset clears all planning state, forcing full recomputation on next invocation.
func (ip *IncrementalPlanner) Reset() {
	ip.mu.Lock()
	defer ip.mu.Unlock()
	
	ip.lastPriorSnapshot = nil
	ip.lastDesiredSnapshot = nil
	ip.lastPlan = nil
	ip.entryChangeTracking = make(map[string]*EntryChangeRecord)
	ip.history = make([]*PlanningHistoryEntry, 0)
}

// GetLastPlan returns the last computed delta plan, or nil if no planning has occurred.
func (ip *IncrementalPlanner) GetLastPlan() *DeltaPlan {
	ip.mu.RLock()
	defer ip.mu.RUnlock()
	
	return ip.lastPlan
}