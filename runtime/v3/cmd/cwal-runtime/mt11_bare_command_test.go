package main

import (
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"

	v3 "github.com/tamzrod/operation_cwal/runtime/v3"
)

// MT11 — drive the disposable bare-command equivalent through MT10 with the
// existing safe development router unchanged. The actual CLI binary is built
// and executed as a real subprocess against disposable repositories with bare
// remotes: one consolidated initialization and one compact actionable READY
// packet are counted from the repository root and from a nested cwd, without
// duplicate manual Git or state reads. Missing context and unauthorized
// fixtures yield a specific BLOCKED packet and a nonzero actual exit status.
// No alternate entry, live launch or router switch is introduced: only the
// existing -bootstrap CLI entry is exercised.

func mt11RunGit(t *testing.T, dir string, args ...string) string {
	t.Helper()
	cmd := exec.Command("git", args...)
	cmd.Dir = dir
	out, err := cmd.CombinedOutput()
	if err != nil {
		t.Fatalf("git %s: %v\n%s", strings.Join(args, " "), err, out)
	}
	return string(out)
}

func mt11WriteFile(t *testing.T, root, rel, content string) {
	t.Helper()
	p := filepath.Join(root, filepath.FromSlash(rel))
	if err := os.MkdirAll(filepath.Dir(p), 0o755); err != nil {
		t.Fatalf("mkdir for %s: %v", rel, err)
	}
	if err := os.WriteFile(p, []byte(content), 0o644); err != nil {
		t.Fatalf("write %s: %v", rel, err)
	}
}

func mt11State(authority string) string {
	return fmt.Sprintf(`# CWAL V3 State
Version: 3
Package ID: V3-P001
Status: TASK_IN_PROGRESS
Execution: %s
Checkpoint: 149
Target repository: tamzrod/operation_cwal
Branch: v3-preparation
Trusted upstream: origin/v3-preparation
Authority: CP59 owner clarification
## CURRENT
Task: MT11-TASK
Status: IN_PROGRESS
Task record: workflow/v3/tasks/MT11-TASK.md
Next action: execute registered MT11 attempt 1
## Queued objectives
- R1 Deterministic task state and authority
`, authority)
}

// mt11FixtureRepo returns a clean repository on v3-preparation with an
// up-to-date bare origin. .cwal is ignored so attempt registration and
// planning-action persistence never make the checkout look dirty. The task
// record can be omitted to exercise the missing-context control.
func mt11FixtureRepo(t *testing.T, authority string, withTaskRecord bool) (string, string) {
	t.Helper()
	base := t.TempDir()
	root := filepath.Join(base, "repo")
	remote := filepath.Join(base, "tamzrod", "operation_cwal.git")

	if err := os.MkdirAll(root, 0o755); err != nil {
		t.Fatalf("mkdir repo: %v", err)
	}
	mt11RunGit(t, base, "init", "--bare", remote)
	mt11RunGit(t, base, "--git-dir", remote, "symbolic-ref", "HEAD", "refs/heads/v3-preparation")
	mt11RunGit(t, root, "init")
	mt11RunGit(t, root, "checkout", "-b", "v3-preparation")
	mt11RunGit(t, root, "config", "user.email", "mt11@example.com")
	mt11RunGit(t, root, "config", "user.name", "MT11")
	mt11RunGit(t, root, "remote", "add", "origin", remote)

	mt11WriteFile(t, root, ".gitignore", ".cwal/\n")
	mt11WriteFile(t, root, "workflow/v3/state.md", mt11State(authority))
	if withTaskRecord {
		mt11WriteFile(t, root, "workflow/v3/tasks/MT11-TASK.md", "# MT11 task record\nPackage: V3-P001\n")
	}
	mt11WriteFile(t, root, "planning/V3-RUNTIME-FIRST-ROADMAP.md", "# runtime-first roadmap\n")
	mt11WriteFile(t, root, "runtime/v3/impl.go", "package v3\n")
	mt11RunGit(t, root, "add", "-A")
	mt11RunGit(t, root, "commit", "-m", "baseline")
	mt11RunGit(t, root, "push", "-u", "origin", "v3-preparation")
	return root, remote
}

