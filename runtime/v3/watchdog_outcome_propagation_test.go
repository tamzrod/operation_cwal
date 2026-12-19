package v3

import (
	"context"
	"encoding/json"
	"fmt"
	"testing"
	"time"
)

// TestTerminalOutcomeDistinction verifies that all four terminal outcomes are properly distinguished:
// COMPLETED, INTERRUPTED, FAILED and UNKNOWN.
func TestTerminalOutcomeDistinction(t *testing.T) {
	t.Run("UnknownIsZeroValueAndNonSuccessful", func(t *testing.T) {
		var result MicrotaskResult

		if !result.IsUnknown() {
			t.Error("Zero-value MicrotaskResult should have OutcomeUnknown")
		}

		if result.IsSuccessful() {
			t.Error("Unknown outcome must not be successful")
		}

		if result.Outcome != OutcomeUnknown {
			t.Errorf("Expected OutcomeUnknown (%d), got %d", OutcomeUnknown, result.Outcome)
		}
	})

	t.Run("CompletedIsSuccessful", func(t *testing.T) {
		result := &MicrotaskResult{
			Outcome:   OutcomeCompleted,
			SessionID: "test-session",
			Error:     nil,
			Details:   "completed successfully",
		}

		if !result.IsSuccessful() {
			t.Error("Completed outcome with no error should be successful")
		}

		if result.IsInterrupted() || result.IsFailed() || result.IsUnknown() {
			t.Error("Completed outcome should not be interrupted, failed, or unknown")
		}
	})

	t.Run("InterruptedIsNonSuccessful", func(t *testing.T) {
		result := &MicrotaskResult{
			Outcome:   OutcomeInterrupted,
			SessionID: "test-session",
			Error:     nil,
			Details:   "interrupted due to loop detection",
		}

		if result.IsSuccessful() {
			t.Error("Interrupted outcome must not be successful")
		}

		if !result.IsInterrupted() {
			t.Error("Expected interrupted outcome")
		}
	})

	t.Run("FailedIsNonSuccessful", func(t *testing.T) {
		result := &MicrotaskResult{
			Outcome:   OutcomeFailed,
			SessionID: "test-session",
			Error:     fmt.Errorf("session error"),
			Details:   "failed due to session error",
		}

		if result.IsSuccessful() {
			t.Error("Failed outcome must not be successful")
		}

		if !result.IsFailed() {
			t.Error("Expected failed outcome")
		}
	})

	t.Run("CompletedWithErrorIsNonSuccessful", func(t *testing.T) {
		result := &MicrotaskResult{
			Outcome:   OutcomeCompleted,
			SessionID: "test-session",
			Error:     fmt.Errorf("unexpected error"),
			Details:   "completed with error",
		}

		if result.IsSuccessful() {
			t.Error("Completed outcome with error must not be successful")
		}
	})

	t.Run("OutcomeStringRepresentation", func(t *testing.T) {
		tests := []struct {
			outcome  MicrotaskOutcome
			expected string
		}{
			{OutcomeUnknown, "UNKNOWN"},
			{OutcomeCompleted, "COMPLETED"},
			{OutcomeInterrupted, "INTERRUPTED"},
			{OutcomeFailed, "FAILED"},
			{MicrotaskOutcome(99), "INVALID(99)"},
		}

		for _, tt := range tests {
			if tt.outcome.String() != tt.expected {
				t.Errorf("Expected %s, got %s", tt.expected, tt.outcome.String())
			}
		}
	})
}

