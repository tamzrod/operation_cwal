package v3

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// U12 binds one prepared eligible action across selection and resolution: the
// frozen identity is revalidated before the replay key is consumed, a
// mismatched revalidation never advances or substitutes a new winner, and the
// original exhaustion path is preserved. These controls complement the frozen
// MT06 completion-resolution tests without modifying them.

// TestU12BoundSuccessorStableEligibleID proves the positive control: a
// prepared eligible action that still matches current selection dispatches
// exactly the frozen identity, and replay stops explicitly.
func TestU12BoundSuccessorStableEligibleID(t *testing.T) {
	root := t.TempDir()
	mt04WriteTaskRecord(t, root, "CURRENT-TASK", "# Current\nStatus: IN_PROGRESS\nPackage: V3-P001\n")
	mt04WriteTaskRecord(t, root, "NEXT-TASK", "# Next\nStatus: PROMOTED\nPackage: V3-P001\nPriority: 1\n")

	c := mt06AdvancingController(t, root)
	key, err := c.TransitionKey()
	if err != nil {
		t.Fatalf("transition key: %v", err)
	}

	binding := newMT05Binding()
	successor, err := c.ResolveVerifiedPublicationForPrepared(key, binding, "NEXT-TASK")
	if err != nil {
		t.Fatalf("resolve verified publication: %v", err)
	}
	if !successor.Decision.Advance || successor.Decision.Stop {
		t.Fatalf("matching prepared action must dispatch exactly once, got %+v", successor.Decision)
	}
	if successor.NextTask != "NEXT-TASK" {
		t.Fatalf("successor = %q, want the frozen eligible identity NEXT-TASK", successor.NextTask)
	}
	if successor.PlanningAction != nil {
		t.Fatalf("eligible selection must not persist a planning action, got %+v", successor.PlanningAction)
	}

	replay, err := c.ResolveVerifiedPublicationForPrepared(key, binding, "NEXT-TASK")
	if err != nil {
		t.Fatalf("replay resolve: %v", err)
	}
	if replay.Decision.Advance {
		t.Fatalf("replay must not re-dispatch, got %+v", replay.Decision)
	}
}

// TestU12BoundSuccessorMismatchedRevalidationCannotAdvance proves the U12
// binding control: a prepared action that no longer matches current selection
// stops explicitly before the replay key is consumed, never substitutes the
// new winner and persists nothing; the corrected request then advances exactly
// once with the same key.
func TestU12BoundSuccessorMismatchedRevalidationCannotAdvance(t *testing.T) {
	root := t.TempDir()
	mt04WriteTaskRecord(t, root, "CURRENT-TASK", "# Current\nStatus: IN_PROGRESS\nPackage: V3-P001\n")
	mt04WriteTaskRecord(t, root, "NEXT-TASK", "# Next\nStatus: PROMOTED\nPackage: V3-P001\nPriority: 1\n")
	mt04WriteTaskRecord(t, root, "OTHER-TASK", "# Other\nStatus: PROMOTED\nPackage: V3-P001\nPriority: 2\n")

	c := mt06AdvancingController(t, root)
	c.SetQueuedObjectives([]string{"NEXT-TASK", "OTHER-TASK"})
	key, err := c.TransitionKey()
	if err != nil {
		t.Fatalf("transition key: %v", err)
	}

	binding := newMT05Binding()
	mismatched, err := c.ResolveVerifiedPublicationForPrepared(key, binding, "OTHER-TASK")
	if err != nil {
		t.Fatalf("resolve verified publication: %v", err)
	}
	if mismatched.Decision.Advance || !strings.Contains(mismatched.Decision.Reason, "refusing to substitute") {
		t.Fatalf("mismatched revalidation must stop with a substitution refusal, got %+v", mismatched.Decision)
	}
	if mismatched.NextTask != "" || mismatched.PlanningAction != nil {
		t.Fatalf("mismatched revalidation must not prepare a successor, got next=%q action=%+v", mismatched.NextTask, mismatched.PlanningAction)
	}
	if _, err := os.Stat(filepath.Join(root, ".cwal", "planning-action.json")); !os.IsNotExist(err) {
		t.Fatalf("mismatched revalidation must not persist a planning action (stat err=%v)", err)
	}

	// Corrected request with the same key: the prepared identity now matches
	// selection. The replay key was never consumed, so this advances exactly once.
	corrected, err := c.ResolveVerifiedPublicationForPrepared(key, binding, "NEXT-TASK")
	if err != nil {
		t.Fatalf("corrected resolve: %v", err)
	}
	if !corrected.Decision.Advance || corrected.NextTask != "NEXT-TASK" {
		t.Fatalf("corrected request must advance exactly once with the frozen successor, got %+v", corrected)
	}

	replay, err := c.ResolveVerifiedPublicationForPrepared(key, binding, "NEXT-TASK")
	if err != nil {
		t.Fatalf("replay resolve: %v", err)
	}
	if replay.Decision.Advance {
		t.Fatalf("replay must not re-dispatch, got %+v", replay.Decision)
	}
}

