package main

import (
	"context"
	"encoding/json"
	"errors"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"syscall"
	"testing"
	"time"

	v3 "github.com/tamzrod/operation_cwal/runtime/v3"
)

// U08 execution-claim controls (finding B / R2 / R9): the execution claim is a
// write-ahead marker persisted after identity validation and before any worker
// effect, and the worker result is persisted before verification. Matching
// re-entry is guarded with existing attempt evidence: an unstarted registered
// attempt resumes serially and succeeds; a claimed attempt without a proven
// worker result blocks as an unknown outcome without replay, without inferring
// a failed attempt and without incrementing failure counters; a claimed attempt
// with a proven worker result forbids replay of the worker step.

const (
	u08PollInterval = 50 * time.Millisecond
	u08BarrierWait  = 30 * time.Second

	// u08ExportJSON is the successful session export payload shared by the
	// fakes; the session identity is a compile-time constant.
	u08ExportJSON = `echo '{"info":{"id":"` + mt14Session + `","outcome":"succeeded","time":{"idle":1000}},"messages":[]}'`
)

// u08AttemptRecord loads the durable attempt record for assertions.
func u08AttemptRecord(t *testing.T, root, attemptID string) *v3.AttemptProvenance {
	t.Helper()
	rec, err := v3.NewProvenanceStore(filepath.Join(root, ".cwal")).LoadAttemptProvenance(attemptID)
	if err != nil {
		t.Fatalf("load attempt record %s: %v", attemptID, err)
	}
	return rec
}

// u08WriteOpencodeFake installs a PATH-wrapped opencode fake with the given
// export-case body. Any other invocation is recorded as forbidden and exits 96.
func u08WriteOpencodeFake(t *testing.T, dir, exportBody string) {
	t.Helper()
	script := "#!/bin/sh\nset -eu\ncase \"$*\" in\n" +
		" \"session export " + mt14Session + "\")\n" + exportBody + " ;;\n" +
		" \"api GET /api/session/active\")\n" +
		"   echo '{\"data\":{}}' ;;\n" +
		" *) echo \"$*\" >> \"$U08_DIR/forbidden\"; exit 96 ;;\nesac\n"
	if err := os.WriteFile(filepath.Join(dir, "opencode"), []byte(script), 0o755); err != nil {
		t.Fatalf("write opencode fake: %v", err)
	}
}

// u08WritePhaseAwareFake installs the kill-test fake. The first phase runs the
// given export-case body (blocking at the release gate); once the restart flag
// exists, any worker contact — including a session export — is recorded as
// forbidden and exits 96. Phases are selected by the flag file rather than by
// overwriting the script, so a blocked fake always resumes against its own
// parsed body. Kill controls terminate the whole invocation process group
// (u08KillProcessGroup), so no fake outlives its invocation.
func u08WritePhaseAwareFake(t *testing.T, dir, firstPhaseBody string) {
	t.Helper()
	script := "#!/bin/sh\nset -eu\ncase \"$*\" in\n" +
		" \"session export " + mt14Session + "\")\n" +
		"   if [ -f \"$U08_DIR/restart\" ]; then\n" +
		"     echo \"session export during restart\" >> \"$U08_DIR/forbidden\"\n" +
		"     exit 96\n" +
		"   fi\n" +
		firstPhaseBody + " ;;\n" +
		" \"api GET /api/session/active\")\n" +
		"   echo '{\"data\":{}}' ;;\n" +
		" *) echo \"$*\" >> \"$U08_DIR/forbidden\"; exit 96 ;;\nesac\n"
	if err := os.WriteFile(filepath.Join(dir, "opencode"), []byte(script), 0o755); err != nil {
		t.Fatalf("write opencode fake: %v", err)
	}
}

// u08KillProcessGroup terminates the invocation's entire process group — the
// CLI and every worker fake it spawned — so no orphaned fake survives a kill
// control. The invocation leads its own process group (u08StartCLI).
func u08KillProcessGroup(t *testing.T, cmd *exec.Cmd) {
	t.Helper()
	if err := syscall.Kill(-cmd.Process.Pid, syscall.SIGKILL); err != nil {
		t.Fatalf("kill invocation process group: %v", err)
	}
}

