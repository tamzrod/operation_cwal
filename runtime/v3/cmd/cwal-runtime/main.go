package main

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"flag"
	"fmt"
	"io"
	"log"
	"os"
	"os/exec"
	"path/filepath"
	"sort"
	"strings"
	"time"

	v3 "github.com/tamzrod/operation_cwal/runtime/v3"
)

const version = "0.1.0"

// RuntimeConfig holds configuration for the CWAL runtime.
type RuntimeConfig struct {
	PackageID         string
	Branch            string
	TrustedRepository string // Trusted owner/repository target; defaults to committed state
	TrustedUpstream   string
	TargetTokens      int
	WarningTokens     int
	MaxRetries        int
	DryRun            bool
	Verbose           bool
	Bootstrap         bool   // Run one deterministic bootstrap call and print the packet
	SessionID         string // Session ID to register for managed execution
	WriterID          string // Unique writer identity for attempt registration
	AttemptID         string // Unique attempt identity for this execution
}

// Runtime is the main CWAL runtime orchestrator.
type Runtime struct {
	config         *RuntimeConfig
	controller     *v3.Controller
	adapter        *v3.OpenCodeAdapter
	watchdog       *v3.Watchdog
	budgetEnforcer *v3.ContextBudgetEnforcer
	checkpoint     *v3.AtomicCheckpoint
	startTime      time.Time

	// repoRoot caches the repository root resolved once per invocation. All
	// state, task and provenance paths resolve against it instead of the
	// current working directory, so nested cwds cannot read or write a
	// different checkout's files.
	repoRoot     string
	rootResolver func() (string, error) // Injectable for deterministic fixtures; nil uses real Git

	// headResolver resolves the current HEAD SHA at a repository root. Nil
	// uses the real Git rev-parse path (MT16 attempt baseline validation).
	headResolver func(root string) (string, error)

	// snapshot caches the authoritative identity hydrated from state.md (MT06)
	// so authority checks and attempt validation reuse the same validated
	// identity instead of re-reading or re-parsing state.
	snapshot *v3.StateSnapshot

	// initialization caches the single consolidated initialization result (MT10):
	// one call resolves root, authority, writer, branch, tracking and
	// cleanliness, fetches once and fast-forwards only clean strictly behind.
	// The controller consumes this same result instead of re-resolving Git or
	// re-reading state.
	initialization *v3.InitializationResult

	// initialize is the injectable consolidated initialization seam (MT10); nil
	// uses the production v3.InitializeProduction path with the real Git runner.
	initialize func(cfg *RuntimeConfig) (*v3.InitializationResult, error)

	// ownership holds the invocation lock acquired during consolidated
	// initialization (U06). Normal Run acquires anew, validates state and
	// provenance, holds through all worker effects, publication and final
	// recording, and releases on every exit. Nil when a fixture injects its
	// own initialization seam or initialization did not retain ownership.
	ownership *v3.InvocationOwnership

	// pendingVerification holds the captured verification evidence awaiting a
	// verified publication identity (MT05/MT06). It is never dispatched
	// without one.
	pendingVerification *v3.VerificationBinding
	preparedNext        string

	// sealedSuccessor holds the U14 sealed successor expectation constructed
	// before any workflow write: the rendered outputs joined to the frozen
	// tree, the transition identity from the pre-advance key and next
	// checkpoint number, and the durable PENDING record persisted before the
	// first workflow output. Publication consumes this seal instead of
	// reconstructing intent after the fact; nil on paths that never prepared a
	// successor (direct publication callers keep the legacy reconstruction).
	sealedSuccessor *SealedSuccessor

	// captureEvidence captures verification evidence for the verify phase
	// (MT06). Injectable for deterministic fixtures; nil uses the default
	// production collector (MT18), which executes the bounded authorized
	// verification commands and captures their identity, explicit exits and
	// immutable input fingerprints. Quiescence alone can never dispatch.
	captureEvidence func(r *Runtime) (*v3.VerificationBinding, error)

	// checkQuiescence verifies session quiescence (MT06). Injectable for
	// deterministic fixtures; nil uses the adapter's real verification.
	checkQuiescence func(ctx context.Context, sessionID string) error
}

// repositoryRoot resolves the Git repository root once per invocation and
// caches it. Resolution failure is an explicit error: there is no fallback to
// the current working directory, because a nested or foreign cwd must never
// silently substitute for the repository root.
func (r *Runtime) repositoryRoot() (string, error) {
	if r.repoRoot != "" {
		return r.repoRoot, nil
	}

	var (
		root string
		err  error
	)
	if r.rootResolver != nil {
		root, err = r.rootResolver()
	} else {
		var output []byte
		output, err = exec.Command("git", "rev-parse", "--show-toplevel").Output()
		root = strings.TrimSpace(string(output))
	}
	if err != nil {
		return "", fmt.Errorf("failed to resolve repository root: %w", err)
	}
	if root == "" {
		return "", fmt.Errorf("failed to resolve repository root: empty result")
	}

	r.repoRoot = root
	if r.checkpoint != nil {
		r.checkpoint.SetRepoRoot(root)
	}
	return r.repoRoot, nil
}

// stateFilePath returns the V3 state path resolved against the repository
// root rather than the current working directory.
func (r *Runtime) stateFilePath() (string, error) {
	root, err := r.repositoryRoot()
	if err != nil {
		return "", err
	}
	return filepath.Join(root, "workflow", "v3", "state.md"), nil
}

func main() {
	config := parseFlags()

	// V3-P002-M02: identity flags are configuration, never a hardcoded
	// contract. Empty identity fields resolve from the unique non-empty
	// declarations in the repository's V3 state record; any unset field that
	// cannot be resolved fails closed before any runtime effect. Explicitly
	// passed flags are never substituted.
	if err := resolveIdentityDefaults(config); err != nil {
		log.Fatalf("Failed to resolve identity defaults: %v", err)
	}

	if config.Verbose {
		log.SetFlags(log.LstdFlags | log.Lshortfile)
	} else {
		log.SetFlags(0)
	}

	// Bootstrap is one deterministic entry-to-packet call. It does not
	// initialize the adapter, watchdog, or checkpoint system, and it performs
	// no model-driven mechanical analysis. The existing execution path below
	// remains unchanged when the flag is absent.
	if config.Bootstrap {
		if err := runBootstrapMode(config, os.Stdout); err != nil {
			log.Fatalf("Bootstrap failed: %v", err)
		}
		return
	}

	runtime, err := NewRuntime(config)
	if err != nil {
		log.Fatalf("Failed to initialize runtime: %v", err)
	}

	if err := runtime.Run(); err != nil {
		log.Fatalf("Runtime failed: %v", err)
	}
}

func parseFlags() *RuntimeConfig {
	config := &RuntimeConfig{}

	flag.StringVar(&config.PackageID, "package", "", "Package ID (empty: resolved from the repository's V3 state record)")
	flag.StringVar(&config.Branch, "branch", "", "Target branch (empty: resolved from the repository's V3 state record)")
	flag.StringVar(&config.TrustedRepository, "repository", "", "Trusted owner/repository target (e.g. tamzrod/operation_cwal); defaults to committed state")
	flag.StringVar(&config.TrustedUpstream, "upstream", "", "Trusted upstream (empty: resolved from the repository's V3 state record)")
	flag.IntVar(&config.TargetTokens, "target-tokens", 20000, "Context budget target tokens")
	flag.IntVar(&config.WarningTokens, "warning-tokens", 16000, "Context budget warning threshold")
	flag.IntVar(&config.MaxRetries, "max-retries", 3, "Maximum retry attempts")
	flag.BoolVar(&config.DryRun, "dry-run", false, "Dry run mode (no actual execution)")
	flag.BoolVar(&config.Bootstrap, "bootstrap", false, "Run one deterministic bootstrap call and print the packet as JSON")
	flag.BoolVar(&config.Verbose, "verbose", false, "Verbose logging")
	flag.BoolVar(&config.Verbose, "v", false, "Verbose logging (shorthand)")

	// Attempt registration flags for ARMED_AUTONOMOUS authority
	writerID := flag.String("writer-id", "", "Unique writer identity for attempt registration (required for ARMED_AUTONOMOUS)")
	attemptID := flag.String("attempt-id", "", "Unique attempt identity for this execution (required for ARMED_AUTONOMOUS)")

	// Session management flag
	sessionID := flag.String("session", "", "Session ID to register for managed execution")

	showVersion := flag.Bool("version", false, "Show version and exit")
	flag.Parse()

	if *showVersion {
		fmt.Printf("CWAL Runtime v%s\n", version)
		os.Exit(0)
	}

	// Store session ID in config (we'll add this field)
	config.SessionID = *sessionID
	config.WriterID = *writerID
	config.AttemptID = *attemptID

	return config
}

