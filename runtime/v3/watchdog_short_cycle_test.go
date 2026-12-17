package v3

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"testing"
	"time"
)

// countCommandCalls counts how many times a command was executed by the fake runner.
func countCommandCalls(runner *FakeCommandRunner, command string) int {
	count := 0
	for _, executed := range runner.GetCommands() {
		if executed == command {
			count++
		}
	}
	return count
}

// shortCycleTestWatchdog builds a watchdog backed by a fake command runner.
func shortCycleTestWatchdog() (*Watchdog, *FakeCommandRunner) {
	controller := NewController("test-package")
	adapter := NewOpenCodeAdapter(controller)
	runner := NewFakeCommandRunner()
	adapter.SetCommandRunner(runner)
	return NewWatchdog(controller, adapter), runner
}

// shortCycleExport marshals a session export for fake runner output.
func shortCycleExport(t *testing.T, sessionID string, messages []Message) string {
	t.Helper()
	export := SessionExport{Info: SessionInfo{ID: sessionID}, Messages: messages}
	data, err := json.Marshal(export)
	if err != nil {
		t.Fatalf("failed to marshal export: %v", err)
	}
	return string(data)
}

// shortCycleMessages renders one assistant message per completed tool part.
func shortCycleMessages(parts ...string) []Message {
	messages := make([]Message, 0, len(parts))
	for i, part := range parts {
		messages = append(messages, Message{
			ID:      fmt.Sprintf("msg_%d", i),
			Type:    "assistant",
			Time:    MessageTime{Created: int64(1000 + i)},
			Content: json.RawMessage(fmt.Sprintf(`[%s]`, part)),
		})
	}
	return messages
}

// TestShortCycleABABThroughProductionPath reproduces the LD01 defect: a managed
// worker alternating two identical completed tool calls (A,B,A,B) with no
// semantic progress must be detected as a loop. Before the correction this
// slips through every detector: exact-cycle and normalized-repetition only see
// consecutive repeats, the ten-command cycle requires 20+ events, and each
// iteration ingests new completed events so the no-progress detector never
// fires either.
func TestShortCycleABABThroughProductionPath(t *testing.T) {
	sessionID := "ses_short_cycle_abab"
	watchdog, runner := shortCycleTestWatchdog()
	command := fmt.Sprintf("opencode session export %s", sessionID)

	a := completedToolPart("call_a1", "read", `{"path":"a.go"}`, "content-a")
	b := completedToolPart("call_b1", "glob", `{"pattern":"*.go"}`, "a.go, b.go")
	// Second repetition with distinct call IDs but identical name/input/output.
	a2 := completedToolPart("call_a2", "read", `{"path":"a.go"}`, "content-a")
	b2 := completedToolPart("call_b2", "glob", `{"pattern":"*.go"}`, "a.go, b.go")

	runner.AddCommandOutput(command, shortCycleExport(t, sessionID, shortCycleMessages(a, b, a2, b2)))

	err := watchdog.MonitorSession(context.Background(), sessionID)
	var loopErr *LoopDetectionError
	if !errors.As(err, &loopErr) {
		t.Fatalf("expected LoopDetectionError from ABAB short cycle, got %v", err)
	}
	if loopErr.Detection != "short_cycle" {
		t.Fatalf("expected short_cycle detection, got %q", loopErr.Detection)
	}
}

// TestShortCycleABCABCThroughProductionPath proves a three-command cycle
// (A,B,C,A,B,C) with identical results is detected through the production path.
func TestShortCycleABCABCThroughProductionPath(t *testing.T) {
	sessionID := "ses_short_cycle_abcabc"
	watchdog, runner := shortCycleTestWatchdog()
	command := fmt.Sprintf("opencode session export %s", sessionID)

	a := completedToolPart("call_a1", "read", `{"path":"a.go"}`, "content-a")
	b := completedToolPart("call_b1", "glob", `{"pattern":"*.go"}`, "a.go, b.go")
	c := completedToolPart("call_c1", "grep", `{"pattern":"TODO"}`, "todo here")
	a2 := completedToolPart("call_a2", "read", `{"path":"a.go"}`, "content-a")
	b2 := completedToolPart("call_b2", "glob", `{"pattern":"*.go"}`, "a.go, b.go")
	c2 := completedToolPart("call_c2", "grep", `{"pattern":"TODO"}`, "todo here")

	runner.AddCommandOutput(command, shortCycleExport(t, sessionID, shortCycleMessages(a, b, c, a2, b2, c2)))

	err := watchdog.MonitorSession(context.Background(), sessionID)
	var loopErr *LoopDetectionError
	if !errors.As(err, &loopErr) {
		t.Fatalf("expected LoopDetectionError from ABCABC short cycle, got %v", err)
	}
	if loopErr.Detection != "short_cycle" {
		t.Fatalf("expected short_cycle detection, got %q", loopErr.Detection)
	}
}

