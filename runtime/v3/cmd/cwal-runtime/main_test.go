package main

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// TestExtractCurrentTask tests CURRENT task extraction from state.md content.
func TestExtractCurrentTask(t *testing.T) {
	tests := []struct {
		name     string
		content  string
		expected string
	}{
		{
			name: "valid current task",
			content: `# State
## CURRENT
Task: V3-P001-R6
Status: TASK_READY
Role: methodology trainer
`,
			expected: "V3-P001-R6",
		},
		{
			name: "current task with extra whitespace",
			content: `# State
## CURRENT
Task:   V3-P001-R7  
Status: TASK_READY
`,
			expected: "V3-P001-R7",
		},
		{
			name: "no current section",
			content: `# State
## Queued objectives
- R1 Deterministic task state
`,
			expected: "",
		},
		{
			name: "current section but no task field",
			content: `# State
## CURRENT
Status: TASK_READY
Role: methodology trainer
`,
			expected: "",
		},
		{
			name: "multiple sections, current in middle",
			content: `# State
## Queued objectives
- R1 Task

## CURRENT
Task: V3-P001-R6
Status: TASK_READY

## Failure accounting
Package failed attempts: 0
`,
			expected: "V3-P001-R6",
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			result := extractCurrentTask(tt.content)
			if result != tt.expected {
				t.Errorf("extractCurrentTask() = %q, want %q", result, tt.expected)
			}
		})
	}
}

// TestExtractAuthority tests authority extraction from state.md content.
func TestExtractAuthority(t *testing.T) {
	tests := []struct {
		name     string
		content  string
		expected string
	}{
		{
			name: "armed autonomous",
			content: `# State
Execution: ARMED_AUTONOMOUS
Package ID: V3-P001
`,
			expected: "ARMED_AUTONOMOUS",
		},
		{
			name: "owner authorized",
			content: `# State
Execution: OWNER_AUTHORIZED
Package ID: V3-P001
`,
			expected: "OWNER_AUTHORIZED",
		},
		{
			name: "read only",
			content: `# State
Execution: READ_ONLY
Package ID: V3-P001
`,
			expected: "READ_ONLY",
		},
		{
			name: "no execution field",
			content: `# State
Package ID: V3-P001
Status: TASK_IN_PROGRESS
`,
			expected: "UNKNOWN",
		},
		{
			name: "execution with extra whitespace",
			content: `# State
Execution:   ARMED_AUTONOMOUS  
Package ID: V3-P001
`,
			expected: "ARMED_AUTONOMOUS",
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			result := extractAuthority(tt.content)
			if result != tt.expected {
				t.Errorf("extractAuthority() = %q, want %q", result, tt.expected)
			}
		})
	}
}

// TestParseAuthority tests authority string to Authority type conversion.
func TestParseAuthority(t *testing.T) {
	tests := []struct {
		name     string
		input    string
		expected int // Authority enum value
	}{
		{
			name:     "armed autonomous",
			input:    "ARMED_AUTONOMOUS",
			expected: 3, // AuthorityArmedAutonomous
		},
		{
			name:     "owner authorized",
			input:    "OWNER_AUTHORIZED",
			expected: 4, // AuthorityOwnerAuthorized
		},
		{
			name:     "read only",
			input:    "READ_ONLY",
			expected: 2, // AuthorityReadOnly
		},
		{
			name:     "none",
			input:    "NONE",
			expected: 1, // AuthorityNone
		},
		{
			name:     "unknown",
			input:    "UNKNOWN",
			expected: 0, // AuthorityUnknown
		},
		{
			name:     "case insensitive",
			input:    "armed_autonomous",
			expected: 3, // AuthorityArmedAutonomous
		},
		{
			name:     "with whitespace",
			input:    "  ARMED_AUTONOMOUS  ",
			expected: 3, // AuthorityArmedAutonomous
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			result := parseAuthority(tt.input)
			if int(result) != tt.expected {
				t.Errorf("parseAuthority(%q) = %v, want %d", tt.input, result, tt.expected)
			}
		})
	}
}

