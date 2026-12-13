# Legacy unverified occupancy enforcement semantics

Parent: V3-P001-R6
Depth: 3 (sibling of watchdog event schema, budget gate alignment, in-flight telemetry gate, terminal outcome schema, watchdog no-progress, budget sync, overflow protection, identity regression, session outcome, telemetry integration)
Status: TASK_COMPLETE
Baseline: 6c2b323 (CP69)
Authority: CP59 state/handoff.
Attempts: 1; failures: 0. Parent failures 5 retained. Unique attempt before execution; account exactly once. Analyze failure and task size; no identical retry; respect threshold 3 and depth limit.

## Completion evidence (2026-12-13)

Implementation:
1. `TrackSessionOccupancy` (context_budget_enforcer.go): records caller-provided occupancy as `IsVerified: false`; never updates `budget.CurrentTokens`; doc comment states diagnostic-only semantics and that enforcement is exclusively via the certified completed-request path. Unknown-telemetry fail-closed check preserved.
2. `SetTelemetryKnown`: doc comment clarifies live occupancy is never verified in v2.2.5 exports and production routines must not flip the flag.
3. `validateBudgetEnforcer` (cmd/cwal-runtime/main.go): removed global flip + fake tracking; now validates structurally (`ValidateIntegration`) and smoke-tests the certified path with parameter-based synthetic telemetry (`EvaluateCompletedRequest(nil)` → UNKNOWN), read-only against global state.
4. `Controller.ExecuteMicrotask` (controller.go): legacy `CanExecute()` gate removed from the state transition; documented that enforcement belongs to the execution path's certified delayed-feedback gate (CP68). Controller remains a deterministic state machine.
5. `PublishAtomicCheckpoint` (atomic_checkpoint.go): `CanExecute()` gate removed; publication integrity enforced by single-writer + remote SHA verification; documented.

Regression evidence (tests fail against baseline 6c2b323, pass after fix — verified in a temporary worktree):
- TestTrackSessionOccupancyNeverEntersEnforcementState: pre-fix, unverified 30K occupancy blocked execution ("context budget exceeded: 30000 >= 20000"), triggered warning, and was laundered as IsVerified=true.
- TestExecuteMicrotaskNotBudgetGatedOnUnknownLiveOccupancy: pre-fix, ExecuteMicrotask failed with "context telemetry unknown" — every execution blocked without the fake validation flip.
- TestContextBudgetEnforcerWarningThreshold / TestContextBudgetEnforcerBudgetStatus: pre-fix, unverified tracking drove IsWarning and current_tokens=8000.

Acceptance verification:
1. Unverified tracking records IsVerified=false; CurrentTokens/CanExecute/IsWarning unaffected — TestTrackSessionOccupancyNeverEntersEnforcementState, updated SessionOccupancy/WarningThreshold/BudgetStatus tests.
2. validateBudgetEnforcer performs no global mutation — flip removed; enforcer starts and remains unknown-telemetry in production paths.
3. Controller transitions on authority + validity alone; blocked/invalid states still fail (existing TestBlockedStateExecutionPrevented passes).
4. PublishAtomicCheckpoint no longer budget-gated; single-writer + SHA verification remain (TestCheckpointPublication, TestRemoteSHAVerification pass).
5. ContextBudget fail-closed contract preserved — TestContextBudgetInterface unchanged and passing.
6. Certified enforcement path unchanged — EvaluateCompletedRequest/CheckCompletedRequestBudget/CP68 gate tests pass unmodified (full suite green).
7. Focused race suite 1.027s; full race suite 6.230s + 1.012s; gofmt clean; go vet clean.
8. One coherent non-force checkpoint published with verified exact remote SHA (see CP70 record).

