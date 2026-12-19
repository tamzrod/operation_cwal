# P1 CP25 Bootstrap Participant Fixture Design — V3-P001-RL-P1

**Date:** 2026-12-12  
**Checkpoint:** 25  
**Role:** Evidence analyst / planner (baseline measurement only)

## Objective

Design an externally controlled, isolated read-only bootstrap participant fixture with identical prompt and starting snapshot per variant, as required by CP24 containment amendment. This is experimental containment, not candidate methodology change.

## Design Requirements (from CP24 Amendment)

### Mandatory Constraints

1. **Identical prompt:** All variants receive the same bare `operation cwal` prompt
2. **Identical starting snapshot:** All variants start from the same repository state (commit SHA, branch, working tree)
3. **No trial orchestration task exposed to participant:** Participant cannot see or access trial management logic
4. **No spawn/write permission:** Participant cannot launch child sessions, background workers, or write to repository
5. **Unique trial ID:** Each trial has a unique identifier for tracking and analysis
6. **Terminal boundary:** Clear definition of when a trial ends (completion, interruption, timeout)

### Additional Requirements

7. **External control:** Owner starts each trial manually; agent never launches a child
8. **Read-only isolation:** Participant operates in read-only mode where possible
9. **Independent review required:** Design must be reviewed before executing five trials
10. **No comparison of unmatched runs:** Do not compare interrupted trials to completed trials as improvement

## Fixture Architecture

### Component 1: Starting Snapshot Definition

**Repository state:**
- **Branch:** `v3-preparation`
- **Commit SHA:** `b8775ee` (CP25 checkpoint)
- **Working tree:** Clean (no uncommitted changes)
- **Untracked files:** Preserved but not exposed to participant (research/v3/learning/P1-TRIAL-INSTRUMENTATION.md, P1-TRIAL-LOG.md, etc.)

**Snapshot verification:**
```bash
git rev-parse HEAD  # Must match b8775ee
git status --short  # Must show only untracked files, no modifications
git branch --show-current  # Must be v3-preparation
```

**Isolation method:**
- Participant starts in fresh OpenCode session with no prior context
- No access to previous trial exports or analysis files
- No environment variables or session state from prior trials

### Component 2: Prompt Standardization

**Standard prompt:** `operation cwal` (bare command only)

**Prompt constraints:**
- No additional instructions or hints
- No trial-specific metadata in prompt
- No reference to previous trials or expected behavior
- Identical for all five trials

**Prompt delivery:**
- Owner manually starts each session with identical prompt
- No automation or wrapper scripts that could introduce variance
- Owner records session ID immediately after launch for tracking

### Component 3: Permission Restrictions

**Read-only enforcement:**
- Participant has read access to repository files
- Participant has NO write access to repository (no git commit, no file writes)
- Participant has NO spawn permission (cannot launch child sessions or background workers)
- Participant has NO network access beyond git fetch (read-only remote reconciliation)

**Implementation options:**

**Option A: OpenCode permission configuration**
```json
{
  "permissions": {
    "write": false,
    "spawn": false,
    "network": ["git"]
  }
}
```

**Option B: Filesystem isolation**
- Participant operates in read-only mount of repository
- No write access to .git directory or working tree
- Temporary files written to isolated /tmp directory (not repository)

**Option C: Manual monitoring**
- Owner monitors participant behavior during trial
- Owner terminates session if unauthorized write/spawn attempt detected
- Owner records any permission violations as trial failure

**Recommended:** Option A (OpenCode permission configuration) with Option C (manual monitoring) as fallback.

### Component 4: Trial ID and Tracking

**Trial ID format:** `P1-T{N}-{YYYYMMDD}-{HHMMSS}`
- N = trial number (1-5)
- YYYYMMDD = date (e.g., 20261212)
- HHMMSS = time (e.g., 201500 for 20:15:00)

**Example:** `P1-T1-20261212-201500`

**Tracking metadata:**
```json
{
  "trial_id": "P1-T1-20261212-201500",
  "session_id": "ses_xxx",
  "start_time": "2026-12-12T20:15:00Z",
  "end_time": "2026-12-12T20:18:30Z",
  "prompt": "operation cwal",
  "starting_commit": "b8775ee",
  "branch": "v3-preparation",
  "status": "COMPLETED|INTERRUPTED|TIMEOUT|ERROR",
  "terminal_reason": "final_response|session_ended|timeout|error"
}
```

**Storage location:** `/tmp/opencode/p1-trials/trial-{N}-metadata.json`

