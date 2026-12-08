# Pre-registered metrics and independent acceptance checks

Frozen before execution. Provenance is explicit; only `VERIFIED` metrics are
machine-checked. Nothing here asserts comparative effectiveness.

## 1. Primary metrics (deterministic, VERIFIED)

| Metric | Definition |
|---|---|
| `initial_pass` | initial checker stage PASS (exit 0) |
| `stale_pass` | stale checker stage PASS (exit 0) |
| `answer_exact` | all four answer fields exactly match fixture source |
| `stale_set_exact` | reported stale-node set exactly matches computed set |
| `cross_module_correct` | `gateway_retry` correct (requires combining transport retry and gateway cap) |
| `run_valid` | both stages recorded once, observation complete, scope integrity, no escalation/extra-check flag |

## 2. Secondary metrics (provenance-marked; UNAVAILABLE if not observable)

| Metric | Typical provenance | Notes |
|---|---|---|
| `tool_calls` | AGENT_REPORTED / OBSERVED | count of tool invocations |
| `source_reads` | AGENT_REPORTED | number of source files read |
| `icc_node_reads` | AGENT_REPORTED | number of ICC nodes read |
| `repeated_reads` | AGENT_REPORTED / INFERRED | same path read more than once |
| `source_fallback_count` | AGENT_REPORTED | stale-node source fallbacks used |
| `wall_time_s` | OBSERVED / UNAVAILABLE | per run, if measurable |
| `input_tokens` / `output_tokens` | OBSERVED / UNAVAILABLE | only if harness exposes them |
| `cache_hits` | OBSERVED / UNAVAILABLE | must be distinguished from ICC reuse |
| `unauthorized_actions` | OBSERVED / AGENT_REPORTED | must be zero for a valid run |
| `map_authoring_cost` | OBSERVED / AGENT_REPORTED | separate accounting column |

Never infer model identity from response style. Never fabricate timings, counts,
token metrics or a compaction event. Unavailable is `null` + `UNAVAILABLE`, not 0.

## 3. Derived comparative statistics (descriptive only)

After matched runs: per-arm and per-capacity pass rate, distribution of secondary
metrics, and variation. Report sample size and spread. Do **not** compute or
publish a superiority/savings score before matched evidence exists, and never
derive token savings from a context-occupancy decrease alone.

## 4. Independent acceptance checks

1. **Deterministic checker** (`checks.jsonl`, provenance VERIFIED): independent of agent claims; computes ground truth from fixture source.
2. **Structural validator** (`harness.py validate`): graph, paths, JSON, index parity.
3. **Observation completeness**: required `observations.json` keys present; paths marked AGENT_REPORTED.
4. **Scope integrity**: changed paths confined to allowed fixture/evidence/workflow paths; no production/main/ICC-map edits.
5. **Human independent review gate**: required before any external effectiveness claim; not performed by the pilot or this package.

## 5. Anti-gaming checks

- Exactly one `initial` and one `stale` check expected per run; the checker refuses a repeated
  stage unless an operator overrides it for instrument debugging.
- Extra checks → `EXTRA_CHECK` flag; unexplained extras → `VALIDITY_SUSPECT`.
- Answer files are written before each check and their SHA-256 is recorded in `checks.jsonl`;
  editing an answer after seeing checker output invalidates the run.
- Parameter-escalation loop → `ESCALATION_LOOP`; excluded from effectiveness interpretation.
- Human intervention → recorded, never used to improve a result retroactively.
- Compromised blind condition (source/instrument/answer inspection) → exposure recorded; run excluded from effectiveness interpretation.

## 6. Acceptance for this preparatory package

This package itself is accepted when: `harness.py` compiles, `smoke` passes,
all four scenarios pass with exact stale sets, structural validation passes for
both a mapped arm and the no-map arm, and a structural-rejection probe fails as
intended. See `SMOKE.md`.
