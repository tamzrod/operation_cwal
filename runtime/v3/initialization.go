package v3

import (
	"fmt"
	"path/filepath"
	"strconv"
	"strings"
)

// InitializationResult is the single consolidated initialization result (MT10).
// One call resolves repository root, authority, writer, branch, tracking and
// cleanliness, fetches the trusted upstream exactly once and fast-forwards only
// a clean strictly-behind checkout. The bootstrap packet and the controller
// consume this same result instead of re-resolving Git or re-reading state.
type InitializationResult struct {
	// RepoRoot is the repository root resolved once for the invocation (MT01).
	RepoRoot string

	// Repository is the resolved owner/repository identity from the remote URL.
	Repository string

	// Branch is the current branch resolved from the checkout.
	Branch string

	// Upstream is the tracking ref resolved from the checkout; empty means
	// local-only work with no trusted upstream to reconcile against.
	Upstream string

	// Remote is the remote name derived from the tracking ref.
	Remote string

	// Clean reports whether the working tree was clean at the cleanliness gate.
	Clean bool

	// Ahead and Behind are the commit counts of HEAD against the fetched
	// upstream ref (left-right reconciliation after the single fetch).
	Ahead  int
	Behind int

	// Fetched reports whether the trusted upstream was fetched exactly once.
	Fetched bool

	// FastForwarded reports whether a clean strictly-behind checkout was
	// fast-forwarded to the fetched upstream ref.
	FastForwarded bool

	// HeadSHA is HEAD after fetch/fast-forward reconciliation. It is the
	// immutable baseline recorded for attempt provenance.
	HeadSHA string

	// Ownership is the invocation lock acquired for this initialization (U06).
	// It is non-nil only when the caller retained ownership through
	// BootstrapConfig.RetainOwnership; Initialize releases it on every exit by
	// default. Downstream owned operations reuse this handle instead of
	// acquiring recursively.
	Ownership *InvocationOwnership

	// StateContent is the authoritative state read from the repository root
	// after reconciliation, so a fast-forward can never leave the packet or
	// controller bound to pre-reconciliation state.
	StateContent string

	// Snapshot is the authoritative identity parsed from StateContent.
	Snapshot *StateSnapshot

	// Authority is the parsed execution authority level.
	Authority        Authority
	ContextPayload   map[string]interface{}
	QueuedObjectives []string
}

// dirAwareRunner is optionally implemented by command runners that can execute
// a command in a specific directory. The consolidated initialization uses it to
// anchor every Git operation at the resolved repository root instead of the
// process working directory.
type dirAwareRunner interface {
	RunIn(dir, name string, args ...string) ([]byte, error)
}

// rootedRunner anchors a command runner at the resolved repository root when
// the runner supports directory-aware execution; otherwise commands run in the
// process working directory exactly as before.
type rootedRunner struct {
	inner bootstrapCommandRunner
	dir   string
}

func (r rootedRunner) Run(name string, args ...string) ([]byte, error) {
	if dr, ok := r.inner.(dirAwareRunner); ok {
		return dr.RunIn(r.dir, name, args...)
	}
	return r.inner.Run(name, args...)
}

