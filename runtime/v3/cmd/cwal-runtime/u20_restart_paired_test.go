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

// U20 — process tests only covering PLAN lines 48–50 through unvalidated
// commit, with paired restarts preserving each interrupted fixture trace.
// Each cut interrupts one real armed invocation at a durable boundary of the
// DESIGN recovery table, then runs two fresh-process restarts against the
// preserved evidence:
//
//   - line 48 (before/after registration, before execution claim): no worker
//     effect yet; only a matching unstarted registration is allowed after the
//     interruption, and the second restart creates no second attempt and hits
//     conflicting admission. The after-registration cut is witnessed through a
//     pre-registered unstarted attempt because the live registration→claim
//     window carries no observable boundary (no Git command between them).
//   - line 49 (after execution claim, after worker edit): unknown effect blocks
//     replay; evidence and edits are preserved; only proven non-worker steps
//     continue; the second restart adds no edit, worker or counter increment.
//   - line 50 (before/after preparation, after add, after commit before
//     validated identity): partial work is preserved; a proven transition or a
//     specific reconciliation blocker is required; the second restart produces
//     no duplicate preparation, commit or worker effect. No blind recommit.
//
// Controls at every applicable cut: worker count (markers), intent (attempt
// identity validation position), overlay (working-tree and durable-record
// trace), blocker (exact reconciliation diagnostic), HEAD and unchanged
// remote. Restarts run with worker contact forbidden by the phase-aware fake;
// kill controls terminate the whole invocation process group so no fake
// outlives its invocation. Process tests only — no production implementation
// edits are expected or made in this unit.

const (
	u20AttemptID = "U20-CUT"
	u20Edit      = "// managed implementation edit"
)

// u20Fixture is one cut's disposable environment: the real CLI binary, a clean
// fixture repository with a counting bare remote, a PATH-wrapped git that logs
// every command and can gate or kill at a chosen boundary, and the phase-aware
// opencode fake.
type u20Fixture struct {
	bin, root, remote, dir string
	pushLog, gitLog        string
	parent                 string
}

func u20Setup(t *testing.T, fakeBody string) *u20Fixture {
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
		"u20_cmd=\"$*\"\n" +
		"u20_match() { case \" $u20_cmd \" in *\" $1 \"*) return 0;; esac; return 1; }\n" +
		"if [ -n \"$U20_GATE\" ] && u20_match \"$U20_GATE\"; then\n" +
		"  while [ ! -f \"$U20_DIR/release-$U20_GATE\" ]; do sleep 0.05; done\n" +
		"fi\n" +
		"\"" + realGit + "\" \"$@\"\n" +
		"status=$?\n" +
		"printf 'git exit %s %s\\n' \"$status\" \"$*\" >> \"" + gitLog + "\"\n" +
		"if [ -n \"$U20_KILL_AFTER\" ] && u20_match \"$U20_KILL_AFTER\"; then\n" +
		"  kill -KILL $PPID\n" +
		"fi\n" +
		"exit $status\n"
	if err := os.WriteFile(filepath.Join(dir, "git"), []byte(wrapper), 0o755); err != nil {
		t.Fatal(err)
	}
	return &u20Fixture{bin: bin, root: root, remote: remote, dir: dir, pushLog: pushLog, gitLog: gitLog, parent: parent}
}

func (f *u20Fixture) env(extra ...string) []string {
	return append([]string{
		"PATH=" + f.dir + string(os.PathListSeparator) + os.Getenv("PATH"),
		"U08_DIR=" + f.dir, "U08_ROOT=" + f.root,
		"U20_GATE=", "U20_KILL_AFTER=",
	}, extra...)
}

