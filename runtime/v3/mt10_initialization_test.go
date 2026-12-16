package v3

import (
	"context"
	"encoding/json"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
)

// MT10 — consolidated candidate CLI/bootstrap/controller initialization.
// One call resolves root, identity, authority, writer, branch, tracking and
// cleanliness, fetches the trusted upstream exactly once and fast-forwards only
// a clean strictly-behind checkout. The controller consumes that same result.
// Negative controls block before execution without discarding local work:
// dirty, wrong target/ref, ahead, diverged, failed fetch, second writer and
// unknown authority. Every assertion runs through the production command path
// in a disposable repository with a bare remote and records actual exits.

func mt10RunGit(t *testing.T, dir string, args ...string) string {
	t.Helper()
	cmd := exec.Command("git", args...)
	cmd.Dir = dir
	out, err := cmd.CombinedOutput()
	if err != nil {
		t.Fatalf("git %s: %v\n%s", strings.Join(args, " "), err, out)
	}
	return string(out)
}

func mt10WriteFile(t *testing.T, root, rel, content string) {
	t.Helper()
	p := filepath.Join(root, filepath.FromSlash(rel))
	if err := os.MkdirAll(filepath.Dir(p), 0o755); err != nil {
		t.Fatalf("mkdir for %s: %v", rel, err)
	}
	if err := os.WriteFile(p, []byte(content), 0o644); err != nil {
		t.Fatalf("write %s: %v", rel, err)
	}
}

func mt10State(authority string) string {
	return fmt.Sprintf(`# CWAL V3 State
Version: 3
Package ID: V3-P001
Status: TASK_IN_PROGRESS
Execution: %s
Checkpoint: 148
Target repository: tamzrod/operation_cwal
Branch: v3-preparation
Trusted upstream: origin/v3-preparation
Authority: CP59 owner clarification
## CURRENT
Task: MT10-TASK
Status: IN_PROGRESS
Task record: workflow/v3/tasks/MT10-TASK.md
Next action: execute registered MT10 attempt 1
## Queued objectives
- R1 Deterministic task state and authority
`, authority)
}

// mt10FixtureRepo returns a clean repository on v3-preparation with an
// up-to-date bare origin. .cwal is ignored so attempt registration does not
// make a later idempotent call look dirty.
func mt10FixtureRepo(t *testing.T) (string, string) {
	t.Helper()
	base := t.TempDir()
	root := filepath.Join(base, "repo")
	remote := filepath.Join(base, "tamzrod", "operation_cwal.git")

	if err := os.MkdirAll(root, 0o755); err != nil {
		t.Fatalf("mkdir repo: %v", err)
	}
	if err := os.MkdirAll(filepath.Dir(remote), 0o755); err != nil {
		t.Fatalf("mkdir remote parent: %v", err)
	}
	mt10RunGit(t, base, "init", "--bare", remote)
	mt10RunGit(t, base, "--git-dir", remote, "symbolic-ref", "HEAD", "refs/heads/v3-preparation")
	mt10RunGit(t, root, "init")
	mt10RunGit(t, root, "checkout", "-b", "v3-preparation")
	mt10RunGit(t, root, "config", "user.email", "mt10@example.com")
	mt10RunGit(t, root, "config", "user.name", "MT10")
	mt10RunGit(t, root, "remote", "add", "origin", remote)

	mt10WriteFile(t, root, ".gitignore", ".cwal/\n")
	mt10WriteFile(t, root, "workflow/v3/state.md", mt10State("ARMED_AUTONOMOUS"))
	mt10WriteFile(t, root, "workflow/v3/tasks/MT10-TASK.md", "# MT10 task record\nPackage: V3-P001\n")
	mt10WriteFile(t, root, "planning/V3-RUNTIME-FIRST-ROADMAP.md", "# runtime-first roadmap\n")
	mt10WriteFile(t, root, "runtime/v3/impl.go", "package v3\n")
	mt10RunGit(t, root, "add", "-A")
	mt10RunGit(t, root, "commit", "-m", "baseline")
	mt10RunGit(t, root, "push", "-u", "origin", "v3-preparation")
	return root, remote
}