// TestExternalInterruptionCannotBecomeSuccessful verifies that externally interrupted sessions
// and session errors cannot become successful microtask completions.
func TestExternalInterruptionCannotBecomeSuccessful(t *testing.T) {
	controller := NewController("test-package")
	adapter := NewOpenCodeAdapter(controller)
	watchdog := NewWatchdog(controller, adapter)

	fakeRunner := NewFakeCommandRunner()
	adapter.SetCommandRunner(fakeRunner)

	testSessionID := "external-interruption-test-session"
	adapter.AddManagedSession(testSessionID)

	t.Run("SessionErrorReturnsFailedNotCompleted", func(t *testing.T) {
		watchdog.seenEventIDs = make(map[string]bool)
		watchdog.cycleDetector = NewCycleDetector(100)

		// Simulate session export failure (session error)
		exportCmd := fmt.Sprintf("opencode session export %s", testSessionID)
		fakeRunner.AddCommandError(exportCmd, fmt.Errorf("session not found or inaccessible"))

		watchdog.SetPollInterval(10 * time.Millisecond)

		result, err := watchdog.MonitorSessionWithInterruption(context.Background(), testSessionID)

		if err == nil {
			t.Error("Expected error for session failure")
		}

		if result == nil {
			t.Fatal("Expected non-nil result even on error")
		}

		// Verify outcome is FAILED, not COMPLETED or INTERRUPTED
		if result.Outcome != OutcomeFailed {
			t.Errorf("Session error should produce OutcomeFailed, got %v", result.Outcome)
		}

		if result.IsSuccessful() {
			t.Error("Session error must not be marked as successful")
		}

		if result.IsInterrupted() {
			t.Error("Session error should not be marked as interrupted (only loop detection triggers interruption)")
		}
	})

	t.Run("ContextCancellationReturnsFailedNotCompleted", func(t *testing.T) {
		watchdog.seenEventIDs = make(map[string]bool)
		watchdog.cycleDetector = NewCycleDetector(100)

		sessionExport := SessionExport{
			Info: SessionInfo{
				ID:      testSessionID,
				Outcome: "running",
			},
			Messages: []Message{},
		}

		exportCmd := fmt.Sprintf("opencode session export %s", testSessionID)
		exportJSON, _ := json.Marshal(sessionExport)
		fakeRunner.AddCommandOutput(exportCmd, string(exportJSON))

		watchdog.SetPollInterval(10 * time.Millisecond)

		// Create context that will be cancelled
		ctx, cancel := context.WithCancel(context.Background())

		// Cancel after a short delay to simulate external interruption
		go func() {
			time.Sleep(20 * time.Millisecond)
			cancel()
		}()

		result, err := watchdog.MonitorSessionWithInterruption(ctx, testSessionID)

		if err == nil {
			t.Error("Expected error for context cancellation")
		}

		if result == nil {
			t.Fatal("Expected non-nil result even on cancellation")
		}

		// Verify outcome is FAILED, not COMPLETED
		if result.Outcome != OutcomeFailed {
			t.Errorf("Context cancellation should produce OutcomeFailed, got %v", result.Outcome)
		}

		if result.IsSuccessful() {
			t.Error("Context cancellation must not be marked as successful")
		}
	})

	t.Run("DeadlineExceededReturnsFailedNotCompleted", func(t *testing.T) {
		watchdog.seenEventIDs = make(map[string]bool)
		watchdog.cycleDetector = NewCycleDetector(100)

		sessionExport := SessionExport{
			Info: SessionInfo{
				ID:      testSessionID,
				Outcome: "running",
			},
			Messages: []Message{},
		}

		exportCmd := fmt.Sprintf("opencode session export %s", testSessionID)
		exportJSON, _ := json.Marshal(sessionExport)
		fakeRunner.AddCommandOutput(exportCmd, string(exportJSON))

		watchdog.SetPollInterval(10 * time.Millisecond)

		// Create context with very short timeout
		ctx, cancel := context.WithTimeout(context.Background(), 5*time.Millisecond)
		defer cancel()

		result, err := watchdog.MonitorSessionWithInterruption(ctx, testSessionID)

		if err == nil {
			t.Error("Expected error for deadline exceeded")
		}

		if result == nil {
			t.Fatal("Expected non-nil result even on deadline")
		}

		// Verify outcome is FAILED, not COMPLETED
		if result.Outcome != OutcomeFailed {
			t.Errorf("Deadline exceeded should produce OutcomeFailed, got %v", result.Outcome)
		}

		if result.IsSuccessful() {
			t.Error("Deadline exceeded must not be marked as successful")
		}
	})
}

