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
	"time"
)

// U05 controls the local OS ownership and replacement primitives in
// os_ownership.go: stable common-directory handle, nonblocking contention,
// unique temporary sibling, flush and atomic replace. No controller rewiring.

const u05LockName = "writer.lock"

func TestU05_TwoIndependentProcessesContendKillHolderAndReacquire(t *testing.T) {
	dir := t.TempDir()

	// Holder process acquires the coordination lock and blocks until killed.
	holder := u05SpawnHelper(t, dir, "hold")
	u05WaitForFile(t, filepath.Join(dir, "holder.ready"))

	// A distinct independent process contends: nonblocking acquisition must
	// report BLOCKED instead of waiting or taking over.
	blocked := u05RunHelper(t, dir, "try")
	if blocked.exitCode != 2 || blocked.ok {
		t.Fatalf("contender must be blocked while holder is alive, got exit=%d ok=%t err=%q",
			blocked.exitCode, blocked.ok, blocked.err)
	}
	if !strings.Contains(blocked.err, "BLOCKED") {
		t.Fatalf("contention must report BLOCKED explicitly, got %q", blocked.err)
	}

	// Kill the holder. The kernel releases the flock on process death; no
	// stale PID or timeout takeover is involved.
	if err := holder.Process.Kill(); err != nil {
		t.Fatalf("failed to kill holder: %v", err)
	}
	waitErr := holder.Wait()
	if waitErr == nil || !strings.Contains(waitErr.Error(), "killed") {
		t.Fatalf("holder must die by signal, got err=%v", waitErr)
	}

	// A fresh independent process reacquires the released lock.
	reacquired := u05RunHelper(t, dir, "try")
	if reacquired.exitCode != 0 || !reacquired.ok {
		t.Fatalf("fresh process must reacquire after holder death, got exit=%d ok=%t err=%q",
			reacquired.exitCode, reacquired.ok, reacquired.err)
	}

	// The lock file itself was never unlinked or replaced by the primitive.
	if _, err := os.Stat(filepath.Join(dir, u05LockName)); err != nil {
		t.Fatalf("coordination lock file must persist: %v", err)
	}
}

func TestU05_FailedReplacementPreservesLastValidRecord(t *testing.T) {
	dir := t.TempDir()
	h, err := OpenCommonDirHandle(dir)
	if err != nil {
		t.Fatalf("failed to open coordination directory: %v", err)
	}
	defer h.Close()

	target := filepath.Join(dir, "record.json")
	const valid = `{"phase":"PUBLISHED","remote_sha":"abc"}` + "\n"
	if err := os.WriteFile(target, []byte(valid), 0o644); err != nil {
		t.Fatalf("failed to seed valid record: %v", err)
	}

	p, err := PrepareReplacement(h, "record.json", []byte(`{"phase":"PENDING"}`+"\n"))
	if err != nil {
		t.Fatalf("failed to prepare replacement: %v", err)
	}

	// The prepared content lives in a unique temporary sibling; the target is
	// untouched before commit.
	tmpEntries := u05TempSiblings(t, dir, "record.json")
	if len(tmpEntries) != 1 {
		t.Fatalf("expected exactly one temporary sibling before commit, got %v", tmpEntries)
	}
	before, err := os.ReadFile(target)
	if err != nil || string(before) != valid {
		t.Fatalf("target must be untouched before commit: %q err=%v", before, err)
	}

	// Controlled persistence fault: the directory becomes non-writable so the
	// atomic rename fails. The last valid record must survive.
	if err := os.Chmod(dir, 0o555); err != nil {
		t.Fatalf("failed to inject replacement fault: %v", err)
	}
	commitErr := p.Commit()
	os.Chmod(dir, 0o755)
	if commitErr == nil {
		t.Fatal("commit must fail when the directory is non-writable")
	}

	after, err := os.ReadFile(target)
	if err != nil || string(after) != valid {
		t.Fatalf("failed replacement must preserve the last valid record: %q err=%v", after, err)
	}

	// The file descriptor is closed on the error path.
	if p.file != nil {
		t.Fatal("replacement file descriptor must be closed after failed commit")
	}

	// Abort removes the temporary sibling and never touches the target.
	if err := p.Abort(); err != nil {
		t.Fatalf("abort after failed commit must succeed: %v", err)
	}
	if entries := u05TempSiblings(t, dir, "record.json"); len(entries) != 0 {
		t.Fatalf("abort must remove the temporary sibling, got %v", entries)
	}
	final, err := os.ReadFile(target)
	if err != nil || string(final) != valid {
		t.Fatalf("abort must not touch the target record: %q err=%v", final, err)
	}

	// A second replacement commits cleanly over the preserved record.
	p2, err := PrepareReplacement(h, "record.json", []byte(`{"phase":"COMMITTED"}`+"\n"))
	if err != nil {
		t.Fatalf("failed to prepare second replacement: %v", err)
	}
	if err := p2.Commit(); err != nil {
		t.Fatalf("second replacement must commit: %v", err)
	}
	final, err = os.ReadFile(target)
	if err != nil || string(final) != `{"phase":"COMMITTED"}`+"\n" {
		t.Fatalf("committed replacement must land atomically: %q err=%v", final, err)
	}
}

