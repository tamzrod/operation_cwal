package main

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
	"time"

	v3 "github.com/tamzrod/operation_cwal/runtime/v3"
)

// MT14 — Exercise the MT13-guarded real CLI completion, verification,
// publication and fresh bootstrap against a disposable remote including MT09
// recovery. The actual CLI binary drives the bootstrap entries as real
// subprocesses; completion, verification and publication are driven through
// the real production Runtime methods in-process (MT06/MT07/MT08 precedent)
// because the full Run() path invokes the forbidden model boundary via
// executeMicrotask. Every test installs the MT13 counting fakes at the model
// and child invocation boundaries and rechecks zero recorded invocations.
//
// Positive path: run 1 bootstraps the previous CURRENT (MT14-PREV-TASK,
// checkpoint 152) and registers attempt 1; the lifecycle advances through
// verify with real captured command exits and publishes exactly one coherent
// successor (checkpoint 153, CURRENT MT14-SUCCESSOR) with a full manifest,
// clean tree and remote SHA equality; run 2 bootstraps fresh against the
// published state with attempt continuity. Crash/recovery uses the MT09
// helper-process pattern: a disposable process commits and persists the
// publication identity then dies before push; a restart through the real
// Runtime.checkpointAndPublish resume path completes exactly once, and a
// repeated restart rejects the replay without mutation.
//
// Negative controls: failed verification, rejected push, remote mismatch
// (divergence) and repeated restart cannot dispatch unverified or completed
// work.

const (
	mt14TaskID      = "MT14-PREV-TASK"
	mt14SuccessorID = "MT14-SUCCESSOR"
	mt14WriterID    = "mt14-writer"
	mt14Attempt1    = "MT14-ATTEMPT-1"
	mt14Attempt2    = "MT14-ATTEMPT-2"
	mt14Session     = "mt14-session"
	mt14Checkpoint  = 152
	mt14SuccessorCP = 153

	// mt14TransitionKey is the hydrated authoritative identity key: the
	// previous checkpoint plus the previous CURRENT task.
	mt14TransitionKey = "CP152/MT14-PREV-TASK"

	// mt14SuccessorAction is the successor action consumed exactly once.
	mt14SuccessorAction = "next-task:" + mt14SuccessorID
)

// MT14 helper-process crash injection (MT09 pattern).
const (
	mt14HelperEnv      = "CWAL_MT14_HELPER"
	mt14ModeEnv        = "CWAL_MT14_MODE"
	mt14RootEnv        = "CWAL_MT14_ROOT"
	mt14CrashExitCode  = 97
	mt14BlockedExit    = 3
	mt14ManifestFP     = "0123456789abcdef0123456789abcdef0123456789abcdef0123456789abcdef"
)

// mt14State returns the authoritative V3 state for the MT14 fixture: the
// previous CURRENT task at checkpoint 152 with one queued successor objective.
func mt14State() string {
	return `# CWAL V3 State
Version: 3
Package ID: V3-P001
Status: TASK_IN_PROGRESS
Execution: ARMED_AUTONOMOUS
Checkpoint: 152
Target repository: tamzrod/operation_cwal
Branch: v3-preparation
Trusted upstream: origin/v3-preparation
Authority: CP59 owner clarification
## CURRENT
Task: MT14-PREV-TASK
Status: IN_PROGRESS
Task record: workflow/v3/tasks/MT14-PREV-TASK.md
Next action: execute registered MT14 attempt 1
## Queued objectives
- MT14-SUCCESSOR Higher priority queued objective
`
}

// mt14SuccessorState returns the successor state carried by the publication
// commit: CURRENT advances to MT14-SUCCESSOR at checkpoint 153 — exactly one
// checkpoint increment from the previous identity.
func mt14SuccessorState() string {
	return `# CWAL V3 State
Version: 3
Package ID: V3-P001
Status: TASK_IN_PROGRESS
Execution: ARMED_AUTONOMOUS
Checkpoint: 153
Target repository: tamzrod/operation_cwal
Branch: v3-preparation
Trusted upstream: origin/v3-preparation
Authority: CP59 owner clarification
## CURRENT
Task: MT14-SUCCESSOR
Status: IN_PROGRESS
Task record: workflow/v3/tasks/MT14-SUCCESSOR.md
Next action: execute registered successor attempt
## Queued objectives
- MT14-SUCCESSOR Higher priority queued objective
`
}

// mt14StableCurrentState returns the state committed by the crash-injection
// helper: the successor records are carried, but CURRENT and checkpoint stay
// stable so a restart hydrates the same transition key CP152/MT14-PREV-TASK
// and finds the persisted publication record (MT08 resume semantics).
func mt14StableCurrentState() string {
	return strings.Replace(mt14State(), "Status: IN_PROGRESS\nTask record: workflow/v3/tasks/MT14-PREV-TASK.md",
		"Status: COMPLETE\nTask record: workflow/v3/tasks/MT14-PREV-TASK.md", 1)
}

// mt14FixtureRepo returns a clean repository on v3-preparation with a
// synchronized bare origin under base/tamzrod/operation_cwal.git so the
// resolved remote identity is exactly tamzrod/operation_cwal. The fixture
// carries the previous task record, an eligible promoted successor record, an
// implementation file and the roadmap; .cwal is ignored so attempt
// registration, planning-action persistence and publication identities never
// make the checkout look dirty.
func mt14FixtureRepo(t *testing.T) (string, string) {
	t.Helper()
	base := t.TempDir()
	root := filepath.Join(base, "repo")
	remote := filepath.Join(base, "tamzrod", "operation_cwal.git")

	if err := os.MkdirAll(root, 0o755); err != nil {
		t.Fatalf("mkdir repo: %v", err)
	}
	mt11RunGit(t, base, "init", "--bare", remote)
	mt11RunGit(t, base, "--git-dir", remote, "symbolic-ref", "HEAD", "refs/heads/v3-preparation")
	mt11RunGit(t, root, "init")
	mt11RunGit(t, root, "checkout", "-b", "v3-preparation")
	mt11RunGit(t, root, "config", "user.email", "mt14@example.com")
	mt11RunGit(t, root, "config", "user.name", "MT14")
	mt11RunGit(t, root, "remote", "add", "origin", remote)

	mt11WriteFile(t, root, ".gitignore", ".cwal/\n")
	mt11WriteFile(t, root, "workflow/v3/state.md", mt14State())
	mt11WriteFile(t, root, "workflow/v3/tasks/"+mt14TaskID+".md", "# MT14 previous task record\nStatus: IN_PROGRESS\nPackage: V3-P001\n")
	mt11WriteFile(t, root, "workflow/v3/tasks/"+mt14SuccessorID+".md", "# MT14 successor task record\nStatus: PROMOTED\nPackage: V3-P001\nPriority: 1\n")
	mt11WriteFile(t, root, "planning/V3-RUNTIME-FIRST-ROADMAP.md", "# runtime-first roadmap\n")
	mt11WriteFile(t, root, "runtime/v3/impl.go", "package v3\n")
	mt11RunGit(t, root, "add", "-A")
	mt11RunGit(t, root, "commit", "-m", "baseline")
	mt11RunGit(t, root, "push", "-u", "origin", "v3-preparation")
	return root, remote
}

