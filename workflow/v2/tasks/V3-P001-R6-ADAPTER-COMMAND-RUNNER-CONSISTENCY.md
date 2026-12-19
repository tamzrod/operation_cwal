# V3-P001-R6-ADAPTER-COMMAND-RUNNER-CONSISTENCY

**Package:** V3-P001  
**Parent:** V3-P001-R6 (Resume controlled methodology training)  
**Type:** Defect correction / consistency improvement  
**Status:** COMPLETE  
**Attempt:** 1  
**Completed:** CP76  

## Objective

Fix inconsistent command execution pattern in `OpenCodeAdapter` where `DiscoverService` and `ListSessions` use `exec.Command` directly instead of the injected command runner abstraction. This breaks testability and violates the dependency injection pattern used throughout the rest of the adapter.

## Defect Description

In `runtime/v3/opencode_adapter.go`:
- Line 149: `DiscoverService` uses `exec.Command("opencode", "service", "status")` directly
- Line 223: `ListSessions` uses `exec.Command("opencode", "session", "list")` directly

However, other methods like `ExportSession`, `runCommand`, and `runCommandContext` properly use the injected command runner when available:
```go
if a.commandRunner != nil {
    return a.commandRunner.Run(cmdStr)
}
cmd := exec.Command("opencode", args...)
```

This inconsistency means:
1. Tests cannot mock service discovery or session listing
2. The dependency injection pattern is broken for these methods
3. Testing becomes difficult or impossible for code paths that use these methods

## Acceptance Criteria

1. ✅ `DiscoverService` uses the command runner abstraction when available
2. ✅ `ListSessions` uses the command runner abstraction when available
3. ✅ Both methods fall back to `exec.Command` when no runner is injected (production behavior)
4. ✅ All existing tests continue to pass
5. ✅ New tests verify that mocked command runners are used for these methods

## Required Tests

1. ✅ **TestDiscoverServiceWithMockRunner**: Verify service discovery uses injected command runner
2. ✅ **TestListSessionsWithMockRunner**: Verify session listing uses injected command runner
3. ✅ **Existing tests**: All adapter tests must continue to pass (regression check)

## Implementation Approach

Refactored `DiscoverService` and `ListSessions` to follow the same pattern as other adapter methods:
1. Check if `a.commandRunner != nil`
2. If yes, use `a.commandRunner.Run(cmdStr)` with properly formatted command string
3. If no, fall back to `exec.Command("opencode", args...)` for production use

## Scope Boundaries

- **In scope**: `runtime/v3/opencode_adapter.go` command execution consistency
- **Out of scope**: Changes to adapter contracts, controller logic, or watchdog behavior
- **Authority**: ARMED_AUTONOMOUS under V3-P001 runtime-first roadmap
- **Safety**: No live sessions, model launches, or permission escalation

## Dependencies

None. This is an independent consistency improvement within the existing adapter infrastructure.

## Risk Assessment

**Low risk**: Pure refactoring to use existing abstraction pattern. No semantic changes to production behavior (fallback to exec.Command preserved). Improves testability without changing runtime behavior.

## Completion Evidence

- **Implementation**: Refactored `DiscoverService` and `ListSessions` in `runtime/v3/opencode_adapter.go` to use command runner abstraction
- **Test coverage**: Created `opencode_adapter_command_runner_test.go` with 4 test functions verifying mock runner usage and fallback behavior
- **Regression check**: All existing tests pass (5.044s full suite)
- **Consistency**: Both methods now follow the same pattern as `ExportSession`, `runCommand`, and `runCommandContext`
- **Attempt**: 1/1, failures 0
- **Parent R6 failures**: 5 preserved (no reset)