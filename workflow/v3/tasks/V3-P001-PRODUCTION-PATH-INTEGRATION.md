# Production-path integration correction
Package: V3-P001

Objective: make existing V3 runtime mechanisms work through the actual bare-command lifecycle, not merely callable helpers.

First: verify quiescence and local overlay. Preserve interrupted CP135 work (including local commits, staged, unstaged and untracked files); do not discard, stash, reset, merge divergent history or silently attribute changes. If reconciliation cannot proceed under existing authority, BLOCKED with precise evidence and safe recovery action. Do not mutate before registering a unique attempt.

Ordered bounded slices:
1. Resolve repository root once and use it for state, task, provenance and context paths; isolated fixtures from root and nested cwd, missing references and wrong repository. Reproduce the interrupted packet failure with full diagnostic and actual exit status; no unchanged failed-test retries.
2. Correct existing selector: roadmap labels are planning objectives, not executable tasks. Require concrete promoted task record, eligibility, dependencies, completion status, authority and priority; no R1/R2 oscillation, completed task replay or gate bypass. If no eligible task, persist bounded planning action or explicit blocker.
3. Bind verification and transition to actual successful command exits, immutable source/environment/policy evidence and verified remote publication. Unknown/failed evidence cannot dispatch execution. Durable replay across fresh controller/process, crash before/after publication, no duplicate mutation; use existing state/checkpoint/provenance, no second authority store. Publish actionable next CURRENT and coherent checkpoint in scoped commit, no metadata-only treadmill.
4. Wire actual entry/CLI/controller/bootstrap to those mechanisms; one deterministic initialization call from bare operation cwal, compact READY/BLOCKED packet, no manual duplicate Git/state resolution. Keep current safe development entry until isolated integration and independent adoption; no live model launch.
5. Exercise production entry-to-packet and completion-to-next-task in disposable fixtures, including negative controls, actual exit status (no masking pipelines), race/vet, clean exit and remote SHA verification. Independent adoption required, no self-certification.

Use existing runtime/v3, versions/v3 and workflow/v3; preserve V1/V2, ICC, CP59 and all unresolved gates/counters. No new subsystem or handoff. Continue bounded corrections autonomously after safe reconciliation; no routine approval. Do not mark entire integration complete from helper tests.

## CP138 corrections within slices 1–5

[Independent evidence](../checkpoints/CP138-independent-review.md) at 91f6d9850f983e12c1af04103c2ebb97e86bc4af. Read only the corresponding slice if needed. These are local microtask IDs under this parent. Preserve all original obligations above, including the distinction between a missing-reference control and the historical interrupted failure. Record unavailable original inputs as unresolved.

Each row depends on verified completion of the preceding row in addition to the inputs listed. MT01 starts from the registered CP138 findings. Each row closes only with its positive and negative assertions exercised through the affected production path in disposable fixtures, recorded actual command exits and diagnostics, relevant diffs, passing runtime/v3 go test ./..., go vet ./... and go test -race ./..., scoped publication, exact trusted remote SHA match and clean checkout. Capture failures without masking pipelines. Never count a different earlier blocker as a pass. Preserve interrupted work and register or resume the unique attempt in state before editing.

Include row evidence, the next actionable microtask in state and its checkpoint together in one commit. Treat advancement as effective only after publication verification. On mismatch stop and reconcile without replay. Automatically promote in table order under CP59 without routine approval. At fresh-context boundaries leave the exact next action for owner-managed resume via operation cwal. Never launch another session. After MT14 request independent review of the immutable candidate and hold adoption. No row closes a readiness gate.

### Slice 1 · P0

| ID and scope | Required result | Negative controls |
|---|---|---|
| MT01 — Repository-root and provenance integrity. Trace bootstrap.go:209–215, cmd/cwal-runtime/main.go:355–395, provenance and publication callers. Resolve Git root once per invocation and pass it through all state, task, context, attempt and Git operations. | Run root then workflow/ and reverse in fresh processes with identical attempt and writer. Assert one root .cwal/attempts/a.json, identical identity and references, same publication target and no nested writes. | Change writer for the same ID across directories and require rejection without mutation. Seed nested decoys, remove required root references and run outside Git. Require specific failures for missing inputs, no fallback. |
| MT02 — Check trusted target against resolved upstream before registration using MT01 root. | Accept configured trusted owner/repo, branch and tracking ref in isolated equivalent. Prove registration occurs only after identity validation. | Substitute owner, repo or missing/ambiguous identity while retaining matching package, branch and upstream label. Block with no attempt write. |

