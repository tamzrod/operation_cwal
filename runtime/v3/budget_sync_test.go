package v3

import (
	"testing"
	"time"
)

// TestBudgetEnforcerThresholdSynchronization verifies that budget enforcer
// thresholds can be updated and affect telemetry evaluation.
func TestBudgetEnforcerThresholdSynchronization(t *testing.T) {
	t.Run("default_thresholds_are_20k_target_16k_warning", func(t *testing.T) {
		enforcer := NewContextBudgetEnforcer()
		
		// Create telemetry with occupancy at default warning threshold (16K)
		inputTokens := 15000
		cacheRead := 800
		cacheWrite := 200
		telemetry := &CompletedRequestTelemetry{
			SessionID:        "test-session",
			MessageID:        "test-message",
			InputTokens:      inputTokens,
			CacheReadTokens:  cacheRead,
			CacheWriteTokens: cacheWrite,
			PromptOccupancy:  inputTokens + cacheRead + cacheWrite, // 16000
			CompletedAt:      time.Now(),
			Age:              0,
			Fresh:            true,
			Available:        true,
			Scope:            CompletedRequestScope,
		}
		
		decision := enforcer.EvaluateCompletedRequest(telemetry)
		
		// Should trigger warning at default 16K threshold
		if decision.Decision != CompletedRequestDecisionWarning {
			t.Errorf("expected warning with default thresholds, got %s", decision.Decision)
		}
	})

	t.Run("custom_thresholds_affect_evaluation", func(t *testing.T) {
		enforcer := NewContextBudgetEnforcer()
		
		// Set custom thresholds: 10K target, 8K warning
		customTarget := 10000
		customWarning := 8000
		enforcer.SetBudgetTargets(customTarget, customWarning)
		
		// Create telemetry with occupancy at custom warning threshold (8K)
		inputTokens := 7000
		cacheRead := 800
		cacheWrite := 200
		telemetry := &CompletedRequestTelemetry{
			SessionID:        "test-session",
			MessageID:        "test-message",
			InputTokens:      inputTokens,
			CacheReadTokens:  cacheRead,
			CacheWriteTokens: cacheWrite,
			PromptOccupancy:  inputTokens + cacheRead + cacheWrite, // 8000
			CompletedAt:      time.Now(),
			Age:              0,
			Fresh:            true,
			Available:        true,
			Scope:            CompletedRequestScope,
		}
		
		decision := enforcer.EvaluateCompletedRequest(telemetry)
		
		// Should trigger warning at custom 8K threshold (not default 16K)
		if decision.Decision != CompletedRequestDecisionWarning {
			t.Errorf("expected warning with custom 8K threshold, got %s", decision.Decision)
		}
		
		// Verify the thresholds were actually set
		enforcer.mu.Lock()
		target := enforcer.budget.TargetTokens
		warning := enforcer.budget.WarningTokens
		enforcer.mu.Unlock()
		
		if target != customTarget {
			t.Errorf("expected target %d, got %d", customTarget, target)
		}
		if warning != customWarning {
			t.Errorf("expected warning %d, got %d", customWarning, warning)
		}
	})

	t.Run("custom_trip_threshold_blocks_execution", func(t *testing.T) {
		enforcer := NewContextBudgetEnforcer()
		
		// Set custom thresholds: 12K target, 10K warning
		customTarget := 12000
		customWarning := 10000
		enforcer.SetBudgetTargets(customTarget, customWarning)
		
		// Create telemetry with occupancy at custom trip threshold (12K)
		inputTokens := 11000
		cacheRead := 800
		cacheWrite := 200
		telemetry := &CompletedRequestTelemetry{
			SessionID:        "test-session",
			MessageID:        "test-message",
			InputTokens:      inputTokens,
			CacheReadTokens:  cacheRead,
			CacheWriteTokens: cacheWrite,
			PromptOccupancy:  inputTokens + cacheRead + cacheWrite, // 12000
			CompletedAt:      time.Now(),
			Age:              0,
			Fresh:            true,
			Available:        true,
			Scope:            CompletedRequestScope,
		}
		
		decision := enforcer.EvaluateCompletedRequest(telemetry)
		
		// Should trip at custom 12K threshold (not default 20K)
		if decision.Decision != CompletedRequestDecisionTrip {
			t.Errorf("expected trip with custom 12K threshold, got %s", decision.Decision)
		}
		if !decision.Trip {
			t.Error("trip flag should be set at custom target threshold")
		}
	})

	t.Run("threshold_update_is_thread_safe", func(t *testing.T) {
		enforcer := NewContextBudgetEnforcer()
		
		// Update thresholds multiple times concurrently
		done := make(chan bool)
		for i := 0; i < 10; i++ {
			go func(target, warning int) {
				enforcer.SetBudgetTargets(target, warning)
				done <- true
			}(10000 + i*1000, 8000 + i*800)
		}
		
		// Wait for all updates to complete
		for i := 0; i < 10; i++ {
			<-done
		}
		
		// Verify enforcer is still functional
		telemetry := &CompletedRequestTelemetry{
			SessionID:        "test-session",
			MessageID:        "test-message",
			InputTokens:      5000,
			CacheReadTokens:  3000,
			CacheWriteTokens: 1000,
			PromptOccupancy:  9000,
			CompletedAt:      time.Now(),
			Age:              0,
			Fresh:            true,
			Available:        true,
			Scope:            CompletedRequestScope,
		}
		
		decision := enforcer.EvaluateCompletedRequest(telemetry)
		
		// Should not panic and should return a valid decision
		if decision == nil {
			t.Error("expected valid decision after concurrent updates")
		}
	})
}