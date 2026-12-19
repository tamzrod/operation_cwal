package v3

import (
	"context"
	"encoding/json"
	"fmt"
	"strings"
	"testing"
	"time"
)

func TestWatchdogCreation(t *testing.T) {
	controller := NewController("test-package")
	adapter := NewOpenCodeAdapter(controller)
	watchdog := NewWatchdog(controller, adapter)

	if watchdog == nil {
		t.Fatal("Expected non-nil watchdog")
	}

	if watchdog.controller != controller {
		t.Error("Expected watchdog to have correct controller")
	}

	if watchdog.adapter != adapter {
		t.Error("Expected watchdog to have correct adapter")
	}
}

func TestCycleDetectorExactRepetition(t *testing.T) {
	detector := NewCycleDetector(10)

	// Record the same command multiple times
	cmd := CommandRecord{
		Timestamp:  time.Now(),
		Name:       "read",
		Input:      map[string]interface{}{"path": "test.go"},
		IsReadOnly: true,
	}

	for i := 0; i < 3; i++ {
		detector.RecordCommand(cmd)
	}

	detected, _ := detector.DetectExactCycle()
	if !detected {
		t.Error("Expected exact cycle to be detected")
	}
}

func TestCycleDetectorNoRepetition(t *testing.T) {
	detector := NewCycleDetector(10)

	// Record different commands
	commands := []CommandRecord{
		{Name: "read", Input: map[string]interface{}{"path": "file1.go"}, IsReadOnly: true},
		{Name: "read", Input: map[string]interface{}{"path": "file2.go"}, IsReadOnly: true},
		{Name: "read", Input: map[string]interface{}{"path": "file3.go"}, IsReadOnly: true},
	}

	for _, cmd := range commands {
		detector.RecordCommand(cmd)
	}

	detected, _ := detector.DetectExactCycle()
	if detected {
		t.Error("Expected no exact cycle to be detected")
	}
}

func TestCycleDetectorTenCommandCycle(t *testing.T) {
	detector := NewCycleDetector(25)

	// Create a 10-command cycle
	cycle := make([]CommandRecord, 10)
	for i := 0; i < 10; i++ {
		cycle[i] = CommandRecord{
			Name:       "read",
			Input:      map[string]interface{}{"path": string(rune('a'+i)) + ".go"},
			IsReadOnly: true,
		}
	}

	// Record the cycle twice
	for i := 0; i < 2; i++ {
		for _, cmd := range cycle {
			detector.RecordCommand(cmd)
		}
	}

	detected, _ := detector.DetectTenCommandCycle()
	if !detected {
		t.Error("Expected 10-command cycle to be detected")
	}
}

func TestNoProgressDetector(t *testing.T) {
	detector := NewNoProgressDetector(100 * time.Millisecond)

	// Initially should not detect no-progress
	if detector.CheckNoProgress() {
		t.Error("Expected no no-progress detection initially")
	}

	// Record progress
	detector.RecordProgress()

	// Wait a bit and check again
	time.Sleep(50 * time.Millisecond)
	if detector.CheckNoProgress() {
		t.Error("Expected no no-progress detection after recent progress")
	}

	// Wait longer than threshold
	time.Sleep(100 * time.Millisecond)
	if !detector.CheckNoProgress() {
		t.Error("Expected no-progress detection after threshold exceeded")
	}

	// Check stall count
	if detector.GetStallCount() == 0 {
		t.Error("Expected non-zero stall count after no-progress detection")
	}
}

func TestNegativeControlTests(t *testing.T) {
	controller := NewController("test-package")
	adapter := NewOpenCodeAdapter(controller)
	watchdog := NewWatchdog(controller, adapter)

	err := watchdog.ValidateNegativeControls()
	if err != nil {
		t.Errorf("Negative control validation failed: %v", err)
	}
}

