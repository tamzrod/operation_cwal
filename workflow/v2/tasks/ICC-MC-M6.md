# ICC-MC-M6 — convergence regression testing

**Package:** ICC-MAINTENANCE-CONVERGENCE-001  
**Intent:** Validate that the implemented corrections achieve safe convergence to REUSE through comprehensive regression testing covering all edge cases and failure modes.

## Context

M5 completed:
- ✅ Report reconciler implemented (`report_reconciler.py`)
- ✅ Dispatch orchestrator implemented (`dispatch.py`)
- ✅ All four interfaces available and integrated
- ⏳ Integration test scenarios documented but not executed

M3-M4 established the root causes and designed interfaces. M5 implemented the corrections. M6 validates that these corrections actually work.

## Objective

Execute comprehensive regression tests to validate:
1. Safe convergence to REUSE when sources are unchanged
2. Correct handling of source changes
3. Overlay validation against actual Git state
4. Report/manifest conflict detection and resolution
5. Bounded operation limits
6. Evidence recording for all transitions
7. Prevention of invalid transitions
8. Preservation of unrelated work
9. Interruption recovery
10. Reciprocal link maintenance

## Test Matrix

### Category 1: Convergence Tests

#### Test 1.1: Unchanged Sources → REUSE
- **Setup:** All nodes unverified, sources unchanged
- **Action:** Run dispatch orchestrator
- **Expected:** No operations executed, converged=true
- **Validation:** Verify no maintenance proposed

#### Test 1.2: Verified Nodes → REUSE
- **Setup:** All nodes current with evidence, sources unchanged
- **Action:** Run dispatch orchestrator
- **Expected:** No operations executed, converged=true
- **Validation:** Verify REUSE achieved

#### Test 1.3: Mixed Validity → Partial Convergence
- **Setup:** Some nodes current, some unverified, sources unchanged
- **Action:** Run dispatch orchestrator
- **Expected:** No operations for unchanged sources
- **Validation:** Verify only verified nodes remain current

### Category 2: Source Change Tests

#### Test 2.1: Single Source Modified
- **Setup:** Node with single source, source modified
- **Action:** Run dispatch orchestrator
- **Expected:** Operation skipped (manual verification required)
- **Validation:** Verify node flagged for maintenance

#### Test 2.2: Multiple Sources Modified
- **Setup:** Node with multiple sources, some modified
- **Action:** Run dispatch orchestrator
- **Expected:** Operation skipped, all changed sources identified
- **Validation:** Verify evidence lists all changed sources

#### Test 2.3: Source Deleted
- **Setup:** Node source file deleted
- **Action:** Run dispatch orchestrator
- **Expected:** Operation with priority 1 (missing source)
- **Validation:** Verify error handling for missing sources

#### Test 2.4: New Untracked Source
- **Setup:** Node declares source that is untracked
- **Action:** Run dispatch orchestrator
- **Expected:** Operation with priority 3 (untracked source)
- **Validation:** Verify recommendation to add to git or remove from manifest

### Category 3: Overlay Validation Tests

#### Test 3.1: Clean Overlay + Clean Working Tree
- **Setup:** Node overlay="clean", all sources committed
- **Action:** Run overlay validator
- **Expected:** PASS
- **Validation:** Verify actual_state="clean"

#### Test 3.2: Clean Overlay + Dirty Working Tree
- **Setup:** Node overlay="clean", sources modified
- **Action:** Run overlay validator
- **Expected:** FAIL with mismatch
- **Validation:** Verify actual_state="dirty", recommendation provided

#### Test 3.3: Unknown Overlay
- **Setup:** Node overlay="unknown"
- **Action:** Run overlay validator
- **Expected:** PASS (always valid)
- **Validation:** Verify no validation needed

#### Test 3.4: Audited Overlay Without Fingerprints
- **Setup:** Node overlay="audited", no fingerprints object
- **Action:** Run overlay validator
- **Expected:** FAIL
- **Validation:** Verify error about missing fingerprints

#### Test 3.5: Audited Overlay With Fingerprints
- **Setup:** Node overlay="audited", fingerprints object present
- **Action:** Run overlay validator
- **Expected:** PASS
- **Validation:** Verify valid regardless of actual state

### Category 4: Report Reconciliation Tests

