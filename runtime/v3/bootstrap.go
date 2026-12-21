package v3

import (
	"context"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"strings"
	"time"
)

// BootstrapPacket represents the execution packet assembled by deterministic bootstrap.
type BootstrapPacket struct {
	Status            string                 `json:"status"`                    // "READY" or "BLOCKED"
	Reason            string                 `json:"reason,omitempty"`          // Precise blocker reason when BLOCKED
	Repository        string                 `json:"repository"`                // Repository identity
	Branch            string                 `json:"branch"`                    // Current branch
	Upstream          string                 `json:"upstream"`                  // Trusted upstream
	Checkpoint        int                    `json:"checkpoint"`                // Current checkpoint number
	CurrentTask       string                 `json:"current_task"`              // Authorized objective
	NextTask          string                 `json:"next_task,omitempty"`       // Next authorized objective from queue
	PlanningAction    *PlanningActionRecord  `json:"planning_action,omitempty"` // Bounded planning action or explicit blocker persisted on selection exhaustion (MT04)
	Authority         string                 `json:"authority"`                 // Authority level
	ContextPayload    map[string]interface{} `json:"context_payload"`           // Bounded context references
	OperationalBudget BudgetInfo             `json:"operational_budget"`        // Separately accounted operational budget
	ProjectBudget     BudgetInfo             `json:"project_budget"`            // Separately accounted project budget
	PhysicalCapacity  CapacityInfo           `json:"physical_capacity"`         // Combined physical capacity constraints
	Freshness         time.Time              `json:"freshness"`                 // Packet generation timestamp
}

// BudgetInfo represents context budget information.
type BudgetInfo struct {
	TargetTokens  int    `json:"target_tokens"`
	WarningTokens int    `json:"warning_tokens"`
	CurrentUsage  int    `json:"current_usage"` // -1 if UNKNOWN
	Status        string `json:"status"`        // "WITHIN_BUDGET", "WARNING", "TRIPPED", "UNKNOWN"
}

// CapacityInfo represents physical capacity constraints.
type CapacityInfo struct {
	ModelLimit        int    `json:"model_limit"`        // Model/engine limit (uncertified when !Verified)
	GenerationReserve int    `json:"generation_reserve"` // Reserve for generation
	AvailableForUse   int    `json:"available_for_use"`  // Available after reserve; -1 when UNKNOWN
	Verified          bool   `json:"verified"`           // True only when measured against the actual engine
	Status            string `json:"status"`             // "VERIFIED" or "UNKNOWN"
}

// BootstrapConfig holds configuration for bootstrap execution.
type BootstrapConfig struct {
	PackageID         string
	Branch            string
	TrustedRepository string // Trusted owner/repository target (e.g. "tamzrod/operation_cwal"); required for initialization
	TrustedUpstream   string
	TargetTokens      int
	WarningTokens     int
	SessionID         string
	WriterID          string // Unique writer identity for attempt registration
	AttemptID         string // Unique attempt identity for this execution

	// RetainOwnership transfers the invocation lock acquired during
	// initialization to InitializationResult.Ownership on success (U06). The
	// caller must release it on every exit. Default false: Initialize
	// releases the lock on every exit itself.
	RetainOwnership bool
}

// bootstrapCommandRunner executes one command and returns stdout. Injecting it
// lets deterministic fixtures exercise the production bootstrap path without
// invoking Git or reading the host checkout.
type bootstrapCommandRunner interface {
	Run(name string, args ...string) ([]byte, error)
}

// execBootstrapCommandRunner is the production runner.
type execBootstrapCommandRunner struct{}

func (execBootstrapCommandRunner) Run(name string, args ...string) ([]byte, error) {
	return exec.Command(name, args...).Output()
}

// RunIn executes the command in dir, anchoring Git operations at the resolved
// repository root instead of the process working directory (MT10).
func (execBootstrapCommandRunner) RunIn(dir, name string, args ...string) ([]byte, error) {
	cmd := exec.Command(name, args...)
	cmd.Dir = dir
	return cmd.Output()
}

