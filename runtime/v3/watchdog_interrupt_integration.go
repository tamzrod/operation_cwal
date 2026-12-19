package v3

import (
	"context"
	"fmt"
)

// InterruptOnLoopDetection connects confirmed loop detection to the existing managed-session Interrupter.
// This function is called when a loop is detected during monitoring and attempts to interrupt the session
// using the verified native API with acknowledgement validation and authoritative inactive-session verification.
func (w *Watchdog) InterruptOnLoopDetection(ctx context.Context, sessionID string, detectionErr error) error {
	// Only attempt interruption if this is a confirmed loop detection (not cancellation or other errors)
	if !isLoopDetectionError(detectionErr) {
		return fmt.Errorf("interruption not attempted: detection error is not a loop condition: %w", detectionErr)
	}

	// Verify the session is explicitly managed before attempting interruption
	if !w.adapter.IsManagedSession(sessionID) {
		return fmt.Errorf("cannot interrupt unmanaged session %s: session is not registered as managed", sessionID)
	}

	// Use the existing Interrupter to perform the interruption with full validation
	err := w.interrupter.InterruptSession(ctx, sessionID)
	if err != nil {
		return fmt.Errorf("loop detection triggered interruption but failed for session %s: %w", sessionID, err)
	}

	// Interruption succeeded with acknowledgement and verification
	return nil
}

// isLoopDetectionError determines if an error represents a confirmed loop detection condition.
// This uses typed error checking rather than string-based pattern matching.
func isLoopDetectionError(err error) bool {
	return IsLoopDetectionError(err)
}

// MonitorSessionWithInterruption performs continuous monitoring and automatically interrupts
// the session when a confirmed loop is detected. This integrates the detection-to-interrupt wiring
// that was previously deferred. Returns a MicrotaskResult with explicit outcome representation.
func (w *Watchdog) MonitorSessionWithInterruption(ctx context.Context, sessionID string) (*MicrotaskResult, error) {
	// Perform continuous monitoring
	err := w.MonitorSessionContinuous(ctx, sessionID)
	if err == nil {
		// No issues detected or terminal state reached - successful completion
		return &MicrotaskResult{
			Outcome:   OutcomeCompleted,
			SessionID: sessionID,
			Error:     nil,
			Details:   "monitoring completed without loop detection",
		}, nil
	}

	// Check if this is a loop detection that should trigger interruption
	if IsLoopDetectionError(err) {
		// Attempt to interrupt the session using the managed-session interrupter
		interruptErr := w.InterruptOnLoopDetection(ctx, sessionID, err)
		if interruptErr != nil {
			// Return a combined error showing both the detection and interruption failure
			return &MicrotaskResult{
					Outcome:   OutcomeFailed,
					SessionID: sessionID,
					Error:     fmt.Errorf("loop detected for session %s (%v) but interruption failed: %w", sessionID, err, interruptErr),
					Details:   "interruption failed after loop detection",
				}, fmt.Errorf("loop detected for session %s (%v) but interruption failed: %w",
					sessionID, err, interruptErr)
		}

		// Interruption succeeded - return INTERRUPTED outcome (not successful completion)
		return &MicrotaskResult{
			Outcome:   OutcomeInterrupted,
			SessionID: sessionID,
			Error:     nil,
			Details:   fmt.Sprintf("loop detected and session successfully interrupted: %v", err),
		}, nil
	}

	// For non-loop errors (cancellation, deadline, session errors, etc.), return FAILED outcome
	// This ensures externally interrupted sessions and session errors cannot become successful completions
	return &MicrotaskResult{
		Outcome:   OutcomeFailed,
		SessionID: sessionID,
		Error:     err,
		Details:   "monitoring failed with non-loop error",
	}, err
}
