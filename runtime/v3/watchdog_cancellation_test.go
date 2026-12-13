package v3

import (
	"context"
	"fmt"
	"sync"
	"testing"
	"time"
)

// TestCancellationWhileWaiting tests that monitoring can be cancelled while waiting for the next poll interval.
func TestCancellationWhileWaiting(t *testing.T) {
	controller := NewController("test-package")
	adapter := NewOpenCodeAdapter(controller)
	watchdog := NewWatchdog(controller, adapter)
	
	// Set a longer polling interval to ensure we're in the wait phase
	watchdog.SetPollInterval(2 * time.Second)
	
	// Create a mock command runner that returns a non-terminal state
	mockRunner := &mockCommandRunner{
		output: `{"info":{"id":"test-session","outcome":"running"},"messages":[]}`,
	}
	adapter.SetCommandRunner(mockRunner)
	
	// Create context with cancellation
	ctx, cancel := context.WithCancel(context.Background())
	
	// Start monitoring in a goroutine
	monitoringComplete := make(chan error, 1)
	go func() {
		monitoringComplete <- watchdog.MonitorSessionContinuous(ctx, "test-session")
	}()
	
	// Give it a moment to start the first poll cycle
	time.Sleep(100 * time.Millisecond)
	
	// Cancel monitoring while it's waiting
	cancel()
	
	// Wait for monitoring to complete with timeout
	select {
	case err := <-monitoringComplete:
		if err == nil {
			t.Error("Expected cancellation error, got nil")
		} else if !contains(err.Error(), "cancelled") && !contains(err.Error(), "context") {
			t.Errorf("Expected cancellation or context error, got: %v", err)
		}
	case <-time.After(3 * time.Second):
		t.Error("Monitoring did not exit after cancellation within timeout")
	}
}

// TestCancellationWhileExportBlocked tests that monitoring can be cancelled while an export is blocked.
func TestCancellationWhileExportBlocked(t *testing.T) {
	controller := NewController("test-package")
	adapter := NewOpenCodeAdapter(controller)
	watchdog := NewWatchdog(controller, adapter)
	
	// Create a mock command runner that blocks indefinitely
	blockingRunner := &blockingCommandRunner{
		blockChan: make(chan struct{}),
	}
	adapter.SetCommandRunner(blockingRunner)
	
	// Create context with cancellation
	ctx, cancel := context.WithCancel(context.Background())
	
	// Start monitoring in a goroutine
	monitoringComplete := make(chan error, 1)
	go func() {
		monitoringComplete <- watchdog.MonitorSessionContinuous(ctx, "test-session")
	}()
	
	// Give it a moment to start the export
	time.Sleep(100 * time.Millisecond)
	
	// Cancel monitoring while export is blocked (without unblocking the runner first)
	cancel()
	
	// Wait for monitoring to complete with timeout
	select {
	case err := <-monitoringComplete:
		if err == nil {
			t.Error("Expected cancellation error, got nil")
		} else if !contains(err.Error(), "cancelled") && !contains(err.Error(), "context") {
			t.Errorf("Expected cancellation or context error, got: %v", err)
		}
	case <-time.After(3 * time.Second):
		t.Error("Monitoring did not exit after cancellation within timeout")
	}
	
	// Unblock the runner so it can return (cleanup for test)
	close(blockingRunner.blockChan)
}

// TestDeadlineExit tests that monitoring exits when the context deadline is reached.
func TestDeadlineExit(t *testing.T) {
	controller := NewController("test-package")
	adapter := NewOpenCodeAdapter(controller)
	watchdog := NewWatchdog(controller, adapter)
	
	// Set a short polling interval
	watchdog.SetPollInterval(1 * time.Second)
	
	// Create a mock command runner that returns a non-terminal state
	mockRunner := &mockCommandRunner{
		output: `{"info":{"id":"test-session","outcome":"running"},"messages":[]}`,
	}
	adapter.SetCommandRunner(mockRunner)
	
	// Create context with a short deadline
	ctx, cancel := context.WithTimeout(context.Background(), 500*time.Millisecond)
	defer cancel()
	
	// Start monitoring in a goroutine
	monitoringComplete := make(chan error, 1)
	go func() {
		monitoringComplete <- watchdog.MonitorSessionContinuous(ctx, "test-session")
	}()
	
	// Wait for monitoring to complete with timeout
	select {
	case err := <-monitoringComplete:
		if err == nil {
			t.Error("Expected deadline error, got nil")
		} else if !contains(err.Error(), "deadline") && !contains(err.Error(), "context") {
			t.Errorf("Expected deadline or context error, got: %v", err)
		}
	case <-time.After(2 * time.Second):
		t.Error("Monitoring did not exit after deadline within timeout")
	}
}

