package v3

import (
	"context"
	"encoding/json"
	"fmt"
	"strings"
	"sync"
	"time"
)

// Watchdog provides independent non-LLM monitoring and loop detection.
type Watchdog struct {
	controller    *Controller
	adapter       *OpenCodeAdapter
	cycleDetector *CycleDetector
	noProgressDet *NoProgressDetector
	interrupter   *Interrupter
	seenEventIDs  map[string]bool // Deduplication by stable event ID
	pollInterval  time.Duration   // Bounded polling interval for continuous monitoring

	// lastActivityFingerprint is the observable session-activity summary from
	// the previous poll. Progress is recorded only when it advances, so an
	// unchanged session can actually reach the no-progress threshold.
	lastActivityFingerprint string

	// Monitoring lifecycle state. All fields below are guarded by mu and are
	// the authoritative source of cancellation reporting.
	mu          sync.Mutex
	cancelFunc  context.CancelFunc // Cancels the active monitoring context, if any
	monitorCtx  context.Context    // Context of the active monitoring run, if any
	monitorDone chan struct{}      // Closed when the active monitoring run exits
	cancelled   bool               // Cancellation has been requested for the active run
}

// CommandRecord represents a recorded command for cycle detection.
type CommandRecord struct {
	Timestamp  time.Time
	Name       string
	Input      map[string]interface{}
	Output     string
	IsReadOnly bool
}

// CycleDetector detects repeated command patterns.
type CycleDetector struct {
	history    []CommandRecord
	maxHistory int
}

// NoProgressDetector detects sessions making no progress.
type NoProgressDetector struct {
	lastProgress time.Time
	threshold    time.Duration
	stallCount   int
}

// Interrupter provides real interruption mechanisms.
type Interrupter struct {
	adapter *OpenCodeAdapter
}

// NewWatchdog creates a new watchdog with the given controller and adapter.
func NewWatchdog(controller *Controller, adapter *OpenCodeAdapter) *Watchdog {
	return &Watchdog{
		controller:    controller,
		adapter:       adapter,
		cycleDetector: NewCycleDetector(100),                   // Keep last 100 commands
		noProgressDet: NewNoProgressDetector(30 * time.Second), // 30 second threshold
		interrupter:   NewInterrupter(adapter),
		seenEventIDs:  make(map[string]bool),
		pollInterval:  5 * time.Second, // Default bounded polling interval
	}
}

// NewCycleDetector creates a new cycle detector with specified history size.
func NewCycleDetector(maxHistory int) *CycleDetector {
	return &CycleDetector{
		history:    make([]CommandRecord, 0, maxHistory),
		maxHistory: maxHistory,
	}
}

// NewNoProgressDetector creates a new no-progress detector with specified threshold.
func NewNoProgressDetector(threshold time.Duration) *NoProgressDetector {
	return &NoProgressDetector{
		lastProgress: time.Now(),
		threshold:    threshold,
		stallCount:   0,
	}
}

// NewInterrupter creates a new interrupter with the given adapter.
func NewInterrupter(adapter *OpenCodeAdapter) *Interrupter {
	return &Interrupter{
		adapter: adapter,
	}
}

// RecordCommand records a command for cycle detection.
func (cd *CycleDetector) RecordCommand(record CommandRecord) {
	cd.history = append(cd.history, record)

	// Trim history if it exceeds max size
	if len(cd.history) > cd.maxHistory {
		cd.history = cd.history[len(cd.history)-cd.maxHistory:]
	}
}

// DetectExactCycle detects exact command repetition patterns.
func (cd *CycleDetector) DetectExactCycle() (bool, []CommandRecord) {
	if len(cd.history) < 2 {
		return false, nil
	}

	// Check for exact repetition of the last command
	lastCmd := cd.history[len(cd.history)-1]
	repeatCount := 0

	for i := len(cd.history) - 2; i >= 0; i-- {
		if commandsEqual(cd.history[i], lastCmd) {
			repeatCount++
		} else {
			break
		}
	}

	// Exact cycle detected if same command repeated 3+ times
	return repeatCount >= 2, cd.getRecentCommands(repeatCount + 1)
}

