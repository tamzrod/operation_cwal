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
// correctly propagates terminal session outcomes:
// - "completed" returns nil (success)
// - "interrupted" returns a non-successful interruption error
// - "error" returns a non-successful failure error
func TestMonitorSessionContinuousTerminalOutcomes(t *testing.T) {
	controller := NewController("test-package")
	adapter := NewOpenCodeAdapter(controller)
	watchdog := NewWatchdog(controller, adapter)

	fakeRunner := NewFakeCommandRunner()
	adapter.SetCommandRunner(fakeRunner)

	testSessionID := "terminal-outcome-session"

	t.Run("CompletedOutcomeReturnsNil", func(t *testing.T) {
		watchdog.seenEventIDs = make(map[string]bool)
		watchdog.cycleDetector = NewCycleDetector(100)

		sessionExport := SessionExport{
			Info: SessionInfo{
				ID:      testSessionID,
				Outcome: "completed",
			},
			Messages: []Message{},
		}

		exportCmd := fmt.Sprintf("opencode session export %s", testSessionID)
		exportJSON, _ := json.Marshal(sessionExport)
		fakeRunner.AddCommandOutput(exportCmd, string(exportJSON))

		watchdog.SetPollIntervalForTesting(10 * time.Millisecond)

		done := make(chan error, 1)
		go func() {
			done <- watchdog.MonitorSessionContinuous(context.Background(), testSessionID)
		}()

		select {
		case err := <-done:
			if err != nil {
				t.Errorf("Expected nil for completed outcome, got: %v", err)
			}
		case <-time.After(2 * time.Second):
			t.Error("Continuous monitoring did not complete within timeout")
			watchdog.CancelMonitoring()
		}
	})

	t.Run("InterruptedOutcomeReturnsNonSuccessError", func(t *testing.T) {
		watchdog.seenEventIDs = make(map[string]bool)
		watchdog.cycleDetector = NewCycleDetector(100)

		sessionExport := SessionExport{
			Info: SessionInfo{
				ID:      testSessionID,
				Outcome: "interrupted",
			},
			Messages: []Message{},
		}

		exportCmd := fmt.Sprintf("opencode session export %s", testSessionID)
		exportJSON, _ := json.Marshal(sessionExport)
		fakeRunner.AddCommandOutput(exportCmd, string(exportJSON))

		watchdog.SetPollIntervalForTesting(10 * time.Millisecond)

		done := make(chan error, 1)
		go func() {
			done <- watchdog.MonitorSessionContinuous(context.Background(), testSessionID)
		}()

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

	t.Run("ErrorOutcomeReturnsNonSuccessError", func(t *testing.T) {
		watchdog.seenEventIDs = make(map[string]bool)
		watchdog.cycleDetector = NewCycleDetector(100)

		sessionExport := SessionExport{
			Info: SessionInfo{
				ID:      testSessionID,
				Outcome: "error",
			},
			Messages: []Message{},
		}

		exportCmd := fmt.Sprintf("opencode session export %s", testSessionID)
		exportJSON, _ := json.Marshal(sessionExport)
		fakeRunner.AddCommandOutput(exportCmd, string(exportJSON))

		watchdog.SetPollIntervalForTesting(10 * time.Millisecond)

		done := make(chan error, 1)
		go func() {
			done <- watchdog.MonitorSessionContinuous(context.Background(), testSessionID)
		}()

		select {
		case err := <-done:
			if err == nil {
				t.Error("Expected non-nil error for error outcome, got nil")
			} else if !strings.Contains(err.Error(), "error") && !strings.Contains(err.Error(), "failed") {
				t.Errorf("Expected error mentioning 'error' or 'failed', got: %v", err)
			}
		case <-time.After(2 * time.Second):
			t.Error("Continuous monitoring did not complete within timeout")
			watchdog.CancelMonitoring()
		}
	})
}