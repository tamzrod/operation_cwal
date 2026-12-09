# ICC-SQ-R5 — On-demand representation renderer
Role: implementer
Objective and package scope reference: ICC-SEMANTIC-QUERY-RESEARCH-001, roadmap SQ-R5. Render equivalent knowledge as English, structured English, Markdown, JSON, relationship notation and mixed formats. Preserve constraints, uncertainty, source references and exact code where needed. No persistent compiled duplicate. Fail explicitly when required information exceeds budget.
Allowed paths / prohibited actions: research/icc/semantic-query/ and workflow/v2 records only. No target repository mutation. No production directives, ICC map changes or main branch edits. No LLM, inference API, embeddings, GPU or external service. No persistent compiled duplicate of ICC content. No automatic application edits or commit/push beyond authorized checkpoints.
Dependencies / required source entry points: R4 query engine (research/icc/semantic-query/query.py) for node retrieval. R1 fixtures (research/icc/semantic-query/fixtures.py) as test basis. V2 FORMAT.md (versions/v2/ICC/FORMAT.md) as contract.
Acceptance criteria / verification commands / evidence:
- Renderer supports multiple output formats: English prose, structured English, Markdown, JSON, relationship notation, mixed format.
- Each format preserves: constraints, uncertainty markers, source references, exact code/config where needed.
- No persistent compiled duplicate: rendering is on-demand from source ICC files.
- Explicit failure when required information exceeds budget (token/size limit): clear error message, not silent truncation.
- Tests cover: each output format renders valid content, constraints preserved across formats, uncertainty markers retained, source references included, exact code preserved, budget exceeded triggers explicit failure, no persistent duplicate created.
- All tests reproducible from clean checkout using Python 3 stdlib + Git only.
- Expected outcomes documented before tests run.
- Actual results recorded with commands, revision and environment.
- No LLM required for rendering; deterministic transformation only.
- Unavailable measurements marked UNAVAILABLE, not zero.
Publication and continuation authority: Non-force checkpoint publication on research/icc-semantic-query-engine. Continue R5–R6 under scope. Stop at R7 authorization gate.
Safety boundaries: Read-only rendering separate from any authorized maintenance writer. Git remains authoritative; ICC is context, not execution authority. Deterministic operations must terminate with explicit success or failure. No semantic summarization by Python that loses constraints or uncertainty. Preserve independent verifier roles.
Parent task / split depth (original = 0): 0 (original task)
Original acceptance mapping (if split child): N/A
Bounded attempt / stopping condition: Complete renderer implementation and all tests pass. If blocked by missing capability or scope expansion, record BLOCKED with exact needed decision/evidence. Failure threshold: 3 attempts per task.