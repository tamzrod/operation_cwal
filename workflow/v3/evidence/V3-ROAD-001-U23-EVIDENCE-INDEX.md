# V3-ROAD-001 · U23 evidence index

Package: V3-P001 · Branch: v3-preparation · Repository: tamzrod/operation_cwal
Attempt: V3-ROAD-001-U23-ATTEMPT-1 (registered at 43804e0 before implementation mutation).
Parent: 43804e0e472960e9dc3167af16bb9985ac4260b5 (U23 registration commit, on CP189 5aa6a5761b99cb0e5af4a8f6f14d3d394adedcb8).

Governing references:
- Approved plan revision 41937210d284dafb3409e33a8473c137321fdccc (V3-ROAD-001-PLAN, work-order row 23).
- Frozen contract revision 1, first publication 6e7d8e893403f905eb228e0f2d411a84dcc02545 (V3-ROAD-001-CONTRACT; rows R1–R10 at lines 13–22).
- Immutable design baseline CP163 e78be21bcf824bfd25a19a1e388f77af954f15a3; independent findings at CP162-independent-review.md.
- DESIGN implementation decision 9 (Decision, U23–26): a candidate commit cannot record its own final SHA inside its tree. This index therefore carries the parent and reproducible evidence references only. The observed candidate SHA, remote equality and clean-checkout status are recorded in the post-publication observation record (CP190 addendum and state.md CURRENT) and delivered to independent review with this index.

## 1. Unit ledger U01–U22

Every unit completed successfully under its registered attempt identity with focused/full/vet/race EXIT 0 (go1.26.8 linux/amd64). No failure counters were incremented for any V3-ROAD-001 unit. MT01–MT21 and all historical counters are preserved, not reset.

| Unit | Attempt registration | Completed | Evidence | Deliverable |
|---|---|---|---|---|
| U01 | CP164 | CP165 | CP165 | Baseline executable and guard instrumentation (u01_baseline_harness_test.go) against pinned CP163 runtime; fake sentinel detected. |
| U02 | CP165 | CP166 | CP166 | External A/B contention tests (u02_ab_contention_test.go); findings A and B red baselines archived. |
| U03 | CP166 | CP167 | CP167 | External C/D scope-publication tests (u03_cd_scope_publication_test.go); findings C and D red baselines archived. |
| U04 | CP167 | CP168 | CP168 | External E/F publication tests (u04_ef_publication_test.go); findings E and F red baselines archived. |
| U05 | CP168 | CP169 | CP169 | OS ownership and replace primitives (os_ownership.go): stable common-dir handle, nonblocking flock, atomic sibling replacement. |
| U06 | CP169 | CP170 | CP170 | Invocation ownership wired through Initialize/Bootstrap/Run (invocation_ownership.go); release on every exit. |
| U07 | CP170 | CP171 | CP171 | Attempt-store serialization and owner carry; identity validated before writing. |
| U08 | CP171 | CP172 | CP172 | Execution claim write-ahead marker (RecordExecutionClaim/RecordWorkerResult); unknown outcome blocks, never inferred failed. |
| U09 | CP172 | CP173 | CP173 | Owned forward-only publication transitions (TransitionPublicationIdentity) before their first producer. |
| U10 | CP173 | CP174 | CP174 | Immutable input capture beside scope collection (input_capture.go); torn-write persistence correction reproduced at parent and corrected under the same attempt. |
| U11 | edb3867 | CP175 | CP175 | Collector bound to isolated materialization and frozen input identity (verification_materialization.go). |
| U12 | aa12ca9 | CP176 | CP176 | One prepared eligible action bound across selection and resolution; mismatched revalidation never substitutes. |
| U13 | f160d2d | CP177 | CP177 | Exact output rendering extracted from prepareSuccessor (successor_render.go); golden record comparison. |
| U14 | 3916fbf (resumed per CP179 after owner LD01 resolution, same attempt identity) | CP181 | CP181 | Rendered outputs joined to frozen tree; PENDING intent persisted before first workflow output (successor_seal.go). |
| U15 | pre-CP182 session registration | CP182 | CP182 | Sealed commit validation at PublishAtomicCheckpoint; tampered index never pushed. |
| U16 | 3194c66 | CP183 | CP183 | Pinned-object push, exact remote ref verification, PUBLISHED persisted before success. |
| U17 | 79abfe0 | CP184 | CP184 | Unified remote proof for startup and ResumePendingPublication; reload under ownership. |
| U18 | 3ec521a | CP185 | CP185 | ConsumePublicationIdentity as conditional owned claim; distinct already-consumed outcome. |
| U19 | 99a5a9f | CP186 | CP186 | Normal, resume and startup routed through the shared claim; matching prior claim is recovery observation only. |
| U20 | 3ca1667 | CP187 | CP187 | Process tests covering PLAN lines 48–50 (u20_restart_paired_test.go, 8 cuts). |
| U21 | d8b16e9 | CP188 | CP188 | Process tests covering PLAN lines 51–53 (u21_restart_paired_test.go, 10 cuts). |
| U22 | 3c12121 | CP189 | CP189 | Integrated red/green witness run (u22_integrated_test.go): six paired findings, all 18 restart cuts, normal executable and packet controls. |

