package main

// U03 — external C/D scope-publication counterexample tests (V3-ROAD-001,
// CP163 findings C/D). Test harness only: no production implementation edits.
// Finding C (S3-02/MT18–19): the manifest hashes fresh content after the scope
// comparison, so a late edit between drift check and manifest capture is
// published. Finding D (S3-06/MT19, MT21): the prepared checkpoint is accepted
// on nonemptiness, so replacing it before manifest capture publishes replaced
// evidence. Each test injects one edit per fresh fixture at a counted boundary
// of `git status --porcelain -- runtime/v3` after CP153.md exists.

import (
	"context"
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

const (
	u03ProcTimeout = 90 * time.Second
)

// u03RunCLI executes the built CLI with armed args and returns combined output
// and the actual exit status. No pipeline masks it.
func u03RunCLI(t *testing.T, bin, dir string) (string, int) {
	t.Helper()
	ctx, cancel := context.WithTimeout(context.Background(), u03ProcTimeout)
	defer cancel()
	cmd := exec.CommandContext(ctx, bin, mt14ArmedArgs(mt14Attempt1)...)
	cmd.Dir = dir
	cmd.WaitDelay = 5 * time.Second
	out, err := cmd.CombinedOutput()
	if ctx.Err() != nil {
		t.Fatalf("CLI timed out: %v", ctx.Err())
	}
	if err == nil {
		return string(out), 0
	}
	var exitErr *exec.ExitError
	if errors.As(err, &exitErr) {
		return string(out), exitErr.ExitCode()
	}
	t.Fatalf("run CLI: %v", err)
	return "", -2
}

// u03SetupFixture creates a fresh MT14 fixture with push hook, counting fakes,
// and returns (root, remote, pushLogPath, forbiddenLogPath).
func u03SetupFixture(t *testing.T) (string, string, string, string) {
	t.Helper()
	root, remote := mt14FixtureRepo(t)
	pushLog := mt14InstallPushHook(t, root, remote)
	forbidden := mt13InstallCountingFakes(t)
	return root, remote, pushLog, forbidden
}

// u03InstallWrapper installs a git wrapper in dir that counts invocations of
// `git status --porcelain -- runtime/v3` occurring after CP153.md exists and,
// at the configured boundary, injects the mode-specific action before
// delegating to real git. Mode controls:
//   - "early":   boundary 1 appends // EARLY to impl.go
//   - "late":    boundary 2 appends // LATE to impl.go
//   - "replace": boundary 2 replaces CP153.md with "Exit: 42"
//   - "none":    no injection (clean control)
func u03InstallWrapper(t *testing.T, dir, root, mode string) {
	t.Helper()
	realGit, err := exec.LookPath("git")
	if err != nil {
		t.Fatalf("look up git: %v", err)
	}
	script := fmt.Sprintf(`#!/bin/sh
if [ "$1" = "status" ] && [ "$2" = "--porcelain" ] && [ "$3" = "--" ] && [ "$4" = "runtime/v3" ]; then
  if [ -f "%s/workflow/v3/checkpoints/CP153.md" ]; then
    n=$(cat "%s/scope_count" 2>/dev/null || echo 0)
    n=$((n + 1))
    printf '%%s\n' "$n" > "%s/scope_count"
    case "%s" in
      early)   [ "$n" -eq 1 ] && echo '// EARLY' >> "%s/runtime/v3/impl.go" ;;
      late)    [ "$n" -eq 2 ] && echo '// LATE' >> "%s/runtime/v3/impl.go" ;;
      replace) [ "$n" -eq 2 ] && printf 'Exit: 42\n' > "%s/workflow/v3/checkpoints/CP153.md" ;;
    esac
  fi
fi
exec %q "$@"
`, root, dir, dir, mode, root, root, root, realGit)
	if err := os.WriteFile(filepath.Join(dir, "git"), []byte(script), 0o755); err != nil {
		t.Fatalf("write git wrapper: %v", err)
	}
}

// u03InstallOpencode installs the standard opencode fake that performs the
// managed implementation edit on first invocation.
func u03InstallOpencode(t *testing.T, dir, root string) {
	t.Helper()
	script := fmt.Sprintf(`#!/bin/sh
set -eu
case "$*" in
 "session export %s")
   if [ ! -f "%s/worker-$PPID" ]; then
     touch "%s/worker-$PPID"
     echo '// managed implementation edit' >> "%s/runtime/v3/impl.go"
   fi
   echo export >> "%s/exports"
   echo '{"info":{"id":"%s","outcome":"succeeded","time":{"idle":1000}},"messages":[]}' ;;
 "api GET /api/session/active")
   echo '{"data":{}}' ;;
 *) echo "$*" >> "$MT13_LOG"; exit 96 ;;
esac
`, mt14Session, dir, dir, root, dir, mt14Session)
	if err := os.WriteFile(filepath.Join(dir, "opencode"), []byte(script), 0o755); err != nil {
		t.Fatalf("write opencode fake: %v", err)
	}
}

// u03PrepareEnv sets up PATH and environment for a U03 run.
func u03PrepareEnv(t *testing.T, dir, root, mode string) {
	t.Helper()
	u03InstallOpencode(t, dir, root)
	u03InstallWrapper(t, dir, root, mode)
	t.Setenv("PATH", dir+string(os.PathListSeparator)+os.Getenv("PATH"))
}

// TestU03CFindEarlyDriftRejection captures finding C early boundary: an edit
// injected before the first post-checkpoint scope-status invocation (the drift
// check itself) is detected. Expected: exit 1, explicit drift rejection, no
// publication identity, HEAD and remote unchanged.
func TestU03CFindEarlyDriftRejection(t *testing.T) {
	root, _, _, forbidden := u03SetupFixture(t)
	parent := mt14RemoteSHA(t, root)

	dir := t.TempDir()
	u03PrepareEnv(t, dir, root, "early")

	bin := mt11BuildCLI(t)
	out, exit := u03RunCLI(t, bin, root)

	// The drift check must reject: exit 1 with explicit drift message.
	if exit != 1 {
		t.Fatalf("RED BASELINE C-early: expected exit 1 (drift rejection), got %d\noutput:\n%s", exit, out)
	}
	if !strings.Contains(out, "drift") {
		t.Fatalf("RED BASELINE C-early: expected explicit drift rejection, got:\n%s", out)
	}

	// No publication identity must exist.
	rec, err := v3.LoadPublicationIdentity(root, mt14TransitionKey)
	if err != nil {
		t.Fatalf("load publication identity: %v", err)
	}
	if rec != nil {
		t.Fatalf("RED BASELINE C-early: publication identity must not exist, got %+v", rec)
	}

	// HEAD and remote unchanged.
	head := strings.TrimSpace(mt11RunGit(t, root, "rev-parse", "HEAD"))
	if head != parent {
		t.Fatalf("RED BASELINE C-early: HEAD changed %s -> %s", parent, head)
	}
	if mt14RemoteSHA(t, root) != parent {
		t.Fatal("RED BASELINE C-early: remote advanced")
	}

	// The edit persists on disk (filesystem operation) but was not published.
	impl, err := os.ReadFile(filepath.Join(root, "runtime", "v3", "impl.go"))
	if err != nil {
		t.Fatalf("read impl.go: %v", err)
	}
	if !strings.Contains(string(impl), "// EARLY") {
		t.Fatal("RED BASELINE C-early: // EARLY edit missing from worktree")
	}

	if calls := mt13ForbiddenCalls(t, forbidden); len(calls) != 0 {
		t.Fatalf("forbidden invocations recorded: %v", calls)
	}
	t.Logf("U03C-early: exit=1 drift-rejected head=%s remote=%s edit-persisted=true", parent, parent)
}

// TestU03CLateEditPublishedRedBaseline captures finding C late boundary: an
// edit injected before the second post-checkpoint scope-status invocation
// (publicationImplementationPaths) slips past the drift check. The manifest
// hashes fresh content and publication succeeds with drifted bytes.
func TestU03CLateEditPublishedRedBaseline(t *testing.T) {
	root, _, pushLog, forbidden := u03SetupFixture(t)
	parent := mt14RemoteSHA(t, root)

	dir := t.TempDir()
	u03PrepareEnv(t, dir, root, "late")

	bin := mt11BuildCLI(t)
	out, exit := u03RunCLI(t, bin, root)

	// Red baseline: publication succeeds despite the late edit.
	if exit != 0 {
		t.Fatalf("RED BASELINE C-late: expected exit 0 (publication succeeds with drifted content), got %d\noutput:\n%s", exit, out)
	}

	// Three exports confirm full lifecycle execution.
	exports, err := os.ReadFile(filepath.Join(dir, "exports"))
	if err != nil {
		t.Fatalf("read exports: %v", err)
	}
	if string(exports) != "export\nexport\nexport\n" {
		t.Fatalf("RED BASELINE C-late: unexpected exports %q", exports)
	}

	// Publication identity exists and is consumed.
	rec, err := v3.LoadPublicationIdentity(root, mt14TransitionKey)
	if err != nil {
		t.Fatalf("load publication identity: %v", err)
	}
	if rec == nil {
		t.Fatal("RED BASELINE C-late: publication identity missing")
	}
	if rec.ConsumedAction != mt14SuccessorAction {
		t.Fatalf("RED BASELINE C-late: consumed action = %q, want %q", rec.ConsumedAction, mt14SuccessorAction)
	}

	// HEAD and remote advanced and match.
	head := strings.TrimSpace(mt11RunGit(t, root, "rev-parse", "HEAD"))
	remoteAfter := mt14RemoteSHA(t, root)
	if head != remoteAfter {
		t.Fatalf("RED BASELINE C-late: head=%s remote=%s mismatch", head, remoteAfter)
	}
	if head == parent {
		t.Fatal("RED BASELINE C-late: HEAD did not advance")
	}

	// The published commit contains // LATE — drifted content was published.
	committedImpl := mt11RunGit(t, root, "show", "HEAD:runtime/v3/impl.go")
	if !strings.Contains(committedImpl, "// LATE") {
		t.Fatalf("RED BASELINE C-late: committed impl.go lacks // LATE:\n%s", committedImpl)
	}

	// Push was accepted.
	if mt14PushCount(t, pushLog) < 1 {
		t.Fatal("RED BASELINE C-late: no accepted push")
	}

	if calls := mt13ForbiddenCalls(t, forbidden); len(calls) != 0 {
		t.Fatalf("forbidden invocations recorded: %v", calls)
	}
	t.Logf("U03C-late RED BASELINE: exit=0 exports=3 published head=%s remote=%s consumed=%s // LATE in committed impl.go",
		head, remoteAfter, rec.ConsumedAction)
}

// TestU03DReplacedCheckpointPublishedRedBaseline captures finding D: the
// prepared checkpoint record is replaced with minimal content before manifest
// capture. The manifest hashes the replacement and ValidateSuccessorPreparation
// accepts it on nonemptiness alone. Publication succeeds with lost evidence.
func TestU03DReplacedCheckpointPublishedRedBaseline(t *testing.T) {
	root, _, pushLog, forbidden := u03SetupFixture(t)
	parent := mt14RemoteSHA(t, root)

	dir := t.TempDir()
	u03PrepareEnv(t, dir, root, "replace")

	bin := mt11BuildCLI(t)
	out, exit := u03RunCLI(t, bin, root)

	// Red baseline: publication succeeds despite the replaced checkpoint.
	if exit != 0 {
		t.Fatalf("RED BASELINE D: expected exit 0 (publication succeeds with replaced checkpoint), got %d\noutput:\n%s", exit, out)
	}

	// Three exports confirm full lifecycle execution.
	exports, err := os.ReadFile(filepath.Join(dir, "exports"))
	if err != nil {
		t.Fatalf("read exports: %v", err)
	}
	if string(exports) != "export\nexport\nexport\n" {
		t.Fatalf("RED BASELINE D: unexpected exports %q", exports)
	}

	// Publication identity exists, published and consumed.
	rec, err := v3.LoadPublicationIdentity(root, mt14TransitionKey)
	if err != nil {
		t.Fatalf("load publication identity: %v", err)
	}
	if rec == nil {
		t.Fatal("RED BASELINE D: publication identity missing")
	}
	if rec.ConsumedAction != mt14SuccessorAction {
		t.Fatalf("RED BASELINE D: consumed action = %q, want %q", rec.ConsumedAction, mt14SuccessorAction)
	}

	// Clean local and remote.
	head := strings.TrimSpace(mt11RunGit(t, root, "rev-parse", "HEAD"))
	remoteAfter := mt14RemoteSHA(t, root)
	if head != remoteAfter {
		t.Fatalf("RED BASELINE D: head=%s remote=%s mismatch", head, remoteAfter)
	}
	if head == parent {
		t.Fatal("RED BASELINE D: HEAD did not advance")
	}

	// The committed checkpoint record contains ONLY "Exit: 42" — evidence lost.
	cpContent := mt11RunGit(t, root, "show", "HEAD:workflow/v3/checkpoints/CP153.md")
	trimmed := strings.TrimSpace(cpContent)
	if trimmed != "Exit: 42" {
		t.Fatalf("RED BASELINE D: committed CP153.md = %q, want only 'Exit: 42'", cpContent)
	}

	// Verify the evidence fields are lost (no Parent, Successor, Verification, Evidence SHA-256).
	for _, field := range []string{"Parent:", "Successor:", "Verification:", "Evidence SHA-256:"} {
		if strings.Contains(cpContent, field) {
			t.Fatalf("RED BASELINE D: unexpected evidence field %q in replaced checkpoint", field)
		}
	}

	// Push was accepted.
	if mt14PushCount(t, pushLog) < 1 {
		t.Fatal("RED BASELINE D: no accepted push")
	}

	if calls := mt13ForbiddenCalls(t, forbidden); len(calls) != 0 {
		t.Fatalf("forbidden invocations recorded: %v", calls)
	}
	t.Logf("U03D RED BASELINE: exit=0 exports=3 published head=%s remote=%s consumed=%s CP153.md='Exit: 42' evidence-lost=true",
		head, remoteAfter, rec.ConsumedAction)
}

// TestU03CleanControlNormalPublication verifies the clean control: the normal
// MT21 path publishes exact bytes with all evidence fields and selected CURRENT.
func TestU03CleanControlNormalPublication(t *testing.T) {
	root, _, pushLog, forbidden := u03SetupFixture(t)
	parent := mt14RemoteSHA(t, root)

	dir := t.TempDir()
	u03PrepareEnv(t, dir, root, "none")

	bin := mt11BuildCLI(t)
	out, exit := u03RunCLI(t, bin, root)

	if exit != 0 {
		t.Fatalf("CLEAN CONTROL: expected exit 0, got %d\noutput:\n%s", exit, out)
	}
	if !strings.Contains(out, "Phase 4: Execute microtask") {
		t.Fatalf("CLEAN CONTROL: Phase 4 not reached:\n%s", out)
	}

	// Three exports.
	exports, err := os.ReadFile(filepath.Join(dir, "exports"))
	if err != nil {
		t.Fatalf("read exports: %v", err)
	}
	if string(exports) != "export\nexport\nexport\n" {
		t.Fatalf("CLEAN CONTROL: unexpected exports %q", exports)
	}

	// Publication identity consumed.
	rec, err := v3.LoadPublicationIdentity(root, mt14TransitionKey)
	if err != nil {
		t.Fatalf("load publication identity: %v", err)
	}
	if rec == nil || rec.ConsumedAction != mt14SuccessorAction {
		t.Fatalf("CLEAN CONTROL: missing consumption: %+v", rec)
	}

	// HEAD and remote match and advanced.
	head := strings.TrimSpace(mt11RunGit(t, root, "rev-parse", "HEAD"))
	remoteAfter := mt14RemoteSHA(t, root)
	if head != remoteAfter || head == parent {
		t.Fatalf("CLEAN CONTROL: refs head=%s remote=%s parent=%s", head, remoteAfter, parent)
	}

	// Checkpoint record carries all evidence fields.
	cp := mt11RunGit(t, root, "show", "HEAD:workflow/v3/checkpoints/CP153.md")
	for _, field := range []string{
		"Parent: " + parent,
		"Successor: " + mt14SuccessorID,
		"Verification: git rev-parse HEAD; git status --porcelain",
		"Exit: 0",
		"Evidence SHA-256: ",
	} {
		if !strings.Contains(cp, field) {
			t.Fatalf("CLEAN CONTROL: checkpoint record missing %q:\n%s", field, cp)
		}
	}

	// State CURRENT advanced to successor.
	stateContent := mt11RunGit(t, root, "show", "HEAD:workflow/v3/state.md")
	if !strings.Contains(stateContent, "Task: "+mt14SuccessorID) {
		t.Fatalf("CLEAN CONTROL: state does not name successor CURRENT:\n%s", stateContent)
	}

	// Clean tree.
	status := strings.TrimSpace(mt11RunGit(t, root, "status", "--porcelain"))
	if status != "" {
		t.Fatalf("CLEAN CONTROL: tree not clean: %q", status)
	}

	// Push accepted.
	if mt14PushCount(t, pushLog) < 1 {
		t.Fatal("CLEAN CONTROL: no accepted push")
	}

	if calls := mt13ForbiddenCalls(t, forbidden); len(calls) != 0 {
		t.Fatalf("forbidden invocations recorded: %v", calls)
	}
	t.Logf("U03 clean control: exit=0 exports=3 head=%s remote=%s consumed=%s all-evidence-fields=true CURRENT=%s",
		head, remoteAfter, rec.ConsumedAction, mt14SuccessorID)
}