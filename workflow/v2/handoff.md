# CWAL V2 Handoff
Package ID: V3-P001
Checkpoint: 26
Date: 2026-12-12

P0 complete at CP23; P1 interrupted pilot discovered session export telemetry but no eligible completed trials. Findings L009–L017 in research/v3/learning/P1-INTERRUPTED-RUN-FINDINGS.md. Background workers survived parent interruption and new trial process appeared. Local evidence unverified; preserve it. No candidate changes.

CP24 evidence reconciliation complete: Trial 1 status corrected from COMPLETED to INTERRUPTED (session ended with pending tool calls during instrumentation setup; no final response). Bootstrap behavior correct (all 6 success criteria passed), but trial incomplete. Zero eligible completed trials confirmed. See research/v3/learning/P1-TRIAL-STATUS-CORRECTION.md.

CP24 quiescence verification complete: No active trial sessions or background workers detected. All three trial exports show interrupted/aborted states. Only current interactive OpenCode session running. Local artifacts preserved. See research/v3/learning/P1-QUIESCENCE-VERIFICATION.md.

CP25 evaluator validation complete: Instrumentation and evaluator logic validated against existing trial exports (trial-1.json, trial-2.json, trial-3.json). Corrections applied: cache read interpretation clarified (cumulative vs per-request), historical reads boundary corrected (pre-CURRENT only), recursive scans boundary clarified (pre-router only), token accounting documented (cumulative session totals). All three trials validated successfully; evaluator logic accurately reflects recorded events. Per-request prompt occupancy unavailable in current export format (UNKNOWN). Instrumentation method sufficient for baseline measurement once eligible completed trials exist. See research/v3/learning/P1-CP24-EVALUATOR-VALIDATION.md.

CP26 fixture design complete: Externally controlled, isolated read-only bootstrap participant fixture designed per CP24 containment amendment. Identical prompt (bare `operation cwal`), identical starting snapshot (commit b8775ee, branch v3-preparation), no spawn/write permission, unique trial ID format (P1-T{N}-{YYYYMMDD}-{HHMMSS}), four terminal boundary conditions (COMPLETED/INTERRUPTED/TIMEOUT/ERROR). Differences from CP23 documented: owner-controlled launch, explicit permission restrictions, real-time monitoring, structured metadata. Independent review required before executing five trials. See research/v3/learning/P1-CP25-FIXTURE-DESIGN.md.

Next safe action: Owner must configure OpenCode permission settings for read-only mode, verify permission enforcement with test session, and conduct independent review of fixture design before executing five trials. Agent never launches child sessions; owner starts each trial manually. Until verified runtime support exists, owner opens fresh contexts; 20K target applies to every role. Keep P1 until acceptance; independent trial containment review required. Preserve V2 ICC and focus on selective context/zoom/relationships. Resume with operation cwal.
