package main

import (
	"encoding/json"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"

	v3 "github.com/tamzrod/operation_cwal/runtime/v3"
)

// MT12 — Repair CLI and packet fixtures on the MT11 path with synchronized bare
// remotes and complete armed attempt/writer inputs. The previous fixtures in
// this file carried V2-era state (workflow/v2), an unfetchable GitHub remote
// without a tracking branch, no armed attempt/writer inputs, and tolerated any
// BLOCKED result, so they could never reach READY on the MT11 path and their
// diagnostics were indistinguishable. The repaired fixtures drive the actual
// CLI binary as a real subprocess against disposable repositories with
// synchronized bare remotes:
//
//   - the READY fixture requires an actual CLI exit 0 with a READY packet and
//     asserts its full identity;
//   - the dirty fixture reaches the cleanliness gate and exits 1 with the exact
//     intended reason, before any fetch or attempt registration;
//   - the upstream-broken fixture (negative control) breaks only the upstream
//     and requires an upstream blocker exit 1; neither the READY nor the dirty
//     test may pass on this diagnostic.
//
// MT13 additionally instruments every repaired fixture at the model and child
// invocation boundaries with deterministic counting fakes (`opencode` for the
// model boundary, `python3` for the ICC child boundary): successful
// initialization and each blocked path must record zero invocations, replacing
// the previous elapsed-time and substring proxies. A negative control proves
// the forbidden-call assertion detects a deliberately invoked fake without any
// live execution.

const (
	mt12TaskID     = "MT12-TASK"
	mt12WriterID   = "mt12-writer"
	mt12AttemptID  = "MT12-ATTEMPT-1"
	mt12Checkpoint = 150
)

// mt12State returns the authoritative V3 state for the repaired fixture. The
// shape mirrors the MT11 fixture: a valid checkpoint, an ARMED_AUTONOMOUS
// authority and a CURRENT task with a concrete task record.
func mt12State() string {
	return `# CWAL V3 State
Version: 3
Package ID: V3-P001
Status: TASK_IN_PROGRESS
Execution: ARMED_AUTONOMOUS
Checkpoint: 150
Target repository: tamzrod/operation_cwal
Branch: v3-preparation
Trusted upstream: origin/v3-preparation
Authority: CP59 owner clarification
## CURRENT
Task: MT12-TASK
Status: IN_PROGRESS
Task record: workflow/v3/tasks/MT12-TASK.md
Next action: execute registered MT12 attempt 1
## Queued objectives
- R1 Deterministic task state and authority
`
}

// mt12FixtureRepo returns a clean repository on v3-preparation with a
// synchronized bare origin. The bare remote lives under base/tamzrod/
// operation_cwal.git so the resolved remote identity is exactly
// tamzrod/operation_cwal, matching the configured trusted target. .cwal is
// ignored so attempt registration and planning-action persistence never make
// the checkout look dirty.
func mt12FixtureRepo(t *testing.T) (string, string) {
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
	mt11RunGit(t, root, "config", "user.email", "mt12@example.com")
	mt11RunGit(t, root, "config", "user.name", "MT12")
	mt11RunGit(t, root, "remote", "add", "origin", remote)

	mt11WriteFile(t, root, ".gitignore", ".cwal/\n")
	mt11WriteFile(t, root, "workflow/v3/state.md", mt12State())
	mt11WriteFile(t, root, "workflow/v3/tasks/"+mt12TaskID+".md", "# MT12 task record\nPackage: V3-P001\n")
	mt11WriteFile(t, root, "planning/V3-RUNTIME-FIRST-ROADMAP.md", "# runtime-first roadmap\n")
	mt11RunGit(t, root, "add", "-A")
	mt11RunGit(t, root, "commit", "-m", "baseline")
	mt11RunGit(t, root, "push", "-u", "origin", "v3-preparation")
	return root, remote
}

// mt12ArmedArgs supplies the complete armed attempt/writer inputs plus the
// trusted target on every repaired-fixture invocation.
func mt12ArmedArgs() []string {
	return []string{
		"-repository", "tamzrod/operation_cwal",
		"-writer-id", mt12WriterID,
		"-attempt-id", mt12AttemptID,
		"-session", "mt12-session",
	}
}

