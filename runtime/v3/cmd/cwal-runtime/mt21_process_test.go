package main

import (
	"context"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
	"time"

	v3 "github.com/tamzrod/operation_cwal/runtime/v3"
)

// The only worker output is an implementation edit. No workflow, attempt,
// verification or publication record is produced by the external stand-in.
func TestMT21Process(t *testing.T) {
	bin := mt11BuildCLI(t)
	forbidden := mt13InstallCountingFakes(t)
	defer mt13AssertNoForbiddenCalls(t, forbidden)
	for _, mode := range []string{"success", "active", "verification", "reject", "mismatch", "add", "commit", "push", "ls-remote"} {
		t.Run(mode, func(t *testing.T) {
			root, remote := mt14FixtureRepo(t)
			pushes := mt14InstallPushHook(t, root, remote)
			parent := mt14RemoteSHA(t, root)
			trace := mt11InstallWrappers(t)
			dir := t.TempDir()
			git, err := exec.LookPath("git")
			if err != nil {
				t.Fatal(err)
			}
			t.Setenv("MT21_GIT", git)
			t.Setenv("MT21_DIR", dir)
			t.Setenv("MT21_MODE", mode)
			t.Setenv("MT21_ROOT", root)
			t.Setenv("PATH", dir+":"+os.Getenv("PATH"))
			script := func(path, body string) {
				t.Helper()
				if err := os.WriteFile(path, []byte("#!/bin/sh\nset -eu\n"+body), 0755); err != nil {
					t.Fatal(err)
				}
			}
			script(filepath.Join(dir, "opencode"), `
case "$*" in
 "session export mt14-session")
   if [ ! -f "$MT21_DIR/worker-$PPID" ]; then
     touch "$MT21_DIR/worker-$PPID"
     echo '// managed implementation edit' >> "$MT21_ROOT/runtime/v3/impl.go"
   fi
   echo export >> "$MT21_DIR/exports"
   echo '{"info":{"id":"mt14-session","outcome":"succeeded","time":{"idle":1000}},"messages":[]}' ;;
 "api GET /api/session/active")
   if [ "$MT21_MODE" = active ]; then echo '{"data":{"mt14-session":{}}}'; else echo '{"data":{}}'; fi ;;
 *) echo "$*" >> "$MT13_LOG"; exit 96 ;;
esac
`)
			script(filepath.Join(dir, "git"), `
if [ "$MT21_MODE" = verification ] && [ "$*" = "status --porcelain" ]; then exit 42; fi
if [ "$MT21_MODE" = mismatch ] && [ "$1" = ls-remote ]; then echo "1111111111111111111111111111111111111111 refs/heads/v3-preparation"; exit 0; fi
"$MT21_GIT" "$@"
if [ "$MT21_MODE" = "$1" ] && [ -f "$MT21_DIR/worker-$PPID" ]; then kill -KILL "$PPID"; fi
`)
			if mode == "reject" {
				script(filepath.Join(remote, "hooks", "pre-receive"), "exit 1\n")
			}
			run := func() (string, int) {
				ctx, cancel := context.WithTimeout(context.Background(), 15*time.Second)
				defer cancel()
				cmd := exec.CommandContext(ctx, bin, mt14ArmedArgs(mt14Attempt1)...)
				cmd.Dir = root
				cmd.WaitDelay = 5 * time.Second
				out, err := cmd.CombinedOutput()
				if ctx.Err() != nil {
					t.Fatal(ctx.Err())
				}
				if err == nil {
					return string(out), 0
				}
				if e, ok := err.(*exec.ExitError); ok {
					return string(out), e.ExitCode()
				}
				t.Fatal(err)
				return "", -2
			}
			out, exit := run()
			// Restore normal Git for independent inspection and recovery. Keep the
			// service guard installed so a replay reaching the worker is observable.
			t.Setenv("MT21_MODE", "inspect")
			if err := os.Remove(filepath.Join(dir, "git")); err != nil {
				t.Fatal(err)
			}
			if !strings.Contains(out, "Phase 4: Execute microtask") {
				t.Fatal(out)
			}
			exports := func() string {
				b, err := os.ReadFile(filepath.Join(dir, "exports"))
				if err != nil {
					t.Fatal(err)
				}
				return string(b)
			}
			before := exports()
			if before != "export\nexport\n" && mode == "active" || before != "export\nexport\nexport\n" && mode != "active" {
				t.Fatalf("unexpected exports %q: %s", before, out)
			}
			read := func() *v3.PublicationIdentityRecord {
				r, err := v3.LoadPublicationIdentity(root, mt14TransitionKey)
				if err != nil {
					t.Fatal(err)
				}
				return r
			}
			head := func() string { return strings.TrimSpace(mt11RunGit(t, root, "rev-parse", "HEAD")) }
			t.Logf("%s exit=%d exports=%d", mode, exit, strings.Count(before, "export"))
			switch mode {
			case "active", "verification":
				reason := "not quiescent"
				if mode == "verification" {
					reason = "exit status 42"
				}
				if exit != 1 || !strings.Contains(out, reason) || read() != nil || head() != parent || mt14RemoteSHA(t, root) != parent {
					t.Fatal(out)
				}
				mt20AssertRestartBlocked(t, bin, root, "dirty")
			case "reject", "mismatch":
				reason := "push"
				if mode == "mismatch" {
					reason = "does not match"
				}
				if exit != 1 || !strings.Contains(out, reason) || read() == nil || read().ConsumedAction != "" || strings.Contains(out, "dispatched") {
					t.Fatal(out)
				}
				if mode == "reject" {
					if mt14RemoteSHA(t, root) != parent {
						t.Fatal("remote advanced")
					}
					mt20AssertRestartBlocked(t, bin, root, "push")
				} else {
					mt20AssertRestartReady(t, bin, root)
				}
			case "add", "commit":
				if exit != -1 || read() == nil || read().Phase != v3.PublicationPhasePending || mt14RemoteSHA(t, root) != parent {
					t.Fatal(out)
				}
				reason := "before commit"
				if mode == "commit" {
					reason = "history"
				}
				mt20AssertRestartBlocked(t, bin, root, reason)
			default:
				if mode == "success" {
					if exit != 0 || !strings.Contains(out, "Verification completed") || !strings.Contains(out, "dispatched successor task: "+mt14SuccessorID) {
						t.Fatal(out)
					}
					if read() == nil || read().ConsumedAction != mt14SuccessorAction {
						t.Fatal("missing consumption")
					}
					cp := mt11RunGit(t, root, "show", "HEAD:workflow/v3/checkpoints/CP153.md")
					for _, field := range []string{"Parent: " + parent, "Successor: " + mt14SuccessorID, "Verification: git rev-parse HEAD; git status --porcelain", "Exit: 0", "Evidence SHA-256: "} {
						if !strings.Contains(cp, field) {
							t.Fatal(cp)
						}
					}
					if read().RemoteSHA != head() || read().LocalCommitSHA != head() || read().ParentSHA != parent {
						t.Fatal("publication SHA mismatch")
					}
					log := mt11Log(t, trace)
					if mt11CountCommand(log, "git status --porcelain") < 1 || !strings.Contains(log, "git exit 0 status --porcelain\n") {
						t.Fatal(log)
					}
				} else if exit != -1 || read() == nil || read().Phase != v3.PublicationPhaseCommitted || read().ConsumedAction != "" {
					t.Fatal(out)
				}
				mt20AssertRestartReady(t, bin, root)
				first := mt14ReadRecord(t, root)
				mt20AssertRestartReady(t, bin, root)
				if first != mt14ReadRecord(t, root) || head() != mt14RemoteSHA(t, root) || mt14CommitCount(t, root) != 2 || mt14PushCount(t, pushes) != 1 || strings.TrimSpace(mt11RunGit(t, root, "status", "--porcelain")) != "" {
					t.Fatal("publication or replay mismatch")
				}
				paths := strings.TrimSpace(mt11RunGit(t, root, "show", "--pretty=", "--name-only", "HEAD"))
				if paths != "runtime/v3/impl.go\nworkflow/v3/checkpoints/CP153.md\nworkflow/v3/state.md\nworkflow/v3/tasks/MT14-PREV-TASK.md" {
					t.Fatal(paths)
				}
				if replay, code := run(); code != 1 || !strings.Contains(replay, "conflicting identity") {
					t.Fatal(replay)
				}
				t.Logf("local=remote=%s pushes=1 consumed=%s", head(), read().ConsumedAction)
			}
			if exports() != before {
				t.Fatal("worker contacted again")
			}
		})
	}
}

