package v3

import (
	"context"
	"encoding/json"
	"fmt"
	"os/exec"
	"strings"
	"time"
)

// CommandRunner is the interface for executing commands (for testing).
type CommandRunner interface {
	Run(command string) (string, error)
	RunContext(ctx context.Context, command string) (string, error)
}

// OpenCodeAdapter provides integration with OpenCode v2.2.5 API.
type OpenCodeAdapter struct {
	serviceURL      string
	controller      *Controller
	managedSessions map[string]bool // Explicitly managed session IDs
	commandRunner   CommandRunner   // Injected command runner for testing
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
	Input     int       `json:"input"`
	Output    int       `json:"output"`
	Reasoning int       `json:"reasoning"`
	Cache     CacheInfo `json:"cache"`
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
	Tokens  *MessageTokens  `json:"tokens,omitempty"`
}

// MessageTime represents message timing.
type MessageTime struct {
	Created   int64 `json:"created"`
	Streamed  int64 `json:"streamed,omitempty"`
	Completed int64 `json:"completed,omitempty"`
}

// ActiveSession represents an active session from the API.
type ActiveSession struct {
	Type string `json:"type"` // "running", "idle", etc.
}

// ActiveSessionsResponse represents the response from /api/session/active
type ActiveSessionsResponse struct {
	Data map[string]ActiveSession `json:"data"`
}

// NewOpenCodeAdapter creates a new OpenCode adapter with the given controller.
func NewOpenCodeAdapter(controller *Controller) *OpenCodeAdapter {
	return &OpenCodeAdapter{
		controller:      controller,
		serviceURL:      "", // Will be discovered via service status
		managedSessions: make(map[string]bool),
		commandRunner:   nil, // Use real exec.Command by default
	}
}

// SetCommandRunner injects a command runner for testing.
func (a *OpenCodeAdapter) SetCommandRunner(runner CommandRunner) {
	a.commandRunner = runner
}

// runCommand executes a command using the injected runner or real exec.
func (a *OpenCodeAdapter) runCommand(args ...string) (string, error) {
	if a.commandRunner != nil {
		// Use injected runner for testing
		cmdStr := strings.Join(append([]string{"opencode"}, args...), " ")
		return a.commandRunner.Run(cmdStr)
	}

	// Use real command execution
	cmd := exec.Command("opencode", args...)
	output, err := cmd.Output()
	if err != nil {
		return "", err
	}
	return string(output), nil
}

// runCommandContext executes a command with context support using the injected runner or real exec.
func (a *OpenCodeAdapter) runCommandContext(ctx context.Context, args ...string) (string, error) {
	if a.commandRunner != nil {
		// Use injected runner for testing with context
		cmdStr := strings.Join(append([]string{"opencode"}, args...), " ")
		return a.commandRunner.RunContext(ctx, cmdStr)
	}

	// Use real command execution with context
	cmd := exec.CommandContext(ctx, "opencode", args...)
	output, err := cmd.Output()
	if err != nil {
		return "", err
	}
	return string(output), nil
}

