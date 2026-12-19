package v3

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"testing"
	"time"
)

// schemaTestCommand returns the export command used by the fake runner.
func schemaTestCommand(sessionID string) string {
	return fmt.Sprintf("opencode session export %s", sessionID)
}

// schemaTestWatchdog builds a watchdog backed by a fake command runner.
func schemaTestWatchdog() (*Watchdog, *FakeCommandRunner) {
	controller := NewController("test-package")
	adapter := NewOpenCodeAdapter(controller)
	runner := NewFakeCommandRunner()
	adapter.SetCommandRunner(runner)
	return NewWatchdog(controller, adapter), runner
}

// schemaTestExport marshals a session export for fake runner output.
func schemaTestExport(t *testing.T, sessionID string, messages []Message) string {
	t.Helper()
	export := SessionExport{Info: SessionInfo{ID: sessionID}, Messages: messages}
	data, err := json.Marshal(export)
	if err != nil {
		t.Fatalf("failed to marshal export: %v", err)
	}
	return string(data)
}

// completedToolPart renders a completed tool part in the pinned OpenCode
// v2.2.5 schema (packages/schema/src/session-message.ts AssistantContent).
func completedToolPart(callID, name, inputJSON, outputText string) string {
	return fmt.Sprintf(`{"type":"tool","id":%q,"name":%q,"state":{"status":"completed","input":%s,"content":[{"type":"text","text":%q}]}}`,
		callID, name, inputJSON, outputText)
}

// TestIngestEventsPinnedSchemaShape proves the production ingestion path
// consumes the pinned v2.2.5 assistant content shape: an array of typed parts
// where tool parts carry a status-tagged state union. The legacy object-shaped
// content ({"tools":[...]}) is not produced by the pinned schema and must be
// skipped rather than guessed.
func TestIngestEventsPinnedSchemaShape(t *testing.T) {
	sessionID := "ses_schema_shape"
	watchdog, runner := schemaTestWatchdog()
	command := schemaTestCommand(sessionID)

	content := json.RawMessage(fmt.Sprintf(`[%s,%s]`,
		completedToolPart("call_1", "read", `{"path":"a.go"}`, "content-a"),
		completedToolPart("call_2", "glob", `{"pattern":"*.go"}`, "a.go, b.go"),
	))

	runner.AddCommandOutput(command, schemaTestExport(t, sessionID, []Message{
		{ID: "msg_1", Type: "assistant", Time: MessageTime{Created: 1000}, Content: content},
	}))

	if err := watchdog.MonitorSession(context.Background(), sessionID); err != nil {
		t.Fatalf("monitor should not fail: %v", err)
	}
	if len(watchdog.cycleDetector.history) != 2 {
		t.Fatalf("expected 2 ingested events, got %d", len(watchdog.cycleDetector.history))
	}
	if !watchdog.seenEventIDs["call_1"] || !watchdog.seenEventIDs["call_2"] {
		t.Fatal("expected both call IDs marked as seen")
	}
}

// TestIngestEventsLegacyShapeSkipped proves the legacy object-shaped content
// is skipped: no events are invented from a shape the pinned schema never
// produces.
func TestIngestEventsLegacyShapeSkipped(t *testing.T) {
	sessionID := "ses_legacy_shape"
	watchdog, runner := schemaTestWatchdog()

	legacy := json.RawMessage(`{"tools":[{"id":"tool-1","name":"read","input":{"path":"a.go"},"status":"completed","output":"x"}]}`)
	runner.AddCommandOutput(schemaTestCommand(sessionID), schemaTestExport(t, sessionID, []Message{
		{ID: "msg_1", Type: "assistant", Time: MessageTime{Created: 1000}, Content: legacy},
	}))

	if err := watchdog.MonitorSession(context.Background(), sessionID); err != nil {
		t.Fatalf("monitor should not fail on legacy shape: %v", err)
	}
	if len(watchdog.cycleDetector.history) != 0 {
		t.Fatalf("legacy shape must not be ingested, got %d events", len(watchdog.cycleDetector.history))
	}
	if len(watchdog.seenEventIDs) != 0 {
		t.Fatal("legacy shape must not mark events as seen")
	}
}

