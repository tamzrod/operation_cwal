package v3

import (
	"context"
	"encoding/json"
	"fmt"
	"strings"
	"testing"
	"time"
)

// TestTypedLoopDetectionErrors tests that loop detection uses typed errors rather than string matching.
func TestTypedLoopDetectionErrors(t *testing.T) {
	controller := NewController("test-package")
	adapter := NewOpenCodeAdapter(controller)
	watchdog := NewWatchdog(controller, adapter)

	fakeRunner := NewFakeCommandRunner()
	adapter.SetCommandRunner(fakeRunner)

	testSessionID := "typed-error-test-session"
	adapter.AddManagedSession(testSessionID)

	t.Run("ExactCycleReturnsTypedError", func(t *testing.T) {
		watchdog.seenEventIDs = make(map[string]bool)
		watchdog.cycleDetector = NewCycleDetector(100)

		// Create session export with repeated identical tool calls (loop condition)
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

		watchdog.SetPollInterval(10 * time.Millisecond)

		err := watchdog.MonitorSession(context.Background(), testSessionID)

		// Verify error is a typed LoopDetectionError
		if err == nil {
			t.Fatal("Expected loop detection error, got nil")
		}

		var loopErr *LoopDetectionError
		if !IsLoopDetectionError(err) {
			t.Errorf("Expected LoopDetectionError type, got: %T", err)
		} else if loopErr != nil {
			if loopErr.SessionID != testSessionID {
				t.Errorf("Expected session ID %s, got %s", testSessionID, loopErr.SessionID)
			}
			if loopErr.Detection != "exact_cycle" {
				t.Errorf("Expected detection type 'exact_cycle', got '%s'", loopErr.Detection)
			}
		}
	})

	t.Run("NoProgressReturnsTypedError", func(t *testing.T) {
		watchdog.seenEventIDs = make(map[string]bool)
		watchdog.cycleDetector = NewCycleDetector(100)
		watchdog.noProgressDet = NewNoProgressDetector(1 * time.Millisecond) // Very short threshold
		watchdog.lastActivityFingerprint = ""                                // Establish a fresh activity baseline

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

		// Wait for no-progress threshold to be exceeded
		time.Sleep(5 * time.Millisecond)

		err := watchdog.MonitorSession(context.Background(), testSessionID)

		if err == nil {
			t.Fatal("Expected no-progress error, got nil")
		}

		var loopErr *LoopDetectionError
		if !IsLoopDetectionError(err) {
			t.Errorf("Expected LoopDetectionError type for no-progress, got: %T", err)
		} else if loopErr != nil {
			if loopErr.Detection != "no_progress" {
				t.Errorf("Expected detection type 'no_progress', got '%s'", loopErr.Detection)
			}
		}
	})

	t.Run("NonLoopErrorsAreNotTypedAsLoopDetection", func(t *testing.T) {
		// Test that cancellation and other errors are not typed as LoopDetectionError
		cancelErr := fmt.Errorf("monitoring cancelled for session %s: context canceled", testSessionID)
		if IsLoopDetectionError(cancelErr) {
			t.Error("Cancellation error should not be detected as loop detection error")
		}

		deadlineErr := fmt.Errorf("monitoring deadline exceeded for session %s", testSessionID)
		if IsLoopDetectionError(deadlineErr) {
			t.Error("Deadline error should not be detected as loop detection error")
		}

		nilErr := error(nil)
		if IsLoopDetectionError(nilErr) {
			t.Error("Nil error should not be detected as loop detection error")
		}
	})
}

