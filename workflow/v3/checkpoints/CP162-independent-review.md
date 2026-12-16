# CP162 independent adoption audit

**FAIL. Keep production entry withheld.** V3-P001 on tamzrod/operation_cwal, v3-preparation, immutable 5c85ab4e4282f352a33508ce0aa5859f219970ae. The executable now completes the ordinary lifecycle. Simultaneous calls can execute twice and the publication can contain bytes outside the verified snapshot.

## Basis and reconciliation

Applied the [five original slices and MT acceptance rows](../tasks/V3-P001-PRODUCTION-PATH-INTEGRATION.md), [CP138](CP138-independent-review.md), [CP153 published at CP154](CP153-independent-review.md) and CP156–162. Finding numbers below refer to CP153 unless qualified. This audit grants no execution authority.

GitHub commit reads by branch and SHA agreed. Compare from fb999a2e689a518f8a1cf946b9ab5dac1bdfcc54 showed one commit ahead, zero behind and six files. Original checkout and tracking ref were at that CP161 parent, with the expected HTTPS origin. Direct Git transport failed DNS (ls-remote 128). Cloned locally without shared objects, set origin to the trusted URL, fetched all six blobs via GitHub by immutable SHA and verified Git object IDs. Rebuilt the commit with the published message, parent, timestamp and matching Git identity. The computed commit ID matched all 40 digits. Clean status, git fsck --full --no-dangling exit 0. Only the isolated clone's tracking ref was aligned to the GitHub observation.

All three original pending files under runtime/v3/cmd/cwal-runtime compared byte-identical (cmp 0 each). No original edits or index changes.

| File | Original state | Git blob |
|---|---|---|
| main.go | modified | 4a1bd5583630b4b266157d18daf66ba74c2243e7 |
| mt21_process_test.go | untracked | 1c43c201177674fe47bc82eb228bbeea79244616 |
| successor.go | untracked | 438c933beb6e5433e34a759a4a8126dc955133cf |

## Original scorecard

| Slice | Verdict | Independent disposition |
|---|---|---|
| 1. Root, target and attempt integrity | PARTIAL | CP138 S1-01/02 and CP153 S1-01/03 pass tested root, identity and stale baseline controls. S1-02 fails concurrently (A, B). Original interrupted packet inputs unavailable. |
| 2. Selection | PASS | CP138 S2-01–04 and CP153 S2-01–03 pass. Concrete promotion, package and dependency checks, priority, stable ties, queue parity, exhaustion and restart evidence exercised. |
| 3. Verification and durable transition | FAIL | CP138 S3-01–06 improved on serial path. CP153 S3-01 and S3-03 corrected. S3-02/06 fail on changed bytes, S3-04/05 remain incomplete at recovery and consumption (C–F). |
| 4. Production entry integration | PARTIAL | CP138 S4-01/02 and CP153 S4-01/02 now reach intended gates and controlled execution. Writer exclusion still fails at the integrated entry (A, B). CP138 S4-03 router switch remains deliberately gated. |
| 5. End-to-end validation | PARTIAL | Genuine guarded Run lifecycle and fresh restarts replace CP138 weak controls and CP153 manual assembly. MT21 positive case passes. Single execution and verified-only publication fail under B–D. |

## Independent rerun

Go 1.26.8 linux/amd64, runtime/v3, isolated GOCACHE, GIT_ALLOW_PROTOCOL=file. Each command ran directly with independent exit capture. Both packages passed.

| Command | Exit | Runtime package / CLI package seconds |
|---|---:|---|
| go test -v -count=1 -run 'TestMT(11\|13\|15\|16\|17\|18\|19\|20\|21)' ./... | 0 | 1.716 / 7.157 |
| go test -count=1 ./... | 0 | 8.890 / 16.286 |
| go vet ./... | 0 | no diagnostics |
| go test -race -count=1 ./... | 0 | 35.573 / 19.402 |

The Go detector does not establish cross-process file exclusion. All paths below are relative to runtime/v3 at CP162. Disposable local bare origins only. Test names identify reproducible controls in the full suite.

