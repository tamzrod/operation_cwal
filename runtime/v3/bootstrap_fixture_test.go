package v3

import (
	"fmt"
	"strings"
	"testing"
)

// MockCommandRunner provides a mock implementation for testing bootstrap functions.
type MockCommandRunner struct {
	commands map[string]MockCommandResult
}

// MockCommandResult holds the mock output and error for a command.
type MockCommandResult struct {
	Output string
	Err    error
}

// NewMockCommandRunner creates a new mock command runner.
func NewMockCommandRunner() *MockCommandRunner {
	return &MockCommandRunner{
		commands: make(map[string]MockCommandResult),
	}
}

// RegisterCommand registers a mock command and its expected output.
func (m *MockCommandRunner) RegisterCommand(cmd string, result MockCommandResult) {
	m.commands[cmd] = result
}

// Run executes a mock command and returns the registered output.
func (m *MockCommandRunner) Run(cmd string, args ...string) (string, error) {
	fullCmd := cmd + " " + strings.Join(args, " ")
	if result, ok := m.commands[fullCmd]; ok {
		return result.Output, result.Err
	}
	return "", fmt.Errorf("unexpected command: %s", fullCmd)
}

// TestBootstrapFixtureCleanSynchronizedState tests bootstrap with clean synchronized state.
func TestBootstrapFixtureCleanSynchronizedState(t *testing.T) {
	mock := NewMockCommandRunner()
	
	// Register mock Git commands for clean synchronized state
	mock.RegisterCommand("git config --get remote.origin.url", MockCommandResult{
		Output: "https://github.com/tamzrod/operation_cwal.git\n",
	})
	mock.RegisterCommand("git rev-parse --abbrev-ref HEAD", MockCommandResult{
		Output: "v3-preparation\n",
	})
	mock.RegisterCommand("git status --short", MockCommandResult{
		Output: "", // Clean working tree
	})
	mock.RegisterCommand("git rev-list --left-right --count HEAD@{upstream}...HEAD", MockCommandResult{
		Output: "0\t0\n", // Synchronized
	})
	mock.RegisterCommand("cat workflow/v2/state.md", MockCommandResult{
		Output: `# CWAL V2 State
Version: 2
Package ID: V3-P001
Status: TASK_IN_PROGRESS
Execution: ARMED_AUTONOMOUS
Checkpoint: 88

## CURRENT
Task: V3-P001-R6-BOOTSTRAP-ENTRY-POINT-VALIDATION
Status: TASK_READY
`,
	})

	// Test repository identity resolution
	repoInfo, err := resolveRepositoryIdentityWithMock(mock)
	if err != nil {
		t.Fatalf("resolveRepositoryIdentityWithMock failed: %v", err)
	}
	if repoInfo.Repository != "tamzrod/operation_cwal" {
		t.Errorf("Expected repository tamzrod/operation_cwal, got %s", repoInfo.Repository)
	}
	if repoInfo.Branch != "v3-preparation" {
		t.Errorf("Expected branch v3-preparation, got %s", repoInfo.Branch)
	}

	// Test Git status check
	gitStatus, err := checkBootstrapGitStatusWithMock(mock)
	if err != nil {
		t.Fatalf("checkBootstrapGitStatusWithMock failed: %v", err)
	}
	if gitStatus.Dirty {
		t.Error("Expected clean working tree, got dirty")
	}
	if gitStatus.Diverged {
		t.Error("Expected synchronized state, got diverged")
	}

	// Test state file reading
	stateContent, err := readStateFileWithMock(mock)
	if err != nil {
		t.Fatalf("readStateFileWithMock failed: %v", err)
	}
	
	currentTask := extractBootstrapCurrentTask(stateContent)
	if currentTask != "V3-P001-R6-BOOTSTRAP-ENTRY-POINT-VALIDATION" {
		t.Errorf("Expected task V3-P001-R6-BOOTSTRAP-ENTRY-POINT-VALIDATION, got %s", currentTask)
	}
	
	authority := extractBootstrapAuthority(stateContent)
	if authority != "ARMED_AUTONOMOUS" {
		t.Errorf("Expected authority ARMED_AUTONOMOUS, got %s", authority)
	}
	
	checkpoint := extractBootstrapCheckpoint(stateContent)
	if checkpoint != 88 {
		t.Errorf("Expected checkpoint 88, got %d", checkpoint)
	}
}

