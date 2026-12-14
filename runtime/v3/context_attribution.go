package v3

import (
	"context"
	"encoding/json"
	"fmt"
	"strings"
)

// ContextAttribution represents the result of attributing tokens to operational
// vs project context categories. Confidence ranges from 0.0 (unknown) to 1.0 (certain).
type ContextAttribution struct {
	OperationalTokens int
	ProjectTokens     int
	TotalTokens       int
	Confidence        float64
	Reason            string
}

// Attribution confidence thresholds. Below MinimumConfidence, report UNKNOWN.
const (
	MinimumConfidence = 0.6
	HighConfidence    = 0.8
)

// Operational context indicators: CWAL principles, authority, methodology, ICC navigation
var operationalToolNames = map[string]bool{
	"read":     true, // Reading state, handoff, authority files
	"glob":     true, // Finding workflow files
	"grep":     true, // Searching for patterns in workflow docs
	"list":     true, // Listing directory contents
	"view":     true, // Viewing documentation
}

// Project context indicators: task-specific source, documents, tool results
var projectToolNames = map[string]bool{
	"edit":    true, // Editing source files
	"write":   true, // Writing new files
	"shell":   true, // Running commands, tests
	"execute": true, // Executing code
}

// Operational file path patterns (workflow, state, handoff, planning)
var operationalPathPatterns = []string{
	"workflow/v3/",
	"workflow/v2/",
	"workflow/v1/",
	"planning/",
	"state.md",
	"handoff.md",
	"AGENTS.md",
	"ROUTER.md",
	"PLAN.md",
	"EXECUTE.md",
}

// Project file path patterns (source code, tests, implementation)
var projectPathPatterns = []string{
	"runtime/v3/",
	"src/",
	"test/",
	"_test.go",
	".go",
	".py",
	".js",
	".ts",
}

// AnalyzeSessionForAttribution examines session messages and attributes tokens
// to operational vs project context based on tool usage patterns and file paths.
// Returns attribution with confidence score; reports UNKNOWN when ambiguous.
func AnalyzeSessionForAttribution(ctx context.Context, adapter *OpenCodeAdapter, sessionID string) (*ContextAttribution, error) {
	if sessionID == "" {
		return nil, fmt.Errorf("session ID is empty")
	}

	export, err := adapter.ExportSession(ctx, sessionID)
	if err != nil {
		return nil, fmt.Errorf("failed to export session: %w", err)
	}

	attribution := &ContextAttribution{
		OperationalTokens: 0,
		ProjectTokens:     0,
		TotalTokens:       0,
		Confidence:        0.0,
		Reason:            "",
	}

	// Analyze each assistant message for tool usage patterns
	operationalSignals := 0
	projectSignals := 0
	ambiguousSignals := 0

	for _, msg := range export.Messages {
		if msg.Type != "assistant" || len(msg.Content) == 0 {
			continue
		}

		// Parse message content as array of typed parts
		var parts []map[string]interface{}
		if err := json.Unmarshal(msg.Content, &parts); err != nil {
			continue // Skip malformed content
		}

		for _, part := range parts {
			partType, _ := part["type"].(string)
			if partType != "tool" {
				continue
			}

			toolName, _ := part["name"].(string)
			if toolName == "" {
				continue
			}

			// Extract input parameters
			stateMap, ok := part["state"].(map[string]interface{})
			if !ok {
				continue
			}
			input, ok := stateMap["input"].(map[string]interface{})
			if !ok {
				input = make(map[string]interface{})
			}

			// Classify tool usage
			classification := classifyToolUsage(toolName, input)
			switch classification {
			case "operational":
				operationalSignals++
			case "project":
				projectSignals++
			default:
				ambiguousSignals++
			}
		}
	}

	// Calculate attribution based on signal counts
	totalSignals := operationalSignals + projectSignals + ambiguousSignals
	if totalSignals == 0 {
		attribution.Reason = "no tool usage signals found"
		return attribution, nil
	}

	// Compute confidence based on signal clarity
	// High confidence when one category dominates and ambiguity is low
	dominantCategory := max(operationalSignals, projectSignals)
	confidence := float64(dominantCategory) / float64(totalSignals)

	// Reduce confidence if ambiguity is high
	if ambiguousSignals > 0 {
		ambiguityRatio := float64(ambiguousSignals) / float64(totalSignals)
		confidence *= (1.0 - ambiguityRatio*0.5) // Penalize ambiguity
	}

	attribution.Confidence = confidence

	// Only attribute tokens when confidence is sufficient
	if confidence < MinimumConfidence {
		attribution.Reason = fmt.Sprintf("insufficient confidence: %.2f < %.2f", confidence, MinimumConfidence)
		return attribution, nil
	}

	// Attribute tokens proportionally based on signal distribution
	// Note: This is a heuristic approximation; actual token attribution would
	// require message-level token counts which are not available in the schema.
	// For now, we estimate based on signal ratios.
	totalTokens := estimateTotalTokens(export)
	attribution.TotalTokens = totalTokens

	if operationalSignals > projectSignals {
		// Operational-dominant session
		operationalRatio := float64(operationalSignals) / float64(totalSignals)
		attribution.OperationalTokens = int(float64(totalTokens) * operationalRatio)
		attribution.ProjectTokens = totalTokens - attribution.OperationalTokens
		attribution.Reason = fmt.Sprintf("operational-dominant: %d operational, %d project signals", operationalSignals, projectSignals)
	} else if projectSignals > operationalSignals {
		// Project-dominant session
		projectRatio := float64(projectSignals) / float64(totalSignals)
		attribution.ProjectTokens = int(float64(totalTokens) * projectRatio)
		attribution.OperationalTokens = totalTokens - attribution.ProjectTokens
		attribution.Reason = fmt.Sprintf("project-dominant: %d operational, %d project signals", operationalSignals, projectSignals)
	} else {
		// Balanced session - split evenly
		attribution.OperationalTokens = totalTokens / 2
		attribution.ProjectTokens = totalTokens - attribution.OperationalTokens
		attribution.Reason = "balanced: equal operational and project signals"
	}

	return attribution, nil
}

