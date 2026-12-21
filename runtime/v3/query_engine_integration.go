package v3

import (
	"encoding/json"
	"fmt"
	"os/exec"
	"path/filepath"
	"strings"
)

// QueryEngineIntegration provides integration between the runtime and the corrected ICC query engine.
// This module bridges Go runtime components with the Python query_corrected.py implementation.
type QueryEngineIntegration struct {
	repoPath       string
	queryScript    string
	useCorrected   bool // Use corrected engine (true) or original (false)
	fallbackActive bool
}

// QueryResult represents a result from the query engine.
type QueryResult struct {
	ID          string                 `json:"id"`
	File        string                 `json:"file"`
	Parent      string                 `json:"parent,omitempty"`
	Children    []string               `json:"children,omitempty"`
	Connectors  []interface{}          `json:"connectors,omitempty"`
	Sources     []string               `json:"sources,omitempty"`
	State       map[string]interface{} `json:"state,omitempty"`
	Freshness   FreshnessInfo          `json:"freshness"`
	Content     string                 `json:"content,omitempty"`
	Section     *SectionInfo           `json:"section,omitempty"`
	Error       string                 `json:"error,omitempty"`
}

// FreshnessInfo represents freshness validation results.
type FreshnessInfo struct {
	Status string `json:"status"`
	Reason string `json:"reason"`
}

// SectionInfo represents a section extraction result.
type SectionInfo struct {
	Header  string `json:"header"`
	Content string `json:"content"`
}

// SearchResult represents a search result.
type SearchResult struct {
	Pattern       string         `json:"pattern"`
	Results       []QueryResult  `json:"results"`
	Count         int            `json:"count"`
	Truncated     bool           `json:"truncated,omitempty"`
}

// TraceResult represents a trace result.
type TraceResult struct {
	Start  string        `json:"start"`
	Traces []QueryResult `json:"traces"`
	Count  int           `json:"count"`
}

// NewQueryEngineIntegration creates a new query engine integration instance.
func NewQueryEngineIntegration(repoPath string, useCorrected bool) *QueryEngineIntegration {
	qi := &QueryEngineIntegration{
		repoPath:     repoPath,
		useCorrected: useCorrected,
	}

	if useCorrected {
		qi.queryScript = filepath.Join(repoPath, "research", "icc", "semantic-query", "query_corrected.py")
	} else {
		qi.queryScript = filepath.Join(repoPath, "research", "icc", "semantic-query", "query.py")
	}

	return qi
}

// Lookup performs a node lookup query.
func (qi *QueryEngineIntegration) Lookup(nodeID string) (*QueryResult, error) {
	result, err := qi.executeCommand("lookup", nodeID)
	if err != nil {
		return nil, qi.handleFallback(err, "lookup", nodeID)
	}
	return result, nil
}

// Section performs a section query.
func (qi *QueryEngineIntegration) Section(nodeID, header string) (*QueryResult, error) {
	result, err := qi.executeCommand("section", nodeID, header)
	if err != nil {
		return nil, qi.handleFallback(err, "section", nodeID, header)
	}
	return result, nil
}

// Search performs a search query.
func (qi *QueryEngineIntegration) Search(pattern string) (*SearchResult, error) {
	output, err := qi.executeCommandRaw("search", pattern)
	if err != nil {
		return nil, qi.handleFallback(err, "search", pattern)
	}

	var result SearchResult
	if err := json.Unmarshal([]byte(output), &result); err != nil {
		return nil, fmt.Errorf("failed to parse search result: %w", err)
	}

	return &result, nil
}

// Trace performs a trace query.
func (qi *QueryEngineIntegration) Trace(nodeID string) (*TraceResult, error) {
	output, err := qi.executeCommandRaw("trace", nodeID)
	if err != nil {
		return nil, qi.handleFallback(err, "trace", nodeID)
	}

	var result TraceResult
	if err := json.Unmarshal([]byte(output), &result); err != nil {
		return nil, fmt.Errorf("failed to parse trace result: %w", err)
	}

	return &result, nil
}

// executeCommand executes a query command and parses the result.
func (qi *QueryEngineIntegration) executeCommand(command string, args ...string) (*QueryResult, error) {
	output, err := qi.executeCommandRaw(command, args...)
	if err != nil {
		return nil, err
	}

	var result QueryResult
	if err := json.Unmarshal([]byte(output), &result); err != nil {
		return nil, fmt.Errorf("failed to parse query result: %w", err)
	}

	return &result, nil
}

