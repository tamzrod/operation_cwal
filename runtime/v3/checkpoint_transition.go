package v3

import (
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
)

// CheckpointTransitionError represents a checkpoint transition failure.
type CheckpointTransitionError struct {
	Stage   string
	Reason  string
	Details string
}

func (e *CheckpointTransitionError) Error() string {
	return fmt.Sprintf("checkpoint transition failed at %s: %s (%s)", e.Stage, e.Reason, e.Details)
}

// CheckpointTransitionRequest describes the files and metadata to publish atomically.
type CheckpointTransitionRequest struct {
	WorkflowDir     string            // Path to workflow/v3 directory
	CheckpointNum   int               // Checkpoint number being published
	StatePath       string            // Path to state.md (relative to repo root)
	TaskRecordPath  string            // Path to task record (relative to repo root)
	CheckpointPath  string            // Path to checkpoint record (relative to repo root)
	CommitMessage   string            // Git commit message
	AdditionalFiles []string          // Any other files to include (relative to repo root)
}

// CheckpointTransitionResult contains the outcome of a successful transition.
type CheckpointTransitionResult struct {
	CommitSHA    string // The Git commit SHA
	PushedTo     string // Remote ref that was pushed
	RemoteSHA    string // Verified remote SHA after push
	FilesChanged []string
}

// TransitionCheckpoint atomically publishes state/task/checkpoint changes with verified remote SHA.
// This function:
// 1. Validates branch, upstream, and no unrelated staged files
// 2. Stages all specified files in one Git commit
// 3. Commits with the provided message
// 4. Pushes to the trusted upstream
// 5. Verifies the exact remote SHA matches the local commit via actual remote query
// 6. Returns the result or a precise error on failure
//
// On any failure, the working tree is preserved (no reset/discard).
func TransitionCheckpoint(repoRoot string, req *CheckpointTransitionRequest) (*CheckpointTransitionResult, error) {
	if req == nil {
		return nil, &CheckpointTransitionError{
			Stage:   "validation",
			Reason:  "nil request",
			Details: "checkpoint transition request cannot be nil",
		}
	}

	// Phase 1: Validate branch and upstream
	if err := validateBranchAndUpstream(repoRoot); err != nil {
		return nil, err
	}

	// Phase 2: Check for unrelated staged files
	if err := checkUnrelatedStagedFiles(repoRoot, req); err != nil {
		return nil, err
	}

	// Phase 3: Validate all files exist and are readable
	if err := validateTransitionFiles(repoRoot, req); err != nil {
		return nil, err
	}

	// Phase 4: Stage all files
	if err := stageTransitionFiles(repoRoot, req); err != nil {
		return nil, err
	}

	// Phase 5: Commit
	commitSHA, err := commitTransition(repoRoot, req.CommitMessage)
	if err != nil {
		return nil, &CheckpointTransitionError{
			Stage:   "commit",
			Reason:  "failed to create commit",
			Details: err.Error(),
		}
	}

	// Phase 6: Push to upstream
	branch, err := pushTransition(repoRoot)
	if err != nil {
		return nil, &CheckpointTransitionError{
			Stage:   "push",
			Reason:  "failed to push to upstream",
			Details: err.Error(),
		}
	}

	pushedRef := "origin/" + branch

	// Phase 7: Verify remote SHA matches local commit via actual remote query.
	// Query the exact remote ref name: a tracking-style pattern such as
	// "origin/<branch>" matches no ref on the remote and would fail every
	// otherwise successful transition.
	remoteSHA, err := verifyRemoteSHA(repoRoot, "refs/heads/"+branch)
	if err != nil {
		return nil, &CheckpointTransitionError{
			Stage:   "verify",
			Reason:  "failed to verify remote SHA",
			Details: err.Error(),
		}
	}

	if remoteSHA != commitSHA {
		return nil, &CheckpointTransitionError{
			Stage:   "verify",
			Reason:  "remote SHA mismatch",
			Details: fmt.Sprintf("local %s != remote %s", commitSHA, remoteSHA),
		}
	}

	// Collect changed files for the result
	filesChanged := collectChangedFiles(req)

	return &CheckpointTransitionResult{
		CommitSHA:    commitSHA,
		PushedTo:     pushedRef,
		RemoteSHA:    remoteSHA,
		FilesChanged: filesChanged,
	}, nil
}