// shortCycleRecord builds a command record for unit-level detector tests.
func shortCycleRecord(name, input, output string) CommandRecord {
	return CommandRecord{
		Name:       name,
		Input:      map[string]interface{}{"path": input},
		Output:     output,
		IsReadOnly: true,
	}
}

// TestDetectShortCycleUnitControls exercises the detector directly across the
// required control matrix.
func TestDetectShortCycleUnitControls(t *testing.T) {
	t.Run("ABABDetected", func(t *testing.T) {
		cd := NewCycleDetector(100)
		for _, rec := range []CommandRecord{
			shortCycleRecord("read", "a.go", "content-a"),
			shortCycleRecord("glob", "*.go", "a.go, b.go"),
			shortCycleRecord("read", "a.go", "content-a"),
			shortCycleRecord("glob", "*.go", "a.go, b.go"),
		} {
			cd.RecordCommand(rec)
		}
		detected, cycle := cd.DetectShortCycle()
		if !detected {
			t.Fatal("expected ABAB short cycle to be detected")
		}
		if len(cycle) != 4 {
			t.Fatalf("expected 4-command evidence cycle, got %d", len(cycle))
		}
	})

	t.Run("ABCABCDetected", func(t *testing.T) {
		cd := NewCycleDetector(100)
		for _, rec := range []CommandRecord{
			shortCycleRecord("read", "a.go", "content-a"),
			shortCycleRecord("glob", "*.go", "listing"),
			shortCycleRecord("grep", "TODO", "todo here"),
			shortCycleRecord("read", "a.go", "content-a"),
			shortCycleRecord("glob", "*.go", "listing"),
			shortCycleRecord("grep", "TODO", "todo here"),
		} {
			cd.RecordCommand(rec)
		}
		if detected, _ := cd.DetectShortCycle(); !detected {
			t.Fatal("expected ABCABC short cycle to be detected")
		}
	})

	t.Run("SingleRepetitionNotDetected", func(t *testing.T) {
		cd := NewCycleDetector(100)
		cd.RecordCommand(shortCycleRecord("read", "a.go", "content-a"))
		cd.RecordCommand(shortCycleRecord("glob", "*.go", "listing"))
		if detected, _ := cd.DetectShortCycle(); detected {
			t.Fatal("one pass of a cycle must not be detected as a loop")
		}
	})

	t.Run("NoisyTimestampsStillDetected", func(t *testing.T) {
		cd := NewCycleDetector(100)
		base := time.Now()
		for i, rec := range []CommandRecord{
			shortCycleRecord("read", "a.go", "content-a"),
			shortCycleRecord("glob", "*.go", "listing"),
			shortCycleRecord("read", "a.go", "content-a"),
			shortCycleRecord("glob", "*.go", "listing"),
		} {
			rec.Timestamp = base.Add(time.Duration(i) * time.Hour)
			cd.RecordCommand(rec)
		}
		if detected, _ := cd.DetectShortCycle(); !detected {
			t.Fatal("noisy record timestamps must not defeat short-cycle detection")
		}
	})

	t.Run("ChangingOutputPollingNotDetected", func(t *testing.T) {
		cd := NewCycleDetector(100)
		for i := 0; i < 4; i++ {
			rec := shortCycleRecord("shell", "git status", fmt.Sprintf("status-%d", i))
			cd.RecordCommand(rec)
		}
		if detected, _ := cd.DetectShortCycle(); detected {
			t.Fatal("legitimate polling with changing results must not be flagged")
		}
	})

	t.Run("ProductiveNonCyclicWorkNotDetected", func(t *testing.T) {
		cd := NewCycleDetector(100)
		for _, rec := range []CommandRecord{
			shortCycleRecord("read", "file1.go", "content-1"),
			shortCycleRecord("read", "file2.go", "content-2"),
			shortCycleRecord("read", "file3.go", "content-3"),
			shortCycleRecord("read", "file1.go", "content-1"),
		} {
			cd.RecordCommand(rec)
		}
		// Advancing work over distinct inputs never completes a repeated
		// cycle: no two consecutive equal-length halves match.
		if detected, _ := cd.DetectShortCycle(); detected {
			t.Fatal("productive non-cyclic work must not be flagged")
		}
	})

	t.Run("AlternatingDifferentInputsIsACycle", func(t *testing.T) {
		cd := NewCycleDetector(100)
		for _, rec := range []CommandRecord{
			shortCycleRecord("read", "file1.go", "content-1"),
			shortCycleRecord("read", "file2.go", "content-2"),
			shortCycleRecord("read", "file1.go", "content-1"),
			shortCycleRecord("read", "file2.go", "content-2"),
		} {
			cd.RecordCommand(rec)
		}
		// Per the work order, ABAB repetition with identical results is a
		// short cycle even when the two positions differ: re-reading the same
		// inputs with unchanged outputs is not semantic progress.
		if detected, _ := cd.DetectShortCycle(); !detected {
			t.Fatal("ABAB alternation with identical results must be detected")
		}
	})

	t.Run("ProgressResetsDetection", func(t *testing.T) {
		cd := NewCycleDetector(100)
		for _, rec := range []CommandRecord{
			shortCycleRecord("read", "a.go", "content-a"),
			shortCycleRecord("glob", "*.go", "listing"),
			shortCycleRecord("read", "a.go", "content-a"),
			shortCycleRecord("glob", "*.go", "listing"),
			shortCycleRecord("write", "c.go", "done"), // novel evidence breaks the cycle
		} {
			cd.RecordCommand(rec)
		}
		if detected, _ := cd.DetectShortCycle(); detected {
			t.Fatal("novel intervening evidence must reset short-cycle detection")
		}
	})

	t.Run("DetectionDoesNotCorruptHistory", func(t *testing.T) {
		cd := NewCycleDetector(100)
		for _, rec := range []CommandRecord{
			shortCycleRecord("read", "a.go", "content-a"),
			shortCycleRecord("glob", "*.go", "listing"),
			shortCycleRecord("read", "a.go", "content-a"),
			shortCycleRecord("glob", "*.go", "listing"),
		} {
			cd.RecordCommand(rec)
		}
		if detected, _ := cd.DetectShortCycle(); !detected {
			t.Fatal("expected detection")
		}
		// History must be unchanged after detection returns evidence.
		if len(cd.history) != 4 {
			t.Fatalf("history length changed: %d", len(cd.history))
		}
		if cd.history[0].Output != "content-a" || cd.history[2].Output != "content-a" {
			t.Fatal("history entries were corrupted by evidence construction")
		}
	})
}

