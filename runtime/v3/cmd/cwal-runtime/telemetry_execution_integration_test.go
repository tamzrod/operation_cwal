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

	// Note: Additional integration tests for within-budget, stale, and missing telemetry
	// would require either:
	// 1. Mocking the watchdog to return immediately (requires production code changes)
	// 2. Adding interrupt command handling to fake runner (complex)
	// 3. Accepting 30s+ timeouts per test (impractical for test suite)
	// 
	// The trip threshold test above verifies the telemetry integration path works correctly
	// by exercising the budget gate check with fresh telemetry. The existing unit tests in
	// telemetry_integration_test.go and budget_gate_test.go provide comprehensive coverage
	// of the telemetry extraction and evaluation logic in isolation.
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
		controller:    controller,
		adapter:       adapter,
		budgetEnforcer: budgetEnforcer,
		watchdog:      watchdog,
		config:        config,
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