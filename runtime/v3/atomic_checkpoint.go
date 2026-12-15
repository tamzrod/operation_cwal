package v3

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"os/exec"
	"strings"
	"sync"
	"time"
)

// AtomicCheckpoint provides atomic checkpoint and publication capabilities.
type AtomicCheckpoint struct {
	mu                   sync.Mutex
	controller           *Controller
	adapter              *OpenCodeAdapter
	budgetEnforcer       *ContextBudgetEnforcer
	watchdog             *Watchdog
	progressDeduper      *ProgressDeduplicator
	crashRecovery        *CrashRecovery
	lastPublishedSHA     string
	publishedCheckpoints map[int]string // checkpoint number -> SHA
	repoRoot             string
}

// CheckpointData represents the coherent state/task data for a checkpoint (state-only continuation).
type CheckpointData struct {
	CheckpointNumber int                    `json:"checkpoint_number"`
	Timestamp        time.Time              `json:"timestamp"`
	State            *PackageState          `json:"state"`
	Task             *TaskInfo              `json:"task"`
	GitSHA           string                 `json:"git_sha"`
	RemoteSHA        string                 `json:"remote_sha"`
	Files            []string               `json:"files"`
	Metadata         map[string]interface{} `json:"metadata"`
}

// TaskInfo represents task information for checkpoint.
type TaskInfo struct {
	ID          string `json:"id"`
	Status      string `json:"status"`
	Description string `json:"description"`
}

// ProgressDeduplicator prevents redundant checkpoint publications.
type ProgressDeduplicator struct {
	mu              sync.Mutex
	publishedHashes map[string]bool // hash of checkpoint content -> published
	lastCheckpoint  int
}

// CrashRecovery handles crash and replay scenarios.
type CrashRecovery struct {
	mu                  sync.Mutex
	recoveryLog         []RecoveryEntry
	maxRecoveryAttempts int
}

// RecoveryEntry represents a single recovery attempt.
type RecoveryEntry struct {
	Timestamp  time.Time `json:"timestamp"`
	Checkpoint int       `json:"checkpoint"`
	Action     string    `json:"action"`
	Success    bool      `json:"success"`
	Error      string    `json:"error,omitempty"`
}

// NewAtomicCheckpoint creates a new atomic checkpoint manager.
func NewAtomicCheckpoint(controller *Controller, adapter *OpenCodeAdapter, budgetEnforcer *ContextBudgetEnforcer, watchdog *Watchdog) *AtomicCheckpoint {
	return &AtomicCheckpoint{
		controller:           controller,
		adapter:              adapter,
		budgetEnforcer:       budgetEnforcer,
		watchdog:             watchdog,
		progressDeduper:      NewProgressDeduplicator(),
		crashRecovery:        NewCrashRecovery(3),
		publishedCheckpoints: make(map[int]string),
	}
}

// SetRepoRoot anchors git operations to the resolved repository root.
// When set, publication commands run from the root so a nested cwd cannot
// stage or commit against a different path interpretation.
func (ac *AtomicCheckpoint) SetRepoRoot(root string) {
	ac.mu.Lock()
	defer ac.mu.Unlock()
	ac.repoRoot = root
}

func (ac *AtomicCheckpoint) gitCommand(name string, args ...string) *exec.Cmd {
	cmd := exec.Command(name, args...)
	if ac.repoRoot != "" {
		cmd.Dir = ac.repoRoot
	}
	return cmd
}

// NewProgressDeduplicator creates a new progress deduplicator.
func NewProgressDeduplicator() *ProgressDeduplicator {
	return &ProgressDeduplicator{
		publishedHashes: make(map[string]bool),
		lastCheckpoint:  0,
	}
}

// NewCrashRecovery creates a new crash recovery manager.
func NewCrashRecovery(maxAttempts int) *CrashRecovery {
	return &CrashRecovery{
		recoveryLog:         make([]RecoveryEntry, 0),
		maxRecoveryAttempts: maxAttempts,
	}
}

