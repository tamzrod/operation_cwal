# V2 state — single authority
Version: 2
Repository: tamzrod/operation_cwal
Branch: proposal/icc-validation-and-utilization
Package: ICC-RESEARCH-COMPARATIVE-002
Authority / scope: Owner 2026-12-08 authorizes ICC-P004 reconstruction, autonomous continuation and non-force publication of significant progress to this branch. Full scope and acceptance: workflow/v2/tasks/ICC-P004.md. Supersedes checkpoint 18 prohibition on reconstruction; historical reconciliation retained at 860f8e3. No main, production directives, actual ICC map, registered experiments, scoring changes or retroactive eligibility changes.
CURRENT: ICC-P004 (workflow/v2/tasks/ICC-P004.md) — M2 evidence integrity, slice 1 done and its observations-path defect repaired at checkpoint 23; slice 2 next
Queued objectives: ICC-P003 paused, not executable until separate human readiness approval; no automatic promotion.
Status: TASK_IN_PROGRESS
Checkpoint ID: 23
Failed task attempt count: 0 (package)
Per-task failed attempt counts / attempt IDs: ICC-P002: 0 (A1 PASS archived); ICC-P003: 0 failed (three historical functional executions, not eligible); ICC-MAINT-002: 0 (archived PASS); ICC-P004: 0, M1 plan published, M2 attempt A1 in progress — slice 1 implemented and tested at checkpoint 21; its observations-path defect found by end-to-end replay and repaired within the same attempt at checkpoint 23, so no counter increment per STATE.md (intermediate failure repaired in-attempt). No failed bounded attempt. Pre-activation baseline diagnostic repeat-guard abort resolved by fetch; not a completed P004 attempt.
Split lineage / dispositions: NONE; historical archive unchanged.
Failure threshold (per task, owner configurable): 3
Threshold authorization / change reference: DEFAULT
Maximum split depth: 3
Study execution ledger: 3/36 historical executions, 0/36 eligible; two pre-amendment runs not eligible, comp-20261208-414b98d1 excluded by owner under existing E1/E3; no re-scoring or evidence deletion. 36 clean core runs remain; capacity strata 0/72. ICC-P003 paused.
Eligibility criteria / amendment: AMENDMENT-001 E1–E5 unchanged; future infrastructure requirements prospective only.
Continuation: operation cwal synchronizes trusted upstream before reading CURRENT under proposal V2 router; clean fast-forward is routine, not an authority conflict. Update handoff and state after EVERY significant milestone; publish actual artifacts with checkpoint and verify remote SHA. Reconcile interruptions under STATE.md. No repeated approval for authorized scope. Stop at genuine blocker or readiness gate.
M2 slice 1 evidence (checkpoint 21): `require_submission` gate in harness.py at the CLI boundary; receipt-based SHA-256 re-verification; synthetic suite 11/11 PASS; smoke unchanged 15/15 SMOKE PASS; scoring rules untouched. harness.py SHA-256 9c7727bc9338fb83a3cada02aa9fb35a148291b08ec03857564e0400a6eaef6a (baseline 3fd4a9a7228825a4c36dfe8d97af77da5abdbe65ec2de56ae8e85c554d652333). No experimental cell executed; no registered run touched.
M2 slice 1 defect repair evidence (checkpoint 23): `require_submission` resolved `observations.json` at the run root while PARTICIPANT.md s5 and RUN.md step 7 direct it to the participant packet, rejecting every correctly-followed submission; observed exit 1 on a real prepared arm-C run, exit 0 only after copying the file to the run root. Now resolved from the packet with legacy run-root fallback. Synthetic suite 14/14 PASS (three new regression probes); smoke unchanged SMOKE PASS; scoring rules untouched per diff review; full initial+mutate+stale lifecycle scored PASS on a disposable run, post-submission edit still rejected by receipt hash. harness.py SHA-256 06a159ba07630915082c3ae2ddcb0530e8bc3fbc5d77f2a0bc805f8fda5201be; test_evidence_integrity.py SHA-256 8389d3184d2210f61a1c3878fbba9fa5d19134956dd8795714daaf240573a388. No experimental cell executed; no registered run touched.
Historical package record: ICC-RESEARCH-PILOT-001 closed WORK_PACKAGE_READY at checkpoint 10; package failed attempts 1 (ICC-P001 A1 recorder TypeError; A2 PASS); preserved in archive.

Autonomous execution: ARMED by explicit owner instruction 2026-12-08 (`now arm autonomous operation cwal`). Continue remaining authorized ICC-P004 slices without voluntary stops at successful checkpoints; publish and verify each significant milestone, then continue. Existing failure accounting, context recovery, scope and readiness gate unchanged. No automatic ICC-P003 promotion.