// mt11InstallWrappers records every production git and cat invocation with
// its actual exit status. The wrappers are the only counting mechanism: the
// CLI binary itself is unmodified production code.
func mt11InstallWrappers(t *testing.T) string {
	t.Helper()
	realGit, err := exec.LookPath("git")
	if err != nil {
		t.Fatalf("look up git: %v", err)
	}
	realCat, err := exec.LookPath("cat")
	if err != nil {
		t.Fatalf("look up cat: %v", err)
	}
	bin := t.TempDir()
	logPath := filepath.Join(bin, "invocations.log")

	gitScript := "#!/bin/sh\n" +
		"printf 'git %s\\n' \"$*\" >> \"$MT11_LOG\"\n" +
		"\"$MT11_REAL_GIT\" \"$@\"\n" +
		"status=$?\n" +
		"printf 'git exit %s %s\\n' \"$status\" \"$*\" >> \"$MT11_LOG\"\n" +
		"exit $status\n"
	catScript := "#!/bin/sh\n" +
		"printf 'cat %s\\n' \"$*\" >> \"$MT11_LOG\"\n" +
		"exec \"$MT11_REAL_CAT\" \"$@\"\n"
	if err := os.WriteFile(filepath.Join(bin, "git"), []byte(gitScript), 0o755); err != nil {
		t.Fatalf("write git wrapper: %v", err)
	}
	if err := os.WriteFile(filepath.Join(bin, "cat"), []byte(catScript), 0o755); err != nil {
		t.Fatalf("write cat wrapper: %v", err)
	}
	t.Setenv("PATH", bin+string(os.PathListSeparator)+os.Getenv("PATH"))
	t.Setenv("MT11_LOG", logPath)
	t.Setenv("MT11_REAL_GIT", realGit)
	t.Setenv("MT11_REAL_CAT", realCat)
	return logPath
}

func mt11Log(t *testing.T, logPath string) string {
	t.Helper()
	data, err := os.ReadFile(logPath)
	if err != nil {
		if os.IsNotExist(err) {
			return ""
		}
		t.Fatalf("read invocation log: %v", err)
	}
	return string(data)
}

// mt11CountCommand counts recorded invocations of one command line. Exit
// records ("git exit N ...") never match because they start with "git exit".
func mt11CountCommand(log, command string) int {
	count := 0
	for _, line := range strings.Split(strings.TrimSpace(log), "\n") {
		if line == command || strings.HasPrefix(line, command+" ") {
			count++
		}
	}
	return count
}

// mt11BuildCLI builds the actual production CLI binary. The build runs before
// any wrapper installation and with -buildvcs=false so Go never invokes Git
// through the counting wrappers.
func mt11BuildCLI(t *testing.T) string {
	t.Helper()
	bin := filepath.Join(t.TempDir(), "cwal-runtime")
	cmd := exec.Command("go", "build", "-buildvcs=false", "-o", bin, ".")
	out, err := cmd.CombinedOutput()
	if err != nil {
		t.Fatalf("build CLI: %v\n%s", err, out)
	}
	return bin
}

// mt11RunCLI executes the built CLI in bare-command bootstrap mode as a real
// subprocess and returns its actual stdout, stderr and exit status. No
// pipeline masks the exit status.
func mt11RunCLI(t *testing.T, bin, dir string, args ...string) (string, string, int) {
	t.Helper()
	full := append([]string{"-bootstrap", "-package", "V3-P001", "-branch", "v3-preparation",
		"-upstream", "origin/v3-preparation", "-repository", "tamzrod/operation_cwal"}, args...)
	cmd := exec.Command(bin, full...)
	cmd.Dir = dir
	var stdout, stderr strings.Builder
	cmd.Stdout = &stdout
	cmd.Stderr = &stderr
	err := cmd.Run()
	exit := 0
	if err != nil {
		var exitErr *exec.ExitError
		if !errors.As(err, &exitErr) {
			t.Fatalf("run CLI: %v", err)
		}
		exit = exitErr.ExitCode()
	}
	return stdout.String(), stderr.String(), exit
}