Objective: Align the legacy `CurrentTokens`/`CanExecute()` enforcement path with the verified telemetry model (CP51/CP52/CP68). Defect cluster: (1) production startup validation `validateBudgetEnforcer` calls `SetTelemetryKnown(true)` with fake data ("test-session", 1000, 500), permanently flipping the enforcer's global fail-closed telemetry flag and discarding the CP51/CP52 contract that live/pre-request occupancy is UNKNOWN in the OpenCode v2.2.5 export format; (2) `TrackSessionOccupancy` marks arbitrary caller-provided counts as `IsVerified: true` ("Mark as verified since we're tracking it" — circular), conflates completion tokens with prompt occupancy (the certified formula input+cache.read+cache.write excludes output tokens), and feeds the result into `budget.CurrentTokens`; (3) both production gates — `Controller.ExecuteMicrotask` (Phase 4) and `AtomicCheckpoint.PublishAtomicCheckpoint` (Phase 6) — enforce via `CanExecute()` against that unverified state, currently passing only because of the fake validation flip. If unverified tracking had reached target, production execution would block on garbage; conversely the fail-closed UNKNOWN contract is silently discarded.

Correction:
1. `TrackSessionOccupancy`: record caller-provided occupancy as an unverified observation (`IsVerified: false`); never update `budget.CurrentTokens` from unverified data. Doc comment: diagnostic record only; enforcement is exclusively via the certified completed-request path (`EvaluateCompletedRequest`/`CheckCompletedRequestBudget`). Keep the unknown-telemetry fail-closed check (existing contract).
2. `validateBudgetEnforcer`: remove the global flip and fake tracking. Validate structurally (`ValidateIntegration`) and smoke-test the certified completed-request evaluation path with parameter-based synthetic telemetry (read-only against global state).
3. `Controller.ExecuteMicrotask`: remove the legacy `CanExecute()` gate from the state transition; document that context budget enforcement is the execution path's responsibility via the certified delayed-feedback gate (CP68), because live occupancy is UNKNOWN and the controller has no verified signal. The controller remains a deterministic state machine (authority + transition validity).
4. `PublishAtomicCheckpoint`: remove the `CanExecute()` gate from publication; document that publication integrity is enforced by single-writer + remote SHA verification, and budget enforcement happens at execution time via the certified gate.
5. `SetTelemetryKnown`: keep for tests/diagnostics; clarify in its doc comment that live occupancy is never verified in the v2.2.5 export format and the flag must not be flipped by production routines.
6. Update tests encoding the defective semantics: warning-threshold and budget-status tests move to asserting unverified tracking never enters enforcement state; add regression tests for corrected semantics.

Information boundary: `runtime/v3/context_budget_enforcer.go`, `runtime/v3/controller.go`, `runtime/v3/atomic_checkpoint.go`, `runtime/v3/cmd/cwal-runtime/main.go` (validateBudgetEnforcer only), affected tests, pinned schema knowledge from CP55/CP65/CP68 (read-only context). 4K working estimate; 16K warning, 20K target; reserve checkpoint capacity. No historical session enumeration, no live sessions or model launches.

Acceptance:
1. `TrackSessionOccupancy` records `IsVerified: false` and leaves `budget.CurrentTokens`/`CanExecute()`/`IsWarning()` unaffected by unverified data.
2. `validateBudgetEnforcer` performs no global state mutation; the enforcer's fail-closed unknown-telemetry flag remains true after startup validation.
3. `Controller.ExecuteMicrotask` transitions on authority + validity alone; a valid-authority controller with no telemetry flip can execute (state machine), while blocked/invalid states still fail.
4. `PublishAtomicCheckpoint` no longer gates on live occupancy; single-writer and remote SHA verification remain.
5. `ContextBudget` fail-closed contract preserved: `CanExecute`/`UpdateTokens`/`RemainingTokens`/`Utilization` still fail closed on unknown telemetry (TestContextBudgetInterface unchanged and passing).
6. Certified enforcement path unchanged: `EvaluateCompletedRequest`, `CheckCompletedRequestBudget`, CP68 gate tests all pass unmodified.
7. Deterministic fake-runner tests cover corrected semantics; focused race tests then full deterministic suite once if safe.
8. Implementation plus tests plus workflow records; publish one coherent non-force checkpoint and verify exact remote SHA.

Continuation: after success independently derive the next bounded correction under PLAN/EXECUTE using current code and known roadmap gaps. No routine owner acknowledgement. Separate independent evaluator/fixture and live-trial gates remain binding. Do not expand permissions. Each next task one measurable objective, bounded retrieval and acceptance, separate attempt counters, preserve lineage. At failure analyze cause and size, split only meaningful and within depth, otherwise blocker. Checkpoint before context exhaustion and resume via operation cwal alone.