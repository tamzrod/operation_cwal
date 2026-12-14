# Dynamic handoff reconciliation — priority corrective slice
Status: SUPERSEDED
Task: V3-P001-R7-HANDOFF-RECONCILIATION
Checkpoint: 116
Parent: R7.2/R7.3; R1/R5 integration dependencies
Authority: CP59 and owner-approved CP116 priority
Baseline: 789e80091b1213f855101c31e198da6f4697976a

Owner CP117 supersedes this design; do not execute. Historical scope below retained for evidence only.

## Objective
Reuse existing working-set delta logic to produce a bounded, relevance-driven turnover from prior entries and current task facts. Handoff conveys current responsibility, condition, unresolved obligations, relevant dependencies and next action. Resolved or irrelevant history is removed from active context, never destroyed.

## Bounded inputs and scope
Read this task, compact state/handoff, existing runtime/v3/working_set.go and delta_planner.go and their relevant tests; inspect only required symbols/sections. Use CP115 historical snapshot selectively if a specific obligation needs verification. Allowed implementation paths: runtime/v3/ working-set reconciliation and focused tests, workflow/v2/ checkpoint/task/state/handoff records for this slice. No new parallel controller or knowledge store. Plan for <=20K project context, warning 16K, separately bounded operational context; preserve existing guards. One attempt identity before work; use existing split/retry limits. If too large split meaningfully, not every procedural step.

## Acceptance
1. Stable entry identity, source/provenance, validity, mandatory/unresolved status and relevance decisions; reuse existing contract and correct required defects within slice. ADD/REMOVE/RETAIN/REPLACE/REVALIDATE/UNRESOLVED operate on handoff entries.
2. Deterministic tests: resolved yesterday issue removed, old unresolved issue retained, relevant resolved dependency retained when required, updated objective replaced, changed source revalidated, unknown mandatory evidence blocks, unrelated historical records preserved, unchanged replay no-op, same inputs across many checkpoints do not grow active turnover.
3. Relevance is semantic judgment with explicit evidence; deterministic reconciliation enforces mandatory constraints and preserves references. Age alone never evicts required content. Do not claim prompt eviction from logical removal.
4. Compact state/handoff stay coherent, no duplicate historical narrative; retain counters, authority and unresolved obligations. Publish scoped evidence before exit; temporary files outside checkout; verify remote and clean tree once; no repository writes after final verification.
5. Run focused tests and relevant full race/vet once per changed inputs; record actual outcomes. No claim of independent acceptance or production integration from unit tests.

## Continuation
After this slice, promote next bounded priority work: checkpoint/finalization integration (R5), bootstrap actual compact context assembly and accounting (R4/R7.5), then independent deterministic integration/cost evaluation (R7.6). Preserve prior interrupted clean-exit work and reuse attributable verified results only under existing guards. Do not resume ordinary R8 before priority closure; if independent gate blocks adoption report exactly that gate. No live trials or migration without separate approval.

## Attempt history
Not started by owner rearm; allocate unique attempt on actual execution.