// DetectTenCommandCycle detects longer cycles beyond exact repetition.
func (cd *CycleDetector) DetectTenCommandCycle() (bool, []CommandRecord) {
	if len(cd.history) < 20 {
		return false, nil
	}

	// Check for 10-command cycle repetition
	cycleLength := 10
	if len(cd.history) < cycleLength*2 {
		return false, nil
	}

	// Get the last cycle
	lastCycle := cd.history[len(cd.history)-cycleLength:]

	// Check if this cycle repeats
	for i := len(cd.history) - cycleLength*2; i >= 0; i -= cycleLength {
		if i < 0 {
			break
		}

		previousCycle := cd.history[i : i+cycleLength]
		if cyclesEqual(lastCycle, previousCycle) {
			return true, append(previousCycle, lastCycle...)
		}
	}

	return false, nil
}

// DetectShortCycle detects repeated short cycles (e.g., ABAB, ABCABC) where the
// same sequence of completed tool calls repeats with identical results. Two
// consecutive halves of equal length k (2 <= k < 10) are compared by tool name,
// normalized input and output; identical outputs across both halves are the
// no-progress signal, while changing results indicate legitimate polling or
// advancing work. Longer cycles remain covered by DetectTenCommandCycle.
func (cd *CycleDetector) DetectShortCycle() (bool, []CommandRecord) {
	for cycleLength := 2; cycleLength < 10; cycleLength++ {
		if len(cd.history) < cycleLength*2 {
			continue
		}
		prevCycle := cd.history[len(cd.history)-2*cycleLength : len(cd.history)-cycleLength]
		lastCycle := cd.history[len(cd.history)-cycleLength:]
		if shortCyclesEqual(prevCycle, lastCycle) {
			// Copy both halves into a fresh slice: appending directly to a
			// history sub-slice could overwrite live history entries.
			combined := make([]CommandRecord, 0, 2*cycleLength)
			combined = append(combined, prevCycle...)
			combined = append(combined, lastCycle...)
			return true, combined
		}
	}
	return false, nil
}

// DetectNormalizedRepetition detects read-only evidence repetition with normalization.
func (cd *CycleDetector) DetectNormalizedRepetition() (bool, []CommandRecord) {
	if len(cd.history) < 3 {
		return false, nil
	}

	// Filter for read-only commands
	readOnlyCmds := make([]CommandRecord, 0)
	for _, cmd := range cd.history {
		if cmd.IsReadOnly {
			readOnlyCmds = append(readOnlyCmds, cmd)
		}
	}

	if len(readOnlyCmds) < 3 {
		return false, nil
	}

	// Check for normalized repetition (ignoring timestamps and minor variations)
	lastCmd := readOnlyCmds[len(readOnlyCmds)-1]
	normalizedRepeatCount := 0

	for i := len(readOnlyCmds) - 2; i >= 0; i-- {
		if commandsNormalizedEqual(readOnlyCmds[i], lastCmd) {
			normalizedRepeatCount++
		} else {
			break
		}
	}

	// Normalized repetition detected if similar read-only commands repeated 3+ times
	return normalizedRepeatCount >= 2, cd.getRecentCommands(normalizedRepeatCount + 1)
}

// CheckNoProgress checks if a session is making no progress.
func (npd *NoProgressDetector) CheckNoProgress() bool {
	elapsed := time.Since(npd.lastProgress)

	if elapsed > npd.threshold {
		npd.stallCount++
		return true
	}

	return false
}

// RecordProgress records that progress was made.
func (npd *NoProgressDetector) RecordProgress() {
	npd.lastProgress = time.Now()
	npd.stallCount = 0
}

// GetStallCount returns the number of consecutive stalls detected.
func (npd *NoProgressDetector) GetStallCount() int {
	return npd.stallCount
}

// InterruptSession interrupts a session using the adapter.
func (i *Interrupter) InterruptSession(ctx context.Context, sessionID string) error {
	// Use the existing adapter interrupt mechanism with context
	return i.adapter.InterruptSession(ctx, sessionID)
}