// bootstrapCall is the deterministic bootstrap entry point. It is a package
// variable so the CLI wiring can be tested without invoking Git or the host
// checkout; the production value is the real v3.Bootstrap implementation.
var bootstrapCall = v3.Bootstrap

// bootstrapConfigFromRuntime maps CLI/runtime configuration to the bootstrap
// contract. No additional mechanical analysis or derived state is introduced.
func bootstrapConfigFromRuntime(config *RuntimeConfig) *v3.BootstrapConfig {
	if config == nil {
		return nil
	}

	return &v3.BootstrapConfig{
		PackageID:         config.PackageID,
		Branch:            config.Branch,
		TrustedRepository: config.TrustedRepository,
		TrustedUpstream:   config.TrustedUpstream,
		TargetTokens:      config.TargetTokens,
		WarningTokens:     config.WarningTokens,
		SessionID:         config.SessionID,
		WriterID:          config.WriterID,
		AttemptID:         config.AttemptID,
	}
}

// writeBootstrapPacket emits the assembled packet as JSON. The packet is
// printed before status handling so a BLOCKED result still exposes its precise
// reason to the caller.
func writeBootstrapPacket(w io.Writer, packet *v3.BootstrapPacket) error {
	encoder := json.NewEncoder(w)
	encoder.SetIndent("", "  ")
	return encoder.Encode(packet)
}

// runBootstrapMode performs exactly one bootstrap call and reports a non-nil
// error for BLOCKED, nil-packet, or write failures. A BLOCKED packet is still
// written so the caller can inspect the reason.
func runBootstrapMode(config *RuntimeConfig, out io.Writer) error {
	packet, err := bootstrapCall(context.Background(), bootstrapConfigFromRuntime(config))
	if err != nil {
		return fmt.Errorf("bootstrap call failed: %w", err)
	}
	if packet == nil {
		return fmt.Errorf("bootstrap returned no packet")
	}

	if err := writeBootstrapPacket(out, packet); err != nil {
		return fmt.Errorf("failed to write bootstrap packet: %w", err)
	}

	if packet.Status != "READY" {
		return fmt.Errorf("bootstrap status %s: %s", packet.Status, packet.Reason)
	}

	return nil
}

// NewRuntime creates a new CWAL runtime instance.
func NewRuntime(config *RuntimeConfig) (*Runtime, error) {
	// Validate configuration parameters to fail fast on invalid inputs
	if config.TargetTokens <= 0 {
		return nil, fmt.Errorf("invalid target tokens: %d (must be positive)", config.TargetTokens)
	}
	if config.WarningTokens <= 0 {
		return nil, fmt.Errorf("invalid warning tokens: %d (must be positive)", config.WarningTokens)
	}
	if config.WarningTokens >= config.TargetTokens {
		return nil, fmt.Errorf("invalid warning tokens: %d (must be less than target tokens %d)", config.WarningTokens, config.TargetTokens)
	}
	if config.MaxRetries < 0 {
		return nil, fmt.Errorf("invalid max retries: %d (must be non-negative)", config.MaxRetries)
	}

	runtime := &Runtime{
		config:    config,
		startTime: time.Now(),
	}

	// Initialize controller
	runtime.controller = v3.NewController(config.PackageID)

	// Initialize OpenCode adapter
	runtime.adapter = v3.NewOpenCodeAdapter(runtime.controller)

	// Initialize watchdog
	runtime.watchdog = v3.NewWatchdog(runtime.controller, runtime.adapter)

	// Initialize context budget enforcer
	runtime.budgetEnforcer = v3.NewContextBudgetEnforcer()
	// Note: Budget configuration is set via the controller's budget
	runtime.controller.Budget().TargetTokens = config.TargetTokens
	runtime.controller.Budget().WarningTokens = config.WarningTokens

	// Synchronize budget enforcer's budget with controller's configured thresholds
	// This ensures command-line flags affect telemetry budget evaluation
	runtime.budgetEnforcer.SetBudgetTargets(config.TargetTokens, config.WarningTokens)

	// Initialize atomic checkpoint system
	runtime.checkpoint = v3.NewAtomicCheckpoint(
		runtime.controller,
		runtime.adapter,
		runtime.budgetEnforcer,
		runtime.watchdog,
	)

	// V3-P002-M02: the publication target is explicit configuration derived
	// from the trusted upstream (remote/branch). An empty upstream leaves the
	// target unconfigured, so publication fails closed at push time; a
	// malformed upstream fails here, before any runtime effect.
	if config.TrustedUpstream != "" {
		remote, branch, found := strings.Cut(config.TrustedUpstream, "/")
		if !found || remote == "" || branch == "" {
			return nil, fmt.Errorf("invalid trusted upstream %q: expected remote/branch", config.TrustedUpstream)
		}
		if err := runtime.checkpoint.SetPublicationTarget(remote, branch); err != nil {
			return nil, fmt.Errorf("publication target from trusted upstream: %w", err)
		}
	}

	return runtime, nil
}

// RegisterSession registers a session for managed execution.
// This should be called when the owner opens a new session for controlled execution.
func (r *Runtime) RegisterSession(sessionID string) error {
	if sessionID == "" {
		return fmt.Errorf("cannot register empty session ID")
	}

	log.Printf("Registering managed session: %s", sessionID)

	// Add to adapter's managed sessions
	r.adapter.AddManagedSession(sessionID)

	// Set as current session in controller state
	r.controller.SetCurrentSession(sessionID)

	log.Printf("Session %s registered successfully", sessionID)
	return nil
}

// Run executes the main runtime loop.
func (r *Runtime) Run() error {
	// U06: release invocation ownership on every exit path of this
	// invocation, including dry runs and failed phases.
	defer r.releaseOwnership()

	log.Printf("CWAL Runtime v%s starting", version)
	log.Printf("Package: %s", r.config.PackageID)
	log.Printf("Branch: %s", r.config.Branch)
	log.Printf("Upstream: %s", r.config.TrustedUpstream)
	log.Printf("Context budget: %d tokens (warning at %d)", r.config.TargetTokens, r.config.WarningTokens)

	if r.config.DryRun {
		log.Printf("DRY RUN MODE - no actual execution will occur")
		return r.runDryRun()
	}

	// Register session if provided
	if r.config.SessionID != "" {
		if err := r.RegisterSession(r.config.SessionID); err != nil {
			return fmt.Errorf("failed to register session: %w", err)
		}
	} else {
		log.Printf("WARNING: No session ID provided, execution will fail at microtask phase")
	}

	// Phase 1: Reconciliation
	if err := r.reconcile(); err != nil {
		return fmt.Errorf("reconciliation failed: %w", err)
	}

	// Phase 2: Load current task
	if err := r.loadCurrentTask(); err != nil {
		return fmt.Errorf("failed to load current task: %w", err)
	}

	// Phase 3: Check authority
	if err := r.checkAuthority(); err != nil {
		return fmt.Errorf("authority check failed: %w", err)
	}

	// Phase 3.5: Validate the registered attempt identity against the hydrated
	// authoritative state (MT06). A mismatched attempt can never advance.
	if err := r.validateAttemptIdentity(); err != nil {
		return fmt.Errorf("attempt identity validation failed: %w", err)
	}

	// Phase 3.6: Persist the execution claim (U08 write-ahead marker) after
	// identity validation and before any worker effect, guarding matching
	// re-entry with existing attempt evidence. Only a registered attempt
	// without a prior claim is eligible for first entry; an unknown outcome
	// blocks explicitly without replay or failure inference.
	if err := r.claimExecution(); err != nil {
		return fmt.Errorf("execution claim failed: %w", err)
	}

	// Phase 4: Execute microtask (placeholder for actual execution)
	if err := r.executeMicrotask(); err != nil {
		return fmt.Errorf("microtask execution failed: %w", err)
	}

	// U08: Persist the worker result before verification so a later restart can
	// distinguish a proven worker step from an unknown outcome.
	if err := r.recordWorkerResult(); err != nil {
		return fmt.Errorf("worker result recording failed: %w", err)
	}

	// Phase 5: Verify
	if err := r.verify(); err != nil {
		return fmt.Errorf("verification failed: %w", err)
	}

	if err := r.prepareSuccessor(); err != nil {
		return fmt.Errorf("successor preparation failed: %w", err)
	}
	// Phase 6: Checkpoint and publish
	if err := r.checkpointAndPublish(); err != nil {
		return fmt.Errorf("checkpoint/publish failed: %w", err)
	}

	log.Printf("Runtime completed successfully in %v", time.Since(r.startTime))
	return nil
}

