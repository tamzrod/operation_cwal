package v3

import (
	"context"
	"fmt"
	"strings"
	"testing"
	"time"
)

func newCompletedRequestTestAdapter(t *testing.T, sessionID, exportJSON string) *OpenCodeAdapter {
	t.Helper()

	adapter := NewOpenCodeAdapter(NewController("test-package"))
	runner := NewFakeCommandRunner()
	runner.AddCommandOutput(fmt.Sprintf("opencode session export %s", sessionID), exportJSON)
	adapter.SetCommandRunner(runner)

	return adapter
}

func completedRequestExport(sessionID string, messages ...string) string {
	return fmt.Sprintf(`{"info":{"id":%q,"outcome":"succeeded"},"messages":[%s]}`, sessionID, strings.Join(messages, ","))
}

func completedAssistantMessage(id string, input, cacheRead, cacheWrite, output int, completedAt time.Time) string {
	return fmt.Sprintf(
		`{"id":%q,"type":"assistant","time":{"completed":%d},"tokens":{"input":%d,"output":%d,"cache":{"read":%d,"write":%d}}}`,
		id, completedAt.UnixMilli(), input, output, cacheRead, cacheWrite,
	)
}

func TestCompletedRequestTelemetryFreshCompletedRequest(t *testing.T) {
	now := time.UnixMilli(1_800_000_000_000)
	completedAt := now.Add(-5 * time.Second)
	sessionID := "ses_completed_request"

	export := completedRequestExport(sessionID,
		completedAssistantMessage("msg_1", 15, 49634, 0, 89, completedAt),
	)

	adapter := newCompletedRequestTestAdapter(t, sessionID, export)
	telemetry, err := adapter.GetCompletedRequestTelemetryAt(context.Background(), sessionID, now, DefaultCompletedRequestMaxAge)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}

	if !telemetry.Available {
		t.Fatal("expected completed-request telemetry to be available")
	}
	if !telemetry.Fresh {
		t.Fatalf("expected fresh telemetry, reason: %s", telemetry.Reason)
	}
	if telemetry.SessionID != sessionID {
		t.Errorf("expected session attribution %q, got %q", sessionID, telemetry.SessionID)
	}
	if telemetry.MessageID != "msg_1" {
		t.Errorf("expected message msg_1, got %q", telemetry.MessageID)
	}
	if telemetry.InputTokens != 15 || telemetry.CacheReadTokens != 49634 || telemetry.CacheWriteTokens != 0 {
		t.Errorf("unexpected counters: input=%d read=%d write=%d", telemetry.InputTokens, telemetry.CacheReadTokens, telemetry.CacheWriteTokens)
	}
	if telemetry.PromptOccupancy != 49649 {
		t.Errorf("expected prompt occupancy 49649, got %d", telemetry.PromptOccupancy)
	}
	if telemetry.OutputTokens != 89 {
		t.Errorf("expected output tokens 89, got %d", telemetry.OutputTokens)
	}
	if telemetry.Scope != CompletedRequestScope {
		t.Errorf("expected scope %q, got %q", CompletedRequestScope, telemetry.Scope)
	}
	if telemetry.Age != 5*time.Second {
		t.Errorf("expected age 5s, got %s", telemetry.Age)
	}
}

func TestCompletedRequestTelemetryThresholds(t *testing.T) {
	now := time.UnixMilli(1_800_000_000_000)

	tests := []struct {
		name         string
		occupancy    int
		wantDecision string
		wantWarning  bool
		wantTrip     bool
	}{
		{name: "below warning", occupancy: 15999, wantDecision: CompletedRequestDecisionVerified},
		{name: "at warning", occupancy: 16000, wantDecision: CompletedRequestDecisionWarning, wantWarning: true},
		{name: "below target", occupancy: 19999, wantDecision: CompletedRequestDecisionWarning, wantWarning: true},
		{name: "at target", occupancy: 20000, wantDecision: CompletedRequestDecisionTrip, wantWarning: true, wantTrip: true},
		{name: "above target", occupancy: 25000, wantDecision: CompletedRequestDecisionTrip, wantWarning: true, wantTrip: true},
	}

	enforcer := NewContextBudgetEnforcer()
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			telemetry := &CompletedRequestTelemetry{
				SessionID:       "ses_threshold",
				MessageID:       "msg_threshold",
				PromptOccupancy: tt.occupancy,
				CompletedAt:     now,
				Fresh:           true,
				Available:       true,
				Scope:           CompletedRequestScope,
			}

			decision := enforcer.EvaluateCompletedRequest(telemetry)
			if decision.Decision != tt.wantDecision {
				t.Errorf("expected decision %q, got %q", tt.wantDecision, decision.Decision)
			}
			if decision.Warning != tt.wantWarning {
				t.Errorf("expected warning=%v, got %v", tt.wantWarning, decision.Warning)
			}
			if decision.Trip != tt.wantTrip {
				t.Errorf("expected trip=%v, got %v", tt.wantTrip, decision.Trip)
			}
			if !decision.Enforceable {
				t.Error("expected fresh completed-request telemetry to be enforceable for delayed feedback")
			}
			if decision.Scope != CompletedRequestScope {
				t.Errorf("expected scope %q, got %q", CompletedRequestScope, decision.Scope)
			}
		})
	}
}