// u08StartCLI starts one armed full-Run invocation as a real subprocess with
// the fake service directory first on PATH. Start runs synchronously so the
// caller owns cmd.Process before returning; only Wait runs in the goroutine.
// The invocation leads its own process group, so a kill test can terminate the
// CLI and every worker fake it spawned together — no orphaned fake survives.
func u08StartCLI(t *testing.T, bin, root, dir string, args ...string) (*exec.Cmd, chan struct{}, *int) {
	t.Helper()
	cmd := exec.Command(bin, args...)
	cmd.Dir = root
	cmd.WaitDelay = 5 * time.Second
	cmd.SysProcAttr = &syscall.SysProcAttr{Setpgid: true}
	cmd.Env = append(os.Environ(),
		"PATH="+dir+string(os.PathListSeparator)+os.Getenv("PATH"),
		"U08_DIR="+dir, "U08_ROOT="+root)
	if err := cmd.Start(); err != nil {
		t.Fatalf("start invocation: %v", err)
	}
	done := make(chan struct{})
	exitCode := new(int)
	go func() {
		defer close(done)
		err := cmd.Wait()
		code := 0
		if err != nil {
			var exitErr *exec.ExitError
			if errors.As(err, &exitErr) {
				code = exitErr.ExitCode()
			} else {
				t.Errorf("wait invocation: %v", err)
				code = -2
			}
		}
		*exitCode = code
	}()
	return cmd, done, exitCode
}

// u08WaitFor polls a condition with a bounded timeout and explicit diagnostics.
func u08WaitFor(t *testing.T, desc string, cond func() bool) {
	t.Helper()
	deadline := time.Now().Add(u08BarrierWait)
	for !cond() {
		if time.Now().After(deadline) {
			t.Fatalf("inconclusive: %s did not occur within %s", desc, u08BarrierWait)
		}
		time.Sleep(u08PollInterval)
	}
}

// u08RunToCompletion runs one armed invocation to completion and returns its
// combined output and exit code.
func u08RunToCompletion(t *testing.T, bin, root, dir string, args ...string) (string, int) {
	t.Helper()
	ctx, cancel := context.WithTimeout(context.Background(), 60*time.Second)
	defer cancel()
	cmd := exec.CommandContext(ctx, bin, args...)
	cmd.Dir = root
	cmd.WaitDelay = 5 * time.Second
	cmd.Env = append(os.Environ(),
		"PATH="+dir+string(os.PathListSeparator)+os.Getenv("PATH"),
		"U08_DIR="+dir, "U08_ROOT="+root)
	out, err := cmd.CombinedOutput()
	if ctx.Err() != nil {
		t.Fatal(ctx.Err())
	}
	if err == nil {
		return string(out), 0
	}
	var exitErr *exec.ExitError
	if errors.As(err, &exitErr) {
		return string(out), exitErr.ExitCode()
	}
	t.Fatalf("run invocation: %v", err)
	return "", -2
}

