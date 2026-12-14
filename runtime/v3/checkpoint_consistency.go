package v3

import (
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"strconv"
	"strings"
)

// CheckpointConsistencyError represents a checkpoint consistency validation failure.
type CheckpointConsistencyError struct {
	Field   string
	Expected string
	Actual   string
	File     string
}

func (e *CheckpointConsistencyError) Error() string {
	return fmt.Sprintf("checkpoint consistency mismatch in %s: %s expected %q, found %q",
		e.File, e.Field, e.Expected, e.Actual)
}

// CheckpointIdentity holds the authoritative checkpoint identity from state.md.
type CheckpointIdentity struct {
	CheckpointNumber int
	CurrentTask      string
	Status           string
	Attempt          int
}

// ValidateCheckpointConsistency performs a deterministic preflight check that
// state.md, task record, and handoff.md all agree on the same checkpoint identity.
// Returns nil if consistent, or a precise CheckpointConsistencyError on mismatch.
// This is a fail-closed validation: any inconsistency blocks execution.
func ValidateCheckpointConsistency(workflowDir string) error {
	// Phase 1: Read authoritative state.md
	statePath := filepath.Join(workflowDir, "state.md")
	stateContent, err := os.ReadFile(statePath)
	if err != nil {
		return fmt.Errorf("failed to read state file %s: %w", statePath, err)
	}

	identity, err := extractCheckpointIdentity(string(stateContent))
	if err != nil {
		return fmt.Errorf("failed to extract checkpoint identity from state: %w", err)
	}

	// Phase 2: Validate task record exists and matches
	taskPath := filepath.Join(workflowDir, "tasks", identity.CurrentTask+".md")
	taskContent, err := os.ReadFile(taskPath)
	if err != nil {
		return &CheckpointConsistencyError{
			Field:    "task_record_exists",
			Expected: identity.CurrentTask + ".md",
			Actual:   "missing or unreadable",
			File:     taskPath,
		}
	}

	taskStatus, err := extractTaskStatus(string(taskContent))
	if err != nil {
		return fmt.Errorf("failed to extract task status from %s: %w", taskPath, err)
	}

	if taskStatus == "" {
		return &CheckpointConsistencyError{
			Field:    "task_status",
			Expected: "non-empty status",
			Actual:   "empty",
			File:     taskPath,
		}
	}

	// Phase 3: Validate handoff.md if it exists (optional for state-only continuation)
	handoffPath := filepath.Join(workflowDir, "handoff.md")
	handoffContent, err := os.ReadFile(handoffPath)
	if err == nil {
		// Handoff exists, validate it matches state
		handoffCheckpoint, err := extractHandoffCheckpoint(string(handoffContent))
		if err != nil {
			return fmt.Errorf("failed to extract checkpoint from handoff %s: %w", handoffPath, err)
		}

		if handoffCheckpoint != identity.CheckpointNumber {
			return &CheckpointConsistencyError{
				Field:    "checkpoint_number",
				Expected: strconv.Itoa(identity.CheckpointNumber),
				Actual:   strconv.Itoa(handoffCheckpoint),
				File:     handoffPath,
			}
		}

		// Phase 4: Validate CURRENT task in handoff matches state
		handoffCurrentTask := extractHandoffCurrentTask(string(handoffContent))
		if handoffCurrentTask != "" && handoffCurrentTask != identity.CurrentTask {
			return &CheckpointConsistencyError{
				Field:    "current_task",
				Expected: identity.CurrentTask,
				Actual:   handoffCurrentTask,
				File:     handoffPath,
			}
		}
	}
	// If handoff.md doesn't exist, that's acceptable for state-only continuation

	// All checks passed
	return nil
}

