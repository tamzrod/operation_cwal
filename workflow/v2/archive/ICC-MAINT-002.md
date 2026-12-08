# ICC-MAINT-002 — comparative study exposure remediation

Role: research operator / maintainer. No self-certification of independent human review.
Objective and package scope reference: ICC-RESEARCH-COMPARATIVE-002. Owner authorization 2026-12-08: resolve the evidence-exposure issue before executing another experimental cell.
Allowed paths / prohibited actions: research/icc/comparative/** and workflow/v2/**. Prohibited: main, production CWAL directives, actual ICC map writes, fixture or scoring changes, fabricated evidence, and any new experimental cell.
Dependencies / required source entry points: research/icc/comparative/{harness.py,DESIGN,SMOKE,README,PROTOCOL,METRICS,PREREGISTRATION}.md; workflow/v2/state.md; workflow/v2/handoff.md; Python 3 and Git.
Acceptance criteria / verification commands / evidence:
1. Both completed runs reviewed under identical exposure-classification criteria and classified.
2. Existing evidence and verified functional results preserved, not deleted or re-scored.
3. Operator-facing design, expected answers and checker implementation separated from participant instructions.
4. Ordinary CWAL bootstrap/orientation surfaces contain no expected stale-node sets.
5. Arm-specific read boundaries stated; technical enforcement implemented where feasible; limitations documented.
6. Pre-registered matrix, scoring and fixture behavior unchanged.
7. Revised workflow smoke-tested with disposable runs; `harness.py smoke` PASS.
8. Amendment recorded and replacements scheduled.
9. State and handoff updated, committed, pushed non-force, remote SHA verified.
Publication and continuation authority: non-force push to proposal/icc-validation-and-utilization; no main.
Safety boundaries: do not execute an experimental cell in this session; do not read operator-only answers into participant-facing surfaces.
Parent task / split depth: original / 0
Bounded attempt / stopping condition: one bounded maintenance attempt; stop on verified checkpoint or real blocker.

## Completion record

Status: PASS at checkpoint 15 (operator action; not independent human review).
Evidence:
1. Both completed runs classified under criteria E1–E5 in `research/icc/comparative/AMENDMENT-001.md`; neither eligible; both preserved as functional PASS evidence.
2. Participant/operator separation implemented in `harness.py prepare`, `PARTICIPANT.md` and `operator/`.
3. Orientation surfaces redacted: `DESIGN.md`, `SMOKE.md`, `workflow/v2/state.md`, `workflow/v2/handoff.md` no longer publish exact stale sets.
4. Arm-specific read boundaries stated in `PARTICIPANT.md` and generated `ARM.md`; same-user filesystem limitation documented.
5. Matrix (36 core runs), scoring, stale-set semantics and fixture behavior unchanged.
6. `python3 -m py_compile` exit 0; `harness.py smoke` exit 0 with `SMOKE PASS`, including participant-packet, answer-file, repeat-guard and leakage probes.
7. Replacements for B/relevant/1 and A/unrelated/1 are in the 36-cell pool; 0/36 eligible.
8. State/handoff updated; non-force commit/push to the study branch with remote SHA verification.
Scope integrity: no main, production CWAL directive, fixture answer, scoring rule or actual ICC map was modified. No experimental cell was executed in this maintenance session.
