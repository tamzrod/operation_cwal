# In-flight completed-request telemetry gate

Parent: V3-P001-R6
Depth: 3 (sibling of telemetry integration, session outcome, overflow protection, identity regression, budget sync, terminal outcome schema, watchdog no-progress)
Status: COMPLETE
Baseline: 2b9dc42 (CP66)
Authority: CP59 state/handoff.
Attempts: 1; failures: 0. Parent failures 5 retained. Unique attempt before execution; account exactly once. Analyze failure and task size; no identical retry; respect threshold 3 and depth limit.

Objective: Fix the session-level terminal-outcome gate that makes completed-request delayed feedback unreachable for in-flight sessions. `GetCompletedRequestTelemetryAt` rejects any export whose `Session.Info.outcome` is not one of the terminal literals. In the pinned OpenCode v2.2.5 schema the outcome field is absent until the session reaches a terminal transition, so during `executeMicrotask` (which extracts telemetry before monitoring the same session to completion) the outcome is normally absent and every extraction returns INVALID. The warning/trip branches therefore only run for sessions that had already ended. Completed-request evidence belongs to a finished assistant message (`time.completed > 0` and persisted tokens), not to session terminality. A present but unsupported outcome (legacy `completed`/`error`, `running`, arbitrary) remains a schema violation and must still fail closed.

Information boundary: `runtime/v3/completed_request_telemetry.go` outcome gate, existing completed-request tests and the `executeMicrotask` call ordering in `cmd/cwal-runtime/main.go` (read-only context). 4K working estimate; 16K warning, 20K target; reserve checkpoint capacity. No historical session enumeration, no live sessions or model launches.

Acceptance:
1. An export with absent session outcome and a fresh completed assistant message yields available, fresh, enforceable completed-request telemetry.
2. Terminal outcomes `succeeded`, `failed`, `interrupted` remain accepted.
3. Present unsupported outcomes (`running`, legacy `completed`, legacy `error`, `unknown`) remain explicit INVALID failures with a schema-outcome error.
4. Exports with absent outcome and no completed assistant message still return non-available telemetry without error (delayed feedback not yet known), not a false success or false occupancy.
5. Stale/future completion handling and all existing validity checks are unchanged.
6. Deterministic tests cover in-flight acceptance, unsupported-outcome rejection and the no-completed-message case; focused race tests and full deterministic suite once if safe.
7. Implementation file plus tests plus workflow records; publish one coherent non-force checkpoint and verify exact remote SHA.

Continuation: after success independently derive the next bounded correction under PLAN/EXECUTE using current code and known roadmap gaps. No routine owner acknowledgement. Separate independent evaluator/fixture and live-trial gates remain binding. Do not expand permissions. Each next task one measurable objective, bounded retrieval and acceptance, separate attempt counters, preserve lineage. At failure analyze cause and size, split only meaningful and within depth, otherwise blocker. Checkpoint before context exhaustion and resume via operation cwal alone.

## Completion evidence

Outcome: COMPLETE. Attempt 1/1; failures 0. Parent R6 failures 5 preserved.

Implementation:
- `GetCompletedRequestTelemetryAt` now rejects only *present* unsupported session outcomes (`export.Info.Outcome != "" && !IsTerminalSessionOutcome(...)`). Absent outcome is accepted as in flight, matching the pinned v2.2.5 schema where the field is absent until a terminal transition.
- A present but unsupported value (`running`, legacy `completed`, legacy `error`, `unknown`, arbitrary) still fails closed with an explicit `INVALID ... schema-invalid session outcome %q` error.
- Per-message `time.completed > 0` plus persisted token validity remain the completion evidence; staleness, future-timestamp, identity, counter and overflow checks are unchanged.
- This supersedes CP62's session-level terminal gate while preserving its fail-closed intent for present invalid values.

Tests:
- `TestCompletedRequestTelemetryRejectsUnsupportedPresentOutcome`: present unsupported values rejected with the schema-invalid diagnostic identifying the value.
- `TestCompletedRequestTelemetryAcceptsAbsentOutcomeForInFlightSession`: absent outcome plus fresh completed assistant message yields available, fresh, enforceable trip telemetry.
- `TestCompletedRequestTelemetryAbsentOutcomeWithoutCompletedMessageIsUnavailable`: absent outcome with no completed message returns non-available telemetry without error and a non-enforceable UNKNOWN decision.
- `TestCompletedRequestTelemetryAcceptsTerminalOutcomes` retained: `succeeded`, `failed`, `interrupted` still accepted.
- Integration subtest renamed to `unsupported_session_outcome_rejected` to reflect that `running` is schema-unsupported, not an in-flight value.

Verification:
- Pre-fix evidence: against baseline `2b9dc42`, all three new/updated tests fail (`session outcome is "", expected terminal outcome...` for both absent-outcome cases; old diagnostic for present unsupported values). After fix they pass.
- Focused race run: `go test -race -count=1 -run 'CompletedRequestTelemetry' ./...` passes (1.020s + 1.014s).
- Full deterministic suite with race detection passes (14.120s + 1.015s), no skips.
- `go vet ./...` clean.

Scope: runtime implementation, unit/integration tests, workflow records. No live sessions, model launches, child sessions or self-certification. Independent readiness gates retained.