// Bootstrap performs deterministic bootstrap integration and assembles execution packet.
// This function resolves authorized execution state without intermediate LLM reasoning.
func Bootstrap(ctx context.Context, config *BootstrapConfig) (*BootstrapPacket, error) {
	return bootstrapWithRunner(ctx, config, execBootstrapCommandRunner{})
}

// bootstrapWithRunner is the production bootstrap path with its command source
// injected for deterministic fixtures.
func bootstrapWithRunner(ctx context.Context, config *BootstrapConfig, runner bootstrapCommandRunner) (*BootstrapPacket, error) {
	// Phase 0: Validate configuration before any Git or filesystem work. This
	// keeps a nil or incoherent config from panicking or silently distorting
	// the budget gate.
	if err := validateBootstrapConfig(config); err != nil {
		return &BootstrapPacket{
			Status: "BLOCKED",
			Reason: err.Error(),
		}, nil
	}

	packet := &BootstrapPacket{
		Freshness:      time.Now(),
		ContextPayload: make(map[string]interface{}),
	}

	// MT10: one consolidated initialization call resolves root, identity,
	// authority, writer, branch, tracking and cleanliness, fetches the trusted
	// upstream exactly once and fast-forwards only a clean strictly-behind
	// checkout. The packet consumes this same result; no duplicate Git or state
	// resolution happens here. Every negative control (dirty, wrong target/ref,
	// ahead, diverged, failed fetch, second writer, unknown authority) blocks
	// before execution without discard.
	// U06: bootstrap owns invocation ownership through validated packet
	// creation and durable registration, then releases on every exit. READY
	// is a snapshot; the lock never outlives this invocation.
	ownedConfig := *config
	ownedConfig.RetainOwnership = true
	initResult, err := Initialize(&ownedConfig, runner)
	if initResult != nil && initResult.Ownership != nil {
		defer func() { _ = initResult.Ownership.Release() }()
	}
	if err != nil {
		packet.Status = "BLOCKED"
		packet.Reason = err.Error()
		if completed, ok := err.(*completedCurrentError); ok {
			packet.PlanningAction = completed.action
		}
		return packet, nil
	}

	repoRoot := initResult.RepoRoot
	currentTask := initResult.Snapshot.CurrentTask

	packet.Repository = initResult.Repository
	packet.Branch = initResult.Branch
	packet.Upstream = initResult.Upstream
	packet.CurrentTask = currentTask
	packet.Authority = initResult.Snapshot.AuthorityRaw
	packet.Checkpoint = initResult.Snapshot.Checkpoint

	// Phase 5: Check context budget constraints (completed-request telemetry)
	budgetInfo, err := checkBootstrapBudget(ctx, config, packet.CurrentTask)
	if err != nil {
		// Budget check failed - log but don't block if telemetry is unavailable
		packet.ProjectBudget = BudgetInfo{
			TargetTokens:  config.TargetTokens,
			WarningTokens: config.WarningTokens,
			CurrentUsage:  -1,
			Status:        "UNKNOWN",
		}
	} else {
		packet.ProjectBudget = *budgetInfo
		if budgetInfo.Status == "TRIPPED" {
			packet.Status = "BLOCKED"
			packet.Reason = fmt.Sprintf("context budget exceeded: %d >= target %d",
				budgetInfo.CurrentUsage, budgetInfo.TargetTokens)
			return packet, nil
		}
	}

	// Phase 6: Set operational budget using separate context accounting. The
	// project budget must come from the configured thresholds; the package
	// defaults are only a fallback for fields the caller did not set.
	contextConfig := newBootstrapContextAccountingConfig(config)

	// Validate budgets are coherent before using them
	if err := ValidateBootstrapBudgets(contextConfig); err != nil {
		packet.Status = "BLOCKED"
		packet.Reason = fmt.Sprintf("invalid context accounting configuration: %v", err)
		return packet, nil
	}

	// Extract telemetry for context attribution
	operationalUsage, projectUsage := extractContextAttribution(ctx, config)

	accounting := EvaluateContextBudget(contextConfig, operationalUsage, projectUsage)
	packet.OperationalBudget = accounting.GetOperationalBudgetInfo(contextConfig)

	// Phase 7: Set physical capacity constraints using verified configuration
	packet.PhysicalCapacity = accounting.GetPhysicalCapacityInfo(contextConfig)

	packet.ContextPayload = initResult.ContextPayload

	// Phase 9: Integrate deterministic next-task selection from queued objectives.
	// This exposes the next authorized objective without interrupting CURRENT or
	// promoting a parallel task; selection is bounded and authority-gated.
	// Both bootstrap paths converge here: Bootstrap (production runner) and
	// bootstrapWithRunner (injected runner, including the CLI bootstrap mode).
	// Selection uses the MT03 EligibleTaskSelector against validated state and
	// concrete task records rather than roadmap-label selection. On exhaustion a
	// bounded planning action or explicit blocker is persisted in the .cwal
	// store anchored at the repository root and reloaded unchanged by fresh
	// processes while identity and exclusion evidence still match (MT04).
	nextTaskSelector := NewEligibleTaskSelector(repoRoot)
	objectives := initResult.QueuedObjectives
	nextTaskSelector.SetQueuedObjectives(objectives)

	// Build the package state for next-task selection from validated inputs:
	// the package identity was verified against state content, and authority
	// and CURRENT come from the same consolidated initialization result.
	tempState := NewPackageState(config.PackageID)
	tempState.Authority = initResult.Authority
	tempState.CurrentTask = currentTask
	tempState.Checkpoint = initResult.Snapshot.Checkpoint

	nextTask, planningAction, err := ResolveNextTaskAndPlanningAction(nextTaskSelector, tempState)
	if err != nil {
		// Selection or exhaustion persistence failed closed: a packet cannot
		// claim an executable next identity it could not validate.
		packet.Status = "BLOCKED"
		packet.Reason = fmt.Sprintf("next-task selection failed: %v", err)
		return packet, nil
	}
	packet.NextTask = nextTask
	packet.PlanningAction = planningAction

	// All checks passed - READY status
	packet.Status = "READY"
	packet.Reason = ""

	return packet, nil
}