// mt10AdvanceRemote commits a change in a second clone and pushes it, leaving
// the primary fixture checkout strictly behind and clean.
func mt10AdvanceRemote(t *testing.T, base, remote, rel, content string) {
	t.Helper()
	other := filepath.Join(base, "other")
	mt10RunGit(t, base, "clone", remote, other)
	mt10RunGit(t, other, "checkout", "v3-preparation")
	mt10RunGit(t, other, "config", "user.email", "mt10@example.com")
	mt10RunGit(t, other, "config", "user.name", "MT10")
	mt10WriteFile(t, other, rel, content)
	mt10RunGit(t, other, "add", "-A")
	mt10RunGit(t, other, "commit", "-m", "remote advance")
	mt10RunGit(t, other, "push", "origin", "v3-preparation")
}

// mt10InstallGitWrapper records every production git invocation with its
// actual exit status. MT10_FAIL_FETCH deterministically fails only fetch.
func mt10InstallGitWrapper(t *testing.T) string {
	t.Helper()
	realGit, err := exec.LookPath("git")
	if err != nil {
		t.Fatalf("look up git: %v", err)
	}
	bin := t.TempDir()
	logPath := filepath.Join(bin, "git.log")
	script := "#!/bin/sh\n" +
		"printf '%s\\n' \"$*\" >> \"$MT10_GIT_LOG\"\n" +
		"if [ \"$1\" = fetch ] && [ \"${MT10_FAIL_FETCH:-0}\" = 1 ]; then\n" +
		"  echo simulated fetch failure >&2\n" +
		"  printf 'FETCH_FAILED\\n' >> \"$MT10_GIT_LOG\"\n" +
		"  exit 128\n" +
		"fi\n" +
		"\"$MT10_REAL_GIT\" \"$@\"\n" +
		"status=$?\n" +
		"printf 'exit %s %s\\n' \"$status\" \"$*\" >> \"$MT10_GIT_LOG\"\n" +
		"exit $status\n"
	if err := os.WriteFile(filepath.Join(bin, "git"), []byte(script), 0o755); err != nil {
		t.Fatalf("write git wrapper: %v", err)
	}
	t.Setenv("PATH", bin+string(os.PathListSeparator)+os.Getenv("PATH"))
	t.Setenv("MT10_GIT_LOG", logPath)
	t.Setenv("MT10_REAL_GIT", realGit)
	t.Setenv("MT10_FAIL_FETCH", "0")
	return logPath
}

func mt10GitLog(t *testing.T, logPath string) string {
	t.Helper()
	data, err := os.ReadFile(logPath)
	if err != nil {
		if os.IsNotExist(err) {
			return ""
		}
		t.Fatalf("read git log: %v", err)
	}
	return string(data)
}

func mt10CountCommand(log, command string) int {
	count := 0
	for _, line := range strings.Split(strings.TrimSpace(log), "\n") {
		if line == command || strings.HasPrefix(line, command+" ") {
			count++
		}
	}
	return count
}

func mt10Config(writer string) *BootstrapConfig {
	return &BootstrapConfig{
		PackageID:         "V3-P001",
		Branch:            "v3-preparation",
		TrustedUpstream:   "origin/v3-preparation",
		TrustedRepository: "tamzrod/operation_cwal",
		TargetTokens:      20000,
		WarningTokens:     16000,
		AttemptID:         "MT10-ATTEMPT-1",
		WriterID:          writer,
		SessionID:         "mt10-session",
	}
}

func mt10Head(t *testing.T, root string) string {
	t.Helper()
	return strings.TrimSpace(mt10RunGit(t, root, "rev-parse", "HEAD"))
}

func mt10Status(t *testing.T, root string) string {
	t.Helper()
	return mt10RunGit(t, root, "status", "--short")
}

func mt10AttemptPath(root string) string {
	return filepath.Join(root, ".cwal", "attempts", "MT10-ATTEMPT-1.json")
}

