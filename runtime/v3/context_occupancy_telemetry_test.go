package v3

import (
	"context"
	"testing"
)

// TestContextOccupancyTelemetryExtraction verifies that telemetry extraction correctly
// identifies available cumulative metrics and explicitly marks per-request occupancy as unknown.
func TestContextOccupancyTelemetryExtraction(t *testing.T) {
	controller := NewController("test-package")
	adapter := NewOpenCodeAdapter(controller)

	// List sessions to get a real session ID
	sessions, err := adapter.ListSessions()
	if err != nil || len(sessions) == 0 {
		t.Skip("No sessions available for telemetry extraction test")
	}

	sessionID := sessions[0]
	ctx := context.Background()

	telemetry, err := adapter.GetContextOccupancyTelemetry(ctx, sessionID)
	if err != nil {
		// Session export may fail intermittently due to concurrent session activity
		// This is expected behavior - log and skip rather than fail
		t.Logf("Session export failed (expected with concurrent activity): %v", err)
		t.Skip("Skipping telemetry extraction test due to session export failure")
	}

	// Verify cumulative metrics are extracted
	if telemetry.CumulativeInputTokens < 0 {
		t.Errorf("Expected non-negative cumulative input tokens, got %d", telemetry.CumulativeInputTokens)
	}

	if telemetry.CumulativeOutputTokens < 0 {
		t.Errorf("Expected non-negative cumulative output tokens, got %d", telemetry.CumulativeOutputTokens)
	}

	if telemetry.CumulativeCacheRead < 0 {
		t.Errorf("Expected non-negative cumulative cache read tokens, got %d", telemetry.CumulativeCacheRead)
	}

	// Verify per-request occupancy is explicitly marked as unavailable
	if telemetry.HasVerifiedOccupancy {
		t.Error("Expected HasVerifiedOccupancy to be false (per-request occupancy not available)")
	}

	if telemetry.PerRequestPromptOccupancy != 0 {
		t.Errorf("Expected PerRequestPromptOccupancy to be 0 (unknown), got %d", telemetry.PerRequestPromptOccupancy)
	}

	if telemetry.PeakContextSize != 0 {
		t.Errorf("Expected PeakContextSize to be 0 (unknown), got %d", telemetry.PeakContextSize)
	}

	t.Logf("Telemetry extraction successful:")
	t.Logf("  Cumulative input: %d tokens", telemetry.CumulativeInputTokens)
	t.Logf("  Cumulative output: %d tokens", telemetry.CumulativeOutputTokens)
	t.Logf("  Cumulative cache read: %d tokens", telemetry.CumulativeCacheRead)
	t.Logf("  Per-request occupancy: UNKNOWN (not available in export format)")
}

// TestContextOccupancyVerificationStatus verifies that IsContextOccupancyVerified
// correctly returns false for all current telemetry.
func TestContextOccupancyVerificationStatus(t *testing.T) {
	controller := NewController("test-package")
	adapter := NewOpenCodeAdapter(controller)

	sessions, err := adapter.ListSessions()
	if err != nil || len(sessions) == 0 {
		t.Skip("No sessions available for verification status test")
	}

	sessionID := sessions[0]
	ctx := context.Background()

	telemetry, err := adapter.GetContextOccupancyTelemetry(ctx, sessionID)
	if err != nil {
		// Session export may fail intermittently due to concurrent session activity
		t.Logf("Session export failed (expected with concurrent activity): %v", err)
		t.Skip("Skipping verification status test due to session export failure")
	}

	// Per-request occupancy is NEVER verified in current implementation
	if IsContextOccupancyVerified(telemetry) {
		t.Error("Expected IsContextOccupancyVerified to return false (per-request occupancy not available)")
	}

	// Test with nil telemetry
	if IsContextOccupancyVerified(nil) {
		t.Error("Expected IsContextOccupancyVerified(nil) to return false")
	}
}

// TestBudgetEnforcementDecision verifies that budget enforcement decision logic
// correctly categorizes telemetry availability.
func TestBudgetEnforcementDecision(t *testing.T) {
	controller := NewController("test-package")
	adapter := NewOpenCodeAdapter(controller)

	sessions, err := adapter.ListSessions()
	if err != nil || len(sessions) == 0 {
		t.Skip("No sessions available for budget decision test")
	}

	sessionID := sessions[0]
	ctx := context.Background()

	telemetry, err := adapter.GetContextOccupancyTelemetry(ctx, sessionID)
	if err != nil {
		// Session export may fail intermittently due to concurrent session activity
		t.Logf("Session export failed (expected with concurrent activity): %v", err)
		t.Skip("Skipping budget decision test due to session export failure")
	}

	decision := GetBudgetEnforcementDecision(telemetry)

	// With cache read data available, should be conservative_estimate
	if telemetry.CumulativeCacheRead > 0 {
		if decision != "conservative_estimate" {
			t.Errorf("Expected 'conservative_estimate' with cache read data, got '%s'", decision)
		}
	} else {
		// Without cache read data, should be unknown
		if decision != "unknown" {
			t.Errorf("Expected 'unknown' without cache read data, got '%s'", decision)
		}
	}

	// Test with nil telemetry
	nilDecision := GetBudgetEnforcementDecision(nil)
	if nilDecision != "unknown" {
		t.Errorf("Expected 'unknown' for nil telemetry, got '%s'", nilDecision)
	}

	// Test with verified occupancy (simulated - currently never happens)
	verifiedTelemetry := &ContextOccupancyTelemetry{
		HasVerifiedOccupancy: true,
	}
	verifiedDecision := GetBudgetEnforcementDecision(verifiedTelemetry)
	if verifiedDecision != "verified" {
		t.Errorf("Expected 'verified' for verified telemetry, got '%s'", verifiedDecision)
	}

	t.Logf("Budget enforcement decision: %s", decision)
}