### Slice 2 · P0

| ID and scope | Required result | Negative controls |
|---|---|---|
| MT03 — Enforce promotion, authority, status, gates, dependencies and priority in eligible_task_selector.go using validated state and concrete records. | Resolve dependency completion in the same package. Select highest eligible explicit priority deterministically even on reordered input, with stable tie handling. | Exclude labels, unpromoted, blocked, deferred, completed, gated and unauthorized records. Reject missing, cyclic, stale or cross-package dependencies despite checked boxes. |
| MT04 — Use MT03 selector in both bootstrap paths and controller completion. | Fresh processes agree on next identity. Persist bounded planning action or explicit blocker on exhaustion and reload it unchanged. | Completed CURRENT plus blocked R1 must never dispatch either. Repeat across restarts without R1/R2 oscillation, empty executable READY or duplicate promotion. |

### Slice 3 · P0

| ID and scope | Required result | Negative controls |
|---|---|---|
| MT05 — Bind verification_transition.go to captured command identity, explicit exit, immutable source, environment, policy fingerprints and verification time. | Accept only complete matching successful evidence. Require verified publication identity for dispatch and validate next action before consuming replay key. | Reject implicit zero, blank source, malformed, stale, missing, changed or failed evidence and empty action. Corrected valid request remains usable once. |
| MT06 — Hydrate controller from authoritative state and wire MT05 into CLI verification and MT04 advancement. | Carry nondefault checkpoint, package, CURRENT and attempt through verify and prepare one coherent successor. Dispatch only on verified publication. | Mismatched attempt, stale state, failed command or quiescence alone cannot advance. Reject default checkpoint substitution. |
| MT07 — Build explicit atomic_checkpoint.go publication manifest for MT06 successor, implementation, state, task and new checkpoint. | Compare actual commit paths and contents to manifest, include new records, verify remote SHA and clean exit. | Unrelated staged file, missing checkpoint or omitted implementation blocks publication. Preserve foreign changes untouched. |
| MT08 — Persist MT07 publication and consumption identity in existing state, checkpoint and provenance. | Reconcile parent, local commit, trusted remote and consumed action on restart. Distinguish clean local-ahead from published and consumed. Resume only proven pending work. | Replay same request in process and fresh process. Reject duplicate dispatch, unknown remote and divergence without mutation or inferred success. |
| MT09 — Inject deterministic crashes around MT08 recovery in disposable processes. | Restart before commit, after commit, after push, after SHA verification and before consumption. Reconcile each boundary and prove one mutation, one published successor and one consumption. | Restart again after consumption and simulate conflicting remote or lost acknowledgement. No duplicate push effects, skipped work or advance under uncertainty. |

### Slice 4 · P1

| ID and scope | Required result | Negative controls |
|---|---|---|
| MT10 — Consolidate candidate CLI/bootstrap/controller initialization using MT01–04 identity and selection plus MT08–09 recovery. | One call resolves root, authority, writer, branch, tracking and cleanliness, fetches once and fast-forwards only clean strictly behind. Controller consumes same result. | Dirty, wrong target/ref, ahead, diverged, failed fetch, second writer or unknown authority blocks before execution without discard. |
| MT11 — Drive disposable bare-command equivalent through MT10 with existing safe development router unchanged. | Count one initialization and one compact actionable READY packet from root or nested cwd without duplicate manual reads. | Missing context and unauthorized fixtures yield specific BLOCKED and nonzero exit. No alternate entry, live launch or router switch. |

### Slice 5 · P1

| ID and scope | Required result | Negative controls |
|---|---|---|
| MT12 — Repair CLI and packet fixtures on MT11 path with synchronized bare remotes and complete armed attempt/writer inputs. | Require actual CLI READY exit 0. Dirty fixture reaches dirty check and exits 1 with exact intended reason. Assert packet identity. | Break upstream separately and require upstream blocker exit 1. Neither READY nor dirty test may pass on this diagnostic. |
| MT13 — Instrument MT12 fixtures at model and child invocation boundaries with deterministic counting fakes. | Successful initialization and each blocked path record zero calls. Remove elapsed-time and substring proxies. | Deliberately invoke each fake in harness control and prove forbidden-call assertion detects it without live execution. |
| MT14 — Exercise MT13 guarded real CLI completion, verification, publication and fresh bootstrap against disposable remote including MT09 recovery. | Assert exact previous and successor CURRENT, attempt continuity, single checkpoint increment, full manifest, clean tree, remote SHA equality and exactly one execution across restarts. Archive candidate evidence for independent review. | Failed verification, rejected push, remote mismatch and repeated restart cannot dispatch unverified or completed work. Recheck zero forbidden calls. |

