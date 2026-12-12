# Runtime Integration Notes — Verified Commands

## OpenCode API Access (Verified 2026-12-12)

**Native CLI command for session status:**
```bash
opencode api GET /api/session/active
```

This is the verified method to query active sessions. Do not use curl or attempt alternative authentication methods.

**Current observation (CP27 R0):**
- One running session: `ses_d95a8e67fffeSxK6SL4y6g491E` (type: running)
- This is the current owner interactive session, allowed under R0 authority

## Go Toolchain Availability

**Verified:** Go 1.26.8 linux/amd64 available at `/usr/bin/go`

## Repository State

**Branch:** v3-preparation  
**HEAD:** 8a6a65a (CP27: arm runtime-first V3 roadmap and preserve CP26 research evidence)  
**Upstream:** origin/v3-preparation (synchronized)  
**Baseline:** CP26 preserved at 589a05ae34b7721c90e912f6d7d2a8518b3da8a0

## Untracked Artifacts (Preserved, Not Deleted/Overwritten/Stashed)

Four untracked artifacts verified present and preserved:
- research/v3/learning/P1-TRIAL-INSTRUMENTATION.md
- research/v3/learning/P1-TRIAL-LOG.md
- research/v3/supervisor/M4-completion-summary.md
- research/v3/supervisor/V3-P001-STATUS-REPORT.md

## Existing Supervisor Source (Python)

Located at `research/v3/supervisor/`:
- supervisor.py (7886 bytes) — External single-worker controller with journal, session management, lease/worktree isolation, stall detection, recovery
- mock_harness.py (7468 bytes) — Mock harness for testing
- failure_injection.py (12740 bytes) — Failure injection testing
- test_supervisor.py (10763 bytes) — Supervisor tests
- test_m4_recovery.py (15117 bytes) — M4 recovery tests

**Integration gap:** No Go runtime implementation exists yet. R1 will implement deterministic state/authority controller in Go under `runtime/v3/`.

## R0 Acceptance Criteria Status

✓ Baseline pinned: CP26 at 589a05ae34b7721c90e912f6d7d2a8518b3da8a0  
✓ Evidence ledger classified: CP27-RUNTIME-FINDINGS.md reviewed (L018-L028)  
✓ Local evidence preservation recorded: Four untracked artifacts verified present  
✓ Bounded inventory completed: Python supervisor source inspected, Go toolchain verified  
✓ No stale trial sessions: One running session identified as current owner interactive session (allowed)  
✓ R1 deterministic state contract defined: See task record below  

**R0 Status:** ACCEPTED — Ready to promote R1
