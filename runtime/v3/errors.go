package v3

import (
	"errors"
	"fmt"
)

// LoopDetectionError represents a confirmed loop detection condition.
// This typed error replaces string-based pattern matching for reliable detection.
type LoopDetectionError struct {
	SessionID string
	Detection string // Type of detection: "exact_cycle", "short_cycle", "ten_command_cycle", "normalized_repetition", "no_progress"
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
	// OutcomeUnknown is the zero value and indicates an uninitialized or unknown outcome.
	// This is intentionally non-successful to prevent uninitialized results from being treated as successful.
	OutcomeUnknown MicrotaskOutcome = iota
	// OutcomeCompleted indicates successful microtask completion.
	OutcomeCompleted
	// OutcomeInterrupted indicates the microtask was interrupted due to loop detection.
	OutcomeInterrupted
	// OutcomeFailed indicates the microtask failed due to an error or session failure.
	OutcomeFailed
)

func (o MicrotaskOutcome) String() string {
	switch o {
	case OutcomeUnknown:
		return "UNKNOWN"
	case OutcomeCompleted:
		return "COMPLETED"
	case OutcomeInterrupted:
		return "INTERRUPTED"
	case OutcomeFailed:
		return "FAILED"
	default:
		return fmt.Sprintf("INVALID(%d)", o)
	}
}

// MicrotaskResult represents the result of microtask execution with explicit outcome.
type MicrotaskResult struct {
	Outcome   MicrotaskOutcome
	SessionID string
	Error     error
	Details   string
}

// IsSuccessful returns true if the microtask completed successfully.
// Only OutcomeCompleted with no error is considered successful.
// All other outcomes (Unknown, Interrupted, Failed) are non-successful.
func (r *MicrotaskResult) IsSuccessful() bool {
	return r.Outcome == OutcomeCompleted && r.Error == nil
}

// IsInterrupted returns true if the microtask was interrupted due to loop detection.
func (r *MicrotaskResult) IsInterrupted() bool {
	return r.Outcome == OutcomeInterrupted
}

// IsFailed returns true if the microtask failed due to an error or session failure.
func (r *MicrotaskResult) IsFailed() bool {
	return r.Outcome == OutcomeFailed
}

// IsUnknown returns true if the outcome is uninitialized or unknown.
func (r *MicrotaskResult) IsUnknown() bool {
	return r.Outcome == OutcomeUnknown
}
