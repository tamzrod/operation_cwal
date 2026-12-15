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
	Status            string                 `json:"status"`              // "READY" or "BLOCKED"
	Reason            string                 `json:"reason,omitempty"`    // Precise blocker reason when BLOCKED
	Repository        string                 `json:"repository"`          // Repository identity
	Branch            string                 `json:"branch"`              // Current branch
	Upstream          string                 `json:"upstream"`            // Trusted upstream
	Checkpoint        int                    `json:"checkpoint"`          // Current checkpoint number
	CurrentTask       string                 `json:"current_task"`        // Authorized objective
	NextTask          string                 `json:"next_task,omitempty"` // Next authorized objective from queue
	PlanningAction    *PlanningActionRecord  `json:"planning_action,omitempty"` // Bounded planning action or explicit blocker persisted on selection exhaustion (MT04)
	Authority         string                 `json:"authority"`           // Authority level
	ContextPayload    map[string]interface{} `json:"context_payload"`     // Bounded context references
	OperationalBudget BudgetInfo             `json:"operational_budget"`  // Separately accounted operational budget
	ProjectBudget     BudgetInfo             `json:"project_budget"`      // Separately accounted project budget
	PhysicalCapacity  CapacityInfo           `json:"physical_capacity"`   // Combined physical capacity constraints
	Freshness         time.Time              `json:"freshness"`           // Packet generation timestamp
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
	TrustedRepository string // Trusted owner/repository target (e.g. "tamzrod/operation_cwal"); empty means unconstrained
	TrustedUpstream   string
	TargetTokens      int
	WarningTokens     int
	SessionID         string
	WriterID          string // Unique writer identity for attempt registration
	AttemptID         string // Unique attempt identity for this execution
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

	// Phase 0.5: Resolve repository root once for all subsequent path operations.
	// This ensures state, task, provenance and context paths are resolved relative
	// to the repository root, not the current working directory.
	repoRoot, err := resolveRepositoryRoot(runner)
	if err != nil {
		packet.Status = "BLOCKED"
		packet.Reason = fmt.Sprintf("failed to resolve repository root: %v", err)
		return packet, nil
	}

	// Phase 1: Resolve repository identity and Git state
	repoInfo, err := resolveRepositoryIdentity(runner)
	if err != nil {
		packet.Status = "BLOCKED"
		packet.Reason = fmt.Sprintf("failed to resolve repository identity: %v", err)
		return packet, nil
	}

	packet.Repository = repoInfo.Repository
	packet.Branch = repoInfo.Branch

	// Resolve the actual upstream and verify the checkout identity against the
	// configured expectation. Never report the configured string as evidence.
	upstream, upstreamErr := resolveBootstrapUpstream(runner)
	if upstreamErr != nil && config.TrustedUpstream != "" {
		packet.Status = "BLOCKED"
		packet.Reason = fmt.Sprintf("failed to resolve configured upstream %q: %v", config.TrustedUpstream, upstreamErr)
		return packet, nil
	}

	if err := validateBootstrapIdentity(config, repoInfo, upstream); err != nil {
		packet.Status = "BLOCKED"
		packet.Reason = err.Error()
		return packet, nil
	}

	// Validate the resolved repository identity against the configured trusted
	// target before any attempt registration. A substituted owner/repo or a
	// missing/ambiguous identity must block with no attempt write even when the
	// package, branch and upstream labels match.
	if err := validateBootstrapTrustedTarget(config, repoInfo); err != nil {
		packet.Status = "BLOCKED"
		packet.Reason = err.Error()
		return packet, nil
	}

	packet.Upstream = upstream

	// Phase 2: Check Git reconciliation state against the verified upstream.
	gitStatus, err := checkBootstrapGitStatus(runner, upstream)
	if err != nil {
		packet.Status = "BLOCKED"
		packet.Reason = fmt.Sprintf("failed to check git status: %v", err)
		return packet, nil
	}

	if gitStatus.Dirty {
		packet.Status = "BLOCKED"
		packet.Reason = fmt.Sprintf("working tree is dirty: %s", gitStatus.Summary)
		return packet, nil
	}

	if gitStatus.Diverged {
		packet.Status = "BLOCKED"
		packet.Reason = fmt.Sprintf("branch has diverged from upstream: %s", gitStatus.DivergenceDetail)
		return packet, nil
	}

	// Phase 3: Load and validate state.md from repository root
	stateContent, err := readStateFileFromRoot(runner, repoRoot)
	if err != nil {
		packet.Status = "BLOCKED"
		packet.Reason = fmt.Sprintf("failed to read state file: %v", err)
		return packet, nil
	}

	// Verify the state belongs to the configured package before trusting its
	// CURRENT task or authority. A mismatched or missing package ID would
	// otherwise let bootstrap assemble a packet from another package's state.
	if err := validateBootstrapPackageID(config, stateContent); err != nil {
		packet.Status = "BLOCKED"
		packet.Reason = err.Error()
		return packet, nil
	}

	currentTask := extractBootstrapCurrentTask(stateContent)
	if currentTask == "" {
		packet.Status = "BLOCKED"
		packet.Reason = "no CURRENT task found in state"
		return packet, nil
	}

	authorityStr := extractBootstrapAuthority(stateContent)
	checkpointNum := extractBootstrapCheckpoint(stateContent)

	packet.CurrentTask = currentTask
	packet.Authority = authorityStr
	packet.Checkpoint = checkpointNum

	// Phase 4: Validate authority level
	auth := parseBootstrapAuthority(authorityStr)
	if auth == AuthorityUnknown {
		packet.Status = "BLOCKED"
		packet.Reason = fmt.Sprintf("authority unknown or invalid: %s", authorityStr)
		return packet, nil
	}

	if auth < AuthorityArmedAutonomous {
		packet.Status = "BLOCKED"
		packet.Reason = fmt.Sprintf("insufficient authority for execution: %s (requires ARMED_AUTONOMOUS)", authorityStr)
		return packet, nil
	}

	// Phase 4.2: Validate attempt registration requirements for armed authority
	if err := validateBootstrapAttemptRegistration(config, auth); err != nil {
		packet.Status = "BLOCKED"
		packet.Reason = fmt.Sprintf("attempt registration validation failed: %v", err)
		return packet, nil
	}

	// Phase 4.5: Register attempt provenance before any task mutation.
	// This durably records the unique attempt identity and enables recovery
	// of interrupted work by distinguishing attributable unfinished work.
	// The store is anchored at the resolved repository root so the same
	// attempt identity resolves to one record regardless of cwd; a nested
	// cwd must never create or consult a nested .cwal store.
	if config.AttemptID != "" && config.WriterID != "" {
		provenanceStore := NewProvenanceStore(filepath.Join(repoRoot, ".cwal"))

		// Get baseline SHA for provenance record - this is mandatory for armed authority
		baselineSHA := ""
		shaOutput, err := runner.Run("git", "rev-parse", "HEAD")
		if err != nil {
			packet.Status = "BLOCKED"
			packet.Reason = fmt.Sprintf("failed to resolve baseline SHA for attempt registration: %v", err)
			return packet, nil
		}
		baselineSHA = strings.TrimSpace(string(shaOutput))
		if baselineSHA == "" {
			packet.Status = "BLOCKED"
			packet.Reason = "baseline SHA is empty; cannot register attempt provenance"
			return packet, nil
		}

		_, err = provenanceStore.RecordAttemptStart(
			config.AttemptID,
			currentTask,
			config.PackageID,
			checkpointNum,
			repoInfo.Repository,
			repoInfo.Branch,
			baselineSHA,
			[]string{"runtime/v3/", "workflow/v3/"}, // Authorized scope
			authorityStr,
			config.WriterID,
			config.SessionID,
			"", // ModelID not available at bootstrap time
		)

		if err != nil {
			packet.Status = "BLOCKED"
			packet.Reason = fmt.Sprintf("failed to register attempt provenance: %v", err)
			return packet, nil
		}
	}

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

	// Phase 8: Assemble context payload with verified bounded references from repository root
	payload, err := assembleBootstrapContextPayloadFromRoot(currentTask, repoRoot)
	if err != nil {
		packet.Status = "BLOCKED"
		packet.Reason = fmt.Sprintf("context payload unavailable: %v", err)
		return packet, nil
	}
	packet.ContextPayload = payload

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
	objectives := ExtractQueuedObjectives(stateContent)
	nextTaskSelector.SetQueuedObjectives(objectives)

	// Build the package state for next-task selection from validated inputs:
	// the package identity was verified against state content, and authority
	// and CURRENT come from the same validated state.
	tempState := NewPackageState(config.PackageID)
	tempState.Authority = auth
	tempState.CurrentTask = currentTask
	tempState.Checkpoint = checkpointNum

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