// MonitorSession monitors a session for loops and no-progress conditions.
func (w *Watchdog) MonitorSession(ctx context.Context, sessionID string) error {
	// Check if monitoring has been cancelled via context
	select {
	case <-ctx.Done():
		return fmt.Errorf("monitoring cancelled for session %s: %w", sessionID, ctx.Err())
	default:
	}

	// Get session export for monitoring
	export, err := w.adapter.ExportSession(ctx, sessionID)
	if err != nil {
		return fmt.Errorf("failed to export session %s: %w", sessionID, err)
	}

	// Delegate to shared monitoring logic
	if err := w.monitorSessionWithExport(export); err != nil {
		// Set the session ID on the error if it's a LoopDetectionError
		if loopErr, ok := err.(*LoopDetectionError); ok && loopErr.SessionID == "" {
			loopErr.SessionID = sessionID
		}
		return err
	}

	// If we get here, no issues detected
	return nil
}

// MonitorSessionContinuous performs bounded continuous monitoring of a session.
// It polls at the configured interval until cancellation, terminal state, or error.
// Each polling iteration performs exactly one ExportSession call for efficiency.
func (w *Watchdog) MonitorSessionContinuous(ctx context.Context, sessionID string) error {
	// Check if monitoring has been cancelled via context
	select {
	case <-ctx.Done():
		return fmt.Errorf("monitoring cancelled for session %s: %w", sessionID, ctx.Err())
	default:
	}

	for {
		// Check cancellation before each poll
		select {
		case <-ctx.Done():
			return fmt.Errorf("monitoring cancelled for session %s: %w", sessionID, ctx.Err())
		default:
		}

		// Single export per polling iteration for efficiency
		export, err := w.adapter.ExportSession(ctx, sessionID)
		if err != nil {
			return fmt.Errorf("failed to export session %s: %w", sessionID, err)
		}

		// Perform monitoring checks using the same export instance
		if err := w.monitorSessionWithExport(export); err != nil {
			// Terminal conditions (loop detected, no progress, etc.) stop monitoring
			return err
		}

		// Check if session has reached terminal state using the same export
		// Terminal states per the verified OpenCode v2.2.5 schema:
		// succeeded, failed or interrupted. Any other value (including absent)
		// means the session has not reached a terminal transition.
		switch export.Info.Outcome {
		case SessionOutcomeSucceeded:
			return nil // Successful completion
		case SessionOutcomeInterrupted:
			return fmt.Errorf("session %s reached terminal outcome: interrupted", sessionID)
		case SessionOutcomeFailed:
			return fmt.Errorf("session %s reached terminal outcome: failed", sessionID)
		}

		// Wait for the next polling interval with context cancellation support
		select {
		case <-ctx.Done():
			return fmt.Errorf("monitoring cancelled during poll wait for session %s: %w", sessionID, ctx.Err())
		case <-time.After(w.pollInterval):
			// Continue to next iteration
		}
	}
}

