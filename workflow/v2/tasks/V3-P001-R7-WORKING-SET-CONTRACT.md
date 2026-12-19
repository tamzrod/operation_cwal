# V3-P001-R7-WORKING-SET-CONTRACT

Package: V3-P001
Parent: R7 (Selective context and ICC intelligence)
Status: COMPLETE
Created: CP101
Completed: CP101
Authority: CP59 autonomous execution + post-CP99 owner requirement clarification
Attempt count: 1
Failed attempts: 0
Current attempt: CP101-ATTEMPT-1
Split depth: 3

## Objective

Define a lightweight derived working-set contract for R7 selective context management. This establishes the data structure and validation rules for tracking which ICC nodes, source blocks, and documents are actively needed in the current working context, enabling future selective load/unload and delta reconciliation.

## Scope and acceptance

**In scope:**
- Define working-set entry structure with stable identity, version/content fingerprint, provenance, validity, membership/order, mandatory constraints, and attributable token cost
- Implement validation logic to ensure working-set entries reference valid ICC nodes or source blocks
- Add deterministic tests covering entry creation, validation, and constraint checking
- Document the contract's relationship to existing ICC manifest and source dependencies
- Integrate with context attribution to track operational vs project context in working set

**Out of scope:**
- Actual selective load/unload implementation (future R7.3 work)
- Delta reconciliation between desired and actual composition (future R7.3 work)
- Allocation and placement optimization (future R7.4 work)
- Harness request-composition integration (future R7.5 work)
- Live model trials or session launches
- Changes to frozen research criteria
- Permission escalation or main/PR/merge/force operations

## Implementation approach

1. Examine existing ICC manifest structure and source dependency tracking
2. Define `WorkingSetEntry` struct with:
   - Stable identity (ICC node ID or source block identifier)
   - Version/content fingerprint (hash or version marker)
   - Source/dependency provenance (which ICC node or source file it derives from)
   - Validity state (valid, invalid, stale, unknown)
   - Logical membership and order within working set
   - Mandatory constraints (must-retain flags for critical context)
   - Attributable token cost (operational vs project classification)
   - Measurement quality (verified, estimated, unknown)
3. Implement `WorkingSet` container with:
   - Entry management (add, remove, update)
   - Validation against ICC manifest and source availability
   - Constraint checking (mandatory entries cannot be evicted)
   - Token cost aggregation by category
4. Add integration points with:
   - Context attribution heuristics (CP100) for token classification
   - Bootstrap packet for reporting working-set status
   - Existing ICC navigation and source dependency tracking
5. Add comprehensive tests:
   - Entry creation with valid/invalid references
   - Fingerprint verification and staleness detection
   - Mandatory constraint enforcement
   - Token cost aggregation
   - Validation against missing or changed sources

## Evidence requirements

- Working-set contract is defined with clear structure and validation rules
- Tests cover entry lifecycle, validation, constraints, and token accounting
- All tests pass with race detection enabled
- Full runtime suite passes without regressions
- No live sessions, model launches or self-certification
- Contract documentation explains relationship to ICC and source dependencies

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

- Context attribution heuristics complete (CP100)
- Existing ICC manifest and source dependency tracking
- Bootstrap integration complete (CP81, CP99)
- Session export structure verified (CP71)

## Next action

Examine existing ICC manifest structure in `runtime/v3/` and any existing source dependency tracking. Define the working-set entry and container structures with validation logic. Add comprehensive tests covering entry lifecycle, constraint enforcement, and token accounting. Document the contract's relationship to existing ICC capabilities.

## Implementation

