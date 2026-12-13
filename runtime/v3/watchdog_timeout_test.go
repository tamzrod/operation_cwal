package v3

import (
	"context"
	"strings"
	"testing"
	"time"
)

// TestTimeoutCancelsAndWaitsForMonitoring verifies that when a monitoring context
// times out, the monitoring goroutine exits cleanly and cancellation state is
// reported accurately through IsCancelled(). This exercises the actual production
// timeout path where executeMicrotask() must wait for the monitoring goroutine.
func TestTimeoutCancelsAndWaitsForMonitoring(t *testing.T) {
	controller := NewController("test-package")
	adapter := NewOpenCodeAdapter(controller)
	watchdog := NewWatchdog(controller, adapter)

	// Set a polling interval that will cause the monitor to be in the wait phase
	// when the timeout fires.
	watchdog.SetPollInterval(2 * time.Second)

	// Create a mock command runner that returns a non-terminal state so monitoring
	// continues until cancellation or timeout.
	mockRunner := &mockCommandRunner{
		output: `{"info":{"id":"test-session","outcome":"running"},"messages":[]}`,
	}
	adapter.SetCommandRunner(mockRunner)

	// Create context with a short timeout to simulate the production 5-minute bound.
	monitorCtx, monitorCancel := context.WithTimeout(context.Background(), 300*time.Millisecond)
	defer monitorCancel()

	// Create done channel to signal when monitoring goroutine exits (as in production).
	monitorDone := make(chan struct{})

	// Register the cancel function and context with the watchdog for accurate state reporting.
	watchdog.SetCancelFunc(monitorCancel, monitorCtx, monitorDone)

	// Start continuous monitoring in a goroutine (mirrors executeMicrotask pattern).
	monitoringComplete := make(chan error, 1)
	go func() {
		defer close(monitorDone)
		monitoringComplete <- watchdog.MonitorSessionContinuous(monitorCtx, "test-session")
	}()

	// Give it a moment to start the first poll cycle and enter the wait phase.
	time.Sleep(100 * time.Millisecond)

	// Verify that monitoring is not cancelled yet.
	if watchdog.IsCancelled() {
		t.Error("Expected monitoring not cancelled before timeout")
	}

	// Wait for the context deadline to fire.
	select {
	case <-monitorCtx.Done():
		// Deadline reached - this is the production timeout path.
	case <-time.After(1 * time.Second):
		t.Fatal("Context deadline did not fire within expected window")
	}

	// Verify that IsCancelled() now reports cancellation accurately.
	if !watchdog.IsCancelled() {
		t.Error("Expected IsCancelled() to report true after context deadline")
	}

	// Wait for the monitoring goroutine to exit (as executeMicrotask must do).
	select {
	case <-monitorDone:
		// Success - monitoring goroutine exited cleanly.
	case <-time.After(3 * time.Second):
		t.Error("Monitoring goroutine did not exit after cancellation (orphan monitor)")
	}

	// Verify that the monitoring result is a cancellation or deadline error.
	select {
	case err := <-monitoringComplete:
		if err == nil {
			t.Error("Expected cancellation or deadline error, got nil")
		} else if !strings.Contains(err.Error(), "cancelled") && !strings.Contains(err.Error(), "deadline") && !strings.Contains(err.Error(), "context") {
			t.Errorf("Expected cancellation, deadline, or context error, got: %v", err)
		}
	default:
		t.Error("Monitoring result channel not closed after done signal")
	}
}

// TestIsCancelledReportsAccurateState verifies that IsCancelled() reflects the
// actual monitoring lifecycle state rather than creating a synthetic context.
func TestIsCancelledReportsAccurateState(t *testing.T) {
	controller := NewController("test-package")
	adapter := NewOpenCodeAdapter(controller)
	watchdog := NewWatchdog(controller, adapter)

	// Initially, no monitoring is active, so IsCancelled() should return false.
	if watchdog.IsCancelled() {
		t.Error("Expected IsCancelled() to return false when no monitoring is active")
	}

	// Create a context and register it with the watchdog.
	ctx, cancel := context.WithCancel(context.Background())
	done := make(chan struct{})
	watchdog.SetCancelFunc(cancel, ctx, done)

	// Monitoring is registered but not cancelled yet.
	if watchdog.IsCancelled() {
		t.Error("Expected IsCancelled() to return false for active non-cancelled monitoring")
	}

	// Cancel the context.
	cancel()

	// Now IsCancelled() should report true because the context is done.
	if !watchdog.IsCancelled() {
		t.Error("Expected IsCancelled() to return true after context cancellation")
	}

	// Close the done channel to simulate monitoring exit.
	close(done)
}

