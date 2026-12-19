# CP33 — Runtime Integration Implementation

**Date:** 2026-12-12  
**Checkpoint:** 33  
**Package:** V3-P001  
**Status:** IMPLEMENTED — Validation required before R6 trial

## Summary

Implemented standalone executable runtime entry point integrating R1–R5 Go runtime components to address CP32 finding that tool repetition remains uncontrolled because the implemented Go controller and watchdog are not yet governing actual OpenCode execution.

## Implementation

### Standalone Executable

**Location:** `runtime/v3/cmd/cwal-runtime/main.go`

The runtime provides a command-line executable that integrates:
- **Controller (R1)** — Deterministic state machine with authority validation
- **OpenCode Adapter (R2)** — OpenCode v2.2.5 API integration
- **Watchdog (R3)** — Independent non-LLM monitoring and loop detection
- **Context Budget Enforcer (R4)** — Session-attributed occupancy tracking
- **Atomic Checkpoint System (R5)** — Coherent state/task/handoff publication

### Command-Line Interface

```bash
./cwal-runtime [flags]
```

**Flags:**
- `-package` — Package ID (default: V3-P001)
- `-branch` — Target branch (default: v3-preparation)
- `-upstream` — Trusted upstream (default: origin/v3-preparation)
- `-target-tokens` — Context budget target (default: 20000)
- `-warning-tokens` — Warning threshold (default: 16000)
- `-max-retries` — Maximum retry attempts (default: 3)
- `-dry-run` — Dry run mode for validation
- `-verbose`, `-v` — Verbose logging
- `-version` — Show version

### Execution Pipeline

Six-phase deterministic execution:

1. **RECONCILE** — Git status check and upstream fetch
2. **LOAD_CURRENT** — Extract CURRENT task from state.md
3. **CHECK_AUTHORITY** — Validate authority (fail closed on unknown)
4. **EXECUTE_MICROTASK** — Execute with context budget enforcement
5. **VERIFY** — Verify session quiescence and results
6. **CHECKPOINT_PUBLISH** — Atomic checkpoint with remote SHA verification

### Dry Run Validation Mode

The `-dry-run` flag validates all component integrations without launching actual model sessions:

- Controller state machine validation
- OpenCode adapter service discovery
- Watchdog cycle detection testing
- Context budget enforcer tracking
- Checkpoint system creation

**This is the required validation step before any live managed-session trial.**

## Testing

### Unit Tests

**Location:** `runtime/v3/cmd/cwal-runtime/main_test.go`

Tests implemented:
- CURRENT task extraction from state.md
- Authority level extraction and parsing
- Configuration defaults validation
- State file path construction
- Integration tests with actual state.md (when available)

**Results:** All tests passing

### Coverage

- Runtime package: 68.9% coverage
- Command package: 12.1% coverage (integration tests skipped in test environment)
- Combined: 53.9% total coverage

### Existing R1–R5 Tests

All existing tests continue to pass:
```bash
cd runtime/v3 && go test ./...
```

## Safety Constraints Enforced

The runtime enforces all V3-P001 safety constraints:

✅ **No autonomous model child launches** — Owner manually opens fresh sessions  
✅ **Single writer enforcement** — Only one writer at a time  
✅ **Fail closed on unknown authority** — Cannot proceed with UNKNOWN authority  
✅ **Context budget enforcement** — Fail closed when telemetry unknown  
✅ **Independent review gate** — R6 trials require independent review (cannot be bypassed)  
✅ **No force operations** — No main/PR/merge/force or permission escalation  

## Relationship to R6

### CP32 Finding Addressed

CP32 independent review identified that the Go controller and watchdog were not yet governing actual OpenCode execution, leading to uncontrolled tool repetition. This implementation provides the operational integration layer.

### R6 Status

**R6 Status:** BLOCKED_INDEPENDENT_REVIEW  
**Prerequisite:** Runtime integration validation with deterministic tests and recorded session events

The runtime implementation is a prerequisite for R6 controlled methodology training, but does not bypass the independent review gate.

## Evidence Preservation

All runtime execution produces:

- Checkpoint data with coherent state/task/handoff
- Git SHA verification (local and remote)
- Context budget tracking per session
- Watchdog cycle detection logs
- Recovery logs for crash scenarios

Evidence is preserved in Git with provenance and negative controls.

## Next Steps

### Required Before R6 Trial

1. **Deterministic integration tests** — Validate component interactions without live sessions
2. **Recorded session event validation** — Capture and validate actual OpenCode session telemetry
3. **Dry run mode validation** — Ensure all validations pass in dry run mode
4. **Independent review submission** — Submit runtime for R6 independent review gate
5. **Controlled trial execution** — Only after independent review approval

### Not Authorized Yet

❌ Live managed-session trial  
❌ Autonomous model child launches  
❌ Bypassing independent review gate  

## Files Created

- `runtime/v3/cmd/cwal-runtime/main.go` — Standalone executable entry point
- `runtime/v3/cmd/cwal-runtime/main_test.go` — Unit tests for runtime
- `runtime/v3/README.md` — Runtime documentation

## Authority

This implementation is authorized under V3-P001 armed autonomous execution (CP27 owner authorization). No autonomous model child launches, no service restarts, no permission escalation. Independent review gate remains binding for R6 trials.

---

**Status:** Implementation complete. Validation required before R6 trial execution.