# R1 — Baseline and reproducibility: evidence report

Task: ICC-SQ-R1
Package: ICC-SEMANTIC-QUERY-RESEARCH-001
Date: 2026-12-09
Branch: research/icc-semantic-query-engine
Revision: 0ebd37e (checkpoint 56)

## Objective

Establish reproducible mechanical maintenance baseline before implementation. Capture bounded pilot evidence and disposable fixtures; reproduce legacy migration, no-change, changed-source and dirty-overlay cases; instrument source inspection, inference, composition, verification separately. Report missing evidence.

## Environment

- Host: Linux
- Python: 3.14 (system)
- Git: available (version not captured; standard system git)
- No external dependencies, no network, no model, no GPU
- All fixtures disposable under `research/icc/semantic-query/.local/` (gitignored)

## Commands executed

```bash
# R1.2: Construct and verify fixtures
python3 research/icc/semantic-query/fixtures.py run-all <run-id>

# R1.3: Measure mechanical phases
python3 research/icc/semantic-query/harness.py measure <run-id>

# R1.3: Print measurement report
python3 research/icc/semantic-query/harness.py report <run-id>
```

## R1.1 — Evidence ledger

**Deliverable:** `research/icc/semantic-query/R1-EVIDENCE-LEDGER.md`

Cataloged 10 observations from two sources:
- Source A (Telegraf Toolkit pilot): 5 operator/agent-reported observations, all with missing raw evidence. Context only, not measurable baseline.
- Source B (ICC research pilot ICC-RESEARCH-PILOT-001): 2 VERIFIED reproducible mechanical results, 3 unavailable/missing categories.

Gap analysis identified: missing wall-time telemetry, no legacy map available, no dirty-overlay fixtures, no isolated composition cost, invalid second-run REUSE benchmark.

## R1.2 — Synthetic fixtures

**Deliverables:**
- `research/icc/semantic-query/R1-FIXTURE-SPEC.md` — expected outcomes documented before tests
- `research/icc/semantic-query/fixtures.py` — construction and verification script

**Fixture catalog (8 conditions):**

| ID | Condition | Structural validation | Freshness result | Pass |
|---|---|---|---|---|
| F1 | Valid current map (baseline) | PASS | root=CURRENT, alpha-node=CURRENT, beta-node=CURRENT | PASS |
| F2 | Stale dependency (source changed) | PASS | root=CURRENT, alpha-node=STALE, beta-node=CURRENT | PASS |
| F3 | Dirty overlay (untracked files) | PASS | root=CURRENT, alpha-node=CURRENT, beta-node=CURRENT | PASS |
| F4 | Legacy map (no manifest) | FAIL (expected: legacy detected) | N/A | PASS |
| F5 | Cyclic tree (invalid structure) | FAIL (expected: cycle detected) | N/A | PASS |
| F6 | Missing source file | FAIL (expected: source missing) | root=CURRENT, alpha-node=STALE, beta-node=CURRENT | PASS |
| F7 | Unrelated dirty files | PASS | root=CURRENT, alpha-node=CURRENT, beta-node=CURRENT | PASS |
| F8 | Combined stale + dirty overlay | PASS | root=CURRENT, alpha-node=STALE, beta-node=CURRENT | PASS |

**Result:** 8/8 fixtures pass with VERIFIED provenance. Expected outcomes documented before tests per acceptance criteria.

## R1.3 — Measurement harness

**Deliverable:** `research/icc/semantic-query/harness.py`

**Measured phases (separated):**
1. **source_inspection**: file reads, git diff, ls-files, existence checks
2. **composition**: manifest parsing, node selection, context assembly
3. **verification**: structural validation, cycle detection, index parity, freshness checks
4. **inference**: UNAVAILABLE (no LLM, model API or token counter in this context)

**Measurement results (run R1.3-TEST-002):**

| Fixture | Total time (ms) | Operations | Phases measured | Phases unavailable |
|---|---|---|---|---|
| F1 | 30.455 | 58 | 3 | 1 |
| F2 | 32.395 | 58 | 3 | 1 |
| F3 | 29.382 | 58 | 3 | 1 |
| F4 | 0.097 | 1 | 1 | 1 |
| F5 | 32.340 | 64 | 3 | 1 |
| F6 | 31.830 | 61 | 3 | 1 |
| F7 | 29.876 | 58 | 3 | 1 |
| F8 | 31.049 | 58 | 3 | 1 |
| **Total** | **217.424** | **416** | — | — |

