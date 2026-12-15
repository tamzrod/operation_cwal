package v3

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"sort"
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

	// Manifest is the explicit publication manifest (MT07) gating this
	// publication. When attached, publication stages only manifest paths,
	// blocks on unrelated staged files and compares actual commit paths and
	// contents against the manifest before pushing. Nil keeps the legacy
	// directory-scoped staging behavior for non-production callers.
	Manifest *PublicationManifest `json:"manifest,omitempty"`

	// Publication is the persisted publication and consumption identity (MT08)
	// carried by this checkpoint: parent, local commit, trusted remote, manifest
	// fingerprint and the consumed action. It is attached after a verified
	// publication so the checkpoint data carries the same identity that is
	// reconciled on restart. Nil until publication succeeds.
	Publication *PublicationIdentityRecord `json:"publication,omitempty"`
}

// PublicationManifest is the explicit publication manifest (MT07): the exact
// set of repository-relative paths and their expected content fingerprints a
// checkpoint publication commit must contain. It covers the MT06 successor —
// implementation paths plus the new state, task record and checkpoint record.
// Publication compares actual commit paths and contents against it: unrelated
// staged files, missing records or omitted implementations block publication,
// and foreign changes outside the manifest are never staged, reset or
// discarded.
type PublicationManifest struct {
	// CheckpointNumber is the successor checkpoint the manifest publishes.
	CheckpointNumber int `json:"checkpoint_number"`

	// TaskID is the CURRENT task identity carried by the successor.
	TaskID string `json:"task_id"`

	// Paths is the sorted set of required repository-relative paths.
	Paths []string `json:"paths"`

	// Fingerprints maps each path to the SHA-256 hash of its expected content.
	Fingerprints map[string]string `json:"fingerprints"`
}

// Manifest path conventions for V3 governance records.
const (
	// ManifestStatePath is the authoritative state record path.
	ManifestStatePath = "workflow/v3/state.md"

	manifestTaskDir       = "workflow/v3/tasks"
	manifestCheckpointDir = "workflow/v3/checkpoints"

	// emptyTreeSHA is the well-known empty tree object, used to inspect the
	// staged index when HEAD is unborn.
	emptyTreeSHA = "4b825dc642cb6eb9a060e54bf8d69288fbee4904"
)

// BuildPublicationManifest constructs the explicit publication manifest for a
// checkpoint successor (MT07). It fails closed on incomplete identity: a
// non-positive checkpoint, missing CURRENT task or empty implementation set is
// an error, never a default. Every required path — state, task record, new
// checkpoint record and each implementation path — must exist in the worktree
// at root; a missing record blocks publication instead of being silently
// omitted. Fingerprints are SHA-256 hashes of the current worktree content.
func BuildPublicationManifest(root string, checkpointNumber int, taskID string, implementationPaths []string) (*PublicationManifest, error) {
	if strings.TrimSpace(root) == "" {
		return nil, fmt.Errorf("publication manifest requires a resolved repository root")
	}
	if checkpointNumber <= 0 {
		return nil, fmt.Errorf("publication manifest requires a positive checkpoint number; default substitution rejected")
	}
	taskID = strings.TrimSpace(taskID)
	if taskID == "" {
		return nil, fmt.Errorf("publication manifest requires a CURRENT task identity")
	}

	required := []string{
		ManifestStatePath,
		manifestTaskDir + "/" + taskID + ".md",
		fmt.Sprintf("%s/CP%d.md", manifestCheckpointDir, checkpointNumber),
	}
	if len(implementationPaths) == 0 {
		return nil, fmt.Errorf("omitted implementation blocks publication: manifest requires at least one implementation path")
	}
	for _, p := range implementationPaths {
		p = strings.TrimSpace(filepath.ToSlash(p))
		if p == "" {
			return nil, fmt.Errorf("omitted implementation blocks publication: empty implementation path in manifest request")
		}
		required = append(required, p)
	}

	manifest := &PublicationManifest{
		CheckpointNumber: checkpointNumber,
		TaskID:           taskID,
		Fingerprints:     make(map[string]string),
	}
	seen := make(map[string]bool)
	for _, p := range required {
		if seen[p] {
			continue
		}
		seen[p] = true
		content, err := os.ReadFile(filepath.Join(root, filepath.FromSlash(p)))
		if err != nil {
			if os.IsNotExist(err) {
				return nil, fmt.Errorf("missing required publication path %s: omitted records block publication", p)
			}
			return nil, fmt.Errorf("failed to read publication path %s: %w", p, err)
		}
		manifest.Fingerprints[p] = manifestContentSHA256(content)
	}

	manifest.Paths = make([]string, 0, len(seen))
	for p := range seen {
		manifest.Paths = append(manifest.Paths, p)
	}
	sort.Strings(manifest.Paths)
	return manifest, nil
}