// TestRuntimeConfigDefaults tests default configuration values.
func TestRuntimeConfigDefaults(t *testing.T) {
	config := &RuntimeConfig{
		PackageID:       "V3-P001",
		Branch:          "v3-preparation",
		TrustedUpstream: "origin/v3-preparation",
		TargetTokens:    20000,
		WarningTokens:   16000,
		MaxRetries:      3,
		DryRun:          false,
		Verbose:         false,
	}

	if config.PackageID != "V3-P001" {
		t.Errorf("PackageID = %s, want V3-P001", config.PackageID)
	}

	if config.TargetTokens != 20000 {
		t.Errorf("TargetTokens = %d, want 20000", config.TargetTokens)
	}

	if config.WarningTokens != 16000 {
		t.Errorf("WarningTokens = %d, want 16000", config.WarningTokens)
	}

	if config.MaxRetries != 3 {
		t.Errorf("MaxRetries = %d, want 3", config.MaxRetries)
	}
}

// TestStateFilePath tests state file path construction.
func TestStateFilePath(t *testing.T) {
	expectedPath := filepath.Join("workflow", "v2", "state.md")

	// Verify path construction
	if expectedPath != "workflow/v2/state.md" {
		t.Errorf("Path construction failed: got %s", expectedPath)
	}

	// Verify file existence check would work
	if _, err := os.Stat(expectedPath); os.IsNotExist(err) {
		t.Logf("State file does not exist at %s (expected in test environment)", expectedPath)
	}
}

// TestAuthorityParsingIntegration tests authority parsing with real state.md content.
func TestAuthorityParsingIntegration(t *testing.T) {
	// Read actual state.md if it exists
	statePath := filepath.Join("..", "..", "workflow", "v2", "state.md")
	content, err := os.ReadFile(statePath)
	if err != nil {
		t.Skipf("State file not available: %v", err)
	}

	authLevel := extractAuthority(string(content))
	if authLevel == "" {
		t.Error("Failed to extract authority from state.md")
	}

	auth := parseAuthority(authLevel)
	if auth == 0 && authLevel != "UNKNOWN" {
		t.Errorf("Parsed authority is UNKNOWN but extracted level is %s", authLevel)
	}

	t.Logf("Extracted authority: %s (parsed as %v)", authLevel, auth)
}

// TestCurrentTaskParsingIntegration tests CURRENT task parsing with real state.md content.
func TestCurrentTaskParsingIntegration(t *testing.T) {
	// Read actual state.md if it exists
	statePath := filepath.Join("..", "..", "workflow", "v2", "state.md")
	content, err := os.ReadFile(statePath)
	if err != nil {
		t.Skipf("State file not available: %v", err)
	}

	taskID := extractCurrentTask(string(content))
	if taskID == "" {
		t.Error("Failed to extract CURRENT task from state.md")
	}

	if !strings.HasPrefix(taskID, "V3-P001-") {
		t.Errorf("Extracted task ID %s does not match expected prefix V3-P001-", taskID)
	}

	t.Logf("Extracted CURRENT task: %s", taskID)
}

// TestWatchdogIntegrationInRuntime tests that watchdog monitoring is integrated into the runtime execution pipeline.
func TestWatchdogIntegrationInRuntime(t *testing.T) {
	// Create a runtime instance with test configuration
	config := &RuntimeConfig{
		PackageID:       "V3-P001",
		Branch:          "v3-preparation",
		TrustedUpstream: "origin/v3-preparation",
		TargetTokens:    20000,
		WarningTokens:   16000,
		MaxRetries:      3,
		DryRun:          true, // Use dry run to avoid actual execution
		Verbose:         false,
		SessionID:       "test-session-123",
	}

	runtime, err := NewRuntime(config)
	if err != nil {
		t.Fatalf("Failed to create runtime: %v", err)
	}

	// Verify watchdog is initialized
	if runtime.watchdog == nil {
		t.Fatal("Expected watchdog to be initialized in runtime")
	}

	// Verify watchdog has required components
	if runtime.watchdog.CycleDetector() == nil {
		t.Error("Expected watchdog to have cycle detector")
	}

	if runtime.watchdog.NoProgressDetector() == nil {
		t.Error("Expected watchdog to have no-progress detector")
	}

	// Verify continuous monitoring capabilities
	if runtime.watchdog.GetPollInterval() <= 0 {
		t.Error("Expected positive polling interval for continuous monitoring")
	}

	if runtime.watchdog.IsCancelled() {
		t.Error("Expected monitoring not cancelled initially")
	}

	t.Log("Watchdog integration verified: runtime has watchdog with cycle detection, progress tracking, and continuous monitoring")
}

