# Occupancy overflow protection
Parent: V3-P001-R6
Depth: 3 (sibling of MT01 and identity regression, not deeper split)
Status: COMPLETE
Baseline: 374131e (CP60)
Authority: CP59 state/handoff.
Attempts: 1; failures: 0. Parent failures 5 retained. Unique attempt before execution; account exactly once. Analyze failure and task size; no identical retry; respect threshold 3 and depth limit.

Objective: Detect and explicitly reject integer overflow in prompt occupancy computation. Line 163 computes InputTokens + CacheReadTokens + CacheWriteTokens without overflow protection. While realistic token counts are bounded by model context limits, explicit overflow detection improves robustness and fail-closed behavior.

Information boundary: relevant function GetCompletedRequestTelemetryAt in runtime/v3/completed_request_telemetry.go only, existing test file for new test case. 4K working estimate; 16K warning, 20K target; reserve checkpoint capacity. No historical research or live sessions.

Acceptance: check if InputTokens + CacheReadTokens would overflow before adding CacheWriteTokens; return explicit INVALID error on overflow; test with MaxInt boundary values; preserve all existing behavior for non-overflow cases. Focused race tests, full deterministic suite once if safe, record skips and actual status. One implementation and one test file plus workflow records. Preserve live occupancy UNKNOWN. Publish coherent checkpoint and verify exact remote.

Continuation: after success independently derive next bounded correction under PLAN/EXECUTE using current code and known roadmap gaps. No routine owner acknowledgement. Prioritize remaining telemetry validity checks, schema compatibility, delayed feedback integration and fail-closed live occupancy tests as evidence warrants; these are planning directions, not claimed Codex MT02–MT07 definitions. Separate independent evaluator/fixture and live-trial gates remain binding. Do not expand permissions. Each next task one measurable objective, bounded retrieval and acceptance, separate attempt counters, preserve lineage. At failure analyze cause and size, split only meaningful and within depth, otherwise blocker. Checkpoint before context exhaustion and resume via operation cwal alone.

## Completion evidence (CP61)

Implementation: added integer overflow detection before computing PromptOccupancy in GetCompletedRequestTelemetryAt. Uses maxInt constant (int(^uint(0) >> 1)) to check if InputTokens + CacheReadTokens would overflow, then checks if the sum plus CacheWriteTokens would overflow. Returns explicit INVALID error with descriptive message on overflow.

Test coverage: TestCompletedRequestTelemetryRejectsOccupancyOverflow uses MaxInt-1 values for input and cache.read tokens, proving overflow detection works. TestCompletedRequestTelemetryAllowsLargeButValidOccupancy verifies that large but non-overflowing values (1 billion each) are accepted correctly.

Verification: 15 focused tests pass with race detection (1.011s). Full deterministic suite passes with race detection (8.942s). All existing telemetry tests remain correct.

Status: COMPLETE. Attempt 1/1, failures 0. Parent R6 failures 5 preserved. Ready for autonomous continuation to next bounded correction under PLAN/EXECUTE.