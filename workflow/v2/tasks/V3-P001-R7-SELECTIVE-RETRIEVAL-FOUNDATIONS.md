# V3-P001-R7-SELECTIVE-RETRIEVAL-FOUNDATIONS

**Package:** V3-P001  
**Phase:** R7 (Selective context and ICC intelligence)  
**Slice:** R7.1 — Validate and correct selective retrieval and invalidation foundations  
**Status:** PROMOTED  
**Attempt:** 1  

## Objective

Audit the research planner/query implementation at CP99 for selective retrieval and invalidation defects. Confirm defects against deterministic fixtures before implementing corrective slices. Establish bounded, coherent snapshots with baseline-specific source/dependency evidence. Distinguish content identity from semantic validity and propagate invalidation through material typed dependencies with bounded traversal.

## Scope

### In scope
- Audit research planner/query for per-node repeated Git checks
- Audit for full content returned with section results (should be bounded)
- Audit for broad search reads that exceed necessary scope
- Audit for missing baseline/source or failed Git queries potentially classified current
- Audit shared-node versus cycle handling
- Audit per-source change state shared across distinct baselines
- Confirm defects against deterministic fixtures before corrective implementation
- Establish bounded, coherent snapshots with baseline-specific evidence
- Share detection results only for identical verified inputs
- Distinguish content identity from semantic validity
- Propagate invalidation through material typed dependencies with bounded traversal
- Keep unknown/missing/partial/stale evidence explicit; no automatic semantic certification from hashes

### Out of scope
- Implementing new retrieval strategies (this is audit and correction of existing)
- Changing ICC manifest structure or semantics
- Live model trials or production deployment
- Self-certification of readiness or adoption
- Custom engine changes or KV-cache mutation

## Acceptance criteria

1. **Defect audit completed** with evidence:
   - Per-node repeated Git checks identified and documented
   - Full content vs. section results behavior verified
   - Broad search reads identified
   - Missing baseline/source handling verified
   - Shared-node versus cycle handling verified
   - Per-source change state sharing verified

2. **Deterministic fixtures created** confirming defects:
   - Fixture for repeated Git checks on unchanged nodes
   - Fixture for full content return when section requested
   - Fixture for broad search reads exceeding scope
   - Fixture for missing/failed Git queries
   - Fixture for shared dependencies across baselines
   - Fixture for cycle detection

3. **Corrective slices implemented** (if defects confirmed):
   - Bounded, coherent snapshots with baseline-specific evidence
   - Detection result sharing only for identical verified inputs
   - Content identity vs. semantic validity distinction
   - Bounded invalidation propagation through typed dependencies
   - Explicit unknown/missing/partial/stale evidence handling

4. **Test coverage** with fixtures:
   - Unchanged inputs (no redundant retrieval)
   - Added/removed/modified blocks
   - Same bytes with invalidated dependency
   - Multiple baselines and changed overlays
   - Missing/unverified provenance and Git failures
   - Shared dependencies and real cycles
   - Bounded section-only retrieval

5. **Documentation complete**:
   - Audit findings recorded with evidence
   - Defects confirmed or refuted with fixtures
   - Corrective actions implemented or blocked with precise reasons
   - Limitations and unknowns explicitly stated

## Dependencies

- Existing ICC manifest and query implementation (CP99 baseline)
- R7.2 working-set contract (CP101) — COMPLETE
- R7.3 delta computation (CP104/CP107) — COMPLETE
- R7.4 placement evaluation (CP110) — COMPLETE

## Required tests

1. `TestRepeatedGitChecks` — verify no redundant Git checks on unchanged nodes
2. `TestSectionOnlyRetrieval` — verify bounded section results, not full content
3. `TestBroadSearchBounds` — verify search reads within necessary scope
4. `TestMissingBaselineHandling` — verify missing/failed Git queries not classified current
5. `TestSharedDependencyHandling` — verify baseline-specific evidence for shared nodes
6. `TestCycleDetection` — verify cycle handling in dependency traversal
7. `TestInvalidationPropagation` — verify bounded invalidation through typed dependencies
8. `TestContentIdentityVsValidity` — verify distinction between hash match and semantic validity

## Authority

CP59 owner clarification: autonomous execution covers the approved runtime-first roadmap. Implementer authorized to analyze remaining in-scope defects, progressively elaborate, size, promote and execute successive independently testable microtasks, run deterministic tests, and publish coherent non-force checkpoints on v3-preparation.

## Safety boundaries

- No live model trials or production deployment
- No custom engine changes or KV-cache mutation
- No threshold relaxation or safety limit changes
- No self-certification of readiness
- Preserve independent role/readiness gates
- No main/PR/merge/force operations
- Unknown/missing/partial/stale evidence remains explicit

## Expected outcome

Evidence-based audit of selective retrieval and invalidation foundations with confirmed defects, deterministic fixtures, and corrective slices implemented where feasible. This establishes sound foundations for subsequent R7 optimization work. If defects cannot be corrected within scope, record precise blockers and limitations.