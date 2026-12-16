package main

// U02 — external A/B writer-contention tests (V3-ROAD-001, CP163 findings A/B).
// Test harness only: no production implementation edits. Scenario A reproduces
// finding A (S1-02/MT16, MT10): twelve distinct bootstrap writers alternating
// root and nested cwd, synchronized at a common release barrier on the real
// `git rev-parse HEAD`, released together. Scenario B reproduces finding B
// (S1-02/MT21 single execution): two normal invocations with identical armed
// args where the first export is held after creating its worker marker and
// before appending the managed edit. Both tests record the red-baseline
// observation vector; serial same/conflicting identity controls remain green.

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"sync"
	"syscall"
	"testing"
	"time"

	v3 "github.com/tamzrod/operation_cwal/runtime/v3"
)

const (
	u02BarrierWait    = 60 * time.Second
	u02ProcTimeout    = 3 * time.Minute
	u02HoldIterations = 150 // bounded hold inside the held export script (~15s)
	u02PollInterval   = 100 * time.Millisecond
)

// u02RunCLI executes the built CLI with the given directory and args,
// returning combined output and the actual exit status. No pipeline masks it.
func u02RunCLI(t *testing.T, bin, dir string, args ...string) (string, int) {
	t.Helper()
	ctx, cancel := context.WithTimeout(context.Background(), u02ProcTimeout)
	defer cancel()
	cmd := exec.CommandContext(ctx, bin, args...)
	cmd.Dir = dir
	cmd.WaitDelay = 5 * time.Second
	out, err := cmd.CombinedOutput()
	if ctx.Err() != nil {
		t.Fatalf("CLI timed out in %s: %v", dir, ctx.Err())
	}
	if err == nil {
		return string(out), 0
	}
	var exitErr *exec.ExitError
	if errors.As(err, &exitErr) {
		return string(out), exitErr.ExitCode()
	}
	t.Fatalf("run CLI in %s: %v", dir, err)
	return "", -2
}

// u02CountPrefixed counts regular files directly inside dir whose names start
// with prefix ("" when absent).
func u02CountPrefixed(t *testing.T, dir, prefix string) []string {
	t.Helper()
	entries, err := os.ReadDir(dir)
	if err != nil {
		if os.IsNotExist(err) {
			return nil
		}
		t.Fatalf("read %s: %v", dir, err)
	}
	var names []string
	for _, e := range entries {
		if !e.IsDir() && strings.HasPrefix(e.Name(), prefix) {
			names = append(names, e.Name())
		}
	}
	return names
}

// TestU02A_DistinctWriterReleaseBarrierRedBaseline captures finding A on the
// red baseline: twelve distinct writers released together at a common barrier
// must not all be admitted, but the baseline admits more than one. All twelve
// exits and attempt files are recorded as evidence.
func TestU02A_DistinctWriterReleaseBarrierRedBaseline(t *testing.T) {
	bin := mt11BuildCLI(t)
	// Finding A is a race: a synchronized run may occasionally admit exactly
	// one writer. Run bounded synchronized attempts on fresh fixtures until
	// duplicate admission is observed; every vector is recorded as evidence.
	const maxRuns = 5
	for run := 1; run <= maxRuns; run++ {
		duplicate, summary := u02RunScenarioA(t, bin, run)
		if duplicate {
			t.Logf("U02A RED BASELINE recorded on synchronized run %d: %s", run, summary)
			return
		}
		t.Logf("U02A synchronized run %d admitted a single writer; repeating: %s", run, summary)
	}
	t.Fatalf("RED BASELINE inconclusive: no duplicate admission in %d synchronized runs", maxRuns)
}

