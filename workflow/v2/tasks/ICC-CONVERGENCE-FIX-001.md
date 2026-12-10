# ICC Convergence Pilot Fix — Issue #3

**Package ID:** ICC-CONVERGENCE-FIX-001  
**Version:** CWAL V2  
**Target Repository:** tamzrod/operation_cwal  
**Branch:** research/icc-semantic-query-engine  
**Date:** 2026-12-10  
**Status:** WORK_PACKAGE_READY  
**Authority:** Issue #3 defect report + owner request for corrective roadmap

---

## Executive Summary

GitHub issue #3 reports a critical defect in the BLACK SHEEP WALL convergence pilot: the planner generates an empty worklist despite all nodes having `validity=unverified`, causing immediate false convergence. This prevents the four deterministic interfaces (dispatch.py, transition.py, overlay_validator.py, report_reconciler.py) from being exercised and violates MS-1 and MS-3 safeguards.

**Root Cause:** The planner's worklist generation logic only considers source file changes (modified/untracked/missing), completely ignoring node validity state. Unverified nodes with unchanged sources are treated as "current" and excluded from maintenance planning.

**Impact:** 
- Convergence enforcement is blocked
- Validity transitions cannot occur
- Agent enters infinite loop without progress
- MS-1 safeguard violated: unverified nodes certified as current
- MS-3 safeguard violated: individual verification skipped

---

## Defect Reproduction

### Evidence from Issue #3

**Observed behavior:**
```bash
$ python3 research/icc/semantic-query/integration.py . query project --json
{
  "state": {
    "validity": "unverified",
    "overlay": "unknown"
  },
  "freshness": {
    "status": "current",
    "reason": "all sources unchanged"
  }
}
```

**Semantic contradiction:** Node reports `validity=unverified` but `freshness.status=current`. An unverified node cannot be certified as current.

**Planner behavior:**
```bash
$ python3 research/icc/semantic-query/integration.py . plan --json
{
  "worklist": [],
  "summary": "No maintenance required. All nodes current."
}
```

**Dispatch behavior:**
```bash
$ python3 research/icc/semantic-query/dispatch.py . --dry-run --json
{
  "operations_executed": 0,
  "converged": true,
  "completed": [
    {
      "action": "check_convergence",
      "status": "success",
      "evidence": {
        "message": "No maintenance required. All nodes current."
      }
    }
  ]
}
```

### Independent Reproduction (2026-12-10)

Created test fixture with 3 nodes, all having `validity=unverified`:

**Result:**
- ❌ Planner generates empty worklist (0 items)
- ❌ Query reports `freshness.status=current` for unverified nodes
- ❌ Dispatch would immediately converge without executing operations

**Defect confirmed:** The issue report is accurate and reproducible.

---

## Root Cause Analysis

### File: `research/icc/semantic-query/planner.py`

#### Defect 1: `compute_affected_nodes()` (lines 108-130)

**Current behavior:**
```python
def compute_affected_nodes(manifest, source_changes):
    affected = {}
    for node in manifest.get("nodes", []):
        nid = node.get("id")
        node_changes = []
        # Only checks source file changes
        for src in node.get("sources", []):
            change_type = source_changes.get(src, "unchanged")
            if change_type != "unchanged":
                node_changes.append({"source": src, "change": change_type})
        if node_changes:
            affected[nid] = node_changes
    return affected
```

**Problem:** Only considers source file changes. Does not check `node.state.validity` or `node.state.overlay`.

#### Defect 2: `generate_worklist()` (lines 191-269)

**Current behavior:**
```python
def generate_worklist(manifest, affected_nodes, dependency_deltas):
    worklist = []
    # Priority 1: Missing sources
    # Priority 2: Modified sources
    # Priority 3: Untracked sources
    # Priority 4: Parent nodes with affected children
    # Priority 5: Connector targets that are affected
    return worklist
```

**Problem:** No priority tier for nodes with `validity=unverified` or `overlay=unknown`. All priorities are triggered only by source changes.

### File: `research/icc/semantic-query/query.py`

#### Defect 3: `_check_freshness()` (lines 76-103)