func mt10AssertNoAttempt(t *testing.T, root string) {
	t.Helper()
	if _, err := os.Stat(mt10AttemptPath(root)); !os.IsNotExist(err) {
		t.Fatalf("attempt record must not exist after a blocking control; stat error = %v", err)
	}
}

func mt10ReadAttempt(t *testing.T, root string) ([]byte, *AttemptProvenance) {
	t.Helper()
	data, err := os.ReadFile(mt10AttemptPath(root))
	if err != nil {
		t.Fatalf("read attempt record: %v", err)
	}
	var record AttemptProvenance
	if err := json.Unmarshal(data, &record); err != nil {
		t.Fatalf("unmarshal attempt record: %v", err)
	}
	return data, &record
}

// TestMT10SingleCallReadyAndControllerConsumption is the positive control:
// the production Bootstrap path performs exactly one fetch, registers the
// attempt with the resolved writer, and the controller consumes the same
// initialization result and authoritative state.
func TestMT10SingleCallReadyAndControllerConsumption(t *testing.T) {
	root, _ := mt10FixtureRepo(t)
	t.Chdir(root)
	logPath := mt10InstallGitWrapper(t)
	head := mt10Head(t, root)

	packet, err := Bootstrap(context.Background(), mt10Config("BigMoe"))
	if err != nil {
		t.Fatalf("bootstrap: %v", err)
	}
	if packet.Status != "READY" || packet.Reason != "" {
		t.Fatalf("packet = %s (%s), want READY with no reason", packet.Status, packet.Reason)
	}
	if packet.Branch != "v3-preparation" || packet.Upstream != "origin/v3-preparation" {
		t.Fatalf("packet identity branch=%q upstream=%q", packet.Branch, packet.Upstream)
	}
	if packet.Checkpoint != 148 || packet.CurrentTask != "MT10-TASK" {
		t.Fatalf("packet authority checkpoint=%d task=%q", packet.Checkpoint, packet.CurrentTask)
	}
	log := mt10GitLog(t, logPath)
	if got := mt10CountCommand(log, "fetch"); got != 1 {
		t.Fatalf("fetch count = %d, want exactly 1; log:\n%s", got, log)
	}
	if got := mt10CountCommand(log, "merge"); got != 0 {
		t.Fatalf("unexpected fast-forward on synchronized branch; log:\n%s", log)
	}
	if !strings.Contains(log, "exit 0 fetch origin") {
		t.Fatalf("fetch exit status not recorded; log:\n%s", log)
	}

	_, record := mt10ReadAttempt(t, root)
	if record.WriterID != "BigMoe" || record.AttemptID != "MT10-ATTEMPT-1" || record.TaskID != "MT10-TASK" {
		t.Fatalf("attempt identity = %+v", record)
	}
	if record.BaselineSHA != head {
		t.Fatalf("baseline SHA = %q, want %q", record.BaselineSHA, head)
	}
	if record.Checkpoint != 148 || record.PackageID != "V3-P001" {
		t.Fatalf("attempt authority checkpoint=%d package=%q", record.Checkpoint, record.PackageID)
	}

	// A second, idempotent consolidated call in this invocation resolves the
	// same writer and state, fetches exactly once again and is consumed by the
	// controller without any independent state re-resolution.
	if err := os.WriteFile(logPath, nil, 0o644); err != nil {
		t.Fatalf("reset log: %v", err)
	}
	result, err := InitializeProduction(mt10Config("BigMoe"))
	if err != nil {
		t.Fatalf("idempotent initialize: %v", err)
	}
	if got := mt10CountCommand(mt10GitLog(t, logPath), "fetch"); got != 1 {
		t.Fatalf("second call fetch count = %d, want 1", got)
	}
	controller := NewController("V3-P001")
	if err := controller.ConsumeInitialization(result); err != nil {
		t.Fatalf("consume initialization: %v", err)
	}
	if got := controller.InitializationStateContent(); got != result.StateContent {
		t.Fatalf("controller state content differs from initialization result")
	}
	if got := controller.nextTaskSelector.RepositoryRoot; got != result.RepoRoot {
		t.Fatalf("controller root = %q, want %q", got, result.RepoRoot)
	}
	snapshot, err := HydrateControllerFromState(controller, result.StateContent)
	if err != nil {
		t.Fatalf("hydrate from consumed state: %v", err)
	}
	if snapshot.CurrentTask != "MT10-TASK" || snapshot.Checkpoint != 148 {
		t.Fatalf("hydrated snapshot = %+v", snapshot)
	}
}

