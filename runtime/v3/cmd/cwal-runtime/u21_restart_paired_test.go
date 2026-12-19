package main

import (
	"context"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"syscall"
	"testing"
	"time"

	v3 "github.com/tamzrod/operation_cwal/runtime/v3"
)

// U21 — process tests only covering PLAN lines 51–53 from durable COMMITTED
// through claim plus external faults, with paired restarts. Each cut
// interrupts one real armed invocation at a durable boundary of the DESIGN
// recovery table (or restores an external fact), then runs two fresh-process
// restarts against the preserved evidence:
//
//   - line 51 (after durable COMMITTED; after push before acknowledgement;
//     after remote query before persistence): the first restart verifies Git
//     facts, pushes only a proven pending candidate and records the verified
//     remote identity before consumption; the second restart observes one
//     accepted publication with no replay. The remote query is distinguished
//     before (push done, query not yet) and after (query done, PUBLISHED not
//     yet persisted) the push via the invocation git log.
//   - line 52 (after durable PUBLISHED immediately before consumption; after
//     consumption): a restart finishes only a missing claim; previously
//     consumed stays consumed; identical evidence with no fresh claim or
//     duplicate dispatch. The live PUBLISHED→consumption window carries no
//     observable Git boundary, so the before-consumption state is injected
//     through a gated recovery restart that blocks inside the dispatch-action
//     derivation (git show) after the PUBLISHED record is durable — the same
//     documented pattern as the U20 registration-window witness.
//   - line 53 (failed identity persistence, rejection, incorrect SHA,
//     unreachable or divergent remote): the restart blocks without inferred
//     dispatch while proof is absent; external access is restored in a
//     separate positive control and reconciliation happens only after proof.
//
// Controls at every cut: durable phase, exact remote, one accepted publication
// where proven, no duplicate winner (consumed exactly once), worker count,
// HEAD and unchanged remote on blocked restarts. Restarts run with worker
// contact forbidden by the phase-aware fake; kill controls terminate the whole
// invocation process group. Process tests only — no production implementation
// edits are expected or made in this unit.

const (
	u21AttemptID = "U21-CUT"
	u21Edit      = "// managed implementation edit"
)

// u21Fixture is one cut's disposable environment: the real CLI binary, a clean
// fixture repository with a counting bare remote, a PATH-wrapped git that logs
// every command and can gate or kill at a chosen boundary (and can return a
// controlled incorrect remote reply), and the phase-aware opencode fake.
type u21Fixture struct {
	bin, root, remote, dir string
	pushLog, gitLog        string
	parent                 string
}

func u21Setup(t *testing.T, fakeBody string) *u21Fixture {
	t.Helper()
	bin := mt11BuildCLI(t)
	root, remote := mt14FixtureRepo(t)
	pushLog := mt14InstallPushHook(t, root, remote)
	parent := mt14RemoteSHA(t, root)
	dir := t.TempDir()
	u08WritePhaseAwareFake(t, dir, fakeBody)

	realGit, err := exec.LookPath("git")
	if err != nil {
		t.Fatal(err)
	}
	gitLog := filepath.Join(dir, "gitlog")
	wrapper := "#!/bin/sh\n" +
		"printf 'git %s\\n' \"$*\" >> \"" + gitLog + "\"\n" +
		"u21_cmd=\"$*\"\n" +
		"u21_match() { case \" $u21_cmd \" in *\" $1 \"*) return 0;; esac; return 1; }\n" +
		"if [ -n \"$U21_GATE\" ] && u21_match \"$U21_GATE\"; then\n" +
		"  while [ ! -f \"$U21_DIR/release-$U21_GATE\" ]; do sleep 0.05; done\n" +
		"fi\n" +
		"if [ -n \"$U21_FAKE_REMOTE_SHA\" ] && u21_match \"ls-remote\"; then\n" +
		"  printf '%s\\trefs/heads/v3-preparation\\n' \"$U21_FAKE_REMOTE_SHA\"\n" +
		"  printf 'git exit 0 %s\\n' \"$*\" >> \"" + gitLog + "\"\n" +
		"  exit 0\n" +
		"fi\n" +
		"\"" + realGit + "\" \"$@\"\n" +
		"status=$?\n" +
		"printf 'git exit %s %s\\n' \"$status\" \"$*\" >> \"" + gitLog + "\"\n" +
		"if [ -n \"$U21_KILL_AFTER\" ] && u21_match \"$U21_KILL_AFTER\"; then\n" +
		"  kill -KILL $PPID\n" +
		"fi\n" +
		"exit $status\n"
	if err := os.WriteFile(filepath.Join(dir, "git"), []byte(wrapper), 0o755); err != nil {
		t.Fatal(err)
	}
	return &u21Fixture{bin: bin, root: root, remote: remote, dir: dir, pushLog: pushLog, gitLog: gitLog, parent: parent}
}