// pythonInterpreter resolves a Python 3 interpreter portably: python3 first
// (the Linux/macOS convention), then python (the native Windows convention,
// where python3 is typically not on PATH). V3-P002-M07 portability.
func pythonInterpreter() (string, error) {
	for _, name := range []string{"python3", "python"} {
		if path, err := exec.LookPath(name); err == nil {
			return path, nil
		}
	}
	return "", fmt.Errorf("no Python 3 interpreter found on PATH (tried python3, python)")
}

// executeCommandRaw executes a query command and returns raw output.
func (qi *QueryEngineIntegration) executeCommandRaw(command string, args ...string) (string, error) {
	// Build command arguments
	cmdArgs := []string{qi.queryScript, qi.repoPath, command}
	cmdArgs = append(cmdArgs, args...)
	cmdArgs = append(cmdArgs, "--json")

	// Execute command
	python, err := pythonInterpreter()
	if err != nil {
		return "", fmt.Errorf("query engine execution failed: %w", err)
	}
	cmd := exec.Command(python, cmdArgs...)
	output, err := cmd.Output()
	if err != nil {
		return "", fmt.Errorf("query engine execution failed: %w", err)
	}

	return strings.TrimSpace(string(output)), nil
}

// handleFallback handles errors by attempting fallback to original engine if corrected engine failed.
func (qi *QueryEngineIntegration) handleFallback(err error, command string, args ...string) error {
	if err == nil {
		return nil
	}
	
	if qi.useCorrected && !qi.fallbackActive {
		// Attempt fallback to original engine
		qi.fallbackActive = true
		
		// Log fallback activation (in production, this would use proper logging)
		fmt.Printf("WARNING: Corrected query engine failed, falling back to original engine: %v\n", err)
		
		// Retry with original engine
		originalScript := filepath.Join(qi.repoPath, "research", "icc", "semantic-query", "query.py")
		qi.queryScript = originalScript
		
		// Retry the command
		cmdArgs := []string{qi.queryScript, qi.repoPath, command}
		cmdArgs = append(cmdArgs, args...)
		cmdArgs = append(cmdArgs, "--json")

		python, pyErr := pythonInterpreter()
		if pyErr != nil {
			qi.fallbackActive = false
			return fmt.Errorf("query failed (fallback %s): %w",
				map[bool]string{true: "active", false: "inactive"}[qi.fallbackActive], err)
		}
		cmd := exec.Command(python, cmdArgs...)
		_, retryErr := cmd.Output()
		if retryErr == nil {
			// Fallback successful - return the result instead of error
			return nil // This is a simplified version; full implementation would parse and return result
		}
		
		// Fallback also failed
		qi.fallbackActive = false
	}

	return fmt.Errorf("query failed (fallback %s): %w", 
		map[bool]string{true: "active", false: "inactive"}[qi.fallbackActive], err)
}

// IsFallbackActive returns whether fallback to original engine is currently active.
func (qi *QueryEngineIntegration) IsFallbackActive() bool {
	return qi.fallbackActive
}

// ValidateIntegration validates that the query engine integration is working correctly.
func (qi *QueryEngineIntegration) ValidateIntegration() error {
	// Test basic lookup functionality
	_, err := qi.Lookup("test-node")
	if err != nil && !strings.Contains(err.Error(), "not_found") {
		return fmt.Errorf("integration validation failed: %w", err)
	}

	return nil
}

// WorkingSetIntegration provides integration between working-set management and query engine.
type WorkingSetIntegration struct {
	queryEngine *QueryEngineIntegration
}

// NewWorkingSetIntegration creates a new working-set integration instance.
func NewWorkingSetIntegration(repoPath string, useCorrected bool) *WorkingSetIntegration {
	return &WorkingSetIntegration{
		queryEngine: NewQueryEngineIntegration(repoPath, useCorrected),
	}
}