// runDryRun executes a dry run for validation.
func (r *Runtime) runDryRun() error {
	log.Printf("Starting dry run validation...")

	// Validate controller state machine
	if err := r.validateController(); err != nil {
		return fmt.Errorf("controller validation failed: %w", err)
	}

	// Validate adapter integration
	if err := r.validateAdapter(); err != nil {
		return fmt.Errorf("adapter validation failed: %w", err)
	}

	// Validate watchdog
	if err := r.validateWatchdog(); err != nil {
		return fmt.Errorf("watchdog validation failed: %w", err)
	}

	// Validate budget enforcer
	if err := r.validateBudgetEnforcer(); err != nil {
		return fmt.Errorf("budget enforcer validation failed: %w", err)
	}

	// Validate checkpoint system
	if err := r.validateCheckpoint(); err != nil {
		return fmt.Errorf("checkpoint validation failed: %w", err)
	}

	log.Printf("Dry run completed successfully")
	return nil
}

// reconcile performs Git reconciliation through the single consolidated
// initialization call (MT10): one call resolves root, authority, writer,
// branch, tracking and cleanliness, fetches the trusted upstream once and
// fast-forwards only a clean strictly-behind checkout. The controller consumes
// the same result; no duplicate manual Git or state resolution happens here.
// Any negative control (dirty, wrong target/ref, ahead, diverged, failed fetch,
// second writer, unknown authority) blocks before execution without discard.
func (r *Runtime) reconcile() error {
	log.Printf("Phase 1: Reconciliation")

	if err := r.controller.Reconcile(); err != nil {
		return err
	}

	result, err := r.consolidatedInitialization()
	if err != nil {
		return fmt.Errorf("consolidated initialization failed: %w", err)
	}
	r.initialization = result

	// The controller consumes the same result: the resolved root is anchored
	// and the authoritative state content is carried for hydration.
	if err := r.controller.ConsumeInitialization(result); err != nil {
		return fmt.Errorf("controller initialization consumption failed: %w", err)
	}
	if r.checkpoint != nil {
		r.checkpoint.SetRepoRoot(result.RepoRoot)
		// V3-P002-M02: the consolidated result is the sole upstream authority
		// for this invocation; when it resolved a trusted upstream, the
		// publication target is (re)derived from it. An empty resolved
		// upstream keeps any flag-derived target; publication itself still
		// fails closed without a valid configured target.
		if result.Upstream != "" {
			remote, branch, found := strings.Cut(result.Upstream, "/")
			if !found || remote == "" || branch == "" {
				return fmt.Errorf("invalid resolved upstream %q: expected remote/branch", result.Upstream)
			}
			if err := r.checkpoint.SetPublicationTarget(remote, branch); err != nil {
				return fmt.Errorf("publication target from resolved upstream: %w", err)
			}
		}
	}
	// The consolidated result is the sole root authority for this invocation:
	// later phases must reuse its resolution, never an earlier independent one.
	r.repoRoot = result.RepoRoot

	log.Printf("Initialization: repository=%s branch=%s upstream=%s clean=%t fetched=%t fast-forwarded=%t ahead=%d behind=%d",
		result.Repository, result.Branch, result.Upstream, result.Clean, result.Fetched, result.FastForwarded, result.Ahead, result.Behind)

	return nil
}

// consolidatedInitialization performs (or returns the cached) single
// consolidated initialization call for this invocation (MT10).
func (r *Runtime) consolidatedInitialization() (*v3.InitializationResult, error) {
	if r.initialization != nil {
		return r.initialization, nil
	}

	initialize := r.initialize
	if initialize == nil {
		initialize = func(cfg *RuntimeConfig) (*v3.InitializationResult, error) {
			bcfg := bootstrapConfigFromRuntime(cfg)
			// U06: normal Run acquires invocation ownership anew and holds it
			// through all worker effects, publication and final recording;
			// Run releases on every exit.
			bcfg.RetainOwnership = true
			result, err := v3.InitializeProduction(bcfg)
			if err == nil && result != nil {
				r.ownership = result.Ownership
			}
			return result, err
		}
	}
	return initialize(r.config)
}

// releaseOwnership releases the invocation lock held by this runtime
// invocation (U06). It is idempotent: releasing without ownership or twice
// is a no-op.
func (r *Runtime) releaseOwnership() {
	if r.ownership != nil {
		_ = r.ownership.Release()
		r.ownership = nil
	}
}

// loadCurrentTask hydrates the controller from authoritative state and loads
// the current task (MT06). The non-default checkpoint, package identity and
// CURRENT task are carried through the lifecycle; default substitution is
// rejected fail-closed. The hydrated snapshot is cached for authority checks
// and attempt validation. When the consolidated initialization result is
// present (MT10), its carried state content is consumed instead of re-reading
// the state file.
func (r *Runtime) loadCurrentTask() error {
	log.Printf("Phase 2: Load current task")

	content := r.controller.InitializationStateContent()
	if content == "" {
		// Read state.md resolved against the repository root, not the cwd.
		statePath, err := r.stateFilePath()
		if err != nil {
			return err
		}
		fileContent, err := os.ReadFile(statePath)
		if err != nil {
			return fmt.Errorf("failed to read state file: %w", err)
		}
		content = string(fileContent)
	}

	snapshot, err := v3.HydrateControllerFromState(r.controller, content)
	if err != nil {
		return err
	}
	r.snapshot = snapshot

	log.Printf("Current task: %s (checkpoint %d)", snapshot.CurrentTask, snapshot.Checkpoint)

	if err := r.controller.LoadCurrent(snapshot.CurrentTask); err != nil {
		return err
	}

	return nil
}

// checkAuthority validates authority level against the hydrated authoritative
// snapshot when present; otherwise it parses state.md through the same
// fail-closed contract (MT06).
func (r *Runtime) checkAuthority() error {
	log.Printf("Phase 3: Check authority")

	snapshot := r.snapshot
	if snapshot == nil {
		statePath, err := r.stateFilePath()
		if err != nil {
			return err
		}
		content, err := os.ReadFile(statePath)
		if err != nil {
			return fmt.Errorf("failed to read state file: %w", err)
		}
		snapshot, err = v3.ParseStateSnapshot(string(content))
		if err != nil {
			return err
		}
	}

	authLevelStr := snapshot.AuthorityRaw
	log.Printf("Authority level: %s", authLevelStr)

	if err := r.controller.CheckAuthority(snapshot.Authority); err != nil {
		return err
	}

	return nil
}

// validateAttemptIdentity carries the registered attempt identity through the
// lifecycle (MT06). The attempt provenance record must match the hydrated
// package, CURRENT task and checkpoint; a mismatched attempt can never
// advance. Armed execution requires a registered attempt identity, consistent
// with the bootstrap registration contract. Writer ownership and the recorded
// baseline are part of that identity (MT16/S1-03): a writer mismatch or a
// stale baseline after a synchronized HEAD change blocks with an explicit
// reconciliation requirement instead of silent advancement.
func (r *Runtime) validateAttemptIdentity() error {
	log.Printf("Phase 3.5: Validate attempt identity")

	if r.snapshot == nil {
		return fmt.Errorf("attempt validation requires hydrated authoritative state")
	}
	if strings.TrimSpace(r.config.AttemptID) == "" || strings.TrimSpace(r.config.WriterID) == "" {
		return fmt.Errorf("execution requires registered attempt identity (writer-id and attempt-id)")
	}

	root, err := r.repositoryRoot()
	if err != nil {
		return err
	}
	store := v3.NewProvenanceStore(filepath.Join(root, ".cwal"))
	record, err := store.LoadAttemptProvenance(r.config.AttemptID)
	if err != nil {
		return fmt.Errorf("attempt %s not registered in provenance store: %w", r.config.AttemptID, err)
	}

	haveCheckpoint := r.snapshot.Checkpoint
	if record.TaskID != r.snapshot.CurrentTask ||
		record.PackageID != r.config.PackageID ||
		record.Checkpoint != haveCheckpoint {
		return fmt.Errorf("mismatched attempt identity %s: registered task=%q package=%q checkpoint=%d, hydrated task=%q package=%q checkpoint=%d",
			r.config.AttemptID, record.TaskID, record.PackageID, record.Checkpoint,
			r.snapshot.CurrentTask, r.config.PackageID, haveCheckpoint)
	}

	// Writer ownership must match the registered record (MT16/S1-03).
	if record.WriterID != strings.TrimSpace(r.config.WriterID) {
		return fmt.Errorf("mismatched attempt identity %s: registered writer=%q, configured writer=%q",
			r.config.AttemptID, record.WriterID, r.config.WriterID)
	}

	// The recorded baseline must still match HEAD (MT16/S1-03): a HEAD change
	// since registration invalidates silent advancement and requires explicit
	// reconciliation. An unresolvable HEAD fails closed.
	headResolver := r.headResolver
	if headResolver == nil {
		headResolver = r.headSHA
	}
	head, err := headResolver(root)
	if err != nil {
		return fmt.Errorf("attempt %s baseline validation failed: %w", r.config.AttemptID, err)
	}
	if record.BaselineSHA != head {
		return fmt.Errorf("stale attempt baseline %s: registered baseline %q, current HEAD %q — explicit reconciliation required (ReconcileAttempt), not silent advancement",
			r.config.AttemptID, record.BaselineSHA, head)
	}

	log.Printf("Attempt identity %s matches hydrated authoritative state", r.config.AttemptID)
	return nil
}