// TestU08ClaimExecutionGuardInProcess proves the guard logic directly: an
// unclaimed registered attempt is eligible for first entry (the claim persists
// once); a claimed attempt without a proven worker result blocks as an unknown
// outcome; a claimed attempt with a proven worker result forbids replay of the
// worker step. Blocked re-entry never mutates durable evidence.
func TestU08ClaimExecutionGuardInProcess(t *testing.T) {
	root := t.TempDir()
	const attemptID = "U08-GUARD-ATTEMPT"

	store := v3.NewProvenanceStore(filepath.Join(root, ".cwal"))
	if _, err := store.RecordAttemptStart(
		attemptID, "TASK-A", "V3-P001", 171,
		"tamzrod/operation_cwal", "v3-preparation", "sha-base",
		[]string{"runtime/v3/"}, "ARMED_AUTONOMOUS", "u08-writer", "", "",
	); err != nil {
		t.Fatalf("register attempt: %v", err)
	}

	runtime := &Runtime{
		config: &RuntimeConfig{
			PackageID: "V3-P001",
			AttemptID: attemptID,
			WriterID:  "u08-writer",
		},
		repoRoot: root,
	}

	// First entry: the claim persists exactly once.
	if err := runtime.claimExecution(); err != nil {
		t.Fatalf("first claim must succeed for an unstarted registered attempt: %v", err)
	}
	rec := u08AttemptRecord(t, root, attemptID)
	if rec.ExecutionClaimedAt.IsZero() || !rec.WorkerCompletedAt.IsZero() {
		t.Fatalf("claim must be durable with no worker result yet: %+v", rec)
	}
	claimedBytes, err := os.ReadFile(filepath.Join(root, ".cwal", "attempts", attemptID+".json"))
	if err != nil {
		t.Fatalf("read claimed record: %v", err)
	}

	// Unknown outcome: a second re-entry blocks explicitly without mutation.
	err = runtime.claimExecution()
	if err == nil || !strings.Contains(err.Error(), "unknown execution outcome") {
		t.Fatalf("claimed attempt without worker result must block as unknown, got %v", err)
	}
	if after, _ := os.ReadFile(filepath.Join(root, ".cwal", "attempts", attemptID+".json")); string(after) != string(claimedBytes) {
		t.Fatalf("blocked re-entry mutated durable evidence:\nbefore=%s\nafter=%s", claimedBytes, after)
	}

	// Proven worker result: replay of the worker step is forbidden.
	if err := store.RecordWorkerResult(rec, "SUCCESS"); err != nil {
		t.Fatalf("record worker result: %v", err)
	}
	err = runtime.claimExecution()
	if err == nil || !strings.Contains(err.Error(), "replay of the worker step is forbidden") {
		t.Fatalf("claimed attempt with proven result must forbid replay, got %v", err)
	}

	// An unregistered attempt fails closed.
	runtime.config.AttemptID = "U08-GUARD-UNKNOWN"
	if err := runtime.claimExecution(); err == nil || !strings.Contains(err.Error(), "not registered") {
		t.Fatalf("unregistered attempt must fail closed, got %v", err)
	}
}

