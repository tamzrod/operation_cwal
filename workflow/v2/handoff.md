# CWAL V2 Handoff
Package ID: V3-P001
Checkpoint: 25
Date: 2026-12-12

P0 complete at CP23; P1 interrupted pilot discovered session export telemetry but no eligible completed trials. Findings L009–L017 in research/v3/learning/P1-INTERRUPTED-RUN-FINDINGS.md. Background workers survived parent interruption and new trial process appeared. Local evidence unverified; preserve it. No candidate changes.

CP24 evidence reconciliation complete: Trial 1 status corrected from COMPLETED to INTERRUPTED (session ended with pending tool calls during instrumentation setup; no final response). Bootstrap behavior correct (all 6 success criteria passed), but trial incomplete. Zero eligible completed trials confirmed. See research/v3/learning/P1-TRIAL-STATUS-CORRECTION.md.

CP24 quiescence verification complete: No active trial sessions or background workers detected. All three trial exports show interrupted/aborted states. Only current interactive OpenCode session running. Local artifacts preserved. See research/v3/learning/P1-QUIESCENCE-VERIFICATION.md.

CP25 evaluator validation complete: Instrumentation and evaluator logic validated against existing trial exports (trial-1.json, trial-2.json, trial-3.json). Corrections applied: cache read interpretation clarified (cumulative vs per-request), historical reads boundary corrected (pre-CURRENT only), recursive scans boundary clarified (pre-router only), token accounting documented (cumulative session totals). All three trials validated successfully; evaluator logic accurately reflects recorded events. Per-request prompt occupancy unavailable in current export format (UNKNOWN). Instrumentation method sufficient for baseline measurement once eligible completed trials exist. See research/v3/learning/P1-CP24-EVALUATOR-VALIDATION.md.

Next safe action: design externally controlled, isolated read-only bootstrap participant fixture with identical prompt and starting snapshot per variant, no trial orchestration task exposed to participant, no spawn/write permission, unique trial ID and terminal boundary. This is experimental containment, not candidate methodology change. Document any differences from CP23 and do not compare unmatched runs as improvement. Require independent review before executing five trials. Until verified runtime support exists, owner starts each trial; agent never launches a child. A fresh context boundary is authorized at each bounded slice after checkpoint/push; 20K target applies to every role, reserve room for handoff, checkpoint/reset before overrun, split if needed. Do not wait to finish P1 before publishing. No routine approval except independent role/safety gate. No changes to ICC engine in P1.
