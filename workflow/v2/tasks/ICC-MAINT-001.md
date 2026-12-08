# ICC-MAINT-001 — corrective maintenance of the ICC research instrument
Role: instrument maintainer. This is maintenance, not an ICC effectiveness run.
Objective and package scope reference: Owner-authorized corrective maintenance on proposal/icc-validation-and-utilization. Repair the deterministic pilot instrument, audit it, smoke-test it with disposable runs, document actual results, preserve the failed ICC-P001-A1 evidence, and leave a fresh runnable pilot CURRENT for clean checkouts.
Allowed paths / prohibited actions: edit research/icc/pilot.py, add research/icc/MAINTENANCE.md and a README pointer, write workflow/v2 state/handoff/tasks/archive. Disposable fixtures and smoke evidence only under gitignored research/icc/.local/. Do not modify main, production CWAL directives, ICC maps, experimental acceptance criteria, or the archived failed-run evidence. Do not resume run oh-20261208T030312Z. Do not count smoke tests as ICC effectiveness results. No secrets, network, external agents, dependency installation, or fabricated telemetry.
Dependencies / required source entry points: research/icc/pilot.py, PROTOCOL.md, DATA-SCHEMA.md, README.md; Python 3 stdlib and Git.
Acceptance criteria / verification commands / evidence:
1. Replace every timestamp value passed as `now` with `now()` in pilot.py and confirm no function object reaches json.dumps.
2. Audit all serialization, subprocess, exit-code, overwrite and mutation-guard paths; document findings.
3. Smoke-test with disposable run IDs: init (exit 0), initial check PASS (exit 0), mutate (exit 0), stale check PASS (exit 0), deliberate FAIL (exit 1). Validate configuration.json, question.txt, manifest.json and every checks.jsonl line as JSON/JSONL with string ISO timestamps.
4. Run at least one smoke flow under an isolated environment (`env -i`, `python3 -I`) and confirm stdlib-only imports with no harness, model, network or inference-runtime dependency.
5. Write value-free maintenance documentation and a sanitized failure archive; preserve raw failed-run evidence locally.
6. Leave workflow/v2 state and handoff coherently pointing at ICC-P001 as the authorized fresh-session CURRENT (attempt A2), with a new run ID required and the compromised run excluded.
7. Commit and push only proposal/icc-validation-and-utilization, non-force; verify the remote SHA with ls-remote.
Publication and continuation authority: Owner authorized commit/push to proposal/icc-validation-and-utilization for this maintenance only. No PR, merge, release, deployment, main change or additional experimental run.
Safety boundaries: no secrets, network, production source or external execution. Disposable fixtures only. Smoke tests validate the instrument, not ICC effectiveness.
Parent task / split depth: original / 0
Bounded attempt / stopping condition: one maintenance attempt; stop on unresolved instrument defect, scope conflict, or completion of the fresh-runnable package.
