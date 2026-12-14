package v3

import (
	"context"
	"encoding/json"
	"testing"
)

// TestAnalyzeSessionForAttribution_ClearOperational verifies that sessions with
// clear operational patterns (state reads, workflow docs) are attributed correctly.
func TestAnalyzeSessionForAttribution_ClearOperational(t *testing.T) {
	controller := NewController("test-package")
	adapter := NewOpenCodeAdapter(controller)

	// Create a session export with clear operational tool usage
	export := &SessionExport{
		Info: SessionInfo{ID: "test-session"},
		Messages: []Message{
			{
				ID:   "msg1",
				Type: "assistant",
				Content: json.RawMessage(`[
					{"type":"tool","id":"call1","name":"read","state":{"status":"completed","input":{"filePath":"workflow/v3/state.md"}}},
					{"type":"tool","id":"call2","name":"read","state":{"status":"completed","input":{"filePath":"workflow/v3/handoff.md"}}},
					{"type":"tool","id":"call3","name":"glob","state":{"status":"completed","input":{"pattern":"workflow/v3/tasks/*.md"}}}
				]`),
			},
		},
	}

	// Mock the ExportSession call using a test-specific runner
	testRunner := &testSessionExportRunner{export: export}
	adapter.SetCommandRunner(testRunner)

	ctx := context.Background()
	attribution, err := AnalyzeSessionForAttribution(ctx, adapter, "test-session")
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}

	if attribution.Confidence < MinimumConfidence {
		t.Errorf("expected confidence >= %.2f for clear operational session, got %.2f", MinimumConfidence, attribution.Confidence)
	}

	if attribution.OperationalTokens <= attribution.ProjectTokens {
		t.Errorf("expected operational tokens > project tokens for operational-dominant session, got %d vs %d",
			attribution.OperationalTokens, attribution.ProjectTokens)
	}

	t.Logf("Attribution: operational=%d, project=%d, confidence=%.2f, reason=%s",
		attribution.OperationalTokens, attribution.ProjectTokens, attribution.Confidence, attribution.Reason)
}

// TestAnalyzeSessionForAttribution_ClearProject verifies that sessions with
// clear project patterns (source edits, tests) are attributed correctly.
func TestAnalyzeSessionForAttribution_ClearProject(t *testing.T) {
	controller := NewController("test-package")
	adapter := NewOpenCodeAdapter(controller)

	// Create a session export with clear project tool usage
	export := &SessionExport{
		Info: SessionInfo{ID: "test-session"},
		Messages: []Message{
			{
				ID:   "msg1",
				Type: "assistant",
				Content: json.RawMessage(`[
					{"type":"tool","id":"call1","name":"edit","state":{"status":"completed","input":{"filePath":"runtime/v3/bootstrap.go"}}},
					{"type":"tool","id":"call2","name":"shell","state":{"status":"completed","input":{"command":"go test ./..."}}},
					{"type":"tool","id":"call3","name":"write","state":{"status":"completed","input":{"filePath":"runtime/v3/new_feature.go"}}}
				]`),
			},
		},
	}

	testRunner := &testSessionExportRunner{export: export}
	adapter.SetCommandRunner(testRunner)

	ctx := context.Background()
	attribution, err := AnalyzeSessionForAttribution(ctx, adapter, "test-session")
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}

	if attribution.Confidence < MinimumConfidence {
		t.Errorf("expected confidence >= %.2f for clear project session, got %.2f", MinimumConfidence, attribution.Confidence)
	}

	if attribution.ProjectTokens <= attribution.OperationalTokens {
		t.Errorf("expected project tokens > operational tokens for project-dominant session, got %d vs %d",
			attribution.ProjectTokens, attribution.OperationalTokens)
	}

	t.Logf("Attribution: operational=%d, project=%d, confidence=%.2f, reason=%s",
		attribution.OperationalTokens, attribution.ProjectTokens, attribution.Confidence, attribution.Reason)
}

