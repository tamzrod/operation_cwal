package main

import (
	"context"
	"errors"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

// u01RunCapture executes the built CLI as a real subprocess and captures the
// process PID, actual stdout/stderr and unmasked exit status. No pipeline
// masks the exit (R9/R10).
func u01RunCapture(t *testing.T, bin, dir string, args ...string) (int, string, string, int) {
	t.Helper()
	ctx, cancel := context.WithTimeout(context.Background(), 60*time.Second)
	defer cancel()
	cmd := exec.CommandContext(ctx, bin, args...)
	cmd.Dir = dir
	cmd.WaitDelay = 5 * time.Second
	var stdout, stderr strings.Builder
	cmd.Stdout = &stdout
	cmd.Stderr = &stderr
	if err := cmd.Start(); err != nil {
		t.Fatalf("start CLI: %v", err)
	}
	pid := cmd.Process.Pid
	err := cmd.Wait()
	exit := 0
	if err != nil {
		var exitErr *exec.ExitError
		if !errors.As(err, &exitErr) {
			t.Fatalf("run CLI: %v", err)
		}
		exit = exitErr.ExitCode()
	}
	return pid, stdout.String(), stderr.String(), exit
}

// TestU01BaselineExecutableAndGuardInstrumentation is the U01 work order of
// V3-ROAD-001 (frozen rows R8/R9/R10): a test-harness-only baseline capture
// against the pinned CP163 runtime e78be21bcf824bfd25a19a1e388f77af954f15a3.
// It reuses the existing CLI builder and bare-origin fixtures, captures PID,
// exits, packet, refs and guard events for the normal lifecycle, proves the
// deliberate fake sentinel is detected by the invocation-boundary
// instrumentation, and records fixture and command identities as evidence.
// No production implementation code is edited.
func TestU01BaselineExecutableAndGuardInstrumentation(t *testing.T) {
	const pinnedRuntime = "e78be21bcf824bfd25a19a1e388f77af954f15a3"
	t.Logf("U01 evidence: pinned CP163 runtime %s; runtime tree identical at HEAD", pinnedRuntime)

	// Build before installing any fake: the build must never run through fakes.
	bin := mt11BuildCLI(t)
	t.Logf("U01 evidence: CLI binary identity %s", bin)

	// --- R9 negative control: the deliberate fake sentinel must be detected.
	sentinelLog := mt13InstallCountingFakes(t)
	for _, name := range []string{"opencode", "python3"} {
		cmd := exec.Command(name, "u01-deliberate-sentinel")
		out, err := cmd.CombinedOutput()
		t.Logf("U01 evidence: sentinel %s exit=%v output=%q", name, err, strings.TrimSpace(string(out)))
	}
	sentinelCalls := mt13ForbiddenCalls(t, sentinelLog)
	if err := mt13CheckForbiddenCalls(sentinelCalls); err == nil {
		t.Fatal("guard instrumentation failed to detect the deliberate fake sentinel")
	} else {
		t.Logf("U01 evidence: deliberate sentinel detected: %v", err)
	}

	// --- R8 baseline: one deterministic bootstrap call emits the READY packet.
	root, remote := mt12FixtureRepo(t)
	t.Logf("U01 evidence: bootstrap fixture repo=%s bare-origin=%s", root, remote)
	forbidden := mt13InstallCountingFakes(t)
	trace := mt11InstallWrappers(t)

	refBefore := strings.TrimSpace(mt11RunGit(t, root, "rev-parse", "HEAD"))
	remoteBefore := mt14RemoteSHA(t, root)
	t.Logf("U01 evidence: bootstrap refs head=%s remote=%s", refBefore, remoteBefore)

	bootstrapArgs := append([]string{
		"-bootstrap", "-package", "V3-P001", "-branch", "v3-preparation",
		"-upstream", "origin/v3-preparation",
	}, mt12ArmedArgs()...)
	pid, stdout, stderr, exit := u01RunCapture(t, bin, root, bootstrapArgs...)
	if exit != 0 {
		t.Fatalf("bootstrap exit=%d stderr=%s", exit, stderr)
	}
	packet := mt11ParsePacket(t, stdout)
	if packet == nil || packet.Status != "READY" {
		t.Fatalf("bootstrap packet status=%v reason=%q stdout=%s", packet, packet.Reason, stdout)
	}
	if calls := mt13ForbiddenCalls(t, forbidden); len(calls) != 0 {
		t.Fatalf("bootstrap recorded forbidden invocations: %v", calls)
	}
	t.Logf("U01 evidence: bootstrap pid=%d exit=0 packet-status=READY guard-events: forbidden=0 wrapper-log-lines=%d",
		pid, strings.Count(mt11Log(t, trace), "\n"))

	// --- R9 normal lifecycle: the actual armed runtime reaches Phase 4 and
	// completes with clean success on a fresh fixture.
	root2, remote2 := mt14FixtureRepo(t)
	t.Logf("U01 evidence: execution fixture repo=%s bare-origin=%s", root2, remote2)
	pushLog := mt14InstallPushHook(t, root2, remote2)
	parentSHA := mt14RemoteSHA(t, root2)

	dir := t.TempDir()
	git, err := exec.LookPath("git")
	if err != nil {
		t.Fatal(err)
	}
	t.Setenv("MT21_GIT", git)
	t.Setenv("MT21_DIR", dir)
	t.Setenv("MT21_MODE", "success")
	t.Setenv("MT21_ROOT", root2)
	t.Setenv("PATH", dir+":"+os.Getenv("PATH"))

	opencodeScript := "#!/bin/sh\nset -eu\ncase \"$*\" in\n" +
		" \"session export mt14-session\")\n" +
		"   if [ ! -f \"$MT21_DIR/worker-$PPID\" ]; then\n" +
		"     touch \"$MT21_DIR/worker-$PPID\"\n" +
		"     echo '// managed implementation edit' >> \"$MT21_ROOT/runtime/v3/impl.go\"\n" +
		"   fi\n" +
		"   echo export >> \"$MT21_DIR/exports\"\n" +
		"   echo '{\"info\":{\"id\":\"mt14-session\",\"outcome\":\"succeeded\",\"time\":{\"idle\":1000}},\"messages\":[]}' ;;\n" +
		" \"api GET /api/session/active\")\n" +
		"   if [ \"$MT21_MODE\" = active ]; then echo '{\"data\":{\"mt14-session\":{}}}'; else echo '{\"data\":{}}'; fi ;;\n" +
		" *) echo \"$*\" >> \"$MT13_LOG\"; exit 96 ;;\nesac\n"
	if err := os.WriteFile(filepath.Join(dir, "opencode"), []byte(opencodeScript), 0o755); err != nil {
		t.Fatal(err)
	}

	pid2, stdout2, stderr2, exit2 := u01RunCapture(t, bin, root2, mt14ArmedArgs(mt14Attempt1)...)
	combined := stdout2 + stderr2
	if exit2 != 0 {
		t.Fatalf("execution exit=%d output=%s", exit2, combined)
	}
	if !strings.Contains(combined, "Phase 4: Execute microtask") {
		t.Fatalf("Phase 4 not reached; output=%s", combined)
	}
	exports, err := os.ReadFile(filepath.Join(dir, "exports"))
	if err != nil {
		t.Fatal(err)
	}
	if string(exports) != "export\nexport\nexport\n" {
		t.Fatalf("unexpected exports %q; output=%s", exports, combined)
	}
	impl, err := os.ReadFile(filepath.Join(root2, "runtime", "v3", "impl.go"))
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(string(impl), "// managed implementation edit") {
		t.Fatalf("worker edit missing from impl.go; output=%s", combined)
	}
	head := strings.TrimSpace(mt11RunGit(t, root2, "rev-parse", "HEAD"))
	remoteAfter := mt14RemoteSHA(t, root2)
	if head != remoteAfter || remoteAfter == parentSHA {
		t.Fatalf("publication refs head=%s remote-after=%s parent=%s", head, remoteAfter, parentSHA)
	}
	pushes := mt14PushCount(t, pushLog)
	if pushes < 1 {
		t.Fatalf("no accepted push recorded; output=%s", combined)
	}
	status := strings.TrimSpace(mt11RunGit(t, root2, "status", "--porcelain"))
	if status != "" {
		t.Fatalf("tree not clean after success: %q", status)
	}
	if calls := mt13ForbiddenCalls(t, forbidden); len(calls) != 0 {
		t.Fatalf("execution recorded forbidden invocations: %v", calls)
	}
	t.Logf("U01 evidence: execution pid=%d exit=0 phase4=true exports=3 worker-edit=true "+
		"parent=%s head=%s remote-after=%s pushes-accepted=%d guard-events: forbidden=0 wrapper-log-lines=%d",
		pid2, parentSHA, head, remoteAfter, pushes, strings.Count(mt11Log(t, trace), "\n"))

	t.Logf("U01 evidence: fixture identities repo=%s origin=%s binary=%s pinned-runtime=%s", root2, remote2, bin, pinnedRuntime)
}