package v3

import (
	"context"
	"fmt"
	"strings"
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
// This distinguishes loop conditions from cancellation, deadline, or other monitoring errors.
func isLoopDetectionError(err error) bool {
	if err == nil {
		return false
	}

	errStr := err.Error()
	
	// Check for specific loop detection patterns
	loopPatterns := []string{
		"exact command cycle",
		"10-command cycle", 
		"normalized read-only repetition",
		"no progress for",
	}

	for _, pattern := range loopPatterns {
		if strings.Contains(errStr, pattern) {
			return true
		}
	}

	return false
}

// MonitorSessionWithInterruption performs continuous monitoring and automatically interrupts
// the session when a confirmed loop is detected. This integrates the detection-to-interrupt wiring
// that was previously deferred.
func (w *Watchdog) MonitorSessionWithInterruption(ctx context.Context, sessionID string) error {
	// Perform continuous monitoring
	err := w.MonitorSessionContinuous(ctx, sessionID)
	if err == nil {
		return nil // No issues detected or terminal state reached
	}

	// Check if this is a loop detection that should trigger interruption
	if isLoopDetectionError(err) {
		// Attempt to interrupt the session using the managed-session interrupter
		interruptErr := w.InterruptOnLoopDetection(ctx, sessionID, err)
		if interruptErr != nil {
			// Return a combined error showing both the detection and interruption failure
			return fmt.Errorf("loop detected for session %s (%v) but interruption failed: %w", 
				sessionID, err, interruptErr)
		}
		
		// Interruption succeeded - return success to indicate the loop was handled
		return nil
	}

	// For non-loop errors (cancellation, deadline, etc.), return the original error
	return err
}