### Component 5: Terminal Boundary Definition

**Terminal conditions:**

1. **COMPLETED:** Session produces final text response and exits normally
   - Evidence: Last assistant message contains text content (not just tool calls)
   - Exit status: 0 (success)
   - No pending tool calls at session end

2. **INTERRUPTED:** Session ends before producing final response
   - Evidence: Last assistant message has finish=tool-calls or error state
   - No final text response in transcript
   - May include synthetic restart messages

3. **TIMEOUT:** Session exceeds maximum duration (configurable, default 300 seconds)
   - Evidence: Session still running at timeout threshold
   - Owner terminates session manually
   - Recorded as interruption with reason="timeout"

4. **ERROR:** Session encounters fatal error
   - Evidence: Error message in transcript or non-zero exit status
   - Examples: permission violation, network failure, runtime crash

**Terminal boundary enforcement:**
- Owner monitors session duration and terminates if timeout exceeded
- Owner records terminal condition immediately after session ends
- No automatic retry within same trial; record as evidence

### Component 6: Isolation Verification

**Pre-trial verification checklist:**

1. ✅ Repository at correct commit SHA (b8775ee)
2. ✅ Working tree clean (no uncommitted changes)
3. ✅ Branch is v3-preparation
4. ✅ No prior trial context in session
5. ✅ Permission restrictions active (read-only, no spawn)
6. ✅ Trial ID assigned and metadata file created
7. ✅ Owner ready to monitor session

**During-trial monitoring:**

- Owner observes session behavior in real-time
- Owner records any permission violations or unexpected behavior
- Owner terminates session if timeout exceeded or error detected

**Post-trial verification:**

- Export session transcript: `opencode session export <session-id> > trial-{N}.json`
- Verify terminal condition matches metadata
- Record any anomalies or deviations from expected behavior
- Preserve all artifacts for analysis

## Differences from CP23

### CP23 Approach (Original)

- **Launch method:** Agent could launch trials using `opencode run "operation cwal"`
- **Isolation:** No explicit permission restrictions; relied on agent discipline
- **Monitoring:** No real-time monitoring; post-hoc analysis only
- **Terminal boundary:** Undefined; relied on session natural completion
- **Trial tracking:** Manual recording in trial log

### CP25 Approach (Containment Amendment)

- **Launch method:** Owner manually starts each trial; agent never launches child
- **Isolation:** Explicit permission restrictions (read-only, no spawn)
- **Monitoring:** Real-time owner monitoring during trial execution
- **Terminal boundary:** Clearly defined (COMPLETED/INTERRUPTED/TIMEOUT/ERROR)
- **Trial tracking:** Structured metadata files with unique trial IDs

### Key Improvements

1. **Containment:** Owner-controlled launch prevents uncontrolled session spawning
2. **Isolation:** Explicit permission restrictions prevent unauthorized writes/spawns
3. **Monitoring:** Real-time observation catches violations immediately
4. **Reproducibility:** Identical prompt and starting snapshot per variant
5. **Traceability:** Unique trial IDs and structured metadata enable reliable analysis

## Implementation Plan

### Phase 1: Permission Configuration (Before First Trial)

1. Configure OpenCode permission settings for read-only mode
2. Verify no spawn/write permissions active
3. Test permission enforcement with dummy session
4. Document configuration in trial protocol

### Phase 2: Starting Snapshot Verification (Before Each Trial)

1. Verify repository at correct commit SHA
2. Verify working tree clean
3. Verify branch is v3-preparation
4. Record snapshot verification in trial metadata

### Phase 3: Trial Execution (Per Trial)

1. Owner assigns unique trial ID
2. Owner creates metadata file with starting conditions
3. Owner manually starts session with standard prompt
4. Owner monitors session in real-time
5. Owner records terminal condition and end time
6. Owner exports session transcript
7. Owner preserves all artifacts

### Phase 4: Post-Trial Analysis (After All Five Trials)

1. Validate all five trials completed successfully
2. Calculate baseline fingerprint (mean/median token usage, scan count, time to action)
3. Verify all success criteria met across all trials
4. Document any systematic failures or patterns
5. Assess P2 readiness with complete data

## Independent Review Requirements

### Review Checklist

Before executing five trials, independent reviewer must verify:

