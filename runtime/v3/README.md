# CWAL Runtime — Standalone Executable Entry Point

**Version:** 0.1.0  
**Date:** 2026-12-12  
**Package:** V3-P001  
**Status:** IMPLEMENTED — Integration validation required

## Overview

The CWAL runtime provides a standalone executable entry point that integrates the existing R1–R5 Go runtime components into a unified operational system. This implementation addresses the CP32 finding that tool repetition remains uncontrolled because the implemented Go controller and watchdog are not yet governing actual OpenCode execution.

**Release default:** the CWAL release bundle (`release/`) installs V3 as the default governance for newly initialized downstream packages; explicit V1/V2 and unfinished version pins are preserved and never auto-migrated.

## Architecture

The runtime integrates five core components:

1. **Controller (R1)** — Deterministic state machine with authority validation
2. **OpenCode Adapter (R2)** — Integration with OpenCode v2.2.5 API
3. **Watchdog (R3)** — Independent non-LLM monitoring and loop detection
4. **Context Budget Enforcer (R4)** — Session-attributed occupancy tracking
5. **Atomic Checkpoint System (R5)** — Coherent state/task/handoff publication

## Command-Line Interface

### Build

```bash
cd runtime/v3
go build ./cmd/cwal-runtime
```

### Usage

```bash
./cwal-runtime [flags]
```

### Flags

| Flag | Default | Description |
|------|---------|-------------|
| `-package` | `V3-P001` | Package ID |
| `-branch` | `v3-preparation` | Target branch |
| `-upstream` | `origin/v3-preparation` | Trusted upstream |
| `-target-tokens` | `20000` | Context budget target tokens |
| `-warning-tokens` | `16000` | Context budget warning threshold |
| `-max-retries` | `3` | Maximum retry attempts |
| `-dry-run` | `false` | Dry run mode (no actual execution) |
| `-verbose`, `-v` | `false` | Verbose logging |
| `-version` | — | Show version and exit |

### Examples

**Dry run validation:**
```bash
./cwal-runtime -dry-run -verbose
```

**Full execution with custom budget:**
```bash
./cwal-runtime -target-tokens 25000 -warning-tokens 20000
```

**Version check:**
```bash
./cwal-runtime -version
```

## Execution Phases

The runtime executes six phases in sequence:

1. **RECONCILE** — Git status check and upstream fetch
2. **LOAD_CURRENT** — Extract CURRENT task from state.md
3. **CHECK_AUTHORITY** — Validate authority level (fail closed on unknown)
4. **EXECUTE_MICROTASK** — Execute with context budget enforcement
5. **VERIFY** — Verify session quiescence and results
6. **CHECKPOINT_PUBLISH** — Atomic checkpoint with remote SHA verification

## Integration Validation

### Dry Run Mode

The `-dry-run` flag validates all component integrations without launching actual model sessions:

- Controller state machine validation
- OpenCode adapter service discovery
- Watchdog cycle detection testing
- Context budget enforcer tracking
- Checkpoint system creation

**This is the required validation step before any live managed-session trial.**

### Deterministic Tests

All existing R1–R5 tests must pass:

```bash
cd runtime/v3
go test ./... -v
```

Expected coverage: ≥70% across all components.

## Safety Constraints

The runtime enforces all V3-P001 safety constraints:

- **No autonomous model child launches** — Owner manually opens fresh sessions
- **Single writer enforcement** — Only one writer at a time
- **Fail closed on unknown authority** — Cannot proceed with UNKNOWN authority
- **Context budget enforcement** — Fail closed when telemetry unknown
- **Independent review gate** — R6 trials require independent review (cannot be bypassed)
- **No force operations** — No main/PR/merge/force or permission escalation

## Current Status

### Implemented

✅ Standalone executable entry point  
✅ Integration of all R1–R5 components  
✅ Command-line interface with configuration flags  
✅ Dry run validation mode  
✅ Six-phase execution pipeline  
✅ Atomic checkpoint publication  

### Pending Validation

⏳ Deterministic integration tests  
⏳ Recorded session event validation  
⏳ Live managed-session trial (requires independent review gate)  

## Relationship to R6

This runtime implementation is a prerequisite for R6 controlled methodology training. The CP32 independent review identified that the Go controller and watchdog were not yet governing actual OpenCode execution, leading to uncontrolled tool repetition.

**R6 Status:** BLOCKED_INDEPENDENT_REVIEW  
**Required before R6 trial:** Runtime integration validation with deterministic tests and recorded session events.

## Evidence Preservation

All runtime execution produces:

- Checkpoint data with coherent state/task/handoff
- Git SHA verification (local and remote)
- Context budget tracking per session
- Watchdog cycle detection logs
- Recovery logs for crash scenarios

Evidence is preserved in Git with provenance and negative controls.

## Next Steps

1. **Implement integration tests** — Validate component interactions deterministically
2. **Record session events** — Capture actual OpenCode session telemetry
3. **Validate dry run mode** — Ensure all validations pass without live sessions
4. **Request independent review** — Submit runtime for R6 independent review gate
5. **Execute controlled trial** — Only after independent review approval

## References

- `planning/V3-RUNTIME-FIRST-ROADMAP.md` — Runtime-first roadmap
- `research/v3/learning/R6-INDEPENDENT-REVIEW.md` — CP32 independent review findings
- `workflow/v2/tasks/V3-P001-R6.md` — R6 task record
- `runtime/v3/` — Go runtime implementation (R1–R5)

---

**Authority:** This implementation is authorized under V3-P001 armed autonomous execution. No autonomous model child launches, no service restarts, no permission escalation. Independent review gate remains binding for R6 trials.