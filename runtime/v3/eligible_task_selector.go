package v3

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"
)

// TaskEligibility represents the eligibility status of a queued objective for
// execution as a concrete task.
type TaskEligibility struct {
	TaskID           string
	HasTaskRecord    bool
	TaskRecordPath   string
	IsCompleted      bool
	DependenciesMet  bool
	Priority         int // Lower number = higher priority
	Blockers         []string
}

// EligibleTaskSelector provides deterministic next-task selection that requires
// concrete promoted task records with eligibility, dependencies and completion status.
// This corrects the previous selector that treated roadmap labels as executable tasks.
type EligibleTaskSelector struct {
	// QueuedObjectives holds the ordered list of queued objectives from state.
	QueuedObjectives []string
	
	// RepositoryRoot is the root directory for resolving task record paths.
	RepositoryRoot string
}

// NewEligibleTaskSelector creates a new deterministic eligible-task selector.
func NewEligibleTaskSelector(repoRoot string) *EligibleTaskSelector {
	return &EligibleTaskSelector{
		QueuedObjectives: make([]string, 0),
		RepositoryRoot:   repoRoot,
	}
}

// SelectNextEligible deterministically selects the next eligible task from queued
// objectives based on the current package state. Returns an empty string when no
// eligible task is available or when selection is not authorized.
//
// Selection criteria:
// 1. Authority must permit execution (ARMED_AUTONOMOUS or higher)
// 2. Task must have a concrete promoted task record in workflow/v3/tasks/
// 3. Task must not be completed
// 4. Task dependencies must be met (if any are declared)
// 5. Task must not be the current task
// 6. Selection is deterministic: first eligible task in queue order
func (s *EligibleTaskSelector) SelectNextEligible(state *PackageState) (string, error) {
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
	
	currentTask := state.CurrentTask
	
	// Deterministic selection: return the first eligible task that is not the current task
	for _, taskID := range s.QueuedObjectives {
		if taskID == currentTask {
			continue // Skip current task
		}
		
		if !isValidTaskIdentifier(taskID) {
			continue // Skip invalid identifiers
		}
		
		// Check eligibility
		eligibility, err := s.CheckEligibility(taskID)
		if err != nil {
			// Error checking eligibility - skip this task and continue
			continue
		}
		
		if eligibility.IsEligible() {
			return taskID, nil
		}
	}
	
	// No eligible task found
	return "", nil
}

// CheckEligibility evaluates whether a queued objective is eligible for execution
// as a concrete task. This requires:
// 1. A concrete promoted task record exists in workflow/v3/tasks/
// 2. The task is not marked as completed
// 3. Dependencies are met (if declared)
func (s *EligibleTaskSelector) CheckEligibility(taskID string) (*TaskEligibility, error) {
	eligibility := &TaskEligibility{
		TaskID:          taskID,
		Blockers:        make([]string, 0),
		Priority:        100, // Default priority
	}
	
	// Check for concrete task record
	taskRecordPath := filepath.Join(s.RepositoryRoot, "workflow", "v3", "tasks", taskID+".md")
	eligibility.TaskRecordPath = taskRecordPath
	
	info, err := os.Stat(taskRecordPath)
	if err != nil {
		if os.IsNotExist(err) {
			// No task record - this is a roadmap label, not an executable task
			eligibility.HasTaskRecord = false
			eligibility.Blockers = append(eligibility.Blockers, "no concrete task record")
			return eligibility, nil
		}
		return nil, fmt.Errorf("failed to check task record %s: %w", taskRecordPath, err)
	}
	
	if info.IsDir() {
		eligibility.HasTaskRecord = false
		eligibility.Blockers = append(eligibility.Blockers, "task record path is a directory")
		return eligibility, nil
	}
	
	if info.Size() == 0 {
		eligibility.HasTaskRecord = false
		eligibility.Blockers = append(eligibility.Blockers, "task record is empty")
		return eligibility, nil
	}
	
	eligibility.HasTaskRecord = true
	
	// Read task record to check completion status and dependencies
	content, err := os.ReadFile(taskRecordPath)
	if err != nil {
		return nil, fmt.Errorf("failed to read task record %s: %w", taskRecordPath, err)
	}
	
	taskContent := string(content)
	
	// Check for completion markers
	if isTaskCompleted(taskContent) {
		eligibility.IsCompleted = true
		eligibility.Blockers = append(eligibility.Blockers, "task marked as completed")
	}
	
	// Check for dependencies (if declared in task record)
	depsMet, blockers := checkDependencies(taskContent, s.RepositoryRoot)
	eligibility.DependenciesMet = depsMet
	if !depsMet {
		eligibility.Blockers = append(eligibility.Blockers, blockers...)
	}
	
	return eligibility, nil
}

