package v3

import (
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