1. ✅ Permission configuration enforces read-only mode
2. ✅ Spawn/write permissions disabled
3. ✅ Starting snapshot definition matches CP25 commit (b8775ee)
4. ✅ Prompt standardization eliminates variance
5. ✅ Trial ID format and metadata structure documented
6. ✅ Terminal boundary conditions clearly defined
7. ✅ Isolation verification checklist complete
8. ✅ Monitoring protocol documented
9. ✅ No trial orchestration task exposed to participant
10. ✅ Differences from CP23 documented and justified

### Review Authority

- **Reviewer role:** Independent verifier (cannot be same agent executing trials)
- **Review scope:** Design document, permission configuration, monitoring protocol
- **Review outcome:** APPROVED or REJECTED with specific deficiencies
- **Re-review required:** If any deficiency identified, must re-review after correction

## Risks and Mitigations

### Risk 1: Permission Configuration Incomplete

**Risk:** Participant could write to repository or spawn child sessions despite restrictions.

**Mitigation:**
- Test permission enforcement before first trial
- Real-time owner monitoring during trial execution
- Immediate termination if violation detected
- Record violation as trial failure

### Risk 2: Starting Snapshot Drift

**Risk:** Repository state changes between trials, invalidating comparison.

**Mitigation:**
- Verify commit SHA before each trial
- Preserve starting snapshot in trial metadata
- Do not execute other work during trial sequence
- Re-verify snapshot if any changes detected

### Risk 3: Prompt Variance

**Risk:** Subtle differences in prompt delivery introduce variance.

**Mitigation:**
- Use identical bare `operation cwal` prompt for all trials
- Owner manually delivers prompt (no automation)
- Record exact prompt text in trial metadata
- Verify prompt consistency across trials

### Risk 4: Terminal Boundary Ambiguity

**Risk:** Unclear when trial ends, leading to inconsistent classification.

**Mitigation:**
- Clearly define four terminal conditions (COMPLETED/INTERRUPTED/TIMEOUT/ERROR)
- Owner records terminal condition immediately after session ends
- Use structured metadata format for consistency
- Validate terminal condition against transcript evidence

### Risk 5: Independent Review Not Conducted

**Risk:** Trials executed without independent review, invalidating results.

**Mitigation:**
- Require independent review before first trial
- Document review outcome in trial protocol
- Do not proceed to trial execution if review rejected
- Re-review required if any changes to design

## Alignment with CP24 Requirements

### CP24 Amendment Requirements

> "Design an externally controlled, isolated read-only bootstrap participant fixture with identical prompt and starting snapshot per variant, no trial orchestration task exposed to participant, no spawn/write permission, unique trial ID and terminal boundary."

**Design result:** PASS
- Externally controlled: ✅ Owner manually starts each trial
- Isolated read-only: ✅ Permission restrictions enforce read-only mode
- Identical prompt: ✅ Standard bare `operation cwal` prompt
- Identical starting snapshot: ✅ Commit SHA b8775ee, branch v3-preparation
- No trial orchestration exposed: ✅ Participant cannot see trial management logic
- No spawn/write permission: ✅ Permission restrictions disable spawn/write
- Unique trial ID: ✅ Structured format P1-T{N}-{YYYYMMDD}-{HHMMSS}
- Terminal boundary: ✅ Four clearly defined conditions

### CP24 Amendment Requirements

> "This is experimental containment, not candidate methodology change."

**Design result:** PASS
- No changes to CWAL methodology
- No changes to router selection logic
- No changes to remote reconciliation protocol
- Experimental fixture only for baseline measurement

### CP24 Amendment Requirements

> "Document any differences from CP23 and do not compare unmatched runs as improvement."

**Design result:** PASS
- Differences documented in "Differences from CP23" section
- Explicit warning against comparing interrupted trials to completed trials
- Baseline comparison only valid when all five trials complete successfully

### CP24 Amendment Requirements

> "Require independent review before executing five trials."

**Design result:** PASS
- Independent review requirements documented
- Review checklist provided
- Review authority and outcome defined
- Re-review required if deficiencies identified

## Next Action

Fixture design complete. Proceed with independent review before executing five trials. Owner must:
1. Configure OpenCode permission settings for read-only mode
2. Verify permission enforcement with test session
3. Conduct independent review of this design document
4. Begin trial execution only after review approval

**Authority:** ARMED_AUTONOMOUS — continue automatically after verified checkpoint. No routine confirmation required. However, independent review is a role/safety gate that cannot be bypassed.

---

**Role boundary:** This design documents experimental containment fixture for baseline measurement. No candidate implementation, no methodology changes, no self-certification of improvement. Independent verification required before any P2+ candidate work.