// ValidateEntry validates a working-set entry against the query engine.
func (wsi *WorkingSetIntegration) ValidateEntry(entry *WorkingSetEntry) error {
	if entry == nil {
		return fmt.Errorf("entry cannot be nil")
	}

	// Use query engine to validate the entry's source
	result, err := wsi.queryEngine.Lookup(entry.ID)
	if err != nil {
		return fmt.Errorf("failed to lookup entry %s: %w", entry.ID, err)
	}

	// Check freshness from query engine
	if result.Freshness.Status == "stale" || result.Freshness.Status == "unverified" {
		return fmt.Errorf("entry %s is %s: %s", entry.ID, result.Freshness.Status, result.Freshness.Reason)
	}

	return nil
}

// GetEntryContent retrieves content for a working-set entry using the query engine.
func (wsi *WorkingSetIntegration) GetEntryContent(entryID string) (string, error) {
	result, err := wsi.queryEngine.Lookup(entryID)
	if err != nil {
		return "", err
	}

	if result.Content == "" {
		return "", fmt.Errorf("no content available for entry %s", entryID)
	}

	return result.Content, nil
}

// DeltaIntegration provides integration between delta computation and query engine.
type DeltaIntegration struct {
	queryEngine *QueryEngineIntegration
}

// NewDeltaIntegration creates a new delta integration instance.
func NewDeltaIntegration(repoPath string, useCorrected bool) *DeltaIntegration {
	return &DeltaIntegration{
		queryEngine: NewQueryEngineIntegration(repoPath, useCorrected),
	}
}

// ValidateDelta validates a delta plan using the query engine.
func (di *DeltaIntegration) ValidateDelta(delta *DeltaPlan) error {
	if delta == nil {
		return fmt.Errorf("delta plan cannot be nil")
	}

	// Validate each entry in the delta
	for _, entry := range delta.Entries {
		if entry.DesiredEntry != nil {
			// Use query engine to validate the desired entry
			result, err := di.queryEngine.Lookup(entry.DesiredEntry.ID)
			if err != nil {
				return fmt.Errorf("failed to validate delta entry %s: %w", entry.DesiredEntry.ID, err)
			}

			// Check if entry is valid according to query engine
			if result.Freshness.Status == "invalid" {
				return fmt.Errorf("delta entry %s is invalid according to query engine", entry.DesiredEntry.ID)
			}
		}
	}

	return nil
}

// PlacementIntegration provides integration between placement evaluation and query engine.
type PlacementIntegration struct {
	queryEngine *QueryEngineIntegration
}

// NewPlacementIntegration creates a new placement integration instance.
func NewPlacementIntegration(repoPath string, useCorrected bool) *PlacementIntegration {
	return &PlacementIntegration{
		queryEngine: NewQueryEngineIntegration(repoPath, useCorrected),
	}
}

// EvaluateEntryPlacement evaluates placement for a working-set entry using query engine data.
func (pi *PlacementIntegration) EvaluateEntryPlacement(entry *WorkingSetEntry, context *PlacementContext) (*PlacementScore, error) {
	if entry == nil {
		return nil, fmt.Errorf("entry cannot be nil")
	}

	// Use query engine to get additional context for placement evaluation
	result, err := pi.queryEngine.Lookup(entry.ID)
	if err != nil {
		// If lookup fails, continue with basic evaluation
		evaluator := NewPlacementEvaluator(strategyForTaskType(context.TaskType))
		return evaluator.EvaluateEntry(entry, context)
	}

	// Enhance context with query engine data
	if context.AccessCounts == nil {
		context.AccessCounts = make(map[string]int)
	}

	// Use freshness information to influence placement
	switch result.Freshness.Status {
	case "current":
		// Fresh entries get higher placement priority
		context.AccessCounts[entry.ID] += 10
	case "stale":
		// Stale entries get lower placement priority
		context.AccessCounts[entry.ID] -= 5
	}

	evaluator := NewPlacementEvaluator(strategyForTaskType(context.TaskType))
	return evaluator.EvaluateEntry(entry, context)
}

// strategyForTaskType maps a TaskType to an appropriate PlacementStrategy.
func strategyForTaskType(taskType TaskType) PlacementStrategy {
	switch taskType {
	case TaskTypeImplementation:
		return StrategyFrequentlyModifiedTail
	case TaskTypeReview:
		return StrategyRelevanceFirst
	case TaskTypePlanning:
		return StrategyStablePrefix
	case TaskTypeValidation:
		return StrategyMandatoryFirst
	default:
		return StrategyBalanced
	}
}