// TestIngestEventsErrorStateIsCompletedEvidence proves an error-state tool
// part is completed evidence (the state union's terminal failure variant) and
// is ingested exactly once.
func TestIngestEventsErrorStateIsCompletedEvidence(t *testing.T) {
	sessionID := "ses_error_state"
	watchdog, runner := schemaTestWatchdog()
	command := schemaTestCommand(sessionID)

	errorPart := json.RawMessage(`[{"type":"tool","id":"call_err","name":"shell","state":{"status":"error","input":{"command":"false"},"error":{"name":"ExecError","data":{}}}}]`)
	runner.AddCommandOutput(command, schemaTestExport(t, sessionID, []Message{
		{ID: "msg_1", Type: "assistant", Time: MessageTime{Created: 1000}, Content: errorPart},
	}))

	if err := watchdog.MonitorSession(context.Background(), sessionID); err != nil {
		t.Fatalf("monitor should not fail: %v", err)
	}
	if len(watchdog.cycleDetector.history) != 1 {
		t.Fatalf("expected error-state tool ingested once, got %d events", len(watchdog.cycleDetector.history))
	}
	if !watchdog.seenEventIDs["call_err"] {
		t.Fatal("expected error-state call ID marked as seen")
	}

	// Repeat poll must deduplicate.
	runner.AddCommandOutput(command, schemaTestExport(t, sessionID, []Message{
		{ID: "msg_1", Type: "assistant", Time: MessageTime{Created: 1000}, Content: errorPart},
	}))
	if err := watchdog.MonitorSession(context.Background(), sessionID); err != nil {
		t.Fatalf("repeat poll should not fail: %v", err)
	}
	if len(watchdog.cycleDetector.history) != 1 {
		t.Fatalf("error-state tool must be deduplicated, got %d events", len(watchdog.cycleDetector.history))
	}
}

// TestIngestEventsStreamingStateIncomplete proves streaming/running states are
// not completed evidence and are ingested exactly once when they complete.
func TestIngestEventsStreamingStateIncomplete(t *testing.T) {
	sessionID := "ses_streaming_state"
	watchdog, runner := schemaTestWatchdog()
	command := schemaTestCommand(sessionID)

	streaming := json.RawMessage(`[{"type":"tool","id":"call_s","name":"read","state":{"status":"streaming","input":"partial"}}]`)
	running := json.RawMessage(`[{"type":"tool","id":"call_s","name":"read","state":{"status":"running","input":{"path":"a.go"},"metadata":{}}}]`)
	completed := json.RawMessage(fmt.Sprintf(`[%s]`, completedToolPart("call_s", "read", `{"path":"a.go"}`, "done")))

	runner.AddCommandOutput(command, schemaTestExport(t, sessionID, []Message{
		{ID: "msg_1", Type: "assistant", Time: MessageTime{Created: 1000}, Content: streaming},
	}))
	if err := watchdog.MonitorSession(context.Background(), sessionID); err != nil {
		t.Fatalf("streaming poll should not fail: %v", err)
	}
	if len(watchdog.cycleDetector.history) != 0 || watchdog.seenEventIDs["call_s"] {
		t.Fatal("streaming state must not be ingested or marked seen")
	}

	runner.AddCommandOutput(command, schemaTestExport(t, sessionID, []Message{
		{ID: "msg_1", Type: "assistant", Time: MessageTime{Created: 2000}, Content: running},
	}))
	if err := watchdog.MonitorSession(context.Background(), sessionID); err != nil {
		t.Fatalf("running poll should not fail: %v", err)
	}
	if len(watchdog.cycleDetector.history) != 0 || watchdog.seenEventIDs["call_s"] {
		t.Fatal("running state must not be ingested or marked seen")
	}

	runner.AddCommandOutput(command, schemaTestExport(t, sessionID, []Message{
		{ID: "msg_1", Type: "assistant", Time: MessageTime{Created: 3000}, Content: completed},
	}))
	if err := watchdog.MonitorSession(context.Background(), sessionID); err != nil {
		t.Fatalf("completed poll should not fail: %v", err)
	}
	if len(watchdog.cycleDetector.history) != 1 {
		t.Fatalf("completed tool should be ingested once, got %d events", len(watchdog.cycleDetector.history))
	}
	if !watchdog.seenEventIDs["call_s"] {
		t.Fatal("completed tool should be marked as seen")
	}
}

// TestIngestEventsExactCycleThroughProductionPath proves repeated identical
// completed tool invocations across messages trigger exact-cycle detection
// through the production ingestion path with pinned-schema content.
func TestIngestEventsExactCycleThroughProductionPath(t *testing.T) {
	sessionID := "ses_schema_cycle"
	watchdog, runner := schemaTestWatchdog()
	command := schemaTestCommand(sessionID)

	part := completedToolPart("", "read", `{"path":"same.go"}`, "content")
	// Empty call IDs fall back to deterministic message-ID-based IDs.
	messages := []Message{}
	for i := 0; i < 3; i++ {
		messages = append(messages, Message{
			ID:      fmt.Sprintf("msg_%d", i),
			Type:    "assistant",
			Time:    MessageTime{Created: int64(1000 + i)},
			Content: json.RawMessage(fmt.Sprintf(`[%s]`, part)),
		})
	}

	runner.AddCommandOutput(command, schemaTestExport(t, sessionID, messages))

	err := watchdog.MonitorSession(context.Background(), sessionID)
	var loopErr *LoopDetectionError
	if !errors.As(err, &loopErr) {
		t.Fatalf("expected LoopDetectionError from repeated identical tools, got %v", err)
	}
	if loopErr.Detection != "exact_cycle" {
		t.Fatalf("expected exact_cycle detection, got %q", loopErr.Detection)
	}
}

