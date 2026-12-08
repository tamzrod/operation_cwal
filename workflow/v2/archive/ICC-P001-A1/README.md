# ICC-P001 attempt A1 — failed recorder evidence (archived)

- Package: ICC-RESEARCH-PILOT-001
- Task: ICC-P001 portable ICC evidence pilot
- Attempt: A1, run oh-20261208T030312Z
- Date: 2026-12-08
- Status: unsuccessful workflow attempt; no experimental stages executed
- Disposition: superseded by ICC-MAINT-001; not resumed; preserved as historical evidence

## Failure
`python3 research/icc/pilot.py init oh-20261208T030312Z` exited 1 with
`TypeError: Object of type function is not JSON serializable` at `pilot.py:48`.
The same timestamp-value defect existed at lines 24 and 69. The recorder created the
fixture (two commits) but never wrote configuration.json, question.txt or checks.jsonl.

## Evidence
- `init-error.txt` — exact command, exit status, traceback and post-failure state.
- `observations.json` — schema-conformant blocked observation record with empty stages.
- Raw local copies remain under gitignored `research/icc/.local/oh-20261208T030312Z/`.

## Integrity notes
- No initial or stale check was run; there is no checks.jsonl and no experimental outcome.
- The diagnostic read of pilot.py compromised the blind condition for that session.
- This record contains no fixture answer values.
- Do not cite this attempt as ICC effectiveness evidence and do not resume its run ID.
