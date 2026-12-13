package v3

import (
	"errors"
	"fmt"
)

// LoopDetectionError represents a confirmed loop detection condition.
// This typed error replaces string-based pattern matching for reliable detection.
type LoopDetectionError struct {
	SessionID string
	Detection string // Type of detection: "exact_cycle", "ten_command_cycle", "normalized_repetition", "no_progress"
	Details   string
}

func (e *LoopDetectionError) Error() string {
	return fmt.Sprintf("session %s detected %s: %s", e.SessionID, e.Detection, e.Details)
}

// IsLoopDetectionError checks if an error is a LoopDetectionError.
func IsLoopDetectionError(err error) bool {
	var loopErr *LoopDetectionError
	return errors.As(err, &loopErr)
}

// MicrotaskOutcome represents the outcome of microtask execution.
type MicrotaskOutcome int

const (
	// OutcomeCompleted indicates successful microtask completion.
	OutcomeCompleted MicrotaskOutcome = iota
	// OutcomeInterrupted indicates the microtask was interrupted due to loop detection.
	OutcomeInterrupted
)

func (o MicrotaskOutcome) String() string {
	switch o {
	case OutcomeCompleted:
		return "COMPLETED"
	case OutcomeInterrupted:
		return "INTERRUPTED"
	default:
		return fmt.Sprintf("UNKNOWN(%d)", o)
	}
}

// MicrotaskResult represents the result of microtask execution with explicit outcome.
type MicrotaskResult struct {
	Outcome    MicrotaskOutcome
	SessionID  string
	Error      error
	Details    string
}

// IsSuccessful returns true if the microtask completed successfully.
func (r *MicrotaskResult) IsSuccessful() bool {
	return r.Outcome == OutcomeCompleted && r.Error == nil
}

// IsInterrupted returns true if the microtask was interrupted.
func (r *MicrotaskResult) IsInterrupted() bool {
	return r.Outcome == OutcomeInterrupted
}