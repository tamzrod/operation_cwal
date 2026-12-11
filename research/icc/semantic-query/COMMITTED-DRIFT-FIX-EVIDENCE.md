# Issue #3 Follow-up: Committed-Drift Detection Fix

**Date:** 2026-12-11  
**Branch:** research/icc-maintenance-convergence  
**Starting Commit:** be6b272  
**Scope:** Baseline-aware source-change detection for committed drift

## Problem Statement

The `detect_source_changes` function in `planner.py` compared the working tree against HEAD only, creating a blind spot for **committed drift**: changes committed after a node's recorded baseline but before the current HEAD were invisible to the planner.

This violated the requirement that source-change detection must compare each node's recorded baseline against the actual checkout, including:
- Committed changes (drift from baseline)
- Staged changes
- Unstaged changes  
- Untracked sources

## Reproduction

### Fixture: Committed Drift Scenario

```python
# 1. Create baseline commit
git init && git add -A && git commit -m "baseline"
BASELINE=$(git rev-parse HEAD)

# 2. Modify and commit source file (drift from baseline)
echo "value=99" > src/alpha.cfg
git add -A && git commit -m "committed drift"

# 3. Working tree is clean (no staged/unstaged/untracked changes)
# But there IS a committed change from BASELINE to HEAD

# 4. Manifest records OLD baseline
{
  "nodes": [{
    "id": "file-node",
    "sources": ["src/alpha.cfg"],
    "state": {"baseline": "$BASELINE", "overlay": "audited", "validity": "current"}
  }]
}
```

### Before Fix (Bug Confirmed)

```python
changes = detect_source_changes(repo, manifest)
# Result: {'src/alpha.cfg': 'unchanged'}  ❌ WRONG
```

The planner reported "unchanged" because it only compared working tree vs HEAD, missing the committed drift between BASELINE and HEAD.

## Solution

### Core Change

Modified `detect_source_changes` to compare against **each node's recorded baseline** instead of just HEAD:

1. **For each node:**
   - Retrieve its recorded baseline from `state.baseline`
   - Verify the baseline commit exists (prevent unsafe REUSE)
   - Compute committed drift: `git diff --name-only $BASELINE..HEAD`
   - Combine with working-tree changes: `changed_files | committed_changed`
   - Check sources against the combined change set

2. **Safety safeguards:**
   - Missing baseline → treat all sources as "missing" (prevent unsafe REUSE)
   - Invalid/unreachable baseline commit → treat all sources as "missing"
   - No baseline recorded → fall back to HEAD comparison only

3. **Preserved semantics:**
   - Directory sources (paths ending in `/`) still use prefix matching
   - Change types unchanged: `modified`, `untracked`, `missing`, `unchanged`
   - Unrelated changes outside declared sources don't trigger maintenance

### Implementation

```python
def detect_source_changes(repo_path, manifest):
    # Get working tree changes (staged + unstaged vs HEAD)
    diff_output = git(repo_path, "diff", "--name-only", "--no-renames", "HEAD")
    untracked_output = git(repo_path, "ls-files", "--others", "--exclude-standard")
    
    changed_files = set(diff_output.splitlines()) if diff_output else set()
    untracked_files = set(untracked_output.splitlines()) if untracked_output else set()

    for node in manifest.get("nodes", []):
        state = node.get("state", {})
        baseline = state.get("baseline")

        # No baseline → fall back to HEAD comparison
        if not baseline:
            # ... existing logic ...
            continue

        # Verify baseline exists
        verify_result = git(repo_path, "rev-parse", "--verify", f"{baseline}^{{commit}}")
        if not verify_result:
            # Baseline missing → conservative: treat as missing
            for src in node.get("sources", []):
                changes[src] = "missing"
            continue

        # Get committed drift between baseline and HEAD
        committed_diff = git(repo_path, "diff", "--name-only", "--no-renames",
                             f"{baseline}..HEAD")
        committed_changed = set(committed_diff.splitlines()) if committed_diff else set()

        # Combine committed drift with working tree changes
        all_changed_files = changed_files | committed_changed

        # Check sources against combined change set
        for src in node.get("sources", []):
            # ... existing logic using all_changed_files ...
```

## Test Coverage

Added 6 regression tests (P13-P18) to `test_planner.py`:

| Test | Scenario | Expected Behavior |
|------|----------|-------------------|
| P13 | Committed change after baseline | Detected as "modified" |
| P14 | Unrelated committed change | REUSE preserved (no false positives) |
| P15 | Different baselines across nodes | Each node uses its own baseline |
| P16 | Missing baseline commit | Prevent unsafe REUSE (treat as "missing") |
| P17 | Combined committed + working-tree changes | Both detected |
| P18 | Previously audited unchanged overlay | REUSE preserved |

