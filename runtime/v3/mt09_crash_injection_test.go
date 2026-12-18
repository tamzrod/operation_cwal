package v3

import (
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
)

// MT09 — deterministic crash injection around MT08 recovery in disposable
// processes. Each publication lifecycle step runs in a fresh subprocess that
// is killed at an explicit boundary: before commit, after commit, after push,
// after SHA verification and before consumption. A restart process reconciles
// each boundary against actual Git facts and must prove one mutation, one
// published successor and one consumption. Negative controls: restart again
// after consumption, a conflicting remote and a lost acknowledgement must not
// produce duplicate push effects, skipped work or advance under uncertainty.

const (
	mt09HelperEnv     = "CWAL_MT09_HELPER"
	mt09ModeEnv       = "CWAL_MT09_MODE"
	mt09RootEnv       = "CWAL_MT09_ROOT"
	mt09CrashAtEnv    = "CWAL_MT09_CRASH_AT"
	mt09TransitionKey = "CP145/MT09-TASK"

	// mt09SuccessorAction is the successor action consumed exactly once.
	mt09SuccessorAction = "next-task:MT09-SUCCESSOR"

	// mt09CrashExitCode is the exit status of an injected crash.
	mt09CrashExitCode = 97

	// mt09ReconcileErrorExitCode marks a reconciliation that blocked under
	// uncertainty (unknown remote, divergence) without mutation.
	mt09ReconcileErrorExitCode = 3
)

// Crash injection boundaries around the MT08 recovery lifecycle.
const (
	mt09BeforeCommit         = "before-commit"
	mt09AfterCommit          = "after-commit"
	mt09AfterPush            = "after-push"
	mt09AfterSHAVerification = "after-sha-verification"
	mt09BeforeConsumption    = "before-consumption"
)

// mt09Git runs a git command in dir and returns trimmed output plus the error,
// without failing the test: crash paths must observe real failures.
func mt09Git(dir string, args ...string) (string, error) {
	cmd := exec.Command("git", args...)
	cmd.Dir = dir
	out, err := cmd.CombinedOutput()
	return strings.TrimSpace(string(out)), err
}

// mt09GitOrFail runs a git command and fails the test on error.
func mt09GitOrFail(t *testing.T, dir string, args ...string) string {
	t.Helper()
	out, err := mt09Git(dir, args...)
	if err != nil {
		t.Fatalf("git %s: %v\n%s", strings.Join(args, " "), err, out)
	}
	return out
}

// mt09Crash prints the crash marker and terminates the disposable process.
func mt09Crash(boundary string) {
	fmt.Printf("MT09-CRASH %s\n", boundary)
	os.Exit(mt09CrashExitCode)
}

// mt09Fail prints an explicit error marker and exits nonzero.
func mt09Fail(format string, args ...interface{}) {
	fmt.Printf("MT09-ERROR "+format+"\n", args...)
	os.Exit(mt09ReconcileErrorExitCode)
}

// TestMT09HelperProcess is the disposable-process entry point. It is skipped
// in normal runs and re-executed by the parent tests with an explicit mode,
// repository root and crash boundary.
func TestMT09HelperProcess(t *testing.T) {
	if os.Getenv(mt09HelperEnv) != "1" {
		t.Skip("MT09 helper process; not invoked directly")
	}
	root := os.Getenv(mt09RootEnv)
	switch os.Getenv(mt09ModeEnv) {
	case "publish":
		mt09RunPublishHelper(t, root, os.Getenv(mt09CrashAtEnv))
	case "lost-ack":
		mt09RunLostAckHelper(t, root)
	case "reconcile":
		mt09RunReconcileHelper(t, root)
	default:
		mt09Fail("unknown MT09 helper mode %q", os.Getenv(mt09ModeEnv))
	}
}

