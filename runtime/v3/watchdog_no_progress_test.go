package v3

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"testing"
	"time"
)

// noProgressTestCommand returns the export command used by the fake runner.
func noProgressTestCommand(sessionID string) string {
	return fmt.Sprintf("opencode session export %s", sessionID)
}

// noProgressTestWatchdog builds a watchdog whose adapter is backed by a fake
// command runner and whose no-progress threshold is injectable.
func noProgressTestWatchdog(threshold time.Duration) (*Watchdog, *FakeCommandRunner) {
	controller := NewController("test-package")
	adapter := NewOpenCodeAdapter(controller)
	runner := NewFakeCommandRunner()
	adapter.SetCommandRunner(runner)

	watchdog := NewWatchdog(controller, adapter)
	watchdog.noProgressDet = NewNoProgressDetector(threshold)
	return watchdog, runner
}

// noProgressTestExport marshals a session export for fake runner output.
func noProgressTestExport(t *testing.T, sessionID string, updated int64, messages []Message) string {
	t.Helper()

	export := SessionExport{
		Info: SessionInfo{
			ID:   sessionID,
			Time: TimeInfo{Updated: updated},
		},
		Messages: messages,
	}
	data, err := json.Marshal(export)
	if err != nil {
		t.Fatalf("failed to marshal export: %v", err)
	}
	return string(data)
}

// TestMonitorSessionNoProgressTripsOnRepeatedUnchangedPolls proves the
// regression: the pre-fix implementation recorded progress after every
// successful poll, so repeated polls spaced closer than the threshold kept
// resetting the clock and an unchanged session never tripped.
func TestMonitorSessionNoProgressTripsOnRepeatedUnchangedPolls(t *testing.T) {
	sessionID := "ses_no_progress_unchanged"
	watchdog, runner := noProgressTestWatchdog(10 * time.Millisecond)

	runner.AddCommandOutput(
		noProgressTestCommand(sessionID),
		noProgressTestExport(t, sessionID, 0, []Message{{ID: "msg_1", Type: "user"}}),
	)

	if err := watchdog.MonitorSession(context.Background(), sessionID); err != nil {
		t.Fatalf("first poll should not trip no-progress: %v", err)
	}

	var err error
	for i := 0; i < 50; i++ {
		// Poll interval is shorter than the threshold, as in continuous
		// monitoring (5s polls, 30s threshold).
		time.Sleep(2 * time.Millisecond)
		err = watchdog.MonitorSession(context.Background(), sessionID)
		if err != nil {
			break
		}
	}

	var loopErr *LoopDetectionError
	if !errors.As(err, &loopErr) {
		t.Fatalf("expected LoopDetectionError on repeated unchanged polls, got %v", err)
	}
	if loopErr.Detection != "no_progress" {
		t.Fatalf("expected no_progress detection, got %q", loopErr.Detection)
	}
}

// TestMonitorSessionActivityResetsNoProgress proves advancing session activity
// resets the clock and that a later stalled poll still trips.
func TestMonitorSessionActivityResetsNoProgress(t *testing.T) {
	sessionID := "ses_no_progress_activity"
	watchdog, runner := noProgressTestWatchdog(2 * time.Millisecond)
	command := noProgressTestCommand(sessionID)

	runner.AddCommandOutput(command, noProgressTestExport(t, sessionID, 1000, []Message{{ID: "msg_1", Type: "user"}}))
	if err := watchdog.MonitorSession(context.Background(), sessionID); err != nil {
		t.Fatalf("first poll should not trip no-progress: %v", err)
	}

	time.Sleep(5 * time.Millisecond)

	runner.AddCommandOutput(command, noProgressTestExport(t, sessionID, 2000, []Message{{ID: "msg_1", Type: "user"}}))
	if err := watchdog.MonitorSession(context.Background(), sessionID); err != nil {
		t.Fatalf("advanced session activity should reset no-progress: %v", err)
	}

	time.Sleep(5 * time.Millisecond)

	err := watchdog.MonitorSession(context.Background(), sessionID)
	var loopErr *LoopDetectionError
	if !errors.As(err, &loopErr) || loopErr.Detection != "no_progress" {
		t.Fatalf("expected no_progress after stalled activity, got %v", err)
	}
}

