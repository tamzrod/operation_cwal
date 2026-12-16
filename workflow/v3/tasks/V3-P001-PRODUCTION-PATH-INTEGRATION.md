# Production-path integration correction — active V3-ROAD-001

Package: V3-P001

## Active objective and frozen scope

Resolve CP163 findings A–F under the owner-approved 26-unit plan, not new requirements. The authoritative state owns CURRENT, attempt, counters, authority and next action. Read only its named work order and the associated source ranges, contract rows and design paragraph. Historical task requirements and evidence are preserved in the immutable [CP163 task record](https://github.com/tamzrod/operation_cwal/blob/e78be21bcf824bfd25a19a1e388f77af954f15a3/workflow/v3/tasks/V3-P001-PRODUCTION-PATH-INTEGRATION.md); they remain binding through the frozen contract, not a routine full-history read.

- Approved plan and retrieval catalogue: [V3-ROAD-001-PLAN](../../../roadmap/V3-ROAD-001-PLAN.md) at 41937210d284dafb3409e33a8473c137321fdccc.
- Approved design: [V3-ROAD-001-DESIGN](../../../roadmap/V3-ROAD-001-DESIGN.md) at the same revision.
- Frozen contract revision 1: [V3-ROAD-001-CONTRACT](../../../roadmap/V3-ROAD-001-CONTRACT.md), first publication 6e7d8e893403f905eb228e0f2d411a84dcc02545.
- CP163 independent evidence: [report](../checkpoints/CP162-independent-review.md), exact excerpts on demand.
- Activation evidence: [CP164](../checkpoints/CP164.md).

## U01 — baseline executable and guard instrumentation

Objective: test harness only. Pin CP163 runtime e78be21bcf824bfd25a19a1e388f77af954f15a3. Reuse existing builder and bare origin; capture PID, exits, packet, ref and guard events. Normal MT21 reaches Phase 4 and clean success. Deliberate forbidden fake sentinel detected. Save fixture and command identities. No production implementation edits. Estimated 14K project tokens (8K initial + 6K tool output); retain 20K target/16K warning.

Mandatory frozen rows R8/R9/R10, PLAN U01 row, relevance rules, and source keys 11,13,14,21 at approved revision. Under runtime/v3 read:
- cmd/cwal-runtime/mt11_bare_command_test.go:106–140,168–204,218–249.
- cmd/cwal-runtime/bootstrap_integration_test.go:140–178,390–403.
- cmd/cwal-runtime/mt14_production_path_test.go:70–91,133–172.
- cmd/cwal-runtime/mt21_process_test.go:17–114.
Direct only if needed: same mt21 file:115–194. Conditional J only when a concrete trace/interface requires it: main.go:246–264,319–398,441–487. Use one read per file with multiple ranges. Compare against actual parent and adjust changed ranges by symbols. No directory scans or broad historical reads.

Execute under existing EXECUTE.md. Register before mutation (state registration at CP164); confirm local identity and single-writer condition first. Preserve interrupted work. Keep external fixtures outside tracked workspace except scoped test harness and durable evidence. Record actual commands and exits; focused/full/vet/race required. Publish scoped checkpoint, verify exact remote SHA and clean local tree, promote U02 only after verified completion. U02–U26 are defined in the approved plan; state alone selects the current unit. Preserve recommended worker allocation, owner-managed fresh contexts, independent reviewer gate at U24–U26 and one final verdict/stop. No automatic next corrective cycle. No adoption authorization.

## U01 status (CP165)

- U01: completed at CP165 (V3-ROAD-001-U01-ATTEMPT-1). Test-harness only: `runtime/v3/cmd/cwal-runtime/u01_baseline_harness_test.go` against pinned CP163 runtime e78be21bcf824bfd25a19a1e388f77af954f15a3 (runtime tree verified identical at HEAD); no production implementation edits. Reused the existing builder and bare-origin fixtures; captured PID, exits, bootstrap READY packet, refs and guard events. Deliberate fake sentinel detected (two recorded forbidden invocations). Normal MT21 reached Phase 4 with clean success: exit 0, one worker edit committed, head == exact remote SHA, one accepted push, clean tree, zero forbidden invocations. Focused/full/vet/race EXIT 0 (go1.26.8 linux/amd64). Evidence in CP165.
- U02: promoted (V3-ROAD-001-U02-ATTEMPT-1 registered at CP165, no outcome yet). Resume via fresh owner-managed context after verified completion of each unit.

## U02 status (CP166)

- U02: completed at CP166 (V3-ROAD-001-U02-ATTEMPT-1). Test harness only: `runtime/v3/cmd/cwal-runtime/u02_ab_contention_test.go`; no production implementation edits. External A/B scenarios per the bounded PLAN work-order row and source catalogue keys 11, 14, 16, 21 (blob prefixes verified identical before reading). Finding A recorded on the red baseline with bounded synchronized barrier runs: twelve distinct writers alternating root/nested cwd released together at a common FIFO on the real `git rev-parse HEAD`; two distinct writers admitted concurrently with all twelve exits and attempt files saved; serial same/conflicting identity controls green. Finding B reproduced exactly as audited: two worker markers, two managed edits, both invocations reached Phase 4, exits 1 and 0, zero forbidden calls. Focused/full/vet/race EXIT 0 (go1.26.8 linux/amd64). Evidence in CP166.
- U03: promoted (V3-ROAD-001-U03-ATTEMPT-1 registered at CP166, no outcome yet). Resume via fresh owner-managed context after verified completion of each unit.

## U03 status (CP167)

- U03: completed at CP167 (V3-ROAD-001-U03-ATTEMPT-1). Test harness only: `runtime/v3/cmd/cwal-runtime/u03_cd_scope_publication_test.go`; no production implementation edits. External C/D scenarios per the bounded PLAN work-order row and source catalogue keys 21, 22, S at approved revision (runtime tree identical at CP163 e78be21bcf824bfd25a19a1e388f77af954f15a3). Finding C early boundary: drift rejection exit 1 with explicit message, no identity or push, edit persisted but unpublished. Finding C late boundary (red baseline): exit 0, three exports, `// LATE` published in committed impl.go, consumed `next-task:MT14-SUCCESSOR` — manifest hashed fresh content after scope comparison. Finding D (red baseline): exit 0, three exports, CP153.md replaced with "Exit: 42" published and consumed — prepared checkpoint accepted on nonemptiness alone, evidence lost. Clean control green: all evidence fields and selected CURRENT preserved. Focused/full/vet/race EXIT 0 (go1.26.8 linux/amd64). Evidence in CP167.
- U04: promoted (V3-ROAD-001-U04-ATTEMPT-1 to be registered at CP167, no outcome yet). Resume via fresh owner-managed context after verified completion of each unit.

## U04 status (CP168)

- U04: completed at CP168 (V3-ROAD-001-U04-ATTEMPT-1, registered at CP167 before implementation mutation). Test harness only: `runtime/v3/cmd/cwal-runtime/u04_ef_publication_test.go`; no production implementation edits. External E/F scenarios per the bounded PLAN work-order row and source catalogue keys 08, 20, 21, E at approved revision, with mandatory CP162-independent-review.md lines 76–87 audit extracts. Finding E: eight independent Go helper processes importing the candidate module, each signaling ready then blocking on the same stdin pipe, released together against one PUBLISHED record; bounded barrier rounds archived every exit vector and observed duplicate consumption acknowledgements (archived round exits=[1 1 1 1 0 1 0 1] successes=2; review baseline [0,1,1,1,1,1,0,1]); every loser failed on the shared temporary filename `k.json.tmp`, never on an already-consumed rejection. Serial replay control green: first consumption succeeds once, second rejected explicitly without mutation. Finding F: repeated MT21 push and ls-remote kills — killed process -1, fresh bootstrap READY 0; `mt14ReadRecord` immediately after `mt20AssertRestartReady` retained phase COMMITTED, empty remote_sha and consumed_action next-task:MT14-SUCCESSOR across another restart despite remote equal to HEAD and one accepted push. API-only check: single consumer against PENDING blank local/remote accepted (consumed_action persisted) instead of rejected; ordinary pending startup did block. Focused/full/vet/race EXIT 0 (go1.26.8 linux/amd64). Evidence in CP168.
- U05: promoted (V3-ROAD-001-U05-ATTEMPT-1 registered at CP168, no outcome yet; Big Pickle worker unit per plan). Resume via fresh owner-managed context after verified completion of each unit.

## U05 status (CP169)

- U05: completed at CP169 (V3-ROAD-001-U05-ATTEMPT-1, registered at CP168 before implementation mutation). Local OS ownership and replace primitives only per the bounded PLAN work-order row (source catalogue keys L, A, F; direct 16; contract rows R2/R6; DESIGN ownership paragraph; blob prefixes verified identical at HEAD): new `runtime/v3/os_ownership.go` — `CommonDirHandle` stable common-directory handle opened once with O_DIRECTORY|O_CLOEXEC and canonical path resolved once, process-local and never inherited, exact-once close; `CoordinationLock` nonblocking exclusive flock(LOCK_EX|LOCK_NB) on a stable coordination file inside the handle directory, lock file created once and never unlinked or replaced, busy returns explicit BLOCKED with descriptor closed, kernel releases on process death so kill-and-reacquire needs no stale PID/timeout takeover; `PendingReplacement` unique temporary sibling (`<name>.tmp-*`) written and flushed before atomic rename plus directory fsync, failed commit preserves the last valid record, Abort closes handles and removes the sibling without touching the target. Test harness `runtime/v3/u05_os_ownership_test.go`. No controller rewiring: Initialize, Controller and Run untouched; U06 wires invocation ownership. Controls green: two independent processes contend, kill holder (signal: killed) and reacquire with lock file persisting; failed replacement (non-writable directory) preserves last valid record with descriptor closed on error and a second replacement committing atomically; eight concurrent preparations yield unique siblings; close-handles-on-error verified via /proc/self/fd accounting including blocked acquisition, invalid names, double close and closed-handle rejection. Focused/full/vet/race EXIT 0 (go1.26.8 linux/amd64). Evidence in CP169.
- U06: promoted (V3-ROAD-001-U06-ATTEMPT-1 registered at CP169, no outcome yet). Resume via fresh owner-managed context after verified completion of each unit.

## Historical record

MT01–MT21 implementation evidence and prior task obligations remain immutable at CP163 (link above). CP163 independent adoption FAIL: S1 PARTIAL, S2 PASS, S3 FAIL, S4 PARTIAL, S5 PARTIAL. All A–F remain open. Historical packet evidence unresolved under frozen R1; do not invent or waive it. No change to research, readiness, attempt history or V1/V2.