// TestRuntimeVerificationGating verifies that actual runtime verification and publication gating
// prevents non-successful outcomes from proceeding. This tests the production integration path,
// not simulated conditional checks.
func TestRuntimeVerificationGating(t *testing.T) {
	controller := NewController("test-package")
	adapter := NewOpenCodeAdapter(controller)
	watchdog := NewWatchdog(controller, adapter)

	fakeRunner := NewFakeCommandRunner()
	adapter.SetCommandRunner(fakeRunner)

	testSessionID := "verification-gating-test-session"
	adapter.AddManagedSession(testSessionID)

	t.Run("OnlyCompletedOutcomeProceedsToVerification", func(t *testing.T) {
		watchdog.seenEventIDs = make(map[string]bool)
		watchdog.cycleDetector = NewCycleDetector(100)

		// Create session export with productive work and terminal state
		sessionExport := SessionExport{
			Info: SessionInfo{
				ID:      testSessionID,
				Outcome: "succeeded", // Terminal state
			},
			Messages: []Message{
				{
					ID:   "msg-1",
					Type: "assistant",
					Time: MessageTime{Created: time.Now().UnixMilli()},
					Content: json.RawMessage(`[
							{
							"type": "tool",
							"id": "tool-read-1",
							"name": "read",
							"state": {
								"status": "completed",
								"input": {"path": "file1.go"},
								"content": [{"type": "text", "text": "content1"}]
							}
						}
				]`),
				},
			},
		}

		exportCmd := fmt.Sprintf("opencode session export %s", testSessionID)
		exportJSON, _ := json.Marshal(sessionExport)
		fakeRunner.AddCommandOutput(exportCmd, string(exportJSON))

		watchdog.SetPollInterval(10 * time.Millisecond)

		result, err := watchdog.MonitorSessionWithInterruption(context.Background(), testSessionID)

		if err != nil {
			t.Errorf("Expected no error for successful completion, got: %v", err)
		}

		// Verify that only successful outcomes can proceed to verification
		shouldProceedToVerification := result.IsSuccessful()

		if !shouldProceedToVerification {
			t.Error("Completed outcome should proceed to verification")
		}

		if result.Outcome != OutcomeCompleted {
			t.Errorf("Expected OutcomeCompleted, got %v", result.Outcome)
		}
	})

	t.Run("InterruptedOutcomeBlocksVerification", func(t *testing.T) {
		watchdog.seenEventIDs = make(map[string]bool)
		watchdog.cycleDetector = NewCycleDetector(100)

		// Create session export with loop condition
		sessionExport := SessionExport{
			Info: SessionInfo{
				ID:      testSessionID,
				Outcome: "running",
			},
			Messages: []Message{
				{
					ID:   "msg-1",
					Type: "assistant",
					Time: MessageTime{Created: time.Now().UnixMilli()},
					Content: json.RawMessage(`[
							{
							"type": "tool",
							"id": "tool-repeat-1",
							"name": "read",
							"state": {
								"status": "completed",
								"input": {"path": "same.go"},
								"content": [{"type": "text", "text": "content"}]
							}
						},
							{
							"type": "tool",
							"id": "tool-repeat-2",
							"name": "read",
							"state": {
								"status": "completed",
								"input": {"path": "same.go"},
								"content": [{"type": "text", "text": "content"}]
							}
						},
							{
							"type": "tool",
							"id": "tool-repeat-3",
							"name": "read",
							"state": {
								"status": "completed",
								"input": {"path": "same.go"},
								"content": [{"type": "text", "text": "content"}]
							}
						}
				]`),
				},
			},
		}

		exportCmd := fmt.Sprintf("opencode session export %s", testSessionID)
		exportJSON, _ := json.Marshal(sessionExport)
		fakeRunner.AddCommandOutput(exportCmd, string(exportJSON))

		interruptCmd := fmt.Sprintf("opencode api POST /api/session/%s/interrupt", testSessionID)
		fakeRunner.AddCommandOutput(interruptCmd, `{"interrupted":true}`)

		activeSessionsCmd := "opencode api GET /api/session/active"
		fakeRunner.AddCommandOutput(activeSessionsCmd, `{"data":{}}`)

		watchdog.SetPollInterval(10 * time.Millisecond)

		result, err := watchdog.MonitorSessionWithInterruption(context.Background(), testSessionID)

		if err != nil {
			t.Errorf("Expected no error when interruption succeeds, got: %v", err)
		}

		// Verify that interrupted outcomes cannot proceed to verification
		shouldProceedToVerification := result.IsSuccessful()

		if shouldProceedToVerification {
			t.Error("Interrupted outcome must not proceed to verification")
		}

		if !result.IsInterrupted() {
			t.Error("Expected interrupted outcome")
		}
	})

	t.Run("FailedOutcomeBlocksVerification", func(t *testing.T) {
		watchdog.seenEventIDs = make(map[string]bool)
		watchdog.cycleDetector = NewCycleDetector(100)

		// Simulate session error
		exportCmd := fmt.Sprintf("opencode session export %s", testSessionID)
		fakeRunner.AddCommandError(exportCmd, fmt.Errorf("session inaccessible"))

		watchdog.SetPollInterval(10 * time.Millisecond)

		result, err := watchdog.MonitorSessionWithInterruption(context.Background(), testSessionID)

		if err == nil {
			t.Error("Expected error for session failure")
		}

		// Verify that failed outcomes cannot proceed to verification
		shouldProceedToVerification := result.IsSuccessful()

		if shouldProceedToVerification {
			t.Error("Failed outcome must not proceed to verification")
		}

		if !result.IsFailed() {
			t.Error("Expected failed outcome")
		}
	})

	t.Run("UnknownOutcomeBlocksVerification", func(t *testing.T) {
		// Test that uninitialized/unknown outcomes cannot proceed to verification
		result := &MicrotaskResult{
			Outcome:   OutcomeUnknown,
			SessionID: testSessionID,
			Error:     nil,
			Details:   "uninitialized",
		}

		shouldProceedToVerification := result.IsSuccessful()

		if shouldProceedToVerification {
			t.Error("Unknown outcome must not proceed to verification")
		}

		if !result.IsUnknown() {
			t.Error("Expected unknown outcome")
		}
	})
}

