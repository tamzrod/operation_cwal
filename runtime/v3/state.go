package v3

import (
	"fmt"
	"time"
)

// State represents the deterministic state of the V3-P001 package lifecycle.
type State int

const (
	StateReconcile State = iota
	StateLoadCurrent
	StateCheckAuthority
	StateExecuteMicrotask
	StateVerify
	StateCheckpointPublish
	StateResetContinue
	StateBlocked
	StateInterrupted
	StateCompleted
)

func (s State) String() string {
	switch s {
	case StateReconcile:
		return "RECONCILE"
	case StateLoadCurrent:
		return "LOAD_CURRENT"
	case StateCheckAuthority:
		return "CHECK_AUTHORITY"
	case StateExecuteMicrotask:
		return "EXECUTE_MICROTASK"
	case StateVerify:
		return "VERIFY"
	case StateCheckpointPublish:
		return "CHECKPOINT_PUBLISH"
	case StateResetContinue:
		return "RESET_CONTINUE"
	case StateBlocked:
		return "BLOCKED"
	case StateInterrupted:
		return "INTERRUPTED"
	case StateCompleted:
		return "COMPLETED"
	default:
		return fmt.Sprintf("UNKNOWN(%d)", s)
	}
}

// Authority represents the authority level for state transitions.
type Authority int

const (
	AuthorityUnknown Authority = iota
	AuthorityNone
	AuthorityReadOnly
	AuthorityArmedAutonomous
	AuthorityOwnerAuthorized
)

func (a Authority) String() string {
	switch a {
	case AuthorityUnknown:
		return "UNKNOWN"
	case AuthorityNone:
		return "NONE"
	case AuthorityReadOnly:
		return "READ_ONLY"
	case AuthorityArmedAutonomous:
		return "ARMED_AUTONOMOUS"
	case AuthorityOwnerAuthorized:
		return "OWNER_AUTHORIZED"
	default:
		return fmt.Sprintf("UNKNOWN(%d)", a)
	}
}

// Transition represents a state transition with authority requirements.
type Transition struct {
	From         State
	To           State
	RequiredAuth Authority
	Description  string
}

// TransitionTable defines all valid state transitions.
var TransitionTable = []Transition{
	{StateReconcile, StateLoadCurrent, AuthorityReadOnly, "Reconciliation complete, load current task"},
	{StateLoadCurrent, StateCheckAuthority, AuthorityReadOnly, "Current task loaded, check authority"},
	{StateCheckAuthority, StateExecuteMicrotask, AuthorityArmedAutonomous, "Authority verified, execute microtask"},
	{StateCheckAuthority, StateBlocked, AuthorityNone, "Authority insufficient, block execution"},
	{StateExecuteMicrotask, StateVerify, AuthorityArmedAutonomous, "Microtask executed, verify results"},
	{StateVerify, StateCheckpointPublish, AuthorityArmedAutonomous, "Verification passed, checkpoint and publish"},
	{StateVerify, StateBlocked, AuthorityNone, "Verification failed, block execution"},
	{StateCheckpointPublish, StateResetContinue, AuthorityArmedAutonomous, "Checkpoint published, reset and continue"},
	{StateResetContinue, StateReconcile, AuthorityArmedAutonomous, "Reset complete, reconcile for next cycle"},
	{StateBlocked, StateReconcile, AuthorityOwnerAuthorized, "Block resolved by owner, reconcile"},
	{StateInterrupted, StateReconcile, AuthorityOwnerAuthorized, "Interruption resolved by owner, reconcile"},
	{StateCompleted, StateReconcile, AuthorityOwnerAuthorized, "Completion acknowledged by owner, reconcile"},
}

// PackageState represents the complete state of a V3-P001 package.
type PackageState struct {
	PackageID      string
	Checkpoint     int
	CurrentTask    string
	CurrentSession string // Actual managed session ID for execution
	State          State
	Authority      Authority
	LastUpdate     time.Time
	BlockedReason  string
}

// NewPackageState creates a new package state with initial values.
func NewPackageState(packageID string) *PackageState {
	return &PackageState{
		PackageID:   packageID,
		Checkpoint:  0,
		CurrentTask: "",
		State:       StateReconcile,
		Authority:   AuthorityUnknown,
		LastUpdate:  time.Now(),
	}
}

// CanTransition checks if a transition is valid given the current authority.
func (ps *PackageState) CanTransition(to State) bool {
	for _, t := range TransitionTable {
		if t.From == ps.State && t.To == to {
			return ps.Authority >= t.RequiredAuth
		}
	}
	return false
}

// Transition moves the package state to a new state if valid.
func (ps *PackageState) Transition(to State) error {
	// Allow self-transitions for idempotent operations
	if ps.State == to {
		ps.LastUpdate = time.Now()
		return nil
	}
	
	for _, t := range TransitionTable {
		if t.From == ps.State && t.To == to {
			if ps.Authority < t.RequiredAuth {
				return fmt.Errorf("insufficient authority: have %s, need %s", ps.Authority, t.RequiredAuth)
			}
			ps.State = to
			ps.LastUpdate = time.Now()
			return nil
		}
	}
	return fmt.Errorf("invalid transition from %s to %s", ps.State, to)
}

// Block blocks the package with a reason.
func (ps *PackageState) Block(reason string) error {
	if err := ps.Transition(StateBlocked); err != nil {
		return err
	}
	ps.BlockedReason = reason
	return nil
}

// Unblock unblocks the package (requires owner authority).
func (ps *PackageState) Unblock() error {
	if ps.State != StateBlocked {
		return fmt.Errorf("package is not blocked")
	}
	if ps.Authority < AuthorityOwnerAuthorized {
		return fmt.Errorf("insufficient authority to unblock: have %s, need %s", ps.Authority, AuthorityOwnerAuthorized)
	}
	ps.BlockedReason = ""
	return ps.Transition(StateReconcile)
}
