# V3-P001-R6-BOOTSTRAP-ENTRY-POINT-VALIDATION

Package: V3-P001
Parent: R6 (Resume controlled methodology training)
Status: COMPLETE
Created: CP88
Authority: CP59 autonomous execution + post-CP79 owner requirement clarification
Attempt count: 1
Failed attempts: 0
Current attempt: CP88-ATTEMPT-1
Split depth: 3

## Objective

Implement deterministic fixture-based validation tests for the bootstrap entry point as specified in the V3-RUNTIME-FIRST-ROADMAP.md owner requirement (post-CP79). The bootstrap integration is functional (CP81, CP87) but lacks comprehensive deterministic fixture tests covering all required scenarios.

## Scope and acceptance

Per roadmap acceptance criteria:
> "Acceptance: deterministic fixture tests cover clean synchronized state, safely reconcilable upstream changes, dirty/divergent or unavailable repository, inconsistent/unknown authority, missing/stale context and budget/capacity failures."

**In scope:**
- Implement deterministic fixture-based tests for bootstrap entry point
- Mock Git commands to simulate various repository states without depending on actual repository
- Cover all required scenarios:
  - Clean synchronized state (READY)
  - Behind upstream (fast-forward possible)
  - Ahead of upstream (divergence requiring clarification)
  - Diverged (both ahead and behind)
  - Dirty working tree (BLOCKED)
  - No upstream configured (valid for local-only work)
  - Missing/unavailable repository (BLOCKED)
- Cover authority validation scenarios:
  - ARMED_AUTONOMOUS (READY)
  - OWNER_AUTHORIZED (READY)
  - READ_ONLY (BLOCKED - insufficient authority)
  - NONE (BLOCKED)
  - UNKNOWN/invalid (BLOCKED)
- Cover context/budget scenarios:
  - Missing telemetry (UNKNOWN, non-blocking)
  - Stale telemetry (UNKNOWN, non-blocking)
  - Fresh within budget (READY)
  - Fresh at warning threshold (READY with warning)
  - Fresh at/above target (BLOCKED - budget exceeded)
- Cover missing/stale context scenarios:
  - Missing state file (BLOCKED)
  - Missing CURRENT task (BLOCKED)
  - Invalid/malformed state content (BLOCKED)
- Preserve existing stop conditions and artifacts
- Fail closed on unresolved prerequisites
- Demonstrate bounded single-call entry-to-packet behavior

**Out of scope:**
- Changing bootstrap implementation logic (tests only)
- Live model trials or session launches
- Permission escalation
- Main/PR/merge/force operations
- Changes to frozen research criteria
- Independent integration validation (separate gate)

## Implementation approach

1. Create a mock command runner interface for Git operations
2. Implement fixture-based tests using the mock runner
3. Cover all required scenarios with deterministic inputs
4. Verify packet structure, status, and reason fields
5. Ensure tests are isolated and don't depend on actual repository state
6. Run focused tests, then full race-enabled suite

## Evidence requirements

- Deterministic fixture tests covering all required scenarios
- Tests use mocked Git commands (no actual repository dependency)
- All tests pass with race detection enabled
- Full runtime suite passes without regressions
- Test coverage demonstrates bounded single-call behavior
- No live sessions, model launches or self-certification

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

- Bootstrap integration complete (CP81)
- Separate context accounting complete (CP87)
- Existing R1-R5 runtime capabilities

## Next action

Inspect current bootstrap.go implementation to identify all external dependencies (Git commands, file reads, telemetry extraction). Create a mock command runner interface. Implement fixture-based tests covering clean synchronized state, various Git states, authority validation, budget scenarios, and missing/stale context. Run focused tests, then full suite.