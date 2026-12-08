# ICC research pilot — consolidated report (ICC-RESEARCH-PILOT-001)

- Date: 2026-12-08
- Branch: proposal/icc-validation-and-utilization
- Status: pilot closed, WORK_PACKAGE_READY; superseded by the prepared comparative package
- Scope: sanitized consolidation of the instrumented pilot. No production directive, ICC map, main branch or acceptance criterion was changed.
- Provenance legend: OBSERVED (independent capture), VERIFIED (deterministic fixture checker), AGENT_REPORTED, OWNER_REPORTED, INFERRED, UNAVAILABLE.

## 1. Objective and non-claims

The pilot tested whether a portable, repository-local ICC instrument could (a) run with only Python 3 and Git, (b) present a blind lookup task, (c) detect affected versus unaffected nodes after a controlled mutation, and (d) require source fallback for stale facts. It is a single-session smoke pilot. It is **not** a benchmark, **not** a controlled comparative study, and **not** evidence of token savings, causal benefit, semantic comprehension or independent agent behavior. The deterministic checker validates exact outputs and Git-based freshness only.

## 2. Method

- Instrument: `research/icc/pilot.py` (Python 3 standard library + Git only; no network, model, harness API or external service).
- Fixture: a disposable nested Git repository under gitignored `research/icc/.local/<run-id>/fixture/` with a small ICC map (root plus two leaf nodes) and declared material source dependencies.
- Stages: an `initial` blind lookup, a controlled mutation of a depended-upon file and an unrelated file, then a `stale` lookup that must reuse the unaffected node and fall back to source for the affected node.
- Evidence: append-only `checks.jsonl` (deterministic checker), required-key `observations.json`, `configuration.json`, `question.txt`, `mutation.json`.

## 3. Execution history

| Attempt | Host | Run ID | Outcome |
|---|---|---|---|
| A1 | OpenHands | oh-20261208T030312Z | Unsuccessful workflow attempt: recorder `TypeError`, no experimental stages; archived, not resumed |
| MAINT-001 | — | maintenance | Recorder defect corrected and instrument smoke-tested; PASS |
| A2 | OpenCode | ICC-P001-A2 | Both stages PASS with VERIFIED provenance; pilot acceptance met |

## 4. Verified results (A2)

- Initial stage: PASS, exit 0, provenance VERIFIED. The initial answer matched the fixture's transport retry and storage timeout values; both nodes were CURRENT.
- Stale stage: PASS, exit 0, provenance VERIFIED. After the controlled mutation, the transport node was STALE and answered via source fallback; the unaffected storage node was reused as CURRENT.
- Both first answers were preserved; no answer was corrected after seeing a result.
- Exact fixture answer values are intentionally omitted from this tracked report to keep it sanitized and reusable; they remain in gitignored evidence.

Evidence: `research/icc/.local/ICC-P001-A2/checks.jsonl` (3 records: init, initial, stale), `observations.json`, `configuration.json`, `question.txt`, `mutation.json`.

## 5. Failures and corrective action

- **A1 recorder failure:** `init` exited 1 with `TypeError: Object of type function is not JSON serializable` at `pilot.py:48` (also lines 24 and 69). The `now` function object was serialized instead of `now()`. The recorder created a fixture but never wrote `configuration.json`, `question.txt` or `checks.jsonl`; no experimental stage ran.
- **Integrity impact:** diagnosing the crash required reading `pilot.py`, which compromised the blind condition. A1 was therefore not resumed and is excluded from future trials.
- **Corrective action:** MAINT-001 fixed the three serialization sites, audited serialization/subprocess/exit-code/overwrite paths, added `MAINTENANCE.md`, and archived a sanitized, answer-free A1 record.
- **Preservation:** A1 remains under `workflow/v2/archive/ICC-P001-A1/` and locally under `.local/`; failure counters were preserved, not reset.

## 6. Owner-reported integrity events (not verified)

Recorded at owner request as **OWNER_REPORTED**, additive only, with unknown specifics marked UNAVAILABLE:

- **PARAMETER_ESCALATION_LOOP** — a previous session reportedly repeated answer-parameter escalation instead of concluding from evidence. Session, sequence, counts and timing were not captured.
- **HUMAN_INTERVENTION** — a human reportedly intervened to stop that loop. Specifics and timing were not captured.

These entries are **process/integrity evidence, not experimental results**. They do not change the two VERIFIED stage outcomes and must not be cited as measured data. Raw local record: `research/icc/.local/ICC-P001-A2/events.jsonl`. This is exactly the kind of behavior the next package must detect (repeated guessing / tool-call loops) rather than reward; see the comparative package pre-registration.

## 7. Limitations

- Single-session pilot; one environment (OpenCode) plus one failed host attempt (OpenHands).
- No independent human verification; the deterministic checker is machine evidence, not human review.
- The checker validates exact outputs and Git freshness, not semantic comprehension.
- Agent-reported reads and navigation decisions are not independent observation.
- Small three-node fixture; only one controlled mutation; no cross-module dependency graph.
- No token, cache, wall-time or context metrics were claimed; unavailable telemetry is marked UNAVAILABLE.
- A failed recorder/checker operation is a workflow failure, not an experimental outcome.

## 8. Scope and authority integrity

- Changed paths were confined to `research/icc/*` and `workflow/v2/*`; no production ICC, directives or `main` changes.
- The fixture was disposable and nested; the outer repository was not mutated by the experiment.
- Publication was local only except the owner-authorized maintenance/non-force commits on the study branch.

## 9. Evidence index

- `research/icc/pilot.py` — instrument
- `research/icc/MAINTENANCE.md` — corrective maintenance and smoke tests
- `workflow/v2/archive/ICC-P001-A1/` — sanitized failed-attempt record
- `research/icc/.local/ICC-P001-A2/` — A2 evidence (gitignored)
- `workflow/v2/archive/ICC-RESEARCH-PILOT-001/` — archived package state and summary
- `research/icc/comparative/` — next comparative package

## 10. Disposition and next step

The pilot is closed and archived without deleting historical evidence. The next package (`ICC-RESEARCH-COMPARATIVE-002`) prepares a larger, harness- and model-independent A/B/C comparative study with pre-registered acceptance and metrics. No comparative effectiveness is claimed before testing.
