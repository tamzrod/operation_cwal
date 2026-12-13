# Watchdog no-progress activity reset

Parent: V3-P001-R6
Depth: 3 (sibling of telemetry integration, session outcome, overflow protection, identity regression, budget sync, terminal outcome schema)
Status: COMPLETE
Baseline: cc13f42 (CP65)
Authority: CP59 state/handoff.
Attempts: 1; failures: 0. Parent failures 5 retained. Unique attempt before execution; account exactly once. Analyze failure and task size; no identical retry; respect threshold 3 and depth limit.

Objective: Fix the watchdog no-progress detection defect. `Watchdog.MonitorSession` unconditionally calls `noProgressDet.RecordProgress()` at the end of every successful poll, which resets `lastProgress` to the current time. `MonitorSessionContinuous` calls `MonitorSession` once per polling interval (default 5s), so `CheckNoProgress` can never observe elapsed time beyond the 30s threshold; the no-progress detector is unreachable in the production continuous-monitoring path even though R3/CP41 claim no-progress monitoring. In addition, absence of a cycle is not evidence of progress. Progress must be recorded only when observable session activity advances: newly ingested completed tool events, or a changed message/session activity fingerprint (message count, latest message timing, session updated/idle timing).

Information boundary: `runtime/v3/watchdog.go` (`MonitorSession`, `ingestEvents`, `NoProgressDetector`, `MonitorSessionContinuous`) and deterministic tests with the existing fake command runner. 4K working estimate; 16K warning, 20K target; reserve checkpoint capacity. No historical session enumeration, no live sessions or model launches.

Acceptance:
1. Progress is recorded only when new completed tool events are ingested or the session activity fingerprint advances since the previous poll.
2. Repeated polls over an unchanged export exceed the threshold and return a typed `LoopDetectionError` with `Detection: "no_progress"`.
3. New tool events or changed message/session timestamps reset the no-progress clock and do not trip it.
4. Continuous monitoring surfaces the no-progress error as a non-nil result instead of polling forever; existing cancellation, terminal-outcome and cycle behavior is unchanged.
5. Deterministic regression test proves the pre-fix behavior (unchanged polls previously returned nil) now trips; race detection clean.
6. Focused race tests, full deterministic suite once if safe, record skips and actual status.
7. Implementation file plus test file plus workflow records; publish one coherent non-force checkpoint and verify exact remote SHA.

Continuation: after success independently derive the next bounded correction under PLAN/EXECUTE using current code and known roadmap gaps. No routine owner acknowledgement. Separate independent evaluator/fixture and live-trial gates remain binding. Do not expand permissions. Each next task one measurable objective, bounded retrieval and acceptance, separate attempt counters, preserve lineage. At failure analyze cause and size, split only meaningful and within depth, otherwise blocker. Checkpoint before context exhaustion and resume via operation cwal alone.

## Completion evidence

Attempt 1/1; failures 0; parent R6 failures 5 preserved.

Implementation (`runtime/v3/watchdog.go`):
1. Removed the unconditional `noProgressDet.RecordProgress()` at the end of `MonitorSession`; absence of a detected cycle no longer counts as progress.
2. `ingestEvents` now returns the number of newly ingested completed tool events. Seen-marking was moved after the completeness check, so an incomplete tool is no longer deduplicated before it completes and is ingested exactly once when output/status appears.
3. Added `sessionActivityFingerprint` (message count, latest message created/streamed/completed timing, session updated/idle timing). Progress is recorded only for new completed events or an advancing fingerprint; the first observation establishes the baseline.
4. `MonitorSessionContinuous` therefore accumulates elapsed time across unchanged polls and surfaces the typed no-progress error instead of polling until cancellation.

Regression evidence (tests fail against the pre-fix `watchdog.go` and pass after):
- `TestMonitorSessionNoProgressTripsOnRepeatedUnchangedPolls`: repeated 2ms polls under a 10ms threshold return `LoopDetectionError{Detection: "no_progress"}`; pre-fix returned nil forever.
- `TestMonitorSessionActivityResetsNoProgress`: advancing session timing resets the clock; a later stalled poll trips.
- `TestIngestEventsDefersSeenUntilComplete`: incomplete tool is not marked seen; the completed event is recorded once and deduplicated thereafter.
- `TestMonitorSessionContinuousSurfacesNoProgress`: 1ms polls under a 20ms threshold return no-progress well before the 2s context deadline; pre-fix returned the context-deadline error after 2s.

Acceptance evidence:
1. Progress recorded only for new completed events or an advancing activity fingerprint.
2. Unchanged exports trip typed no-progress after the threshold.
3. New events/timestamps reset the clock without tripping.
4. Continuous monitoring returns the typed no-progress error; cancellation, terminal-outcome and cycle behavior unchanged.
5. Deterministic regression tests prove pre-fix failure and post-fix success; focused race suite passes (1.580s), full deterministic suite passes with race detection (8.637s + 1.014s), no skips; `go vet` clean.
6. One implementation file, one new test file, one existing fixture reset (`watchdog_typed_errors_test.go`) plus workflow records.
7. Published as CP66 with a coherent non-force commit; exact remote SHA verified after push.

No live sessions, model launches or self-certification. Independent readiness gates retained.
