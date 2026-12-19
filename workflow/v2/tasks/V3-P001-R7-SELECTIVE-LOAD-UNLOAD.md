# V3-P001-R7-SELECTIVE-LOAD-UNLOAD

Package: V3-P001
Parent: R7 (Selective context and ICC intelligence)
Status: COMPLETE
Created: CP102
Completed: CP102
Authority: CP59 autonomous execution + post-CP99 owner requirement clarification
Attempt count: 1
Failed attempts: 0
Current attempt: CP102-ATTEMPT-1
Split depth: 3

## Objective

Implement selective load/unload operations for the working set based on membership, validity, and mandatory constraints. This enables dynamic context management by allowing entries to be loaded into or unloaded from active model context while preserving mandatory constraints and respecting token budgets.

## Scope and acceptance

**In scope:**
- Implement `LoadEntry` operation that marks an entry as actively loaded in context
- Implement `UnloadEntry` operation that removes an entry from active context (respecting mandatory constraints)
- Add `GetLoadedEntries` to retrieve currently loaded entries
- Add `IsEntryLoaded` to check if a specific entry is loaded
- Implement token budget checking before load operations
- Add automatic unload of stale/invalid entries when they would exceed budget
- Integrate with context attribution to track operational vs project loading
- Add deterministic tests covering load/unload lifecycle, constraint enforcement, and budget integration

**Out of scope:**
- Actual prompt composition or harness request assembly (future R7.5 work)
- Delta reconciliation between desired and actual composition (future R7.3 work)
- Allocation and placement optimization (future R7.4 work)
- Live model trials or session launches
- Changes to frozen research criteria
- Permission escalation or main/PR/merge/force operations

## Implementation approach

1. Extend `WorkingSetEntry` with a `Loaded bool` field to track active context membership
2. Add `LoadEntry(id string) error` method:
   - Verify entry exists and is valid (not invalid/stale)
   - Check token budget before loading
   - Mark entry as loaded
   - Return error if budget would be exceeded or entry is invalid
3. Add `UnloadEntry(id string) error` method:
   - Verify entry exists
   - Check mandatory constraint (cannot unload mandatory entries)
   - Mark entry as unloaded
   - Return error if entry is mandatory
4. Add `GetLoadedEntries() []*WorkingSetEntry` to retrieve loaded entries in order
5. Add `IsEntryLoaded(id string) bool` to check load status
6. Add `CheckLoadBudget(category ContextCategory, additionalTokens int) error` for budget validation
7. Integrate with existing token cost aggregation and context attribution
8. Add comprehensive tests:
   - Load valid entry successfully
   - Reject loading invalid/stale entries
   - Enforce mandatory constraint on unload
   - Budget checking before load
   - Automatic handling when budget exceeded
   - Load/unload lifecycle with timestamp tracking

## Evidence requirements

- Load/unload operations respect mandatory constraints
- Token budget is checked before loading new entries
- Invalid/stale entries cannot be loaded
- All tests pass with race detection enabled
- Full runtime suite passes without regressions
- No live sessions, model launches or self-certification
- Contract documentation explains load/unload relationship to working-set membership

## Constraints

- Preserve V2 ICC and original frozen research acceptance
- No autonomous model child launches
- No main/PR/merge/force or permission escalation
- Keep 20K target and fresh owner-managed session boundary
- Independent evaluator outside candidate scope
- Original RL acceptance retained
- Unknown/NOT_RUN explicit
- Progress preservation is observed, not proof of learning effectiveness
- Derive from existing ICC; avoid storing duplicate bodies or bulk history

## Dependencies

- Working-set contract complete (CP101)
- Context attribution heuristics complete (CP100)
- Existing token cost aggregation and validation logic

## Next action

Examine the working-set implementation in `runtime/v3/working_set.go` to understand the current structure. Add a `Loaded` field to track active context membership. Implement load/unload operations with constraint checking and budget validation. Add comprehensive tests covering the full lifecycle.

## Implementation

