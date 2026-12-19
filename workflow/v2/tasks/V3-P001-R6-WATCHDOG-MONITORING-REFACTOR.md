# V3-P001-R6-WATCHDOG-MONITORING-REFACTOR

## Task ID
V3-P001-R6-WATCHDOG-MONITORING-REFACTOR

## Parent
V3-P001-R6 (Resume controlled methodology training)

## Objective
Refactor `Watchdog.MonitorSession` to use `monitorSessionWithExport` helper, eliminating code duplication between the two monitoring functions.

## Rationale
The `MonitorSession` function (lines 226-297 in watchdog.go) and `monitorSessionWithExport` function (lines 355-413) contain duplicated logic for:
- Event ingestion via `ingestEvents`
- Progress tracking with activity fingerprint
- No-progress detection
- Exact cycle detection
- Ten-command cycle detection
- Normalized repetition detection

The only difference is that `MonitorSession` performs its own `ExportSession` call before the monitoring logic, while `monitorSessionWithExport` takes an already-exported session. This duplication makes the code harder to maintain and increases the risk of inconsistencies if monitoring logic needs to change.

## Scope
- Refactor `MonitorSession` to call `monitorSessionWithExport` after performing the export
- Preserve all existing behavior and semantics
- Ensure all existing tests continue to pass
- No changes to production behavior, only internal code structure

## Constraints
- Pure refactoring with no semantic changes
- All existing tests must pass
- No new functionality or behavior changes
- Maintain backward compatibility

## Success Criteria
1. `MonitorSession` function is simplified by delegating to `monitorSessionWithExport`
2. Code duplication is eliminated
3. All existing tests pass (full race-enabled suite)
4. No regression in monitoring behavior
5. `go vet` and `gofmt` clean

## Attempt Tracking
- Attempt: 1
- Failures: 0
- Status: PROMOTED

## Authority
ARMED_AUTONOMOUS under CP59 owner clarification. Bounded corrective microtask within R6 scope.

## Next Action
Implement the refactoring, run tests, and publish checkpoint.