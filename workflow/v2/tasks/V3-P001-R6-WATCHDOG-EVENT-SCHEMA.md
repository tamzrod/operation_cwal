# Watchdog event ingestion schema alignment

Parent: V3-P001-R6
Depth: 3 (sibling of budget gate alignment, in-flight telemetry gate, terminal outcome schema, watchdog no-progress, budget sync, overflow protection, identity regression, session outcome, telemetry integration)
Status: TASK_COMPLETE
Baseline: a4e2abb (CP68)
Authority: CP59 state/handoff.
Attempts: 1; failures: 0. Parent failures 5 retained. Unique attempt before execution; account exactly once. Analyze failure and task size; no identical retry; respect threshold 3 and depth limit.

## Completion evidence (2026-12-13)

Implementation: `Watchdog.ingestEvents` rewritten to parse pinned v2.2.5 assistant content as an array of typed parts; tool parts ingested only when `state.status` is `completed` or `error`; event IDs from the part `id` (callID) with deterministic fallback `msgID-name-partIndex`; CP66 deferred-seen semantics preserved (seen marked only after completeness); legacy object-shaped `{"tools":[...]}` content skipped, never guessed; new `summarizeToolStateOutput` helper renders completed content or error for cycle detection. All legacy fixtures migrated to the pinned schema shape across watchdog_test.go, watchdog_typed_errors_test.go, watchdog_interrupt_integration_test.go, watchdog_outcome_propagation_test.go, watchdog_no_progress_test.go.

Acceptance verification:
1. Pinned-shape export ingests exactly one event per completed tool part and feeds the cycle detector — TestIngestEventsPinnedSchemaShape, TestIngestEventsExactCycleThroughProductionPath.
2. Incomplete/pending parts not ingested; ingested exactly once when complete later — TestIngestEventsStreamingStateIncomplete (streaming/running skipped, completed-once on next export).
3. Repeated identical completed invocations trigger exact-cycle detection through the production path — TestIngestEventsExactCycleThroughProductionPath.
4. Malformed/non-array content skipped without error, no events invented — TestIngestEventsMalformedContentSkipped (string, object, non-object array, parts-without-tools shapes). In-slice fix: original fixture used `not json`, which cannot survive export marshaling (a structurally invalid export fails to parse before ingestion); replaced with reachable valid-JSON non-array shapes hitting the same unmarshal skip branch.
5. Existing watchdog tests remain passing — full migrated suite green.
6. Deterministic fake-runner tests; focused race then full suite once — TestIngestEvents* 8 tests, focused 1.081s; broader watchdog focus 1.862s; full race suite 6.363s + 1.015s; gofmt clean; go vet clean.
7. One coherent non-force checkpoint published with verified exact remote SHA (see CP69 record).

Error-state evidence: TestIngestEventsErrorStateIsCompletedEvidence proves `error` states are completed evidence. Missing-callID fallback dedup: TestIngestEventsMissingCallIDFallback. Progress on new completed event: TestIngestEventsProgressOnNewCompletedEvent.

Objective: Align watchdog event ingestion with the pinned OpenCode v2.2.5 export schema. Defect: `Watchdog.ingestEvents` parses assistant message content as a JSON object with a `tools` array of `{id, name, input, status/output}` entries. The pinned v2.2.5 schema represents assistant content as an array of typed parts (text/reasoning/tool parts), where tool parts carry `type: "tool"`, a tool `callID`, and tool state under the part's `state` object (`status`, `input`, `output`). As written, ingestion never matches real exports: no tool events are ever ingested, so cycle detection, normalized repetition and event-driven progress recording are unreachable in production, and loop detection relies solely on the activity fingerprint.

Correction:
1. Rewrite `ingestEvents` to parse assistant content as a JSON array of parts; extract tool parts by `type == "tool"`.
2. Derive stable event IDs from the part's `callID` (fallback: message ID + tool name + part index), preserving CP66 deferred-seen semantics (mark seen only after completeness).
3. Treat a tool part as complete when its state has a terminal status (`completed`, `error`) or non-nil output; incomplete/pending parts are skipped and ingested once complete.
4. Record read-only classification from the tool name as today; keep negative-control behavior unchanged.
5. Retain backward compatibility only if it does not weaken fail-closed semantics: unknown/malformed content is skipped, never guessed.

Information boundary: `runtime/v3/watchdog.go` ingestEvents and its tests, pinned schema knowledge from CP55/CP65 (read-only context). 4K working estimate; 16K warning, 20K target; reserve checkpoint capacity. No historical session enumeration, no live sessions or model launches.

Acceptance:
1. A v2.2.5-shaped export with completed tool parts ingests exactly one event per completed tool part and feeds the cycle detector.
2. Incomplete/pending tool parts are not ingested and are ingested exactly once when they complete in a later export (CP66 semantics preserved).
3. Repeated identical completed tool invocations across messages trigger exact-cycle detection through the production ingestion path.
4. Malformed or non-array content is skipped without error; no events invented.
5. Existing watchdog tests (no-progress, cancellation, interrupt integration, negative controls) remain passing.
6. Deterministic fake-runner tests cover all cases; focused race tests then full deterministic suite once if safe.
7. Implementation plus tests plus workflow records; publish one coherent non-force checkpoint and verify exact remote SHA.

Continuation: after success independently derive the next bounded correction under PLAN/EXECUTE using current code and known roadmap gaps. No routine owner acknowledgement. Separate independent evaluator/fixture and live-trial gates remain binding. Do not expand permissions. Each next task one measurable objective, bounded retrieval and acceptance, separate attempt counters, preserve lineage. At failure analyze cause and size, split only meaningful and within depth, otherwise blocker. Checkpoint before context exhaustion and resume via operation cwal alone.