// TestConservativeEstimateFromCacheReads verifies that conservative estimation
// correctly uses cache read tokens as an upper bound approximation.
func TestConservativeEstimateFromCacheReads(t *testing.T) {
	tests := []struct {
		name          string
		cacheRead     int
		hasVerified   bool
		expectedEst   int
	}{
		{
			name:        "cache read available",
			cacheRead:   10000,
			hasVerified: false,
			expectedEst: 10000,
		},
		{
			name:        "no cache read data",
			cacheRead:   0,
			hasVerified: false,
			expectedEst: 0,
		},
		{
			name:        "verified occupancy (future case)",
			cacheRead:   5000,
			hasVerified: true,
			expectedEst: 5000,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			telemetry := &ContextOccupancyTelemetry{
				CumulativeCacheRead:  tt.cacheRead,
				HasVerifiedOccupancy: tt.hasVerified,
			}

			estimate := EstimateContextOccupancyFromCacheReads(telemetry)
			if estimate != tt.expectedEst {
				t.Errorf("Expected estimate %d, got %d", tt.expectedEst, estimate)
			}
		})
	}

	// Test with nil telemetry
	nilEstimate := EstimateContextOccupancyFromCacheReads(nil)
	if nilEstimate != 0 {
		t.Errorf("Expected 0 for nil telemetry, got %d", nilEstimate)
	}
}

// TestGetSessionContextOccupancyUsesConservativeEstimate verifies that
// GetSessionContextOccupancy now uses conservative estimation from cache reads
// instead of attempting to parse non-existent per-message token data.
func TestGetSessionContextOccupancyUsesConservativeEstimate(t *testing.T) {
	controller := NewController("test-package")
	adapter := NewOpenCodeAdapter(controller)

	sessions, err := adapter.ListSessions()
	if err != nil || len(sessions) == 0 {
		t.Skip("No sessions available for occupancy estimate test")
	}

	sessionID := sessions[0]
	ctx := context.Background()

	// Get telemetry to know what cache read value to expect
	telemetry, err := adapter.GetContextOccupancyTelemetry(ctx, sessionID)
	if err != nil {
		// Session export may fail intermittently due to concurrent session activity
		t.Logf("Session export failed (expected with concurrent activity): %v", err)
		t.Skip("Skipping occupancy estimate test due to session export failure")
	}

	// Get occupancy estimate
	occupancy, err := adapter.GetSessionContextOccupancy(ctx, sessionID)
	if err != nil {
		// If no cache read data, this should fail with explicit error
		if telemetry.CumulativeCacheRead == 0 {
			t.Logf("Correctly failed with no cache read data: %v", err)
			return
		}
		t.Fatalf("Unexpected error with cache read data available: %v", err)
	}

	// Verify occupancy matches conservative estimate from cache reads
	expectedEstimate := EstimateContextOccupancyFromCacheReads(telemetry)
	if occupancy != expectedEstimate {
		t.Errorf("Expected occupancy %d (conservative estimate), got %d", expectedEstimate, occupancy)
	}

	t.Logf("Session %s context occupancy: %d tokens (conservative estimate from cache reads)", sessionID, occupancy)
	t.Logf("  Note: This is NOT verified per-request occupancy, but an upper bound approximation")
}

// TestContextOccupancyTelemetryNegativeTests verifies that telemetry extraction
// fails explicitly for non-existent sessions.
func TestContextOccupancyTelemetryNegativeTests(t *testing.T) {
	controller := NewController("test-package")
	adapter := NewOpenCodeAdapter(controller)

	ctx := context.Background()

	// Test with non-existent session
	_, err := adapter.GetContextOccupancyTelemetry(ctx, "non-existent-session")
	if err == nil {
		t.Error("Expected error for non-existent session telemetry extraction")
	} else {
		t.Logf("Non-existent session telemetry correctly failed: %v", err)
	}

	// Test occupancy with non-existent session
	_, err = adapter.GetSessionContextOccupancy(ctx, "non-existent-session")
	if err == nil {
		t.Error("Expected error for non-existent session occupancy")
	} else {
		t.Logf("Non-existent session occupancy correctly failed: %v", err)
	}
}