## Status (CP153)

- MT01–MT13: complete with evidence in CP145–CP152 (see checkpoint records).
- MT14: completed at CP153 (interrupted attempt 1 resumed under explicit dirty-state recovery authorization; snapshot `/tmp/opencode/mt14-recovery-20261216T010336Z/`, sha256 `496454a7f7f4305963a8f65a52dc62d2f473e32914ea9a6c923c5f5601258fb0`). Focused/full/vet/race EXIT 0. Independent adoption review requested; hold at gate. No readiness gate closed.

## CP154 corrective microtasks (MT15–MT21)

Independent audit [CP153-independent-review.md](../checkpoints/CP153-independent-review.md) (ea71cb18204bd00f31a96bbd1165534096f1e71b) returned FAIL (Slice 1 PARTIAL, Slice 2 PARTIAL, Slice 3 FAIL, Slice 4 FAIL, Slice 5 FAIL). Adoption withheld. MT15–MT21 are bounded corrective microtasks registered under existing CP59 authority; they are not new scope and do not close any readiness gate.

Execution requirements (apply to every row): dependency order only; size each against the existing 20K project-context target and decompose within existing split bounds if oversized; include behavioral acceptance tests through the actual affected production path (not helper-only tests); reproduce the corresponding audit failure before correction and demonstrate it no longer occurs afterward; do not substitute missing production behavior with test fixtures or injected success; preserve previously passing behavioral controls; publish each verified microtask with durable evidence, authoritative state updates, exact remote SHA verification and clean checkout; continue through fresh bounded contexts via standard `operation cwal` entry. After MT21 hold adoption and request independent review of the new immutable candidate; save/register/commit/publish/remotely verify the complete report.

### Finding map (every CP153 audit finding)

| Finding | Summary | Corrective task |
|---|---|---|
| S1-01 | Trusted identity remains optional before fetch/registration | MT15 |
| S1-02 | Distinct attempts bypass writer exclusion (process-local / attempt-scoped only) | MT16 |
| S1-03 | Stale baseline accepted on registration/reconciliation | MT16 |
| S2-01 | Missing package ownership accepted for candidates/dependencies | MT15 |
| S2-02 | Completed foreign CURRENT still receives READY | MT17 |
| S2-03 | Runtime queue not hydrated in production controller path | MT17 |
| S3-01 | Default evidence collector cannot pass validation (no command identity/exit/timestamp) | MT18 |
| S3-02 | Verified inputs can drift before publication (manifest built from then-current changes) | MT18 (immutable evidence capture) + MT19 (manifest/scope enforcement before publish) |
| S3-03 | Nil manifest bypass in exported publisher | MT19 |
| S3-04 | First durable identity arrives too late (after push/remote verification) | MT20 |
| S3-05 | Unconsumed predecessor ignored at startup | MT20 |
| S3-06 | Successor preparation supplied externally; no integrated coherent-successor proof | MT19 |
| S4-01 | Normal executable fails at LOAD_CURRENT (UNKNOWN authority) | MT17 |
| S4-02 | Packet success does not establish executable initialization/authority transition | MT17 |
| S5 / MT14 gap | End-to-end validation substituted (manual Runtime/controller transitions, injected quiescence/evidence, manual queue/authority, manual successor writes, synthetic identity before push); no proof of normal orchestration | MT21 |

### Slice 6 · P0 (corrective)