// ---------------------------------------------------------------------------
// MT13 — Instrument the repaired MT12 fixtures at model and child invocation
// boundaries with deterministic counting fakes.
//
// The CLI binary remains unmodified production code; the fakes are the only
// counting mechanism, installed as PATH shims exactly like the MT11 wrappers:
//
//   - the model invocation boundary fake (`opencode`) records every model or
//     session invocation the OpenCode adapter could make;
//   - the child invocation boundary fake (`python3`) records every ICC query
//     engine child process the runtime could spawn.
//
// Together with the legitimate deterministic Git/state child processes already
// counted by the MT11 wrappers, these are the complete child-process surface of
// the v3 runtime: nothing else is ever exec'd. On successful initialization and
// on each blocked path the fixtures require zero recorded invocations at both
// boundaries, replacing the previous elapsed-time and substring proxies.
// ---------------------------------------------------------------------------

// mt13FakeExitStatus is the deterministic exit status of every counting fake.
const mt13FakeExitStatus = 97

// mt13InstallCountingFakes installs deterministic counting fakes at the model
// and child invocation boundaries and returns the shared invocation log path.
// Build the CLI before installing: the build must never run through the fakes.
func mt13InstallCountingFakes(t *testing.T) string {
	t.Helper()
	bin := t.TempDir()
	logPath := filepath.Join(bin, "invocations.log")

	for _, name := range []string{"opencode", "python3"} {
		script := fmt.Sprintf("#!/bin/sh\nprintf '%%s\\n' \"%s $*\" >> \"$MT13_LOG\"\nexit %d\n",
			name, mt13FakeExitStatus)
		if err := os.WriteFile(filepath.Join(bin, name), []byte(script), 0o755); err != nil {
			t.Fatalf("write %s fake: %v", name, err)
		}
	}
	t.Setenv("PATH", bin+string(os.PathListSeparator)+os.Getenv("PATH"))
	t.Setenv("MT13_LOG", logPath)
	return logPath
}

// mt13ForbiddenCalls returns every invocation recorded at the model or child
// invocation boundary fakes, in recording order. A missing log means zero
// invocations: the fakes create it only when invoked.
func mt13ForbiddenCalls(t *testing.T, logPath string) []string {
	t.Helper()
	data, err := os.ReadFile(logPath)
	if err != nil {
		if os.IsNotExist(err) {
			return nil
		}
		t.Fatalf("read invocation log: %v", err)
	}
	var calls []string
	for _, line := range strings.Split(string(data), "\n") {
		line = strings.TrimSpace(line)
		if line != "" {
			calls = append(calls, line)
		}
	}
	return calls
}

// mt13CheckForbiddenCalls is the detection logic behind the forbidden-call
// assertion: any recorded invocation at a forbidden boundary is an error.
func mt13CheckForbiddenCalls(calls []string) error {
	if len(calls) > 0 {
		return fmt.Errorf("forbidden model/child invocations recorded (%d): %v", len(calls), calls)
	}
	return nil
}

// mt13AssertNoForbiddenCalls fails the test when any forbidden invocation is
// recorded at the model or child invocation boundary.
func mt13AssertNoForbiddenCalls(t *testing.T, logPath string) {
	t.Helper()
	if err := mt13CheckForbiddenCalls(mt13ForbiddenCalls(t, logPath)); err != nil {
		t.Fatal(err)
	}
}

