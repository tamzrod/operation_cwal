package v3

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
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

	// pubRemote and pubBranch name the trusted publication target: the remote
	// and branch that pushPinnedCommit and getRemoteGitSHA address. The target
	// is explicit configuration supplied by the caller (V3-P002-M02); it is
	// never a hardcoded identity. Without a valid configured target,
	// publication fails closed before any Git push or remote ref lookup.
	targetMu  sync.RWMutex
	pubRemote string
	pubBranch string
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
	// publication. Publication requires it on every path (MT19/S3-03): a nil
	// or empty manifest is rejected before any mutation. With an attached
	// manifest, publication stages only manifest paths, blocks on unrelated
	// staged or unstaged files, verifies the coherent successor preparation on
	// disk and compares actual commit paths and contents against the manifest
	// before pushing.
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

// SealPublicationManifest constructs the publication manifest from expected
// content sealed before any workflow write (U14). Unlike BuildPublicationManifest
// it never reads the worktree: every fingerprint is the SHA-256 of the exact
// expected bytes supplied by the caller — the rendered successor records joined
// with the frozen captured implementation blobs. Publication then compares
// actual staged and committed content against these sealed fingerprints, so a
// mutation after sealing can never replace an expected input. It fails closed
// on a non-positive checkpoint (default substitution rejected), a missing task
// identity or empty expected content.
func SealPublicationManifest(checkpointNumber int, taskID string, expected map[string][]byte) (*PublicationManifest, error) {
	if checkpointNumber <= 0 {
		return nil, fmt.Errorf("sealed publication manifest requires a positive checkpoint number; default substitution rejected")
	}
	taskID = strings.TrimSpace(taskID)
	if taskID == "" {
		return nil, fmt.Errorf("sealed publication manifest requires a CURRENT task identity")
	}
	if len(expected) == 0 {
		return nil, fmt.Errorf("sealed publication manifest requires expected content for every required path")
	}

	manifest := &PublicationManifest{
		CheckpointNumber: checkpointNumber,
		TaskID:           taskID,
		Fingerprints:     make(map[string]string, len(expected)),
	}
	for p, content := range expected {
		p = strings.TrimSpace(filepath.ToSlash(p))
		if p == "" {
			return nil, fmt.Errorf("sealed publication manifest requires non-empty repository-relative paths")
		}
		manifest.Fingerprints[p] = manifestContentSHA256(content)
	}

	manifest.Paths = make([]string, 0, len(manifest.Fingerprints))
	for p := range manifest.Fingerprints {
		manifest.Paths = append(manifest.Paths, p)
	}
	sort.Strings(manifest.Paths)
	return manifest, nil
}

// ValidateSuccessorPreparation verifies that the coherent successor records are
// actually prepared on disk before publication (MT19/S3-06): the state record
// names the successor CURRENT task, the previous task record is completed and
// the new checkpoint record exists with content. Every check reads the worktree
// at root, so an externally supplied in-memory manifest can never hide missing
// or stale successor preparation.
func ValidateSuccessorPreparation(root string, manifest *PublicationManifest) error {
	if strings.TrimSpace(root) == "" {
		return fmt.Errorf("successor preparation validation requires a resolved repository root")
	}
	if manifest == nil {
		return fmt.Errorf("successor preparation validation requires an explicit publication manifest")
	}
	taskID := strings.TrimSpace(manifest.TaskID)
	if taskID == "" {
		return fmt.Errorf("successor preparation validation requires a CURRENT task identity")
	}

	stateContent, err := os.ReadFile(filepath.Join(root, filepath.FromSlash(ManifestStatePath)))
	if err != nil {
		return fmt.Errorf("successor preparation incoherent: state record unreadable: %w", err)
	}
	currentTask := extractStateCurrentTask(string(stateContent))
	if currentTask == "" {
		return fmt.Errorf("successor preparation incoherent: state record does not name a CURRENT task")
	}
	if currentTask != taskID {
		// The state advanced CURRENT to the successor (the MT14 convention):
		// the successor must be materialized as an actionable task record, so
		// externally missing successor preparation cannot hide behind the
		// manifest.
		succPath := manifestTaskDir + "/" + currentTask + ".md"
		succContent, err := os.ReadFile(filepath.Join(root, filepath.FromSlash(succPath)))
		if err != nil {
			return fmt.Errorf("successor preparation incoherent: state CURRENT task %q has no task record", currentTask)
		}
		if !taskRecordActionable(string(succContent)) {
			return fmt.Errorf("successor preparation incoherent: state CURRENT task %q is not actionable", currentTask)
		}
	}

	taskPath := manifestTaskDir + "/" + taskID + ".md"
	taskContent, err := os.ReadFile(filepath.Join(root, filepath.FromSlash(taskPath)))
	if err != nil {
		return fmt.Errorf("successor preparation incoherent: previous task record unreadable: %w", err)
	}
	if !taskRecordCompleted(string(taskContent)) {
		return fmt.Errorf("successor preparation incoherent: previous task record %s is not completed", taskPath)
	}

	checkpointPath := fmt.Sprintf("%s/CP%d.md", manifestCheckpointDir, manifest.CheckpointNumber)
	checkpointContent, err := os.ReadFile(filepath.Join(root, filepath.FromSlash(checkpointPath)))
	if err != nil {
		return fmt.Errorf("successor preparation incoherent: checkpoint record unreadable: %w", err)
	}
	if strings.TrimSpace(string(checkpointContent)) == "" {
		return fmt.Errorf("successor preparation incoherent: checkpoint record %s is empty", checkpointPath)
	}
	return nil
}

