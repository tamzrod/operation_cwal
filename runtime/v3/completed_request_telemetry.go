package v3

import (
	"context"
	"fmt"
	"time"
)

// DefaultCompletedRequestMaxAge bounds how old persisted completed-request
// telemetry may be before it is treated as stale delayed feedback. Stale
// telemetry is never used as current or pre-request occupancy.
const DefaultCompletedRequestMaxAge = 60 * time.Second

// Completed-request telemetry scope.
const CompletedRequestScope = "completed_request"

// Completed-request budget decisions.
const (
	CompletedRequestDecisionUnknown  = "unknown"
	CompletedRequestDecisionStale    = "stale_completed_request"
	CompletedRequestDecisionVerified = "verified_completed_request"
	CompletedRequestDecisionWarning  = "warning"
	CompletedRequestDecisionTrip     = "trip"
)

// MessageCacheTokens represents the cache counters persisted with a completed
// assistant message. Pointers distinguish a missing counter from a real zero.
type MessageCacheTokens struct {
	Read  *int `json:"read"`
	Write *int `json:"write"`
}

// MessageTokens represents persisted token counters for a completed assistant
// message. Pointers distinguish missing counters from real zeros.
type MessageTokens struct {
	Input     *int                `json:"input"`
	Output    *int                `json:"output"`
	Reasoning *int                `json:"reasoning"`
	Cache     *MessageCacheTokens `json:"cache"`
}

// CompletedRequestTelemetry describes session-attributed token occupancy for
// the most recent completed assistant request only. PromptOccupancy is derived
// from the verified OpenCode v2.2.5 mapping:
//
//	prompt occupancy = tokens.input + tokens.cache.read + tokens.cache.write
//
// where tokens.input is the non-cached remainder. It is completed-request
// evidence, not live in-flight or next-request occupancy.
type CompletedRequestTelemetry struct {
	SessionID        string
	MessageID        string
	InputTokens      int
	CacheReadTokens  int
	CacheWriteTokens int
	OutputTokens     int
	PromptOccupancy  int
	CompletedAt      time.Time
	Age              time.Duration
	Fresh            bool
	Available        bool
	Scope            string
	Reason           string
}

// GetCompletedRequestTelemetry extracts the most recent completed assistant
// request's persisted tokens from the session export using the default
// freshness bound.
func (a *OpenCodeAdapter) GetCompletedRequestTelemetry(ctx context.Context, sessionID string) (*CompletedRequestTelemetry, error) {
	return a.GetCompletedRequestTelemetryAt(ctx, sessionID, time.Now(), DefaultCompletedRequestMaxAge)
}