**Current behavior:**
```python
def _check_freshness(self, node):
    state = node.get("state", {})
    baseline = state.get("baseline")
    sources = node.get("sources", [])
    
    if not baseline or not sources:
        return True, {"status": "current", "reason": "no baseline or no sources"}
    
    # ... source change detection ...
    
    return True, {"status": "current", "reason": "all sources unchanged"}
```

**Problem:** Returns `freshness.status=current` even when `validity=unverified`. Creates semantic contradiction.

### File: `research/icc/semantic-query/dispatch.py`

#### Defect 4: `orchestrate_dispatch()` (lines 38-178)

**Current behavior:**
```python
def orchestrate_dispatch(repo_path, max_operations=10, dry_run=False):
    plan = plan_maintenance(repo_path)
    worklist = plan.get("worklist", [])
    
    if not worklist:
        result["converged"] = True
        return result
    
    # Execute bounded operations...
```

**Problem:** Receives empty worklist from planner and immediately reports convergence. No logic to handle unverified node transitions.

---

## Required Corrections

### Correction 1: Planner — Add validity-based affected node computation

**File:** `research/icc/semantic-query/planner.py`  
**Function:** `compute_affected_nodes()`

**Change:**
```python
def compute_affected_nodes(manifest, source_changes):
    """Compute which nodes are affected by source changes or validity state."""
    affected = {}
    
    for node in manifest.get("nodes", []):
        nid = node.get("id")
        if not nid:
            continue
        
        state = node.get("state", {})
        validity = state.get("validity")
        overlay = state.get("overlay")
        
        # NEW: Check validity state first (highest priority)
        if validity == "unverified" or overlay == "unknown":
            affected[nid] = [{"source": "state", "change": "unverified"}]
            continue
        
        # Existing source change detection
        node_changes = []
        for src in node.get("sources", []):
            change_type = source_changes.get(src, "unchanged")
            if change_type != "unchanged":
                node_changes.append({"source": src, "change": change_type})
        
        if node_changes:
            affected[nid] = node_changes
    
    return affected
```

**Rationale:** Unverified nodes must be included in affected set regardless of source changes. This ensures they appear in the worklist.

### Correction 2: Planner — Add priority 0 for unverified nodes

**File:** `research/icc/semantic-query/planner.py`  
**Function:** `generate_worklist()`

**Change:**
```python
def generate_worklist(manifest, affected_nodes, dependency_deltas):
    """Generate a finite maintenance worklist."""
    worklist = []
    node_map = {n["id"]: n for n in manifest.get("nodes", []) if "id" in n}
    
    # NEW Priority 0: Unverified nodes (highest priority)
    for nid, changes in affected_nodes.items():
        state_changes = [c for c in changes if c["change"] == "unverified"]
        if state_changes:
            node = node_map.get(nid, {})
            state = node.get("state", {})
            validity = state.get("validity")
            overlay = state.get("overlay")
            
            worklist.append({
                "node_id": nid,
                "reason": f"node requires individual verification (validity={validity}, overlay={overlay})",
                "suggested_action": "verify semantic facts against sources and transition to current",
                "priority": 0,  # Highest priority
            })
    
    # Priority 1: Missing sources
    for nid, changes in affected_nodes.items():
        missing = [c for c in changes if c["change"] == "missing"]
        if missing:
            worklist.append({
                "node_id": nid,
                "reason": f"missing source(s): {[c['source'] for c in missing]}",
                "suggested_action": "restore or remove declared source dependency",
                "priority": 1,
            })
    
    # ... existing priorities 2-5 ...
    
    worklist.sort(key=lambda x: (x["priority"], x["node_id"]))
    return worklist
```

**Rationale:** Unverified nodes must have highest priority to ensure they are processed first. This enforces MS-3 (individual node verification).

### Correction 3: Query — Fix freshness check for unverified nodes

**File:** `research/icc/semantic-query/query.py`  
**Function:** `_check_freshness()`