// TestAnalyzeSessionForAttribution_Ambiguous verifies that ambiguous sessions
// report UNKNOWN due to insufficient confidence.
func TestAnalyzeSessionForAttribution_Ambiguous(t *testing.T) {
	controller := NewController("test-package")
	adapter := NewOpenCodeAdapter(controller)

	// Create a session export with mixed/ambiguous tool usage
	// Using tools that don't match clear operational or project patterns
	export := &SessionExport{
		Info: SessionInfo{ID: "test-session"},
		Messages: []Message{
			{
				ID:   "msg1",
				Type: "assistant",
				Content: json.RawMessage(`[
					{"type":"tool","id":"call1","name":"custom_tool_1","state":{"status":"completed","input":{"param":"value"}}},
					{"type":"tool","id":"call2","name":"custom_tool_2","state":{"status":"completed","input":{"data":"test"}}},
					{"type":"tool","id":"call3","name":"shell","state":{"status":"completed","input":{"command":"echo hello"}}}
				]`),
			},
		},
	}

	testRunner := &testSessionExportRunner{export: export}
	adapter.SetCommandRunner(testRunner)

	ctx := context.Background()
	attribution, err := AnalyzeSessionForAttribution(ctx, adapter, "test-session")
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}

	// Ambiguous sessions should have low confidence
	if attribution.Confidence >= MinimumConfidence {
		t.Errorf("expected confidence < %.2f for ambiguous session, got %.2f", MinimumConfidence, attribution.Confidence)
	}

	t.Logf("Attribution: operational=%d, project=%d, confidence=%.2f, reason=%s",
		attribution.OperationalTokens, attribution.ProjectTokens, attribution.Confidence, attribution.Reason)
}

// TestAnalyzeSessionForAttribution_NoTools verifies that sessions with no tool
// usage report UNKNOWN.
func TestAnalyzeSessionForAttribution_NoTools(t *testing.T) {
	controller := NewController("test-package")
	adapter := NewOpenCodeAdapter(controller)

	// Create a session export with no tool usage
	export := &SessionExport{
		Info: SessionInfo{ID: "test-session"},
		Messages: []Message{
			{
				ID:      "msg1",
				Type:    "assistant",
				Content: json.RawMessage(`[{"type":"text","text":"Just a text message"}]`),
			},
		},
	}

	testRunner := &testSessionExportRunner{export: export}
	adapter.SetCommandRunner(testRunner)

	ctx := context.Background()
	attribution, err := AnalyzeSessionForAttribution(ctx, adapter, "test-session")
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}

	if attribution.Confidence != 0.0 {
		t.Errorf("expected confidence 0.0 for session with no tools, got %.2f", attribution.Confidence)
	}

	if attribution.Reason == "" {
		t.Error("expected reason to be set for session with no tools")
	}

	t.Logf("Attribution: reason=%s", attribution.Reason)
}

// TestAnalyzeSessionForAttribution_MissingSessionID verifies that empty session ID
// returns an error.
func TestAnalyzeSessionForAttribution_MissingSessionID(t *testing.T) {
	controller := NewController("test-package")
	adapter := NewOpenCodeAdapter(controller)

	ctx := context.Background()
	_, err := AnalyzeSessionForAttribution(ctx, adapter, "")
	if err == nil {
		t.Error("expected error for empty session ID")
	}
}

// TestClassifyToolUsage_OperationalTools verifies operational tool classification.
func TestClassifyToolUsage_OperationalTools(t *testing.T) {
	tests := []struct {
		toolName string
		input    map[string]interface{}
		expected string
	}{
		{"read", map[string]interface{}{"filePath": "workflow/v3/state.md"}, "operational"},
		{"glob", map[string]interface{}{"pattern": "workflow/**/*.md"}, "operational"},
		{"grep", map[string]interface{}{"pattern": "authority", "path": "planning/"}, "operational"},
		{"list", map[string]interface{}{"path": "workflow/v3/tasks/"}, "operational"},
	}

	for _, tt := range tests {
		result := classifyToolUsage(tt.toolName, tt.input)
		if result != tt.expected {
			t.Errorf("classifyToolUsage(%s, %v) = %s, expected %s", tt.toolName, tt.input, result, tt.expected)
		}
	}
}

