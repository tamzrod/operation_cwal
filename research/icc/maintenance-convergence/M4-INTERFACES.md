# M4 Interface Specifications — Mechanical LLM Operations and Deterministic Interfaces

**Package:** ICC-MAINTENANCE-CONVERGENCE-001  
**Task:** M4 — identify mechanical LLM operations and minimal deterministic interfaces  
**Date:** 2026-12-10  
**Checkpoint:** 82

## Overview

This document specifies the minimal deterministic interfaces designed to address the root causes of convergence failure identified in M3. These interfaces automate validity transitions, validate overlay correctness, reconcile reports with manifest state, and orchestrate dispatch operations.

## Design Principles

1. **Minimal Deterministic Interfaces**: Each interface is a single Python function or CLI command with clear inputs, outputs, and exit codes
2. **Evidence-Based Transitions**: Validity transitions require recorded evidence (timestamp, sources checked, verifier)
3. **Separation of Concerns**: Planner detects changes, validator checks consistency, transition engine manages state changes
4. **Preserve LLM Semantic Responsibility**: LLM still responsible for semantic understanding; interfaces support, not replace, judgment

## Interface 1: Validity Transition Engine

### Purpose
Automate validity state transitions based on verified evidence. Prevents unsupported transitions and records audit trail.

### Location
`research/icc/semantic-query/transition.py`

### Function Signature
```python
def transition_validity(
    repo_path: Path,
    node_id: str,
    new_validity: str,  # "unverified" | "partial" | "stale" | "current"
    evidence: dict,     # {"timestamp": str, "sources_checked": list, "verifier": str, "notes": str}
    dry_run: bool = False
) -> dict:
    """
    Transition a node's validity state with recorded evidence.
    
    Returns:
        {
            "success": bool,
            "old_validity": str,
            "new_validity": str,
            "evidence_recorded": bool,
            "manifest_updated": bool,
            "errors": list
        }
    """
```

### CLI Interface
```bash
python3 transition.py <repo-path> <node-id> <new-validity> \
  --evidence '{"timestamp": "...", "sources_checked": [...], "verifier": "..."}' \
  [--dry-run] [--json]
```

### Validation Rules
- Cannot transition to "current" without evidence of source verification
- Cannot transition from "current" to "unverified" without explicit reason
- Evidence must include timestamp, sources checked, and verifier identity
- All transitions are logged to `ICC/transition-log.json`

### Usage Example
```bash
# Transition a node to "current" after verification
python3 transition.py ~/apps/telegraf_toolkit backend-api current \
  --evidence '{
    "timestamp": "2026-12-10T12:00:00Z",
    "sources_checked": ["backend/cmd/api/", "backend/internal/httpapi/"],
    "verifier": "llm-agent-xyz",
    "notes": "Verified all API endpoints match implementation"
  }'

# Dry-run to validate without making changes
python3 transition.py ~/apps/telegraf_toolkit backend-api current \
  --evidence '{"timestamp": "...", "sources_checked": [...], "verifier": "..."}' \
  --dry-run
```

### Exit Codes
- `0`: Transition successful (or dry-run validation passed)
- `1`: Transition failed or invalid
- `2`: Usage error

### Implementation Status
✅ **Implemented** — Full implementation with evidence recording and transition logging

---

## Interface 2: Overlay Validator

### Purpose
Validate that declared overlay state matches actual Git working tree state. Detects mismatches between declared overlay and reality.

### Location
`research/icc/semantic-query/overlay_validator.py`

### Function Signature
```python
def validate_overlay(
    repo_path: Path,
    node_id: str,
    declared_overlay: str  # "unknown" | "clean" | "audited"
) -> dict:
    """
    Validate that declared overlay matches actual Git state.
    
    Returns:
        {
            "valid": bool,
            "declared_overlay": str,
            "actual_state": str,  # Computed from Git
            "mismatches": list,
            "recommendation": str
        }
    """
```

### CLI Interface
```bash
python3 overlay_validator.py <repo-path> <node-id> [--json]
```

### Validation Logic
- If `declared_overlay == "clean"`: Check that no sources are modified/untracked
- If `declared_overlay == "unknown"`: Always valid (no assertion)
- If `declared_overlay == "audited"`: Require fingerprints object in state
- Compute actual state from Git diff and untracked files

### Usage Example
```bash
# Validate overlay for a specific node
python3 overlay_validator.py ~/apps/telegraf_toolkit backend-api

# Output as JSON for programmatic use
python3 overlay_validator.py ~/apps/telegraf_toolkit backend-api --json
```