**Change:**
```python
def _check_freshness(self, node):
    """Check if node is fresh. Returns (is_fresh, details)."""
    state = node.get("state", {})
    validity = state.get("validity")
    
    # NEW: Unverified nodes are never fresh
    if validity == "unverified":
        return False, {
            "status": "unverified",
            "reason": "node requires individual verification before certification"
        }
    
    baseline = state.get("baseline")
    sources = node.get("sources", [])
    
    if not baseline or not sources:
        return True, {"status": "current", "reason": "no baseline or no sources"}
    
    # ... existing source change detection ...
    
    return True, {"status": "current", "reason": "all sources unchanged"}
```

**Rationale:** An unverified node cannot be certified as current. This enforces MS-1 (no automatic semantic truth certification).

### Correction 4: Dispatch — Handle unverified node transitions

**File:** `research/icc/semantic-query/dispatch.py`  
**Function:** `orchestrate_dispatch()`

**Change:**
```python
def orchestrate_dispatch(repo_path, max_operations=10, dry_run=False):
    """Orchestrate maintenance dispatch with bounded operations."""
    result = {
        "operations_executed": 0,
        "operations_remaining": 0,
        "completed": [],
        "next_actions": [],
        "converged": False,
    }
    
    plan = plan_maintenance(repo_path)
    
    if plan.get("legacy_detected"):
        result["completed"].append({
            "node_id": None,
            "action": "migration_check",
            "status": "failed",
            "evidence": {"message": "Legacy map detected. Migration required."}
        })
        return result
    
    worklist = plan.get("worklist", [])
    
    if not worklist:
        result["converged"] = True
        result["completed"].append({
            "node_id": None,
            "action": "check_convergence",
            "status": "success",
            "evidence": {"message": "No maintenance required. All nodes current."}
        })
        return result
    
    # Execute bounded operations
    while worklist and result["operations_executed"] < max_operations:
        item = worklist.pop(0)
        node_id = item["node_id"]
        
        operation_result = {
            "node_id": node_id,
            "action": item.get("suggested_action", "unknown"),
            "status": "failed",
            "evidence": {},
        }
        
        # NEW: Handle unverified nodes specially
        if item.get("priority") == 0:
            # Unverified nodes require semantic verification
            # For now, mark as requiring manual intervention
            operation_result["status"] = "requires_verification"
            operation_result["evidence"] = {
                "message": "Node requires semantic verification before transition to current",
                "reason": item.get("reason"),
                "suggested_action": item.get("suggested_action"),
            }
            result["completed"].append(operation_result)
            result["operations_executed"] += 1
            continue
        
        # ... existing overlay validation and transition logic ...
    
    result["operations_remaining"] = len(worklist)
    result["next_actions"] = worklist
    
    if not worklist:
        result["converged"] = True
    
    return result
```

**Rationale:** Dispatch must recognize unverified nodes and prevent false convergence. Actual semantic verification requires LLM or human review, which is out of scope for this fix. The dispatch should at least acknowledge the requirement and not claim convergence.

---

## Safeguard Preservation

### MS-1: No automatic semantic truth certification

**Current violation:** System treats unverified nodes as current when sources are unchanged.

**Fix enforcement:**
- Query reports `freshness.status=unverified` for unverified nodes
- Planner generates worklist items for unverified nodes
- Dispatch does not auto-transition unverified nodes to current

### MS-3: Individual node verification

**Current violation:** System skips verification and claims convergence.

**Fix enforcement:**
- Planner assigns priority 0 to unverified nodes
- Worklist includes all unverified nodes
- Dispatch processes each unverified node individually
- No batch certification without per-node evidence

---

## Implementation Plan

### Phase 1: Core Fixes (Priority 0)

1. **Update `planner.py`:**
   - Modify `compute_affected_nodes()` to check validity state
   - Add priority 0 tier in `generate_worklist()` for unverified nodes

2. **Update `query.py`:**
   - Modify `_check_freshness()` to return `unverified` status
   - Ensure semantic consistency between validity and freshness

3. **Update `dispatch.py`:**
   - Add handling for priority 0 worklist items
   - Prevent false convergence when unverified nodes exist

### Phase 2: Testing (Priority 1)

1. **Unit tests:**
   - Test planner with unverified nodes
   - Test query freshness check for unverified nodes
   - Test dispatch with unverified node worklist