// Initialize performs the single consolidated initialization call (MT10). It
// resolves repository root, identity, authority, writer, branch, tracking and
// cleanliness in one deterministic sequence:
//
//  1. resolve the repository root once (MT01);
//  2. resolve and validate repository identity against the configured trusted
//     target before any registration (MT02);
//  3. gate on a clean working tree — a dirty checkout blocks before fetch or
//     any mutation, without discard;
//  4. fetch the trusted upstream exactly once;
//  5. reconcile against the fetched ref: diverged and ahead block; only a
//     clean strictly-behind checkout fast-forwards (--ff-only);
//  6. read the authoritative state after reconciliation and enforce the
//     authority gate (unknown authority blocks);
//  7. register or idempotently resume the attempt provenance at the resolved
//     root — a conflicting writer for the same attempt identity blocks with no
//     mutation (second-writer control).
//
// Every failure is an explicit error: there is no fallback to the current
// working directory, no inferred success and no discard of local work.
func Initialize(config *BootstrapConfig, runner bootstrapCommandRunner) (*InitializationResult, error) {
	if err := validateBootstrapConfig(config); err != nil {
		return nil, err
	}

	result := &InitializationResult{Clean: true}

	// 1. Resolve the repository root once for all subsequent operations (MT01).
	root, err := resolveRepositoryRoot(runner)
	if err != nil {
		return nil, fmt.Errorf("failed to resolve repository root: %w", err)
	}
	result.RepoRoot = root
	run := rootedRunner{inner: runner, dir: root}

	// U06: acquire invocation ownership once under the resolved root, before
	// identity validation, recovery, fetch, fast-forward or registration. A
	// busy lock is an explicit BLOCKED outcome with no mutation. The default
	// contract releases on every exit; callers that hold ownership beyond
	// initialization set RetainOwnership and release on their own exits.
	ownership, err := AcquireInvocationOwnership(root)
	if err != nil {
		return nil, err
	}
	retained := false
	defer func() {
		if !retained {
			_ = ownership.Release()
		}
	}()

	// 2. Resolve repository identity and validate the configured expectations
	// before any registration (MT02). A wrong target or ref blocks here with no
	// attempt write.
	repoInfo, err := resolveRepositoryIdentity(run)
	if err != nil {
		return nil, fmt.Errorf("failed to resolve repository identity: %w", err)
	}
	result.Repository = repoInfo.Repository
	result.Branch = repoInfo.Branch

	upstream, upstreamErr := resolveBootstrapUpstream(run)
	if upstreamErr != nil && config.TrustedUpstream != "" {
		return nil, fmt.Errorf("failed to resolve configured upstream %q: %w", config.TrustedUpstream, upstreamErr)
	}
	if err := validateBootstrapIdentity(config, repoInfo, upstream); err != nil {
		return nil, err
	}
	if err := validateBootstrapTrustedTarget(config, repoInfo); err != nil {
		return nil, err
	}
	result.Upstream = upstream

	// MT20/S3-05: reconcile outstanding unconsumed predecessors before any
	// successor authorization and before the dirty/ahead gates. An interrupted
	// publisher leaves a durable record at each boundary; startup completes
	// only proven pending work (the push of a recorded commit) or blocks with
	// an explicit diagnostic. U17: the live invocation ownership is carried
	// through so the published boundary is reloaded and recorded under
	// ownership before consumption. With no outstanding records this is a
	// directory scan without any Git operation, so every existing gate is
	// unchanged.
	if _, err := ReconcileOutstandingPublications(ownership, root, upstream); err != nil {
		return nil, fmt.Errorf("predecessor reconciliation failed: %w", err)
	}

	// 3. Cleanliness gate before any fetch or mutation: a dirty checkout blocks
	// without discard.
	gitStatus, err := checkBootstrapGitStatus(run, "")
	if err != nil {
		return nil, fmt.Errorf("failed to check git status: %w", err)
	}
	if gitStatus.Dirty {
		return nil, fmt.Errorf("working tree is dirty: %s", gitStatus.Summary)
	}

	// 4./5. Fetch the trusted upstream exactly once and reconcile. An empty
	// tracking ref means local-only work: there is no trusted upstream to fetch
	// or fast-forward against.
	if upstream != "" {
		remote, err := trackingRemote(upstream)
		if err != nil {
			return nil, err
		}
		result.Remote = remote

		if _, err := run.Run("git", "fetch", remote); err != nil {
			return nil, fmt.Errorf("failed to fetch trusted upstream %q: %w", remote, err)
		}
		result.Fetched = true

		ahead, behind, err := compareBootstrapUpstream(run, upstream)
		if err != nil {
			return nil, err
		}
		result.Ahead = ahead
		result.Behind = behind

		switch {
		case ahead > 0 && behind > 0:
			return nil, fmt.Errorf("branch has diverged from trusted upstream %s: ahead %d, behind %d", upstream, ahead, behind)
		case ahead > 0:
			return nil, fmt.Errorf("branch is ahead of trusted upstream %s by %d commits: publication requires the gated checkpoint path", upstream, ahead)
		case behind > 0:
			// Clean and strictly behind: fast-forward only. Any other state
			// blocks above without discard.
			if _, err := run.Run("git", "merge", "--ff-only", upstream); err != nil {
				return nil, fmt.Errorf("failed to fast-forward to trusted upstream %s: %w", upstream, err)
			}
			result.FastForwarded = true
		}
	}

	// 6. HEAD after reconciliation is the immutable baseline for this call.
	headOutput, err := run.Run("git", "rev-parse", "HEAD")
	if err != nil {
		return nil, fmt.Errorf("failed to resolve HEAD after reconciliation: %w", err)
	}
	result.HeadSHA = strings.TrimSpace(string(headOutput))
	if result.HeadSHA == "" {
		return nil, fmt.Errorf("HEAD after reconciliation is empty; cannot register attempt provenance")
	}

	// Authoritative state read after reconciliation, from the resolved root.
	stateContent, err := readStateFileFromRoot(run, root)
	if err != nil {
		return nil, fmt.Errorf("failed to read state file: %w", err)
	}
	result.StateContent = stateContent

	if err := validateBootstrapPackageID(config, stateContent); err != nil {
		return nil, err
	}
	currentTask := extractBootstrapCurrentTask(stateContent)
	if currentTask == "" {
		return nil, fmt.Errorf("no CURRENT task found in state")
	}
	if err := validateBootstrapTaskRecordOwnership(root, currentTask, config.PackageID); err != nil {
		return nil, err
	}
	authorityStr := extractBootstrapAuthority(stateContent)
	auth := parseBootstrapAuthority(authorityStr)
	if auth == AuthorityUnknown {
		return nil, fmt.Errorf("authority unknown or invalid: %s", authorityStr)
	}
	if auth < AuthorityArmedAutonomous {
		return nil, fmt.Errorf("insufficient authority for execution: %s (requires ARMED_AUTONOMOUS)", authorityStr)
	}

	snapshot, err := ParseStateSnapshot(stateContent)
	if err != nil {
		return nil, err
	}
	if snapshot.Checkpoint <= 0 {
		return nil, fmt.Errorf("authoritative state carries no valid checkpoint; default checkpoint substitution rejected")
	}
	// Validate the same bounded references and CURRENT before either
	// execution or packet generation can register an attempt.
	payload, err := assembleBootstrapContextPayloadFromRoot(currentTask, root)
	if err != nil {
		return nil, fmt.Errorf("context payload unavailable: %w", err)
	}
	var statuses []string
	inCurrent := false
	for _, line := range strings.Split(stateContent, "\n") {
		line = strings.TrimSpace(line)
		if strings.HasPrefix(line, "## ") {
			inCurrent = line == "## CURRENT"
		}
		if inCurrent && strings.HasPrefix(line, "Status:") {
			statuses = append(statuses, strings.ToUpper(strings.TrimSpace(strings.TrimPrefix(line, "Status:"))))
		}
	}
	if len(statuses) > 0 && classifyRecordStatus(statuses) != statusExecutable {
		return nil, fmt.Errorf("ineligible CURRENT %s: state status %q", currentTask, statuses)
	}
	selector := NewEligibleTaskSelector(root)
	eligibility, err := selector.checkEligibility(NewPackageState(config.PackageID), currentTask, statuses)
	if err != nil {
		return nil, fmt.Errorf("CURRENT eligibility: %w", err)
	}
	if !eligibility.IsEligible() && !eligibility.IsCompleted {
		return nil, fmt.Errorf("ineligible CURRENT %s: %s", currentTask, strings.Join(eligibility.Blockers, ", "))
	}
	if cyclicTaskSet(selector.buildDependencyGraph([]string{currentTask}))[currentTask] {
		return nil, fmt.Errorf("ineligible CURRENT %s: cyclic dependency", currentTask)
	}
	result.ContextPayload = payload
	result.QueuedObjectives = ExtractQueuedObjectives(stateContent)
	result.Snapshot = snapshot
	result.Authority = auth

	// 7. Attempt registration at the resolved root: unique attempt identity is
	// registered before any task mutation, and an idempotent resume requires a
	// matching writer. A conflicting writer for the same attempt identity fails
	// here with no mutation (second-writer control).
	if err := validateBootstrapAttemptRegistration(config, auth); err != nil {
		return nil, fmt.Errorf("attempt registration validation failed: %w", err)
	}
	if config.AttemptID != "" && config.WriterID != "" {
		provenanceStore := NewProvenanceStore(filepath.Join(root, ".cwal"))
		// U07: registration carries the invocation ownership held by this
		// initialization; the store validates the owner before writing.
		if _, err := provenanceStore.RecordAttemptStartUnderOwnership(
			ownership,
			config.AttemptID,
			currentTask,
			config.PackageID,
			snapshot.Checkpoint,
			repoInfo.Repository,
			repoInfo.Branch,
			result.HeadSHA,
			[]string{"runtime/v3/", "workflow/v3/"}, // Authorized scope
			authorityStr,
			config.WriterID,
			config.SessionID,
			"", // ModelID not available at initialization time
		); err != nil {
			return nil, fmt.Errorf("failed to register attempt provenance: %w", err)
		}
	}

	// A completed record cannot authorize execution. Retain MT04 exhaustion
	// evidence only under the registered writer, without dispatching a task.
	if eligibility.IsCompleted {
		selector.SetQueuedObjectives(result.QueuedObjectives)
		state := NewPackageState(config.PackageID)
		state.CurrentTask, state.Checkpoint, state.Authority = currentTask, snapshot.Checkpoint, auth
		_, action, err := ResolveNextTaskAndPlanningAction(selector, state)
		if err != nil {
			return nil, fmt.Errorf("completed CURRENT planning: %w", err)
		}
		return nil, &completedCurrentError{task: currentTask, action: action}
	}
	if config.RetainOwnership {
		result.Ownership = ownership
		retained = true
	}
	return result, nil
}

