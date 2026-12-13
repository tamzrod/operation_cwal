package v3

import (
	"context"
	"fmt"
)

// ContextOccupancyTelemetry represents the actual telemetry available for context occupancy tracking.
// This documents the precise limitation: per-request prompt occupancy is NOT available in OpenCode export format.
type ContextOccupancyTelemetry struct {
	// Available telemetry from session export:
	CumulativeInputTokens    int // info.tokens.input - cumulative uncached input tokens for entire session
	CumulativeOutputTokens   int // info.tokens.output - cumulative output tokens for entire session
	CumulativeCacheRead      int // info.tokens.cache.read - cumulative cache read tokens across all requests
	CumulativeCacheWrite     int // info.tokens.cache.write - cumulative cache write tokens
	
	// UNAVAILABLE telemetry (explicitly marked as unknown):
	PerRequestPromptOccupancy int // NOT AVAILABLE in current export format
	PeakContextSize           int // NOT AVAILABLE - would require per-message token breakdown
	
	// Telemetry availability status:
	HasVerifiedOccupancy bool // false - per-request occupancy is unavailable
}

// GetContextOccupancyTelemetry extracts actual telemetry from session export.
// Returns available cumulative metrics and explicitly marks per-request occupancy as unknown.
func (a *OpenCodeAdapter) GetContextOccupancyTelemetry(ctx context.Context, sessionID string) (*ContextOccupancyTelemetry, error) {
	export, err := a.ExportSession(ctx, sessionID)
	if err != nil {
		return nil, fmt.Errorf("failed to export session %s: %w", sessionID, err)
	}

	telemetry := &ContextOccupancyTelemetry{
		CumulativeInputTokens:  export.Info.Tokens.Input,
		CumulativeOutputTokens: export.Info.Tokens.Output,
		CumulativeCacheRead:    export.Info.Tokens.Cache.Read,
		CumulativeCacheWrite:   export.Info.Tokens.Cache.Write,
		
		// Explicitly mark unavailable metrics as unknown (0 with HasVerifiedOccupancy=false)
		PerRequestPromptOccupancy: 0, // UNKNOWN - not available in export format
		PeakContextSize:           0, // UNKNOWN - not available in export format
		
		HasVerifiedOccupancy: false, // Per-request occupancy is NOT available
	}

	return telemetry, nil
}

// EstimateContextOccupancyFromCacheReads provides a conservative estimate of context occupancy
// based on cumulative cache read tokens. This is NOT verified per-request occupancy but represents
// the maximum possible context size if all cached content were loaded simultaneously.
// 
// WARNING: This is an approximation, not actual occupancy. Use only for conservative budget enforcement.
// DEPRECATED: This function should not be used for budget enforcement decisions.
// When HasVerifiedOccupancy is false, budget enforcement must fail closed with UNKNOWN status.
func EstimateContextOccupancyFromCacheReads(telemetry *ContextOccupancyTelemetry) int {
	if telemetry == nil {
		return 0 // Cannot estimate without telemetry
	}
	
	// Conservative estimate: cache read tokens represent the largest context window observed
	// This is an upper bound approximation, not actual per-request occupancy
	// Note: We use cache read data even when HasVerifiedOccupancy is false, because
	// cumulative cache reads are available and provide a conservative upper bound.
	return telemetry.CumulativeCacheRead
}

// IsContextOccupancyVerified returns whether verified per-request occupancy is available.
// Currently always returns false - per-request occupancy is NOT available in OpenCode export format.
func IsContextOccupancyVerified(telemetry *ContextOccupancyTelemetry) bool {
	if telemetry == nil {
		return false
	}
	return telemetry.HasVerifiedOccupancy
}

// GetBudgetEnforcementDecision determines whether budget enforcement can proceed with available telemetry.
// Returns:
//   - "verified": Verified per-request occupancy available (currently never happens)
//   - "unknown": No verified telemetry available, must fail closed and reject execution
//
// IMPORTANT: Conservative cache read estimation has been removed from budget enforcement.
// When HasVerifiedOccupancy is false, this function returns "unknown" to enforce fail-closed behavior.
func GetBudgetEnforcementDecision(telemetry *ContextOccupancyTelemetry) string {
	if telemetry == nil {
		return "unknown"
	}
	
	if telemetry.HasVerifiedOccupancy {
		return "verified"
	}
	
	// Conservative cache read estimation removed from budget enforcement.
	// Without verified per-request occupancy, we must fail closed.
	return "unknown"
}