// validateTransitionFiles ensures all required files exist and are readable.
func validateTransitionFiles(repoRoot string, req *CheckpointTransitionRequest) error {
	requiredFiles := []string{req.StatePath, req.TaskRecordPath, req.CheckpointPath}
	requiredFiles = append(requiredFiles, req.AdditionalFiles...)

	for _, relPath := range requiredFiles {
		fullPath := filepath.Join(repoRoot, relPath)
		info, err := os.Stat(fullPath)
		if err != nil {
			return &CheckpointTransitionError{
				Stage:   "validation",
				Reason:  "required file missing or inaccessible",
				Details: fmt.Sprintf("%s: %v", relPath, err),
			}
		}
		if info.IsDir() {
			return &CheckpointTransitionError{
				Stage:   "validation",
				Reason:  "path is a directory",
				Details: relPath,
			}
		}
	}

	return nil
}

// validateBranchAndUpstream validates that we're on a valid branch with a trusted upstream.
func validateBranchAndUpstream(repoRoot string) error {
	// Check current branch
	cmd := exec.Command("git", "rev-parse", "--abbrev-ref", "HEAD")
	cmd.Dir = repoRoot
	output, err := cmd.Output()
	if err != nil {
		return &CheckpointTransitionError{
			Stage:   "validation",
			Reason:  "failed to get current branch",
			Details: err.Error(),
		}
	}

	branch := strings.TrimSpace(string(output))
	if branch == "HEAD" {
		return &CheckpointTransitionError{
			Stage:   "validation",
			Reason:  "detached HEAD state",
			Details: "cannot transition from detached HEAD; checkout a branch first",
		}
	}

	// Check that origin remote exists
	cmd = exec.Command("git", "remote", "get-url", "origin")
	cmd.Dir = repoRoot
	if err := cmd.Run(); err != nil {
		return &CheckpointTransitionError{
			Stage:   "validation",
			Reason:  "missing origin remote",
			Details: "repository must have an 'origin' remote configured",
		}
	}

	return nil
}

// checkUnrelatedStagedFiles checks for staged files that are not part of the transition request.
func checkUnrelatedStagedFiles(repoRoot string, req *CheckpointTransitionRequest) error {
	cmd := exec.Command("git", "diff", "--cached", "--name-only")
	cmd.Dir = repoRoot
	output, err := cmd.Output()
	if err != nil {
		return &CheckpointTransitionError{
			Stage:   "validation",
			Reason:  "failed to check staged files",
			Details: err.Error(),
		}
	}

	stagedOutput := strings.TrimSpace(string(output))
	if stagedOutput == "" {
		// No staged files, this is fine
		return nil
	}

	// Build set of allowed files
	allowedFiles := make(map[string]bool)
	allowedFiles[req.StatePath] = true
	allowedFiles[req.TaskRecordPath] = true
	allowedFiles[req.CheckpointPath] = true
	for _, file := range req.AdditionalFiles {
		allowedFiles[file] = true
	}

	// Check each staged file
	stagedFiles := strings.Split(stagedOutput, "\n")
	for _, stagedFile := range stagedFiles {
		stagedFile = strings.TrimSpace(stagedFile)
		if stagedFile == "" {
			continue
		}
		if !allowedFiles[stagedFile] {
			return &CheckpointTransitionError{
				Stage:   "validation",
				Reason:  "unrelated staged files detected",
				Details: fmt.Sprintf("file '%s' is staged but not part of this transition; unstage it first or include it in AdditionalFiles", stagedFile),
			}
		}
	}

	return nil
}

// stageTransitionFiles stages all files for the transition commit.
func stageTransitionFiles(repoRoot string, req *CheckpointTransitionRequest) error {
	filesToStage := []string{req.StatePath, req.TaskRecordPath, req.CheckpointPath}
	filesToStage = append(filesToStage, req.AdditionalFiles...)

	for _, relPath := range filesToStage {
		cmd := exec.Command("git", "add", relPath)
		cmd.Dir = repoRoot
		if output, err := cmd.CombinedOutput(); err != nil {
			return &CheckpointTransitionError{
				Stage:   "stage",
				Reason:  "failed to stage file",
				Details: fmt.Sprintf("%s: %s", relPath, strings.TrimSpace(string(output))),
			}
		}
	}

	return nil
}