// mt09RunPublishHelper runs the publication lifecycle in this disposable
// process, crashing at the requested boundary. Steps: write successor content,
// commit, persist the MT08 publication identity record, push, verify the remote
// SHA and consume the successor action exactly once.
func mt09RunPublishHelper(t *testing.T, root, crashAt string) {
	t.Helper()
	ac := mt07NewCheckpointManager(root)

	// U18: the conditional owned claim runs under this process's invocation
	// ownership, exactly as production Run holds it through publication.
	owner, err := AcquireInvocationOwnership(root)
	if err != nil {
		mt09Fail("acquire invocation ownership: %v", err)
	}
	defer owner.Release()

	baseline, err := mt09Git(root, "rev-parse", "HEAD")
	if err != nil {
		mt09Fail("baseline rev-parse: %v", err)
	}

	// Step 1: successor content in the worktree.
	mt07WriteFile(t, root, "runtime/v3/impl.go", "package v3\n\n// MT09 successor\n")
	if crashAt == mt09BeforeCommit {
		mt09Crash(mt09BeforeCommit)
	}

	// Step 2: commit the successor.
	if _, err := mt09Git(root, "add", "--", "runtime/v3/impl.go"); err != nil {
		mt09Fail("stage successor: %v", err)
	}
	if _, err := mt09Git(root, "commit", "-m", "MT09 successor"); err != nil {
		mt09Fail("commit successor: %v", err)
	}
	local, err := mt09Git(root, "rev-parse", "HEAD")
	if err != nil {
		mt09Fail("local rev-parse: %v", err)
	}

	// Step 3: persist the MT08 publication identity record before the push so
	// a crash leaves a reconcilable LOCAL_AHEAD publication.
	record := mt08Record(mt09TransitionKey, baseline, local, local)
	if err := PersistPublicationIdentity(root, record); err != nil {
		mt09Fail("persist publication identity: %v", err)
	}
	if crashAt == mt09AfterCommit {
		mt09Crash(mt09AfterCommit)
	}

	// Step 4: push the recorded commit pinned by SHA (no force).
	if err := ac.pushPinnedCommit(local); err != nil {
		mt09Fail("push successor: %v", err)
	}
	if crashAt == mt09AfterPush {
		mt09Crash(mt09AfterPush)
	}

	// Step 5: verify the trusted remote SHA.
	remoteSHA, err := ac.getRemoteGitSHA()
	if err != nil {
		mt09Fail("remote SHA verification: %v", err)
	}
	if remoteSHA != local {
		mt09Fail("remote SHA %s does not match recorded commit %s", remoteSHA, local)
	}
	if crashAt == mt09AfterSHAVerification {
		mt09Crash(mt09AfterSHAVerification)
	}

	// Step 6: consume the successor action exactly once as a conditional owned
	// claim (U18).
	if crashAt == mt09BeforeConsumption {
		mt09Crash(mt09BeforeConsumption)
	}
	if _, outcome, err := ConsumePublicationIdentity(owner, root, mt09TransitionKey, mt09SuccessorAction); err != nil {
		mt09Fail("consume successor: %v", err)
	} else if outcome != PublicationClaimFresh {
		mt09Fail("first consumption must be a fresh claim success, got outcome %d", outcome)
	}
	fmt.Println("MT09-PUBLISHED-AND-CONSUMED")
}

// mt09RunLostAckHelper simulates a lost acknowledgement: the push reaches the
// trusted remote but the process dies before it observes any result. The only
// proven facts on restart are the remote itself and the persisted record.
func mt09RunLostAckHelper(t *testing.T, root string) {
	t.Helper()

	baseline, err := mt09Git(root, "rev-parse", "HEAD")
	if err != nil {
		mt09Fail("baseline rev-parse: %v", err)
	}
	mt07WriteFile(t, root, "runtime/v3/impl.go", "package v3\n\n// MT09 successor\n")
	if _, err := mt09Git(root, "add", "--", "runtime/v3/impl.go"); err != nil {
		mt09Fail("stage successor: %v", err)
	}
	if _, err := mt09Git(root, "commit", "-m", "MT09 successor"); err != nil {
		mt09Fail("commit successor: %v", err)
	}
	local, err := mt09Git(root, "rev-parse", "HEAD")
	if err != nil {
		mt09Fail("local rev-parse: %v", err)
	}
	record := mt08Record(mt09TransitionKey, baseline, local, local)
	if err := PersistPublicationIdentity(root, record); err != nil {
		mt09Fail("persist publication identity: %v", err)
	}

	// The push transfers to the remote, then the process dies before any
	// acknowledgement is observed: no verification, no consumption.
	if _, err := mt09Git(root, "push", "origin", "v3-preparation"); err != nil {
		mt09Fail("push successor: %v", err)
	}
	mt09Crash("lost-acknowledgement")
}

