# Session outcome validation for telemetry
Parent: V3-P001-R6
Depth: 3 (sibling of MT01, identity regression and overflow protection)
Status: COMPLETE
Baseline: 61cea76 (CP61)
Authority: CP59 state/handoff.
Attempts: 1; failures: 0. Parent failures 5 retained. Unique attempt before execution; account exactly once. Analyze failure and task size; no identical retry; respect threshold 3 and depth limit.

Objective: Validate that session outcome is terminal ("completed" or "interrupted") before extracting completed-request telemetry. Currently GetCompletedRequestTelemetryAt extracts telemetry from any session regardless of outcome, but the session may be in a non-terminal state (running, error, etc.) where completed messages may not represent true provider finish usage. Line 331 in opencode_adapter.go shows that IsSessionQuiescent checks for terminal outcomes.

Information boundary: relevant function GetCompletedRequestTelemetryAt in runtime/v3/completed_request_telemetry.go, SessionInfo structure in opencode_adapter.go, existing test file for new test case. 6K working estimate; 16K warning, 20K target; reserve checkpoint capacity. No historical research or live sessions.

Acceptance: check export.Info.Outcome is "completed" or "interrupted" before extracting telemetry; return explicit error for non-terminal outcomes; test with running/error/unknown outcomes; preserve all existing behavior for terminal outcomes. Focused race tests, full deterministic suite once if safe, record skips and actual status. One implementation and one test file plus workflow records. Preserve live occupancy UNKNOWN. Publish coherent checkpoint and verify exact remote.

Continuation: after success independently derive next bounded correction under PLAN/EXECUTE using current code and known roadmap gaps. No routine owner acknowledgement. Prioritize remaining telemetry validity checks, schema compatibility, delayed feedback integration and fail-closed live occupancy tests as evidence warrants; these are planning directions, not claimed Codex MT02–MT07 definitions. Separate independent evaluator/fixture and live-trial gates remain binding. Do not expand permissions. Each next task one measurable objective, bounded retrieval and acceptance, separate attempt counters, preserve lineage. At failure analyze cause and size, split only meaningful and within depth, otherwise blocker. Checkpoint before context exhaustion and resume via operation cwal alone.

## Completion evidence (CP62)

Implementation: added session outcome validation in GetCompletedRequestTelemetryAt after session identity checks. Validates that export.Info.Outcome is either "completed" or "interrupted" (terminal outcomes) before extracting telemetry. Returns explicit INVALID error for non-terminal outcomes (running, error, unknown, empty) with descriptive message showing the actual outcome value.

Test coverage: TestCompletedRequestTelemetryRejectsNonTerminalOutcome tests running, error, unknown and empty outcomes, verifying each is rejected with appropriate error. TestCompletedRequestTelemetryAcceptsTerminalOutcomes verifies both "completed" and "interrupted" outcomes are accepted. Updated all existing test exports to include "outcome":"completed" field.

Verification: 19 focused tests pass with race detection (1.019s). Full deterministic suite passes with race detection (11.704s). All existing telemetry tests remain correct with updated outcome fields.

Status: COMPLETE. Attempt 1/1, failures 0. Parent R6 failures 5 preserved. Ready for autonomous continuation to next bounded correction under PLAN/EXECUTE.