func (f *u21Fixture) env(extra ...string) []string {
	return append([]string{
		"PATH=" + f.dir + string(os.PathListSeparator) + os.Getenv("PATH"),
		"U08_DIR=" + f.dir, "U08_ROOT=" + f.root,
		"U21_GATE=", "U21_KILL_AFTER=", "U21_FAKE_REMOTE_SHA=", "U21_DIR=" + f.dir,
	}, extra...)
}

func (f *u21Fixture) start(t *testing.T, extraEnv ...string) (*exec.Cmd, chan struct{}) {
	t.Helper()
	outFile, err := os.Create(filepath.Join(f.dir, "output.log"))
	if err != nil {
		t.Fatal(err)
	}
	cmd := exec.Command(f.bin, mt14ArmedArgs(u21AttemptID)...)
	cmd.Dir = f.root
	cmd.WaitDelay = 5 * time.Second
	cmd.SysProcAttr = &syscall.SysProcAttr{Setpgid: true}
	cmd.Env = f.env(extraEnv...)
	cmd.Stdout = outFile
	cmd.Stderr = outFile
	if err := cmd.Start(); err != nil {
		t.Fatal(err)
	}
	done := make(chan struct{})
	go func() { defer close(done); _ = cmd.Wait(); outFile.Close() }()
	return cmd, done
}

func (f *u21Fixture) runWith(t *testing.T, extraEnv ...string) (string, int) {
	t.Helper()
	ctx, cancel := context.WithTimeout(context.Background(), 60*time.Second)
	defer cancel()
	cmd := exec.CommandContext(ctx, f.bin, mt14ArmedArgs(u21AttemptID)...)
	cmd.Dir = f.root
	cmd.WaitDelay = 5 * time.Second
	cmd.Env = f.env(extraEnv...)
	out, err := cmd.CombinedOutput()
	if ctx.Err() != nil {
		t.Fatal(ctx.Err())
	}
	if err == nil {
		return string(out), 0
	}
	var ee *exec.ExitError
	if errors.As(err, &ee) {
		return string(out), ee.ExitCode()
	}
	t.Fatalf("run invocation: %v", err)
	return "", -2
}

func (f *u21Fixture) run(t *testing.T) (string, int) { return f.runWith(t) }

// armRestart arms the phase-aware fake's restart phase: any worker contact by a
// later invocation — including a session export — is recorded as forbidden.
func (f *u21Fixture) armRestart(t *testing.T) {
	t.Helper()
	if err := os.WriteFile(filepath.Join(f.dir, "restart"), []byte("1\n"), 0o644); err != nil {
		t.Fatal(err)
	}
}

// u21Trace is the complete fixture trace at one observation point: worker
// count, durable records and HEAD/remote facts. Blocked restarts must
// reproduce it byte-for-byte; completed publications must advance exactly the
// proven fields.
type u21Trace struct {
	markers, edits, pushes int
	head, remoteSHA        string
	pubBytes               string
	attemptBytes           string
	stateCP153             bool
}

func (s u21Trace) String() string {
	return fmt.Sprintf("markers=%d edits=%d pushes=%d head=%s remote=%s stateCP153=%v\nattempt=%s\npub=%s",
		s.markers, s.edits, s.pushes, s.head, s.remoteSHA, s.stateCP153, s.attemptBytes, s.pubBytes)
}