// TestU08SerialUnstartedResumeSucceeds proves the serial unstarted resume: an
// attempt registered without a prior claim is eligible for first entry, and one
// matching armed invocation claims execution before Phase 4, records the worker
// result before verification and completes with clean success — exactly one
// worker marker, one managed edit, one accepted push and a clean tree.
func TestU08SerialUnstartedResumeSucceeds(t *testing.T) {
	bin := mt11BuildCLI(t)
	root, remote := mt14FixtureRepo(t)
	pushLog := mt14InstallPushHook(t, root, remote)
	parent := mt14RemoteSHA(t, root)
	dir := t.TempDir()

	u08WriteOpencodeFake(t, dir, `
   if [ ! -f "$U08_DIR/worker-$PPID" ]; then
     touch "$U08_DIR/worker-$PPID"
     echo '// managed implementation edit' >> "$U08_ROOT/runtime/v3/impl.go"
   fi
   echo export >> "$U08_DIR/exports"
   `+u08ExportJSON)

	// Pre-register the attempt without a claim: exactly the state an
	// interruption between registration and claim would leave behind.
	head := strings.TrimSpace(mt11RunGit(t, root, "rev-parse", "HEAD"))
	const attemptID = "U08-RESUME-ATTEMPT"
	if _, err := v3.NewProvenanceStore(filepath.Join(root, ".cwal")).RecordAttemptStart(
		attemptID, mt14TaskID, "V3-P001", mt14Checkpoint,
		"tamzrod/operation_cwal", "v3-preparation", head,
		[]string{"runtime/v3/", "workflow/v3/"}, "ARMED_AUTONOMOUS", mt14WriterID, mt14Session, "",
	); err != nil {
		t.Fatalf("pre-register unstarted attempt: %v", err)
	}

	out, exit := u08RunToCompletion(t, bin, root, dir, mt14ArmedArgs(attemptID)...)
	if exit != 0 {
		t.Fatalf("serial unstarted resume must succeed, exit=%d out=%s", exit, out)
	}
	if !strings.Contains(out, "Phase 3.6: Persist execution claim") ||
		!strings.Contains(out, "Execution claim persisted for attempt "+attemptID+" before Phase 4") {
		t.Fatalf("claim must persist before Phase 4; out=%s", out)
	}
	if !strings.Contains(out, "Phase 4: Execute microtask") {
		t.Fatalf("Phase 4 not reached; out=%s", out)
	}
	if !strings.Contains(out, "Worker result recorded for attempt "+attemptID+" before Phase 5") {
		t.Fatalf("worker result must persist before verification; out=%s", out)
	}

	rec := u08AttemptRecord(t, root, attemptID)
	if rec.ExecutionClaimedAt.IsZero() || rec.WorkerOutcome != "SUCCESS" || rec.WorkerCompletedAt.IsZero() {
		t.Fatalf("durable record must hold claim and proven worker result: %+v", rec)
	}

	markers, err := filepath.Glob(filepath.Join(dir, "worker-*"))
	if err != nil {
		t.Fatal(err)
	}
	if len(markers) != 1 {
		t.Fatalf("expected one worker marker, got %v", markers)
	}
	impl, err := os.ReadFile(filepath.Join(root, "runtime", "v3", "impl.go"))
	if err != nil {
		t.Fatal(err)
	}
	if strings.Count(string(impl), "// managed implementation edit") != 1 {
		t.Fatalf("expected one managed edit; impl.go=%s", impl)
	}
	headAfter := strings.TrimSpace(mt11RunGit(t, root, "rev-parse", "HEAD"))
	remoteAfter := mt14RemoteSHA(t, root)
	if headAfter != remoteAfter || remoteAfter == parent {
		t.Fatalf("publication refs head=%s remote-after=%s parent=%s", headAfter, remoteAfter, parent)
	}
	if pushes := mt14PushCount(t, pushLog); pushes != 1 {
		t.Fatalf("expected one accepted push, got %d", pushes)
	}
	if status := strings.TrimSpace(mt11RunGit(t, root, "status", "--porcelain")); status != "" {
		t.Fatalf("tree not clean after success: %q", status)
	}
	forbidden, _ := os.ReadFile(filepath.Join(dir, "forbidden"))
	if len(forbidden) > 0 {
		t.Fatalf("forbidden invocations recorded: %s", forbidden)
	}
	t.Logf("U08 serial unstarted resume green: claim=%s worker-result=%q one-marker one-edit pushes=1 head==remote=%s",
		rec.ExecutionClaimedAt.Format(time.RFC3339), rec.WorkerOutcome, headAfter)
}