// IsEligible returns true if the task is eligible for execution.
func (e *TaskEligibility) IsEligible() bool {
	return e.HasTaskRecord && !e.IsCompleted && e.DependenciesMet && len(e.Blockers) == 0
}

// SetQueuedObjectives sets the ordered list of queued objectives from state.
func (s *EligibleTaskSelector) SetQueuedObjectives(objectives []string) {
	s.QueuedObjectives = make([]string, len(objectives))
	copy(s.QueuedObjectives, objectives)
}

// isTaskCompleted checks if a task record indicates completion.
// Looks for common completion markers in the task content.
func isTaskCompleted(content string) bool {
	lines := strings.Split(content, "\n")
	
	for _, line := range lines {
		trimmed := strings.TrimSpace(line)
		
		// Check for explicit completion status
		if strings.Contains(trimmed, "Status: COMPLETE") ||
			strings.Contains(trimmed, "Status: COMPLETED") ||
			strings.Contains(trimmed, "Status: DONE") {
			return true
		}
		
		// Check for completion checkbox
		if strings.HasPrefix(trimmed, "- [x]") || strings.HasPrefix(trimmed, "* [x]") {
			// This is a completed item, but we need more context
			// For now, we'll be conservative and not treat this as full completion
			continue
		}
	}
	
	return false
}

// checkDependencies checks if task dependencies are met.
// Returns (dependenciesMet, blockers).
func checkDependencies(taskContent string, repoRoot string) (bool, []string) {
	blockers := make([]string, 0)
	
	lines := strings.Split(taskContent, "\n")
	inDepsSection := false
	
	for _, line := range lines {
		trimmed := strings.TrimSpace(line)
		
		// Look for dependencies section
		if strings.Contains(trimmed, "## Dependencies") || 
			strings.Contains(trimmed, "## Prerequisites") {
			inDepsSection = true
			continue
		}
		
		// End of dependencies section
		if inDepsSection && strings.HasPrefix(trimmed, "##") {
			break
		}
		
		if inDepsSection && strings.HasPrefix(trimmed, "- ") {
			dep := strings.TrimSpace(trimmed[2:])
			
			// Check if dependency is marked as complete
			if strings.Contains(dep, "[x]") || strings.Contains(dep, "[X]") {
				continue // Dependency met
			}
			
			// Unchecked dependency - blocker
			blockers = append(blockers, fmt.Sprintf("unmet dependency: %s", dep))
		}
	}
	
	return len(blockers) == 0, blockers
}

// ExtractQueuedObjectivesWithEligibility extracts the ordered list of queued objectives
// from state.md content and filters to only those with concrete task records.
// Returns an empty slice when no eligible objectives are found.
func ExtractQueuedObjectivesWithEligibility(stateContent string, repoRoot string) []string {
	allObjectives := ExtractQueuedObjectives(stateContent)
	
	eligible := make([]string, 0)
	selector := NewEligibleTaskSelector(repoRoot)
	
	for _, taskID := range allObjectives {
		eligibility, err := selector.CheckEligibility(taskID)
		if err != nil {
			continue // Skip on error
		}
		
		if eligibility.HasTaskRecord {
			eligible = append(eligible, taskID)
		}
	}
	
	return eligible
}