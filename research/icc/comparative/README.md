# ICC comparative study package (ICC-RESEARCH-COMPARATIVE-002)

- Status: **prepared, smoke-validated, execution amended by `AMENDMENT-001.md`**. This package defines and validates the instrument and pre-registers the study. No comparative result is claimed. 0/36 core runs are eligible for comparative interpretation after the exposure audit.
- Branch: proposal/icc-validation-and-utilization
- Predecessor: ICC-RESEARCH-PILOT-001 (closed; see `research/icc/REPORT-PILOT-001.md`)
- Owner authority: 2026-12-08 bounded authorization to prepare, smoke-validate and publish this package; 2026-12-08 exposure-remediation authorization (`AMENDMENT-001.md`).

## Purpose

Compare three navigation conditions for the same deterministic multi-subsystem task, and optionally stratify by context capacity:

| Arm | Condition |
|---|---|
| A | Conventional repository navigation, no ICC map |
| B | ICC map available, ordinary retrieval (no BSW selective protocol) |
| C | ICC map with BLACK SHEEP WALL selective navigation |

This is a matched, agent- and model-independent design. It does **not** claim that ICC is faster, cheaper or more accurate. It measures what the deterministic checker can verify and reports the rest as provenance-marked observations.

## Host and model independence

The instrument is `harness.py`: Python 3 standard library + Git only. It has no network, model, harness, SDK, inference or external-service dependency. Arms are *conditions*, not implementations. Any coding agent or human can execute a run by following `PARTICIPANT.md`; the checker computes ground truth from fixture source and is independent of agent self-report.

## Roles and read boundary

- **Participant** works only in `<run>/participant/`: `RUN.md`, `ARM.md`, `configuration.json`, `question.txt`, `PARTICIPANT.md` and arm-permitted fixture/ICC evidence. It writes `answer-initial.json` and `answer-stale.json` **before** any check, then `observations.json`.
- **Operator** owns `harness.py`, `operator/`, `checks.jsonl`, `mutation.json` and expected answers. Expected stale sets are operator-only in `operator/EXPECTED.md`.
- `AMENDMENT-001.md` records the exposure defect, the eligibility criteria and why the first two runs are excluded from `n`.

## Layout

| File | Role |
|---|---|
| `harness.py` | operator instrument: prepare / mutate / check / submission / seal / bundle / verify-bundle / isolation / export-packet / transfer / transfers / runner-probe / run-participant / run-agent / run-agent-isolated / sandbox-probe / validate / summary / smoke |
| `PARTICIPANT.md` | participant-facing rules and answer format |
| `DESIGN.md` | fixture design overview; contains no expected answers |
| `PROTOCOL.md` | matched design, orchestration, blind discipline, anti-gaming |
| `METRICS.md` | pre-registered metrics and independent acceptance checks |
| `PREREGISTRATION.md` | frozen study matrix, hypotheses, thresholds, stopping rules |
| `AMENDMENT-001.md` | exposure remediation amendment |
| `SMOKE.md` | disposable instrument smoke-test record (actual results) |
| `test_evidence_integrity.py` | synthetic probes for the evidence-integrity and separation gates |
| `test_workflow_replay.py` | automated end-to-end replay of the participant-facing workflow |
| `test_runner.py` | synthetic probes for the provider-agnostic inference runner (stub endpoint) |
| `operator/` | operator-only expected answers and runbook |

## Quick start (one run per fresh session)

```bash
# Operator prepares one disposable run (prints the run directory)
python3 research/icc/comparative/harness.py prepare ICC-COMPARATIVE-002 \
    --arm C --capacity reference --repeat 1 --scenario relevant --run-id comp-...

# Participant works in <run>/participant and follows PARTICIPANT.md, writing
# answer-initial.json and answer-stale.json before any check.

# Operator checks each stage exactly once from the answer files:
python3 research/icc/comparative/harness.py check <run> --stage initial \
    --answer <run>/participant/answer-initial.json
python3 research/icc/comparative/harness.py mutate <run> --scenario relevant
python3 research/icc/comparative/harness.py check <run> --stage stale \
    --answer <run>/participant/answer-stale.json
python3 research/icc/comparative/harness.py validate <run>
```

Aggregate a study: `python3 research/icc/comparative/harness.py summary <study-dir>`.
Instrument self-test: `python3 research/icc/comparative/harness.py smoke`.
Operator runbook: `operator/README.md`.

## Evidence

Raw runs live under gitignored `research/icc/.local/comparative/<study>/<run>/`.
`checks.jsonl` is deterministic **VERIFIED** evidence; `observations.json` is the
agent's **AGENT_REPORTED** record. Sanitize before any tracked summary. Never
record credentials, prompts, raw source or full command output.

## Non-claims and boundaries

- No benchmark, token-savings, causal or superiority claim before execution.
- A failed experimental outcome is valid evidence; never edit a fixture or answer to force PASS.
- The deterministic checker is machine evidence, not independent human review.
- One run per fresh isolated session; an external human/orchestrator starts each session.
- Do not modify `main`, production CWAL directives or actual ICC maps.