// DiscoverService discovers the OpenCode background service URL.
func (a *OpenCodeAdapter) DiscoverService() error {
	var output []byte
	var err error

	// Use the injected command runner if available (for testing)
	if a.commandRunner != nil {
		cmdStr := "opencode service status"
		outputStr, cmdErr := a.commandRunner.Run(cmdStr)
		output = []byte(outputStr)
		err = cmdErr
	} else {
		// Use real command execution
		cmd := exec.Command("opencode", "service", "status")
		output, err = cmd.Output()
	}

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

// AddManagedSession adds a session ID to the managed sessions list.
func (a *OpenCodeAdapter) AddManagedSession(sessionID string) {
	a.managedSessions[sessionID] = true
}

// RemoveManagedSession removes a session ID from the managed sessions list.
func (a *OpenCodeAdapter) RemoveManagedSession(sessionID string) {
	delete(a.managedSessions, sessionID)
}

// IsManagedSession checks if a session is explicitly managed.
func (a *OpenCodeAdapter) IsManagedSession(sessionID string) bool {
	return a.managedSessions[sessionID]
}

// GetActiveSessions returns the list of currently active sessions from the API.
// This is the authoritative source of current session activity.
func (a *OpenCodeAdapter) GetActiveSessions(ctx context.Context) ([]string, error) {
	output, err := a.runCommandContext(ctx, "api", "GET", "/api/session/active")
	if err != nil {
		return nil, fmt.Errorf("failed to get active sessions: %w", err)
	}

	var response ActiveSessionsResponse
	if err := json.Unmarshal([]byte(output), &response); err != nil {
		return nil, fmt.Errorf("failed to parse active sessions response: %w", err)
	}

	activeSessions := make([]string, 0, len(response.Data))
	for sessionID := range response.Data {
		activeSessions = append(activeSessions, sessionID)
	}

	return activeSessions, nil
}

// IsSessionActive checks if a specific session is currently active.
func (a *OpenCodeAdapter) IsSessionActive(ctx context.Context, sessionID string) (bool, error) {
	activeSessions, err := a.GetActiveSessions(ctx)
	if err != nil {
		return false, err
	}

	for _, activeID := range activeSessions {
		if activeID == sessionID {
			return true, nil
		}
	}

	return false, nil
}

// ListSessions lists all sessions in the current project.
func (a *OpenCodeAdapter) ListSessions() ([]string, error) {
	var output []byte
	var err error

	// Use the injected command runner if available (for testing)
	if a.commandRunner != nil {
		cmdStr := "opencode session list"
		outputStr, cmdErr := a.commandRunner.Run(cmdStr)
		output = []byte(outputStr)
		err = cmdErr
	} else {
		// Use real command execution
		cmd := exec.Command("opencode", "session", "list")
		output, err = cmd.Output()
	}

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
func (a *OpenCodeAdapter) ExportSession(ctx context.Context, sessionID string) (*SessionExport, error) {
	// Use the injected command runner if available (for testing)
	var output []byte
	var err error

	if a.commandRunner != nil {
		cmdStr := fmt.Sprintf("opencode session export %s", sessionID)
		outputStr, cmdErr := a.commandRunner.RunContext(ctx, cmdStr)
		output = []byte(outputStr)
		err = cmdErr
	} else {
		// Use real command execution with context
		cmd := exec.CommandContext(ctx, "opencode", "session", "export", sessionID)
		output, err = cmd.Output()
	}

	if err != nil {
		return nil, fmt.Errorf("failed to export session %s: %w", sessionID, err)
	}

	// Check if output is empty or invalid JSON
	if len(strings.TrimSpace(string(output))) == 0 {
		return nil, fmt.Errorf("session export returned empty output for session %s", sessionID)
	}

	var export SessionExport
	if err := json.Unmarshal(output, &export); err != nil {
		return nil, fmt.Errorf("failed to parse session export for %s: %w", sessionID, err)
	}

	return &export, nil
}

// GetSessionContextOccupancy returns the actual context occupancy for a session.
//
// IMPORTANT: Per-request prompt occupancy is NOT available in OpenCode export format.
// This method now enforces fail-closed behavior: when verified occupancy is unavailable,
// it returns an explicit UNKNOWN error and rejects execution rather than using conservative estimates.
//
// Returns:
//   - Verified context occupancy if HasVerifiedOccupancy is true (currently never happens)
//   - Error with explicit UNKNOWN status if verified occupancy is unavailable
//
// For telemetry details, see GetContextOccupancyTelemetry() which explicitly marks
// PerRequestPromptOccupancy as unavailable in the current export format.
//
// Completed-request telemetry is available separately through
// GetCompletedRequestTelemetry(). It is delayed feedback from the most recent
// finished assistant request and is intentionally NOT accepted here as current
// or pre-request occupancy.
func (a *OpenCodeAdapter) GetSessionContextOccupancy(ctx context.Context, sessionID string) (int, error) {
	telemetry, err := a.GetContextOccupancyTelemetry(ctx, sessionID)
	if err != nil {
		return 0, err
	}

	// Enforce fail-closed behavior: reject execution when verified occupancy is unavailable
	if !telemetry.HasVerifiedOccupancy {
		return 0, fmt.Errorf("UNKNOWN: verified context occupancy not available for session %s (per-request occupancy not available in export format; conservative estimation removed from budget enforcement)", sessionID)
	}

	// Only return occupancy if verified (currently unreachable code path)
	return telemetry.PerRequestPromptOccupancy, nil
}

// IsSessionQuiescent checks if a session is quiescent (idle and stable).
func (a *OpenCodeAdapter) IsSessionQuiescent(ctx context.Context, sessionID string) (bool, error) {
	// First check if the session is active using the authoritative API
	isActive, err := a.IsSessionActive(ctx, sessionID)
	if err != nil {
		return false, fmt.Errorf("failed to check if session %s is active: %w", sessionID, err)
	}

	// If the session is active, it's not quiescent
	if isActive {
		return false, nil
	}

	// Get session export for additional verification
	export, err := a.ExportSession(ctx, sessionID)
	if err != nil {
		return false, fmt.Errorf("failed to export session %s: %w", sessionID, err)
	}

	// Check if session has a terminal outcome. The verified OpenCode v2.2.5
	// literals are "succeeded", "failed" and "interrupted".
	if !IsTerminalSessionOutcome(export.Info.Outcome) {
		return false, nil
	}

	// Check if idle timestamp is recent (within last 5 seconds)
	now := time.Now().UnixMilli()
	idleAge := now - export.Info.Time.Idle

	// Session is quiescent if idle for at least 1 second and outcome is terminal
	return idleAge >= 1000, nil
}

// GetSessionTokens returns token usage for a session.
func (a *OpenCodeAdapter) GetSessionTokens(ctx context.Context, sessionID string) (*TokenInfo, error) {
	export, err := a.ExportSession(ctx, sessionID)
	if err != nil {
		return nil, err
	}

	return &export.Info.Tokens, nil
}

// VerifyQuiescence verifies that a session is quiescent before state transition.
// This should be called before CHECKPOINT_PUBLISH to ensure no active processing.
func (a *OpenCodeAdapter) VerifyQuiescence(ctx context.Context, sessionID string) error {
	quiescent, err := a.IsSessionQuiescent(ctx, sessionID)
	if err != nil {
		return fmt.Errorf("failed to verify quiescence: %w", err)
	}

	if !quiescent {
		return fmt.Errorf("session %s is not quiescent", sessionID)
	}

	return nil
}

// CompletedRequestBudgetResult is the outcome of evaluating completed-request
// delayed feedback against the configured budget before execution.
type CompletedRequestBudgetResult struct {
	// WithinBudget reports whether execution may proceed. It is true when
	// telemetry is unavailable, stale or fresh-but-below-target; it is false
	// only when fresh completed-request telemetry trips the target.
	WithinBudget bool
	// Enforceable reports whether the decision came from fresh completed-request
	// telemetry. False means delayed feedback was unavailable or stale and no
	// budget enforcement was possible (explicitly not a pass on live occupancy).
	Enforceable bool
	// Occupancy is the fresh completed-request prompt occupancy, or 0 when
	// unavailable. Never live or pre-request occupancy.
	Occupancy int
	// MessageID is the completed assistant message the feedback came from.
	MessageID string
	// Age is the completed-request telemetry age at evaluation time.
	Age time.Duration
	// Reason explains the decision, including explicit non-enforceable cases.
	Reason string
}

// CheckCompletedRequestBudget evaluates completed-request delayed feedback
// against the controller budget before execution. This is the only verified
// budget signal available in the OpenCode v2.2.5 export format: per-request
// live occupancy does not exist, so the pre-execution gate must consume the
// most recent completed assistant request rather than demand unavailable live
// telemetry (which CheckContextBudget/GetSessionContextOccupancy fail closed
// on by design).
//
// Semantics:
//   - Fresh telemetry at/above target: WithinBudget=false (fail closed).
//   - Fresh telemetry below target: WithinBudget=true, Enforceable=true.
//   - Stale or missing telemetry: WithinBudget=true, Enforceable=false with an
//     explicit reason; unavailable delayed feedback must not block execution.
//   - Present unsupported session outcome: explicit INVALID error (fail closed).
func (a *OpenCodeAdapter) CheckCompletedRequestBudget(ctx context.Context, sessionID string) (*CompletedRequestBudgetResult, error) {
	telemetry, err := a.GetCompletedRequestTelemetry(ctx, sessionID)
	if err != nil {
		return nil, err
	}

	budget := a.controller.Budget()

	result := &CompletedRequestBudgetResult{WithinBudget: true}

	if telemetry == nil || !telemetry.Available {
		reason := "completed-request telemetry unavailable"
		if telemetry != nil && telemetry.Reason != "" {
			reason = telemetry.Reason
		}
		result.Reason = fmt.Sprintf("not enforceable: %s", reason)
		return result, nil
	}

	if !telemetry.Fresh {
		reason := telemetry.Reason
		if reason == "" {
			reason = "completed-request telemetry is stale"
		}
		result.Reason = fmt.Sprintf("not enforceable: %s", reason)
		return result, nil
	}

	result.Enforceable = true
	result.Occupancy = telemetry.PromptOccupancy
	result.MessageID = telemetry.MessageID
	result.Age = telemetry.Age

	if budget != nil && telemetry.PromptOccupancy >= budget.TargetTokens {
		result.WithinBudget = false
		result.Reason = fmt.Sprintf("completed-request occupancy %d >= target %d (message %s, age %s)",
			telemetry.PromptOccupancy, budget.TargetTokens, telemetry.MessageID, telemetry.Age)
		return result, nil
	}

	result.WithinBudget = true
	if budget != nil && telemetry.PromptOccupancy >= budget.WarningTokens {
		result.Reason = fmt.Sprintf("completed-request occupancy %d >= warning %d (message %s, age %s)",
			telemetry.PromptOccupancy, budget.WarningTokens, telemetry.MessageID, telemetry.Age)
	} else {
		result.Reason = fmt.Sprintf("completed-request occupancy %d within budget (message %s, age %s)",
			telemetry.PromptOccupancy, telemetry.MessageID, telemetry.Age)
	}
	return result, nil
}

// EvaluateCompletedRequestBudget evaluates pre-extracted completed-request telemetry
// against the controller budget. This avoids redundant telemetry extraction when the
// caller already has the telemetry instance (e.g., for both budget gate and delayed-feedback
// evaluation in the same execution flow).
//
// Semantics match CheckCompletedRequestBudget but operate on provided telemetry:
//   - Fresh telemetry at/above target: WithinBudget=false (fail closed).
//   - Fresh telemetry below target: WithinBudget=true, Enforceable=true.
//   - Stale or missing telemetry: WithinBudget=true, Enforceable=false with an
//     explicit reason; unavailable delayed feedback must not block execution.
func (a *OpenCodeAdapter) EvaluateCompletedRequestBudget(telemetry *CompletedRequestTelemetry, sessionID string) *CompletedRequestBudgetResult {
	budget := a.controller.Budget()

	result := &CompletedRequestBudgetResult{WithinBudget: true}

	if telemetry == nil || !telemetry.Available {
		reason := "completed-request telemetry unavailable"
		if telemetry != nil && telemetry.Reason != "" {
			reason = telemetry.Reason
		}
		result.Reason = fmt.Sprintf("not enforceable: %s", reason)
		return result
	}

	if !telemetry.Fresh {
		reason := telemetry.Reason
		if reason == "" {
			reason = "completed-request telemetry is stale"
		}
		result.Reason = fmt.Sprintf("not enforceable: %s", reason)
		return result
	}

	result.Enforceable = true
	result.Occupancy = telemetry.PromptOccupancy
	result.MessageID = telemetry.MessageID
	result.Age = telemetry.Age

	if budget != nil && telemetry.PromptOccupancy >= budget.TargetTokens {
		result.WithinBudget = false
		result.Reason = fmt.Sprintf("completed-request occupancy %d >= target %d (message %s, age %s)",
			telemetry.PromptOccupancy, budget.TargetTokens, telemetry.MessageID, telemetry.Age)
		return result
	}

	result.WithinBudget = true
	if budget != nil && telemetry.PromptOccupancy >= budget.WarningTokens {
		result.Reason = fmt.Sprintf("completed-request occupancy %d >= warning %d (message %s, age %s)",
			telemetry.PromptOccupancy, budget.WarningTokens, telemetry.MessageID, telemetry.Age)
	} else {
		result.Reason = fmt.Sprintf("completed-request occupancy %d within budget (message %s, age %s)",
			telemetry.PromptOccupancy, telemetry.MessageID, telemetry.Age)
	}
	return result
}

// CheckContextBudget checks if a session's token usage is within budget.
// Returns true if within budget, false if exceeded or unknown.
//
// NOTE: This gate requires verified per-request live occupancy, which is not
// available in the OpenCode v2.2.5 export format, so it always fails closed.
// The production execution path uses CheckCompletedRequestBudget instead; this
// method is retained for its fail-closed contract and must not be used as the
// pre-execution budget gate.
func (a *OpenCodeAdapter) CheckContextBudget(ctx context.Context, sessionID string) (bool, error) {
	// Get actual context occupancy instead of cumulative tokens
	contextOccupancy, err := a.GetSessionContextOccupancy(ctx, sessionID)
	if err != nil {
		return false, err
	}

	budget := a.controller.Budget()

	// If telemetry is unknown, fail closed
	if budget.UnknownTelemetry {
		return false, fmt.Errorf("context telemetry unknown (R4 scope)")
	}

	// Check if context occupancy exceeds target
	if contextOccupancy >= budget.TargetTokens {
		return false, nil
	}

	return true, nil
}

// InterruptSession interrupts a session using the verified native API.
// This is restricted to explicitly managed session IDs only.
func (a *OpenCodeAdapter) InterruptSession(ctx context.Context, sessionID string) error {
	// Check if the session is explicitly managed
	if !a.IsManagedSession(sessionID) {
		return fmt.Errorf("session %s is not explicitly managed, cannot interrupt", sessionID)
	}

	// Use the verified native API endpoint with context
	output, err := a.runCommandContext(ctx, "api", "POST", fmt.Sprintf("/api/session/%s/interrupt", sessionID))
	if err != nil {
		return fmt.Errorf("failed to interrupt session %s: %w", sessionID, err)
	}

	// Validate the actual API response {"interrupted":true}
	var ack struct {
		Interrupted bool `json:"interrupted"`
	}
	if err := json.Unmarshal([]byte(output), &ack); err != nil {
		return fmt.Errorf("failed to parse interrupt acknowledgement for session %s: %w", sessionID, err)
	}

	if !ack.Interrupted {
		return fmt.Errorf("interrupt acknowledgement rejected for session %s: interrupted field is false or missing", sessionID)
	}

	// After successful acknowledgement, verify through the authoritative active-session API
	// that the managed session is no longer active, using bounded verification
	maxAttempts := 3
	for attempt := 0; attempt < maxAttempts; attempt++ {
		isActive, err := a.IsSessionActive(ctx, sessionID)
		if err != nil {
			return fmt.Errorf("failed to verify session %s is inactive after interrupt: %w", sessionID, err)
		}

		if !isActive {
			// Session successfully interrupted and no longer active
			return nil
		}

		// If still active on the last attempt, report failure
		if attempt == maxAttempts-1 {
			return fmt.Errorf("session %s still active after interrupt acknowledgement (verified %d times)", sessionID, maxAttempts)
		}

		// Brief pause before retry (bounded verification) with context support
		select {
		case <-ctx.Done():
			return fmt.Errorf("interrupt verification cancelled for session %s: %w", sessionID, ctx.Err())
		case <-time.After(100 * time.Millisecond):
			// Continue to next attempt
		}
	}

	return nil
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

	// Check if we can get active sessions (authoritative source)
	ctx := context.Background()
	_, err = a.GetActiveSessions(ctx)
	if err != nil {
		return fmt.Errorf("active sessions check failed: %w", err)
	}

	// Check if controller is in valid state
	state := a.controller.State()
	if state == nil {
		return fmt.Errorf("controller state is nil")
	}

	return nil
}
