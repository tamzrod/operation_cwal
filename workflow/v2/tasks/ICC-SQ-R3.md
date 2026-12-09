# ICC-SQ-R3 — Maintenance planning and durable validity
Role: implementer
Objective and package scope reference: ICC-SEMANTIC-QUERY-RESEARCH-001, roadmap SQ-R3. CPU computes affected nodes, dependency deltas and finite maintenance worklist; no repeated equivalent checks without changed inputs. Prototype explicit migration plan, bounded progress and interruption-safe checkpoint verification. LLM verifies semantic facts and authors knowledge; Python never certifies truth from file existence alone. No automatic application edits or commit/push.
Allowed paths / prohibited actions: research/icc/semantic-query/ and workflow/v2 records only. No target repository mutation. No production directives, ICC map changes or main branch edits. No LLM, inference API or external service. No automatic application edits or commit/push beyond authorized checkpoints.
Dependencies / required source entry points: R1 fixtures (research/icc/semantic-query/fixtures.py) as test basis. R2 validator (research/icc/semantic-query/validator.py) for structural validation. V2 FORMAT.md (versions/v2/ICC/FORMAT.md) as contract. R1 evidence report for baseline context.
Acceptance criteria / verification commands / evidence:
- Maintenance planner computes affected nodes from source changes without repeated equivalent checks.
- Dependency delta tracking identifies which nodes are stale due to changed sources.
- Finite maintenance worklist generated with bounded scope (no unbounded retry loops).
- Explicit migration plan for legacy maps: detect legacy pattern, establish complete material dependency coverage before marking current.
- Bounded progress tracking with interruption-safe checkpoint verification.
- Tests cover: no-change (empty worklist), single-source change (one node stale), multi-source change (multiple nodes stale), unrelated change (no nodes affected), legacy migration detection, interrupted maintenance resumption.
- All tests reproducible from clean checkout using Python 3 stdlib + Git only.
- Expected outcomes documented before tests run.
- Actual results recorded with commands, revision and environment.
- Python never certifies semantic truth from file existence alone; structural validity ≠ semantic correctness.
- Unavailable measurements marked UNAVAILABLE, not zero.
Publication and continuation authority: Non-force checkpoint publication on research/icc-semantic-query-engine. Continue R3–R6 under scope. Stop at R7 authorization gate.
Safety boundaries: No automatic application edits or commit/push beyond authorized checkpoints. No semantic summarization by Python. Preserve independent verifier roles. Git remains authoritative; ICC is context, not execution authority. Deterministic operations must terminate with explicit success, stale/partial, unsupported or blocked results.
Parent task / split depth (original = 0): 0 (original task)
Original acceptance mapping (if split child): N/A
Bounded attempt / stopping condition: Complete maintenance planner implementation and all tests pass. If blocked by missing capability or scope expansion, record BLOCKED with exact needed decision/evidence. Failure threshold: 3 attempts per task.