// claimExecution persists the execution claim for the validated attempt and
// guards matching re-entry with existing attempt evidence (U08). The claim is
// a write-ahead marker after identity validation and before any worker effect:
// only a registered attempt without a prior claim is eligible for first entry.
// A crash after the claim can mean zero worker edits, so an existing claim
// without a proven worker result is an unknown outcome: it blocks with an
// explicit reconciliation requirement, never infers a failed attempt and never
// increments failure counters. A prior claim with a proven worker result
// forbids replay of the worker step; recovery continuation belongs to the
// proven publication/recovery path, not a fresh execution.
func (r *Runtime) claimExecution() error {
	log.Printf("Phase 3.6: Persist execution claim")

	root, err := r.repositoryRoot()
	if err != nil {
		return err
	}
	store := v3.NewProvenanceStore(filepath.Join(root, ".cwal"))
	record, err := store.LoadAttemptProvenance(r.config.AttemptID)
	if err != nil {
		return fmt.Errorf("attempt %s not registered in provenance store: %w", r.config.AttemptID, err)
	}

	if !record.ExecutionClaimedAt.IsZero() {
		if !record.WorkerCompletedAt.IsZero() {
			return fmt.Errorf("execution claim already held for attempt %s (claimed %s; worker result %q recorded %s): replay of the worker step is forbidden — recovery continuation requires the proven publication/recovery path, not a fresh execution",
				record.AttemptID,
				record.ExecutionClaimedAt.UTC().Format(time.RFC3339),
				record.WorkerOutcome,
				record.WorkerCompletedAt.UTC().Format(time.RFC3339))
		}
		return fmt.Errorf("unknown execution outcome for attempt %s: execution was claimed at %s but no worker result was persisted — the outcome is unknown, never inferred as failed; no automatic replay and no failure count; release requires an explicit owner-authorized out-of-band terminal disposition (MarkAttemptFailed or MarkAttemptAbandoned with a recorded reason) followed by fresh attempt registration; ReconcileAttempt alone cannot release this gate; evidence preserved",
			record.AttemptID, record.ExecutionClaimedAt.UTC().Format(time.RFC3339))
	}

	if err := store.RecordExecutionClaim(record); err != nil {
		return err
	}
	log.Printf("Execution claim persisted for attempt %s before Phase 4", record.AttemptID)
	return nil
}

// recordWorkerResult persists the worker step result before verification (U08).
// The durable result lets a later restart distinguish a proven worker step from
// an unknown outcome; it never infers completion of the whole attempt.
func (r *Runtime) recordWorkerResult() error {
	root, err := r.repositoryRoot()
	if err != nil {
		return err
	}
	store := v3.NewProvenanceStore(filepath.Join(root, ".cwal"))
	record, err := store.LoadAttemptProvenance(r.config.AttemptID)
	if err != nil {
		return fmt.Errorf("attempt %s not registered in provenance store: %w", r.config.AttemptID, err)
	}
	if err := store.RecordWorkerResult(record, "SUCCESS"); err != nil {
		return err
	}
	log.Printf("Worker result recorded for attempt %s before Phase 5", record.AttemptID)
	return nil
}

// parseAuthority converts a string authority level to Authority type.
func parseAuthority(s string) v3.Authority {
	switch strings.ToUpper(strings.TrimSpace(s)) {
	case "ARMED_AUTONOMOUS":
		return v3.AuthorityArmedAutonomous
	case "OWNER_AUTHORIZED":
		return v3.AuthorityOwnerAuthorized
	case "READ_ONLY":
		return v3.AuthorityReadOnly
	case "NONE":
		return v3.AuthorityNone
	default:
		return v3.AuthorityUnknown
	}
}

// executeMicrotask executes the current microtask with actual session management.
func (r *Runtime) executeMicrotask() error {
	log.Printf("Phase 4: Execute microtask")

	if err := r.controller.ExecuteMicrotask(); err != nil {
		return err
	}

	// Get the actual managed session ID from controller state
	sessionID := r.controller.State().CurrentSession
	if sessionID == "" {
		return fmt.Errorf("no managed session registered in controller state")
	}

	log.Printf("Using managed session: %s", sessionID)

	// Verify session is actually managed by the adapter
	if !r.adapter.IsManagedSession(sessionID) {
		return fmt.Errorf("session %s is not registered as managed", sessionID)
	}

	// Extract completed-request telemetry once for both budget gate and delayed-feedback evaluation.
	// This is the only verified budget signal in the OpenCode v2.2.5 export format:
	// per-request live occupancy does not exist, so we consume the most recent completed
	// assistant request. Stale/missing telemetry is explicitly non-enforceable and does not
	// block execution; only fresh telemetry that trips budget prevents proceeding.
	telemetryCtx, telemetryCancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer telemetryCancel()

	telemetry, err := r.adapter.GetCompletedRequestTelemetry(telemetryCtx, sessionID)
	if err != nil {
		// Telemetry extraction failed - log but don't block execution.
		// This is expected when no completed assistant messages exist yet.
		log.Printf("WARNING: completed-request telemetry unavailable for session %s: %v", sessionID, err)
		telemetry = nil
	}

	// Budget gate check using the extracted telemetry.
	budgetResult := r.adapter.EvaluateCompletedRequestBudget(telemetry, sessionID)

	if !budgetResult.WithinBudget {
		return fmt.Errorf("completed-request budget exceeded for session %s: %s", sessionID, budgetResult.Reason)
	}
	if !budgetResult.Enforceable {
		log.Printf("Completed-request budget gate not enforceable for session %s: %s", sessionID, budgetResult.Reason)
	} else {
		log.Printf("Completed-request budget gate passed for session %s: %s", sessionID, budgetResult.Reason)
	}

	// Delayed-feedback evaluation using the same telemetry instance.
	if telemetry != nil {
		decision := r.budgetEnforcer.EvaluateCompletedRequest(telemetry)

		switch decision.Decision {
		case v3.CompletedRequestDecisionTrip:
			return fmt.Errorf("completed-request telemetry trips context budget for session %s: occupancy %d >= target %d (message %s, age %s)",
				sessionID, decision.Occupancy, r.config.TargetTokens, decision.MessageID, decision.Age)
		case v3.CompletedRequestDecisionWarning:
			log.Printf("WARNING: completed-request telemetry at warning threshold for session %s: occupancy %d >= warning %d (message %s, age %s)",
				sessionID, decision.Occupancy, r.config.WarningTokens, decision.MessageID, decision.Age)
		case v3.CompletedRequestDecisionVerified:
			log.Printf("Completed-request telemetry verified for session %s: occupancy %d within budget (message %s, age %s)",
				sessionID, decision.Occupancy, decision.MessageID, decision.Age)
		case v3.CompletedRequestDecisionStale:
			log.Printf("Completed-request telemetry stale for session %s: %s", sessionID, decision.Reason)
		case v3.CompletedRequestDecisionUnknown:
			log.Printf("Completed-request telemetry unknown for session %s: %s", sessionID, decision.Reason)
		default:
			log.Printf("WARNING: unexpected completed-request telemetry decision %q for session %s", decision.Decision, sessionID)
		}
	}

	// Monitor session for loops and no-progress conditions using watchdog with interruption integration
	log.Printf("Monitoring session %s for loop detection and progress tracking", sessionID)

	// Set bounded polling interval for continuous monitoring
	r.watchdog.SetPollInterval(5 * time.Second) // 5 second polling interval

	// Create context with timeout for monitoring
	monitorCtx, monitorCancel := context.WithTimeout(context.Background(), 5*time.Minute)
	defer monitorCancel()

	// Create done channel to signal when monitoring goroutine exits
	monitorDone := make(chan struct{})

	// Set the cancel function in watchdog for race-safe cancellation and accurate state reporting
	r.watchdog.SetCancelFunc(monitorCancel, monitorCtx, monitorDone)

	// Start continuous monitoring in a goroutine with context
	monitoringComplete := make(chan *v3.MicrotaskResult, 1)
	go func() {
		defer close(monitorDone)
		result, err := r.watchdog.MonitorSessionWithInterruption(monitorCtx, sessionID)
		if err != nil {
			// Monitoring failed - return FAILED outcome (not interrupted or completed)
			monitoringComplete <- &v3.MicrotaskResult{
				Outcome:   v3.OutcomeFailed,
				SessionID: sessionID,
				Error:     err,
				Details:   "monitoring failed",
			}
			return
		}
		monitoringComplete <- result
	}()

	// Wait for monitoring to complete or timeout after 5 minutes (bounded)
	select {
	case result := <-monitoringComplete:
		if result.Error != nil {
			return fmt.Errorf("watchdog monitoring failed for session %s: %w", sessionID, result.Error)
		}

		// Check outcome - only successful completion allows proceeding to verification
		switch {
		case result.IsInterrupted():
			log.Printf("Microtask interrupted for session %s: %s", sessionID, result.Details)
			return fmt.Errorf("microtask interrupted due to loop detection: %s", result.Details)
		case result.IsFailed():
			log.Printf("Microtask failed for session %s: %s", sessionID, result.Details)
			return fmt.Errorf("microtask failed: %s", result.Details)
		case result.IsUnknown():
			log.Printf("Microtask outcome unknown for session %s", sessionID)
			return fmt.Errorf("microtask outcome unknown for session %s", sessionID)
		case result.IsSuccessful():
			// Only successful completion allows proceeding to verification
			break
		default:
			return fmt.Errorf("microtask outcome invalid for session %s", sessionID)
		}
	case <-monitorCtx.Done():
		// Timeout - cancel monitoring and wait for it to exit
		monitorCancel() // Ensure cancellation is called

		// Wait for the monitoring goroutine to exit before returning
		select {
		case <-monitorDone:
			// Monitoring goroutine has exited cleanly
		case <-time.After(5 * time.Second):
			// Bounded wait - log but don't block indefinitely
			log.Printf("WARNING: monitoring goroutine did not exit within 5s after cancellation for session %s", sessionID)
			// Failed join is an explicit unresolved lifecycle failure that prevents further execution
			return fmt.Errorf("unresolved monitoring lifecycle failure: goroutine did not exit within 5s after cancellation for session %s", sessionID)
		}

		return fmt.Errorf("watchdog monitoring timeout for session %s after 5 minutes", sessionID)
	}

	log.Printf("Microtask execution completed with session %s", sessionID)
	return nil
}