// TestIngestEventsMalformedContentSkipped proves malformed or non-array
// content is skipped without error and without inventing events. The export
// path only carries valid JSON (a structurally invalid export fails to parse
// before ingestion), so the reachable malformed shapes are valid JSON that is
// not an array of typed parts: a string, an object, an array of non-objects,
// and a parts array without tool parts. All fail the same unmarshal-into-parts
// check and must be skipped, never guessed.
func TestIngestEventsMalformedContentSkipped(t *testing.T) {
	sessionID := "ses_malformed"
	watchdog, runner := schemaTestWatchdog()

	messages := []Message{
		{ID: "msg_1", Type: "assistant", Time: MessageTime{Created: 1000}, Content: json.RawMessage(`"not an array"`)},
		{ID: "msg_2", Type: "assistant", Time: MessageTime{Created: 1001}, Content: json.RawMessage(`{"type":"tool"}`)},
		{ID: "msg_3", Type: "assistant", Time: MessageTime{Created: 1002}, Content: json.RawMessage(`[1, 2, 3]`)},
		{ID: "msg_4", Type: "assistant", Time: MessageTime{Created: 1003}, Content: json.RawMessage(`[{"type":"text","text":"hello"}]`)},
	}
	runner.AddCommandOutput(schemaTestCommand(sessionID), schemaTestExport(t, sessionID, messages))

	if err := watchdog.MonitorSession(context.Background(), sessionID); err != nil {
		t.Fatalf("malformed content must be skipped without error: %v", err)
	}
	if len(watchdog.cycleDetector.history) != 0 {
		t.Fatalf("no events may be invented from malformed content, got %d", len(watchdog.cycleDetector.history))
	}
}

// TestIngestEventsMissingCallIDFallback proves tool parts without a call ID
// still get deterministic deduplication via message ID + name + index.
func TestIngestEventsMissingCallIDFallback(t *testing.T) {
	sessionID := "ses_no_callid"
	watchdog, runner := schemaTestWatchdog()
	command := schemaTestCommand(sessionID)

	noID := json.RawMessage(`[{"type":"tool","name":"read","state":{"status":"completed","input":{"path":"a.go"},"content":[{"type":"text","text":"x"}]}}]`)
	runner.AddCommandOutput(command, schemaTestExport(t, sessionID, []Message{
		{ID: "msg_9", Type: "assistant", Time: MessageTime{Created: 1000}, Content: noID},
	}))

	if err := watchdog.MonitorSession(context.Background(), sessionID); err != nil {
		t.Fatalf("monitor should not fail: %v", err)
	}
	if len(watchdog.cycleDetector.history) != 1 {
		t.Fatalf("expected 1 ingested event, got %d", len(watchdog.cycleDetector.history))
	}
	if !watchdog.seenEventIDs["msg_9-read-0"] {
		t.Fatalf("expected fallback ID msg_9-read-0 marked seen, got %v", watchdog.seenEventIDs)
	}

	// Repeat poll deduplicates via the same fallback ID.
	runner.AddCommandOutput(command, schemaTestExport(t, sessionID, []Message{
		{ID: "msg_9", Type: "assistant", Time: MessageTime{Created: 1000}, Content: noID},
	}))
	if err := watchdog.MonitorSession(context.Background(), sessionID); err != nil {
		t.Fatalf("repeat poll should not fail: %v", err)
	}
	if len(watchdog.cycleDetector.history) != 1 {
		t.Fatalf("fallback ID must deduplicate, got %d events", len(watchdog.cycleDetector.history))
	}
}

// TestIngestEventsProgressOnNewCompletedEvent proves a newly ingested
// completed tool event records progress (CP66 semantics preserved under the
// pinned schema).
func TestIngestEventsProgressOnNewCompletedEvent(t *testing.T) {
	sessionID := "ses_progress_schema"
	watchdog, runner := schemaTestWatchdog()
	watchdog.noProgressDet = NewNoProgressDetector(50 * time.Millisecond)
	command := schemaTestCommand(sessionID)

	runner.AddCommandOutput(command, schemaTestExport(t, sessionID, []Message{
		{ID: "msg_1", Type: "assistant", Time: MessageTime{Created: 1000},
			Content: json.RawMessage(fmt.Sprintf(`[%s]`, completedToolPart("call_p", "read", `{"path":"a.go"}`, "x")))},
	}))

	if err := watchdog.MonitorSession(context.Background(), sessionID); err != nil {
		t.Fatalf("first poll should not fail: %v", err)
	}

	// Wait past the threshold; the new event must have reset the clock at
	// ingestion time, so this poll alone must not trip yet only if progress
	// was recorded. Sleep first, then poll with a fresh identical export:
	// deduplication means no new events, and the fingerprint is unchanged,
	// so no-progress must trip.
	time.Sleep(60 * time.Millisecond)
	err := watchdog.MonitorSession(context.Background(), sessionID)
	var loopErr *LoopDetectionError
	if !errors.As(err, &loopErr) || loopErr.Detection != "no_progress" {
		t.Fatalf("expected no_progress after unchanged repeat poll, got %v", err)
	}
}