// mt09RunReconcileHelper is the restart process: it reconciles the persisted
// publication identity against actual Git facts, resumes only proven pending
// work and consumes the successor exactly once. A missing record (crash before
// commit) completes the pending publication from scratch without duplicating
// the successor commit. An already-consumed publication proves replay is
// rejected without mutation.
func mt09RunReconcileHelper(t *testing.T, root string) {
	t.Helper()
	ac := mt07NewCheckpointManager(root)

	// U17: resume records the published boundary under ownership; this restart
	// process acquires the invocation lock exactly as production Run does.
	owner, err := AcquireInvocationOwnership(root)
	if err != nil {
		mt09Fail("acquire invocation ownership: %v", err)
	}
	defer owner.Release()

	record, err := LoadPublicationIdentity(root, mt09TransitionKey)
	if err != nil {
		mt09Fail("load publication identity: %v", err)
	}
	if record == nil {
		// Crash before commit: nothing was published. Complete the pending
		// publication from scratch; the successor content may already sit in
		// the worktree, so stage exactly that path and never re-commit an
		// existing successor.
		head, err := mt09Git(root, "rev-parse", "HEAD")
		if err != nil {
			mt09Fail("baseline rev-parse: %v", err)
		}
		mt07WriteFile(t, root, "runtime/v3/impl.go", "package v3\n\n// MT09 successor\n")
		if _, err := mt09Git(root, "add", "--", "runtime/v3/impl.go"); err != nil {
			mt09Fail("stage successor: %v", err)
		}
		if _, err := mt09Git(root, "commit", "-m", "MT09 successor"); err != nil {
			mt09Fail("commit successor: %v", err)
		}
		local, err := mt09Git(root, "rev-parse", "HEAD")
		if err != nil {
			mt09Fail("local rev-parse: %v", err)
		}
		if local == head {
			mt09Fail("restart produced no successor commit: skipped work")
		}
		rec := mt08Record(mt09TransitionKey, head, local, local)
		if err := PersistPublicationIdentity(root, rec); err != nil {
			mt09Fail("persist publication identity: %v", err)
		}
		if err := ac.pushPinnedCommit(local); err != nil {
			mt09Fail("push successor: %v", err)
		}
		remoteSHA, err := ac.getRemoteGitSHA()
		if err != nil {
			mt09Fail("remote SHA verification: %v", err)
		}
		if remoteSHA != local {
			mt09Fail("remote SHA %s does not match recorded commit %s", remoteSHA, local)
		}
		if _, outcome, err := ConsumePublicationIdentity(owner, root, mt09TransitionKey, mt09SuccessorAction); err != nil {
			mt09Fail("consume successor: %v", err)
		} else if outcome != PublicationClaimFresh {
			mt09Fail("first consumption must be a fresh claim success, got outcome %d", outcome)
		}
		fmt.Println("MT09-STATUS PUBLISHED")
		fmt.Println("MT09-CONSUMED " + mt09SuccessorAction)
		return
	}

	rec, err := ac.ReconcilePublicationIdentity(record)
	if err != nil {
		// Unknown remote or divergence: block without mutation and without
		// inferred success.
		mt09Fail("%v", err)
	}
	fmt.Println("MT09-STATUS " + rec.Status)

	if rec.Status == PublicationStatusLocalAhead {
		rec, err = ac.ResumePendingPublication(owner, record)
		if err != nil {
			mt09Fail("resume pending publication: %v", err)
		}
		fmt.Println("MT09-RESUMED-STATUS " + rec.Status)
	}

	loaded, err := LoadPublicationIdentity(root, mt09TransitionKey)
	if err != nil {
		mt09Fail("reload publication identity: %v", err)
	}
	if strings.TrimSpace(loaded.ConsumedAction) == "" {
		consumed, outcome, err := ConsumePublicationIdentity(owner, root, mt09TransitionKey, mt09SuccessorAction)
		if err != nil {
			mt09Fail("consume successor: %v", err)
		}
		if outcome != PublicationClaimFresh {
			mt09Fail("first consumption must be a fresh claim success, got outcome %d", outcome)
		}
		fmt.Println("MT09-CONSUMED " + consumed.ConsumedAction)
		return
	}

	// Already consumed (U18): an identical completed claim is observed as
	// already consumed without a new dispatch or write; a conflicting action
	// blocks explicitly.
	before, readErr := os.ReadFile(filepath.Join(root, ".cwal", "publications", "CP145__MT09-TASK.json"))
	if readErr != nil {
		mt09Fail("read record before replay: %v", readErr)
	}
	if _, outcome, err := ConsumePublicationIdentity(owner, root, mt09TransitionKey, mt09SuccessorAction); err != nil ||
		outcome != PublicationClaimAlreadyConsumed {
		mt09Fail("replay of consumed publication was not observed as already consumed: outcome=%d err=%v", outcome, err)
	}
	if _, _, err := ConsumePublicationIdentity(owner, root, mt09TransitionKey, mt09SuccessorAction+"-conflict"); err == nil ||
		!strings.Contains(err.Error(), "already consumed") {
		mt09Fail("conflicting replay was not rejected: %v", err)
	}
	after, readErr := os.ReadFile(filepath.Join(root, ".cwal", "publications", "CP145__MT09-TASK.json"))
	if readErr != nil {
		mt09Fail("read record after replay: %v", readErr)
	}
	if string(after) != string(before) {
		mt09Fail("replay must not mutate the record")
	}
	fmt.Println("MT09-REPLAY-REJECTED")
}