// GetCompletedRequestTelemetryAt extracts the most recent completed assistant
// request's persisted tokens and evaluates freshness against the supplied
// instant and maximum age. Missing or invalid counters are reported explicitly
// and are never silently treated as zero.
func (a *OpenCodeAdapter) GetCompletedRequestTelemetryAt(
	ctx context.Context,
	sessionID string,
	now time.Time,
	maxAge time.Duration,
) (*CompletedRequestTelemetry, error) {
	if maxAge <= 0 {
		return nil, fmt.Errorf("INVALID completed-request telemetry: max age must be positive, got %s", maxAge)
	}

	// MT01: Reject empty requested session ID before attempting export.
	if sessionID == "" {
		return nil, fmt.Errorf("INVALID completed-request telemetry: requested session ID is empty")
	}

	export, err := a.ExportSession(ctx, sessionID)
	if err != nil {
		return nil, fmt.Errorf("failed to export session %s for completed-request telemetry: %w", sessionID, err)
	}

	attributedSessionID := sessionID
	if export.Info.ID != "" {
		attributedSessionID = export.Info.ID
	}

	// MT01: Reject mismatched or missing session identity.
	if export.Info.ID == "" {
		return nil, fmt.Errorf("INVALID completed-request telemetry for session %s: exported session ID is empty", sessionID)
	}
	if export.Info.ID != sessionID {
		return nil, fmt.Errorf("INVALID completed-request telemetry: requested session %s does not match exported session %s", sessionID, export.Info.ID)
	}

	// The session outcome is optional in the verified schema and is absent
	// until the session reaches a terminal transition. Completed-request
	// evidence belongs to a finished assistant message (time.completed and
	// provider-finish tokens), so an absent session outcome means the session
	// is still in flight, not that per-message telemetry is invalid. A present
	// but unsupported value is a schema violation and fails closed. This
	// supersedes the CP62 session-level gate while preserving its intent: only
	// messages with a provider-finish completion timestamp are used below.
	if export.Info.Outcome != "" && !IsTerminalSessionOutcome(export.Info.Outcome) {
		return nil, fmt.Errorf("INVALID completed-request telemetry for session %s: schema-invalid session outcome %q (expected absent until terminal, or one of succeeded, failed, interrupted)", sessionID, export.Info.Outcome)
	}

	telemetry := &CompletedRequestTelemetry{
		SessionID: attributedSessionID,
		Scope:     CompletedRequestScope,
	}

	var latest *Message
	for i := range export.Messages {
		message := &export.Messages[i]
		if message.Type != "assistant" {
			continue
		}
		// Only completed messages carry provider finish usage. Streaming or
		// interrupted messages are not completed-request evidence.
		if message.Time.Completed <= 0 {
			continue
		}
		if latest == nil || message.Time.Completed > latest.Time.Completed {
			latest = message
		}
	}

	if latest == nil {
		telemetry.Reason = "no completed assistant message with persisted tokens"
		return telemetry, nil
	}

	if latest.Tokens == nil {
		return nil, fmt.Errorf("INVALID completed-request telemetry for session %s message %s: missing tokens object", attributedSessionID, latest.ID)
	}
	if latest.Tokens.Input == nil {
		return nil, fmt.Errorf("INVALID completed-request telemetry for session %s message %s: missing cache-independent input counter", attributedSessionID, latest.ID)
	}
	if latest.Tokens.Cache == nil {
		return nil, fmt.Errorf("INVALID completed-request telemetry for session %s message %s: missing cache counters", attributedSessionID, latest.ID)
	}
	if latest.Tokens.Cache.Read == nil {
		return nil, fmt.Errorf("INVALID completed-request telemetry for session %s message %s: missing cache.read counter", attributedSessionID, latest.ID)
	}
	if latest.Tokens.Cache.Write == nil {
		return nil, fmt.Errorf("INVALID completed-request telemetry for session %s message %s: missing cache.write counter", attributedSessionID, latest.ID)
	}
	if *latest.Tokens.Input < 0 || *latest.Tokens.Cache.Read < 0 || *latest.Tokens.Cache.Write < 0 {
		return nil, fmt.Errorf("INVALID completed-request telemetry for session %s message %s: negative token counter", attributedSessionID, latest.ID)
	}
	if latest.Tokens.Output != nil && *latest.Tokens.Output < 0 {
		return nil, fmt.Errorf("INVALID completed-request telemetry for session %s message %s: negative output counter", attributedSessionID, latest.ID)
	}

	completedAt := time.UnixMilli(latest.Time.Completed)
	age := now.Sub(completedAt)

	telemetry.MessageID = latest.ID
	telemetry.InputTokens = *latest.Tokens.Input
	telemetry.CacheReadTokens = *latest.Tokens.Cache.Read
	telemetry.CacheWriteTokens = *latest.Tokens.Cache.Write

	// Check for integer overflow before computing prompt occupancy.
	// Use math.MaxInt to detect overflow in the addition operations.
	const maxInt = int(^uint(0) >> 1) // Maximum value of int type
	if telemetry.InputTokens > maxInt-telemetry.CacheReadTokens {
		return nil, fmt.Errorf("INVALID completed-request telemetry for session %s message %s: integer overflow computing input + cache.read", attributedSessionID, latest.ID)
	}
	if telemetry.InputTokens+telemetry.CacheReadTokens > maxInt-telemetry.CacheWriteTokens {
		return nil, fmt.Errorf("INVALID completed-request telemetry for session %s message %s: integer overflow computing (input + cache.read) + cache.write", attributedSessionID, latest.ID)
	}

	telemetry.PromptOccupancy = telemetry.InputTokens + telemetry.CacheReadTokens + telemetry.CacheWriteTokens
	telemetry.CompletedAt = completedAt
	telemetry.Age = age
	telemetry.Available = true

	if latest.Tokens.Output != nil {
		telemetry.OutputTokens = *latest.Tokens.Output
	}

	if age < 0 {
		telemetry.Reason = "completion timestamp is in the future"
		return telemetry, nil
	}

	telemetry.Fresh = age <= maxAge
	if !telemetry.Fresh {
		telemetry.Reason = fmt.Sprintf("completed-request telemetry is older than %s", maxAge)
	}

	return telemetry, nil
}

