# ICC-MC-M5 — implement evidence-supported corrections in research engine and optional pilot directives

**Package:** ICC-MAINTENANCE-CONVERGENCE-001  
**Intent:** Implement the remaining interfaces (report reconciler, dispatch orchestrator) and integrate all M4 interfaces into a cohesive correction workflow that achieves safe convergence to REUSE.

## Context

M4 completed:
- ✅ Validity transition engine implemented (`transition.py`)
- ✅ Overlay validator implemented (`overlay_validator.py`)
- ⏳ Report reconciler designed but not implemented
- ⏳ Dispatch orchestrator designed but not implemented

M3 root cause: Convergence failure caused by manual validity state management without automated verification, transition logic, or consistency enforcement.

## Objective

Implement the remaining interfaces and integrate them into a complete correction workflow that:
1. Detects when sources change and generates maintenance worklist
2. Validates overlay state against actual Git working tree
3. Transitions validity states with recorded evidence
4. Reconciles reports with manifest state to detect inconsistencies
5. Orchestrates bounded dispatch operations toward convergence
6. Achieves safe REUSE when no changes are detected

## Implementation Tasks

### Task 1: Implement Report Reconciler

**File:** `research/icc/semantic-query/report_reconciler.py`

**Requirements:**
- Parse BOOTSTRAP_REPORT.md and MAINTENANCE_REPORT.md to extract node state claims
- Compare report claims against manifest.json state
- Detect conflicts where report and manifest disagree
- Flag conflicts with severity levels (warning vs error)
- Suggest resolution (update manifest or update report)

**Parsing Strategy:**
- Look for patterns like "node X is current/unverified"
- Look for validity state mentions in report text
- Extract overlay state claims if present
- Handle missing or malformed reports gracefully

**Acceptance Criteria:**
- ✅ Parses reports and extracts state claims
- ✅ Detects conflicts between reports and manifest
- ✅ Provides actionable recommendations
- ✅ Unit tests passing

### Task 2: Implement Dispatch Orchestrator

**File:** `research/icc/semantic-query/dispatch.py`

**Requirements:**
- Run planner to get worklist
- Select next operation by priority
- Execute operation using transition engine and overlay validator
- Record evidence and outcome for each operation
- Repeat until max_operations reached or worklist empty
- Return convergence status (True if no more operations needed)

**Orchestration Flow:**
```python
1. plan = plan_maintenance(repo_path)
2. while worklist and operations_executed < max_operations:
     a. Select highest priority item
     b. Validate overlay state
     c. If overlay valid, transition validity with evidence
     d. Record outcome
     e. Remove from worklist
3. Return convergence status
```

**Acceptance Criteria:**
- ✅ Executes bounded operations from worklist
- ✅ Integrates transition engine and overlay validator
- ✅ Records evidence for each operation
- ✅ Detects convergence (empty worklist)
- ✅ Unit tests passing

### Task 3: Integration Testing

**File:** `research/icc/maintenance-convergence/M5-INTEGRATION-TESTS.md`

**Test Scenarios:**

1. **Convergence Scenario:**
   - Create manifest with unverified nodes and unchanged sources
   - Run dispatch orchestrator
   - Verify no operations executed (sources unchanged)
   - Manually verify and transition to current
   - Run dispatch again
   - Verify REUSE achieved (no maintenance required)

2. **Source Change Scenario:**
   - Create manifest with current nodes
   - Modify source files
   - Run dispatch orchestrator
   - Verify operations executed for affected nodes
   - Verify validity transitions recorded with evidence

3. **Overlay Mismatch Scenario:**
   - Create manifest with clean overlay
   - Modify source files (making working tree dirty)
   - Run dispatch orchestrator
   - Verify overlay mismatch detected
   - Verify operation skipped or overlay updated

4. **Report Conflict Scenario:**
   - Create manifest with current validity
   - Create report claiming unverified
   - Run report reconciler
   - Verify conflict detected
   - Resolve conflict and re-run
   - Verify consistency achieved

**Acceptance Criteria:**
- ✅ All test scenarios documented
- ✅ Test results recorded
- ✅ Failures analyzed and addressed

### Task 4: Optional Pilot Directive Integration

**File:** `versions/v2/MAP.md` (optional section)

**Requirements:**
- Add optional section documenting how to use the new interfaces during BLACK SHEEP WALL
- Provide usage examples for transition engine and overlay validator
- Document when to invoke report reconciler and dispatch orchestrator
- Preserve existing MAP.md content

**Acceptance Criteria:**
- ✅ Optional integration documented
- ✅ Usage examples provided
- ✅ Existing content preserved
- ✅ No production adoption without separate authorization

## Implementation Order

1. **Report Reconciler** — Needed for detecting report/state conflicts
2. **Dispatch Orchestrator** — Integrates all interfaces into cohesive workflow
3. **Integration Testing** — Validates end-to-end convergence
4. **Pilot Directive Integration** — Documents usage for downstream repositories

## Acceptance Criteria (Overall)

✅ **Report reconciler implemented:**
- Parses reports and extracts state claims
- Detects conflicts between reports and manifest
- Provides actionable recommendations
- Unit tests passing

✅ **Dispatch orchestrator implemented:**
- Executes bounded operations from worklist
- Integrates transition engine and overlay validator
- Records evidence for each operation
- Detects convergence
- Unit tests passing

✅ **Integration tests complete:**
- All test scenarios documented and executed
- Test results recorded
- Failures analyzed and addressed

✅ **Optional pilot directive integration:**
- Usage documented in MAP.md (optional section)
- Examples provided
- Existing content preserved

✅ **End-to-end convergence demonstrated:**
- Synthetic test shows safe convergence to REUSE
- No manual state management required
- Evidence recorded for all transitions

## Out of Scope

❌ Downstream execution or production adoption  
❌ Semantic certification (structural tests only)  
❌ Exact replay of pilot runs (impossible without logs)  
❌ Changes to existing planner or validator logic (already correct)

## Roadmap Position

**Next eligible task after M5:** M6 — convergence regression testing.

M5 provides the implemented corrections needed for M6 to validate safe convergence through comprehensive regression tests.

## Checkpoint

After completing M5:
1. Update state.md: CURRENT → ICC-MC-M6, checkpoint 84
2. Update handoff.md with implementation summary
3. Commit and push non-force to research/icc-maintenance-convergence branch
4. Continue automatically to M6 composition within scope

**Stop conditions:** Genuine blocker, authority boundary, or completion of all tasks through M7.