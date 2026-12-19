# V3-P001-R6-CHECKPOINT-CONSISTENCY

Package: V3-P001
Parent: R6 (R5 corrective integration)
Status: IN_PROGRESS
Created: CP85
Authority: CP59 and owner-approved CP85 recovery
Attempt count: 1
Failed attempts: 0
Current attempt: CP85-ATTEMPT-1
Status: COMPLETE
Split depth: 3 (sibling, not further nested)

## Objective
Prevent recurrence of the CP84 metadata reconciliation loop. Estimated working slice 6–8K tokens under existing transition limits. Use existing Go runtime, no duplicate controller.

## Scope and acceptance
- Inspect only relevant existing checkpoint and bootstrap validation symbols; select one independently testable consistency defect. A deterministic preflight must reject contradictory checkpoint/task/status records or missing required references before READY or successful publication; no self-referential commit SHA requirement. Preserve legal in-progress and completed states.
- Add focused production-path regression fixtures for coherent and inconsistent metadata, including CP76/CP83/CP84-style mismatch; explicit precise blocker, no repeated equivalent queries. If full integration exceeds the slice, checkpoint the bounded correction and promote the next sibling within existing authority.
- Verify focused tests then full race suite once if passing. Use external temporary coverage output if needed. Publish state/task/handoff/checkpoint coherently in one scoped non-force commit, verify remote once. Record unique attempt before execution. Do not manufacture evidence or silently rewrite completed task history.
- After success continue independently sized acceptance-critical corrections to bootstrap entry-point, verified prerequisites, project-only budget and physical limits; preserve all remaining roadmap objectives. No routine owner review. No new live trials, child sessions, live controls, permission escalation, main/PR/merge/force, or self-certification. Independent readiness gate remains.

## Next action
Inspect existing checkpoint consistency validation and implement the smallest production-path correction with regression evidence. Do not re-audit CP84 metadata or pursue arbitrary coverage percentages.
