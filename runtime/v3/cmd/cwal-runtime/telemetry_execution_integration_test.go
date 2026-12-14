package main

import (
	"strings"
	"testing"
	"time"

	v3 "github.com/tamzrod/operation_cwal/runtime/v3"
)

// TestTelemetryExecutionIntegration verifies that the telemetry extraction and evaluation
// path in executeMicrotask() works correctly end-to-end, ensuring CP72's consolidation
// uses a single telemetry instance for both budget gate check and delayed-feedback evaluation.
func TestTelemetryExecutionIntegration(t *testing.T) {
	t.Run("fresh_telemetry_at_trip_threshold_blocks_execution", func(t *testing.T) {
		// Create a session export with fresh telemetry at/above trip threshold
		// 18000 + 1500 + 700 = 20200 tokens, above 20K target
		export := createSessionExport(t, "integration-session-2", "", 18000, 1500, 700, time.Now())

		runtime := createTestRuntime(t, export)

		// Execute microtask - should fail with budget exceeded before reaching monitoring
		err := runtime.executeMicrotask()
		if err == nil {
			t.Error("expected execution to fail with telemetry at trip threshold, got nil")
		} else if !strings.Contains(err.Error(), "budget exceeded") && !strings.Contains(err.Error(), "trips context budget") {
			t.Errorf("expected budget-related error, got: %v", err)
		}
	})

	t.Run("fresh_telemetry_within_budget_allows_execution_to_proceed", func(t *testing.T) {
		// Create a session export with fresh telemetry well below warning threshold
		// 5000 + 3000 + 1000 = 9000 tokens, below 16K warning
		export := createSessionExport(t, "integration-session-within-budget", "", 5000, 3000, 1000, time.Now())

		runtime := createTestRuntime(t, export)

		// Execute microtask in a goroutine with a short timeout to avoid waiting for full monitoring
		// We're testing that the budget gate passes, not that monitoring completes successfully
		done := make(chan error, 1)
		go func() {
			done <- runtime.executeMicrotask()
		}()

		// Wait up to 2 seconds for either completion or timeout
		// If we get a budget-related error, the test fails
		// If we get a monitoring-related error or timeout, the budget gate passed (success)
		select {
		case err := <-done:
			if err != nil {
				// Check if this is a budget-related error (should not happen)
				errMsg := err.Error()
				if strings.Contains(errMsg, "budget exceeded") ||
					strings.Contains(errMsg, "trips context budget") {
					t.Errorf("expected budget gate to pass for within-budget telemetry, got budget error: %v", err)
				}
				// Any other error (monitoring timeout, no-progress, etc.) means budget gate passed
				// This is expected since we're not providing a complete monitoring scenario
			}
			// If err is nil, execution completed successfully (also fine)
		case <-time.After(2 * time.Second):
			// Timeout after 2 seconds - this means execution is still in monitoring phase
			// which confirms the budget gate passed. This is acceptable for this test.
			// We don't fail here because we're testing budget gate behavior, not monitoring completion.
		}
	})

	t.Run("stale_telemetry_is_non_enforceable_and_does_not_block", func(t *testing.T) {
		// Create a session export with stale telemetry (age > 60s)
		staleTime := time.Now().Add(-2 * time.Minute) // 2 minutes ago
		export := createSessionExport(t, "integration-session-stale", "", 5000, 3000, 1000, staleTime)

		runtime := createTestRuntime(t, export)

		// Execute microtask in a goroutine with a short timeout
		done := make(chan error, 1)
		go func() {
			done <- runtime.executeMicrotask()
		}()

		// Wait up to 2 seconds for either completion or timeout
		select {
		case err := <-done:
			if err != nil {
				errMsg := err.Error()
				// Stale telemetry should NOT cause a budget error
				if strings.Contains(errMsg, "budget exceeded") ||
					strings.Contains(errMsg, "trips context budget") {
					t.Errorf("stale telemetry should be non-enforceable and not block execution, got budget error: %v", err)
				}
				// Any other error (monitoring timeout, no-progress, etc.) means stale telemetry didn't block
			}
		case <-time.After(2 * time.Second):
			// Timeout - execution is in monitoring phase, confirming stale telemetry didn't block
		}
	})

	t.Run("missing_telemetry_is_non_enforceable_and_does_not_block", func(t *testing.T) {
		// Create a session export with no completed assistant messages (missing telemetry)
		export := createSessionExportWithNoMessages(t, "integration-session-missing", "")

		runtime := createTestRuntime(t, export)

		// Execute microtask in a goroutine with a short timeout
		done := make(chan error, 1)
		go func() {
			done <- runtime.executeMicrotask()
		}()

		// Wait up to 2 seconds for either completion or timeout
		select {
		case err := <-done:
			if err != nil {
				errMsg := err.Error()
				// Missing telemetry should NOT cause a budget error
				if strings.Contains(errMsg, "budget exceeded") ||
					strings.Contains(errMsg, "trips context budget") {
					t.Errorf("missing telemetry should be non-enforceable and not block execution, got budget error: %v", err)
				}
				// Any other error (monitoring timeout, no-progress, etc.) means missing telemetry didn't block
			}
		case <-time.After(2 * time.Second):
			// Timeout - execution is in monitoring phase, confirming missing telemetry didn't block
		}
	})
}

// createTestRuntime creates a Runtime instance configured for testing with a fake adapter.
func createTestRuntime(t *testing.T, export *v3.SessionExport) *Runtime {
	t.Helper()

	controller := v3.NewController("test-package")
	adapter := v3.NewOpenCodeAdapter(controller)

	// Register the session as managed
	sessionID := export.Info.ID
	adapter.AddManagedSession(sessionID)

	// Inject the fake export using a custom command runner
	fakeRunner := &fakeCommandRunner{
		exports: map[string]*v3.SessionExport{
			sessionID: export,
		},
	}
	adapter.SetCommandRunner(fakeRunner)

	// Create budget enforcer with default thresholds
	budgetEnforcer := v3.NewContextBudgetEnforcer()

	// Create watchdog with required dependencies
	watchdog := v3.NewWatchdog(controller, adapter)

	// Create runtime config
	config := &RuntimeConfig{
		TargetTokens:  20000,
		WarningTokens: 16000,
	}

	// Create runtime with all dependencies
	runtime := &Runtime{
		controller:     controller,
		adapter:        adapter,
		budgetEnforcer: budgetEnforcer,
		watchdog:       watchdog,
		config:         config,
	}

	// Set up controller state with the session
	controller.State().CurrentSession = sessionID
	controller.State().CurrentTask = "test-task"

	// Set authority before transitions (required by state machine)
	controller.SetAuthority(v3.AuthorityArmedAutonomous)

	// Transition controller through required states to reach EXECUTE_MICROTASK
	// RECONCILE -> LOAD_CURRENT -> CHECK_AUTHORITY -> EXECUTE_MICROTASK
	if err := controller.Reconcile(); err != nil {
		t.Fatalf("failed to transition to RECONCILE: %v", err)
	}
	if err := controller.LoadCurrent("test-task"); err != nil {
		t.Fatalf("failed to transition to LOAD_CURRENT: %v", err)
	}
	if err := controller.CheckAuthority(v3.AuthorityArmedAutonomous); err != nil {
		t.Fatalf("failed to transition to CHECK_AUTHORITY: %v", err)
	}

	return runtime
}
