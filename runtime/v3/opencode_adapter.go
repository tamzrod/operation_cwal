package v3

import (
	"encoding/json"
	"fmt"
	"os/exec"
	"strings"
	"time"
)

// OpenCodeAdapter provides integration with OpenCode v2.2.5 API.
type OpenCodeAdapter struct {
	serviceURL string
	controller *Controller
}

// SessionInfo represents session telemetry from OpenCode export.
type SessionInfo struct {
	ID        string    `json:"id"`
	ProjectID string    `json:"projectID"`
	Cost      float64   `json:"cost"`
	Tokens    TokenInfo `json:"tokens"`
	Outcome   string    `json:"outcome"`
	Time      TimeInfo  `json:"time"`
	Title     string    `json:"title"`
	Location  Location  `json:"location"`
}

// TokenInfo represents token usage telemetry.
type TokenInfo struct {
	Input     int         `json:"input"`
	Output    int         `json:"output"`
	Reasoning int         `json:"reasoning"`
	Cache     CacheInfo   `json:"cache"`
}

// CacheInfo represents cache read/write telemetry.
type CacheInfo struct {
	Read  int `json:"read"`
	Write int `json:"write"`
}

// TimeInfo represents session timing telemetry.
type TimeInfo struct {
	Created int64 `json:"created"`
	Updated int64 `json:"updated"`
	Busy    int64 `json:"busy"`
	Idle    int64 `json:"idle"`
}

// Location represents session location context.
type Location struct {
	Directory string `json:"directory"`
}

// SessionExport represents complete session export data.
type SessionExport struct {
	Info     SessionInfo `json:"info"`
	Messages []Message   `json:"messages"`
}

// Message represents a session message.
type Message struct {
	ID      string          `json:"id"`
	Time    MessageTime     `json:"time"`
	Text    string          `json:"text,omitempty"`
	Type    string          `json:"type"`
	Content json.RawMessage `json:"content,omitempty"`
}

// MessageTime represents message timing.
type MessageTime struct {
	Created   int64 `json:"created"`
	Streamed  int64 `json:"streamed,omitempty"`
	Completed int64 `json:"completed,omitempty"`
}

// NewOpenCodeAdapter creates a new OpenCode adapter with the given controller.
func NewOpenCodeAdapter(controller *Controller) *OpenCodeAdapter {
	return &OpenCodeAdapter{
		controller: controller,
		serviceURL: "", // Will be discovered via service status
	}
}

// DiscoverService discovers the OpenCode background service URL.
func (a *OpenCodeAdapter) DiscoverService() error {
	cmd := exec.Command("opencode", "service", "status")
	output, err := cmd.Output()
	if err != nil {
		return fmt.Errorf("failed to get service status: %w", err)
	}

	url := strings.TrimSpace(string(output))
	if url == "" {
		return fmt.Errorf("service status returned empty URL")
	}

	a.serviceURL = url
	return nil
}

// GetServiceURL returns the discovered service URL.
func (a *OpenCodeAdapter) GetServiceURL() string {
	return a.serviceURL
}

// ListSessions lists all sessions in the current project.
func (a *OpenCodeAdapter) ListSessions() ([]string, error) {
	cmd := exec.Command("opencode", "session", "list")
	output, err := cmd.Output()
	if err != nil {
		return nil, fmt.Errorf("failed to list sessions: %w", err)
	}

	lines := strings.Split(strings.TrimSpace(string(output)), "\n")
	sessions := make([]string, 0, len(lines))

	for _, line := range lines {
		if line == "" {
			continue
		}
		fields := strings.Fields(line)
		if len(fields) > 0 {
			sessions = append(sessions, fields[0])
		}
	}

	return sessions, nil
}

// ExportSession exports a session by ID.
func (a *OpenCodeAdapter) ExportSession(sessionID string) (*SessionExport, error) {
	cmd := exec.Command("opencode", "session", "export", sessionID)
	output, err := cmd.Output()
	if err != nil {
		return nil, fmt.Errorf("failed to export session %s: %w", sessionID, err)
	}

	var export SessionExport
	if err := json.Unmarshal(output, &export); err != nil {
		return nil, fmt.Errorf("failed to parse session export: %w", err)
	}

	return &export, nil
}

// IsSessionQuiescent checks if a session is quiescent (idle and stable).
func (a *OpenCodeAdapter) IsSessionQuiescent(sessionID string) (bool, error) {
	export, err := a.ExportSession(sessionID)
	if err != nil {
		return false, err
	}

	// Check if session has a terminal outcome
	if export.Info.Outcome != "completed" && export.Info.Outcome != "interrupted" {
		return false, nil
	}

	// Check if idle timestamp is recent (within last 5 seconds)
	now := time.Now().UnixMilli()
	idleAge := now - export.Info.Time.Idle
	
	// Session is quiescent if idle for at least 1 second and outcome is terminal
	return idleAge >= 1000, nil
}

// GetSessionTokens returns token usage for a session.
func (a *OpenCodeAdapter) GetSessionTokens(sessionID string) (*TokenInfo, error) {
	export, err := a.ExportSession(sessionID)
	if err != nil {
		return nil, err
	}

	return &export.Info.Tokens, nil
}

// VerifyQuiescence verifies that a session is quiescent before state transition.
// This should be called before CHECKPOINT_PUBLISH to ensure no active processing.
func (a *OpenCodeAdapter) VerifyQuiescence(sessionID string) error {
	quiescent, err := a.IsSessionQuiescent(sessionID)
	if err != nil {
		return fmt.Errorf("failed to verify quiescence: %w", err)
	}

	if !quiescent {
		return fmt.Errorf("session %s is not quiescent", sessionID)
	}

	return nil
}

// CheckContextBudget checks if a session's token usage is within budget.
// Returns true if within budget, false if exceeded or unknown.
func (a *OpenCodeAdapter) CheckContextBudget(sessionID string) (bool, error) {
	tokens, err := a.GetSessionTokens(sessionID)
	if err != nil {
		return false, err
	}

	budget := a.controller.Budget()
	
	// If telemetry is unknown, fail closed
	if budget.UnknownTelemetry {
		return false, fmt.Errorf("context telemetry unknown (R4 scope)")
	}

	// Check if input tokens exceed target
	totalTokens := tokens.Input + tokens.Output
	if totalTokens >= budget.TargetTokens {
		return false, nil
	}

	return true, nil
}

// GetActiveSessions returns a list of sessions that are not quiescent.
func (a *OpenCodeAdapter) GetActiveSessions() ([]string, error) {
	sessions, err := a.ListSessions()
	if err != nil {
		return nil, err
	}

	active := make([]string, 0)
	for _, sessionID := range sessions {
		quiescent, err := a.IsSessionQuiescent(sessionID)
		if err != nil {
			// If we can't determine quiescence, assume active (fail closed)
			active = append(active, sessionID)
			continue
		}
		if !quiescent {
			active = append(active, sessionID)
		}
	}

	return active, nil
}

// ValidateIntegration validates that the adapter can integrate with the controller.
// This performs basic checks without launching actual model sessions.
func (a *OpenCodeAdapter) ValidateIntegration() error {
	// Check if service is discoverable
	if err := a.DiscoverService(); err != nil {
		return fmt.Errorf("service discovery failed: %w", err)
	}

	// Check if we can list sessions
	_, err := a.ListSessions()
	if err != nil {
		return fmt.Errorf("session listing failed: %w", err)
	}

	// Check if controller is in valid state
	state := a.controller.State()
	if state == nil {
		return fmt.Errorf("controller state is nil")
	}

	return nil
}