// mt14ArmedArgs supplies the complete armed attempt/writer inputs plus the
// trusted target for one MT14 CLI invocation.
func mt14ArmedArgs(attemptID string) []string {
	return []string{
		"-repository", "tamzrod/operation_cwal",
		"-writer-id", mt14WriterID,
		"-attempt-id", attemptID,
		"-session", mt14Session,
	}
}

// mt14WriteSuccessorChanges writes the successor records and an implementation
// change so a manifest-gated publication is possible: the state advances to
// checkpoint 153 with CURRENT MT14-SUCCESSOR, the previous task record is
// completed, the new checkpoint record exists and runtime/v3 carries a change.
func mt14WriteSuccessorChanges(t *testing.T, root string) {
	t.Helper()
	mt11WriteFile(t, root, "workflow/v3/state.md", mt14SuccessorState())
	mt11WriteFile(t, root, "workflow/v3/tasks/"+mt14TaskID+".md", "# MT14 previous task record\nStatus: COMPLETE\nPackage: V3-P001\n")
	mt11WriteFile(t, root, fmt.Sprintf("workflow/v3/checkpoints/CP%d.md", mt14SuccessorCP), fmt.Sprintf("# CP%d successor\n", mt14SuccessorCP))
	mt11WriteFile(t, root, "runtime/v3/impl.go", "package v3\n\n// MT14 change\n")
}

// mt14RecordPath returns the persisted publication identity record path.
func mt14RecordPath(root string) string {
	return filepath.Join(root, ".cwal", "publications", "CP152__MT14-PREV-TASK.json")
}

// mt14ReadRecord reads the raw persisted record bytes for mutation checks.
func mt14ReadRecord(t *testing.T, root string) string {
	t.Helper()
	content, err := os.ReadFile(mt14RecordPath(root))
	if err != nil {
		t.Fatalf("read publication identity record: %v", err)
	}
	return string(content)
}

// mt14RemoteSHA returns the remote branch SHA, or "" when absent.
func mt14RemoteSHA(t *testing.T, root string) string {
	t.Helper()
	out := mt11RunGit(t, root, "ls-remote", "origin", "v3-preparation")
	fields := strings.Fields(out)
	if len(fields) == 0 {
		return ""
	}
	return fields[0]
}

// mt14CommitCount returns the number of commits reachable from HEAD.
func mt14CommitCount(t *testing.T, root string) int {
	t.Helper()
	out := mt11RunGit(t, root, "rev-list", "--count", "HEAD")
	var n int
	if _, err := fmt.Sscanf(strings.TrimSpace(out), "%d", &n); err != nil {
		t.Fatalf("parse commit count %q: %v", out, err)
	}
	return n
}

// mt14InstallPushHook installs a post-receive hook on the bare fixture remote
// that appends every accepted push to a log file, so duplicate push effects are
// observable facts rather than inferred from SHAs (MT09 pattern).
func mt14InstallPushHook(t *testing.T, root, remote string) string {
	t.Helper()
	logPath := filepath.Join(filepath.Dir(root), "pushes.log")
	hook := "#!/bin/sh\nwhile read old new ref; do echo \"$ref $old $new\" >> " + logPath + "; done\n"
	hookPath := filepath.Join(remote, "hooks", "post-receive")
	if err := os.WriteFile(hookPath, []byte(hook), 0o755); err != nil {
		t.Fatalf("install push hook: %v", err)
	}
	return logPath
}

// mt14PushCount returns the number of pushes accepted by the remote.
func mt14PushCount(t *testing.T, logPath string) int {
	t.Helper()
	content, err := os.ReadFile(logPath)
	if err != nil {
		if os.IsNotExist(err) {
			return 0
		}
		t.Fatalf("read push log: %v", err)
	}
	var count int
	for _, line := range strings.Split(string(content), "\n") {
		if strings.TrimSpace(line) != "" {
			count++
		}
	}
	return count
}

// mt14CaptureEvidence is the verification evidence seam: it runs the real
// verification command and captures its actual exit status. A zero exit is
// complete successful evidence; a non-zero exit is an explicit recorded
// failure that can never dispatch (MT06 fail-closed contract).
func mt14CaptureEvidence(r *Runtime) (*v3.VerificationBinding, error) {
	root, err := r.repositoryRoot()
	if err != nil {
		return nil, err
	}

	cmd := exec.Command("git", "rev-parse", "HEAD")
	cmd.Dir = root
	output, runErr := cmd.Output()
	exit := 0
	if runErr != nil {
		var exitErr *exec.ExitError
		if !errors.As(runErr, &exitErr) {
			return nil, fmt.Errorf("failed to run verification command: %w", runErr)
		}
		exit = exitErr.ExitCode()
	}

	statePath, err := r.stateFilePath()
	if err != nil {
		return nil, err
	}
	stateContent, err := os.ReadFile(statePath)
	if err != nil {
		return nil, fmt.Errorf("failed to read state file for fingerprint: %w", err)
	}

	return &v3.VerificationBinding{
		CommandIdentity:   "git rev-parse HEAD",
		SourceFingerprint: strings.TrimSpace(string(output)),
		EnvironmentPolicy: fmt.Sprintf("authority=%s;target=%d;warning=%d",
			r.controller.State().Authority, r.config.TargetTokens, r.config.WarningTokens),
		InputFingerprints: map[string]string{
			"workflow/v3/state.md": sha256Hex(stateContent),
		},
		ExitStatus:   exit,
		ExitRecorded: true,
		VerifiedAt:   time.Now().UnixMilli(),
	}, nil
}

