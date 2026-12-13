# Identity regression follow-up
Parent: V3-P001-R6
Depth: 3 (sibling of MT01, not deeper split)
Status: TASK_IN_PROGRESS
Baseline: 6b0c39d72c6b95f446003fb9c9f5c9c98ee7349f
Authority: CP59 state/handoff.
Attempts: 0; failures: 0. Parent failures 5 retained. Unique attempt before execution; account exactly once. Analyze failure and task size; no identical retry; respect threshold 3 and depth limit.

Objective: Empty requested session ID fails before export; regression proves exact rejection rather than unrelated export error. CP58 code and test show check after export and test accepts export failure.

Information boundary: relevant function GetCompletedRequestTelemetryAt and TestCompletedRequestTelemetryEmptyRequestedSessionID in runtime/v3/completed_request_telemetry.go and completed_request_telemetry_test.go only, existing fake runner if necessary. 8K working estimate including bootstrap; 16K warning, 20K target; reserve checkpoint capacity. No historical research or live sessions.

Acceptance: move empty requested ID check before export; explicit expected error; deterministic fake test cannot pass via export failure; verify matching and mismatched identities remain correct. Focused race tests, full deterministic suite once if safe, record skips and actual status. One implementation and one test file plus workflow records. Preserve live occupancy UNKNOWN. Publish coherent checkpoint and verify exact remote.

Continuation: after success independently derive next bounded correction under PLAN/EXECUTE using current code and known roadmap gaps. No routine owner acknowledgement. Prioritize telemetry validity (absent vs zero, integer overflow, completion validity, session attribution), schema compatibility, delayed feedback integration and fail-closed live occupancy tests as evidence warrants; these are planning directions, not claimed Codex MT02–MT07 definitions. Separate independent evaluator/fixture and live-trial gates remain binding. Do not expand permissions. Each next task one measurable objective, bounded retrieval and acceptance, separate attempt counters, preserve lineage. At failure analyze cause and size, split only meaningful and within depth, otherwise blocker. Checkpoint before context exhaustion and resume via operation cwal alone.