// monitorSessionWithExport performs monitoring checks using a pre-exported session.
// This avoids redundant exports in the continuous monitoring loop.
func (w *Watchdog) monitorSessionWithExport(export *SessionExport) error {
	// Extract completed tool events and feed new events into cycle detector
	newEvents := w.ingestEvents(export.Messages)

	// Record progress only on observable activity. Absence of a detected cycle
	// is not progress; resetting unconditionally here made the no-progress
	// threshold unreachable in continuous monitoring. The first observation
	// establishes a baseline and is not itself treated as continued progress.
	fingerprint := sessionActivityFingerprint(export)
	if newEvents > 0 {
		w.noProgressDet.RecordProgress()
	}
	if w.lastActivityFingerprint != "" && fingerprint != w.lastActivityFingerprint {
		w.noProgressDet.RecordProgress()
	}
	w.lastActivityFingerprint = fingerprint

	// Check for no-progress condition
	if w.noProgressDet.CheckNoProgress() {
		return &LoopDetectionError{
			SessionID: "", // Will be set by caller if needed
			Detection: "no_progress",
			Details:   fmt.Sprintf("no progress for %v (stall count: %d)", w.noProgressDet.threshold, w.noProgressDet.GetStallCount()),
		}
	}

	// Check for exact cycle repetition
	exactCycle, _ := w.cycleDetector.DetectExactCycle()
	if exactCycle {
		return &LoopDetectionError{
			SessionID: "", // Will be set by caller if needed
			Detection: "exact_cycle",
			Details:   "exact command cycle detected",
		}
	}

	// Check for repeated short cycles (e.g., ABAB, ABCABC) with identical
	// results. Alternating repetition evades the consecutive-repeat detectors
	// while each iteration still ingests new completed events, so without this
	// check an active short-cycle loop never reaches the no-progress threshold.
	shortCycle, _ := w.cycleDetector.DetectShortCycle()
	if shortCycle {
		return &LoopDetectionError{
			SessionID: "", // Will be set by caller if needed
			Detection: "short_cycle",
			Details:   "repeated short cycle detected with identical results",
		}
	}

	// Check for 10-command cycle
	tenCycle, _ := w.cycleDetector.DetectTenCommandCycle()
	if tenCycle {
		return &LoopDetectionError{
			SessionID: "", // Will be set by caller if needed
			Detection: "ten_command_cycle",
			Details:   "10-command cycle detected",
		}
	}

	// Check for normalized repetition
	normalizedRepetition, _ := w.cycleDetector.DetectNormalizedRepetition()
	if normalizedRepetition {
		return &LoopDetectionError{
			SessionID: "", // Will be set by caller if needed
			Detection: "normalized_repetition",
			Details:   "normalized read-only repetition detected",
		}
	}

	// If we get here, no issues detected
	return nil
}

// MonitorSessionContinuousTracked performs bounded continuous monitoring and
// reports cancellation state through the watchdog lifecycle. The done channel
// is closed when monitoring exits, enabling callers to wait for termination.
func (w *Watchdog) MonitorSessionContinuousTracked(ctx context.Context, sessionID string, done chan struct{}) error {
	defer close(done)
	return w.MonitorSessionContinuous(ctx, sessionID)
}

// CancelMonitoring cancels continuous monitoring.
func (w *Watchdog) CancelMonitoring() {
	w.mu.Lock()
	cancel := w.cancelFunc
	w.cancelled = true
	w.mu.Unlock()

	if cancel != nil {
		cancel()
	}
}

// SetCancelFunc registers the cancellation function and context of an active
// monitoring run so that cancellation state can be reported accurately.
// The done channel is closed when the monitoring run exits.
func (w *Watchdog) SetCancelFunc(cancel context.CancelFunc, ctx context.Context, done chan struct{}) {
	w.mu.Lock()
	defer w.mu.Unlock()
	// Reset cancellation state when registering a new monitoring lifecycle
	w.cancelled = false
	w.cancelFunc = cancel
	w.monitorCtx = ctx
	w.monitorDone = done
}

// SetPollInterval sets the bounded polling interval for continuous monitoring.
func (w *Watchdog) SetPollInterval(interval time.Duration) {
	if interval < time.Second {
		interval = 1 * time.Second // Minimum 1 second
	}
	if interval > 60*time.Second {
		interval = 60 * time.Second // Maximum 60 seconds
	}
	w.pollInterval = interval
}

// GetPollInterval returns the current polling interval.
func (w *Watchdog) GetPollInterval() time.Duration {
	return w.pollInterval
}

// IsCancelled reports whether cancellation has been requested for the active
// monitoring lifecycle, or whether the active monitoring context is done.
// It reflects the actual monitoring state rather than a synthetic context.
func (w *Watchdog) IsCancelled() bool {
	w.mu.Lock()
	defer w.mu.Unlock()

	if w.cancelled {
		return true
	}

	if w.monitorCtx != nil {
		select {
		case <-w.monitorCtx.Done():
			return true
		default:
			return false
		}
	}

	return false
}

