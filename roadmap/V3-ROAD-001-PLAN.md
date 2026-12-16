# V3-ROAD-001 · Production-path transaction corrections

**Proposed, inactive, owner review only.** No package armed or CURRENT changed. Adoption remains withheld. Repository tamzrod/operation_cwal, branch v3-preparation. Immutable design baseline [CP163](https://github.com/tamzrod/operation_cwal/commit/e78be21bcf824bfd25a19a1e388f77af954f15a3), e78be21bcf824bfd25a19a1e388f77af954f15a3. CP163 recorded findings against CP162. No roadmap/ directory or matching Road ID existed at CP163. This proposal does not supersede the active runtime-first roadmap.

Read the [frozen contract and definition of done](V3-ROAD-001-CONTRACT.md) first, then the relevant [design boundary](V3-ROAD-001-DESIGN.md). Only the contract determines adoption. Scope ends at one independent decision on the submitted candidate.

## Recommended sequence

After separate owner activation only, BigMoe/OpenCode should use the existing operation cwal entry, one managed session and registered bounded attempts. Execute M0 → M1 → M2 → M3 → M4 → M5. M6 is independent. Each unit below depends on the immediately preceding unit, including across milestones. Outputs are cumulative. Use the listed tests as the exit check before moving on. No partial milestone authorizes production use.

| Milestone / unit | Bounded change and source boundary under runtime/v3 | Completion evidence |
|---|---|---|
| M0.1 Baseline | Test harness only. Pin CP163, check implementation equivalence to CP162, reuse MT11/13/14/20/21 fixtures and add process barriers and event logging. | Record trusted SHA, fixture parent, normal success, exact failed-command and forbidden-sentinel controls. |
| M0.2 Counterexamples | External harness only. Run A–F below on unchanged baseline. Preserve complete pre-fix observations separately from expected-green regression assertions. | Six indexed traces with real exits and artifacts. If a schedule misses, use the audit trace and refine synchronization before claiming reproduction. Never count a missed race as a fix. |
| M1.1 Ownership | single_writer.go and initialization.go. Add invocation-scoped OS ownership before any reconciliation mutation. Wire bootstrap and normal Run lifetime. | Competing processes block before recovery or registration. Lock releases on exit and kill. One initialization and fetch retained. |
| M1.2 Registration | attempt_provenance.go and bounded_continuation.go. Serialize all registration paths and persist identity safely. | A, stale baseline, mismatched identity, root/nested and matching serial resume controls. |
| M1.3 Execution | cmd/cwal-runtime/main.go and attempt provenance. Claim execution before worker effects, record outcome, gate unknown restart. | B and execution crash cases. No second worker entry or duplicate failure count. |
| M2.1 Inputs | Existing verify/default collector and verification_transition.go. Freeze authorized implementation and input binding. | Real success and exit 42, stale source, changed environment/policy, missing evidence and changes during verification. |
| M2.2 Outputs | cmd/cwal-runtime/successor.go and eligible selector integration. Derive workflow bytes and action once from verified inputs. | Exact state/task/checkpoint outputs, one increment, preserved gates, exhaustion and eligible-successor controls. |
| M2.3 Publication | atomic_checkpoint.go and checkpointAndPublish. Bind manifest, real index and final commit to frozen tree. Require the same proof on exported paths. | C/D at both early and late boundaries. Nil, omitted, unrelated, staged, wrong parent and changed content controls. No foreign changes discarded. |
| M3.1 Persistence | publication_identity.go. Define owned conditional transitions and durable replacement. Retain readable historical evidence. | Reject phase regression, stale writes, malformed record and failed replace. No unverified consumption. |
| M3.2 Publication proof | atomic_checkpoint.go and identity reconciliation. Persist intent before workflow mutation, validated commit before push and remote proof before consumption. | F through PUBLISHED on normal and interrupted paths, including lost push acknowledgement. |
| M3.3 Consumption | publication_identity.go, CLI resolution and initialization.go. Share recovery and normal claim logic. | E and F, one fresh acknowledgement, immutable subsequent reads, prior claim survives restart. |
| M4.1 Integrated interruption | Process tests only. Sweep fixed interruption points below with restart twice. | Per-cut journal, Git, execution and dispatch evidence, specific safe blockers or proven continuation. |
| M4.2 Integrated contention | Process tests only. Combine writers and restart with existing MT11–21 guarded lifecycle. | A–F rerun through real entry plus direct E/F API regressions. All original five slices accounted for. |
| M5.1 Candidate | Evidence and ordinary scoped checkpoint publication only. Pin one clean published candidate. | R1–R10 evidence index, before/after artifacts, immutable parent and remote verification. Stop implementation. |
| M6.1 Independent decision | Separate auditor reviews immutable M5 candidate against the frozen contract only. No remediation in this unit. | Durable A–F and five-slice scorecard, commands, evidence and exact decision. Hold on incomplete evidence or failure. Stop for owner. |

## Finding-to-evidence matrix

Use the [original reproduction instructions](https://github.com/tamzrod/operation_cwal/blob/e78be21bcf824bfd25a19a1e388f77af954f15a3/workflow/v3/checkpoints/CP162-independent-review.md) unchanged for baseline. Keep the same fault and outcome oracle if internals change. A vanished hook is a test failure until the equivalent boundary is demonstrated. M0 captures red, each named unit captures green, M4 repeats integrated cases and M6 independently verifies.

| Audit → contract → unit | Baseline trigger and observation | Required corrected observation and saved artifact |
|---|---|---|
| A → R2/R8 → M1.1–2 | Twelve distinct bootstrap writers from root and nested cwd. Baseline admitted three in one run. | Hold the winner through contention, then release. One registration and READY. Save all exits, packets and attempt files. Repeat serially with same and conflicting identities. |
| B → R2/R9 → M1.3 | Two normal invocations share attempt/writer. Hold first export before edit. Both previously entered Phase 4. | One worker PID and edit. Loser blocks before worker. Release first after observed refusal or bounded timeout. Save adapter log, committed bytes and restart counts. |
| C → R4/R5 → M2.1,3 | Append implementation marker before first and second post-preparation scope reads in separate fixtures. Late marker previously pushed. | Challenge after verification and immediately before staging. Both changes block publication. Save verified input hash, index, worktree and unchanged remote. Clean counterpart publishes exact bytes. |
| D → R5/R9 → M2.2–3 | Replace prepared checkpoint with Exit: 42 before manifest capture. Previously published and consumed. | Reject substitution before push. Also swap successor or predecessor completion. Save expected and actual blobs and remote. Normal candidate has all evidence fields and selected CURRENT. |
| E → R7 → M3.1,3 | Release eight independent consumers against one published identity. Baseline returned two wins. | Exactly one fresh success. Other direct calls reject duplicates. Start competing real recovery processes against one unconsumed predecessor and count fresh claims separately from idempotent startup. Save claim results, record bytes and dispatch trace. |
| F → R6/R7 → M3.2–3 | Kill immediately after push and remote query. Previously consumed COMMITTED with blank remote. Direct PENDING consumption succeeded. | Remote equals explicit candidate. Durable PUBLISHED proof precedes claim. PENDING and unverified COMMITTED direct calls fail. Save each restart record, remote query, push-hook count and replay result. |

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

For each unit after activation record registered attempt, parent, source scope, actual command and exit or signal, failing and passing observation, evidence location and precise next authorized action under the existing checkpoint contract. Keep temporary fixtures outside the checkout. Save bounded evidence in existing task/checkpoint records. No separate task authority or handoff. Inspect the relevant row, source ranges and evidence only. Preserve the 20K project target, 16K warning, separately measured bounded operational context, other overhead and generation reserve. Unknown usage stays unknown. Preserve current safety guards, threshold three, split depth three, lineage, prior counters, owner-managed fresh contexts and independent gates. Split oversized units within their outcome only.

From runtime/v3 run the focused tests by recorded names including new probes, then go test -count=1 ./..., go vet ./... and go test -race -count=1 ./... separately. Record statuses directly, platform and Go version. Verify clean local tree and exact trusted remote SHA at each published checkpoint. Preserve all earlier tests, specific rejection reasons and positive controls. The final reviewer checks the original packet evidence limitation exactly as R1 specifies. No new features, router changes, V1/V2, ICC, R4/R6/R7 or frozen research decisions belong to this road.