## 2. Findings A–F: archived red baselines and green controls

Red baselines are historical witnesses archived at CP166–CP168 against the pinned CP163 runtime; they are cited, not re-executed, because the current tree carries the named corrections. The equivalent-boundary rule applies: each green control demonstrates its finding's corrected boundary explicitly through the production executable path — no helper-only closure (CP189).

| Finding | Contract rows | Red baseline (archived) | Green controls |
|---|---|---|---|
| A — concurrent distinct writers admitted | R2/R8 | CP166: twelve distinct writers alternating root/nested cwd released together; baseline admitted three in one run. | U05–U07 (CP169–CP171) ownership and serialization; U22 pair A (CP189): exactly one writer admitted, eleven busy-lock losers, serial same/conflicting identity controls hold. |
| B — shared attempt/writer enters worker twice | R2/R9 | CP166: two worker markers, two managed edits, both invocations reached Phase 4. | U06–U08 (CP170–CP172) ownership through Run and durable claim before first worker effect; U22 pair B (CP189): one worker PID and one managed edit, loser blocked before the worker, zero forbidden calls. |
| C — post-verification implementation resampled | R4/R5 | CP167: late marker appended after preparation was published in committed impl.go and consumed next-task:MT14-SUCCESSOR. | U10–U11 (CP174–CP175) immutable capture and isolated materialization; U14–U15 (CP181–CP182) sealed expectation; U22 pair C (CP189): early drift rejection exit 1, late edit blocked by sealed-manifest fingerprint validation, remote never advances. |
| D — prepared checkpoint substituted | R5/R9 | CP167: prepared checkpoint replaced with "Exit: 42" before manifest capture was published and consumed. | U12–U15 (CP176–CP182) bound action, rendered bytes and sealed validation; U22 pair D (CP189): substituted checkpoint rejected by sealed-manifest validation; clean control publishes exact bytes with all evidence fields and selected CURRENT. |
| E — duplicate consumption wins | R7 | CP168: eight independent consumers against one PUBLISHED record returned exits [1 1 1 1 0 1 0 1] with two successes and duplicate acknowledgements. | U09 (CP173) owned transitions; U18–U19 (CP185–CP186) conditional owned claim; U22 pair E (CP189): exactly one fresh claim success, losers blocked or observing the identical completed claim, prior bytes stable, serial replay rejection holds. |
| F — COMMITTED consumed without remote proof | R6/R7 | CP168: push and ls-remote kills left records retaining phase COMMITTED, empty remote_sha and consumed_action across restarts; single consumer against a PENDING blank record was accepted. | U14 (CP181), U16–U19 (CP183–CP186) pinned push, durable PUBLISHED proof before claim, pending consumption rejected; U22 pair F (CP189): kill recovery records the PUBLISHED boundary with the verified remote SHA before consumption and reconciles exactly once. |

## 3. Contract rows R1–R10 evidence index

Contract lines 13–22 at first publication 6e7d8e8. Each row requires both success and adverse observations; the independent reviewer reruns each row at the same immutable candidate (U24–U26).