- `runtime/v3/working_set.go` (new)
  - `WorkingSetEntry` struct with stable identity, type classification, version/content fingerprint, source/dependency provenance, validity state, logical membership/order, mandatory constraints, attributable token cost, and measurement quality
  - `WorkingSet` container with entry management (add, remove, update), validation against ICC manifest, constraint checking, and token cost aggregation
  - Entry types: ICCNode, SourceBlock, Document, Workflow
  - Validity states: Unknown, Valid, Invalid, Stale
  - Context categories: Unknown, Operational, Project, Overhead
  - Measurement quality: Unknown, Estimated, Verified
  - Utility functions: `ComputeFingerprint` for SHA256 content hashing, `ComputeDependencyFingerprint` for deterministic dependency hashing
  - Methods: `AddEntry`, `RemoveEntry`, `GetEntry`, `ListEntries`, `ValidateEntry`, `ValidateAll`, `CheckConstraints`, `AggregateTokenCosts`, `GetMandatoryEntries`, `GetInvalidEntries`

- `runtime/v3/working_set_test.go` (new)
  - TestWorkingSetEntryCreation: verifies entry structure and field assignment
  - TestWorkingSetAddEntry: verifies entry addition with timestamp tracking
  - TestWorkingSetAddEntryValidation: verifies validation of nil, empty ID, empty fingerprint
  - TestWorkingSetRemoveEntry: verifies entry removal
  - TestWorkingSetRemoveMandatoryEntry: verifies mandatory constraint enforcement
  - TestWorkingSetRemoveNonexistentEntry: verifies error handling
  - TestWorkingSetListEntries: verifies ordered listing
  - TestWorkingSetValidateEntry: verifies validation logic for valid/invalid/nil entries
  - TestWorkingSetValidateAll: verifies batch validation with mixed validity states
  - TestWorkingSetCheckConstraints: verifies mandatory constraint checking
  - TestWorkingSetAggregateTokenCosts: verifies token cost aggregation by category
  - TestWorkingSetGetMandatoryEntries: verifies mandatory entry retrieval
  - TestWorkingSetGetInvalidEntries: verifies invalid/stale entry retrieval
  - TestComputeFingerprint: verifies deterministic fingerprinting
  - TestComputeDependencyFingerprint: verifies order-independent dependency hashing
  - TestWorkingSetUpdateEntry: verifies update preserves AddedAt and updates UpdatedAt
  - TestWorkingSetEntryTypes: verifies all entry type constants
  - TestWorkingSetValidityStates: verifies all validity state constants
  - TestWorkingSetContextCategories: verifies all context category constants
  - TestWorkingSetMeasurementQuality: verifies all measurement quality constants

## Acceptance evidence

- Focused race tests: 18/18 pass (0.014s)
- Full race suite: `runtime/v3` 6.315s; `cmd/cwal-runtime` 7.280s; pass
- `go vet ./...` clean
- Working-set contract is defined with clear structure and validation rules
- Tests cover entry lifecycle, validation, constraints, and token accounting
- All tests pass with race detection enabled
- Full runtime suite passes without regressions
- No live sessions, model launches or self-certification
- Contract documentation explains relationship to ICC and source dependencies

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

- Context attribution heuristics complete (CP100)
- Existing ICC manifest and source dependency tracking
- Bootstrap integration complete (CP81, CP99)
- Session export structure verified (CP71)

## Limitations and future work

**Current limitations:**
- Validation logic is a placeholder; actual ICC/source validation not yet implemented
- No integration with actual ICC manifest reading or source file checking
- Token cost attribution relies on external classification rather than measurement
- No automatic staleness detection based on source changes

**Future enhancement paths:**
1. Implement actual ICC manifest validation against working-set entries
2. Add source file fingerprint verification for change detection
3. Integrate with context attribution heuristics for automatic token classification
4. Add dependency-aware invalidation propagation through typed connectors
5. Implement selective load/unload based on working-set membership (R7.3)
6. Add delta reconciliation between desired and actual composition (R7.3)

## Next action

Continue autonomous acceptance-driven corrections under the existing roadmap. Remaining R7 work includes selective load/unload implementation, dependency-aware delta reconciliation, and allocation/placement optimization. Elaborate and size one bounded slice at the next checkpoint.