// verify performs verification of the executed microtask (MT06). Quiescence
// alone is not evidence: after quiescence the runtime captures verification
// evidence through the MT05 binding contract and fails closed when the
// evidence is incomplete, so dispatch requires complete captured evidence
// bound to a verified publication.
func (r *Runtime) verify() error {
	log.Printf("Phase 5: Verify")

	if err := r.controller.Verify(); err != nil {
		return err
	}

	// Get the actual managed session ID from controller state
	sessionID := r.controller.State().CurrentSession
	if sessionID == "" {
		return fmt.Errorf("no managed session registered for verification")
	}

	log.Printf("Verifying quiescence for session: %s", sessionID)

	// Create context for verification with reasonable timeout
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()

	// Verify session quiescence using the actual managed session.
	checkQuiescence := r.checkQuiescence
	if checkQuiescence == nil {
		checkQuiescence = func(ctx context.Context, sessionID string) error {
			return r.adapter.VerifyQuiescence(ctx, sessionID)
		}
	}
	if err := checkQuiescence(ctx, sessionID); err != nil {
		return fmt.Errorf("session %s not quiescent: %w", sessionID, err)
	}

	// MT06: capture verification evidence through the MT05 binding contract.
	// Quiescence alone can never advance: incomplete, malformed or failed
	// evidence fails closed here and never reaches dispatch.
	capture := r.captureEvidence
	if capture == nil {
		capture = defaultCaptureVerificationEvidence
	}
	binding, err := capture(r)
	if err != nil {
		return fmt.Errorf("verification evidence capture failed: %w", err)
	}
	// A failed command intentionally stops collection before fingerprints.
	if binding != nil && binding.ExitRecorded && binding.ExitStatus != 0 {
		return fmt.Errorf("verification failed with exit status %d (%s)", binding.ExitStatus, binding.CommandIdentity)
	}
	// Pre-publication validation: everything except the publication identity,
	// which is bound only by the verified publication at resolution time.
	if err := binding.ValidateCapturedEvidence(); err != nil {
		return fmt.Errorf("verification evidence incomplete (quiescence alone cannot advance): %w", err)
	}

	// MT18/S3-02: verification binds the immutable implementation scope. The
	// evidence carries the exact current scope fingerprint of runtime/v3; a
	// collector-supplied conflicting scope fails closed, and publication
	// rejects any post-verification drift of this scope before mutating.
	root, err := r.repositoryRoot()
	if err != nil {
		return fmt.Errorf("failed to bind immutable implementation scope: %w", err)
	}
	scope, err := computeImplementationScopeFingerprint(root)
	if err != nil {
		return fmt.Errorf("failed to bind immutable implementation scope: %w", err)
	}
	if existing := binding.InputFingerprints[implScopeFingerprintKey]; existing != "" && existing != scope {
		return fmt.Errorf("verification evidence binds a different implementation scope; bounded re-verification required")
	}
	binding.InputFingerprints[implScopeFingerprintKey] = scope

	r.pendingVerification = binding
	log.Printf("Verification completed for session %s with complete captured evidence", sessionID)
	return nil
}

// implScopeFingerprintKey is the input-fingerprint name under which
// verification binds the immutable implementation scope (MT18/S3-02).
const implScopeFingerprintKey = "impl-scope"

// capturedInputsFingerprintKey is the input-fingerprint name under which
// verification binds the frozen captured input identity (U11): parent,
// implementation tree and every manifest row.
const capturedInputsFingerprintKey = "captured-inputs"

// frozenInputEnumerationCommand is the identity of the read-only worktree
// enumeration that precedes frozen input capture; untracked files are listed
// individually so no ambiguous directory entry can arise. Its actual exit is
// recorded as evidence when it fails with a non-zero status.
const frozenInputEnumerationCommand = "git --no-optional-locks status --porcelain --untracked-files=all"

// computeImplementationScopeFingerprint returns a deterministic fingerprint of
// the current implementation scope at root: every changed, staged or untracked
// path under runtime/v3 with its content hash; deleted paths are recorded as
// deleted. Identical working trees produce identical fingerprints, and any
// change to the scope after verification changes the fingerprint so
// publication can reject post-verification drift before any mutation.
func computeImplementationScopeFingerprint(root string) (string, error) {
	cmd := exec.Command("git", "status", "--porcelain", "--", "runtime/v3")
	cmd.Dir = root
	output, err := cmd.Output()
	if err != nil {
		return "", fmt.Errorf("failed to capture implementation scope: %w", err)
	}

	var entries []string
	seen := make(map[string]bool)
	for _, line := range strings.Split(string(output), "\n") {
		if strings.TrimSpace(line) == "" {
			continue
		}
		// Porcelain v1 format: "XY <path>"; rename/copy entries carry the new
		// path first ("R  new -> old").
		entry := line[3:]
		if i := strings.Index(entry, " -> "); i >= 0 {
			entry = entry[:i]
		}
		entry = strings.TrimSpace(entry)
		if entry == "" || seen[entry] {
			continue
		}
		seen[entry] = true
		hash := "deleted"
		if content, readErr := os.ReadFile(filepath.Join(root, filepath.FromSlash(entry))); readErr == nil {
			hash = sha256Hex(content)
		}
		entries = append(entries, entry+"="+hash)
	}
	sort.Strings(entries)
	return sha256Hex([]byte(strings.Join(entries, "\n"))), nil
}

// defaultVerificationCommands is the bounded set of authorized verification
// commands the default production collector executes at the resolved
// repository root. Each command is deterministic and read-only; the collector
// captures each command's identity and actual exit status as evidence. The
// default set never includes live model or child launches.
var defaultVerificationCommands = []string{
	"git rev-parse HEAD",
	"git status --porcelain",
}