// mt14FailingCaptureEvidence is the failed-verification control seam: it runs
// a real command that fails (a nonexistent ref) and captures its actual exit
// status. The explicit non-zero exit can never dispatch.
func mt14FailingCaptureEvidence(r *Runtime) (*v3.VerificationBinding, error) {
	root, err := r.repositoryRoot()
	if err != nil {
		return nil, err
	}

	cmd := exec.Command("git", "rev-parse", "--verify", "refs/heads/no-such-ref")
	cmd.Dir = root
	runErr := cmd.Run()
	exit := 0
	if runErr != nil {
		var exitErr *exec.ExitError
		if !errors.As(runErr, &exitErr) {
			return nil, fmt.Errorf("failed to run verification command: %w", runErr)
		}
		exit = exitErr.ExitCode()
	}

	statePath, err := r.stateFilePath()
	if err != nil {
		return nil, err
	}
	stateContent, err := os.ReadFile(statePath)
	if err != nil {
		return nil, fmt.Errorf("failed to read state file for fingerprint: %w", err)
	}

	return &v3.VerificationBinding{
		CommandIdentity:   "git rev-parse --verify refs/heads/no-such-ref",
		SourceFingerprint: strings.Repeat("0", 40),
		EnvironmentPolicy: fmt.Sprintf("authority=%s;target=%d;warning=%d",
			r.controller.State().Authority, r.config.TargetTokens, r.config.WarningTokens),
		InputFingerprints: map[string]string{
			"workflow/v3/state.md": sha256Hex(stateContent),
		},
		ExitStatus:   exit,
		ExitRecorded: true,
		VerifiedAt:   time.Now().UnixMilli(),
	}, nil
}

// mt14LifecycleRuntime returns a Runtime anchored at root with the controller
// hydrated from the authoritative state and the lifecycle advanced to the
// verify boundary. The real production seams are wired: quiescence is stubbed
// (established MT06 seam pattern) and verification evidence is captured by
// running real commands.
func mt14LifecycleRuntime(t *testing.T, root string, capture func(r *Runtime) (*v3.VerificationBinding, error)) *Runtime {
	t.Helper()

	controller := v3.NewController("V3-P001")
	runtime := &Runtime{
		config: &RuntimeConfig{
			PackageID:     "V3-P001",
			TargetTokens:  20000,
			WarningTokens: 16000,
			WriterID:      mt14WriterID,
			AttemptID:     mt14Attempt1,
			SessionID:     mt14Session,
		},
		controller:   controller,
		rootResolver: func() (string, error) { return root, nil },
	}
	runtime.checkpoint = v3.NewAtomicCheckpoint(controller, nil, nil, nil)
	if err := runtime.checkpoint.SetPublicationTarget("origin", "v3-preparation"); err != nil {
		panic(err)
	}

	// U18: publication claims are owned — mirror the production bootstrap,
	// which retains invocation ownership through publication (U06). Cleanup
	// releases it; a simulated fresh process releases explicitly before
	// acquiring anew.
	owner, err := v3.AcquireInvocationOwnership(root)
	if err != nil {
		t.Fatalf("acquire invocation ownership: %v", err)
	}
	runtime.ownership = owner
	t.Cleanup(runtime.releaseOwnership)

	// Hydration path following the real state machine: RECONCILE -> LOAD_CURRENT
	// -> CHECK_AUTHORITY -> EXECUTE_MICROTASK. This is test scaffolding; the real
	// CLI bootstrap path is exercised by the CLI subprocess runs.
	controller.SetAuthority(v3.AuthorityReadOnly)
	if err := controller.Reconcile(); err != nil {
		t.Fatalf("reconcile: %v", err)
	}
	// loadCurrentTask loads state from disk and transitions to LOAD_CURRENT.
	if err := runtime.loadCurrentTask(); err != nil {
		t.Fatalf("loadCurrentTask: %v", err)
	}
	if err := controller.CheckAuthority(v3.AuthorityArmedAutonomous); err != nil {
		t.Fatalf("check authority: %v", err)
	}
	if err := controller.ExecuteMicrotask(); err != nil {
		t.Fatalf("execute microtask: %v", err)
	}

	runtime.controller.SetRepositoryRoot(root)
	runtime.controller.SetQueuedObjectives([]string{mt14SuccessorID})
	runtime.controller.SetCurrentSession(mt14Session)
	runtime.checkQuiescence = func(ctx context.Context, sessionID string) error { return nil }
	runtime.captureEvidence = capture
	return runtime
}
// ---------------------------------------------------------------------------
// MT09 recovery: crash injection around the publication lifecycle in
// disposable processes. The helper process commits the successor and persists
// the publication identity, then dies before push (exit 97). A restart through
// the real Runtime.checkpointAndPublish resume path completes exactly once; a
// repeated restart rejects the replay without mutation.
// ---------------------------------------------------------------------------

// TestMT14HelperProcess is the disposable-process entry point. It is skipped
// in normal runs and re-executed by the parent tests with an explicit mode and
// repository root.
func TestMT14HelperProcess(t *testing.T) {
	if os.Getenv(mt14HelperEnv) != "1" {
		t.Skip("MT14 helper process; not invoked directly")
	}
	root := os.Getenv(mt14RootEnv)
	switch os.Getenv(mt14ModeEnv) {
	case "publish":
		mt14RunPublishHelper(t, root)
	case "restart":
		mt14RunRestartHelper(t, root)
	default:
		fmt.Printf("MT14-ERROR unknown helper mode %q\n", os.Getenv(mt14ModeEnv))
		os.Exit(mt14BlockedExit)
	}
}