// TestBootstrapFixtureDirtyWorkingTree tests bootstrap with dirty working tree.
func TestBootstrapFixtureDirtyWorkingTree(t *testing.T) {
	mock := NewMockCommandRunner()
	
	mock.RegisterCommand("git config --get remote.origin.url", MockCommandResult{
		Output: "https://github.com/tamzrod/operation_cwal.git\n",
	})
	mock.RegisterCommand("git rev-parse --abbrev-ref HEAD", MockCommandResult{
		Output: "v3-preparation\n",
	})
	mock.RegisterCommand("git status --short", MockCommandResult{
		Output: " M runtime/v3/bootstrap.go\n?? new_file.go\n", // Dirty working tree
	})

	gitStatus, err := checkBootstrapGitStatusWithMock(mock)
	if err != nil {
		t.Fatalf("checkBootstrapGitStatusWithMock failed: %v", err)
	}
	
	if !gitStatus.Dirty {
		t.Error("Expected dirty working tree, got clean")
	}
	if gitStatus.Summary == "" {
		t.Error("Expected summary for dirty state, got empty")
	}
}

// TestBootstrapFixtureDivergedState tests bootstrap with diverged state.
func TestBootstrapFixtureDivergedState(t *testing.T) {
	mock := NewMockCommandRunner()
	
	mock.RegisterCommand("git config --get remote.origin.url", MockCommandResult{
		Output: "https://github.com/tamzrod/operation_cwal.git\n",
	})
	mock.RegisterCommand("git rev-parse --abbrev-ref HEAD", MockCommandResult{
		Output: "v3-preparation\n",
	})
	mock.RegisterCommand("git status --short", MockCommandResult{
		Output: "", // Clean working tree
	})
	mock.RegisterCommand("git rev-list --left-right --count HEAD@{upstream}...HEAD", MockCommandResult{
		Output: "2\t3\n", // Behind 2, ahead 3 (diverged)
	})

	gitStatus, err := checkBootstrapGitStatusWithMock(mock)
	if err != nil {
		t.Fatalf("checkBootstrapGitStatusWithMock failed: %v", err)
	}
	
	if gitStatus.Dirty {
		t.Error("Expected clean working tree, got dirty")
	}
	if !gitStatus.Diverged {
		t.Error("Expected diverged state, got synchronized")
	}
	if !strings.Contains(gitStatus.DivergenceDetail, "ahead 3") || !strings.Contains(gitStatus.DivergenceDetail, "behind 2") {
		t.Errorf("Expected divergence detail with ahead/behind counts, got %s", gitStatus.DivergenceDetail)
	}
}

// TestBootstrapFixtureBehindUpstream tests bootstrap with behind upstream state.
func TestBootstrapFixtureBehindUpstream(t *testing.T) {
	mock := NewMockCommandRunner()
	
	mock.RegisterCommand("git config --get remote.origin.url", MockCommandResult{
		Output: "https://github.com/tamzrod/operation_cwal.git\n",
	})
	mock.RegisterCommand("git rev-parse --abbrev-ref HEAD", MockCommandResult{
		Output: "v3-preparation\n",
	})
	mock.RegisterCommand("git status --short", MockCommandResult{
		Output: "", // Clean working tree
	})
	mock.RegisterCommand("git rev-list --left-right --count HEAD@{upstream}...HEAD", MockCommandResult{
		Output: "5\t0\n", // Behind 5, ahead 0
	})

	gitStatus, err := checkBootstrapGitStatusWithMock(mock)
	if err != nil {
		t.Fatalf("checkBootstrapGitStatusWithMock failed: %v", err)
	}
	
	if gitStatus.Dirty {
		t.Error("Expected clean working tree, got dirty")
	}
	if !gitStatus.Diverged {
		t.Error("Expected diverged state (behind), got synchronized")
	}
}

