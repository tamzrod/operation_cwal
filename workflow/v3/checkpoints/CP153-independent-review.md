# Operation CWAL V3 — CP153 independent adoption review

**Production-path adoption FAIL. Keep the existing development entry and withhold adoption.**

Reviewed tamzrod/operation_cwal on v3-preparation at [ea71cb18204bd00f31a96bbd1165534096f1e71b](https://github.com/tamzrod/operation_cwal/commit/ea71cb18204bd00f31a96bbd1165534096f1e71b), package V3-P001. The [original five criteria](../tasks/V3-P001-PRODUCTION-PATH-INTEGRATION.md#L7-L14), [CP138 independent review](CP138-independent-review.md), MT01–MT14 and CP140–CP153 govern this assessment. All runtime line references below point to the immutable reviewed source. The review left the original checkout clean and implementation unchanged. CP154 preserves these observations without rerunning the audit.

## Acceptance scorecard

| Slice | CP138 | CP153 | Decisive evidence |
|---|---|---|---|
| 1. Repository-root resolution | PARTIAL | **PARTIAL** | Shared root, optional trust, incomplete writer exclusion and attribution |
| 2. Eligible task selection | PARTIAL | **PARTIAL** | Better filtering and planning, incomplete ownership, CURRENT validation and queue hydration |
| 3. Verification and durable transition | FAIL | **FAIL** | Incomplete default verification, publication bypass and missing crash recovery |
| 4. Production entry integration | FAIL | **FAIL** | Normal executable stops at LOAD_CURRENT |
| 5. End-to-end validation | FAIL | **FAIL** | MT14 supplies missing production behavior and changes persistence ordering |

**0 PASS · 2 PARTIAL · 3 FAIL.** Individual CP138 defects were corrected. No slice meets every original acceptance condition.

## Validation and scope

Go 1.26.8 linux/amd64. The reviewer built the pinned CLI, used disposable repositories with local bare remotes, restricted Git to file transport and added observation tests by external Go overlay. No live model session ran. Counting fakes intercepted the model and ICC child boundaries. The normal executable could not reach publication, so the downstream probes deliberately used MT14 scaffolding to isolate the actual verification and publisher methods. Those observations do not establish successful normal execution.

| Check from runtime/v3 | Actual exit |
|---|---:|
| Standalone CLI build | 0 |
| Focused MT and bootstrap integration | 0 |
| Full regression | 0 |
| Standalone vet | 0 |
| Race suite | 0 |
| Independent observation harness | 0 |
| Separate replay of observation harness | 0 |

An initial concurrent vet invocation exited 1. Standalone vet subsequently exited 0 with no diagnostics. The harness reports observations, including failures of the candidate. Its exit status indicates completion only.

```bash
go test -count=1 -run 'Test(MT|BootstrapIntegration|Bootstrap.*(Selector|Package|Identity))' ./...
go test -count=1 ./...
go vet ./...
go test -race -count=1 ./...
```

## 1. Repository-root resolution — PARTIAL

[initialization.go:106–258](https://github.com/tamzrod/operation_cwal/blob/ea71cb18204bd00f31a96bbd1165534096f1e71b/runtime/v3/initialization.go#L106-L258) and [cmd/cwal-runtime/main.go:431–475](https://github.com/tamzrod/operation_cwal/blob/ea71cb18204bd00f31a96bbd1165534096f1e71b/runtime/v3/cmd/cwal-runtime/main.go#L431-L475) anchor state, context and provenance at the resolved root, validate configured expectations and fetch the resolved remote. Root invocation A by writer one returned READY/0. A nested invocation reusing A by writer two returned BLOCKED/1 for conflicting identity. Removing the required roadmap returned BLOCKED/1 with the specific diagnostic reproduced in the transcript. This verifies the current negative control. The historical interrupted packet was not reconstructed from its exact original inputs.

**S1-01. Trusted identity remains optional.** [cmd/cwal-runtime/main.go:167–170](https://github.com/tamzrod/operation_cwal/blob/ea71cb18204bd00f31a96bbd1165534096f1e71b/runtime/v3/cmd/cwal-runtime/main.go#L167-L170) defaults the repository to empty. [bootstrap.go:736–747](https://github.com/tamzrod/operation_cwal/blob/ea71cb18204bd00f31a96bbd1165534096f1e71b/runtime/v3/bootstrap.go#L736-L747) accepts it. With a synchronized wrong/other remote retaining the expected branch, upstream and package, explicit tamzrod/operation_cwal returned BLOCKED/1. Omitting the flag returned READY/0.

**S1-02. Distinct attempts bypass writer exclusion.** The nested writer two retried under B while A remained active for the same package, CURRENT and checkpoint. B returned READY/0. [initialization.go:232–258](https://github.com/tamzrod/operation_cwal/blob/ea71cb18204bd00f31a96bbd1165534096f1e71b/runtime/v3/initialization.go#L232-L258) and [attempt_provenance.go:85–99](https://github.com/tamzrod/operation_cwal/blob/ea71cb18204bd00f31a96bbd1165534096f1e71b/runtime/v3/attempt_provenance.go#L85-L99) check the supplied ID. [single_writer.go:8–38](https://github.com/tamzrod/operation_cwal/blob/ea71cb18204bd00f31a96bbd1165534096f1e71b/runtime/v3/single_writer.go#L8-L38) uses process-local state. No package-wide exclusion was established.

**S1-03. Stale baseline accepted.** After registering E, changing task records, committing and synchronizing a new HEAD at the same CURRENT and checkpoint, E with the original writer again returned READY/0. Registration compares task, package, checkpoint and writer but omits baseline SHA. [cmd/cwal-runtime/main.go:554–585](https://github.com/tamzrod/operation_cwal/blob/ea71cb18204bd00f31a96bbd1165534096f1e71b/runtime/v3/cmd/cwal-runtime/main.go#L554-L585) also omits baseline and writer comparisons. Unknown dirty work is preserved, but interrupted attempt attribution is incomplete.

## 2. Eligible task selection — PARTIAL

[eligible_task_selector.go:87–156](https://github.com/tamzrod/operation_cwal/blob/ea71cb18204bd00f31a96bbd1165534096f1e71b/runtime/v3/eligible_task_selector.go#L87-L156) and [eligible_task_selector.go:222–314](https://github.com/tamzrod/operation_cwal/blob/ea71cb18204bd00f31a96bbd1165534096f1e71b/runtime/v3/eligible_task_selector.go#L222-L314) improve explicit status, priority, gates, dependency records and cycle handling. [bootstrap.go:183–218](https://github.com/tamzrod/operation_cwal/blob/ea71cb18204bd00f31a96bbd1165534096f1e71b/runtime/v3/bootstrap.go#L183-L218) uses the selector. A blocked queued candidate was excluded and a planning action was present across two fresh processes. The CP138 blocked-queue defect is corrected.

**S2-01. Missing ownership accepted.** [eligible_task_selector.go:255–258](https://github.com/tamzrod/operation_cwal/blob/ea71cb18204bd00f31a96bbd1165534096f1e71b/runtime/v3/eligible_task_selector.go#L255-L258) and [eligible_task_selector.go:293–304](https://github.com/tamzrod/operation_cwal/blob/ea71cb18204bd00f31a96bbd1165534096f1e71b/runtime/v3/eligible_task_selector.go#L293-L304) reject a declared foreign package but accept missing ownership. A PROMOTED record with a checked DEP dependency and a DEP record containing only Status COMPLETE was selected. Neither supplied package ownership.

**S2-02. Completed foreign CURRENT still receives READY.** State marked CURRENT COMPLETE, its task record declared COMPLETE and package OTHER, and the queued successor was BLOCKED. Two processes returned READY/0 for MT14-PREV-TASK with empty NextTask and planning present. [initialization.go:207–230](https://github.com/tamzrod/operation_cwal/blob/ea71cb18204bd00f31a96bbd1165534096f1e71b/runtime/v3/initialization.go#L207-L230) checks state package, task presence, authority and checkpoint. [bootstrap.go:175–218](https://github.com/tamzrod/operation_cwal/blob/ea71cb18204bd00f31a96bbd1165534096f1e71b/runtime/v3/bootstrap.go#L175-L218) checks context and queued candidates without establishing executable CURRENT eligibility.

**S2-03. Runtime queue missing.** [bootstrap.go:193–195](https://github.com/tamzrod/operation_cwal/blob/ea71cb18204bd00f31a96bbd1165534096f1e71b/runtime/v3/bootstrap.go#L193-L195) extracts the queue for packet selection. [controller.go:54–79](https://github.com/tamzrod/operation_cwal/blob/ea71cb18204bd00f31a96bbd1165534096f1e71b/runtime/v3/controller.go#L54-L79) carries root and state content. [state_hydration.go:73–101](https://github.com/tamzrod/operation_cwal/blob/ea71cb18204bd00f31a96bbd1165534096f1e71b/runtime/v3/state_hydration.go#L73-L101) hydrates checkpoint and task. Production source inspection found no runtime controller caller of SetQueuedObjectives. [cmd/cwal-runtime/mt14_production_path_test.go:385–389](https://github.com/tamzrod/operation_cwal/blob/ea71cb18204bd00f31a96bbd1165534096f1e71b/runtime/v3/cmd/cwal-runtime/mt14_production_path_test.go#L385-L389) supplies the queue manually. Sharing the algorithm does not establish consistent inputs.

## 3. Verification and durable transition — FAIL

**S3-01. Default evidence cannot pass validation.** [cmd/cwal-runtime/main.go:790–807](https://github.com/tamzrod/operation_cwal/blob/ea71cb18204bd00f31a96bbd1165534096f1e71b/runtime/v3/cmd/cwal-runtime/main.go#L790-L807) selects the default collector at [cmd/cwal-runtime/main.go:820–862](https://github.com/tamzrod/operation_cwal/blob/ea71cb18204bd00f31a96bbd1165534096f1e71b/runtime/v3/cmd/cwal-runtime/main.go#L820-L862). It reads HEAD, state, optional provenance and configuration policy. It supplies no required verification command identity, explicit recorded successful exit or verified timestamp. Keeping controlled quiescence and removing the injected collector produced “verification evidence incomplete (quiescence alone cannot advance): command identity missing”. [verification_transition.go:133–176](https://github.com/tamzrod/operation_cwal/blob/ea71cb18204bd00f31a96bbd1165534096f1e71b/runtime/v3/verification_transition.go#L133-L176) correctly rejected the incomplete evidence.

**S3-02. Verified inputs can drift.** After successful MT14-seam verification the probe replaced impl.go and staged unrelated runtime/v3/foreign.go. The real checkpointAndPublish returned success, persisted a record, included foreign.go and produced matching local and remote SHAs. [cmd/cwal-runtime/main.go:936–948](https://github.com/tamzrod/operation_cwal/blob/ea71cb18204bd00f31a96bbd1165534096f1e71b/runtime/v3/cmd/cwal-runtime/main.go#L936-L948) constructs a manifest from then-current changes at [cmd/cwal-runtime/main.go:1073–1106](https://github.com/tamzrod/operation_cwal/blob/ea71cb18204bd00f31a96bbd1165534096f1e71b/runtime/v3/cmd/cwal-runtime/main.go#L1073-L1106). [cmd/cwal-runtime/main.go:1111–1122](https://github.com/tamzrod/operation_cwal/blob/ea71cb18204bd00f31a96bbd1165534096f1e71b/runtime/v3/cmd/cwal-runtime/main.go#L1111-L1122) adds the publication SHA without proving the commit contains the verified implementation. This downstream failure was isolated from the earlier default collector blocker.

**S3-03. Nil manifest bypass.** The normal caller attaches a manifest. The exported publisher at [atomic_checkpoint.go:484–500](https://github.com/tamzrod/operation_cwal/blob/ea71cb18204bd00f31a96bbd1165534096f1e71b/runtime/v3/atomic_checkpoint.go#L484-L500) still falls back to [atomic_checkpoint.go:669–683](https://github.com/tamzrod/operation_cwal/blob/ea71cb18204bd00f31a96bbd1165534096f1e71b/runtime/v3/atomic_checkpoint.go#L669-L683). With a nil manifest and unrelated staged file other, publication succeeded with other, workflow/v3/state.md and workflow/v3/tasks/MT14-PREV-TASK.md. The modified implementation and untracked checkpoint remained outside the commit. Attached-manifest protections cannot enforce scope for all callers.

**S3-04. First durable identity arrives too late.** [cmd/cwal-runtime/main.go:904–994](https://github.com/tamzrod/operation_cwal/blob/ea71cb18204bd00f31a96bbd1165534096f1e71b/runtime/v3/cmd/cwal-runtime/main.go#L904-L994) loads existing identity, increments checkpoint, constructs a manifest, calls the publisher, then persists identity, resolves the successor and consumes it. [atomic_checkpoint.go:501–545](https://github.com/tamzrod/operation_cwal/blob/ea71cb18204bd00f31a96bbd1165534096f1e71b/runtime/v3/atomic_checkpoint.go#L501-L545) commits, pushes and checks remote SHA inside that call. A Git wrapper killed only the disposable publisher after each selected Git command succeeded, before the caller received its result.

| Interruption or fault | Record | Observed repository and fresh CLI |
|---|---|---|
| After add, before commit | Absent | Staged dirty successor, BLOCKED/1 twice |
| After commit, before push | Absent | Clean one commit ahead, BLOCKED/1 twice |
| Rejected push | Absent | Local ahead, BLOCKED/1 |
| After push | Absent | Equal SHAs, successor READY/0 twice |
| After ls-remote returned to wrapper | Absent | Equal SHAs, successor READY/0 twice |
| Persistence failure after successful publication | Store unavailable | Equal SHAs, successor READY/0 |

Blocking dirty or ahead work preserves uncertain changes. It does not recover the interrupted publication. The ls-remote interruption precedes the caller's comparison. The separate persistence fault covers successful publication followed by a failed identity write.

**S3-05. Unconsumed predecessor ignored.** The probe reconstructed a published but unconsumed predecessor by clearing only its consumption fields after a successful fixture publication. Both fresh processes returned READY/0 for MT14-SUCCESSOR. The predecessor action remained empty. Each trace counted one fetch and one root resolution. [initialization.go:193–258](https://github.com/tamzrod/operation_cwal/blob/ea71cb18204bd00f31a96bbd1165534096f1e71b/runtime/v3/initialization.go#L193-L258) hydrates published CURRENT. [controller.go:257–271](https://github.com/tamzrod/operation_cwal/blob/ea71cb18204bd00f31a96bbd1165534096f1e71b/runtime/v3/controller.go#L257-L271) derives its key, and [cmd/cwal-runtime/main.go:882–913](https://github.com/tamzrod/operation_cwal/blob/ea71cb18204bd00f31a96bbd1165534096f1e71b/runtime/v3/cmd/cwal-runtime/main.go#L882-L913) checks that key later at publication. Startup did not reconcile the prior key. [publication_identity.go:200–224](https://github.com/tamzrod/operation_cwal/blob/ea71cb18204bd00f31a96bbd1165534096f1e71b/runtime/v3/publication_identity.go#L200-L224) reads, checks and persists consumption without established cross-process ownership. Repeated authorization was observed. Duplicate live execution was neither attempted nor inferred. Exactly-once execution remains unproved.

**S3-06. Successor preparation supplied externally.** [cmd/cwal-runtime/main.go:919–931](https://github.com/tamzrod/operation_cwal/blob/ea71cb18204bd00f31a96bbd1165534096f1e71b/runtime/v3/cmd/cwal-runtime/main.go#L919-L931) uses “Continue with next microtask”. [atomic_checkpoint.go:418–465](https://github.com/tamzrod/operation_cwal/blob/ea71cb18204bd00f31a96bbd1165534096f1e71b/runtime/v3/atomic_checkpoint.go#L418-L465) constructs in-memory data. The manifest expects successor files already present. [controller.go:299–345](https://github.com/tamzrod/operation_cwal/blob/ea71cb18204bd00f31a96bbd1165534096f1e71b/runtime/v3/controller.go#L299-L345) resolves advancement after publication. No integrated proof establishes authorized selection, materialization and verification of coherent CURRENT and checkpoint before publication.

## 4. Production entry integration — FAIL

MT10–MT13 improved consolidated reconciliation, remote resolution, dirty and divergent rejection and deterministic packet generation. The measured bootstrap calls each resolved root once and fetched once. Independent counting fakes recorded zero forbidden opencode or python3 calls on the exercised paths. The repaired specific upstream, dirty, missing-context and READY controls passed.

**S4-01. Normal executable fails at LOAD_CURRENT.** Against the clean synchronized armed MT14 fixture with explicit trusted target, attempt, writer and offline session identifier, the unmodified CLI registered the identifier locally, reconciled successfully, read MT14-PREV-TASK at CP152 and exited 1.

```text
Runtime failed: failed to load current task: insufficient authority: have UNKNOWN, need READ_ONLY
```

[state.go:119–123](https://github.com/tamzrod/operation_cwal/blob/ea71cb18204bd00f31a96bbd1165534096f1e71b/runtime/v3/state.go#L119-L123) starts authority at UNKNOWN. [state.go:89–90](https://github.com/tamzrod/operation_cwal/blob/ea71cb18204bd00f31a96bbd1165534096f1e71b/runtime/v3/state.go#L89-L90) requires READ_ONLY to load CURRENT. [controller.go:54–66](https://github.com/tamzrod/operation_cwal/blob/ea71cb18204bd00f31a96bbd1165534096f1e71b/runtime/v3/controller.go#L54-L66) does not carry validated authority. [cmd/cwal-runtime/main.go:351–364](https://github.com/tamzrod/operation_cwal/blob/ea71cb18204bd00f31a96bbd1165534096f1e71b/runtime/v3/cmd/cwal-runtime/main.go#L351-L364) loads CURRENT before checking authority. The positive fixture cannot pass the state machine.

**S4-02. Packet success does not establish executable initialization.** [cmd/cwal-runtime/main.go:143–159](https://github.com/tamzrod/operation_cwal/blob/ea71cb18204bd00f31a96bbd1165534096f1e71b/runtime/v3/cmd/cwal-runtime/main.go#L143-L159) separates modes. [bootstrap.go:116–218](https://github.com/tamzrod/operation_cwal/blob/ea71cb18204bd00f31a96bbd1165534096f1e71b/runtime/v3/bootstrap.go#L116-L218) assembles context and selects candidates. [cmd/cwal-runtime/main.go:431–515](https://github.com/tamzrod/operation_cwal/blob/ea71cb18204bd00f31a96bbd1165534096f1e71b/runtime/v3/cmd/cwal-runtime/main.go#L431-L515) consumes a narrower result. The shared initializer is real, but the runtime cannot complete the required entry path.

## 5. End-to-end validation — FAIL

[cmd/cwal-runtime/mt11_bare_command_test.go:213–247](https://github.com/tamzrod/operation_cwal/blob/ea71cb18204bd00f31a96bbd1165534096f1e71b/runtime/v3/cmd/cwal-runtime/mt11_bare_command_test.go#L213-L247) checks root, remote, status, fetch, comparison and state read counts. [cmd/cwal-runtime/bootstrap_integration_test.go:137–193](https://github.com/tamzrod/operation_cwal/blob/ea71cb18204bd00f31a96bbd1165534096f1e71b/runtime/v3/cmd/cwal-runtime/bootstrap_integration_test.go#L137-L193) installs counting fakes. These repaired controls give meaningful evidence for packet initialization.

The [CP153 evidence](CP153.md) includes real CLI bootstrap calls, actual Git commits, push and remote checks. Between those bootstrap calls MT14 substitutes these operations.

| Required behavior | Test substitution and effect |
|---|---|
| Normal runtime orchestration | Constructs Runtime manually and calls controller transitions directly, bypassing Run and executeMicrotask |
| Validated authority | Sets READ_ONLY manually, masking LOAD_CURRENT failure |
| Queue hydration | Calls SetQueuedObjectives directly |
| Session quiescence | Injects unconditional success |
| Verification | Injects git rev-parse HEAD and an explicit exit, masking missing default evidence |
| Successor creation | Writes new CURRENT, completed previous record, implementation and checkpoint itself |
| Replay | Restores previous state to reuse the old transition key |
| Crash recovery | Commits and persists synthetic identity before push |

Sources include [cmd/cwal-runtime/mt14_production_path_test.go:177–183](https://github.com/tamzrod/operation_cwal/blob/ea71cb18204bd00f31a96bbd1165534096f1e71b/runtime/v3/cmd/cwal-runtime/mt14_production_path_test.go#L177-L183), [cmd/cwal-runtime/mt14_production_path_test.go:259–298](https://github.com/tamzrod/operation_cwal/blob/ea71cb18204bd00f31a96bbd1165534096f1e71b/runtime/v3/cmd/cwal-runtime/mt14_production_path_test.go#L259-L298), [cmd/cwal-runtime/mt14_production_path_test.go:349–390](https://github.com/tamzrod/operation_cwal/blob/ea71cb18204bd00f31a96bbd1165534096f1e71b/runtime/v3/cmd/cwal-runtime/mt14_production_path_test.go#L349-L390), [cmd/cwal-runtime/mt14_production_path_test.go:556–576](https://github.com/tamzrod/operation_cwal/blob/ea71cb18204bd00f31a96bbd1165534096f1e71b/runtime/v3/cmd/cwal-runtime/mt14_production_path_test.go#L556-L576) and [cmd/cwal-runtime/mt14_production_path_test.go:645–660](https://github.com/tamzrod/operation_cwal/blob/ea71cb18204bd00f31a96bbd1165534096f1e71b/runtime/v3/cmd/cwal-runtime/mt14_production_path_test.go#L645-L660).

[cmd/cwal-runtime/mt14_production_path_test.go:423–455](https://github.com/tamzrod/operation_cwal/blob/ea71cb18204bd00f31a96bbd1165534096f1e71b/runtime/v3/cmd/cwal-runtime/mt14_production_path_test.go#L423-L455) assigns the local SHA as RemoteSHA and persists identity before crashing without a push. [mt09_crash_injection_test.go:116–136](https://github.com/tamzrod/operation_cwal/blob/ea71cb18204bd00f31a96bbd1165534096f1e71b/runtime/v3/mt09_crash_injection_test.go#L116-L136) and [mt09_crash_injection_test.go:180–200](https://github.com/tamzrod/operation_cwal/blob/ea71cb18204bd00f31a96bbd1165534096f1e71b/runtime/v3/mt09_crash_injection_test.go#L180-L200) also construct intermediate identities. Helper recovery succeeds from these conditions. The real publisher creates its first identity after remote verification. Actual interruptions reproduced that difference. MT14 supports component integration only.

## Corrective baseline disposition

| Checkpoint | Work | Finding |
|---|---|---|
| [CP140](CP140.md) | MT01 | Root anchoring verified, attribution incomplete |
| [CP141](CP141.md) | MT02 | Explicit trust works, mandatory enforcement open |
| [CP142](CP142.md) | MT03 | Status, priority and gates improved, ownership open |
| [CP143](CP143.md) | MT04 | Planning and selector improved, CURRENT and controller inputs open |
| [CP144](CP144.md) | MT05 | Stronger validator, incomplete producer |
| [CP145](CP145.md) | MT06 | Checkpoint hydrated, authority transition and verification fail |
| [CP146](CP146.md) | MT07 | Attached manifest improved, bypass and drift remain |
| [CP147](CP147.md) | MT08 | Durable records exist, timing and predecessor handling incomplete |
| [CP148](CP148.md) | MT09 | Constructed cases pass, production ordering fails |
| [CP149](CP149.md) | MT10 | Shared initialization verified, runtime consumption incomplete |
| [CP150](CP150.md) | MT11 | Disposable bare-entry equivalent verifies bootstrap |
| [CP151](CP151.md) | MT12 | Repaired fixtures reach intended conditions |
| [CP152](CP152.md) | MT13 | Counting controls verified on measured paths |
| [CP153](CP153.md) | MT14 | Publication components exercised, full lifecycle unproved |

## Remaining bounded corrective microtasks

Recommendations only under existing CP59 scope. No implementation attempt or additional authority is created.

| Priority | Task | Acceptance evidence |
|---|---|---|
| P0 | MT15 Trusted target and ownership | Require trusted identity before fetch or registration. Establish authoritative package ownership of CURRENT, candidates and dependencies. Reject missing, ambiguous and foreign ownership. |
| P0 | MT16 Writer and interrupted attempts | Enforce package-wide exclusion across processes. Reconcile baseline, writer and attempt lifecycle. Test distinct IDs and changed HEAD. |
| P0 | MT17 Normal initialization | Carry validated authority, CURRENT eligibility and queue through one initialization. Exercise the real executable up to controlled execution. |
| P0 | MT18 Production verification | Capture actual authorized command exits and immutable implementation, state, environment and policy evidence. Reject drift before publication. |
| P0 | MT19 Coherent publication | Require manifests for every publisher. Scope implementation to authorized work. Select and prepare actionable CURRENT, completion and checkpoint before commit. |
| P0 | MT20 Durable recovery | Use existing evidence mechanisms across commit, push, SHA verification and consumption. Reconcile outstanding predecessors before successor authorization. |
| P1 | MT21 Process-boundary acceptance | Retain MT11–MT13 instrumentation. Exercise actual runtime orchestration with controlled external boundaries. Interrupt the real publisher at each durability point. Require coherent remote content, clean exit, exactly-once behavior across restarts and zero forbidden invocations. |

**Final disposition.** Withhold production adoption. Keep CP59, the safe development router, independent role and readiness gates, R1/R5 obligations, R4/R6/R7 and frozen research acceptance intact. Preserve history, counters, V1/V2 and ICC. No new subsystem, authority store, permission expansion or live trials. Require independent review of a new immutable candidate.

## Reproduction appendix

Save the following two blocks as review153.go and replay.sh in the same disposable directory. Run `bash replay.sh /path/to/operation_cwal` with a local v3-preparation branch containing the candidate, Go 1.26.8, Git and a writable Go cache. The script retains a temporary clone, checks out the pinned candidate and adds an observation test via overlay. No live credentials or session are required. Test PASS means the observation completed. Read the results below. Paths, timestamps and generated SHAs vary.

The command output uses <nil> for exit 0. The final boolean in TestReview153 packet lines indicates a planning action. A/B probe writers, C/D explicit and omitted trust, E completed foreign CURRENT then changed baseline, F missing ownership, G missing roadmap. Boundary153 interrupts the publisher subprocess. Pending153 reconstructs unconsumed state. Logs preserve the original run with trailing whitespace stripped.

### review153.go

```go
package main

import (
	"encoding/json"
	v3 "github.com/tamzrod/operation_cwal/runtime/v3"
	"os"
	"os/exec"
	"strconv"
	"strings"
	"testing"
	"time"
)

func TestReview153(t *testing.T) {
	log := mt13InstallCountingFakes(t)
	defer func() { b, _ := os.ReadFile(log); t.Logf("forbidden=%q", b) }()
	run := func(root, id, w string, a ...string) {
		c := exec.Command("/tmp/cwcli", append([]string{"-bootstrap", "-writer-id", w, "-attempt-id", id, "-session", "offline"}, a...)...)
		c.Dir = root
		b, e := c.Output()
		var p v3.BootstrapPacket
		json.Unmarshal(b, &p)
		t.Log(id, w, e, p.Status, p.CurrentTask, p.NextTask, p.Reason, p.PlanningAction != nil)
	}
	r, remote := mt14FixtureRepo(t)
	run(r, "A", "one")
	run(r+"/workflow", "A", "two")
	run(r+"/workflow", "B", "two")
	wrong := r + "/../wrong/other.git"
	os.MkdirAll(r+"/../wrong", 0755)
	os.Rename(remote, wrong)
	mt11RunGit(t, r, "remote", "set-url", "origin", wrong)
	run(r, "C", "three", "-repository", "tamzrod/operation_cwal")
	run(r, "D", "three")
	r, _ = mt14FixtureRepo(t)
	commit := func() {
		mt11RunGit(t, r, "add", ".")
		mt11RunGit(t, r, "commit", "-m", "control")
		mt11RunGit(t, r, "push")
	}
	mt11WriteFile(t, r, "workflow/v3/state.md", strings.Replace(mt14State(), "Status: IN_PROGRESS", "Status: COMPLETE", 1))
	mt11WriteFile(t, r, "workflow/v3/tasks/"+mt14TaskID+".md", "Status: COMPLETE\nPackage: OTHER\n")
	mt11WriteFile(t, r, "workflow/v3/tasks/"+mt14SuccessorID+".md", "Status: BLOCKED\n")
	commit()
	run(r, "E", "one")
	run(r, "E", "one")
	mt11WriteFile(t, r, "workflow/v3/tasks/"+mt14SuccessorID+".md", "Status: PROMOTED\n## Dependencies\n- [x] DEP\n")
	mt11WriteFile(t, r, "workflow/v3/tasks/DEP.md", "Status: COMPLETE\n")
	commit()
	run(r, "F", "one")
	run(r, "E", "one")
	os.Remove(r + "/planning/V3-RUNTIME-FIRST-ROADMAP.md")
	commit()
	run(r, "G", "one")
	for _, mode := range []string{"default", "drift", "legacy", "reject", "afterpush"} {
		r, remote = mt14FixtureRepo(t)
		rt := mt14LifecycleRuntime(t, r, mt14CaptureEvidence)
		mt14WriteSuccessorChanges(t, r)
		if mode == "default" {
			rt.captureEvidence = nil
			t.Log(mode, rt.verify())
			continue
		}
		mt11WriteFile(t, r, "other", "foreign")
		mt11RunGit(t, r, "add", "other")
		if mode == "legacy" {
			d, _ := rt.checkpoint.CreateAtomicCheckpoint(153, mt14TaskID, "done", "x", "next")
			rt.checkpoint.SetRepoRoot(r)
			t.Log(mode, rt.checkpoint.PublishAtomicCheckpoint(d), mt11RunGit(t, r, "show", "--pretty=", "--name-only", "HEAD"), mt11RunGit(t, r, "status", "--porcelain"))
			continue
		}
		mt11RunGit(t, r, "restore", "--staged", "other")
		os.Remove(r + "/other")
		if e := rt.verify(); e != nil {
			t.Fatal(e)
		}
		if mode == "drift" {
			mt11WriteFile(t, r, "runtime/v3/impl.go", "changed after verification\n")
			mt11WriteFile(t, r, "runtime/v3/foreign.go", "foreign\n")
			mt11RunGit(t, r, "add", "runtime/v3/foreign.go")
		}
		if mode == "reject" {
			os.WriteFile(remote+"/hooks/pre-receive", []byte("#!/bin/sh\nexit 1\n"), 0755)
		}
		if mode == "afterpush" {
			os.WriteFile(remote+"/hooks/post-receive", []byte("#!/bin/sh\nmkdir -p "+r+"/.cwal\ntouch "+r+"/.cwal/publications\n"), 0755)
		}
		e := rt.checkpointAndPublish()
		rec, err := v3.LoadPublicationIdentity(r, mt14TransitionKey)
		t.Log(mode, e, "record", rec != nil, err, "match", mt14RemoteSHA(t, r) == strings.TrimSpace(mt11RunGit(t, r, "rev-parse", "HEAD")), mt11RunGit(t, r, "show", "--pretty=", "--name-only", "HEAD"))
		run(r, mode, "one")
	}
}
func TestBoundary153(t *testing.T) {
	if r := os.Getenv("CW_REVIEW_ROOT"); r != "" {
		rt := mt14LifecycleRuntime(t, r, mt14CaptureEvidence)
		mt14WriteSuccessorChanges(t, r)
		if err := rt.verify(); err != nil {
			t.Fatal(err)
		}
		os.Setenv("CW_PID", strconv.Itoa(os.Getpid()))
		t.Fatal(rt.checkpointAndPublish())
		return
	}
	log := mt13InstallCountingFakes(t)
	git, _ := exec.LookPath("git")
	dir := t.TempDir()
	os.WriteFile(dir+"/git", []byte("#!/bin/sh\nset -e\nif [ \"$CW_PID\" = \"$PPID\" ] && [ \"$1\" = \"$POINT\" ]; then\n"+git+" \"$@\"\nkill -KILL \"$CW_PID\"\nelse exec "+git+" \"$@\"; fi\n"), 0755)
	for _, point := range []string{"add", "commit", "push", "ls-remote"} {
		r, _ := mt14FixtureRepo(t)
		cmd := exec.Command(os.Args[0], "-test.run=^TestBoundary153$")
		cmd.Env = append(os.Environ(), "CW_REVIEW_ROOT="+r, "POINT="+point, "PATH="+dir+":"+os.Getenv("PATH"))
		b, e := cmd.CombinedOutput()
		if e == nil || !strings.Contains(e.Error(), "killed") {
			t.Fatal(string(b), e)
		}
		rec, err := v3.LoadPublicationIdentity(r, mt14TransitionKey)
		t.Log(point, e, "record", rec != nil, err, "match", mt14RemoteSHA(t, r) == strings.TrimSpace(mt11RunGit(t, r, "rev-parse", "HEAD")))
		for _, id := range []string{"restart1", "restart2"} {
			c := exec.Command("/tmp/cwcli", "-bootstrap", "-writer-id", "one", "-attempt-id", id, "-repository", "tamzrod/operation_cwal")
			c.Dir = r
			b, e := c.Output()
			var p v3.BootstrapPacket
			json.Unmarshal(b, &p)
			t.Log(id, e, p.Status, p.CurrentTask, p.Reason)
		}
	}
	r, _ := mt14FixtureRepo(t)
	c := exec.Command("/tmp/cwcli", "-session", "offline", "-writer-id", "one", "-attempt-id", "normal", "-repository", "tamzrod/operation_cwal")
	c.Dir = r
	b, e := c.CombinedOutput()
	t.Log(e, string(b))
	b, _ = os.ReadFile(log)
	t.Logf("forbidden=%q", b)
}
func TestPending153(t *testing.T) {
	log := mt13InstallCountingFakes(t)
	r, _ := mt14FixtureRepo(t)
	rt := mt14LifecycleRuntime(t, r, mt14CaptureEvidence)
	mt14WriteSuccessorChanges(t, r)
	if err := rt.verify(); err != nil {
		t.Fatal(err)
	}
	if err := rt.checkpointAndPublish(); err != nil {
		t.Fatal(err)
	}
	rec, _ := v3.LoadPublicationIdentity(r, mt14TransitionKey)
	rec.ConsumedAction = ""
	rec.ConsumedAt = time.Time{}
	if err := v3.PersistPublicationIdentity(r, rec); err != nil {
		t.Fatal(err)
	}
	for _, id := range []string{"first", "second"} {
		trace := t.TempDir() + "/trace"
		cmd := exec.Command("/tmp/cwcli", "-bootstrap", "-repository", "tamzrod/operation_cwal", "-writer-id", "one", "-attempt-id", id)
		cmd.Dir = r
		cmd.Env = append(os.Environ(), "GIT_TRACE="+trace)
		b, e := cmd.Output()
		var p v3.BootstrapPacket
		json.Unmarshal(b, &p)
		rec, _ = v3.LoadPublicationIdentity(r, mt14TransitionKey)
		data, _ := os.ReadFile(trace)
		t.Logf("%s %v %s %s previous consumed=%q fetch=%d root=%d", id, e, p.Status, p.CurrentTask, rec.ConsumedAction, strings.Count(string(data), "built-in: git fetch origin"), strings.Count(string(data), "built-in: git rev-parse --show-toplevel"))
	}
	b, _ := os.ReadFile(log)
	t.Logf("forbidden=%q", b)
}
```

### replay.sh

```bash
#!/bin/bash
set -eu
here=$(cd "$(dirname "$0")" && pwd)
tmp=$(mktemp -d)
export GIT_ALLOW_PROTOCOL=file GOPROXY=off
git clone --quiet --no-hardlinks --branch v3-preparation "${1:-.}" "$tmp/repo"
cd "$tmp/repo"
git checkout --quiet --detach ea71cb18204bd00f31a96bbd1165534096f1e71b
cd runtime/v3
go build -o "$tmp/cwcli" ./cmd/cwal-runtime
sed "s|/tmp/cwcli|$tmp/cwcli|g" "$here/review153.go" > "$tmp/review153.go"
printf '{"Replace":{"%s/cmd/cwal-runtime/review153_test.go":"%s/review153.go"}}\n' "$PWD" "$tmp" > "$tmp/overlay.json"
go test -overlay="$tmp/overlay.json" -run 'Test(Boundary|Review|Pending)153' -count=1 -v ./cmd/cwal-runtime
```

### focus153

```text
ok  	github.com/tamzrod/operation_cwal/runtime/v3	3.428s
ok  	github.com/tamzrod/operation_cwal/runtime/v3/cmd/cwal-runtime	4.356s
```

### reg153

```text
ok  	github.com/tamzrod/operation_cwal/runtime/v3	7.391s
ok  	github.com/tamzrod/operation_cwal/runtime/v3/cmd/cwal-runtime	10.588s
```

### race153

```text
ok  	github.com/tamzrod/operation_cwal/runtime/v3	32.965s
ok  	github.com/tamzrod/operation_cwal/runtime/v3/cmd/cwal-runtime	13.321s
```

### evidence153

```text
=== RUN   TestReview153
    review153_test.go:23: A one <nil> READY MT14-PREV-TASK MT14-SUCCESSOR  false
    review153_test.go:23: A two exit status 1 BLOCKED   failed to register attempt provenance: conflicting identity for attempt A: existing task="MT14-PREV-TASK" package="V3-P001" checkpoint=152 writer="one" false
    review153_test.go:23: B two <nil> READY MT14-PREV-TASK MT14-SUCCESSOR  false
    review153_test.go:23: C three exit status 1 BLOCKED   unexpected repository "wrong/other": configured trusted target "tamzrod/operation_cwal" false
    review153_test.go:23: D three <nil> READY MT14-PREV-TASK MT14-SUCCESSOR  false
    review153_test.go:23: E one <nil> READY MT14-PREV-TASK   true
    review153_test.go:23: E one <nil> READY MT14-PREV-TASK   true
    review153_test.go:23: F one <nil> READY MT14-PREV-TASK MT14-SUCCESSOR  false
    review153_test.go:23: E one <nil> READY MT14-PREV-TASK MT14-SUCCESSOR  false
    review153_test.go:23: G one exit status 1 BLOCKED MT14-PREV-TASK  context payload unavailable: missing required context reference roadmap: /tmp/TestReview1532123556306/003/repo/planning/V3-RUNTIME-FIRST-ROADMAP.md false
2026/12/16 09:41:51 Phase 2: Load current task
2026/12/16 09:41:51 Current task: MT14-PREV-TASK (checkpoint 152)
2026/12/16 09:41:51 Phase 5: Verify
2026/12/16 09:41:51 Verifying quiescence for session: mt14-session
    review153_test.go:61: default verification evidence incomplete (quiescence alone cannot advance): command identity missing
2026/12/16 09:41:52 Phase 2: Load current task
2026/12/16 09:41:52 Current task: MT14-PREV-TASK (checkpoint 152)
2026/12/16 09:41:52 Phase 5: Verify
2026/12/16 09:41:52 Verifying quiescence for session: mt14-session
2026/12/16 09:41:52 Verification completed for session mt14-session with complete captured evidence
2026/12/16 09:41:52 Phase 6: Checkpoint and publish
2026/12/16 09:41:52 Verified publication dispatched successor task: MT14-SUCCESSOR
2026/12/16 09:41:52 Checkpoint and publish completed (SHA: 301bf5abc1705d6ee9b7084c0fea7a100e7e03a5)
    review153_test.go:90: drift <nil> record true <nil> match true runtime/v3/foreign.go
        runtime/v3/impl.go
        workflow/v3/checkpoints/CP153.md
        workflow/v3/state.md
        workflow/v3/tasks/MT14-PREV-TASK.md

    review153_test.go:23: drift one <nil> READY MT14-SUCCESSOR   true
2026/12/16 09:41:52 Phase 2: Load current task
2026/12/16 09:41:52 Current task: MT14-PREV-TASK (checkpoint 152)
    review153_test.go:69: legacy <nil> other
        workflow/v3/state.md
        workflow/v3/tasks/MT14-PREV-TASK.md
          M runtime/v3/impl.go
        ?? workflow/v3/checkpoints/

2026/12/16 09:41:52 Phase 2: Load current task
2026/12/16 09:41:52 Current task: MT14-PREV-TASK (checkpoint 152)
2026/12/16 09:41:52 Phase 5: Verify
2026/12/16 09:41:52 Verifying quiescence for session: mt14-session
2026/12/16 09:41:52 Verification completed for session mt14-session with complete captured evidence
2026/12/16 09:41:52 Phase 6: Checkpoint and publish
    review153_test.go:90: reject failed to publish checkpoint: failed to push to remote: failed to push to remote: exit status 1 record false <nil> match false runtime/v3/impl.go
        workflow/v3/checkpoints/CP153.md
        workflow/v3/state.md
        workflow/v3/tasks/MT14-PREV-TASK.md

    review153_test.go:23: reject one exit status 1 BLOCKED   branch is ahead of trusted upstream origin/v3-preparation by 1 commits: publication requires the gated checkpoint path false
2026/12/16 09:41:52 Phase 2: Load current task
2026/12/16 09:41:52 Current task: MT14-PREV-TASK (checkpoint 152)
2026/12/16 09:41:52 Phase 5: Verify
2026/12/16 09:41:52 Verifying quiescence for session: mt14-session
2026/12/16 09:41:52 Verification completed for session mt14-session with complete captured evidence
2026/12/16 09:41:52 Phase 6: Checkpoint and publish
    review153_test.go:90: afterpush failed to persist publication identity: failed to create publication identity store /tmp/TestReview1532123556306/008/repo/.cwal/publications: mkdir /tmp/TestReview1532123556306/008/repo/.cwal/publications: not a directory record false failed to read publication identity record /tmp/TestReview1532123556306/008/repo/.cwal/publications/CP152__MT14-PREV-TASK.json: open /tmp/TestReview1532123556306/008/repo/.cwal/publications/CP152__MT14-PREV-TASK.json: not a directory match true runtime/v3/impl.go
        workflow/v3/checkpoints/CP153.md
        workflow/v3/state.md
        workflow/v3/tasks/MT14-PREV-TASK.md

    review153_test.go:23: afterpush one <nil> READY MT14-SUCCESSOR   true
    review153_test.go:16: forbidden=""
--- PASS: TestReview153 (1.25s)
=== RUN   TestBoundary153
    review153_test.go:118: add signal: killed record false <nil> match true
    review153_test.go:125: restart1 exit status 1 BLOCKED  working tree is dirty: M  runtime/v3/impl.go
        A  workflow/v3/checkpoints/CP153.md
        M  workflow/v3/state.md
        M  workflow/v3/tasks/MT14-PREV-TASK.md
    review153_test.go:125: restart2 exit status 1 BLOCKED  working tree is dirty: M  runtime/v3/impl.go
        A  workflow/v3/checkpoints/CP153.md
        M  workflow/v3/state.md
        M  workflow/v3/tasks/MT14-PREV-TASK.md
    review153_test.go:118: commit signal: killed record false <nil> match false
    review153_test.go:125: restart1 exit status 1 BLOCKED  branch is ahead of trusted upstream origin/v3-preparation by 1 commits: publication requires the gated checkpoint path
    review153_test.go:125: restart2 exit status 1 BLOCKED  branch is ahead of trusted upstream origin/v3-preparation by 1 commits: publication requires the gated checkpoint path
    review153_test.go:118: push signal: killed record false <nil> match true
    review153_test.go:125: restart1 <nil> READY MT14-SUCCESSOR
    review153_test.go:125: restart2 <nil> READY MT14-SUCCESSOR
    review153_test.go:118: ls-remote signal: killed record false <nil> match true
    review153_test.go:125: restart1 <nil> READY MT14-SUCCESSOR
    review153_test.go:125: restart2 <nil> READY MT14-SUCCESSOR
    review153_test.go:132: exit status 1 CWAL Runtime v0.1.0 starting
        Package: V3-P001
        Branch: v3-preparation
        Upstream: origin/v3-preparation
        Context budget: 20000 tokens (warning at 16000)
        Registering managed session: offline
        Session offline registered successfully
        Phase 1: Reconciliation
        Initialization: repository=tamzrod/operation_cwal branch=v3-preparation upstream=origin/v3-preparation clean=true fetched=true fast-forwarded=false ahead=0 behind=0
        Phase 2: Load current task
        Current task: MT14-PREV-TASK (checkpoint 152)
        Runtime failed: failed to load current task: insufficient authority: have UNKNOWN, need READ_ONLY

    review153_test.go:134: forbidden=""
--- PASS: TestBoundary153 (0.81s)
=== RUN   TestPending153
2026/12/16 09:41:53 Phase 2: Load current task
2026/12/16 09:41:53 Current task: MT14-PREV-TASK (checkpoint 152)
2026/12/16 09:41:53 Phase 5: Verify
2026/12/16 09:41:53 Verifying quiescence for session: mt14-session
2026/12/16 09:41:53 Verification completed for session mt14-session with complete captured evidence
2026/12/16 09:41:53 Phase 6: Checkpoint and publish
2026/12/16 09:41:53 Verified publication dispatched successor task: MT14-SUCCESSOR
2026/12/16 09:41:53 Checkpoint and publish completed (SHA: cb9eb7d86604af7330d87c978ea64bdf0abef5fe)
    review153_test.go:163: first <nil> READY MT14-SUCCESSOR previous consumed="" fetch=1 root=1
    review153_test.go:163: second <nil> READY MT14-SUCCESSOR previous consumed="" fetch=1 root=1
    review153_test.go:166: forbidden=""
--- PASS: TestPending153 (0.22s)
PASS
ok  	github.com/tamzrod/operation_cwal/runtime/v3/cmd/cwal-runtime	2.290s
```