// TestMicrotaskOutcomeRepresentation tests that interrupted microtasks are represented
// with explicit INTERRUPTED outcome rather than successful completion.
func TestMicrotaskOutcomeRepresentation(t *testing.T) {
	controller := NewController("test-package")
	adapter := NewOpenCodeAdapter(controller)
	watchdog := NewWatchdog(controller, adapter)

	fakeRunner := NewFakeCommandRunner()
	adapter.SetCommandRunner(fakeRunner)

	testSessionID := "outcome-test-session"
	adapter.AddManagedSession(testSessionID)

	t.Run("SuccessfulMonitoringReturnsCompletedOutcome", func(t *testing.T) {
		watchdog.seenEventIDs = make(map[string]bool)
		watchdog.cycleDetector = NewCycleDetector(100)

		// Create session export with productive work (no loop) and terminal state
		sessionExport := SessionExport{
			Info: SessionInfo{
				ID:      testSessionID,
				Outcome: "succeeded", // Terminal state to exit monitoring loop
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
						},
							{
							"type": "tool",
							"id": "tool-read-2",
							"name": "read",
							"state": {
								"status": "completed",
								"input": {"path": "file2.go"},
								"content": [{"type": "text", "text": "content2"}]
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
			t.Errorf("Expected no error for productive work, got: %v", err)
		}

		if result == nil {
			t.Fatal("Expected non-nil result")
		}

		if !result.IsSuccessful() {
			t.Error("Expected successful outcome for productive work")
		}

		if result.Outcome != OutcomeCompleted {
			t.Errorf("Expected OutcomeCompleted, got %v", result.Outcome)
		}
	})

	t.Run("LoopDetectionWithSuccessfulInterruptionReturnsInterruptedOutcome", func(t *testing.T) {
		watchdog.seenEventIDs = make(map[string]bool)
		watchdog.cycleDetector = NewCycleDetector(100)

		// Create session export with repeated identical tool calls (loop condition)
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

		// Configure successful interrupt response
		interruptCmd := fmt.Sprintf("opencode api POST /api/session/%s/interrupt", testSessionID)
		fakeRunner.AddCommandOutput(interruptCmd, `{"interrupted":true}`)

		activeSessionsCmd := "opencode api GET /api/session/active"
		fakeRunner.AddCommandOutput(activeSessionsCmd, `{"data":{}}`)

		watchdog.SetPollInterval(10 * time.Millisecond)

		result, err := watchdog.MonitorSessionWithInterruption(context.Background(), testSessionID)

		if err != nil {
			t.Errorf("Expected no error when interruption succeeds, got: %v", err)
		}

		if result == nil {
			t.Fatal("Expected non-nil result")
		}

		// Verify outcome is INTERRUPTED, not COMPLETED
		if result.IsInterrupted() != true {
			t.Error("Expected interrupted outcome for loop detection with successful interruption")
		}

		if result.Outcome != OutcomeInterrupted {
			t.Errorf("Expected OutcomeInterrupted, got %v", result.Outcome)
		}

		if result.IsSuccessful() {
			t.Error("Interrupted microtask should not be marked as successful")
		}

		// Verify interrupt command was executed
		commands := fakeRunner.GetCommands()
		interruptExecuted := false
		for _, cmd := range commands {
			if strings.Contains(cmd, "/api/session/") && strings.Contains(cmd, "/interrupt") {
				interruptExecuted = true
				break
			}
		}

		if !interruptExecuted {
			t.Error("Expected interrupt command to be executed after loop detection")
		}
	})

	t.Run("LoopDetectionWithFailedInterruptionReturnsFailedOutcomeWithError", func(t *testing.T) {
		watchdog.seenEventIDs = make(map[string]bool)
		watchdog.cycleDetector = NewCycleDetector(100)

		failedSessionID := "failed-interrupt-outcome-session"
		adapter.AddManagedSession(failedSessionID)

		sessionExport := SessionExport{
			Info: SessionInfo{
				ID:      failedSessionID,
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

		exportCmd := fmt.Sprintf("opencode session export %s", failedSessionID)
		exportJSON, _ := json.Marshal(sessionExport)
		fakeRunner.AddCommandOutput(exportCmd, string(exportJSON))

		// Configure interrupt command to fail
		interruptCmd := fmt.Sprintf("opencode api POST /api/session/%s/interrupt", failedSessionID)
		fakeRunner.AddCommandError(interruptCmd, fmt.Errorf("interrupt API call failed"))

		watchdog.SetPollInterval(10 * time.Millisecond)

		result, err := watchdog.MonitorSessionWithInterruption(context.Background(), failedSessionID)

		if err == nil {
			t.Error("Expected error when interruption fails")
		}

		if result == nil {
			t.Fatal("Expected non-nil result even on failure")
		}

		// Verify outcome is FAILED with error (loop detected but interruption failed)
		if result.Outcome != OutcomeFailed {
			t.Errorf("Expected OutcomeFailed when interruption fails after loop detection, got %v", result.Outcome)
		}

		if result.Error == nil {
			t.Error("Expected error in result when interruption fails")
		}

		if result.IsSuccessful() {
			t.Error("Failed interruption should not be marked as successful")
		}
	})
}

// TestInterruptedMicrotaskCannotProceedToVerification tests that interrupted microtasks
// cannot proceed to verification, acceptance or publication as completed work.
func TestInterruptedMicrotaskCannotProceedToVerification(t *testing.T) {
	controller := NewController("test-package")
	adapter := NewOpenCodeAdapter(controller)
	watchdog := NewWatchdog(controller, adapter)

	fakeRunner := NewFakeCommandRunner()
	adapter.SetCommandRunner(fakeRunner)

	testSessionID := "verification-gate-test-session"
	adapter.AddManagedSession(testSessionID)

	t.Run("InterruptedResultBlocksVerification", func(t *testing.T) {
		watchdog.seenEventIDs = make(map[string]bool)
		watchdog.cycleDetector = NewCycleDetector(100)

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

		// Verify that interrupted result cannot proceed to verification
		if result.IsSuccessful() {
			t.Error("Interrupted microtask should not be marked as successful")
		}

		if !result.IsInterrupted() {
			t.Error("Expected interrupted outcome")
		}

		// Simulate the runtime check that would block verification
		shouldProceedToVerification := result.IsSuccessful()
		if shouldProceedToVerification {
			t.Error("Interrupted microtask should not proceed to verification")
		}
	})

	t.Run("CompletedResultAllowsVerification", func(t *testing.T) {
		watchdog.seenEventIDs = make(map[string]bool)
		watchdog.cycleDetector = NewCycleDetector(100)

		sessionExport := SessionExport{
			Info: SessionInfo{
				ID:      testSessionID,
				Outcome: "succeeded", // Terminal state to exit monitoring loop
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
						},
							{
							"type": "tool",
							"id": "tool-read-2",
							"name": "read",
							"state": {
								"status": "completed",
								"input": {"path": "file2.go"},
								"content": [{"type": "text", "text": "content2"}]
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
			t.Errorf("Expected no error for productive work, got: %v", err)
		}

		// Verify that completed result can proceed to verification
		if !result.IsSuccessful() {
			t.Error("Completed microtask should be marked as successful")
		}

		if result.Outcome != OutcomeCompleted {
			t.Errorf("Expected OutcomeCompleted, got %v", result.Outcome)
		}

		// Simulate the runtime check that would allow verification
		shouldProceedToVerification := result.IsSuccessful()
		if !shouldProceedToVerification {
			t.Error("Completed microtask should proceed to verification")
		}
	})
}
