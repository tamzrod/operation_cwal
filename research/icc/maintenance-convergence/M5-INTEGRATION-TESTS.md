# M5 Integration Tests — End-to-End Convergence Validation

**Package:** ICC-MAINTENANCE-CONVERGENCE-001  
**Task:** M5 — implement evidence-supported corrections  
**Date:** 2026-12-10  
**Checkpoint:** 83

## Overview

This document describes integration tests that validate the complete correction workflow using the implemented interfaces:
- Planner (existing)
- Validator (existing)
- Transition engine (`transition.py`)
- Overlay validator (`overlay_validator.py`)
- Report reconciler (`report_reconciler.py`)
- Dispatch orchestrator (`dispatch.py`)

## Test Environment Setup

### Prerequisites
- Python 3 stdlib + Git only
- No external dependencies
- Test repositories created in temporary directories

### Test Harness Location
`research/icc/maintenance-convergence/M5-INTEGRATION-TESTS.md` (this document)

---

## Test Scenario 1: Convergence with Unchanged Sources

### Objective
Verify that when sources are unchanged, the dispatch orchestrator achieves convergence without executing any operations.

### Setup
1. Create test repository with ICC manifest
2. Create 3 nodes, all with `validity: "unverified"`, `overlay: "unknown"`
3. Ensure all source files exist and are unchanged (committed to Git)

### Test Steps
```bash
# Step 1: Run dispatch orchestrator
python3 research/icc/semantic-query/dispatch.py /tmp/test_repo --json

# Step 2: Verify no operations executed
# Expected: operations_executed = 0, converged = true

# Step 3: Manually transition nodes to current with evidence
python3 research/icc/semantic-query/transition.py /tmp/test_repo node1 current \
  --evidence '{"timestamp": "2026-12-10T12:00:00Z", "sources_checked": ["src1"], "verifier": "test"}'

python3 research/icc/semantic-query/transition.py /tmp/test_repo node2 current \
  --evidence '{"timestamp": "2026-12-10T12:01:00Z", "sources_checked": ["src2"], "verifier": "test"}'

python3 research/icc/semantic-query/transition.py /tmp/test_repo node3 current \
  --evidence '{"timestamp": "2026-12-10T12:02:00Z", "sources_checked": ["src3"], "verifier": "test"}'

# Step 4: Run dispatch orchestrator again
python3 research/icc/semantic-query/dispatch.py /tmp/test_repo --json

# Step 5: Verify REUSE achieved
# Expected: operations_executed = 0, converged = true, no maintenance required
```

### Expected Results
- ✅ First dispatch: No operations executed (sources unchanged)
- ✅ Transitions succeed with evidence recording
- ✅ Second dispatch: Converged, no maintenance required
- ✅ Transition log records all transitions

### Actual Results
**Status:** ⏳ Pending execution

---

## Test Scenario 2: Source Change Detection

### Objective
Verify that when sources change, the dispatch orchestrator detects affected nodes and proposes maintenance.

### Setup
1. Create test repository with ICC manifest
2. Create 2 nodes with `validity: "current"`, `overlay: "clean"`
3. Commit all source files to Git

### Test Steps
```bash
# Step 1: Modify a source file
echo "# Updated content" >> /tmp/test_repo/src1.md

# Step 2: Run dispatch orchestrator
python3 research/icc/semantic-query/dispatch.py /tmp/test_repo --json

# Step 3: Verify operation executed for affected node
# Expected: operations_executed = 1, node with src1 dependency skipped (sources changed)

# Step 4: Check that validity was NOT auto-transitioned
# Expected: Node remains "current" but flagged for manual verification
```

### Expected Results
- ✅ Planner detects source change
- ✅ Affected node identified in worklist
- ✅ Dispatch orchestrator skips auto-transition (sources changed)
- ✅ Operation marked as "skipped" with reason

### Actual Results
**Status:** ⏳ Pending execution

---

## Test Scenario 3: Overlay Mismatch Detection

### Objective
Verify that the overlay validator detects mismatches between declared overlay and actual Git state.

### Setup
1. Create test repository with ICC manifest
2. Create node with `overlay: "clean"`
3. Ensure source files are committed (clean working tree)

### Test Steps
```bash
# Step 1: Validate overlay (should pass)
python3 research/icc/semantic-query/overlay_validator.py /tmp/test_repo node1 --json

# Step 2: Modify source file (make working tree dirty)
echo "# Modified" >> /tmp/test_repo/src1.md

# Step 3: Validate overlay again (should fail)
python3 research/icc/semantic-query/overlay_validator.py /tmp/test_repo node1 --json

# Step 4: Update overlay to "unknown"
# (Manual edit or use transition engine if supported)

# Step 5: Validate overlay again (should pass)
python3 research/icc/semantic-query/overlay_validator.py /tmp/test_repo node1 --json
```

### Expected Results
- ✅ First validation: PASS (clean overlay matches clean working tree)
- ✅ Second validation: FAIL (clean overlay but dirty working tree)
- ✅ Third validation: PASS (unknown overlay always valid)

### Actual Results
**Status:** ⏳ Pending execution

---

## Test Scenario 4: Report/Manifest Conflict Detection

### Objective
Verify that the report reconciler detects conflicts between reports and manifest state.

### Setup
1. Create test repository with ICC manifest
2. Create node with `validity: "current"`
3. Create BOOTSTRAP_REPORT.md claiming node is "unverified"