func (f *u20Fixture) start(t *testing.T, extraEnv ...string) (*exec.Cmd, chan struct{}) {
	t.Helper()
	outFile, err := os.Create(filepath.Join(f.dir, "output.log"))
	if err != nil {
		t.Fatal(err)
	}
	cmd := exec.Command(f.bin, mt14ArmedArgs(u20AttemptID)...)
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

func (f *u20Fixture) run(t *testing.T) (string, int) {
	t.Helper()
	ctx, cancel := context.WithTimeout(context.Background(), 60*time.Second)
	defer cancel()
	cmd := exec.CommandContext(ctx, f.bin, mt14ArmedArgs(u20AttemptID)...)
	cmd.Dir = f.root
	cmd.WaitDelay = 5 * time.Second
	cmd.Env = f.env()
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

// armRestart arms the phase-aware fake's restart phase: any worker contact by a
// later invocation — including a session export — is recorded as forbidden.
func (f *u20Fixture) armRestart(t *testing.T) {
	t.Helper()
	if err := os.WriteFile(filepath.Join(f.dir, "restart"), []byte("1\n"), 0o644); err != nil {
		t.Fatal(err)
	}
}

// u20PreRegisterUnstarted persists exactly the state an interruption between
// registration and claim would leave behind: a registered attempt with no
// execution claim (U08 serial-resume pattern).
func u20PreRegisterUnstarted(t *testing.T, f *u20Fixture) {
	t.Helper()
	head := strings.TrimSpace(mt11RunGit(t, f.root, "rev-parse", "HEAD"))
	if _, err := v3.NewProvenanceStore(filepath.Join(f.root, ".cwal")).RecordAttemptStart(
		u20AttemptID, mt14TaskID, "V3-P001", mt14Checkpoint,
		"tamzrod/operation_cwal", "v3-preparation", head,
		[]string{"runtime/v3/", "workflow/v3/"}, "ARMED_AUTONOMOUS", mt14WriterID, mt14Session, "",
	); err != nil {
		t.Fatalf("pre-register unstarted attempt: %v", err)
	}
}

// u20Trace is the complete interrupted fixture trace at one observation point:
// worker count, overlay (edits, staged paths, workflow write), durable records
// and HEAD/remote facts. Blocked restarts must reproduce it byte-for-byte.
type u20Trace struct {
	markers, edits, pushes int
	head                   string
	staged                 []string
	attemptBytes           string
	pubBytes               string
	stateCP153             bool
	remoteSHA              string
}

func (s u20Trace) String() string {
	return fmt.Sprintf("markers=%d edits=%d pushes=%d head=%s staged=%v stateCP153=%v remote=%s\nattempt=%s\npub=%s",
		s.markers, s.edits, s.pushes, s.head, s.staged, s.stateCP153, s.remoteSHA, s.attemptBytes, s.pubBytes)
}

func u20Snapshot(t *testing.T, f *u20Fixture) u20Trace {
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
	stagedOut := strings.TrimSpace(mt11RunGit(t, f.root, "diff", "--cached", "--name-only"))
	var staged []string
	if stagedOut != "" {
		staged = strings.Split(stagedOut, "\n")
	}
	attemptBytes, _ := os.ReadFile(filepath.Join(f.root, ".cwal", "attempts", u20AttemptID+".json"))
	pubBytes, _ := os.ReadFile(mt14RecordPath(f.root))
	return u20Trace{
		markers: len(markers), edits: strings.Count(string(impl), u20Edit),
		pushes: mt14PushCount(t, f.pushLog),
		head:   strings.TrimSpace(mt11RunGit(t, f.root, "rev-parse", "HEAD")),
		staged: staged, attemptBytes: string(attemptBytes), pubBytes: string(pubBytes),
		stateCP153: strings.Contains(string(stateBytes), "Checkpoint: 153"),
		remoteSHA:  mt14RemoteSHA(t, f.root),
	}
}

func u20AssertTraceEqual(t *testing.T, label string, want, got u20Trace) {
	t.Helper()
	if want.String() != got.String() {
		t.Fatalf("%s must preserve the interrupted fixture trace:\ninterrupted=%s\nobserved=%s", label, want, got)
	}
}

func u20AssertNoWorkerContact(t *testing.T, f *u20Fixture) {
	t.Helper()
	b, _ := os.ReadFile(filepath.Join(f.dir, "forbidden"))
	if len(b) > 0 {
		t.Fatalf("restart contacted the worker: %s", b)
	}
}

// u20AssertClaimed loads the durable attempt record and requires a real
// (non-zero) execution claim.
func u20AssertClaimed(t *testing.T, f *u20Fixture) {
	t.Helper()
	rec, err := v3.NewProvenanceStore(filepath.Join(f.root, ".cwal")).LoadAttemptProvenance(u20AttemptID)
	if err != nil {
		t.Fatalf("load attempt record: %v", err)
	}
	if rec.ExecutionClaimedAt.IsZero() {
		t.Fatalf("attempt record must hold a durable execution claim: %+v", rec)
	}
}

func u20AssertAttemptRecord(t *testing.T, f *u20Fixture, wantClaimed, wantWorkerResult bool) {
	t.Helper()
	rec, err := v3.NewProvenanceStore(filepath.Join(f.root, ".cwal")).LoadAttemptProvenance(u20AttemptID)
	if err != nil {
		t.Fatalf("load attempt record: %v", err)
	}
	if (wantClaimed && rec.ExecutionClaimedAt.IsZero()) || (!wantClaimed && !rec.ExecutionClaimedAt.IsZero()) ||
		(wantWorkerResult && rec.WorkerCompletedAt.IsZero()) || (!wantWorkerResult && !rec.WorkerCompletedAt.IsZero()) {
		t.Fatalf("attempt record claim/result mismatch (want claimed=%v result=%v): %+v", wantClaimed, wantWorkerResult, rec)
	}
	names, _ := filepath.Glob(filepath.Join(f.root, ".cwal", "attempts", "*.json"))
	if len(names) != 1 {
		t.Fatalf("expected exactly one attempt record, got %v", names)
	}
}

// u20FakeBody is the non-blocking first-phase worker body: one marker, one
// managed edit, one export.
const u20FakeBody = `
   if [ ! -f "$U08_DIR/worker-$PPID" ]; then
     touch "$U08_DIR/worker-$PPID"
     echo '// managed implementation edit' >> "$U08_ROOT/runtime/v3/impl.go"
   fi
   echo export >> "$U08_DIR/exports"
   ` + u08ExportJSON

// u20FakeBlockBefore blocks inside the first export before any marker or edit,
// so a kill lands strictly between claim persistence and worker effect.
const u20FakeBlockBefore = `
   while [ ! -f "$U08_DIR/release" ]; do sleep 0.1; done
   if [ ! -f "$U08_DIR/worker-$PPID" ]; then
     touch "$U08_DIR/worker-$PPID"
     echo '// managed implementation edit' >> "$U08_ROOT/runtime/v3/impl.go"
   fi
   echo export >> "$U08_DIR/exports"
   ` + u08ExportJSON

// u20FakeBlockAfterEdit performs the managed edit and then blocks inside the
// export call, so a kill lands strictly after the edit and before result
// persistence.
const u20FakeBlockAfterEdit = `
   if [ ! -f "$U08_DIR/worker-$PPID" ]; then
     touch "$U08_DIR/worker-$PPID"
     echo '// managed implementation edit' >> "$U08_ROOT/runtime/v3/impl.go"
   fi
   while [ ! -f "$U08_DIR/release" ]; do sleep 0.1; done
   echo export >> "$U08_DIR/exports"
   ` + u08ExportJSON

// TestU20RestartPairedCoversLines48To50 witnesses every PLAN lines 48–50 cut
// through unvalidated commit with paired restarts. Blocked cuts must reproduce
// the interrupted trace byte-for-byte across both restarts; success cuts must
// complete exactly once and then reject the second identity without a second
// attempt, push or worker effect.
func TestU20RestartPairedCoversLines48To50(t *testing.T) {
	cuts := []struct {
		name             string
		fakeBody         string
		gate, killAfter  string
		preRegister      bool
		waitFor          func(t *testing.T, f *u20Fixture)
		restart1Succeeds bool
		assertInterrupt  func(t *testing.T, f *u20Fixture, snap u20Trace)
		blocker          string
		wantExtra        string // cut-specific intent evidence in the blocked restart output
	}{
		{
			// Line 48, before registration: killed after the bootstrap rev-list,
			// before any attempt record exists. First restart registers fresh and
			// succeeds; second restart hits conflicting admission.
			name: "before-registration", fakeBody: u20FakeBody, killAfter: "rev-list",
			assertInterrupt: func(t *testing.T, f *u20Fixture, snap u20Trace) {
				if snap.attemptBytes != "" || snap.markers != 0 || snap.edits != 0 || snap.pubBytes != "" ||
					snap.head != f.parent || snap.remoteSHA != f.parent || snap.pushes != 0 || snap.stateCP153 {
					t.Fatalf("before-registration must leave no trace, got %s", snap)
				}
			},
			restart1Succeeds: true,
		},
		{
			// Line 48, after registration before claim: witnessed through a
			// pre-registered unstarted attempt (the live window carries no
			// observable boundary). First restart resumes the unstarted
			// registration and succeeds; second restart hits conflicting admission.
			name: "after-registration", fakeBody: u20FakeBody, preRegister: true,
			assertInterrupt: func(t *testing.T, f *u20Fixture, snap u20Trace) {
				rec, err := v3.NewProvenanceStore(filepath.Join(f.root, ".cwal")).LoadAttemptProvenance(u20AttemptID)
				if err != nil {
					t.Fatalf("pre-registered attempt record must load: %v", err)
				}
				if !rec.ExecutionClaimedAt.IsZero() || snap.markers != 0 || snap.edits != 0 ||
					snap.pubBytes != "" || snap.head != f.parent || snap.remoteSHA != f.parent || snap.pushes != 0 {
					t.Fatalf("after-registration must leave an unclaimed record and no effect, got %s", snap)
				}
			},
			restart1Succeeds: true,
		},
		{
			// Line 49, after execution claim: unknown outcome blocks replay with
			// the explicit reconciliation diagnostic; no failure is inferred.
			name: "after-claim", fakeBody: u20FakeBlockBefore,
			waitFor: func(t *testing.T, f *u20Fixture) {
				u08WaitFor(t, "claim", func() bool {
					b, err := os.ReadFile(filepath.Join(f.root, ".cwal", "attempts", u20AttemptID+".json"))
					return err == nil && hasPersistedExecutionClaim(b)
				})
			},
			assertInterrupt: func(t *testing.T, f *u20Fixture, snap u20Trace) {
				if snap.markers != 0 || snap.edits != 0 || snap.head != f.parent || snap.pubBytes != "" ||
					snap.remoteSHA != f.parent || snap.pushes != 0 {
					t.Fatalf("after-claim must preserve claim with no worker effect, got %s", snap)
				}
				u20AssertClaimed(t, f)
			},
			blocker:   "unknown execution outcome for attempt U20-CUT",
			wantExtra: "Attempt identity U20-CUT matches hydrated authoritative state",
		},
		{
			// Line 49, after worker edit: the preserved uncommitted edit blocks
			// the restart at Phase 1; evidence and edits survive, no replay.
			name: "after-edit", fakeBody: u20FakeBlockAfterEdit,
			waitFor: func(t *testing.T, f *u20Fixture) {
				u08WaitFor(t, "edit", func() bool {
					b, err := os.ReadFile(filepath.Join(f.root, "runtime", "v3", "impl.go"))
					return err == nil && strings.Contains(string(b), u20Edit)
				})
			},
			assertInterrupt: func(t *testing.T, f *u20Fixture, snap u20Trace) {
				if snap.markers != 1 || snap.edits != 1 || snap.head != f.parent || snap.pubBytes != "" ||
					snap.remoteSHA != f.parent || snap.pushes != 0 {
					t.Fatalf("after-edit must preserve marker and edit with no result, got %s", snap)
				}
				u20AssertClaimed(t, f)
			},
			blocker: "working tree is dirty: M runtime/v3/impl.go",
		},
		{
			// Line 50, before preparation: worker result proven but no publication
			// record yet; the uncommitted edit blocks the restart at Phase 1.
			name: "before-preparation", fakeBody: u20FakeBody, gate: "--no-optional-locks cat-file blob",
			waitFor: func(t *testing.T, f *u20Fixture) {
				u08WaitFor(t, "seal cat-file", func() bool {
					b, err := os.ReadFile(f.gitLog)
					return err == nil && strings.Contains(string(b), "--no-optional-locks cat-file blob")
				})
			},
			assertInterrupt: func(t *testing.T, f *u20Fixture, snap u20Trace) {
				if snap.markers != 1 || snap.edits != 1 || snap.head != f.parent || snap.pubBytes != "" ||
					snap.remoteSHA != f.parent || snap.pushes != 0 || snap.stateCP153 ||
					!strings.Contains(snap.attemptBytes, `"worker_outcome": "SUCCESS"`) {
					t.Fatalf("before-preparation must preserve proven worker result with no publication record, got %s", snap)
				}
				u20AssertClaimed(t, f)
			},
			blocker: "working tree is dirty: M runtime/v3/impl.go",
		},
		{
			// Line 50, after preparation: PENDING record and workflow writes are
			// durable but nothing is staged; the restart blocks with the
			// interrupted-publication blocker and never commits.
			name: "after-preparation", fakeBody: u20FakeBody, gate: "add",
			waitFor: func(t *testing.T, f *u20Fixture) {
				u08WaitFor(t, "pending+workflow", func() bool {
					if _, err := os.ReadFile(mt14RecordPath(f.root)); err != nil {
						return false
					}
					b, err := os.ReadFile(filepath.Join(f.root, "workflow", "v3", "state.md"))
					return err == nil && strings.Contains(string(b), "Checkpoint: 153")
				})
			},
			assertInterrupt: func(t *testing.T, f *u20Fixture, snap u20Trace) {
				if snap.markers != 1 || snap.edits != 1 || snap.head != f.parent || len(snap.staged) != 0 ||
					snap.remoteSHA != f.parent || snap.pushes != 0 || !snap.stateCP153 || !strings.Contains(snap.pubBytes, `"phase": "PENDING"`) {
					t.Fatalf("after-preparation must preserve PENDING record with nothing staged, got %s", snap)
				}
			},
			blocker: "interrupted publication CP152/MT14-PREV-TASK before commit",
		},
		{
			// Line 50, after add: the four manifest paths are staged but no commit
			// exists; the restart blocks with the same interrupted-publication
			// blocker and preserves the staged overlay exactly.
			name: "after-add", fakeBody: u20FakeBody, gate: "commit",
			waitFor: func(t *testing.T, f *u20Fixture) {
				u08WaitFor(t, "staged", func() bool {
					return strings.TrimSpace(mt11RunGit(t, f.root, "diff", "--cached", "--name-only")) != ""
				})
			},
			assertInterrupt: func(t *testing.T, f *u20Fixture, snap u20Trace) {
				want := []string{"runtime/v3/impl.go", "workflow/v3/checkpoints/CP153.md", "workflow/v3/state.md", "workflow/v3/tasks/MT14-PREV-TASK.md"}
				if snap.markers != 1 || snap.edits != 1 || snap.head != f.parent || snap.remoteSHA != f.parent ||
					snap.pushes != 0 || !snap.stateCP153 || !strings.Contains(snap.pubBytes, `"phase": "PENDING"`) ||
					len(snap.staged) != len(want) {
					t.Fatalf("after-add must preserve the staged manifest overlay, got %s", snap)
				}
				for i := range want {
					if snap.staged[i] != want[i] {
						t.Fatalf("after-add staged paths = %v, want %v", snap.staged, want)
					}
				}
			},
			blocker: "interrupted publication CP152/MT14-PREV-TASK before commit",
		},
		{
			// Line 50, after commit before validated identity: HEAD advanced past
			// the recorded parent while the record is still PENDING; the restart
			// retains the explicit history mismatch blocker — never infers
			// COMMITTED from HEAD and never recommits.
			name: "after-commit", fakeBody: u20FakeBody, killAfter: "commit",
			assertInterrupt: func(t *testing.T, f *u20Fixture, snap u20Trace) {
				if snap.markers != 1 || snap.edits != 1 || snap.head == f.parent || len(snap.staged) != 0 ||
					snap.remoteSHA != f.parent || snap.pushes != 0 || !snap.stateCP153 ||
					!strings.Contains(snap.pubBytes, `"phase": "PENDING"`) {
					t.Fatalf("after-commit must preserve PENDING record with advanced HEAD, got %s", snap)
				}
			},
			blocker: "interrupted publication CP152/MT14-PREV-TASK record does not match repository history",
		},
	}

	for _, cut := range cuts {
		t.Run(cut.name, func(t *testing.T) {
			f := u20Setup(t, cut.fakeBody)

			// Interrupt once at the boundary.
			if cut.preRegister {
				u20PreRegisterUnstarted(t, f)
			} else {
				var extra []string
				if cut.gate != "" {
					extra = append(extra, "U20_GATE="+cut.gate)
				}
				if cut.killAfter != "" {
					extra = append(extra, "U20_KILL_AFTER="+cut.killAfter)
				}
				cmd, done := f.start(t, extra...)
				if cut.waitFor != nil {
					cut.waitFor(t, f)
				}
				// Cuts with a kill-after boundary are terminated by the wrapper
				// itself; every other cut is killed from the test side once the
				// durable condition is observed.
				if cut.killAfter == "" {
					u08KillProcessGroup(t, cmd)
				}
				<-done
			}
			interrupted := u20Snapshot(t, f)
			cut.assertInterrupt(t, f, interrupted)

			// Paired restarts with worker contact forbidden. Blocked cuts arm the
			// fake before the first restart; success cuts complete once and arm
			// it for the second (conflicting-admission) restart.
			if !cut.restart1Succeeds {
				f.armRestart(t)
			}
			out1, exit1 := f.run(t)
			var afterSuccess u20Trace
			if cut.restart1Succeeds {
				afterSuccess = u20AssertSuccessRestart(t, f, out1, exit1)
				f.armRestart(t)
			} else {
				u20AssertBlockedRestart(t, f, out1, exit1, cut.blocker, cut.wantExtra, interrupted)
			}

			out2, exit2 := f.run(t)
			if cut.restart1Succeeds {
				u20AssertConflictingAdmission(t, f, out2, exit2, afterSuccess)
			} else {
				u20AssertBlockedRestart(t, f, out2, exit2, cut.blocker, cut.wantExtra, interrupted)
			}
		})
	}
}

// u20AssertSuccessRestart asserts the one permitted first restart after a
// registration-boundary interruption: matching unstarted registration resumes
// to clean success with exactly one worker effect and one accepted push, and
// returns the post-success trace for the second-restart comparison.
func u20AssertSuccessRestart(t *testing.T, f *u20Fixture, out string, exit int) u20Trace {
	t.Helper()
	if exit != 0 {
		t.Fatalf("first restart must succeed, exit=%d out=%s", exit, out)
	}
	for _, want := range []string{
		"Phase 3.6: Persist execution claim",
		"Execution claim persisted for attempt " + u20AttemptID + " before Phase 4",
		"Phase 4: Execute microtask",
		"Worker result recorded for attempt " + u20AttemptID + " before Phase 5",
		"Phase 5: Verify",
		"Phase 6: Checkpoint and publish",
		"Runtime completed successfully",
	} {
		if !strings.Contains(out, want) {
			t.Fatalf("successful restart must report %q, got: %s", want, out)
		}
	}
	u20AssertAttemptRecord(t, f, true, true)
	rec, err := v3.NewProvenanceStore(filepath.Join(f.root, ".cwal")).LoadAttemptProvenance(u20AttemptID)
	if err != nil || rec.WorkerOutcome != "SUCCESS" {
		t.Fatalf("worker result must be proven SUCCESS: %+v err=%v", rec, err)
	}
	snap := u20Snapshot(t, f)
	if snap.markers != 1 || snap.edits != 1 || snap.pushes != 1 {
		t.Fatalf("success must carry exactly one worker effect and one push, got %s", snap)
	}
	if snap.head == f.parent || snap.head != snap.remoteSHA {
		t.Fatalf("publication refs head=%s remote=%s parent=%s", snap.head, snap.remoteSHA, f.parent)
	}
	pub, err := v3.LoadPublicationIdentity(f.root, mt14TransitionKey)
	if err != nil || pub == nil {
		t.Fatalf("load publication identity: %v", err)
	}
	if pub.ConsumedAction != mt14SuccessorAction || pub.ConsumedAt.IsZero() {
		t.Fatalf("successor action not consumed exactly once: %+v", pub)
	}
	u20AssertNoWorkerContact(t, f)
	return snap
}

// u20AssertBlockedRestart asserts one blocked paired restart: explicit exit
// with the wanted reconciliation blocker, no Phase 4 replay, and byte-for-byte
// preservation of the interrupted fixture trace (overlay, durable records,
// HEAD, remote) with no worker contact.
func u20AssertBlockedRestart(t *testing.T, f *u20Fixture, out string, exit int, blocker, wantExtra string, interrupted u20Trace) {
	t.Helper()
	if exit == 0 {
		t.Fatalf("restart must block, exit=0 out=%s", out)
	}
	if !strings.Contains(out, blocker) {
		t.Fatalf("restart must report %q, got: %s", blocker, out)
	}
	if wantExtra != "" && !strings.Contains(out, wantExtra) {
		t.Fatalf("blocked restart must report %q, got: %s", wantExtra, out)
	}
	if strings.Contains(out, "Phase 4: Execute microtask") {
		t.Fatalf("restart must not replay the worker step, got: %s", out)
	}
	u20AssertNoWorkerContact(t, f)
	u20AssertTraceEqual(t, "blocked restart", interrupted, u20Snapshot(t, f))
}

// u20AssertConflictingAdmission asserts the second restart after a successful
// registration-boundary resume: conflicting admission blocks without creating
// a second attempt, push or worker effect, and reproduces the post-success
// trace exactly.
func u20AssertConflictingAdmission(t *testing.T, f *u20Fixture, out string, exit int, afterSuccess u20Trace) {
	t.Helper()
	if exit == 0 {
		t.Fatalf("second restart must hit conflicting admission, exit=0 out=%s", out)
	}
	if !strings.Contains(out, "conflicting identity for attempt "+u20AttemptID) {
		t.Fatalf("second restart must report conflicting identity, got: %s", out)
	}
	u20AssertNoWorkerContact(t, f)
	u20AssertTraceEqual(t, "conflicting admission", afterSuccess, u20Snapshot(t, f))
}