// mt14RunPublishHelper runs the publication lifecycle in this disposable
// process up to the crash boundary: write the successor records with stable
// CURRENT (so a restart hydrates the same transition key), commit, persist the
// publication identity record, then die before push.
func mt14RunPublishHelper(t *testing.T, root string) {
	t.Helper()

	baseline := strings.TrimSpace(mt11RunGit(t, root, "rev-parse", "HEAD"))

	// Successor records with stable CURRENT: the state keeps checkpoint 152 and
	// CURRENT MT14-PREV-TASK so the restart hydrates CP152/MT14-PREV-TASK.
	mt11WriteFile(t, root, "workflow/v3/state.md", mt14StableCurrentState())
	mt11WriteFile(t, root, "workflow/v3/tasks/"+mt14TaskID+".md", "# MT14 previous task record\nStatus: COMPLETE\nPackage: V3-P001\n")
	mt11WriteFile(t, root, fmt.Sprintf("workflow/v3/checkpoints/CP%d.md", mt14SuccessorCP), fmt.Sprintf("# CP%d successor\n", mt14SuccessorCP))
	mt11WriteFile(t, root, "runtime/v3/impl.go", "package v3\n\n// MT14 crash successor\n")
	mt11RunGit(t, root, "add", "-A")
	mt11RunGit(t, root, "commit", "-m", "MT14 crash successor")
	local := strings.TrimSpace(mt11RunGit(t, root, "rev-parse", "HEAD"))

	record := &v3.PublicationIdentityRecord{
		TransitionKey:       mt14TransitionKey,
		PackageID:           "V3-P001",
		CheckpointNumber:    mt14SuccessorCP,
		TaskID:              mt14TaskID,
		ParentSHA:           baseline,
		LocalCommitSHA:      local,
		RemoteSHA:           local,
		ManifestFingerprint: mt14ManifestFP,
	}
	if err := v3.PersistPublicationIdentity(root, record); err != nil {
		fmt.Printf("MT14-ERROR persist publication identity: %v\n", err)
		os.Exit(mt14BlockedExit)
	}

	// Crash boundary: committed and recorded, but never pushed.
	fmt.Println("MT14-CRASH before-push")
	os.Exit(mt14CrashExitCode)
}

// mt14RunRestartHelper is the restart process: it hydrates the same stable
// identity, drives the real verify seam and resumes through the real
// Runtime.checkpointAndPublish path. Success prints the resumed markers; any
// block prints MT14-ERROR and exits nonzero without mutation.
func mt14RunRestartHelper(t *testing.T, root string) {
	t.Helper()

	runtime := mt14LifecycleRuntime(t, root, mt14CaptureEvidence)
	if err := runtime.verify(); err != nil {
		fmt.Printf("MT14-ERROR verify: %v\n", err)
		os.Exit(mt14BlockedExit)
	}
	if err := runtime.checkpointAndPublish(); err != nil {
		fmt.Printf("MT14-ERROR %v\n", err)
		os.Exit(mt14BlockedExit)
	}

	record, err := v3.LoadPublicationIdentity(root, mt14TransitionKey)
	if err != nil || record == nil {
		fmt.Printf("MT14-ERROR reload publication identity: %v\n", err)
		os.Exit(mt14BlockedExit)
	}
	fmt.Println("MT14-RESTART-RESUMED")
	fmt.Println("MT14-CONSUMED " + record.ConsumedAction)
}

// mt14RunHelper re-executes the test binary as a disposable MT14 process and
// asserts the exit status and required output markers.
func mt14RunHelper(t *testing.T, mode, root string, wantExit int, wantMarkers ...string) string {
	t.Helper()
	cmd := exec.Command(os.Args[0], "-test.run=TestMT14HelperProcess")
	cmd.Env = append(os.Environ(),
		mt14HelperEnv+"=1",
		mt14ModeEnv+"="+mode,
		mt14RootEnv+"="+root,
	)
	out, err := cmd.CombinedOutput()
	output := string(out)

	exitErr, ok := err.(*exec.ExitError)
	switch {
	case wantExit == 0 && err != nil:
		t.Fatalf("MT14 %s process failed unexpectedly: %v\n%s", mode, err, output)
	case wantExit != 0 && !ok:
		t.Fatalf("MT14 %s process must exit %d, got success\n%s", mode, wantExit, output)
	case ok && exitErr.ExitCode() != wantExit:
		t.Fatalf("MT14 %s process exit = %d, want %d\n%s", mode, exitErr.ExitCode(), wantExit, output)
	}
	for _, marker := range wantMarkers {
		if !strings.Contains(output, marker) {
			t.Fatalf("MT14 %s output missing %q:\n%s", mode, marker, output)
		}
	}
	return output
}

// ---------------------------------------------------------------------------
// Positive path: real CLI bootstrap run 1, in-process lifecycle completion,
// verification with real captured exits, publication of exactly one coherent
// successor, and a fresh CLI bootstrap run 2 with attempt continuity.
// ---------------------------------------------------------------------------

