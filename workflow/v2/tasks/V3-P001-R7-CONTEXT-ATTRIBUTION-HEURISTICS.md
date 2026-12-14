# V3-P001-R7-CONTEXT-ATTRIBUTION-HEURISTICS

Package: V3-P001
Parent: R7 (Selective context and ICC intelligence)
Status: COMPLETE
Created: CP100
Completed: CP100
Authority: CP59 autonomous execution + post-CP99 owner requirement clarification
Attempt count: 1
Failed attempts: 0
Current attempt: CP100-ATTEMPT-1
Split depth: 3

## Objective

Implement basic context attribution heuristics to distinguish operational from project context tokens using available telemetry and message patterns. This moves toward R7's "measured correctness, cost and reuse" objective by providing concrete evidence of context consumption categories instead of always reporting UNKNOWN.

## Scope and acceptance

**In scope:**
- Analyze completed-request telemetry and session message patterns to attribute tokens
- Implement heuristics for distinguishing operational context (CWAL principles, authority, methodology) from project context (task-specific source, documents, tool results)
- Update bootstrap packet with attributed usage when heuristics provide sufficient confidence
- Preserve fail-closed behavior: report UNKNOWN when attribution is ambiguous or unavailable
- Add deterministic tests covering attribution scenarios with varying confidence levels
- Document attribution methodology, limitations and confidence thresholds

**Out of scope:**
- Live model trials or session launches
- ICC bootstrap or semantic map creation
- Dynamic context allocation or selective unloading (future R7 work)
- Changes to frozen research criteria
- Permission escalation or main/PR/merge/force operations
- Independent integration validation (separate gate)
- Physical cache-reuse claims

## Implementation approach

1. Examine completed-request telemetry structure in `completed_request_telemetry.go`
2. Analyze session message patterns in `opencode_adapter.go` to identify:
   - Tool usage patterns (ICC navigation vs source edits)
   - Message content indicators (authority references vs task-specific content)
   - Temporal patterns (initial setup vs ongoing work)
3. Implement attribution heuristics in `extractContextAttribution`:
   - Parse assistant message content for operational vs project indicators
   - Classify tool calls by type and target (ICC queries = operational, file edits = project)
   - Apply confidence thresholds; report UNKNOWN when below threshold
4. Update bootstrap packet structure to include attribution confidence metadata
5. Add comprehensive tests:
   - Clear operational patterns (authority checks, state reads)
   - Clear project patterns (source edits, test runs)
   - Mixed/ambiguous patterns (UNKNOWN)
   - Missing telemetry (UNKNOWN)
   - Confidence threshold boundaries

## Evidence requirements

- Bootstrap packet contains attributed usage when heuristics provide sufficient confidence
- Attribution logic is deterministic and testable
- Tests cover clear operational, clear project, ambiguous and missing scenarios
- All tests pass with race detection enabled
- Full runtime suite passes without regressions
- No live sessions, model launches or self-certification
- Confidence thresholds are explicit and documented

## Constraints

- Preserve V2 ICC and original frozen research acceptance
- No autonomous model child launches
- No main/PR/merge/force or permission escalation
- Keep 20K target and fresh owner-managed session boundary
- Independent evaluator outside candidate scope
- Original RL acceptance retained
- Unknown/NOT_RUN explicit
- Progress preservation is observed, not proof of learning effectiveness
- Fail closed on ambiguous attribution

## Dependencies

- Bootstrap integration complete (CP81, CP99)
- Context accounting infrastructure exists (context_accounting.go)
- Completed-request telemetry extraction exists (completed_request_telemetry.go)
- Session export structure verified (CP71)
- Existing R1-R6 runtime capabilities

## Next action

Inspect `completed_request_telemetry.go` and `opencode_adapter.go` to understand available telemetry and message structure. Examine session export format to identify patterns that can distinguish operational from project context. Implement conservative attribution heuristics with explicit confidence thresholds. Update bootstrap packet to report attributed usage when confidence is sufficient, UNKNOWN otherwise. Add comprehensive deterministic tests.