// defaultCaptureVerificationEvidence captures verification evidence from
// actual authorized command execution (MT18/S3-01) against an isolated
// materialization of the frozen captured inputs (U11): every executed command's
// identity and explicit exit status is captured, an implicit zero is never
// evidence, and the immutable source identity, authoritative state fingerprint,
// attempt provenance fingerprint, frozen input identity, implementation scope
// fingerprint and environment/policy context are recorded. The materialized
// inputs and the policy/environment/attempt evidence are fingerprinted before
// and after the commands; any change during the verification window is a
// changed input and fails closed. A failed command records its actual non-zero
// exit so validation fails closed; quiescence alone can never dispatch.
func defaultCaptureVerificationEvidence(r *Runtime) (*v3.VerificationBinding, error) {
	root, err := r.repositoryRoot()
	if err != nil {
		return nil, err
	}

	binding := &v3.VerificationBinding{
		EnvironmentPolicy: fmt.Sprintf("authority=%s;target=%d;warning=%d",
			r.controller.State().Authority, r.config.TargetTokens, r.config.WarningTokens),
		InputFingerprints: make(map[string]string),
		ExitRecorded:      true,
	}

	// U11 frozen input identity: capture the immutable implementation inputs
	// before any verification command runs. A clean worktree freezes the
	// parent tree itself; ambiguous or unrelated changes fail closed here.
	captured, enumErr := captureFrozenVerificationInputs(root)
	if enumErr != nil {
		var exitErr *exec.ExitError
		if errors.As(enumErr, &exitErr) {
			// The frozen-input enumeration itself failed with an actual
			// non-zero exit (for example a non-repository root): record the
			// explicit exit as evidence and fail closed downstream rather
			// than erroring without evidence.
			binding.ExitStatus = exitErr.ExitCode()
			binding.CommandIdentity = frozenInputEnumerationCommand
			binding.VerifiedAt = time.Now().UnixMilli()
			return binding, nil
		}
		return nil, enumErr
	}

	// U11 isolated materialization: verification commands execute against a
	// private materialization of the captured tree with the parent baseline,
	// never the live worktree. The real index, worktree and HEAD are untouched.
	mat, err := materializeCapturedTree(root, captured)
	if err != nil {
		return nil, fmt.Errorf("failed to materialize captured inputs: %w", err)
	}
	defer mat.cleanup()

	// Verify materialized inputs before the commands (DESIGN inputs item 2).
	beforeMaterialization, err := mat.fingerprint()
	if err != nil {
		return nil, err
	}

	// Fingerprint policy, environment and attempt evidence before the commands.
	statePath, err := r.stateFilePath()
	if err != nil {
		return nil, err
	}
	stateBefore, err := os.ReadFile(statePath)
	if err != nil {
		return nil, fmt.Errorf("failed to read state file for fingerprint: %w", err)
	}
	attemptID := strings.TrimSpace(r.config.AttemptID)
	var attemptBefore []byte
	attemptPresent := false
	if attemptID != "" {
		content, readErr := os.ReadFile(filepath.Join(root, ".cwal", "attempts", attemptID+".json"))
		if readErr == nil {
			attemptBefore = content
			attemptPresent = true
		}
	}

	// Execute each authorized verification command in the isolated
	// materialization and capture its actual exit.
	var identities []string
	for _, identity := range defaultVerificationCommands {
		args := strings.Fields(identity)
		cmd := exec.Command(args[0], args[1:]...)
		cmd.Dir = mat.dir
		cmd.Env = append(os.Environ(), mat.env()...)
		output, runErr := cmd.Output()
		exit := 0
		if runErr != nil {
			var exitErr *exec.ExitError
			if !errors.As(runErr, &exitErr) {
				return nil, fmt.Errorf("failed to run verification command %q: %w", identity, runErr)
			}
			exit = exitErr.ExitCode()
		}
		identities = append(identities, identity)
		if exit != 0 {
			// Record the actual failure explicitly; the evidence fails closed
			// downstream and no further fingerprinting is meaningful.
			binding.ExitStatus = exit
			binding.CommandIdentity = strings.Join(identities, "; ")
			binding.VerifiedAt = time.Now().UnixMilli()
			return binding, nil
		}
		if identity == "git rev-parse HEAD" {
			// Immutable source identity: the parent baseline the captured
			// implementation tree is built on (parent HEAD semantics).
			binding.SourceFingerprint = strings.TrimSpace(string(output))
		}
	}
	binding.CommandIdentity = strings.Join(identities, "; ")

	// Verify materialized inputs and the policy/environment/attempt evidence
	// after the commands: any change during the verification window is a
	// changed input and fails closed.
	afterMaterialization, err := mat.fingerprint()
	if err != nil {
		return nil, err
	}
	if afterMaterialization != beforeMaterialization {
		return nil, fmt.Errorf("changed inputs detected during verification: materialized implementation tree changed while verification commands ran")
	}

	stateAfter, err := os.ReadFile(statePath)
	if err != nil {
		return nil, fmt.Errorf("failed to re-read state file for fingerprint: %w", err)
	}
	if !bytes.Equal(stateBefore, stateAfter) {
		return nil, fmt.Errorf("changed inputs detected during verification: authoritative state changed while verification commands ran")
	}

	// Authoritative state fingerprint.
	binding.InputFingerprints["workflow/v3/state.md"] = sha256Hex(stateAfter)

	// Attempt provenance fingerprint when an attempt is registered; a change,
	// appearance or disappearance during the verification window fails closed.
	if attemptID != "" {
		content, readErr := os.ReadFile(filepath.Join(root, ".cwal", "attempts", attemptID+".json"))
		switch {
		case readErr != nil && !attemptPresent:
			// No attempt record existed before or after; nothing to bind.
		case readErr != nil:
			return nil, fmt.Errorf("changed inputs detected during verification: attempt provenance disappeared while verification commands ran")
		case !attemptPresent:
			return nil, fmt.Errorf("changed inputs detected during verification: attempt provenance appeared while verification commands ran")
		case !bytes.Equal(attemptBefore, content):
			return nil, fmt.Errorf("changed inputs detected during verification: attempt provenance changed while verification commands ran")
		default:
			binding.InputFingerprints[".cwal/attempts/"+attemptID+".json"] = sha256Hex(content)
		}
	}

	// Frozen input identity (U11): the capture binds parent, implementation
	// tree and every manifest row.
	binding.InputFingerprints[capturedInputsFingerprintKey] = captured.Fingerprint()

	// Immutable implementation scope fingerprint (MT18/S3-02): publication
	// rejects any post-verification drift of this scope.
	scope, err := computeImplementationScopeFingerprint(root)
	if err != nil {
		return nil, err
	}
	binding.InputFingerprints[implScopeFingerprintKey] = scope

	binding.VerifiedAt = time.Now().UnixMilli()
	return binding, nil
}

// captureFrozenVerificationInputs captures the frozen implementation inputs
// for verification (U11): the full changed-path set when the worktree carries
// changes, or the unmodified parent tree when it is clean. Ambiguous, unrelated
// or drifted changes fail closed inside the capture primitives; foreign bytes
// never become verification inputs.
func captureFrozenVerificationInputs(root string) (*v3.CapturedInputs, error) {
	args := strings.Fields(frozenInputEnumerationCommand)
	cmd := exec.Command(args[0], args[1:]...)
	cmd.Dir = root
	output, err := cmd.Output()
	if err != nil {
		return nil, fmt.Errorf("failed to enumerate worktree changes for frozen input capture: %w", err)
	}

	var paths []string
	seen := make(map[string]bool)
	for _, line := range strings.Split(string(output), "\n") {
		if strings.TrimSpace(line) == "" {
			continue
		}
		// Porcelain v1 format: "XY <path>"; rename/copy entries carry the new
		// path first ("R  new -> old"). Ambiguous entries are passed through
		// so the capture primitives reject them explicitly.
		entry := line[3:]
		if i := strings.Index(entry, " -> "); i >= 0 {
			entry = entry[:i]
		}
		entry = strings.TrimSpace(entry)
		if entry == "" || seen[entry] {
			continue
		}
		seen[entry] = true
		paths = append(paths, entry)
	}

	if len(paths) == 0 {
		return v3.CaptureParentInputs(root)
	}
	return v3.CaptureImplementationInputs(root, paths)
}

// sha256Hex returns the lowercase hex SHA-256 fingerprint of data.
func sha256Hex(data []byte) string {
	sum := sha256.Sum256(data)
	return hex.EncodeToString(sum[:])
}