// extractCheckpointIdentity extracts the authoritative checkpoint identity from state.md content.
func extractCheckpointIdentity(content string) (*CheckpointIdentity, error) {
	lines := strings.Split(content, "\n")
	identity := &CheckpointIdentity{}
	inCurrentSection := false

	for _, line := range lines {
		line = strings.TrimSpace(line)

		// Track when we enter/exit the CURRENT section
		if strings.HasPrefix(line, "## CURRENT") {
			inCurrentSection = true
			continue
		}
		if inCurrentSection && strings.HasPrefix(line, "##") {
			inCurrentSection = false
		}

		// Extract checkpoint number from "Checkpoint: N" (top-level only)
		if !inCurrentSection && strings.HasPrefix(line, "Checkpoint:") {
			parts := strings.SplitN(line, ":", 2)
			if len(parts) == 2 {
				numStr := strings.TrimSpace(parts[1])
				num, err := strconv.Atoi(numStr)
				if err != nil {
					return nil, fmt.Errorf("invalid checkpoint number %q: %w", numStr, err)
				}
				identity.CheckpointNumber = num
			}
		}

		// Extract CURRENT task from "Task:" within CURRENT section
		if inCurrentSection && strings.HasPrefix(line, "Task:") {
			parts := strings.SplitN(line, ":", 2)
			if len(parts) == 2 {
				identity.CurrentTask = strings.TrimSpace(parts[1])
			}
		}

		// Extract top-level status from "Status: X" (not within CURRENT section)
		if !inCurrentSection && strings.HasPrefix(line, "Status:") {
			parts := strings.SplitN(line, ":", 2)
			if len(parts) == 2 {
				identity.Status = strings.TrimSpace(parts[1])
			}
		}

		// Extract attempt from CURRENT section
		if inCurrentSection && strings.HasPrefix(line, "Attempt:") {
			parts := strings.SplitN(line, ":", 2)
			if len(parts) == 2 {
				attemptStr := strings.TrimSpace(parts[1])
				// Handle both "N" and "N (description)" formats
				if idx := strings.Index(attemptStr, " "); idx > 0 {
					attemptStr = attemptStr[:idx]
				}
				num, err := strconv.Atoi(attemptStr)
				if err != nil {
					return nil, fmt.Errorf("invalid attempt number %q: %w", attemptStr, err)
				}
				identity.Attempt = num
			}
		}
	}

	if identity.CheckpointNumber == 0 {
		return nil, fmt.Errorf("no checkpoint number found in state")
	}

	if identity.CurrentTask == "" {
		return nil, fmt.Errorf("no CURRENT task found in state")
	}

	return identity, nil
}

// extractTaskStatus extracts the status field from a task record.
func extractTaskStatus(content string) (string, error) {
	lines := strings.Split(content, "\n")

	for _, line := range lines {
		line = strings.TrimSpace(line)
		if strings.HasPrefix(line, "Status:") {
			parts := strings.SplitN(line, ":", 2)
			if len(parts) == 2 {
				return strings.TrimSpace(parts[1]), nil
			}
		}
	}

	return "", nil
}

// extractHandoffCheckpoint extracts the checkpoint number from handoff.md.
func extractHandoffCheckpoint(content string) (int, error) {
	lines := strings.Split(content, "\n")

	for _, line := range lines {
		line = strings.TrimSpace(line)
		if strings.HasPrefix(line, "Checkpoint:") {
			parts := strings.SplitN(line, ":", 2)
			if len(parts) == 2 {
				numStr := strings.TrimSpace(parts[1])
				num, err := strconv.Atoi(numStr)
				if err != nil {
					return 0, fmt.Errorf("invalid checkpoint number %q in handoff: %w", numStr, err)
				}
				return num, nil
			}
		}
	}

	return 0, fmt.Errorf("no checkpoint number found in handoff")
}

// extractHandoffCurrentTask extracts the CURRENT task from handoff.md.
func extractHandoffCurrentTask(content string) string {
	lines := strings.Split(content, "\n")

	for _, line := range lines {
		line = strings.TrimSpace(line)
		if strings.HasPrefix(line, "CURRENT:") {
			parts := strings.SplitN(line, ":", 2)
			if len(parts) == 2 {
				return strings.TrimSpace(parts[1])
			}
		}
	}

	return ""
}

// ValidateCheckpointRecordConsistency validates that a standalone checkpoint record (CP*.md)
// matches the authoritative state. This is an optional additional check for published checkpoints.
func ValidateCheckpointRecordConsistency(workflowDir string, checkpointNumber int) error {
	recordPath := filepath.Join(workflowDir, "checkpoints", fmt.Sprintf("CP%d.md", checkpointNumber))
	
	content, err := os.ReadFile(recordPath)
	if err != nil {
		return &CheckpointConsistencyError{
			Field:    "checkpoint_record_exists",
			Expected: fmt.Sprintf("CP%d.md", checkpointNumber),
			Actual:   "missing or unreadable",
			File:     recordPath,
		}
	}

	// Extract checkpoint number from record
	recordCheckpoint := extractRecordCheckpoint(string(content))
	if recordCheckpoint != checkpointNumber {
		return &CheckpointConsistencyError{
			Field:    "checkpoint_number",
			Expected: strconv.Itoa(checkpointNumber),
			Actual:   strconv.Itoa(recordCheckpoint),
			File:     recordPath,
		}
	}

	return nil
}

// extractRecordCheckpoint extracts the checkpoint number from a CP*.md record.
func extractRecordCheckpoint(content string) int {
	// Look for "Checkpoint: N" or "CPN:" patterns
	re := regexp.MustCompile(`(?:Checkpoint:\s*|CP)(\d+)`)
	matches := re.FindStringSubmatch(content)
	if len(matches) >= 2 {
		num, err := strconv.Atoi(matches[1])
		if err == nil {
			return num
		}
	}
	return 0
}