### Test Steps
```bash
# Step 1: Run report reconciler
python3 research/icc/semantic-query/report_reconciler.py /tmp/test_repo \
  --reports ICC/BOOTSTRAP_REPORT.md --json

# Step 2: Verify conflict detected
# Expected: consistent = false, conflicts list contains validity mismatch

# Step 3: Update manifest to match report (or update report)
python3 research/icc/semantic-query/transition.py /tmp/test_repo node1 unverified \
  --evidence '{"timestamp": "2026-12-10T12:00:00Z", "reason": "Aligning with report"}'

# Step 4: Run report reconciler again
python3 research/icc/semantic-query/report_reconciler.py /tmp/test_repo \
  --reports ICC/BOOTSTRAP_REPORT.md --json

# Step 5: Verify consistency achieved
# Expected: consistent = true, no conflicts
```

### Expected Results
- ✅ First reconciliation: FAIL (conflict detected)
- ✅ Conflict message identifies node and states
- ✅ Second reconciliation: PASS (consistent after resolution)

### Actual Results
**Status:** ⏳ Pending execution

---

## Test Scenario 5: Bounded Operation Limit

### Objective
Verify that the dispatch orchestrator respects the max_operations limit.

### Setup
1. Create test repository with ICC manifest
2. Create 5 nodes, all with sources that have changed
3. Ensure worklist has 5 items

### Test Steps
```bash
# Step 1: Run dispatch with max_operations=2
python3 research/icc/semantic-query/dispatch.py /tmp/test_repo --max-operations 2 --json

# Step 2: Verify only 2 operations executed
# Expected: operations_executed = 2, operations_remaining = 3

# Step 3: Run dispatch again with max_operations=3
python3 research/icc/semantic-query/dispatch.py /tmp/test_repo --max-operations 3 --json

# Step 4: Verify remaining operations executed
# Expected: operations_executed = 3, operations_remaining = 0, converged = true
```

### Expected Results
- ✅ First dispatch: Only 2 operations executed
- ✅ Second dispatch: Remaining 3 operations executed
- ✅ Convergence achieved after all operations complete

### Actual Results
**Status:** ⏳ Pending execution

---

## Test Scenario 6: Transition Evidence Recording

### Objective
Verify that validity transitions are properly recorded with evidence in the transition log.

### Setup
1. Create test repository with ICC manifest
2. Create node with `validity: "unverified"`

### Test Steps
```bash
# Step 1: Transition to current with evidence
python3 research/icc/semantic-query/transition.py /tmp/test_repo node1 current \
  --evidence '{
    "timestamp": "2026-12-10T12:00:00Z",
    "sources_checked": ["src1", "src2"],
    "verifier": "test-agent",
    "notes": "Verified all facts against sources"
  }'

# Step 2: Check transition log
cat /tmp/test_repo/ICC/transition-log.json

# Step 3: Verify evidence recorded
# Expected: Log entry with timestamp, node_id, old/new validity, full evidence
```

### Expected Results
- ✅ Transition succeeds
- ✅ Transition log created at `ICC/transition-log.json`
- ✅ Log entry contains all evidence fields
- ✅ Timestamp is ISO format UTC

### Actual Results
**Status:** ⏳ Pending execution

---

## Test Scenario 7: Invalid Transition Prevention

### Objective
Verify that invalid transitions are prevented (e.g., transitioning to "current" without evidence).

### Setup
1. Create test repository with ICC manifest
2. Create node with `validity: "unverified"`

### Test Steps
```bash
# Step 1: Try to transition to current without sources_checked
python3 research/icc/semantic-query/transition.py /tmp/test_repo node1 current \
  --evidence '{"timestamp": "2026-12-10T12:00:00Z", "verifier": "test"}'

# Step 2: Verify transition failed
# Expected: Exit code 1, error message about missing sources_checked

# Step 3: Try to transition from current to unverified without reason
python3 research/icc/semantic-query/transition.py /tmp/test_repo node1 unverified \
  --evidence '{"timestamp": "2026-12-10T12:00:00Z"}'

# Step 4: Verify transition failed
# Expected: Exit code 1, error message about missing reason
```

### Expected Results
- ✅ First transition: FAIL (missing sources_checked)
- ✅ Second transition: FAIL (missing reason)
- ✅ Error messages are clear and actionable

### Actual Results
**Status:** ⏳ Pending execution

---

## Execution Plan

### Phase 1: Create Test Fixtures
- Write Python script to create test repositories with various configurations
- Generate ICC manifests with different node states
- Create source files and commit to Git

### Phase 2: Execute Tests
- Run each test scenario in sequence
- Capture outputs and exit codes
- Record actual results vs expected results

### Phase 3: Analyze Results
- Identify any failures or unexpected behaviors
- Document root causes for failures
- Propose corrections if needed

### Phase 4: Document Results
- Update this document with actual results
- Create summary of test coverage
- Identify gaps or areas needing additional tests

---

## Success Criteria

✅ **All test scenarios executed:**
- Convergence with unchanged sources
- Source change detection
- Overlay mismatch detection
- Report/manifest conflict detection
- Bounded operation limit
- Transition evidence recording
- Invalid transition prevention

✅ **All tests pass:**
- Expected behaviors match actual results
- No unexpected failures
- Error handling works correctly

✅ **Evidence recorded:**
- Test outputs captured
- Transition logs verified
- Conflict reports generated

✅ **Documentation complete:**
- This document updated with actual results
- Summary of test coverage provided
- Gaps identified and documented

---

## Next Steps

After completing integration tests:
1. Update state.md: CURRENT → ICC-MC-M6, checkpoint 84
2. Update handoff.md with test results summary
3. Commit and push non-force to research/icc-maintenance-convergence branch
4. Continue automatically to M6 composition within scope

**M6 Focus:** Convergence regression testing with comprehensive test matrix covering all edge cases and failure modes.