- CP156–157, MT15–16. TestMT01RepositoryRootProvenanceIntegrity and MT11 exercised both cwd orders, root references and missing context. MT02/15 target controls and MT16 distinct writer, changed HEAD and explicit reconciliation controls pass sequentially. A missing roadmap control cannot reconstruct the CP138 historical failure.
- CP158, MT17. initialization.go:217–319 and eligible_task_selector.go:87–166,218–331. TestMT17RealEntry covered valid, unknown authority, completed state and record, missing roadmap, blocked, foreign and gate. Independently committed a COMPLETE OTHER task under IN_PROGRESS CURRENT, then in a separate fixture a checked DEP owned by OTHER. Real bootstrap exited 1 each with foreign package ownership and cross-package dependency respectively, zero attempts. TestEligibleTaskSelector priority reorder, stable tie, cycle and malformed priority tests, TestMT17QueueParity (R1 and empty), TestMT04ExhaustionReloadUnchanged and TestMT04EmptyQueuePersistsPlanningAction passed. MT11 compact packet and single initialization controls passed.
- CP159–160, MT18–19. main.go in cmd/cwal-runtime:795–866,930–1019 runs git rev-parse HEAD and git status --porcelain. These are repository evidence only. MT05/18 incomplete, failed, fingerprint and ordinary drift tests passed. MT07/19 unrelated index/worktree, omitted records and nil/empty manifest controls passed. See C and D for later changes.
- CP161–162, MT20–21. cmd/cwal-runtime/main.go:337–398,639 onward and mt21_process_test.go:16–194. Normal binary, no bootstrap flag, actual adapter reads against offline service stand-in, one edit per worker PID. No supplied queue, authority, quiescence, evidence, workflow successor or identity. Success exit 0, three exports, one push, clean four-path commit c94e104b6f0f1cd3aad36876d785604b1a47c254 equal to remote. State, prior task, CP153 and impl.go changed in synthetic CP152 fixture. Two READY restarts preserved consumption bytes. Reusing predecessor exited 1 without another export. Active session exited 1 after two exports. Verification command exit 42, rejected push and incorrect SHA each produced runtime exit 1 without premature dispatch. MT13 deliberate fake control detected its sentinel. Zero forbidden calls in guarded runs, no live model or autonomous child launched.
- SIGKILL after add/commit/push/ls-remote yielded Go ExitCode -1 each. Add and commit retained PENDING and blocked restart specifically before commit or on history mismatch. Push and remote query retained COMMITTED, recovered with one push each and exact local/remote 41607ed2481de8ae5f9b3f1487dc99238febb512 and b3b3271da0e1d6ca69da5edea5ac8d84931580b1 respectively. MT20 unknown remote, divergence, lost persistence and missing action controls passed. A separate kill at the first implementation status after CP creation left dirty workflow files, no publication record, unchanged remote and restart exit 1 on dirtiness. This precedes staging. Safe blocking observed, no automatic recovery inferred.

## Reproducible findings

Independent probes lived outside the checkout. Build with go build -o /tmp/cli ./cmd/cwal-runtime. For B–D and F use a temporary copy of cmd/cwal-runtime/mt21_process_test.go through go test -overlay /tmp/overlay.json -count=1 -v -run TestAudit ./cmd/cwal-runtime with Replace mapping absolute test path to copy. Rename TestMT21Process to TestAudit, retain MT11/13 guards and MT14 fixture, log actual exits, git show HEAD:path, remote ref and loaded identity before mode-specific expectations. Observation harness exit 0 means measurements completed. Production binary unchanged. Counts in concurrent tests are schedule dependent.

### A · Critical · S1-02 / MT16, MT10

initialization.go:288–305 calls attempt_provenance.go:103–159,314–355,501–518. Active scan and file creation are separate.

Use mt14State, tracked IN_PROGRESS previous task owned by V3-P001, roadmap and ignored .cwal in a synchronized fixture. Start 12 CLI processes alternating root and workflow with -bootstrap -repository tamzrod/operation_cwal -session mt14-session -attempt-id aN -writer-id wN. In a PATH wrapper run real git rev-parse HEAD, preserve stdout, then wait on a common FIFO until all reach this point. Release together by closing the pipe writer. Expected one READY and one attempt. Observed exits [0,1,1,1,0,1,1,1,0,1,1,1], files a0, a4, a8. Two more runs each had two successful exits and three files. Exclusive authorization fails.

