package v3

import (
	"fmt"
	"sync"
	"time"
)

// ContextBudgetEnforcer provides context budget enforcement with session-attributed occupancy tracking.
type ContextBudgetEnforcer struct {
	mu               sync.Mutex
	budget           *ContextBudget
	sessionOccupancy map[string]*SessionOccupancy
	singleWriter     *SingleWriter
	retryManager     *RetryManager
	unknownTelemetry bool
}

// SessionOccupancy represents token occupancy for a specific session.
type SessionOccupancy struct {
	SessionID        string
	PromptTokens     int
	CompletionTokens int
	TotalTokens      int
	LastUpdated      time.Time
	IsVerified       bool
}

// RetryManager manages bounded retry mechanisms for recovery.
type RetryManager struct {
	mu             sync.Mutex
	maxRetries     int
	currentRetries map[string]int
	retryDelays    []time.Duration
}

// NewContextBudgetEnforcer creates a new context budget enforcer.
func NewContextBudgetEnforcer() *ContextBudgetEnforcer {
	return &ContextBudgetEnforcer{
		budget:           NewContextBudget(),
		sessionOccupancy: make(map[string]*SessionOccupancy),
		singleWriter:     NewSingleWriter(),
		retryManager:     NewRetryManager(3, []time.Duration{1 * time.Second, 2 * time.Second, 5 * time.Second}),
		unknownTelemetry: true, // Start with unknown telemetry
	}
}

// NewRetryManager creates a new retry manager with specified max retries and delays.
func NewRetryManager(maxRetries int, delays []time.Duration) *RetryManager {
	return &RetryManager{
		maxRetries:     maxRetries,
		currentRetries: make(map[string]int),
		retryDelays:    delays,
	}
}

// SetTelemetryKnown marks telemetry as known and enables enforcement.
//
// Caution: per CP51/CP52, per-request live occupancy is UNKNOWN in the OpenCode
// v2.2.5 export format and can never be verified; only completed-request
// delayed feedback is certified. Production routines must not flip this flag —
// it exists for tests and diagnostics that explicitly take responsibility for
// the known-telemetry mode.
func (cbe *ContextBudgetEnforcer) SetTelemetryKnown(known bool) {
	cbe.mu.Lock()
	defer cbe.mu.Unlock()

	cbe.unknownTelemetry = !known
	cbe.budget.UnknownTelemetry = !known
}

// SetBudgetTargets updates the budget enforcer's target and warning thresholds.
// This allows command-line configuration to affect telemetry budget evaluation.
func (cbe *ContextBudgetEnforcer) SetBudgetTargets(targetTokens, warningTokens int) {
	cbe.mu.Lock()
	defer cbe.mu.Unlock()

	cbe.budget.TargetTokens = targetTokens
	cbe.budget.WarningTokens = warningTokens
}

// TrackSessionOccupancy records a caller-provided token occupancy observation
// for a session as UNVERIFIED diagnostic data.
//
// Per CP51/CP52, per-request live occupancy is UNKNOWN in the OpenCode v2.2.5
// export format; only completed-request delayed feedback (input + cache.read +
// cache.write from the latest completed assistant message) is certified. This
// method therefore never marks caller data as verified and never updates
// budget.CurrentTokens: unverified observations must not enter enforcement
// state. Enforcement is exclusively via the certified completed-request path
// (EvaluateCompletedRequest / CheckCompletedRequestBudget). Note also that
// completion tokens are not part of prompt occupancy; the recorded total is a
// diagnostic sum, not an enforceable quantity.
func (cbe *ContextBudgetEnforcer) TrackSessionOccupancy(sessionID string, promptTokens, completionTokens int) error {
	cbe.mu.Lock()
	defer cbe.mu.Unlock()

	// Acquire single writer lock for budget operations
	if err := cbe.singleWriter.Acquire("budget-enforcer"); err != nil {
		return fmt.Errorf("failed to acquire writer lock: %w", err)
	}
	defer cbe.singleWriter.Release("budget-enforcer")

	// If telemetry is unknown, fail closed
	if cbe.unknownTelemetry {
		return fmt.Errorf("cannot track session occupancy: telemetry unknown")
	}

	totalTokens := promptTokens + completionTokens

	occupancy := &SessionOccupancy{
		SessionID:        sessionID,
		PromptTokens:     promptTokens,
		CompletionTokens: completionTokens,
		TotalTokens:      totalTokens,
		LastUpdated:      time.Now(),
		IsVerified:       false, // Caller-provided data is never verified by tracking it
	}

	cbe.sessionOccupancy[sessionID] = occupancy

	// Unverified observations are recorded for diagnostics only; they never
	// update budget.CurrentTokens or affect CanExecute/IsWarning enforcement.

	return nil
}

// GetSessionOccupancy returns the occupancy for a specific session.
func (cbe *ContextBudgetEnforcer) GetSessionOccupancy(sessionID string) (*SessionOccupancy, error) {
	cbe.mu.Lock()
	defer cbe.mu.Unlock()

	occupancy, exists := cbe.sessionOccupancy[sessionID]
	if !exists {
		return nil, fmt.Errorf("no occupancy data for session %s", sessionID)
	}

	return occupancy, nil
}

