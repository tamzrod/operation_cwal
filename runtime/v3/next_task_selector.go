package v3

import (
	"fmt"
	"strings"
)

// NextTaskSelector provides deterministic next-task selection based on state
// and authority. It does not introduce new governance or subsystems; it resolves
// the next authorized action from existing queued objectives.
type NextTaskSelector struct {
	// QueuedObjectives holds the ordered list of queued objectives from state.
	// This is populated from state.md during bootstrap or reconciliation.
	QueuedObjectives []string
}

// NewNextTaskSelector creates a new deterministic next-task selector.
func NewNextTaskSelector() *NextTaskSelector {
	return &NextTaskSelector{
		QueuedObjectives: make([]string, 0),
	}
}

// SelectNext deterministically selects the next task from queued objectives
// based on the current package state. Returns an empty string when no next task
// is available or when selection is not authorized.
func (s *NextTaskSelector) SelectNext(state *PackageState) (string, error) {
	if state == nil {
		return "", fmt.Errorf("package state is nil")
	}
	
	// Only select when authority permits execution
	if state.Authority < AuthorityArmedAutonomous {
		return "", nil // Insufficient authority for autonomous selection
	}
	
	// If there are no queued objectives, return empty (no next task)
	if len(s.QueuedObjectives) == 0 {
		return "", nil
	}
	
	// Deterministic selection: return the first queued objective that is not
	// the current task. This ensures forward progress without revisiting.
	currentTask := state.CurrentTask
	for _, taskID := range s.QueuedObjectives {
		if taskID != currentTask && isValidTaskIdentifier(taskID) {
			return taskID, nil
		}
	}
	
	// All queued objectives are either the current task or invalid
	return "", nil
}

// SetQueuedObjectives sets the ordered list of queued objectives from state.
// This should be called during bootstrap or reconciliation to populate the
// selector with available objectives.
func (s *NextTaskSelector) SetQueuedObjectives(objectives []string) {
	s.QueuedObjectives = make([]string, len(objectives))
	copy(s.QueuedObjectives, objectives)
}

// isValidTaskIdentifier validates that a task identifier conforms to the
// expected pattern before it is selected for execution.
func isValidTaskIdentifier(taskID string) bool {
	if taskID == "" {
		return false
	}
	
	// Use the same pattern as bootstrap for consistency
	return bootstrapTaskIDPattern.MatchString(taskID)
}

// ExtractQueuedObjectives extracts the ordered list of queued objectives from
// state.md content. Returns an empty slice when no objectives are found.
func ExtractQueuedObjectives(stateContent string) []string {
	lines := strings.Split(stateContent, "\n")
	objectives := make([]string, 0)
	inQueuedSection := false
	
	for _, line := range lines {
		if strings.Contains(line, "## Queued objectives") {
			inQueuedSection = true
			continue
		}
		
		if inQueuedSection && strings.HasPrefix(line, "##") {
			// End of queued objectives section
			break
		}
		
		if inQueuedSection && strings.HasPrefix(line, "- ") {
			// Extract task identifier from bullet point
			// Format: "- R1 Deterministic task state and authority: ..."
			// or:     "- PRIORITY: correct R5 scoped publication..."
			
			content := strings.TrimSpace(line[2:]) // Remove "- " prefix
			
			// Skip priority markers and extract the actual objective
			if strings.HasPrefix(content, "PRIORITY:") {
				continue // Priority markers are not task identifiers
			}
			
			// Extract the first word or phrase as the task identifier
			// This is a simplified extraction; real implementation would parse more carefully
			parts := strings.Fields(content)
			if len(parts) > 0 {
				taskID := parts[0]
				// Remove trailing punctuation if present
				taskID = strings.TrimRight(taskID, ":,.")
				if isValidTaskIdentifier(taskID) {
					objectives = append(objectives, taskID)
				}
			}
		}
	}
	
	return objectives
}