// CreateAtomicCheckpoint creates an atomic checkpoint with coherent state/task data (state-only continuation).
func (ac *AtomicCheckpoint) CreateAtomicCheckpoint(checkpointNumber int, taskID, taskStatus, taskDescription, nextAction string) (*CheckpointData, error) {
	ac.mu.Lock()
	defer ac.mu.Unlock()

	// Check for progress deduplication
	checkpointHash := ac.calculateCheckpointHash(checkpointNumber, taskID, taskStatus, taskDescription, nextAction)
	if ac.progressDeduper.IsDuplicate(checkpointHash) {
		return nil, fmt.Errorf("checkpoint %d is a duplicate of previously published checkpoint", checkpointNumber)
	}

	// Gather coherent state/task data
	state := ac.controller.State()
	if state == nil {
		return nil, fmt.Errorf("controller state is nil")
	}

	taskInfo := &TaskInfo{
		ID:          taskID,
		Status:      taskStatus,
		Description: taskDescription,
	}

	// Create checkpoint data
	checkpointData := &CheckpointData{
		CheckpointNumber: checkpointNumber,
		Timestamp:        time.Now(),
		State:            state,
		Task:             taskInfo,
		Metadata:         make(map[string]interface{}),
	}

	// Add metadata
	checkpointData.Metadata["package_id"] = state.PackageID
	checkpointData.Metadata["authority"] = state.Authority.String()
	checkpointData.Metadata["state"] = state.State.String()
	checkpointData.Metadata["next_action"] = nextAction

	return checkpointData, nil
}

// PublishAtomicCheckpoint publishes the checkpoint atomically with remote SHA verification.
//
// Publication is not gated on live context occupancy: per CP51/CP52 that
// occupancy is UNKNOWN in the OpenCode v2.2.5 export format, and a fail-closed
// gate would block every publication. Budget enforcement happens at execution
// time via the certified completed-request delayed-feedback gate (CP68).
// Publication integrity is enforced here by single-writer acquisition and
// remote SHA verification.
func (ac *AtomicCheckpoint) PublishAtomicCheckpoint(checkpointData *CheckpointData) error {
	ac.mu.Lock()
	defer ac.mu.Unlock()

	// Acquire single writer lock for publication
	if err := ac.controller.AcquireWriter("checkpoint-publisher"); err != nil {
		return fmt.Errorf("failed to acquire writer lock: %w", err)
	}
	defer ac.controller.ReleaseWriter("checkpoint-publisher")

	// Create the commit with coherent state/task data
	commitMessage := ac.createCommitMessage(checkpointData)

	// Stage all relevant files
	if err := ac.stageCheckpointFiles(); err != nil {
		return fmt.Errorf("failed to stage checkpoint files: %w", err)
	}

	// Create the commit
	if err := ac.createGitCommit(commitMessage); err != nil {
		return fmt.Errorf("failed to create git commit: %w", err)
	}

	// Get the local SHA
	localSHA, err := ac.getCurrentGitSHA()
	if err != nil {
		return fmt.Errorf("failed to get local git SHA: %w", err)
	}

	// Push to remote (no force)
	if err := ac.pushToRemote(); err != nil {
		return fmt.Errorf("failed to push to remote: %w", err)
	}

	// Verify remote SHA
	remoteSHA, err := ac.getRemoteGitSHA()
	if err != nil {
		return fmt.Errorf("failed to get remote git SHA: %w", err)
	}

	if localSHA != remoteSHA {
		return fmt.Errorf("local SHA %s does not match remote SHA %s", localSHA, remoteSHA)
	}

	// Update checkpoint data with SHAs
	checkpointData.GitSHA = localSHA
	checkpointData.RemoteSHA = remoteSHA

	// Mark as published in deduplicator
	checkpointHash := ac.calculateCheckpointHashFromData(checkpointData)
	ac.progressDeduper.MarkPublished(checkpointHash)

	// Store in published checkpoints map
	ac.publishedCheckpoints[checkpointData.CheckpointNumber] = localSHA
	ac.lastPublishedSHA = localSHA

	return nil
}

