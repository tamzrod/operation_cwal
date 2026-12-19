package v3

import (
	"fmt"
)

// ContextBudget represents the context budget configuration and tracking.
type ContextBudget struct {
	TargetTokens     int
	WarningTokens    int
	CurrentTokens    int
	UnknownTelemetry bool
}

// NewContextBudget creates a new context budget with default V3-P001 targets.
func NewContextBudget() *ContextBudget {
	return &ContextBudget{
		TargetTokens:     20000, // 20K target
		WarningTokens:    16000, // 80% warning threshold
		CurrentTokens:    0,
		UnknownTelemetry: true, // Unknown until R4 implements enforcement
	}
}

// CanExecute checks if execution is allowed within context budget.
// Returns an error if budget exceeded or telemetry unknown (fail closed).
func (cb *ContextBudget) CanExecute() error {
	if cb.UnknownTelemetry {
		return fmt.Errorf("context telemetry unknown, cannot enforce budget (R4 scope)")
	}

	if cb.CurrentTokens >= cb.TargetTokens {
		return fmt.Errorf("context budget exceeded: %d >= %d tokens", cb.CurrentTokens, cb.TargetTokens)
	}

	return nil
}

// IsWarning returns whether the current token count is at or above warning threshold.
func (cb *ContextBudget) IsWarning() bool {
	if cb.UnknownTelemetry {
		return false // Cannot determine warning state with unknown telemetry
	}
	return cb.CurrentTokens >= cb.WarningTokens
}

// UpdateTokens updates the current token count.
// If telemetry is unknown, this operation is rejected (fail closed).
func (cb *ContextBudget) UpdateTokens(tokens int) error {
	if cb.UnknownTelemetry {
		return fmt.Errorf("cannot update tokens: telemetry unknown (R4 scope)")
	}

	if tokens < 0 {
		return fmt.Errorf("invalid token count: %d", tokens)
	}

	cb.CurrentTokens = tokens
	return nil
}

// RemainingTokens returns the remaining tokens in the budget.
// Returns -1 if telemetry is unknown.
func (cb *ContextBudget) RemainingTokens() int {
	if cb.UnknownTelemetry {
		return -1
	}
	remaining := cb.TargetTokens - cb.CurrentTokens
	if remaining < 0 {
		return 0
	}
	return remaining
}

// Utilization returns the budget utilization as a percentage (0-100).
// Returns -1 if telemetry is unknown.
func (cb *ContextBudget) Utilization() int {
	if cb.UnknownTelemetry {
		return -1
	}
	if cb.TargetTokens == 0 {
		return 0
	}
	return (cb.CurrentTokens * 100) / cb.TargetTokens
}