// TestBootstrapFixtureAheadUpstream tests bootstrap with ahead upstream state.
func TestBootstrapFixtureAheadUpstream(t *testing.T) {
	mock := NewMockCommandRunner()
	
	mock.RegisterCommand("git config --get remote.origin.url", MockCommandResult{
		Output: "https://github.com/tamzrod/operation_cwal.git\n",
	})
	mock.RegisterCommand("git rev-parse --abbrev-ref HEAD", MockCommandResult{
		Output: "v3-preparation\n",
	})
	mock.RegisterCommand("git status --short", MockCommandResult{
		Output: "", // Clean working tree
	})
	mock.RegisterCommand("git rev-list --left-right --count HEAD@{upstream}...HEAD", MockCommandResult{
		Output: "0\t2\n", // Behind 0, ahead 2
	})

	gitStatus, err := checkBootstrapGitStatusWithMock(mock)
	if err != nil {
		t.Fatalf("checkBootstrapGitStatusWithMock failed: %v", err)
	}
	
	if gitStatus.Dirty {
		t.Error("Expected clean working tree, got dirty")
	}
	if !gitStatus.Diverged {
		t.Error("Expected diverged state (ahead), got synchronized")
	}
}

// TestBootstrapFixtureNoUpstream tests bootstrap with no upstream configured.
func TestBootstrapFixtureNoUpstream(t *testing.T) {
	mock := NewMockCommandRunner()
	
	mock.RegisterCommand("git config --get remote.origin.url", MockCommandResult{
		Output: "https://github.com/tamzrod/operation_cwal.git\n",
	})
	mock.RegisterCommand("git rev-parse --abbrev-ref HEAD", MockCommandResult{
		Output: "v3-preparation\n",
	})
	mock.RegisterCommand("git status --short", MockCommandResult{
		Output: "", // Clean working tree
	})
	// No upstream configured - command will fail
	mock.RegisterCommand("git rev-list --left-right --count HEAD@{upstream}...HEAD", MockCommandResult{
		Err: fmt.Errorf("no upstream configured"),
	})

	gitStatus, err := checkBootstrapGitStatusWithMock(mock)
	if err != nil {
		t.Fatalf("checkBootstrapGitStatusWithMock failed: %v", err)
	}
	
	if gitStatus.Dirty {
		t.Error("Expected clean working tree, got dirty")
	}
	if gitStatus.Diverged {
		t.Error("Expected no divergence (no upstream), got diverged")
	}
}

// TestBootstrapFixtureMissingRepository tests bootstrap with missing repository.
func TestBootstrapFixtureMissingRepository(t *testing.T) {
	mock := NewMockCommandRunner()
	
	// Git command fails - not a repository
	mock.RegisterCommand("git config --get remote.origin.url", MockCommandResult{
		Err: fmt.Errorf("fatal: not a git repository"),
	})

	repoInfo, err := resolveRepositoryIdentityWithMock(mock)
	if err == nil {
		t.Error("Expected error for missing repository, got success")
	}
	if repoInfo != nil {
		t.Error("Expected nil repo info for missing repository")
	}
}

// TestBootstrapFixtureAuthorityValidation tests authority validation scenarios.
func TestBootstrapFixtureAuthorityValidation(t *testing.T) {
	tests := []struct {
		name          string
		authorityStr  string
		expectedAuth  Authority
		shouldBlock   bool
	}{
		{
			name:         "armed autonomous",
			authorityStr: "ARMED_AUTONOMOUS",
			expectedAuth: AuthorityArmedAutonomous,
			shouldBlock:  false,
		},
		{
			name:         "owner authorized",
			authorityStr: "OWNER_AUTHORIZED",
			expectedAuth: AuthorityOwnerAuthorized,
			shouldBlock:  false,
		},
		{
			name:         "read only",
			authorityStr: "READ_ONLY",
			expectedAuth: AuthorityReadOnly,
			shouldBlock:  true, // Insufficient authority
		},
		{
			name:         "none",
			authorityStr: "NONE",
			expectedAuth: AuthorityNone,
			shouldBlock:  true, // Insufficient authority
		},
		{
			name:         "unknown",
			authorityStr: "UNKNOWN",
			expectedAuth: AuthorityUnknown,
			shouldBlock:  true,
		},
		{
			name:         "invalid",
			authorityStr: "INVALID_AUTHORITY",
			expectedAuth: AuthorityUnknown,
			shouldBlock:  true,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			auth := parseBootstrapAuthority(tt.authorityStr)
			if auth != tt.expectedAuth {
				t.Errorf("Expected authority %v, got %v", tt.expectedAuth, auth)
			}
			
			// Check if should block based on authority level
			shouldBlock := auth == AuthorityUnknown || auth < AuthorityArmedAutonomous
			if shouldBlock != tt.shouldBlock {
				t.Errorf("Expected shouldBlock=%v, got %v", tt.shouldBlock, shouldBlock)
			}
		})
	}
}