// contains reports whether path is a required manifest path.
func (m *PublicationManifest) contains(path string) bool {
	for _, p := range m.Paths {
		if p == path {
			return true
		}
	}
	return false
}

// ValidateCommitAgainstManifest compares the actual commit paths and contents
// against the manifest (MT07). Every required manifest path must appear in the
// commit with exactly the fingerprinted content, and no path outside the
// manifest may be present: unrelated files in the commit block publication.
func (ac *AtomicCheckpoint) ValidateCommitAgainstManifest(commitSHA string, manifest *PublicationManifest) error {
	if manifest == nil {
		return fmt.Errorf("publication manifest is required for manifest validation")
	}
	commitSHA = strings.TrimSpace(commitSHA)
	if commitSHA == "" {
		return fmt.Errorf("empty commit SHA: cannot validate publication against manifest")
	}

	output, err := ac.gitCommand("git", "show", "--pretty=format:", "--name-only", commitSHA).Output()
	if err != nil {
		return fmt.Errorf("failed to inspect commit %s: %w", commitSHA, err)
	}

	committed := make(map[string]bool)
	for _, line := range strings.Split(string(output), "\n") {
		line = strings.TrimSpace(line)
		if line != "" {
			committed[line] = true
		}
	}

	var missing []string
	for _, p := range manifest.Paths {
		if !committed[p] {
			missing = append(missing, p)
		}
	}
	if len(missing) > 0 {
		return fmt.Errorf("commit %s omits required manifest path(s): %s", commitSHA, strings.Join(missing, ", "))
	}

	var extra []string
	for p := range committed {
		if !manifest.contains(p) {
			extra = append(extra, p)
		}
	}
	sort.Strings(extra)
	if len(extra) > 0 {
		return fmt.Errorf("commit %s contains unrelated path(s) outside the manifest: %s", commitSHA, strings.Join(extra, ", "))
	}

	for _, p := range manifest.Paths {
		blob, err := ac.gitCommand("git", "show", commitSHA+":"+p).Output()
		if err != nil {
			return fmt.Errorf("failed to read committed content for %s: %w", p, err)
		}
		expected := manifest.Fingerprints[p]
		actual := manifestContentSHA256(blob)
		if actual != expected {
			return fmt.Errorf("committed content for %s does not match manifest fingerprint (expected %s, got %s)", p, expected, actual)
		}
	}

	return nil
}

// validateNoUnrelatedStaged blocks publication when the index already carries
// staged files outside the manifest. Foreign changes are never unstaged, reset
// or discarded: publication is blocked and the index is left exactly as found.
func (ac *AtomicCheckpoint) validateNoUnrelatedStaged(manifest *PublicationManifest) error {
	staged, err := ac.stagedPaths()
	if err != nil {
		return err
	}

	var unrelated []string
	for _, p := range staged {
		if !manifest.contains(p) {
			unrelated = append(unrelated, p)
		}
	}
	sort.Strings(unrelated)
	if len(unrelated) > 0 {
		return fmt.Errorf("unrelated staged file(s) block publication: %s", strings.Join(unrelated, ", "))
	}
	return nil
}

