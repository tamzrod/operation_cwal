# V3-P001-R6-CONFIGURATION-VALIDATION

**Package:** V3-P001  
**Parent:** V3-P001-R6 (Resume controlled methodology training)  
**Type:** Defect correction / defensive programming  
**Status:** COMPLETE  
**Attempt:** 1  
**Completed:** CP75  

## Objective

Add configuration validation to `NewRuntime` to fail fast on invalid parameters rather than allowing unexpected behavior later in execution. Currently, the runtime accepts any integer values for token targets and retry counts without validation.

## Defect Description

In `runtime/v3/cmd/cwal-runtime/main.go`, `NewRuntime` (lines 93-127) accepts configuration parameters without validation:
- `TargetTokens` could be negative or zero
- `WarningTokens` could be negative, zero, or >= TargetTokens
- `MaxRetries` could be negative

Invalid configuration would only fail later during execution (if at all), potentially causing confusing errors or unexpected behavior. The runtime should validate inputs at startup and fail fast with clear error messages.

## Acceptance Criteria

1. ✅ `NewRuntime` validates that `TargetTokens > 0`
2. ✅ `NewRuntime` validates that `WarningTokens > 0` and `WarningTokens < TargetTokens`
3. ✅ `NewRuntime` validates that `MaxRetries >= 0`
4. ✅ Invalid configuration returns clear, actionable error messages
5. ✅ All existing tests continue to pass
6. ✅ New tests verify validation behavior for invalid inputs

## Required Tests

1. ✅ **TestInvalidTargetTokens**: Verify negative/zero target tokens are rejected
2. ✅ **TestInvalidWarningTokens**: Verify negative/zero/warning>=target tokens are rejected
3. ✅ **TestInvalidMaxRetries**: Verify negative max retries are rejected
4. ✅ **TestValidConfiguration**: Verify valid configuration is accepted

## Implementation Approach

Added validation logic at the start of `NewRuntime`:
1. Check `config.TargetTokens > 0`, return error if not
2. Check `config.WarningTokens > 0 && config.WarningTokens < config.TargetTokens`, return error if not
3. Check `config.MaxRetries >= 0`, return error if not
4. Return descriptive errors with actual values for debugging

## Scope Boundaries

- **In scope**: `runtime/v3/cmd/cwal-runtime/main.go` configuration validation
- **Out of scope**: Changes to runtime execution logic, adapter contracts, or watchdog behavior
- **Authority**: ARMED_AUTONOMOUS under V3-P001 runtime-first roadmap
- **Safety**: No live sessions, model launches, or permission escalation

## Dependencies

None. This is an independent defensive programming improvement.

## Risk Assessment

**Low risk**: Pure validation addition with no semantic changes to execution logic. Fails fast on invalid inputs that would cause problems later anyway.

## Completion Evidence

- **Implementation**: Added configuration validation at start of `NewRuntime` in `runtime/v3/cmd/cwal-runtime/main.go`
- **Test coverage**: Created `configuration_validation_test.go` with comprehensive test cases for all validation rules
- **Regression check**: All existing tests pass (full suite)
- **Error messages**: Clear, actionable messages with actual values for debugging
- **Attempt**: 1/1, failures 0
- **Parent R6 failures**: 5 preserved (no reset)