# Proposal: ICC adoption, utilization evidence and validation

Date: 2026-12-08
Status: PROPOSED — design only; no change to V1/V2 execution authority or active directives.

## Context and evidence

ICC (Incremental Context Compaction) is a repository-native, recursive, zoomable semantic map, not conversation summarization or a hosted memory service. BLACK SHEEP WALL navigates and maintains it; CWAL manages authorized execution; handoff/state preserve work in progress; Git and authoritative source preserve implementation and evidence.

The existing V2 specification already defines manifest.json, semantic nodes, a concise index mirror, parent/child relationships, typed connectors, material source dependencies, per-node full commit baselines, audited overlays, validity states and REUSE/UPDATE/REVEAL/BOOTSTRAP/BLOCKED modes. Preserve these. This proposal addresses adoption and validation gaps, not a redesign of those primitives.

A pilot inspection of tamzrod/telegraf_toolkit at 01acb5de9b58e96b5ab0c299bda0a5435215cddf found a flat semantic index and one growing project context node, no manifest or dedicated utilization trace, and stale statements about Phase 5 relative to the work branch. The inspected 15-commit corrective range from 32c9e4d18490a68e89ce8207a02ca9760bb61ad7 contained no ICC updates. This is evidence of an adoption/maintenance gap, not proof that the agent did not read ICC or that it had authority to maintain the map.

During a local Qwen/OpenCode CWAL experiment, reported context occupancy decreased from 122,986 to 12,170 tokens with inference continuing and no user-triggered reset reported. This is an observation, not proof of ICC utilization, compaction mechanism, successful task recovery, or token savings attributable to ICC. Do not modify an ongoing experiment to obtain a desired outcome.

## Design principles

- Repository ownership, agent portability, no external database or service dependency.
- Semantic boundaries, not arbitrary directory depth or line counts; create children only when real independent concerns exist.
- Parent summaries remain independently useful and concise; historical task records belong in archives/handoff, not the context map.
- ICC is a cache, not authority, task queue, or substitute for source verification. Preserve version selection, human authorization and explicit map-maintenance authority.
- A missing map is not a reason to invent one without authorization. Use bounded permitted source reads where the selected version allows.
- Separate project knowledge from session-local utilization evidence. Do not integrate ICC into centralized infrastructure observability or require Grafana, Loki, InfluxDB, embeddings or a vector database.

## Proposed adoption work

1. Audit target repository and selected CWAL version. Inventory actual map nodes, sources, stale assertions, and missing schema fields. Do not implicitly migrate V1 or unfinished packages.
2. Where authorized, bootstrap or repair the existing V2 manifest/index/node structure according to ICC/FORMAT.md. Preserve project-specific authority and branch/overlay distinctions.
3. Shrink the root project node by moving independently useful semantic concerns into child nodes and retaining concise navigation and invariants. Do not duplicate full parent knowledge or build speculative nodes.
4. Add an optional repository-local, dependency-light structural validator for unique IDs, reciprocal relationships, cycles, connectors, source paths, baseline and overlay plausibility, and index parity. A structural pass never certifies semantic truth.
5. Prototype Git-based per-node freshness checks that cover changed, new, deleted and renamed material paths, divergent or unavailable baselines, dirty and untracked overlays, and source dependency coverage. Changed HEAD alone is not a reason to invalidate unrelated nodes. Unknown overlay remains unknown. Never certify local cleanliness from remote-only access.
6. Maintain only under explicit or bounded delegated map authority. A changed dependency may be recorded as stale in handoff without rewriting ICC; update the deepest affected node first when authorized and propagate only changed meaning.

## Optional repository-local utilization evidence

Use a small append-only trace such as ICC/logs/utilization.jsonl, ignored by Git by default in adopting repositories. Keep it local to a checkout/worktree or separate per-run file to avoid concurrent writers and cross-branch ambiguity. No network collector is required. Use bounded file size/retention and make logging failure non-blocking for permitted read-only navigation; report unavailable evidence honestly.

Example (illustrative only):

```json
{"schema":1,"run":"local-opaque-id","seq":12,"task":"P5-011","event":"ICC_REUSE","node":"runtime.host-agent","baseline":"<full-sha>","overlay":"clean","evidence":"agent_reported"}
```

