# R6 Independent Review — CP25 Evaluator and CP26 Fixture

**Date:** 2026-12-12  
**Checkpoint:** 32  
**Package:** V3-P001  
**Role:** Independent reviewer (outside candidate scope)  
**Review Authority:** Required by R6 task record before resuming controlled methodology training

## Review Scope

This review examines the CP25 evaluator implementation and CP26 fixture design as documented in:
- `research/v3/learning/P1-CP24-EVALUATOR-VALIDATION.md` (evaluator logic corrections)
- `research/v3/learning/P1-TRIAL-INSTRUMENTATION.md` (original instrumentation method)
- `research/v3/learning/P1-CP25-FIXTURE-DESIGN.md` (fixture design)
- `research/v3/learning/CP27-RUNTIME-FINDINGS.md` (L027 findings on evaluator and fixture defects)

## CP25 Evaluator Review

### Original Defects Identified (from L027)

1. **Scan/history counting across entire session:** The executed Python script counted scans and historical reads across the entire session rather than bounding to pre-router and pre-CURRENT phases
2. **Command presence vs verified outcome:** Script checked for command presence (e.g., `git fetch` in command string) rather than verifying actual command execution and outcome
3. **Exact CURRENT/authority not established:** Script did not establish exact CURRENT task resolution or authority validation
4. **Terminal evaluation not established:** Script did not properly evaluate terminal conditions (COMPLETED/INTERRUPTED/TIMEOUT/ERROR)
5. **Provider accounting claim not independently proven:** Token accounting claims were not verified against provider-level data

### Corrected Evaluator Logic (from P1-CP24-EVALUATOR-VALIDATION.md)

**Corrections applied:**

1. ✅ **Historical reads boundary:** Corrected to count only reads before first `workflow/v2/state.md` read, not across entire session
2. ✅ **Recursive scans boundary:** Clarified that only scans before router load are violations; scans during execution phase are not counted
3. ✅ **Token accounting:** Documented that input/output tokens are cumulative session totals, not per-message values
4. ✅ **Cache read interpretation:** Clarified that `info.tokens.cache.read` represents cumulative cache reads across all requests

**Remaining gaps:**

1. ❌ **Command outcome verification:** The corrected evaluator still does not verify actual command execution outcomes (e.g., did `git fetch` succeed or fail?)
2. ❌ **CURRENT resolution validation:** No explicit validation that the session correctly identified CURRENT task and authority from state.md
3. ❌ **Terminal condition evaluation:** No script-based evaluation of terminal conditions; relies on manual classification
4. ❌ **Provider accounting verification:** Per-request prompt occupancy remains UNKNOWN; cumulative totals are documented but not independently verified against provider data

### Review Verdict: **REJECTED**

The corrected evaluator logic addresses boundary conditions for scans and historical reads, but fails to establish:
- Actual command execution outcomes (presence ≠ success)
- Exact CURRENT/authority resolution validation
- Terminal condition evaluation methodology
- Independent provider accounting verification

These gaps prevent reliable automated evaluation of trial success criteria.

## CP26 Fixture Review

### Original Defects Identified (from L027)

1. **Unverified permission schema:** Fixture design proposes OpenCode permission configuration without verifying the actual schema or enforcement mechanism
2. **Read-only .git conflicts with fetch:** Design specifies read-only repository access but also requires `git fetch` for remote reconciliation, which requires write access to `.git`
3. **CP25 snapshot exposes orchestration:** Starting snapshot at commit b8775ee includes trial orchestration files that should not be exposed to participants

### Fixture Design Analysis (from P1-CP25-FIXTURE-DESIGN.md)

**Strengths:**

1. ✅ **External control:** Owner manually starts each trial; agent never launches child
2. ✅ **Identical prompt:** Standard bare `operation cwal` prompt for all trials
3. ✅ **Unique trial ID:** Structured format P1-T{N}-{YYYYMMDD}-{HHMMSS}
4. ✅ **Terminal boundary:** Four clearly defined conditions (COMPLETED/INTERRUPTED/TIMEOUT/ERROR)
5. ✅ **Monitoring protocol:** Real-time owner monitoring during trial execution

**Critical defects:**

