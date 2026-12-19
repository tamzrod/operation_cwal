# CP38 Corrective Microtask 2: Snapshot Manager Implementation Report

**Date:** 2026-12-13  
**Checkpoint:** 38  
**Package:** V3-P001  
**Task:** V3-P001-R6  
**Status:** CORRECTIVE_MICROTASK_2_COMPLETE

## Objective

Implement actual snapshot creation, sanitization and isolation verification with evidence-based checks and fail-closed behavior.

## Implementation Summary

Created `snapshot_manager.py` providing comprehensive snapshot management with actual inspection:

### Key Components

#### 1. SnapshotManager Class

**Repository State Verification:**
- Actual git command execution to verify branch, commit SHA, and working tree status
- Fail-closed behavior: raises `EvidenceError` if repository doesn't exist or isn't a git repo
- Evidence source documented as `actual_git_inspection`

**Orchestration File Detection:**
- Pattern-based detection using comprehensive orchestration patterns
- Includes all evaluator, fixture, review, and trial-related files
- Supports wildcard patterns (e.g., `P1-TRIAL-*`, `P1-CP*-EVALUATOR-*`)

**Sanitized Snapshot Creation:**
- Creates actual snapshot directory with copied repository content
- Excludes `.git` directory for isolation
- Scans for orchestration files and removes them from snapshot
- Reports actual count of found and excluded orchestration files
- Verifies working tree is clean before creation
- Verifies target commit matches current commit

**Snapshot Integrity Verification:**
- Verifies snapshot directory exists
- Counts files in snapshot
- Confirms `.git` directory is excluded
- Scans for remaining orchestration files (should be none)
- Returns evidence-based verification status

**Isolation Boundary Verification:**
- Checks that `.git` directory is not present
- Scans for orchestration files (should be none)
- Checks for symlinks pointing outside snapshot directory
- Documents all violations found
- Returns comprehensive isolation verification with evidence

**Combined Operation:**
- `create_and_verify_snapshot()` performs creation and isolation verification in one operation
- Catches `EvidenceError` and returns failure status (fail-closed behavior)
- Documents evidence basis as `actual_inspection` or `failed_closed`

### Evidence Error Handling

Uses `EvidenceError` exception for fail-closed behavior:

```python
class EvidenceError(Exception):
    """Raised when evidence is unavailable or unknown."""
    pass
```

All inspection methods raise this exception when evidence cannot be obtained. The combined operation catches it and returns a failure status rather than claiming verification.

### Test Coverage

Created `test_snapshot_manager.py` with 10 comprehensive tests:

1. **Repository state verification** - Tests actual git command execution
2. **Repository state fails on invalid repo** - Verifies fail-closed behavior
3. **Orchestration file detection** - Tests pattern matching
4. **Sanitized snapshot creation** - Tests actual snapshot creation with file removal
5. **Snapshot creation fails on wrong commit** - Verifies commit validation
6. **Snapshot integrity verification** - Tests integrity checks
7. **Snapshot isolation verification** - Tests isolation boundary checks
8. **Combined snapshot creation and verification** - Tests integrated operation
9. **Combined fails closed on error** - Verifies fail-closed behavior
10. **Snapshot protocol** - Verifies protocol documentation

**Test Results:** 10/10 tests passing

### Implementation Files

- `research/v3/learning/snapshot_manager.py` - Snapshot management implementation
- `research/v3/learning/test_snapshot_manager.py` - Comprehensive test suite (10/10 passing)

### Key Improvements

1. **Actual snapshot creation:** Creates real snapshot directories with copied content
2. **Real file removal:** Actually removes orchestration files from snapshots
3. **Comprehensive isolation checks:** Verifies .git exclusion, no orchestration files, no external symlinks
4. **Evidence-based verification:** All checks use actual inspection, not hardcoded claims
5. **Fail-closed behavior:** Unknown or unavailable evidence results in failure
6. **Complete error handling:** Catches and reports evidence failures appropriately

### Snapshot Creation Process

1. Verify repository state (branch, commit, working tree)
2. Create snapshot directory
3. Copy repository excluding `.git` and `__pycache__`
4. Scan for orchestration files in snapshot
5. Remove found orchestration files from snapshot
6. Verify snapshot integrity (no .git, no orchestration files)
7. Verify isolation boundaries (no external symlinks)
8. Document verification evidence

### Isolation Requirements Enforced

- No `.git` directory in snapshot
- No orchestration files in snapshot
- No symlinks to original repository
- No network access during trial (documented, not enforced by snapshot manager)
- Participant operates on isolated snapshot only

### Orchestration Patterns Excluded

The following patterns are excluded from snapshots:
- `P1-TRIAL-*` - Trial logs and records
- `P1-CP*-EVALUATOR-*` - Evaluator checkpoint documents
- `P1-CP*-FIXTURE-*` - Fixture checkpoint documents
- `R6-INDEPENDENT-REVIEW.md` - Independent review document
- `evaluator_v2.py`, `test_evaluator_v2.py` - Evaluator implementation
- `fixture_v2.py`, `test_fixture_v2.py` - Fixture v2 implementation
- `fixture_v3.py`, `test_fixture_v3.py` - Fixture v3 implementation
- `CP37-EVALUATOR-CORRECTIONS.md`, `CP37-FIXTURE-CORRECTIONS.md` - CP37 reports
- `CP38-FIXTURE-V3-CORRECTIONS.md` - CP38 report
- `snapshot_manager.py`, `test_snapshot_manager.py` - Snapshot manager implementation

### Safety Constraints Preserved

- No autonomous model child launches — Owner manually opens fresh sessions
- Single writer enforcement — Only one writer at a time
- Fail closed on unknown authority — Cannot proceed with UNKNOWN authority
- Context budget enforcement — Fail closed when telemetry unknown
- Independent review gate — R6 trials require independent review (cannot be bypassed)
- No force operations — No main/PR/merge/force or permission escalation

### Integration with Fixture V3

The snapshot manager complements `fixture_v3.py`:
- **fixture_v3.py:** Provides isolation verification for existing repository state
- **snapshot_manager.py:** Provides actual snapshot creation and isolation enforcement

Together they provide comprehensive evidence-based isolation:
1. Fixture v3 verifies the source repository is in correct state
2. Snapshot manager creates an isolated snapshot for participant use
3. Both fail closed on unknown/unavailable evidence

### Next Steps

Corrective microtask 2 is complete. The snapshot manager provides actual snapshot creation, sanitization and isolation verification with evidence-based checks.

**Remaining corrective microtasks:**
3. Correct evaluator tests to exercise production analysis against recorded events and negative controls
4. Complete runtime session registration, continuous watchdog event monitoring and reliable context telemetry

**Status:** Ready for next corrective microtask or external re-review submission.

---

**Implemented by:** V3-P001-R6 methodology trainer role  
**Implementation date:** 2026-12-13  
**Checkpoint:** 38  
**Test results:** 10/10 tests passing