## Implementation

- `runtime/v3/context_attribution.go` (new)
  - `ContextAttribution` struct with operational/project token counts, confidence score and reason
  - `AnalyzeSessionForAttribution` examines session messages and classifies tool usage patterns
  - Tool name classification: operational (read, glob, grep, list, view) vs project (edit, write, shell, execute)
  - File path pattern matching: operational paths (workflow/, planning/, state.md) vs project paths (runtime/v3/, src/, .go, .py)
  - Command pattern matching for shell/execute tools
  - Confidence calculation based on signal distribution and ambiguity penalty
  - Minimum confidence threshold (0.6) to report UNKNOWN when attribution is ambiguous
  - Conservative token estimation from message content length

- `runtime/v3/bootstrap.go`
  - Updated `extractContextAttribution` to use `AnalyzeSessionForAttribution` instead of always returning UNKNOWN
  - Reports attributed tokens when confidence >= MinimumConfidence, UNKNOWN otherwise

- `runtime/v3/context_attribution_test.go` (new)
  - TestAnalyzeSessionForAttribution_ClearOperational: verifies operational-dominant sessions
  - TestAnalyzeSessionForAttribution_ClearProject: verifies project-dominant sessions
  - TestAnalyzeSessionForAttribution_Ambiguous: verifies ambiguous sessions report UNKNOWN
  - TestAnalyzeSessionForAttribution_NoTools: verifies sessions with no tools report UNKNOWN
  - TestAnalyzeSessionForAttribution_MissingSessionID: verifies error handling
  - TestClassifyToolUsage_*: verifies tool classification logic
  - TestExtractFilePath: verifies file path extraction from various input formats
  - TestMatchesAnyPattern: verifies pattern matching logic

## Acceptance evidence

- Focused race tests: 10/10 pass (0.008s)
- Full race suite: `runtime/v3` 8.700s; `cmd/cwal-runtime` 7.299s; pass
- `go vet ./...` clean
- Attribution logic is deterministic and testable
- Tests cover clear operational, clear project, ambiguous and missing scenarios
- Confidence thresholds are explicit (MinimumConfidence = 0.6)
- Fail-closed behavior preserved: reports UNKNOWN when confidence is insufficient
- No live sessions, model launches or self-certification

## Constraints satisfied

- Preserved V2 ICC and original frozen research acceptance
- No autonomous model child launches
- No main/PR/merge/force or permission escalation
- Kept 20K target and fresh owner-managed session boundary
- Independent evaluator outside candidate scope (not applicable to this slice)
- Original RL acceptance retained
- Unknown/NOT_RUN explicit
- Progress preservation is observed, not proof of learning effectiveness
- Fail closed on ambiguous attribution

## Dependencies satisfied

- Bootstrap integration complete (CP81, CP99)
- Context accounting infrastructure exists (context_accounting.go)
- Completed-request telemetry extraction exists (completed_request_telemetry.go)
- Session export structure verified (CP71)
- Existing R1-R6 runtime capabilities

## Limitations and future work

**Current limitations:**
- Token attribution is heuristic-based, not exact; uses signal ratios to estimate distribution
- Total token estimation from message content length is approximate
- No message-level token counts available in current schema for exact attribution
- Confidence calculation is based on signal clarity, not ground truth

**Future enhancement paths:**
1. Implement message-level token tracking when schema supports it
2. Add explicit context markers in prompt assembly for exact attribution
3. Refine heuristics based on empirical measurement and validation
4. Integrate with R7 working-set management for dynamic allocation
5. Add temporal patterns (initial setup vs ongoing work) to improve classification

## Next action

Continue autonomous acceptance-driven corrections under the existing roadmap. Remaining R7 work includes selective load/unload, working-set contract definition, and dependency-aware delta reconciliation. Elaborate and size one bounded slice at the next checkpoint.