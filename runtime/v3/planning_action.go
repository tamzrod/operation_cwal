package v3

import (
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"sort"
	"time"
)

// Planning-action persistence (MT04). When eligible-task selection is exhausted,
// the production path persists a bounded planning action or an explicit blocker
// in the existing .cwal store anchored at the repository root — no second
// authority store. Fresh processes reload the record unchanged while the
// validated state identity and the exclusion evidence still match, so repeated
// restarts cannot oscillate between queued objectives or silently drop the
// exhaustion reason.

const (
	// PlanningActionKindPlanning marks a bounded planning action: nothing is
	// queued to execute, so promotion of a concrete task record is required.
	PlanningActionKindPlanning = "PLANNING_ACTION"
	// PlanningActionKindBlocker marks an explicit blocker: queued objectives
	// exist but none is eligible, with the concrete blockers recorded.
	PlanningActionKindBlocker = "BLOCKER"
)

// PlanningActionRecord is a bounded planning action or explicit blocker derived
// from validated state and concrete task records when selection is exhausted.
type PlanningActionRecord struct {
	// Kind distinguishes a bounded planning action from an explicit blocker.
	Kind string `json:"kind"`

	// Identity binds the record to the validated state it was derived from.
	PackageID   string `json:"package_id"`
	CurrentTask string `json:"current_task"`

	// Reason is the bounded explanation of the exhaustion.
	Reason string `json:"reason"`

	// Excluded lists each queued objective that was excluded from selection,
	// with the concrete blockers found during eligibility evaluation. Sorted by
	// task identifier so derivation is deterministic.
	Excluded []ExcludedObjective `json:"excluded,omitempty"`

	// CreatedAt is fixed at first persistence; reloads preserve it unchanged.
	CreatedAt time.Time `json:"created_at"`
}

// ExcludedObjective records one queued objective excluded from selection and
// the concrete blockers that excluded it.
type ExcludedObjective struct {
	TaskID   string   `json:"task_id"`
	Blockers []string `json:"blockers"`
}

// planningActionPath returns the durable planning-action record path anchored
// at the repository root inside the existing .cwal store.
func planningActionPath(repoRoot string) string {
	return filepath.Join(repoRoot, ".cwal", "planning-action.json")
}

// LoadPlanningActionRecord reloads the persisted planning action unchanged.
// A missing record is (nil, nil): exhaustion has not been recorded yet.
func LoadPlanningActionRecord(repoRoot string) (*PlanningActionRecord, error) {
	path := planningActionPath(repoRoot)
	content, err := os.ReadFile(path)
	if err != nil {
		if os.IsNotExist(err) {
			return nil, nil
		}
		return nil, fmt.Errorf("failed to read planning action record %s: %w", path, err)
	}

	var record PlanningActionRecord
	if err := json.Unmarshal(content, &record); err != nil {
		return nil, fmt.Errorf("malformed planning action record %s: %w", path, err)
	}
	return &record, nil
}

// PersistPlanningActionRecord atomically writes the record into the .cwal store
// anchored at the repository root. The temporary file is renamed into place so
// a crash cannot leave a partially written record behind.
func PersistPlanningActionRecord(repoRoot string, record *PlanningActionRecord) error {
	if record == nil {
		return fmt.Errorf("planning action record is nil")
	}

	path := planningActionPath(repoRoot)
	dir := filepath.Dir(path)
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return fmt.Errorf("failed to create planning action store %s: %w", dir, err)
	}

	content, err := json.MarshalIndent(record, "", "  ")
	if err != nil {
		return fmt.Errorf("failed to encode planning action record: %w", err)
	}
	content = append(content, '\n')

	tmpPath := path + ".tmp"
	if err := os.WriteFile(tmpPath, content, 0o644); err != nil {
		return fmt.Errorf("failed to write temporary planning action record %s: %w", tmpPath, err)
	}
	if err := os.Rename(tmpPath, path); err != nil {
		os.Remove(tmpPath)
		return fmt.Errorf("failed to commit planning action record %s: %w", path, err)
	}
	return nil
}