### Test Results

```
PASS P1: No changes — empty worklist
PASS P2: Single source modified — one node stale
PASS P3: Multiple sources modified — multiple nodes stale
PASS P4: Unrelated file changed — no nodes affected
PASS P5: Legacy map detected
PASS P6: Declared source missing
PASS P13: Committed change after baseline — detected
PASS P14: Unrelated committed change — REUSE preserved
PASS P15: Different baselines across nodes — each uses its own
PASS P16: Missing baseline commit — prevent unsafe REUSE
PASS P17: Combined committed and working-tree changes — detected
PASS P18: Previously audited unchanged overlay — REUSE preserved

Summary: 12/12 tests passed
```

## Full Test Suite Verification

All existing tests continue to pass:

- **test_planner.py:** 12/12 ✓ (6 new + 6 existing)
- **test_profiler.py:** 7/7 ✓
- **test_query.py:** 10/11 ✓ (1 pre-existing failure unrelated to this fix)
- **test_renderer.py:** 12/12 ✓
- **test_validator.py:** 8/8 ✓
- **test_validator_edge_cases.py:** 10/10 ✓

**Total: 59/60 tests passing** (same as before the fix)

## Impact Analysis

### Fixed Behaviors

1. **Committed drift detection:** Changes committed after a node's baseline are now detected
2. **Per-node baselines:** Each node compares against its own recorded baseline, not a shared HEAD
3. **Safety for missing baselines:** Invalid or unreachable baselines prevent unsafe REUSE

### Preserved Behaviors

1. **Directory source coverage:** Prefix matching for directory sources unchanged
2. **Audited overlay semantics:** Unchanged overlays with valid baselines preserve REUSE
3. **Unrelated change isolation:** Changes outside declared sources don't trigger maintenance
4. **Working-tree detection:** Staged, unstaged, and untracked changes still detected

### No Regressions

- All 6 existing planner tests (P1-P6) continue to pass
- All other test suites unaffected
- No changes to public API or output format

## Downstream Installation Requirements

### For ICC Consumers

No changes required. The fix is backward-compatible:

- Manifests with valid baselines will now correctly detect committed drift
- Manifests without baselines will fall back to HEAD comparison (existing behavior)
- No schema changes to `manifest.json` or node state structure

### For ICC Authors

**Recommended:** Ensure all nodes record their baseline commit in `state.baseline`:

```json
{
  "nodes": [{
    "id": "my-node",
    "sources": ["src/myfile.cfg"],
    "state": {
      "baseline": "<commit-sha>",  // ← Record this when creating/updating node
      "overlay": "audited",
      "validity": "current"
    }
  }]
}
```

**Migration:** Existing manifests without baselines will continue to work (HEAD comparison fallback), but won't detect committed drift. To enable full detection:

1. Identify the commit when each node was last audited
2. Add `"baseline": "<commit-sha>"` to each node's state
3. Commit the updated manifest

### For Tooling Developers

The `detect_source_changes` function now requires:
- Git repository with accessible history (for `git diff $BASELINE..HEAD`)
- Baseline commits must be reachable (not garbage collected)

No new dependencies or external requirements.

## Scope Limitations

This fix addresses **only** the committed-drift blind spot reported in Issue #3 follow-up:

- ✅ Committed changes between baseline and HEAD
- ✅ Per-node baseline comparison
- ✅ Safety for missing/invalid baselines
- ❌ No comprehensive audit of all source-change scenarios
- ❌ No new research package or feature development
- ❌ No merge to main or issue closure

## Evidence

### Reproduction Script

See `/tmp/opencode/reproduce_committed_drift.py` for the minimal reproduction case.

### Test Fixtures

All test fixtures are disposable and created in temporary directories by `test_planner.py`.

### Verification Commands

```bash
# Run planner tests
cd research/icc/semantic-query
python3 test_planner.py TEST-RUN-COMMITTED-DRIFT

# Run full test suite
for test in test_*.py; do python3 "$test"; done

# Verify specific scenario
python3 /tmp/opencode/test_committed_drift_scenarios.py
```

## Conclusion

The committed-drift blind spot has been fixed. Source-change detection now correctly compares each node's recorded baseline against the actual checkout, including committed changes, staged changes, unstaged changes, and untracked sources. All existing safeguards and test coverage are preserved.

**Status:** ✅ Complete  
**Tests:** 12/12 planner tests passing (6 new regressions added)  
**Regressions:** None detected  
**Safety:** Missing baselines prevent unsafe REUSE