// TestU08KillBeforeEffectBlocksUnknownOutcome proves the kill-before-effect
// control: after the claim persists and before any worker effect, killing the
// invocation leaves an unknown outcome. The matching restart blocks explicitly
// with the unknown-outcome diagnostic before Phase 4, never infers a failed
// attempt (no failure count, record stays IN_PROGRESS) and preserves evidence.
func TestU08KillBeforeEffectBlocksUnknownOutcome(t *testing.T) {
	bin := mt11BuildCLI(t)
	root, remote := mt14FixtureRepo(t)
	mt14InstallPushHook(t, root, remote)
	dir := t.TempDir()

	// The fake blocks at the first export before any marker or edit, so the
	// kill lands strictly between claim persistence and worker effect.
	u08WritePhaseAwareFake(t, dir, `
   while [ ! -f "$U08_DIR/release" ]; do sleep 0.1; done
   if [ ! -f "$U08_DIR/worker-$PPID" ]; then
     touch "$U08_DIR/worker-$PPID"
     echo '// managed implementation edit' >> "$U08_ROOT/runtime/v3/impl.go"
   fi
   echo export >> "$U08_DIR/exports"
   `+u08ExportJSON)

	const attemptID = "U08-KILL-BEFORE"
	cmd, done, _ := u08StartCLI(t, bin, root, dir, mt14ArmedArgs(attemptID)...)

	// Wait until the claim is durable, then kill before any worker effect.
	recordPath := filepath.Join(root, ".cwal", "attempts", attemptID+".json")
	u08WaitFor(t, "execution claim persistence", func() bool {
		data, err := os.ReadFile(recordPath)
		return err == nil && hasPersistedExecutionClaim(data)
	})
	u08KillProcessGroup(t, cmd)
	<-done
	t.Logf("U08 kill-before-effect: pid=%d killed after claim persistence", cmd.Process.Pid)

	// No worker effect occurred before the kill.
	if markers, _ := filepath.Glob(filepath.Join(dir, "worker-*")); len(markers) != 0 {
		t.Fatalf("kill-before-effect must leave no worker marker, got %v", markers)
	}
	impl, err := os.ReadFile(filepath.Join(root, "runtime", "v3", "impl.go"))
	if err != nil {
		t.Fatal(err)
	}
	if strings.Contains(string(impl), "// managed implementation edit") {
		t.Fatalf("kill-before-effect must leave impl.go unedited; impl.go=%s", impl)
	}

	// Arm the restart phase: any worker contact by the restart — including a
	// session export — is recorded as forbidden by the same fake.
	if err := os.WriteFile(filepath.Join(dir, "restart"), []byte("1\n"), 0o644); err != nil {
		t.Fatalf("arm restart phase: %v", err)
	}

	out, exit := u08RunToCompletion(t, bin, root, dir, mt14ArmedArgs(attemptID)...)
	if exit == 0 {
		t.Fatalf("restart must block on the unknown outcome, exit=0 out=%s", out)
	}
	if !strings.Contains(out, "unknown execution outcome") {
		t.Fatalf("restart must report the unknown-outcome block, got: %s", out)
	}
	if strings.Contains(out, "Phase 4: Execute microtask") {
		t.Fatalf("restart must block before Phase 4, got: %s", out)
	}

	// Evidence preserved: one attempt record, still IN_PROGRESS with the claim
	// and no worker result; no failure inferred or counted.
	rec := u08AttemptRecord(t, root, attemptID)
	if rec.Status != "IN_PROGRESS" {
		t.Fatalf("unknown outcome must never infer a failed attempt, status=%q reason=%q", rec.Status, rec.FailureReason)
	}
	if rec.ExecutionClaimedAt.IsZero() || !rec.WorkerCompletedAt.IsZero() {
		t.Fatalf("durable record must hold the claim and no result: %+v", rec)
	}
	names, err := filepath.Glob(filepath.Join(root, ".cwal", "attempts", "*.json"))
	if err != nil {
		t.Fatal(err)
	}
	if len(names) != 1 {
		t.Fatalf("restart must not create extra attempt records: %v", names)
	}
	forbidden, _ := os.ReadFile(filepath.Join(dir, "forbidden"))
	if len(forbidden) > 0 {
		t.Fatalf("restart contacted the worker: %s", forbidden)
	}
	t.Logf("U08 kill-before-effect restart blocked explicitly: unknown outcome, no failure count, evidence preserved")
}