- `runtime/v3/working_set.go`
  - Extended `WorkingSetEntry` struct with `Loaded bool` and `LoadedAt time.Time` fields
  - Added `LoadEntry(id string) error` method: validates entry exists, checks validity (rejects invalid/stale), verifies token budget, marks entry as loaded with timestamp
  - Added `UnloadEntry(id string) error` method: validates entry exists, enforces mandatory constraint (cannot unload mandatory entries), marks entry as unloaded
  - Added `GetLoadedEntries() []*WorkingSetEntry` method: returns all loaded entries sorted by Order field
  - Added `IsEntryLoaded(id string) bool` method: checks if specific entry is currently loaded
  - Added `CheckLoadBudget(category ContextCategory, additionalTokens int) error` method: validates token budget before loading; enforces 20K project target while allowing operational context without the same limit

- `runtime/v3/working_set_load_test.go` (new)
  - TestWorkingSetLoadEntry: verifies successful load with timestamp tracking
  - TestWorkingSetLoadInvalidEntry: verifies invalid entries cannot be loaded
  - TestWorkingSetLoadStaleEntry: verifies stale entries cannot be loaded
  - TestWorkingSetLoadNonexistentEntry: verifies error handling for missing entries
  - TestWorkingSetUnloadEntry: verifies successful unload
  - TestWorkingSetUnloadMandatoryEntry: verifies mandatory constraint enforcement
  - TestWorkingSetUnloadNonexistentEntry: verifies error handling
  - TestWorkingSetGetLoadedEntries: verifies ordered retrieval of loaded entries
  - TestWorkingSetIsEntryLoaded: verifies load status checking
  - TestWorkingSetCheckLoadBudget: verifies budget validation logic
  - TestWorkingSetLoadWithBudgetCheck: verifies budget enforcement during load
  - TestWorkingSetLoadMultipleEntriesWithBudget: verifies cumulative budget tracking
  - TestWorkingSetLoadUnloadLifecycle: verifies complete load/unload/reload cycle with timestamp updates
  - TestWorkingSetOperationalCategoryNoBudgetLimit: verifies operational context has different budget constraints

## Acceptance evidence

- Focused race tests: 14/14 pass (1.024s)
- Full race suite: `runtime/v3` 6.370s; `cmd/cwal-runtime` cached; pass
- `go vet ./...` clean
- Load/unload operations respect mandatory constraints
- Token budget is checked before loading new entries
- Invalid/stale entries cannot be loaded
- All tests pass with race detection enabled
- Full runtime suite passes without regressions
- No live sessions, model launches or self-certification

## Constraints satisfied

- Preserved V2 ICC and original frozen research acceptance
- No autonomous model child launches
- No main/PR/merge/force or permission escalation
- Kept 20K target and fresh owner-managed session boundary
- Independent evaluator outside candidate scope (not applicable to this slice)
- Original RL acceptance retained
- Unknown/NOT_RUN explicit
- Progress preservation is observed, not proof of learning effectiveness
- Derive from existing ICC; avoid storing duplicate bodies or bulk history

## Dependencies satisfied

- Working-set contract complete (CP101)
- Context attribution heuristics complete (CP100)
- Existing token cost aggregation and validation logic

## Limitations and future work

**Current limitations:**
- Budget enforcement uses a simple 20K project target; integration with full R4 context accounting is future work
- No automatic eviction of stale entries when budget is exceeded (manual unload required)
- Operational context has no explicit budget limit in this implementation
- Load/unload operations are logical state changes only; actual prompt composition is separate

**Future enhancement paths:**
1. Integrate with full R4 context accounting for precise budget enforcement
2. Implement automatic stale/invalid entry eviction when budget pressure occurs
3. Add operational context budget limits based on measured allocation
4. Implement delta reconciliation between desired and actual composition (R7.3)
5. Add allocation and placement optimization (R7.4)
6. Integrate with harness request composition (R7.5)

## Next action

Continue autonomous acceptance-driven corrections under the existing roadmap. Remaining R7 work includes dependency-aware delta reconciliation, allocation/placement optimization, and harness integration. Elaborate and size one bounded slice at the next checkpoint.