func TestCompletedRequestTelemetryStaleIsNotCurrentOccupancy(t *testing.T) {
	now := time.UnixMilli(1_800_000_000_000)
	completedAt := now.Add(-5 * time.Minute)
	sessionID := "ses_stale"

	export := completedRequestExport(sessionID,
		completedAssistantMessage("msg_stale", 0, 25000, 0, 100, completedAt),
	)

	adapter := newCompletedRequestTestAdapter(t, sessionID, export)
	telemetry, err := adapter.GetCompletedRequestTelemetryAt(context.Background(), sessionID, now, time.Minute)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}

	if telemetry.Fresh {
		t.Fatal("expected stale telemetry to report Fresh=false")
	}
	if telemetry.Reason == "" {
		t.Error("expected explicit stale reason")
	}

	decision := NewContextBudgetEnforcer().EvaluateCompletedRequest(telemetry)
	if decision.Decision != CompletedRequestDecisionStale {
		t.Errorf("expected stale decision, got %q", decision.Decision)
	}
	if decision.Enforceable {
		t.Error("stale completed-request telemetry must not be enforceable as current occupancy")
	}
	if decision.Warning || decision.Trip {
		t.Errorf("stale telemetry must not claim warning/trip: warning=%v trip=%v", decision.Warning, decision.Trip)
	}
}

func TestCompletedRequestTelemetryMissingCounterIsExplicit(t *testing.T) {
	now := time.UnixMilli(1_800_000_000_000)
	sessionID := "ses_missing"

	tests := []struct {
		name   string
		tokens string
	}{
		{
			name:   "missing cache write",
			tokens: `{"input":15,"output":89,"cache":{"read":49634}}`,
		},
		{
			name:   "missing cache object",
			tokens: `{"input":15,"output":89}`,
		},
		{
			name:   "missing input",
			tokens: `{"output":89,"cache":{"read":49634,"write":0}}`,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			export := fmt.Sprintf(
				`{"info":{"id":%q,"outcome":"succeeded"},"messages":[{"id":"msg_missing","type":"assistant","time":{"completed":%d},"tokens":%s}]}`,
				sessionID, now.UnixMilli(), tt.tokens,
			)

			adapter := newCompletedRequestTestAdapter(t, sessionID, export)
			telemetry, err := adapter.GetCompletedRequestTelemetryAt(context.Background(), sessionID, now, DefaultCompletedRequestMaxAge)
			if err == nil {
				t.Fatalf("expected explicit error for missing counter, got telemetry: %+v", telemetry)
			}
			if !strings.Contains(err.Error(), "INVALID completed-request telemetry") {
				t.Errorf("expected explicit INVALID error, got: %v", err)
			}
		})
	}
}

func TestCompletedRequestTelemetryInvalidCounterIsExplicit(t *testing.T) {
	now := time.UnixMilli(1_800_000_000_000)
	sessionID := "ses_invalid"

	export := fmt.Sprintf(
		`{"info":{"id":%q,"outcome":"succeeded"},"messages":[{"id":"msg_invalid","type":"assistant","time":{"completed":1800000000000},"tokens":{"input":-1,"cache":{"read":10,"write":0}}}]}`,
		sessionID,
	)

	adapter := newCompletedRequestTestAdapter(t, sessionID, export)
	_, err := adapter.GetCompletedRequestTelemetryAt(context.Background(), sessionID, now, DefaultCompletedRequestMaxAge)
	if err == nil {
		t.Fatal("expected explicit error for negative counter")
	}
	if !strings.Contains(err.Error(), "negative token counter") {
		t.Errorf("expected negative counter error, got: %v", err)
	}
}