func TestWatchdogMonitorSession(t *testing.T) {
	controller := NewController("test-package")
	adapter := NewOpenCodeAdapter(controller)
	watchdog := NewWatchdog(controller, adapter)

	// List sessions to get a real session ID
	sessions, err := adapter.ListSessions()
	if err != nil || len(sessions) == 0 {
		t.Skip("No sessions available for monitoring test")
	}

	// Test monitoring on first session
	sessionID := sessions[0]
	ctx := context.Background()
	err = watchdog.MonitorSession(ctx, sessionID)

	// We expect this to fail due to export parsing issues in test environment
	// but the important thing is that it doesn't panic
	if err != nil {
		t.Logf("Monitor session failed (expected in test environment): %v", err)
	}
}

func TestCommandRecording(t *testing.T) {
	controller := NewController("test-package")
	adapter := NewOpenCodeAdapter(controller)
	watchdog := NewWatchdog(controller, adapter)

	// Record a command
	cmd := CommandRecord{
		Timestamp:  time.Now(),
		Name:       "read",
		Input:      map[string]interface{}{"path": "test.go"},
		IsReadOnly: true,
	}

	watchdog.RecordCommandForMonitoring(cmd)

	// Verify it was recorded
	if len(watchdog.cycleDetector.history) == 0 {
		t.Error("Expected command to be recorded")
	}
}

func TestInterrupterCreation(t *testing.T) {
	controller := NewController("test-package")
	adapter := NewOpenCodeAdapter(controller)
	interrupter := NewInterrupter(adapter)

	if interrupter == nil {
		t.Fatal("Expected non-nil interrupter")
	}

	if interrupter.adapter != adapter {
		t.Error("Expected interrupter to have correct adapter")
	}
}

func TestInterrupterInterruptSession(t *testing.T) {
	controller := NewController("test-package")
	adapter := NewOpenCodeAdapter(controller)
	interrupter := NewInterrupter(adapter)

	// Test interrupt session (should fail with placeholder implementation)
	ctx := context.Background()
	err := interrupter.InterruptSession(ctx, "test-session")
	if err == nil {
		t.Error("Expected interrupt to fail with placeholder implementation")
	}

	t.Logf("Interrupt error (expected): %v", err)
}

// FakeCommandRunner provides a deterministic interface for testing command execution.
type FakeCommandRunner struct {
	commands []string
	outputs  map[string]string
	errors   map[string]error
}

// NewFakeCommandRunner creates a new fake command runner.
func NewFakeCommandRunner() *FakeCommandRunner {
	return &FakeCommandRunner{
		commands: make([]string, 0),
		outputs:  make(map[string]string),
		errors:   make(map[string]error),
	}
}

// AddCommandOutput adds a successful command output.
func (f *FakeCommandRunner) AddCommandOutput(command string, output string) {
	f.outputs[command] = output
	delete(f.errors, command)
}

// AddCommandError adds a command error.
func (f *FakeCommandRunner) AddCommandError(command string, err error) {
	f.errors[command] = err
	delete(f.outputs, command)
}

// Run executes a command and returns the configured output or error.
func (f *FakeCommandRunner) Run(command string) (string, error) {
	f.commands = append(f.commands, command)

	if err, exists := f.errors[command]; exists {
		return "", err
	}

	if output, exists := f.outputs[command]; exists {
		return output, nil
	}

	return "", fmt.Errorf("unexpected command: %s", command)
}

// RunContext executes a command with context support and returns the configured output or error.
func (f *FakeCommandRunner) RunContext(ctx context.Context, command string) (string, error) {
	// Check if context is already cancelled
	select {
	case <-ctx.Done():
		return "", ctx.Err()
	default:
	}

	// For testing purposes, we'll just call the regular Run method
	// In a real implementation, this would respect context cancellation during execution
	return f.Run(command)
}

// GetCommands returns all commands that were executed.
func (f *FakeCommandRunner) GetCommands() []string {
	return f.commands
}

