package main

import (
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"

	v3 "github.com/tamzrod/operation_cwal/runtime/v3"
)

// u11WriteScript writes an executable shell script and returns its path.
func u11WriteScript(t *testing.T, dir, name, body string) string {
	t.Helper()
	path := filepath.Join(dir, name)
	if err := os.WriteFile(path, []byte("#!/bin/sh\nset -eu\n"+body), 0o755); err != nil {
		t.Fatalf("write script: %v", err)
	}
	return path
}

// u11RealIndexBytes returns the real repository index bytes for byte-identity
// comparison across verification.
func u11RealIndexBytes(t *testing.T, root string) []byte {
	t.Helper()
	content, err := os.ReadFile(filepath.Join(root, ".git", "index"))
	if err != nil {
		t.Fatalf("read real index: %v", err)
	}
	return content
}

// u11EnumerateChangedPaths mirrors the collector's frozen-input enumeration so
// tests can recompute the expected capture identity independently.
func u11EnumerateChangedPaths(t *testing.T, root string) []string {
	t.Helper()
	cmd := exec.Command("git", "--no-optional-locks", "status", "--porcelain", "--untracked-files=all")
	cmd.Dir = root
	out, err := cmd.Output()
	if err != nil {
		t.Fatalf("enumerate changes: %v", err)
	}
	var paths []string
	seen := make(map[string]bool)
	for _, line := range strings.Split(string(out), "\n") {
		if strings.TrimSpace(line) == "" {
			continue
		}
		entry := strings.TrimSpace(line[3:])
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
	return paths
}

// TestU11DefaultCollectorBindsFrozenInputsInIsolation is the MT18 success
// control on a dirty tree: the default collector captures frozen inputs,
// materializes them in isolation and produces validation-passing evidence. The
// source fingerprint binds the parent baseline (parent HEAD semantics), the
// captured-inputs identity matches an independent recomputation, and the real
// HEAD, index and worktree are untouched by verification.
func TestU11DefaultCollectorBindsFrozenInputsInIsolation(t *testing.T) {
	root, _ := mt07CLIFixtureRepo(t)
	mt08WriteSuccessorChanges(t, root)

	parent := strings.TrimSpace(mt07RunGit(t, root, "rev-parse", "HEAD"))
	indexBefore := u11RealIndexBytes(t, root)
	implBefore, err := os.ReadFile(filepath.Join(root, "runtime/v3/impl.go"))
	if err != nil {
		t.Fatalf("read impl: %v", err)
	}

	runtime := mt18VerifyRuntime(t, root, nil) // default production collector
	if err := runtime.verify(); err != nil {
		t.Fatalf("verify with default collector on dirty tree must succeed: %v", err)
	}

	binding := runtime.pendingVerification
	if binding == nil {
		t.Fatal("default collector produced no pending verification evidence")
	}
	if err := binding.ValidateCapturedEvidence(); err != nil {
		t.Fatalf("isolated-materialization evidence must pass validation: %v", err)
	}
	if binding.SourceFingerprint != parent {
		t.Fatalf("source fingerprint = %q, want parent HEAD %q (parent HEAD semantics)", binding.SourceFingerprint, parent)
	}
	if !strings.Contains(binding.CommandIdentity, "git rev-parse HEAD") ||
		!strings.Contains(binding.CommandIdentity, "git status --porcelain") {
		t.Fatalf("command identity must capture the executed verification commands, got %q", binding.CommandIdentity)
	}

	frozen := binding.InputFingerprints[capturedInputsFingerprintKey]
	if len(frozen) < 8 {
		t.Fatalf("frozen input identity missing from captured evidence, got %q", frozen)
	}
	expected, err := v3.CaptureImplementationInputs(root, u11EnumerateChangedPaths(t, root))
	if err != nil {
		t.Fatalf("independent capture recomputation: %v", err)
	}
	if expected.Fingerprint() != frozen {
		t.Fatalf("captured-inputs fingerprint = %q, want independently recomputed %q", frozen, expected.Fingerprint())
	}
	if _, ok := binding.InputFingerprints["workflow/v3/state.md"]; !ok {
		t.Fatal("state fingerprint missing from captured evidence")
	}
	if scope := binding.InputFingerprints[mt18ScopeKey]; len(scope) < 8 {
		t.Fatalf("immutable implementation scope fingerprint missing, got %q", scope)
	}

	// Parent HEAD semantics and isolation: verification never commits, moves
	// HEAD, rewrites the real index or touches the live worktree.
	if head := strings.TrimSpace(mt07RunGit(t, root, "rev-parse", "HEAD")); head != parent {
		t.Fatalf("verification moved HEAD %s -> %s", parent, head)
	}
	if count := strings.TrimSpace(mt07RunGit(t, root, "rev-list", "--count", "HEAD")); count != "1" {
		t.Fatalf("verification created commits: count = %s", count)
	}
	indexAfter := u11RealIndexBytes(t, root)
	if string(indexBefore) != string(indexAfter) {
		t.Fatal("verification rewrote the real index")
	}
	implAfter, err := os.ReadFile(filepath.Join(root, "runtime/v3/impl.go"))
	if err != nil {
		t.Fatalf("read impl after: %v", err)
	}
	if string(implBefore) != string(implAfter) {
		t.Fatal("verification touched the live worktree")
	}
}

// TestU11VerificationCommandExit42Recorded is the exit-42 control: when an
// authorized verification command actually exits 42 inside the isolated
// materialization, the collector records the explicit non-zero exit instead of
// erroring without evidence, verify() fails closed and nothing is published.
func TestU11VerificationCommandExit42Recorded(t *testing.T) {
	root, _ := mt07CLIFixtureRepo(t)
	mt08WriteSuccessorChanges(t, root)

	gitPath, err := exec.LookPath("git")
	if err != nil {
		t.Fatal(err)
	}
	dir := t.TempDir()
	script := "#!/bin/sh\nset -eu\nif [ \"$*\" = \"status --porcelain\" ]; then exit 42; fi\nexec \"$U11_REAL_GIT\" \"$@\"\n"
	if err := os.WriteFile(filepath.Join(dir, "git"), []byte(script), 0o755); err != nil {
		t.Fatal(err)
	}
	t.Setenv("U11_REAL_GIT", gitPath)
	t.Setenv("PATH", dir+":"+os.Getenv("PATH"))

	runtime := mt18VerifyRuntime(t, root, nil)
	err = runtime.verify()

	// Restore normal Git for independent inspection.
	if err := os.Remove(filepath.Join(dir, "git")); err != nil {
		t.Fatal(err)
	}

	if err == nil || !strings.Contains(err.Error(), "exit status 42") {
		t.Fatalf("verify must fail closed on the actual exit 42, got %v", err)
	}
	binding := runtime.pendingVerification
	if binding != nil {
		t.Fatal("failed verification must not leave pending evidence")
	}

	if count := strings.TrimSpace(mt07RunGit(t, root, "rev-list", "--count", "HEAD")); count != "1" {
		t.Fatalf("failed verification created commits: count = %s", count)
	}
	if record, _ := v3.LoadPublicationIdentity(root, mt08CLIKey); record != nil {
		t.Fatal("failed verification must not persist a publication identity record")
	}
}

// TestU11FailingExecutableRecordsActualExit is the normal executable
// verification failure control: a failing authorized command records its
// explicit non-zero exit and verify() fails closed.
func TestU11FailingExecutableRecordsActualExit(t *testing.T) {
	root, _ := mt07CLIFixtureRepo(t)
	mt08WriteSuccessorChanges(t, root)

	scripts := t.TempDir()
	failScript := u11WriteScript(t, scripts, "fail.sh", "exit 7\n")

	orig := defaultVerificationCommands
	defaultVerificationCommands = []string{"git rev-parse HEAD", "sh " + failScript}
	defer func() { defaultVerificationCommands = orig }()

	runtime := mt18VerifyRuntime(t, root, nil)
	err := runtime.verify()
	if err == nil || !strings.Contains(err.Error(), "exit status 7") {
		t.Fatalf("verify must fail closed on the actual exit 7, got %v", err)
	}
	if runtime.pendingVerification != nil {
		t.Fatal("failed verification must not leave pending evidence")
	}
}

// TestU11MaterializedTreeDriftDetected is the changed-inputs control for the
// materialization: a verification command that mutates its own working tree
// (the isolated copy, never the live worktree) is detected after the commands
// and fails closed. The live worktree stays untouched, proving isolation.
func TestU11MaterializedTreeDriftDetected(t *testing.T) {
	root, _ := mt07CLIFixtureRepo(t)
	mt08WriteSuccessorChanges(t, root)

	scripts := t.TempDir()
	tamperScript := u11WriteScript(t, scripts, "tamper.sh", "echo '// u11 tampered' >> runtime/v3/impl.go\n")

	orig := defaultVerificationCommands
	defaultVerificationCommands = []string{"git rev-parse HEAD", "sh " + tamperScript}
	defer func() { defaultVerificationCommands = orig }()

	runtime := mt18VerifyRuntime(t, root, nil)
	err := runtime.verify()
	if err == nil || !strings.Contains(err.Error(), "changed inputs detected during verification") ||
		!strings.Contains(err.Error(), "materialized implementation tree changed") {
		t.Fatalf("materialized-tree drift must fail closed, got %v", err)
	}

	implAfter, readErr := os.ReadFile(filepath.Join(root, "runtime/v3/impl.go"))
	if readErr != nil {
		t.Fatalf("read impl after: %v", readErr)
	}
	if strings.Contains(string(implAfter), "// u11 tampered") {
		t.Fatal("tampering reached the live worktree; isolation broken")
	}
}

// TestU11StateDriftDuringVerificationDetected is the changed-inputs control
// for the policy evidence: a verification command that mutates the
// authoritative state file during the verification window is detected and
// fails closed.
func TestU11StateDriftDuringVerificationDetected(t *testing.T) {
	root, _ := mt07CLIFixtureRepo(t)
	mt08WriteSuccessorChanges(t, root)

	scripts := t.TempDir()
	driftScript := u11WriteScript(t, scripts, "drift.sh", "echo '// u11 drifted' >> \"$1\"\n")
	statePath := filepath.Join(root, "workflow/v3/state.md")

	orig := defaultVerificationCommands
	defaultVerificationCommands = []string{"git rev-parse HEAD", "sh " + driftScript + " " + statePath}
	defer func() { defaultVerificationCommands = orig }()

	runtime := mt18VerifyRuntime(t, root, nil)
	err := runtime.verify()
	if err == nil || !strings.Contains(err.Error(), "changed inputs detected during verification") ||
		!strings.Contains(err.Error(), "authoritative state changed") {
		t.Fatalf("state drift during verification must fail closed, got %v", err)
	}
}

// TestU11CaptureParentInputsBoundary covers the clean-tree degenerate capture:
// a clean worktree freezes the parent tree with a stable fingerprint; any
// worktree change or a non-repository root fails closed.
func TestU11CaptureParentInputsBoundary(t *testing.T) {
	root, _ := mt07CLIFixtureRepo(t)

	clean, err := v3.CaptureParentInputs(root)
	if err != nil {
		t.Fatalf("clean-tree capture must succeed: %v", err)
	}
	head := strings.TrimSpace(mt07RunGit(t, root, "rev-parse", "HEAD"))
	tree := strings.TrimSpace(mt07RunGit(t, root, "rev-parse", head+"^{tree}"))
	if clean.Parent != head {
		t.Fatalf("parent = %q, want HEAD %q", clean.Parent, head)
	}
	if clean.TreeSHA != tree {
		t.Fatalf("tree = %q, want parent tree %q", clean.TreeSHA, tree)
	}
	if len(clean.Entries) != 0 {
		t.Fatalf("clean-tree capture must carry an empty manifest, got %d entries", len(clean.Entries))
	}
	again, err := v3.CaptureParentInputs(root)
	if err != nil {
		t.Fatalf("second clean-tree capture: %v", err)
	}
	if again.Fingerprint() != clean.Fingerprint() {
		t.Fatal("clean-tree fingerprint is not stable across identical captures")
	}

	mt07WriteFile(t, root, "runtime/v3/impl.go", "package v3\n\n// U11 dirty boundary\n")
	if _, err := v3.CaptureParentInputs(root); err == nil || !strings.Contains(err.Error(), "unchanged worktree") {
		t.Fatalf("dirty-tree clean capture must fail closed, got %v", err)
	}

	notRepo := t.TempDir()
	if _, err := v3.CaptureParentInputs(notRepo); err == nil {
		t.Fatal("non-repository root must fail closed")
	}
}