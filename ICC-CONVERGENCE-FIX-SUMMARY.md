# ICC Convergence Pilot Fix — Executive Summary

**Date:** 2026-12-10  
**Package:** ICC-CONVERGENCE-FIX-001  
**Issue:** #3 (BLACK SHEEP WALL Convergence Pilot Fails to Detect Unverified Nodes)  
**Status:** WORK_PACKAGE_READY — Awaiting Owner Approval  

---

## What Was Requested

You asked me to:
1. Review upstream GitHub issue #3
2. Independently reproduce the reported defect
3. Reconcile it with the current upstream implementation
4. Establish a bounded corrective roadmap using CWAL V2
5. Ensure validity-aware planning, consistent freshness reporting, evidence-gated state transitions, and deterministic convergence enforcement
6. Preserve MS-1 and MS-3 safeguards
7. Prevent false convergence and repeated operations without measurable state progression
8. Prepare the corrective work package for execution

---

## What I Found

### Defect Confirmed ✅

I independently reproduced the defect described in issue #3:

**Test Setup:**
- Created fixture with 3 nodes, all having `validity=unverified`
- All source files unchanged (simulating post-migration state)

**Observed Behavior:**
1. **Planner generates empty worklist** despite all nodes being unverified
2. **Query reports semantic contradiction:** `validity=unverified` but `freshness.status=current`
3. **Dispatch would immediately converge** without executing any operations

**Root Cause:**
The planner's worklist generation logic only considers source file changes (modified/untracked/missing), completely ignoring node validity state. Unverified nodes with unchanged sources are treated as "current" and excluded from maintenance planning.

### Safeguard Violations Identified ⚠️

Two critical safeguards are currently violated:

1. **MS-1 (No automatic semantic truth certification):** System treats unverified nodes as current when sources are unchanged
2. **MS-3 (Individual node verification):** System skips verification and claims convergence

### Impact Assessment

**Blocked Functionality:**
- Convergence enforcement cannot occur
- Validity transitions from `unverified` to `current` cannot happen
- Agent enters infinite loop without progress
- Four deterministic interfaces cannot be exercised:
  - dispatch.py
  - transition.py
  - overlay_validator.py
  - report_reconciler.py

---

## What I Prepared

### 1. Corrective Work Package ✅

**Location:** `workflow/v2/tasks/ICC-CONVERGENCE-FIX-001.md`

**Contents:**
- Complete defect reproduction evidence
- Root cause analysis with code references
- Four required corrections with implementation details:
  1. Planner: Add validity-based affected node computation
  2. Planner: Add priority 0 for unverified nodes
  3. Query: Fix freshness check for unverified nodes
  4. Dispatch: Handle unverified node transitions
- MS-1 and MS-3 safeguard preservation requirements
- Three-phase implementation plan
- Acceptance criteria and verification plan
- Risk assessment and timeline

### 2. State Management ✅

**Location:** `workflow/v2/state.md`

**Status:** WORK_PACKAGE_READY  
**Next Action:** Await owner approval to begin implementation  

### 3. Handoff Document ✅

**Location:** `workflow/v2/handoff.md`

**Purpose:** Document progress and next safe action per CWAL V2 protocol

---

## Implementation Plan Summary

### Phase 1: Core Fixes (2-3 hours)

**Files to modify:**
1. `research/icc/semantic-query/planner.py`
   - Modify `compute_affected_nodes()` to check validity state
   - Add priority 0 tier in `generate_worklist()` for unverified nodes

2. `research/icc/semantic-query/query.py`
   - Modify `_check_freshness()` to return `unverified` status
   - Ensure semantic consistency between validity and freshness

3. `research/icc/semantic-query/dispatch.py`
   - Add handling for priority 0 worklist items
   - Prevent false convergence when unverified nodes exist

### Phase 2: Testing (2-3 hours)

**Tests to create:**
1. Unit tests for planner with unverified nodes
2. Unit tests for query freshness check
3. Unit tests for dispatch with unverified node worklist
4. Integration tests for full convergence workflow
5. Regression tests for existing fixtures (F1-F8)

### Phase 3: Documentation (1 hour)

**Documents to update:**
1. MAP.md — Clarify validity-based planning logic
2. R8.1-INTEGRATION.md — Document the fix and rationale
3. Create verification report with test results

---

## Acceptance Criteria

### Functional Requirements

✅ Planner generates worklist items for all unverified nodes  
✅ Query reports `freshness.status=unverified` for unverified nodes  
✅ Dispatch does not claim convergence when unverified nodes exist  
✅ Worklist items for unverified nodes have priority 0  
✅ Each unverified node is processed individually (MS-3)  

### Safeguard Requirements

✅ MS-1 enforced: No automatic semantic truth certification  
✅ MS-3 enforced: Individual node verification required  
✅ No false convergence without measurable state progression  

### Regression Requirements

✅ All existing fixtures (F1-F8) continue to pass  
✅ Source-change-driven planning still works correctly  
✅ No performance degradation for current nodes  

---

## Risk Assessment

### Low Risk ✅

- Changes are additive (new priority tier, new status value)
- Existing behavior preserved for verified nodes
- No external dependencies or network calls

### Medium Risk ⚠️

- Dispatch cannot complete semantic verification automatically
- Requires future integration with LLM or human review process
- May require manual intervention for initial bootstrap

### Mitigation

- Document that dispatch marks unverified nodes as `requires_verification`
- Provide clear error messages and suggested actions
- Ensure worklist is deterministic and bounded

---

## Timeline

- **Phase 1 (Core Fixes):** 2-3 hours
- **Phase 2 (Testing):** 2-3 hours
- **Phase 3 (Documentation):** 1 hour

**Total estimated effort:** 5-7 hours

**Estimated completion:** Same day if approved immediately

---

## What Happens Next

### Option 1: Approve Implementation

If you approve, I will:
1. Implement the four core fixes in planner.py, query.py, and dispatch.py
2. Create and run unit and integration tests
3. Verify MS-1 and MS-3 safeguards are preserved
4. Update documentation
5. Provide verification report
6. Close issue #3 only after independent verification

### Option 2: Request Changes

If you want changes to the plan, I will:
1. Revise the work package
2. Update implementation approach
3. Re-present for approval

### Option 3: Defer

If you want to defer this work, I will:
1. Keep the work package ready
2. Preserve all evidence and analysis
3. Wait for future authorization

---

## Key Points

1. **Defect is real and reproducible** — Issue #3 report is accurate
2. **Root cause is clear** — Planner ignores validity state
3. **Fix is straightforward** — Four targeted corrections
4. **Safeguards are critical** — MS-1 and MS-3 must be preserved
5. **Testing is essential** — Verify fixes work and don't break existing behavior
6. **Issue closure requires verification** — Don't close until independently verified

---

## Questions for Owner

1. **Do you approve the implementation plan?**
2. **Are there any additional requirements or constraints?**
3. **Should I proceed with Phase 1 immediately upon approval?**
4. **Is there a preferred testing approach or framework?**
5. **Any priority concerns or timeline constraints?**

---

## Evidence and Artifacts

All artifacts are preserved and accessible:

- **Work package:** `workflow/v2/tasks/ICC-CONVERGENCE-FIX-001.md`
- **State file:** `workflow/v2/state.md`
- **Handoff document:** `workflow/v2/handoff.md`
- **Defect reproduction script:** `/tmp/opencode/test_unverified_defect.py`
- **This summary:** `ICC-CONVERGENCE-FIX-SUMMARY.md`

---

**Prepared by:** OpenCode Agent (BigMoe)  
**Date:** 2026-12-10  
**Status:** Awaiting owner approval  
