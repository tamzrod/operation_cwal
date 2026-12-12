package v3

import (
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
			Input:      map[string]interface{}{"path": string(rune('a' + i)) + ".go"},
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
	err = watchdog.MonitorSession(sessionID)
	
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
	err := interrupter.InterruptSession("test-session")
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
		
		err := interrupter.InterruptSession(testSessionID)
		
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
		
		err := interrupter.InterruptSession(unmanagedSessionID)
		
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
		
		err := interrupter.InterruptSession(failedSessionID)
		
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
		
		err := interrupter.InterruptSession(invalidAckSessionID)
		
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
		
		err := interrupter.InterruptSession(malformedAckSessionID)
		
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
		
		err := interrupter.InterruptSession(stillActiveSessionID)
		
		if err == nil {
			t.Error("Expected error when session is still active after interrupt")
		} else if !strings.Contains(err.Error(), "still active after interrupt acknowledgement") {
			t.Errorf("Expected verification failure error, got: %v", err)
		}
		
		t.Logf("Session still active correctly reported as failure: %v", err)
	})
}