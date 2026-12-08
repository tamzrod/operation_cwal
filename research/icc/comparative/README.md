# ICC comparative study package (ICC-RESEARCH-COMPARATIVE-002)

- Status: **prepared, not executed**. This package defines and validates the instrument and pre-registers the study. No comparative result is claimed.
- Branch: proposal/icc-validation-and-utilization
- Predecessor: ICC-RESEARCH-PILOT-001 (closed; see `research/icc/REPORT-PILOT-001.md`)
- Owner authority: 2026-12-08 bounded authorization to prepare, smoke-validate and publish this package.

## Purpose

Compare three navigation conditions for the same deterministic multi-subsystem task, and optionally stratify by context capacity:

| Arm | Condition |
|---|---|
| A | Conventional repository navigation, no ICC map |
| B | ICC map available, ordinary retrieval (no BSW selective protocol) |
| C | ICC map with BLACK SHEEP WALL selective navigation |

This is a matched, agent- and model-independent design. It does **not** claim that ICC is faster, cheaper or more accurate. It measures what the deterministic checker can verify and reports the rest as provenance-marked observations.

## Host and model independence

The instrument is `harness.py`: Python 3 standard library + Git only. It has no network, model, harness, SDK, inference or external-service dependency. Arms are *conditions*, not implementations. Any coding agent or human can execute a run by following `RUN.md`; the checker computes ground truth from fixture source and is independent of agent self-report.

## Layout

| File | Role |
|---|---|
| `harness.py` | instrument: prepare / mutate / check / validate / summary / smoke |
| `DESIGN.md` | fixture, dependency graph, controlled stale scenarios, scaling |
| `PROTOCOL.md` | matched design, orchestration, blind discipline, anti-gaming |
| `METRICS.md` | pre-registered metrics and independent acceptance checks |
| `PREREGISTRATION.md` | frozen study matrix, hypotheses, thresholds, stopping rules |
| `SMOKE.md` | disposable instrument smoke-test record (actual results) |

## Quick start (one run per fresh session)

```bash
# prepare one disposable run (prints its absolute path)
python3 research/icc/comparative/harness.py prepare ICC-COMPARATIVE-002 \
    --arm C --capacity reference --repeat 1 --scenario relevant --run-id comp-... 

# follow <run>/RUN.md and <run>/ARM.md, then:
python3 research/icc/comparative/harness.py check <run> --stage initial \
    --retry N --timeout N --ttl N --gateway-retry N --stale-nodes ""
python3 research/icc/comparative/harness.py mutate <run> --scenario relevant
python3 research/icc/comparative/harness.py check <run> --stage stale \
    --retry N --timeout N --ttl N --gateway-retry N --stale-nodes id1,id2
python3 research/icc/comparative/harness.py validate <run>
```

Aggregate a study: `python3 research/icc/comparative/harness.py summary <study-dir>`.
Instrument self-test: `python3 research/icc/comparative/harness.py smoke`.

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
