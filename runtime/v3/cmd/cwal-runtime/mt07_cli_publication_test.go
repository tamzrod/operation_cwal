package main

import (
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"

	v3 "github.com/tamzrod/operation_cwal/runtime/v3"
)

// MT07 — CLI publication wiring tests: checkpointAndPublish builds the
// explicit publication manifest for the MT06 successor (implementation, state,
// task record and new checkpoint record), publishes through it with remote SHA
// verification and a clean exit, and blocks on omitted implementations or
// missing records without committing.

const mt07CLIState = `# CWAL V3 State
Package ID: test-package
Execution: ARMED_AUTONOMOUS
Checkpoint: 145

## CURRENT
Task: MT07-CLI-TASK
Status: IN_PROGRESS

## Queued objectives
- MT07-SUCCESSOR Higher priority queued objective
`

// mt07RunGit runs a git command in dir and fails the test on error.
func mt07RunGit(t *testing.T, dir string, args ...string) string {
	t.Helper()
	cmd := exec.Command("git", args...)
	cmd.Dir = dir
	out, err := cmd.CombinedOutput()
	if err != nil {
		t.Fatalf("git %s: %v\n%s", strings.Join(args, " "), err, out)
	}
	return string(out)
}

// mt07WriteFile writes content at a repository-relative path under root.
func mt07WriteFile(t *testing.T, root, rel, content string) {
	t.Helper()
	p := filepath.Join(root, filepath.FromSlash(rel))
	if err := os.MkdirAll(filepath.Dir(p), 0o755); err != nil {
		t.Fatalf("mkdir for %s: %v", rel, err)
	}
	if err := os.WriteFile(p, []byte(content), 0o644); err != nil {
		t.Fatalf("write %s: %v", rel, err)
	}
}

// mt07CLIFixtureRepo creates a disposable repository with a bare remote on
// branch v3-preparation and a baseline commit carrying the governance records
// and an implementation file.
func mt07CLIFixtureRepo(t *testing.T) (string, string) {
	t.Helper()
	base := t.TempDir()
	root := filepath.Join(base, "repo")
	remote := filepath.Join(base, "tamzrod", "operation_cwal.git")

	if err := os.MkdirAll(root, 0o755); err != nil {
		t.Fatalf("mkdir repo: %v", err)
	}
	mt07RunGit(t, base, "init", "--bare", remote)
	mt07RunGit(t, root, "init")
	mt07RunGit(t, root, "checkout", "-b", "v3-preparation")
	mt07RunGit(t, root, "config", "user.email", "test@example.com")
	mt07RunGit(t, root, "config", "user.name", "test")
	mt07RunGit(t, root, "remote", "add", "origin", remote)

	mt07WriteFile(t, root, "workflow/v3/state.md", mt07CLIState)
	mt07WriteFile(t, root, "workflow/v3/tasks/MT07-CLI-TASK.md", "# Current\nStatus: IN_PROGRESS\nPackage: test-package\n")
	mt07WriteFile(t, root, "workflow/v3/tasks/MT07-SUCCESSOR.md", "# Successor\nStatus: PROMOTED\nPackage: test-package\nPriority: 1\n")
	mt07WriteFile(t, root, "runtime/v3/impl.go", "package v3\n")
	// The .cwal store (attempt provenance, planning actions and MT08
	// publication identity) is anchored at the repository root and ignored by
	// Git in production; the fixture mirrors that so a clean publication exit
	// is judged on tracked content only.
	mt07WriteFile(t, root, ".gitignore", ".cwal/\n")
	mt07RunGit(t, root, "add", "-A")
	mt07RunGit(t, root, "commit", "-m", "baseline")
	return root, remote
}

