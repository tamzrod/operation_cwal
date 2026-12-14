# V3-P001-R6-BOOTSTRAP-INTEGRATION-VALIDATION

Package: V3-P001
Parent: R6 (Resume controlled methodology training)
Status: PROMOTED
Created: CP99
Authority: CP59 autonomous execution + post-CP79 deterministic bootstrap requirement
Attempt count: 0
Failed attempts: 0
Current attempt: (none)
Split depth: 3

## Objective

Validate that the bootstrap CLI entry point (`--bootstrap` flag) works end-to-end in a production scenario without invoking the full runtime execution path. This is the bounded integration validation required by the roadmap owner requirement before the bootstrap can replace the existing V2 entry path.

## Scope and acceptance

**In scope:**
- Verify `--bootstrap` flag invokes `v3.Bootstrap` exactly once
- Verify READY packet is emitted as JSON with all required fields
- Verify BLOCKED packet is emitted with precise reason when prerequisites fail
- Verify no intermediate LLM reasoning or model-driven mechanical analysis occurs
- Verify bootstrap performs bounded internal operations (Git reconciliation, state read, authority check, context payload assembly)
- Measure elapsed time and tool calls for the bootstrap path
- Compare against existing V2 entry path using comparable inputs (if feasible without live sessions)
- Add deterministic integration tests covering production CLI invocation

**Out of scope:**
- Live model trials or session launches
- Replacing the existing V2 entry path (requires independent validation gate)
- ICC bootstrap or semantic map creation
- Dynamic context allocation or selective unloading
- Changes to frozen research criteria
- Permission escalation or main/PR/merge/force operations

## Implementation approach

1. Add integration test that invokes `main()` with `--bootstrap` flag in a controlled environment
2. Verify the test captures stdout and confirms JSON packet structure
3. Test both READY and BLOCKED scenarios using fixture repositories
4. Measure elapsed time for bootstrap execution
5. Document tool call count (should be minimal: Git status, state read, file existence checks)
6. Compare against V2 entry path if deterministic comparison is feasible

## Evidence requirements

- Integration test proves `--bootstrap` invokes exactly one `v3.Bootstrap` call
- READY packet contains: status, repository, branch, checkpoint, current objective, authority, context payload references, budget info, capacity info, freshness timestamp
- BLOCKED packet contains precise reason (dirty tree, diverged, missing state, etc.)
- No model-driven analysis occurs during bootstrap
- Elapsed time measured and reported
- Tool call count measured and reported
- All tests pass with race detection enabled
- Full runtime suite passes without regressions

## Constraints

- Preserve V2 ICC and original frozen research acceptance
- No autonomous model child launches
- No main/PR/merge/force or permission escalation
- Keep 20K target and fresh owner-managed session boundary
- Independent evaluator outside candidate scope
- Original RL acceptance retained
- Unknown/NOT_RUN explicit
- Progress preservation is observed, not proof of learning effectiveness

## Dependencies

- Bootstrap CLI wiring complete (CP99)
- Bootstrap implementation complete (CP81–CP98)
- Existing R1-R6 runtime capabilities

## Next action

Inspect `cmd/cwal-runtime/main.go` to understand the current `main()` structure. Add integration test that invokes bootstrap mode with fixture repositories. Verify packet structure, measure elapsed time and tool calls. Document findings and compare against V2 entry path if feasible.