// TestMT10CleanStrictlyBehindFastForwards proves the only mutation allowed by
// reconciliation is a --ff-only merge of a clean strictly-behind checkout,
// performed after exactly one fetch and recorded as the attempt baseline.
func TestMT10CleanStrictlyBehindFastForwards(t *testing.T) {
	root, remote := mt10FixtureRepo(t)
	mt10AdvanceRemote(t, filepath.Dir(root), remote, "planning/V3-RUNTIME-FIRST-ROADMAP.md", "# advanced roadmap\n")
	t.Chdir(root)
	logPath := mt10InstallGitWrapper(t)

	result, err := InitializeProduction(mt10Config("BigMoe"))
	if err != nil {
		t.Fatalf("initialize behind checkout: %v", err)
	}
	if result.Ahead != 0 || result.Behind != 1 || !result.FastForwarded || !result.Fetched {
		t.Fatalf("reconciliation ahead=%d behind=%d ff=%t fetched=%t", result.Ahead, result.Behind, result.FastForwarded, result.Fetched)
	}
	wantSHA := strings.TrimSpace(mt10RunGit(t, root, "rev-parse", "HEAD"))
	if result.HeadSHA != wantSHA {
		t.Fatalf("head SHA = %q, want %q", result.HeadSHA, wantSHA)
	}
	log := mt10GitLog(t, logPath)
	if got := mt10CountCommand(log, "fetch"); got != 1 {
		t.Fatalf("fetch count = %d, want 1; log:\n%s", got, log)
	}
	if got := mt10CountCommand(log, "merge"); got != 1 || !strings.Contains(log, "merge --ff-only origin/v3-preparation") {
		t.Fatalf("expected exactly one --ff-only merge; log:\n%s", log)
	}
	if !strings.Contains(log, "exit 0 merge") {
		t.Fatalf("merge exit status not recorded; log:\n%s", log)
	}
	data, record := mt10ReadAttempt(t, root)
	if record.BaselineSHA != wantSHA {
		t.Fatalf("baseline SHA = %q, want post-ff %q", record.BaselineSHA, wantSHA)
	}
	if len(data) == 0 {
		t.Fatal("empty attempt record")
	}
	if status := strings.TrimSpace(mt10Status(t, root)); status != "" {
		t.Fatalf("checkout not clean after fast-forward: %s", status)
	}
}