// mt07CLIRuntime returns a Runtime anchored at root with the controller
// hydrated from the MT07 fixture state and publication wiring in place.
func mt07CLIRuntime(t *testing.T, root string) *Runtime {
	t.Helper()

	controller := v3.NewController("test-package")
	controller.SetAuthority(v3.AuthorityArmedAutonomous)
	runtime := &Runtime{
		config: &RuntimeConfig{
			PackageID:     "test-package",
			TargetTokens:  20000,
			WarningTokens: 16000,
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

	if err := runtime.loadCurrentTask(); err != nil {
		t.Fatalf("loadCurrentTask: %v", err)
	}
	// Advance through the lifecycle so checkpoint publication is reachable.
	if err := runtime.controller.CheckAuthority(v3.AuthorityArmedAutonomous); err != nil {
		t.Fatalf("check authority: %v", err)
	}
	if err := runtime.controller.ExecuteMicrotask(); err != nil {
		t.Fatalf("execute microtask: %v", err)
	}
	if err := runtime.controller.Verify(); err != nil {
		t.Fatalf("verify: %v", err)
	}
	controller.SetRepositoryRoot(root)
	controller.SetQueuedObjectives([]string{"MT07-SUCCESSOR"})
	runtime.pendingVerification = mt06CompleteBinding()
	return runtime
}

// TestMT07CLIPublicationPublishesManifestCommit is the positive end-to-end
// control: checkpointAndPublish builds the explicit manifest for the successor,
// publishes exactly the manifest paths, verifies the remote SHA and exits
// clean with exactly one coherent successor dispatched.
func TestMT07CLIPublicationPublishesManifestCommit(t *testing.T) {
	root, _ := mt07CLIFixtureRepo(t)

	// Successor changes: updated state and task record, new checkpoint record
	// (CP146 — the hydrated 145 incremented by publication) and an
	// implementation change under runtime/v3.
	mt07WriteFile(t, root, "workflow/v3/state.md", strings.Replace(mt07CLIState, "Status: IN_PROGRESS", "Status: COMPLETE\nNext: MT07-SUCCESSOR", 1))
	mt07WriteFile(t, root, "workflow/v3/tasks/MT07-CLI-TASK.md", "# Current\nStatus: COMPLETE\nPackage: test-package\n")
	mt07WriteFile(t, root, "workflow/v3/checkpoints/CP146.md", "# CP146 successor\n")
	mt07WriteFile(t, root, "runtime/v3/impl.go", "package v3\n\n// MT07 change\n")

	runtime := mt07CLIRuntime(t, root)

	if err := runtime.checkpointAndPublish(); err != nil {
		t.Fatalf("checkpointAndPublish with manifest: %v", err)
	}

	head := strings.TrimSpace(mt07RunGit(t, root, "rev-parse", "HEAD"))
	remoteOut := mt07RunGit(t, root, "ls-remote", "origin", "v3-preparation")
	if fields := strings.Fields(remoteOut); len(fields) == 0 || fields[0] != head {
		t.Fatalf("remote SHA = %q, want published HEAD %q", remoteOut, head)
	}

	// The commit carries exactly the manifest paths: implementation, state,
	// task record and the new checkpoint record.
	out := mt07RunGit(t, root, "show", "--pretty=format:", "--name-only", head)
	var committed []string
	for _, line := range strings.Split(out, "\n") {
		line = strings.TrimSpace(line)
		if line != "" {
			committed = append(committed, line)
		}
	}
	want := []string{
		"runtime/v3/impl.go",
		"workflow/v3/checkpoints/CP146.md",
		"workflow/v3/state.md",
		"workflow/v3/tasks/MT07-CLI-TASK.md",
	}
	if strings.Join(committed, ",") != strings.Join(want, ",") {
		t.Fatalf("commit paths = %v, want exactly manifest %v", committed, want)
	}

	// Clean exit: no residual change on any manifest path.
	status := mt07RunGit(t, root, "status", "--porcelain", "--")
	if strings.TrimSpace(status) != "" {
		t.Fatalf("publication did not exit clean: %s", status)
	}
}

// TestMT07CLIOmittedImplementationBlocksPublication is the negative control:
// with no runtime/v3 changes, publication blocks before any commit and the
// repository stays untouched.
func TestMT07CLIOmittedImplementationBlocksPublication(t *testing.T) {
	root, _ := mt07CLIFixtureRepo(t)

	// Records exist but nothing under runtime/v3 changed.
	mt07WriteFile(t, root, "workflow/v3/checkpoints/CP146.md", "# CP146 successor\n")

	runtime := mt07CLIRuntime(t, root)
	baseline := strings.TrimSpace(mt07RunGit(t, root, "rev-parse", "HEAD"))

	err := runtime.checkpointAndPublish()
	if err == nil || !strings.Contains(err.Error(), "omitted implementation blocks publication") {
		t.Fatalf("omitted implementation must block publication, got %v", err)
	}
	if head := strings.TrimSpace(mt07RunGit(t, root, "rev-parse", "HEAD")); head != baseline {
		t.Fatalf("blocked publication must not commit: HEAD moved %s -> %s", baseline, head)
	}
}

// TestMT07CLIMissingCheckpointRecordBlocksPublication is the negative control:
// a missing new checkpoint record blocks publication before any commit.
func TestMT07CLIMissingCheckpointRecordBlocksPublication(t *testing.T) {
	root, _ := mt07CLIFixtureRepo(t)

	// Implementation change present, but CP146.md deliberately absent.
	mt07WriteFile(t, root, "runtime/v3/impl.go", "package v3\n\n// MT07 change\n")

	runtime := mt07CLIRuntime(t, root)
	baseline := strings.TrimSpace(mt07RunGit(t, root, "rev-parse", "HEAD"))

	err := runtime.checkpointAndPublish()
	if err == nil || !strings.Contains(err.Error(), "missing required publication path workflow/v3/checkpoints/CP146.md") {
		t.Fatalf("missing checkpoint record must block publication, got %v", err)
	}
	if head := strings.TrimSpace(mt07RunGit(t, root, "rev-parse", "HEAD")); head != baseline {
		t.Fatalf("blocked publication must not commit: HEAD moved %s -> %s", baseline, head)
	}
}