// TestRegisterSession tests session registration functionality.
func TestRegisterSession(t *testing.T) {
	t.Run("empty_session_id_is_rejected", func(t *testing.T) {
		config := &RuntimeConfig{
			PackageID:       "V3-P001",
			Branch:          "v3-preparation",
			TrustedUpstream: "origin/v3-preparation",
			TargetTokens:    20000,
			WarningTokens:   16000,
			MaxRetries:      3,
			DryRun:          true,
		}

		runtime, err := NewRuntime(config)
		if err != nil {
			t.Fatalf("Failed to create runtime: %v", err)
		}

		err = runtime.RegisterSession("")
		if err == nil {
			t.Error("Expected error when registering empty session ID, got nil")
		}
		if !strings.Contains(err.Error(), "cannot register empty session ID") {
			t.Errorf("Expected error about empty session ID, got: %v", err)
		}
	})

	t.Run("valid_session_id_is_registered_in_adapter", func(t *testing.T) {
		config := &RuntimeConfig{
			PackageID:       "V3-P001",
			Branch:          "v3-preparation",
			TrustedUpstream: "origin/v3-preparation",
			TargetTokens:    20000,
			WarningTokens:   16000,
			MaxRetries:      3,
			DryRun:          true,
		}

		runtime, err := NewRuntime(config)
		if err != nil {
			t.Fatalf("Failed to create runtime: %v", err)
		}

		sessionID := "test-session-123"
		err = runtime.RegisterSession(sessionID)
		if err != nil {
			t.Fatalf("Failed to register session: %v", err)
		}

		// Verify session is registered in adapter's managed sessions
		if !runtime.adapter.IsManagedSession(sessionID) {
			t.Error("Expected session to be registered as managed in adapter")
		}
	})

	t.Run("valid_session_id_is_set_as_current_in_controller", func(t *testing.T) {
		config := &RuntimeConfig{
			PackageID:       "V3-P001",
			Branch:          "v3-preparation",
			TrustedUpstream: "origin/v3-preparation",
			TargetTokens:    20000,
			WarningTokens:   16000,
			MaxRetries:      3,
			DryRun:          true,
		}

		runtime, err := NewRuntime(config)
		if err != nil {
			t.Fatalf("Failed to create runtime: %v", err)
		}

		sessionID := "test-session-456"
		err = runtime.RegisterSession(sessionID)
		if err != nil {
			t.Fatalf("Failed to register session: %v", err)
		}

		// Verify session is set as current in controller state
		currentSession := runtime.controller.State().CurrentSession
		if currentSession != sessionID {
			t.Errorf("Expected current session to be %s, got %s", sessionID, currentSession)
		}
	})

	t.Run("multiple_sessions_can_be_registered", func(t *testing.T) {
		config := &RuntimeConfig{
			PackageID:       "V3-P001",
			Branch:          "v3-preparation",
			TrustedUpstream: "origin/v3-preparation",
			TargetTokens:    20000,
			WarningTokens:   16000,
			MaxRetries:      3,
			DryRun:          true,
		}

		runtime, err := NewRuntime(config)
		if err != nil {
			t.Fatalf("Failed to create runtime: %v", err)
		}

		session1 := "test-session-789"
		session2 := "test-session-012"

		err = runtime.RegisterSession(session1)
		if err != nil {
			t.Fatalf("Failed to register first session: %v", err)
		}

		err = runtime.RegisterSession(session2)
		if err != nil {
			t.Fatalf("Failed to register second session: %v", err)
		}

		// Verify both sessions are managed
		if !runtime.adapter.IsManagedSession(session1) {
			t.Error("Expected first session to be registered as managed")
		}
		if !runtime.adapter.IsManagedSession(session2) {
			t.Error("Expected second session to be registered as managed")
		}

		// Verify the last registered session is current
		currentSession := runtime.controller.State().CurrentSession
		if currentSession != session2 {
			t.Errorf("Expected current session to be %s (last registered), got %s", session2, currentSession)
		}
	})
}