**Representative breakdown (F1):**

| Phase | Duration (ms) | Operations | Bytes read | Bytes written |
|---|---|---|---|---|
| source_inspection | 15.256 | 9 | 1,076 | 0 |
| composition | 0.289 | 7 | 872 | 196 |
| verification | 14.910 | 42 | 1,172 | 0 |
| inference | UNAVAILABLE | — | — | — |

**Key observations:**
- Source inspection and verification dominate mechanical cost (~50% each for valid fixtures)
- Composition is negligible (<1ms) for small fixtures
- F4 (legacy) has minimal cost because verification detects missing manifest immediately
- Inference cost is UNAVAILABLE, not zero; cannot be measured in this context
- All measurements are single-run; no warm/cold cache distinction; no repetitions

## R1.4 — Evidence and limitations

### What was established

1. **Reproducible fixtures**: 8 synthetic conditions covering valid, stale, dirty, legacy, cyclic, missing-source, unrelated-dirty and combined cases. All reproducible from clean checkout using `fixtures.py`.
2. **Expected outcomes documented before tests**: Per acceptance criteria, `R1-FIXTURE-SPEC.md` specifies expected results for each fixture before any test runs.
3. **Mechanical cost baseline**: Source inspection, composition and verification measured separately. Inference marked UNAVAILABLE.
4. **Structural validation works**: Cycle detection, missing source detection, legacy pattern detection, index parity all function as specified.
5. **Freshness detection works**: Stale dependencies correctly identified; unrelated changes do not cause false positives.

### What was NOT established (limitations)

1. **No semantic truth verification**: Structural validity ≠ semantic correctness. The checker validates exact outputs and Git freshness, not comprehension.
2. **No inference measurement**: No LLM, token counter or inference runtime available. Inference cost is UNAVAILABLE, not zero. Cannot claim token savings or causal benefit.
3. **No real-world complexity**: Small three-node fixtures; single controlled mutation per case; no deep histories, merge conflicts, large graphs or cross-module dependencies.
4. **No warm/cold cache distinction**: Single-run measurements; no repetition; no cache state control.
5. **No context-size sweep**: Fixed small fixtures; no variation in context capacity or workload complexity.
6. **No independent human verification**: Deterministic checker is machine evidence, not human review.
7. **Synthetic ≠ live reproduction**: Fixtures test mechanical conditions, not live LLM loop behavior. No agent navigation decisions, tool-call patterns or reasoning effectiveness measured.
8. **No token/cache/wall-time from pilot**: Source A observations have no raw evidence; Source B pilot explicitly claims no telemetry.
9. **Path existence ≠ semantic truth**: File existence checks validate structure, not meaning.

### What remains for R2–R6

- **R2 (validator)**: Extend structural validation to full V2 manifest/tree/connectors/index parity with comprehensive tests.
- **R3 (maintenance planner)**: CPU computes affected nodes, dependency deltas and finite maintenance worklist; no repeated equivalent checks without changed inputs.
- **R4 (query engine)**: Read-only semantic query with explicit selectors, bounded traversal, deterministic ordering.
- **R5 (renderer)**: On-demand representation in multiple formats with constraint preservation.
- **R6 (profiling)**: Full internal cost profiling with context-size sweep, cold/warm repetitions, raw evidence and distributions.

## Disposition

R1 acceptance criteria met:
- ✅ Fixtures reproducible from clean checkout
- ✅ Expected outcomes documented before tests
- ✅ Actual results and timings recorded with commands, revision and environment
- ✅ No fabricated pilot reproduction or inference measurements
- ✅ No claim that path existence proves semantic truth
- ✅ Unavailable live evidence recorded as UNAVAILABLE
- ✅ Synthetic reproduction distinguished from live LLM loop reproduction

**R1 is complete.** Next: elaborate R2 under recorded scope. Independent review and live representation experiments remain separate gates.