func TestU05_UniqueTemporarySiblingsUnderConcurrentPreparation(t *testing.T) {
	dir := t.TempDir()
	h, err := OpenCommonDirHandle(dir)
	if err != nil {
		t.Fatalf("failed to open coordination directory: %v", err)
	}
	defer h.Close()

	// Finding E regression guard: concurrent replacers must never share a
	// fixed temporary filename.
	const n = 8
	prepared := make([]*PendingReplacement, 0, n)
	names := make(map[string]bool, n)
	for i := 0; i < n; i++ {
		p, err := PrepareReplacement(h, "record.json", []byte(fmt.Sprintf(`{"n":%d}`+"\n", i)))
		if err != nil {
			t.Fatalf("prepare %d failed: %v", i, err)
		}
		prepared = append(prepared, p)
		names[filepath.Base(p.tmpPath)] = true
	}
	if len(names) != n {
		t.Fatalf("temporary siblings must be unique per replacer, got %d distinct names for %d", len(names), n)
	}
	for _, p := range prepared {
		if err := p.Abort(); err != nil {
			t.Fatalf("abort failed: %v", err)
		}
	}
}

func TestU05_CloseHandlesOnError(t *testing.T) {
	dir := t.TempDir()

	// Failed open leaks no descriptor.
	before := u05OpenFDCount(t)
	if _, err := OpenCommonDirHandle(filepath.Join(dir, "missing")); err == nil {
		t.Fatal("opening a missing directory must fail")
	}
	if after := u05OpenFDCount(t); after != before {
		t.Fatalf("failed open must not leak descriptors: before=%d after=%d", before, after)
	}

	h, err := OpenCommonDirHandle(dir)
	if err != nil {
		t.Fatalf("failed to open coordination directory: %v", err)
	}

	// Busy lock: a second acquisition in the same process is BLOCKED and its
	// descriptor is closed; the held lock still releases cleanly afterwards.
	lock, err := AcquireCoordinationLock(h, u05LockName)
	if err != nil {
		t.Fatalf("first acquisition must succeed: %v", err)
	}
	before = u05OpenFDCount(t)
	_, err = AcquireCoordinationLock(h, u05LockName)
	if err == nil || !strings.Contains(err.Error(), "BLOCKED") {
		t.Fatalf("second acquisition must report BLOCKED, got %v", err)
	}
	if after := u05OpenFDCount(t); after != before {
		t.Fatalf("blocked acquisition must close its descriptor: before=%d after=%d", before, after)
	}
	if err := lock.Release(); err != nil {
		t.Fatalf("release of held lock must succeed: %v", err)
	}
	if err := lock.Release(); err == nil {
		t.Fatal("releasing an unheld lock must fail")
	}

	// Invalid replacement names fail closed without leaving siblings.
	if _, err := PrepareReplacement(h, "  ", []byte("x")); err == nil {
		t.Fatal("empty replacement name must fail")
	}
	if entries := u05TempSiblings(t, dir, ""); len(entries) != 0 {
		t.Fatalf("failed preparation must leave no temporary sibling, got %v", entries)
	}

	// Stable handle: canonical path resolved once and stable; close is exact.
	if h.Path() != dir {
		t.Fatalf("handle path must be the canonical directory: %q vs %q", h.Path(), dir)
	}
	if err := h.Close(); err != nil {
		t.Fatalf("close must succeed: %v", err)
	}
	if err := h.Close(); err == nil {
		t.Fatal("double close must fail")
	}
	if _, err := AcquireCoordinationLock(h, u05LockName); err == nil {
		t.Fatal("acquisition through a closed handle must fail")
	}
}

// --- helper process plumbing (same os.Args[0] pattern as MT16) ---

type u05HelperResult struct {
	exitCode int
	ok       bool
	err      string
}

