# V3-P001-R7-QUERY-ENGINE-INTEGRATION

**Package:** V3-P001  
**Phase:** R7 (Selective context and ICC intelligence)  
**Slice:** R7 Integration — Corrected query engine integration with runtime  
**Status:** PROMOTED  
**Attempt:** 1  

## Objective

Integrate the corrected ICC query engine (query_corrected.py from CP111) with the runtime to replace or augment the existing query.py implementation. Validate that the corrected engine addresses the confirmed defects while maintaining compatibility with existing runtime components. Establish integration boundaries and fallback behavior.

## Scope

### In scope
- Integrate query_corrected.py with runtime/v3 components
- Validate integration with working-set management (R7.2)
- Validate integration with delta computation (R7.3)
- Validate integration with placement evaluation (R7.4)
- Validate integration with bootstrap context assembly (CP81-CP99)
- Establish fallback behavior if corrected engine fails
- Create integration tests covering runtime usage patterns
- Document integration boundaries and compatibility constraints
- Preserve original query.py as reference until integration validation complete

### Out of scope
- Replacing query.py entirely (integration only, not replacement)
- Live model trials or production deployment
- Custom engine changes or KV-cache mutation
- Self-certification of readiness or adoption
- Changing existing budget thresholds or safety limits
- Main/PR/merge/force operations

## Acceptance criteria

1. **Integration completed**:
   - query_corrected.py accessible from runtime/v3
   - Integration point identified and implemented
   - Fallback behavior established
   - Compatibility with existing components verified

2. **Integration tests created** covering:
   - Basic query operations (lookup, section, search, trace)
   - Working-set integration (R7.2 contract)
   - Delta computation integration (R7.3)
   - Placement evaluation integration (R7.4)
   - Bootstrap context assembly integration
   - Error handling and fallback behavior
   - Edge cases (empty working set, invalid entries, budget exceeded)

3. **Validation completed**:
   - Corrected engine addresses confirmed defects (R7.1 audit)
   - No regression in existing functionality
   - Performance characteristics documented
   - Compatibility constraints documented

4. **Documentation complete**:
   - Integration boundaries documented
   - Fallback behavior specified
   - Compatibility constraints recorded
   - Recommendations for future replacement or deprecation

## Dependencies

- R7.1 selective retrieval foundations (CP111) — COMPLETE
- R7.2 working-set contract (CP101) — COMPLETE
- R7.3 delta computation (CP104/CP107) — COMPLETE
- R7.4 placement evaluation (CP110) — COMPLETE
- R7.5 harness request-composition (CP109) — COMPLETE
- R7.6 independent evaluation (CP112) — COMPLETE
- Bootstrap integration (CP81-CP99) — COMPLETE

## Required tests

1. `TestQueryEngineIntegration` — basic integration with runtime
2. `TestWorkingSetIntegration` — integration with working-set management
3. `TestDeltaComputationIntegration` — integration with delta computation
4. `TestPlacementEvaluationIntegration` — integration with placement evaluation
5. `TestBootstrapIntegration` — integration with bootstrap context assembly
6. `TestFallbackBehavior` — error handling and fallback
7. `TestEdgeCases` — empty working set, invalid entries, budget exceeded

## Authority

CP59 owner clarification: autonomous execution covers the approved runtime-first roadmap. Implementer authorized to analyze remaining in-scope defects, progressively elaborate, size, promote and execute successive independently testable microtasks, run deterministic tests, and publish coherent non-force checkpoints on v3-preparation.

## Safety boundaries

- No live model trials or production deployment
- No custom engine changes or KV-cache mutation
- No threshold relaxation or safety limit changes
- No self-certification of readiness or adoption
- Preserve independent role/readiness gates
- No main/PR/merge/force operations
- Original query.py preserved as reference until validation complete

## Expected outcome

Successful integration of corrected query engine with runtime, validated through comprehensive integration tests. Corrected engine addresses confirmed defects from R7.1 audit while maintaining compatibility with existing components. Fallback behavior established for error conditions. This integration prepares for potential future replacement of query.py after independent validation, but does not authorize replacement at this time.