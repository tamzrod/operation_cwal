# ICC-MC-M3 — isolate authoritative state, overlay, planner/validator and dispatch root causes

**Package:** ICC-MAINTENANCE-CONVERGENCE-001  
**Intent:** Identify which component is responsible for the observed convergence failure to safe REUSE. M2 established that planner no-change behavior is correct; root cause must lie elsewhere.

## Context

M2 findings:
- ✅ Planner correctly proposes no maintenance when sources are unchanged
- ✅ Structural validation correctly enforces manifest requirements
- ✅ Validity state alone does not trigger maintenance proposals
- ❌ Root cause NOT in planner logic

Pilot observations requiring explanation:
1. **Run 3:** "all 13 reverted to unverified citing inconsistency with bootstrap report"
2. **Run 2:** "edits used invalid dirty overlay"
3. **All runs:** No REUSE demonstrated despite structural PASS

## Objective

Isolate which component(s) are responsible for:
1. Validity state regressions (current → unverified without source changes)
2. Overlay validation failures ("invalid dirty overlay")
3. Failure to converge to safe REUSE across multiple runs

## Investigation Areas

### 1. Overlay Handling

**Hypothesis:** Overlay state transitions or validation may be causing unexpected behavior.

**Tests:**
- Create fixtures with different overlay states (unknown, clean, dirty)
- Test how overlay affects maintenance proposals
- Verify that "dirty" overlay is correctly detected
- Test overlay transitions and their effects on validity

**Expected Investigation:**
- Does overlay state alone trigger maintenance?
- How is "invalid dirty overlay" detected and handled?
- Can overlay changes cause validity regressions?

### 2. Validity Transition Logic

**Hypothesis:** Something is triggering validity state changes without actual source verification.

**Tests:**
- Identify all code paths that can change validity state
- Test whether reports can override manifest state
- Verify that validity transitions require actual verification
- Test scenarios where validity should/shouldn't change

**Expected Investigation:**
- What triggers unverified → current transitions?
- What triggers current → unverified regressions?
- Can external factors (reports, dispatch logic) cause regressions?

### 3. Dispatch Logic

**Hypothesis:** The dispatch layer may be selecting or executing actions incorrectly.

**Tests:**
- Test how maintenance actions are selected from worklist
- Verify that dispatch respects no-change behavior
- Test edge cases (empty worklist, multiple affected nodes)
- Identify if dispatch can bypass planner decisions

**Expected Investigation:**
- Does dispatch ever propose actions when planner says "no maintenance"?
- Can dispatch override planner decisions?
- Are there race conditions or state conflicts in dispatch?

### 4. Report/State Precedence

**Hypothesis:** Reports may be conflicting with manifest state, causing the observed "reversion to unverified."

**Tests:**
- Create scenarios where reports conflict with manifest state
- Verify which takes precedence
- Test whether reports can trigger validity changes
- Identify if this could cause the observed reversion

**Expected Investigation:**
- Do reports override manifest state?
- Can report inconsistencies trigger validity regressions?
- Is there a reconciliation mechanism between reports and state?

## Implementation Approach

### Phase 1: Code Inspection

Read relevant source files to understand:
- `research/icc/semantic-query/planner.py` — How planner evaluates nodes
- `research/icc/semantic-query/integration.py` — How validation and planning are invoked
- Any dispatch or state management code

**Focus Questions:**
- Where are validity states changed?
- Where are overlay states evaluated?
- How do reports interact with manifest state?
- What is the dispatch flow from plan to execution?

### Phase 2: Targeted Fixtures

Create fixtures to test specific hypotheses:

**Fixture E: Overlay States**
- Node with `overlay: "dirty"` and unchanged sources
- Node with `overlay: "clean"` and unchanged sources
- Node with `overlay: "unknown"` and unchanged sources
- Test if overlay affects maintenance proposals

**Fixture F: Validity Regression Scenario**
- Node starts with `validity: "current"`
- Simulate report that conflicts with manifest
- Test if validity regresses to "unverified"

**Fixture G: Report/State Conflict**
- Manifest says node is "current"
- Report says node is "unverified" or has errors
- Test which state wins and what actions are proposed

### Phase 3: Trace Execution

For each fixture:
1. Run validation and capture all outputs
2. Run planning and trace decision logic
3. Identify any unexpected state transitions
4. Document the exact code path that caused the behavior

## Acceptance Criteria

✅ **Overlay handling understood:**
- Clear documentation of how overlay states affect maintenance
- Identification of any bugs or unexpected behaviors in overlay logic

✅ **Validity transition logic mapped:**
- All code paths that can change validity state identified
- Clear understanding of what triggers transitions
- Identification of any unintended regression paths

✅ **Dispatch logic verified:**
- Confirmation that dispatch respects planner decisions
- Identification of any bypasses or overrides
- Understanding of the full plan-to-execution flow

✅ **Report/state precedence clarified:**
- Documentation of how reports interact with manifest state
- Identification of any conflicts or reconciliation issues
- Explanation of whether this could cause observed regressions

✅ **Root cause identified or narrowed:**
- Specific component(s) responsible for convergence failure identified
- Evidence supporting the identification
- Clear path forward for M5 correction implementation

## Out of Scope

❌ Implementation fixes (M5)  
❌ Downstream execution or production adoption  
❌ Semantic certification (structural tests only)  
❌ Exact replay of pilot runs (impossible without logs)

## Roadmap Position

**Next eligible task after M3:** M4 — identify mechanical LLM operations and minimal deterministic interfaces.

M3 provides the root cause analysis needed for M4 to design appropriate deterministic interfaces and for M5 to implement evidence-supported corrections.

## Checkpoint

After completing M3:
1. Update state.md: CURRENT → ICC-MC-M4, checkpoint 82
2. Update handoff.md with root cause findings
3. Commit and push non-force to research/icc-maintenance-convergence branch
4. Continue automatically to M4 composition within scope

**Stop conditions:** Genuine blocker, authority boundary, or completion of all tasks through M7.