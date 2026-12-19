package main

import (
	"crypto/sha256"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"strings"
	"testing"

	v3 "github.com/tamzrod/operation_cwal/runtime/v3"
)

// U06 — wire invocation ownership around Initialize through packet
// construction or Run return, releasing on all exits and passing owned access
// inward. These controls exercise the OS-level invocation lock over the real
// CLI entry: a blocked second writer while the first owner holds the lock,
// release on failed initialization inside one process, and the MT11
// single-initialization contract (one fetch/root read) preserved from a nested
// cwd with sequential invocations releasing between runs. No loser mutation is
// permitted on any blocked path.

// TestU06BlockedWhileFirstOwnerHeld is control A: while the first owner holds
// the invocation lock, an armed bootstrap invocation is explicitly BLOCKED on
// the busy lock with no loser mutation; after release a fresh invocation
// reaches READY.
func TestU06BlockedWhileFirstOwnerHeld(t *testing.T) {
	root, _ := mt11FixtureRepo(t, "ARMED_AUTONOMOUS", true)
	bin := mt11BuildCLI(t)
	armedArgs := []string{"-writer-id", "U06-WRITER", "-attempt-id", "U06-ATTEMPT-1", "-session", "u06-session"}

	before := u06EvidenceSnapshot(t, root)

	// The test process is the first owner of the invocation lock.
	held, err := v3.AcquireInvocationOwnership(root)
	if err != nil {
		t.Fatalf("acquire first-owner invocation lock: %v", err)
	}

	stdout, stderr, exit := mt11RunCLI(t, bin, root, armedArgs...)
	if exit == 0 {
		t.Fatalf("blocked run exit = 0, want nonzero; stdout: %s stderr: %s", stdout, stderr)
	}
	packet := mt11ParsePacket(t, stdout)
	if packet.Status != "BLOCKED" {
		t.Fatalf("packet status = %q (%s), want BLOCKED", packet.Status, packet.Reason)
	}
	if !strings.Contains(packet.Reason, "BLOCKED") || !strings.Contains(packet.Reason, "coordination lock") {
		t.Fatalf("blocked reason = %q, want explicit busy-lock BLOCKED", packet.Reason)
	}

	// No loser mutation: durable evidence and authoritative state are
	// byte-identical after the blocked invocation.
	u06AssertEvidenceUnchanged(t, root, before)

	if err := held.Release(); err != nil {
		t.Fatalf("release first-owner lock: %v", err)
	}

	stdout2, stderr2, exit2 := mt11RunCLI(t, bin, root, armedArgs...)
	if exit2 != 0 {
		t.Fatalf("post-release run exit = %d, want 0; stderr: %s", exit2, stderr2)
	}
	packet2 := mt11ParsePacket(t, stdout2)
	if packet2.Status != "READY" {
		t.Fatalf("post-release packet = %s (%s), want READY", packet2.Status, packet2.Reason)
	}
}

// TestU06FailedInitializationReleasesLock verifies the release-on-all-exits
// contract inside one process: a dirty checkout blocks under ownership at the
// cleanliness gate, and the clean retry in the same process succeeds instead
// of reporting BLOCKED. The default Initialize entry also releases ownership
// on its own exit.
func TestU06FailedInitializationReleasesLock(t *testing.T) {
	root, _ := mt11FixtureRepo(t, "ARMED_AUTONOMOUS", true)
	t.Chdir(root)
	cfg := &v3.BootstrapConfig{
		PackageID:         "V3-P001",
		Branch:            "v3-preparation",
		TrustedRepository: "tamzrod/operation_cwal",
		TrustedUpstream:   "origin/v3-preparation",
		TargetTokens:      20000,
		WarningTokens:     16000,
		WriterID:          "U06-WRITER",
		AttemptID:         "U06-ATTEMPT-1",
		SessionID:         "u06-session",
	}

	mt11WriteFile(t, root, "dirty.txt", "uncommitted\n")
	if _, err := v3.InitializeProduction(cfg); err == nil {
		t.Fatal("dirty checkout must block initialization")
	}

	os.Remove(filepath.Join(root, "dirty.txt"))
	result, err := v3.InitializeProduction(cfg)
	if err != nil {
		t.Fatalf("clean retry after failed initialization: %v", err)
	}
	if result.Ownership != nil {
		t.Fatal("default Initialize must release ownership on every exit")
	}
}