// VerifyRemoteSHA verifies that the remote SHA matches the expected value.
func (ac *AtomicCheckpoint) VerifyRemoteSHA(expectedSHA string) error {
	remoteSHA, err := ac.getRemoteGitSHA()
	if err != nil {
		return fmt.Errorf("failed to get remote git SHA: %w", err)
	}

	if remoteSHA != expectedSHA {
		return fmt.Errorf("remote SHA mismatch: expected %s, got %s", expectedSHA, remoteSHA)
	}

	return nil
}

// RecoverFromCrash attempts to recover from a crash scenario.
func (ac *AtomicCheckpoint) RecoverFromCrash() error {
	ac.mu.Lock()
	defer ac.mu.Unlock()

	// Log recovery attempt
	recoveryEntry := RecoveryEntry{
		Timestamp:  time.Now(),
		Checkpoint: ac.controller.State().Checkpoint,
		Action:     "crash_recovery",
	}

	// Check if we can recover
	if len(ac.crashRecovery.recoveryLog) >= ac.crashRecovery.maxRecoveryAttempts {
		recoveryEntry.Success = false
		recoveryEntry.Error = "maximum recovery attempts exceeded"
		ac.crashRecovery.recoveryLog = append(ac.crashRecovery.recoveryLog, recoveryEntry)
		return fmt.Errorf("maximum recovery attempts (%d) exceeded", ac.crashRecovery.maxRecoveryAttempts)
	}

	// Attempt to recover by checking git state
	err := ac.attemptGitRecovery()

	recoveryEntry.Success = err == nil
	if err != nil {
		recoveryEntry.Error = err.Error()
	}

	ac.crashRecovery.recoveryLog = append(ac.crashRecovery.recoveryLog, recoveryEntry)

	return err
}

// GetRecoveryLog returns the crash recovery log.
func (ac *AtomicCheckpoint) GetRecoveryLog() []RecoveryEntry {
	ac.mu.Lock()
	defer ac.mu.Unlock()

	logCopy := make([]RecoveryEntry, len(ac.crashRecovery.recoveryLog))
	copy(logCopy, ac.crashRecovery.recoveryLog)
	return logCopy
}

// IsDuplicate checks if a checkpoint has already been published.
func (ac *AtomicCheckpoint) IsDuplicate(checkpointNumber int) bool {
	ac.mu.Lock()
	defer ac.mu.Unlock()

	_, exists := ac.publishedCheckpoints[checkpointNumber]
	return exists
}

// GetPublishedCheckpoints returns the map of published checkpoints to SHAs.
func (ac *AtomicCheckpoint) GetPublishedCheckpoints() map[int]string {
	ac.mu.Lock()
	defer ac.mu.Unlock()

	copyMap := make(map[int]string)
	for k, v := range ac.publishedCheckpoints {
		copyMap[k] = v
	}
	return copyMap
}

// Helper methods

func (ac *AtomicCheckpoint) calculateCheckpointHash(checkpointNumber int, taskID, taskStatus, taskDescription, nextAction string) string {
	data := fmt.Sprintf("%d|%s|%s|%s|%s", checkpointNumber, taskID, taskStatus, taskDescription, nextAction)
	hash := sha256.Sum256([]byte(data))
	return hex.EncodeToString(hash[:])
}

func (ac *AtomicCheckpoint) calculateCheckpointHashFromData(data *CheckpointData) string {
	jsonData, err := json.Marshal(data)
	if err != nil {
		// Fallback to simple hash if JSON marshaling fails
		fallback := fmt.Sprintf("%d|%s|%s", data.CheckpointNumber, data.Task.ID, data.Task.Status)
		hash := sha256.Sum256([]byte(fallback))
		return hex.EncodeToString(hash[:])
	}

	hash := sha256.Sum256(jsonData)
	return hex.EncodeToString(hash[:])
}