// TestInterrupterWithFakeRunner tests the interrupter with a fake command runner.
func TestInterrupterWithFakeRunner(t *testing.T) {
	controller := NewController("test-package")
	adapter := NewOpenCodeAdapter(controller)
	interrupter := NewInterrupter(adapter)

	testSessionID := "test-managed-session"

	// Add session as managed
	adapter.AddManagedSession(testSessionID)

	// Test 1: Managed session interruption succeeds with confirmed API acknowledgement
	t.Run("ManagedSessionInterruptionSucceeds", func(t *testing.T) {
		fakeRunner := NewFakeCommandRunner()
		adapter.SetCommandRunner(fakeRunner)

		// Configure successful interrupt response
		interruptCmd := fmt.Sprintf("opencode api POST /api/session/%s/interrupt", testSessionID)
		fakeRunner.AddCommandOutput(interruptCmd, `{"interrupted":true}`)

		// Configure active sessions to show session is no longer active after interrupt
		activeSessionsCmd := "opencode api GET /api/session/active"
		fakeRunner.AddCommandOutput(activeSessionsCmd, `{"data":{}}`)

		ctx := context.Background()
		err := interrupter.InterruptSession(ctx, testSessionID)

		if err != nil {
			t.Errorf("Expected successful interruption for managed session, got: %v", err)
		}

		// Verify the correct commands were executed
		commands := fakeRunner.GetCommands()
		if len(commands) < 2 {
			t.Errorf("Expected at least 2 commands (interrupt + active check), got %d", len(commands))
		}

		t.Logf("Managed session interruption succeeded with acknowledgement validation")
	})

	// Test 2: Unmanaged session interruption is rejected
	t.Run("UnmanagedSessionInterruptionRejected", func(t *testing.T) {
		unmanagedSessionID := "unmanaged-session"

		ctx := context.Background()
		err := interrupter.InterruptSession(ctx, unmanagedSessionID)

		if err == nil {
			t.Error("Expected error when trying to interrupt unmanaged session")
		} else if err.Error() != fmt.Sprintf("session %s is not explicitly managed, cannot interrupt", unmanagedSessionID) {
			t.Errorf("Expected restriction error, got: %v", err)
		}

		t.Logf("Unmanaged session correctly rejected: %v", err)
	})

	// Test 3: Failed interruption is reported as failure (command execution fails)
	t.Run("FailedInterruptionReportedAsFailure", func(t *testing.T) {
		failedSessionID := "failed-interrupt-session"

		// Add as managed so it passes the restriction check
		adapter.AddManagedSession(failedSessionID)

		fakeRunner := NewFakeCommandRunner()
		adapter.SetCommandRunner(fakeRunner)

		// Configure interrupt command to fail
		interruptCmd := fmt.Sprintf("opencode api POST /api/session/%s/interrupt", failedSessionID)
		fakeRunner.AddCommandError(interruptCmd, fmt.Errorf("command execution failed"))

		ctx := context.Background()
		err := interrupter.InterruptSession(ctx, failedSessionID)

		if err == nil {
			t.Error("Expected error when interruption fails")
		} else if err.Error() == fmt.Sprintf("session %s is not explicitly managed, cannot interrupt", failedSessionID) {
			t.Error("Expected failure from command execution, not restriction check")
		}

		t.Logf("Failed interruption correctly reported: %v", err)
	})

	// Test 4: Invalid acknowledgement response (interrupted:false) is rejected
	t.Run("InvalidAcknowledgementRejected", func(t *testing.T) {
		invalidAckSessionID := "invalid-ack-session"
		adapter.AddManagedSession(invalidAckSessionID)

		fakeRunner := NewFakeCommandRunner()
		adapter.SetCommandRunner(fakeRunner)

		// Configure interrupt response with interrupted:false
		interruptCmd := fmt.Sprintf("opencode api POST /api/session/%s/interrupt", invalidAckSessionID)
		fakeRunner.AddCommandOutput(interruptCmd, `{"interrupted":false}`)

		ctx := context.Background()
		err := interrupter.InterruptSession(ctx, invalidAckSessionID)

		if err == nil {
			t.Error("Expected error when acknowledgement is false")
		} else if !strings.Contains(err.Error(), "interrupt acknowledgement rejected") {
			t.Errorf("Expected acknowledgement rejection error, got: %v", err)
		}

		t.Logf("Invalid acknowledgement correctly rejected: %v", err)
	})

	// Test 5: Malformed acknowledgement response is rejected
	t.Run("MalformedAcknowledgementRejected", func(t *testing.T) {
		malformedAckSessionID := "malformed-ack-session"
		adapter.AddManagedSession(malformedAckSessionID)

		fakeRunner := NewFakeCommandRunner()
		adapter.SetCommandRunner(fakeRunner)

		// Configure interrupt response with malformed JSON
		interruptCmd := fmt.Sprintf("opencode api POST /api/session/%s/interrupt", malformedAckSessionID)
		fakeRunner.AddCommandOutput(interruptCmd, `{"interrupted":`)

		ctx := context.Background()
		err := interrupter.InterruptSession(ctx, malformedAckSessionID)

		if err == nil {
			t.Error("Expected error when acknowledgement is malformed")
		} else if !strings.Contains(err.Error(), "failed to parse interrupt acknowledgement") {
			t.Errorf("Expected parse error, got: %v", err)
		}

		t.Logf("Malformed acknowledgement correctly rejected: %v", err)
	})

	// Test 6: Session still active after interrupt is reported as failure
	t.Run("SessionStillActiveAfterInterrupt", func(t *testing.T) {
		stillActiveSessionID := "still-active-session"
		adapter.AddManagedSession(stillActiveSessionID)

		fakeRunner := NewFakeCommandRunner()
		adapter.SetCommandRunner(fakeRunner)

		// Configure successful interrupt response
		interruptCmd := fmt.Sprintf("opencode api POST /api/session/%s/interrupt", stillActiveSessionID)
		fakeRunner.AddCommandOutput(interruptCmd, `{"interrupted":true}`)

		// Configure active sessions to show session is STILL active (verification fails)
		activeSessionsCmd := "opencode api GET /api/session/active"
		fakeRunner.AddCommandOutput(activeSessionsCmd, fmt.Sprintf(`{"data":{"%s":{"type":"running"}}}`, stillActiveSessionID))

		ctx := context.Background()
		err := interrupter.InterruptSession(ctx, stillActiveSessionID)

		if err == nil {
			t.Error("Expected error when session is still active after interrupt")
		} else if !strings.Contains(err.Error(), "still active after interrupt acknowledgement") {
			t.Errorf("Expected verification failure error, got: %v", err)
		}

		t.Logf("Session still active correctly reported as failure: %v", err)
	})
}