// extractContextAttribution reports the operational and project usage for the
// deterministic bootstrap entry. MT13 instrumentation found that attributing
// completed-request telemetry here invoked the model/service boundary (opencode
// session export) on every READY packet, contradicting the documented contract
// that bootstrap performs no model-driven mechanical analysis. The bare-command
// lifecycle precedes any managed model session, so attribution is not possible
// at this entry: both categories are reported as explicit UNKNOWN (-1) without
// invoking the boundary. Session-based attribution remains available to the
// execution path through AnalyzeSessionForAttribution; reconnecting it to
// bootstrap would require an injectable, boundary-free seam and its own bounded
// microtask.
func extractContextAttribution(ctx context.Context, config *BootstrapConfig) (operationalUsage int, projectUsage int) {
	return UnknownUsage, UnknownUsage
}

// RepositoryInfo holds repository identity information.
type RepositoryInfo struct {
	Repository string
	Branch     string
}

// GitBootstrapStatus holds Git reconciliation state for bootstrap.
type GitBootstrapStatus struct {
	Dirty            bool
	Summary          string
	Diverged         bool
	DivergenceDetail string
}

// resolveRepositoryIdentity determines repository and branch from Git.
func resolveRepositoryIdentity(runner bootstrapCommandRunner) (*RepositoryInfo, error) {
	// Get remote URL
	output, err := runner.Run("git", "config", "--get", "remote.origin.url")
	if err != nil {
		return nil, fmt.Errorf("failed to get remote origin: %w", err)
	}

	repoURL := strings.TrimSpace(string(output))

	repoName, err := parseBootstrapRepositoryName(repoURL)
	if err != nil {
		return nil, err
	}

	// Get current branch
	output, err = runner.Run("git", "rev-parse", "--abbrev-ref", "HEAD")
	if err != nil {
		return nil, fmt.Errorf("failed to get current branch: %w", err)
	}

	branch := strings.TrimSpace(string(output))

	return &RepositoryInfo{
		Repository: repoName,
		Branch:     branch,
	}, nil
}