// TestU12BoundSuccessorExhaustionPreservesPlanningAction proves the original
// exhaustion path is preserved through the bound API: an empty prepared task
// with exhausted selection persists exactly one bounded planning action, and
// a fresh controller reloads it unchanged.
func TestU12BoundSuccessorExhaustionPreservesPlanningAction(t *testing.T) {
	root := t.TempDir()
	mt04WriteTaskRecord(t, root, "CURRENT-TASK", "# Current\nStatus: IN_PROGRESS\nPackage: V3-P001\n")
	mt04WriteTaskRecord(t, root, "BLOCKED-TASK", "# Blocked\nStatus: BLOCKED\nPackage: V3-P001\n")

	c := mt06AdvancingController(t, root)
	c.SetQueuedObjectives([]string{"BLOCKED-TASK"})
	key, err := c.TransitionKey()
	if err != nil {
		t.Fatalf("transition key: %v", err)
	}

	successor, err := c.ResolveVerifiedPublicationForPrepared(key, newMT05Binding(), "")
	if err != nil {
		t.Fatalf("resolve verified publication: %v", err)
	}
	if !successor.Decision.Advance {
		t.Fatalf("verified publication must dispatch the exhaustion successor, got %+v", successor.Decision)
	}
	if successor.NextTask != "" {
		t.Fatalf("blocked task must never dispatch, got %q", successor.NextTask)
	}
	if successor.PlanningAction == nil || successor.PlanningAction.Kind != PlanningActionKindBlocker {
		t.Fatalf("expected persisted BLOCKER record, got %+v", successor.PlanningAction)
	}

	// A fresh controller reloads the same record unchanged.
	fresh := mt06AdvancingController(t, root)
	fresh.SetQueuedObjectives([]string{"BLOCKED-TASK"})
	replayKey, err := fresh.TransitionKey()
	if err != nil {
		t.Fatalf("fresh transition key: %v", err)
	}
	freshSuccessor, err := fresh.ResolveVerifiedPublicationForPrepared(replayKey, newMT05Binding(), "")
	if err != nil {
		t.Fatalf("fresh resolve: %v", err)
	}
	if freshSuccessor.PlanningAction == nil || !freshSuccessor.PlanningAction.CreatedAt.Equal(successor.PlanningAction.CreatedAt) {
		t.Fatalf("fresh controller lost or regenerated the exhaustion record: %+v vs %+v",
			freshSuccessor.PlanningAction, successor.PlanningAction)
	}
}

// TestU12BoundSuccessorSelectionFailureKeepsKeyUsable proves the bound API
// preserves MT05 corrected-request semantics: an unanchored root stops before
// the replay key is consumed even with a prepared action, and the corrected
// request advances exactly once.
func TestU12BoundSuccessorSelectionFailureKeepsKeyUsable(t *testing.T) {
	root := t.TempDir()
	mt04WriteTaskRecord(t, root, "CURRENT-TASK", "# Current\nStatus: IN_PROGRESS\nPackage: V3-P001\n")
	mt04WriteTaskRecord(t, root, "NEXT-TASK", "# Next\nStatus: PROMOTED\nPackage: V3-P001\nPriority: 1\n")

	c := mt06AdvancingController(t, root)
	// Un-anchor the root: candidates exist but records cannot be validated.
	c.SetRepositoryRoot("")
	key, err := c.TransitionKey()
	if err != nil {
		t.Fatalf("transition key: %v", err)
	}

	binding := newMT05Binding()
	unanchored, err := c.ResolveVerifiedPublicationForPrepared(key, binding, "NEXT-TASK")
	if err != nil {
		t.Fatalf("resolve verified publication: %v", err)
	}
	if unanchored.Decision.Advance || !strings.Contains(unanchored.Decision.Reason, "repository root not anchored") {
		t.Fatalf("unanchored root must stop with a concrete reason, got %+v", unanchored.Decision)
	}

	// Corrected request: anchor the root and retry with the same evidence. The
	// replay key was never consumed, so this advances exactly once.
	c.SetRepositoryRoot(root)
	successor, err := c.ResolveVerifiedPublicationForPrepared(key, binding, "NEXT-TASK")
	if err != nil {
		t.Fatalf("corrected resolve: %v", err)
	}
	if !successor.Decision.Advance || successor.NextTask != "NEXT-TASK" {
		t.Fatalf("corrected request must advance exactly once with the frozen successor, got %+v", successor)
	}

	replay, err := c.ResolveVerifiedPublicationForPrepared(key, binding, "NEXT-TASK")
	if err != nil {
		t.Fatalf("replay resolve: %v", err)
	}
	if replay.Decision.Advance {
		t.Fatalf("replay must not re-dispatch, got %+v", replay.Decision)
	}
}