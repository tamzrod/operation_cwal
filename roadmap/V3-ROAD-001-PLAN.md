# V3-ROAD-001 · Production-path transaction corrections

**Owner-approved revision · activation recorded at CP164.** Authoritative state alone controls execution and CURRENT. Production adoption remains withheld. Repository tamzrod/operation_cwal, branch v3-preparation. Immutable design baseline [CP163](https://github.com/tamzrod/operation_cwal/commit/e78be21bcf824bfd25a19a1e388f77af954f15a3), e78be21bcf824bfd25a19a1e388f77af954f15a3. CP163 recorded findings against CP162. The runtime-first roadmap remains unchanged; V3-ROAD-001 is its authorized priority corrective road.

Read the [frozen contract and definition of done](V3-ROAD-001-CONTRACT.md) first, then the relevant [design boundary](V3-ROAD-001-DESIGN.md). Only the contract determines adoption. Scope ends at one independent decision on the submitted candidate.

## Revised sequence

[Approved sizing amendments](https://github.com/tamzrod/operation_cwal/blob/55e060f947436b39100206052fca8eb8118006cd/roadmap/V3-ROAD-001-SIZING-AUDIT.md) replace the former 15-unit sequence. Under CP164 activation and authoritative state, use operation cwal with one managed session and one registered work unit per owner-managed fresh context. U01 starts at the reviewed baseline. Each subsequent U depends on the preceding U, including across groups. The former M numbers are trace references only.

| Order | Deliverable | Assigned worker |
|---|---|---|
| U01–04 | Baseline executable and paired A/B, C/D, E/F counterexamples | BigMoe |
| U05–08 | Ownership, safe replacement, registration and execution claim | Big Pickle U05, BigMoe U06–08 |
| U09 | Conditional publication transitions before their first producer | BigMoe |
| U10–13 | Verified inputs, selected action and expected workflow bytes | BigMoe |
| U14–15 | Intent before materialization, sealed commit validation | Big Pickle U14, BigMoe U15 |
| U16–19 | Publication proof, recovery and consumption | Big Pickle U17, BigMoe U16 and U18–19 |
| U20–22 | Restart and contention evidence | BigMoe |
| U23 | One immutable candidate and evidence index, then stop implementation | BigMoe |
| U24–26 | Three fresh contexts, one independent reviewer, one decision | Independent Codex reviewer |

Use [work orders](#work-orders) for exact mutation limits and controls, the [source catalogue](#minimal-retrieval-map) for range keys and [implementation decisions](V3-ROAD-001-DESIGN.md#implementation-decisions-by-work-unit) for the relevant boundary. Read only the current row and its inputs. A prerequisite supplies evidence, never authority for broad edits.

**Budget remains 20K project tokens with a 16K warning.** See [context planning](#context-planning) before retrieval. No budget change, automatic split or model handoff is authorized.

Allocation totals are 20 BigMoe, three Big Pickle and three independent Codex units. Preserve reviewer independence. No implementation worker can certify adoption.

## Finding-to-evidence matrix

Use the [original reproduction instructions](https://github.com/tamzrod/operation_cwal/blob/e78be21bcf824bfd25a19a1e388f77af954f15a3/workflow/v3/checkpoints/CP162-independent-review.md) unchanged for baseline. Keep the same fault and outcome oracle if internals change. A vanished hook is a test failure until the equivalent boundary is demonstrated. U02–04 capture the original failures. The named corrections supply passing controls. U20–22 repeat integrated cases and U24–26 independently verify.

| Audit → contract → unit | Baseline trigger and observation | Required corrected observation and saved artifact |
|---|---|---|
| A → R2/R8 → U05–07 | Twelve distinct bootstrap writers from root and nested cwd. Baseline admitted three in one run. | Hold the winner through contention, then release. One registration and READY. Save all exits, packets and attempt files. Repeat serially with same and conflicting identities. |
| B → R2/R9 → U06–08 | Two normal invocations share attempt/writer. Hold first export before edit. Both previously entered Phase 4. | One worker PID and edit. Loser blocks before worker. Release first after observed refusal or bounded timeout. Save adapter log, committed bytes and restart counts. |
| C → R4/R5 → U10–11, U14–15 | Append implementation marker before first and second post-preparation scope reads in separate fixtures. Late marker previously pushed. | Challenge after verification and immediately before staging. Both changes block publication. Save verified input hash, index, worktree and unchanged remote. Clean counterpart publishes exact bytes. |
| D → R5/R9 → U12–15 | Replace prepared checkpoint with Exit: 42 before manifest capture. Previously published and consumed. | Reject substitution before push. Also swap successor or predecessor completion. Save expected and actual blobs and remote. Normal candidate has all evidence fields and selected CURRENT. |
| E → R7 → U09, U18–19 | Release eight independent consumers against one published identity. Baseline returned two wins. | Exactly one fresh success. Other direct calls reject duplicates. Start competing real recovery processes against one unconsumed predecessor and count fresh claims separately from idempotent startup. Save claim results, record bytes and dispatch trace. |
| F → R6/R7 → U14, U16–19 | Kill immediately after push and remote query. Previously consumed COMMITTED with blank remote. Direct PENDING consumption succeeded. | Remote equals explicit candidate. Durable PUBLISHED proof precedes claim. PENDING and unverified COMMITTED direct calls fail. Save each restart record, remote query, push-hook count and replay result. |

## Finite process and recovery protocol

Use fresh disposable bare remotes and clean fixture repositories for each case. Synchronize via pipes or observed external events, with bounded timeouts and explicit diagnostics. For A, if ownership moves before rev-parse, hold the first owner and launch the others without waiting for blocked processes to reach Git. For B, count worker entry separately from telemetry reads. For E, use the production API probe and separately interrupt a real publication before consumption. Never fabricate a successful production identity. Use existing external command wrappers, controlled persistence faults and process termination. If an internal cut is unobservable, add observation-only test instrumentation and run an unmodified production binary counterpart. No live service, autonomous launch or injected controller decisions.

| Inject once per boundary on a fresh fixture | First restart | Second restart |
|---|---|---|
| Before and after registration, before execution claim | No worker effect yet. Allow only matching unstarted registration after owner release. | No second attempt creation or conflicting admission. |
| After execution claim, after worker edit, after verification | Unknown effect blocks replay. Preserve evidence and edits. Continue only a proven non-worker step. | No extra edit, worker or counter increment. |
| Before and after preparation, after add, after commit before validated identity | Preserve partial work. Require proven transition or specific reconciliation blocker. | No duplicate preparation, commit or worker effect. |
| After durable COMMITTED, after push before acknowledgement, after remote query before persistence | Verify Git facts. Push only a proven pending candidate. Record verified remote identity before consumption. | One accepted publication, no replay. |
| After durable PUBLISHED, immediately before and after consumption | Finish only a missing claim. Previously consumed stays consumed. | Identical evidence, no fresh claim or duplicate dispatch. |
| Failed identity persistence, rejection, incorrect SHA, unreachable or divergent remote | Block without inferred dispatch while proof is absent. Restore external access in a separate positive control. | Reconcile only after proof. Otherwise preserve blocker and work. |

Use one synchronized run per listed variant plus the original serial positive/negative controls. Timeouts, missing injections and unexpected earlier blockers are inconclusive. Diagnose before any rerun. This is a finite witness set, not a statistical guarantee. New observations follow the contract's findings rule.

## Evidence and execution discipline

For each unit after activation record registered attempt, parent, source scope, actual command and exit or signal, failing and passing observation, evidence location and precise next authorized action under the existing checkpoint contract. Keep temporary fixtures outside the checkout. Save bounded evidence in existing task/checkpoint records. No separate task authority or handoff. Inspect the relevant row, source ranges and evidence only. Preserve the 20K project target, 16K warning, separately measured bounded operational context, other overhead and generation reserve. Unknown usage stays unknown. Preserve current safety guards, threshold three, split depth three, lineage, prior counters, owner-managed fresh contexts and independent gates. Estimates alone never trigger decomposition. Preserve existing stop and recovery rules.

From runtime/v3 run the focused tests by recorded names including new probes, then go test -count=1 ./..., go vet ./... and go test -race -count=1 ./... separately. Record statuses directly, platform and Go version. Verify clean local tree and exact trusted remote SHA at each published checkpoint. Preserve all earlier tests, specific rejection reasons and positive controls. The final reviewer checks the original packet evidence limitation exactly as R1 specifies. No new features, router changes, V1/V2, ICC, R4/R6/R7 or frozen research decisions belong to this road.

## Work orders

M = BigMoe, P = Big Pickle for a difficult bounded join, C = independent Codex reviewer. M/D/C source columns denote relevance, independently of worker codes. I + T includes direct ranges conservatively, excluding conditional expansion. I includes mandatory code and bounded setup. T includes additional project-bearing tool output. Totals are estimates.

| U | Replaces M | R | M sources | D | C | I + T = P K | Worker | Objective and mutation limit | Independent control / output |
|---|---|---|---|---|---|---|---|---|---|
| 01 | 0.1 | R8,9,10 | 11 13 14 21 | 22 | J | 8 + 6 = 14 | M | Test harness only. Pin CP163 runtime, reuse builder and bare origin, capture PID, exits, packet, ref and guard events. | Normal MT21 reaches Phase 4 and clean success. Deliberate fake sentinel detected. Save fixture and command identities. |
| 02 | 0.2 | R2,8,9 | 11 14 21 16 | J W | A | 8 + 9 = 17 | M | External A/B tests only. Add distinct-writer release barrier and held first export for identical invocations. | Record all twelve exits/files and two worker markers/edits on red baseline. Keep serial same/conflicting controls. |
| 03 | 0.2 | R4,5 | 21 22 S | Y M | K | 7 + 9 = 16 | M | External C/D tests only. Count scope calls after checkpoint existence and inject one edit per fresh fixture. | Record early rejection and late published marker or replaced CP, exact git show and ref. Clean control unchanged. |
| 04 | 0.2 | R6,7 | 08 20 21 E | 22 R | F | 8 + 10 = 18 | M | External E/F tests only. Barrier eight independent API consumers. Trace real push/query kills and inspect fresh persisted records. | Archive duplicate wins, pending call result and blank remote after recovery. Save one serial replay rejection. |
| 05 | 1.1+3.1 | R2,6 | L A F | 16 | I | 9 + 8 = 17 | P | Local OS ownership and replace primitives only. Stable common-directory handle, nonblocking contention, unique temporary sibling, flush and atomic replace. No controller rewiring. | Two independent processes contend, kill holder and reacquire. Failed replacement preserves last valid record. Close handles on error. |
| 06 | 1.1 | R2,8 | I B J L | 11 | R | 8 + 8 = 16 | M | Wire invocation ownership around Initialize through packet construction or Run return. Release on all exits. Pass owned access inward. | A while first owner held. MT11 one fetch/root read, nested cwd, failed initialization releases. No loser mutation. |
| 07 | 1.2 | R1,2 | A T N I | 16 | B | 10 + 6 = 16 | M | Serialize RecordAttemptStart and reconciliation in existing store. Carry owner from initializer and continuation. Validate identity before writing. | MT16 fresh, matching resume, stale HEAD, changed writer and parallel direct admission. Compare blocked store bytes. |
| 08 | 1.3 | R2,9 | J W A T | 21 | I | 10 + 8 = 18 | M | At Run after validateAttemptIdentity persist started before Phase 4, then worker result before verify. Guard matching re-entry with existing attempt evidence. | B with one worker edit. Kill before effect and after edit. Unknown blocks, no extra failure count. Serial unstarted resume succeeds. |
| 09 | 3.1 | R6,7 | F E | G 08 | O | 7 + 8 = 15 | M | Implement owned read/compare/replace for phase and immutable identity. Preserve legacy read path. Add transition tests before caller migration. | Legal forward edge survives reload. Stale regression, changed tuple, corrupt data and failed persistence preserve earlier proof. No new claim path yet. |
| 10 | 2.1 | R4,5 | S M | 18 | K | 7 + 7 = 14 | M | Implement immutable input capture beside scope collection. Private parent-based index and manifest of path, operation, mode and blob. No publication writes. | Compare actual tree against expected changes including additions/deletions. Unrelated real index stays untouched. Changed path cannot silently enter snapshot. |
| 11 | 2.1 | R4 | V H S | 18 21 | A | 8 + 10 = 18 | M | Bind existing collector to isolated materialization and frozen input identity. Capture real exits and fingerprint policy, environment and attempt before and after. | MT18 success and exit 42 plus normal executable verification failure. Detect changed inputs and preserve parent HEAD semantics. |
| 12 | 2.2 | R3,5 | Q Y U | 04 | Z | 8 + 6 = 14 | M | Bind one prepared eligible action across selection and resolution. Keep verified transition validation. Do not consume replay key during selection. | Stable eligible ID, exhausted planning action, invalid selection then corrected request. Mismatched revalidation cannot advance. |
| 13 | 2.2 | R5,9 | Y M D | 22 | Q | 9 + 6 = 15 | M | Extract exact output rendering from prepareSuccessor. Return expected bytes for state, prior task and checkpoint from captured inputs. Keep current writer using renderer until 14. | Golden record comparison, increment once, preserve controls. Refuse ambiguous CURRENT, existing checkpoint and wrong successor. |
| 14 | 2.3+3.2 | R4,5,6 | Y D M F | G | U | 10 + 9 = 19 | P | Join rendered outputs to frozen tree. Construct transition from pre-advance key and next checkpoint. Persist PENDING before first workflow output. Remove later reconstruction of intent. | Fault first persistence leaves workflow unchanged. Kill after first file preserves intent. C/D mutations cannot replace expected inputs. Clean MT21 path remains usable. |
| 15 | 2.3 | R4,5 | G K M | 19 07 | P | 8 + 8 = 16 | M | Validate scoped staging, actual committed parent and tree at PublishAtomicCheckpoint against sealed expectation. Bind direct callers to same proof. Preserve existing negative diagnostics. | Run C/D, unrelated staged/unstaged, missing manifest and direct coherent positive. Tampered index or commit never pushed. |
| 16 | 3.2 | R6 | G P F | 20 | R | 8 + 7 = 15 | M | Persist validated COMMITTED, push pinned object to trusted branch, verify exact remote ref and persist PUBLISHED before success. Keep existing Git fault points. | One accepted push. Reject remote mismatch, failed persistence and rejection. Record actual SHA before claim. Keep pre-commit blockers. |
| 17 | 3.2 | R6,7 | R O F | 20 | I | 9 + 9 = 18 | P | Unify remote proof for startup and ResumePendingPublication. Reload under ownership. Record PUBLISHED before existing consumption. Preserve consumed legacy evidence. | F after push/query plus clean local-ahead and lost acknowledgement. Remote equality skips push. Unknown or divergent proof blocks. Verify durable bytes twice. |
| 18 | 3.3 | R7 | E F | 08 | R | 7 + 7 = 14 | M | Make ConsumePublicationIdentity a conditional owned claim. Only proven published identity and matching action may win. Return distinct already-consumed result. | Eight simultaneous consumers yield one fresh success. Pending, committed, blank, conflicting and second claim reject. Prior bytes stable. |
| 19 | 3.3 | R6,7,9 | U E R I | 20 | Q | 10 + 8 = 18 | M | Route normal, resume and startup through shared claim. Remove stale post-recovery writes. Treat matching prior claim as recovery observation only. | Race two fresh restarts on a real unconsumed predecessor. Inspect durable proof, one claim, no duplicate dispatch or edit. Conflict remains blocked. |
| 20 | 4.1 | R2,4,5,9 | 21 22 20 | W Y | G | 7 + 10 = 17 | M | Process tests only. Cover PLAN lines 48–50 through unvalidated commit. Use paired restarts and preserve each interrupted fixture trace. | Check worker count, intent, overlay, blocker, HEAD and unchanged remote at each applicable cut. No blind recommit. |
| 21 | 4.1 | R6,7,9 | 20 21 22 | R E | P | 7 + 10 = 17 | M | Process tests only. Cover PLAN lines 51–53 from COMMITTED through claim plus external faults. Distinguish remote query before and after push. | Two restarts per cut. Verify phase, exact remote, one accepted publication where proven and no duplicate winner. Otherwise specific blocker. |
| 22 | 4.2 | R2,4,5,6,7,8,9 | 11 13 21 22 | 20 | 16 | 8 + 8 = 16 | M | Integrated test run and evidence only. Reuse 02–04 scenarios with post-fix event barriers and 20–21 restart controls. | Six paired red/green observations. Normal executable and packet controls pass with no forbidden calls. No helper-only closure. |
| 23 | 5.1 | R1–10 | 11 22 | 13 | 20 | 6 + 8 = 14 | M | Evidence and existing scoped checkpoint only. Index prior results, publish then independently observe SHA, run frozen suite on pinned commit. No candidate self-reference. | One clean candidate. Match remote and parent. Record actual focused/full/vet/race exits, every row and historical evidence status. Stop development. |
| 24 | 6.1 | R1,2,3,8 | I A J Q 11 16 | 17 04 | Z | 12 + 8 = 20 | C | Independent evidence only. Check once for historical inputs. Rerun entry, selection, ownership and B against pinned candidate. | Save original-input status, packets, exits, worker and attempt evidence. No interim adoption decision. |
| 25 | 6.1 | R4,5,6,7 | V M G E R 21 | 22 08 | O | 13 + 9 = 22 | C | Independent evidence only. Rerun C–F on same SHA with controlled substitutions, direct claim race and executable recovery. | Compare actual Git tree, checkpoint bytes, remote and claims at cuts. Save attributable diagnostics for each row. |
| 26 | 6.1 | R9,10 | 11 13 21 22 | 20 | U | 8 + 9 = 17 | C | Independent lifecycle, suite and single durable decision. Reuse 24–25 evidence from same reviewer and SHA. No corrective edits. | Score R1–R10, all slices and A–F. Publish independent report under then-authorized procedure and stop regardless of verdict. |

## Context planning

Keep the existing 20K project-task target and 16K warning for every worker, including independent review. I + T is an estimate in thousands of project tokens from the sizing audit. I includes 4K setup and selected source bytes at roughly 3.5 bytes per token. T covers directly relevant ranges, diagnostics, diffs and likely rereads. Conditional expansion, retained new code and noisy traces can push totals higher. These are planning estimates, not observed peaks.

| Estimated project occupancy | Units | Preparation for a later authorized run |
|---|---|---|
| 22K, above target | U25 | Use the pinned evidence index to select C–F records by event. Keep raw traces external. Read exact tree, claim and remote evidence without importing entire logs. |
| 20K, at target | U24 | No estimated headroom. Retrieve each named packet, ownership or selector assertion once. Check historical evidence once under R1. |
| 19K, 1K headroom | U14 | Load U09 and U13 interface evidence and the matching producer ranges only. Check the first-write boundary before widening retrieval. |
| 18K, 2K headroom | U04, U08, U11, U17, U19 | Use phase-specific failure excerpts. Preserve full outputs outside the context. |
| 17K, above warning | U02, U05, U20, U21, U26 | Summarize per-process events by PID, exit and proof location. |
| 16K, at warning | U03, U06, U07, U15, U22 | Check actual occupancy before any conditional expansion. |
| 14–15K, below warning | U01, U09, U10, U12, U13, U16, U18, U23 | Follow the same selective retrieval rules. Estimates do not guarantee fit. |

**Accounting.** Charge task instructions, project source, project-bearing tool results, retained project edits and evidence once to project context. Record operational CWAL instructions and harness overhead (schemas, framing and non-project tool traffic) separately from each other and from project context. Track generation reserve and combined physical fit separately. Do not use aggregate telemetry, cache totals or nominal model capacity to infer project occupancy. Missing attribution remains UNKNOWN.

**Evaluation after separate authorization.** Use existing task and checkpoint evidence during ordinary execution. Record unit, worker, attempt and source revision, estimated I/T, attributable initial and peak project usage, project-bearing output and repeat reads, operational and harness usage, warning or stop events, compaction, recovery and control outcomes. Note which optional ranges were opened and why. Reuse evidence pointers instead of importing traces again. Add no monitoring subsystem or extra trial.

At the actual warning, apply existing guards and check remaining headroom before the next retrieval or diff. Preserve mandatory controls and complete evidence. If work cannot safely fit, preserve the registered attempt and last proven effect and follow existing stop rules. No estimate grants permission to exceed the target, bypass a guard, compact automatically or split a unit.

Compare observed peaks and completion against each estimate. Report whether selective retrieval supported completion within 20K without native compaction, distinguishing rereads and excessive output from unavoidable inputs. Separate unknown measurements from measured outcomes. Summarize available data at U23 and include later reviewer observations at U26 for owner consideration. Sizing feedback is separate from the frozen adoption decision. No automatic budget, worker or task changes.

## Minimal retrieval map

Use immutable roadmap source 6e7d8e893403f905eb228e0f2d411a84dcc02545 (runtime identical to CP163). Each path is relative to runtime/v3. Ranges are inclusive. Match the blob prefix, then compare the selected symbol with the registered parent. If an earlier unit moved it, read the changed hunk and current symbol only. For a new prerequisite function use the blob and range recorded in its checkpoint. No directory scan.

| Code | Path | Lines | Blob prefix | Selected bytes |
|---|---|---|---|---:|
| L | `single_writer.go` | 16-69 | `de8776943efd` | 1276 |
| I | `initialization.go` | 108-161,281-321,334-340 | `8351f94b82ea` | 4246 |
| B | `bootstrap.go` | 87-136 | `d07b2dd1bbc3` | 1998 |
| J | `cmd/cwal-runtime/main.go` | 246-264,319-398,441-487 | `4a1bd5583630` | 4730 |
| W | `cmd/cwal-runtime/main.go` | 567-615,639-677 | `4a1bd5583630` | 3807 |
| A | `attempt_provenance.go` | 18-67,80-165,314-355,501-524 | `ea274eb9ff4d` | 7365 |
| T | `attempt_provenance.go` | 207-267,365-397 | `ea274eb9ff4d` | 3267 |
| N | `bounded_continuation.go` | 91-140,156-180,228-250 | `997685250469` | 2697 |
| V | `cmd/cwal-runtime/main.go` | 795-866,930-1003 | `4a1bd5583630` | 5542 |
| S | `cmd/cwal-runtime/main.go` | 878-912,1059-1071,1255-1289 | `4a1bd5583630` | 2730 |
| H | `verification_transition.go` | 42-81,133-212,304-324 | `5ffa8f9c65d7` | 5659 |
| Y | `cmd/cwal-runtime/successor.go` | 15-107,110-168 | `438c933beb6e` | 5040 |
| Q | `controller.go` | 243-261,306-352 | `2cd5489c0e03` | 2670 |
| Z | `eligible_task_selector.go` | 87-159,282-331 | `51a1b310f713` | 3987 |
| M | `atomic_checkpoint.go` | 62-80,101-156,174-228 | `bb1640a705e5` | 5241 |
| K | `atomic_checkpoint.go` | 295-355,418-451,473-500 | `bb1640a705e5` | 4046 |
| G | `atomic_checkpoint.go` | 636-737 | `bb1640a705e5` | 4252 |
| P | `atomic_checkpoint.go` | 738-766,896-943 | `bb1640a705e5` | 2393 |
| D | `cmd/cwal-runtime/main.go` | 1024-1058,1072-1138 | `4a1bd5583630` | 3869 |
| U | `cmd/cwal-runtime/main.go` | 1139-1218,1292-1320 | `4a1bd5583630` | 4876 |
| F | `publication_identity.go` | 70-111,145-231 | `7ad7443bf51d` | 6004 |
| E | `publication_identity.go` | 233-283,602-645 | `7ad7443bf51d` | 4037 |
| R | `publication_identity.go` | 479-598,712-741 | `7ad7443bf51d` | 6344 |
| O | `publication_identity.go` | 341-464 | `7ad7443bf51d` | 4922 |
| 11 | `cmd/cwal-runtime/mt11_bare_command_test.go` | 106-140,168-204,218-249 | `554397340b8e` | 3526 |
| 13 | `cmd/cwal-runtime/bootstrap_integration_test.go` | 140-178,390-403 | `c3455892b363` | 1840 |
| 14 | `cmd/cwal-runtime/mt14_production_path_test.go` | 70-91,133-172 | `b8cb6826beac` | 2392 |
| 16 | `mt16_writer_exclusion_test.go` | 58-105,268-295 | `6d9ca281ad67` | 3415 |
| 17 | `cmd/cwal-runtime/mt17_initialization_test.go` | 9-47 | `75a21318302f` | 2334 |
| 18 | `cmd/cwal-runtime/mt18_verification_evidence_test.go` | 74-119,189-225 | `7b9bfcd3a6e0` | 3819 |
| 19 | `mt19_coherent_publication_test.go` | 245-278 | `329afd9c60a9` | 1339 |
| 20 | `cmd/cwal-runtime/mt20_durable_recovery_test.go` | 63-111,143-164 | `0c8baa1b9558` | 3059 |
| 21 | `cmd/cwal-runtime/mt21_process_test.go` | 17-114 | `1c43c2011776` | 3601 |
| 22 | `cmd/cwal-runtime/mt21_process_test.go` | 115-194 | `1c43c2011776` | 3234 |
| 08 | `mt08_publication_identity_test.go` | 229-268 | `a596d6aaef7e` | 1580 |
| 04 | `mt04_selector_integration_test.go` | 221-253 | `b5598ac86c35` | 1170 |
| 07 | `mt07_publication_manifest_test.go` | 187-221 | `9dfa75d5d221` | 1523 |

### Relevance rules for every U row

- **Mandatory** includes that row, its test and immediately preceding result, authorized state/attempt fields, listed R rows (CONTRACT line = 12 + R number), and M source codes. For U24–26 use CONTRACT 24–36 and the frozen scorecard. Other units use only the relevant stopping rule. Consult PLAN 35–40 once for the corresponding finding and DESIGN 20–26 for ownership, 30–36 for inputs or 40–50 for recovery as applicable. Read only the matching paragraph. IDs in the table abbreviate R1–R10.
- **Directly relevant** D is the named caller or test used to wire the positive and negative control. Read once when checking its signature or assertion. **Conditional** C opens only if a compiler error, changed interface, trace or failed assertion names that boundary. For a missed phase inspect the immediately preceding event first. For a wrong identity inspect only the failing record or Git object. Record the reason before expanding. Do not rerun unchanged failures.
- **Reference only** for every row includes omitted design alternatives and prior reviews. For U02–04 the relevant original [CP163 audit](../workflow/v3/checkpoints/CP162-independent-review.md) extract is mandatory once, respectively lines 52–63, 64–75 and 76–87. Later units reuse indexed evidence. Only a missing oracle justifies reopening its six-line finding. U24 uses lines 19–27 and 88–90 for the historical limitation. U23–26 use the existing evidence index and frozen task requirements rather than earlier narratives.
- **Irrelevant** for each row is every unlisted implementation range unless the conditional trigger above identifies a direct dependency, plus unrelated historical tasks, alternate roadmaps, model tuning, ICC, V1/V2 and frozen research work. No discovery sweeps. Start with exact ranges, e.g. `git show 6e7d8e893403f905eb228e0f2d411a84dcc02545:runtime/v3/initialization.go | sed -n '108,161p;281,321p'` for those spans. Use a single retrieval per file with multiple ranges. Keep a per-context pointer to the read result. Save verbose tool output outside the checkout and read status, failed assertion and bounded surrounding lines only.
