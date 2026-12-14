# Complete state-only continuation — independent review corrections
Status: IN_PROGRESS
Task: V3-P001-HANDOFF-RETIREMENT-CORRECTION
Parent: V3-P001-HANDOFF-RETIREMENT
Checkpoint: 121
Authority: CP59 and owner-approved retirement correction
Attempt: 0

Independent source review of 0f3f94fcc31c65fc8341bec93a3a1abc1948e9a9: CORRECTION_REQUIRED. Prior implementation tests reported passing, not independently rerun. Do not repeat prior discovery or wait for review of rejected candidate.

Correct these verified defects in bounded slices:
1. atomic_checkpoint.go stageCheckpointFiles requires handoff.md and stages entire tasks directory; use explicit authorized state/task/evidence paths and no handoff dependency in candidate. Verify clean exit and remote once, no post-finalization writes.
2. checkpoint_consistency.go treats every handoff read error as absence, permits missing/negative attempts and duplicate fields, only checks nonempty task status, and does not establish attempt replay correctness. Validate canonical CURRENT/status/attempt and task identity, reject malformed or ambiguous required evidence, use existing attempt provenance/counters with idempotent registration. No legacy handoff as candidate authority.
3. bootstrap.go still includes optional handoff when present; remove candidate reference entirely. Validate current status/attempt and checkpoint coherence before READY. Actual payload references are not proof of prompt loading.
4. Replace obsolete handoff read/write requirements in candidate V2 ROUTER/STATE/EXECUTE/PLAN and other active consumers; use exact paths, no append-only clarification chain. Keep legacy path intact until independently validated migration; do not prematurely remove compatibility file.
5. Add deterministic negative/positive fixtures for missing/stale legacy file, malformed state, attempt replay, failure counters, checkpoint publication and clean exit. Test isolated local Git fixtures, no production mutation from tests. Verify actual bare-command path after migration authorization, not just helper tests.

First action: correct checkpoint publication and state-only validator with focused tests. Promote next bounded corrective slice automatically after coherent publication, without routine independent stops between implementation slices. Independent review remains required before adoption/retirement completion; no self-certification. Preserve R4/R6/R7 outstanding obligations, no live trials or child launches, no main/PR/merge/force. Keep state compact and record evidence in task/checkpoint, not narrative handoff. Register unique attempt on execution. Run tests with preserved exit status, no head/tail pipeline masking. 
