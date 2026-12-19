# V3-P001-R7-HARNESS-REQUEST-COMPOSITION

**Package:** V3-P001  
**Phase:** R7 (Selective context and ICC intelligence)  
**Slice:** R7.5 harness request-composition integration  
**Status:** PROMOTED  
**Attempt:** 1  

## Objective

Discover and validate supported harness request-composition capabilities through the existing OpenCode adapter, with bounded deterministic fixtures. Integrate initial working-set preparation with the existing single-call bootstrap to enable efficient context assembly without redundant retrieval or full recomputation.

## Context

CP101-CP107 completed the working-set contract (R7.2), delta reconciliation (R7.3), budget-aware planning, validation integration, and incremental planning. The runtime now has deterministic working-set management capabilities but lacks integration with actual harness request composition.

The roadmap R7.5 states: "Discover and validate supported harness request-composition and engine cache capabilities through existing adapters, with bounded deterministic fixtures first. Integrate initial working-set preparation with existing single-call bootstrap; reference verification alone is not context loading."

Current state:
- Working-set management complete (CP101-CP107)
- Bootstrap integration complete (CP81-CP99)
- OpenCode adapter has session management and telemetry extraction
- No prompt composition or request building capabilities discovered yet

## Scope

**In scope:**
- Discover OpenCode v2.2.5 API capabilities for prompt/request composition
- Document supported composition interfaces (if any) through source inspection
- Create deterministic fixtures for composition validation
- Integrate working-set delta planning with bootstrap context assembly
- Validate that logical working-set changes translate to actual request changes
- Distinguish logical delta processing from actual prompt transmission
- Add comprehensive deterministic tests

**Out of scope:**
- Physical KV-cache mutation or engine-specific optimizations
- Live model launches or session creation
- Changing existing adapter contracts (only adding composition discovery)
- Custom prompt assembly logic (discover what exists first)
- Cache-aware placement optimization (R7.4/R7.6 work)
- Performance benchmarking against live models

## Acceptance Criteria

1. OpenCode v2.2.5 API composition capabilities documented through source inspection
2. Deterministic fixtures validate composition interface behavior (if supported)
3. Working-set delta planning integrates with bootstrap context assembly
4. Logical working-set changes are distinguishable from actual prompt transmission
5. No assumption of arbitrary in-place KV-cache surgery or physical state transfer
6. All existing tests continue to pass
7. New comprehensive tests cover composition discovery and integration
8. Full race-enabled test suite passes
9. `go vet` clean

## Implementation Plan

1. Inspect OpenCode v2.2.5 source for prompt/request composition APIs
2. Document discovered capabilities or explicit absence
3. Design integration point between working-set planner and bootstrap
4. Implement composition discovery interface in adapter (if supported)
5. Create deterministic fixtures for composition validation
6. Integrate with existing bootstrap context assembly
7. Add comprehensive test coverage
8. Run focused tests, then full race suite
9. Verify `go vet` clean
10. Checkpoint and publish

## Dependencies

- Existing working-set planner (CP104, CP107)
- Existing bootstrap integration (CP81-CP99)
- Existing OpenCode adapter (R2)
- Pinned OpenCode v2.2.5 source at `/tmp/opencode/cp54a/upstream/` (commit 9bbb8ce18c80f099e0e448775f59d965ead40a21)

## Risks

- OpenCode v2.2.5 may not expose prompt composition APIs; discovery may conclude "not supported"
- Composition interfaces may be complex or require engine-specific knowledge
- Integration with bootstrap may reveal architectural mismatches
- Logical-to-physical mapping may be opaque without engine instrumentation
- Discovery work may not yield immediate implementation opportunities

## Evidence Requirements

- Source inspection evidence for composition API discovery
- Deterministic fixture tests for composition behavior (if supported)
- Integration test showing working-set delta to bootstrap context flow
- Race-enabled test suite results
- `go vet` output
- Explicit documentation of discovered capabilities or unsupported conditions

## Notes

This slice prioritizes discovery and validation over implementation. If OpenCode v2.2.5 does not expose composition APIs, the outcome is explicit documentation of that finding with evidence, not a blocker. The working-set management capabilities remain valid for logical planning regardless of physical composition support.