// CanExecute checks if execution is allowed within context budget.
func (cbe *ContextBudgetEnforcer) CanExecute() error {
	cbe.mu.Lock()
	defer cbe.mu.Unlock()

	return cbe.budget.CanExecute()
}

// IsWarning returns whether the current token count is at or above warning threshold.
func (cbe *ContextBudgetEnforcer) IsWarning() bool {
	cbe.mu.Lock()
	defer cbe.mu.Unlock()

	return cbe.budget.IsWarning()
}

// SafeCheckpoint performs a safe checkpoint operation with single writer enforcement.
func (cbe *ContextBudgetEnforcer) SafeCheckpoint(checkpointID string) error {
	cbe.mu.Lock()
	defer cbe.mu.Unlock()

	// Acquire single writer lock
	if err := cbe.singleWriter.Acquire("checkpoint-" + checkpointID); err != nil {
		return fmt.Errorf("failed to acquire writer lock for checkpoint: %w", err)
	}
	defer cbe.singleWriter.Release("checkpoint-" + checkpointID)

	// Perform safe checkpoint logic here
	// For now, we'll just validate that we can access the budget
	if cbe.budget == nil {
		return fmt.Errorf("budget is nil, cannot perform safe checkpoint")
	}

	return nil
}

// SafeReset performs a safe reset operation with single writer enforcement.
func (cbe *ContextBudgetEnforcer) SafeReset() error {
	cbe.mu.Lock()
	defer cbe.mu.Unlock()

	// Acquire single writer lock
	if err := cbe.singleWriter.Acquire("reset"); err != nil {
		return fmt.Errorf("failed to acquire writer lock for reset: %w", err)
	}
	defer cbe.singleWriter.Release("reset")

	// Reset the budget to initial state
	cbe.budget.CurrentTokens = 0

	// Clear session occupancy data
	cbe.sessionOccupancy = make(map[string]*SessionOccupancy)

	return nil
}

// CanRetry checks if a retry is allowed for the given operation.
func (rm *RetryManager) CanRetry(operationID string) bool {
	rm.mu.Lock()
	defer rm.mu.Unlock()

	currentRetries := rm.currentRetries[operationID]
	return currentRetries < rm.maxRetries
}

// RecordRetry records a retry attempt for the given operation.
func (rm *RetryManager) RecordRetry(operationID string) error {
	rm.mu.Lock()
	defer rm.mu.Unlock()

	currentRetries := rm.currentRetries[operationID]
	if currentRetries >= rm.maxRetries {
		return fmt.Errorf("maximum retries (%d) exceeded for operation %s", rm.maxRetries, operationID)
	}

	rm.currentRetries[operationID] = currentRetries + 1
	return nil
}

// GetRetryDelay returns the delay for the next retry attempt.
func (rm *RetryManager) GetRetryDelay(operationID string) time.Duration {
	rm.mu.Lock()
	defer rm.mu.Unlock()

	currentRetries := rm.currentRetries[operationID]
	if currentRetries >= len(rm.retryDelays) {
		return rm.retryDelays[len(rm.retryDelays)-1] // Use last delay if exceeded
	}

	return rm.retryDelays[currentRetries]
}

// ResetRetryCounters resets retry counters for an operation.
func (rm *RetryManager) ResetRetryCounters(operationID string) {
	rm.mu.Lock()
	defer rm.mu.Unlock()

	delete(rm.currentRetries, operationID)
}

// GetBudgetStatus returns the current budget status.
func (cbe *ContextBudgetEnforcer) GetBudgetStatus() map[string]interface{} {
	cbe.mu.Lock()
	defer cbe.mu.Unlock()

	return map[string]interface{}{
		"target_tokens":     cbe.budget.TargetTokens,
		"warning_tokens":    cbe.budget.WarningTokens,
		"current_tokens":    cbe.budget.CurrentTokens,
		"remaining_tokens":  cbe.budget.RemainingTokens(),
		"utilization":       cbe.budget.Utilization(),
		"is_warning":        cbe.budget.IsWarning(),
		"unknown_telemetry": cbe.unknownTelemetry,
		"session_count":     len(cbe.sessionOccupancy),
	}
}

// ValidateIntegration validates that the enforcer can integrate with other components.
func (cbe *ContextBudgetEnforcer) ValidateIntegration() error {
	cbe.mu.Lock()
	defer cbe.mu.Unlock()

	// Check if budget is initialized
	if cbe.budget == nil {
		return fmt.Errorf("budget is nil")
	}

	// Check if single writer is initialized
	if cbe.singleWriter == nil {
		return fmt.Errorf("single writer is nil")
	}

	// Check if retry manager is initialized
	if cbe.retryManager == nil {
		return fmt.Errorf("retry manager is nil")
	}

	return nil
}
