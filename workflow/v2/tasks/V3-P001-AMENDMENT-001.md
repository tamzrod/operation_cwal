# V3-P001 Amendment 001: Recursive Self-Learning Focus

**Package:** V3-P001  
**Amendment ID:** V3-P001-AMENDMENT-001  
**Date:** 2026-12-12  
**Status:** ACTIVE  
**Applies To:** M2 through M7  

## Purpose

Amend V3-P001 to establish recursive self-learning and improvement of Operation CWAL's engineering methodology as the primary objective. The dummy Go project is a training environment, not the final product.

## Primary Objective

**Recursive self-learning and improvement of Operation CWAL's engineering methodology through controlled execution, observation, measurement, hypothesis formation, isolated improvement, validation, and retention.**

## Research Focus Areas

Each training cycle must investigate these seven dimensions:

1. **Task decomposition, sizing, sequencing and dependencies**
   - How are tasks broken down?
   - Are microtasks appropriately sized?
   - Is dependency ordering correct?
   - Are there unnecessary sequential constraints?

2. **Context management and minimum sufficient context**
   - What is the minimum context needed for each task?
   - Is context being loaded efficiently?
   - Are irrelevant files or history being included?
   - Can context be reduced without losing correctness?

3. **ICC accuracy, incremental maintenance and stale knowledge detection**
   - Is ICC accurate for current repository state?
   - Are updates happening incrementally?
   - Is stale knowledge being detected and corrected?
   - Are there redundant or conflicting entries?

4. **Context map navigation, zooming and targeted retrieval**
   - Is the context map being navigated efficiently?
   - Can zoom levels be used to reduce context?
   - Is targeted retrieval working correctly?
   - Are navigation patterns optimal?

5. **Discovery and traversal of semantic and structural relationships**
   - Are semantic relationships being discovered?
   - Is structural traversal efficient?
   - Are cross-module dependencies being tracked?
   - Can relationship discovery be improved?

6. **Execution efficiency and elimination of redundant operations**
   - Are there redundant tool calls?
   - Are operations being repeated unnecessarily?
   - Can execution be parallelized where safe?
   - Are there bottlenecks in the workflow?

7. **Durable handoff and learning retention across fresh sessions**
   - Is handoff capturing all necessary state?
   - Are lessons being retained across sessions?
   - Can fresh sessions resume without loss?
   - Is knowledge accumulating over time?

## Controlled Curriculum Requirements

Training must not be limited to existing fixture test execution. Establish a controlled curriculum of evolving engineering tasks:

### Task Categories

1. **Feature additions**
   - Add new job types to the queue
   - Extend validation rules
   - Add new CLI commands
   - Implement configuration options

2. **Cross-module changes**
   - Modify interfaces between components
   - Refactor shared utilities
   - Update data structures across modules
   - Change persistence formats

3. **Dependency changes**
   - Update internal dependencies
   - Restructure module boundaries
   - Change import patterns
   - Refactor dependency injection

4. **Refactoring**
   - Extract functions and methods
   - Consolidate duplicate code
   - Improve naming and structure
   - Enhance error handling patterns

5. **Bug fixes**
   - Fix validation edge cases
   - Correct persistence issues
   - Handle recovery failures
   - Fix concurrency problems

6. **Context-limited tasks**
   - Tasks requiring minimal context
   - Tasks with tight context budgets
   - Tasks testing context reduction
   - Tasks testing targeted retrieval

### Curriculum Progression

- Start with simple, isolated tasks
- Progress to cross-module changes
- Introduce dependency modifications
- Add refactoring challenges
- Include bug fix scenarios
- Test context-limited execution
- Each task builds on previous learning

## Training Cycle Protocol

Each training cycle must execute these steps:

1. **Execute an engineering challenge**
   - Select task from controlled curriculum
   - Execute using current CWAL revision
   - Record all actions and decisions

2. **Observe actual CWAL behavior**
   - Monitor tool calls and patterns
   - Track context usage
   - Note navigation decisions
   - Identify decision points

3. **Measure performance metrics**
   - Context consumption (tokens, files loaded)
   - Navigation efficiency (steps, redundant reads)
   - Task management (decomposition, sequencing)
   - Correctness (tests pass, no regressions)