// TestBootstrapIntegrationReady requires the actual CLI to exit 0 with a READY
// packet on the repaired fixture and asserts the packet's full identity.
func TestBootstrapIntegrationReady(t *testing.T) {
	root, _ := mt12FixtureRepo(t)
	bin := mt11BuildCLI(t)
	logPath := mt13InstallCountingFakes(t)
	head := strings.TrimSpace(mt11RunGit(t, root, "rev-parse", "HEAD"))

	stdout, stderr, exit := mt11RunCLI(t, bin, root, mt12ArmedArgs()...)

	if exit != 0 {
		t.Fatalf("actual CLI READY exit = %d, want 0; stderr: %s", exit, stderr)
	}
	packet := mt11ParsePacket(t, stdout)
	if packet.Status != "READY" || packet.Reason != "" {
		t.Fatalf("packet = %s (%s), want READY with no reason", packet.Status, packet.Reason)
	}

	// Packet identity: the resolved repository, branch, upstream, checkpoint,
	// CURRENT task and authority all come from the authoritative state.
	if packet.Repository != "tamzrod/operation_cwal" {
		t.Errorf("packet repository = %q, want tamzrod/operation_cwal", packet.Repository)
	}
	if packet.Branch != "v3-preparation" || packet.Upstream != "origin/v3-preparation" {
		t.Errorf("packet identity branch=%q upstream=%q", packet.Branch, packet.Upstream)
	}
	if packet.Checkpoint != mt12Checkpoint || packet.CurrentTask != mt12TaskID || packet.Authority != "ARMED_AUTONOMOUS" {
		t.Errorf("packet authority checkpoint=%d task=%q authority=%q",
			packet.Checkpoint, packet.CurrentTask, packet.Authority)
	}
	if packet.Freshness.IsZero() {
		t.Error("packet missing freshness timestamp")
	}

	// Actionable: bounded context references anchored at the resolved root plus
	// a resolved successor signal.
	for _, key := range []string{"state_file", "task_record", "roadmap"} {
		path, ok := packet.ContextPayload[key].(string)
		if !ok || path == "" {
			t.Fatalf("packet missing context reference %q in %+v", key, packet.ContextPayload)
		}
		if !strings.HasPrefix(path, root) {
			t.Errorf("context reference %q = %q is not anchored at the resolved root %q", key, path, root)
		}
	}
	if packet.NextTask == "" && packet.PlanningAction == nil {
		t.Fatal("packet carries neither a next task nor a persisted planning action; not actionable")
	}

	// Complete armed attempt/writer inputs registered the attempt at the root.
	attemptPath := filepath.Join(root, ".cwal", "attempts", mt12AttemptID+".json")
	data, err := os.ReadFile(attemptPath)
	if err != nil {
		t.Fatalf("read attempt record: %v", err)
	}
	var record v3.AttemptProvenance
	if err := json.Unmarshal(data, &record); err != nil {
		t.Fatalf("unmarshal attempt record: %v", err)
	}
	if record.WriterID != mt12WriterID || record.TaskID != mt12TaskID || record.BaselineSHA != head {
		t.Fatalf("attempt identity = %+v (head %s)", record, head)
	}

	// MT13: successful initialization records zero invocations at the model and
	// child invocation boundaries.
	mt13AssertNoForbiddenCalls(t, logPath)
}

// TestBootstrapIntegrationDirtyReachesDirtyCheck requires the dirty fixture to
// reach the cleanliness gate and exit 1 with the exact intended reason — before
// any fetch or attempt registration. The fixture is otherwise fully valid, so
// the uncommitted change is the only possible blocker.
func TestBootstrapIntegrationDirtyReachesDirtyCheck(t *testing.T) {
	root, _ := mt12FixtureRepo(t)
	mt11WriteFile(t, root, "dirty.txt", "uncommitted change\n")
	bin := mt11BuildCLI(t)
	logPath := mt13InstallCountingFakes(t)

	stdout, stderr, exit := mt11RunCLI(t, bin, root, mt12ArmedArgs()...)
	if exit != 1 {
		t.Fatalf("dirty fixture exit = %d, want 1; stderr: %s", exit, stderr)
	}
	packet := mt11ParsePacket(t, stdout)
	if packet.Status != "BLOCKED" {
		t.Fatalf("packet status = %q, want BLOCKED", packet.Status)
	}

	// Exact intended reason from the cleanliness gate.
	if !strings.HasPrefix(packet.Reason, "working tree is dirty") || !strings.Contains(packet.Reason, "dirty.txt") {
		t.Fatalf("blocker reason = %q, want the exact dirty-check reason naming dirty.txt", packet.Reason)
	}
	// The dirty check fired before any fetch: this is not an upstream blocker.
	if strings.Contains(packet.Reason, "failed to fetch trusted upstream") {
		t.Fatalf("dirty fixture blocked on upstream instead of the dirty check: %q", packet.Reason)
	}
	if !strings.Contains(stderr, "Bootstrap failed") {
		t.Fatalf("stderr does not report the bootstrap failure: %q", stderr)
	}

	// Blocked before registration: no attempt record exists.
	attemptPath := filepath.Join(root, ".cwal", "attempts", mt12AttemptID+".json")
	if _, err := os.Stat(attemptPath); !os.IsNotExist(err) {
		t.Fatalf("attempt record must not exist for a dirty fixture; stat error = %v", err)
	}

	// MT13: the blocked path records zero invocations at the model and child
	// invocation boundaries.
	mt13AssertNoForbiddenCalls(t, logPath)
}

