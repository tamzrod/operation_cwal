package v3

import (
	"fmt"
)

// Controller orchestrates the deterministic state machine for V3-P001 package lifecycle.
type Controller struct {
	state              *PackageState
	singleWriter       *SingleWriter
	budget             *ContextBudget
	transitions        *VerificationTransitionRegistry
	nextTaskSelector   *EligibleTaskSelector
	repoRoot           string
}

// NewController creates a new controller with the given package ID.
func NewController(packageID string) *Controller {
	return &Controller{
		state:              NewPackageState(packageID),
		singleWriter:       NewSingleWriter(),
		budget:             NewContextBudget(),
		transitions:        NewVerificationTransitionRegistry(10),
		nextTaskSelector:   NewEligibleTaskSelector(""),
	}
}

// SetRepositoryRoot anchors controller next-task selection at the repository
// root so concrete task records resolve identically across fresh processes
// (MT04). Without an anchored root, record paths cannot be validated and
// selection fails closed.
func (c *Controller) SetRepositoryRoot(root string) {
	c.repoRoot = root
	c.nextTaskSelector.RepositoryRoot = root
}

// SetQueuedObjectives populates the queued objectives from validated state
// content for controller next-task selection.
func (c *Controller) SetQueuedObjectives(objectives []string) {
	c.nextTaskSelector.SetQueuedObjectives(objectives)
}

// SetAuthority sets the authority level for the controller.
// This should be called after reconciliation to establish the authority context.
func (c *Controller) SetAuthority(auth Authority) {
	c.state.Authority = auth
}

// State returns the current package state.
func (c *Controller) State() *PackageState {
	return c.state
}

// Budget returns the context budget configuration.
func (c *Controller) Budget() *ContextBudget {
	return c.budget
}

// Reconcile transitions to RECONCILE state.
func (c *Controller) Reconcile() error {
	return c.state.Transition(StateReconcile)
}

// LoadCurrent transitions to LOAD_CURRENT state and loads the current task.
func (c *Controller) LoadCurrent(taskID string) error {
	if err := c.state.Transition(StateLoadCurrent); err != nil {
		return err
	}
	c.state.CurrentTask = taskID
	return nil
}

// CheckAuthority transitions to CHECK_AUTHORITY state and validates authority.
// Returns an error if authority is insufficient or unknown (fail closed).
func (c *Controller) CheckAuthority(auth Authority) error {
	if err := c.state.Transition(StateCheckAuthority); err != nil {
		return err
	}

	c.state.Authority = auth

	// Fail closed on unknown authority
	if auth == AuthorityUnknown {
		return fmt.Errorf("authority unknown, cannot proceed (fail closed)")
	}

	// Check if we can transition to EXECUTE_MICROTASK
	if !c.state.CanTransition(StateExecuteMicrotask) {
		return c.state.Block(fmt.Sprintf("insufficient authority: %s", auth))
	}

	return nil
}

// ExecuteMicrotask transitions to EXECUTE_MICROTASK state.
//
// The controller is a deterministic state machine: this transition validates
// authority and state validity only. Context budget enforcement is NOT gated
// here, because per-request live occupancy is UNKNOWN in the OpenCode v2.2.5
// export format (CP51/CP52) and the controller has no verified signal; a
// fail-closed live-occupancy gate would block every execution and contradict
// the CP68 design. Budget enforcement belongs to the execution path via the
// certified completed-request delayed-feedback gate (CheckCompletedRequestBudget
// + EvaluateCompletedRequest), which runs immediately after this transition.
func (c *Controller) ExecuteMicrotask() error {
	return c.state.Transition(StateExecuteMicrotask)
}

// Verify transitions to VERIFY state.
func (c *Controller) Verify() error {
	return c.state.Transition(StateVerify)
}

// CheckpointPublish transitions to CHECKPOINT_PUBLISH state and increments checkpoint.
func (c *Controller) CheckpointPublish() error {
	if err := c.state.Transition(StateCheckpointPublish); err != nil {
		return err
	}
	c.state.Checkpoint++
	return nil
}

// ResetContinue transitions to RESET_CONTINUE state.
func (c *Controller) ResetContinue() error {
	return c.state.Transition(StateResetContinue)
}

// Block blocks the package with a reason.
func (c *Controller) Block(reason string) error {
	return c.state.Block(reason)
}

// Unblock unblocks the package (requires owner authority).
func (c *Controller) Unblock() error {
	return c.state.Unblock()
}

// AcquireWriter attempts to acquire the single writer lock.
func (c *Controller) AcquireWriter(writerID string) error {
	return c.singleWriter.Acquire(writerID)
}

// ReleaseWriter releases the single writer lock.
func (c *Controller) ReleaseWriter(writerID string) error {
	return c.singleWriter.Release(writerID)
}

// SetCurrentSession sets the current managed session ID for execution.
// This should be called when a new session is registered for managed execution.
func (c *Controller) SetCurrentSession(sessionID string) {
	c.state.CurrentSession = sessionID
}

// ResolveTransition resolves a verified publication into exactly one next action
// using the integrated verification transition registry. This ensures that
// unchanged verified inputs do not trigger reruns and failed verifications never
// advance.
func (c *Controller) ResolveTransition(key string, binding *VerificationBinding, nextAction string) TransitionDecision {
	return c.transitions.ResolveTransition(key, binding, nextAction)
}

// SelectNextTask deterministically selects the next eligible task using the
// MT03 selector against controller state and concrete task records. Returns an
// empty string when no eligible task is available or when selection is not
// authorized. Fails closed when candidates exist but no repository root is
// anchored: unvalidated record paths must never dispatch.
func (c *Controller) SelectNextTask() (string, error) {
	// Only select next task when in a valid state for advancement
	if c.state.State != StateExecuteMicrotask && c.state.State != StateVerify {
		return "", nil // Not in a state that allows advancement
	}

	// No queued objectives means no candidate; selection stays empty without
	// requiring an anchored root.
	if len(c.nextTaskSelector.QueuedObjectives) == 0 {
		return "", nil
	}

	if c.repoRoot == "" {
		return "", fmt.Errorf("repository root not anchored: cannot validate concrete task records for next-task selection")
	}

	// Use the MT03 eligible selector: promotion, authority, status, gates,
	// dependencies and priority are enforced against concrete records.
	return c.nextTaskSelector.SelectNextEligible(c.state)
}

// ResolveNextAction is the controller completion resolution (MT04): it selects
// the next eligible task and, on exhaustion, persists a bounded planning action
// or explicit blocker in the .cwal store anchored at the repository root,
// reloading it unchanged while identity and exclusion evidence still match.
// Fresh controllers therefore agree on the same next identity or the same
// persisted exhaustion record across restarts. Returns an empty task and nil
// record when not in an advancing state or when authority does not permit
// autonomous selection; fails closed when candidates exist but no repository
// root is anchored.
func (c *Controller) ResolveNextAction() (string, *PlanningActionRecord, error) {
	if c.state.State != StateExecuteMicrotask && c.state.State != StateVerify {
		return "", nil, nil // Not in a state that allows advancement
	}

	if c.state.Authority < AuthorityArmedAutonomous {
		return "", nil, nil // Insufficient authority for autonomous selection
	}

	if len(c.nextTaskSelector.QueuedObjectives) == 0 && c.repoRoot == "" {
		return "", nil, nil // Nothing queued and nothing to anchor persistence
	}

	if c.repoRoot == "" {
		return "", nil, fmt.Errorf("repository root not anchored: cannot validate concrete task records for next-action resolution")
	}

	return ResolveNextTaskAndPlanningAction(c.nextTaskSelector, c.state)
}