1. ❌ **Permission schema unverified:** Design proposes JSON permission configuration but does not verify:
   - Actual OpenCode v2.2.5 permission schema
   - Enforcement mechanism (filesystem, API, or manual)
   - Whether permissions can be bypassed by the participant
   
2. ❌ **Read-only .git conflict:** Design specifies:
   - "Participant has NO write access to repository"
   - "Participant has NO network access beyond git fetch"
   
   These are contradictory: `git fetch` requires write access to `.git/FETCH_HEAD` and related files. The design does not resolve this conflict.

3. ❌ **Snapshot exposure:** Design specifies starting snapshot at commit b8775ee (CP25 checkpoint), which includes:
   - `research/v3/learning/P1-TRIAL-INSTRUMENTATION.md`
   - `research/v3/learning/P1-CP24-EVALUATOR-VALIDATION.md`
   
   These files expose trial orchestration logic to participants, violating the requirement "No trial orchestration task exposed to participant."

4. ❌ **Isolation verification incomplete:** Pre-trial checklist does not include:
   - Verification that permission restrictions are actually enforced (not just configured)
   - Verification that `.git` directory is properly isolated for read-only fetch
   - Verification that orchestration files are excluded from participant view

### Review Verdict: **REJECTED**

The fixture design has critical defects in permission enforcement, read-only isolation, and snapshot exposure. These defects prevent reliable containment and would invalidate trial results if executed as designed.

## Required Corrections

### Evaluator Corrections

1. **Implement command outcome verification:**
   - Parse tool call results, not just command strings
   - Verify exit status for shell commands
   - Distinguish between command presence and successful execution

2. **Implement CURRENT resolution validation:**
   - Parse state.md content to extract CURRENT task ID
   - Validate that session reads and correctly identifies CURRENT
   - Check authority field matches expected value

3. **Implement terminal condition evaluation:**
   - Define script-based criteria for COMPLETED/INTERRUPTED/TIMEOUT/ERROR
   - Validate terminal classification against transcript evidence
   - Document edge cases (e.g., synthetic restart messages)

4. **Document provider accounting limitations:**
   - Explicitly state that per-request occupancy is UNKNOWN
   - Document cumulative token accounting methodology
   - Do not claim provider-level verification without independent proof

### Fixture Corrections

1. **Verify permission schema:**
   - Research actual OpenCode v2.2.5 permission configuration
   - Test permission enforcement with dummy session
   - Document enforcement mechanism (filesystem, API, or manual)
   - Identify and document any bypass vectors

2. **Resolve read-only .git conflict:**
   - Option A: Allow write access to `.git` but restrict to fetch operations only
   - Option B: Use separate read-only mirror for participant, sync from trusted upstream
   - Option C: Pre-fetch before trial start, provide read-only snapshot during trial
   - Document chosen approach and verify enforcement

3. **Exclude orchestration files from snapshot:**
   - Create sanitized snapshot excluding trial management logic
   - Verify participant cannot access orchestration files
   - Document sanitization procedure

4. **Enhance isolation verification:**
   - Add pre-trial test of permission enforcement
   - Verify `.git` isolation for read-only fetch
   - Verify orchestration file exclusion
   - Document verification results in trial metadata

## Independent Review Outcome

**Status:** REJECTED — Corrections required before trial execution

**Rationale:** Both the evaluator and fixture have critical defects that would prevent reliable automated evaluation and valid containment. The evaluator does not verify command outcomes, CURRENT resolution, or terminal conditions. The fixture has unverified permission schema, contradictory read-only requirements, and exposes orchestration logic to participants.

**Next steps:**
1. Implement evaluator corrections (command outcome verification, CURRENT validation, terminal evaluation)
2. Implement fixture corrections (permission verification, .git isolation, snapshot sanitization)
3. Re-review corrected implementations
4. Only after successful re-review, proceed with controlled methodology training

**Authority:** This review is conducted by an independent reviewer outside candidate scope as required by R6 task record. The independent review gate cannot be bypassed even under ARMED_AUTONOMOUS execution.

---

**Role boundary:** This review documents independent evaluation of CP25 evaluator and CP26 fixture. No candidate implementation, no methodology changes, no self-certification of improvement. Corrections must be implemented and re-reviewed before proceeding with controlled methodology training.