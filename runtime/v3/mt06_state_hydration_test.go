package v3

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// MT06 — Hydrate controller from authoritative state and wire MT05 into CLI
// verification and MT04 advancement. These tests exercise the hydration
// contract and the completion resolution: non-default checkpoint, package and
// CURRENT are carried through verify, exactly one coherent successor is
// prepared only on verified publication, and default checkpoint substitution,
// stale state, failed evidence and unanchored roots never dispatch.

const mt06TestState = `# Test State
Package ID: V3-P001
Execution: ARMED_AUTONOMOUS
Checkpoint: 144

## CURRENT
Task: CURRENT-TASK
Status: IN_PROGRESS
Package: V3-P001

## Queued objectives
- NEXT-TASK Higher priority queued objective
`

// mt06AdvancingController returns a controller hydrated from authoritative
// state and advanced to the VERIFY lifecycle state, with the repository root
// anchored at root and the queued objectives loaded.
func mt06AdvancingController(t *testing.T, root string) *Controller {
	t.Helper()

	c := NewController("V3-P001")
	if err := c.Reconcile(); err != nil {
		t.Fatalf("reconcile: %v", err)
	}
	c.SetAuthority(AuthorityArmedAutonomous)
	if _, err := HydrateControllerFromState(c, mt06TestState); err != nil {
		t.Fatalf("hydrate: %v", err)
	}
	if err := c.LoadCurrent("CURRENT-TASK"); err != nil {
		t.Fatalf("load current: %v", err)
	}
	if err := c.CheckAuthority(AuthorityArmedAutonomous); err != nil {
		t.Fatalf("check authority: %v", err)
	}
	if err := c.ExecuteMicrotask(); err != nil {
		t.Fatalf("execute microtask: %v", err)
	}
	if err := c.Verify(); err != nil {
		t.Fatalf("verify transition: %v", err)
	}
	c.SetRepositoryRoot(root)
	c.SetQueuedObjectives([]string{"NEXT-TASK"})
	return c
}

// TestMT06HydrationCarriesAuthoritativeIdentity proves hydration carries the
// non-default checkpoint, package and CURRENT through the controller, and the
// transition key derives from the hydrated identity.
func TestMT06HydrationCarriesAuthoritativeIdentity(t *testing.T) {
	c := NewController("V3-P001")

	snapshot, err := HydrateControllerFromState(c, mt06TestState)
	if err != nil {
		t.Fatalf("hydrate: %v", err)
	}
	if snapshot.Checkpoint != 144 || snapshot.CurrentTask != "CURRENT-TASK" || snapshot.Authority != AuthorityArmedAutonomous {
		t.Fatalf("snapshot identity wrong: %+v", snapshot)
	}
	if c.State().Checkpoint != 144 {
		t.Fatalf("controller checkpoint not carried: got %d, want 144", c.State().Checkpoint)
	}

	key, err := c.TransitionKey()
	if err != nil {
		t.Fatalf("transition key: %v", err)
	}
	if key != "CP144/CURRENT-TASK" {
		t.Fatalf("transition key = %q, want CP144/CURRENT-TASK", key)
	}
}

// TestMT06HydrationRejectsDefaultCheckpointSubstitution is the core negative
// control: a controller that was never hydrated can never derive a transition
// key, and authoritative state without a valid checkpoint is an explicit error
// rather than a silent default.
func TestMT06HydrationRejectsDefaultCheckpointSubstitution(t *testing.T) {
	// Never-hydrated controller: default substitution rejected even after the
	// live counter was incremented by publication bookkeeping.
	c := NewController("V3-P001")
	c.SetAuthority(AuthorityArmedAutonomous)
	if err := c.LoadCurrent("CURRENT-TASK"); err != nil {
		t.Fatalf("load current: %v", err)
	}
	if _, err := c.TransitionKey(); err == nil || !strings.Contains(err.Error(), "default checkpoint substitution rejected") {
		t.Fatalf("never-hydrated controller must reject default checkpoint substitution, got %v", err)
	}

	cases := []struct {
		name    string
		content string
	}{
		{"missing checkpoint", strings.Replace(mt06TestState, "Checkpoint: 144\n", "", 1)},
		{"zero checkpoint", strings.Replace(mt06TestState, "Checkpoint: 144", "Checkpoint: 0", 1)},
		{"malformed checkpoint", strings.Replace(mt06TestState, "Checkpoint: 144", "Checkpoint: fourteen", 1)},
	}
	for _, tc := range cases {
		fresh := NewController("V3-P001")
		_, err := HydrateControllerFromState(fresh, tc.content)
		if err == nil {
			t.Errorf("%s: hydration must fail closed, got nil", tc.name)
			continue
		}
		if !strings.Contains(err.Error(), "checkpoint") {
			t.Errorf("%s: error must name the checkpoint problem, got %q", tc.name, err)
		}
	}
}