func u21Snapshot(t *testing.T, f *u21Fixture) u21Trace {
	t.Helper()
	markers, err := filepath.Glob(filepath.Join(f.dir, "worker-*"))
	if err != nil {
		t.Fatal(err)
	}
	impl, err := os.ReadFile(filepath.Join(f.root, "runtime", "v3", "impl.go"))
	if err != nil {
		t.Fatal(err)
	}
	stateBytes, _ := os.ReadFile(filepath.Join(f.root, "workflow", "v3", "state.md"))
	attemptBytes, _ := os.ReadFile(filepath.Join(f.root, ".cwal", "attempts", u21AttemptID+".json"))
	pubBytes, _ := os.ReadFile(mt14RecordPath(f.root))
	return u21Trace{
		markers: len(markers), edits: strings.Count(string(impl), u21Edit),
		pushes: mt14PushCount(t, f.pushLog),
		head:   strings.TrimSpace(mt11RunGit(t, f.root, "rev-parse", "HEAD")),
		pubBytes: string(pubBytes), attemptBytes: string(attemptBytes),
		stateCP153: strings.Contains(string(stateBytes), "Checkpoint: 153"),
		remoteSHA:  mt14RemoteSHA(t, f.root),
	}
}

func u21AssertTraceEqual(t *testing.T, label string, want, got u21Trace) {
	t.Helper()
	if want.String() != got.String() {
		t.Fatalf("%s must preserve the fixture trace:\nwant=%s\ngot=%s", label, want, got)
	}
}

func u21AssertNoWorkerContact(t *testing.T, f *u21Fixture) {
	t.Helper()
	b, _ := os.ReadFile(filepath.Join(f.dir, "forbidden"))
	if len(b) > 0 {
		t.Fatalf("restart contacted the worker: %s", b)
	}
}

// u21AssertPostPublicationBlock asserts a restart that blocked after the
// startup reconciliation completed or preserved the publication. The hydrated
// CURRENT advanced past the registered task and HEAD moved past the recorded
// baseline, so the stale armed attempt identity is refused explicitly at
// registration (MT16/S1-03: explicit reconciliation required, never silent
// READY): no fresh execution claim, no worker replay and no worker contact.
func u21AssertPostPublicationBlock(t *testing.T, f *u21Fixture, out string, exit int) {
	t.Helper()
	if exit == 0 {
		t.Fatalf("restart must block, exit=0 out=%s", out)
	}
	if !strings.Contains(out, "conflicting identity for attempt "+u21AttemptID) {
		t.Fatalf("restart must report conflicting attempt identity, got: %s", out)
	}
	if strings.Contains(out, "Phase 3.6: Persist execution claim") {
		t.Fatalf("restart must not persist a fresh execution claim, got: %s", out)
	}
	if strings.Contains(out, "Phase 4: Execute microtask") {
		t.Fatalf("restart must not replay the worker step, got: %s", out)
	}
	u21AssertNoWorkerContact(t, f)
}

// u21AssertCompletedPublication asserts one accepted publication with the
// verified remote identity recorded before consumption and exactly one winner:
// durable PUBLISHED phase, remote equality with the recorded commit and HEAD,
// the successor action consumed exactly once with the dispatch action bound in
// the same claim, and exactly wantPushes pushes accepted by the remote.
func u21AssertCompletedPublication(t *testing.T, f *u21Fixture, wantPushes int) {
	t.Helper()
	rec, err := v3.LoadPublicationIdentity(f.root, mt14TransitionKey)
	if err != nil || rec == nil {
		t.Fatalf("load publication identity: %v", err)
	}
	if rec.Phase != v3.PublicationPhasePublished {
		t.Fatalf("publication phase = %q, want PUBLISHED: %+v", rec.Phase, rec)
	}
	if rec.RemoteSHA == "" || rec.RemoteSHA != rec.LocalCommitSHA {
		t.Fatalf("verified remote identity not recorded before consumption: remote=%q local=%q", rec.RemoteSHA, rec.LocalCommitSHA)
	}
	if rec.ConsumedAction != mt14SuccessorAction || rec.ConsumedAt.IsZero() {
		t.Fatalf("successor action not consumed exactly once: %+v", rec)
	}
	if rec.DispatchAction != mt14SuccessorAction {
		t.Fatalf("dispatch action not bound by the winning claim: %+v", rec)
	}
	snap := u21Snapshot(t, f)
	if snap.head != rec.LocalCommitSHA || snap.remoteSHA != rec.LocalCommitSHA {
		t.Fatalf("publication refs head=%s remote=%s recorded=%s", snap.head, snap.remoteSHA, rec.LocalCommitSHA)
	}
	if snap.pushes != wantPushes {
		t.Fatalf("accepted pushes = %d, want %d: %s", snap.pushes, wantPushes, snap)
	}
	if snap.markers != 1 || snap.edits != 1 {
		t.Fatalf("exactly one worker effect required, got %s", snap)
	}
	u21AssertNoWorkerContact(t, f)
}

