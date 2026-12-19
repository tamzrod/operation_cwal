# V3-P001-R7-INCREMENTAL-PLANNING

**Package:** V3-P001  
**Phase:** R7 (Selective context and ICC intelligence)  
**Slice:** R7.3 incremental planning enhancement  
**Status:** PROMOTED  
**Attempt:** 1  

## Objective

Implement incremental planning for large working sets to avoid full recomputation when working sets change incrementally. Enable efficient delta processing by maintaining planning state across invocations and supporting partial updates.

## Context

CP104 completed the delta planner (add/remove/retain/replace/revalidate). CP105 completed budget-aware planning. CP106 completed validation integration. The current delta planner recomputes the entire plan from scratch for each invocation, which is inefficient for large working sets with small incremental changes.

The roadmap R7.3 mentions "Compute deterministic add/remove/retain/replace and dependency-revalidation deltas between desired and verified prior composition" and "apply logical updates consistently with idempotent replay/recovery." Incremental planning would improve efficiency while maintaining determinism and correctness.

## Scope

**In scope:**
- Add incremental planning state tracking to WorkingSet or a new planner component
- Support partial delta computation when only some entries change
- Maintain planning history for idempotent replay
- Handle working set growth/shrinkage efficiently
- Integrate with existing budget-aware planning (CP105)
- Add comprehensive deterministic tests

**Out of scope:**
- Physical cache operations
- Prompt composition changes
- Live ICC queries or external service calls
- Model launches or live sessions
- Changing existing delta planner semantics (only adding incremental capability)

## Acceptance Criteria

1. Incremental planner can compute deltas for partial working set changes without full recomputation
2. Planning state is maintained across invocations for the same working set
3. Idempotent replay produces identical results for identical inputs
4. Working set growth (new entries) is handled efficiently
5. Working set shrinkage (removed entries) is handled efficiently
6. Integration with budget-aware planning preserves CP105 semantics
7. All existing tests continue to pass
8. New comprehensive tests cover incremental scenarios
9. Full race-enabled test suite passes
10. `go vet` clean

## Implementation Plan

1. Review existing delta planner implementation (CP104)
2. Design incremental planning state structure
3. Implement incremental delta computation
4. Add planning history tracking for idempotent replay
5. Integrate with budget-aware planning
6. Add comprehensive test coverage
7. Run focused tests, then full race suite
8. Verify `go vet` clean
9. Checkpoint and publish

## Dependencies

- Existing delta planner (CP104, runtime/v3/working_set_delta.go)
- Existing budget-aware planning (CP105, runtime/v3/budget_aware_planning.go)
- Existing working set implementation (CP101, runtime/v3/working_set.go)

## Risks

- Incremental state may become stale or inconsistent; need clear invalidation rules
- Idempotent replay requires careful state management
- Integration with budget-aware planning must preserve existing semantics
- Large working sets may still require full recomputation in some cases

## Evidence Requirements

- Test coverage for incremental scenarios (growth, shrinkage, partial updates)
- Test coverage for idempotent replay
- Test coverage for integration with budget-aware planning
- Race-enabled test suite results
- `go vet` output
- Actual implementation diff showing incremental capability