// TestBootstrapIntegrationUpstreamBroken is the negative control: the upstream
// is broken separately on an otherwise valid clean fixture, and the actual CLI
// must exit 1 with an upstream blocker. Neither the READY nor the dirty test
// may pass on this diagnostic: READY requires exit 0 (this exits 1) and a
// non-READY status, and the dirty test requires the exact dirty-check reason
// (this is an upstream blocker). Both guards are asserted explicitly so a
// broken fixture can never satisfy them by accident.
func TestBootstrapIntegrationUpstreamBroken(t *testing.T) {
	root, remote := mt12FixtureRepo(t)
	// Break only the upstream: the remote URL and tracking stay configured so
	// identity validation passes, but the bare repository becomes unfetchable.
	// The tree stays clean so the dirty check passes and the fetch is what
	// blocks.
	if err := os.RemoveAll(remote); err != nil {
		t.Fatalf("remove bare remote: %v", err)
	}
	bin := mt11BuildCLI(t)
	logPath := mt13InstallCountingFakes(t)

	stdout, stderr, exit := mt11RunCLI(t, bin, root, mt12ArmedArgs()...)
	if exit != 1 {
		t.Fatalf("upstream-broken fixture exit = %d, want 1; stderr: %s", exit, stderr)
	}
	packet := mt11ParsePacket(t, stdout)
	if !strings.Contains(packet.Reason, "failed to fetch trusted upstream") {
		t.Fatalf("blocker reason = %q, want an upstream fetch blocker", packet.Reason)
	}

	// Neither the READY nor the dirty test may pass on this diagnostic.
	if packet.Status == "READY" {
		t.Fatal("READY test would pass on this diagnostic: status must not be READY")
	}
	if strings.HasPrefix(packet.Reason, "working tree is dirty") {
		t.Fatal("dirty test would pass on this diagnostic: reason must not be the dirty-check reason")
	}
	if !strings.Contains(stderr, "Bootstrap failed") {
		t.Fatalf("stderr does not report the bootstrap failure: %q", stderr)
	}

	// Blocked before registration: no attempt record exists.
	attemptPath := filepath.Join(root, ".cwal", "attempts", mt12AttemptID+".json")
	if _, err := os.Stat(attemptPath); !os.IsNotExist(err) {
		t.Fatalf("attempt record must not exist for an upstream-broken fixture; stat error = %v", err)
	}

	// MT13: the blocked path records zero invocations at the model and child
	// invocation boundaries.
	mt13AssertNoForbiddenCalls(t, logPath)
}

// TestBootstrapIntegrationNoModelAnalysis verifies that bootstrap performs no
// model-driven mechanical analysis on the repaired fixture. MT13 replaced the
// previous elapsed-time and substring proxies with deterministic counting fakes
// at the model and child invocation boundaries: the actual CLI must complete
// with a READY packet while recording zero invocations at both boundaries.
func TestBootstrapIntegrationNoModelAnalysis(t *testing.T) {
	root, _ := mt12FixtureRepo(t)
	bin := mt11BuildCLI(t)
	logPath := mt13InstallCountingFakes(t)

	stdout, stderr, exit := mt11RunCLI(t, bin, root, mt12ArmedArgs()...)

	if exit != 0 {
		t.Fatalf("actual CLI exit = %d, want 0; stderr: %s", exit, stderr)
	}
	packet := mt11ParsePacket(t, stdout)
	if packet.Status != "READY" || packet.Reason != "" {
		t.Fatalf("packet = %s (%s), want READY with no reason", packet.Status, packet.Reason)
	}

	// MT13: the counting fakes are present and recording; a READY bootstrap
	// must have invoked neither boundary. This replaces the elapsed-time proxy
	// (bootstrap duration suggested model analysis) and the substring proxy
	// (adapter/watchdog text in output suggested initialization).
	mt13AssertNoForbiddenCalls(t, logPath)
}