// extractContextAttribution attempts to attribute completed-request telemetry tokens
// to operational vs project context categories. Returns (operationalUsage, projectUsage)
// where -1 indicates UNKNOWN when attribution is not possible.
//
// Attribution methodology:
// - Analyze session message patterns to classify tool usage as operational or project
// - Operational: CWAL principles, authority, methodology, ICC navigation (state reads, workflow docs)
// - Project: task-specific source, documents, tool results (source edits, tests, builds)
// - Apply confidence thresholds; report UNKNOWN when attribution is ambiguous
// - Conservative approach: fail closed on insufficient confidence to avoid false precision
func extractContextAttribution(ctx context.Context, config *BootstrapConfig) (operationalUsage int, projectUsage int) {
	// Create controller and adapter for telemetry extraction
	controller := NewController(config.PackageID)
	adapter := NewOpenCodeAdapter(controller)

	// Attempt session-based attribution using tool usage patterns
	attribution, err := AnalyzeSessionForAttribution(ctx, adapter, config.SessionID)
	if err != nil || attribution == nil {
		// Attribution failed - report UNKNOWN for both categories
		return -1, -1
	}

	// Only use attributed values when confidence is sufficient
	if attribution.Confidence < MinimumConfidence {
		return -1, -1
	}

	return attribution.OperationalTokens, attribution.ProjectTokens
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

// checkBootstrapBudget checks context budget using completed-request telemetry.
func checkBootstrapBudget(ctx context.Context, config *BootstrapConfig, taskID string) (*BudgetInfo, error) {
	// Create controller and adapter for telemetry extraction
	controller := NewController(config.PackageID)
	adapter := NewOpenCodeAdapter(controller)

	// Extract completed-request telemetry
	telemetry, err := adapter.GetCompletedRequestTelemetry(ctx, config.SessionID)
	if err != nil {
		return nil, fmt.Errorf("telemetry extraction failed: %w", err)
	}

	if telemetry == nil {
		return &BudgetInfo{
			TargetTokens:  config.TargetTokens,
			WarningTokens: config.WarningTokens,
			CurrentUsage:  -1,
			Status:        "UNKNOWN",
		}, nil
	}

	// Evaluate budget decision
	budgetEnforcer := NewContextBudgetEnforcer()
	budgetEnforcer.SetBudgetTargets(config.TargetTokens, config.WarningTokens)

	decision := budgetEnforcer.EvaluateCompletedRequest(telemetry)

	info := &BudgetInfo{
		TargetTokens:  config.TargetTokens,
		WarningTokens: config.WarningTokens,
		CurrentUsage:  decision.Occupancy,
	}

	switch decision.Decision {
	case CompletedRequestDecisionTrip:
		info.Status = "TRIPPED"
	case CompletedRequestDecisionWarning:
		info.Status = "WARNING"
	case CompletedRequestDecisionVerified:
		info.Status = "WITHIN_BUDGET"
	case CompletedRequestDecisionStale, CompletedRequestDecisionUnknown:
		info.Status = "UNKNOWN"
	default:
		info.Status = "UNKNOWN"
	}

	return info, nil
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

	references := []bootstrapContextReference{
		{Key: "state_file", Path: filepath.Join(repoRoot, "workflow", "v3", "state.md"), Required: true},
		{Key: "task_record", Path: filepath.Join(repoRoot, "workflow", "v3", "tasks", currentTask+".md"), Required: true},
		{Key: "roadmap", Path: filepath.Join(repoRoot, "planning", "V3-RUNTIME-FIRST-ROADMAP.md"), Required: true},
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
// target must itself be well-formed and match the resolved identity exactly.
// An empty configured target means "not constrained" and only requires a
// well-formed resolved identity. This check runs before any attempt write, so
// a substituted owner/repo or missing/ambiguous identity blocks with no
// registration even when package, branch and upstream labels match.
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
		return nil
	}
	if !validBootstrapRepoIdentity(trusted) {
		return fmt.Errorf("ambiguous configured trusted target %q: expected owner/repository", config.TrustedRepository)
	}
	if resolved != trusted {
		return fmt.Errorf("unexpected repository %q: configured trusted target %q", resolved, trusted)
	}

	return nil
}