// TestShortCycleDuplicateExportNotDoubleCounted proves a repeated identical
// export (stale/duplicate telemetry) is deduplicated and never counted as new
// completed tool calls, so it cannot fabricate a second cycle repetition.
func TestShortCycleDuplicateExportNotDoubleCounted(t *testing.T) {
	sessionID := "ses_short_cycle_dup"
	watchdog, runner := shortCycleTestWatchdog()
	command := fmt.Sprintf("opencode session export %s", sessionID)

	a := completedToolPart("call_a1", "read", `{"path":"a.go"}`, "content-a")
	b := completedToolPart("call_b1", "glob", `{"pattern":"*.go"}`, "a.go, b.go")
	exportJSON := shortCycleExport(t, sessionID, shortCycleMessages(a, b))

	// Same export served twice: deduplication must keep history at 2 events.
	runner.AddCommandOutput(command, exportJSON)
	runner.AddCommandOutput(command, exportJSON)

	if err := watchdog.MonitorSession(context.Background(), sessionID); err != nil {
		t.Fatalf("first poll should not fail: %v", err)
	}
	if err := watchdog.MonitorSession(context.Background(), sessionID); err != nil {
		t.Fatalf("duplicate poll should not fail: %v", err)
	}
	if len(watchdog.cycleDetector.history) != 2 {
		t.Fatalf("duplicate export must not double-count, got %d events", len(watchdog.cycleDetector.history))
	}
}

