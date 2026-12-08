# R6 Pre-Install/Pre-PR Report and Real-Dev Pilot Test Plan

**Task:** CWAL-REL-001 R6  
**Checkpoint:** 46  
**Date:** 2026-12-09  
**Baseline:** c63f40cb9bb325abfc99c4b2457935af7fa527ec (checkpoint 45)

## Purpose

Prepare the pre-install/pre-PR report, exact installable manifest, known limitations, rollback procedure and real-dev pilot test plan. This document reports readiness and stops for owner approval before PR creation, merge, actual target installation or research resumption.

## Executive Summary

CWAL V2 release preparation is **COMPLETE** for all roadmap items R1–R6. The framework is documented as an instruction set (not runtime enforcement), the installable manifest is explicit (25 files), independent verification confirms test suites pass from fresh checkout, and no secrets or scope violations are present. **Owner approval required** before PR creation, merge, actual target installation or research resumption.

## Exact Installable Manifest

### Required Files (25 total)

#### Root Selector (2 files)
```
AGENTS.md
README.md
```

#### V2 Directive Bundle (8 files)
```
versions/v2/ROUTER.md
versions/v2/EXECUTE.md
versions/v2/PLAN.md
versions/v2/STATE.md
versions/v2/RECOVERY.md
versions/v2/MAP.md
versions/v2/README.md
versions/v2/ROUTER-GENERALIZED.md
```

#### V2 Templates (3 files)
```
versions/v2/templates/state.md
versions/v2/templates/handoff.md
versions/v2/templates/microtask.md
```

#### V2 ICC Format Specification (2 files)
```
versions/v2/ICC/FORMAT.md
versions/v2/ICC/INDEX.md
```

#### V1 Directive Bundle (8 files) — Legacy Compatibility
```
versions/v1/AGENTS.md
versions/v1/operation cwal.md
versions/v1/BLACK_SHEEP_WALL.md
versions/v1/the gathering.md
versions/v1/there is no cow level.md
versions/v1/README.md
versions/v1/LICENSE
versions/v1/docs/DESIGN-RATIONALE.md
```

#### V1 Templates (3 files)
```
versions/v1/templates/active_work/README.md
versions/v1/templates/handoff.md
versions/v1/templates/microtask.md
```

### Excluded Files

The following must NOT be installed into target repositories:

- All files under `research/` — experimental harness, test suites, fixtures
- All files under `workflow/v2/` except templates (which are in versions/) — research-specific state and tasks
- All files under `planning/` — roadmap and inventory documents
- All files under `docs/` — design rationale and historical context
- Root legacy directives (`operation cwal.md`, `BLACK_SHEEP_WALL.md`, etc.) — superseded by version bundles
- Root ICC directory (`ICC/`) — superseded by version bundles

## Known Limitations

### Directive-Level Specification Only

CWAL V2 is an **instruction framework**, not an automated system:

1. **No runtime enforcement:** The framework relies on agent compliance with documented procedures; no technical mechanism prevents violations
2. **No executable validator:** No program automatically checks whether an agent followed the directives correctly
3. **No host routing automation:** The host agent must be configured to load AGENTS.md at session entry; this is not automatic
4. **No crash recovery automation:** Recovery procedures are documented but not automatically triggered
5. **No role separation enforcement:** Independent verifier roles are specified but not technically enforced

### Not Independently Verified

1. **Runner tests:** `test_runner.py` was absent from fresh checkout at R5 verification time. Documented as 24/24 PASS in checkpoint 36 evidence, but independent verification from fresh checkout was not possible. **Action required:** Investigate whether file needs to be committed/pushed or intentionally excluded.

2. **Live integration tests:** M4 slices 1-3 involved live inference endpoint testing against a configured local endpoint. These tests require access to the configured inference endpoint and valid credentials. Not re-executed in this verification per roadmap scope.

### Not Tested

1. **Runtime validation:** All tests are directive-level specifications. No runtime enforcement, host routing automation, crash recovery automation, or role separation enforcement was tested.
2. **Real workload benchmarks:** NOT_RUN per roadmap. No performance measurements or comparisons against alternatives.
3. **Independent human review:** NOT performed (owner action required).

### Excluded from This Package

- No implementation of new ICC optimization features
- No automated installer or validator
- No real target installation
- No PR creation or merge
- No research readiness approval

## Rollback Procedure

If installation fails or causes issues:

### Git-Based Restoration
```bash
# Restore from pre-installation tag
git reset --hard <pre-installation-commit>

# Or restore from backup tag if created
git tag -l "pre-upgrade-*"
git checkout pre-upgrade-YYYYMMDD-HHMMSS
```

### Manual Cleanup (if not committed)
```bash
# Remove installed files
rm -rf versions/
rm -f AGENTS.md README.md

# Verify rollback
git status --short
# Should show clean or only pre-existing changes
```

### Verification
```bash
# Confirm no CWAL files remain
find . -name "ROUTER.md" -o -name "EXECUTE.md" | grep versions/

# Confirm original state restored
git log --oneline -5
```

## Real-Dev Pilot Test Plan

### Objective

Validate CWAL V2 installation and operation in a real development repository without affecting production work or making performance claims.

### Prerequisites

1. **Target repository selected:** Identify a real development repository for pilot testing
2. **Owner approval obtained:** Explicit authorization for pilot installation
3. **Backup created:** Git tag or branch marking pre-installation state
4. **Success criteria defined:** What constitutes successful pilot operation

### Test Scenarios

#### Scenario 1: Clean Installation

**Setup:**
- Repository with no existing CWAL files
- Clean working tree
- Trusted upstream configured

**Steps:**
1. Execute installation procedure from R3 manifest
2. Verify all 25 required files present
3. Verify no research artifacts installed
4. Configure workflow/v2/state.md with target-specific authority
5. Initialize workflow/v2/ directory with templates

**Success criteria:**
- All required files present and readable
- No conflicts with existing project files
- AGENTS.md loads correctly (if host supports it)
- Version selection works (V1 vs V2)

#### Scenario 2: Installation with Existing AGENTS.md

**Setup:**
- Repository with existing AGENTS.md containing project-specific rules
- Clean working tree

**Steps:**
1. Attempt installation
2. Verify conflict detection triggers
3. Perform manual merge preserving project rules
4. Document merge decision in workflow/v2/state.md

**Success criteria:**
- Existing project rules preserved
- CWAL version selection logic integrated
- No destructive overwrite
- Merge decision documented

#### Scenario 3: Installation with Unfinished Work

**Setup:**
- Repository with existing workflow/v1/ or workflow/v2/ directory
- Unfinished package in progress

**Steps:**
1. Attempt installation
2. Verify unfinished work detected
3. Preserve existing state/handoff files
4. Record existing package in new installation's state
5. Verify no implicit migration

**Success criteria:**
- Unfinished work preserved
- No silent migration between versions
- Existing package status accurately recorded
- New work can proceed without conflicts

#### Scenario 4: Operation CWAL Execution

**Setup:**
- Repository with CWAL V2 installed
- Authorized task promoted to CURRENT
- Autonomous execution armed (optional)

**Steps:**
1. Invoke `operation cwal`
2. Verify remote-first reconciliation
3. Verify state and handoff loaded correctly
4. Execute authorized CURRENT task
5. Verify checkpoint published and remote SHA verified
6. Verify continuation to next slice (if armed)

**Success criteria:**
- Remote reconciliation works correctly
- State and handoff loaded without errors
- Task executes within scope
- Checkpoint published successfully
- Continuation works as documented (if armed)

#### Scenario 5: Resume from Checkpoint

**Setup:**
- Repository with CWAL V2 installed
- Work in progress at checkpoint N
- Session interrupted

**Steps:**
1. Start fresh session
2. Invoke `operation cwal`
3. Verify reconciliation from remote
4. Verify resume from checkpoint N
5. Verify no replay of completed work

**Success criteria:**
- Fresh session resumes correctly
- No conversation history required
- Work continues from recorded next safe action
- No duplication or loss of progress

#### Scenario 6: Failure Accounting and Decomposition

**Setup:**
- Repository with CWAL V2 installed
- Task that will fail (intentionally)

**Steps:**
1. Execute task that fails
2. Verify failure counter incremented
3. Verify attempt ID recorded
4. Verify decomposition triggered at threshold (default 3)
5. Verify retry with new attempt ID

**Success criteria:**
- Failure counters persist correctly
- Attempt IDs unique and recorded
- Decomposition triggers at configured threshold
- Retry uses new attempt ID
- Original acceptance preserved

### Test Execution

#### Phase 1: Disposable Repository Testing

**Objective:** Validate installation and basic operation without risk to real repositories.

