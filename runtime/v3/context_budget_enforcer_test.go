package v3

import (
	"testing"
	"time"
)

func TestContextBudgetEnforcerCreation(t *testing.T) {
	enforcer := NewContextBudgetEnforcer()

	if enforcer == nil {
		t.Fatal("Expected non-nil context budget enforcer")
	}

	if enforcer.budget == nil {
		t.Error("Expected enforcer to have initialized budget")
	}

	if enforcer.singleWriter == nil {
		t.Error("Expected enforcer to have initialized single writer")
	}

	if enforcer.retryManager == nil {
		t.Error("Expected enforcer to have initialized retry manager")
	}
}

func TestContextBudgetEnforcerTelemetryHandling(t *testing.T) {
	enforcer := NewContextBudgetEnforcer()

	// Initially telemetry should be unknown
	if !enforcer.unknownTelemetry {
		t.Error("Expected telemetry to be initially unknown")
	}

	// Should fail closed when trying to track with unknown telemetry
	err := enforcer.TrackSessionOccupancy("test-session", 100, 50)
	if err == nil {
		t.Error("Expected error when tracking with unknown telemetry")
	}

	// Set telemetry as known
	enforcer.SetTelemetryKnown(true)

	// Should succeed now
	err = enforcer.TrackSessionOccupancy("test-session", 100, 50)
	if err != nil {
		t.Errorf("Expected successful tracking after setting telemetry known: %v", err)
	}
}

func TestContextBudgetEnforcerSessionOccupancy(t *testing.T) {
	enforcer := NewContextBudgetEnforcer()
	enforcer.SetTelemetryKnown(true)

	// Track session occupancy
	err := enforcer.TrackSessionOccupancy("session1", 1000, 500)
	if err != nil {
		t.Fatalf("Failed to track session occupancy: %v", err)
	}

	// Get session occupancy
	occupancy, err := enforcer.GetSessionOccupancy("session1")
	if err != nil {
		t.Fatalf("Failed to get session occupancy: %v", err)
	}

	if occupancy.SessionID != "session1" {
		t.Errorf("Expected session ID 'session1', got '%s'", occupancy.SessionID)
	}

	if occupancy.PromptTokens != 1000 {
		t.Errorf("Expected prompt tokens 1000, got %d", occupancy.PromptTokens)
	}

	if occupancy.CompletionTokens != 500 {
		t.Errorf("Expected completion tokens 500, got %d", occupancy.CompletionTokens)
	}

	if occupancy.TotalTokens != 1500 {
		t.Errorf("Expected total tokens 1500, got %d", occupancy.TotalTokens)
	}

	// Caller-provided data must never be laundered as verified (CP70).
	if occupancy.IsVerified {
		t.Error("Expected tracked occupancy to be unverified; tracking does not verify caller data")
	}
}

func TestContextBudgetEnforcerWarningThreshold(t *testing.T) {
	enforcer := NewContextBudgetEnforcer()
	enforcer.SetTelemetryKnown(true)

	// Track occupancy above the warning threshold. Per CP70, unverified
	// observations never enter enforcement state: IsWarning must stay false
	// regardless of tracked values. Warning/trip enforcement is exclusively
	// via the certified completed-request path (EvaluateCompletedRequest).
	err := enforcer.TrackSessionOccupancy("session1", 12000, 5000) // 17K total
	if err != nil {
		t.Fatalf("Failed to track session occupancy: %v", err)
	}

	if enforcer.IsWarning() {
		t.Error("Expected no warning from unverified tracked occupancy above threshold")
	}

	// The certified path remains the authoritative warning source.
	telemetry := &CompletedRequestTelemetry{
		SessionID:       "session1",
		MessageID:       "msg-1",
		PromptOccupancy: 17000,
		Available:       true,
		Fresh:           true,
	}
	decision := enforcer.EvaluateCompletedRequest(telemetry)
	if decision.Decision != CompletedRequestDecisionWarning {
		t.Errorf("Expected certified-path warning decision, got %s", decision.Decision)
	}
}

func TestContextBudgetEnforcerSafeCheckpoint(t *testing.T) {
	enforcer := NewContextBudgetEnforcer()
	enforcer.SetTelemetryKnown(true)

	// Test safe checkpoint
	err := enforcer.SafeCheckpoint("test-checkpoint")
	if err != nil {
		t.Errorf("Expected successful safe checkpoint: %v", err)
	}
}

func TestContextBudgetEnforcerSafeReset(t *testing.T) {
	enforcer := NewContextBudgetEnforcer()
	enforcer.SetTelemetryKnown(true)

	// Track some occupancy first
	err := enforcer.TrackSessionOccupancy("session1", 1000, 500)
	if err != nil {
		t.Fatalf("Failed to track session occupancy: %v", err)
	}

	// Test safe reset
	err = enforcer.SafeReset()
	if err != nil {
		t.Errorf("Expected successful safe reset: %v", err)
	}

	// Verify budget was reset
	status := enforcer.GetBudgetStatus()
	if status["current_tokens"] != 0 {
		t.Error("Expected current tokens to be 0 after reset")
	}

	if status["session_count"] != 0 {
		t.Error("Expected session count to be 0 after reset")
	}
}