func TestCompletedRequestTelemetryIncompleteMessagesAreIgnored(t *testing.T) {
	now := time.UnixMilli(1_800_000_000_000)
	sessionID := "ses_incomplete"

	export := fmt.Sprintf(
		`{"info":{"id":%q,"outcome":"succeeded"},"messages":[{"id":"msg_running","type":"assistant","time":{"created":1799999999000},"tokens":{"input":100,"cache":{"read":0,"write":0}}},{"id":"msg_user","type":"user","time":{"completed":1799999998000}}]}`,
		sessionID,
	)

	adapter := newCompletedRequestTestAdapter(t, sessionID, export)
	telemetry, err := adapter.GetCompletedRequestTelemetryAt(context.Background(), sessionID, now, DefaultCompletedRequestMaxAge)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if telemetry.Available {
		t.Fatal("incomplete messages must not be treated as completed-request telemetry")
	}
	if telemetry.Reason == "" {
		t.Error("expected explicit reason for unavailable completed-request telemetry")
	}

	decision := NewContextBudgetEnforcer().EvaluateCompletedRequest(telemetry)
	if decision.Decision != CompletedRequestDecisionUnknown {
		t.Errorf("expected unknown decision, got %q", decision.Decision)
	}
	if decision.Enforceable {
		t.Error("unavailable completed-request telemetry must not be enforceable")
	}
}

func TestCompletedRequestTelemetryUsesLatestCompletedMessage(t *testing.T) {
	now := time.UnixMilli(1_800_000_000_000)
	sessionID := "ses_latest"

	export := completedRequestExport(sessionID,
		completedAssistantMessage("msg_older", 0, 30000, 0, 10, now.Add(-10*time.Second)),
		completedAssistantMessage("msg_newest", 15, 49634, 0, 89, now.Add(-2*time.Second)),
	)

	adapter := newCompletedRequestTestAdapter(t, sessionID, export)
	telemetry, err := adapter.GetCompletedRequestTelemetryAt(context.Background(), sessionID, now, DefaultCompletedRequestMaxAge)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if telemetry.MessageID != "msg_newest" {
		t.Errorf("expected newest completed message, got %q", telemetry.MessageID)
	}
	if telemetry.PromptOccupancy != 49649 {
		t.Errorf("expected occupancy from newest message, got %d", telemetry.PromptOccupancy)
	}
}

func TestCompletedRequestTelemetryZeroCountersAreValid(t *testing.T) {
	now := time.UnixMilli(1_800_000_000_000)
	sessionID := "ses_zero"

	export := fmt.Sprintf(
		`{"info":{"id":%q,"outcome":"succeeded"},"messages":[{"id":"msg_zero","type":"assistant","time":{"completed":1800000000000},"tokens":{"input":0,"cache":{"read":0,"write":0}}}]}`,
		sessionID,
	)

	adapter := newCompletedRequestTestAdapter(t, sessionID, export)
	telemetry, err := adapter.GetCompletedRequestTelemetryAt(context.Background(), sessionID, now, DefaultCompletedRequestMaxAge)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if !telemetry.Available || telemetry.PromptOccupancy != 0 {
		t.Fatalf("expected valid zero occupancy, got %+v", telemetry)
	}

	decision := NewContextBudgetEnforcer().EvaluateCompletedRequest(telemetry)
	if decision.Decision != CompletedRequestDecisionVerified {
		t.Errorf("expected verified decision, got %q", decision.Decision)
	}
}

func TestCompletedRequestTelemetryFutureTimestampIsNotFresh(t *testing.T) {
	now := time.UnixMilli(1_800_000_000_000)
	sessionID := "ses_future"

	export := completedRequestExport(sessionID,
		completedAssistantMessage("msg_future", 1, 1, 0, 1, now.Add(5*time.Second)),
	)

	adapter := newCompletedRequestTestAdapter(t, sessionID, export)
	telemetry, err := adapter.GetCompletedRequestTelemetryAt(context.Background(), sessionID, now, DefaultCompletedRequestMaxAge)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if telemetry.Fresh {
		t.Fatal("future completion timestamp must not be treated as fresh")
	}
	if !strings.Contains(telemetry.Reason, "future") {
		t.Errorf("expected explicit future-timestamp reason, got %q", telemetry.Reason)
	}

	decision := NewContextBudgetEnforcer().EvaluateCompletedRequest(telemetry)
	if decision.Decision != CompletedRequestDecisionStale || decision.Enforceable {
		t.Errorf("expected non-enforceable stale decision, got %+v", decision)
	}
}