func (ac *AtomicCheckpoint) createCommitMessage(data *CheckpointData) string {
	nextAction := ""
	if data.Metadata != nil {
		if na, ok := data.Metadata["next_action"].(string); ok {
			nextAction = na
		}
	}
	return fmt.Sprintf("CP%d: Atomic checkpoint - %s\n\nTask: %s (%s)\nState: %s\nAuthority: %s\nNext: %s",
		data.CheckpointNumber,
		data.Timestamp.Format("2006-01-02 15:04:05"),
		data.Task.ID,
		data.Task.Status,
		data.State.State.String(),
		data.State.Authority.String(),
		nextAction)
}

func (ac *AtomicCheckpoint) stageCheckpointFiles() error {
	// Stage the relevant workflow files
	filesToStage := []string{
		"workflow/v3/state.md",
		"workflow/v3/tasks/",
	}

	for _, file := range filesToStage {
		cmd := ac.gitCommand("git", "add", file)
		if err := cmd.Run(); err != nil {
			return fmt.Errorf("failed to stage %s: %w", file, err)
		}
	}

	return nil
}

func (ac *AtomicCheckpoint) createGitCommit(message string) error {
	cmd := ac.gitCommand("git", "commit", "-m", message)
	if err := cmd.Run(); err != nil {
		return fmt.Errorf("failed to create git commit: %w", err)
	}

	return nil
}

func (ac *AtomicCheckpoint) getCurrentGitSHA() (string, error) {
	cmd := ac.gitCommand("git", "rev-parse", "HEAD")
	output, err := cmd.Output()
	if err != nil {
		return "", fmt.Errorf("failed to get current git SHA: %w", err)
	}

	return strings.TrimSpace(string(output)), nil
}

func (ac *AtomicCheckpoint) pushToRemote() error {
	cmd := ac.gitCommand("git", "push", "origin", "v3-preparation")
	if err := cmd.Run(); err != nil {
		return fmt.Errorf("failed to push to remote: %w", err)
	}

	return nil
}

func (ac *AtomicCheckpoint) getRemoteGitSHA() (string, error) {
	cmd := ac.gitCommand("git", "ls-remote", "origin", "v3-preparation")
	output, err := cmd.Output()
	if err != nil {
		return "", fmt.Errorf("failed to get remote git SHA: %w", err)
	}

	lines := strings.Split(strings.TrimSpace(string(output)), "\n")
	if len(lines) == 0 || lines[0] == "" {
		return "", fmt.Errorf("no remote SHA found")
	}

	fields := strings.Fields(lines[0])
	if len(fields) < 1 {
		return "", fmt.Errorf("invalid remote SHA format")
	}

	return fields[0], nil
}

func (ac *AtomicCheckpoint) attemptGitRecovery() error {
	// Check git status for any issues
	cmd := ac.gitCommand("git", "status", "--porcelain")
	output, err := cmd.Output()
	if err != nil {
		return fmt.Errorf("failed to check git status: %w", err)
	}

	// If there are uncommitted changes, we might need to handle them
	statusLines := strings.Split(strings.TrimSpace(string(output)), "\n")
	if len(statusLines) > 0 && statusLines[0] != "" {
		// For now, we'll just log this as a potential issue
		// In a real implementation, you might want to stash or handle these changes
		return fmt.Errorf("uncommitted changes detected: %s", strings.Join(statusLines, "; "))
	}

	return nil
}

// ProgressDeduplicator methods

func (pd *ProgressDeduplicator) IsDuplicate(hash string) bool {
	pd.mu.Lock()
	defer pd.mu.Unlock()

	return pd.publishedHashes[hash]
}

func (pd *ProgressDeduplicator) MarkPublished(hash string) {
	pd.mu.Lock()
	defer pd.mu.Unlock()

	pd.publishedHashes[hash] = true
}

func (pd *ProgressDeduplicator) GetLastCheckpoint() int {
	pd.mu.Lock()
	defer pd.mu.Unlock()

	return pd.lastCheckpoint
}

func (pd *ProgressDeduplicator) SetLastCheckpoint(checkpoint int) {
	pd.mu.Lock()
	defer pd.mu.Unlock()

	pd.lastCheckpoint = checkpoint
}
