package main

// U03 — external C/D scope-publication counterexample tests (V3-ROAD-001,
// CP163 findings C/D). Test harness only: no production implementation edits.
// Finding C (S3-02/MT18–19): the manifest hashes fresh content after the scope
// comparison, so a late edit between drift check and manifest capture is
// published. Finding D (S3-06/MT19, MT21): the prepared checkpoint is accepted
// on nonemptiness, so replacing it before manifest capture publishes replaced
// evidence. The original red-baseline vectors are preserved in CP167 evidence;
// under U14 the equivalent corrected boundaries are demonstrated here. Each
// test injects one edit per fresh fixture:
//   - early: at the first post-checkpoint `git status --porcelain -- runtime/v3`
//     invocation (the drift check itself), as originally counted.
//   - late/replace: immediately before staging — the first `git add` after
//     CP153.md exists. U14's sealed path removed the legacy worktree reseed
//     (DESIGN decision 5), so the original second scope-status boundary no
//     longer exists; the U14-equivalent boundary is the staging step where the
//     sealed manifest validation gates publication.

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

// u03InstallWrapper installs a git wrapper in dir that injects the
// mode-specific action at the configured boundary before delegating to real
// git. Mode controls:
//   - "early":   the first post-checkpoint `git status --porcelain -- runtime/v3`
//     invocation (the drift check) appends // EARLY to impl.go
//   - "late":    the first `git add` after CP153.md exists (the staging step)
//     appends // LATE to impl.go
//   - "replace": the first `git add` after CP153.md exists replaces CP153.md
//     with "Exit: 42"
//   - "none":    no injection (clean control)
// The staging boundary is injected exactly once per fixture via a marker file
// in dir, so it never fires before the checkpoint record exists and never
// repeats across the manifest's single staging invocation.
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
      early) [ "$n" -eq 1 ] && echo '// EARLY' >> "%s/runtime/v3/impl.go" ;;
    esac
  fi
fi
if [ "$1" = "add" ] && [ ! -f "%s/u03_injected" ]; then
  if [ -f "%s/workflow/v3/checkpoints/CP153.md" ]; then
    touch "%s/u03_injected"
    case "%s" in
      late) echo '// LATE' >> "%s/runtime/v3/impl.go" ;;
      replace) printf 'Exit: 42\n' > "%s/workflow/v3/checkpoints/CP153.md" ;;
    esac
  fi