// TestMT10NegativeControlsBlockWithoutDiscard exercises each registered
// negative control through the production initialization path. Every case
// proves a precise blocker, no execution result and preservation of local
// state and attempt provenance.
func TestMT10NegativeControlsBlockWithoutDiscard(t *testing.T) {
	cases := []struct {
		name        string
		wantReason  string
		wantFetches int
		wantMerges  int
		setup       func(t *testing.T, root, remote string, cfg *BootstrapConfig, logPath string) (beforeHEAD, beforeStatus, beforeFile string)
		check       func(t *testing.T, root, beforeHEAD, beforeStatus, beforeFile string)
	}{
		{
			name:        "dirty checkout blocks before fetch without discard",
			wantReason:  "working tree is dirty",
			wantFetches: 0,
			wantMerges:  0,
			setup: func(t *testing.T, root, remote string, cfg *BootstrapConfig, logPath string) (string, string, string) {
				rel := "runtime/v3/local_work.go"
				mt10WriteFile(t, root, rel, "package v3\n// unfinished local work\n")
				data, err := os.ReadFile(filepath.Join(root, rel))
				if err != nil {
					t.Fatalf("read dirty file: %v", err)
				}
				return mt10Head(t, root), mt10Status(t, root), string(data)
			},
			check: func(t *testing.T, root, beforeHEAD, beforeStatus, beforeFile string) {
				data, err := os.ReadFile(filepath.Join(root, "runtime/v3/local_work.go"))
				if err != nil || string(data) != beforeFile {
					t.Fatalf("dirty work discarded: err=%v content=%q", err, data)
				}
				if got := mt10Status(t, root); got != beforeStatus {
					t.Fatalf("status changed: got %q want %q", got, beforeStatus)
				}
			},
		},
		{
			name:        "wrong trusted repository blocks before registration",
			wantReason:  "configured trusted target",
			wantFetches: 0,
			wantMerges:  0,
			setup: func(t *testing.T, root, remote string, cfg *BootstrapConfig, logPath string) (string, string, string) {
				cfg.TrustedRepository = "wrong/repository"
				return mt10Head(t, root), mt10Status(t, root), ""
			},
		},
		{
			name:        "wrong trusted ref blocks before registration",
			wantReason:  "unexpected upstream",
			wantFetches: 0,
			wantMerges:  0,
			setup: func(t *testing.T, root, remote string, cfg *BootstrapConfig, logPath string) (string, string, string) {
				cfg.TrustedUpstream = "origin/wrong-ref"
				return mt10Head(t, root), mt10Status(t, root), ""
			},
		},
		{
			name:        "failed fetch blocks with recorded nonzero exit",
			wantReason:  "failed to fetch trusted upstream",
			wantFetches: 1,
			wantMerges:  0,
			setup: func(t *testing.T, root, remote string, cfg *BootstrapConfig, logPath string) (string, string, string) {
				t.Setenv("MT10_FAIL_FETCH", "1")
				return mt10Head(t, root), mt10Status(t, root), ""
			},
			check: func(t *testing.T, root, beforeHEAD, beforeStatus, beforeFile string) {
				if !strings.Contains(mt10GitLog(t, os.Getenv("MT10_GIT_LOG")), "FETCH_FAILED") {
					t.Fatal("failed fetch did not record its actual exit")
				}
			},
		},
		{
			name:        "ahead checkout blocks without merge",
			wantReason:  "branch is ahead of trusted upstream",
			wantFetches: 1,
			wantMerges:  0,
			setup: func(t *testing.T, root, remote string, cfg *BootstrapConfig, logPath string) (string, string, string) {
				mt10WriteFile(t, root, "runtime/v3/impl.go", "package v3\n// local commit\n")
				mt10RunGit(t, root, "add", "-A")
				mt10RunGit(t, root, "commit", "-m", "local ahead")
				return mt10Head(t, root), mt10Status(t, root), ""
			},
		},
		{
			name:        "diverged checkout blocks without merge",
			wantReason:  "branch has diverged",
			wantFetches: 1,
			wantMerges:  0,
			setup: func(t *testing.T, root, remote string, cfg *BootstrapConfig, logPath string) (string, string, string) {
				mt10AdvanceRemote(t, filepath.Dir(root), remote, "planning/V3-RUNTIME-FIRST-ROADMAP.md", "# remote divergence\n")
				mt10WriteFile(t, root, "runtime/v3/impl.go", "package v3\n// local divergence\n")
				mt10RunGit(t, root, "add", "-A")
				mt10RunGit(t, root, "commit", "-m", "local divergence")
				return mt10Head(t, root), mt10Status(t, root), ""
			},
		},
		{
			name:        "unknown authority blocks before registration",
			wantReason:  "authority unknown or invalid",
			wantFetches: 1,
			wantMerges:  0,
			setup: func(t *testing.T, root, remote string, cfg *BootstrapConfig, logPath string) (string, string, string) {
				before, err := os.ReadFile(filepath.Join(root, "workflow/v3/state.md"))
				if err != nil {
					t.Fatalf("read state: %v", err)
				}
				mt10WriteFile(t, root, "workflow/v3/state.md", mt10State("UNKNOWN"))
				mt10RunGit(t, root, "add", "-A")
				mt10RunGit(t, root, "commit", "-m", "unknown authority")
				mt10RunGit(t, root, "push", "origin", "v3-preparation")
				return mt10Head(t, root), mt10Status(t, root), string(before)
			},
			check: func(t *testing.T, root, beforeHEAD, beforeStatus, beforeFile string) {
				data, err := os.ReadFile(filepath.Join(root, "workflow/v3/state.md"))
				if err != nil || !strings.Contains(string(data), "Execution: UNKNOWN") {
					t.Fatalf("state mutated during blocked initialization: err=%v", err)
				}
			},
		},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			root, remote := mt10FixtureRepo(t)
			t.Chdir(root)
			logPath := mt10InstallGitWrapper(t)
			cfg := mt10Config("BigMoe")
			beforeHEAD, beforeStatus, beforeFile := tc.setup(t, root, remote, cfg, logPath)

			result, err := InitializeProduction(cfg)
			if err == nil {
				t.Fatalf("expected block, got result %+v", result)
			}
			if !strings.Contains(err.Error(), tc.wantReason) {
				t.Fatalf("reason = %q, want substring %q", err.Error(), tc.wantReason)
			}
			mt10AssertNoAttempt(t, root)

			log := mt10GitLog(t, logPath)
			if got := mt10CountCommand(log, "fetch"); got != tc.wantFetches {
				t.Fatalf("fetch count = %d, want %d; log:\n%s", got, tc.wantFetches, log)
			}
			if got := mt10CountCommand(log, "merge"); got != tc.wantMerges {
				t.Fatalf("merge count = %d, want %d; log:\n%s", got, tc.wantMerges, log)
			}
			if got := mt10Head(t, root); got != beforeHEAD {
				t.Fatalf("HEAD changed during blocked initialization: got %s want %s", got, beforeHEAD)
			}
			if got := mt10Status(t, root); got != beforeStatus {
				t.Fatalf("status changed during blocked initialization: got %q want %q", got, beforeStatus)
			}
			if tc.check != nil {
				tc.check(t, root, beforeHEAD, beforeStatus, beforeFile)
			}
		})
	}
}