// mt11ParsePacket decodes the bootstrap packet JSON emitted on stdout.
func mt11ParsePacket(t *testing.T, stdout string) *v3.BootstrapPacket {
	t.Helper()
	var packet v3.BootstrapPacket
	if err := json.Unmarshal([]byte(stdout), &packet); err != nil {
		t.Fatalf("decode packet from %q: %v", stdout, err)
	}
	return &packet
}

// mt11AssertSingleInitialization asserts the recorded invocations prove
// exactly one consolidated initialization: root resolved once, trusted
// upstream fetched once with a recorded exit 0, cleanliness checked once,
// reconciliation compared once, no fast-forward on a synchronized branch and
// the authoritative state read exactly once (no duplicate manual reads).
func mt11AssertSingleInitialization(t *testing.T, logPath, root string) {
	t.Helper()
	log := mt11Log(t, logPath)
	statePath := filepath.Join(root, "workflow", "v3", "state.md")

	checks := []struct {
		command string
		want    int
	}{
		{"git rev-parse --show-toplevel", 1},
		{"git config --get remote.origin.url", 1},
		{"git fetch origin", 1},
		{"git status --short", 1},
		{"git rev-list --left-right --count origin/v3-preparation...HEAD", 1},
		{"git merge", 0},
		{"cat " + statePath, 1},
	}
	for _, c := range checks {
		if got := mt11CountCommand(log, c.command); got != c.want {
			t.Fatalf("count(%q) = %d, want %d; log:\n%s", c.command, got, c.want, log)
		}
	}
	if !strings.Contains(log, "git exit 0 fetch origin") {
		t.Fatalf("fetch exit status not recorded; log:\n%s", log)
	}
}