// u02RunScenarioA executes one synchronized twelve-writer barrier run on a
// fresh fixture and reports whether duplicate admission occurred.
func u02RunScenarioA(t *testing.T, bin string, run int) (bool, string) {
	root, _ := mt14FixtureRepo(t)
	nested := filepath.Join(root, "workflow")

	dir := t.TempDir()
	fifo := filepath.Join(dir, "barrier.fifo")
	if err := syscall.Mkfifo(fifo, 0o644); err != nil {
		t.Fatalf("mkfifo: %v", err)
	}
	realGit, err := exec.LookPath("git")
	if err != nil {
		t.Fatalf("look up git: %v", err)
	}
	binDir := filepath.Join(dir, "bin")
	if err := os.MkdirAll(binDir, 0o755); err != nil {
		t.Fatalf("mkdir bin: %v", err)
	}
	gitScript := fmt.Sprintf(`#!/bin/sh
printf 'git %%s\\n' "$*" >> "%s/gitlog"
if [ "$1" = rev-parse ] && [ "$2" = HEAD ]; then
	out=$(%q "$@")
	status=$?
	printf '%%s\n' "$out"
	touch "%s/reached-$PPID"
	cat "%s" >/dev/null 2>&1 || true
	exit $status
fi
exec %q "$@"
`, dir, realGit, dir, fifo, realGit)
	if err := os.WriteFile(filepath.Join(binDir, "git"), []byte(gitScript), 0o755); err != nil {
		t.Fatalf("write git wrapper: %v", err)
	}

	const writers = 12
	type outcome struct {
		idx, pid, exit int
		stdout         string
		stderr         string
	}
	outcomes := make([]outcome, writers)
	var wg sync.WaitGroup
	for i := 0; i < writers; i++ {
		cwd := root
		if i%2 == 1 {
			cwd = nested
		}
		wg.Add(1)
		go func(i int, cwd string) {
			defer wg.Done()
			ctx, cancel := context.WithTimeout(context.Background(), u02ProcTimeout)
			defer cancel()
			cmd := exec.CommandContext(ctx, bin,
				"-bootstrap", "-package", "V3-P001", "-branch", "v3-preparation",
				"-upstream", "origin/v3-preparation", "-repository", "tamzrod/operation_cwal",
				"-session", mt14Session,
				"-attempt-id", fmt.Sprintf("a%d", i),
				"-writer-id", fmt.Sprintf("w%d", i))
			cmd.Dir = cwd
			cmd.Env = append(os.Environ(), "PATH="+binDir+string(os.PathListSeparator)+os.Getenv("PATH"))
			cmd.WaitDelay = 5 * time.Second
			var stdout, stderr strings.Builder
			cmd.Stdout = &stdout
			cmd.Stderr = &stderr
			err := cmd.Run()
			exit, pid := 0, cmd.Process.Pid
			if err != nil {
				var exitErr *exec.ExitError
				if errors.As(err, &exitErr) {
					exit = exitErr.ExitCode()
				} else {
					t.Errorf("writer a%d: %v", i, err)
					exit = -2
				}
			}
			outcomes[i] = outcome{idx: i, pid: pid, exit: exit, stdout: stdout.String(), stderr: stderr.String()}
		}(i, cwd)
	}

	// Wait until all twelve reached the barrier, then release together.
	deadline := time.Now().Add(u02BarrierWait)
	for {
		if len(u02CountPrefixed(t, dir, "reached-")) >= writers {
			break
		}
		if time.Now().After(deadline) {
			log, _ := os.ReadFile(filepath.Join(dir, "gitlog"))
			t.Fatalf("barrier inconclusive: only %d of %d writers reached rev-parse HEAD within %s; gitlog:\n%s",
				len(u02CountPrefixed(t, dir, "reached-")), writers, u02BarrierWait, log)
		}
		time.Sleep(u02PollInterval)
	}
	reached := u02CountPrefixed(t, dir, "reached-")
	f, err := os.OpenFile(fifo, os.O_WRONLY, 0)
	if err != nil {
		t.Fatalf("open barrier fifo: %v", err)
	}
	f.Close()
	wg.Wait()

	var exits []string
	ready := 0
	for _, o := range outcomes {
		isReady := false
		var packet v3.BootstrapPacket
		if o.exit == 0 && json.Unmarshal([]byte(o.stdout), &packet) == nil {
			isReady = true
			ready++
		}
		exits = append(exits, fmt.Sprintf("%d", o.exit))
		t.Logf("U02A writer a%d pid=%d exit=%d ready=%t cwd=%s", o.idx, o.pid, o.exit, isReady, func() string {
			if o.idx%2 == 1 {
				return "nested"
			}
			return "root"
		}())
	}
	attemptFiles := u02CountPrefixed(t, filepath.Join(root, ".cwal", "attempts"), "")
	t.Logf("U02A exits=[%s] ready=%d attempt_files=%v barrier_reached=%d",
		strings.Join(exits, ","), ready, attemptFiles, len(reached))

	if ready < 1 {
		log, _ := os.ReadFile(filepath.Join(dir, "gitlog"))
		t.Fatalf("RED BASELINE inconclusive: no writer received READY; exits=[%s] stderr[0]=%s gitlog:\n%s",
			strings.Join(exits, ","), outcomes[0].stderr, log)
	}
	// Finding A defect witness: concurrent distinct writers are admitted more
	// than once on the red baseline (audit observed three files in one run).
	summary := fmt.Sprintf("run=%d exits=[%s] ready=%d attempt_files=%v barrier_reached=%d",
		run, strings.Join(exits, ","), ready, attemptFiles, len(reached))
	return len(attemptFiles) >= 2, summary
}

