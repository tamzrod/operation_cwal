# V3-P001-R6-TELEMETRY-INTEGRATION-COVERAGE

## Objective
Add integration test coverage for the telemetry extraction and evaluation path in `executeMicrotask()` to verify that CP72's consolidation works correctly end-to-end.

## Context
CP72 consolidated redundant completed-request telemetry extraction in `runtime/v3/cmd/cwal-runtime/main.go` lines 345-394. The execution path now:
1. Extracts telemetry once at line 353 via `GetCompletedRequestTelemetry`
2. Uses that same instance for budget gate check at line 362 via `EvaluateCompletedRequestBudget`
3. Uses the same instance for delayed-feedback evaluation at line 375 via `EvaluateCompletedRequest`

However, existing tests only exercise these components in isolation:
- `telemetry_integration_test.go` tests telemetry extraction and evaluation separately
- `budget_gate_test.go` tests budget gate logic separately

No test currently verifies the actual integration path in `executeMicrotask()` where all three operations use the same telemetry instance. This creates a coverage gap for the CP72 consolidation.

## Scope
Bounded test addition within `runtime/v3/cmd/cwal-runtime/`. No changes to:
- Production code in `main.go`
- Telemetry extraction logic
- Budget evaluation logic
- Adapter API contracts

## Acceptance Criteria
1. New test exercises the actual `executeMicrotask()` function with telemetry integration
2. Test verifies telemetry is extracted only once per execution
3. Test verifies both budget gate and delayed-feedback evaluation use consistent telemetry
4. Test covers at least one scenario where telemetry affects execution flow (e.g., trip threshold blocks execution)
5. All existing tests continue to pass
6. Race-enabled test suite passes

## Required Tests
- New integration test in `main_test.go` or new file `telemetry_execution_integration_test.go`
- Test should use fake command runner to inject deterministic session exports
- Test should verify the complete execution path from telemetry extraction through budget enforcement

## Implementation Approach
1. Create a test that sets up a Runtime with a fake adapter and controller
2. Inject a session export with known telemetry values
3. Call `executeMicrotask()` (or a testable wrapper) with the session ID
4. Verify the execution completes or fails as expected based on telemetry
5. Optionally add instrumentation to count telemetry extraction calls (if easily addable without production changes)

## Dependencies
None. This is a test-only addition that improves coverage without changing behavior.

## Risk Assessment
**Low risk**: Test-only change with no production code modifications. Improves confidence in CP72 consolidation.

## Authority
Autonomous execution under CP59 owner clarification. Bounded corrective unit within approved runtime-first roadmap scope.