// parseBootstrapRepositoryName extracts owner/repository from a Git remote
// URL. It supports scheme URLs, scp-like SSH remotes, and plain paths; the old
// slash-splitting approach reported scp-like remotes with the host attached.
// Scheme URLs must carry exactly one owner/repository path: nested segments
// (for example subgroup layouts) do not identify a unique owner and are
// rejected as ambiguous instead of silently picking the last two segments.
func parseBootstrapRepositoryName(remoteURL string) (string, error) {
	raw := strings.TrimSpace(remoteURL)
	if raw == "" {
		return "", fmt.Errorf("remote URL is empty")
	}

	path := raw
	isSchemeURL := false
	if schemeIndex := strings.Index(path, "://"); schemeIndex >= 0 {
		// Strip scheme and authority, leaving the repository path.
		isSchemeURL = true
		path = path[schemeIndex+3:]
		if slashIndex := strings.Index(path, "/"); slashIndex >= 0 {
			path = path[slashIndex+1:]
		} else {
			path = ""
		}
	} else if colonIndex := strings.Index(path, ":"); colonIndex >= 0 {
		// scp-like SSH syntax: [user@]host:owner/repository.git
		path = path[colonIndex+1:]
	}

	path = strings.Trim(path, "/")
	path = strings.TrimSuffix(path, ".git")
	path = strings.Trim(path, "/")

	parts := strings.Split(path, "/")
	if isSchemeURL && len(parts) > 2 {
		return "", fmt.Errorf("ambiguous remote URL %s: nested path segments do not identify a unique owner/repository", remoteURL)
	}
	if len(parts) < 2 {
		return "", fmt.Errorf("unexpected remote URL format: %s", remoteURL)
	}

	owner := parts[len(parts)-2]
	name := parts[len(parts)-1]
	if owner == "" || name == "" {
		return "", fmt.Errorf("unexpected remote URL format: %s", remoteURL)
	}

	return owner + "/" + name, nil
}

// checkBootstrapGitStatus checks Git status for bootstrap validation. The
// upstream string must be the ref already resolved from the checkout; an empty
// value means local-only work and skips reconciliation. A failed or malformed
// comparison is an error, not evidence of a synchronized branch, so an
// unavailable repository cannot be reported as READY.
func checkBootstrapGitStatus(runner bootstrapCommandRunner, upstream string) (*GitBootstrapStatus, error) {
	status := &GitBootstrapStatus{}

	// Check for dirty working tree
	output, err := runner.Run("git", "status", "--short")
	if err != nil {
		return nil, fmt.Errorf("failed to check git status: %w", err)
	}

	gitStatusOutput := strings.TrimSpace(string(output))
	if gitStatusOutput != "" {
		status.Dirty = true
		status.Summary = gitStatusOutput
	}

	if upstream == "" {
		// No upstream configured - local-only work is valid.
		return status, nil
	}

	// Check reconciliation against the resolved upstream ref.
	output, err = runner.Run("git", "rev-list", "--left-right", "--count", upstream+"...HEAD")
	if err != nil {
		return nil, fmt.Errorf("failed to compare with upstream %q: %w", upstream, err)
	}

	counts := strings.Fields(string(output))
	if len(counts) != 2 {
		return nil, fmt.Errorf("unexpected reconciliation output for upstream %q: %q", upstream, strings.TrimSpace(string(output)))
	}

	behind := counts[0]
	ahead := counts[1]
	if ahead != "0" || behind != "0" {
		status.Diverged = true
		status.DivergenceDetail = fmt.Sprintf("ahead %s, behind %s", ahead, behind)
	}

	return status, nil
}

// resolveRepositoryRoot determines the repository root directory using Git.
// This ensures all subsequent path operations are relative to the repository root,
// not the current working directory.
func resolveRepositoryRoot(runner bootstrapCommandRunner) (string, error) {
	output, err := runner.Run("git", "rev-parse", "--show-toplevel")
	if err != nil {
		return "", fmt.Errorf("failed to resolve repository root: %w", err)
	}

	root := strings.TrimSpace(string(output))
	if root == "" {
		return "", fmt.Errorf("repository root is empty")
	}

	return root, nil
}

// readStateFile reads the state.md file content.
func readStateFile(runner bootstrapCommandRunner) (string, error) {
	output, err := runner.Run("cat", "workflow/v3/state.md")
	if err != nil {
		return "", fmt.Errorf("failed to read state file: %w", err)
	}
	return string(output), nil
}