// extractStateCurrentTask returns the task identity named as CURRENT by the
// state record content. The ## CURRENT section takes precedence; a "Task:"
// line outside any section is the fallback for compact state records. An empty
// result means the state names no CURRENT task.
func extractStateCurrentTask(content string) string {
	inCurrent := false
	fallback := ""
	for _, line := range strings.Split(content, "\n") {
		trimmed := strings.TrimSpace(line)
		if strings.HasPrefix(trimmed, "## ") {
			inCurrent = trimmed == "## CURRENT"
			continue
		}
		if !strings.HasPrefix(trimmed, "Task:") {
			continue
		}
		value := strings.TrimSpace(strings.TrimPrefix(trimmed, "Task:"))
		if inCurrent && value != "" {
			return value
		}
		if fallback == "" {
			fallback = value
		}
	}
	return fallback
}

// taskRecordActionable reports whether the task record declares an actionable
// status (PROMOTED, IN_PROGRESS or READY). A completed, blocked or deferred
// record is not an actionable successor CURRENT.
func taskRecordActionable(content string) bool {
	for _, line := range strings.Split(content, "\n") {
		trimmed := strings.TrimSpace(line)
		if !strings.HasPrefix(trimmed, "Status:") {
			continue
		}
		value := strings.ToUpper(strings.TrimSpace(strings.TrimPrefix(trimmed, "Status:")))
		switch value {
		case "PROMOTED", "IN_PROGRESS", "READY":
			return true
		}
	}
	return false
}

