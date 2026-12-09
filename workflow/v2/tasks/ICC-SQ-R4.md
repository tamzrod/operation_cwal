# ICC-SQ-R4 — Read-only semantic query engine
Role: implementer
Objective and package scope reference: ICC-SEMANTIC-QUERY-RESEARCH-001, roadmap SQ-R4. Explicit node/section selectors, zoom/pan/trace, bounded traversal, deterministic ordering, validity/provenance and explicit missing/stale results. Test against hand-checked expected results including cycles, invalid paths and unknown overlays. No LLM, embeddings or GPU required for query execution.
Allowed paths / prohibited actions: research/icc/semantic-query/ and workflow/v2 records only. No target repository mutation. No production directives, ICC map changes or main branch edits. No LLM, inference API, embeddings, GPU or external service. No automatic application edits or commit/push beyond authorized checkpoints.
Dependencies / required source entry points: R1 fixtures (research/icc/semantic-query/fixtures.py) as test basis. R2 validator (research/icc/semantic-query/validator.py) for structural validation context. R3 planner (research/icc/semantic-query/planner.py) for freshness/maintenance context. V2 FORMAT.md (versions/v2/ICC/FORMAT.md) as contract.
Acceptance criteria / verification commands / evidence:
- Query engine supports explicit node selectors (by ID, by path pattern).
- Section selectors allow querying specific parts of node content.
- Zoom in/out: navigate tree depth with bounded scope.
- Pan: traverse siblings at same level.
- Trace: follow connectors and parent/child relationships with cycle detection.
- Bounded traversal: maximum depth/width limits prevent unbounded exploration.
- Deterministic ordering: results sorted consistently (by ID, path or declaration order).
- Validity/provenance: each result includes state (baseline, overlay, validity) and source references.
- Explicit missing/stale results: clearly report when requested node/source is missing or stale.
- Tests cover: direct node lookup, section query, zoom in/out, pan siblings, trace connectors, cycle handling, invalid path handling, unknown overlay handling, missing node reporting, stale node reporting.
- All tests reproducible from clean checkout using Python 3 stdlib + Git only.
- Expected outcomes documented before tests run (hand-checked expected results).
- Actual results recorded with commands, revision and environment.
- No LLM, embeddings or GPU required for any query operation.
- Unavailable measurements marked UNAVAILABLE, not zero.
Publication and continuation authority: Non-force checkpoint publication on research/icc-semantic-query-engine. Continue R4–R6 under scope. Stop at R7 authorization gate.
Safety boundaries: Read-only query engine separate from any authorized maintenance writer. Git remains authoritative; ICC is context, not execution authority. Deterministic operations must terminate with explicit success, stale/partial, unsupported or blocked results. No unbounded retry loops. No semantic summarization by Python. Preserve independent verifier roles.
Parent task / split depth (original = 0): 0 (original task)
Original acceptance mapping (if split child): N/A
Bounded attempt / stopping condition: Complete query engine implementation and all tests pass. If blocked by missing capability or scope expansion, record BLOCKED with exact needed decision/evidence. Failure threshold: 3 attempts per task.