# ICC semantic query engine — planning

Status: PLANNED / NOT ACTIVE. Concept only; no implementation or execution authorization. Do not delay the real-development V2 pilot.

## Objective

Optimize knowledge representation for LLM comprehension and task effectiveness, not necessarily compression or minimum token count. Preserve semantic meaning, constraints, uncertainty and provenance. English remains the default semantic language; no custom language or universally optimal representation is assumed.

## Architecture

Keep manifest.json and Markdown context nodes as the maintained ICC knowledge store. A deterministic Python query engine reads them on demand, resolves explicit semantic relationships, selects relevant knowledge and renders an AI-oriented result in memory or stdout. The result is transient, like a database query result set; no permanent compiled files or duplicate knowledge store. No LLM inference, embeddings, vector database or GPU processing is required for mechanical query execution. The LLM remains responsible for semantic understanding, knowledge creation and reasoning, and can request further context.

## Proposed query capabilities

- Select explicit node IDs, scope and sections; zoom in/out, pan and trace via hierarchy and connectors.
- Resolve dependencies with bounded traversal, cycle detection and deterministic ordering.
- Check validity, source fingerprints and branch/HEAD provenance; surface stale, partial, missing or unverified knowledge rather than silently repairing or claiming freshness.
- Deduplicate exact or explicitly identified equivalent records without dropping distinct constraints.
- Assemble relevant facts, contracts, invariants, relationships, rationale and original code excerpts using appropriate representations; preserve source references and uncertainty.
- Support optional model-aware token budgets, explicit omissions and follow-up queries; never silently truncate mandatory constraints.
- Consider stable ordering for prefix-cache reuse; measure rather than assume benefit.

Illustrative interface (not implemented):

    python icc.py query --node runtime.metadata --include dependencies,constraints --depth 2 --format llm

Natural-language semantic query interpretation is not assumed to be deterministic; initial queries use explicit selectors. Arbitrary Markdown cannot be reliably semantically rewritten by a mechanical renderer; retain original text when structure is insufficient. Any future structured authoring changes require separate design and compatibility review.

## Representation research

Evaluate natural English, structured English, Markdown, JSON, relationship notation and mixed representations. Choose representation by knowledge type where useful. A longer representation may be preferable if it improves reasoning. No fixed AI format or token savings claim before measurement.

Coordinate with [ICC internal cost profiling](ICC-INTERNAL-COST-PROFILING.md): record CPU query/parse/traversal/render time, memory and I/O, actual model-tokenizer counts, cache behavior, prefill/decode, task correctness, retries and total cost. Hold knowledge and task constant when testing representation; verify preservation of facts, constraints and provenance. Distinguish cold/warm runs and model-specific results. Any representation comparison experiment requires separate authorization; do not modify registered ICC research or scoring.

## Boundaries

Read-only query layer; source repository remains authoritative and ICC never grants execution authority. No automatic knowledge mutation, task promotion, context-window eviction or runtime integration is implied. Existing JSON/Markdown and V1/V2 compatibility must be preserved. No changes to active workflow, research, directives or target repositories under this planning entry. Implementation, testing and adoption require separate authorization after pilot feedback.
