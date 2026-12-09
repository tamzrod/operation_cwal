# ICC-SQ-R6 — Internal cost profiling
Role: implementer
Objective and package scope reference: ICC-SEMANTIC-QUERY-RESEARCH-001, roadmap SQ-R6. Measure CPU query/validation/render overhead, actual tokenizer counts, inference calls, prefill/decode, cache, RAM/VRAM, wall time, correctness and retries. Follow existing internal profiling plan; cold/warm repetitions, context-size sweep where supported, raw evidence and distributions.
Allowed paths / prohibited actions: research/icc/semantic-query/ and workflow/v2 records only. No target repository mutation. No production directives, ICC map changes or main branch edits. No LLM, inference API, embeddings, GPU or external service for profiling execution (profiling measures mechanical operations only; inference telemetry remains UNAVAILABLE). No automatic application edits or commit/push beyond authorized checkpoints.
Dependencies / required source entry points: R1 fixtures (research/icc/semantic-query/fixtures.py), R2 validator (research/icc/semantic-query/validator.py), R3 planner (research/icc/semantic-query/planner.py), R4 query engine (research/icc/semantic-query/query.py), R5 renderer (research/icc/semantic-query/renderer.py). Internal cost profiling plan (planning/ICC-INTERNAL-COST-PROFILING.md) as guidance.
Acceptance criteria / verification commands / evidence:
- Profiling harness measures wall time for each operation (query, validation, rendering, maintenance planning) separately.
- Records operation counts, bytes read/written where applicable.
- Distinguishes measured from unavailable costs (inference, token counts, cache hits, RAM/VRAM all UNAVAILABLE in this context).
- Cold/warm repetition support: run same operation multiple times, record variation.
- Context-size sweep where supported: vary fixture complexity (number of nodes, source sizes) and measure scaling.
- Raw evidence preserved: individual measurements recorded with timestamps, not just aggregates.
- Distributions reported: min/max/mean/stddev for repeated measurements.
- Correctness verified alongside timing: operations produce expected results, not just fast results.
- All tests reproducible from clean checkout using Python 3 stdlib + Git only.
- Expected outcomes documented before profiling runs.
- Actual results recorded with commands, revision and environment.
- No fabricated inference measurements or token counts. Unavailable marked UNAVAILABLE, not zero.
- No A/B/C arms or comparative ROI claims in this phase (internal profiling only).
Publication and continuation authority: Non-force checkpoint publication on research/icc-semantic-query-engine. After R6 completion, STOP at R7 authorization gate. Do not proceed to R7 live representation experiments without separate owner authorization.
Safety boundaries: Internal data gathering, not optimization implementation or ROI calculation. No fixed context budget or optimization policy until data supports it. Preserve independent verifier roles. Git remains authoritative; ICC is context, not execution authority. Deterministic operations must terminate with explicit success or failure.
Parent task / split depth (original = 0): 0 (original task)
Original acceptance mapping (if split child): N/A
Bounded attempt / stopping condition: Complete profiling harness and all measurements recorded. After R6 completion, STOP at R7 gate. If blocked by missing capability, record BLOCKED with exact needed decision/evidence. Failure threshold: 3 attempts per task.