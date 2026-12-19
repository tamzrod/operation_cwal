# V3-P001-R7-CONTEXT-USAGE-MEASUREMENT

Package: V3-P001
Parent: R7 (Selective context and ICC intelligence)
Status: COMPLETE
Created: CP89
Completed: CP89
Authority: CP59 autonomous execution + post-CP79 owner requirement clarification
Attempt count: 1
Failed attempts: 0
Current attempt: CP89-ATTEMPT-1
Split depth: 3

## Objective

Implement actual context usage measurement in the bootstrap packet to replace UNKNOWN placeholders with real telemetry where available. This moves toward R7's "measured correctness, cost and reuse" objective by providing concrete evidence of operational vs project context consumption.

## Scope and acceptance

**In scope:**
- Extract completed-request token telemetry from session data during bootstrap
- Attempt attribution of tokens to operational vs project categories where possible
- Update bootstrap packet with actual usage measurements (or explicit UNKNOWN when attribution unavailable)
- Add deterministic tests verifying measurement extraction and attribution logic
- Preserve fail-closed behavior when telemetry is unavailable or ambiguous
- Document attribution methodology and limitations

**Out of scope:**
- Live model trials or session launches
- ICC bootstrap or semantic map creation
- Dynamic context allocation or selective unloading (future R7 work)
- Changes to frozen research criteria
- Permission escalation or main/PR/merge/force operations
- Independent integration validation (separate gate)

## Implementation approach

1. Extend bootstrap to extract completed-request telemetry from the current session
2. Implement attribution logic:
   - Operational context: CWAL principles, authority records, execution methodology, ICC navigation
   - Project context: task-specific source, documents, tool results, evidence
   - Report UNKNOWN when attribution is ambiguous or unavailable
3. Update bootstrap packet structure to include measured usage
4. Add tests covering:
   - Fresh telemetry with clear attribution
   - Stale/missing telemetry (UNKNOWN)
   - Ambiguous attribution scenarios
   - Physical capacity validation with real measurements
5. Run focused tests, then full race-enabled suite

## Evidence requirements

- Bootstrap packet contains actual usage measurements when telemetry is available
- Attribution logic is deterministic and testable
- Tests cover fresh, stale, missing and ambiguous telemetry scenarios
- All tests pass with race detection enabled
- Full runtime suite passes without regressions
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

- Bootstrap integration complete (CP81, CP87, CP88)
- Context accounting infrastructure exists (context_accounting.go)
- Completed-request telemetry extraction exists (completed_request_telemetry.go)
- Existing R1-R6 runtime capabilities

## Next action

Inspect bootstrap.go to identify where context usage is currently set to UNKNOWN. Examine completed_request_telemetry.go to understand available telemetry data. Implement attribution logic that distinguishes operational from project context based on message content, tool usage patterns, or other heuristics. Update bootstrap packet with measured values. Add comprehensive tests.