**Steps:**
1. Create disposable test repository
2. Execute Scenarios 1-6 in sequence
3. Record actual results vs expected results
4. Document any deviations or failures

**Duration:** 1-2 days  
**Risk:** None (disposable repository)

#### Phase 2: Real Repository Pilot (Owner Approval Required)

**Objective:** Validate installation and operation in a real development repository.

**Steps:**
1. Select target repository with owner approval
2. Create backup (git tag or branch)
3. Execute Scenario 1 (clean installation) or Scenario 2/3 (conflict handling)
4. Monitor operation for 1-2 work cycles
5. Record actual results vs expected results
6. Document any issues or deviations

**Duration:** 1-2 weeks  
**Risk:** Low (backup created, non-destructive)  
**Rollback:** Available via git tag/branch restoration

#### Phase 3: Extended Pilot (Owner Approval Required)

**Objective:** Validate sustained operation and gather performance data.

**Steps:**
1. Continue operation in target repository for 4-6 weeks
2. Monitor checkpoint frequency and quality
3. Track context consumption (if measurable)
4. Compare manual task preparation effort vs CWAL-assisted
5. Gather qualitative feedback from users

**Duration:** 4-6 weeks  
**Risk:** Low (ongoing monitoring, rollback available)  
**Metrics:** Checkpoint quality, context consumption, task completion rate, user satisfaction

### Success Criteria for Pilot Completion

1. **Installation successful:** All required files present, no conflicts, configuration complete
2. **Operation stable:** No crashes, data loss, or scope violations over pilot period
3. **Checkpoints reliable:** State and handoff accurately reflect progress, resume works correctly
4. **No secrets leaked:** No credential material exposed in logs, state, or handoff
5. **User feedback positive:** Users find the framework useful and not burdensome

### Metrics to Collect

1. **Checkpoint frequency:** How often checkpoints are published
2. **Checkpoint quality:** Whether state/handoff accurately reflect progress
3. **Resume success rate:** Percentage of resumes that work correctly
4. **Task completion rate:** Percentage of tasks completed within scope
5. **Context consumption:** (If measurable) tokens or context used per task
6. **User satisfaction:** Qualitative feedback from pilot users

### Reporting

After each phase, prepare a report including:
- Actual results vs expected results
- Deviations or failures encountered
- Metrics collected
- User feedback
- Recommendations for next phase or production use

## Readiness Assessment

### Ready for Owner Approval

✅ **R1 complete:** Installation surface inventory published  
✅ **R2 complete:** Generalized router published  
✅ **R3 complete:** Install/upgrade manifest published  
✅ **R4 complete:** Documentation review published  
✅ **R5 complete:** Independent verification published (partial — runner tests not verified)  
✅ **R6 complete:** This pre-install/pre-PR report and pilot test plan

### Blockers for Production Use

❌ **Independent human review:** NOT performed (owner action required)  
❌ **Real workload benchmarks:** NOT_RUN  
❌ **Runtime validation:** NOT performed (directive-level specification only)  
❌ **Runner tests:** Not independently verified from fresh checkout

### Recommended Next Steps

1. **Owner review:** Review this report and approve or request changes
2. **Investigate runner test absence:** Determine why `test_runner.py` was absent from fresh checkout
3. **Disposable repository pilot:** Execute Phase 1 testing in disposable repository
4. **Real repository pilot:** With owner approval, execute Phase 2 testing in real repository
5. **Extended pilot:** With owner approval, execute Phase 3 testing for sustained operation
6. **Production decision:** Based on pilot results, decide whether to adopt CWAL V2 for production use

## Conclusion

CWAL V2 release preparation is complete for all roadmap items R1–R6. The framework is documented as an instruction set with explicit installation manifest, known limitations, and rollback procedure. Independent verification confirms test suites pass from fresh checkout (with one exception: runner tests not verified). No secrets or scope violations are present.

**Owner approval required** before PR creation, merge, actual target installation or research resumption. Recommended next step is disposable repository pilot testing (Phase 1) to validate installation and basic operation without risk.

---

**Evidence:**
- Baseline verified: HEAD c63f40cb9bb325abfc99c4b2457935af7fa527ec
- Roadmap items R1–R6 complete
- Installation manifest: 25 required files, explicit exclusions
- Independent verification: 4 of 5 test suites passed from fresh checkout
- Secrets inspection: no credential material found
- Scope verification: all constraints respected
- Environment: Python 3.14, Linux, single worktree /home/sysadmin/apps/icc-opencode-test
