package main

import (
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"strings"
	"testing"
	"time"

	v3 "github.com/tamzrod/operation_cwal/runtime/v3"
)

// MT20 — Durable recovery and predecessor reconciliation through the real CLI
// (S3-04/S3-05).
//
// S3-04: every durability boundary of the publisher now leaves a durable
// publication identity record. Boundary kills (the CP153 TestBoundary153
// kill-wrapper pattern) after add, commit, push and ls-remote each leave
// recoverable evidence; restarts through the real CLI bootstrap either resume
// proven pending work to READY or block with an explicit diagnostic — never a
// silent READY without reconciliation.
//
// S3-05: the resolved dispatch action is recorded on the durable record before
// consumption, and startup reconciliation consumes an outstanding predecessor
// exactly once from recorded evidence (or the single proven fact of an
// advanced CURRENT task in the published state).

const (
	mt20Writer  = "mt20-writer"
	mt20Attempt = "MT20-RESTART-1"
	mt20Session = "mt20-session"
)

func mt20RestartArgs() []string {
	return []string{
		"-writer-id", mt20Writer,
		"-attempt-id", mt20Attempt,
		"-session", mt20Session,
	}
}

// TestMT20HelperProcess is the disposable-process entry point for boundary
// kills: it drives the real lifecycle to publication with a PATH-wrapped git
// that kills this process after the POINT command. It is skipped in normal runs.
func TestMT20HelperProcess(t *testing.T) {
	root := os.Getenv("CW_MT20_ROOT")
	if root == "" {
		t.Skip("MT20 helper process; not invoked directly")
	}
	rt := mt14LifecycleRuntime(t, root, mt14CaptureEvidence)
	mt14WriteSuccessorChanges(t, root)
	if err := rt.verify(); err != nil {
		t.Fatal(err)
	}
	os.Setenv("CW_PID", strconv.Itoa(os.Getpid()))
	t.Fatal(rt.checkpointAndPublish())
}

// mt20AssertRestartReady asserts a CLI bootstrap restart reaches READY on the
// successor identity and the predecessor was consumed exactly once.
func mt20AssertRestartReady(t *testing.T, bin, root string) {
	t.Helper()
	stdout, _, exit := mt11RunCLI(t, bin, root, mt20RestartArgs()...)
	if exit != 0 {
		t.Fatalf("restart must reach READY, got exit %d", exit)
	}
	packet := mt11ParsePacket(t, stdout)
	if packet.Status != "READY" || packet.Reason != "" {
		t.Fatalf("restart packet = %s (%s), want READY with no reason", packet.Status, packet.Reason)
	}
	if packet.CurrentTask != mt14SuccessorID {
		t.Fatalf("restart CURRENT = %q, want successor %q", packet.CurrentTask, mt14SuccessorID)
	}
	rec, err := v3.LoadPublicationIdentity(root, mt14TransitionKey)
	if err != nil || rec == nil {
		t.Fatalf("reload publication identity: %v", err)
	}
	if rec.ConsumedAction != mt14SuccessorAction || rec.ConsumedAt.IsZero() {
		t.Fatalf("predecessor not consumed exactly once: %+v", rec)
	}
}

// mt20AssertRestartBlocked asserts a CLI bootstrap restart blocks with a BLOCKED
// packet whose reason contains every wanted fragment.
func mt20AssertRestartBlocked(t *testing.T, bin, root string, wantReasons ...string) {
	t.Helper()
	stdout, _, exit := mt11RunCLI(t, bin, root, mt20RestartArgs()...)
	if exit == 0 {
		t.Fatalf("restart must block, got exit 0; stdout: %s", stdout)
	}
	packet := mt11ParsePacket(t, stdout)
	if packet.Status != "BLOCKED" {
		t.Fatalf("restart packet = %s (%s), want BLOCKED", packet.Status, packet.Reason)
	}
	for _, want := range wantReasons {
		if !strings.Contains(packet.Reason, want) {
			t.Fatalf("block reason %q must contain %q", packet.Reason, want)
		}
	}
}

