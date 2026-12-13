package v3

import (
	"context"
	"encoding/json"
	"fmt"
	"testing"
	"time"
)

// TestIsTerminalSessionOutcome verifies the canonical classifier against the
// verified OpenCode v2.2.5 schema. Legacy and absent values are non-terminal.
func TestIsTerminalSessionOutcome(t *testing.T) {
	tests := []struct {
		name     string
		outcome  string
		terminal bool
	}{
		{name: "succeeded", outcome: "succeeded", terminal: true},
		{name: "failed", outcome: "failed", terminal: true},
		{name: "interrupted", outcome: "interrupted", terminal: true},
		{name: "running", outcome: "running", terminal: false},
		{name: "legacy completed", outcome: "completed", terminal: false},
		{name: "legacy error", outcome: "error", terminal: false},
		{name: "unknown", outcome: "unknown", terminal: false},
		{name: "empty", outcome: "", terminal: false},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if got := IsTerminalSessionOutcome(tt.outcome); got != tt.terminal {
				t.Errorf("IsTerminalSessionOutcome(%q) = %v, want %v", tt.outcome, got, tt.terminal)
			}
		})
	}
}

// TestIsSessionQuiescentTerminalOutcomeSchema verifies that quiescence uses the
// verified terminal literals and fails closed for legacy or absent outcomes.
func TestIsSessionQuiescentTerminalOutcomeSchema(t *testing.T) {
	idle := time.Now().Add(-2 * time.Second).UnixMilli()

	newAdapter := func(t *testing.T, sessionID, outcome, activeJSON string) *OpenCodeAdapter {
		t.Helper()

		export := SessionExport{
			Info: SessionInfo{
				ID:      sessionID,
				Outcome: outcome,
				Time:    TimeInfo{Idle: idle},
			},
			Messages: []Message{},
		}
		exportJSON, err := json.Marshal(export)
		if err != nil {
			t.Fatalf("failed to marshal export: %v", err)
		}

		adapter := NewOpenCodeAdapter(NewController("test-package"))
		runner := NewFakeCommandRunner()
		runner.AddCommandOutput(fmt.Sprintf("opencode session export %s", sessionID), string(exportJSON))
		runner.AddCommandOutput("opencode api GET /api/session/active", activeJSON)
		adapter.SetCommandRunner(runner)

		return adapter
	}

	tests := []struct {
		name      string
		outcome   string
		wantQuiet bool
	}{
		{name: "succeeded", outcome: "succeeded", wantQuiet: true},
		{name: "failed", outcome: "failed", wantQuiet: true},
		{name: "interrupted", outcome: "interrupted", wantQuiet: true},
		{name: "running", outcome: "running", wantQuiet: false},
		{name: "legacy completed", outcome: "completed", wantQuiet: false},
		{name: "legacy error", outcome: "error", wantQuiet: false},
		{name: "empty", outcome: "", wantQuiet: false},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			sessionID := "ses_quiescence_" + tt.name
			adapter := newAdapter(t, sessionID, tt.outcome, `{"data":{}}`)

			quiescent, err := adapter.IsSessionQuiescent(context.Background(), sessionID)
			if err != nil {
				t.Fatalf("unexpected error: %v", err)
			}
			if quiescent != tt.wantQuiet {
				t.Errorf("IsSessionQuiescent() = %v, want %v for outcome %q", quiescent, tt.wantQuiet, tt.outcome)
			}
		})
	}

	t.Run("active session is never quiescent", func(t *testing.T) {
		sessionID := "ses_quiescence_active"
		activeJSON := fmt.Sprintf(`{"data":{%q:{"type":"running"}}}`, sessionID)
		adapter := newAdapter(t, sessionID, "succeeded", activeJSON)

		quiescent, err := adapter.IsSessionQuiescent(context.Background(), sessionID)
		if err != nil {
			t.Fatalf("unexpected error: %v", err)
		}
		if quiescent {
			t.Error("Active session must not be reported as quiescent")
		}
	})
}