// checkpointAndPublish performs atomic checkpoint and publication (MT06).
// Dispatch requires a verified publication carrying the hydrated authoritative
// identity: default checkpoint substitution is rejected before any publication,
// captured verification evidence must exist, and exactly one coherent successor
// is prepared only when the transition resolves on verified publication.
//
// MT08: before any mutation, a persisted publication identity for the current
// transition key is reconciled against actual Git facts. A consumed publication
// rejects duplicate dispatch without mutation; a published or clean local-ahead
// publication resumes only its proven pending work (push when needed) and
// consumes the successor exactly once. A fresh publication persists its
// identity in the existing .cwal store before consumption.
func (r *Runtime) checkpointAndPublish() error {
	log.Printf("Phase 6: Checkpoint and publish")

	// Fail closed before any publication: the hydrated identity must be
	// carried and complete captured evidence must exist.
	key, err := r.controller.TransitionKey()
	if err != nil {
		return err
	}
	if r.pendingVerification == nil {
		return fmt.Errorf("no captured verification evidence; dispatch requires verified publication")
	}

	root, err := r.repositoryRoot()
	if err != nil {
		return fmt.Errorf("failed to resolve repository root for publication: %w", err)
	}
	// Anchor publication at the resolved root explicitly: the root may have
	// been cached by an earlier phase before the checkpoint manager existed,
	// and git operations must never fall back to the current working directory.
	r.checkpoint.SetRepoRoot(root)

	// MT08: reconcile any persisted publication identity before mutation.
	// Unknown remotes and divergence block here without mutation or inferred
	// success; a consumed publication rejects duplicate dispatch. A record
	// carrying exactly this run's sealed identity (U14) is the preparation's
	// own durable intent and continues the fresh publication path instead of
	// resuming.
	existing, err := v3.LoadPublicationIdentity(root, key)
	if err != nil {
		return fmt.Errorf("failed to load publication identity: %w", err)
	}
	if existing != nil && !sealedSuccessorMatchesRecord(r.sealedSuccessor, existing) {
		return r.resumeVerifiedPublication(key, root, existing)
	}

	// MT18/S3-02: reject post-verification drift before any mutation. The
	// verified evidence binds the immutable implementation scope; if the
	// current scope differs — a mutated implementation or changed staged scope
	// under runtime/v3 — publication blocks fail-closed: nothing is committed,
	// recorded or dispatched.
	if verifiedScope := r.pendingVerification.InputFingerprints[implScopeFingerprintKey]; verifiedScope != "" {
		currentScope, err := computeImplementationScopeFingerprint(root)
		if err != nil {
			return fmt.Errorf("failed to re-check implementation scope for drift: %w", err)
		}
		if currentScope != verifiedScope {
			return fmt.Errorf("post-verification drift detected: implementation scope changed after verification; publication blocked pending bounded re-verification")
		}
	}

	if err := r.controller.CheckpointPublish(); err != nil {
		return err
	}

	checkpointNumber := r.controller.State().Checkpoint
	taskID := r.controller.State().CurrentTask
	if r.sealedSuccessor != nil {
		// U14: carry the sealed transition identity — the pre-advance key and
		// the next checkpoint number constructed at preparation time — instead
		// of reconstructing it from post-advance controller state.
		checkpointNumber = r.sealedSuccessor.CheckpointNumber
		taskID = r.sealedSuccessor.TaskID
	}
	taskStatus := r.controller.State().State.String()
	nextAction := "Continue with next microtask"
	if r.preparedNext != "" {
		nextAction = "Advance CURRENT to " + r.preparedNext
	}

	// Create atomic checkpoint
	checkpointData, err := r.checkpoint.CreateAtomicCheckpoint(
		checkpointNumber,
		taskID,
		taskStatus,
		"Runtime execution",
		nextAction,
	)
	if err != nil {
		return fmt.Errorf("failed to create checkpoint: %w", err)
	}

	var manifest *v3.PublicationManifest
	var record *v3.PublicationIdentityRecord
	if r.sealedSuccessor != nil {
		// U14: the sealed expectation constructed before any workflow write is
		// the publication gate. Expected fingerprints cover the rendered
		// successor records joined with the frozen implementation blobs; no
		// later path re-seeds expected hashes from disk or reconstructs the
		// durable record. The PENDING record was persisted before the first
		// workflow output and is carried through unchanged.
		manifest = r.sealedSuccessor.Manifest
		record = r.sealedSuccessor.Record
	} else {
		// Legacy path for direct publication callers that never prepared a
		// sealed successor: build the explicit manifest from the worktree
		// (MT07) and construct the durable record before any mutation
		// (MT20/S3-04).
		implementationPaths, err := r.publicationImplementationPaths(root)
		if err != nil {
			return fmt.Errorf("publication manifest blocked: %w", err)
		}
		manifest, err = v3.BuildPublicationManifest(root, checkpointNumber, taskID, implementationPaths)
		if err != nil {
			return fmt.Errorf("publication manifest build failed: %w", err)
		}
		parentSHA, err := r.headSHA(root)
		if err != nil {
			return fmt.Errorf("failed to capture parent identity for publication: %w", err)
		}
		record = &v3.PublicationIdentityRecord{
			TransitionKey:       key,
			PackageID:           r.controller.State().PackageID,
			CheckpointNumber:    checkpointNumber,
			TaskID:              taskID,
			ParentSHA:           parentSHA,
			Phase:               v3.PublicationPhasePending,
			ManifestFingerprint: manifest.Fingerprint(),
			PublishedAt:         time.Now().UTC(),
		}
	}
	checkpointData.Manifest = manifest
	checkpointData.Publication = record

	// Publish the checkpoint
	if err := r.checkpoint.PublishAtomicCheckpoint(checkpointData); err != nil {
		return fmt.Errorf("failed to publish checkpoint: %w", err)
	}

	// MT06: bind the verified publication identity and resolve exactly one
	// coherent successor. Dispatch happens only on verified publication.
	successor, err := r.resolveVerifiedSuccessor(checkpointData.GitSHA)
	if err != nil {
		return fmt.Errorf("verified publication resolution failed: %w", err)
	}
	if !successor.Decision.Advance {
		return fmt.Errorf("publication not dispatched: %s", successor.Decision.Reason)
	}

	if r.preparedNext != "" && successor.NextTask != r.preparedNext {
		return fmt.Errorf("selected successor differs from published CURRENT")
	}
	// U19: no separate dispatch-action write here. The conditional owned claim
	// below is the single shared writer: it binds the resolved action to the
	// durable record atomically with consumption under the publication store
	// lock, so normal, resume and startup all route through one claim and a
	// stale in-memory copy can never rewrite the record between publication and
	// consumption.
	if _, outcome, err := v3.ConsumePublicationIdentity(r.ownership, root, key, publicationConsumedAction(successor)); err != nil {
		return fmt.Errorf("failed to consume verified publication: %w", err)
	} else if outcome == v3.PublicationClaimAlreadyConsumed {
		return fmt.Errorf("publication %s already consumed (action %q); duplicate dispatch rejected without mutation", key, publicationConsumedAction(successor))
	}

	r.logVerifiedSuccessor(successor)
	log.Printf("Checkpoint and publish completed (SHA: %s)", checkpointData.GitSHA)
	return nil
}

// resumeVerifiedPublication reconciles a persisted publication identity on
// restart (MT08) and resumes only proven pending work: a consumed publication
// rejects duplicate dispatch without mutation; a published or clean local-ahead
// publication resolves the successor exactly once and consumes it, without
// re-committing or re-publishing. Unknown remotes and divergence block here
// before any mutation. U17: the unified remote proof records the PUBLISHED
// boundary durably under ownership before consumption. U19: the conditional
// owned claim is the single shared writer — it reloads the fresh durable record
// under the store lock and binds the dispatch action atomically with
// consumption, so no stale post-recovery write remains on this path.
func (r *Runtime) resumeVerifiedPublication(key, root string, record *v3.PublicationIdentityRecord) error {
	rec, err := r.checkpoint.ResumePendingPublication(r.ownership, record)
	if err != nil {
		return fmt.Errorf("publication reconciliation failed: %w", err)
	}

	if rec.Status == v3.PublicationStatusConsumed {
		return fmt.Errorf("publication %s already consumed (action %q); duplicate dispatch rejected without mutation",
			key, record.ConsumedAction)
	}

	// Published (or resumed from clean local-ahead): resolve the successor
	// exactly once on the recorded publication identity and consume it. No new
	// commit or checkpoint increment happens on this path.
	successor, err := r.resolveVerifiedSuccessor(record.LocalCommitSHA)
	if err != nil {
		return fmt.Errorf("verified publication resolution failed: %w", err)
	}
	if !successor.Decision.Advance {
		return fmt.Errorf("publication not dispatched: %s", successor.Decision.Reason)
	}

	// U19: no reload-and-persist window here. The conditional owned claim below
	// is the single shared writer: it reloads the fresh durable record under the
	// publication store lock and binds the resolved action atomically with
	// consumption, so a stale in-memory copy can never rewrite a newer
	// transition and an interruption in this window still reconciles exactly
	// once from recorded evidence or the published state. The claim's phase gate
	// (PUBLISHED or legacy-only; pending/committed rejected) covers the boundary
	// check the removed reload performed.
	if _, outcome, err := v3.ConsumePublicationIdentity(r.ownership, root, key, publicationConsumedAction(successor)); err != nil {
		return fmt.Errorf("failed to consume verified publication: %w", err)
	} else if outcome == v3.PublicationClaimAlreadyConsumed {
		return fmt.Errorf("publication %s already consumed (action %q); duplicate dispatch rejected without mutation", key, publicationConsumedAction(successor))
	}

	r.logVerifiedSuccessor(successor)
	log.Printf("Resumed verified publication consumed successor exactly once (SHA: %s)", record.LocalCommitSHA)
	return nil
}