#### Test 4.1: Consistent Reports
- **Setup:** Report claims match manifest state
- **Action:** Run report reconciler
- **Expected:** consistent=true, no conflicts
- **Validation:** Verify clean reconciliation

#### Test 4.2: Validity Conflict
- **Setup:** Report says "current", manifest says "unverified"
- **Action:** Run report reconciler
- **Expected:** consistent=false, error-level conflict
- **Validation:** Verify conflict message identifies node and states

#### Test 4.3: Overlay Conflict
- **Setup:** Report says "clean", manifest says "unknown"
- **Action:** Run report reconciler
- **Expected:** consistent=false, warning-level conflict
- **Validation:** Verify conflict detected with appropriate severity

#### Test 4.4: Global Claim Conflict
- **Setup:** Report says "all nodes are unverified", some nodes are current
- **Action:** Run report reconciler
- **Expected:** consistent=false, multiple conflicts
- **Validation:** Verify each conflicting node identified

#### Test 4.5: Missing Node in Manifest
- **Setup:** Report mentions node not in manifest
- **Action:** Run report reconciler
- **Expected:** consistent=false, error-level conflict
- **Validation:** Verify error about node not found

### Category 5: Bounded Operation Tests

#### Test 5.1: Max Operations Limit
- **Setup:** Worklist with 10 items, max_operations=3
- **Action:** Run dispatch orchestrator
- **Expected:** operations_executed=3, operations_remaining=7
- **Validation:** Verify limit respected

#### Test 5.2: Convergence Before Limit
- **Setup:** Worklist with 2 items, max_operations=10
- **Action:** Run dispatch orchestrator
- **Expected:** operations_executed=2, converged=true
- **Validation:** Verify early convergence detected

#### Test 5.3: Empty Worklist
- **Setup:** No maintenance required
- **Action:** Run dispatch orchestrator
- **Expected:** operations_executed=0, converged=true
- **Validation:** Verify immediate convergence

### Category 6: Evidence Recording Tests

#### Test 6.1: Transition Evidence Complete
- **Setup:** Valid transition with all evidence fields
- **Action:** Run transition engine
- **Expected:** Success, log entry created
- **Validation:** Verify timestamp, sources_checked, verifier, notes all recorded

#### Test 6.2: Transition Log Accumulation
- **Setup:** Multiple transitions on same node
- **Action:** Run transition engine multiple times
- **Expected:** All transitions logged in order
- **Validation:** Verify log contains all entries with correct timestamps

#### Test 6.3: Evidence Persistence
- **Setup:** Transition completed, then reload manifest
- **Action:** Check transition log file
- **Expected:** Log persists across sessions
- **Validation:** Verify ICC/transition-log.json exists and is valid JSON

### Category 7: Invalid Transition Prevention Tests

#### Test 7.1: Current Without Sources Checked
- **Setup:** Attempt transition to "current" without sources_checked
- **Action:** Run transition engine
- **Expected:** FAIL with error
- **Validation:** Verify error message about missing sources_checked

#### Test 7.2: Current Without Verifier
- **Setup:** Attempt transition to "current" without verifier
- **Action:** Run transition engine
- **Expected:** FAIL with error
- **Validation:** Verify error message about missing verifier

#### Test 7.3: Current Without Timestamp
- **Setup:** Attempt transition to "current" without timestamp
- **Action:** Run transition engine
- **Expected:** FAIL with error
- **Validation:** Verify error message about missing timestamp

#### Test 7.4: Regression Without Reason
- **Setup:** Attempt transition from "current" to "unverified" without reason
- **Action:** Run transition engine
- **Expected:** FAIL with error
- **Validation:** Verify error message about missing reason

#### Test 7.5: Invalid Validity Value
- **Setup:** Attempt transition to invalid validity (e.g., "bogus")
- **Action:** Run transition engine
- **Expected:** FAIL with error
- **Validation:** Verify error about invalid validity value

### Category 8: Unrelated Work Preservation Tests

#### Test 8.1: Untracked Files Preserved
- **Setup:** Repository has untracked files unrelated to ICC
- **Action:** Run dispatch orchestrator
- **Expected:** Untracked files not affected
- **Validation:** Verify git status unchanged for unrelated files

#### Test 8.2: Modified Files Preserved
- **Setup:** Repository has modified files unrelated to ICC sources
- **Action:** Run dispatch orchestrator
- **Expected:** Modified files not affected
- **Validation:** Verify git diff unchanged for unrelated files

