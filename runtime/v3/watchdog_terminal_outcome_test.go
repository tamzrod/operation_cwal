package v3

import (
	"context"
	"encoding/json"
	"fmt"
	"strings"
	"testing"
	"time"
)

// TestMonitorSessionContinuousTerminalOutcomes verifies that MonitorSessionContinuous
// correctly propagates the verified OpenCode v2.2.5 terminal session outcomes:
// - "succeeded" returns nil (success)
// - "interrupted" returns a non-successful interruption error
// - "failed" returns a non-successful failure error
// - legacy/unknown values are not terminal and keep monitoring until cancelled
func TestMonitorSessionContinuousTerminalOutcomes(t *testing.T) {
	controller := NewController("test-package")
	adapter := NewOpenCodeAdapter(controller)
	watchdog := NewWatchdog(controller, adapter)

	fakeRunner := NewFakeCommandRunner()
	adapter.SetCommandRunner(fakeRunner)

	testSessionID := "terminal-outcome-session"

	runMonitor := func(t *testing.T, ctx context.Context, outcome string) <-chan error {
		t.Helper()

		watchdog.seenEventIDs = make(map[string]bool)
		watchdog.cycleDetector = NewCycleDetector(100)

		sessionExport := SessionExport{
			Info: SessionInfo{
				ID:      testSessionID,
				Outcome: outcome,
			},
			Messages: []Message{},
		}

		exportCmd := fmt.Sprintf("opencode session export %s", testSessionID)
		exportJSON, _ := json.Marshal(sessionExport)
		fakeRunner.AddCommandOutput(exportCmd, string(exportJSON))

		watchdog.SetPollIntervalForTesting(10 * time.Millisecond)

		done := make(chan error, 1)
		go func() {
			done <- watchdog.MonitorSessionContinuous(ctx, testSessionID)
		}()

		return done
	}

	t.Run("SucceededOutcomeReturnsNil", func(t *testing.T) {
		done := runMonitor(t, context.Background(), SessionOutcomeSucceeded)

		select {
		case err := <-done:
			if err != nil {
				t.Errorf("Expected nil for succeeded outcome, got: %v", err)
			}
		case <-time.After(2 * time.Second):
			t.Error("Continuous monitoring did not complete within timeout")
			watchdog.CancelMonitoring()
		}
	})

	t.Run("InterruptedOutcomeReturnsNonSuccessError", func(t *testing.T) {
		done := runMonitor(t, context.Background(), SessionOutcomeInterrupted)

		select {
		case err := <-done:
			if err == nil {
				t.Error("Expected non-nil error for interrupted outcome, got nil")
			} else if !strings.Contains(err.Error(), "interrupted") {
				t.Errorf("Expected error mentioning 'interrupted', got: %v", err)
			}
		case <-time.After(2 * time.Second):
			t.Error("Continuous monitoring did not complete within timeout")
			watchdog.CancelMonitoring()
		}
	})

	t.Run("FailedOutcomeReturnsNonSuccessError", func(t *testing.T) {
		done := runMonitor(t, context.Background(), SessionOutcomeFailed)

		select {
		case err := <-done:
			if err == nil {
				t.Error("Expected non-nil error for failed outcome, got nil")
			} else if !strings.Contains(err.Error(), "failed") {
				t.Errorf("Expected error mentioning 'failed', got: %v", err)
			}
		case <-time.After(2 * time.Second):
			t.Error("Continuous monitoring did not complete within timeout")
			watchdog.CancelMonitoring()
		}
	})

	t.Run("LegacyCompletedOutcomeIsNotTerminal", func(t *testing.T) {
		ctx, cancel := context.WithCancel(context.Background())
		defer cancel()
		done := runMonitor(t, ctx, "completed")

		// A legacy value must not terminate monitoring. Give the loop several
		// poll intervals to prove it is still running, then cancel it.
		select {
		case err := <-done:
			t.Fatalf("Legacy 'completed' outcome was treated as terminal: %v", err)
		case <-time.After(100 * time.Millisecond):
		}

		cancel()

		select {
		case err := <-done:
			if err == nil {
				t.Error("Expected cancellation error after non-terminal outcome, got nil")
			} else if !strings.Contains(err.Error(), "cancelled") {
				t.Errorf("Expected cancellation error, got: %v", err)
			}
		case <-time.After(2 * time.Second):
			t.Error("Continuous monitoring did not stop after cancellation")
		}
	})
}
