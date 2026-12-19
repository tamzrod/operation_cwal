# V3-P001-R6-BOOTSTRAP-INTEGRATION

**Package:** V3-P001  
**Parent:** R6 (Resume controlled methodology training)  
**Status:** ARMED  
**Attempt:** 1/3  
**Created:** CP81  
**Authority:** CP59 autonomous execution covers approved runtime-first roadmap

## Objective

Implement single-call deterministic bootstrap integration as specified in the V3-RUNTIME-FIRST-ROADMAP.md owner requirement (post-CP79). This creates a bounded entry point that resolves authorized execution state and assembles a compact execution packet without intermediate LLM reasoning for mechanical initialization.

## Scope

### In scope
- Create deterministic bootstrap command/function that:
  - Resolves repository identity, branch, upstream and working tree state
  - Validates authority level from state.md
  - Checks context budget constraints (completed-request telemetry)
  - Assembles execution packet with READY/BLOCKED status
  - Exposes precise blocker reasons when not READY
- Reuse existing R1-R7 capabilities:
  - R1: State/authority controller validation
  - R4: Context budget enforcement (completed-request telemetry)
  - R5: Git reconciliation and publication verification
- Deterministic fixture tests covering:
  - Clean synchronized state → READY
  - Dirty working tree → BLOCKED with precise reason
  - Diverged upstream → BLOCKED with resolution guidance
  - Missing/stale context → BLOCKED with telemetry status
  - Budget exceeded → BLOCKED with occupancy details
  - Invalid/unknown authority → BLOCKED
- Integration with existing runtime without breaking current execution path

### Out of scope
- Replacing existing V2 entry path (requires independent integration validation)
- Live model trials or session launches
- Physical cache reuse claims without evidence
- Changing frozen research acceptance criteria
- Scope expansion to live controls or unrelated sessions

## Acceptance Criteria

1. **Deterministic behavior:** Bootstrap command produces identical results for identical inputs
2. **Single-call execution:** No intermediate LLM reasoning required for mechanical initialization
3. **Comprehensive validation:** All prerequisite checks verified before READY status
4. **Precise blockers:** BLOCKED status includes actionable reason strings
5. **Test coverage:** Fixture tests cover all specified scenarios with pass/fail evidence
6. **No regression:** Existing runtime execution path continues to work unchanged
7. **Evidence preservation:** Actual exit statuses, test results and source provenance recorded

## Implementation Plan

### Phase 1: Design bootstrap interface (bounded)
- Define bootstrap packet structure (READY/BLOCKED, reason, context payload)
- Identify existing functions to reuse vs new code needed
- Map roadmap requirements to existing R1-R7 capabilities

### Phase 2: Implement core bootstrap logic (bounded)
- Create `Bootstrap()` function in runtime/v3/
- Integrate state validation, authority check, budget gate
- Assemble execution packet with all required fields
- Return structured result with status and details

### Phase 3: Create deterministic test fixtures (bounded)
- Build fixture scenarios for each acceptance criterion
- Test clean state, dirty tree, diverged upstream, missing telemetry
- Verify precise blocker messages and READY conditions
- Run with race detection enabled

### Phase 4: Integration verification (bounded)
- Ensure bootstrap doesn't break existing runtime flow
- Verify command-line interface if exposed
- Document usage and integration points
- Record evidence of successful integration

## Constraints

- **Authority:** CP59 autonomous execution, no routine approval needed
- **Safety:** No live trials, model launches, or permission escalation
- **Testing:** Deterministic fixtures only, no actual session creation
- **Publication:** Non-force commits to v3-preparation branch only
- **Context:** 20K target, 16K warning thresholds remain in force
- **Single writer:** Preserve existing single-writer enforcement

## Dependencies

- R1: State/authority controller (complete)
- R4: Context budget enforcement (complete, CP51-CP70 corrections applied)
- R5: Atomic checkpoint and publication (complete)
- Existing runtime execution path (stable through CP80)

## Risk Assessment

**Low risk:** This is additive work that doesn't modify existing execution paths. Bootstrap can be tested in isolation with fixtures before any integration.

**Mitigation:** 
- Preserve all existing behavior unchanged
- Test bootstrap independently before wiring into main flow
- Fail closed on any unresolved prerequisites
- Record evidence at each phase boundary

## Next Action

Begin Phase 1: Design bootstrap interface by examining existing runtime structure and identifying reusable components.