// TestBootstrapFixtureMissingStateFile tests bootstrap with missing state file.
func TestBootstrapFixtureMissingStateFile(t *testing.T) {
	mock := NewMockCommandRunner()
	
	mock.RegisterCommand("cat workflow/v2/state.md", MockCommandResult{
		Err: fmt.Errorf("no such file or directory"),
	})

	stateContent, err := readStateFileWithMock(mock)
	if err == nil {
		t.Error("Expected error for missing state file, got success")
	}
	if stateContent != "" {
		t.Error("Expected empty content for missing state file")
	}
}

// TestBootstrapFixtureMissingCurrentTask tests bootstrap with missing CURRENT task.
func TestBootstrapFixtureMissingCurrentTask(t *testing.T) {
	stateContent := `# CWAL V2 State
Version: 2
Package ID: V3-P001
Status: TASK_IN_PROGRESS
Execution: ARMED_AUTONOMOUS
Checkpoint: 88

## Other Section
Some content here
`

	currentTask := extractBootstrapCurrentTask(stateContent)
	if currentTask != "" {
		t.Errorf("Expected empty task for missing CURRENT, got %s", currentTask)
	}
}

// TestBootstrapFixtureInvalidStateContent tests bootstrap with invalid state content.
func TestBootstrapFixtureInvalidStateContent(t *testing.T) {
	tests := []struct {
		name     string
		content  string
		expected string
	}{
		{
			name:     "empty content",
			content:  "",
			expected: "",
		},
		{
			name:     "malformed CURRENT section",
			content:  "## CURRENT\nTask:\nStatus: READY\n",
			expected: "", // Empty task ID
		},
		{
			name:     "CURRENT without Task field",
			content:  "## CURRENT\nStatus: READY\n## Next\n",
			expected: "",
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			result := extractBootstrapCurrentTask(tt.content)
			if result != tt.expected {
				t.Errorf("Expected %q, got %q", tt.expected, result)
			}
		})
	}
}

// TestBootstrapFixtureBudgetScenarios tests budget evaluation scenarios.
func TestBootstrapFixtureBudgetScenarios(t *testing.T) {
	tests := []struct {
		name           string
		occupancy      int
		targetTokens   int
		warningTokens  int
		expectedStatus string
	}{
		{
			name:           "within budget",
			occupancy:      15000,
			targetTokens:   20000,
			warningTokens:  16000,
			expectedStatus: "WITHIN_BUDGET",
		},
		{
			name:           "at warning threshold",
			occupancy:      16000,
			targetTokens:   20000,
			warningTokens:  16000,
			expectedStatus: "WARNING",
		},
		{
			name:           "above warning below target",
			occupancy:      18000,
			targetTokens:   20000,
			warningTokens:  16000,
			expectedStatus: "WARNING",
		},
		{
			name:           "at target threshold",
			occupancy:      20000,
			targetTokens:   20000,
			warningTokens:  16000,
			expectedStatus: "TRIPPED",
		},
		{
			name:           "above target",
			occupancy:      25000,
			targetTokens:   20000,
			warningTokens:  16000,
			expectedStatus: "TRIPPED",
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			budgetEnforcer := NewContextBudgetEnforcer()
			budgetEnforcer.SetBudgetTargets(tt.targetTokens, tt.warningTokens)
			
			// Create mock telemetry
			telemetry := &CompletedRequestTelemetry{
				PromptOccupancy: tt.occupancy,
				Fresh:           true,
				Available:       true,
			}
			
			decision := budgetEnforcer.EvaluateCompletedRequest(telemetry)
			
			var actualStatus string
			switch decision.Decision {
			case CompletedRequestDecisionTrip:
				actualStatus = "TRIPPED"
			case CompletedRequestDecisionWarning:
				actualStatus = "WARNING"
			case CompletedRequestDecisionVerified:
				actualStatus = "WITHIN_BUDGET"
			default:
				actualStatus = "UNKNOWN"
			}
			
			if actualStatus != tt.expectedStatus {
				t.Errorf("Expected status %s, got %s", tt.expectedStatus, actualStatus)
			}
		})
	}
}