| ID and scope | Required result | Negative controls |
|---|---|---|
| MT15 — Trusted target and package ownership (S1-01, S2-01). Enforce configured trusted identity before fetch or registration using resolved root; require authoritative package ownership for CURRENT, candidates and dependencies. | Normal path blocks missing/empty trusted target before fetch/registration. Selector/loader rejects missing, ambiguous or foreign ownership for CURRENT, candidate and dependency records with specific diagnostics. | Wrong/other remote with matching branch/upstream/package must block. Missing ownership must not select. Declared foreign ownership remains rejected. Preserve MT01/MT02/MT03 positive controls. |
| MT16 — Writer exclusion and interrupted-attempt reconciliation (S1-02, S1-03). Enforce package-wide writer exclusion across processes and reconcile baseline/writer/attempt lifecycle. | Second distinct attempt for same package/CURRENT while active attempt exists is blocked without mutation. Changed HEAD/baseline or writer mismatch is detected and requires explicit reconciliation, not silent READY. | Distinct IDs cannot bypass exclusion. Stale baseline after synchronized HEAD change cannot register/reuse as READY. Existing same-attempt resume remains valid only when identity matches. |
| MT17 — Normal initialization and runtime state hydration (S4-01, S4-02, S2-02, S2-03, S2-01 carry-through). Carry validated authority, CURRENT eligibility and queue through one initialization consumed by the real executable. | Real `cwal-runtime` (no bootstrap-only shortcut) reaches controlled execution boundary past LOAD_CURRENT with validated READ_ONLY authority, hydrated queue/selector inputs, and eligible CURRENT; packet/ready result reflects same initialized state. | UNKNOWN authority cannot reach LOAD_CURRENT failure mode; completed/foreign/ineligible CURRENT cannot return READY; missing queue does not make selection diverge from bootstrap. Missing context/wrong target/dirty still block as before. |
| MT18 — Production verification evidence (S3-01, S3-02). Capture actual authorized command exits and immutable implementation/state/environment/policy evidence; reject drift before publication. | Default production collector produces validation-passing evidence from actual command execution (identity, explicit exit, timestamp, source/environment/policy fingerprints). Verification binds to immutable inputs and rejects post-verification drift. | Incomplete/quiescence-only/failed/missing-command evidence cannot advance. Mutating implementation or staged scope after verification blocks publication. Previously valid MT05/MT06 evidence rules remain enforced. |
| MT19 — Coherent scoped publication (S3-03, S3-06, S3-02). Require manifest for every publisher path; scope implementation to authorized work; prepare actionable CURRENT/completion/checkpoint before commit. | All publish entry points reject nil/empty manifest. Manifest is built from authorized pre-verified scope; successor CURRENT, completed previous record, state and checkpoint are coherently prepared and included before commit/push. | Nil manifest cannot publish. Unrelated staged/unstaged files and omitted required files block. Externally missing successor preparation cannot be hidden by in-memory manifest. Foreign changes preserved untouched. |
| MT20 — Durable recovery and predecessor reconciliation (S3-04, S3-05). Persist durable identity across commit/push/SHA/consumption boundaries and reconcile outstanding predecessors before successor authorization. | Interrupted real publisher at each durability boundary leaves recoverable evidence; restart reconciles without duplicate publication or mutation. Unconsumed predecessor is detected at startup and reconciled before new successor READY/dispatch. | After-push/after-ls-remote interruption cannot produce fresh READY without reconciliation record. Repeated restart after consumption is idempotent. Conflicting remote/lost acknowledgement cannot advance under uncertainty. |
| MT21 — Process-boundary end-to-end acceptance (S5). Exercise actual runtime orchestration with controlled external boundaries and existing MT11–MT13 instrumentation. | Real runtime path (Run/executeMicrotask/orchestration, not manual controller assembly) completes guarded fixture lifecycle: verified command evidence, coherent publication, exact remote SHA, clean tree, single execution across restarts, zero forbidden invocations. Archive evidence for independent review. | Injected quiescence/evidence/queue/authority/successor/manual identity shortcuts are absent from acceptance path. Forbidden fake invocation is detected. Failed verification/rejected push/SHA mismatch/restart cannot dispatch unverified or completed work. Hold adoption after MT21 pending independent review. |

## Status (CP159)