func TestCompletedRequestTelemetrySessionAttribution(t *testing.T) {
	now := time.UnixMilli(1_800_000_000_000)
	requestedSessionID := "ses_requested"
	exportedSessionID := "ses_exported"

	export := completedRequestExport(exportedSessionID,
		completedAssistantMessage("msg_attributed", 10, 20, 3, 1, now),
	)

	adapter := newCompletedRequestTestAdapter(t, requestedSessionID, export)
	_, err := adapter.GetCompletedRequestTelemetryAt(context.Background(), requestedSessionID, now, DefaultCompletedRequestMaxAge)
	if err == nil {
		t.Fatal("expected error for mismatched session identity")
	}
	if !strings.Contains(err.Error(), "does not match exported session") {
		t.Errorf("expected mismatched session error, got: %v", err)
	}
}

func TestCompletedRequestTelemetryMissingExportedSessionID(t *testing.T) {
	now := time.UnixMilli(1_800_000_000_000)
	sessionID := "ses_missing_export_id"

	export := `{"info":{"id":"","outcome":"succeeded"},"messages":[{"id":"msg_test","type":"assistant","time":{"completed":1800000000000},"tokens":{"input":10,"cache":{"read":20,"write":0}}}]}`

	adapter := newCompletedRequestTestAdapter(t, sessionID, export)
	_, err := adapter.GetCompletedRequestTelemetryAt(context.Background(), sessionID, now, DefaultCompletedRequestMaxAge)
	if err == nil {
		t.Fatal("expected error for missing exported session ID")
	}
	if !strings.Contains(err.Error(), "exported session ID is empty") {
		t.Errorf("expected missing exported session ID error, got: %v", err)
	}
}

func TestCompletedRequestTelemetryEmptyRequestedSessionID(t *testing.T) {
	now := time.UnixMilli(1_800_000_000_000)

	// Use a fake runner with no commands registered — proves no export is attempted.
	adapter := NewOpenCodeAdapter(NewController("test-package"))
	runner := NewFakeCommandRunner()
	adapter.SetCommandRunner(runner)

	_, err := adapter.GetCompletedRequestTelemetryAt(context.Background(), "", now, DefaultCompletedRequestMaxAge)
	if err == nil {
		t.Fatal("expected error for empty requested session ID")
	}
	if !strings.Contains(err.Error(), "requested session ID is empty") {
		t.Errorf("expected exact empty requested session ID error, got: %v", err)
	}
	if strings.Contains(err.Error(), "failed to export session") {
		t.Errorf("empty session ID must be rejected before export, but got export error: %v", err)
	}
}

func TestCompletedRequestTelemetryExportFailureIsExplicit(t *testing.T) {
	now := time.UnixMilli(1_800_000_000_000)
	sessionID := "ses_bad_export"

	adapter := newCompletedRequestTestAdapter(t, sessionID, `{"info":`)
	_, err := adapter.GetCompletedRequestTelemetryAt(context.Background(), sessionID, now, DefaultCompletedRequestMaxAge)
	if err == nil {
		t.Fatal("expected error for malformed export")
	}
	if !strings.Contains(err.Error(), "failed to parse session export") {
		t.Errorf("expected export parse error, got: %v", err)
	}
}

func TestCompletedRequestTelemetryRejectsInvalidMaxAge(t *testing.T) {
	sessionID := "ses_invalid_age"
	adapter := newCompletedRequestTestAdapter(t, sessionID, completedRequestExport(sessionID))

	_, err := adapter.GetCompletedRequestTelemetryAt(context.Background(), sessionID, time.Now(), 0)
	if err == nil {
		t.Fatal("expected error for non-positive max age")
	}
	if !strings.Contains(err.Error(), "max age must be positive") {
		t.Errorf("expected max age error, got: %v", err)
	}
}