// TestMT11BareCommandReadyFromRootAndNestedCwd is the positive control: the
// actual CLI bare-command entry produces exactly one consolidated
// initialization and one compact actionable READY packet, both from the
// repository root and from a nested cwd, without duplicate manual reads.
func TestMT11BareCommandReadyFromRootAndNestedCwd(t *testing.T) {
	root, _ := mt11FixtureRepo(t, "ARMED_AUTONOMOUS", true)
	bin := mt11BuildCLI(t)
	head := strings.TrimSpace(mt11RunGit(t, root, "rev-parse", "HEAD"))

	armedArgs := []string{"-writer-id", "BigMoe", "-attempt-id", "MT11-ATTEMPT-1", "-session", "mt11-session"}

	// Run 1: from the repository root.
	logPath := mt11InstallWrappers(t)
	stdout, stderr, exit := mt11RunCLI(t, bin, root, armedArgs...)
	if exit != 0 {
		t.Fatalf("root run exit = %d, want 0; stderr: %s", exit, stderr)
	}
	packet := mt11ParsePacket(t, stdout)
	if packet.Status != "READY" || packet.Reason != "" {
		t.Fatalf("root packet = %s (%s), want READY with no reason", packet.Status, packet.Reason)
	}
	if packet.Branch != "v3-preparation" || packet.Upstream != "origin/v3-preparation" {
		t.Fatalf("root packet identity branch=%q upstream=%q", packet.Branch, packet.Upstream)
	}
	if packet.Checkpoint != 149 || packet.CurrentTask != "MT11-TASK" || packet.Authority != "ARMED_AUTONOMOUS" {
		t.Fatalf("root packet authority checkpoint=%d task=%q authority=%q", packet.Checkpoint, packet.CurrentTask, packet.Authority)
	}
	// Actionable: bounded context references plus a resolved successor signal.
	for _, key := range []string{"state_file", "task_record", "roadmap"} {
		path, ok := packet.ContextPayload[key].(string)
		if !ok || path == "" {
			t.Fatalf("root packet missing context reference %q in %+v", key, packet.ContextPayload)
		}
		if !strings.HasPrefix(path, root) {
			t.Fatalf("context reference %q = %q is not anchored at the resolved root %q", key, path, root)
		}
	}
	if packet.NextTask == "" && packet.PlanningAction == nil {
		t.Fatal("root packet carries neither a next task nor a persisted planning action; not actionable")
	}
	mt11AssertSingleInitialization(t, logPath, root)

	// Attempt provenance registered at the resolved root with the armed writer.
	attemptPath := filepath.Join(root, ".cwal", "attempts", "MT11-ATTEMPT-1.json")
	data, err := os.ReadFile(attemptPath)
	if err != nil {
		t.Fatalf("read attempt record: %v", err)
	}
	var record v3.AttemptProvenance
	if err := json.Unmarshal(data, &record); err != nil {
		t.Fatalf("unmarshal attempt record: %v", err)
	}
	if record.WriterID != "BigMoe" || record.TaskID != "MT11-TASK" || record.BaselineSHA != head {
		t.Fatalf("attempt identity = %+v (head %s)", record, head)
	}

	// Run 2: from a nested cwd. The same fixture, the same armed inputs and a
	// fresh invocation log must again produce exactly one initialization and
	// one READY packet anchored at the resolved root — never the nested cwd.
	if err := os.Truncate(logPath, 0); err != nil {
		t.Fatalf("reset log: %v", err)
	}
	nested := filepath.Join(root, "runtime", "v3")
	stdout2, stderr2, exit2 := mt11RunCLI(t, bin, nested, armedArgs...)
	if exit2 != 0 {
		t.Fatalf("nested run exit = %d, want 0; stderr: %s", exit2, stderr2)
	}
	packet2 := mt11ParsePacket(t, stdout2)
	if packet2.Status != "READY" || packet2.Reason != "" {
		t.Fatalf("nested packet = %s (%s), want READY with no reason", packet2.Status, packet2.Reason)
	}
	if packet2.CurrentTask != packet.CurrentTask || packet2.Checkpoint != packet.Checkpoint ||
		packet2.Branch != packet.Branch || packet2.Upstream != packet.Upstream {
		t.Fatalf("nested packet identity differs from root packet:\nroot=%+v\nnested=%+v", packet, packet2)
	}
	if path, _ := packet2.ContextPayload["state_file"].(string); !strings.HasPrefix(path, root) {
		t.Fatalf("nested run state_file = %q, want root-anchored %q", path, root)
	}
	mt11AssertSingleInitialization(t, logPath, root)
}

// TestMT11MissingContextBlocksSpecifically exercises the missing-context
// negative control: a fixture whose CURRENT task record is absent yields a
// specific BLOCKED packet and a nonzero actual exit status.
func TestMT11MissingContextBlocksSpecifically(t *testing.T) {
	root, _ := mt11FixtureRepo(t, "ARMED_AUTONOMOUS", false)
	bin := mt11BuildCLI(t)
	logPath := mt11InstallWrappers(t)

	stdout, stderr, exit := mt11RunCLI(t, bin, root,
		"-writer-id", "BigMoe", "-attempt-id", "MT11-ATTEMPT-1", "-session", "mt11-session")
	if exit == 0 {
		t.Fatalf("missing-context fixture must exit nonzero; stdout: %s", stdout)
	}
	packet := mt11ParsePacket(t, stdout)
	if packet.Status != "BLOCKED" {
		t.Fatalf("packet status = %q, want BLOCKED", packet.Status)
	}
	if !strings.Contains(packet.Reason, "context payload unavailable") ||
		!strings.Contains(packet.Reason, "task_record") {
		t.Fatalf("blocker reason = %q, want a specific missing task_record context blocker", packet.Reason)
	}
	if !strings.Contains(stderr, "Bootstrap failed") {
		t.Fatalf("stderr does not report the bootstrap failure: %q", stderr)
	}
	// The blocked invocation still performed exactly one initialization.
	mt11AssertSingleInitialization(t, logPath, root)
}