// TestU02A_SerialSameAndConflictingIdentityControls keeps the serial controls
// green: a matching identity resumes idempotently, and a conflicting writer
// for the same attempt is rejected without mutation.
func TestU02A_SerialSameAndConflictingIdentityControls(t *testing.T) {
	bin := mt11BuildCLI(t)
	root, _ := mt14FixtureRepo(t)
	args := func(attemptID, writerID string) []string {
		return []string{
			"-bootstrap", "-package", "V3-P001", "-branch", "v3-preparation",
			"-upstream", "origin/v3-preparation", "-repository", "tamzrod/operation_cwal",
			"-session", mt14Session,
			"-attempt-id", attemptID, "-writer-id", writerID}
	}

	out, exit := u02RunCLI(t, bin, root, args("aS", "wS")...)
	if exit != 0 {
		t.Fatalf("first registration must succeed, exit=%d out=%s", exit, out)
	}
	var packet v3.BootstrapPacket
	if err := json.Unmarshal([]byte(out), &packet); err != nil {
		t.Fatalf("decode READY packet: %v (out=%s)", err, out)
	}

	out, exit = u02RunCLI(t, bin, root, args("aS", "wS")...)
	if exit != 0 {
		t.Fatalf("same-identity serial resume must remain valid, exit=%d out=%s", exit, out)
	}

	before := u02CountPrefixed(t, filepath.Join(root, ".cwal", "attempts"), "")
	out, exit = u02RunCLI(t, bin, root, args("aS", "wX")...)
	if exit == 0 || !strings.Contains(out, "conflicting identity") {
		t.Fatalf("conflicting writer for same attempt must be rejected, exit=%d out=%s", exit, out)
	}
	after := u02CountPrefixed(t, filepath.Join(root, ".cwal", "attempts"), "")
	if len(after) != len(before) {
		t.Fatalf("rejected conflicting identity mutated attempt records: before=%v after=%v", before, after)
	}
	t.Logf("U02A serial controls green: same-identity resume exit 0; conflicting writer rejected without mutation")
}