// TestIngestEventsDefersSeenUntilComplete proves an incomplete tool is not
// marked as seen, so it is ingested exactly once when it later completes.
func TestIngestEventsDefersSeenUntilComplete(t *testing.T) {
	sessionID := "ses_event_completion"
	watchdog, runner := noProgressTestWatchdog(time.Hour)
	command := noProgressTestCommand(sessionID)

	incompleteContent := json.RawMessage(`[{"type":"tool","id":"tool_1","name":"read","state":{"status":"running","input":{"filePath":"README.md"},"metadata":{}}}]`)
	completeContent := json.RawMessage(`[{"type":"tool","id":"tool_1","name":"read","state":{"status":"completed","input":{"filePath":"README.md"},"content":[{"type":"text","text":"ok"}]}}]`)

	runner.AddCommandOutput(command, noProgressTestExport(t, sessionID, 1000, []Message{
		{ID: "msg_1", Type: "assistant", Time: MessageTime{Created: 1000}, Content: incompleteContent},
	}))

	if err := watchdog.MonitorSession(context.Background(), sessionID); err != nil {
		t.Fatalf("incomplete tool poll should not fail: %v", err)
	}
	if len(watchdog.cycleDetector.history) != 0 {
		t.Fatalf("incomplete tool must not be recorded, got %d events", len(watchdog.cycleDetector.history))
	}
	if watchdog.seenEventIDs["tool_1"] {
		t.Fatal("incomplete tool must not be marked as seen")
	}

	runner.AddCommandOutput(command, noProgressTestExport(t, sessionID, 2000, []Message{
		{ID: "msg_1", Type: "assistant", Time: MessageTime{Created: 2000}, Content: completeContent},
	}))

	if err := watchdog.MonitorSession(context.Background(), sessionID); err != nil {
		t.Fatalf("completed tool poll should not fail: %v", err)
	}
	if len(watchdog.cycleDetector.history) != 1 {
		t.Fatalf("completed tool should be recorded once, got %d events", len(watchdog.cycleDetector.history))
	}
	if !watchdog.seenEventIDs["tool_1"] {
		t.Fatal("completed tool should be marked as seen")
	}

	if err := watchdog.MonitorSession(context.Background(), sessionID); err != nil {
		t.Fatalf("repeat poll should not fail: %v", err)
	}
	if len(watchdog.cycleDetector.history) != 1 {
		t.Fatalf("completed tool must be deduplicated, got %d events", len(watchdog.cycleDetector.history))
	}
}

// TestMonitorSessionContinuousSurfacesNoProgress proves continuous monitoring
// returns the typed no-progress error instead of polling until cancellation.
func TestMonitorSessionContinuousSurfacesNoProgress(t *testing.T) {
	sessionID := "ses_no_progress_continuous"
	watchdog, runner := noProgressTestWatchdog(20 * time.Millisecond)
	watchdog.SetPollIntervalForTesting(time.Millisecond)
	runner.AddCommandOutput(
		noProgressTestCommand(sessionID),
		noProgressTestExport(t, sessionID, 0, []Message{{ID: "msg_1", Type: "user"}}),
	)

	ctx, cancel := context.WithTimeout(context.Background(), 2*time.Second)
	defer cancel()

	err := watchdog.MonitorSessionContinuous(ctx, sessionID)
	var loopErr *LoopDetectionError
	if !errors.As(err, &loopErr) {
		t.Fatalf("expected no_progress from continuous monitoring, got %v", err)
	}
	if loopErr.Detection != "no_progress" {
		t.Fatalf("expected no_progress detection, got %q", loopErr.Detection)
	}
}