// SetPollIntervalForTesting sets the polling interval without bounds checking for testing purposes.
func (w *Watchdog) SetPollIntervalForTesting(interval time.Duration) {
	w.pollInterval = interval
}

// ingestEvents extracts completed tool events from messages and feeds new events
// into the cycle detector. It returns the number of newly ingested completed
// events. Incomplete tools are not marked as seen, so an event that completes
// in a later export is still ingested exactly once.
//
// Schema alignment (pinned OpenCode v2.2.5, packages/schema/src/session-message.ts):
// assistant message content is an array of typed parts tagged by "type"
// (AssistantContent = text | reasoning | tool). Tool parts carry:
//   - type: "tool", id (call ID), name
//   - state: a status-tagged union — streaming | running | completed | error
//   - completed/error states carry input and content; error also carries error
//
// Only completed or error tool states are completed-request evidence. The
// legacy object-shaped content ({"tools":[...]}) is no longer produced by the
// pinned schema and is skipped rather than guessed.
func (w *Watchdog) ingestEvents(messages []Message) int {
	ingested := 0
	for _, msg := range messages {
		// Only process assistant messages with content
		if msg.Type != "assistant" || len(msg.Content) == 0 {
			continue
		}

		// Parse message content as the pinned schema's array of typed parts.
		var parts []map[string]interface{}
		if err := json.Unmarshal(msg.Content, &parts); err != nil {
			continue // Skip malformed or non-array content; never guess
		}

		for partIndex, part := range parts {
			partType, _ := part["type"].(string)
			if partType != "tool" {
				continue
			}

			// Extract stable event ID from the tool call ID (fallback: message
			// ID + tool name + part index for deterministic deduplication).
			eventID, ok := part["id"].(string)
			if !ok || eventID == "" {
				toolName, _ := part["name"].(string)
				if toolName == "" {
					continue // Skip tools without names
				}
				eventID = fmt.Sprintf("%s-%s-%d", msg.ID, toolName, partIndex)
			}

			// Deduplicate by stable event ID
			if w.seenEventIDs[eventID] {
				continue // Already processed this event
			}

			// Extract tool information for cycle detection
			toolName, ok := part["name"].(string)
			if !ok || toolName == "" {
				continue
			}

			// Parse the status-tagged state union. Only completed and error
			// states are completed evidence; streaming/running are incomplete.
			stateMap, ok := part["state"].(map[string]interface{})
			if !ok {
				continue // Skip tools without state; ingest once complete
			}
			status, _ := stateMap["status"].(string)
			isComplete := status == "completed" || status == "error"
			if !isComplete {
				continue // Skip incomplete tools; ingest once complete
			}

			// Mark seen only after completeness is confirmed.
			w.seenEventIDs[eventID] = true

			// Extract input parameters
			input, ok := stateMap["input"].(map[string]interface{})
			if !ok {
				input = make(map[string]interface{})
			}

			// Determine if this is a read-only operation
			isReadOnly := w.isReadOnlyTool(toolName, input)

			// Summarize output for cycle detection from the state's content or error
			output := summarizeToolStateOutput(stateMap)

			// Create command record for cycle detection
			record := CommandRecord{
				Timestamp:  time.Unix(msg.Time.Created/1000, 0), // Convert milliseconds to seconds
				Name:       toolName,
				Input:      input,
				Output:     output,
				IsReadOnly: isReadOnly,
			}

			// Feed into cycle detector
			w.cycleDetector.RecordCommand(record)
			ingested++
		}
	}
	return ingested
}

// summarizeToolStateOutput renders a completed/error tool state's result for
// cycle detection. Completed states carry content parts; error states carry an
// error object and optional content.
func summarizeToolStateOutput(stateMap map[string]interface{}) string {
	if content, ok := stateMap["content"]; ok && content != nil {
		return fmt.Sprintf("%v", content)
	}
	if errObj, ok := stateMap["error"]; ok && errObj != nil {
		return fmt.Sprintf("error: %v", errObj)
	}
	return ""
}

