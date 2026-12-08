# V2 state — single authority
Version: 2
Repository: tamzrod/operation_cwal
Branch: proposal/icc-validation-and-utilization
Package: ICC-RESEARCH-COMPARATIVE-002
Authority / scope: Owner request 2026-12-08 (second bounded authorization): reconcile the terminal pilot state; record the owner-reported parameter-escalation/human-intervention as OWNER_REPORTED additive evidence while preserving VERIFIED results; consolidate a sanitized pilot report; archive the pilot without deleting evidence; prepare a harness-/model-independent A/B/C comparative package (larger fixture, cross-module controlled stale scenarios, pre-registered metrics and independent acceptance); optional capacity strata reference/32K/20K; smoke-validate; non-force commit/push to proposal/icc-validation-and-utilization and verify remote SHA. Prohibited: main, production CWAL directives, actual ICC map writes, fabricated measurements, and comparative effectiveness claims before testing. Fresh-session requirement: execute ICC-P003 runs one per fresh isolated session with a new run ID; an external human/orchestrator starts each session; do not reuse a session or its .local evidence for another run.
CURRENT: ICC-P003 (workflow/v2/tasks/ICC-P003.md)
Queued objectives: NONE (ICC-P002 preparation archived PASS; ICC-P003 covers the pre-registered matrix)
Status: TASK_IN_PROGRESS
Checkpoint ID: 14
Failed task attempt count: 0 (package ICC-RESEARCH-COMPARATIVE-002)
Per-task failed attempt counts / attempt IDs: ICC-P002: 0 (A1 PASS, archived); ICC-P003: 0 failed (successful attempts ICC-P003-R01-B-relevant PASS checkpoint 13; ICC-P003-R02-A-unrelated PASS with recorded exposure, checkpoint 14)
Split lineage / dispositions: NONE; ICC-P002 archived PASS at workflow/v2/archive/ICC-P002.md; pilot ICC-RESEARCH-PILOT-001 archived at workflow/v2/archive/ICC-RESEARCH-PILOT-001/
Failure threshold (per task, owner configurable): 3
Threshold authorization / change reference: DEFAULT
Maximum split depth: 3
Study execution ledger: core 2/36 executed, 1/36 clean — (1) arm B × scenario relevant × repeat 1 × capacity reference = PASS, clean (run comp-20261208-a95108ef, checkpoint 13); (2) arm A × scenario unrelated × repeat 1 × capacity reference = PASS with recorded DESIGN.md exposure, stale-set not blind, excluded from effectiveness interpretation and requiring a clean replacement run (run comp-20261208-a466ccbb, checkpoint 14). Raw evidence gitignored. Optional capacity strata: 0/72 executed.
Historical package record: ICC-RESEARCH-PILOT-001 closed WORK_PACKAGE_READY at checkpoint 10; package failed attempts 1 (ICC-P001 A1 recorder TypeError; A2 PASS); owner-reported escalation/intervention recorded as OWNER_REPORTED; preserved in archive, not reset or reused.