#### Test 8.3: Other Nodes Unaffected
- **Setup:** Multiple nodes, only one has source changes
- **Action:** Run dispatch orchestrator
- **Expected:** Only affected node processed
- **Validation:** Verify other nodes remain unchanged

### Category 9: Interruption Recovery Tests

#### Test 9.1: Dispatch Interrupted Mid-Operation
- **Setup:** Dispatch orchestrator running, interrupt after first operation
- **Action:** Resume dispatch
- **Expected:** Continues from where it left off
- **Validation:** Verify no duplicate operations, all operations complete

#### Test 9.2: Transition Interrupted
- **Setup:** Transition engine running, interrupt before manifest update
- **Action:** Retry transition
- **Expected:** Transition completes successfully
- **Validation:** Verify manifest updated correctly, log entry created

#### Test 9.3: Checkpoint Resumption
- **Setup:** Planner checkpoint saved, inputs unchanged
- **Action:** Run planner with checkpoint
- **Expected:** Previous plan reused (skipped=true)
- **Validation:** Verify input_hash matches, no recomputation

### Category 10: Reciprocal Link Tests

#### Test 10.1: Parent-Child Links Valid
- **Setup:** Manifest with valid parent-child relationships
- **Action:** Run validator
- **Expected:** PASS
- **Validation:** Verify all links reciprocal

#### Test 10.2: Missing Child in Parent
- **Setup:** Parent doesn't list child in children array
- **Action:** Run validator
- **Expected:** FAIL with error
- **Validation:** Verify error about missing reciprocal link

#### Test 10.3: Orphaned Child
- **Setup:** Child references parent that doesn't exist
- **Action:** Run validator
- **Expected:** FAIL with error
- **Validation:** Verify error about invalid parent reference

## Implementation Plan

### Phase 1: Test Harness Creation
Create Python test harness at `research/icc/maintenance-convergence/M6-TEST-HARNESS.py` that:
- Creates test repositories with various configurations
- Executes each test scenario
- Captures outputs and exit codes
- Validates expected vs actual results
- Generates test report

### Phase 2: Test Execution
Execute all test scenarios in the matrix:
- Run tests in order by category
- Capture detailed logs for each test
- Record pass/fail status
- Note any unexpected behaviors

### Phase 3: Results Analysis
Analyze test results:
- Identify failures and root causes
- Document any gaps in test coverage
- Propose corrections if needed
- Assess overall convergence achievement

### Phase 4: Documentation
Create comprehensive test report at `research/icc/maintenance-convergence/M6-TEST-REPORT.md` including:
- Test matrix with results
- Failure analysis
- Coverage assessment
- Recommendations for M7

## Acceptance Criteria

✅ **All test categories executed:**
- Convergence tests (3 tests)
- Source change tests (4 tests)
- Overlay validation tests (5 tests)
- Report reconciliation tests (5 tests)
- Bounded operation tests (3 tests)
- Evidence recording tests (3 tests)
- Invalid transition prevention tests (5 tests)
- Unrelated work preservation tests (3 tests)
- Interruption recovery tests (3 tests)
- Reciprocal link tests (3 tests)

✅ **Test pass rate ≥ 90%:**
- At least 34 out of 37 tests pass
- Failures documented with root cause analysis
- Critical failures block M7 completion

✅ **Evidence recorded:**
- Test outputs captured for all tests
- Transition logs verified
- Conflict reports generated
- Git states validated

✅ **Documentation complete:**
- M6-TEST-REPORT.md created with full results
- Failure analysis provided
- Coverage assessment documented
- Recommendations for M7 included

## Out of Scope

❌ Downstream execution or production adoption  
❌ Semantic certification (structural tests only)  
❌ Exact replay of pilot runs (impossible without logs)  
❌ Performance testing (focus on correctness)

## Roadmap Position

**Next eligible task after M6:** M7 — publish findings and downstream retest instructions, disarm.

M6 provides the validation evidence needed for M7 to publish comprehensive findings and prepare downstream repositories for retesting.

## Checkpoint

After completing M6:
1. Update state.md: CURRENT → ICC-MC-M7, checkpoint 85
2. Update handoff.md with test results summary
3. Commit and push non-force to research/icc-maintenance-convergence branch
4. Continue automatically to M7 composition within scope

**Stop conditions:** Genuine blocker, authority boundary, or completion of all tasks through M7.