// sessionActivityFingerprint summarizes observable session activity so progress
// is recorded for advancing messages or session timing, not for mere polling.
func sessionActivityFingerprint(export *SessionExport) string {
	var latestMessageTime int64
	if n := len(export.Messages); n > 0 {
		last := export.Messages[n-1]
		latestMessageTime = last.Time.Created
		if last.Time.Streamed > latestMessageTime {
			latestMessageTime = last.Time.Streamed
		}
		if last.Time.Completed > latestMessageTime {
			latestMessageTime = last.Time.Completed
		}
	}
	return fmt.Sprintf("%d:%d:%d:%d", len(export.Messages), latestMessageTime, export.Info.Time.Updated, export.Info.Time.Idle)
}

// isReadOnlyTool determines if a tool invocation is read-only based on its name and input.
func (w *Watchdog) isReadOnlyTool(toolName string, input map[string]interface{}) bool {
	// Common read-only tools
	readOnlyTools := map[string]bool{
		"read":     true,
		"glob":     true,
		"grep":     true,
		"list":     true,
		"status":   true,
		"view":     true,
		"cat":      true,
		"head":     true,
		"tail":     true,
		"wc":       true,
		"find":     true,
		"locate":   true,
		"which":    true,
		"type":     true,
		"file":     true,
		"stat":     true,
		"du":       true,
		"df":       true,
		"free":     true,
		"uptime":   true,
		"ps":       true,
		"top":      true,
		"netstat":  true,
		"ss":       true,
		"lsof":     true,
		"env":      true,
		"printenv": true,
		"echo":     true,
		"pwd":      true,
		"hostname": true,
		"uname":    true,
		"date":     true,
		"cal":      true,
		"whoami":   true,
		"id":       true,
		"groups":   true,
	}

	if readOnlyTools[toolName] {
		return true
	}

	// Check for git read-only commands
	if toolName == "shell" || toolName == "bash" {
		command, ok := input["command"].(string)
		if !ok {
			return false
		}

		gitReadOnlyCommands := []string{
			"git status",
			"git log",
			"git diff",
			"git show",
			"git branch",
			"git tag",
			"git remote",
			"git config --list",
			"git rev-parse",
			"git ls-files",
			"git ls-tree",
			"git cat-file",
			"git blame",
			"git shortlog",
			"git describe",
			"git name-rev",
			"git reflog",
			"git bisect",
			"git grep",
		}

		for _, readOnlyCmd := range gitReadOnlyCommands {
			if strings.HasPrefix(command, readOnlyCmd) {
				return true
			}
		}
	}

	return false
}

// RecordCommandForMonitoring records a command for monitoring.
func (w *Watchdog) RecordCommandForMonitoring(record CommandRecord) {
	w.cycleDetector.RecordCommand(record)
}

// CycleDetector returns the cycle detector for testing and verification.
func (w *Watchdog) CycleDetector() *CycleDetector {
	return w.cycleDetector
}

// NoProgressDetector returns the no-progress detector for testing and verification.
func (w *Watchdog) NoProgressDetector() *NoProgressDetector {
	return w.noProgressDet
}

// GetNegativeControlTests returns test cases for productive repeated work.
func (w *Watchdog) GetNegativeControlTests() []NegativeControlTest {
	return []NegativeControlTest{
		{
			Name:        "Productive file reads",
			Description: "Reading different files repeatedly is productive work",
			Commands: []CommandRecord{
				{Name: "read", Input: map[string]interface{}{"path": "file1.go"}, IsReadOnly: true},
				{Name: "read", Input: map[string]interface{}{"path": "file2.go"}, IsReadOnly: true},
				{Name: "read", Input: map[string]interface{}{"path": "file3.go"}, IsReadOnly: true},
			},
			ExpectedResult: false, // Should not be detected as loop
		},
		{
			Name:        "Productive git operations",
			Description: "Running different git commands repeatedly is productive work",
			Commands: []CommandRecord{
				{Name: "shell", Input: map[string]interface{}{"command": "git status"}, IsReadOnly: true},
				{Name: "shell", Input: map[string]interface{}{"command": "git log"}, IsReadOnly: true},
				{Name: "shell", Input: map[string]interface{}{"command": "git diff"}, IsReadOnly: true},
			},
			ExpectedResult: false, // Should not be detected as loop
		},
		{
			Name:        "Exact repetition loop",
			Description: "Reading the same file repeatedly is a loop",
			Commands: []CommandRecord{
				{Name: "read", Input: map[string]interface{}{"path": "same.go"}, IsReadOnly: true},
				{Name: "read", Input: map[string]interface{}{"path": "same.go"}, IsReadOnly: true},
				{Name: "read", Input: map[string]interface{}{"path": "same.go"}, IsReadOnly: true},
			},
			ExpectedResult: true, // Should be detected as loop
		},
	}
}