// u21InterruptCommitted interrupts one armed invocation at the durable
// COMMITTED boundary and asserts the preserved interrupted trace: COMMITTED
// record with the recorded commit, advanced HEAD, proven worker result and the
// cut's external facts. A gate cut is killed from the test side once COMMITTED
// is durable (no push yet); a kill-after cut is terminated by the wrapper after
// the matched command completes, so its external fact (push landed, remote
// query done) is already durable when the process exits.
func u21InterruptCommitted(t *testing.T, f *u21Fixture, gate, killAfter string, wantPushes int) u21Trace {
	t.Helper()
	var extra []string
	if gate != "" {
		extra = append(extra, "U21_GATE="+gate)
	}
	if killAfter != "" {
		extra = append(extra, "U21_KILL_AFTER="+killAfter)
	}
	cmd, done := f.start(t, extra...)
	u08WaitFor(t, "committed record", func() bool {
		b, err := os.ReadFile(mt14RecordPath(f.root))
		return err == nil && strings.Contains(string(b), `"phase": "COMMITTED"`)
	})
	if killAfter == "" {
		u08KillProcessGroup(t, cmd)
	}
	<-done
	snap := u21Snapshot(t, f)
	if !strings.Contains(snap.pubBytes, `"phase": "COMMITTED"`) || snap.head == f.parent ||
		snap.pushes != wantPushes || snap.markers != 1 || snap.edits != 1 ||
		!snap.stateCP153 || !strings.Contains(snap.attemptBytes, `"worker_outcome": "SUCCESS"`) {
		t.Fatalf("COMMITTED interruption must preserve the committed record, got %s", snap)
	}
	if wantPushes == 0 {
		if snap.remoteSHA != f.parent {
			t.Fatalf("unpushed COMMITTED interruption must leave the remote unchanged: remote=%s parent=%s", snap.remoteSHA, f.parent)
		}
	} else if snap.remoteSHA != snap.head {
		t.Fatalf("pushed COMMITTED interruption must carry the commit on the remote: remote=%s head=%s", snap.remoteSHA, snap.head)
	}
	return snap
}

// u21AssertLine53Blocked asserts one blocked line-53 restart: the specific
// reconciliation blocker with no inferred dispatch, no Phase 4 replay and no
// worker contact, while every durable fact is preserved — the COMMITTED record
// byte-for-byte, HEAD, worker effects and exactly wantPushes accepted pushes.
// The remote itself is the injected external fault, so it is not compared here.
func u21AssertLine53Blocked(t *testing.T, f *u21Fixture, out string, exit int, blocker string, interrupted u21Trace, wantPushes int) {
	t.Helper()
	if exit == 0 {
		t.Fatalf("restart must block, exit=0 out=%s", out)
	}
	if !strings.Contains(out, blocker) {
		t.Fatalf("restart must report %q, got: %s", blocker, out)
	}
	if strings.Contains(out, "Phase 4: Execute microtask") {
		t.Fatalf("restart must not replay the worker step, got: %s", out)
	}
	u21AssertNoWorkerContact(t, f)
	pubBytes, _ := os.ReadFile(mt14RecordPath(f.root))
	if string(pubBytes) != interrupted.pubBytes {
		t.Fatalf("blocked restart must preserve the COMMITTED record byte-for-byte:\ninterrupted=%s\nobserved=%s", interrupted.pubBytes, pubBytes)
	}
	head := strings.TrimSpace(mt11RunGit(t, f.root, "rev-parse", "HEAD"))
	if head != interrupted.head {
		t.Fatalf("blocked restart must not move HEAD: %s -> %s", interrupted.head, head)
	}
	if pushes := mt14PushCount(t, f.pushLog); pushes != wantPushes {
		t.Fatalf("blocked restart accepted pushes = %d, want %d", pushes, wantPushes)
	}
	markers, _ := filepath.Glob(filepath.Join(f.dir, "worker-*"))
	impl, _ := os.ReadFile(filepath.Join(f.root, "runtime", "v3", "impl.go"))
	if len(markers) != interrupted.markers || strings.Count(string(impl), u21Edit) != interrupted.edits {
		t.Fatalf("blocked restart must preserve worker effects: markers=%d edits=%d", len(markers), strings.Count(string(impl), u21Edit))
	}
}