// TestWatchdogEventIngestion tests the session event ingestion into MonitorSession.
func TestWatchdogEventIngestion(t *testing.T) {
	controller := NewController("test-package")
	adapter := NewOpenCodeAdapter(controller)
	watchdog := NewWatchdog(controller, adapter)

	// Create a fake command runner for deterministic testing
	fakeRunner := NewFakeCommandRunner()
	adapter.SetCommandRunner(fakeRunner)

	testSessionID := "test-event-session"

	// Test 1: Event ingestion with completed tool events
	t.Run("CompletedToolEventsIngested", func(t *testing.T) {
		// Create session export with completed tool events in the pinned
		// v2.2.5 schema: assistant content is an array of typed parts, and
		// tool parts carry a status-tagged state union.
		sessionExport := SessionExport{
			Info: SessionInfo{
				ID: testSessionID,
			},
			Messages: []Message{
				{
					ID:   "msg-1",
					Type: "assistant",
					Time: MessageTime{Created: time.Now().UnixMilli()},
					Content: json.RawMessage(`[
						{
							"type": "tool",
							"id": "tool-1",
							"name": "read",
							"state": {
								"status": "completed",
								"input": {"path": "file1.go"},
								"content": [{"type": "text", "text": "file content"}]
							}
						}
					]`),
				},
			},
		}

		// Configure fake runner to return the session export
		exportCmd := fmt.Sprintf("opencode session export %s", testSessionID)
		exportJSON, _ := json.Marshal(sessionExport)
		fakeRunner.AddCommandOutput(exportCmd, string(exportJSON))

		// Monitor the session
		err := watchdog.MonitorSession(context.Background(), testSessionID)

		// Should not error (no cycle detected yet)
		if err != nil {
			t.Errorf("Expected no error for single event, got: %v", err)
		}

		// Verify event was recorded in cycle detector
		if len(watchdog.cycleDetector.history) == 0 {
			t.Error("Expected tool event to be recorded in cycle detector")
		}

		// Verify deduplication map contains the event ID
		if !watchdog.seenEventIDs["tool-1"] {
			t.Error("Expected event ID 'tool-1' to be marked as seen")
		}
	})

	// Test 2: Deduplication prevents reprocessing same events
	t.Run("DeduplicationPreventsReprocessing", func(t *testing.T) {
		// Reset watchdog state
		watchdog.seenEventIDs = make(map[string]bool)
		watchdog.cycleDetector = NewCycleDetector(100)

		fakeRunner := NewFakeCommandRunner()
		adapter.SetCommandRunner(fakeRunner)

		// Create session export with same event twice in the pinned v2.2.5 schema
		sessionExport := SessionExport{
			Info: SessionInfo{ID: testSessionID},
			Messages: []Message{
				{
					ID:   "msg-1",
					Type: "assistant",
					Time: MessageTime{Created: time.Now().UnixMilli()},
					Content: json.RawMessage(`[
						{
							"type": "tool",
							"id": "tool-dup",
							"name": "read",
							"state": {
								"status": "completed",
								"input": {"path": "file1.go"},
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

		// Monitor twice - should only record once due to deduplication
		err1 := watchdog.MonitorSession(context.Background(), testSessionID)
		historyLen1 := len(watchdog.cycleDetector.history)

		err2 := watchdog.MonitorSession(context.Background(), testSessionID)
		historyLen2 := len(watchdog.cycleDetector.history)

		if err1 != nil || err2 != nil {
			t.Errorf("Expected no errors, got: %v and %v", err1, err2)
		}

		if historyLen1 != 1 {
			t.Errorf("Expected 1 event after first monitor, got %d", historyLen1)
		}

		if historyLen2 != 1 {
			t.Errorf("Expected still 1 event after second monitor (deduplication), got %d", historyLen2)
		}
	})

	// Test 3: Incomplete tools are not ingested
	t.Run("IncompleteToolsNotIngested", func(t *testing.T) {
		watchdog.seenEventIDs = make(map[string]bool)
		watchdog.cycleDetector = NewCycleDetector(100)

		fakeRunner := NewFakeCommandRunner()
		adapter.SetCommandRunner(fakeRunner)

		// Create session export with incomplete tool (running state, no completed evidence)
		sessionExport := SessionExport{
			Info: SessionInfo{ID: testSessionID},
			Messages: []Message{
				{
					ID:   "msg-1",
					Type: "assistant",
					Time: MessageTime{Created: time.Now().UnixMilli()},
					Content: json.RawMessage(`[
						{
							"type": "tool",
							"id": "tool-incomplete",
							"name": "read",
							"state": {
								"status": "running",
								"input": {"path": "file1.go"},
								"metadata": {}
							}
						}
					]`),
				},
			},
		}

		exportCmd := fmt.Sprintf("opencode session export %s", testSessionID)
		exportJSON, _ := json.Marshal(sessionExport)
		fakeRunner.AddCommandOutput(exportCmd, string(exportJSON))

		err := watchdog.MonitorSession(context.Background(), testSessionID)

		if err != nil {
			t.Errorf("Expected no error for incomplete tool, got: %v", err)
		}

		// Verify incomplete tool was not recorded
		if len(watchdog.cycleDetector.history) != 0 {
			t.Error("Expected incomplete tool to not be recorded")
		}
	})

	// Test 4: Read-only tool detection
	t.Run("ReadOnlyToolDetection", func(t *testing.T) {
		watchdog.seenEventIDs = make(map[string]bool)
		watchdog.cycleDetector = NewCycleDetector(100)

		fakeRunner := NewFakeCommandRunner()
		adapter.SetCommandRunner(fakeRunner)

		// Create session export with read-only and write tools in the pinned v2.2.5 schema
		sessionExport := SessionExport{
			Info: SessionInfo{ID: testSessionID},
			Messages: []Message{
				{
					ID:   "msg-1",
					Type: "assistant",
					Time: MessageTime{Created: time.Now().UnixMilli()},
					Content: json.RawMessage(`[
						{
							"type": "tool",
							"id": "tool-read",
							"name": "read",
							"state": {
								"status": "completed",
								"input": {"path": "file1.go"},
								"content": [{"type": "text", "text": "content"}]
							}
						},
						{
							"type": "tool",
							"id": "tool-write",
							"name": "write",
							"state": {
								"status": "completed",
								"input": {"path": "file2.go", "content": "new content"},
								"content": [{"type": "text", "text": "success"}]
							}
						}
					]`),
				},
			},
		}

		exportCmd := fmt.Sprintf("opencode session export %s", testSessionID)
		exportJSON, _ := json.Marshal(sessionExport)
		fakeRunner.AddCommandOutput(exportCmd, string(exportJSON))

		err := watchdog.MonitorSession(context.Background(), testSessionID)

		if err != nil {
			t.Errorf("Expected no error, got: %v", err)
		}

		// Verify both tools were recorded
		if len(watchdog.cycleDetector.history) != 2 {
			t.Errorf("Expected 2 events recorded, got %d", len(watchdog.cycleDetector.history))
		}

		// Verify read-only detection
		readOnlyCount := 0
		for _, record := range watchdog.cycleDetector.history {
			if record.IsReadOnly {
				readOnlyCount++
			}
		}

		if readOnlyCount != 1 {
			t.Errorf("Expected 1 read-only tool, got %d", readOnlyCount)
		}
	})

	// Test 5: Cycle detection through event ingestion
	t.Run("CycleDetectionThroughEvents", func(t *testing.T) {
		watchdog.seenEventIDs = make(map[string]bool)
		watchdog.cycleDetector = NewCycleDetector(100)

		fakeRunner := NewFakeCommandRunner()
		adapter.SetCommandRunner(fakeRunner)

		// Create session export with repeated identical tool calls in the pinned v2.2.5 schema
		sessionExport := SessionExport{
			Info: SessionInfo{ID: testSessionID},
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

		err := watchdog.MonitorSession(context.Background(), testSessionID)

		// Should detect exact cycle (3 identical reads)
		if err == nil {
			t.Error("Expected cycle detection error for repeated identical tool calls")
		} else if !strings.Contains(err.Error(), "exact command cycle") {
			t.Errorf("Expected exact cycle error, got: %v", err)
		}
	})

	// Test 6: Multiple messages with different events
	t.Run("MultipleMessagesIngested", func(t *testing.T) {
		watchdog.seenEventIDs = make(map[string]bool)
		watchdog.cycleDetector = NewCycleDetector(100)

		fakeRunner := NewFakeCommandRunner()
		adapter.SetCommandRunner(fakeRunner)

		// Create session export with multiple messages in the pinned v2.2.5 schema
		sessionExport := SessionExport{
			Info: SessionInfo{ID: testSessionID},
			Messages: []Message{
				{
					ID:   "msg-1",
					Type: "assistant",
					Time: MessageTime{Created: time.Now().UnixMilli()},
					Content: json.RawMessage(`[
						{
							"type": "tool",
							"id": "tool-msg1",
							"name": "read",
							"state": {
								"status": "completed",
								"input": {"path": "file1.go"},
								"content": [{"type": "text", "text": "content1"}]
							}
						}
					]`),
				},
				{
					ID:   "msg-2",
					Type: "assistant",
					Time: MessageTime{Created: time.Now().UnixMilli()},
					Content: json.RawMessage(`[
						{
							"type": "tool",
							"id": "tool-msg2",
							"name": "glob",
							"state": {
								"status": "completed",
								"input": {"pattern": "*.go"},
								"content": [{"type": "text", "text": "file1.go, file2.go"}]
							}
						}
					]`),
				},
			},
		}

		exportCmd := fmt.Sprintf("opencode session export %s", testSessionID)
		exportJSON, _ := json.Marshal(sessionExport)
		fakeRunner.AddCommandOutput(exportCmd, string(exportJSON))

		err := watchdog.MonitorSession(context.Background(), testSessionID)

		if err != nil {
			t.Errorf("Expected no error for different events, got: %v", err)
		}

		// Verify both events were recorded
		if len(watchdog.cycleDetector.history) != 2 {
			t.Errorf("Expected 2 events from multiple messages, got %d", len(watchdog.cycleDetector.history))
		}

		// Verify both event IDs are marked as seen
		if !watchdog.seenEventIDs["tool-msg1"] || !watchdog.seenEventIDs["tool-msg2"] {
			t.Error("Expected both event IDs to be marked as seen")
		}
	})
}

// TestWatchdogContinuousMonitoring tests the bounded continuous monitoring functionality.
func TestWatchdogContinuousMonitoring(t *testing.T) {
	controller := NewController("test-package")
	adapter := NewOpenCodeAdapter(controller)
	watchdog := NewWatchdog(controller, adapter)

	// Create a fake command runner for deterministic testing
	fakeRunner := NewFakeCommandRunner()
	adapter.SetCommandRunner(fakeRunner)

	testSessionID := "continuous-monitor-session"

	// Test 1: Continuous monitoring with terminal state detection
	t.Run("TerminalStateDetection", func(t *testing.T) {
		watchdog.seenEventIDs = make(map[string]bool)
		watchdog.cycleDetector = NewCycleDetector(100)
		// Cancelled state now managed by context

		// Create session export with completed outcome (terminal state) and a
		// completed tool part in the pinned v2.2.5 schema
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
							"id": "tool-1",
							"name": "read",
							"state": {
								"status": "completed",
								"input": {"path": "file1.go"},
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

		// Set very short polling interval for testing
		watchdog.SetPollInterval(10 * time.Millisecond)

		// Start continuous monitoring in a goroutine
		done := make(chan error, 1)
		go func() {
			done <- watchdog.MonitorSessionContinuous(context.Background(), testSessionID)
		}()

		// Wait for completion with timeout
		select {
		case err := <-done:
			if err != nil {
				t.Errorf("Expected no error for terminal state, got: %v", err)
			}
		case <-time.After(1 * time.Second):
			t.Error("Continuous monitoring did not complete within timeout")
			watchdog.CancelMonitoring()
		}

		// Verify event was ingested
		if len(watchdog.cycleDetector.history) == 0 {
			t.Error("Expected tool event to be recorded in cycle detector")
		}
	})

	// Test 2: Cancellation stops monitoring
	t.Run("CancellationStopsMonitoring", func(t *testing.T) {
		watchdog.seenEventIDs = make(map[string]bool)
		watchdog.cycleDetector = NewCycleDetector(100)
		// Cancelled state now managed by context

		// Create session export with non-terminal outcome (active state)
		sessionExport := SessionExport{
			Info: SessionInfo{
				ID:      testSessionID,
				Outcome: "running", // Non-terminal state
			},
			Messages: []Message{},
		}

		exportCmd := fmt.Sprintf("opencode session export %s", testSessionID)
		exportJSON, _ := json.Marshal(sessionExport)
		fakeRunner.AddCommandOutput(exportCmd, string(exportJSON))

		// Set polling interval for testing
		watchdog.SetPollInterval(50 * time.Millisecond)

		// Create context with cancellation for testing
		ctx, cancel := context.WithCancel(context.Background())

		// Start continuous monitoring in a goroutine
		done := make(chan error, 1)
		go func() {
			done <- watchdog.MonitorSessionContinuous(ctx, testSessionID)
		}()

		// Cancel monitoring after a short delay
		time.Sleep(25 * time.Millisecond)
		cancel() // Use context cancellation instead of watchdog.CancelMonitoring()

		// Wait for completion with timeout
		select {
		case err := <-done:
			if err == nil {
				t.Error("Expected cancellation error, got nil")
			} else if !strings.Contains(err.Error(), "cancelled") && !strings.Contains(err.Error(), "context") {
				t.Errorf("Expected cancellation or context error, got: %v", err)
			}
		case <-time.After(1 * time.Second):
			t.Error("Continuous monitoring did not complete after cancellation")
		}

		// Note: IsCancelled() now works differently with context-based cancellation
		// The old cancelled field has been removed in favor of context cancellation
	})

	// Test 3: Loop detection stops continuous monitoring
	t.Run("LoopDetectionStopsMonitoring", func(t *testing.T) {
		watchdog.seenEventIDs = make(map[string]bool)
		watchdog.cycleDetector = NewCycleDetector(100)
		// Cancelled state now managed by context

		// Create session export with repeated identical tool calls in the pinned v2.2.5 schema (loop condition)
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

		// Set polling interval for testing
		watchdog.SetPollInterval(10 * time.Millisecond)

		// Start continuous monitoring in a goroutine
		done := make(chan error, 1)
		go func() {
			done <- watchdog.MonitorSessionContinuous(context.Background(), testSessionID)
		}()

		// Wait for completion with timeout
		select {
		case err := <-done:
			if err == nil {
				t.Error("Expected loop detection error, got nil")
			} else if !strings.Contains(err.Error(), "exact command cycle") {
				t.Errorf("Expected exact cycle error, got: %v", err)
			}
		case <-time.After(1 * time.Second):
			t.Error("Continuous monitoring did not complete after loop detection")
			watchdog.CancelMonitoring()
		}
	})

	// Test 4: Polling interval bounds validation
	t.Run("PollingIntervalBounds", func(t *testing.T) {
		// Test minimum bound
		watchdog.SetPollInterval(100 * time.Millisecond) // Below minimum
		if watchdog.GetPollInterval() != 1*time.Second {
			t.Errorf("Expected polling interval to be clamped to 1s minimum, got %v", watchdog.GetPollInterval())
		}

		// Test maximum bound
		watchdog.SetPollInterval(2 * time.Minute) // Above maximum
		if watchdog.GetPollInterval() != 60*time.Second {
			t.Errorf("Expected polling interval to be clamped to 60s maximum, got %v", watchdog.GetPollInterval())
		}

		// Test valid interval
		watchdog.SetPollInterval(10 * time.Second)
		if watchdog.GetPollInterval() != 10*time.Second {
			t.Errorf("Expected polling interval to be 10s, got %v", watchdog.GetPollInterval())
		}

		// Test that SetPollIntervalForTesting bypasses bounds
		watchdog.SetPollIntervalForTesting(50 * time.Millisecond)
		if watchdog.GetPollInterval() != 50*time.Millisecond {
			t.Errorf("Expected testing interval to be 50ms, got %v", watchdog.GetPollInterval())
		}
	})

	// Test 5: Already cancelled monitoring returns error immediately
	t.Run("AlreadyCancelledMonitoring", func(t *testing.T) {
		// Create a context that's already cancelled
		ctx, cancel := context.WithCancel(context.Background())
		cancel() // Cancel immediately

		err := watchdog.MonitorSessionContinuous(ctx, testSessionID)
		if err == nil {
			t.Error("Expected cancellation error for already cancelled monitoring")
		} else if !strings.Contains(err.Error(), "cancelled") && !strings.Contains(err.Error(), "context") {
			t.Errorf("Expected cancellation or context error, got: %v", err)
		}
	})
}