// mt09RunHelper re-executes the test binary as a disposable MT09 process and
// asserts the exit status and required output markers.
func mt09RunHelper(t *testing.T, mode, root, crashAt string, wantExit int, wantMarkers ...string) string {
	t.Helper()
	cmd := exec.Command(os.Args[0], "-test.run=TestMT09HelperProcess")
	cmd.Env = append(os.Environ(),
		mt09HelperEnv+"=1",
		mt09ModeEnv+"="+mode,
		mt09RootEnv+"="+root,
	)
	if crashAt != "" {
		cmd.Env = append(cmd.Env, mt09CrashAtEnv+"="+crashAt)
	}
	out, err := cmd.CombinedOutput()
	output := string(out)

	exitErr, ok := err.(*exec.ExitError)
	switch {
	case wantExit == 0 && err != nil:
		t.Fatalf("MT09 %s process failed unexpectedly: %v\n%s", mode, err, output)
	case wantExit != 0 && !ok:
		t.Fatalf("MT09 %s process must exit %d, got success\n%s", mode, wantExit, output)
	case ok && exitErr.ExitCode() != wantExit:
		t.Fatalf("MT09 %s process exit = %d, want %d\n%s", mode, exitErr.ExitCode(), wantExit, output)
	}
	for _, marker := range wantMarkers {
		if !strings.Contains(output, marker) {
			t.Fatalf("MT09 %s output missing %q:\n%s", mode, marker, output)
		}
	}
	return output
}

// mt09InstallPushHook installs a post-receive hook on the bare fixture remote
// that appends every accepted push to a log file, so duplicate push effects are
// observable facts rather than inferred from SHAs.
func mt09InstallPushHook(t *testing.T, root, remote string) string {
	t.Helper()
	logPath := filepath.Join(filepath.Dir(root), "pushes.log")
	hook := "#!/bin/sh\nwhile read old new ref; do echo \"$ref $old $new\" >> " + logPath + "; done\n"
	hookPath := filepath.Join(remote, "hooks", "post-receive")
	if err := os.WriteFile(hookPath, []byte(hook), 0o755); err != nil {
		t.Fatalf("install push hook: %v", err)
	}
	return logPath
}