// TestNoOrphanMonitor tests that monitoring goroutine exits cleanly when cancelled.
func TestNoOrphanMonitor(t *testing.T) {
	controller := NewController("test-package")
	adapter := NewOpenCodeAdapter(controller)
	watchdog := NewWatchdog(controller, adapter)
	
	// Set a longer polling interval
	watchdog.SetPollInterval(2 * time.Second)
	
	// Create context with cancellation
	ctx, cancel := context.WithCancel(context.Background())
	
	var wg sync.WaitGroup
	wg.Add(1)
	
	// Start monitoring in a goroutine
	go func() {
		defer wg.Done()
		watchdog.MonitorSessionContinuous(ctx, "test-session")
	}()
	
	// Give it a moment to start
	time.Sleep(100 * time.Millisecond)
	
	// Cancel monitoring
	cancel()
	
	// Wait for the goroutine to exit with timeout
	done := make(chan struct{})
	go func() {
		wg.Wait()
		close(done)
	}()
	
	select {
	case <-done:
		// Success - goroutine exited cleanly
	case <-time.After(3 * time.Second):
		t.Error("Monitoring goroutine did not exit after cancellation (orphan monitor)")
	}
}

// TestExistingIntervalBehaviorRegression tests that existing interval bounds still work.
func TestExistingIntervalBehaviorRegression(t *testing.T) {
	controller := NewController("test-package")
	adapter := NewOpenCodeAdapter(controller)
	watchdog := NewWatchdog(controller, adapter)
	
	// Test minimum bound
	watchdog.SetPollInterval(500 * time.Millisecond) // Below minimum
	if watchdog.GetPollInterval() != 1*time.Second {
		t.Errorf("Expected minimum interval to be clamped to 1s, got %v", watchdog.GetPollInterval())
	}
	
	// Test maximum bound
	watchdog.SetPollInterval(90 * time.Second) // Above maximum
	if watchdog.GetPollInterval() != 60*time.Second {
		t.Errorf("Expected maximum interval to be clamped to 60s, got %v", watchdog.GetPollInterval())
	}
	
	// Test normal value
	watchdog.SetPollInterval(5 * time.Second)
	if watchdog.GetPollInterval() != 5*time.Second {
		t.Errorf("Expected interval to be 5s, got %v", watchdog.GetPollInterval())
	}
}

// TestTerminalStateBehaviorRegression tests that terminal state detection still works.
func TestTerminalStateBehaviorRegression(t *testing.T) {
	controller := NewController("test-package")
	adapter := NewOpenCodeAdapter(controller)
	watchdog := NewWatchdog(controller, adapter)
	
	// Create a mock command runner that returns terminal state
	terminalRunner := &terminalStateCommandRunner{
		outcome: "completed",
	}
	adapter.SetCommandRunner(terminalRunner)
	
	ctx := context.Background()
	
	// Monitor should return nil when session reaches terminal state
	err := watchdog.MonitorSessionContinuous(ctx, "test-session")
	if err != nil {
		t.Errorf("Expected no error for terminal state, got: %v", err)
	}
}

// blockingCommandRunner is a mock command runner that blocks indefinitely.
type blockingCommandRunner struct {
	blockChan chan struct{}
}

func (r *blockingCommandRunner) Run(command string) (string, error) {
	<-r.blockChan // Block until unblocked
	return "", fmt.Errorf("command blocked")
}

func (r *blockingCommandRunner) RunContext(ctx context.Context, command string) (string, error) {
	select {
	case <-ctx.Done():
		return "", ctx.Err()
	case <-r.blockChan:
		return "", fmt.Errorf("command blocked")
	}
}

// terminalStateCommandRunner is a mock command runner that returns terminal state.
type terminalStateCommandRunner struct {
	outcome string
}

func (r *terminalStateCommandRunner) Run(command string) (string, error) {
	return r.createTerminalExport(), nil
}

func (r *terminalStateCommandRunner) RunContext(ctx context.Context, command string) (string, error) {
	select {
	case <-ctx.Done():
		return "", ctx.Err()
	default:
		return r.createTerminalExport(), nil
	}
}

func (r *terminalStateCommandRunner) createTerminalExport() string {
	return fmt.Sprintf(`{
		"info": {
			"id": "test-session",
			"outcome": "%s",
			"time": {"created": 1234567890, "updated": 1234567890}
		},
		"messages": []
	}`, r.outcome)
}

// mockCommandRunner is a mock command runner that returns a configurable output.
type mockCommandRunner struct {
	output string
}

func (r *mockCommandRunner) Run(command string) (string, error) {
	return r.output, nil
}

func (r *mockCommandRunner) RunContext(ctx context.Context, command string) (string, error) {
	select {
	case <-ctx.Done():
		return "", ctx.Err()
	default:
		return r.output, nil
	}
}

// Helper function to check if a string contains a substring.
func contains(s, substr string) bool {
	return len(s) >= len(substr) && s[len(s)-len(substr):] == substr || 
	       len(s) > len(substr) && (s[:len(substr)] == substr || 
	       func() bool {
	       	for i := 0; i <= len(s)-len(substr); i++ {
	       		if s[i:i+len(substr)] == substr {
	       			return true
	       		}
	       	}
	       	return false
	       }())
}