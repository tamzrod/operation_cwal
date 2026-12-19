# V3-P001-R6-TELEMETRY-CONSOLIDATION

## Objective
Consolidate redundant completed-request telemetry extraction in the runtime execution path to eliminate duplicate API calls and ensure consistent telemetry state.

## Context
CP71 session export shape verification complete. Source review of `runtime/v3/cmd/cwal-runtime/main.go` lines 345-403 reveals that completed-request telemetry is extracted twice during microtask execution:

1. **Line 356**: `CheckCompletedRequestBudget(budgetCtx, sessionID)` internally calls `GetCompletedRequestTelemetry` to evaluate the budget gate
2. **Line 378**: `GetCompletedRequestTelemetry(telemetryCtx, sessionID)` is called again explicitly for delayed-feedback evaluation

Both calls fetch the same session export from the OpenCode API within the same execution flow, creating:
- **Redundant API calls**: Two exports instead of one for the same session state
- **Potential inconsistency**: If the session state changes between calls (e.g., new messages arrive), the two telemetry extractions could differ
- **Inefficiency**: Unnecessary network and parsing overhead

## Scope
Bounded correction within `runtime/v3/cmd/cwal-runtime/main.go` execution path. No changes to:
- Telemetry extraction logic in `completed_request_telemetry.go`
- Budget evaluation logic in `context_budget_enforcer.go`
- Adapter API contracts
- Watchdog or monitoring behavior

## Acceptance Criteria
1. Single telemetry extraction per microtask execution
2. Both budget gate check and delayed-feedback evaluation use the same telemetry instance
3. All existing tests continue to pass
4. No regression in budget enforcement behavior
5. Race-enabled test suite passes

## Required Tests
- Existing telemetry integration tests must pass without modification
- Existing budget gate tests must pass without modification
- New test verifying single extraction (optional, if easily addable)

## Implementation Approach
Refactor the execution path to:
1. Extract telemetry once at the start of the budget/feedback section
2. Pass the extracted telemetry to both the budget gate check and the delayed-feedback evaluation
3. Preserve existing error handling and logging behavior
4. Maintain the same decision logic and enforcement semantics

## Dependencies
None. This is an independent optimization that improves efficiency without changing behavior.

## Risk Assessment
**Low risk**: The correction consolidates existing logic without changing semantics. Both code paths already extract the same telemetry; this simply avoids doing it twice.

## Authority
Autonomous execution under CP59 owner clarification. Bounded corrective unit within approved runtime-first roadmap scope.
