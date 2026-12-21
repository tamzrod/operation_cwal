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
	PackageID       string
	CheckpointNumber int
	CurrentTask      string
	Status           string
	Execution        string
	Attempt          int
	HasAttempt       bool
}

// ValidateCheckpointConsistency performs a deterministic preflight check that
// state.md and task record agree on the same checkpoint identity (state-only continuation).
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

	// Validate required fields
	if identity.PackageID == "" {
		return &CheckpointConsistencyError{
			Field:    "package_id",
			Expected: "non-empty package ID",
			Actual:   "missing",
			File:     statePath,
		}
	}

	if identity.Execution == "" {
		return &CheckpointConsistencyError{
			Field:    "execution",
			Expected: "non-empty execution authority",
			Actual:   "missing",
			File:     statePath,
		}
	}

	if !identity.HasAttempt {
		return &CheckpointConsistencyError{
			Field:    "attempt",
			Expected: "non-negative attempt number",
			Actual:   "missing",
			File:     statePath,
		}
	}

	if identity.Attempt < 0 {
		return &CheckpointConsistencyError{
			Field:    "attempt",
			Expected: "non-negative attempt number",
			Actual:   strconv.Itoa(identity.Attempt),
			File:     statePath,
		}
	}

	// Validate CURRENT section status
	if identity.Status == "" {
		return &CheckpointConsistencyError{
			Field:    "current_status",
			Expected: "non-empty CURRENT status",
			Actual:   "missing",
			File:     statePath,
		}
	}

	validStatuses := map[string]bool{
		"IN_PROGRESS": true,
		"COMPLETED":   true,
		"BLOCKED":     true,
		"PENDING":     true,
	}
	if !validStatuses[identity.Status] {
		return &CheckpointConsistencyError{
			Field:    "current_status",
			Expected: "one of IN_PROGRESS, COMPLETED, BLOCKED, PENDING",
			Actual:   identity.Status,
			File:     statePath,
		}
	}

	// Phase 2: Validate task record exists and matches
	taskPath := filepath.Join(workflowDir, "tasks", identity.CurrentTask+".md")
	
	// Validate task path is safe (no traversal)
	if !isSafeTaskPath(identity.CurrentTask) {
		return &CheckpointConsistencyError{
			Field:    "task_path",
			Expected: "safe task identifier",
			Actual:   identity.CurrentTask,
			File:     statePath,
		}
	}

	taskContent, err := os.ReadFile(taskPath)
	if err != nil {
		return &CheckpointConsistencyError{
			Field:    "task_record_exists",
			Expected: identity.CurrentTask + ".md",
			Actual:   "missing or unreadable",
			File:     taskPath,
		}
	}

	// Task records are objective-only in V3; no Status field required.
	// Just verify the file exists and is readable.
	_ = taskContent // Content validated by existence check above

	// All checks passed (state-only continuation: no handoff.md validation)
	return nil
}

// extractCheckpointIdentity extracts the authoritative checkpoint identity from state.md content.
func extractCheckpointIdentity(content string) (*CheckpointIdentity, error) {
	lines := strings.Split(content, "\n")
	identity := &CheckpointIdentity{}
	inCurrentSection := false
	attemptCount := 0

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

		// Extract package ID from top-level "Package ID: X"
		if !inCurrentSection && strings.HasPrefix(line, "Package ID:") {
			parts := strings.SplitN(line, ":", 2)
			if len(parts) == 2 {
				identity.PackageID = strings.TrimSpace(parts[1])
			}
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

		// Extract execution authority from top-level "Execution: X"
		if !inCurrentSection && strings.HasPrefix(line, "Execution:") {
			parts := strings.SplitN(line, ":", 2)
			if len(parts) == 2 {
				identity.Execution = strings.TrimSpace(parts[1])
			}
		}

		// Extract CURRENT task from "Task:" within CURRENT section
		if inCurrentSection && strings.HasPrefix(line, "Task:") {
			parts := strings.SplitN(line, ":", 2)
			if len(parts) == 2 {
				identity.CurrentTask = strings.TrimSpace(parts[1])
			}
		}

		// Extract CURRENT status from "Status: X" within CURRENT section
		if inCurrentSection && strings.HasPrefix(line, "Status:") {
			parts := strings.SplitN(line, ":", 2)
			if len(parts) == 2 {
				identity.Status = strings.TrimSpace(parts[1])
			}
		}

		// Extract attempt from CURRENT section
		if inCurrentSection && strings.HasPrefix(line, "Attempt:") {
			attemptCount++
			if attemptCount > 1 {
				return nil, fmt.Errorf("duplicate Attempt field in CURRENT section")
			}
			
			parts := strings.SplitN(line, ":", 2)
			if len(parts) == 2 {
				attemptStr := strings.TrimSpace(parts[1])
				// A learning ledger preserves earlier attempts. Only its final ID
				// supplies the current ordinal, never a number in free text.
				if identity.CurrentTask == learningTask && strings.HasPrefix(attemptStr, "V3-ROAD-002-") {
					ids := learningID.FindAllStringSubmatch(attemptStr, -1)
					if len(ids) == 0 {
						return nil, fmt.Errorf("invalid learning ledger")
					}
					attemptStr = ids[len(ids)-1][2]
				}
				// Handle both "N" and "N (description)" formats
				if idx := strings.Index(attemptStr, " "); idx > 0 {
					attemptStr = attemptStr[:idx]
				}
				num, err := strconv.Atoi(attemptStr)
				if err != nil {
					return nil, fmt.Errorf("invalid attempt number %q: %w", attemptStr, err)
				}
				identity.Attempt = num
				identity.HasAttempt = true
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

// isSafeTaskPath validates that a task identifier does not contain path traversal.
func isSafeTaskPath(taskID string) bool {
	if taskID == "" {
		return false
	}
	
	// Reject any path separators or parent directory references
	if strings.Contains(taskID, "/") || strings.Contains(taskID, "\\") || strings.Contains(taskID, "..") {
		return false
	}
	
	// Allow only alphanumeric characters, dots, underscores, and hyphens
	for _, r := range taskID {
		if !((r >= 'a' && r <= 'z') || (r >= 'A' && r <= 'Z') || (r >= '0' && r <= '9') || r == '.' || r == '_' || r == '-') {
			return false
		}
	}
	
	return true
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