4. **Identify inefficiencies even when execution succeeds**
   - Unnecessary context loads
   - Redundant operations
   - Suboptimal navigation
   - Missing optimizations
   - Learning opportunities

5. **Formulate a testable improvement hypothesis**
   - What specific change would improve performance?
   - How would it be measured?
   - What are the risks?
   - How would regression be detected?

6. **Improve CWAL itself in an isolated candidate**
   - Create isolated worktree or branch
   - Implement the improvement
   - Add regression tests
   - Document the change

7. **Validate against baseline and unseen challenges**
   - Run baseline scenarios
   - Test on new curriculum tasks
   - Compare metrics before/after
   - Verify no regressions

8. **Retain verified improvements or reject regressions**
   - Accept only if metrics improve
   - Reject if any regression detected
   - Document decision and evidence
   - Update methodology records

9. **Checkpoint, commit and push significant progress**
   - Record checkpoint in state
   - Commit with clear message
   - Push to v3-preparation
   - Verify remote SHA

10. **Continue using the improved CWAL revision**
    - Resume training with new revision
    - Apply learning to next cycle
    - Accumulate improvements over time

## Measurement Separation

Maintain separate measurements for:

### Dummy Project Execution Progress
- Task completion rate
- Test pass rate
- Execution time
- Error rate
- Recovery success rate

### CWAL Learning Progress
- Context efficiency improvements
- Navigation optimization gains
- Task management enhancements
- Relationship discovery accuracy
- Handoff completeness
- Learning retention metrics

These are tracked independently. Improvements in one do not imply improvements in the other.

## Documentation Requirements

### Reusable Lessons

Record reusable lessons in the relevant CWAL methodology documents:
- `versions/v2/EXECUTE.md` - Execution patterns and optimizations
- `versions/v2/PLAN.md` - Planning and decomposition strategies
- `versions/v2/state.md` - State management improvements
- New methodology documents as needed

**Not just session summaries or training reports.** Lessons must be actionable and integrated into CWAL's operational instructions.

### Avoid Documentation Duplication

- Use authoritative state in `workflow/v2/state.md`
- Use handoff in `workflow/v2/handoff.md`
- Use concise evidence records
- Avoid comprehensive status reports
- Reference existing documentation rather than duplicating

## Safety and Independence Boundaries

Preserve intact:

1. **Independent evaluation**
   - Verifier does not implement
   - Independent validation of improvements
   - No self-certification

2. **Frozen acceptance criteria**
   - Fixture tests remain frozen
   - Acceptance criteria do not weaken
   - Baseline comparisons are fair

3. **Rollback capability**
   - All changes can be reverted
   - Git history preserved
   - No destructive operations

4. **Safety boundaries**
   - No production access
   - No force push
   - No main branch changes
   - No unauthorized scope expansion

## Roadmap Updates

Update roadmap and remaining active tasks without invalidating completed work:

- M0 and M1 remain complete and verified
- M2-M7 are amended by this document
- Task records may be updated to reflect new focus
- Completed checkpoints are preserved
- Historical evidence remains accessible

## Execution Authority

This amendment does not change execution authority:
- ARMED_AUTONOMOUS remains active
- Scope remains v3-preparation branch
- Publication contract unchanged
- Safety boundaries unchanged
- Independent verification required

## Success Criteria

The amendment succeeds when:

1. At least one genuine CWAL defect is identified, reproduced, and repaired with before/after evidence
2. Context efficiency improves measurably (target: 20% reduction)
3. Navigation becomes more efficient (target: 30% fewer redundant reads)
4. Learning is retained across at least 5 fresh sessions
5. All improvements are validated against baseline and unseen challenges
6. No regressions are introduced
7. Methodology documents are updated with reusable lessons

## Next Action

After this amendment is recorded, proceed to execute V3-P001-M2 (V2 baseline) with the amended focus on recursive self-learning and improvement.

---

**Amendment Status:** ACTIVE  
**Effective Date:** 2026-12-12  
**Supersedes:** Nothing (additive amendment)  
**Superseded By:** None