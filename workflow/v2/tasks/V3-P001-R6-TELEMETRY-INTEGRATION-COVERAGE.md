# V3-P001-R6-TELEMETRY-INTEGRATION-COVERAGE

## Task ID
V3-P001-R6-TELEMETRY-INTEGRATION-COVERAGE

## Parent
V3-P001-R6 (Resume controlled methodology training)

## Role
Bounded test coverage implementer; independent readiness gate retained

## Objective and package scope reference
Extend telemetry execution integration test coverage in `runtime/v3/cmd/cwal-runtime/telemetry_execution_integration_test.go` to verify the complete delayed-feedback integration path in `executeMicrotask()`, including within-budget, stale, and missing telemetry scenarios that currently lack end-to-end coverage. Package V3-P001, branch v3-preparation.

## Allowed paths / prohibited actions
- **Allowed**: `runtime/v3/cmd/cwal-runtime/telemetry_execution_integration_test.go`
- **Prohibited**: Production code changes, watchdog modifications, adapter changes, budget enforcer changes, live sessions, model launches, permission escalation

## Dependencies / required source entry points
- `runtime/v3/cmd/cwal-runtime/main.go:executeMicrotask()` (lines 338-488)
- `runtime/v3/cmd/cwal-runtime/telemetry_execution_integration_test.go` (existing test file)
- `runtime/v3/completed_request_telemetry.go` (telemetry extraction)
- `runtime/v3/context_budget_enforcer.go` (budget evaluation)

## Acceptance criteria / verification commands / evidence
1. **Within-budget telemetry allows execution to proceed past budget gate**: Test verifies that fresh telemetry below warning threshold passes both budget gate and delayed-feedback evaluation, allowing execution to reach monitoring phase
2. **Stale telemetry is explicitly non-enforceable and does not block execution**: Test verifies that stale telemetry (age > 60s) results in non-enforceable budget gate and unknown/stale delayed-feedback decision, but execution proceeds
3. **Missing telemetry is explicitly non-enforceable and does not block execution**: Test verifies that missing telemetry (no completed assistant messages) results in non-enforceable budget gate and unknown delayed-feedback decision, but execution proceeds
4. **All existing tests continue to pass**: Full race-enabled test suite passes without regression
5. **`go vet` and `gofmt` clean**: No static analysis or formatting issues

**Verification commands**:
```bash
cd runtime/v3 && go test -v ./cmd/cwal-runtime -run TestTelemetryExecutionIntegration
cd runtime/v3 && go test -race ./cmd/cwal-runtime
cd runtime/v3 && go vet ./cmd/cwal-runtime
gofmt -l cmd/cwal-runtime/telemetry_execution_integration_test.go
```

**Evidence**: Test output showing all new subtests pass, full suite passes with race detection, clean vet and fmt results.

## Publication and continuation authority
ARMED_AUTONOMOUS under CP59 owner clarification. Bounded corrective microtask within R6 scope. Publish coherent non-force checkpoint on v3-preparation after verification.

## Safety boundaries
- No live sessions or model launches
- No production code changes (test-only)
- No watchdog interruption or session control
- No permission escalation
- Preserve independent readiness gates
- Single writer, supervised bounds

## Parent task / split depth (original = 0)
Parent: V3-P001-R6 (split depth 0)
This is a direct child microtask, not a split from failure.

## Original acceptance mapping (if split child)
Not applicable - this is a new bounded corrective unit identified through source review, not a decomposition of a failed task.

## Bounded attempt / stopping condition
- **Attempt**: 1
- **Failures**: 0
- **Stopping condition**: Complete when all acceptance criteria verified and tests pass, or stop at genuine blocker (missing dependency, authority gate, resource limit)
- **Maximum attempts**: 3 (per threshold policy)

## Rationale
The existing `TestTelemetryExecutionIntegration` only covers the trip threshold case where execution is blocked before reaching monitoring. The comment in the test file (lines 31-40) explicitly notes that within-budget, stale, and missing telemetry cases lack end-to-end coverage because they would require either production code changes or complex test setup. However, these cases are critical for verifying the complete delayed-feedback integration path in `executeMicrotask()`:

1. **Within-budget**: Verifies that normal execution proceeds past both budget gate and delayed-feedback evaluation
2. **Stale telemetry**: Verifies that old telemetry is correctly identified as non-enforceable and doesn't block execution
3. **Missing telemetry**: Verifies that sessions without completed requests don't fail the budget gate

The current implementation in `executeMicrotask()` (lines 359-408) handles these cases correctly, but lacks test coverage for the integration path. Adding these tests will verify that the CP72 consolidation (single telemetry instance for both budget gate and delayed-feedback evaluation) works correctly across all telemetry states.

## Next Action
Implement the three missing test cases, run verification commands, and publish checkpoint.