// TestClassifyToolUsage_ProjectTools verifies project tool classification.
func TestClassifyToolUsage_ProjectTools(t *testing.T) {
	tests := []struct {
		toolName string
		input    map[string]interface{}
		expected string
	}{
		{"edit", map[string]interface{}{"filePath": "runtime/v3/bootstrap.go"}, "project"},
		{"write", map[string]interface{}{"filePath": "src/new_file.py"}, "project"},
		{"shell", map[string]interface{}{"command": "go test ./..."}, "project"},
		{"execute", map[string]interface{}{"script": "npm run build"}, "project"},
	}

	for _, tt := range tests {
		result := classifyToolUsage(tt.toolName, tt.input)
		if result != tt.expected {
			t.Errorf("classifyToolUsage(%s, %v) = %s, expected %s", tt.toolName, tt.input, result, tt.expected)
		}
	}
}

// TestClassifyToolUsage_Ambiguous verifies ambiguous tool classification.
func TestClassifyToolUsage_Ambiguous(t *testing.T) {
	tests := []struct {
		toolName string
		input    map[string]interface{}
		expected string
	}{
		// Tools not in operational or project lists with no matching patterns
		{"custom_tool", map[string]interface{}{}, "ambiguous"},
		{"unknown_tool", map[string]interface{}{"param": "value"}, "ambiguous"},
		// Note: "read" and "shell" are classified by tool name first, so they're
		// not ambiguous even with unknown paths/commands. This is intentional -
		// tool name is a strong signal.
	}

	for _, tt := range tests {
		result := classifyToolUsage(tt.toolName, tt.input)
		if result != tt.expected {
			t.Errorf("classifyToolUsage(%s, %v) = %s, expected %s", tt.toolName, tt.input, result, tt.expected)
		}
	}
}

// TestExtractFilePath verifies file path extraction from various input formats.
func TestExtractFilePath(t *testing.T) {
	tests := []struct {
		input    map[string]interface{}
		expected string
	}{
		{map[string]interface{}{"filePath": "test.go"}, "test.go"},
		{map[string]interface{}{"path": "src/main.py"}, "src/main.py"},
		{map[string]interface{}{"file": "README.md"}, "README.md"},
		{map[string]interface{}{"filename": "config.json"}, "config.json"},
		{map[string]interface{}{}, ""},
		{map[string]interface{}{"other": "value"}, ""},
	}

	for _, tt := range tests {
		result := extractFilePath(tt.input)
		if result != tt.expected {
			t.Errorf("extractFilePath(%v) = %s, expected %s", tt.input, result, tt.expected)
		}
	}
}

// TestMatchesAnyPattern verifies pattern matching logic.
func TestMatchesAnyPattern(t *testing.T) {
	patterns := []string{"workflow/", "planning/", ".md"}

	tests := []struct {
		text     string
		expected bool
	}{
		{"workflow/v3/state.md", true},
		{"planning/roadmap.md", true},
		{"README.md", true},
		{"src/main.go", false},
		{"random/path.txt", false},
	}

	for _, tt := range tests {
		result := matchesAnyPattern(tt.text, patterns)
		if result != tt.expected {
			t.Errorf("matchesAnyPattern(%s, %v) = %v, expected %v", tt.text, patterns, result, tt.expected)
		}
	}
}

// testSessionExportRunner is a test helper that returns a predefined session export.
type testSessionExportRunner struct {
	export *SessionExport
}

func (r *testSessionExportRunner) Run(command string) (string, error) {
	// For testing purposes, we'll handle the opencode session export command
	if len(command) > 0 && (command[:7] == "session" || hasSubstring(command, "session export")) {
		data, err := json.Marshal(r.export)
		if err != nil {
			return "", err
		}
		return string(data), nil
	}
	return "", nil
}

func (r *testSessionExportRunner) RunContext(ctx context.Context, command string) (string, error) {
	return r.Run(command)
}

// hasSubstring is a helper to check if a string contains a substring
func hasSubstring(s, substr string) bool {
	return len(s) >= len(substr) && (s == substr || len(s) > len(substr) && findSubstring(s, substr))
}

// findSubstring is a simple substring search
func findSubstring(s, substr string) bool {
	for i := 0; i <= len(s)-len(substr); i++ {
		if s[i:i+len(substr)] == substr {
			return true
		}
	}
	return false
}