func TestMT21PreserveStateControls(t *testing.T) {
	state := strings.Replace(mt14State(), "Status: IN_PROGRESS", "Status: IN_PROGRESS\nRole: bounded implementer\nAdoption: FAIL\nAttempt: old\nHEAD: old\nMicrotask: old\nBaseline meaning: old", 1) + "## Failure accounting\nHistorical: UNKNOWN\n## Checkpoint\nCheckpoint record: workflow/v3/checkpoints/CP152.md\n"
	got, err := advanceState(state, mt14TaskID, mt14SuccessorID, "parent", 153)
	if err != nil {
		t.Fatal(err)
	}
	for _, field := range []string{"Role: bounded implementer", "Adoption: FAIL", "Attempt: unregistered", "HEAD: parent", "Historical: UNKNOWN", "Checkpoint record: workflow/v3/checkpoints/CP153.md", "Execution: ARMED_AUTONOMOUS"} {
		if !strings.Contains(got, field) {
			t.Fatalf("lost field %q: %s", field, got)
		}
	}
	for _, bad := range []string{strings.Replace(state, "Role:", "Unknown:", 1), state + "## CURRENT\n", strings.Replace(state, "Checkpoint: 152", "Checkpoint: 151", 1)} {
		if _, err := advanceState(bad, mt14TaskID, mt14SuccessorID, "parent", 153); err == nil {
			t.Fatal("accepted ambiguous state")
		}
	}
}
