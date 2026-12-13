package main

import (
	"context"
	"strings"
	"testing"
	"time"

	v3 "github.com/tamzrod/operation_cwal/runtime/v3"
)

// TestCheckCompletedRequestBudget verifies the pre-execution budget gate that
// consumes completed-request delayed feedback instead of demanding unavailable
// live per-request occupancy. All cases exercise the production adapter method
// through a deterministic fake command runner.
func TestCheckCompletedRequestBudget(t *testing.T) {
	t.Run("fresh_telemetry_below_target_allows_execution", func(t *testing.T) {
		// 5000 + 3000 + 1000 = 9000 tokens, below the 16K warning threshold.
		export := createSessionExport(t, "budget-session-1", "", 5000, 3000, 1000, time.Now())
		adapter := createTestAdapter(t, export)

		result, err := adapter.CheckCompletedRequestBudget(context.Background(), "budget-session-1")
		if err != nil {
			t.Fatalf("unexpected error: %v", err)
		}
		if !result.WithinBudget {
			t.Errorf("expected within budget, got reason: %s", result.Reason)
		}
		if !result.Enforceable {
			t.Error("expected enforceable decision for fresh telemetry")
		}
		if result.Occupancy != 9000 {
			t.Errorf("expected occupancy 9000, got %d", result.Occupancy)
		}
	})

	t.Run("fresh_telemetry_at_target_blocks_execution", func(t *testing.T) {
		// 18000 + 1500 + 700 = 20200 tokens, at/above the 20K target.
		export := createSessionExport(t, "budget-session-2", "", 18000, 1500, 700, time.Now())
		adapter := createTestAdapter(t, export)

		result, err := adapter.CheckCompletedRequestBudget(context.Background(), "budget-session-2")
		if err != nil {
			t.Fatalf("unexpected error: %v", err)
		}
		if result.WithinBudget {
			t.Error("expected budget exceeded for fresh telemetry at target")
		}
		if !result.Enforceable {
			t.Error("expected enforceable decision for fresh telemetry")
		}
		if result.Occupancy != 20200 {
			t.Errorf("expected occupancy 20200, got %d", result.Occupancy)
		}
	})

	t.Run("stale_telemetry_does_not_block_execution", func(t *testing.T) {
		// High occupancy but stale: delayed feedback must not block.
		oldTime := time.Now().Add(-2 * time.Minute)
		export := createSessionExport(t, "budget-session-3", "", 25000, 2000, 1000, oldTime)
		adapter := createTestAdapter(t, export)

		result, err := adapter.CheckCompletedRequestBudget(context.Background(), "budget-session-3")
		if err != nil {
			t.Fatalf("unexpected error: %v", err)
		}
		if !result.WithinBudget {
			t.Error("stale telemetry must not block execution")
		}
		if result.Enforceable {
			t.Error("stale telemetry must be explicitly non-enforceable")
		}
		if !strings.Contains(result.Reason, "not enforceable") {
			t.Errorf("expected explicit non-enforceable reason, got: %s", result.Reason)
		}
	})

	t.Run("missing_telemetry_does_not_block_execution", func(t *testing.T) {
		export := createSessionExportWithNoMessages(t, "budget-session-4", "")
		adapter := createTestAdapter(t, export)

		result, err := adapter.CheckCompletedRequestBudget(context.Background(), "budget-session-4")
		if err != nil {
			t.Fatalf("unexpected error: %v", err)
		}
		if !result.WithinBudget {
			t.Error("missing telemetry must not block execution")
		}
		if result.Enforceable {
			t.Error("missing telemetry must be explicitly non-enforceable")
		}
		if !strings.Contains(result.Reason, "not enforceable") {
			t.Errorf("expected explicit non-enforceable reason, got: %s", result.Reason)
		}
	})

	t.Run("unsupported_session_outcome_fails_closed", func(t *testing.T) {
		// A present unsupported outcome is a schema violation and must fail
		// closed rather than being treated as unavailable feedback.
		export := createSessionExport(t, "budget-session-5", "running", 1000, 100, 100, time.Now())
		adapter := createTestAdapter(t, export)

		_, err := adapter.CheckCompletedRequestBudget(context.Background(), "budget-session-5")
		if err == nil {
			t.Error("expected INVALID error for unsupported session outcome")
		} else if !strings.Contains(err.Error(), "INVALID") {
			t.Errorf("expected INVALID diagnostic, got: %v", err)
		}
	})

	t.Run("warning_threshold_reported_but_not_blocking", func(t *testing.T) {
		// 15000 + 800 + 200 = 16000 tokens, at the warning threshold but below target.
		export := createSessionExport(t, "budget-session-6", "", 15000, 800, 200, time.Now())
		adapter := createTestAdapter(t, export)

		result, err := adapter.CheckCompletedRequestBudget(context.Background(), "budget-session-6")
		if err != nil {
			t.Fatalf("unexpected error: %v", err)
		}
		if !result.WithinBudget {
			t.Error("warning threshold must not block execution")
		}
		if !strings.Contains(result.Reason, "warning") {
			t.Errorf("expected warning in reason, got: %s", result.Reason)
		}
	})
}