// TestU08KillAfterEditPreservesEvidenceAndBlocks proves the kill-after-edit
// control: after the worker edit and before the worker result persists, killing
// the invocation leaves an unknown outcome. The matching restart blocks
// explicitly without replaying the worker step; the edit and claim evidence are
// preserved and no failure is inferred or counted.
func TestU08KillAfterEditPreservesEvidenceAndBlocks(t *testing.T) {
	bin := mt11BuildCLI(t)
	root, remote := mt14FixtureRepo(t)
	mt14InstallPushHook(t, root, remote)
	dir := t.TempDir()

	// The fake performs the managed edit and then blocks inside the export call,
	// so the kill lands strictly after the edit and before result persistence.
	u08WritePhaseAwareFake(t, dir, `
   if [ ! -f "$U08_DIR/worker-$PPID" ]; then
     touch "$U08_DIR/worker-$PPID"
     echo '// managed implementation edit' >> "$U08_ROOT/runtime/v3/impl.go"
   fi
   while [ ! -f "$U08_DIR/release" ]; do sleep 0.1; done
   echo export >> "$U08_DIR/exports"
   `+u08ExportJSON)

	const attemptID = "U08-KILL-AFTER"
	cmd, done, _ := u08StartCLI(t, bin, root, dir, mt14ArmedArgs(attemptID)...)

	// Wait until the worker edit is durable, then kill before any result.
	implPath := filepath.Join(root, "runtime", "v3", "impl.go")
	u08WaitFor(t, "worker edit", func() bool {
		data, err := os.ReadFile(implPath)
		return err == nil && strings.Contains(string(data), "// managed implementation edit")
	})
	u08KillProcessGroup(t, cmd)
	<-done
	t.Logf("U08 kill-after-edit: pid=%d killed after worker edit, before result persistence", cmd.Process.Pid)

	// Evidence preserved: the marker and the managed edit survive the kill.
	markers, _ := filepath.Glob(filepath.Join(dir, "worker-*"))
	if len(markers) != 1 {
		t.Fatalf("expected one preserved worker marker, got %v", markers)
	}
	impl, err := os.ReadFile(implPath)
	if err != nil {
		t.Fatal(err)
	}
	if strings.Count(string(impl), "// managed implementation edit") != 1 {
		t.Fatalf("worker edit must be preserved; impl.go=%s", impl)
	}

	// Arm the restart phase: any worker contact by the restart — including a
	// session export — is recorded as forbidden by the same fake.
	if err := os.WriteFile(filepath.Join(dir, "restart"), []byte("1\n"), 0o644); err != nil {
		t.Fatalf("arm restart phase: %v", err)
	}

	out, exit := u08RunToCompletion(t, bin, root, dir, mt14ArmedArgs(attemptID)...)
	if exit == 0 {
		t.Fatalf("restart must block after an interrupted worker edit, exit=0 out=%s", out)
	}
	if strings.Contains(out, "Phase 4: Execute microtask") {
		t.Fatalf("restart must not replay the worker step, got: %s", out)
	}
	if !strings.Contains(out, "dirty") {
		t.Fatalf("restart must block explicitly on the preserved uncommitted edit, got: %s", out)
	}

	// The claim is durable with no proven result and no failure inferred.
	rec := u08AttemptRecord(t, root, attemptID)
	if rec.Status != "IN_PROGRESS" {
		t.Fatalf("unknown outcome must never infer a failed attempt, status=%q reason=%q", rec.Status, rec.FailureReason)
	}
	if rec.ExecutionClaimedAt.IsZero() || !rec.WorkerCompletedAt.IsZero() {
		t.Fatalf("durable record must hold the claim and no result: %+v", rec)
	}
	names, err := filepath.Glob(filepath.Join(root, ".cwal", "attempts", "*.json"))
	if err != nil {
		t.Fatal(err)
	}
	if len(names) != 1 {
		t.Fatalf("restart must not create extra attempt records: %v", names)
	}
	forbidden, _ := os.ReadFile(filepath.Join(dir, "forbidden"))
	if len(forbidden) > 0 {
		t.Fatalf("restart contacted the worker: %s", forbidden)
	}
	t.Logf("U08 kill-after-edit restart blocked explicitly: edit and claim preserved, no replay, no failure count")
}

// A zero time.Time is serialized even with omitempty. Wait for the actual
// claim, not the earlier registration that merely contains the field.
func hasPersistedExecutionClaim(data []byte) bool {
	var record struct {
		At time.Time `json:"execution_claimed_at"`
	}
	return json.Unmarshal(data, &record) == nil && !record.At.IsZero()
}
