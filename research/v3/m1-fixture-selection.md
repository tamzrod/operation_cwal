# V3-P001-M1: Fixture Selection and Implementation

**Package:** V3-P001  
**Task ID:** V3-P001-M1  
**Status:** IN_PROGRESS  
**Date:** 2026-12-12  

## Candidate Evaluation

### Criteria (from roadmap)
1. Deterministic offline tests
2. Dependent microtasks (can be broken into steps)
3. Bounded runtime (< 5 minutes per full run)
4. No credentials or external dependencies
5. Resettable inputs (clean state between runs)
6. Supports restart recovery testing

### Candidate 1: Go CLI Job Queue (Proposed in Roadmap)

**Description:** Simple job queue system with persistence, validation, and restart recovery.

**Pros:**
- ✅ Well-defined scope (job submission, processing, persistence)
- ✅ Natural microtask decomposition (add job, validate, process, persist, recover)
- ✅ Deterministic behavior with fixed inputs
- ✅ No external dependencies (pure Go stdlib)
- ✅ Easy to reset (delete data files)
- ✅ Supports restart recovery (persist state, reload on start)
- ✅ Bounded runtime (simple operations)

**Cons:**
- ⚠️ Requires Go toolchain (need to verify availability)
- ⚠️ May be too simple for testing complex failure scenarios

**Complexity:** Low-Medium  
**Estimated Implementation Time:** 2-3 hours  
**Test Coverage Potential:** High (clear success/failure paths)

### Candidate 2: Python Task Scheduler

**Description:** Simple task scheduler with cron-like functionality.

**Pros:**
- ✅ Python already available (tests running)
- ✅ Familiar syntax for testing
- ✅ Can simulate time-based triggers

**Cons:**
- ❌ Time-based logic introduces non-determinism
- ❌ Harder to make fully deterministic
- ❌ May require mocking time (complexity)
- ⚠️ Less natural fit for restart recovery testing

**Complexity:** Medium  
**Estimated Implementation Time:** 3-4 hours  
**Test Coverage Potential:** Medium (time mocking complexity)

### Candidate 3: File Processing Pipeline

**Description:** Multi-stage file processing pipeline with validation.

**Pros:**
- ✅ Clear stage decomposition
- ✅ Natural failure points for testing
- ✅ Deterministic with fixed inputs

**Cons:**
- ⚠️ May require sample data files (storage overhead)
- ⚠️ Less natural for restart recovery (stateless by nature)
- ⚠️ Pipeline stages may be too independent

**Complexity:** Medium  
**Estimated Implementation Time:** 2-3 hours  
**Test Coverage Potential:** Medium

## Selection Decision

**Selected:** Candidate 1 - Go CLI Job Queue

**Rationale:**
1. **Best fit for restart recovery:** Natural persistence model aligns with CWAL checkpoint/resume testing
2. **Deterministic:** No time dependencies, pure function behavior
3. **Bounded scope:** Well-defined operations easy to test exhaustively
4. **Resettable:** Simple file-based state makes clean resets trivial
5. **Microtask alignment:** Natural decomposition matches CWAL task structure
6. **Failure injection friendly:** Clear points for injecting errors (validation, persistence, processing)

**Implementation Plan:**
1. Create Go module in `research/v3/fixtures/job-queue/`
2. Implement core features:
   - Job submission with validation
   - Job processing (simulated work)
   - State persistence (JSON file)
   - Restart recovery (load and continue)
   - Error handling and reporting
3. Write comprehensive test suite
4. Freeze fixture revision
5. Document reset procedure

## Implementation Structure

```
research/v3/fixtures/job-queue/
├── go.mod
├── main.go           # CLI entry point
├── queue.go          # Job queue logic
├── storage.go        # Persistence layer
├── validation.go     # Input validation
├── recovery.go       # Restart recovery
├── *_test.go         # Test suite
└── README.md         # Fixture documentation
```

## Next Steps

1. Verify Go toolchain availability
2. Implement fixture components
3. Write and freeze test suite
4. Commit and pin fixture revision
5. Document reset procedure
6. Verify deterministic behavior across multiple runs

**Target Completion:** This session or next checkpoint