// TestMT06HydrationRejectsStaleState proves stale or foreign state never
// hydrates: package mismatch, missing CURRENT and missing package identity all
// fail closed with concrete reasons.
func TestMT06HydrationRejectsStaleState(t *testing.T) {
	cases := []struct {
		name    string
		content string
		wantSub string
	}{
		{"foreign package", strings.Replace(mt06TestState, "Package ID: V3-P001", "Package ID: OTHER-PKG", 1), "does not match controller package"},
		{"missing CURRENT", strings.Replace(mt06TestState, "Task: CURRENT-TASK", "Status: IN_PROGRESS", 1), "no CURRENT task found in state"},
		{"missing package identity", strings.Replace(mt06TestState, "Package ID: V3-P001\n", "", 1), "no Package ID found in state"},
	}
	for _, tc := range cases {
		c := NewController("V3-P001")
		_, err := HydrateControllerFromState(c, tc.content)
		if err == nil || !strings.Contains(err.Error(), tc.wantSub) {
			t.Errorf("%s: expected fail-closed error containing %q, got %v", tc.name, tc.wantSub, err)
		}
		if c.State().Checkpoint != 0 {
			t.Errorf("%s: failed hydration must not mutate checkpoint, got %d", tc.name, c.State().Checkpoint)
		}
	}
}

// TestMT06ResolveVerifiedPublicationDispatchesSuccessorOnce proves the positive
// path: complete successful evidence with a verified publication identity
// dispatches exactly one coherent successor through MT04 advancement, and
// replay stops explicitly.
func TestMT06ResolveVerifiedPublicationDispatchesSuccessorOnce(t *testing.T) {
	root := t.TempDir()
	mt04WriteTaskRecord(t, root, "CURRENT-TASK", "# Current\nStatus: IN_PROGRESS\nPackage: V3-P001\n")
	mt04WriteTaskRecord(t, root, "NEXT-TASK", "# Next\nStatus: PROMOTED\nPackage: V3-P001\nPriority: 1\n")

	c := mt06AdvancingController(t, root)
	key, err := c.TransitionKey()
	if err != nil {
		t.Fatalf("transition key: %v", err)
	}

	binding := newMT05Binding()
	successor, err := c.ResolveVerifiedPublication(key, binding)
	if err != nil {
		t.Fatalf("resolve verified publication: %v", err)
	}
	if !successor.Decision.Advance || successor.Decision.Stop {
		t.Fatalf("complete evidence must dispatch exactly once, got %+v", successor.Decision)
	}
	if successor.NextTask != "NEXT-TASK" {
		t.Fatalf("successor = %q, want NEXT-TASK", successor.NextTask)
	}
	if successor.PlanningAction != nil {
		t.Fatalf("eligible selection must not persist a planning action, got %+v", successor.PlanningAction)
	}

	// Replay with unchanged evidence stops explicitly: no rerun, no duplicate.
	replay, err := c.ResolveVerifiedPublication(key, binding)
	if err != nil {
		t.Fatalf("replay resolve: %v", err)
	}
	if replay.Decision.Advance {
		t.Fatalf("replay must not re-dispatch, got %+v", replay.Decision)
	}
}