### Exit Codes
- `0`: Overlay valid or consistent
- `1`: Overlay invalid or mismatch detected
- `2`: Usage error

### Implementation Status
✅ **Implemented** — Full implementation with Git state checking and mismatch detection

---

## Interface 3: Report Reconciler

### Purpose
Detect inconsistencies between reports (BOOTSTRAP_REPORT.md, MAINTENANCE_REPORT.md) and manifest state. Flags conflicts for resolution.

### Location
`research/icc/semantic-query/report_reconciler.py` (to be implemented in M5)

### Function Signature
```python
def reconcile_reports(
    repo_path: Path,
    report_paths: list[Path]  # e.g., [BOOTSTRAP_REPORT.md, MAINTENANCE_REPORT.md]
) -> dict:
    """
    Reconcile report claims with manifest state.
    
    Returns:
        {
            "consistent": bool,
            "conflicts": [
                {
                    "node_id": str,
                    "report_claim": str,
                    "manifest_state": str,
                    "severity": "warning" | "error"
                }
            ],
            "recommendations": list
        }
    """
```

### CLI Interface
```bash
python3 report-reconciler.py <repo-path> \
  --reports ICC/BOOTSTRAP_REPORT.md ICC/MAINTENANCE_REPORT.md \
  [--json]
```

### Reconciliation Logic
- Parse reports to extract node state claims (validity, overlay)
- Compare against manifest.json state
- Flag conflicts where report and manifest disagree
- Suggest resolution (update manifest or update report)

### Usage Example
```bash
# Reconcile reports with manifest
python3 report-reconciler.py ~/apps/telegraf_toolkit \
  --reports ICC/BOOTSTRAP_REPORT.md ICC/MAINTENANCE_REPORT.md

# Output as JSON
python3 report-reconciler.py ~/apps/telegraf_toolkit \
  --reports ICC/BOOTSTRAP_REPORT.md ICC/MAINTENANCE_REPORT.md --json
```

### Implementation Status
⏳ **Designed** — Specification complete, implementation deferred to M5

---

## Interface 4: Dispatch Orchestrator

### Purpose
Control the flow from plan to execution with bounded operations. Prevents redundant or conflicting operations and detects convergence.

### Location
`research/icc/semantic-query/dispatch.py` (to be implemented in M5)

### Function Signature
```python
def orchestrate_dispatch(
    repo_path: Path,
    max_operations: int = 10,
    dry_run: bool = False
) -> dict:
    """
    Orchestrate maintenance dispatch with bounded operations.
    
    Returns:
        {
            "operations_executed": int,
            "operations_remaining": int,
            "completed": [
                {
                    "node_id": str,
                    "action": str,
                    "status": "success" | "failed" | "skipped",
                    "evidence": dict
                }
            ],
            "next_actions": list,
            "converged": bool  # True if no more operations needed
        }
    """
```

### CLI Interface
```bash
python3 dispatch.py <repo-path> \
  [--max-operations 10] \
  [--dry-run] \
  [--json]
```

### Orchestration Logic
1. Run planner to get worklist
2. Select next operation by priority
3. Execute operation (validate, transition, update)
4. Record evidence and outcome
5. Repeat until max_operations reached or worklist empty
6. Return convergence status

### Usage Example
```bash
# Orchestrate dispatch with default limits
python3 dispatch.py ~/apps/telegraf_toolkit

# Limit to 5 operations
python3 dispatch.py ~/apps/telegraf_toolkit --max-operations 5

# Dry-run to see what would be executed
python3 dispatch.py ~/apps/telegraf_toolkit --dry-run
```

### Implementation Status
⏳ **Designed** — Specification complete, implementation deferred to M5

---

## Integration Points

### With Existing Planner
The transition engine and overlay validator can be invoked after the planner generates a worklist:

```python
from planner import plan_maintenance
from transition import transition_validity
from overlay_validator import validate_overlay

# Get maintenance plan
plan = plan_maintenance(repo_path)

# For each affected node, validate overlay and transition validity
for item in plan["worklist"]:
    node_id = item["node_id"]
    
    # Validate overlay first
    overlay_result = validate_overlay(repo_path, node_id)
    if not overlay_result["valid"]:
        print(f"Overlay mismatch for {node_id}: {overlay_result['mismatches']}")
        continue
    
    # Transition validity based on verification evidence
    transition_result = transition_validity(
        repo_path,
        node_id,
        "current",
        evidence={
            "timestamp": datetime.now(timezone.utc).isoformat(),
            "sources_checked": item["reason"],
            "verifier": "llm-agent-xyz"
        }
    )
```

