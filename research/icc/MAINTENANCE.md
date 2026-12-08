# ICC research instrument — corrective maintenance record

- Date: 2026-12-08
- Branch: proposal/icc-validation-and-utilization
- Authority: owner-authorized bounded maintenance, task ICC-MAINT-001
- Scope: research/icc/pilot.py, maintenance documentation, sanitized failure archive, workflow state
- Not in scope: production CWAL directives, ICC maps, experimental acceptance criteria, new experimental runs

## Defects corrected

`now` is a function returning an ISO-8601 UTC string. Three call sites passed the function object itself to `json.dumps`, which cannot serialize functions.

| Location | Before | After |
|---|---|---|
| `append()` | `"timestamp": now` | `"timestamp": now()` |
| `init()` | `"created_at": now` | `"created_at": now()` |
| `mutate()` | `"timestamp": now` | `"timestamp": now()` |

Effects before the fix: `init` aborted before writing configuration.json, question.txt and checks.jsonl; `check` would abort in `append()` after printing its result; `mutate` would abort after changing fixture files but before recording mutation.json. No acceptance criteria or fixture semantics were changed.

## Audit

- All `json.dumps` / `dump` / `append` sites reviewed. Remaining serialized values are strings, integers, booleans, lists and dicts only.
- `python3 -m py_compile research/icc/pilot.py` passes.
- Imports are Python standard library only: argparse, datetime, json, pathlib, re, subprocess, sys.
- `subprocess` invokes `git` only. No network, model, harness, inference runtime, token or environment-variable dependency.
- Exit codes: `init` and `mutate` return 0 on success; `check` returns 0 for PASS and 1 for FAIL; uncaught recorder errors exit 1 via traceback.
- Overwrite guards: `init` refuses an existing run directory; `mutate` rejects a dirty fixture or a repeated mutation.
- Freshness logic still compares each node baseline against tracked changes plus untracked paths.
- No other serialization or execution defect found in this bounded audit.

## Instrument smoke tests

These are instrument mechanics tests, not ICC effectiveness results, not a benchmark and not a blind trial.

| Run ID | Step | Result | Exit |
|---|---|---|---|
| smoke-pass-20261208T031500Z | init | PASS | 0 |
| smoke-pass-20261208T031500Z | initial check | PASS | 0 |
| smoke-pass-20261208T031500Z | controlled mutation | PASS | 0 |
| smoke-pass-20261208T031500Z | stale check | PASS | 0 |
| smoke-fail-20261208T031500Z | pre-mutation stale-stage check | FAIL as intended | 1 |
| smoke-fail-20261208T031500Z | wrong-answer initial check | FAIL as intended | 1 |
| smoke-fail-20261208T031500Z | corrected initial check | PASS | 0 |
| smoke-iso-20261208T031500Z | init, initial, mutate, stale in isolated environment | PASS | 0 each |

Correct fixture answer values are intentionally omitted from this tracked record to preserve future blind trials. Answer-bearing command output and JSONL records remain under gitignored `research/icc/.local/`.

## Evidence validation

- `configuration.json`, `fixture/ICC/manifest.json`, `mutation.json` and every `checks.jsonl` line parsed as JSON/JSONL.
- 7 JSONL records across 2 runs validated.
- Every timestamp is a timezone-aware ISO-8601 string, not a function or object.
- Every recorded Git head is a 40-character SHA.
- Required check fields, stage values, provenance, boolean results, actual/expected integer fields and CURRENT/STALE statuses validated.
- Manifest contains three structurally valid nodes with string baselines, clean overlay and current validity.

## Independence check

The full init/initial/mutate/stale flow also passed under:

```
env -i PATH=/usr/local/bin:/usr/bin:/bin HOME=/tmp GIT_CONFIG_NOSYSTEM=1 python3 -I research/icc/pilot.py ...
```

This shows the instrument needs only Python 3 and Git. It does not require a specific harness, model, network service or inference runtime.

## Failed experiment preservation

- Failed run `oh-20261208T030312Z` (ICC-P001 attempt A1) is retained locally under `research/icc/.local/`.
- A sanitized, answer-free copy is archived at `workflow/v2/archive/ICC-P001-A1/`.
- Historical failure counters and handoff records are preserved, not reset.
- The compromised run was not resumed and is excluded from future trials.

## Limitations

- Smoke tests validate the instrument, not ICC effectiveness or token savings.
- The deliberate FAIL probes test exit-code behavior, not experimental hypotheses.
- Unexpected Git or filesystem errors still surface as tracebacks with exit 1; this is acceptable recorder-failure behavior, not a silent pass.
- No telemetry, token metrics or independent human review is claimed.

## Fresh run instructions

Use a clean checkout of `proposal/icc-validation-and-utilization`, start a fresh session, and enter only `operation cwal`. Use a new run ID. Do not reuse archived or smoke-test run IDs. The gitignored `.local/` directory is not part of a clean checkout.