// NegativeControlTest represents a test case for productive vs loop work.
type NegativeControlTest struct {
	Name           string
	Description    string
	Commands       []CommandRecord
	ExpectedResult bool
}

// ValidateNegativeControls validates that the watchdog correctly distinguishes
// productive repeated work from actual loops.
func (w *Watchdog) ValidateNegativeControls() error {
	tests := w.GetNegativeControlTests()

	for _, test := range tests {
		// Reset cycle detector for each test
		w.cycleDetector = NewCycleDetector(100)

		// Record all commands in the test
		for _, cmd := range test.Commands {
			w.cycleDetector.RecordCommand(cmd)
		}

		// Check if loop is detected
		detected, _ := w.cycleDetector.DetectExactCycle()

		if detected != test.ExpectedResult {
			return fmt.Errorf("negative control test '%s' failed: expected %v, got %v",
				test.Name, test.ExpectedResult, detected)
		}
	}

	return nil
}

// Helper functions

func commandsEqual(a, b CommandRecord) bool {
	if a.Name != b.Name {
		return false
	}

	// Compare inputs (simplified comparison)
	aStr := fmt.Sprintf("%v", a.Input)
	bStr := fmt.Sprintf("%v", b.Input)

	return aStr == bStr
}

func commandsNormalizedEqual(a, b CommandRecord) bool {
	// Normalized comparison ignores timestamps and minor variations
	if a.Name != b.Name {
		return false
	}

	// For read-only commands, normalize by ignoring certain fields
	aNormalized := normalizeCommand(a)
	bNormalized := normalizeCommand(b)

	return aNormalized == bNormalized
}

func normalizeCommand(cmd CommandRecord) string {
	// Create a normalized representation
	normalized := cmd.Name

	// Add input fields (simplified normalization)
	for key, value := range cmd.Input {
		// Skip timestamp-like fields
		if strings.Contains(key, "time") || strings.Contains(key, "timestamp") {
			continue
		}
		normalized += fmt.Sprintf("%s=%v;", key, value)
	}

	return normalized
}

func cyclesEqual(cycle1, cycle2 []CommandRecord) bool {
	if len(cycle1) != len(cycle2) {
		return false
	}

	for i := range cycle1 {
		if !commandsNormalizedEqual(cycle1[i], cycle2[i]) {
			return false
		}
	}

	return true
}

// shortCyclesEqual compares two equal-length command sequences for short-cycle
// repetition: tool name, normalized input (ignoring timestamp-like fields) and
// identical output. Identical outputs across both halves are the no-progress
// signal; changing results indicate legitimate polling or advancing work and
// must not be mistaken for a repeated tool call.
func shortCyclesEqual(cycle1, cycle2 []CommandRecord) bool {
	if len(cycle1) != len(cycle2) {
		return false
	}

	for i := range cycle1 {
		a, b := cycle1[i], cycle2[i]
		if a.Name != b.Name || a.Output != b.Output {
			return false
		}
		if normalizeCommand(a) != normalizeCommand(b) {
			return false
		}
	}

	return true
}

func (cd *CycleDetector) getRecentCommands(count int) []CommandRecord {
	if count > len(cd.history) {
		count = len(cd.history)
	}

	recent := make([]CommandRecord, count)
	copy(recent, cd.history[len(cd.history)-count:])

	return recent
}