func TestU05LockHelperProcess(t *testing.T) {
	if os.Getenv("U05_LOCK_HELPER") != "1" {
		t.Skip("not a helper process")
	}
	dir := os.Getenv("U05_LOCK_DIR")
	h, err := OpenCommonDirHandle(dir)
	if err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(3)
	}
	switch os.Getenv("U05_LOCK_MODE") {
	case "hold":
		// The lock is intentionally held until the process is killed; the
		// kernel releases it on process death.
		if _, err := AcquireCoordinationLock(h, u05LockName); err != nil {
			fmt.Fprintln(os.Stderr, err)
			os.Exit(4)
		}
		if err := os.WriteFile(filepath.Join(dir, "holder.ready"), []byte("ready"), 0o644); err != nil {
			fmt.Fprintln(os.Stderr, err)
			os.Exit(5)
		}
		// Block until killed; the kernel releases the flock on process death.
		<-time.After(15 * time.Second)
		os.Exit(6) // not killed in time: test failure signal
	case "try":
		lock, err := AcquireCoordinationLock(h, u05LockName)
		if err != nil {
			out, _ := json.Marshal(map[string]any{"ok": false, "err": err.Error()})
			fmt.Println(string(out))
			os.Exit(2)
		}
		lock.Release()
		h.Close()
		out, _ := json.Marshal(map[string]any{"ok": true})
		fmt.Println(string(out))
		os.Exit(0)
	default:
		fmt.Fprintln(os.Stderr, "unknown helper mode")
		os.Exit(7)
	}
}

func u05SpawnHelper(t *testing.T, dir, mode string) *exec.Cmd {
	t.Helper()
	cmd := exec.Command(os.Args[0], "-test.run=TestU05LockHelperProcess", "--")
	cmd.Dir = dir
	cmd.Env = append(os.Environ(),
		"U05_LOCK_HELPER=1",
		"U05_LOCK_DIR="+dir,
		"U05_LOCK_MODE="+mode,
	)
	if err := cmd.Start(); err != nil {
		t.Fatalf("failed to start helper: %v", err)
	}
	return cmd
}

func u05RunHelper(t *testing.T, dir, mode string) u05HelperResult {
	t.Helper()
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	cmd := exec.CommandContext(ctx, os.Args[0], "-test.run=TestU05LockHelperProcess", "--")
	cmd.Dir = dir
	cmd.Env = append(os.Environ(),
		"U05_LOCK_HELPER=1",
		"U05_LOCK_DIR="+dir,
		"U05_LOCK_MODE="+mode,
	)
	out, err := cmd.CombinedOutput()
	result := u05HelperResult{exitCode: 0}
	if exitErr, ok := err.(*exec.ExitError); ok {
		result.exitCode = exitErr.ExitCode()
	} else if err != nil {
		t.Fatalf("helper failed to run: %v (output %s)", err, out)
	}
	lines := strings.Split(string(out), "\n")
	for i := len(lines) - 1; i >= 0; i-- {
		line := strings.TrimSpace(lines[i])
		if strings.HasPrefix(line, "{") && strings.HasSuffix(line, "}") {
			var payload struct {
				OK  bool   `json:"ok"`
				Err string `json:"err"`
			}
			if jsonErr := json.Unmarshal([]byte(line), &payload); jsonErr == nil {
				result.ok = payload.OK
				result.err = payload.Err
				return result
			}
		}
	}
	t.Fatalf("helper did not return JSON (mode=%s): %s", mode, out)
	return result
}

func u05WaitForFile(t *testing.T, path string) {
	t.Helper()
	deadline := time.Now().Add(10 * time.Second)
	for time.Now().Before(deadline) {
		if _, err := os.Stat(path); err == nil {
			return
		}
		time.Sleep(20 * time.Millisecond)
	}
	t.Fatalf("timed out waiting for %s", path)
}

func u05TempSiblings(t *testing.T, dir, prefix string) []string {
	t.Helper()
	entries, err := os.ReadDir(dir)
	if err != nil {
		t.Fatalf("failed to read directory: %v", err)
	}
	var names []string
	for _, e := range entries {
		if strings.Contains(e.Name(), ".tmp-") && (prefix == "" || strings.HasPrefix(e.Name(), prefix)) {
			names = append(names, e.Name())
		}
	}
	return names
}

func u05OpenFDCount(t *testing.T) int {
	t.Helper()
	entries, err := os.ReadDir("/proc/self/fd")
	if err != nil {
		t.Skipf("descriptor accounting unavailable: %v", err)
	}
	return len(entries)
}