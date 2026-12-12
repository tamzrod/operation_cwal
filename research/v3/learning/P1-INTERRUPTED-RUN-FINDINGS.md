# P1 interrupted run — checkpoint 24
Date: 2026-12-12. Source: owner-provided parent transcript 19:00:13–19:35:09 and subsequent process-list outputs. Raw logs remain local. Observations, not validated candidate improvement.

- L009: prior run repeated model enumeration without task advancement; semantic loop candidate, exact count unverified.
- L010: owner observed context gauge changes and possible degradation as context grows; causality unproven. Engine occupancy and harness context are distinct.
- L011: instrumentation and trial log written locally without publication; remote stayed CP23 throughout observed run.
- L012: parent launched three background trial commands using bare operation cwal and --auto in same checkout; duplicate Trial 1 session IDs appeared. After parent interruption three CLI workers remained; after TERM a new Trial 2 command appeared. Uncontrolled lifecycle confirmed; exact parent-child lineage and concurrent writes unverified.
- L013: parent exceeded 20K target (owner screenshot ~43K). Session export exposes per-message input/output/cache counters. Peak cache read alone is not total active context.
- L014: Trial 1 outcome unknown but marked completed; Trial 2 outcome unknown and only four calls observed. Neither is an eligible completed trial.
- L015: repeated sleep/export/list polling, including 120-second timeout; deterministic monitoring preferable.
- L016: attempted workflow/v2/EXECUTE.md, then globbed; actual directive versions/v2/EXECUTE.md. Loaded obsolete reports unnecessarily.
- L017: evaluator counted only first-position glob, counted historical reads after state rather than before CURRENT, treated state read as correct resolution, and accepted fetch command presence without result verification. No reliable independent acceptance.
- Positive: direct router, fetch before state, correct P1 task read; structured session export and actual session launch demonstrated. Historical sample input 28315/output 1762/peak cache read 28815; parent early snapshot 29325/1347/29296; Trial 1 snapshot 19277/486/15084; Trial 2 snapshot 4770/150/7623. Cumulative input and peak cache are different metrics; snapshots not matched comparisons. No validated percentage improvement.
- Local artifacts to preserve: research/v3/learning/P1-TRIAL-INSTRUMENTATION.md and P1-TRIAL-LOG.md; /tmp/opencode exports where available. Do not overwrite or publish raw transcripts. Local artifacts not remotely inspected. Owner stopped parent and was instructed to stop service; actual quiescence must be verified.
- Disposition: interrupted uncontrolled pilot, zero eligible completed trials; do not repeat self-spawning experiment. Preserve evidence and fix experimental containment before matched baseline. Existing ICC zoom, relationships and delta-only capabilities remain core V2 foundation; V3 refines utilization, not replacement.