- MT01–MT13: complete with evidence in CP145–CP152.
- MT14: completed at CP153; independent adoption review FAILED at CP154 (adoption withheld).
- MT15: completed at CP156 (interrupted MT15-ATTEMPT-1 reconciled under explicit owner authorization). S1-01/S2-01 reproduced at parent c6e49d3 in a disposable worktree, then corrected: trusted target required before fetch/registration; authoritative package ownership enforced for CURRENT/candidates/dependencies with specific diagnostics. Focused/full/vet/race EXIT 0; MT01/MT02/MT03 positive controls preserved. Evidence in CP156.
- MT16: completed at CP157. S1-02/S1-03 reproduced at parent dc6f38f (acceptance tests against the unmodified implementation), then corrected: package-wide writer exclusion enforced in the durable attempt store across processes; same-attempt resume valid only when identity matches including baseline; stale baseline after synchronized HEAD change cannot register/reuse as READY and requires explicit reconciliation; empty baseline rejected at registration. Focused/full/vet/race EXIT 0; MT15/MT10 positive controls preserved. Evidence in CP157.
- MT17: completed at CP158. Real CLI reached the controlled Phase 4 boundary with no session. CURRENT and queue controls, focused/full/vet/race passed. See CP158.
- MT18: completed at CP159. S3-01/S3-02 reproduced at parent a9b26c6 (default collector failed validation with "command identity missing" and recorded no explicit exit for failed commands; the audit probe's post-verification implementation mutation plus staged foreign scope published successfully), then corrected: the default production collector executes bounded authorized verification commands capturing command identity, explicit exits and timestamps; verify() binds the immutable implementation scope fingerprint (conflicting collector scope fails closed); checkpointAndPublish rejects post-verification drift before any mutation. Focused/full/vet/race EXIT 0; MT05/MT06/MT07/MT08/MT14 controls preserved unchanged. Evidence in CP159.
- MT19–MT21: pending in dependency order; MT19 promoted (MT19-ATTEMPT-1 registered, no outcome yet). After MT21 hold adoption and request independent review of the new immutable candidate.

## Status (CP160)

- MT19: completed at CP160. S3-03/S3-06/S3-02 reproduced at parent 0d91825 in a disposable worktree (nil manifest published via the legacy staging fallback; real-path publication completed with an uncompleted previous record and with stale on-disk state; unrelated unstaged change published unblocked), then corrected: every publisher path requires an explicit non-empty manifest covering the state, task and checkpoint successor records; `ValidateSuccessorPreparation` verifies the coherent preparation on disk before any mutation (CURRENT names the published task or a materialized actionable successor record, previous record completed, checkpoint record present with content); unrelated staged and unstaged files block publication with foreign changes preserved untouched. Both successor conventions (MT14 advanced CURRENT; MT07/MT08 retained CURRENT with Next) are accepted. Focused/full/vet/race EXIT 0; MT05–MT08 and MT14–MT18 controls preserved unchanged. Evidence in CP160.
- MT20: promoted (MT20-ATTEMPT-1 registered, no outcome yet). After MT21 hold adoption and request independent review of the new immutable candidate.

## Status (CP161)

- MT20: completed at CP161. S3-04/S3-05 reproduced at parent 4be2319 in a disposable clone (kill-wrapper boundary kills after add/commit/push left no durable publication record at all — record=false — and restarts either silently reached READY or blocked on the ahead gate without reconciliation; an unconsumed predecessor was ignored at startup with an empty predecessorConsumed), then corrected: `PublicationIdentityRecord` carries a durability phase (PENDING/COMMITTED/PUBLISHED) and the resolved dispatch action, with phase-aware validation rejecting records claiming more durability than reached; `PublishAtomicCheckpoint` persists PENDING before the first mutation, COMMITTED after post-commit manifest validation immediately before push, and PUBLISHED after push plus remote SHA verification; the CLI records the resolved dispatch action on the durable record in both fresh and resume paths; `Initialize` reconciles outstanding predecessors before the dirty/ahead gates — a PENDING record blocks explicitly (interrupted before commit when HEAD matches the recorded parent, history mismatch otherwise, never auto re-commit per the MT08 invariant), a COMMITTED/PUBLISHED record resumes only proven pending work and consumes exactly once from the recorded dispatch action or, when none was recorded, only the single proven fact that the published state advanced CURRENT past the record's own task; unknown remotes, divergence and missing derivable actions block without mutation. Focused/full/vet/race EXIT 0; MT05–MT08 and MT14–MT19 controls preserved unchanged; both original reproductions re-run against the corrected tree show record=true with explicit blocks or exactly-once consumption. Evidence in CP161.
- MT21: promoted (MT21-ATTEMPT-1 registered, no outcome yet). After MT21 hold adoption and request independent review of the new immutable candidate.

## Status (CP162)

- MT21-ATTEMPT-1 completed. The compiled normal CLI reached verification but initially failed on missing successor records. The runtime now prepares them from its validated state and queue. The guarded executable passed the nominal lifecycle, fresh-process replay, active session, verification failure, push rejection, SHA mismatch and four interruption controls. See [CP162](../checkpoints/CP162.md) for reproduction, limits and observed results.
- Hold production adoption. Require a fresh independent review on the exact published candidate before any router or acceptance change. Preserve CP59 and all other independent obligations.