// ResolveNextTaskAndPlanningAction performs MT03 eligible-task selection and,
// when selection is exhausted, persists a bounded planning action or explicit
// blocker and reloads it unchanged on subsequent calls while the validated
// state identity and exclusion evidence still match. Selection errors fail
// closed: an unvalidated next identity is never dispatched.
func ResolveNextTaskAndPlanningAction(selector *EligibleTaskSelector, state *PackageState) (string, *PlanningActionRecord, error) {
	if selector == nil {
		return "", nil, fmt.Errorf("eligible task selector is nil")
	}
	if state == nil {
		return "", nil, fmt.Errorf("package state is nil")
	}

	nextTask, err := selector.SelectNextEligible(state)
	if err != nil {
		return "", nil, err
	}
	if nextTask != "" {
		return nextTask, nil, nil
	}

	record, err := resolveExhaustedPlanningAction(selector, state)
	if err != nil {
		return "", nil, err
	}
	return "", record, nil
}

// resolveExhaustedPlanningAction derives the exhaustion record from validated
// state and concrete records, then reloads an unchanged existing record or
// persists the newly derived one.
func resolveExhaustedPlanningAction(selector *EligibleTaskSelector, state *PackageState) (*PlanningActionRecord, error) {
	derived, err := derivePlanningAction(selector, state)
	if err != nil {
		return nil, err
	}

	existing, err := LoadPlanningActionRecord(selector.RepositoryRoot)
	if err != nil {
		return nil, err
	}
	if existing != nil && planningActionMatches(existing, derived) {
		// Reload unchanged: identity and exclusion evidence still match.
		return existing, nil
	}

	if err := PersistPlanningActionRecord(selector.RepositoryRoot, derived); err != nil {
		return nil, err
	}
	return derived, nil
}

// derivePlanningAction builds the exhaustion record from the queued objectives
// and their concrete eligibility blockers. Derivation is deterministic: the
// excluded list is sorted by task identifier and blockers keep the stable
// order produced by CheckEligibility.
func derivePlanningAction(selector *EligibleTaskSelector, state *PackageState) (*PlanningActionRecord, error) {
	record := &PlanningActionRecord{
		Kind:        PlanningActionKindBlocker,
		PackageID:   state.PackageID,
		CurrentTask: state.CurrentTask,
		CreatedAt:   time.Now().UTC(),
	}

	seen := make(map[string]bool, len(selector.QueuedObjectives))
	excluded := make([]ExcludedObjective, 0)
	candidateCount := 0

	for _, taskID := range selector.QueuedObjectives {
		if taskID == state.CurrentTask || seen[taskID] || !isValidTaskIdentifier(taskID) {
			continue
		}
		seen[taskID] = true
		candidateCount++

		eligibility, err := selector.CheckEligibility(state, taskID)
		if err != nil {
			return nil, err
		}
		excluded = append(excluded, ExcludedObjective{
			TaskID:   taskID,
			Blockers: append([]string(nil), eligibility.Blockers...),
		})
	}

	sort.Slice(excluded, func(i, j int) bool { return excluded[i].TaskID < excluded[j].TaskID })
	record.Excluded = excluded

	if len(selector.QueuedObjectives) == 0 {
		record.Kind = PlanningActionKindPlanning
		record.Reason = "no queued objectives; promote a concrete task record before execution"
	} else if candidateCount == 0 {
		record.Kind = PlanningActionKindBlocker
		record.Reason = "no queued objective beyond CURRENT is an executable candidate; promote or unblock a concrete task record"
	} else {
		record.Kind = PlanningActionKindBlocker
		record.Reason = fmt.Sprintf("no eligible next task: %d queued objective(s) excluded", len(excluded))
	}

	return record, nil
}

// planningActionMatches reports whether an existing record carries the same
// identity and exclusion evidence as a newly derived one. CreatedAt is not
// compared: reloads preserve the original timestamp unchanged.
func planningActionMatches(existing, derived *PlanningActionRecord) bool {
	if existing.Kind != derived.Kind ||
		existing.PackageID != derived.PackageID ||
		existing.CurrentTask != derived.CurrentTask ||
		existing.Reason != derived.Reason {
		return false
	}
	if len(existing.Excluded) != len(derived.Excluded) {
		return false
	}
	for i := range existing.Excluded {
		if existing.Excluded[i].TaskID != derived.Excluded[i].TaskID {
			return false
		}
		if len(existing.Excluded[i].Blockers) != len(derived.Excluded[i].Blockers) {
			return false
		}
		for j := range existing.Excluded[i].Blockers {
			if existing.Excluded[i].Blockers[j] != derived.Excluded[i].Blockers[j] {
				return false
			}
		}
	}
	return true
}