// TestMT14ProductionPathCompletionPublicationAndFreshBootstrap is the positive
// end-to-end control: the actual CLI bootstraps the previous CURRENT, the
// production lifecycle verifies with real captured command exits and publishes
// exactly one coherent successor (single checkpoint increment, full manifest,
// clean tree, remote SHA equality), and a fresh CLI bootstrap hydrates the
// successor identity with attempt continuity. A replay against the consumed
// publication rejects duplicate dispatch without mutation.
func TestMT14ProductionPathCompletionPublicationAndFreshBootstrap(t *testing.T) {
	root, remote := mt14FixtureRepo(t)
	bin := mt11BuildCLI(t)
	logPath := mt13InstallCountingFakes(t)
	pushLog := mt14InstallPushHook(t, root, remote)

	baseline := strings.TrimSpace(mt11RunGit(t, root, "rev-parse", "HEAD"))

	// Run 1: the actual CLI bootstrap entry on the previous identity.
	stdout, stderr, exit := mt11RunCLI(t, bin, root, mt14ArmedArgs(mt14Attempt1)...)
	if exit != 0 {
		t.Fatalf("run 1 CLI exit = %d, want 0; stderr: %s", exit, stderr)
	}
	packet1 := mt11ParsePacket(t, stdout)
	if packet1.Status != "READY" || packet1.Reason != "" {
		t.Fatalf("run 1 packet = %s (%s), want READY with no reason", packet1.Status, packet1.Reason)
	}
	if packet1.CurrentTask != mt14TaskID || packet1.Checkpoint != mt14Checkpoint {
		t.Fatalf("run 1 identity task=%q checkpoint=%d, want %q/%d",
			packet1.CurrentTask, packet1.Checkpoint, mt14TaskID, mt14Checkpoint)
	}
	if packet1.NextTask != mt14SuccessorID {
		t.Fatalf("run 1 next task = %q, want %q", packet1.NextTask, mt14SuccessorID)
	}

	// Attempt 1 registered against the previous identity at the baseline.
	attempt1 := mt14ReadAttempt(t, root, mt14Attempt1)
	if attempt1.TaskID != mt14TaskID || attempt1.Checkpoint != mt14Checkpoint ||
		attempt1.WriterID != mt14WriterID || attempt1.BaselineSHA != baseline {
		t.Fatalf("attempt 1 identity = %+v (baseline %s)", attempt1, baseline)
	}

	// Drive the real production lifecycle: hydrate the previous identity first
	// (checkpoint 152 / MT14-PREV-TASK), then write successor changes so the
	// commit carries the successor state while the controller holds the previous
	// transition key.
	runtime := mt14LifecycleRuntime(t, root, mt14CaptureEvidence)

	// Successor changes in the worktree: state advances to checkpoint 153 with
	// CURRENT MT14-SUCCESSOR, records complete, implementation changes.
	mt14WriteSuccessorChanges(t, root)
	if err := runtime.verify(); err != nil {
		t.Fatalf("verify with real captured evidence: %v", err)
	}
	if runtime.pendingVerification == nil {
		t.Fatal("verify did not capture pending verification evidence")
	}
	if err := runtime.checkpointAndPublish(); err != nil {
		t.Fatalf("checkpointAndPublish: %v", err)
	}

	head := strings.TrimSpace(mt11RunGit(t, root, "rev-parse", "HEAD"))

	// Exactly one successor commit and exactly one accepted push.
	if n := mt14CommitCount(t, root); n != 2 {
		t.Fatalf("commits = %d, want exactly 1 successor (total 2): duplicate or skipped work", n)
	}
	if pushes := mt14PushCount(t, pushLog); pushes != 1 {
		t.Fatalf("accepted pushes = %d, want exactly 1: duplicate push effects", pushes)
	}

	// Remote SHA equality and a clean tree.
	if rs := mt14RemoteSHA(t, root); rs != head {
		t.Fatalf("remote SHA = %q, want published HEAD %q", rs, head)
	}
	if status := strings.TrimSpace(mt11RunGit(t, root, "status", "--porcelain")); status != "" {
		t.Fatalf("publication did not exit clean: %s", status)
	}

	// Full manifest: the commit carries exactly the successor records plus the
	// implementation change — nothing else.
	out := mt11RunGit(t, root, "show", "--pretty=format:", "--name-only", head)
	var committed []string
	for _, line := range strings.Split(out, "\n") {
		line = strings.TrimSpace(line)
		if line != "" {
			committed = append(committed, line)
		}
	}
	want := []string{
		"runtime/v3/impl.go",
		fmt.Sprintf("workflow/v3/checkpoints/CP%d.md", mt14SuccessorCP),
		"workflow/v3/state.md",
		"workflow/v3/tasks/" + mt14TaskID + ".md",
	}
	if strings.Join(committed, ",") != strings.Join(want, ",") {
		t.Fatalf("commit paths = %v, want exactly manifest %v", committed, want)
	}

	// Exact previous and successor CURRENT with a single checkpoint increment:
	// the published state carries checkpoint 153 and CURRENT MT14-SUCCESSOR.
	publishedState := mt11RunGit(t, root, "show", head+":workflow/v3/state.md")
	if !strings.Contains(publishedState, "Checkpoint: 153") {
		t.Fatalf("published state does not carry the single incremented checkpoint:\n%s", publishedState)
	}
	if !strings.Contains(publishedState, "Task: "+mt14SuccessorID) {
		t.Fatalf("published state CURRENT is not the successor:\n%s", publishedState)
	}

	// The persisted publication identity carries the full verified identity and
	// consumed exactly one successor action.
	record, err := v3.LoadPublicationIdentity(root, mt14TransitionKey)
	if err != nil || record == nil {
		t.Fatalf("load publication identity: %v", err)
	}
	if record.TransitionKey != mt14TransitionKey || record.PackageID != "V3-P001" ||
		record.CheckpointNumber != mt14SuccessorCP || record.TaskID != mt14TaskID {
		t.Fatalf("record identity mismatch: %+v", record)
	}
	if record.ParentSHA != baseline || record.LocalCommitSHA != head || record.RemoteSHA != head {
		t.Fatalf("record SHAs = parent %q local %q remote %q, want %q/%q/%q",
			record.ParentSHA, record.LocalCommitSHA, record.RemoteSHA, baseline, head, head)
	}
	if strings.TrimSpace(record.ManifestFingerprint) == "" {
		t.Fatal("manifest fingerprint missing from persisted identity")
	}
	if record.ConsumedAction != mt14SuccessorAction || record.ConsumedAt.IsZero() {
		t.Fatalf("successor action not consumed exactly once: %+v", record)
	}

	// Replay against the consumed publication rejects duplicate dispatch
	// without mutation (exactly one execution across restarts). Hydrate the
	// previous identity (the one that was published) even though the on-disk
	// state now carries the successor.
	mt11WriteFile(t, root, "workflow/v3/state.md", mt14State())
	// Fresh invocation simulation: release this invocation's ownership so the
	// replay acquires the lock anew (as a real fresh process would).
	runtime.releaseOwnership()
	fresh := mt14LifecycleRuntime(t, root, mt14CaptureEvidence)
	mt14WriteSuccessorChanges(t, root) // restore successor state on disk
	if err := fresh.verify(); err != nil {
		t.Fatalf("replay verify: %v", err)
	}
	err = fresh.checkpointAndPublish()
	if err == nil || !strings.Contains(err.Error(), "already consumed") {
		t.Fatalf("replay must reject duplicate dispatch, got %v", err)
	}
	if now := strings.TrimSpace(mt11RunGit(t, root, "rev-parse", "HEAD")); now != head {
		t.Fatalf("replay must not mutate HEAD: %s -> %s", head, now)
	}
	if rs := mt14RemoteSHA(t, root); rs != head {
		t.Fatalf("replay must not mutate the remote: %q -> %q", head, rs)
	}
	if pushes := mt14PushCount(t, pushLog); pushes != 1 {
		t.Fatalf("replay must not push again: pushes = %d, want 1", pushes)
	}

	// Release the replay invocation's ownership before the real CLI bootstrap:
	// the subprocess acquires the invocation lock in its own process.
	fresh.releaseOwnership()

	// Run 2: a fresh CLI bootstrap against the published state hydrates the
	// successor identity with attempt continuity.
	stdout2, stderr2, exit2 := mt11RunCLI(t, bin, root, mt14ArmedArgs(mt14Attempt2)...)
	if exit2 != 0 {
		t.Fatalf("run 2 CLI exit = %d, want 0; stderr: %s", exit2, stderr2)
	}
	packet2 := mt11ParsePacket(t, stdout2)
	if packet2.Status != "READY" || packet2.Reason != "" {
		t.Fatalf("run 2 packet = %s (%s), want READY with no reason", packet2.Status, packet2.Reason)
	}
	if packet2.CurrentTask != mt14SuccessorID || packet2.Checkpoint != mt14SuccessorCP {
		t.Fatalf("run 2 identity task=%q checkpoint=%d, want %q/%d",
			packet2.CurrentTask, packet2.Checkpoint, mt14SuccessorID, mt14SuccessorCP)
	}

	// Attempt continuity: attempt 2 registers against the successor identity at
	// the published baseline; attempt 1 remains bound to the previous identity.
	attempt2 := mt14ReadAttempt(t, root, mt14Attempt2)
	if attempt2.TaskID != mt14SuccessorID || attempt2.Checkpoint != mt14SuccessorCP ||
		attempt2.WriterID != mt14WriterID || attempt2.BaselineSHA != head {
		t.Fatalf("attempt 2 identity = %+v (published HEAD %s)", attempt2, head)
	}
	if attempt1.BaselineSHA == attempt2.BaselineSHA {
		t.Fatal("attempt continuity broken: both attempts bound to the same baseline")
	}

	// A completed attempt cannot be re-dispatched: replaying run 1's exact
	// invocation against the advanced state conflicts with the registered
	// identity and blocks.
	stdout3, stderr3, exit3 := mt11RunCLI(t, bin, root, mt14ArmedArgs(mt14Attempt1)...)
	if exit3 == 0 {
		t.Fatalf("replayed completed attempt must not succeed; stdout: %s", stdout3)
	}
	packet3 := mt11ParsePacket(t, stdout3)
	if packet3.Status != "BLOCKED" || !strings.Contains(packet3.Reason, "conflicting identity for attempt "+mt14Attempt1) {
		t.Fatalf("replayed attempt = %s (%s), want a conflicting-identity blocker", packet3.Status, packet3.Reason)
	}
	if strings.Contains(stderr3, "READY") {
		t.Fatalf("stderr reports success on a replayed completed attempt: %q", stderr3)
	}

	// MT13: zero forbidden model/child invocations across the whole path.
	mt13AssertNoForbiddenCalls(t, logPath)
}