// readStateFileFromRoot reads the state.md file content from the repository root.
func readStateFileFromRoot(runner bootstrapCommandRunner, repoRoot string) (string, error) {
	statePath := filepath.Join(repoRoot, "workflow", "v3", "state.md")
	output, err := runner.Run("cat", statePath)
	if err != nil {
		return "", fmt.Errorf("failed to read state file from %s: %w", statePath, err)
	}
	return string(output), nil
}

// extractBootstrapPackageID extracts the package identifier from state content.
func extractBootstrapPackageID(content string) string {
	for _, line := range strings.Split(content, "\n") {
		if strings.HasPrefix(line, "Package ID:") {
			parts := strings.SplitN(line, ":", 2)
			if len(parts) == 2 {
				return strings.TrimSpace(parts[1])
			}
		}
	}

	return ""
}

// validateBootstrapPackageID ensures state content belongs to the configured
// package. A missing state package ID is unresolved evidence and fails closed.
func validateBootstrapPackageID(config *BootstrapConfig, stateContent string) error {
	statePackageID := extractBootstrapPackageID(stateContent)
	if statePackageID == "" {
		return fmt.Errorf("no Package ID found in state")
	}
	if statePackageID != config.PackageID {
		return fmt.Errorf("unexpected state package ID %q: configured %q", statePackageID, config.PackageID)
	}

	return nil
}

// validateBootstrapTaskRecordOwnership requires authoritative package ownership
// for a task record (CURRENT, candidate, or dependency) before it is trusted.
// Missing, ambiguous, or foreign ownership fails closed (MT15/S2-01).
func validateBootstrapTaskRecordOwnership(repoRoot, taskID, packageID string) error {
	if !isValidTaskIdentifier(taskID) {
		return fmt.Errorf("invalid task identifier %q", taskID)
	}
	path := filepath.Join(repoRoot, "workflow", "v3", "tasks", taskID+".md")
	content, err := os.ReadFile(path)
	if err != nil {
		if os.IsNotExist(err) {
			// Missing record is handled by existing context/reference checks.
			return nil
		}
		return fmt.Errorf("failed to read task record %s: %w", taskID, err)
	}
	meta := parseTaskRecord(string(content))
	switch {
	case meta.packageAmbiguous:
		return fmt.Errorf("ambiguous package ownership for task record %s", taskID)
	case !meta.packageDeclared || strings.TrimSpace(meta.packageID) == "":
		return fmt.Errorf("missing package ownership for task record %s", taskID)
	case meta.packageID != packageID:
		return fmt.Errorf("foreign package ownership for task record %s: record=%q expected=%q", taskID, meta.packageID, packageID)
	}
	return nil
}

// extractBootstrapCurrentTask extracts CURRENT task ID from state content.
func extractBootstrapCurrentTask(content string) string {
	lines := strings.Split(content, "\n")
	inCurrentSection := false

	for _, line := range lines {
		if strings.Contains(line, "## CURRENT") {
			inCurrentSection = true
			continue
		}

		if inCurrentSection && strings.HasPrefix(line, "Task:") {
			parts := strings.SplitN(line, ":", 2)
			if len(parts) == 2 {
				return strings.TrimSpace(parts[1])
			}
		}

		if inCurrentSection && strings.HasPrefix(line, "##") {
			break
		}
	}

	return ""
}

// extractBootstrapAuthority extracts authority level from state content.
func extractBootstrapAuthority(content string) string {
	lines := strings.Split(content, "\n")

	for _, line := range lines {
		if strings.HasPrefix(line, "Execution:") {
			parts := strings.SplitN(line, ":", 2)
			if len(parts) == 2 {
				return strings.TrimSpace(parts[1])
			}
		}
	}

	return "UNKNOWN"
}

// extractBootstrapCheckpoint extracts checkpoint number from state content.
func extractBootstrapCheckpoint(content string) int {
	lines := strings.Split(content, "\n")

	for _, line := range lines {
		if strings.HasPrefix(line, "Checkpoint:") {
			parts := strings.SplitN(line, ":", 2)
			if len(parts) == 2 {
				var checkpoint int
				_, err := fmt.Sscanf(strings.TrimSpace(parts[1]), "%d", &checkpoint)
				if err == nil {
					return checkpoint
				}
			}
		}
	}

	return 0
}