| Row | Positive evidence | Negative/interruption evidence | Status at U23 |
|---|---|---|---|
| R1 · S1 MT01–02,15–16 | Entry/identity controls: MT11 bare-command ready from root and nested cwd (mt11_bare_command_test.go); bootstrap identity/resume controls; U06 ownership wiring (CP170). | Decoy/missing-reference/outside-Git/wrong-target/tracking-mismatch/stale-baseline/conflicting-identity blockers in MT11/MT15–17 and bootstrap fixtures; U02 busy-lock losers (CP166, CP189). | Controlled. Historical interrupted-packet inputs UNRESOLVED — see §5; S1 remains PARTIAL pending owner disposition. |
| R2 · S1/S4/S5 MT10,16,21 · A/B | U05–U08 (CP169–CP172): one active writer, register before mutation, claim before first worker effect; U22 pairs A/B (CP189). | Twelve-writer contention with eleven losers; identical-attempt re-entry blocked; no automatic replay on unknown outcome (CP166, CP172, CP189). | Controlled. |
| R3 · S2 MT03–04,15,17 | Hydration/selection controls MT03–04/15/17; U12 bound prepared action (CP176). | No label execution, oscillation, completed replay, gate bypass, stale/cyclic/foreign dependency, empty executable READY; mismatched revalidation cannot advance (CP176). | Controlled. |
| R4 · S3 MT05–06,18 · C | U10 capture (CP174), U11 materialization and frozen input identity (CP175); MT18 evidence controls. | Missing/failed/stale/incomplete/changed evidence blocks; post-verification scope changes cannot authorize publication (CP174–CP175, CP189 pair C). | Controlled. |
| R5 · S3 MT07,19,21 · D | U12–U15 (CP176–CP182): preparation advances CURRENT once, exact scoped commit matches manifest/modes/contents/parent/verification; MT07/MT19 controls. | Missing/empty manifest, omitted paths, unrelated staged/unstaged work, replaced records, stale state, incoherent successor rejected; foreign bytes preserved (CP182, CP189 pair D). | Controlled. |
| R6 · S3 MT08–09,20 · F | U14 PENDING intent before first workflow output (CP181); U16 pinned push and exact remote verification (CP183); U17 unified remote proof (CP184); U21 cuts lines 51–53 (CP188). | Interruptions at each boundary; unknown/divergent/mismatched/unproven history, lost acknowledgement or failed persistence cannot cause inferred success, duplicate mutation or premature dispatch (CP183–CP184, CP188). | Controlled. |
| R7 · S3/S5 MT08–09,20–21 · E | U09 owned transitions (CP173); U18 conditional owned claim with distinct already-consumed outcome (CP185); U19 shared-claim routing (CP186). | Concurrent duplicate acknowledgements rejected; blank/conflicting actions, pending/unverified consumption and repeat dispatch blocked; serial restart cannot erase or alter proof (CP185–CP186, CP189 pair E). | Controlled. |
| R8 · S4 MT10–13,17 | One deterministic initialization and fetch, clean strictly-behind fast-forward only, compact actionable READY exit 0 (MT10–13 controls; U06 single-initialization counts, CP170). | Dirty, ahead, diverged, failed fetch, missing context, absent armed inputs, wrong authority and second writer block specifically; broken upstream distinguished from dirty exit 1 (bootstrap fixtures, CP170). | Controlled. |
| R9 · S5 MT11–14,21 | Actual Run through executeMicrotask, verification, preparation, commit, remote equality, clean exit, successor and fresh restart (MT11–14/21; U20–U22 process controls, CP187–CP189). | Active session, command failure, rejected push, incorrect remote reply and predecessor replay cannot advance without proof; counting fakes detect deliberate harness calls; zero forbidden model calls and autonomous launches (CP187–CP189). | Controlled. |
| R10 · S5 original verification | Focused MT and corrective controls, full Go regression, vet and race on the pinned candidate — actual exits recorded in the post-publication observation record (CP190 addendum). | No masked failures, skipped required controls, weakened assertions, wrong earlier blockers or helper-only end-to-end claims; counters, authority, independent and frozen research gates preserved. | Exits recorded post-publication per work-order row 23 sequence. |

## 4. Historical adoption status (preserved)

- CP162 independent adoption review: FAIL — S1 PARTIAL, S2 PASS, S3 FAIL, S4 PARTIAL, S5 PARTIAL; findings A–F open at that time. All six findings now carry archived red baselines and green controls through the production executable path (CP189 integrated witness run).
- CP163 adoption FAIL preserved. Production entry withheld throughout; candidate 5c85ab4e4282f352a33508ce0aa5859f219970ae remains the historical CP162 candidate, not the current one.
- This index cannot approve adoption. Only the independent U24–U26 reviewer issues the one durable decision.

## 5. Historical evidence exception (R1) — UNRESOLVED

CP138 and CP163 could not recover the original interrupted packet inputs. Checked once per the frozen contract: UNRESOLVED. The missing evidence is recorded here and the existing obligation is referred to the owner. A synthetic missing-reference test cannot close it. No implementation iteration was performed to recover absent history, and the obligation is not silently waived. Without resolution S1 remains PARTIAL and adoption held. Any owner disposition changing the requirement must be explicit and separately versioned.

## 6. Frozen suite and reviewer reproduction

Frozen suite commands (run in runtime/v3, go1.26.8 linux/amd64, real exits, no pipeline masking):

- Focused: `go test -run 'TestMT|TestU' -count=1 ./...`
- Full regression: `go test -count=1 ./...`
- Vet: `go vet ./...`
- Race: `go test -race -count=1 ./...`

Per work-order row 23 the suite runs on the pinned candidate after publication and independent SHA observation; actual exits are recorded in the post-publication observation record (CP190 addendum and state.md CURRENT), never inside the candidate tree.

Reviewer reproduction: check out the observed candidate SHA recorded in the observation record. The candidate adds only workflow evidence documents over parent 43804e0 — verify with `git diff --stat 43804e0 <candidate> -- runtime/` (expected empty). Run the four commands above at that SHA. All final controls must run against the same immutable candidate; if candidate identity changes, stop and report evidence mismatch.

## 7. Stop boundary

After verified U23 completion: development stops and the independent U24–U26 reviewer gate holds. No automatic next corrective cycle. No live trial, router change, main/PR/merge/force or permission escalation. Production adoption remains withheld; the frozen contract, independent gates and all counters are unchanged.