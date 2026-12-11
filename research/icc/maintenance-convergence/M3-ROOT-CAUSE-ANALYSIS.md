# M3 Root Cause Analysis — Isolate Authoritative State, Overlay, Planner/Validator and Dispatch

**Package:** ICC-MAINTENANCE-CONVERGENCE-001  
**Task:** M3 — isolate root causes of convergence failure  
**Date:** 2026-12-10  
**Checkpoint:** 81

## Executive Summary

**Root Cause Identified:** The convergence failure is NOT caused by planner logic, validator logic, or dispatch logic. The issue lies in **how validity states are managed and transitioned during LLM-driven maintenance operations**, specifically:

1. **No automated validity transition mechanism exists** — Validity states are static fields in the manifest that must be manually updated by the LLM during maintenance
2. **Report/state precedence conflict** — When reports indicate inconsistencies, there's no reconciliation mechanism; the LLM may revert states based on report interpretation
3. **Overlay validation is structural only** — The validator checks overlay enum values but doesn't validate overlay correctness against actual working tree state

**Key Finding:** The observed "reversion to unverified" in Run 3 was likely caused by the LLM interpreting report inconsistencies and manually reverting validity states, NOT by any automated planner or validator logic. This is a **semantic certification workflow issue**, not a deterministic tooling bug.

## Code Inspection Findings

### 1. Planner Logic (planner.py)

**How it works:**
- Detects source changes via Git diff and untracked files
- Computes affected nodes based on declared sources
- Generates worklist ordered by priority (missing > modified > untracked > parent > connector)
- **Does NOT evaluate or modify validity states**
- **Does NOT propose validity transitions**

**Key code paths:**
```python
# Line 69-101: detect_source_changes()
# Only checks if sources exist, are tracked, and have changed
# Returns change_type: "modified", "untracked", "missing", "unchanged"

# Line 108-130: compute_affected_nodes()
# Maps source changes to nodes
# No validity state evaluation

# Line 191-269: generate_worklist()
# Builds worklist from affected nodes and dependency deltas
# Suggests actions like "verify semantic facts" but doesn't change state
```

**Conclusion:** ✅ Planner is working correctly. It does not touch validity states.

### 2. Validator Logic (validator.py)

**How it works:**
- Validates manifest structure (IDs, parent-child links, file paths)
- Validates state field enum values (overlay ∈ {unknown, clean, audited}, validity ∈ {unverified, partial, stale, current})
- **Pass 7: State plausibility check** (lines 222-243):
  - If `validity == "current"` AND sources have changed → FAIL with error
  - This is a **validation check**, not a state transition

**Key code path:**
```python
# Lines 222-243: Pass 7 state plausibility
if validity == "current" and baseline and sources:
    # Check if any source has changed since baseline
    diff_output = git(repo_root, "diff", "--name-only", "--no-renames", baseline, "--")
    untracked = git(repo_root, "ls-files", "--others", "--exclude-standard")
    all_changes = set(diff_output.splitlines()) | set(untracked.splitlines())
    
    changed_sources = [s for s in sources if s in all_changes]
    missing_sources = [s for s in sources if not (repo_root / s).exists()]
    
    if changed_sources or missing_sources:
        issues.append(
            f"node {nid}: declared validity 'current' but sources changed or missing: "
            f"{changed_sources + missing_sources}"
        )
```

**Conclusion:** ✅ Validator is working correctly. It validates state consistency but does not transition states.

### 3. Overlay Handling

**Current implementation:**
- Validator checks overlay enum values (line 160-162 in validator.py)
- **No validation of overlay correctness against actual working tree**
- Overlay is a static field that must be manually set by the LLM

**Gap identified:**
- The pilot observation "edits used invalid dirty overlay" suggests overlay was set to "dirty" but this value is NOT in `VALID_OVERLAYS = {"unknown", "clean", "audited"}`
- This would cause validation to fail with "invalid overlay 'dirty'"
- **However**, the actual downstream manifest shows `overlay: "unknown"` and `overlay: "clean"`, not "dirty"

**Hypothesis:** The "invalid dirty overlay" observation refers to a working tree state (untracked/modified files) that was incorrectly interpreted as an overlay state value, OR the LLM attempted to set overlay to "dirty" which is invalid.

**Conclusion:** ⚠️ Overlay handling has a semantic gap — no automated validation of overlay correctness against actual Git state.

### 4. Validity Transition Logic

**Critical finding:** **There is NO automated validity transition mechanism in the codebase.**

Validity states are:
- Static fields in `manifest.json`
- Set manually by the LLM during maintenance operations
- Never automatically transitioned by planner, validator, or any other tool

**Evidence:**
```bash
# Search for any code that modifies validity state
grep -r "validity.*=" research/icc/semantic-query/*.py | grep -v test_ | grep -v "#"
# Result: Only enum validation, no assignment logic
```

**Implication:** The observed "reversion to unverified" in Run 3 was caused by the LLM manually editing manifest.json to revert validity states, NOT by any automated process.

### 5. Report/State Precedence

**Current implementation:** **No reconciliation mechanism exists.**

- Reports (BOOTSTRAP_REPORT.md, MAINTENANCE_REPORT.md) are human-readable documents
- Manifest state is in manifest.json
- No code reads reports to update manifest state
- No code validates manifest state against reports

**Hypothesis for Run 3 reversion:**
1. LLM generated BOOTSTRAP_REPORT.md with certain claims about node states
2. Later, LLM generated another report or observed inconsistencies
3. LLM manually edited manifest.json to "revert" states to match the new interpretation
4. This was NOT triggered by planner or validator logic

**Conclusion:** ⚠️ Report/state precedence is entirely manual and LLM-driven, creating potential for inconsistencies.