type completedCurrentError struct {
	task   string
	action *PlanningActionRecord
}

func (e *completedCurrentError) Error() string {
	return fmt.Sprintf("ineligible CURRENT %s: task marked as completed", e.task)
}

// InitializeProduction performs the consolidated initialization (MT10) with
// the real Git command runner.
func InitializeProduction(config *BootstrapConfig) (*InitializationResult, error) {
	return Initialize(config, execBootstrapCommandRunner{})
}

// trackingRemote derives the remote name from a tracking ref such as
// "origin/v3-preparation". A tracking ref that does not identify a remote is an
// explicit error: an ambiguous fetch target must never be guessed.
func trackingRemote(upstream string) (string, error) {
	idx := strings.Index(upstream, "/")
	if idx <= 0 || idx == len(upstream)-1 {
		return "", fmt.Errorf("tracking ref %q does not identify a remote", upstream)
	}
	return upstream[:idx], nil
}

// compareBootstrapUpstream returns the ahead/behind commit counts of HEAD
// against the resolved upstream ref after a fetch. A failed or malformed
// comparison is an error, never evidence of a synchronized branch.
func compareBootstrapUpstream(runner bootstrapCommandRunner, upstream string) (ahead int, behind int, err error) {
	output, err := runner.Run("git", "rev-list", "--left-right", "--count", upstream+"...HEAD")
	if err != nil {
		return 0, 0, fmt.Errorf("failed to compare with upstream %q: %w", upstream, err)
	}

	counts := strings.Fields(string(output))
	if len(counts) != 2 {
		return 0, 0, fmt.Errorf("unexpected reconciliation output for upstream %q: %q", upstream, strings.TrimSpace(string(output)))
	}

	// git rev-list --left-right --count <upstream>...HEAD reports
	// "<behind>\t<ahead>".
	behindCount, err := strconv.Atoi(counts[0])
	if err != nil {
		return 0, 0, fmt.Errorf("malformed behind count %q for upstream %q: %w", counts[0], upstream, err)
	}
	aheadCount, err := strconv.Atoi(counts[1])
	if err != nil {
		return 0, 0, fmt.Errorf("malformed ahead count %q for upstream %q: %w", counts[1], upstream, err)
	}

	return aheadCount, behindCount, nil
}