// TestCancelMonitoringSetsCancelledFlag verifies that CancelMonitoring() sets the
// cancelled flag and invokes the registered cancel function.
func TestCancelMonitoringSetsCancelledFlag(t *testing.T) {
	controller := NewController("test-package")
	adapter := NewOpenCodeAdapter(controller)
	watchdog := NewWatchdog(controller, adapter)

	ctx, cancel := context.WithCancel(context.Background())
	done := make(chan struct{})
	watchdog.SetCancelFunc(cancel, ctx, done)

	// Initially not cancelled.
	if watchdog.IsCancelled() {
		t.Error("Expected IsCancelled() to return false before CancelMonitoring()")
	}

	// Call CancelMonitoring().
	watchdog.CancelMonitoring()

	// Now IsCancelled() should return true because the cancelled flag is set.
	if !watchdog.IsCancelled() {
		t.Error("Expected IsCancelled() to return true after CancelMonitoring()")
	}

	// Verify that the context was also cancelled.
	select {
	case <-ctx.Done():
		// Success - context was cancelled.
	default:
		t.Error("Expected context to be cancelled after CancelMonitoring()")
	}

	close(done)
}

// TestProductionTimeoutPathWithBlockedExport verifies that the production timeout
// path works correctly even when an export is blocked, ensuring no orphan monitors.
func TestProductionTimeoutPathWithBlockedExport(t *testing.T) {
	controller := NewController("test-package")
	adapter := NewOpenCodeAdapter(controller)
	watchdog := NewWatchdog(controller, adapter)

	// Create a blocking command runner that simulates a slow export.
	blockingRunner := &blockingCommandRunner{
		blockChan: make(chan struct{}),
	}
	adapter.SetCommandRunner(blockingRunner)

	// Create context with a short timeout.
	monitorCtx, monitorCancel := context.WithTimeout(context.Background(), 200*time.Millisecond)
	defer monitorCancel()

	monitorDone := make(chan struct{})
	watchdog.SetCancelFunc(monitorCancel, monitorCtx, monitorDone)

	// Start monitoring in a goroutine.
	monitoringComplete := make(chan error, 1)
	go func() {
		defer close(monitorDone)
		monitoringComplete <- watchdog.MonitorSessionContinuous(monitorCtx, "test-session")
	}()

	// Give it a moment to start the export.
	time.Sleep(50 * time.Millisecond)

	// Wait for the context deadline to fire (without unblocking the runner first).
	select {
	case <-monitorCtx.Done():
		// Deadline reached.
	case <-time.After(1 * time.Second):
		t.Fatal("Context deadline did not fire within expected window")
	}

	// Verify cancellation state is reported accurately.
	if !watchdog.IsCancelled() {
		t.Error("Expected IsCancelled() to return true after timeout")
	}

	// Wait for the monitoring goroutine to exit (production requirement).
	select {
	case <-monitorDone:
		// Success - no orphan monitor.
	case <-time.After(3 * time.Second):
		t.Error("Monitoring goroutine did not exit after cancellation (orphan monitor)")
	}

	// Verify the result is an error (export failure or cancellation).
	select {
	case err := <-monitoringComplete:
		if err == nil {
			t.Error("Expected error from blocked export or cancellation, got nil")
		}
		// The error can be either an export failure or a cancellation error.
		// Both are acceptable outcomes when the context is cancelled during a blocked export.
	default:
		t.Error("Monitoring result channel not closed after done signal")
	}

	// Unblock the runner so it can return (cleanup for test).
	close(blockingRunner.blockChan)
}