// TestMT10SecondWriterConflictIsIdempotentAndPreservesRecord proves a second
// writer reusing the registered attempt identity is rejected after fetch but
// before any task mutation, leaving the original provenance bytes intact.
func TestMT10SecondWriterConflictIsIdempotentAndPreservesRecord(t *testing.T) {
	root, _ := mt10FixtureRepo(t)
	t.Chdir(root)
	logPath := mt10InstallGitWrapper(t)

	if _, err := InitializeProduction(mt10Config("BigMoe")); err != nil {
		t.Fatalf("first writer: %v", err)
	}
	beforeData, beforeRecord := mt10ReadAttempt(t, root)
	beforeState, err := os.ReadFile(filepath.Join(root, "workflow/v3/state.md"))
	if err != nil {
		t.Fatalf("read state: %v", err)
	}

	result, err := InitializeProduction(mt10Config("OtherWriter"))
	if err == nil || !strings.Contains(err.Error(), "conflicting identity") || !strings.Contains(err.Error(), "writer") {
		t.Fatalf("second writer result=%+v err=%v", result, err)
	}
	afterData, afterRecord := mt10ReadAttempt(t, root)
	if string(afterData) != string(beforeData) {
		t.Fatalf("attempt record mutated by conflicting writer:\nbefore=%s\nafter=%s", beforeData, afterData)
	}
	if afterRecord.WriterID != beforeRecord.WriterID {
		t.Fatalf("writer changed from %q to %q", beforeRecord.WriterID, afterRecord.WriterID)
	}
	afterState, err := os.ReadFile(filepath.Join(root, "workflow/v3/state.md"))
	if err != nil || string(afterState) != string(beforeState) {
		t.Fatalf("state mutated by conflicting writer: err=%v", err)
	}
	if got := mt10CountCommand(mt10GitLog(t, logPath), "fetch"); got != 2 {
		t.Fatalf("fetch count = %d, want one per invocation", got)
	}
	if got := mt10CountCommand(mt10GitLog(t, logPath), "merge"); got != 0 {
		t.Fatal("conflicting writer must never fast-forward")
	}
}