// TestU06NestedCwdSingleInitializationUnderOwnership verifies that ownership
// adds no Git work: from a nested cwd the armed CLI still produces exactly one
// consolidated initialization (one fetch, one root read) and READY, and a
// second sequential invocation succeeds because bootstrap released the lock
// when its packet was constructed.
func TestU06NestedCwdSingleInitializationUnderOwnership(t *testing.T) {
	root, _ := mt11FixtureRepo(t, "ARMED_AUTONOMOUS", true)
	bin := mt11BuildCLI(t)
	armedArgs := []string{"-writer-id", "U06-WRITER", "-attempt-id", "U06-ATTEMPT-1", "-session", "u06-session"}

	logPath := mt11InstallWrappers(t)
	nested := filepath.Join(root, "workflow", "v3")
	stdout, stderr, exit := mt11RunCLI(t, bin, nested, armedArgs...)
	if exit != 0 {
		t.Fatalf("nested run exit = %d, want 0; stderr: %s", exit, stderr)
	}
	packet := mt11ParsePacket(t, stdout)
	if packet.Status != "READY" {
		t.Fatalf("nested packet = %s (%s), want READY", packet.Status, packet.Reason)
	}
	mt11AssertSingleInitialization(t, logPath, root)

	// A second sequential invocation on the same fixture succeeds: the first
	// bootstrap released the invocation lock when its packet was constructed.
	if err := os.Truncate(logPath, 0); err != nil {
		t.Fatalf("reset log: %v", err)
	}
	stdout2, stderr2, exit2 := mt11RunCLI(t, bin, root, armedArgs...)
	if exit2 != 0 {
		t.Fatalf("second run exit = %d, want 0; stderr: %s", exit2, stderr2)
	}
	packet2 := mt11ParsePacket(t, stdout2)
	if packet2.Status != "READY" {
		t.Fatalf("second packet = %s (%s), want READY", packet2.Status, packet2.Reason)
	}
	mt11AssertSingleInitialization(t, logPath, root)
}

// u06EvidenceSnapshot hashes the durable evidence surface of a fixture root:
// the authoritative state bytes plus every file under .cwal. A missing store
// is empty evidence.
func u06EvidenceSnapshot(t *testing.T, root string) map[string]string {
	t.Helper()
	snapshot := map[string]string{}
	statePath := filepath.Join(root, "workflow", "v3", "state.md")
	data, err := os.ReadFile(statePath)
	if err != nil {
		t.Fatalf("read state: %v", err)
	}
	snapshot["state"] = fmt.Sprintf("%x", sha256.Sum256(data))
	filepath.WalkDir(filepath.Join(root, ".cwal"), func(path string, d fs.DirEntry, err error) error {
		if err != nil || d.IsDir() {
			return nil
		}
		rel, relErr := filepath.Rel(root, path)
		if relErr != nil {
			return relErr
		}
		data, readErr := os.ReadFile(path)
		if readErr != nil {
			return readErr
		}
		snapshot[rel] = fmt.Sprintf("%x", sha256.Sum256(data))
		return nil
	})
	return snapshot
}

// u06AssertEvidenceUnchanged fails when the durable evidence surface differs
// from the recorded baseline: a blocked invocation must never mutate.
func u06AssertEvidenceUnchanged(t *testing.T, root string, before map[string]string) {
	t.Helper()
	after := u06EvidenceSnapshot(t, root)
	if len(before) != len(after) {
		t.Fatalf("evidence surface changed: before %d entries, after %d entries", len(before), len(after))
	}
	for name, sum := range before {
		if after[name] != sum {
			t.Fatalf("evidence entry %q changed: %s -> %s", name, sum, after[name])
		}
	}
}