// u21GitLog returns the invocation git command log.
func u21GitLog(t *testing.T, f *u21Fixture) string {
	t.Helper()
	b, err := os.ReadFile(f.gitLog)
	if err != nil {
		t.Fatal(err)
	}
	return string(b)
}

// TestU21RestartPairedCoversLines51To53 witnesses every PLAN lines 51–53 cut
// from durable COMMITTED through claim plus external faults with paired
// restarts. Line-51 restarts complete only proven pending work, record the
// verified remote identity before consumption and then refuse the stale attempt
// identity; line-52 restarts finish only a missing claim or observe an
// already-consumed publication idempotently; line-53 restarts block without
// inferred dispatch while proof is absent and reconcile only after the external
// fact is restored in a separate positive control.
func TestU21RestartPairedCoversLines51To53(t *testing.T) {
	// Line 51: durable COMMITTED, after push before acknowledgement, after
	// remote query before persistence. The invocation git log distinguishes the
	// remote query before and after the push at each cut.
	line51Cuts := []struct {
		name      string
		gate      string
		killAfter string
	}{
		{name: "after-committed", gate: "push"},
		{name: "after-push-before-query", killAfter: "push"},
		{name: "after-query-before-persistence", killAfter: "ls-remote"},
	}
	for _, cut := range line51Cuts {
		t.Run(cut.name, func(t *testing.T) {
			f := u21Setup(t, u20FakeBody)
			wantPushes := 0
			if cut.killAfter != "" {
				wantPushes = 1
			}
			u21InterruptCommitted(t, f, cut.gate, cut.killAfter, wantPushes)

			log := u21GitLog(t, f)
			switch cut.name {
			case "after-committed":
				if strings.Contains(log, "git exit 0 push") || strings.Contains(log, "ls-remote") {
					t.Fatalf("after-committed must show no completed push and no remote query, got: %s", log)
				}
			case "after-push-before-query":
				if !strings.Contains(log, "git exit 0 push") || strings.Contains(log, "ls-remote") {
					t.Fatalf("after-push-before-query must show a completed push and no remote query, got: %s", log)
				}
			case "after-query-before-persistence":
				pushIdx := strings.Index(log, "git exit 0 push")
				queryIdx := strings.Index(log, "git exit 0 ls-remote")
				if pushIdx < 0 || queryIdx < pushIdx {
					t.Fatalf("after-query-before-persistence must show the remote query after the push, got: %s", log)
				}
			}

			// Restart 1 completes only the proven pending work (the pinned push,
			// or nothing when remote equality already proves it), records the
			// verified remote identity before consumption and then refuses the
			// stale armed attempt identity explicitly at registration: the
			// hydrated CURRENT advanced past the registered task and HEAD moved
			// past the recorded baseline (MT16/S1-03).
			f.armRestart(t)
			out1, exit1 := f.runWith(t)
			u21AssertPostPublicationBlock(t, f, out1, exit1)
			u21AssertCompletedPublication(t, f, 1)
			after1 := u21Snapshot(t, f)

			// Restart 2 observes the identical trace: the consumed publication
			// is a reconciliation no-op and the stale identity is refused again
			// without any new push or claim.
			out2, exit2 := f.runWith(t)
			u21AssertPostPublicationBlock(t, f, out2, exit2)
			u21AssertTraceEqual(t, "second restart", after1, u21Snapshot(t, f))
		})
	}

	// Line 52, after durable PUBLISHED immediately before consumption: the live
	// window carries no observable Git boundary, so the state is injected
	// through a gated recovery restart that blocks inside
	// deriveDispatchActionFromPublishedState's git show after the PUBLISHED
	// record is durable — the same documented pattern as the U20
	// registration-window witness.
	t.Run("line52/after-published-before-consumption", func(t *testing.T) {
		f := u21Setup(t, u20FakeBody)
		u21InterruptCommitted(t, f, "push", "", 0)

		f.armRestart(t)
		base, err := os.ReadFile(f.gitLog)
		if err != nil {
			t.Fatal(err)
		}
		cmd, done := f.start(t, "U21_GATE=show")
		u08WaitFor(t, "gated dispatch derivation", func() bool {
			b, err := os.ReadFile(f.gitLog)
			return err == nil && len(b) > len(base) && strings.Contains(string(b[len(base):]), "git show ")
		})
		pubBytes, _ := os.ReadFile(mt14RecordPath(f.root))
		if !strings.Contains(string(pubBytes), `"phase": "PUBLISHED"`) || strings.Contains(string(pubBytes), "consumed_action") {
			t.Fatalf("gated restart must leave PUBLISHED durable before consumption, got %s", pubBytes)
		}
		u08KillProcessGroup(t, cmd)
		<-done

		// Restart 2 finishes only the missing claim: it consumes the recorded
		// dispatch action exactly once and then refuses the stale attempt
		// identity. The gated restart's push is the single accepted push;
		// remote equality skips any further push.
		out2, exit2 := f.runWith(t)
		u21AssertPostPublicationBlock(t, f, out2, exit2)
		u21AssertCompletedPublication(t, f, 1)
		after2 := u21Snapshot(t, f)

		// Restart 3 observes the identical trace: consumed stays consumed with
		// no fresh claim or duplicate dispatch.
		out3, exit3 := f.runWith(t)
		u21AssertPostPublicationBlock(t, f, out3, exit3)
		u21AssertTraceEqual(t, "third restart", after2, u21Snapshot(t, f))
	})

	// Line 52, after consumption: one full successful invocation, then two
	// idempotent restarts that observe the consumed publication without a
	// fresh claim, duplicate dispatch or worker effect.
	t.Run("line52/after-consumption", func(t *testing.T) {
		f := u21Setup(t, u20FakeBody)

		out0, exit0 := f.runWith(t)
		if exit0 != 0 || !strings.Contains(out0, "Runtime completed successfully") {
			t.Fatalf("full invocation must succeed, exit=%d out=%s", exit0, out0)
		}
		u21AssertCompletedPublication(t, f, 1)

		f.armRestart(t)
		out1, exit1 := f.runWith(t)
		u21AssertPostPublicationBlock(t, f, out1, exit1)
		after1 := u21Snapshot(t, f)

		out2, exit2 := f.runWith(t)
		u21AssertPostPublicationBlock(t, f, out2, exit2)
		u21AssertTraceEqual(t, "second restart", after1, u21Snapshot(t, f))
	})

	// Line 53: failed identity persistence, rejection, incorrect SHA,
	// unreachable or divergent remote. Each cut interrupts at durable COMMITTED,
	// injects the external fault, blocks the first restart without inferred
	// dispatch while proof is absent, restores the fact in a separate positive
	// control and reconciles only after proof.
	line53Cuts := []struct {
		name            string
		blocker         string
		env             []string // extra env for the blocked restart
		inject          func(t *testing.T, f *u21Fixture)
		restore         func(t *testing.T, f *u21Fixture)
		wantPushesBlock int      // accepted pushes after the blocked restart
		wantPushesDone  int      // accepted pushes at the completed restart
	}{
		{
			// A divergent remote commit makes both ancestor proofs fail: the
			// restart blocks with the divergence diagnostic and never mutates.
			name:    "divergent-remote",
			blocker: "reconciliation required without mutation",
			inject: func(t *testing.T, f *u21Fixture) {
				t.Helper()
				clone := filepath.Join(f.dir, "divergent-clone")
				mt11RunGit(t, f.dir, "clone", f.remote, clone)
				mt11WriteFile(t, clone, "divergent.txt", "# divergent remote commit\n")
				mt11RunGit(t, clone, "-c", "user.email=divergent@example.com", "-c", "user.name=Divergent", "add", "-A")
				mt11RunGit(t, clone, "-c", "user.email=divergent@example.com", "-c", "user.name=Divergent", "commit", "-m", "divergent")
				mt11RunGit(t, clone, "push", "origin", "HEAD:refs/heads/v3-preparation")
			},
			restore: func(t *testing.T, f *u21Fixture) {
				t.Helper()
				mt11RunGit(t, f.dir, "--git-dir="+f.remote, "update-ref", "refs/heads/v3-preparation", f.parent)
			},
			wantPushesBlock: 1, // the divergent setup push is accepted by the remote
			wantPushesDone:  2,
		},
		{
			// An unreachable remote fails the remote query itself: the restart
			// blocks with the unknown-remote diagnostic and never mutates.
			name:    "unreachable-remote",
			blocker: "unknown trusted remote for publication",
			inject: func(t *testing.T, f *u21Fixture) {
				t.Helper()
				if err := os.Rename(f.remote, f.remote+".gone"); err != nil {
					t.Fatalf("rename remote away: %v", err)
				}
			},
			restore: func(t *testing.T, f *u21Fixture) {
				t.Helper()
				if _, err := os.Stat(f.remote); os.IsNotExist(err) {
					if err := os.Rename(f.remote+".gone", f.remote); err != nil {
						t.Fatalf("restore remote: %v", err)
					}
				}
			},
			wantPushesBlock: 0,
			wantPushesDone:  1,
		},
		{
			// A rejecting pre-receive hook fails the pinned push itself: the
			// restart blocks with the push-failure diagnostic; the rejected push
			// is never accepted by the remote.
			name:    "push-rejected",
			blocker: "failed to push pinned publication commit",
			inject: func(t *testing.T, f *u21Fixture) {
				t.Helper()
				hook := "#!/bin/sh\nexit 1\n"
				if err := os.WriteFile(filepath.Join(f.remote, "hooks", "pre-receive"), []byte(hook), 0o755); err != nil {
					t.Fatalf("install pre-receive hook: %v", err)
				}
			},
			restore: func(t *testing.T, f *u21Fixture) {
				t.Helper()
				if err := os.Remove(filepath.Join(f.remote, "hooks", "pre-receive")); err != nil {
					t.Fatalf("remove pre-receive hook: %v", err)
				}
			},
			wantPushesBlock: 0,
			wantPushesDone:  1,
		},
		{
			// An incorrect remote reply (a fabricated SHA the repository cannot
			// resolve) fails both ancestor proofs: the restart blocks with the
			// divergence diagnostic instead of trusting the reply.
			name:    "incorrect-remote-reply",
			blocker: "reconciliation required without mutation",
			env:     []string{"U21_FAKE_REMOTE_SHA=1111111111111111111111111111111111111111"},
			inject:  func(t *testing.T, f *u21Fixture) { t.Helper() },
			restore: func(t *testing.T, f *u21Fixture) { t.Helper() },
			// The blocked restart carries the fake reply; the completed restart
			// runs without it and queries the real remote.
			wantPushesBlock: 0,
			wantPushesDone:  1,
		},
		{
			// A read-only publication store fails the PUBLISHED persistence
			// after the push landed: the restart blocks with the persistence
			// diagnostic and the record stays COMMITTED. The completed restart
			// uses remote equality — no new push.
			name:    "failed-persistence",
			blocker: "failed to record published boundary",
			inject: func(t *testing.T, f *u21Fixture) {
				t.Helper()
				dir := filepath.Join(f.root, ".cwal", "publications")
				if err := os.Chmod(dir, 0o555); err != nil {
					t.Fatalf("make publication store read-only: %v", err)
				}
			},
			restore: func(t *testing.T, f *u21Fixture) {
				t.Helper()
				dir := filepath.Join(f.root, ".cwal", "publications")
				if err := os.Chmod(dir, 0o755); err != nil {
					t.Fatalf("restore publication store permissions: %v", err)
				}
			},
			wantPushesBlock: 1, // the blocked restart pushes before persistence fails
			wantPushesDone:  1,
		},
	}
	for _, cut := range line53Cuts {
		t.Run(cut.name, func(t *testing.T) {
			f := u21Setup(t, u20FakeBody)
			interrupted := u21InterruptCommitted(t, f, "push", "", 0)

			cut.inject(t, f)
			if cut.name == "failed-persistence" {
				// Safety net: the permission restore must survive any failure
				// between injection and the explicit restore below.
				defer cut.restore(t, f)
			}
			f.armRestart(t)

			// Restart 1 blocks without inferred dispatch while proof is absent.
			out1, exit1 := f.runWith(t, cut.env...)
			u21AssertLine53Blocked(t, f, out1, exit1, cut.blocker, interrupted, cut.wantPushesBlock)

			// Restore the external fact in a separate positive control, then
			// restart 2 reconciles only after proof: one accepted publication,
			// consumed exactly once.
			cut.restore(t, f)
			out2, exit2 := f.runWith(t)
			u21AssertPostPublicationBlock(t, f, out2, exit2)
			u21AssertCompletedPublication(t, f, cut.wantPushesDone)
		})
	}
}