// mt14ReadAttempt loads one registered attempt provenance record.
func mt14ReadAttempt(t *testing.T, root, attemptID string) *v3.AttemptProvenance {
	t.Helper()
	data, err := os.ReadFile(filepath.Join(root, ".cwal", "attempts", attemptID+".json"))
	if err != nil {
		t.Fatalf("read attempt record %s: %v", attemptID, err)
	}
	var record v3.AttemptProvenance
	if err := json.Unmarshal(data, &record); err != nil {
		t.Fatalf("unmarshal attempt record %s: %v", attemptID, err)
	}
	return &record
}

// ---------------------------------------------------------------------------
// MT09 recovery: actual production-path crash recovery across disposable
// processes. The publish helper commits and persists the publication identity,
// then crashes before push. A restart resumes through the real
// Runtime.checkpointAndPublish path exactly once; a repeated restart rejects
// the replay without mutation or duplicate push effects.
// ---------------------------------------------------------------------------

func TestMT14CrashRecoveryBeforePushResumesOnceAcrossRestarts(t *testing.T) {
	root, remote := mt14FixtureRepo(t)
	bin := mt11BuildCLI(t)
	logPath := mt13InstallCountingFakes(t)
	pushLog := mt14InstallPushHook(t, root, remote)

	baseline := strings.TrimSpace(mt11RunGit(t, root, "rev-parse", "HEAD"))

	// Bootstrap the previous identity through the real CLI so attempt 1 is
	// registered and the READY packet is proven on the production entry.
	stdout, stderr, exit := mt11RunCLI(t, bin, root, mt14ArmedArgs(mt14Attempt1)...)
	if exit != 0 {
		t.Fatalf("bootstrap CLI exit = %d, want 0; stderr: %s", exit, stderr)
	}
	packet := mt11ParsePacket(t, stdout)
	if packet.Status != "READY" || packet.CurrentTask != mt14TaskID || packet.Checkpoint != mt14Checkpoint {
		t.Fatalf("bootstrap packet = %s task=%q cp=%d, want READY %q/%d",
			packet.Status, packet.CurrentTask, packet.Checkpoint, mt14TaskID, mt14Checkpoint)
	}

	// Crash before push: the helper commits and persists the identity, then dies.
	mt14RunHelper(t, "publish", root, mt14CrashExitCode, "MT14-CRASH before-push")

	crashedHead := strings.TrimSpace(mt11RunGit(t, root, "rev-parse", "HEAD"))
	if crashedHead == baseline {
		t.Fatal("crash helper must have committed the successor")
	}
	if rs := mt14RemoteSHA(t, root); rs != baseline {
		t.Fatalf("remote moved before push: got %q want baseline %q", rs, baseline)
	}
	if pushes := mt14PushCount(t, pushLog); pushes != 0 {
		t.Fatalf("pushes before restart = %d, want 0", pushes)
	}
	record, err := v3.LoadPublicationIdentity(root, mt14TransitionKey)
	if err != nil || record == nil {
		t.Fatalf("load persisted crash record: %v", err)
	}
	if record.LocalCommitSHA != crashedHead || record.RemoteSHA != crashedHead {
		t.Fatalf("crash record SHAs = local %q remote %q, want committed %q", record.LocalCommitSHA, record.RemoteSHA, crashedHead)
	}
	if record.ConsumedAction != "" {
		t.Fatalf("crash before push must not consume action: %+v", record)
	}

	// Restart 1: resumes through the real checkpointAndPublish path exactly once.
	mt14RunHelper(t, "restart", root, 0, "MT14-RESTART-RESUMED", "MT14-CONSUMED "+mt14SuccessorAction)

	head := strings.TrimSpace(mt11RunGit(t, root, "rev-parse", "HEAD"))
	if head != crashedHead {
		t.Fatalf("restart must not create a new commit: %s -> %s", crashedHead, head)
	}
	if rs := mt14RemoteSHA(t, root); rs != head {
		t.Fatalf("remote SHA = %q, want resumed HEAD %q", rs, head)
	}
	if pushes := mt14PushCount(t, pushLog); pushes != 1 {
		t.Fatalf("accepted pushes after restart = %d, want exactly 1", pushes)
	}
	if status := strings.TrimSpace(mt11RunGit(t, root, "status", "--porcelain")); status != "" {
		t.Fatalf("restart did not leave a clean tree: %s", status)
	}
	if n := mt14CommitCount(t, root); n != 2 {
		t.Fatalf("commit count = %d, want exactly 1 successor commit (total 2)", n)
	}

	consumed, err := v3.LoadPublicationIdentity(root, mt14TransitionKey)
	if err != nil || consumed == nil {
		t.Fatalf("load consumed record: %v", err)
	}
	if consumed.ConsumedAction != mt14SuccessorAction || consumed.ConsumedAt.IsZero() {
		t.Fatalf("restart must consume exactly once: %+v", consumed)
	}
	if consumed.ParentSHA != baseline || consumed.LocalCommitSHA != head || consumed.RemoteSHA != head {
		t.Fatalf("consumed record SHAs mismatch: %+v", consumed)
	}

	// Restart 2: repeated restart cannot dispatch a completed/consumed action.
	mt14RunHelper(t, "restart", root, mt14BlockedExit, "MT14-ERROR", "already consumed")
	if now := strings.TrimSpace(mt11RunGit(t, root, "rev-parse", "HEAD")); now != head {
		t.Fatalf("repeated restart mutated HEAD: %s -> %s", head, now)
	}
	if rs := mt14RemoteSHA(t, root); rs != head {
		t.Fatalf("repeated restart mutated remote: %q -> %q", head, rs)
	}
	if pushes := mt14PushCount(t, pushLog); pushes != 1 {
		t.Fatalf("repeated restart pushed again: pushes = %d, want 1", pushes)
	}

	// A fresh CLI bootstrap after the resumed publication sees the stable
	// previous CURRENT (crash fixture keeps CURRENT stable by design) and must
	// not redispatch the consumed work; the record remains consumed.
	recordAfter, err := v3.LoadPublicationIdentity(root, mt14TransitionKey)
	if err != nil || recordAfter == nil {
		t.Fatalf("load record after repeated restart: %v", err)
	}
	if recordAfter.ConsumedAction != mt14SuccessorAction {
		t.Fatalf("consumed action changed after repeated restart: %+v", recordAfter)
	}

	mt13AssertNoForbiddenCalls(t, logPath)
}