// TestShortCycleManagedSessionInterruptedOnce proves the full escape contract
// for a short-cycle detection on an owned managed session: exactly one typed
// diagnostic, verified native interrupt with acknowledgement and authoritative
// inactive confirmation, and an INTERRUPTED outcome that is never success.
func TestShortCycleManagedSessionInterruptedOnce(t *testing.T) {
	controller := NewController("test-package")
	adapter := NewOpenCodeAdapter(controller)
	watchdog := NewWatchdog(controller, adapter)
	fakeRunner := NewFakeCommandRunner()
	adapter.SetCommandRunner(fakeRunner)

	testSessionID := "short-cycle-interrupt-session"
	adapter.AddManagedSession(testSessionID)

	a := completedToolPart("call_a1", "read", `{"path":"a.go"}`, "content-a")
	b := completedToolPart("call_b1", "glob", `{"pattern":"*.go"}`, "a.go, b.go")
	a2 := completedToolPart("call_a2", "read", `{"path":"a.go"}`, "content-a")
	b2 := completedToolPart("call_b2", "glob", `{"pattern":"*.go"}`, "a.go, b.go")

	exportCmd := fmt.Sprintf("opencode session export %s", testSessionID)
	fakeRunner.AddCommandOutput(exportCmd, shortCycleExport(t, testSessionID, shortCycleMessages(a, b, a2, b2)))

	interruptCmd := fmt.Sprintf("opencode api POST /api/session/%s/interrupt", testSessionID)
	fakeRunner.AddCommandOutput(interruptCmd, `{"interrupted":true}`)
	activeSessionsCmd := "opencode api GET /api/session/active"
	fakeRunner.AddCommandOutput(activeSessionsCmd, `{"data":{}}`)

	watchdog.SetPollInterval(10 * time.Millisecond)

	result, err := watchdog.MonitorSessionWithInterruption(context.Background(), testSessionID)
	if err != nil {
		t.Fatalf("expected successful detection and interruption, got: %v", err)
	}
	if result == nil {
		t.Fatal("expected non-nil result")
	}
	if !result.IsInterrupted() {
		t.Fatalf("expected INTERRUPTED outcome, got %s", result.Outcome)
	}
	if result.IsSuccessful() {
		t.Fatal("interruption must never be treated as task success")
	}

	// Exactly one interrupt request was issued (no repeated diagnostic loop).
	interruptCalls := countCommandCalls(fakeRunner, interruptCmd)
	if interruptCalls != 1 {
		t.Fatalf("expected exactly 1 interrupt call, got %d", interruptCalls)
	}
}

// TestShortCycleUnmanagedSessionRefusesInterrupt proves interruption is refused
// for sessions that are not registered as managed: no interrupt is attempted.
func TestShortCycleUnmanagedSessionRefusesInterrupt(t *testing.T) {
	controller := NewController("test-package")
	adapter := NewOpenCodeAdapter(controller)
	watchdog := NewWatchdog(controller, adapter)
	fakeRunner := NewFakeCommandRunner()
	adapter.SetCommandRunner(fakeRunner)

	testSessionID := "short-cycle-unmanaged-session"
	// Deliberately NOT added as a managed session.

	a := completedToolPart("call_a1", "read", `{"path":"a.go"}`, "content-a")
	b := completedToolPart("call_b1", "glob", `{"pattern":"*.go"}`, "a.go, b.go")
	a2 := completedToolPart("call_a2", "read", `{"path":"a.go"}`, "content-a")
	b2 := completedToolPart("call_b2", "glob", `{"pattern":"*.go"}`, "a.go, b.go")

	exportCmd := fmt.Sprintf("opencode session export %s", testSessionID)
	fakeRunner.AddCommandOutput(exportCmd, shortCycleExport(t, testSessionID, shortCycleMessages(a, b, a2, b2)))
	interruptCmd := fmt.Sprintf("opencode api POST /api/session/%s/interrupt", testSessionID)
	fakeRunner.AddCommandOutput(interruptCmd, `{"interrupted":true}`)

	watchdog.SetPollInterval(10 * time.Millisecond)

	result, err := watchdog.MonitorSessionWithInterruption(context.Background(), testSessionID)
	if err == nil {
		t.Fatal("expected failure for unmanaged session interruption")
	}
	if result == nil || !result.IsFailed() {
		t.Fatalf("expected FAILED outcome for unmanaged session, got %v", result)
	}
	if countCommandCalls(fakeRunner, interruptCmd) != 0 {
		t.Fatal("interrupt must not be attempted for an unmanaged session")
	}
}