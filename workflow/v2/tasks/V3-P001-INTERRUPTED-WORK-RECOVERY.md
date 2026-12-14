# V3-P001 Interrupted-Work Recovery and Bounded Continuation

## Task Identity
- **Task ID:** V3-P001-INTERRUPTED-WORK-RECOVERY
- **Parent:** R4/R5 corrective work under existing R6 correction authority
- **Promoted:** CP114 (post-CP113 R7 completion)
- **Authority:** CP59 autonomous execution; owner requirement post-CP99

## Objective
Implement interrupted-work recovery and bounded continuation per owner requirement (2026-12-14, post-CP99). Enable `operation cwal` alone to resolve interrupted authorized work across models/harnesses, including provider quota exhaustion, cancellation and unexpected process termination. Reuse R1 authority, R4 lifecycle/recovery, R5 checkpoint/publication, and existing bootstrap; no new parallel controller.

## Scope
- Persist bounded attempt provenance before mutations: repository/branch, baseline revision, task/attempt identity, authorized scope, writer/session ownership, and sufficient durable change/evidence fingerprints to distinguish attributable unfinished work from unrelated or unknown edits.
- Verify prior writer quiescence, current authority, upstream compatibility and scope.
- Only positively attributable, non-conflicting work may be resumed after independent validation of the recovery mechanism.
- Mixed, unknown, divergent or unverifiable work remains BLOCKED with a precise reason and preserved evidence; no implicit stash/reset/discard/commit/push or permission expansion.
- Reuse verified results only when inputs and provenance remain valid; otherwise rerun relevant checks.
- Recover incomplete work, do not certify it as completed.

## Bounded Task Transition
Treat task selection/decomposition as a bounded planning microtask with explicit objective, input set, attempt identity, resource budget, progress and completion condition. Prefer publishing an actionable next authorized task together with coherent state/task/handoff/checkpoint at the completion boundary when feasible; otherwise persist a bounded planning continuation rather than a vague instruction to rediscover the roadmap. Read PLAN.md when elaboration is necessary, retrieve only missing evidence, avoid repeated equivalent discovery on unchanged inputs, and report a precise blocker once if convergence fails. Preserve per-attempt history, decomposition thresholds and independent gates. Validate coherence at resume and publication, including checkpoint pointers and CURRENT identity; no self-referential commit-SHA update cycle.

## Acceptance Criteria
1. Deterministic fixtures cover clean continuation, attributable staged/unstaged/untracked partial work, quota interruption, changed model with identical authorized baseline, mixed user edits, unknown provenance, conflicting upstream, active prior writer, failed verification/publication, crash/replay, stale or inconsistent handoff, and planning non-convergence.
2. Test preservation of unrelated artifacts and exact recovery provenance.
3. Verify bounded single-command resume with no bespoke recovery prompt, no unnecessary reimplementation, no duplicate mutation or publication, and explicit BLOCKED for ambiguous cases.
4. Compare calls, tokens and elapsed time against the existing path where measurable.
5. Independent integration validation required before replacing existing V2 entry path.

## Constraints
- No new live trials, child launches, authority escalation, main/PR/merge/force, or frozen criteria changes.
- CP59 autonomous scope and single writer remain unchanged.
- Existing V2 dirty-tree stop rules and all guards remain binding until separately reviewed migration.
- R8 may later evaluate model escalation and return to the economical default after verified recovery, using evidence and owner-controlled provider choice; automatic switching/launch is not authorized here.

## Dependencies
- R1 authority validation (complete)
- R4 lifecycle/recovery (complete through CP68)
- R5 checkpoint/publication (complete through CP99)
- Bootstrap integration (complete through CP99)

## Implementation Plan
1. **Attempt provenance persistence:** Add bounded attempt provenance recording before mutations in runtime/v3/
2. **Recovery validation:** Implement prior writer quiescence verification, authority validation, upstream compatibility check, and scope validation
3. **Attributable work detection:** Distinguish attributable unfinished work from unrelated or unknown edits using durable change/evidence fingerprints
4. **Bounded continuation:** Implement bounded task transition with explicit objective, input set, attempt identity, resource budget, progress and completion condition
5. **Deterministic fixtures:** Create comprehensive test coverage for all acceptance scenarios
6. **Integration validation:** Verify bounded single-command resume behavior

## Attempt History
- CP114-ATTEMPT-1: Initial implementation COMPLETE. Implemented attempt provenance persistence, recovery validation, attributable work detection, and bounded continuation modules with comprehensive deterministic test coverage. All tests pass with race detection enabled (runtime/v3 6.861s, cmd/cwal-runtime 7.270s). No live sessions, model launches or self-certification; independent readiness gates retained.

## Status
COMPLETE
