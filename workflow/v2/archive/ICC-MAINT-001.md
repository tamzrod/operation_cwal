# ICC-MAINT-001 — corrective maintenance (archived PASS)

- Package: ICC-RESEARCH-PILOT-001
- Role: instrument maintainer
- Attempt: A1
- Date: 2026-12-08
- Status: PASS (maintenance acceptance met)
- Split depth: 0; no split, no failed maintenance attempts

## Delivered
- Fixed three timestamp serialization defects in research/icc/pilot.py (`now` -> `now()` in append, init and mutate).
- Bounded audit of serialization, subprocess, exit-code, overwrite and mutation-guard paths.
- research/icc/MAINTENANCE.md with value-free maintenance and smoke-test record.
- README pointer to the maintenance record.
- Sanitized, answer-free archive of failed ICC-P001-A1 at workflow/v2/archive/ICC-P001-A1/.
- Fresh-session state restored to ICC-P001 attempt A2 with historical failure counters preserved.

## Verification evidence
- Instrument smoke flow: init exit 0, initial check PASS exit 0, mutate exit 0, stale check PASS exit 0 (smoke-pass-20261208T031500Z).
- Exit-code probes: pre-mutation stale-stage FAIL exit 1, wrong-answer FAIL exit 1, corrected PASS exit 0 (smoke-fail-20261208T031500Z).
- JSON/JSONL validation PASS for configuration, manifest, mutation and 7 checks.jsonl records.
- Isolated environment (`env -i`, `python3 -I`) full flow PASS (smoke-iso-20261208T031500Z).
- Imports are Python standard library only; subprocess invokes git only.

## Boundaries
- Smoke tests validate instrument mechanics only; they are not ICC effectiveness results, not a benchmark and not a blind trial.
- Correct fixture answers are omitted from tracked records.
- The compromised ICC-P001-A1 run was not resumed.
- No production directive, ICC map, main branch or acceptance criterion was changed.

## Publication
Non-force commit and push to proposal/icc-validation-and-utilization only. Final remote SHA is recorded in workflow/v2/handoff.md at the closing checkpoint.
