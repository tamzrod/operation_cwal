package main

import (
	"context"
	"encoding/json"
	"fmt"
	"strings"
	"testing"
	"time"

	v3 "github.com/tamzrod/operation_cwal/runtime/v3"
)

// TestCompletedRequestTelemetryIntegration verifies that completed-request telemetry
// is properly integrated into the runtime execution flow and provides delayed feedback
// for context budget enforcement.
func TestCompletedRequestTelemetryIntegration(t *testing.T) {
	t.Run("fresh_telemetry_within_budget_allows_execution", func(t *testing.T) {
		// Create a session export with fresh completed-request telemetry within budget
		// Using values well below 16K warning threshold: 5000 + 3000 + 1000 = 9000 tokens
		export := createSessionExport(t, "test-session-1", "succeeded", 5000, 3000, 1000, time.Now())

		adapter := createTestAdapter(t, export)
		budgetEnforcer := v3.NewContextBudgetEnforcer()

		// Extract telemetry
		ctx := context.Background()
		now := time.Now()
		telemetry, err := adapter.GetCompletedRequestTelemetryAt(ctx, "test-session-1", now, v3.DefaultCompletedRequestMaxAge)
		if err != nil {
			t.Fatalf("failed to extract telemetry: %v", err)
		}

		// Evaluate budget decision
		decision := budgetEnforcer.EvaluateCompletedRequest(telemetry)

		// Verify decision is within budget
		if decision.Decision != v3.CompletedRequestDecisionVerified {
			t.Errorf("expected verified decision, got %s: %s", decision.Decision, decision.Reason)
		}
		if decision.Trip {
			t.Error("telemetry should not trip budget when within limits")
		}
		if decision.Warning {
			t.Error("telemetry should not trigger warning when within limits")
		}
	})

	t.Run("fresh_telemetry_at_warning_threshold_triggers_warning", func(t *testing.T) {
		// Create a session export with fresh telemetry at warning threshold (16K)
		export := createSessionExport(t, "test-session-2", "succeeded", 15000, 800, 200, time.Now())

		adapter := createTestAdapter(t, export)
		budgetEnforcer := v3.NewContextBudgetEnforcer()

		// Extract telemetry
		ctx := context.Background()
		now := time.Now()
		telemetry, err := adapter.GetCompletedRequestTelemetryAt(ctx, "test-session-2", now, v3.DefaultCompletedRequestMaxAge)
		if err != nil {
			t.Fatalf("failed to extract telemetry: %v", err)
		}

		// Evaluate budget decision
		decision := budgetEnforcer.EvaluateCompletedRequest(telemetry)

		// Verify warning is triggered
		if decision.Decision != v3.CompletedRequestDecisionWarning {
			t.Errorf("expected warning decision, got %s: %s", decision.Decision, decision.Reason)
		}
		if !decision.Warning {
			t.Error("warning flag should be set at 16K threshold")
		}
		if decision.Trip {
			t.Error("trip flag should not be set at warning threshold")
		}
	})

	t.Run("fresh_telemetry_at_trip_threshold_blocks_execution", func(t *testing.T) {
		// Create a session export with fresh telemetry at trip threshold (20K)
		export := createSessionExport(t, "test-session-3", "succeeded", 18000, 1500, 700, time.Now())

		adapter := createTestAdapter(t, export)
		budgetEnforcer := v3.NewContextBudgetEnforcer()

		// Extract telemetry
		ctx := context.Background()
		now := time.Now()
		telemetry, err := adapter.GetCompletedRequestTelemetryAt(ctx, "test-session-3", now, v3.DefaultCompletedRequestMaxAge)
		if err != nil {
			t.Fatalf("failed to extract telemetry: %v", err)
		}

		// Evaluate budget decision
		decision := budgetEnforcer.EvaluateCompletedRequest(telemetry)

		// Verify trip is triggered
		if decision.Decision != v3.CompletedRequestDecisionTrip {
			t.Errorf("expected trip decision, got %s: %s", decision.Decision, decision.Reason)
		}
		if !decision.Trip {
			t.Error("trip flag should be set at 20K threshold")
		}
		if !decision.Warning {
			t.Error("warning flag should also be set when tripped")
		}
	})

	t.Run("stale_telemetry_does_not_block_execution", func(t *testing.T) {
		// Create a session export with stale telemetry (older than 60s)
		oldTime := time.Now().Add(-2 * time.Minute)
		export := createSessionExport(t, "test-session-4", "succeeded", 25000, 2000, 1000, oldTime)

		adapter := createTestAdapter(t, export)
		budgetEnforcer := v3.NewContextBudgetEnforcer()

		// Extract telemetry with current time
		ctx := context.Background()
		now := time.Now()
		telemetry, err := adapter.GetCompletedRequestTelemetryAt(ctx, "test-session-4", now, v3.DefaultCompletedRequestMaxAge)
		if err != nil {
			t.Fatalf("failed to extract telemetry: %v", err)
		}

		// Evaluate budget decision
		decision := budgetEnforcer.EvaluateCompletedRequest(telemetry)

		// Verify stale decision and non-enforceable
		if decision.Decision != v3.CompletedRequestDecisionStale {
			t.Errorf("expected stale decision, got %s: %s", decision.Decision, decision.Reason)
		}
		if decision.Enforceable {
			t.Error("stale telemetry should not be enforceable")
		}
		if decision.Trip {
			t.Error("stale telemetry should not trip budget even if occupancy is high")
		}
	})

	t.Run("missing_telemetry_does_not_block_execution", func(t *testing.T) {
		// Create a session export with no completed assistant messages
		export := createSessionExportWithNoMessages(t, "test-session-5", "succeeded")

		adapter := createTestAdapter(t, export)
		budgetEnforcer := v3.NewContextBudgetEnforcer()

		// Extract telemetry
		ctx := context.Background()
		now := time.Now()
		telemetry, err := adapter.GetCompletedRequestTelemetryAt(ctx, "test-session-5", now, v3.DefaultCompletedRequestMaxAge)
		if err != nil {
			t.Fatalf("failed to extract telemetry: %v", err)
		}

		// Evaluate budget decision
		decision := budgetEnforcer.EvaluateCompletedRequest(telemetry)

		// Verify unknown decision and non-enforceable
		if decision.Decision != v3.CompletedRequestDecisionUnknown {
			t.Errorf("expected unknown decision, got %s: %s", decision.Decision, decision.Reason)
		}
		if decision.Enforceable {
			t.Error("missing telemetry should not be enforceable")
		}
		if decision.Trip {
			t.Error("missing telemetry should not trip budget")
		}
	})

	t.Run("unsupported_session_outcome_rejected", func(t *testing.T) {
		// "running" is not a value in the verified v2.2.5 schema (the outcome
		// is absent until terminal), so a present unsupported value must fail
		// closed rather than being accepted as in-flight.
		export := createSessionExport(t, "test-session-6", "running", 10000, 5000, 2000, time.Now())

		adapter := createTestAdapter(t, export)

		// Attempt to extract telemetry - should fail
		ctx := context.Background()
		now := time.Now()
		_, err := adapter.GetCompletedRequestTelemetryAt(ctx, "test-session-6", now, v3.DefaultCompletedRequestMaxAge)
		if err == nil {
			t.Error("expected error for unsupported session outcome, got nil")
		}
	})

	t.Run("interrupted_session_outcome_accepted", func(t *testing.T) {
		// Create a session export with interrupted outcome (terminal)
		export := createSessionExport(t, "test-session-7", "interrupted", 12000, 6000, 2500, time.Now())

		adapter := createTestAdapter(t, export)
		budgetEnforcer := v3.NewContextBudgetEnforcer()

		// Extract telemetry - should succeed for terminal outcome
		ctx := context.Background()
		now := time.Now()
		telemetry, err := adapter.GetCompletedRequestTelemetryAt(ctx, "test-session-7", now, v3.DefaultCompletedRequestMaxAge)
		if err != nil {
			t.Fatalf("failed to extract telemetry for interrupted session: %v", err)
		}

		// Evaluate budget decision
		decision := budgetEnforcer.EvaluateCompletedRequest(telemetry)

		// Verify decision is made (interrupted is terminal, so telemetry should be available)
		if decision.Decision == v3.CompletedRequestDecisionUnknown && decision.Reason != "" {
			t.Errorf("interrupted session should have available telemetry, got unknown: %s", decision.Reason)
		}
	})
}