// parseBootstrapAuthority converts authority string to Authority type.
func parseBootstrapAuthority(s string) Authority {
	switch strings.ToUpper(strings.TrimSpace(s)) {
	case "ARMED_AUTONOMOUS":
		return AuthorityArmedAutonomous
	case "OWNER_AUTHORIZED":
		return AuthorityOwnerAuthorized
	case "READ_ONLY":
		return AuthorityReadOnly
	case "NONE":
		return AuthorityNone
	default:
		return AuthorityUnknown
	}
}

// checkBootstrapBudget reports the project budget for the deterministic
// bootstrap entry. MT13 instrumentation found that consulting completed-request
// telemetry here invoked the model/service boundary (opencode session export)
// on every READY packet, contradicting the documented contract that bootstrap
// performs no model-driven mechanical analysis and the roadmap requirement of
// no intermediate model-driven mechanical analysis. The bare-command lifecycle
// precedes any managed model session, so completed-request telemetry is
// unavailable at this entry by construction: the budget is reported as explicit
// UNKNOWN without invoking the boundary. The execution path (Runtime.
// executeMicrotask) remains the sole consumer of completed-request telemetry
// gating; reconnecting a live telemetry source to bootstrap would require an
// injectable, boundary-free seam and its own bounded microtask.
func checkBootstrapBudget(ctx context.Context, config *BootstrapConfig, taskID string) (*BudgetInfo, error) {
	return &BudgetInfo{
		TargetTokens:  config.TargetTokens,
		WarningTokens: config.WarningTokens,
		CurrentUsage:  UnknownUsage,
		Status:        "UNKNOWN",
	}, nil
}

// newBootstrapContextAccountingConfig derives the separate context accounting
// configuration from the bootstrap configuration. The operational budget keeps
// the conservative package defaults; the project budget must reflect the
// configured target and warning instead of the defaults, otherwise a custom
// bootstrap budget would be validated and reported against thresholds the
// caller never set. Physical capacity stays unverified (CP90): it is a planning
// placeholder until measured against the actual engine.
func newBootstrapContextAccountingConfig(config *BootstrapConfig) *ContextAccountingConfig {
	contextConfig := DefaultContextAccountingConfig()
	if config != nil {
		contextConfig.ProjectTargetTokens = config.TargetTokens
		contextConfig.ProjectWarningTokens = config.WarningTokens
	}
	return contextConfig
}

// bootstrapTaskIDPattern constrains CURRENT task identifiers before they are
// joined into a task-record path, preventing path traversal from state content.
var bootstrapTaskIDPattern = regexp.MustCompile(`^[A-Za-z0-9][A-Za-z0-9._-]*$`)

// bootstrapContextReference identifies one bounded context reference.
type bootstrapContextReference struct {
	Key      string
	Path     string
	Required bool
}

// assembleBootstrapContextPayload validates the bounded context references
// instead of emitting unconditional paths. A READY packet therefore cannot
// point at missing, empty, or unsafe references. Observed byte sizes are
// reported; the reference bodies are deliberately not loaded or claimed as
// model context.
func assembleBootstrapContextPayload(currentTask string) (map[string]interface{}, error) {
	return assembleBootstrapContextPayloadFromRoot(currentTask, ".")
}

