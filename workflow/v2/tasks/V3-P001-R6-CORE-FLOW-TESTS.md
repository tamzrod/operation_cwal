# V3-P001-R6-CORE-FLOW-TESTS

**Package:** V3-P001  
**Parent:** R6 (Resume controlled methodology training)  
**Status:** COMPLETE  
**Attempt:** 1/3  
**Created:** CP84  
**Completed:** CP84  
**Authority:** CP59 autonomous execution covers approved runtime-first roadmap

## Objective

Improve test coverage for core execution flow functions in `runtime/v3/cmd/cwal-runtime/main.go` that currently have low coverage: `loadCurrentTask()` (41.7%), `checkAuthority()` (45.5%), `verify()` (23.1%), and `checkpointAndPublish()` (21.4%). These functions represent critical parts of the execution flow and would benefit from more comprehensive deterministic testing.

## Scope

### In scope
- Add deterministic tests for currently under-covered functions:
  - `loadCurrentTask()` - improve coverage beyond basic error handling
  - `checkAuthority()` - improve coverage beyond basic error handling  
  - `verify()` - test verification logic with various session states
  - `checkpointAndPublish()` - test checkpoint publication with various states
- Use existing test patterns from CP82 and CP83
- Mock external dependencies for deterministic testing
- Ensure tests are race-safe and follow existing test conventions
- Focus on testing business logic rather than just error paths

### Out of scope
- Changing production code behavior
- Adding new features or functionality
- Testing `main()` function (entry point, difficult to test meaningfully)
- Testing `parseFlags()` (global state issues make isolated testing problematic)
- Live Git operations or actual session management
- Integration with external services

## Acceptance Criteria

1. **Coverage improvement:** Increase cmd/cwal-runtime coverage from 58.3% to at least 65%
2. **Deterministic tests:** All new tests pass consistently without external dependencies
3. **Race safety:** Tests pass with race detection enabled
4. **Existing tests preserved:** All existing tests continue to pass
5. **Code quality:** `go vet` and `gofmt` remain clean
6. **Evidence preservation:** Actual test results, coverage metrics and source provenance recorded

## Implementation Plan

### Phase 1: Analyze current test gaps (bounded)
- Review existing tests for loadCurrentTask, checkAuthority, verify, checkpointAndPublish
- Identify specific code paths that are not covered
- Determine appropriate test fixtures and mocks for each function

### Phase 2: Implement loadCurrentTask tests (bounded)
- Test successful task loading with valid state files
- Test various state file formats and edge cases
- Test error handling for malformed state files

### Phase 3: Implement checkAuthority tests (bounded)
- Test successful authority validation with different authority levels
- Test authority parsing and validation logic
- Test error handling for invalid or missing authority

### Phase 4: Implement verify tests (bounded)
- Test verification logic with various session states
- Test quiescence verification with mocked adapter
- Test error handling for verification failures

### Phase 5: Implement checkpointAndPublish tests (bounded)
- Test checkpoint creation and publication with various states
- Test error handling for publication failures
- Test integration with checkpoint system

### Phase 6: Integration verification (bounded)
- Run full test suite with race detection
- Verify coverage improvement metrics
- Ensure no regressions in existing functionality

## Constraints

- **Authority:** CP59 autonomous execution, no routine approval needed
- **Safety:** No live Git operations, actual sessions, or external service calls
- **Testing:** Deterministic fixtures only, mocked dependencies
- **Publication:** Non-force commits to v3-preparation branch only
- **Context:** 20K target, 16K warning thresholds remain in force
- **Single writer:** Preserve existing single-writer enforcement

## Dependencies

- CP83: Orchestration test coverage (complete)
- CP82: Execution flow test coverage (complete)
- Existing test infrastructure and patterns
- Mock implementations for component interfaces

## Risk Assessment

**Low risk:** This is additive test work that doesn't modify production code. Tests can be developed incrementally with continuous verification.

**Mitigation:** 
- Preserve all existing behavior unchanged
- Test each function independently before integration
- Use existing test patterns and fixtures
- Record evidence at each phase boundary

## Next Action

COMPLETE at CP84 (db9308c). Reported CLI coverage 66.2%; full suite 7.208s. Independent rerun NOT_RUN. No repeat of completed phases. Continue via authoritative CURRENT in state.md.