// Helper functions to create test fixtures

func createSessionExport(t *testing.T, sessionID, outcome string, inputTokens, cacheRead, cacheWrite int, completedAt time.Time) *v3.SessionExport {
	t.Helper()

	return &v3.SessionExport{
		Info: v3.SessionInfo{
			ID:      sessionID,
			Outcome: outcome,
		},
		Messages: []v3.Message{
			{
				ID:   "msg-1",
				Type: "assistant",
				Time: v3.MessageTime{
					Completed: completedAt.UnixMilli(),
				},
				Tokens: &v3.MessageTokens{
					Input:  &inputTokens,
					Output: &inputTokens, // Use same value for simplicity
					Cache: &v3.MessageCacheTokens{
						Read:  &cacheRead,
						Write: &cacheWrite,
					},
				},
			},
		},
	}
}

func createSessionExportWithNoMessages(t *testing.T, sessionID, outcome string) *v3.SessionExport {
	t.Helper()

	return &v3.SessionExport{
		Info: v3.SessionInfo{
			ID:      sessionID,
			Outcome: outcome,
		},
		Messages: []v3.Message{},
	}
}

func createTestAdapter(t *testing.T, export *v3.SessionExport) *v3.OpenCodeAdapter {
	t.Helper()

	controller := v3.NewController("test-package")
	adapter := v3.NewOpenCodeAdapter(controller)

	// Register the session as managed
	adapter.AddManagedSession(export.Info.ID)

	// Inject the fake export using a custom command runner
	fakeRunner := &fakeCommandRunner{
		exports: map[string]*v3.SessionExport{
			export.Info.ID: export,
		},
	}
	adapter.SetCommandRunner(fakeRunner)

	return adapter
}

// fakeCommandRunner implements CommandRunner for deterministic testing
type fakeCommandRunner struct {
	exports map[string]*v3.SessionExport
}

func (f *fakeCommandRunner) Run(command string) (string, error) {
	return f.RunContext(context.Background(), command)
}

func (f *fakeCommandRunner) RunContext(ctx context.Context, command string) (string, error) {
	// Handle export command: "opencode session export <session-id>"
	if len(command) > 0 && command[:8] == "opencode" {
		// Parse the command to extract session ID
		parts := strings.Fields(command)
		if len(parts) >= 3 && parts[1] == "session" && parts[2] == "export" {
			sessionID := parts[3]
			export, exists := f.exports[sessionID]
			if !exists {
				return "", fmt.Errorf("session %s not found", sessionID)
			}

			data, err := json.Marshal(export)
			if err != nil {
				return "", err
			}
			return string(data), nil
		}
	}

	return "", fmt.Errorf("unexpected command: %s", command)
}