### With BLACK SHEEP WALL Directive
The dispatch orchestrator would be invoked during BLACK SHEEP WALL maintenance:

```markdown
## BLACK SHEEP WALL Workflow (Updated)

1. Run planner to detect changes and generate worklist
2. Invoke dispatch orchestrator to execute bounded operations
3. For each operation:
   a. Validate overlay state
   b. Verify semantic facts against sources
   c. Transition validity with evidence
   d. Record outcome
4. Check convergence status
5. If converged, report REUSE; otherwise, continue or stop
```

---

## Testing Strategy

### Unit Tests
Each interface should have comprehensive unit tests:

**transition.py:**
- Test valid transitions (unverified → current with evidence)
- Test invalid transitions (current → unverified without reason)
- Test missing evidence (cannot transition to current without sources_checked)
- Test dry-run mode
- Test transition logging

**overlay_validator.py:**
- Test clean overlay with clean working tree
- Test clean overlay with dirty working tree (mismatch)
- Test unknown overlay (always valid)
- Test audited overlay with and without fingerprints
- Test missing sources

### Integration Tests
Test interfaces working together:

1. **Convergence Scenario:**
   - Create manifest with unverified nodes
   - Run planner (detects no changes)
   - Verify nodes remain unverified
   - Manually verify and transition to current
   - Run planner again (should still show no maintenance)
   - Verify REUSE achieved

2. **Overlay Mismatch Scenario:**
   - Create manifest with clean overlay
   - Modify source files (making working tree dirty)
   - Run overlay validator (should detect mismatch)
   - Update overlay to reflect actual state
   - Re-run validator (should pass)

3. **Report Conflict Scenario:**
   - Create manifest with current validity
   - Create report claiming unverified
   - Run report reconciler (should detect conflict)
   - Resolve conflict (update manifest or report)
   - Re-run reconciler (should be consistent)

---

## Implementation Roadmap

### M4 (Current)
✅ Implement `transition.py` with evidence recording  
✅ Implement `overlay_validator.py` with Git state checking  
✅ Document all interfaces  
✅ Create unit tests for implemented interfaces

### M5 (Next)
⏳ Implement `report_reconciler.py`  
⏳ Implement `dispatch.py` orchestrator  
⏳ Integrate interfaces into existing workflow  
⏳ Test end-to-end convergence scenario

### M6 (Validation)
⏳ Create regression tests for safe convergence  
⏳ Test unchanged verified REUSE  
⏳ Test unverified/unknown rejection  
⏳ Test relevant dirty delta handling  
⏳ Test report non-authority  
⏳ Test reciprocal links preservation  
⏳ Test interruption recovery  
⏳ Test unrelated work preservation

---

## Acceptance Criteria Status

✅ **Validity transition interface designed and implemented:**
- Function signature and CLI interface specified
- Evidence recording mechanism defined
- Validation rules documented
- Implementation complete

✅ **Overlay validator interface designed and implemented:**
- Function signature and CLI interface specified
- Git state checking logic defined
- Mismatch detection working
- Implementation complete

✅ **Report reconciler interface designed:**
- Function signature and CLI interface specified
- Parsing logic for report claims defined
- Conflict detection specified
- Implementation deferred to M5

✅ **Dispatch orchestrator interface designed:**
- Function signature and CLI interface specified
- Bounded operation logic defined
- Convergence detection specified
- Implementation deferred to M5

✅ **Documentation complete:**
- This document specifies all interfaces
- Usage examples provided
- Integration points identified
- Testing strategy documented

---

## Conclusion

**M4 Complete.** Two core interfaces implemented:

1. ✅ **Validity Transition Engine** (`transition.py`): Automates validity state transitions with evidence recording and audit logging
2. ✅ **Overlay Validator** (`overlay_validator.py`): Validates overlay state against actual Git working tree

Two interfaces designed but deferred to M5:

3. ⏳ **Report Reconciler**: Detects inconsistencies between reports and manifest state
4. ⏳ **Dispatch Orchestrator**: Controls bounded execution flow from plan to completion

These interfaces address the root causes identified in M3 by providing automated mechanisms for validity transitions, overlay validation, and (in M5) report reconciliation and dispatch orchestration.

**Next Action:** Compose M5 task to implement evidence-supported corrections using these interfaces, including report reconciler and dispatch orchestrator implementation.