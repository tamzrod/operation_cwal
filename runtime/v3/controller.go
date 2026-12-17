package v3

import (
	"fmt"
	"strings"
)

// Controller orchestrates the deterministic state machine for V3-P001 package lifecycle.
type Controller struct {
	state            *PackageState
	singleWriter     *SingleWriter
	budget           *ContextBudget
	transitions      *VerificationTransitionRegistry
	nextTaskSelector *EligibleTaskSelector
	repoRoot         string

	// hydratedCheckpoint records the authoritative checkpoint carried in from
	// validated state (MT06). It is distinct from the live counter so a
	// controller that was never hydrated can never derive a transition key:
	// default checkpoint substitution is rejected fail-closed.
	hydratedCheckpoint int

	// initializationContent carries the authoritative state content from the
	// consolidated initialization result (MT10) so hydration reuses the same
	// validated identity instead of re-reading state.
	initializationContent string
}

// NewController creates a new controller with the given package ID.
func NewController(packageID string) *Controller {
	return &Controller{
		state:            NewPackageState(packageID),
		singleWriter:     NewSingleWriter(),
		budget:           NewContextBudget(),
		transitions:      NewVerificationTransitionRegistry(10),
		nextTaskSelector: NewEligibleTaskSelector(""),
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

// ConsumeInitialization anchors the controller at the consolidated
// initialization result (MT10). The repository root resolved by the single
// initialization call is anchored for concrete task-record validation, and the
// authoritative state content is carried so later phases hydrate from the same
// validated identity instead of re-resolving Git or re-reading state.
func (c *Controller) ConsumeInitialization(result *InitializationResult) error {
	if c == nil {
		return fmt.Errorf("controller is nil")
	}
	if result == nil {
		return fmt.Errorf("initialization result is nil")
	}
	if strings.TrimSpace(result.RepoRoot) == "" {
		return fmt.Errorf("initialization result carries no repository root")
	}
	if result.Authority < AuthorityArmedAutonomous {
		return fmt.Errorf("initialization lacks validated execution authority")
	}
	// LOAD_CURRENT needs only read access. CheckAuthority subsequently
	// applies the execution level carried in the validated state.
	c.SetAuthority(AuthorityReadOnly)
	c.SetRepositoryRoot(result.RepoRoot)
	c.SetQueuedObjectives(append([]string(nil), result.QueuedObjectives...))
	c.initializationContent = result.StateContent
	return nil
}

// InitializationStateContent returns the authoritative state content carried
// from the consolidated initialization result, or empty when the controller
// was not initialized from one.
func (c *Controller) InitializationStateContent() string {
	return c.initializationContent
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

// TransitionKey derives the publication transition key from the hydrated
// authoritative identity (checkpoint + CURRENT task). A controller that was
// never hydrated from authoritative state fails closed: default checkpoint
// substitution is rejected and can never dispatch.
func (c *Controller) TransitionKey() (string, error) {
	if c == nil {
		return "", fmt.Errorf("controller is nil")
	}
	if c.hydratedCheckpoint <= 0 {
		return "", fmt.Errorf("controller not hydrated from authoritative state: default checkpoint substitution rejected")
	}
	if strings.TrimSpace(c.state.CurrentTask) == "" {
		return "", fmt.Errorf("no CURRENT task carried by controller: cannot derive transition key")
	}
	return fmt.Sprintf("CP%d/%s", c.hydratedCheckpoint, c.state.CurrentTask), nil
}

// VerifiedSuccessor is the outcome of MT06 completion resolution: the
// verification transition decision plus exactly one coherent successor — a
// next task identity or the persisted exhaustion record — prepared only when
// the publication is verified.
type VerifiedSuccessor struct {
	// Decision is the MT05 transition decision for the verified publication.
	Decision TransitionDecision

	// NextTask is the selected successor task identity; empty when selection
	// is exhausted and a planning action or blocker was persisted instead.
	NextTask string

	// PlanningAction is the persisted bounded planning action or explicit
	// blocker when no eligible successor exists. Nil on successful selection.
	PlanningAction *PlanningActionRecord
}

// ResolveVerifiedPublication carries the hydrated authoritative identity
// through verification (MT05) and prepares exactly one coherent successor via
// MT04 advancement only when the publication is verified (MT06). Successor
// selection is pre-checked before the replay key is consumed, so a selection
// failure never burns the key and a corrected valid request remains usable
// exactly once. The pre-checked eligible identity is frozen and bound across
// selection and resolution (U12): the dispatched successor is exactly the
// prepared action, and revalidation may reject a change but never substitutes
// a new winner. Failed, incomplete or stale evidence stops explicitly without
// preparing or persisting any successor. This method is the completion
// resolution point: it is invoked only after a verified publication exists,
// which is why it does not re-gate on the lifecycle state.
func (c *Controller) ResolveVerifiedPublication(key string, binding *VerificationBinding) (*VerifiedSuccessor, error) {
	return c.resolveVerifiedPublication(key, binding, "")
}

// ResolveVerifiedPublicationForPrepared binds one prepared eligible action
// across selection and resolution (U12): the frozen identity prepared during
// successor preparation is revalidated against current selection before the
// replay key is consumed. A mismatched or failed revalidation stops explicitly
// without advancing, without substituting a new winner and without persisting
// exhaustion artifacts, so the key remains usable for a corrected request
// exactly once. An empty preparedTask falls back to the internal pre-check
// freeze of ResolveVerifiedPublication.
func (c *Controller) ResolveVerifiedPublicationForPrepared(key string, binding *VerificationBinding, preparedTask string) (*VerifiedSuccessor, error) {
	return c.resolveVerifiedPublication(key, binding, strings.TrimSpace(preparedTask))
}

func (c *Controller) resolveVerifiedPublication(key string, binding *VerificationBinding, preparedTask string) (*VerifiedSuccessor, error) {
	if c == nil || strings.TrimSpace(key) == "" {
		return nil, fmt.Errorf("invalid transition request")
	}

	// Fail closed without an anchored repository root: concrete task records
	// cannot be validated and exhaustion persistence would resolve against a
	// relative path.
	if strings.TrimSpace(c.repoRoot) == "" {
		return &VerifiedSuccessor{Decision: TransitionDecision{
			Stop:   true,
			Reason: "repository root not anchored: cannot validate concrete task records for successor preparation",
		}}, nil
	}

	// Freeze one prepared eligible action before the replay key is consumed
	// (MT05 corrected-request semantics): a selection failure must not burn
	// the key. A successor prepared during preparation is revalidated against
	// current selection; otherwise the pre-check selects and freezes the
	// identity. Revalidation may reject a change but never substitutes a new
	// winner (U12).
	frozenTask := preparedTask
	selected, err := c.nextTaskSelector.SelectNextEligible(c.state)
	if err != nil {
		return &VerifiedSuccessor{Decision: TransitionDecision{
			Stop:   true,
			Reason: fmt.Sprintf("next-task selection failed: %v", err),
		}}, nil
	}
	if frozenTask == "" {
		frozenTask = selected
	} else if selected != frozenTask {
		return &VerifiedSuccessor{Decision: TransitionDecision{
			Stop:   true,
			Reason: fmt.Sprintf("prepared successor %q is no longer the selected eligible action %q; refusing to substitute", frozenTask, selected),
		}}, nil
	}

	hint := fmt.Sprintf("advance %s after verified publication", key)
	decision := c.ResolveTransition(key, binding, hint)
	successor := &VerifiedSuccessor{Decision: decision}
	if !decision.Advance {
		// Failed, incomplete, stale or replayed evidence never prepares a
		// successor and never persists exhaustion artifacts.
		return successor, nil
	}

	// Dispatch only on verified publication: prepare exactly one coherent
	// successor through MT04 advancement. On exhaustion this persists the
	// bounded planning action or explicit blocker in the .cwal store.
	nextTask, planningAction, err := ResolveNextTaskAndPlanningAction(c.nextTaskSelector, c.state)
	if err != nil {
		return &VerifiedSuccessor{Decision: TransitionDecision{
			Stop:   true,
			Reason: fmt.Sprintf("successor preparation failed: %v", err),
		}}, nil
	}
	// Bind the frozen identity across resolution (U12): the revalidated
	// selection must equal the prepared eligible action. Any drift stops
	// explicitly without dispatching or persisting a substituted successor.
	if nextTask != frozenTask {
		return &VerifiedSuccessor{Decision: TransitionDecision{
			Stop:   true,
			Reason: fmt.Sprintf("revalidated successor selection %q differs from prepared eligible action %q; refusing to substitute", nextTask, frozenTask),
		}}, nil
	}
	successor.NextTask = nextTask
	successor.PlanningAction = planningAction
	return successor, nil
}