// TestBootstrapFixtureMissingTelemetry tests bootstrap with missing telemetry.
func TestBootstrapFixtureMissingTelemetry(t *testing.T) {
	budgetEnforcer := NewContextBudgetEnforcer()
	budgetEnforcer.SetBudgetTargets(20000, 16000)
	
	// Nil telemetry should result in UNKNOWN
	decision := budgetEnforcer.EvaluateCompletedRequest(nil)
	
	if decision.Decision != CompletedRequestDecisionUnknown {
		t.Errorf("Expected UNKNOWN decision for nil telemetry, got %v", decision.Decision)
	}
}

// TestBootstrapFixtureStaleTelemetry tests bootstrap with stale telemetry.
func TestBootstrapFixtureStaleTelemetry(t *testing.T) {
	budgetEnforcer := NewContextBudgetEnforcer()
	budgetEnforcer.SetBudgetTargets(20000, 16000)
	
	// Stale telemetry should result in UNKNOWN (non-enforceable)
	telemetry := &CompletedRequestTelemetry{
		PromptOccupancy: 15000,
		Fresh:           false, // Stale
		Available:       true,
	}
	
	decision := budgetEnforcer.EvaluateCompletedRequest(telemetry)
	
	if decision.Decision != CompletedRequestDecisionStale {
		t.Errorf("Expected STALE decision for stale telemetry, got %v", decision.Decision)
	}
}

// Helper functions with mock support for testing

func resolveRepositoryIdentityWithMock(mock *MockCommandRunner) (*RepositoryInfo, error) {
	// Get remote URL
	output, err := mock.Run("git", "config", "--get", "remote.origin.url")
	if err != nil {
		return nil, fmt.Errorf("failed to get remote origin: %w", err)
	}
	
	repoURL := strings.TrimSpace(output)
	
	// Extract repository name from URL
	parts := strings.Split(repoURL, "/")
	if len(parts) < 2 {
		return nil, fmt.Errorf("unexpected remote URL format: %s", repoURL)
	}
	
	repoName := parts[len(parts)-2] + "/" + strings.TrimSuffix(parts[len(parts)-1], ".git")
	
	// Get current branch
	output, err = mock.Run("git", "rev-parse", "--abbrev-ref", "HEAD")
	if err != nil {
		return nil, fmt.Errorf("failed to get current branch: %w", err)
	}
	
	branch := strings.TrimSpace(output)
	
	return &RepositoryInfo{
		Repository: repoName,
		Branch:     branch,
	}, nil
}

func checkBootstrapGitStatusWithMock(mock *MockCommandRunner) (*GitBootstrapStatus, error) {
	status := &GitBootstrapStatus{}
	
	// Check for dirty working tree
	output, err := mock.Run("git", "status", "--short")
	if err != nil {
		return nil, fmt.Errorf("failed to check git status: %w", err)
	}
	
	gitStatusOutput := strings.TrimSpace(output)
	if gitStatusOutput != "" {
		status.Dirty = true
		status.Summary = gitStatusOutput
	}
	
	// Check for divergence from upstream
	output, err = mock.Run("git", "rev-list", "--left-right", "--count", "HEAD@{upstream}...HEAD")
	if err != nil {
		// No upstream configured - this is valid for local-only work
		return status, nil
	}
	
	counts := strings.Fields(output)
	if len(counts) == 2 {
		behind := counts[0]
		ahead := counts[1]
		
		if ahead != "0" || behind != "0" {
			status.Diverged = true
			status.DivergenceDetail = fmt.Sprintf("ahead %s, behind %s", ahead, behind)
		}
	}
	
	return status, nil
}

func readStateFileWithMock(mock *MockCommandRunner) (string, error) {
	output, err := mock.Run("cat", "workflow/v2/state.md")
	if err != nil {
		return "", fmt.Errorf("failed to read state file: %w", err)
	}
	return output, nil
}