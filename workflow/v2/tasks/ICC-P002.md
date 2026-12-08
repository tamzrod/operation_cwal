# ICC-P002 — prepare comparative research package

Role: research instrumenter / package preparer. No independent verification authority.
Objective and package scope reference: ICC-RESEARCH-COMPARATIVE-002. Prepare a larger, harness- and model-independent A/B/C ICC comparative study with a multi-subsystem fixture, controlled stale scenarios, pre-registered metrics and independent acceptance, then smoke-validate and publish. This task prepares; it does not execute comparative runs.
Allowed paths / prohibited actions: write research/icc/REPORT-PILOT-001.md, research/icc/comparative/*, research/icc/README.md, workflow/v2/*. Read-only elsewhere. Prohibited: main, production CWAL directives, actual ICC map writes, pilot evidence overwrite (checks/observations untouched), fabricated measurements, comparative effectiveness claims before testing.
Dependencies / required source entry points: research/icc/REPORT-PILOT-001.md, PROTOCOL.md, DATA-SCHEMA.md, MAINTENANCE.md, pilot.py, comparative/harness.py, Python 3 and Git.
Acceptance criteria / verification commands / evidence:
1. Owner-reported parameter-escalation/human-intervention recorded as OWNER_REPORTED, additive, unknowns UNAVAILABLE; VERIFIED pilot results preserved.
2. Terminal-state inconsistency (CURRENT vs WORK_PACKAGE_READY) reconciled; pilot archived without deleting evidence.
3. Sanitized consolidated pilot report written.
4. Comparative package prepared: arms A/B/C, larger fixture, cross-module dependencies, four controlled stale scenarios, harness/model independence.
5. Optional capacity strata reference/32K/20K declared (recorded, not enforced).
6. Pre-registered metrics and independent acceptance checks frozen before execution.
7. `python3 -m py_compile comparative/harness.py` exit 0; `harness.py smoke` exit 0 with intended FAIL probes; all four scenarios PASS with exact stale sets; structural validation PASS incl. no-map arm and index-parity rejection.
8. State and handoff updated; next authorized CURRENT (ICC-P003) prepared for a fresh session.
9. Non-force commit and push to proposal/icc-validation-and-utilization; remote SHA verified.
Publication and continuation authority: non-force commit/push to proposal/icc-validation-and-utilization only. No main, no comparative execution.
Safety boundaries: no secrets, network, production source or external agents. Do not fabricate telemetry or claim comparative savings/effectiveness.
Parent task / split depth: original / 0
Bounded attempt / stopping condition: one preparation attempt. Stop on missing capabilities, scope conflict, or completion; do not execute comparative runs in this task.