// assembleBootstrapContextPayloadFromRoot validates the bounded context references
// from the repository root instead of emitting unconditional paths. A READY packet
// therefore cannot point at missing, empty, or unsafe references. Observed byte sizes
// are reported; the reference bodies are deliberately not loaded or claimed as model context.
func assembleBootstrapContextPayloadFromRoot(currentTask string, repoRoot string) (map[string]interface{}, error) {
	if !bootstrapTaskIDPattern.MatchString(currentTask) {
		return nil, fmt.Errorf("invalid CURRENT task identifier %q", currentTask)
	}

	roadmap, err := roadmapReference(repoRoot)
	if err != nil {
		return nil, err
	}
	references := []bootstrapContextReference{
		{Key: "state_file", Path: filepath.Join(repoRoot, "workflow", "v3", "state.md"), Required: true},
		{Key: "task_record", Path: filepath.Join(repoRoot, "workflow", "v3", "tasks", currentTask+".md"), Required: true},
		{Key: "roadmap", Path: roadmap, Required: true},
	}

	payload := make(map[string]interface{}, len(references)*2)
	for _, ref := range references {
		info, err := os.Stat(ref.Path)
		if err != nil {
			if os.IsNotExist(err) {
				if ref.Required {
					return nil, fmt.Errorf("missing required context reference %s: %s", ref.Key, ref.Path)
				}
				// Optional reference missing - skip it
				continue
			}
			return nil, fmt.Errorf("cannot verify context reference %s: %w", ref.Key, err)
		}
		if info.IsDir() {
			return nil, fmt.Errorf("context reference %s is a directory: %s", ref.Key, ref.Path)
		}
		if info.Size() == 0 {
			return nil, fmt.Errorf("context reference %s is empty: %s", ref.Key, ref.Path)
		}

		payload[ref.Key] = filepath.ToSlash(ref.Path)
		payload[ref.Key+"_bytes"] = info.Size()
	}

	return payload, nil
}

// resolveBootstrapUpstream resolves the actual upstream ref for HEAD.
// An error means no upstream could be resolved (for example, local-only work).
func resolveBootstrapUpstream(runner bootstrapCommandRunner) (string, error) {
	output, err := runner.Run("git", "rev-parse", "--abbrev-ref", "--symbolic-full-name", "@{upstream}")
	if err != nil {
		return "", err
	}

	upstream := strings.TrimSpace(string(output))
	if upstream == "" {
		return "", fmt.Errorf("upstream ref is empty")
	}

	return upstream, nil
}

// validateBootstrapConfig rejects nil or incoherent bootstrap configuration
// before any Git or filesystem work. A precise error lets the caller report an
// actionable BLOCKED packet instead of panicking on a nil config or silently
// distorting the budget gate with non-positive or inverted thresholds.
func validateBootstrapConfig(config *BootstrapConfig) error {
	if config == nil {
		return fmt.Errorf("bootstrap config is nil")
	}
	if strings.TrimSpace(config.PackageID) == "" {
		return fmt.Errorf("bootstrap package ID is empty")
	}
	if config.TargetTokens <= 0 {
		return fmt.Errorf("bootstrap target tokens must be positive: %d", config.TargetTokens)
	}
	if config.WarningTokens <= 0 {
		return fmt.Errorf("bootstrap warning tokens must be positive: %d", config.WarningTokens)
	}
	if config.WarningTokens >= config.TargetTokens {
		return fmt.Errorf("bootstrap warning tokens (%d) must be below target tokens (%d)",
			config.WarningTokens, config.TargetTokens)
	}
	return nil
}

// validateBootstrapAttemptRegistration validates that attempt identity fields are
// present and coherent for the given authority level. ARMED_AUTONOMOUS requires
// both AttemptID and WriterID; other authority levels may omit them for backward
// compatibility.
func validateBootstrapAttemptRegistration(config *BootstrapConfig, auth Authority) error {
	if config == nil {
		return fmt.Errorf("bootstrap config is nil")
	}

	// ARMED_AUTONOMOUS requires mandatory attempt registration
	if auth == AuthorityArmedAutonomous {
		if strings.TrimSpace(config.AttemptID) == "" {
			return fmt.Errorf("ARMED_AUTONOMOUS authority requires non-empty AttemptID")
		}
		if strings.TrimSpace(config.WriterID) == "" {
			return fmt.Errorf("ARMED_AUTONOMOUS authority requires non-empty WriterID")
		}
	}

	return nil
}

