# ICC semantic query engine — research roadmap

Status: PLANNED / NOT ACTIVE. Proposed sequence, not an enrolled work package. Owner authorization required before execution. Continue real-development pilot independently.

## Motivation and evidence

Telegraf Toolkit pilot, phase-5/corrective-integration at reported 961079d: after upstream BLACK SHEEP WALL dispatch correction, BigMoe reported UPDATE completion in 8m22s (502s), 22.9 tok/s, two Markdown files updated. Screenshot during execution showed 38,482 context tokens (19%); not a peak or final measurement. Subsequent invocation repeatedly inspected dirty ICC, source existence and the same repository facts without resolving maintenance. Reported legacy map had INDEX.md and context/project.md, with no manifest or recursive migration demonstrated. ICC changes remained uncommitted. These are operator-supplied observations, not independently reproduced or audited evidence. The second run is not a valid REUSE benchmark; no elapsed completion time or isolated composition cost is available.

Hypothesis: deterministic CPU operations can replace mechanical LLM bookkeeping, while on-demand representation may improve reasoning effectiveness. Neither savings nor optimal representation is established.

## Research question

How should ICC expose verified repository knowledge to an LLM on demand, with minimal unnecessary reasoning and maximum useful semantic clarity? Keep JSON/Markdown as persistent source, Python as query/validation engine, transient output as model-facing context. Optimize effectiveness and total cost, not token count alone.

## Roadmap

| ID | Research stage | Deliverable / exit gate |
|---|---|---|
| SQ-R1 | Baseline and reproducibility | Capture bounded pilot evidence and disposable fixtures; reproduce legacy migration, no-change, changed-source and dirty-overlay cases; instrument source inspection, inference, composition, verification separately. Report missing evidence. |
| SQ-R2 | Deterministic ICC validation | Python structural validator for V2 manifest/tree/connectors/index parity, path safety, baseline and overlay fingerprints. Distinguish structural validity from semantic truth. Tests for cycles, missing sources, stale dependencies, legacy maps and unrelated dirty files. |
| SQ-R3 | Maintenance planning and durable validity | CPU computes affected nodes, dependency deltas and finite maintenance worklist; no repeated equivalent checks without changed inputs. Prototype explicit migration plan, bounded progress and interruption-safe checkpoint verification. LLM verifies semantic facts and authors knowledge; Python never certifies truth from file existence alone. No automatic application edits or commit/push. |
| SQ-R4 | Read-only semantic query engine | Explicit node/section selectors, zoom/pan/trace, bounded traversal, deterministic ordering, validity/provenance and explicit missing/stale results. Test against hand-checked expected results, including cycles, invalid paths and unknown overlays. No LLM, embeddings or GPU required for query execution. |
| SQ-R5 | On-demand representation renderer | Render equivalent knowledge as English, structured English, Markdown, JSON, relationship notation and mixed formats. Preserve constraints, uncertainty, source references and exact code where needed. No persistent compiled duplicate. Fail explicitly when required information exceeds budget. |
| SQ-R6 | Internal cost profiling | Measure CPU query/validation/render overhead, actual tokenizer counts, inference calls, prefill/decode, cache, RAM/VRAM, wall time, correctness and retries. Follow existing internal profiling plan; cold/warm repetitions, context-size sweep where supported, raw evidence and distributions. |
| SQ-R7 | Representation effectiveness research | Separately authorize and preregister paired tasks with identical knowledge and model settings, randomized order, independent scoring and fresh contexts. Evaluate factual fidelity, task correctness, constraint adherence and total cost across representations and models. No assumed winner; do not alter existing registered ICC comparative study. |
| SQ-R8 | Controlled integration pilot | Only after owner review of results, propose optional CWAL integration and legacy migration safeguards; validate on disposable checkout then authorized real repo. Compare initial composition, no-change REUSE and incremental UPDATE; verify unrelated work preserved and recovery bounded. |
| SQ-R9 | Findings and adoption decision | Publish evidence, limitations, model-specific findings and recommended defaults or rejection. No production or ROI claims without separate evidence and authorization. |

## Design boundaries

- Read-only query engine separate from any authorized maintenance writer. Git remains authoritative; ICC is context, not execution authority.
- Deterministic operations must terminate with explicit success, stale/partial, unsupported or blocked results. No unbounded retry loops.
- Use existing V2 FORMAT.md as contract; legacy migration starts unverified, preserves knowledge and establishes complete material dependency coverage before marking current.
- No arbitrary semantic summarization by Python; retain original prose where structure is insufficient.
- No fixed context budget, custom AI language, vector database or inference dependency assumed.
- Preserve V1/V2 compatibility and existing project authority. No changes to production directives, active workflow or registered research in this planning commit.

## Related plans

- [Semantic query engine concept](ICC-SEMANTIC-QUERY-ENGINE.md)
- [Internal cost profiling](ICC-INTERNAL-COST-PROFILING.md)
- [V2 ICC format](../versions/v2/ICC/FORMAT.md)

Stage IDs and ordering are proposed for owner review. Each authorized stage should be bounded into microtasks with durable evidence and checkpoints. Do not treat roadmap completion as automatic adoption.