fi
exec %q "$@"
`, root, dir, dir, mode, root,
		dir, root, dir,
		mode, root, root,
		realGit)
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
// check itself) is detected. The original CP167 red baseline observed exit 1,
// explicit drift rejection and no publication identity. Under U14 the PENDING
// publication intent is persisted before the first workflow output, so the
// equivalent corrected boundary is demonstrated here: the drift still blocks
// publication (exit 1, HEAD and remote unchanged, edit persisted but
// unpublished) while the durable intent survives inert — no commit, remote or
// consumption identity — for reconciliation. The original no-identity vector is
// preserved in CP178 evidence.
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

	// U14 corrected observation: the PENDING publication intent is persisted
	// before the first workflow output, so a post-preparation drift rejection
	// preserves that durable intent. It must remain inert — no commit, remote or
	// consumption identity — because the drift check blocked publication.
	rec, err := v3.LoadPublicationIdentity(root, mt14TransitionKey)
	if err != nil {
		t.Fatalf("load publication identity: %v", err)
	}
	if rec == nil {
		t.Fatal("U14 C-early: durable PENDING intent must be preserved after drift rejection")
	}
	if rec.Phase != v3.PublicationPhasePending {
		t.Fatalf("U14 C-early: intent phase = %q, want PENDING", rec.Phase)
	}
	if strings.TrimSpace(rec.LocalCommitSHA) != "" || strings.TrimSpace(rec.RemoteSHA) != "" ||
		strings.TrimSpace(rec.ConsumedAction) != "" {
		t.Fatalf("U14 C-early: blocked drift must not advance the intent: %+v", rec)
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
	t.Logf("U03C-early corrected: exit=1 drift-rejected head=%s remote=%s edit-persisted=true intent=pending-inert", parent, parent)
}

// TestU03CLateEditPublishedRedBaseline captures finding C late boundary: an
// edit injected after the drift check but before staging. The original CP167
// red baseline observed exit 0 with // LATE published in the committed impl.go
// (the manifest hashed fresh content after the scope comparison). Under U14 the
// sealed expectation is constructed at preparation time from frozen captured
// blobs and never re-seeded from disk, so the equivalent corrected boundary is
// demonstrated here: the late edit is injected immediately before staging (the
// first `git add` after CP153.md exists — the U14-equivalent of the original
// second scope-status boundary), and the sealed manifest validation blocks
// publication with an explicit fingerprint mismatch. The drifted bytes never
// reach the trusted remote; the durable intent survives inert for
// reconciliation. The original publish-with-drift vector is preserved in CP167
// evidence.
func TestU03CLateEditPublishedRedBaseline(t *testing.T) {
	root, _, pushLog, forbidden := u03SetupFixture(t)
	parent := mt14RemoteSHA(t, root)

	dir := t.TempDir()
	u03PrepareEnv(t, dir, root, "late")

	bin := mt11BuildCLI(t)
	out, exit := u03RunCLI(t, bin, root)

	// The sealed manifest validation must block publication: exit 1 with an
	// explicit fingerprint mismatch against the sealed expectation.
	if exit != 1 {
		t.Fatalf("U14 C-late: expected exit 1 (manifest validation blocks drifted content), got %d\noutput:\n%s", exit, out)
	}
	if !strings.Contains(out, "does not match manifest fingerprint") {
		t.Fatalf("U14 C-late: expected explicit manifest fingerprint rejection, got:\n%s", out)
	}

	// The remote never advanced: drifted content was never published.
	if mt14RemoteSHA(t, root) != parent {
		t.Fatal("U14 C-late: remote advanced despite blocked publication")
	}
	if mt14PushCount(t, pushLog) != 0 {
		t.Fatal("U14 C-late: a push was attempted despite blocked publication")
	}

	// The durable intent survives inert: PENDING with no commit, remote or
	// consumption identity — the drift never became a published transition.
	rec, err := v3.LoadPublicationIdentity(root, mt14TransitionKey)
	if err != nil {
		t.Fatalf("load publication identity: %v", err)
	}
	if rec == nil {
		t.Fatal("U14 C-late: durable PENDING intent must be preserved after blocked publication")
	}
	if rec.Phase != v3.PublicationPhasePending {
		t.Fatalf("U14 C-late: intent phase = %q, want PENDING", rec.Phase)
	}
	if strings.TrimSpace(rec.LocalCommitSHA) != "" || strings.TrimSpace(rec.RemoteSHA) != "" ||
		strings.TrimSpace(rec.ConsumedAction) != "" {
		t.Fatalf("U14 C-late: blocked publication must not advance the intent: %+v", rec)
	}

	// The edit persists on disk (filesystem operation) but was not published.
	impl, err := os.ReadFile(filepath.Join(root, "runtime", "v3", "impl.go"))
	if err != nil {
		t.Fatalf("read impl.go: %v", err)
	}
	if !strings.Contains(string(impl), "// LATE") {
		t.Fatal("U14 C-late: // LATE edit missing from worktree")
	}

	if calls := mt13ForbiddenCalls(t, forbidden); len(calls) != 0 {
		t.Fatalf("forbidden invocations recorded: %v", calls)
	}
	t.Logf("U03C-late corrected: exit=1 manifest-validation-blocked remote=%s intent=pending-inert edit-persisted=true", parent)
}

// TestU03DReplacedCheckpointPublishedRedBaseline captures finding D: the
// prepared checkpoint record is replaced with minimal content before staging.
// The original CP167 red baseline observed exit 0 with CP153.md replaced by
// "Exit: 42" published and consumed — ValidateSuccessorPreparation accepted the
// replacement on nonemptiness alone and the manifest hashed the replacement, so
// the evidence was lost. Under U14 the sealed expectation carries the exact
// rendered checkpoint bytes constructed at preparation time, so the equivalent
// corrected boundary is demonstrated here: the replacement is injected
// immediately before staging (the first `git add` after CP153.md exists — the
// U14-equivalent of the original pre-manifest-capture boundary), and the sealed
// manifest validation blocks publication with an explicit fingerprint mismatch.
// The replaced evidence never reaches the trusted remote; the durable intent
// survives inert for reconciliation. The original publish-with-lost-evidence
// vector is preserved in CP167 evidence.
func TestU03DReplacedCheckpointPublishedRedBaseline(t *testing.T) {
	root, _, pushLog, forbidden := u03SetupFixture(t)
	parent := mt14RemoteSHA(t, root)

	dir := t.TempDir()
	u03PrepareEnv(t, dir, root, "replace")

	bin := mt11BuildCLI(t)
	out, exit := u03RunCLI(t, bin, root)

	// The sealed manifest validation must block publication: exit 1 with an
	// explicit fingerprint mismatch against the sealed expectation.
	if exit != 1 {
		t.Fatalf("U14 D: expected exit 1 (manifest validation blocks replaced checkpoint), got %d\noutput:\n%s", exit, out)
	}
	if !strings.Contains(out, "does not match manifest fingerprint") {
		t.Fatalf("U14 D: expected explicit manifest fingerprint rejection, got:\n%s", out)
	}

	// The remote never advanced: replaced evidence was never published.
	if mt14RemoteSHA(t, root) != parent {
		t.Fatal("U14 D: remote advanced despite blocked publication")
	}
	if mt14PushCount(t, pushLog) != 0 {
		t.Fatal("U14 D: a push was attempted despite blocked publication")
	}

	// The durable intent survives inert: PENDING with no commit, remote or
	// consumption identity — the replacement never became a published transition.
	rec, err := v3.LoadPublicationIdentity(root, mt14TransitionKey)
	if err != nil {
		t.Fatalf("load publication identity: %v", err)
	}
	if rec == nil {
		t.Fatal("U14 D: durable PENDING intent must be preserved after blocked publication")
	}
	if rec.Phase != v3.PublicationPhasePending {
		t.Fatalf("U14 D: intent phase = %q, want PENDING", rec.Phase)
	}
	if strings.TrimSpace(rec.LocalCommitSHA) != "" || strings.TrimSpace(rec.RemoteSHA) != "" ||
		strings.TrimSpace(rec.ConsumedAction) != "" {
		t.Fatalf("U14 D: blocked publication must not advance the intent: %+v", rec)
	}

	// The replacement persists on disk (filesystem operation) but was not
	// published: the worktree record is the minimal replacement, while the
	// sealed expectation still carries the full rendered evidence.
	cpContent, err := os.ReadFile(filepath.Join(root, "workflow", "v3", "checkpoints", "CP153.md"))
	if err != nil {
		t.Fatalf("read CP153.md: %v", err)
	}
	if strings.TrimSpace(string(cpContent)) != "Exit: 42" {
		t.Fatalf("U14 D: worktree CP153.md = %q, want only 'Exit: 42'", cpContent)
	}

	if calls := mt13ForbiddenCalls(t, forbidden); len(calls) != 0 {
		t.Fatalf("forbidden invocations recorded: %v", calls)
	}
	t.Logf("U03D corrected: exit=1 manifest-validation-blocked remote=%s intent=pending-inert replacement-persisted=true", parent)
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