// CompletedRequestBudgetDecision is the result of applying the configured
// warning and target thresholds to completed-request telemetry. Because the
// feedback is delayed by one completed request, an enforceable decision only
// applies to a fresh completed request and must not be represented as live or
// pre-request occupancy.
type CompletedRequestBudgetDecision struct {
	Decision    string
	SessionID   string
	MessageID   string
	Occupancy   int
	Warning     bool
	Trip        bool
	Enforceable bool
	Scope       string
	Fresh       bool
	Age         time.Duration
	Reason      string
}

// EvaluateCompletedRequestBudget applies 16K warning and 20K trip thresholds
// to completed-request telemetry. Stale, missing or invalid telemetry remains
// UNKNOWN/non-enforceable for current or pre-request occupancy.
func EvaluateCompletedRequestBudget(telemetry *CompletedRequestTelemetry, budget *ContextBudget) *CompletedRequestBudgetDecision {
	decision := &CompletedRequestBudgetDecision{
		Decision:  CompletedRequestDecisionUnknown,
		Scope:     CompletedRequestScope,
		MessageID: "",
	}

	if telemetry == nil {
		decision.Reason = "completed-request telemetry unavailable"
		return decision
	}

	decision.SessionID = telemetry.SessionID
	decision.MessageID = telemetry.MessageID
	decision.Occupancy = telemetry.PromptOccupancy
	decision.Fresh = telemetry.Fresh
	decision.Age = telemetry.Age

	if !telemetry.Available {
		decision.Reason = telemetry.Reason
		if decision.Reason == "" {
			decision.Reason = "completed-request telemetry unavailable"
		}
		return decision
	}

	if !telemetry.Fresh {
		decision.Decision = CompletedRequestDecisionStale
		decision.Reason = telemetry.Reason
		if decision.Reason == "" {
			decision.Reason = "completed-request telemetry is stale"
		}
		return decision
	}

	if budget == nil {
		decision.Reason = "context budget unavailable"
		return decision
	}

	decision.Decision = CompletedRequestDecisionVerified
	decision.Enforceable = true

	if decision.Occupancy >= budget.TargetTokens {
		decision.Decision = CompletedRequestDecisionTrip
		decision.Warning = true
		decision.Trip = true
		return decision
	}

	if decision.Occupancy >= budget.WarningTokens {
		decision.Decision = CompletedRequestDecisionWarning
		decision.Warning = true
	}

	return decision
}

// EvaluateCompletedRequest applies the enforcer's configured budget thresholds
// to completed-request telemetry.
func (cbe *ContextBudgetEnforcer) EvaluateCompletedRequest(telemetry *CompletedRequestTelemetry) *CompletedRequestBudgetDecision {
	cbe.mu.Lock()
	defer cbe.mu.Unlock()

	return EvaluateCompletedRequestBudget(telemetry, cbe.budget)
}