// TestU02BHeldFirstExportDuplicateExecutionRedBaseline captures finding B on
// the red baseline: two normal invocations with identical armed args, where
// the first export is held after creating its worker marker and before the
// managed edit. Both previously entered Phase 4 and produced duplicate edits.
func TestU02BHeldFirstExportDuplicateExecutionRedBaseline(t *testing.T) {
	bin := mt11BuildCLI(t)
	root, _ := mt14FixtureRepo(t)
	dir := t.TempDir()

	script := fmt.Sprintf(`#!/bin/sh
set -eu
case "$*" in
 "session export %s")
   if [ ! -f "$U02B_DIR/worker-$PPID" ]; then
     touch "$U02B_DIR/worker-$PPID"
     i=0
     while [ "$i" -lt %d ]; do
       n=$(ls "$U02B_DIR"/worker-* 2>/dev/null | wc -l)
       if [ "$n" -ge 2 ]; then break; fi
       sleep 0.1
       i=$((i+1))
     done
     echo '// managed implementation edit' >> "$U02B_ROOT/runtime/v3/impl.go"
   fi
   echo export >> "$U02B_DIR/exports"
   echo '{"info":{"id":"%s","outcome":"succeeded","time":{"idle":1000}},"messages":[]}' ;;
 "api GET /api/session/active")
   echo '{"data":{}}' ;;
 *) echo "$*" >> "$U02B_DIR/forbidden"; exit 96 ;;
esac
`, mt14Session, u02HoldIterations, mt14Session)
	if err := os.WriteFile(filepath.Join(dir, "opencode"), []byte(script), 0o755); err != nil {
		t.Fatalf("write opencode fake: %v", err)
	}

	type runResult struct {
		exit int
		out  string
	}
	start := func() (*exec.Cmd, *strings.Builder, chan runResult) {
		cmd := exec.Command(bin, mt14ArmedArgs(mt14Attempt1)...)
		cmd.Dir = root
		cmd.WaitDelay = 5 * time.Second
		cmd.Env = append(os.Environ(),
			"PATH="+dir+string(os.PathListSeparator)+os.Getenv("PATH"),
			"U02B_DIR="+dir, "U02B_ROOT="+root)
		var out strings.Builder
		cmd.Stdout = &out
		cmd.Stderr = &out
		done := make(chan runResult, 1)
		if err := cmd.Start(); err != nil {
			t.Fatalf("start invocation: %v", err)
		}
		go func() {
			err := cmd.Wait()
			exit := 0
			if err != nil {
				var exitErr *exec.ExitError
				if errors.As(err, &exitErr) {
					exit = exitErr.ExitCode()
				} else {
					t.Errorf("wait invocation: %v", err)
					exit = -2
				}
			}
			done <- runResult{exit: exit, out: out.String()}
		}()
		return cmd, &out, done
	}

	waitFor := func(desc string, cond func() bool) {
		t.Helper()
		deadline := time.Now().Add(u02BarrierWait)
		for !cond() {
			if time.Now().After(deadline) {
				t.Fatalf("inconclusive: %s did not occur within %s", desc, u02BarrierWait)
			}
			time.Sleep(u02PollInterval)
		}
	}

	firstCmd, _, firstDone := start()
	waitFor("first worker marker", func() bool { return len(u02CountPrefixed(t, dir, "worker-")) >= 1 })
	t.Logf("U02B first invocation pid=%d reached held export; starting identical second invocation", firstCmd.Process.Pid)

	secondCmd, _, secondDone := start()
	waitFor("second worker marker or bounded hold release", func() bool {
		return len(u02CountPrefixed(t, dir, "worker-")) >= 2
	})

	first := <-firstDone
	second := <-secondDone
	t.Logf("U02B exits: first(pid=%d)=%d second(pid=%d)=%d",
		firstCmd.Process.Pid, first.exit, secondCmd.Process.Pid, second.exit)

	markerNames := u02CountPrefixed(t, dir, "worker-")
	impl, err := os.ReadFile(filepath.Join(root, "runtime", "v3", "impl.go"))
	if err != nil {
		t.Fatalf("read impl.go: %v", err)
	}
	edits := strings.Count(string(impl), "// managed implementation edit")
	forbidden := u02CountPrefixed(t, dir, "forbidden")
	hasForbidden := len(forbidden) > 0

	t.Logf("U02B worker markers=%v managed edits=%d phase4 first=%t second=%t zero_forbidden_calls=%t",
		markerNames, edits,
		strings.Contains(first.out, "Phase 4: Execute microtask"),
		strings.Contains(second.out, "Phase 4: Execute microtask"),
		!hasForbidden)

	if len(markerNames) != 2 {
		t.Fatalf("RED BASELINE inconclusive: expected two worker markers (finding B), got %v", markerNames)
	}
	if !strings.Contains(first.out, "Phase 4: Execute microtask") ||
		!strings.Contains(second.out, "Phase 4: Execute microtask") {
		t.Fatalf("RED BASELINE: both invocations must reach Phase 4; first=%d second=%d", first.exit, second.exit)
	}
	if edits < 2 {
		t.Fatalf("RED BASELINE: expected duplicate managed edits (finding B), got %d", edits)
	}
	t.Logf("U02B RED BASELINE recorded: two worker markers and %d managed edits from identical invocations", edits)
}