Proposed events: ICC_LOOKUP, ICC_REUSE, ICC_UPDATE, ICC_REVEAL, ICC_BOOTSTRAP, ICC_BLOCKED, ICC_STALE, ICC_ZOOM_IN, ICC_ZOOM_OUT, ICC_PAN, ICC_TRACE, ICC_RELOAD, SOURCE_FALLBACK. Use existing BSW modes as the canonical result; navigation events are not separate authorizations. Record outcome, relevant node ID, branch/commit where appropriate, bounded read counts and evidence provenance. Never record credentials, prompts, conversation contents, full source text or raw command output. Do not let logs become required model context.

Optional runner adapters may derive file-access events from actual tool execution, with explicit consent and sanitization. Distinguish independently observed tool actions, agent-reported intentions and inferred events. A file read alone does not establish semantic comprehension or verified reuse. Absent instrumentation, mark utilization unknown rather than inventing events. Preserve compact aggregate summaries in authorized checkpoint evidence only; raw traces stay untracked. Do not write ICC knowledge or change task authority merely because logging is enabled.

## Validation and comparative experiment

Compare progressive disclosure (Agent Skills / just-in-time retrieval), repository maps (Aider), semantic indexing (Cursor), hierarchical retrieval (GraphRAG), persistent agent memory (Letta/MemGPT) and long-running agent handoffs as design analogues, not claims of equivalence or superiority. Relevant primary references for subsequent review:
- https://aider.chat/docs/repomap.html
- https://agentskills.io/specification
- https://microsoft.github.io/graphrag/
- https://www.anthropic.com/engineering/effective-context-engineering-for-ai-agents
- https://www.anthropic.com/engineering/effective-harnesses-for-long-running-agents
- https://agents.md/

Use disposable independent worktrees/branches and identical starting commit, model/quantization, harness, context capacity, permissions, task, tests and resource budget. Pre-register acceptance and stopping rules; repeat tasks and runs, randomize order where practical and report failures/skips. Keep map-authoring and maintenance costs in the accounting. Do not remove safety/governance rules in control arms.

A. Normal repository search and common governance, no ICC map.
B. ICC map available, ordinary retrieval.
C. ICC + BSW selective navigation and maintenance.
D. Separate continuity comparison: same context method with versus without CWAL checkpoint/recovery protocol, while holding authority and safety constraints constant.

Measure verified acceptance pass rate, input/output tokens (where observable), tool calls and repeated reads, time per verified task, stale-node detection, relevant node reuse, source fallback, map maintenance cost, recovery fidelity after controlled fresh-session/compaction, unauthorized actions, and termination/no-progress behavior. Distinguish ICC reuse from inference prompt-cache hits. Token savings require a matched counterfactual, not a context-tank decrease. Report per-run evidence, variation and limitations rather than a single unsupported efficiency score.

## Proposed acceptance matrix

| Criterion | Required evidence |
|---|---|
| Unchanged REUSE | Comparable node, no relevant delta; no redundant source-content read or ICC write |
| Selective UPDATE | Material dependency change detected; unrelated nodes untouched |
| Bounded REVEAL | Only required unmapped concern added under authority |
| Overlay and baseline correctness | Dirty/untracked, deleted/renamed, divergent and unavailable cases handled without false current |
| Structural integrity | Invalid graph, duplicate IDs, missing paths and index mismatch rejected |
| Stale cache safety | Outdated knowledge not treated as verified or authorization |
| Recovery | Fresh session resumes correct authorized objective using minimum relevant context; no blind replay |
| Utilization evidence | Local trace bounded, sanitized, provenance marked; logging off does not break ICC |
| Termination | Sufficient context stops retrieval; no authorized work stops execution; no indefinite retry |
| Comparative effectiveness | Repeated matched runs with independent acceptance, actual metrics and reported limitations |

## Rollout and boundaries

Start with a design review, then an explicitly authorized disposable test-bench package, then a target-repository pilot. Update version-owned directives/templates only after owner approval and evidence; no automatic migration or promotion. Existing V1 snapshot remains unchanged. No implementation, runtime enforcement, benchmark results or production changes are claimed by this proposal.
