# Production-path integration correction

Objective: make existing V3 runtime mechanisms work through the actual bare-command lifecycle, not merely callable helpers.

First: verify quiescence and local overlay. Preserve interrupted CP135 work (including local commits, staged, unstaged and untracked files); do not discard, stash, reset, merge divergent history or silently attribute changes. If reconciliation cannot proceed under existing authority, BLOCKED with precise evidence and safe recovery action. Do not mutate before registering a unique attempt.

Ordered bounded slices:
1. Resolve repository root once and use it for state, task, provenance and context paths; isolated fixtures from root and nested cwd, missing references and wrong repository. Reproduce the interrupted packet failure with full diagnostic and actual exit status; no unchanged failed-test retries.
2. Correct existing selector: roadmap labels are planning objectives, not executable tasks. Require concrete promoted task record, eligibility, dependencies, completion status, authority and priority; no R1/R2 oscillation, completed task replay or gate bypass. If no eligible task, persist bounded planning action or explicit blocker.
3. Bind verification and transition to actual successful command exits, immutable source/environment/policy evidence and verified remote publication. Unknown/failed evidence cannot dispatch execution. Durable replay across fresh controller/process, crash before/after publication, no duplicate mutation; use existing state/checkpoint/provenance, no second authority store. Publish actionable next CURRENT and coherent checkpoint in scoped commit, no metadata-only treadmill.
4. Wire actual entry/CLI/controller/bootstrap to those mechanisms; one deterministic initialization call from bare operation cwal, compact READY/BLOCKED packet, no manual duplicate Git/state resolution. Keep current safe development entry until isolated integration and independent adoption; no live model launch.
5. Exercise production entry-to-packet and completion-to-next-task in disposable fixtures, including negative controls, actual exit status (no masking pipelines), race/vet, clean exit and remote SHA verification. Independent adoption required, no self-certification.

Use existing runtime/v3, versions/v3 and workflow/v3; preserve V1/V2, ICC, CP59 and all unresolved gates/counters. No new subsystem or handoff. Continue bounded corrections autonomously after safe reconciliation; no routine approval. Do not mark entire integration complete from helper tests.
