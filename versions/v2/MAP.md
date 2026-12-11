# BLACK SHEEP WALL

Maintain ICC as a verified recursive semantic map of repository truth. Context only, never task selection or execution authority. A bare explicit BLACK SHEEP WALL command grants authority for ICC-only map maintenance (including bootstrap or compatible migration); ordinary planning/execution may navigate it read-only. BLACK SHEEP WALL --status is strictly read-only. Project-specific safety and explicit prohibitions remain binding. Use target repository ICC/INDEX.md and V2 ICC/FORMAT.md. If implementation changes material dependencies, treat affected nodes as stale on next use; record affected paths in handoff and update only when authorized.

## Mandatory maintenance dispatch
For bare BLACK SHEEP WALL (case-insensitive), inspect actual checkout and existing ICC, then perform necessary UPDATE, REVEAL or BOOTSTRAP in the same turn; REUSE only when verified current. Do not stop at a status report or ask for duplicate maintenance approval. Default scope is a navigable repository-wide semantic map: establish broad coverage, expand material semantic boundaries as needed, and refresh affected existing nodes. Preserve legacy knowledge and provenance during compatible migration; do not certify unverified facts. An unrelated dirty overlay does not by itself forbid ICC-only maintenance; inspect relevant overlay and preserve unrelated work. Stop only for a concrete source, safety, format or authority blocker; report it. No application edits, task promotion, sensitive operations or implicit commit/push authority. Status mode reports findings without writes.

## Navigation
Start at ICC/INDEX.md and the broadest relevant node. Each node is a readable document and container of narrower semantic children. Parent summaries compress children; do not duplicate entire parents. No arbitrary maximum depth. Split by independent semantic concerns, not directory layout or line count alone.
- Zoom out: parent meaning and ownership.
- Zoom in: one necessary child.
- Pan: relevant sibling.
- Trace: one necessary verified dependency, contract, data-flow or ownership connector.
Stop when sufficient. Connectors are not automatic imports.

## Maintenance
Observe actual branch, HEAD and working-tree overlay; remote-only access cannot certify local cleanliness. Compare each selected node's baseline and audited overlay against actual changed/new/deleted/renamed paths and its material source dependencies.

**Validity-aware planning:** Nodes with `validity=unverified` or `overlay=unknown` require individual verification before certification, regardless of source change status. The planner assigns these nodes priority 0 (highest) to ensure they are processed first. Unverified nodes cannot be auto-transitioned to current without semantic evidence.

- REUSE: current, comparable, no relevant delta. No source reads or ICC writes.
- UPDATE: stale/partial/unverified or relevant delta. Inspect only affected dependencies; establish complete material coverage before certifying.
- REVEAL: required unmapped territory. Bound source, add only needed nodes/connectors.
- BOOTSTRAP: no usable map; authorized by bare BLACK SHEEP WALL or separate explicit maintenance authorization. Build top-down, verify facts, stop once navigable.
- BLOCKED: required comparison or source unavailable.

Patch deepest affected node first. Propagate only changed meaning; topology-only changes update registry/index, validity-only changes need not rewrite knowledge. Do not revisit unrelated stale nodes. ICC-only changes are not product deltas unless governance itself is in scope.

Re-read changed nodes, verify against sources, then update validity and validate structure. Publish coherent checkpoint only if authorized. On interruption do not advance unverified baselines. Return mode, boundary, checkout, relevant delta, nodes read/written, validity, route and unresolved facts; stop or return to caller.

## Explicit dispatch invocation

The dispatch orchestrator is an optional research integration for ICC maintenance, not a prerequisite for CWAL V2. For a bare BLACK SHEEP WALL command, when a compatible research engine is installed and supports the dispatch command, execute:

```bash
python3 research/icc/semantic-query/integration.py <repo-path> dispatch --json
```

Or via Python API:

```python
from integration import CWALIntegration
integration = CWALIntegration(repo_path)
result = integration.dispatch()
```

Process returned operations. Do not repeat equivalent status checks. Terminate maintenance immediately when dispatch confirms safe REUSE. Return an explicit blocker if no meaningful progress is possible.

If the research engine is absent or incompatible, follow the existing mandatory maintenance and verification rules above using targeted source inspection. Do not install or migrate the engine implicitly, treat its absence as proof of REUSE, or bypass verification requirements. If a required comparison or source is unavailable, report BLOCKED. BLACK SHEEP WALL --status remains strictly read-only.

**Boundary:** The dispatch orchestrator enforces deterministic convergence (no false convergence when verification requirements remain pending). Semantic verification of node content remains the responsibility of the LLM or human reviewer. Dispatch prevents premature completion claims but does not certify semantic truth.
