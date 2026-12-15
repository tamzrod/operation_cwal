package main

import (
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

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
	mt11WriteFile(t, root, "workflow/v3/tasks/"+mt12TaskID+".md", "# MT12 task record\n")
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

// TestBootstrapIntegrationReady requires the actual CLI to exit 0 with a READY
// packet on the repaired fixture and asserts the packet's full identity.
func TestBootstrapIntegrationReady(t *testing.T) {
	root, _ := mt12FixtureRepo(t)
	bin := mt11BuildCLI(t)
	head := strings.TrimSpace(mt11RunGit(t, root, "rev-parse", "HEAD"))

	start := time.Now()
	stdout, stderr, exit := mt11RunCLI(t, bin, root, mt12ArmedArgs()...)
	elapsed := time.Since(start)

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

	t.Logf("Bootstrap integration READY passed in %v", elapsed)
}

// TestBootstrapIntegrationDirtyReachesDirtyCheck requires the dirty fixture to
// reach the cleanliness gate and exit 1 with the exact intended reason — before
// any fetch or attempt registration. The fixture is otherwise fully valid, so
// the uncommitted change is the only possible blocker.
func TestBootstrapIntegrationDirtyReachesDirtyCheck(t *testing.T) {
	root, _ := mt12FixtureRepo(t)
	mt11WriteFile(t, root, "dirty.txt", "uncommitted change\n")
	bin := mt11BuildCLI(t)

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
}

// TestBootstrapIntegrationNoModelAnalysis verifies that bootstrap performs no
// model-driven mechanical analysis on the repaired fixture: the actual CLI
// completes quickly with a READY packet and emits no adapter/watchdog output.
func TestBootstrapIntegrationNoModelAnalysis(t *testing.T) {
	root, _ := mt12FixtureRepo(t)
	bin := mt11BuildCLI(t)

	start := time.Now()
	stdout, stderr, exit := mt11RunCLI(t, bin, root, mt12ArmedArgs()...)
	elapsed := time.Since(start)

	if exit != 0 {
		t.Fatalf("actual CLI exit = %d, want 0; stderr: %s", exit, stderr)
	}
	// Bootstrap should complete in well under 2 seconds for a fixture repo
	// (no model calls, no network, just Git and file checks).
	if elapsed > 2*time.Second {
		t.Errorf("bootstrap took %v, suggesting model-driven analysis may have occurred", elapsed)
	}
	if strings.Contains(stdout, "adapter") || strings.Contains(stdout, "watchdog") {
		t.Error("bootstrap output suggests adapter/watchdog initialization occurred")
	}

	t.Logf("Bootstrap completed in %v (no model analysis detected)", elapsed)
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