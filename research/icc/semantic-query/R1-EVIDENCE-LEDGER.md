# R1.1 — Evidence ledger: reported pilot observations

Task: ICC-SQ-R1.1
Package: ICC-SEMANTIC-QUERY-RESEARCH-001
Date: 2026-12-09
Provenance legend: OBSERVED (independent capture), VERIFIED (deterministic checker), AGENT_REPORTED, OWNER_REPORTED, INFERRED, UNAVAILABLE

## Purpose

Catalog observations that motivate the semantic query research, classify their provenance, and distinguish available raw evidence from missing or unavailable evidence. This ledger is a prerequisite for R1.2 fixture design and R1.3 measurement harness scoping.

## Source A — Telegraf Toolkit ICC maintenance pilot (roadmap motivation)

These observations originate from a real-development pilot on the Telegraf Toolkit repository, referenced in the roadmap's "Motivation and evidence" section. They are operator-supplied context for why deterministic CPU operations and on-demand representation are worth researching. They are **not** independently reproduced or audited by this package.

| # | Observation | Provenance | Raw evidence available | Missing / unavailable | Reproducible here? |
|---|---|---|---|---|---|
| A1 | UPDATE completed in 8m22s (502s) at 22.9 tok/s, two Markdown files updated | AGENT_REPORTED (BigMoe self-reported timing and throughput) | None captured in this repository | No wall-time log, no token counter output, no per-file diff, no isolated composition cost | No — different repository, different session, no instrumented harness |
| A2 | Screenshot during execution showed 38,482 context tokens (19%) | OWNER_REPORTED (screenshot observed by operator) | Screenshot not preserved in this repository | Not a peak or final measurement; no context-size sweep; no cache-hit data | No — screenshot not available, single point-in-time observation |
| A3 | Subsequent invocation repeatedly inspected dirty ICC, source existence and same repository facts without resolving maintenance | OWNER_REPORTED (operator observed repeated inspection pattern) | None captured | No tool-call trace, no repetition count, no elapsed time for the second run, no isolated composition cost | No — second run is not a valid REUSE benchmark per roadmap |
| A4 | Reported legacy map had INDEX.md and context/project.md, with no manifest or recursive migration demonstrated | OWNER_REPORTED (operator inspected legacy map structure) | Legacy map files not preserved in this repository | No manifest file, no recursive migration evidence, no structural validation output | No — legacy map from different repository, not available here |
| A5 | ICC changes remained uncommitted | OWNER_REPORTED (operator observed git status) | None captured | No git log, no diff, no commit history for the pilot session | No — different repository state |

**Summary for Source A:** All five observations are operator- or agent-reported. No raw evidence (logs, traces, screenshots, diffs, token counters) is preserved in this repository. The roadmap explicitly states these are not independently reproduced or audited. They motivate the research but cannot serve as baseline measurements. R1.2 fixtures must synthesize equivalent conditions rather than attempt to reproduce these specific observations.

## Source B — ICC research pilot (ICC-RESEARCH-PILOT-001)

These observations come from the closed instrumented pilot documented in `research/icc/REPORT-PILOT-001.md`. They are directly relevant as a verified baseline for mechanical ICC operations.

| # | Observation | Provenance | Raw evidence available | Missing / unavailable | Reproducible here? |
|---|---|---|---|---|---|
| B1 | Initial blind lookup: PASS, exit 0, provenance VERIFIED | VERIFIED (deterministic checker) | `research/icc/.local/ICC-P001-A2/checks.jsonl` (gitignored) | Exact fixture answer values intentionally omitted from tracked report; remain in gitignored evidence | Yes — pilot.py is available; fixture is disposable and reconstructable |
| B2 | Stale stage: PASS, exit 0, provenance VERIFIED; transport node STALE with source fallback, storage node reused as CURRENT | VERIFIED (deterministic checker) | Same checks.jsonl | Same omission of exact values | Yes — same instrument, same fixture structure |
| B3 | A1 recorder failure: TypeError at pilot.py:48 (function object serialized instead of called) | OBSERVED (crash output preserved in archive) | `workflow/v2/archive/ICC-P001-A1/` | No experimental stages ran; blind condition compromised by debugging | N/A — workflow failure, not experimental outcome |
| B4 | Owner-reported integrity events: PARAMETER_ESCALATION_LOOP and HUMAN_INTERVENTION | OWNER_REPORTED | `research/icc/.local/ICC-P001-A2/events.jsonl` (gitignored) | Session, sequence, counts and timing not captured | No — process/integrity evidence, not experimental results |
| B5 | No token, cache, wall-time or context metrics were claimed | UNAVAILABLE (explicitly marked in report) | None | All telemetry categories unavailable for the pilot | N/A — absence is documented, not missing data |

**Summary for Source B:** The ICC research pilot provides verified mechanical baseline results (B1, B2) through a deterministic checker. These are reproducible from clean checkout using `pilot.py`. However, the pilot explicitly claims no token, cache, wall-time or context metrics (B5). The integrity events (B4) are process evidence, not experimental data. R1.3 measurement harness must extend beyond what the pilot instrumented.

## Gap analysis for R1.2–R1.4

| Gap | Impact on next microtasks | Resolution path |
|---|---|---|
| No wall-time or token telemetry from any source | R1.3 cannot use pilot data as cost baseline; must instrument fresh measurements | R1.3 harness must capture wall time, tokenizer counts and inference calls separately |
| No legacy map available for migration testing | R1.2 cannot test against real legacy structure | R1.2 must synthesize disposable legacy fixtures (INDEX.md + context/project.md pattern) with expected outcomes documented before tests |
| No dirty-overlay or stale-dependency fixtures from real use | R1.2 fixture coverage is unvalidated against real conditions | R1.2 constructs synthetic fixtures for dirty overlay, stale dependencies, cycles and missing sources per roadmap SQ-R2 scope |
| No isolated composition cost measurement | Cannot separate composition from inference cost | R1.3 must instrument source inspection, inference, composition and verification as separate measured phases |
| Second-run REUSE benchmark invalid (roadmap A3) | No valid baseline for incremental update cost | R1.2/R1.3 must construct fresh REUSE and UPDATE fixtures with controlled inputs |

## Disposition

- Source A observations are **context only**. They motivate the research but provide no measurable baseline. Do not cite as evidence of token savings, causal benefit or semantic comprehension.
- Source B verified results (B1, B2) are **reproducible mechanical baseline** for fixture-based testing. They validate that deterministic checking works but do not measure cost, effectiveness or representation quality.
- All gaps above must be addressed by R1.2 (synthetic fixtures) and R1.3 (measurement harness) before any cost or effectiveness claims.
- No fabricated pilot reproduction or inference measurements. Synthetic reproduction is not a live LLM loop reproduction.