// validateBootstrapIdentity compares verified checkout identity with the
// configured expectation. Empty configuration fields mean "not constrained".
func validateBootstrapIdentity(config *BootstrapConfig, repo *RepositoryInfo, upstream string) error {
	if config == nil {
		return fmt.Errorf("bootstrap config is nil")
	}
	if repo == nil {
		return fmt.Errorf("repository identity is nil")
	}

	if config.Branch != "" && repo.Branch != config.Branch {
		return fmt.Errorf("unexpected branch %q: configured %q", repo.Branch, config.Branch)
	}

	if config.TrustedUpstream != "" {
		if upstream == "" {
			return fmt.Errorf("configured trusted upstream %q could not be resolved", config.TrustedUpstream)
		}
		if upstream != config.TrustedUpstream {
			return fmt.Errorf("unexpected upstream %q: configured %q", upstream, config.TrustedUpstream)
		}
	}

	return nil
}

// validBootstrapRepoIdentity reports whether s is a well-formed owner/repository
// identity: exactly one slash with non-empty owner and repository segments.
func validBootstrapRepoIdentity(s string) bool {
	parts := strings.Split(s, "/")
	if len(parts) != 2 {
		return false
	}
	return parts[0] != "" && parts[1] != ""
}

// validateBootstrapTrustedTarget validates the resolved repository identity
// against the configured trusted target before attempt registration. The
// resolved identity must be present and unambiguous; a configured trusted
// target is required, must itself be well-formed, and must match the resolved
// identity exactly. A missing/empty trusted target blocks before fetch or
// registration. This check runs before any attempt write, so a substituted
// owner/repo or missing/ambiguous identity blocks with no registration even
// when package, branch and upstream labels match.
func validateBootstrapTrustedTarget(config *BootstrapConfig, repo *RepositoryInfo) error {
	if config == nil {
		return fmt.Errorf("bootstrap config is nil")
	}
	if repo == nil {
		return fmt.Errorf("repository identity is nil")
	}

	resolved := strings.TrimSpace(repo.Repository)
	if !validBootstrapRepoIdentity(resolved) {
		return fmt.Errorf("missing or ambiguous repository identity %q: expected owner/repository", repo.Repository)
	}

	trusted := strings.TrimSpace(config.TrustedRepository)
	if trusted == "" {
		return fmt.Errorf("missing trusted target: configured trusted repository is required (owner/repository)")
	}
	if !validBootstrapRepoIdentity(trusted) {
		return fmt.Errorf("ambiguous configured trusted target %q: expected owner/repository", config.TrustedRepository)
	}
	if resolved != trusted {
		return fmt.Errorf("unexpected repository %q: configured trusted target %q", resolved, trusted)
	}

	return nil
}

// Historical unscoped state uses the original planning record. A declared
// road must resolve to one unambiguous regular file inside the repository.
func roadmapReference(root string) (string, error) {
	legacy := filepath.Join(root, "planning", "V3-RUNTIME-FIRST-ROADMAP.md")
	data, err := os.ReadFile(filepath.Join(root, "workflow", "v3", "state.md"))
	if err != nil {
		return legacy, nil
	} // the required state reference is checked by the caller
	header, _, _ := strings.Cut(string(data), "## CURRENT")
	matches := regexp.MustCompile(`(?m)^[ \t]*Scope:[ \t]*([^;\n]*)`).FindAllStringSubmatch(header, -1)
	if len(matches) == 0 {
		return legacy, nil
	}
	if len(matches) != 1 || !regexp.MustCompile(`^V3-ROAD-[0-9]+$`).MatchString(matches[0][1]) {
		return "", fmt.Errorf("invalid or ambiguous roadmap scope")
	}
	id := matches[0][1]
	entries, err := os.ReadDir(filepath.Join(root, "roadmap"))
	if err != nil {
		return "", fmt.Errorf("missing roadmap: %w", err)
	}
	var path string
	for _, e := range entries {
		if strings.HasPrefix(e.Name(), id+"-") && strings.HasSuffix(e.Name(), ".md") {
			if path != "" || !e.Type().IsRegular() {
				return "", fmt.Errorf("unsafe or ambiguous roadmap %s", id)
			}
			path = filepath.Join(root, "roadmap", e.Name())
		}
	}
	if path == "" {
		return "", fmt.Errorf("missing roadmap %s", id)
	}
	real, err := filepath.EvalSymlinks(path)
	if err != nil || real != filepath.Clean(path) {
		return "", fmt.Errorf("unsafe roadmap path %s", path)
	}
	return path, nil
}