// TestCheckContextBudgetStillFailsClosed verifies the legacy live-occupancy
// gate was not weakened: it still fails closed because per-request live
// occupancy is unavailable in the export format.
func TestCheckContextBudgetStillFailsClosed(t *testing.T) {
	export := createSessionExport(t, "budget-session-7", "", 1000, 100, 100, time.Now())
	adapter := createTestAdapter(t, export)

	withinBudget, err := adapter.CheckContextBudget(context.Background(), "budget-session-7")
	if err == nil {
		t.Error("expected fail-closed error from live-occupancy gate")
	} else if !strings.Contains(err.Error(), "UNKNOWN") {
		t.Errorf("expected explicit UNKNOWN diagnostic, got: %v", err)
	}
	if withinBudget {
		t.Error("live-occupancy gate must not report within budget when occupancy is unknown")
	}
}

// TestExecuteMicrotaskBudgetGateIntegration verifies the production execution
// path uses completed-request delayed feedback rather than the unreachable
// live-occupancy gate. It exercises the same gate sequence executeMicrotask
// performs, using the production adapter method.
func TestExecuteMicrotaskBudgetGateIntegration(t *testing.T) {
	t.Run("trip_blocks_before_monitoring", func(t *testing.T) {
		export := createSessionExport(t, "gate-session-1", "", 18000, 1500, 700, time.Now())
		adapter := createTestAdapter(t, export)

		result, err := adapter.CheckCompletedRequestBudget(context.Background(), "gate-session-1")
		if err != nil {
			t.Fatalf("unexpected error: %v", err)
		}
		if result.WithinBudget {
			t.Error("tripping telemetry must block the execution path")
		}

		// The authoritative decision switch must agree: trip.
		telemetry, err := adapter.GetCompletedRequestTelemetry(context.Background(), "gate-session-1")
		if err != nil {
			t.Fatalf("unexpected error: %v", err)
		}
		budgetEnforcer := v3.NewContextBudgetEnforcer()
		decision := budgetEnforcer.EvaluateCompletedRequest(telemetry)
		if decision.Decision != v3.CompletedRequestDecisionTrip {
			t.Errorf("expected trip decision, got %s", decision.Decision)
		}
	})

	t.Run("unavailable_feedback_proceeds_to_monitoring", func(t *testing.T) {
		export := createSessionExportWithNoMessages(t, "gate-session-2", "")
		adapter := createTestAdapter(t, export)

		result, err := adapter.CheckCompletedRequestBudget(context.Background(), "gate-session-2")
		if err != nil {
			t.Fatalf("unexpected error: %v", err)
		}
		if !result.WithinBudget || result.Enforceable {
			t.Errorf("unavailable feedback must proceed non-enforceable, got within=%v enforceable=%v", result.WithinBudget, result.Enforceable)
		}
	})
}