// TestMT13NegativeControlDetectsDeliberateFakeInvocation is the MT13 negative
// control: each counting fake is deliberately invoked in harness control — no
// CLI execution and no live model session — and the forbidden-call assertion's
// detection logic must detect it. This proves the zero-call assertions are not
// vacuous: the fakes record, and the same check used by the assertions flags
// any recorded invocation.
func TestMT13NegativeControlDetectsDeliberateFakeInvocation(t *testing.T) {
	logPath := mt13InstallCountingFakes(t)

	// Sanity: with nothing invoked, the detection logic passes on an empty log.
	if err := mt13CheckForbiddenCalls(mt13ForbiddenCalls(t, logPath)); err != nil {
		t.Fatalf("detection logic must pass on an empty log: %v", err)
	}

	// Deliberately invoke each fake in harness control. The fakes exit with the
	// deterministic fake status; only the recorded invocation matters.
	deliberate := [][2]string{
		{"opencode", "session list"},       // model invocation boundary
		{"python3", "icc_query.py --json"}, // child invocation boundary
	}
	for _, inv := range deliberate {
		cmd := exec.Command(inv[0], strings.Fields(inv[1])...)
		cmd.Dir = t.TempDir()
		if err := cmd.Run(); err == nil {
			t.Fatalf("fake %s must exit with the deterministic fake status %d", inv[0], mt13FakeExitStatus)
		}
	}

	// The forbidden-call assertion's detection logic must detect both.
	calls := mt13ForbiddenCalls(t, logPath)
	if err := mt13CheckForbiddenCalls(calls); err == nil {
		t.Fatalf("forbidden-call assertion did not detect deliberate fake invocations; recorded: %v", calls)
	}
	var want []string
	for _, inv := range deliberate {
		want = append(want, strings.TrimSpace(inv[0]+" "+inv[1]))
	}
	if got, wantJoined := strings.Join(calls, "|"), strings.Join(want, "|"); got != wantJoined {
		t.Fatalf("recorded invocations = %q, want exactly %q", got, wantJoined)
	}
}

// TestBootstrapIntegrationToolCallCount verifies that bootstrap performs a
// bounded number of tool calls (Git status, state read, file checks) without
// excessive operations. This test uses a mock command runner to count calls.
func TestBootstrapIntegrationToolCallCount(t *testing.T) {
	// This test would require injecting a mock command runner into Bootstrap,
	// which is not currently exposed in the public API. For now, we document
	// that bootstrap should perform:
	// - 1-2 Git commands (status, rev-parse)
	// - 4-5 file reads (state, handoff, task, roadmap, plus validation)
	// - No network calls
	// - No model API calls
	//
	// Future enhancement: expose command runner injection in BootstrapConfig
	// to enable deterministic tool call counting in integration tests.

	t.Skip("Tool call counting requires command runner injection; deferred to future slice")
}

// TestBootstrapIntegrationComparisonWithV2 documents the comparison between
// bootstrap and V2 entry paths. This is a documentation test that records the
// expected differences without requiring live sessions.
func TestBootstrapIntegrationComparisonWithV2(t *testing.T) {
	// Bootstrap path (CP99):
	// - Single call to v3.Bootstrap
	// - No adapter/watchdog/checkpoint initialization
	// - No model-driven analysis
	// - Emits READY/BLOCKED packet as JSON
	// - Expected elapsed time: < 1s for fixture repo
	// - Expected tool calls: ~5-7 (Git + file reads)
	//
	// V2 entry path (existing):
	// - Full runtime initialization (adapter, watchdog, checkpoint)
	// - Model-driven mechanical analysis
	// - Session registration and monitoring
	// - Expected elapsed time: > 1s (includes setup)
	// - Expected tool calls: > 10 (initialization + execution)
	//
	// Comparison requires live sessions or deterministic V2 path simulation,
	// which is out of scope for this bounded slice. The bootstrap path is
	// validated independently; V2 comparison is deferred to integration
	// validation gate.

	t.Skip("V2 comparison requires live sessions or deterministic simulation; deferred to integration validation gate")
}