func TestCompletedRequestTelemetryRejectsOccupancyOverflow(t *testing.T) {
	now := time.UnixMilli(1_800_000_000_000)
	sessionID := "ses_overflow"

	// Use values that will definitely overflow when added.
	// On 64-bit systems, MaxInt is 9223372036854775807.
	// We use MaxInt-1 for input and cache.read, which will overflow when summed.
	const maxInt = int(^uint(0) >> 1)
	inputTokens := maxInt - 1
	cacheReadTokens := maxInt - 1
	cacheWriteTokens := 0 // Even with 0, the first addition overflows

	export := fmt.Sprintf(
		`{"info":{"id":%q,"outcome":"succeeded"},"messages":[{"id":"msg_overflow","type":"assistant","time":{"completed":%d},"tokens":{"input":%d,"output":0,"cache":{"read":%d,"write":%d}}}]}`,
		sessionID, now.UnixMilli(), inputTokens, cacheReadTokens, cacheWriteTokens,
	)

	adapter := newCompletedRequestTestAdapter(t, sessionID, export)
	_, err := adapter.GetCompletedRequestTelemetryAt(context.Background(), sessionID, now, DefaultCompletedRequestMaxAge)
	if err == nil {
		t.Fatal("expected error for integer overflow in occupancy computation")
	}
	if !strings.Contains(err.Error(), "integer overflow") {
		t.Errorf("expected integer overflow error, got: %v", err)
	}
}

func TestCompletedRequestTelemetryAllowsLargeButValidOccupancy(t *testing.T) {
	now := time.UnixMilli(1_800_000_000_000)
	sessionID := "ses_large_valid"

	// Use large but non-overflowing values.
	inputTokens := 1_000_000_000
	cacheReadTokens := 1_000_000_000
	cacheWriteTokens := 1_000_000_000

	export := fmt.Sprintf(
		`{"info":{"id":%q,"outcome":"succeeded"},"messages":[{"id":"msg_large","type":"assistant","time":{"completed":%d},"tokens":{"input":%d,"output":0,"cache":{"read":%d,"write":%d}}}]}`,
		sessionID, now.UnixMilli(), inputTokens, cacheReadTokens, cacheWriteTokens,
	)

	adapter := newCompletedRequestTestAdapter(t, sessionID, export)
	telemetry, err := adapter.GetCompletedRequestTelemetryAt(context.Background(), sessionID, now, DefaultCompletedRequestMaxAge)
	if err != nil {
		t.Fatalf("unexpected error for large but valid occupancy: %v", err)
	}

	expectedOccupancy := inputTokens + cacheReadTokens + cacheWriteTokens
	if telemetry.PromptOccupancy != expectedOccupancy {
		t.Errorf("expected occupancy %d, got %d", expectedOccupancy, telemetry.PromptOccupancy)
	}
}

func TestCompletedRequestTelemetryRejectsUnsupportedPresentOutcome(t *testing.T) {
	now := time.UnixMilli(1_800_000_000_000)
	sessionID := "ses_running"

	tests := []struct {
		name    string
		outcome string
	}{
		{name: "running", outcome: "running"},
		{name: "legacy completed", outcome: "completed"},
		{name: "legacy error", outcome: "error"},
		{name: "unknown", outcome: "unknown"},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			export := fmt.Sprintf(
				`{"info":{"id":%q,"outcome":%q},"messages":[{"id":"msg_test","type":"assistant","time":{"completed":%d},"tokens":{"input":10,"output":5,"cache":{"read":20,"write":0}}}]}`,
				sessionID, tt.outcome, now.UnixMilli(),
			)

			adapter := newCompletedRequestTestAdapter(t, sessionID, export)
			_, err := adapter.GetCompletedRequestTelemetryAt(context.Background(), sessionID, now, DefaultCompletedRequestMaxAge)
			if err == nil {
				t.Fatalf("expected error for unsupported present outcome %q", tt.outcome)
			}
			if !strings.Contains(err.Error(), "schema-invalid session outcome") {
				t.Errorf("expected schema-invalid session outcome error, got: %v", err)
			}
			if !strings.Contains(err.Error(), tt.outcome) {
				t.Errorf("expected error to identify outcome %q, got: %v", tt.outcome, err)
			}
		})
	}
}

