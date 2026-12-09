# ICC-SQ-R2 — Deterministic ICC validation
Role: implementer
Objective and package scope reference: ICC-SEMANTIC-QUERY-RESEARCH-001, roadmap SQ-R2. Establish Python structural validator for V2 ICC format with comprehensive tests. Distinguish structural validity from semantic truth.
Allowed paths / prohibited actions: research/icc/semantic-query/ and workflow/v2 records only. No target repository mutation. No production directives, ICC map changes or main branch edits. No LLM, inference API or external service.
Dependencies / required source entry points: R1 fixtures (research/icc/semantic-query/fixtures.py) as test basis. V2 FORMAT.md (versions/v2/ICC/FORMAT.md) as contract. R1 evidence report for baseline context.
Acceptance criteria / verification commands / evidence:
- Validator checks: unique IDs, reciprocal tree, cycles, connectors, file paths, source syntax, state plausibility, index parity, baseline SHA format, overlay validity values, fingerprint presence for audited overlay.
- Tests cover: valid map (pass), cycles (fail with detection), missing sources (fail), stale dependencies (correct freshness), legacy maps (detect and report), unrelated dirty files (no false positives), missing manifest (fail), invalid state values (fail), index parity mismatch (fail).
- All tests reproducible from clean checkout using Python 3 stdlib + Git only.
- Expected outcomes documented before tests run.
- Actual results recorded with commands, revision and environment.
- No claim that structural validity proves semantic truth.
- Unavailable measurements marked UNAVAILABLE, not zero.
Publication and continuation authority: Non-force checkpoint publication on research/icc-semantic-query-engine. Continue R2–R6 under scope. Stop at R7 authorization gate.
Safety boundaries: No automatic application edits or commit/push beyond authorized checkpoints. No semantic summarization by Python. Preserve independent verifier roles. Git remains authoritative; ICC is context, not execution authority.
Parent task / split depth (original = 0): 0 (original task)
Original acceptance mapping (if split child): N/A
Bounded attempt / stopping condition: Complete validator implementation and all tests pass. If blocked by missing capability or scope expansion, record BLOCKED with exact needed decision/evidence. Failure threshold: 3 attempts per task.