// TestMT11UnauthorizedFixtureBlocksSpecifically exercises the unauthorized
// negative control: a fixture whose state authority is below ARMED_AUTONOMOUS
// yields a specific BLOCKED packet and a nonzero actual exit status, with no
// attempt registration.
func TestMT11UnauthorizedFixtureBlocksSpecifically(t *testing.T) {
	root, _ := mt11FixtureRepo(t, "READ_ONLY", true)
	bin := mt11BuildCLI(t)
	logPath := mt11InstallWrappers(t)

	stdout, stderr, exit := mt11RunCLI(t, bin, root,
		"-writer-id", "BigMoe", "-attempt-id", "MT11-ATTEMPT-1", "-session", "mt11-session")
	if exit == 0 {
		t.Fatalf("unauthorized fixture must exit nonzero; stdout: %s", stdout)
	}
	packet := mt11ParsePacket(t, stdout)
	if packet.Status != "BLOCKED" {
		t.Fatalf("packet status = %q, want BLOCKED", packet.Status)
	}
	if !strings.Contains(packet.Reason, "insufficient authority") ||
		!strings.Contains(packet.Reason, "READ_ONLY") {
		t.Fatalf("blocker reason = %q, want a specific insufficient-authority blocker", packet.Reason)
	}
	if !strings.Contains(stderr, "Bootstrap failed") {
		t.Fatalf("stderr does not report the bootstrap failure: %q", stderr)
	}
	attemptPath := filepath.Join(root, ".cwal", "attempts", "MT11-ATTEMPT-1.json")
	if _, err := os.Stat(attemptPath); !os.IsNotExist(err) {
		t.Fatalf("attempt record must not exist for an unauthorized fixture; stat error = %v", err)
	}
	mt11AssertSingleInitialization(t, logPath, root)
}

// TestMT11MissingArmedInputsBlockSpecifically exercises the armed-registration
// negative control: an ARMED_AUTONOMOUS fixture invoked without the registered
// attempt/writer inputs yields a specific BLOCKED packet and a nonzero actual
// exit status, with no attempt registration.
func TestMT11MissingArmedInputsBlockSpecifically(t *testing.T) {
	root, _ := mt11FixtureRepo(t, "ARMED_AUTONOMOUS", true)
	bin := mt11BuildCLI(t)
	logPath := mt11InstallWrappers(t)

	stdout, stderr, exit := mt11RunCLI(t, bin, root, "-session", "mt11-session")
	if exit == 0 {
		t.Fatalf("missing armed inputs must exit nonzero; stdout: %s", stdout)
	}
	packet := mt11ParsePacket(t, stdout)
	if packet.Status != "BLOCKED" {
		t.Fatalf("packet status = %q, want BLOCKED", packet.Status)
	}
	if !strings.Contains(packet.Reason, "ARMED_AUTONOMOUS authority requires non-empty AttemptID") {
		t.Fatalf("blocker reason = %q, want a specific missing AttemptID blocker", packet.Reason)
	}
	if !strings.Contains(stderr, "Bootstrap failed") {
		t.Fatalf("stderr does not report the bootstrap failure: %q", stderr)
	}
	attemptPath := filepath.Join(root, ".cwal", "attempts", "MT11-ATTEMPT-1.json")
	if _, err := os.Stat(attemptPath); !os.IsNotExist(err) {
		t.Fatalf("attempt record must not exist without armed inputs; stat error = %v", err)
	}
	mt11AssertSingleInitialization(t, logPath, root)
}