func TestRetryManagerBasicFunctionality(t *testing.T) {
	rm := NewRetryManager(3, []time.Duration{1 * time.Second, 2 * time.Second, 5 * time.Second})

	operationID := "test-operation"

	// Should be able to retry initially
	if !rm.CanRetry(operationID) {
		t.Error("Expected to be able to retry initially")
	}

	// Record retries up to max
	for i := 0; i < 3; i++ {
		err := rm.RecordRetry(operationID)
		if err != nil {
			t.Errorf("Expected successful retry recording %d: %v", i, err)
		}
	}

	// Should not be able to retry after max
	if rm.CanRetry(operationID) {
		t.Error("Expected no retry capability after max retries")
	}

	// Should fail when trying to record beyond max
	err := rm.RecordRetry(operationID)
	if err == nil {
		t.Error("Expected error when recording retry beyond max")
	}
}

func TestRetryManagerDelays(t *testing.T) {
	rm := NewRetryManager(3, []time.Duration{1 * time.Second, 2 * time.Second, 5 * time.Second})

	operationID := "test-operation"

	// Check delays for each retry
	expectedDelays := []time.Duration{1 * time.Second, 2 * time.Second, 5 * time.Second}

	for i, expectedDelay := range expectedDelays {
		actualDelay := rm.GetRetryDelay(operationID)
		if actualDelay != expectedDelay {
			t.Errorf("Expected delay %v for retry %d, got %v", expectedDelay, i, actualDelay)
		}

		err := rm.RecordRetry(operationID)
		if err != nil {
			t.Errorf("Failed to record retry %d: %v", i, err)
		}
	}
}

func TestRetryManagerReset(t *testing.T) {
	rm := NewRetryManager(2, []time.Duration{1 * time.Second, 2 * time.Second})

	operationID := "test-operation"

	// Use up retries
	rm.RecordRetry(operationID)
	rm.RecordRetry(operationID)

	// Should not be able to retry
	if rm.CanRetry(operationID) {
		t.Error("Expected no retry capability after max retries")
	}

	// Reset counters
	rm.ResetRetryCounters(operationID)

	// Should be able to retry again
	if !rm.CanRetry(operationID) {
		t.Error("Expected retry capability after reset")
	}
}

func TestContextBudgetEnforcerIntegrationValidation(t *testing.T) {
	enforcer := NewContextBudgetEnforcer()

	err := enforcer.ValidateIntegration()
	if err != nil {
		t.Errorf("Expected successful integration validation: %v", err)
	}
}

func TestContextBudgetEnforcerBudgetStatus(t *testing.T) {
	enforcer := NewContextBudgetEnforcer()
	enforcer.SetTelemetryKnown(true)

	// Track some occupancy
	err := enforcer.TrackSessionOccupancy("session1", 5000, 3000)
	if err != nil {
		t.Fatalf("Failed to track session occupancy: %v", err)
	}

	status := enforcer.GetBudgetStatus()

	// Check that status contains expected fields
	expectedFields := []string{
		"target_tokens", "warning_tokens", "current_tokens",
		"remaining_tokens", "utilization", "is_warning",
		"unknown_telemetry", "session_count",
	}

	for _, field := range expectedFields {
		if _, exists := status[field]; !exists {
			t.Errorf("Expected field '%s' in budget status", field)
		}
	}

	// Check specific values
	if status["target_tokens"] != 20000 {
		t.Errorf("Expected target tokens 20000, got %v", status["target_tokens"])
	}

	if status["warning_tokens"] != 16000 {
		t.Errorf("Expected warning tokens 16000, got %v", status["warning_tokens"])
	}

	// Per CP70, unverified tracked observations never enter enforcement
	// state: current_tokens stays 0 while the observation is recorded.
	if status["current_tokens"] != 0 {
		t.Errorf("Expected current tokens 0 after unverified tracking, got %v", status["current_tokens"])
	}

	if status["session_count"] != 1 {
		t.Errorf("Expected session count 1, got %v", status["session_count"])
	}
}

// TestTrackSessionOccupancyNeverEntersEnforcementState proves the CP70
// correction: unverified caller-provided occupancy — even at or above target —
// never blocks execution through the legacy CurrentTokens path. Enforcement is
// exclusively via the certified completed-request delayed-feedback gate.
func TestTrackSessionOccupancyNeverEntersEnforcementState(t *testing.T) {
	enforcer := NewContextBudgetEnforcer()
	enforcer.SetTelemetryKnown(true)

	// Track occupancy far above the 20K target with unverified data.
	err := enforcer.TrackSessionOccupancy("session1", 25000, 5000) // 30K total
	if err != nil {
		t.Fatalf("Failed to track session occupancy: %v", err)
	}

	// The legacy enforcement path must be unaffected by unverified data.
	if err := enforcer.CanExecute(); err != nil {
		t.Errorf("Unverified occupancy above target must not block execution, got: %v", err)
	}
	if enforcer.IsWarning() {
		t.Error("Unverified occupancy above warning threshold must not trigger warning")
	}

	status := enforcer.GetBudgetStatus()
	if status["current_tokens"] != 0 {
		t.Errorf("Expected current tokens 0, got %v", status["current_tokens"])
	}

	// The observation is still recorded for diagnostics, explicitly unverified.
	occupancy, err := enforcer.GetSessionOccupancy("session1")
	if err != nil {
		t.Fatalf("Failed to get session occupancy: %v", err)
	}
	if occupancy.IsVerified {
		t.Error("Tracked occupancy must be recorded as unverified")
	}
}
