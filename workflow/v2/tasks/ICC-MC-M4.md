# ICC-MC-M4 — identify mechanical LLM operations and minimal deterministic interfaces

**Package:** ICC-MAINTENANCE-CONVERGENCE-001  
**Intent:** Design minimal deterministic interfaces to support automated validity transitions, overlay validation, report reconciliation, and dispatch orchestration. M3 identified that convergence failure stems from manual state management without automated enforcement.

## Context

M3 root cause analysis established:
- ✅ Planner logic is correct (doesn't touch validity states)
- ✅ Validator logic is correct (validates consistency but doesn't transition states)
- ❌ No automated validity transition mechanism exists
- ⚠️ Overlay semantic gap (no validation against actual Git state)
- ⚠️ No report/state reconciliation
- ❌ No dispatch orchestration

**Core problem:** Validity states are manually managed by the LLM without automated verification, transition logic, or consistency enforcement.

## Objective

Design minimal deterministic interfaces that:
1. **Automate validity transitions** based on verified evidence
2. **Validate overlay correctness** against actual Git working tree state
3. **Reconcile reports with manifest state** to detect inconsistencies
4. **Orchestrate dispatch** to control the flow from plan to execution

## Design Principles

### 1. Minimal Deterministic Interfaces
- Each interface should be a single Python function or CLI command
- No external dependencies (Python 3 stdlib + Git only)
- Clear inputs, outputs, and exit codes
- Idempotent where possible
- No semantic certification from structural checks alone

### 2. Evidence-Based Transitions
- Validity transitions require recorded evidence (timestamp, sources checked, verifier)
- No automatic "current" without explicit verification record
- Transitions are auditable and reversible

### 3. Separation of Concerns
- Planner: Detect changes, generate worklist (already correct)
- Validator: Check structural consistency (already correct)
- **New:** Transition engine: Manage state changes based on evidence
- **New:** Overlay validator: Check overlay against Git state
- **New:** Report reconciler: Detect report/manifest conflicts
- **New:** Dispatch orchestrator: Control execution flow

### 4. Preserve LLM Semantic Responsibility
- LLM still responsible for semantic understanding and verification
- Deterministic interfaces support, not replace, LLM judgment
- No automatic semantic truth certification

## Interface Specifications

### Interface 1: Validity Transition Engine

**Purpose:** Automate validity state transitions based on verified evidence.

**Function signature:**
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

**CLI interface:**
```bash
python3 transition.py <repo-path> <node-id> <new-validity> \
  --evidence '{"timestamp": "...", "sources_checked": [...], "verifier": "..."}' \
  [--dry-run] [--json]
```

**Validation rules:**
- Cannot transition to "current" without evidence of source verification
- Cannot transition from "current" to "unverified" without explicit reason
- Evidence must include timestamp, sources checked, and verifier identity
- All transitions are logged to `ICC/transition-log.json`

**Implementation location:**
- `research/icc/semantic-query/transition.py` (new file)

### Interface 2: Overlay Validator

**Purpose:** Validate overlay state against actual Git working tree.

**Function signature:**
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

**CLI interface:**
```bash
python3 overlay-validator.py <repo-path> <node-id> [--json]
```

**Validation logic:**
- If declared_overlay == "clean": Check that no sources are modified/untracked
- If declared_overlay == "unknown": Always valid (no assertion)
- If declared_overlay == "audited": Require fingerprints object in state
- Compute actual state from Git diff and untracked files

**Implementation location:**
- `research/icc/semantic-query/overlay_validator.py` (new file)

### Interface 3: Report Reconciler

**Purpose:** Detect inconsistencies between reports and manifest state.

**Function signature:**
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

**CLI interface:**
```bash
python3 report-reconciler.py <repo-path> \
  --reports ICC/BOOTSTRAP_REPORT.md ICC/MAINTENANCE_REPORT.md \
  [--json]
```

**Reconciliation logic:**
- Parse reports to extract node state claims (validity, overlay)
- Compare against manifest.json state
- Flag conflicts where report and manifest disagree
- Suggest resolution (update manifest or update report)

**Implementation location:**
- `research/icc/semantic-query/report_reconciler.py` (new file)

### Interface 4: Dispatch Orchestrator

**Purpose:** Control the flow from plan to execution with bounded operations.

**Function signature:**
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

**CLI interface:**
```bash
python3 dispatch.py <repo-path> \
  [--max-operations 10] \
  [--dry-run] \
  [--json]
```

**Orchestration logic:**
1. Run planner to get worklist
2. Select next operation by priority
3. Execute operation (validate, transition, update)
4. Record evidence and outcome
5. Repeat until max_operations reached or worklist empty
6. Return convergence status

**Implementation location:**
- `research/icc/semantic-query/dispatch.py` (new file)

## Implementation Plan

### Phase 1: Core Interfaces (M4)
1. Implement `transition.py` with evidence recording
2. Implement `overlay_validator.py` with Git state checking
3. Add unit tests for each interface
4. Document interfaces in `research/icc/maintenance-convergence/M4-INTERFACES.md`

### Phase 2: Integration (M5)
1. Implement `report_reconciler.py`
2. Implement `dispatch.py` orchestrator
3. Integrate interfaces into existing workflow
4. Test end-to-end convergence scenario

### Phase 3: Validation (M6)
1. Create regression tests for safe convergence
2. Test unchanged verified REUSE
3. Test unverified/unknown rejection
4. Test relevant dirty delta handling
5. Test report non-authority
6. Test reciprocal links preservation
7. Test interruption recovery
8. Test unrelated work preservation

## Acceptance Criteria

✅ **Validity transition interface designed and implemented:**
- Function signature and CLI interface specified
- Evidence recording mechanism defined
- Validation rules documented
- Unit tests passing

✅ **Overlay validator interface designed and implemented:**
- Function signature and CLI interface specified
- Git state checking logic defined
- Mismatch detection working
- Unit tests passing

✅ **Report reconciler interface designed:**
- Function signature and CLI interface specified
- Parsing logic for report claims defined
- Conflict detection working
- Implementation deferred to M5 if needed

✅ **Dispatch orchestrator interface designed:**
- Function signature and CLI interface specified
- Bounded operation logic defined
- Convergence detection working
- Implementation deferred to M5 if needed

✅ **Documentation complete:**
- M4-INTERFACES.md documents all interfaces
- Usage examples provided
- Integration points identified
- Test coverage documented

## Out of Scope

❌ Full implementation of all interfaces (M5)  
❌ Downstream execution or production adoption  
❌ Semantic certification (structural tests only)  
❌ Exact replay of pilot runs (impossible without logs)

## Roadmap Position

**Next eligible task after M4:** M5 — implement evidence-supported corrections in research engine and optional pilot directives.

M4 provides the interface specifications needed for M5 to implement corrections. M6 will validate that the corrections achieve safe convergence.

## Checkpoint

After completing M4:
1. Update state.md: CURRENT → ICC-MC-M5, checkpoint 83
2. Update handoff.md with interface designs
3. Commit and push non-force to research/icc-maintenance-convergence branch
4. Continue automatically to M5 composition within scope

**Stop conditions:** Genuine blocker, authority boundary, or completion of all tasks through M7.