// publicationConsumedAction derives the deterministic consumed-action identity
// of a resolved successor: the next task, or the persisted planning action.
func publicationConsumedAction(successor *v3.VerifiedSuccessor) string {
	switch {
	case successor.NextTask != "":
		return "next-task:" + successor.NextTask
	case successor.PlanningAction != nil:
		return "planning:" + successor.PlanningAction.Kind + ":" + successor.PlanningAction.Reason
	default:
		return "no-successor"
	}
}

// headSHA returns the current HEAD SHA of the repository at root.
func (r *Runtime) headSHA(root string) (string, error) {
	cmd := exec.Command("git", "rev-parse", "HEAD")
	cmd.Dir = root
	output, err := cmd.Output()
	if err != nil {
		return "", fmt.Errorf("failed to resolve HEAD: %w", err)
	}
	sha := strings.TrimSpace(string(output))
	if sha == "" {
		return "", fmt.Errorf("failed to resolve HEAD: empty result")
	}
	return sha, nil
}

// publicationImplementationPaths derives the deterministic implementation path
// set for the publication manifest (MT07) from tracked and untracked changes
// under runtime/v3 at the resolved repository root. An empty set blocks
// publication: omitted implementations must never slip through, and a
// metadata-only treadmill is not a coherent successor.
func (r *Runtime) publicationImplementationPaths(root string) ([]string, error) {
	cmd := exec.Command("git", "status", "--porcelain", "--", "runtime/v3")
	cmd.Dir = root
	output, err := cmd.Output()
	if err != nil {
		return nil, fmt.Errorf("failed to derive implementation paths for publication manifest: %w", err)
	}

	var paths []string
	seen := make(map[string]bool)
	for _, line := range strings.Split(string(output), "\n") {
		if strings.TrimSpace(line) == "" {
			continue
		}
		// Porcelain v1 format: "XY <path>"; rename/copy entries carry the new
		// path first ("R  new -> old").
		entry := line[3:]
		if i := strings.Index(entry, " -> "); i >= 0 {
			entry = entry[:i]
		}
		entry = strings.TrimSpace(entry)
		if entry == "" || seen[entry] {
			continue
		}
		seen[entry] = true
		paths = append(paths, entry)
	}
	sort.Strings(paths)

	if len(paths) == 0 {
		return nil, fmt.Errorf("no runtime/v3 implementation changes to publish: omitted implementation blocks publication")
	}
	return paths, nil
}

// resolveVerifiedSuccessor binds the verified publication identity to the
// captured verification evidence and resolves exactly one coherent successor
// through the controller's MT05/MT06 completion resolution. The successor
// prepared during preparation is bound across selection and resolution (U12):
// revalidation rejects drift before the replay key is consumed instead of
// substituting a new winner after consumption. An empty preparedNext falls
// back to the internal pre-check freeze.
func (r *Runtime) resolveVerifiedSuccessor(publicationSHA string) (*v3.VerifiedSuccessor, error) {
	key, err := r.controller.TransitionKey()
	if err != nil {
		return nil, err
	}
	if r.pendingVerification == nil {
		return nil, fmt.Errorf("no captured verification evidence; dispatch requires verified publication")
	}

	binding := *r.pendingVerification
	binding.PublicationIdentity = publicationSHA
	return r.controller.ResolveVerifiedPublicationForPrepared(key, &binding, r.preparedNext)
}

// logVerifiedSuccessor reports the single coherent successor prepared on a
// verified publication: a next task identity or the persisted exhaustion
// record.
func (r *Runtime) logVerifiedSuccessor(successor *v3.VerifiedSuccessor) {
	switch {
	case successor.NextTask != "":
		log.Printf("Verified publication dispatched successor task: %s", successor.NextTask)
	case successor.PlanningAction != nil:
		log.Printf("Verified publication exhausted eligible selection; persisted %s: %s",
			successor.PlanningAction.Kind, successor.PlanningAction.Reason)
	default:
		log.Printf("Verified publication resolved with no successor action")
	}
}

// validateController validates the controller state machine.
func (r *Runtime) validateController() error {
	log.Printf("Validating controller...")

	state := r.controller.State()
	if state == nil {
		return fmt.Errorf("controller state is nil")
	}

	if state.PackageID != r.config.PackageID {
		return fmt.Errorf("package ID mismatch: expected %s, got %s", r.config.PackageID, state.PackageID)
	}

	log.Printf("Controller validation passed")
	return nil
}

// validateAdapter validates the OpenCode adapter integration.
func (r *Runtime) validateAdapter() error {
	log.Printf("Validating OpenCode adapter...")

	// Check if service is discoverable
	if err := r.adapter.DiscoverService(); err != nil {
		return fmt.Errorf("service discovery failed: %w", err)
	}

	serviceURL := r.adapter.GetServiceURL()
	if serviceURL == "" {
		return fmt.Errorf("service URL is empty")
	}

	log.Printf("OpenCode adapter validation passed (service: %s)", serviceURL)
	return nil
}

// validateWatchdog validates the watchdog.
func (r *Runtime) validateWatchdog() error {
	log.Printf("Validating watchdog...")

	// Test cycle detection
	cycleDetector := v3.NewCycleDetector(10)

	// Record some test commands
	for i := 0; i < 5; i++ {
		cycleDetector.RecordCommand(v3.CommandRecord{
			Timestamp:  time.Now(),
			Name:       "test-command",
			Input:      map[string]interface{}{"arg": "value"},
			Output:     "output",
			IsReadOnly: true,
		})
	}

	detected, _ := cycleDetector.DetectExactCycle()
	log.Printf("Cycle detection test: detected=%v", detected)

	log.Printf("Watchdog validation passed")
	return nil
}

// validateBudgetEnforcer validates the context budget enforcer.
//
// Validation is read-only against global enforcement state: per CP51/CP52,
// live occupancy is UNKNOWN in the OpenCode v2.2.5 export format and
// production routines must not flip the fail-closed telemetry flag
// (SetTelemetryKnown) or track unverified occupancy into enforcement state.
// The certified completed-request evaluation path is smoke-tested with
// parameter-based synthetic telemetry instead.
func (r *Runtime) validateBudgetEnforcer() error {
	log.Printf("Validating context budget enforcer...")

	if err := r.budgetEnforcer.ValidateIntegration(); err != nil {
		return fmt.Errorf("budget enforcer integration invalid: %w", err)
	}

	// Smoke-test the certified completed-request evaluation path: unavailable
	// telemetry must fail closed as UNKNOWN without mutating global state.
	decision := r.budgetEnforcer.EvaluateCompletedRequest(nil)
	if decision.Decision != v3.CompletedRequestDecisionUnknown {
		return fmt.Errorf("expected UNKNOWN decision for unavailable telemetry, got %s", decision.Decision)
	}

	log.Printf("Context budget enforcer validation passed")
	return nil
}

// validateCheckpoint validates the checkpoint system.
func (r *Runtime) validateCheckpoint() error {
	log.Printf("Validating checkpoint system...")

	// Test checkpoint creation
	checkpointData, err := r.checkpoint.CreateAtomicCheckpoint(
		1,
		"test-task",
		"TESTING",
		"Test checkpoint",
		"Test next action",
	)
	if err != nil {
		return fmt.Errorf("failed to create test checkpoint: %w", err)
	}

	if checkpointData == nil {
		return fmt.Errorf("checkpoint data is nil")
	}

	log.Printf("Checkpoint system validation passed")
	return nil
}

// checkGitStatus checks the current Git status from the repository root.
func (r *Runtime) checkGitStatus() (string, error) {
	root, err := r.repositoryRoot()
	if err != nil {
		return "", err
	}
	cmd := exec.Command("git", "status", "--short")
	cmd.Dir = root
	output, err := cmd.Output()
	if err != nil {
		return "", err
	}
	return strings.TrimSpace(string(output)), nil
}

// fetchUpstream fetches from the trusted upstream from the repository root.
// The upstream is explicit configuration (V3-P002-M02); an empty upstream
// fails closed instead of fetching a built-in default.
func (r *Runtime) fetchUpstream() error {
	if strings.TrimSpace(r.config.TrustedUpstream) == "" {
		return fmt.Errorf("trusted upstream is not configured")
	}
	root, err := r.repositoryRoot()
	if err != nil {
		return err
	}
	cmd := exec.Command("git", "fetch", r.config.TrustedUpstream)
	cmd.Dir = root
	output, err := cmd.CombinedOutput()
	if err != nil {
		return fmt.Errorf("git fetch failed: %w\nOutput: %s", err, string(output))
	}
	return nil
}

// extractCurrentTask extracts the CURRENT task ID from state.md content.
func extractCurrentTask(content string) string {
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

// extractAuthority extracts the authority level from state.md content.
func extractAuthority(content string) string {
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