// mt09PushCount returns the number of pushes accepted by the remote.
func mt09PushCount(t *testing.T, logPath string) int {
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

// mt09PublishBaseline publishes the fixture baseline so the trusted remote
// branch exists before the publication lifecycle — an absent remote branch is
// an unknown remote, never a local-ahead — then resets the push log so only
// lifecycle pushes are counted.
func mt09PublishBaseline(t *testing.T, root, logPath string) {
	t.Helper()
	mt07RunGit(t, root, "push", "origin", "v3-preparation")
	if err := os.Remove(logPath); err != nil && !os.IsNotExist(err) {
		t.Fatalf("reset push log: %v", err)
	}
}

// mt09CommitCount returns the number of commits reachable from HEAD.
func mt09CommitCount(t *testing.T, root string) int {
	t.Helper()
	out := mt09GitOrFail(t, root, "rev-list", "--count", "HEAD")
	var n int
	if _, err := fmt.Sscanf(out, "%d", &n); err != nil {
		t.Fatalf("parse commit count %q: %v", out, err)
	}
	return n
}

// mt09AssertRecovered proves the recovered end state: exactly one successor
// commit, exactly one accepted push, remote SHA equal to local HEAD and the
// recorded publication commit, and the successor action consumed exactly once.
func mt09AssertRecovered(t *testing.T, root, logPath string) {
	t.Helper()

	if n := mt09CommitCount(t, root); n != 2 {
		t.Fatalf("successor commits = %d, want exactly 1 (total 2): duplicate or skipped work", n-1)
	}
	if pushes := mt09PushCount(t, logPath); pushes != 1 {
		t.Fatalf("accepted pushes = %d, want exactly 1: duplicate push effects", pushes)
	}

	head, err := mt09Git(root, "rev-parse", "HEAD")
	if err != nil {
		t.Fatalf("rev-parse HEAD: %v", err)
	}
	if remote := mt07RemoteSHA(t, root); remote != head {
		t.Fatalf("remote SHA %s does not match local HEAD %s: publication not verified", remote, head)
	}

	record, err := LoadPublicationIdentity(root, mt09TransitionKey)
	if err != nil || record == nil {
		t.Fatalf("publication identity missing after recovery: %v", err)
	}
	if record.LocalCommitSHA != head {
		t.Fatalf("recorded publication commit %s does not match HEAD %s", record.LocalCommitSHA, head)
	}
	if record.ConsumedAction != mt09SuccessorAction || record.ConsumedAt.IsZero() {
		t.Fatalf("successor action not consumed exactly once: %+v", record)
	}
}

// TestMT09CrashBeforeCommitRecoversWithOneMutation proves the before-commit
// boundary: the disposable process dies before any commit, and the restart
// completes the pending publication with exactly one mutation, one published
// successor and one consumption.
func TestMT09CrashBeforeCommitRecoversWithOneMutation(t *testing.T) {
	root, remote := mt07FixtureRepo(t)
	logPath := mt09InstallPushHook(t, root, remote)
	mt09PublishBaseline(t, root, logPath)

	mt09RunHelper(t, "publish", root, mt09BeforeCommit, mt09CrashExitCode,
		"MT09-CRASH "+mt09BeforeCommit)

	output := mt09RunHelper(t, "reconcile", root, "", 0,
		"MT09-STATUS PUBLISHED", "MT09-CONSUMED "+mt09SuccessorAction)
	if strings.Contains(output, "MT09-ERROR") {
		t.Fatalf("restart must not block on a clean before-commit crash:\n%s", output)
	}

	mt09AssertRecovered(t, root, logPath)
}

// TestMT09CrashAfterCommitResumesPushOnly proves the after-commit boundary: the
// record and successor commit exist locally but nothing was pushed. The restart
// reconciles LOCAL_AHEAD, resumes with the push of the recorded commit only —
// no second commit — and consumes exactly once.
func TestMT09CrashAfterCommitResumesPushOnly(t *testing.T) {
	root, remote := mt07FixtureRepo(t)
	logPath := mt09InstallPushHook(t, root, remote)
	mt09PublishBaseline(t, root, logPath)

	mt09RunHelper(t, "publish", root, mt09AfterCommit, mt09CrashExitCode,
		"MT09-CRASH "+mt09AfterCommit)

	headBefore, err := mt09Git(root, "rev-parse", "HEAD")
	if err != nil {
		t.Fatalf("rev-parse HEAD: %v", err)
	}

	output := mt09RunHelper(t, "reconcile", root, "", 0,
		"MT09-STATUS "+PublicationStatusLocalAhead,
		"MT09-RESUMED-STATUS "+PublicationStatusPublished,
		"MT09-CONSUMED "+mt09SuccessorAction)
	if strings.Contains(output, "MT09-ERROR") {
		t.Fatalf("restart must resume a clean local-ahead publication:\n%s", output)
	}

	headAfter, err := mt09Git(root, "rev-parse", "HEAD")
	if err != nil {
		t.Fatalf("rev-parse HEAD: %v", err)
	}
	if headBefore != headAfter {
		t.Fatalf("resume must not commit: HEAD moved %s -> %s", headBefore, headAfter)
	}

	mt09AssertRecovered(t, root, logPath)
}

// TestMT09CrashAfterPushDoesNotRepush proves the after-push boundary: the push
// completed but the process died before SHA verification. The restart observes
// the published remote, never re-pushes and consumes exactly once.
func TestMT09CrashAfterPushDoesNotRepush(t *testing.T) {
	root, remote := mt07FixtureRepo(t)
	logPath := mt09InstallPushHook(t, root, remote)
	mt09PublishBaseline(t, root, logPath)

	mt09RunHelper(t, "publish", root, mt09AfterPush, mt09CrashExitCode,
		"MT09-CRASH "+mt09AfterPush)

	output := mt09RunHelper(t, "reconcile", root, "", 0,
		"MT09-STATUS "+PublicationStatusPublished,
		"MT09-CONSUMED "+mt09SuccessorAction)
	if strings.Contains(output, "MT09-RESUMED-STATUS") {
		t.Fatalf("published publication must not resume a push:\n%s", output)
	}

	mt09AssertRecovered(t, root, logPath)
}

// TestMT09CrashAfterSHAVerificationConsumesOnce proves the after-SHA-
// verification boundary: publication is fully verified but consumption never
// happened. The restart consumes exactly once and a further restart rejects the
// replay without mutation.
func TestMT09CrashAfterSHAVerificationConsumesOnce(t *testing.T) {
	root, remote := mt07FixtureRepo(t)
	logPath := mt09InstallPushHook(t, root, remote)
	mt09PublishBaseline(t, root, logPath)

	mt09RunHelper(t, "publish", root, mt09AfterSHAVerification, mt09CrashExitCode,
		"MT09-CRASH "+mt09AfterSHAVerification)

	output := mt09RunHelper(t, "reconcile", root, "", 0,
		"MT09-STATUS "+PublicationStatusPublished,
		"MT09-CONSUMED "+mt09SuccessorAction)
	if strings.Contains(output, "MT09-ERROR") {
		t.Fatalf("verified publication must consume on restart:\n%s", output)
	}

	mt09AssertRecovered(t, root, logPath)

	// A further restart after consumption rejects the replay without mutation.
	output = mt09RunHelper(t, "reconcile", root, "", 0,
		"MT09-STATUS "+PublicationStatusConsumed, "MT09-REPLAY-REJECTED")
	if strings.Contains(output, "MT09-CONSUMED") {
		t.Fatalf("consumed publication must not consume again:\n%s", output)
	}
	mt09AssertRecovered(t, root, logPath)
}

// TestMT09CrashBeforeConsumptionConsumesExactlyOnce proves the before-
// consumption boundary: everything is verified and published but the successor
// action was never consumed. The restart consumes exactly once; no duplicate
// dispatch and no skipped work.
func TestMT09CrashBeforeConsumptionConsumesExactlyOnce(t *testing.T) {
	root, remote := mt07FixtureRepo(t)
	logPath := mt09InstallPushHook(t, root, remote)
	mt09PublishBaseline(t, root, logPath)

	mt09RunHelper(t, "publish", root, mt09BeforeConsumption, mt09CrashExitCode,
		"MT09-CRASH "+mt09BeforeConsumption)

	output := mt09RunHelper(t, "reconcile", root, "", 0,
		"MT09-STATUS "+PublicationStatusPublished,
		"MT09-CONSUMED "+mt09SuccessorAction)
	if strings.Contains(output, "MT09-ERROR") {
		t.Fatalf("restart must consume the pending successor:\n%s", output)
	}

	mt09AssertRecovered(t, root, logPath)
}

// TestMT09RestartAfterConsumptionIsIdempotent proves the negative control: a
// fully completed publication restarted again produces no duplicate push
// effects, no second consumption and no skipped work.
func TestMT09RestartAfterConsumptionIsIdempotent(t *testing.T) {
	root, remote := mt07FixtureRepo(t)
	logPath := mt09InstallPushHook(t, root, remote)
	mt09PublishBaseline(t, root, logPath)

	mt09RunHelper(t, "publish", root, "", 0, "MT09-PUBLISHED-AND-CONSUMED")
	mt09AssertRecovered(t, root, logPath)

	output := mt09RunHelper(t, "reconcile", root, "", 0,
		"MT09-STATUS "+PublicationStatusConsumed, "MT09-REPLAY-REJECTED")
	if strings.Contains(output, "MT09-CONSUMED") {
		t.Fatalf("restart after consumption must not consume again:\n%s", output)
	}

	mt09AssertRecovered(t, root, logPath)
}

// TestMT09ConflictingRemoteBlocksRecoveryWithoutMutation proves the negative
// control: after a crash at the after-commit boundary, an independently
// advanced remote makes reconciliation diverge. The restart blocks explicitly
// without mutation: no push, no consumption, HEAD and record unchanged.
func TestMT09ConflictingRemoteBlocksRecoveryWithoutMutation(t *testing.T) {
	root, remote := mt07FixtureRepo(t)
	logPath := mt09InstallPushHook(t, root, remote)
	mt09PublishBaseline(t, root, logPath)

	mt09RunHelper(t, "publish", root, mt09AfterCommit, mt09CrashExitCode,
		"MT09-CRASH "+mt09AfterCommit)

	headBefore, err := mt09Git(root, "rev-parse", "HEAD")
	if err != nil {
		t.Fatalf("rev-parse HEAD: %v", err)
	}
	recordPath := filepath.Join(root, ".cwal", "publications", "CP145__MT09-TASK.json")
	recordBefore, err := os.ReadFile(recordPath)
	if err != nil {
		t.Fatalf("read publication record: %v", err)
	}

	// Advance the remote independently so it diverges from the local successor:
	// the baseline branch exists, and a second clone pushes an unrelated
	// remote-side successor that local history does not carry.
	base := filepath.Dir(root)

	clone := filepath.Join(base, "conflict-clone")
	mt07RunGit(t, base, "clone", remote, clone)
	mt07RunGit(t, clone, "config", "user.email", "test@example.com")
	mt07RunGit(t, clone, "config", "user.name", "test")
	mt07RunGit(t, clone, "fetch", "origin")
	mt07RunGit(t, clone, "checkout", "-B", "v3-preparation", "origin/v3-preparation")
	mt07WriteFile(t, clone, "runtime/v3/impl.go", "package v3\n\n// conflicting remote side\n")
	mt07RunGit(t, clone, "add", "--", "runtime/v3/impl.go")
	mt07RunGit(t, clone, "commit", "-m", "conflicting remote successor")
	mt07RunGit(t, clone, "push", "origin", "v3-preparation")

	pushesBefore := mt09PushCount(t, logPath)

	output := mt09RunHelper(t, "reconcile", root, "", mt09ReconcileErrorExitCode, "MT09-ERROR")
	if !strings.Contains(output, "diverged") {
		t.Fatalf("conflicting remote must block with divergence, got:\n%s", output)
	}

	headAfter, err := mt09Git(root, "rev-parse", "HEAD")
	if err != nil {
		t.Fatalf("rev-parse HEAD: %v", err)
	}
	if headBefore != headAfter {
		t.Fatalf("blocked reconciliation must not mutate HEAD: %s -> %s", headBefore, headAfter)
	}
	recordAfter, err := os.ReadFile(recordPath)
	if err != nil {
		t.Fatalf("read publication record: %v", err)
	}
	if string(recordAfter) != string(recordBefore) {
		t.Fatal("blocked reconciliation must not mutate the persisted record")
	}
	if pushes := mt09PushCount(t, logPath); pushes != pushesBefore {
		t.Fatalf("blocked reconciliation must not push: pushes %d -> %d", pushesBefore, pushes)
	}
	if record, err := LoadPublicationIdentity(root, mt09TransitionKey); err != nil ||
		strings.TrimSpace(record.ConsumedAction) != "" {
		t.Fatalf("blocked reconciliation must not consume: %+v, %v", record, err)
	}
}

// TestMT09LostAcknowledgementDoesNotDuplicatePush proves the negative control:
// the push reaches the trusted remote but the process dies before observing any
// acknowledgement. The restart reconciles from remote facts, consumes exactly
// once and produces no duplicate push effect.
func TestMT09LostAcknowledgementDoesNotDuplicatePush(t *testing.T) {
	root, remote := mt07FixtureRepo(t)
	logPath := mt09InstallPushHook(t, root, remote)
	mt09PublishBaseline(t, root, logPath)

	mt09RunHelper(t, "lost-ack", root, "", mt09CrashExitCode,
		"MT09-CRASH lost-acknowledgement")

	output := mt09RunHelper(t, "reconcile", root, "", 0,
		"MT09-STATUS "+PublicationStatusPublished,
		"MT09-CONSUMED "+mt09SuccessorAction)
	if strings.Contains(output, "MT09-RESUMED-STATUS") {
		t.Fatalf("lost acknowledgement must not trigger a second push:\n%s", output)
	}

	mt09AssertRecovered(t, root, logPath)
}