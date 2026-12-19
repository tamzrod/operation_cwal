# V3-P001-R7-ALLOCATION-PLACEMENT-EVALUATION

**Package:** V3-P001  
**Phase:** R7 (Selective context and ICC intelligence)  
**Slice:** R7.4 — Allocation and placement evaluation  
**Status:** PROMOTED  
**Attempt:** 1  

## Objective

Evaluate allocation and placement strategies for working-set entries using relevance, access frequency, modification frequency, dependency validity, retrieval cost and mandatory constraints. Test hypotheses about stable operational prefix placement and frequently modified material near the tail, while preserving model/harness role ordering and authority boundaries.

## Scope

### In scope
- Evaluate placement strategies for working-set entries based on multiple factors
- Test hypothesis: stable operational context should be placed at prefix for cache reuse
- Test hypothesis: frequently modified project context should be placed near tail
- Integrate with existing R4 budget enforcement (20K project target, 16K warning)
- Include metadata, tool schemas, history and other overhead in combined physical limits
- Preserve mandatory constraints and authority boundaries
- Document findings with deterministic fixtures and evidence

### Out of scope
- Custom physical KV-cache mutation (deferred unless profiling establishes benefit)
- Engine-specific cache control APIs (not available in OpenCode v2.2.5)
- Live model trials or production deployment
- Changing existing budget thresholds or safety limits
- Self-certification of readiness or adoption

## Acceptance criteria

1. **Placement evaluation framework implemented** with deterministic scoring based on:
   - Relevance to current task
   - Access frequency (how often entry is used)
   - Modification frequency (how often content changes)
   - Dependency validity (whether dependencies are stable)
   - Retrieval cost (token cost and complexity)
   - Mandatory constraints (must-retain flags)

2. **Hypothesis testing completed** with evidence:
   - Stable operational prefix hypothesis: validated or refuted with fixtures
   - Frequently modified tail hypothesis: validated or refuted with fixtures
   - Alternative placement strategies evaluated

3. **Integration with R4 budget enforcement** verified:
   - 20K project target respected
   - 16K warning threshold respected
   - Combined physical limits include all overhead categories
   - No double counting of tokens

4. **Deterministic test coverage** with fixtures:
   - Basic placement evaluation
   - Mandatory constraint preservation
   - Budget integration
   - Hypothesis validation scenarios
   - Edge cases (empty working set, all mandatory, budget exceeded)

5. **Documentation complete**:
   - Findings recorded with evidence
   - Limitations and unknowns explicitly stated
   - Recommendations for R7.6 independent evaluation

## Dependencies

- R7.2 working-set contract (CP101) — COMPLETE
- R7.3 delta computation (CP104/CP107) — COMPLETE
- R4 context budget enforcement — COMPLETE
- Existing working_set.go and delta_planner.go implementations

## Required tests

1. `TestPlacementEvaluationFramework` — basic scoring and ordering
2. `TestStableOperationalPrefixHypothesis` — validate/refute prefix placement
3. `TestFrequentlyModifiedTailHypothesis` — validate/refute tail placement
4. `TestMandatoryConstraintPreservation` — mandatory entries always retained
5. `TestBudgetIntegration` — R4 thresholds respected in placement decisions
6. `TestCombinedPhysicalLimits` — all overhead categories included
7. `TestEdgeCases` — empty set, all mandatory, budget exceeded

## Authority

CP59 owner clarification: autonomous execution covers the approved runtime-first roadmap. Implementer authorized to analyze remaining in-scope defects, progressively elaborate, size, promote and execute successive independently testable microtasks, run deterministic tests, and publish coherent non-force checkpoints on v3-preparation.

## Safety boundaries

- No live model trials or production deployment
- No custom engine changes or KV-cache mutation
- No threshold relaxation or safety limit changes
- No self-certification of readiness
- Preserve independent role/readiness gates
- No main/PR/merge/force operations

## Expected outcome

Evidence-based evaluation of placement strategies with documented findings, validated or refuted hypotheses, and recommendations for R7.6 independent evaluation. This is product-design work, not adoption approval.