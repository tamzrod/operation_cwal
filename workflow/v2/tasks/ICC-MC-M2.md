# ICC-MC-M2 — reproduce validity regression and no-change planner behavior

**Package:** ICC-MAINTENANCE-CONVERGENCE-001  
**Intent:** Reproduce the observed failure to converge to safe REUSE using focused synthetic fixtures. Establish whether the planner correctly proposes no maintenance when sources are unchanged, and whether validity transitions behave as expected.

## Context

M1 evidence ledger established:
- Three pilot runs (BOOTSTRAP, UPDATE, REVEAL+UPDATE) with no REUSE demonstrated
- Structural validation passed; semantic validity not certified
- Root cause not established; hypotheses listed but unverified
- Exact replay impossible without raw logs; synthetic reproduction required

## Objective

Create controlled fixtures to reproduce:
1. **No-change planner behavior** — verify planner proposes no maintenance when sources are unchanged
2. **Validity regression** — test scenarios where validity should transition (unverified→current) and where it should not
3. **Overlay validation** — verify structural validation catches expected errors

## Approach

### 1. Create Synthetic Manifest Fixtures

Create test manifests with known states:
- **Fixture A:** All nodes unverified, overlay unknown, sources unchanged
- **Fixture B:** Mixed validity (some current, some unverified), sources unchanged
- **Fixture C:** Sources changed (simulate by modifying source file timestamps or content)
- **Fixture D:** Invalid structure (missing reciprocal links, invalid state values)

### 2. Test Structural Validation

Run `integration.py validate` on each fixture:
- **Expected:** Fixture A/B/C pass structural validation; Fixture D fails with specific errors
- **Verify:** Error messages identify exact issues (missing parent-child links, invalid enum values)

### 3. Test Maintenance Planning

Run `integration.py plan` on each fixture:
- **Fixture A:** Expect "no maintenance required" (sources unchanged)
- **Fixture B:** Expect "no maintenance required" (sources unchanged, validity state doesn't trigger updates)
- **Fixture C:** Expect planner to detect affected nodes and propose updates
- **Fixture D:** Expect validation failure before planning

### 4. Test Validity Transitions

Create scenarios where:
- Source files are modified → planner should propose UPDATE
- Source files are unchanged but validity is unverified → planner should NOT propose UPDATE (no semantic certification without verification)
- Overlay changes from unknown to clean → verify this doesn't trigger maintenance alone

### 5. Measure Context Usage

Use `integration.py render` to compare representation formats:
- Render same node in English prose, JSON, Markdown, structured, relationships, mixed
- Measure token counts (approximate via character count / 4)
- Compare against pilot observations (30k-40k token range)

## Implementation

### Test Harness Location
Create test fixtures and harness at:
- `research/icc/maintenance-convergence/M2-FIXTURES.md` — fixture specifications
- `research/icc/maintenance-convergence/M2-RESULTS.md` — test results and analysis

### Fixture Creation
Use Python script to generate synthetic manifests:
```python
# Pseudocode
def create_fixture(state_config):
    manifest = {
        "version": "2.0",
        "baseline": "test-baseline-sha",
        "nodes": [...]
    }
    # Write to temporary directory with mock source files
    return fixture_path
```

### Test Execution
For each fixture:
1. Run `python3 research/icc/semantic-query/integration.py <fixture-path> validate --json`
2. Run `python3 research/icc/semantic-query/integration.py <fixture-path> plan --json`
3. Capture exit codes, stdout, stderr
4. Record results in M2-RESULTS.md

## Acceptance Criteria

✅ **Structural validation works correctly:**
- Valid manifests pass
- Invalid manifests fail with specific error messages
- Error messages identify exact issues (missing links, invalid states)

✅ **No-change planner behavior verified:**
- Planner proposes no maintenance when sources are unchanged
- Planner does NOT propose updates based solely on validity state

✅ **Validity transition logic understood:**
- Source changes trigger maintenance proposals
- Unverified validity alone does not trigger maintenance
- Overlay changes alone do not trigger maintenance

✅ **Context measurements recorded:**
- Token counts for different representation formats
- Comparison against pilot observations (30k-40k range)

✅ **Results documented:**
- M2-FIXTURES.md specifies all test cases
- M2-RESULTS.md records actual outputs and analysis
- Clear distinction between observed behavior and expected behavior

## Out of Scope

❌ Root cause identification (M3)  
❌ Implementation fixes (M5)  
❌ Downstream execution or production adoption  
❌ Exact replay of pilot runs (impossible without logs)  
❌ Semantic certification (structural tests only)

## Roadmap Position

**Next eligible task after M2:** M3 — isolate authoritative state, overlay, planner/validator and dispatch root causes.

M2 provides the evidence base for M3 to identify which component (planner logic, validator rules, overlay handling, or dispatch logic) is responsible for the observed convergence failure.

## Checkpoint

After completing M2:
1. Update state.md: CURRENT → ICC-MC-M3, checkpoint 81
2. Update handoff.md with M2 results summary
3. Commit and push non-force to research/icc-maintenance-convergence branch
4. Continue automatically to M3 composition within scope

**Stop conditions:** Genuine blocker, authority boundary, or completion of all tasks through M7.