// classifyToolUsage determines whether a tool usage is operational or project context
func classifyToolUsage(toolName string, input map[string]interface{}) string {
	// Check tool name first
	if operationalToolNames[toolName] {
		return "operational"
	}
	if projectToolNames[toolName] {
		return "project"
	}

	// Check file paths in input
	filePath := extractFilePath(input)
	if filePath != "" {
		if matchesAnyPattern(filePath, operationalPathPatterns) {
			return "operational"
		}
		if matchesAnyPattern(filePath, projectPathPatterns) {
			return "project"
		}
	}

	// Check command patterns for shell/execute tools
	if toolName == "shell" || toolName == "execute" {
		command := extractCommand(input)
		if command != "" {
			if isOperationalCommand(command) {
				return "operational"
			}
			if isProjectCommand(command) {
				return "project"
			}
		}
	}

	return "ambiguous"
}

// extractFilePath extracts file path from tool input
func extractFilePath(input map[string]interface{}) string {
	// Try common field names
	for _, key := range []string{"filePath", "path", "file", "filename"} {
		if path, ok := input[key].(string); ok && path != "" {
			return path
		}
	}
	return ""
}

// extractCommand extracts command from shell/execute tool input
func extractCommand(input map[string]interface{}) string {
	for _, key := range []string{"command", "cmd", "script"} {
		if cmd, ok := input[key].(string); ok && cmd != "" {
			return cmd
		}
	}
	return ""
}

// matchesAnyPattern checks if text matches any of the patterns
func matchesAnyPattern(text string, patterns []string) bool {
	for _, pattern := range patterns {
		if strings.Contains(text, pattern) {
			return true
		}
	}
	return false
}

// isOperationalCommand determines if a command is operational context
func isOperationalCommand(command string) bool {
	operationalPatterns := []string{
		"git status",
		"git log",
		"git branch",
		"git remote",
		"cat workflow/",
		"cat planning/",
		"ls workflow/",
		"ls planning/",
	}
	return matchesAnyPattern(command, operationalPatterns)
}

// isProjectCommand determines if a command is project context
func isProjectCommand(command string) bool {
	projectPatterns := []string{
		"go test",
		"go build",
		"go run",
		"npm test",
		"npm run",
		"python ",
		"pytest",
		"make test",
	}
	return matchesAnyPattern(command, projectPatterns)
}

// estimateTotalTokens provides a rough estimate of total tokens in the session.
// This is a placeholder; actual token attribution would require message-level
// token counts which are not available in the current schema.
func estimateTotalTokens(export *SessionExport) int {
	// Rough estimate: count characters in all messages and divide by 4
	// (average English text is ~4 characters per token)
	totalChars := 0
	for _, msg := range export.Messages {
		totalChars += len(msg.Text)
		if len(msg.Content) > 0 {
			totalChars += len(msg.Content)
		}
	}
	return totalChars / 4
}

// max returns the maximum of two integers
func max(a, b int) int {
	if a > b {
		return a
	}
	return b
}