// taskRecordCompleted reports whether the task record declares completion via
// an explicit Status: COMPLETE line. An absent or non-complete status is not a
// completed previous record.
func taskRecordCompleted(content string) bool {
	for _, line := range strings.Split(content, "\n") {
		trimmed := strings.TrimSpace(line)
		if !strings.HasPrefix(trimmed, "Status:") {
			continue
		}
		value := strings.TrimSpace(strings.TrimPrefix(trimmed, "Status:"))
		if strings.EqualFold(value, "COMPLETE") {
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

// validateNoUnrelatedUnstaged blocks publication when a tracked file outside
// the manifest carries an unstaged change (MT19/S3-02): the published scope is
// exactly the authorized pre-verified work, so unrelated worktree drift blocks
// before any commit. Foreign changes are never reset, stashed or discarded —
// publication is blocked and the worktree is left exactly as found. Untracked
// files are neither staged nor committed by publication and stay untouched.
func (ac *AtomicCheckpoint) validateNoUnrelatedUnstaged(manifest *PublicationManifest) error {
	output, err := ac.gitCommand("git", "status", "--porcelain").Output()
	if err != nil {
		return fmt.Errorf("failed to inspect worktree for unstaged drift: %w", err)
	}

	var unrelated []string
	for _, line := range strings.Split(string(output), "\n") {
		if len(line) < 4 || strings.TrimSpace(line) == "" {
			continue
		}
		xy := line[:2]
		if xy == "??" {
			continue
		}
		entry := line[3:]
		if i := strings.Index(entry, " -> "); i >= 0 {
			entry = entry[:i]
		}
		entry = strings.TrimSpace(entry)
		if entry == "" || manifest.contains(entry) {
			continue
		}
		if xy[1] != ' ' {
			unrelated = append(unrelated, entry)
		}
	}
	sort.Strings(unrelated)
	if len(unrelated) > 0 {
		return fmt.Errorf("unrelated unstaged file(s) block publication: %s", strings.Join(unrelated, ", "))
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

// SetPublicationTarget configures the trusted publication target (V3-P002-M02):
// the remote name and branch that pushPinnedCommit and getRemoteGitSHA address.
// The configuration is validated and fails closed on anything malformed. No
// hardcoded publication identity remains: without a valid target, publication
// refuses to run instead of addressing a built-in ref.
func (ac *AtomicCheckpoint) SetPublicationTarget(remote, branch string) error {
	if err := validPublicationTarget(remote, branch); err != nil {
		return err
	}
	ac.targetMu.Lock()
	defer ac.targetMu.Unlock()
	if ac.pubRemote != "" && (ac.pubRemote != remote || ac.pubBranch != branch) {
		return fmt.Errorf("publication target already pinned")
	}
	ac.pubRemote = remote
	ac.pubBranch = branch
	return nil
}

// publicationTarget returns the configured trusted publication target. It
// fails closed when no valid target has been configured.
func (ac *AtomicCheckpoint) publicationTarget() (string, string, error) {
	ac.targetMu.RLock()
	defer ac.targetMu.RUnlock()
	if ac.pubRemote == "" {
		return "", "", fmt.Errorf("publication target not configured")
	}
	return ac.pubRemote, ac.pubBranch, nil
}

// validPublicationTarget validates the remote name and branch used to derive
// the trusted refs/heads/<branch> publication ref. The target must be
// explicit, free of whitespace, not flag-like (no leading "-") and the branch
// must be a branch name rather than an already-formed ref.
func validPublicationTarget(remote, branch string) error {
	if !regexp.MustCompile(`^[A-Za-z0-9_][A-Za-z0-9_.-]*$`).MatchString(remote) || strings.Contains(remote, "..") {
		return fmt.Errorf("invalid publication remote %q", remote)
	}
	if branch == "" || strings.HasPrefix(branch, "-") || strings.HasPrefix(branch, "refs/") || exec.Command("git", "check-ref-format", "refs/heads/"+branch).Run() != nil {
		return fmt.Errorf("invalid publication branch %q", branch)
	}
	return nil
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
// MT19: every publisher path requires an explicit, non-empty publication
// manifest covering the successor records; the coherent successor preparation
// is verified on disk before any mutation and unrelated staged or unstaged
// files block publication while foreign changes stay untouched.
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

	// MT07/MT19: every publisher path requires an explicit manifest. A nil or
	// empty manifest is rejected before any mutation (MT19/S3-03): the legacy
	// directory-scoped staging fallback is removed, so attached-manifest
	// protections enforce scope for all callers. The coherent successor
	// preparation is verified on disk (MT19/S3-06), unrelated staged and
	// unstaged files block before any commit while foreign changes are left
	// untouched (MT19/S3-02), only manifest paths are staged, the actual commit
	// paths and contents are compared against the manifest and a clean exit is
	// required before anything is pushed.
	manifest := checkpointData.Manifest
	if manifest == nil {
		return fmt.Errorf("explicit publication manifest required: nil manifest cannot publish")
	}
	if len(manifest.Paths) == 0 || len(manifest.Fingerprints) == 0 {
		return fmt.Errorf("empty publication manifest: paths and fingerprints are required")
	}
	requiredRecords := []string{
		ManifestStatePath,
		manifestTaskDir + "/" + strings.TrimSpace(manifest.TaskID) + ".md",
		fmt.Sprintf("%s/CP%d.md", manifestCheckpointDir, manifest.CheckpointNumber),
	}
	for _, p := range requiredRecords {
		if !manifest.contains(p) {
			return fmt.Errorf("manifest omits required successor record %s: omitted records block publication", p)
		}
	}
	if err := ValidateSuccessorPreparation(ac.repoRoot, manifest); err != nil {
		return err
	}

	// U15: bind every publication to the same sealed expectation proof. A direct
	// advancing caller must supply a coherent publication identity (manifest
	// fingerprint + parent + transition identity) so scoped staging, the actual
	// committed parent and the committed tree are all validated against one
	// sealed expectation. Missing or mismatched proof fails closed before any
	// mutation.
	pub := checkpointData.Publication
	if pub == nil {
		return fmt.Errorf("sealed publication proof required: publication identity cannot be nil")
	}
	if strings.TrimSpace(pub.ParentSHA) == "" {
		return fmt.Errorf("sealed publication proof missing parent SHA")
	}
	if pub.ManifestFingerprint != manifest.Fingerprint() {
		return fmt.Errorf("sealed publication proof manifest fingerprint mismatch: record %s manifest %s", pub.ManifestFingerprint, manifest.Fingerprint())
	}
	if pub.CheckpointNumber != manifest.CheckpointNumber {
		return fmt.Errorf("sealed publication proof checkpoint mismatch: record CP%d manifest CP%d", pub.CheckpointNumber, manifest.CheckpointNumber)
	}
	if strings.TrimSpace(pub.TaskID) == "" || pub.TaskID != manifest.TaskID {
		return fmt.Errorf("sealed publication proof task mismatch: record %q manifest %q", pub.TaskID, manifest.TaskID)
	}
	headBefore, err := ac.getCurrentGitSHA()
	if err != nil {
		return fmt.Errorf("failed to read HEAD before publication: %w", err)
	}
	if headBefore != pub.ParentSHA {
		return fmt.Errorf("sealed publication proof parent mismatch: HEAD %s expected %s", headBefore, pub.ParentSHA)
	}
	if err := ac.validateNoUnrelatedStaged(manifest); err != nil {
		return err
	}
	if err := ac.validateNoUnrelatedUnstaged(manifest); err != nil {
		return err
	}

	// MT20/S3-04: persist the pending publication identity before the first
	// mutation. An interrupted publisher now leaves recoverable evidence at
	// every durability boundary instead of only after a completed publication.
	if checkpointData.Publication != nil {
		if err := PersistPublicationIdentity(ac.repoRoot, checkpointData.Publication); err != nil {
			return fmt.Errorf("failed to persist pending publication identity: %w", err)
		}
	}

	if err := ac.stageManifestFiles(manifest); err != nil {
		return fmt.Errorf("failed to stage manifest files: %w", err)
	}
	if err := ac.validateStagedIndexAgainstManifest(manifest); err != nil {
		return err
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

	// MT07/U15: validate the actual commit against the sealed expectation and
	// require a clean exit for the manifest paths before any push. A mismatch
	// blocks publication; the local commit is preserved for reconciliation,
	// never discarded or force-pushed over.
	if manifest != nil {
		if err := ac.ValidateCommitAgainstManifest(localSHA, manifest); err != nil {
			return fmt.Errorf("publication blocked by manifest validation: %w", err)
		}
		if err := ac.verifyManifestPathsClean(manifest); err != nil {
			return fmt.Errorf("publication did not exit clean: %w", err)
		}
	}
	// U15: validate actual committed parent and tree against the sealed
	// expectation. The parent must be the sealed parent SHA and the committed
	// tree must contain exactly the manifest paths (no extra/missing) with
	// content already proven to match the sealed fingerprints above.
	parentOut, err := ac.gitCommand("git", "rev-parse", localSHA+"^").Output()
	if err != nil {
		return fmt.Errorf("failed to resolve committed parent for %s: %w", localSHA, err)
	}
	actualParent := strings.TrimSpace(string(parentOut))
	if actualParent != pub.ParentSHA {
		return fmt.Errorf("publication blocked: committed parent %s does not match sealed parent %s", actualParent, pub.ParentSHA)
	}
	treeOut, err := ac.gitCommand("git", "rev-parse", localSHA+"^{tree}").Output()
	if err != nil {
		return fmt.Errorf("failed to resolve committed tree for %s: %w", localSHA, err)
	}
	if strings.TrimSpace(string(treeOut)) == "" {
		return fmt.Errorf("publication blocked: committed tree for %s is empty", localSHA)
	}
	// Tree content equivalence is enforced by ValidateCommitAgainstManifest
	// (exact path set + per-path sealed fingerprint match). The sealed manifest
	// fingerprint binds the full expected tree content. Reconfirm binding.
	if pub.ManifestFingerprint != manifest.Fingerprint() {
		return fmt.Errorf("publication blocked: sealed manifest fingerprint changed during publication")
	}

	// MT20/S3-04: advance the durable record to the committed boundary only
	// after the commit passed manifest validation, immediately before the
	// push. An interruption between commit and push then leaves a record whose
	// only proven pending work is the push itself; an unvalidated commit never
	// becomes resumable.
	if checkpointData.Publication != nil {
		checkpointData.Publication.Phase = PublicationPhaseCommitted
		checkpointData.Publication.LocalCommitSHA = localSHA
		if err := PersistPublicationIdentity(ac.repoRoot, checkpointData.Publication); err != nil {
			return fmt.Errorf("failed to persist committed publication identity: %w", err)
		}
	}

	// U16: push the pinned, validated commit object to the trusted branch (no
	// force). The refspec names localSHA exactly, so a moved HEAD or divergent
	// remote can never publish an unverified object; rejection blocks
	// publication before any PUBLISHED record.
	if err := ac.pushPinnedCommit(localSHA); err != nil {
		return fmt.Errorf("failed to push pinned publication commit: %w", err)
	}

	// Verify the exact remote ref carries the pinned commit (U16)
	remoteSHA, err := ac.getRemoteGitSHA()
	if err != nil {
		return fmt.Errorf("failed to get remote git SHA: %w", err)
	}

	if localSHA != remoteSHA {
		return fmt.Errorf("local SHA %s does not match remote SHA %s", localSHA, remoteSHA)
	}

	// MT20/S3-04: advance the durable record to the published boundary once
	// the trusted remote carries the verified commit. An interruption during
	// or after remote verification leaves a record that startup reconciliation
	// can reconcile from actual Git facts even if this write never lands.
	if checkpointData.Publication != nil {
		checkpointData.Publication.Phase = PublicationPhasePublished
		checkpointData.Publication.RemoteSHA = remoteSHA
		if err := PersistPublicationIdentity(ac.repoRoot, checkpointData.Publication); err != nil {
			return fmt.Errorf("failed to persist published publication identity: %w", err)
		}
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

// pushPinnedCommit pushes exactly the pinned commit object to the configured
// trusted target without force (U16). The refspec names the verified commit
// SHA, so publication can never transfer a moved or different object: a
// divergent remote rejects the push instead of overwriting it, and rejection
// blocks publication before any PUBLISHED record. The remote and branch are
// the configured publication target (V3-P002-M02); an unconfigured or
// malformed target fails closed before any Git invocation.
func (ac *AtomicCheckpoint) pushPinnedCommit(pinnedSHA string) error {
	if !validEvidenceHex(pinnedSHA) {
		return fmt.Errorf("pinned publication commit %q is blank or malformed", pinnedSHA)
	}
	remote, branch, err := ac.publicationTarget()
	if err != nil {
		return err
	}
	cmd := ac.gitCommand("git", "push", remote, pinnedSHA+":refs/heads/"+branch)
	if err := cmd.Run(); err != nil {
		return fmt.Errorf("failed to push pinned commit %s: %w", pinnedSHA, err)
	}

	return nil
}

// getRemoteGitSHA returns the exact trusted target branch ref SHA (U16). The
// remote and branch are the configured publication target (V3-P002-M02) and
// an unconfigured or malformed target fails closed. ls-remote output is parsed
// strictly: exactly one refs/heads/<branch> line with a well-formed SHA is
// required. A missing, ambiguous or malformed ref is an error, never a
// positional guess over unrelated matching refs.
func (ac *AtomicCheckpoint) getRemoteGitSHA() (string, error) {
	remote, branch, err := ac.publicationTarget()
	if err != nil {
		return "", err
	}
	cmd := ac.gitCommand("git", "ls-remote", remote, "refs/heads/"+branch)
	output, err := cmd.Output()
	if err != nil {
		return "", fmt.Errorf("failed to get remote git SHA: %w", err)
	}

	trustedRef := "refs/heads/" + branch
	var found string
	matches := 0
	for _, line := range strings.Split(string(output), "\n") {
		fields := strings.Fields(line)
		if len(fields) != 2 || fields[1] != trustedRef {
			continue
		}
		matches++
		found = fields[0]
	}
	switch matches {
	case 0:
		return "", fmt.Errorf("no remote SHA found for %s", trustedRef)
	case 1:
		if !validEvidenceHex(found) {
			return "", fmt.Errorf("invalid remote SHA format for %s: %q", trustedRef, found)
		}
		return found, nil
	default:
		return "", fmt.Errorf("ambiguous remote refs for %s: %d matches", trustedRef, matches)
	}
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