2. **Integration tests:**
   - Full convergence workflow with unverified nodes
   - Verify MS-1 and MS-3 safeguards are enforced
   - Verify no false convergence occurs

3. **Regression tests:**
   - Ensure existing fixtures (F1-F8) still pass
   - Verify source-change-driven planning still works

### Phase 3: Documentation (Priority 2)

1. **Update MAP.md:**
   - Clarify that unverified nodes require explicit verification workflow
   - Document validity-based planning logic

2. **Update R8.1-INTEGRATION.md:**
   - Document the fix and its rationale
   - Update safeguard enforcement descriptions

3. **Create verification report:**
   - Document test results
   - Confirm MS-1 and MS-3 are preserved
   - Provide evidence of deterministic convergence

---

## Acceptance Criteria

### Functional Requirements

1. ✅ Planner generates worklist items for all unverified nodes
2. ✅ Query reports `freshness.status=unverified` for unverified nodes
3. ✅ Dispatch does not claim convergence when unverified nodes exist
4. ✅ Worklist items for unverified nodes have priority 0
5. ✅ Each unverified node is processed individually (MS-3)

### Safeguard Requirements

1. ✅ MS-1 enforced: No automatic semantic truth certification
2. ✅ MS-3 enforced: Individual node verification required
3. ✅ No false convergence without measurable state progression

### Regression Requirements

1. ✅ All existing fixtures (F1-F8) continue to pass
2. ✅ Source-change-driven planning still works correctly
3. ✅ No performance degradation for current nodes

---

## Risk Assessment

### Low Risk

- Changes are additive (new priority tier, new status value)
- Existing behavior preserved for verified nodes
- No external dependencies or network calls

### Medium Risk

- Dispatch cannot complete semantic verification automatically
- Requires future integration with LLM or human review process
- May require manual intervention for initial bootstrap

### Mitigation

- Document that dispatch marks unverified nodes as `requires_verification`
- Provide clear error messages and suggested actions
- Ensure worklist is deterministic and bounded

---

## Verification Plan

### Test 1: Planner generates worklist for unverified nodes

```bash
# Build fixture with unverified nodes
python3 /tmp/opencode/test_unverified_defect.py

# Expected: Worklist contains 3 items with priority 0
```

### Test 2: Query reports unverified status

```bash
python3 research/icc/semantic-query/integration.py . query project --json

# Expected: freshness.status="unverified"
```

### Test 3: Dispatch does not false-converge

```bash
python3 research/icc/semantic-query/dispatch.py . --dry-run --json

# Expected: operations_executed > 0, converged=false
```

### Test 4: Existing fixtures still pass

```bash
python3 research/icc/semantic-query/fixtures.py run-all REGRESSION-TEST

# Expected: All 8 fixtures pass
```

---

## Timeline

- **Phase 1 (Core Fixes):** 2-3 hours
- **Phase 2 (Testing):** 2-3 hours
- **Phase 3 (Documentation):** 1 hour

**Total estimated effort:** 5-7 hours

---

## Dependencies

- **Blocked by:** None
- **Blocks:** Convergence enforcement, validity transitions, agent progress
- **Related:** Issue #3, R8.2 validation, R9 convergence pilot

---

## Authority and Scope

**Authorized by:** Owner request for corrective roadmap (2026-12-10)  
**Scope:** Research-only fixes to semantic-query modules  
**Constraints:**
- No production adoption
- No external repository mutation
- No network, no model, no GPU
- Python 3 stdlib + Git only
- All operations read-only or research-local

**Out of scope:**
- Actual semantic verification (requires LLM or human review)
- Production deployment
- Performance optimization

---

## Next Steps

1. **Owner approval:** Confirm corrective roadmap and implementation plan
2. **Implementation:** Execute Phase 1 core fixes
3. **Testing:** Execute Phase 2 testing and verification
4. **Documentation:** Update MAP.md and R8.1-INTEGRATION.md
5. **Verification:** Independent verification of fixes
6. **Issue closure:** Close issue #3 only after independent verification

---

**Package Status:** WORK_PACKAGE_READY  
**Ready for execution:** Yes (pending owner approval)  
**Estimated completion:** 2026-12-10 (same day if approved immediately)