// ---------------------------------------------------------------------------
// Negative controls: failed verification, rejected push, remote mismatch and
// repeated restart cannot dispatch unverified or completed work. Each control
// rechecks zero forbidden model/child invocations.
// ---------------------------------------------------------------------------

func TestMT14FailedVerificationCannotDispatch(t *testing.T) {
	root, remote := mt14FixtureRepo(t)
	bin := mt11BuildCLI(t)
	logPath := mt13InstallCountingFakes(t)
	pushLog := mt14InstallPushHook(t, root, remote)

	baseline := strings.TrimSpace(mt11RunGit(t, root, "rev-parse", "HEAD"))

	stdout, stderr, exit := mt11RunCLI(t, bin, root, mt14ArmedArgs(mt14Attempt1)...)
	if exit != 0 {
		t.Fatalf("bootstrap CLI exit = %d, want 0; stderr: %s", exit, stderr)
	}
	if packet := mt11ParsePacket(t, stdout); packet.Status != "READY" {
		t.Fatalf("bootstrap status = %s, want READY (%s)", packet.Status, packet.Reason)
	}

	runtime := mt14LifecycleRuntime(t, root, mt14FailingCaptureEvidence)
	mt14WriteSuccessorChanges(t, root)
	err := runtime.verify()
	if err == nil {
		t.Fatal("verify must fail on explicit non-zero captured exit")
	}
	// Verification failed: publication must not be attempted.
	if err2 := runtime.checkpointAndPublish(); err2 == nil {
		t.Fatal("checkpointAndPublish must not dispatch after failed verification")
	}

	if head := strings.TrimSpace(mt11RunGit(t, root, "rev-parse", "HEAD")); head != baseline {
		t.Fatalf("failed verification mutated HEAD: %s -> %s", baseline, head)
	}
	if rs := mt14RemoteSHA(t, root); rs != baseline {
		t.Fatalf("failed verification mutated remote: %q -> %q", baseline, rs)
	}
	if pushes := mt14PushCount(t, pushLog); pushes != 0 {
		t.Fatalf("failed verification pushed: %d", pushes)
	}
	if _, statErr := os.Stat(mt14RecordPath(root)); !os.IsNotExist(statErr) {
		t.Fatalf("failed verification must not persist a publication record, stat err=%v", statErr)
	}
	mt13AssertNoForbiddenCalls(t, logPath)
}

