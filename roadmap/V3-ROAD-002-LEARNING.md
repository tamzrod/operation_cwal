# V3-ROAD-002 — Recursive learning (experimental)
ACTIVE — CP196, 2026-12-19. Owner-authorized autonomous methodology development. Entry: `operation cwal`. The repository state selects CURRENT. This road contains only CWAL engineering work; execution infrastructure is not a learning prerequisite or curriculum.

## Goal
Learn by doing bounded engineering work, measure the result, retain reproducible improvements, and continue. Optimize correctness, task decomposition, context use, ICC, publication and continuation rather than training model weights. The original [P0–P7 research curriculum](../planning/V3-RECURSIVE-LEARNING-ROADMAP.md) and its frozen trial eligibility remain unchanged. CP193 PARTIAL, historical R1 UNRESOLVED, production adoption withheld, candidate 8ca8a010e582000b9eadb393889454e4c7a8ece1 immutable, V3-ROAD-001 closed. No new adoption audit.

## Ordered learning slices
| ID | Work and measurable exit | Project context estimate |
|---|---|---|
| L01 | Establish the baseline by executing one real bounded CWAL exercise: resolve CURRENT, register attempt, choose an existing repository-native bootstrap/continuation fixture, execute its targeted regression, capture result, tool calls and exact successor. Identify an actual error or measurable inefficiency; if none, retain a clean baseline. | 8K |
| L02 | Task selection and autonomy: reproduce an observed incorrect selection, confirmation or redundant stop, or measure their absence with matched controls. Correct only demonstrated defects; verify correct CURRENT and next-task transition. | 12K |
| L03 | Bounded execution discipline: test repeated tool requests, progress detection and safe continuation in repository-native fixtures; preserve current attempt and unknown outcomes. Retain minimal proven methodology improvements. | 13K |
| L04 | Context and ICC: compare targeted retrieval, redundant reads, project context, task sizing and resume cost with matched baseline. Optimize only with correctness maintained; preserve 20K/16K. | 14K |
| L05 | Evidence and publication: exercise interrupted work, counters, scoped commits, remote proof and successor selection. Preserve failure history and prohibit replay or weakened verification. | 14K |
| L06 | Generalize retained findings to different isolated tasks and unseen fixtures; compare correctness, tools, time, context and human interventions where measured. | 14K |
| L07 | Consolidate proven reusable rules in the smallest applicable CWAL artifact; reject unsupported changes; promote next evidence-driven learning slice. | 12K |
| L08 | Deferred-finding reproduction and disposition: reproduce L03-F2 (absolute-path fingerprint-key misresolution) and L05-F3 (ListActiveAttempts silent skip of corrupted records) with matched controls; correct or reject each with evidence; consolidate any newly proven rules into workflow/v3/RULES.md. | 12K |

These are seven initial bounded slices plus the CP203-promoted backlog slice, not separate approvals. Read only CURRENT, named task and needed source/test ranges. If a unit requires splitting, assign a stable child ID and bounded acceptance; preserve the same road and lineage. No U01–U26 IDs from the closed road or alternate local curriculum.

## Repeatable inner loop
1. Execute the smallest real engineering task that can yield useful evidence. Record attributable baseline and expected/actual results, not narrative-only analysis.
2. If a defect or measurable inefficiency is observed, reproduce it and register a bounded corrective attempt before mutation. If absent or not reproduced, record the result and proceed; never manufacture a defect.
3. Implement the smallest correction in authorized in-repository governance, ICC, tests or experimental runtime. Preserve frozen tests; do not self-certify independent acceptance.
4. Verify the candidate against the baseline and relevant adverse/regression controls. Retain or reject with evidence. Unknown measurement stays UNKNOWN.
5. Publish the scoped result and exact successor in one coherent checkpoint, verify remote SHA, then continue immediately. At a genuine context/run boundary yield with the successor recorded; on the next ordinary invocation, resolve CURRENT again.
6. Repeat with the next eligible slice or a concrete, deduplicated finding from completed work. Correctness and reliability first, efficiency second. No repeated audit of the same unchanged evidence, no routine approval request, no intentional idle pause.
7. Exhausting the initial curriculum or current eligible evidence backlog completes a learning cycle, not this road. At the next verified boundary promote one bounded discovery slice using the procedure below. If an experiment is unavailable, mark its exact scope NOT_RUN and continue independent safe tasks. Do not block all learning on optional measurement.