// TestMT20BoundaryKillLeavesDurableRecordAtEveryBoundary is the S3-04 control:
// against the unmodified parent, kills after add/commit/push left no record at
// all (record=false) and restarts silently reached READY or blocked on the
// ahead gate. With durable boundary persistence every kill leaves a record, and
// restarts either resume proven pending work to READY (push/ls-remote) or block
// with an explicit reconciliation diagnostic (add/commit). Idempotent restarts
// under the same writer+attempt identity repeat the same outcome without
// mutation.
func TestMT20BoundaryKillLeavesDurableRecordAtEveryBoundary(t *testing.T) {
	bin := mt11BuildCLI(t)
	logPath := mt13InstallCountingFakes(t)

	git, err := exec.LookPath("git")
	if err != nil {
		t.Fatalf("look up git: %v", err)
	}
	dir := t.TempDir()
	wrapper := "#!/bin/sh\nset -e\nif [ \"$CW_PID\" = \"$PPID\" ] && [ \"$1\" = \"$POINT\" ]; then\n" +
		git + " \"$@\"\nkill -KILL \"$CW_PID\"\nelse exec " + git + " \"$@\"; fi\n"
	if err := os.WriteFile(filepath.Join(dir, "git"), []byte(wrapper), 0o755); err != nil {
		t.Fatalf("write git wrapper: %v", err)
	}

	for _, point := range []string{"add", "commit", "push", "ls-remote"} {
		t.Run(point, func(t *testing.T) {
			root, _ := mt14FixtureRepo(t)
			cmd := exec.Command(os.Args[0], "-test.run=^TestMT20HelperProcess$")
			cmd.Env = append(os.Environ(),
				"CW_MT20_ROOT="+root,
				"POINT="+point,
				"PATH="+dir+string(os.PathListSeparator)+os.Getenv("PATH"),
			)
			out, runErr := cmd.CombinedOutput()
			if runErr == nil || !strings.Contains(runErr.Error(), "killed") {
				t.Fatalf("helper must be killed at %s boundary, got %v\n%s", point, runErr, out)
			}

			// S3-04: every durability boundary leaves a durable record.
			rec, loadErr := v3.LoadPublicationIdentity(root, mt14TransitionKey)
			if loadErr != nil || rec == nil {
				t.Fatalf("boundary %s: durable publication record missing after kill (S3-04 regression): %v", point, loadErr)
			}

			switch point {
			case "add":
				// PENDING record with HEAD still at the parent: interrupted
				// before commit; resume never commits.
				mt20AssertRestartBlocked(t, bin, root, "interrupted publication", "before commit")
			case "commit":
				// PENDING record but HEAD moved past the recorded parent: the
				// record does not match repository history.
				mt20AssertRestartBlocked(t, bin, root, "does not match repository history")
			case "push", "ls-remote":
				// COMMITTED record; the push completed before the kill, so the
				// trusted remote carries the recorded commit: restart consumes
				// the predecessor exactly once and reaches READY.
				mt20AssertRestartReady(t, bin, root)
			}

			// Idempotent restart under the same writer+attempt identity.
			switch point {
			case "push", "ls-remote":
				mt20AssertRestartReady(t, bin, root)
			case "add":
				mt20AssertRestartBlocked(t, bin, root, "interrupted publication", "before commit")
			case "commit":
				mt20AssertRestartBlocked(t, bin, root, "does not match repository history")
			}
		})
	}

	// MT13: zero forbidden model/child invocations across the whole path.
	mt13AssertNoForbiddenCalls(t, logPath)
}

