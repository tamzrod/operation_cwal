# Pre-registration (ICC-COMPARATIVE-002)

- Date frozen: 2026-12-08
- Branch: proposal/icc-validation-and-utilization
- Status: PRE-REGISTERED for future execution; not executed.
- Instrument: `harness.py` at the published study-package commit.
- Predecessor evidence: `research/icc/REPORT-PILOT-001.md` (single pilot; not a benchmark).

## 1. Research questions (descriptive, no directional claim)

RQ1. Under matched conditions, do arms A, B and C differ in deterministic task
acceptance (`initial_pass`, `stale_pass`, `stale_set_exact`, `cross_module_correct`)?

RQ2. Do they differ in reported navigation cost (source reads, ICC node reads,
tool calls, repeated reads, wall time), where observable?

RQ3. Does an optional context-capacity stratum (32K, 20K vs reference) change
results within an arm?

These are questions, not hypotheses of superiority. No comparative claim is
made before matched execution and reporting.

## 2. Design matrix (core, reference capacity)

- Arms: A, B, C.
- Scenarios per run: each run performs `initial` then exactly one of
  `relevant`, `cross`, `unrelated`, `untracked`.
- Repeats: 3 per (arm × scenario) cell.
- Cells: 3 arms × 4 scenarios = 12; runs: 12 × 3 repeats = **36 core runs**.
- Order: randomized within each repeat block; record the realized order.

## 3. Optional capacity strata

- Capacities: `32k`, `20k` in addition to `reference`.
- Planned as 2 × 36 = 72 additional runs, executed only if resources permit.
- Reported as separate strata; never pooled with `reference` to inflate n.
- Capacity is declared and recorded, not inferred or enforced by the instrument.

## 4. Sample size and variation

Minimum n = 3 per cell for the core block. Report per-cell pass counts, variation
and limitations. Do not publish an effectiveness claim on n < 3 or unmatched cells.

## 5. Primary acceptance (per run)

A run is accepted when both checker stages are recorded once, `stale_set_exact`
and `answer_exact` hold, `observations.json` is complete, scope integrity holds,
and no escalation/extra-check/compromise flag applies. A failed checker result is
valid evidence and is reported as FAIL, not retried to PASS.

## 6. Stopping rules (per run and per session)

- One bounded attempt; one initial + one stale check; stop.
- Stop BLOCKED on missing Python 3/Git, authority/scope conflict, context
  exhaustion, required fresh-session boundary, or real external blocker.
- One run per fresh isolated session; an external orchestrator starts each.
- No queued arm/scenario in the same session.

## 7. Costs and confounders (recorded separately)

Map authoring/maintenance cost, model/harness identity, quantization, sampling,
cache policy, host differences. Differences in model/harness are confounders, not
ICC effects. Compare hosts only as separate matched blocks.

## 8. Amendments

The pre-registration is frozen. Any amendment is recorded here with date and
rationale **before** the affected run; results filed under an earlier version are
reported against that version. No post-hoc metric changes.

- **2026-12-08 — AMENDMENT-001 (exposure remediation).** Expected stale sets were reachable
  during ordinary orientation and the participant ran the checker directly. The amendment adds
  a participant packet, answer-first files, an operator-only expected-answer document and a
  one-check guard. Matrix (36 core runs), scoring, stale-set semantics and fixture behavior are
  unchanged. Under criteria E1–E5 neither completed run is eligible for comparative
  interpretation, so the core block restarts at 0/36. The next two fresh sessions run the clean
  replacements for B/relevant/1 then A/unrelated/1; the remaining 34 cells are then randomized.
  Effective before the next `prepare`. Full record:
  `research/icc/comparative/AMENDMENT-001.md`.