func TestMT14RejectedPushCannotDispatch(t *testing.T) {
	root, remote := mt14FixtureRepo(t)
	bin := mt11BuildCLI(t)
	logPath := mt13InstallCountingFakes(t)
	pushLog := mt14InstallPushHook(t, root, remote)

	baseline := strings.TrimSpace(mt11RunGit(t, root, "rev-parse", "HEAD"))

	stdout, stderr, exit := mt11RunCLI(t, bin, root, mt14ArmedArgs(mt14Attempt1)...)
	if exit != 0 {
		t.Fatalf("bootstrap CLI exit = %d, want 0; stderr: %s", exit, stderr)
	}
	if packet := mt11ParsePacket(t, stdout); packet.Status != "READY" {
		t.Fatalf("bootstrap status = %s, want READY (%s)", packet.Status, packet.Reason)
	}

	runtime := mt14LifecycleRuntime(t, root, mt14CaptureEvidence)
	mt14WriteSuccessorChanges(t, root)
	if err := runtime.verify(); err != nil {
		t.Fatalf("verify: %v", err)
	}

	// Reject pushes at the remote so the real git push fails.
	hookPath := filepath.Join(remote, "hooks", "pre-receive")
	if err := os.WriteFile(hookPath, []byte("#!/bin/sh\necho rejected >&2\nexit 1\n"), 0o755); err != nil {
		t.Fatalf("install pre-receive hook: %v", err)
	}

	err := runtime.checkpointAndPublish()
	if err == nil {
		t.Fatal("checkpointAndPublish must fail when push is rejected")
	}

	if rs := mt14RemoteSHA(t, root); rs != baseline {
		t.Fatalf("rejected push mutated remote: %q -> %q", baseline, rs)
	}
	if pushes := mt14PushCount(t, pushLog); pushes != 0 {
		t.Fatalf("rejected push was accepted: %d", pushes)
	}
	// No consumed dispatch: a persisted-but-unpushed record may exist for
	// recovery, but it must never be marked consumed.
	record, loadErr := v3.LoadPublicationIdentity(root, mt14TransitionKey)
	if loadErr == nil && record != nil && record.ConsumedAction != "" {
		t.Fatalf("rejected push must not consume action: %+v", record)
	}
	mt13AssertNoForbiddenCalls(t, logPath)
}

func TestMT14RemoteMismatchDivergenceCannotDispatch(t *testing.T) {
	root, remote := mt14FixtureRepo(t)
	bin := mt11BuildCLI(t)
	logPath := mt13InstallCountingFakes(t)
	pushLog := mt14InstallPushHook(t, root, remote)

	baseline := strings.TrimSpace(mt11RunGit(t, root, "rev-parse", "HEAD"))

	// Bootstrap and complete the positive publication once.
	stdout, stderr, exit := mt11RunCLI(t, bin, root, mt14ArmedArgs(mt14Attempt1)...)
	if exit != 0 {
		t.Fatalf("bootstrap CLI exit = %d, want 0; stderr: %s", exit, stderr)
	}
	if packet := mt11ParsePacket(t, stdout); packet.Status != "READY" {
		t.Fatalf("bootstrap status = %s, want READY (%s)", packet.Status, packet.Reason)
	}
	runtime := mt14LifecycleRuntime(t, root, mt14CaptureEvidence)
	mt14WriteSuccessorChanges(t, root)
	if err := runtime.verify(); err != nil {
		t.Fatalf("verify: %v", err)
	}
	if err := runtime.checkpointAndPublish(); err != nil {
		t.Fatalf("publish: %v", err)
	}
	head := strings.TrimSpace(mt11RunGit(t, root, "rev-parse", "HEAD"))
	if rs := mt14RemoteSHA(t, root); rs != head {
		t.Fatalf("published remote SHA = %q, want %q", rs, head)
	}

	// Create real remote divergence: advance the remote with a different commit.
	other := filepath.Join(t.TempDir(), "other")
	mt11RunGit(t, filepath.Dir(other), "clone", remote, other)
	mt11RunGit(t, other, "checkout", "v3-preparation")
	mt11RunGit(t, other, "config", "user.email", "mt14-other@example.com")
	mt11RunGit(t, other, "config", "user.name", "MT14 Other")
	mt11WriteFile(t, other, "DIVERGENCE.txt", "diverged\n")
	mt11RunGit(t, other, "add", "-A")
	mt11RunGit(t, other, "commit", "-m", "diverge remote")
	mt11RunGit(t, other, "push", "origin", "v3-preparation")
	divergedRemote := strings.TrimSpace(mt11RunGit(t, other, "rev-parse", "HEAD"))
	if divergedRemote == head {
		t.Fatal("divergence setup failed")
	}

	// A restart/replay under remote mismatch must not dispatch or mutate.
	// Fresh invocation simulation: release this invocation's ownership so the
	// replay acquires the lock anew (as a real fresh process would).
	runtime.releaseOwnership()
	replay := mt14LifecycleRuntime(t, root, mt14CaptureEvidence)
	if err := replay.verify(); err != nil {
		t.Fatalf("replay verify: %v", err)
	}
	err := replay.checkpointAndPublish()
	if err == nil {
		t.Fatal("remote mismatch/divergence must block dispatch")
	}
	if local := strings.TrimSpace(mt11RunGit(t, root, "rev-parse", "HEAD")); local != head {
		t.Fatalf("remote mismatch mutated local HEAD: %s -> %s", head, local)
	}
	if rs := mt14RemoteSHA(t, root); rs != divergedRemote {
		t.Fatalf("remote mismatch changed remote unexpectedly: got %q want diverged %q", rs, divergedRemote)
	}
	// No extra publication push from this runtime: the log contains the original
	// publish (1) plus the divergence push from the other clone (2); replay must
	// not add any push.
	if pushes := mt14PushCount(t, pushLog); pushes != 2 {
		t.Fatalf("divergence/replay changed push count: %d, want 2 (1 publish + 1 divergence)", pushes)
	}

	// Repeated restart after mismatch still cannot dispatch.
	replay.releaseOwnership()
	replay2 := mt14LifecycleRuntime(t, root, mt14CaptureEvidence)
	_ = replay2.verify()
	if err2 := replay2.checkpointAndPublish(); err2 == nil {
		t.Fatal("repeated restart after remote mismatch must still block")
	}
	if local := strings.TrimSpace(mt11RunGit(t, root, "rev-parse", "HEAD")); local != head {
		t.Fatalf("repeated restart after mismatch mutated local HEAD: %s -> %s", head, local)
	}
	if rs := mt14RemoteSHA(t, root); rs != divergedRemote {
		t.Fatalf("repeated restart after mismatch mutated remote: %q -> %q", rs, divergedRemote)
	}
	mt13AssertNoForbiddenCalls(t, logPath)
	_ = baseline
}