### B · Critical · S1-02 / MT16, MT21 single execution

attempt_provenance.go:103–120 returns matching registration directly. cmd/cwal-runtime/main.go:337–398,639 onward enters execution without exclusive live ownership.

In the offline export script pause after creating worker-$PPID before appending the edit. Once the first marker exists start another normal invocation with identical mt14ArmedArgs. Release both after the second marker or bounded timeout. Expected one execution with sequential resume still possible. Both reached Phase 4 and the file contained two managed edit lines. Exits 0 and 1. One dispatched at 7d139ff387247f5c08ae3f7fcb2bd72677d27f01, the other failed on workflow change after mutation. Duplicate execution proven, duplicate dispatch not observed.

### C · Critical · S3-02 / MT18–19

cmd/cwal-runtime/main.go:1062–1070,1099–1108,1255 and atomic_checkpoint.go:101–147. The manifest hashes fresh content after the scope comparison.

Count git status --porcelain -- runtime/v3 invocations only after workflow/v3/checkpoints/CP153.md exists. Before delegating the first, append // EARLY to runtime/v3/impl.go. Exit 1, explicit drift, no identity or push. In a fresh fixture append // LATE only before delegating the second. Expected the same rejection. Exit 0, three exports, published and consumed next-task:MT14-SUCCESSOR. HEAD and remote 15081c94668d3666a13f9d036121cd7ab6c3a4f0 contained // LATE with checkpoint Exit: 0. The verified bytes did not constrain publication.

### D · Critical · S3-06 / MT19, MT21

cmd/cwal-runtime/successor.go:76–107, main.go:1103–1108,1149–1151 and atomic_checkpoint.go:174–227. The prepared checkpoint is subsequently accepted on nonemptiness. The final comparison checks in-memory task IDs.

Repeat C's second boundary replacing only CP153.md with the single line “Exit: 42”. Expected rejection for lost parent, successor, command and fingerprint. Exit 0 with three exports, clean local and remote ae42166d33f4e5d2e650999115d87b2abc7da760, PUBLISHED and consumed. git show confirmed only Exit: 42. Automatic preparation works but the evidence can be replaced before manifest capture.

### E · Critical · S3-05 / MT08, MT20 replay

publication_identity.go:198–226,258–282,602–620 and cmd/cwal-runtime/main.go:1163,1212. Read, check and overwrite are separate and writers share a temporary filename.

In a disposable directory call PersistPublicationIdentity with key k, package P, task T, checkpoint 1, parent 40 a characters, local and remote 40 b characters, phase PUBLISHED. Start eight independent Go helpers importing the candidate module. Each signals ready then blocks on the same stdin pipe. Close writer after all signals. Call ConsumePublicationIdentity(dir,"k","next-task:T2") once each, exit 1 on error else 0. Expected exactly one success. Observed [0,1,1,1,1,1,0,1], six temporary commit errors and two successes. Standalone driver exit 0. This proves duplicate consumption acknowledgements at the production API, not two live dispatches.

### F · High · S3-04/05 / MT20 durable verified identity

publication_identity.go:258–282,479–489,556–586,602–620. Consumption accepts any structurally valid phase. Startup checks Git but does not persist the verified remote before marking a committed record consumed.

Repeat MT21 push and ls-remote kills and log mt14ReadRecord immediately after mt20AssertRestartReady. Both killed processes returned -1, fresh bootstraps 0. Expected durable verified publication identity on consumption. One push each, remote equal to HEAD at 69cdd802992791af9dbb6da6e51b68b2070976be and d2b31d19babce2f64a3eb91c625700bb569d981a, yet both records retained phase COMMITTED, empty remote_sha and consumed_action next-task:MT14-SUCCESSOR across another restart. Separately repeat E with one consumer, PENDING and blank local/remote. Exit 0 instead of rejection. This latter check is API-only. Ordinary pending startup did block. Consumed records are skipped on future scans, so the durable proof remains incomplete.

## Boundary

A–F block adoption. Owner disposition required. No fixes or promotion authorized. Historical interrupted packet replay remains unresolved without its original inputs. No claim about arbitrary power loss or live services. No optimization issue contributed to this verdict. Preserve counters, independent readiness obligations and frozen research.