// TestMT20S305RestartConsumesPredecessorExactlyOnce is the S3-05 control: the
// resolved dispatch action is recorded on the durable record before consumption,
// and a restart with an outstanding predecessor consumes it exactly once from
// recorded evidence — never an inferred or empty dispatch.
func TestMT20S305RestartConsumesPredecessorExactlyOnce(t *testing.T) {
	root, _ := mt14FixtureRepo(t)
	bin := mt11BuildCLI(t)
	logPath := mt13InstallCountingFakes(t)

	rt := mt14LifecycleRuntime(t, root, mt14CaptureEvidence)
	mt14WriteSuccessorChanges(t, root)
	if err := rt.verify(); err != nil {
		t.Fatalf("verify: %v", err)
	}
	if err := rt.checkpointAndPublish(); err != nil {
		t.Fatalf("checkpointAndPublish: %v", err)
	}

	head := strings.TrimSpace(mt11RunGit(t, root, "rev-parse", "HEAD"))
	rec, err := v3.LoadPublicationIdentity(root, mt14TransitionKey)
	if err != nil || rec == nil {
		t.Fatalf("load publication identity: %v", err)
	}

	// S3-04/S3-05: the durable record reached the published boundary and carries
	// the resolved dispatch action recorded before consumption.
	if rec.Phase != v3.PublicationPhasePublished || rec.RemoteSHA != head {
		t.Fatalf("record boundary = phase %q remote %q, want PUBLISHED/%s", rec.Phase, rec.RemoteSHA, head)
	}
	if rec.DispatchAction != mt14SuccessorAction {
		t.Fatalf("dispatch action not recorded on durable record: %+v", rec)
	}

	// Simulate the interruption window: publication completed but consumption
	// never landed. The restart must consume exactly once from the recorded
	// action — the S3-05 audit failure was a first restart reaching READY with
	// an empty predecessorConsumed.
	stale := time.Now().Add(-time.Hour).UTC()
	rec.ConsumedAction = ""
	rec.ConsumedAt = stale
	if err := v3.PersistPublicationIdentity(root, rec); err != nil {
		t.Fatalf("re-persist record: %v", err)
	}

	// U17: reconciliation records the published boundary under live invocation
	// ownership. The lifecycle runtime already holds that ownership (U18: the
	// production bootstrap retains it through publication), so reconciliation
	// consumes under the same owner. The lock is released explicitly before the
	// real CLI restart below, which acquires it anew in its own process.
	owner := rt.ownership
	recs, err := v3.ReconcileOutstandingPublications(owner, root, "origin/v3-preparation")
	if err != nil || len(recs) != 1 {
		t.Fatalf("outstanding predecessor must reconcile once, got %v (%d records)", err, len(recs))
	}
	stored, _ := v3.LoadPublicationIdentity(root, mt14TransitionKey)
	if stored.ConsumedAction != mt14SuccessorAction || stored.ConsumedAt.IsZero() {
		t.Fatalf("recorded dispatch action not consumed exactly once: %+v", stored)
	}
	if !stored.ConsumedAt.After(stale) {
		t.Fatalf("consumption timestamp not re-fixed at consumption: %+v", stored)
	}

	// A repeated reconciliation is an idempotent no-op.
	recs, err = v3.ReconcileOutstandingPublications(owner, root, "origin/v3-preparation")
	if err != nil || len(recs) != 0 {
		t.Fatalf("repeated reconciliation must be a no-op, got %v (%d records)", err, len(recs))
	}

	// Release ownership before the CLI subprocess: flock denies same-process
	// re-acquisition, and the restart acquires the lock in its own process.
	if err := owner.Release(); err != nil {
		t.Fatalf("release invocation ownership: %v", err)
	}

	// The real CLI restart hydrates the successor identity with READY.
	stdout, stderr, exit := mt11RunCLI(t, bin, root, "-writer-id", "mt20-s305-writer",
		"-attempt-id", "MT20-S305-1", "-session", mt20Session)
	if exit != 0 {
		t.Fatalf("restart CLI exit = %d, want 0; stderr: %s", exit, stderr)
	}
	packet := mt11ParsePacket(t, stdout)
	if packet.Status != "READY" || packet.CurrentTask != mt14SuccessorID {
		t.Fatalf("restart packet = %s (%s) task %q, want READY/%s", packet.Status, packet.Reason, packet.CurrentTask, mt14SuccessorID)
	}

	mt13AssertNoForbiddenCalls(t, logPath)
}

// TestMT20PersistenceFailureBeforeCommitBlocksPublication: when the pending
// record cannot be persisted, publication fails before the first mutation — no
// commit, no staged work lost, no partial record.
func TestMT20PersistenceFailureBeforeCommitBlocksPublication(t *testing.T) {
	root, _ := mt14FixtureRepo(t)

	// Make the publications store unwritable: an existing empty directory
	// without write permission. The MT08 load step still succeeds (no record),
	// so the failure lands exactly at the pending-boundary persistence.
	pubDir := filepath.Join(root, ".cwal", "publications")
	if err := os.MkdirAll(pubDir, 0o755); err != nil {
		t.Fatalf("mkdir publications store: %v", err)
	}
	if err := os.Chmod(pubDir, 0o555); err != nil {
		t.Fatalf("block publications store: %v", err)
	}
	t.Cleanup(func() { _ = os.Chmod(pubDir, 0o755) })

	rt := mt14LifecycleRuntime(t, root, mt14CaptureEvidence)
	mt14WriteSuccessorChanges(t, root)
	if err := rt.verify(); err != nil {
		t.Fatalf("verify: %v", err)
	}
	baseline := strings.TrimSpace(mt11RunGit(t, root, "rev-parse", "HEAD"))

	err := rt.checkpointAndPublish()
	if err == nil || !strings.Contains(err.Error(), "failed to persist pending publication identity") {
		t.Fatalf("pending persistence failure must block publication, got %v", err)
	}
	if head := strings.TrimSpace(mt11RunGit(t, root, "rev-parse", "HEAD")); head != baseline {
		t.Fatalf("blocked publication must not commit: HEAD moved %s -> %s", baseline, head)
	}
	entries, readErr := os.ReadDir(pubDir)
	if readErr != nil {
		t.Fatalf("read publications store: %v", readErr)
	}
	if len(entries) != 0 {
		t.Fatalf("blocked publication must not leave a partial record: %d entries", len(entries))
	}
}