// TestMT06ResolveVerifiedPublicationFailedEvidenceNeverPreparesSuccessor is the
// failed-command negative control: failed evidence stops explicitly and never
// prepares or persists a successor, even when selection would otherwise be
// exhausted.
func TestMT06ResolveVerifiedPublicationFailedEvidenceNeverPreparesSuccessor(t *testing.T) {
	root := t.TempDir()
	mt04WriteTaskRecord(t, root, "CURRENT-TASK", "# Current\nStatus: IN_PROGRESS\nPackage: V3-P001\n")
	// Exhausted queue: if a successor were prepared, a blocker would persist.
	mt04WriteTaskRecord(t, root, "BLOCKED-TASK", "# Blocked\nStatus: BLOCKED\nPackage: V3-P001\n")

	c := NewController("V3-P001")
	if err := c.Reconcile(); err != nil {
		t.Fatalf("reconcile: %v", err)
	}
	c.SetAuthority(AuthorityArmedAutonomous)
	if _, err := HydrateControllerFromState(c, mt06TestState); err != nil {
		t.Fatalf("hydrate: %v", err)
	}
	if err := c.LoadCurrent("CURRENT-TASK"); err != nil {
		t.Fatalf("load current: %v", err)
	}
	if err := c.CheckAuthority(AuthorityArmedAutonomous); err != nil {
		t.Fatalf("check authority: %v", err)
	}
	if err := c.ExecuteMicrotask(); err != nil {
		t.Fatalf("execute microtask: %v", err)
	}
	c.SetRepositoryRoot(root)
	c.SetQueuedObjectives([]string{"BLOCKED-TASK"})

	key, err := c.TransitionKey()
	if err != nil {
		t.Fatalf("transition key: %v", err)
	}

	failed := newMT05Binding()
	failed.ExitStatus = 3 // Explicit non-zero exit: failed command.
	successor, err := c.ResolveVerifiedPublication(key, failed)
	if err != nil {
		t.Fatalf("resolve verified publication: %v", err)
	}
	if successor.Decision.Advance {
		t.Fatalf("failed evidence must never dispatch, got %+v", successor.Decision)
	}
	if !strings.Contains(successor.Decision.Reason, "exit status 3") {
		t.Fatalf("stop reason must surface the actual exit status, got %q", successor.Decision.Reason)
	}
	if successor.NextTask != "" || successor.PlanningAction != nil {
		t.Fatalf("failed evidence must not prepare a successor, got next=%q action=%+v", successor.NextTask, successor.PlanningAction)
	}

	// No exhaustion artifact may be persisted for failed evidence.
	if _, err := os.Stat(filepath.Join(root, ".cwal", "planning-action.json")); !os.IsNotExist(err) {
		t.Fatalf("failed evidence must not persist a planning action (stat err=%v)", err)
	}
}

// TestMT06ResolveVerifiedPublicationSelectionFailureKeepsKeyUsable proves the
// unanchored-root control fails closed without burning the replay key: after
// anchoring, the same corrected request remains usable exactly once.
func TestMT06ResolveVerifiedPublicationSelectionFailureKeepsKeyUsable(t *testing.T) {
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
	unanchored, err := c.ResolveVerifiedPublication(key, binding)
	if err != nil {
		t.Fatalf("resolve verified publication: %v", err)
	}
	if unanchored.Decision.Advance || !strings.Contains(unanchored.Decision.Reason, "repository root not anchored") {
		t.Fatalf("unanchored root must stop with a concrete reason, got %+v", unanchored.Decision)
	}

	// Corrected request: anchor the root and retry with the same evidence. The
	// replay key was never consumed, so this advances exactly once.
	c.SetRepositoryRoot(root)
	successor, err := c.ResolveVerifiedPublication(key, binding)
	if err != nil {
		t.Fatalf("corrected resolve: %v", err)
	}
	if !successor.Decision.Advance || successor.NextTask != "NEXT-TASK" {
		t.Fatalf("corrected request must advance exactly once with the successor, got %+v", successor)
	}

	replay, err := c.ResolveVerifiedPublication(key, binding)
	if err != nil {
		t.Fatalf("replay resolve: %v", err)
	}
	if replay.Decision.Advance {
		t.Fatalf("replay must not re-dispatch, got %+v", replay.Decision)
	}
}

// TestMT06ResolveVerifiedPublicationExhaustionPersistsOnVerifiedAdvance proves
// that on verified publication with exhausted selection exactly one coherent
// successor is prepared: the persisted planning action or blocker, reloaded
// unchanged by a fresh controller.
func TestMT06ResolveVerifiedPublicationExhaustionPersistsOnVerifiedAdvance(t *testing.T) {
	root := t.TempDir()
	mt04WriteTaskRecord(t, root, "CURRENT-TASK", "# Current\nStatus: IN_PROGRESS\nPackage: V3-P001\n")
	mt04WriteTaskRecord(t, root, "BLOCKED-TASK", "# Blocked\nStatus: BLOCKED\nPackage: V3-P001\n")

	c := mt06AdvancingController(t, root)
	c.SetQueuedObjectives([]string{"BLOCKED-TASK"})

	key, err := c.TransitionKey()
	if err != nil {
		t.Fatalf("transition key: %v", err)
	}

	binding := newMT05Binding()
	successor, err := c.ResolveVerifiedPublication(key, binding)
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
	freshSuccessor, err := fresh.ResolveVerifiedPublication(replayKey, newMT05Binding())
	if err != nil {
		t.Fatalf("fresh resolve: %v", err)
	}
	if freshSuccessor.PlanningAction == nil || !freshSuccessor.PlanningAction.CreatedAt.Equal(successor.PlanningAction.CreatedAt) {
		t.Fatalf("fresh controller lost or regenerated the exhaustion record: %+v vs %+v",
			freshSuccessor.PlanningAction, successor.PlanningAction)
	}
}