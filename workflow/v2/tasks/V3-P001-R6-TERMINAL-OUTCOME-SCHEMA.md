# Terminal outcome schema alignment

Parent: V3-P001-R6
Depth: 3 (sibling of telemetry integration, session outcome, overflow protection, identity regression, budget sync)
Status: COMPLETE
Baseline: c396813 (CP64)
Authority: CP59 state/handoff.
Attempts: 1; failures: 0. Parent failures 5 retained. Unique attempt before execution; account exactly once. Analyze failure and task size; no identical retry; respect threshold 3 and depth limit.

Objective: Align session terminal-outcome interpretation with the verified OpenCode v2.2.5 export schema. The pinned source (`anomalyco/opencode` v2.2.5, commit `9bbb8ce18c80f099e0e448775f59d965ead40a21`, `packages/schema/src/session.ts` `Session.Info.outcome`) defines exactly `succeeded | failed | interrupted`; the outcome field is absent until a terminal transition. The runtime currently tests for `"completed"` (not produced by this schema) in completed-request telemetry and quiescence checks, and for `"completed"`/`"error"` in continuous monitoring. Consequences: successful sessions are rejected as non-terminal by telemetry and quiescence, and continuous monitoring never terminates on `succeeded`/`failed`. Introduce one canonical classifier for the verified literals and use it at every enforcement point.

Evidence (pinned, read-only): `packages/schema/src/session.ts` lines 32-49 (`outcome: Schema.Literals(["succeeded", "failed", "interrupted"]).pipe(optional)`); `packages/schema/src/session-message.ts` `Idle.outcome` uses the same literals; `packages/protocol/src/groups/session.ts` exports `Session.Info` unchanged through `PublicSessionInfo`; `packages/core/src/session/transfer.ts` returns `info` and settled `messages` directly. `time.completed` is epoch milliseconds (`DateTimeUtcFromMillis`), matching the existing `int64` parse.

Information boundary: `runtime/v3/session_outcome.go` (new classifier), `context`/`adapter`/`watchdog` terminal checks, and deterministic tests using fake command runners. 4K working estimate; 16K warning, 20K target; reserve checkpoint capacity. No historical session enumeration, no live sessions or model launches.

Acceptance:
1. One canonical classifier recognizes only `succeeded`, `failed`, `interrupted` as terminal and treats absent/legacy/unknown values as non-terminal.
2. Completed-request telemetry accepts all three verified terminal outcomes and rejects `running`, `completed`, `error`, `unknown`, empty.
3. Quiescence accepts all three verified terminal outcomes when inactive and fails closed for non-terminal/legacy values.
4. Continuous monitoring returns nil for `succeeded`, a failure error for `failed`, an interruption error for `interrupted`, and keeps polling for unknown/legacy values until cancellation.
5. Deterministic regression tests cover the verified literals and the removed legacy literals; all existing tests pass.
6. Focused race tests, full deterministic suite once if safe, record skips and actual status.
7. Implementation files plus workflow records; publish one coherent non-force checkpoint and verify exact remote SHA.

Continuation: after success independently derive the next bounded correction under PLAN/EXECUTE using current code and known roadmap gaps. No routine owner acknowledgement. Separate independent evaluator/fixture and live-trial gates remain binding. Do not expand permissions.

## Completion evidence

Attempt 1/1; failures 0; parent R6 failures 5 preserved.

Implementation:
1. `runtime/v3/session_outcome.go` (new): canonical classifier `IsTerminalSessionOutcome` plus `SessionOutcomeSucceeded`/`Failed`/`Interrupted` constants. Only the three verified v2.2.5 literals are terminal; absent, `completed`, `error`, `running` and unknown values are non-terminal (fail closed).
2. `runtime/v3/completed_request_telemetry.go`: terminal-outcome gate now uses the classifier, so `succeeded` and `failed` are accepted alongside `interrupted`; legacy/unknown values return the explicit non-terminal INVALID error.
3. `runtime/v3/opencode_adapter.go`: `IsSessionQuiescent` uses the classifier, accepting all three verified terminal outcomes when the session is inactive and remaining non-quiescent for legacy/absent values.
4. `runtime/v3/watchdog.go`: `MonitorSessionContinuous` terminal switch uses the classifier — `succeeded` returns nil, `failed` returns a failure error, `interrupted` returns an interruption error, and legacy/unknown values keep polling until cancellation.
5. Fixtures across `completed_request_telemetry_test.go`, `session_outcome_test.go` (new), `watchdog_terminal_outcome_test.go`, `watchdog_test.go`, `watchdog_cancellation_test.go`, `watchdog_outcome_propagation_test.go`, `watchdog_typed_errors_test.go` and `cmd/cwal-runtime/telemetry_integration_test.go` updated from legacy `completed` to schema-verified values.

Acceptance evidence:
1. Classifier table test covers `succeeded`/`failed`/`interrupted` terminal and `running`/`completed`/`error`/`unknown`/empty non-terminal.
2. Telemetry test accepts all three terminal literals and rejects `running`, legacy `completed`, legacy `error`, `unknown`, empty.
3. Quiescence schema test proves all three terminal literals quiescent when inactive, legacy/absent non-quiescent, and active sessions never quiescent.
4. Continuous-monitoring tests prove `succeeded` nil, `failed` failure error, `interrupted` interruption error, and legacy values continue polling (rewritten legacy-not-terminal regression test).
5. Focused race tests pass (1.043s); full deterministic suite passes with race detection (5.725s + 1.013s), no skips.
6. Verification used only the pinned read-only upstream source at commit `9bbb8ce18c80f099e0e448775f59d965ead40a21`; no live sessions or model launches.

Published as CP65 with a coherent non-force commit; exact remote SHA verified after push.