func TestCompletedRequestTelemetryAcceptsAbsentOutcomeForInFlightSession(t *testing.T) {
	now := time.UnixMilli(1_800_000_000_000)
	completedAt := now.Add(-5 * time.Second)
	sessionID := "ses_in_flight"

	// The pinned OpenCode v2.2.5 schema omits the outcome until the session
	// reaches a terminal transition, so an in-flight export has no outcome.
	export := fmt.Sprintf(
		`{"info":{"id":%q},"messages":[{"id":"msg_completed","type":"assistant","time":{"completed":%d},"tokens":{"input":15,"output":89,"cache":{"read":49634,"write":0}}}]}`,
		sessionID, completedAt.UnixMilli(),
	)

	adapter := newCompletedRequestTestAdapter(t, sessionID, export)
	telemetry, err := adapter.GetCompletedRequestTelemetryAt(context.Background(), sessionID, now, DefaultCompletedRequestMaxAge)
	if err != nil {
		t.Fatalf("in-flight session with a completed message must not be rejected: %v", err)
	}
	if !telemetry.Available {
		t.Fatalf("expected available telemetry, reason: %s", telemetry.Reason)
	}
	if !telemetry.Fresh {
		t.Fatalf("expected fresh telemetry, reason: %s", telemetry.Reason)
	}
	if telemetry.MessageID != "msg_completed" || telemetry.PromptOccupancy != 49649 {
		t.Errorf("unexpected telemetry: message=%q occupancy=%d", telemetry.MessageID, telemetry.PromptOccupancy)
	}

	decision := NewContextBudgetEnforcer().EvaluateCompletedRequest(telemetry)
	if decision.Decision != CompletedRequestDecisionTrip || !decision.Enforceable {
		t.Errorf("expected enforceable trip decision for fresh delayed feedback, got %+v", decision)
	}
}

func TestCompletedRequestTelemetryAbsentOutcomeWithoutCompletedMessageIsUnavailable(t *testing.T) {
	now := time.UnixMilli(1_800_000_000_000)
	sessionID := "ses_in_flight_no_completion"

	// No outcome and no completed assistant message: delayed feedback is not
	// yet known. This must be unavailable telemetry, not an error and not a
	// false success or false occupancy.
	export := fmt.Sprintf(
		`{"info":{"id":%q},"messages":[{"id":"msg_running","type":"assistant","time":{"created":%d},"tokens":{"input":100,"cache":{"read":0,"write":0}}}]}`,
		sessionID, now.Add(-time.Second).UnixMilli(),
	)

	adapter := newCompletedRequestTestAdapter(t, sessionID, export)
	telemetry, err := adapter.GetCompletedRequestTelemetryAt(context.Background(), sessionID, now, DefaultCompletedRequestMaxAge)
	if err != nil {
		t.Fatalf("absent outcome without a completed message must not error: %v", err)
	}
	if telemetry.Available {
		t.Fatal("expected unavailable telemetry before any completed assistant message")
	}
	if telemetry.Reason == "" {
		t.Error("expected explicit reason for unavailable telemetry")
	}

	decision := NewContextBudgetEnforcer().EvaluateCompletedRequest(telemetry)
	if decision.Decision != CompletedRequestDecisionUnknown || decision.Enforceable {
		t.Errorf("expected non-enforceable unknown decision, got %+v", decision)
	}
}

func TestCompletedRequestTelemetryAcceptsTerminalOutcomes(t *testing.T) {
	now := time.UnixMilli(1_800_000_000_000)

	tests := []struct {
		name    string
		outcome string
	}{
		{name: "succeeded", outcome: "succeeded"},
		{name: "failed", outcome: "failed"},
		{name: "interrupted", outcome: "interrupted"},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			sessionID := "ses_" + tt.outcome

			export := fmt.Sprintf(
				`{"info":{"id":%q,"outcome":%q},"messages":[{"id":"msg_test","type":"assistant","time":{"completed":%d},"tokens":{"input":10,"output":5,"cache":{"read":20,"write":0}}}]}`,
				sessionID, tt.outcome, now.UnixMilli(),
			)

			adapter := newCompletedRequestTestAdapter(t, sessionID, export)
			telemetry, err := adapter.GetCompletedRequestTelemetryAt(context.Background(), sessionID, now, DefaultCompletedRequestMaxAge)
			if err != nil {
				t.Fatalf("unexpected error for terminal outcome %q: %v", tt.outcome, err)
			}
			if !telemetry.Available {
				t.Errorf("expected telemetry to be available for outcome %q", tt.outcome)
			}
		})
	}
}