## Continuous improvement — owner-authorized extension, 2026-12-20

The initial L01–L10 sequence is finite; the methodology improvement objective is not. This extension is prospective: finish or safely reconcile the existing registered attempt under its original acceptance; do not rewrite completed evidence or the attempt identity. The owner authorizes dynamic selection and promotion of subsequent bounded learning slices on this same experimental road, with no routine approval. Apply this amendment only at a verified single-writer boundary and record the authorization and exact next CURRENT in state. Preserve all existing scope, context, attempt, run and independent review limits.

When the actionable backlog is exhausted:
- Zoom out to review the smallest sufficient summary of existing evidence, proven rules and prior dispositions. Identify a measurable opportunity in CWAL process efficiency or correctness: context selection/zoom, task sizing and batching, redundant work, continuation, tooling, or unnecessary complexity. Prefer observed cost or fresh evidence; an untested owner idea can motivate a bounded measurement, never authorize an unverified change.
- Deduplicate by hypothesis, baseline and evidence; prefer new or materially changed experiments. Existing ideas are input, not authority. In particular, evaluate adaptive batch execution (sequential eligible microtasks in the same session, context reuse and zoom in/out while retaining per-task correctness and verified publication) only if not already tested. Source: `ideas/ADAPTIVE-BATCH-EXECUTION.md` at main commit `9e1d4d7fb5bdae26ef9911d8a6c75a4deab34fb0`. Reading that source is optional; no main mutation or merge.
- Promote one next bounded slice, stable ID, measurable acceptance, baseline and estimated context; state remains sole execution authority. Execute the existing reproduce/compare/retain-or-reject loop. Measure tokens per accepted task, redundant reads, throughput/time, session turnover and correctness where available. Do not manufacture defects, optimize for occupancy alone, or treat unknown measurements as zero.
- A verified clean or negative result completes that experiment; select another distinct opportunity if available. Do not repeatedly audit unchanged evidence or invent work solely to keep busy. If no eligible experiment remains after bounded discovery, record the exact exhaustion reason and evidence plus resumption criteria on new evidence or ideas; yield safely rather than spin. Exhaustion is not an owner-review failure or permanent completion of the continuous learning objective.

Do not enlarge authority to unrelated repositories, production, host supervision, model/permission changes, or independent acceptance. Existing run bounds remain per run; continuation across authorized run boundaries uses the ordinary `operation cwal` entry with its recorded successor.

## Safety and authority
One repository-scoped writer; verify real lock/attempt ownership, trusted branch, checkout identity and coherent Git state. Preserve local unpublished work; never force reset, force push, overwrite divergent work or replay unknown effects. No production adoption/deployment, unrelated control, permission escalation, main/PR/merge/force, autonomous child launches. External execution origin is opaque and is not an input to any CWAL decision. No external prerequisite or host inspection. Original research gates remain independent, project 20K target/16K warning, physical/operational bounds, attempts/split depth 3/3; preserve original training run bound (20 sessions or 2 hours per run). Record real blockers and exact next action, not arbitrary stop conditions.

## Evidence
For each unique finding: stable ID/signature, unit/attempt, immutable baseline, actual commands/exits, evidence hash/ref, expected and observed behavior, metrics or UNKNOWN, retained/rejected/deferred disposition, successor. Do not publish private transcripts. Distinguish practical learning observations from frozen research acceptance.