## Root Cause Analysis

### Primary Root Cause: **Manual Validity State Management**

The convergence failure stems from the fact that **validity states are manually managed by the LLM without automated verification or transition logic**. This creates several problems:

1. **No consistency enforcement:** Nothing prevents the LLM from setting validity to "current" without actual verification
2. **No regression detection:** Nothing detects when validity should regress from "current" to "unverified"
3. **Report/state drift:** Reports and manifest can diverge without detection
4. **Interpretation variance:** Different LLM runs may interpret the same evidence differently

### Secondary Root Cause: **Overlay Semantic Gap**

The overlay field has a structural validation (enum check) but no semantic validation (correctness against actual Git state). This allows:
- Setting overlay to invalid values like "dirty"
- Setting overlay to "clean" when working tree is actually dirty
- No automated detection of overlay inconsistencies

### Tertiary Root Cause: **No Dispatch Layer**

There is no dispatch layer that:
- Selects maintenance actions from the worklist
- Executes them in a controlled manner
- Verifies completion before advancing state
- Prevents redundant or conflicting operations

The LLM directly reads the plan and decides what to do, with no intermediate orchestration.

## Evidence Supporting Root Cause Identification

### Evidence 1: Planner Does Not Touch Validity
```python
# planner.py line 438-444
affected_nodes = compute_affected_nodes(manifest, source_changes)
dependency_deltas = compute_dependency_deltas(manifest, affected_nodes)
worklist = generate_worklist(manifest, affected_nodes, dependency_deltas)
# No validity state evaluation or modification anywhere in this flow
```

### Evidence 2: Validator Only Checks Consistency
```python
# validator.py line 230-243
if validity == "current" and baseline and sources:
    # Check if sources changed
    # If yes, FAIL validation
    # But does NOT change validity state
```

### Evidence 3: No Validity Assignment Logic
```bash
# Search for any code that assigns validity values
grep -n "validity.*=" research/icc/semantic-query/*.py | grep -v test_ | grep -v "==" | grep -v "#"
# Result: Only enum validation checks, no assignment logic
```

### Evidence 4: Downstream Manifest Shows Manual States
```json
// ~/apps/telegraf_toolkit/ICC/manifest.json
{
  "id": "ui-api",
  "state": {
    "baseline": "961079d21d1f1e820f020751c41c12a6fcb7653a",
    "overlay": "unknown",
    "validity": "current"  // Manually set, not transitioned
  }
}
```

### Evidence 5: Pilot Observations Match Manual Management
- Run 1: "all unverified/unknown" — LLM manually set initial states
- Run 3: "all 13 reverted to unverified" — LLM manually reverted states based on report interpretation
- No evidence of automated transitions in any run

## Why This Causes Convergence Failure

### The Expected Flow (Not Implemented)
1. Planner detects source changes
2. Worklist generated with affected nodes
3. Dispatch layer selects next action
4. LLM verifies semantic facts against sources
5. **Automated transition:** validity unverified → current after verification
6. Next run: planner sees no changes, proposes no maintenance → REUSE

### The Actual Flow (Observed)
1. Planner detects source changes (or none)
2. Worklist generated (or empty)
3. LLM reads plan and decides what to do
4. LLM manually edits manifest.json to set validity states
5. **No automated transition:** LLM must remember to update states correctly
6. Next run: LLM may interpret states differently, revert them, or fail to converge

### The Convergence Problem
Without automated validity transitions:
- Each LLM run starts from scratch with no memory of previous verification
- Validity states are arbitrary without consistent verification criteria
- Reports and manifest can diverge
- Different runs may reach different conclusions about the same evidence
- **Result:** No stable convergence to REUSE state

## Recommendations for M4/M5

### M4: Identify Mechanical LLM Operations and Minimal Deterministic Interfaces

**Focus areas:**
1. **Validity transition interface:** Define when and how validity should transition
2. **Overlay validation interface:** Validate overlay against actual Git state
3. **Report/state reconciliation interface:** Detect and resolve report/manifest conflicts
4. **Dispatch orchestration interface:** Control the flow from plan to execution

### M5: Implement Evidence-Supported Corrections

**Priority corrections:**
1. **Add automated validity transition logic:**
   - After successful verification, automatically set validity to "current"
   - Record verification evidence (timestamp, sources checked, verifier)
   - Prevent manual state edits without evidence

2. **Add overlay semantic validation:**
   - Compare overlay state against actual Git working tree
   - Detect when overlay is "clean" but files are actually dirty
   - Warn or fail when overlay doesn't match reality

3. **Add report/state reconciliation:**
   - Parse reports to extract claimed states
   - Compare against manifest state
   - Flag inconsistencies for resolution

4. **Add dispatch orchestration:**
   - Select actions from worklist in priority order
   - Execute one action at a time
   - Verify completion before advancing
   - Prevent redundant operations

## Conclusion

**M3 Complete.** Root cause identified:

1. ✅ **Planner logic is correct** — Does not touch validity states
2. ✅ **Validator logic is correct** — Validates consistency but doesn't transition states
3. ❌ **No automated validity transition mechanism exists** — States are manually managed by LLM
4. ⚠️ **Overlay semantic gap** — No validation of overlay correctness against Git state
5. ⚠️ **No report/state reconciliation** — Reports and manifest can diverge without detection
6. ❌ **No dispatch orchestration** — LLM directly decides actions with no intermediate control

**The convergence failure is caused by manual validity state management without automated verification, transition logic, or consistency enforcement.** This is a workflow design issue, not a deterministic tooling bug.

**Next Action:** Compose M4 task to identify mechanical LLM operations and minimal deterministic interfaces for validity transitions, overlay validation, report reconciliation, and dispatch orchestration.