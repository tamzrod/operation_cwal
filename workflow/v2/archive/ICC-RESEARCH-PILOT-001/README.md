# ICC-RESEARCH-PILOT-001 — archived package (closed)

- Status: WORK_PACKAGE_READY at checkpoint 10; closed and archived by owner-authorized reconciliation.
- Package: ICC-RESEARCH-PILOT-001
- Task: ICC-P001 portable ICC evidence pilot (A1 failed, A2 PASS)
- Report: `research/icc/REPORT-PILOT-001.md`
- Branch: proposal/icc-validation-and-utilization

## What this archive preserves

- `state-at-checkpoint-10.md` — the authoritative state at pilot completion.
- `handoff-at-checkpoint-10.md` — the completion handoff.
- `ICC-P001.md` — the closed task record (still also present under tasks/ for history).
- `../ICC-P001-A1/` — sanitized failed recorder attempt (unchanged).
- `../ICC-MAINT-001.md` — corrective instrument maintenance (unchanged).

## Verified result summary

- A2 initial and stale stages both PASS with VERIFIED provenance; both first answers preserved.
- The stale stage demonstrated source fallback for an affected node and reuse of an unaffected node.
- No benchmark, token-savings or causal claim is made.

## Integrity notes

- Historical evidence was copied, never deleted.
- Owner-reported parameter-escalation/human-intervention entries are OWNER_REPORTED and additive; they are not VERIFIED experimental results and do not alter the two stage outcomes. See `research/icc/REPORT-PILOT-001.md` §6 and `.local/ICC-P001-A2/events.jsonl`.
- The pilot fixture answers remain only in gitignored local evidence.

## Terminal-state reconciliation

The prior state carried both `CURRENT: ICC-P001` and `Status: WORK_PACKAGE_READY`, which is contradictory: a terminal package status must not advertise an executable CURRENT. Reconciliation closed the pilot: ICC-P001 is archived, its CURRENT is cleared from the active state, and the active package advances to ICC-RESEARCH-COMPARATIVE-002 with a new, explicit CURRENT. No historical counter or record was erased.