// commitTransition creates a Git commit with the staged changes.
func commitTransition(repoRoot, message string) (string, error) {
	cmd := exec.Command("git", "commit", "-m", message)
	cmd.Dir = repoRoot
	
	output, err := cmd.CombinedOutput()
	if err != nil {
		return "", fmt.Errorf("%s", strings.TrimSpace(string(output)))
	}

	// Get the commit SHA
	cmd = exec.Command("git", "rev-parse", "HEAD")
	cmd.Dir = repoRoot
	output, err = cmd.Output()
	if err != nil {
		return "", fmt.Errorf("failed to get commit SHA: %w", err)
	}

	return strings.TrimSpace(string(output)), nil
}

// pushTransition pushes the current branch to its upstream and returns the
// branch name. The caller constructs the remote-tracking display ref and the
// exact remote ref name used for verification.
func pushTransition(repoRoot string) (string, error) {
	// Get the current branch name
	cmd := exec.Command("git", "rev-parse", "--abbrev-ref", "HEAD")
	cmd.Dir = repoRoot
	output, err := cmd.Output()
	if err != nil {
		return "", fmt.Errorf("failed to get current branch: %w", err)
	}
	
	branch := strings.TrimSpace(string(output))
	if branch == "HEAD" {
		return "", fmt.Errorf("detached HEAD state; cannot push")
	}

	// Push to origin
	cmd = exec.Command("git", "push", "origin", branch)
	cmd.Dir = repoRoot
	output, err = cmd.CombinedOutput()
	if err != nil {
		return "", fmt.Errorf("%s", strings.TrimSpace(string(output)))
	}

	return branch, nil
}

// verifyRemoteSHA verifies that the remote ref points to the expected commit.
// This performs an actual remote query, not just checking local tracking refs.
// The ref must be an exact remote ref name (for example
// "refs/heads/<branch>"): ls-remote patterns are matched against remote ref
// names, so a tracking-style pattern such as "origin/<branch>" resolves to
// nothing and the verification fails closed with an explicit error.
func verifyRemoteSHA(repoRoot, ref string) (string, error) {
	// Use git ls-remote to query the actual remote
	cmd := exec.Command("git", "ls-remote", "origin", ref)
	cmd.Dir = repoRoot
	
	output, err := cmd.Output()
	if err != nil {
		return "", fmt.Errorf("failed to query remote %s: %w", ref, err)
	}

	lines := strings.Split(strings.TrimSpace(string(output)), "\n")
	for _, line := range lines {
		if line == "" {
			continue
		}
		parts := strings.Fields(line)
		if len(parts) >= 2 && parts[1] == ref {
			return parts[0], nil
		}
	}

	return "", fmt.Errorf("remote ref %s not found on origin", ref)
}

// collectChangedFiles returns the list of files that were part of the transition.
func collectChangedFiles(req *CheckpointTransitionRequest) []string {
	files := []string{req.StatePath, req.TaskRecordPath, req.CheckpointPath}
	files = append(files, req.AdditionalFiles...)
	return files
}

// PrepareCheckpointTransition validates and prepares a transition without executing it.
// This allows pre-flight checks before committing to the transition.
func PrepareCheckpointTransition(repoRoot string, req *CheckpointTransitionRequest) error {
	if req == nil {
		return &CheckpointTransitionError{
			Stage:   "validation",
			Reason:  "nil request",
			Details: "checkpoint transition request cannot be nil",
		}
	}

	// Validate files exist
	if err := validateTransitionFiles(repoRoot, req); err != nil {
		return err
	}

	// Check for uncommitted changes that might conflict
	cmd := exec.Command("git", "status", "--porcelain")
	cmd.Dir = repoRoot
	
	output, err := cmd.Output()
	if err != nil {
		return &CheckpointTransitionError{
			Stage:   "validation",
			Reason:  "failed to check git status",
			Details: err.Error(),
		}
	}

	statusOutput := strings.TrimSpace(string(output))
	if statusOutput != "" {
		// There are uncommitted changes; this is allowed but should be noted
		// The transition will include only the specified files
	}

	return nil
}