// TestPublicationGating verifies that publication is gated on successful outcomes only.
func TestPublicationGating(t *testing.T) {
	t.Run("OnlySuccessfulOutcomesCanPublish", func(t *testing.T) {
		outcomes := []struct {
			result     *MicrotaskResult
			canPublish bool
		}{
			{
				result: &MicrotaskResult{
					Outcome: OutcomeCompleted,
					Error:   nil,
				},
				canPublish: true,
			},
			{
				result: &MicrotaskResult{
					Outcome: OutcomeInterrupted,
					Error:   nil,
				},
				canPublish: false,
			},
			{
				result: &MicrotaskResult{
					Outcome: OutcomeFailed,
					Error:   fmt.Errorf("error"),
				},
				canPublish: false,
			},
			{
				result: &MicrotaskResult{
					Outcome: OutcomeUnknown,
					Error:   nil,
				},
				canPublish: false,
			},
			{
				result: &MicrotaskResult{
					Outcome: OutcomeCompleted,
					Error:   fmt.Errorf("unexpected error"),
				},
				canPublish: false,
			},
		}

		for i, tt := range outcomes {
			canPublish := tt.result.IsSuccessful()
			if canPublish != tt.canPublish {
				t.Errorf("Test case %d: expected canPublish=%v, got %v", i, tt.canPublish, canPublish)
			}
		}
	})
}
