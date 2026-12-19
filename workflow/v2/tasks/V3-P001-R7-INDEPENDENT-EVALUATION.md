# V3-P001-R7-INDEPENDENT-EVALUATION

**Package:** V3-P001  
**Phase:** R7 (Selective context and ICC intelligence)  
**Slice:** R7.6 — Independent evaluation of correctness, total cost and recovery  
**Status:** PROMOTED  
**Attempt:** 1  

## Objective

Independently evaluate the correctness, total resource cost and recovery behavior of the R7 selective context management implementation before adoption. Use existing planning references (ICC-SEMANTIC-QUERY-ENGINE.md and ICC-INTERNAL-COST-PROFILING.md) as design/measurement references. Validate instrumentation and deterministic fixtures first, then propose a separately authorized matched comparison of full logical reconstruction with normal cache behavior, incremental logical reconciliation, and reconciliation with cache-aware placement.

## Scope

### In scope
- Validate instrumentation and deterministic fixtures for R7 components
- Evaluate correctness of working-set management, delta computation, placement evaluation, and corrected query engine
- Measure total resource cost: retrieval, assembly, reconciliation overhead, prefill/decode where available
- Evaluate recovery behavior: interrupted reconciliation, changed snapshots, crash/replay
- Distinguish cold/warm runs and placement effects from delta effects
- Record actual serialized input, cached/newly evaluated tokens where available
- Document CPU/GPU/RAM/VRAM, elapsed task time, correctness, retries and energy where measured
- Explicit UNKNOWN/NOT_RUN for missing evidence
- Propose separately authorized matched comparison (not execute it)
- Preserve correctness and safety gates
- Retain more economical validated strategy or fallback if incremental processing is not beneficial

### Out of scope
- Executing live model trials or production deployment
- Custom engine changes or KV-cache mutation
- Self-certification of readiness or adoption
- Changing existing budget thresholds or safety limits
- Main/PR/merge/force operations
- Expanding authority beyond R7 evaluation

## Acceptance criteria

1. **Instrumentation validation completed**:
   - Working-set management instrumentation verified
   - Delta computation instrumentation verified
   - Placement evaluation instrumentation verified
   - Corrected query engine instrumentation verified
   - All instrumentation produces deterministic, reproducible results

2. **Correctness evaluation completed** with evidence:
   - Working-set contract (R7.2) correctness verified
   - Delta computation (R7.3) correctness verified
   - Placement evaluation (R7.4) correctness verified
   - Harness request-composition (R7.5) correctness verified
   - Corrected query engine (R7.1) correctness verified
   - Edge cases and error conditions tested

3. **Total cost measurement completed** where measurable:
   - Retrieval cost measured (tokens, time)
   - Assembly cost measured (tokens, time)
   - Reconciliation overhead measured (tokens, time)
   - Prefill/decode cost measured where available
   - CPU/GPU/RAM/VRAM usage recorded where measurable
   - Elapsed task time recorded
   - Explicit UNKNOWN for unmeasurable costs

4. **Recovery behavior evaluation completed**:
   - Interrupted reconciliation tested
   - Changed snapshot handling tested
   - Crash/replay scenarios tested
   - Idempotent replay verified
   - Recovery provenance tracked

5. **Matched comparison proposal documented** (not executed):
   - Full logical reconstruction with normal cache behavior
   - Incremental logical reconciliation
   - Reconciliation with cache-aware placement
   - Comparable inputs, tasks, acceptance criteria
   - Model/harness/configuration held constant
   - Cache conditions and resource limits specified
   - Cold/warm runs distinguished
   - Placement effects separated from delta effects

6. **Documentation complete**:
   - Findings recorded with evidence
   - Limitations and unknowns explicitly stated
   - Recommendations for adoption or fallback
   - Separate authorization required for matched comparison execution

## Dependencies

- R7.1 selective retrieval foundations (CP111) — COMPLETE
- R7.2 working-set contract (CP101) — COMPLETE
- R7.3 delta computation (CP104/CP107) — COMPLETE
- R7.4 placement evaluation (CP110) — COMPLETE
- R7.5 harness request-composition (CP109) — COMPLETE
- planning/ICC-SEMANTIC-QUERY-ENGINE.md (design reference)
- planning/ICC-INTERNAL-COST-PROFILING.md (measurement reference)

## Required tests

1. `TestInstrumentationValidation` — verify all R7 components produce deterministic instrumentation
2. `TestCorrectnessEvaluation` — verify correctness of all R7 slices
3. `TestTotalCostMeasurement` — measure and record resource costs where measurable
4. `TestRecoveryBehavior` — test interrupted reconciliation, changed snapshots, crash/replay
5. `TestMatchedComparisonProposal` — document proposal for separately authorized comparison
6. `TestEdgeCases` — empty working sets, all mandatory, budget exceeded, invalid entries

## Authority

CP59 owner clarification: autonomous execution covers the approved runtime-first roadmap. Implementer authorized to analyze remaining in-scope defects, progressively elaborate, size, promote and execute successive independently testable microtasks, run deterministic tests, and publish coherent non-force checkpoints on v3-preparation.

## Safety boundaries

- No live model trials or production deployment
- No custom engine changes or KV-cache mutation
- No threshold relaxation or safety limit changes
- No self-certification of readiness or adoption
- Preserve independent role/readiness gates
- No main/PR/merge/force operations
- Matched comparison requires separate authorization (not executed here)
- Unknown/NOT_RUN evidence remains explicit

## Expected outcome

Evidence-based independent evaluation of R7 selective context management with validated correctness, measured total cost where available, verified recovery behavior, and a documented proposal for separately authorized matched comparison. This evaluation informs adoption decisions but does not authorize them. If incremental processing is not beneficial, retain more economical validated strategy or fallback.