// TestMT20PersistenceFailureAfterPushLeavesReconcilableRecord: when the
// published-boundary persistence fails after a successful push, the record
// remains at the committed boundary and startup reconciliation completes it
// from actual Git facts — the remote carries the commit, so the predecessor is
// consumed exactly once without re-committing or re-pushing.
func TestMT20PersistenceFailureAfterPushLeavesReconcilableRecord(t *testing.T) {
	root, remote := mt14FixtureRepo(t)

	rt := mt14LifecycleRuntime(t, root, mt14CaptureEvidence)
	mt14WriteSuccessorChanges(t, root)
	if err := rt.verify(); err != nil {
		t.Fatalf("verify: %v", err)
	}

	// post-receive hook: make the publications directory unwritable once the
	// push has been accepted, so the published-boundary persistence fails.
	pubDir := filepath.Join(root, ".cwal", "publications")
	hook := "#!/bin/sh\nchmod 555 " + pubDir + "\n"
	if err := os.WriteFile(filepath.Join(remote, "hooks", "post-receive"), []byte(hook), 0o755); err != nil {
		t.Fatalf("install post-receive hook: %v", err)
	}
	t.Cleanup(func() { _ = os.Chmod(pubDir, 0o755) })

	err := rt.checkpointAndPublish()
	if err == nil || !strings.Contains(err.Error(), "failed to persist published publication identity") {
		t.Fatalf("published persistence failure must surface, got %v", err)
	}

	head := strings.TrimSpace(mt11RunGit(t, root, "rev-parse", "HEAD"))
	fields := strings.Fields(mt11RunGit(t, root, "ls-remote", "origin", "v3-preparation"))
	if len(fields) == 0 || fields[0] != head {
		t.Fatalf("push must have landed before the failure: remote %q, HEAD %q", mt11RunGit(t, root, "ls-remote", "origin", "v3-preparation"), head)
	}

	rec, loadErr := v3.LoadPublicationIdentity(root, mt14TransitionKey)
	if loadErr != nil || rec == nil {
		t.Fatalf("durable record must survive the failed boundary write: %v", loadErr)
	}
	if rec.Phase != v3.PublicationPhaseCommitted || rec.LocalCommitSHA != head || rec.ConsumedAction != "" {
		t.Fatalf("record must remain at the committed boundary, unconsumed: %+v", rec)
	}

	// Restore write access (operator intervention) and reconcile from facts.
	if err := os.Chmod(pubDir, 0o755); err != nil {
		t.Fatalf("restore publications store: %v", err)
	}
	// U18: reconcile under the lifecycle runtime's live invocation ownership;
	// cleanup releases it at test end.
	recs, err := v3.ReconcileOutstandingPublications(rt.ownership, root, "origin/v3-preparation")
	if err != nil || len(recs) != 1 {
		t.Fatalf("committed record must reconcile once, got %v (%d records)", err, len(recs))
	}
	stored, _ := v3.LoadPublicationIdentity(root, mt14TransitionKey)
	if stored.ConsumedAction != mt14SuccessorAction || stored.ConsumedAt.IsZero() {
		t.Fatalf("predecessor not consumed exactly once from facts: %+v", stored)
	}

	// No re-commit and no duplicate push: HEAD is the single publication commit.
	if n := mt14CommitCount(t, root); n != 2 {
		t.Fatalf("commits = %d, want exactly 1 successor (total 2)", n)
	}
}