// validateStagedIndexAgainstManifest verifies the staged index after manifest
// staging: no unrelated path may be staged and every required manifest path
// must be present. Foreign changes are never unstaged, reset or discarded.
func (ac *AtomicCheckpoint) validateStagedIndexAgainstManifest(manifest *PublicationManifest) error {
	if err := ac.validateNoUnrelatedStaged(manifest); err != nil {
		return err
	}

	staged, err := ac.stagedPaths()
	if err != nil {
		return err
	}

	var missing []string
	for _, p := range manifest.Paths {
		found := false
		for _, s := range staged {
			if s == p {
				found = true
				break
			}
		}
		if !found {
			missing = append(missing, p)
		}
	}
	if len(missing) > 0 {
		return fmt.Errorf("staged index omits required manifest path(s): %s", strings.Join(missing, ", "))
	}

	return nil
}

// stagedPaths returns the repository-relative paths currently staged in the
// index, resolved from the anchored repository root. An unborn HEAD is handled
// by comparing the index against the empty tree.
func (ac *AtomicCheckpoint) stagedPaths() ([]string, error) {
	args := []string{"diff", "--cached", "--name-only"}
	if err := ac.gitCommand("git", "rev-parse", "--verify", "--quiet", "HEAD").Run(); err != nil {
		args = append(args, emptyTreeSHA)
	}
	output, err := ac.gitCommand("git", args...).Output()
	if err != nil {
		return nil, fmt.Errorf("failed to inspect staged index: %w", err)
	}

	var paths []string
	for _, line := range strings.Split(string(output), "\n") {
		line = strings.TrimSpace(line)
		if line != "" {
			paths = append(paths, line)
		}
	}
	return paths, nil
}

// stageManifestFiles stages exactly the manifest paths — never whole
// directories — so unrelated records cannot be swept into the publication.
func (ac *AtomicCheckpoint) stageManifestFiles(manifest *PublicationManifest) error {
	args := make([]string, 0, len(manifest.Paths)+2)
	args = append(args, "add", "--")
	args = append(args, manifest.Paths...)
	out, err := ac.gitCommand("git", args...).CombinedOutput()
	if err != nil {
		return fmt.Errorf("failed to stage manifest paths: %w: %s", err, strings.TrimSpace(string(out)))
	}
	return nil
}

// verifyManifestPathsClean asserts a clean exit for the publication: every
// manifest path is fully committed with no residual staged or unstaged change.
func (ac *AtomicCheckpoint) verifyManifestPathsClean(manifest *PublicationManifest) error {
	args := make([]string, 0, len(manifest.Paths)+3)
	args = append(args, "status", "--porcelain", "--")
	args = append(args, manifest.Paths...)
	output, err := ac.gitCommand("git", args...).Output()
	if err != nil {
		return fmt.Errorf("failed to verify clean publication state: %w", err)
	}
	if strings.TrimSpace(string(output)) != "" {
		return fmt.Errorf("manifest paths are not clean after publication: %s", strings.TrimSpace(string(output)))
	}
	return nil
}

// manifestContentSHA256 returns the lowercase hex SHA-256 fingerprint of data.
func manifestContentSHA256(data []byte) string {
	sum := sha256.Sum256(data)
	return hex.EncodeToString(sum[:])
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

	// MT07: when an explicit publication manifest is attached, the commit is
	// gated on it end to end. Unrelated staged files block before any commit
	// and foreign changes are left untouched; only manifest paths are staged;
	// the actual commit paths and contents are compared against the manifest
	// and a clean exit is required before anything is pushed.
	manifest := checkpointData.Manifest
	if manifest != nil {
		if err := ac.validateNoUnrelatedStaged(manifest); err != nil {
			return err
		}
		if err := ac.stageManifestFiles(manifest); err != nil {
			return fmt.Errorf("failed to stage manifest files: %w", err)
		}
		if err := ac.validateStagedIndexAgainstManifest(manifest); err != nil {
			return err
		}
	} else if err := ac.stageCheckpointFiles(); err != nil {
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

	// MT07: validate the actual commit against the manifest and require a
	// clean exit for the manifest paths before any push. A mismatch blocks
	// publication; the local commit is preserved for reconciliation, never
	// discarded or force-pushed over.
	if manifest != nil {
		if err := ac.ValidateCommitAgainstManifest(localSHA, manifest); err != nil {
			return fmt.Errorf("publication blocked by manifest validation: %w", err)
		}
		if err := ac.verifyManifestPathsClean(manifest); err != nil {
			return fmt.Errorf("publication did not exit clean: %w", err)
		}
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
