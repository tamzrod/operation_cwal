package v3

import (
	"context"
	"encoding/json"
	"fmt"
	"strings"
	"testing"
	"time"
)

// TestLoopDetectionToInterruptIntegration tests the complete detection-to-interrupt wiring
// using deterministic fake-runner tests that exercise the production integration path.
func TestLoopDetectionToInterruptIntegration(t *testing.T) {
	controller := NewController("test-package")
	adapter := NewOpenCodeAdapter(controller)
	watchdog := NewWatchdog(controller, adapter)

	// Create a fake command runner for deterministic testing
	fakeRunner := NewFakeCommandRunner()
	adapter.SetCommandRunner(fakeRunner)

	testSessionID := "loop-interrupt-test-session"

	// Test 1: Confirmed loop detection triggers successful interruption
	t.Run("ConfirmedLoopTriggersSuccessfulInterruption", func(t *testing.T) {
		// Reset watchdog state
		watchdog.seenEventIDs = make(map[string]bool)
		watchdog.cycleDetector = NewCycleDetector(100)

		// Add session as managed (required for interruption)
		adapter.AddManagedSession(testSessionID)

		// Create session export with repeated identical tool calls (loop condition)
		sessionExport := SessionExport{
			Info: SessionInfo{
				ID:      testSessionID,
				Outcome: "running", // Non-terminal state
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

		// Configure active sessions to show session is no longer active after interrupt
		activeSessionsCmd := "opencode api GET /api/session/active"
		fakeRunner.AddCommandOutput(activeSessionsCmd, `{"data":{}}`)

		// Set polling interval for testing
		watchdog.SetPollInterval(10 * time.Millisecond)

		// Use the new integration function that connects detection to interruption
		result, err := watchdog.MonitorSessionWithInterruption(context.Background(), testSessionID)

		// Should succeed because loop was detected and interruption succeeded
		if err != nil {
			t.Errorf("Expected successful loop detection and interruption, got: %v", err)
		}

		// Verify outcome is INTERRUPTED (not successful completion)
		if result == nil {
			t.Fatal("Expected non-nil result")
		}
		if !result.IsInterrupted() {
			t.Error("Expected interrupted outcome for loop detection with successful interruption")
		}

		// Verify that the interrupt command was executed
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

		t.Logf("Loop detection successfully triggered session interruption")
	})

	// Test 2: Productive repeated work does NOT trigger interruption (negative control)
	t.Run("ProductiveRepeatedWorkDoesNotTriggerInterruption", func(t *testing.T) {
		// Reset watchdog state and create fresh fake runner for this test
		watchdog.seenEventIDs = make(map[string]bool)
		watchdog.cycleDetector = NewCycleDetector(100)
		freshRunner := NewFakeCommandRunner()
		adapter.SetCommandRunner(freshRunner)

		// Add session as managed
		adapter.AddManagedSession(testSessionID)

		// Create session export with different file reads (productive work, not a loop)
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
						},
							{
							"type": "tool",
							"id": "tool-read-3",
							"name": "read",
							"state": {
								"status": "completed",
								"input": {"path": "file3.go"},
								"content": [{"type": "text", "text": "content3"}]
							}
						}
				]`),
				},
			},
		}

		exportCmd := fmt.Sprintf("opencode session export %s", testSessionID)
		exportJSON, _ := json.Marshal(sessionExport)
		freshRunner.AddCommandOutput(exportCmd, string(exportJSON))

		// Set polling interval for testing
		watchdog.SetPollInterval(10 * time.Millisecond)

		// Use MonitorSession directly (not continuous) to avoid infinite loop in test
		err := watchdog.MonitorSession(context.Background(), testSessionID)

		// Should succeed without triggering interruption (no loop detected)
		if err != nil {
			t.Errorf("Expected no error for productive repeated work, got: %v", err)
		}

		// Verify that NO interrupt command was executed
		commands := freshRunner.GetCommands()
		interruptExecuted := false
		for _, cmd := range commands {
			if strings.Contains(cmd, "/api/session/") && strings.Contains(cmd, "/interrupt") {
				interruptExecuted = true
				break
			}
		}

		if interruptExecuted {
			t.Error("Expected NO interrupt command for productive repeated work (negative control failed)")
		}

		t.Logf("Productive repeated work correctly did not trigger interruption")
	})

	// Test 3: Unmanaged session loop detection is rejected (negative control)
	t.Run("UnmanagedSessionLoopDetectionRejected", func(t *testing.T) {
		// Reset watchdog state and create fresh fake runner for this test
		watchdog.seenEventIDs = make(map[string]bool)
		watchdog.cycleDetector = NewCycleDetector(100)
		freshRunner := NewFakeCommandRunner()
		adapter.SetCommandRunner(freshRunner)

		unmanagedSessionID := "unmanaged-loop-session"

		// Do NOT add session as managed - this is the negative control

		// Create session export with repeated identical tool calls (loop condition)
		sessionExport := SessionExport{
			Info: SessionInfo{
				ID:      unmanagedSessionID,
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

		exportCmd := fmt.Sprintf("opencode session export %s", unmanagedSessionID)
		exportJSON, _ := json.Marshal(sessionExport)
		freshRunner.AddCommandOutput(exportCmd, string(exportJSON))

		// Set polling interval for testing
		watchdog.SetPollInterval(10 * time.Millisecond)

		// Use the integration function - should detect loop but fail to interrupt unmanaged session
		result, err := watchdog.MonitorSessionWithInterruption(context.Background(), unmanagedSessionID)

		// Should fail because loop was detected but session is not managed
		if err == nil {
			t.Error("Expected error when trying to interrupt unmanaged session after loop detection")
		} else if !strings.Contains(err.Error(), "cannot interrupt unmanaged session") {
			t.Errorf("Expected unmanaged session rejection error, got: %v", err)
		}

		if result == nil {
			t.Fatal("Expected non-nil result even on failure")
		}

		t.Logf("Unmanaged session loop detection correctly rejected: %v", err)
	})

	// Test 4: Failed interruption is reported as failure (negative control)
	t.Run("FailedInterruptionReportedAsFailure", func(t *testing.T) {
		// Reset watchdog state and create fresh fake runner for this test
		watchdog.seenEventIDs = make(map[string]bool)
		watchdog.cycleDetector = NewCycleDetector(100)
		freshRunner := NewFakeCommandRunner()
		adapter.SetCommandRunner(freshRunner)

		failedInterruptSessionID := "failed-interrupt-loop-session"

		// Add session as managed
		adapter.AddManagedSession(failedInterruptSessionID)

		// Create session export with repeated identical tool calls (loop condition)
		sessionExport := SessionExport{
			Info: SessionInfo{
				ID:      failedInterruptSessionID,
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

		exportCmd := fmt.Sprintf("opencode session export %s", failedInterruptSessionID)
		exportJSON, _ := json.Marshal(sessionExport)
		freshRunner.AddCommandOutput(exportCmd, string(exportJSON))

		// Configure interrupt command to fail
		interruptCmd := fmt.Sprintf("opencode api POST /api/session/%s/interrupt", failedInterruptSessionID)
		freshRunner.AddCommandError(interruptCmd, fmt.Errorf("interrupt API call failed"))

		// Set polling interval for testing
		watchdog.SetPollInterval(10 * time.Millisecond)

		// Use the integration function - should detect loop but fail to interrupt
		result, err := watchdog.MonitorSessionWithInterruption(context.Background(), failedInterruptSessionID)

		// Should fail because interruption failed
		if err == nil {
			t.Error("Expected error when interruption fails after loop detection")
		} else if !strings.Contains(err.Error(), "interruption failed") {
			t.Errorf("Expected interruption failure error, got: %v", err)
		}

		if result == nil {
			t.Fatal("Expected non-nil result even on failure")
		}

		t.Logf("Failed interruption correctly reported as failure: %v", err)
	})

	// Test 5: Cancellation does NOT trigger interruption (negative control)
	t.Run("CancellationDoesNotTriggerInterruption", func(t *testing.T) {
		// Reset watchdog state and create fresh fake runner for this test
		watchdog.seenEventIDs = make(map[string]bool)
		watchdog.cycleDetector = NewCycleDetector(100)
		freshRunner := NewFakeCommandRunner()
		adapter.SetCommandRunner(freshRunner)

		cancelSessionID := "cancel-test-session"

		// Add session as managed
		adapter.AddManagedSession(cancelSessionID)

		// Create session export with non-terminal state
		sessionExport := SessionExport{
			Info: SessionInfo{
				ID:      cancelSessionID,
				Outcome: "running",
			},
			Messages: []Message{},
		}

		exportCmd := fmt.Sprintf("opencode session export %s", cancelSessionID)
		exportJSON, _ := json.Marshal(sessionExport)
		freshRunner.AddCommandOutput(exportCmd, string(exportJSON))

		// Set polling interval for testing
		watchdog.SetPollInterval(50 * time.Millisecond)

		// Create context with cancellation
		ctx, cancel := context.WithCancel(context.Background())

		// Start monitoring in a goroutine
		done := make(chan struct {
			result *MicrotaskResult
			err    error
		}, 1)
		go func() {
			result, err := watchdog.MonitorSessionWithInterruption(ctx, cancelSessionID)
			done <- struct {
				result *MicrotaskResult
				err    error
			}{result, err}
		}()

		// Cancel monitoring after a short delay (before any loop would be detected)
		time.Sleep(25 * time.Millisecond)
		cancel()

		// Wait for completion with timeout
		select {
		case outcome := <-done:
			err := outcome.err
			if err == nil {
				t.Error("Expected cancellation error, got nil")
			} else if !strings.Contains(err.Error(), "cancelled") && !strings.Contains(err.Error(), "context") {
				t.Errorf("Expected cancellation or context error, got: %v", err)
			}

			// Verify that NO interrupt command was executed for cancellation
			commands := freshRunner.GetCommands()
			interruptExecuted := false
			for _, cmd := range commands {
				if strings.Contains(cmd, "/api/session/") && strings.Contains(cmd, "/interrupt") {
					interruptExecuted = true
					break
				}
			}

			if interruptExecuted {
				t.Error("Expected NO interrupt command for cancellation (negative control failed)")
			}

		case <-time.After(1 * time.Second):
			t.Error("Monitoring did not exit after cancellation within timeout")
		}

		t.Logf("Cancellation correctly did not trigger interruption")
	})
}

// TestInterruptOnLoopDetectionDirectly tests the InterruptOnLoopDetection function directly
// with various error types to ensure it only interrupts for confirmed loop conditions.
func TestInterruptOnLoopDetectionDirectly(t *testing.T) {
	controller := NewController("test-package")
	adapter := NewOpenCodeAdapter(controller)
	watchdog := NewWatchdog(controller, adapter)

	fakeRunner := NewFakeCommandRunner()
	adapter.SetCommandRunner(fakeRunner)

	testSessionID := "direct-interrupt-test"
	adapter.AddManagedSession(testSessionID)

	t.Run("ExactCycleErrorTriggersInterruption", func(t *testing.T) {
		// Configure successful interrupt
		interruptCmd := fmt.Sprintf("opencode api POST /api/session/%s/interrupt", testSessionID)
		fakeRunner.AddCommandOutput(interruptCmd, `{"interrupted":true}`)
		activeSessionsCmd := "opencode api GET /api/session/active"
		fakeRunner.AddCommandOutput(activeSessionsCmd, `{"data":{}}`)

		// Use typed LoopDetectionError instead of string-formatted error
		loopErr := &LoopDetectionError{
			SessionID: testSessionID,
			Detection: "exact_cycle",
			Details:   "exact command cycle detected",
		}
		err := watchdog.InterruptOnLoopDetection(context.Background(), testSessionID, loopErr)

		if err != nil {
			t.Errorf("Expected successful interruption for exact cycle error, got: %v", err)
		}
	})

	t.Run("NoProgressErrorTriggersInterruption", func(t *testing.T) {
		// Configure successful interrupt
		interruptCmd := fmt.Sprintf("opencode api POST /api/session/%s/interrupt", testSessionID)
		fakeRunner.AddCommandOutput(interruptCmd, `{"interrupted":true}`)
		activeSessionsCmd := "opencode api GET /api/session/active"
		fakeRunner.AddCommandOutput(activeSessionsCmd, `{"data":{}}`)

		// Use typed LoopDetectionError instead of string-formatted error
		noProgressErr := &LoopDetectionError{
			SessionID: testSessionID,
			Detection: "no_progress",
			Details:   "no progress for 30s (stall count: 1)",
		}
		err := watchdog.InterruptOnLoopDetection(context.Background(), testSessionID, noProgressErr)

		if err != nil {
			t.Errorf("Expected successful interruption for no-progress error, got: %v", err)
		}
	})

	t.Run("CancellationErrorDoesNotTriggerInterruption", func(t *testing.T) {
		cancelErr := fmt.Errorf("monitoring cancelled for session %s: context canceled", testSessionID)
		err := watchdog.InterruptOnLoopDetection(context.Background(), testSessionID, cancelErr)

		if err == nil {
			t.Error("Expected error when trying to interrupt for cancellation (not a loop)")
		} else if !strings.Contains(err.Error(), "not a loop condition") {
			t.Errorf("Expected 'not a loop condition' error, got: %v", err)
		}
	})

	t.Run("DeadlineErrorDoesNotTriggerInterruption", func(t *testing.T) {
		deadlineErr := fmt.Errorf("monitoring cancelled during poll wait for session %s: context deadline exceeded", testSessionID)
		err := watchdog.InterruptOnLoopDetection(context.Background(), testSessionID, deadlineErr)

		if err == nil {
			t.Error("Expected error when trying to interrupt for deadline (not a loop)")
		} else if !strings.Contains(err.Error(), "not a loop condition") {
			t.Errorf("Expected 'not a loop condition' error, got: %v", err)
		}
	})

	t.Run("NilErrorDoesNotTriggerInterruption", func(t *testing.T) {
		err := watchdog.InterruptOnLoopDetection(context.Background(), testSessionID, nil)

		if err == nil {
			t.Error("Expected error when detection error is nil")
		} else if !strings.Contains(err.Error(), "not a loop condition") {
			t.Errorf("Expected 'not a loop condition' error, got: %v", err)
		}
	})
}
