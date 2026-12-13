# Budget gate alignment with completed-request telemetry

Parent: V3-P001-R6
Depth: 3 (sibling of in-flight telemetry gate, terminal outcome schema, watchdog no-progress, budget sync, overflow protection, identity regression, session outcome, telemetry integration)
Status: COMPLETE
Baseline: e9dc3f8 (CP67)
Authority: CP59 state/handoff.
Attempts: 1; failures: 0. Parent failures 5 retained. Unique attempt before execution; account exactly once. Analyze failure and task size; no identical retry; respect threshold 3 and depth limit.

Objective: Align the pre-execution budget gate in `executeMicrotask` with the verified telemetry model. Defect: `CheckContextBudget` calls `GetSessionContextOccupancy`, which is fail-closed UNKNOWN by design (CP51/CP52: per-request live occupancy is not available in the OpenCode export format and must never be estimated). Therefore every normal execution returns an error at the budget gate, making the CP63 completed-request delayed-feedback evaluation (warning/trip) unreachable in the production path. The roadmap's verified telemetry is completed-request delayed feedback; the pre-execution gate must consume it instead of demanding unavailable live occupancy.

Correction:
1. Add `CheckCompletedRequestBudget(ctx, sessionID)` to `OpenCodeAdapter`: extract completed-request telemetry and evaluate against the controller budget using the same 16K warning / 20K trip thresholds. Fresh telemetry at/above target returns exceeded (fail closed); fresh telemetry below target returns within budget; stale/missing/unavailable telemetry returns not-exceeded with an explicit non-enforceable reason (delayed feedback not yet known must not block, matching CP63 semantics). Present unsupported session outcomes remain INVALID errors (fail closed).
2. `executeMicrotask` replaces the `CheckContextBudget` pre-check with `CheckCompletedRequestBudget`; the subsequent `EvaluateCompletedRequest` decision switch remains as the authoritative warning/trip handling.
3. `CheckContextBudget` and `GetSessionContextOccupancy` remain unchanged and still fail closed for live occupancy; they are no longer called in the production execution path.

Information boundary: `runtime/v3/opencode_adapter.go`, `runtime/v3/cmd/cwal-runtime/main.go`, existing telemetry tests (read-only context). 4K working estimate; 16K warning, 20K target; reserve checkpoint capacity. No historical session enumeration, no live sessions or model launches.

Acceptance:
1. Fresh completed-request telemetry below target yields within-budget and execution proceeds.
2. Fresh completed-request telemetry at/above target yields exceeded and blocks execution (fail closed).
3. Stale or missing completed-request telemetry yields not-exceeded with explicit non-enforceable reason; execution is not blocked by unavailable delayed feedback.
4. Present unsupported session outcome yields an explicit INVALID error (fail closed).
5. `CheckContextBudget`/`GetSessionContextOccupancy` behavior unchanged (still fail closed for live occupancy); no conservative estimation reintroduced.
6. Deterministic fake-runner tests cover all four cases against the production adapter method; focused race tests then full deterministic suite once if safe.
7. Implementation plus tests plus workflow records; publish one coherent non-force checkpoint and verify exact remote SHA.

Continuation: after success independently derive the next bounded correction under PLAN/EXECUTE using current code and known roadmap gaps. No routine owner acknowledgement. Separate independent evaluator/fixture and live-trial gates remain binding. Do not expand permissions. Each next task one measurable objective, bounded retrieval and acceptance, separate attempt counters, preserve lineage. At failure analyze cause and size, split only meaningful and within depth, otherwise blocker. Checkpoint before context exhaustion and resume via operation cwal alone.

## Completion evidence

Outcome: COMPLETE. Attempt 1/1; failures 0. Parent R6 failures 5 preserved.

Implementation:
- Added `CheckCompletedRequestBudget(ctx, sessionID)` to `OpenCodeAdapter` with a `CompletedRequestBudgetResult` carrying WithinBudget, Enforceable, Occupancy, MessageID, Age and Reason. Fresh telemetry at/above target fails closed; fresh below-target passes; stale/missing telemetry passes explicitly non-enforceable; present unsupported outcomes remain INVALID errors.
- `executeMicrotask` now calls `CheckCompletedRequestBudget` instead of `CheckContextBudget`, making the CP63 delayed-feedback evaluation reachable in the production path. The subsequent `EvaluateCompletedRequest` switch remains authoritative for warning/trip handling.
- `CheckContextBudget`/`GetSessionContextOccupancy` unchanged and still fail closed for live occupancy; documented as not the pre-execution gate. No conservative estimation reintroduced.

Tests:
- `TestCheckCompletedRequestBudget`: 6 subtests (below-target allow, at-target block, stale non-blocking non-enforceable, missing non-blocking non-enforceable, unsupported outcome INVALID fail-closed, warning threshold reported but not blocking).
- `TestCheckContextBudgetStillFailsClosed`: legacy gate still returns explicit UNKNOWN and never within-budget.
- `TestExecuteMicrotaskBudgetGateIntegration`: trip blocks before monitoring and the authoritative decision switch agrees; unavailable feedback proceeds non-enforceable.

Verification:
- Focused race run passes (1.016s). Full deterministic suite with race detection passes (7.116s + 1.017s), no skips. `go vet ./...` clean.
- One implementation defect found and fixed during the slice: the result struct defaulted WithinBudget to false, which would have blocked execution on unavailable feedback; corrected to default true with explicit non-enforceable reason before the gate tests passed.

Scope: runtime implementation, unit/integration tests, workflow records. No live sessions, model launches, child sessions or self-certification. Independent readiness gates retained.