# V2 latest handoff
Package reference: ICC-RESEARCH-COMPARATIVE-002
Checkpoint reference: 37
Owner decision: reconstruct ICC-P004 from scratch; prior work unavailable, historical existence UNKNOWN. Authorization and full scope persisted in workflow/v2/tasks/ICC-P004.md. No further approval needed for bounded implementation/publication. ICC-P003 remains paused.
Significant progress: M1 plan published at 3e7f0c651e4e4d10c8fccb1805f494e9603a8f68. Prior checkpoint 18 preserved in Git at 860f8e3. Owner exclusion of disputed run recorded; primary n=0/36, historical three executions preserved.
M2 first slice IMPLEMENTED (this checkpoint): submission-before-scoring and answer hash re-verification.

## M2 slice 1 — evidence integrity (checkpoint 21)

What changed: `research/icc/comparative/harness.py` gains `require_submission(run, answer)` plus an `ANSWER_REQUIRED_KEYS` constant, invoked from the `check` CLI branch in `main()`. New file `research/icc/comparative/test_evidence_integrity.py` holds synthetic probes.

The gate fails closed when: no `--answer` is supplied (operator flags alone cannot score); the answer file is missing; `observations.json` is absent from the run directory (participant packet incomplete); the answer omits any of retry/timeout/ttl/gateway_retry; or the answer is not a JSON object. It records the SHA-256 of the submitted bytes in a sidecar receipt `<answer>.receipt.json` written by the harness, and rejects any later edit whose digest differs from that receipt.

Design correction found by the tests: the first implementation verified only a self-declared `sha256` field *inside* the answer file. Probe 6 showed an edited answer was accepted whenever the editor simply dropped that field — precisely the "hash recorded but never re-verified" defect M2 exists to close. The receipt is therefore authoritative and participant-independent; a self-declared hash is accepted only if it agrees with the receipt. Probes 6b and 8 cover the bypass and the conflict case.

Placement rationale: the gate sits at the CLI boundary, not inside `check()`. `smoke` deliberately scores via operator flags to exercise the instrument itself; enforcing the gate inside `check()` broke the self-test (observed: smoke exit 1). Scoring logic (`truth`, `stale_map`, `mutate`, `SOURCES`, `build_map`, and the `ok = phase_ok and actual == expected` rule) is untouched.

Test results / evidence / provenance:
- `py_compile research/icc/comparative/harness.py` — exit 0. VERIFIED.
- `harness.py smoke --keep` — `SMOKE PASS`, exit 0, 15/15 probes, zero false values. Identical to the pre-change baseline, so scoring behavior is unchanged. VERIFIED.
- `test_evidence_integrity.py` — 11/11 probes PASS, exit 0: no-answer, answer-file-missing, observations-missing, partial-answer, malformed-json, hash-mismatch-after-edit, edit-with-hash-field-dropped, resubmit-identical-accepted, complete-answer-accepted, self-declared-hash-conflicts-with-receipt, scoring-truth-unchanged. VERIFIED (synthetic; instrument self-test only).
- End-to-end CLI on a disposable prepared run: `check` with no answer exits 1 with the fail-closed message; `check` with a complete answer packet plus `observations.json` scores normally (`PASS initial`, exit 0). VERIFIED. No registered cell was executed; the run was created under a temporary root and deleted.
- Source fingerprints after change: `harness.py` SHA-256 `9c7727bc9338fb83a3cada02aa9fb35a148291b08ec03857564e0400a6eaef6a`; `test_evidence_integrity.py` SHA-256 `a6c05b1114951a50a8b6453722c8c6c7e6fdffdc8adbe7d964ab2dd44bb56b91`. Baseline before change: `harness.py` SHA-256 `3fd4a9a7228825a4c36dfe8d97af77da5abdbe65ec2de56ae8e85c554d652333` at HEAD `3b5c83f015d5934172496c082450ca08e9ed7f67`.
- Environment: Python 3.14, Linux, single worktree `/home/sysadmin/apps/icc-opencode-test`, branch `proposal/icc-validation-and-utilization`.

Decisions and rationale: The receipt is written by the harness rather than trusted from the participant because a participant-controlled hash cannot detect tampering. Requiring `observations.json` before scoring implements submission-before-scoring without changing what is scored. Keeping the gate at the CLI boundary preserves the instrument self-test path and avoids any change to scoring semantics.

Unresolved issues: (1) The receipt lives beside the answer in the participant directory, so it is not yet protected from a participant with write access to that directory; durable independently verifiable evidence bundles remain for later M2 slices. (2) Live runner availability unverified; no claim of real isolation from synthetic tests. (3) The four owner negative tests are only partially addressed — unauthorized access and session reuse remain unimplemented (M3/M5). (4) Raw evidence remains gitignored, blocking E3. (5) No independent human review.

Next exact safe action: Continue M2 slice 2 — require `observations.json` and both answer files in `validate_run`, then add sealed packet manifests. Commit and push this slice non-force, verify remote SHA, then proceed. Do not resume ICC-P003.

Blockers: none for the current slice. Live runner availability still unverified; do not claim live isolation from synthetic tests. No registered cells until human readiness approval.

## M2 slice 2 IMPLEMENTED — checkpoint 24

What changed: submission completeness and sealed packet manifests are now available to the operator. New `submission_problems(run)` plus a `submission` CLI command audit whether the participant wrote `observations.json` and both answer files, and whether either answer was edited after its receipt hash was recorded. New `seal_packet(run)` / `packet_problems_from_manifest(run)` plus a `seal` CLI command record SHA-256 digests of the submitted evidence in `<run>/packet-manifest.json`; `validate_run` now reports sealed evidence that was modified or removed.

Design decision, and why it differs from the task's literal wording: the task said to require observations and both answers *in `validate_run`*. Implementing that literally broke the documented contract — `DESIGN.md` defines `validate` as a **structural** check (graph, paths, JSON, index parity), and `SMOKE.md` records "validate mapped arm C → valid, no errors" on freshly prepared runs that have no submission yet. Folding submission completeness in made every prepared-but-unanswered run invalid and turned smoke red (`validate-C`, `validate-A-no-map`). Submission state is therefore a separate, explicit audit command rather than a structural-validation failure, which preserves the documented contract while still giving the operator the required check. Sealing *is* folded into `validate` because a manifest only exists once an operator has sealed, so it cannot invalidate an unsubmitted run.

The manifest is written at `<run>/packet-manifest.json`, **outside** the participant packet, so a participant with write access to its own packet cannot rewrite the digests. This partially addresses unresolved issue (1) from checkpoint 23 but does not fully close it: the manifest is still local and unsigned, so durable independently verifiable bundles remain for a later slice.

Test results / evidence / provenance:
- `py_compile` on harness.py and test_evidence_integrity.py — exit 0. VERIFIED.
- `test_evidence_integrity.py` — 21/21 probes PASS, exit 0 (was 14/14; seven new slice-2 probes: fresh-incomplete, complete-clean, tampered-answer-reported, seal-clean-before-tamper, seal-detects-modified, seal-detects-removed, unsealed-no-manifest-errors). VERIFIED (synthetic; instrument self-test only).
- `harness.py smoke` — `SMOKE PASS`, exit 0, unchanged from the checkpoint 21/23 baseline. VERIFIED.
- End-to-end on a disposable prepared arm-C run under a temporary root: `submission` on a fresh run exits 1 listing all three missing files; after writing the complete packet it exits 0 with no problems; `seal` writes the manifest and `validate` reports `valid: true`; editing `answer-initial.json` afterwards makes `validate` exit 1 with "sealed evidence modified after sealing"; deleting sealed `observations.json` adds "sealed evidence removed after sealing". Run deleted afterwards; no registered cell executed, no registered run touched. VERIFIED.
- Scoring rules untouched: diff review shows no change to `truth`, `stale_map`, `mutate`, `SOURCES`, `build_map` or the `ok = phase_ok and actual == expected` rule. VERIFIED.
- Source fingerprints after slice 2: `harness.py` SHA-256 `2992bc832cea587927edf7ac1ac7b75831a4f14520c975d1d9406439ab670db8`; `test_evidence_integrity.py` SHA-256 `b02100aba5cdff907f26fdf6361b02a2459abc56e1592b19881b6429488238e6`.
- Documentation updated to match: `DESIGN.md` (structural vs submission separation, sealing), `operator/README.md` (steps 6 and the new commands), `README.md` (command list). VERIFIED by readback.
- Environment: Python 3.14.4, Linux, single worktree `/home/sysadmin/apps/icc-opencode-test`, branch `proposal/icc-validation-and-utilization`.

Failure accounting: no bounded attempt failed. Two in-scope implementation defects were found and repaired within the same M2 attempt A1 (a misplaced `elif` causing a SyntaxError, and the `validate_run` contract break caught by smoke), so per STATE.md neither increments the failure counters; ICC-P004 remains 0 failed attempts.

Decisions and rationale: keeping submission auditing separate from structural validation preserves an existing documented contract that other records depend on, rather than silently redefining `validate`. Sealing outside the packet is what makes the manifest meaningful against a participant with packet write access.

Unresolved issues: (1) The receipt and the manifest are both local and unsigned; a participant or operator with filesystem write access can still rewrite them. Durable independently verifiable evidence bundles remain for a later M2 slice. (2) Live runner availability unverified; no claim of real isolation from synthetic tests. (3) Owner negative tests only partially addressed — unauthorized access and session reuse remain unimplemented (M3/M5). (4) Raw evidence remains gitignored, blocking E3. (5) No independent human review.

Next exact safe action: Continue M2 slice 3 — durable independently verifiable evidence bundles. Commit and push this slice non-force, verify remote SHA, then proceed. Do not resume ICC-P003.

## M2 slice 1 defect found and repaired — checkpoint 23

Material discovery: while preparing M2 slice 2, the documented participant workflow was replayed end to end on a disposable run and it FAILED. `require_submission` (slice 1) looked for `observations.json` at the **run root** (`run / "observations.json"`), but `PARTICIPANT.md` section 5 and `RUN.md` step 7 both instruct the participant to write it **inside the participant packet**. Every correctly-followed submission was therefore rejected with "observations.json missing ... refusing to score". Observed on a real prepared arm-C run: documented workflow exit 1; the same run with the file copied to the run root scored `PASS initial` exit 0.

Why slice 1 did not catch it: `smoke` calls `check()` directly and never writes `observations.json`, so it bypasses the CLI gate entirely; the synthetic suite only ever created the file at the run root, encoding the same wrong assumption as the implementation. The defect was invisible to both existing suites — a self-test blind spot, not a scoring error.

Repair: `require_submission` now resolves observations from `ap.parent / "observations.json"` (the packet, authoritative) and falls back to the run root only for legacy compatibility. Three regression probes added: observations-at-run-root accepted, observations-in-packet accepted, and absent-everywhere still rejected so the gate is not weakened.

Test results / evidence / provenance:
- `py_compile` on harness.py and test_evidence_integrity.py — exit 0. VERIFIED.
- `test_evidence_integrity.py` — 14/14 probes PASS, exit 0 (was 11/11; three new regression probes). VERIFIED (synthetic; instrument self-test only).
- `harness.py smoke` — `SMOKE PASS`, exit 0, unchanged from the checkpoint 21 baseline. Scoring behavior identical. VERIFIED.
- End-to-end on a disposable prepared arm-C run under a temporary root: documented workflow (observations in packet) now scores `PASS initial` exit 0; full lifecycle through `mutate --scenario relevant` and the stale stage scored `PASS stale` exit 0 with the operator-only expected set. Post-submission answer edit still rejected by the receipt hash (exit 1). Run deleted afterwards; no registered cell executed, no registered run touched. VERIFIED.
- Diff is confined to the observations path resolution plus its docstring and message; `truth`, `stale_map`, `mutate`, `SOURCES`, `build_map` and the `ok = phase_ok and actual == expected` rule are untouched. VERIFIED by diff review.
- Source fingerprints after repair: `harness.py` SHA-256 `06a159ba07630915082c3ae2ddcb0530e8bc3fbc5d77f2a0bc805f8fda5201be`; `test_evidence_integrity.py` SHA-256 `8389d3184d2210f61a1c3878fbba9fa5d19134956dd8795714daaf240573a388`. Slice-1 fingerprints verified matching at resume before building on them: `harness.py` `9c7727bc...`, tests `a6c05b11...`.
- Environment: Python 3.14.4, Linux, single worktree `/home/sysadmin/apps/icc-opencode-test`, branch `proposal/icc-validation-and-utilization`, HEAD at resume `c9c025f56dcb70caee19c1b8e1ca914f359a4935`.

Failure accounting: no bounded attempt failed. This was an in-scope defect repaired within the same M2 attempt A1, so per STATE.md it does not increment the failure counters; ICC-P004 remains 0 failed attempts.

Decisions and rationale: the packet location is authoritative because both participant-facing documents specify it; the run-root fallback preserves any already-recorded slice-1 evidence rather than invalidating it. The gate still fails closed when observations are absent from both locations, so submission-before-scoring is not weakened.

Unresolved issues: (1) The receipt lives beside the answer in the participant directory and is not yet protected from a participant with write access to that directory; durable independently verifiable evidence bundles remain for later M2 slices. (2) Live runner availability unverified; no claim of real isolation from synthetic tests. (3) Owner negative tests only partially addressed — unauthorized access and session reuse remain unimplemented (M3/M5). (4) Raw evidence remains gitignored, blocking E3. (5) No independent human review. (6) `validate_run` still does not require observations or both answer files — this is the remaining slice-2 work.

Next exact safe action: Continue M2 slice 2 — require `observations.json` and both answer files in `validate_run`, then add sealed packet manifests. Commit and push this slice non-force, verify remote SHA, then proceed. Do not resume ICC-P003.

## Autonomous operation armed — checkpoint 22
Owner instruction: `now arm autonomous operation cwal`. Continue all remaining ICC-P004 slices M2–M6 automatically within existing scope. After each significant milestone persist state, handoff, task progress and actual artifacts, publish non-force and verify remote; then continue without waiting for a user turn. On context exhaustion or runtime guard termination, recover in a fresh session using `operation cwal` alone. Stop at genuine blocker, authority/role boundary or final readiness gate. ICC-P003 remains paused. No new tests or implementation changes in this authorization checkpoint.

## Checkpoint 25 — autonomous continuation correction
Owner rejected voluntary stop after checkpoint 24. EXECUTE.md now explicitly requires immediate next bounded slice when armed, with concrete evidence for runtime/context stops. M2 slice 3 remains next; no implementation or test changes. No new approval needed. Prior voluntary stop is a workflow deviation, not a failed implementation attempt.

## M2 slice 3 IMPLEMENTED — durable evidence bundles (checkpoint 26)

What changed: `research/icc/comparative/harness.py` gains `bundle_payload(run)`, `write_bundle(run, destination=None)` and `verify_bundle(path)` plus two CLI commands, `bundle <run> [--out PATH]` and `verify-bundle <bundle>`. New constants `BUNDLE_NAME`, `BUNDLE_SIGNATURE_NAME`, `BUNDLE_OPERATOR_FILES`. Seven new synthetic probes (suite 21/21 → 28/28 PASS).

The gap this closes: the checkpoint-24 receipt and packet manifest are both plain local files, so anyone with write access to the run tree can rewrite them and present a clean run. The bundle is a self-contained record of SHA-256 digests over the participant packet **and** the operator artifacts (`configuration.json`, `checks.jsonl`, `mutation.json`), plus the sealed manifest and submission receipts, carrying its own digest over a canonical JSON serialization with a detached `.sig` file beside it. `--out` exports the pair outside the run directory and `verify-bundle` checks it from its own contents alone — no original run directory required.

Two in-slice defects were found by the probes and repaired before publication, both within this same attempt:
1. `verify_bundle` returned early on a digest mismatch, so the detached signature was never checked when the body had been edited. An attacker who rewrote the body *and* recomputed the digest would leave no trace of the stale signature. The signature is now checked independently of the digest result.
2. The run location for content re-checks was inferred from the bundle's parent path (`p.parent.parent if p.parent.name == "evidence"`), which never matched an in-place bundle at `<run>/evidence-bundle.json`. Every content check was silently skipped, so the operator-artifact probe passed vacuously. The source run is now recorded explicitly in the payload as `source_run`.

Test results / evidence / provenance:
- `py_compile` on harness.py and test_evidence_integrity.py — exit 0. VERIFIED.
- `test_evidence_integrity.py` — 28/28 probes PASS, exit 0 (was 21/21; seven new slice-3 probes: bundle-clean-verifies, bundle-detects-body-edit, bundle-detects-signature-mismatch, bundle-detects-missing-signature, bundle-verifies-after-export-and-source-deletion, exported-bundle-tamper-detected, bundle-detects-operator-artifact-edit). VERIFIED (synthetic; instrument self-test only).
- `harness.py smoke --keep` — `SMOKE PASS`, exit 0, 15/15 probes, zero false values. Identical to the checkpoint 21/23/24 baseline, so scoring behavior is unchanged. VERIFIED.
- End-to-end on a disposable prepared arm-C run under a temporary root: `submission` complete (exit 0); `seal` ok; `bundle` wrote bundle+signature (exit 0); `verify-bundle` in place `verified: true` exit 0; exported with `--out`, then the **entire source tree was deleted** and `verify-bundle` still returned `verified: true` exit 0 — the durability claim holds on a real run, not only synthetically. A tampered copy of the exported bundle (files record erased) returned `verified: false` exit 1 with a digest mismatch. Run and exports deleted afterwards; no registered cell executed, no registered run touched. VERIFIED.
- Scoring rules untouched: diff review shows no change to `truth`, `stale_map`, `mutate`, `SOURCES`, `build_map` or the `ok = phase_ok and actual == expected` rule; the whole diff is additive (248 insertions, 1 deletion across harness.py and the test file). VERIFIED.
- Documentation updated to match: `DESIGN.md` (bundle rationale, export/verify, and an explicit statement that this is integrity detection rather than a cryptographic signature), `operator/README.md` (new step 7 and limits), `README.md` (command list). VERIFIED by readback.
- Source fingerprints after slice 3: `harness.py` SHA-256 `8b728a77e7df0d725d526f9a91d22d6f3f5a6cf426b5ce2b11319e643a56a8cf`; `test_evidence_integrity.py` SHA-256 `4722ba6daa99cfc268f8ac4b4abf15c341091ea091ae21be77bbbba83b5c003a`. Slice-2 fingerprints verified matching at resume before building on them: `harness.py` `2992bc83...`, tests `b02100ab...`.
- Environment: Python 3.14, Linux, single worktree `/home/sysadmin/apps/icc-opencode-test`, branch `proposal/icc-validation-and-utilization`, HEAD at resume `513e6ceafa0ad4ca024e87d5dfb44cfa06a499fb` after a clean fast-forward from `500b545`.

Failure accounting: no bounded attempt failed. Both defects were found and repaired within the same M2 attempt A1, so per STATE.md neither increments the failure counters; ICC-P004 remains 0 failed attempts.

Decisions and rationale: sealing operator artifacts as well as the packet is what makes the bundle meaningful — a manifest covering only the packet lets an operator rewrite `checks.jsonl` after scoring and still present a clean run. Recording `source_run` explicitly rather than inferring it from the path is what makes content re-checks actually run. The signature is deliberately a detached file rather than a field inside the bundle, because a field the editor can recompute proves nothing.

Unresolved issues: (1) The bundle is integrity detection, not a cryptographic signature — the digest algorithm and verifier ship in the same file, so it detects accidental or opportunistic modification but not a determined attacker with arbitrary code execution on the verifying host; real signing keys or an external timestamping/anchoring service would be needed to close this. (2) Live runner availability unverified; no claim of real isolation from synthetic tests. (3) Owner negative tests only partially addressed — unauthorized access and session reuse remain unimplemented (M3/M5). (4) Raw evidence remains gitignored, blocking E3. (5) No independent human review.

Next exact safe action: Continue M3 — mechanical operator/participant separation, unique run directories, explicit answer transfer, fail closed without isolation; deny repository/history, oracle, state/handoff, prior runs and scoring access. Commit and push this slice non-force, verify remote SHA, then proceed. Do not resume ICC-P003.

## M3 started — checkpoint 27 (attempt A1)

Attempt ID: ICC-P004-M3-A1. Scope: mechanical operator/participant separation in `research/icc/comparative/harness.py` plus synthetic probes. No registered cell, no scoring change, no ICC-P003 work. M2 slice 3 is published and verified at f1f2d40; this attempt begins from that fingerprint (`harness.py` SHA-256 `8b728a77e7df0d725d526f9a91d22d6f3f5a6cf426b5ce2b11319e643a56a8cf`).

## M3 slice 1 IMPLEMENTED — operator/participant separation (checkpoint 27)

What changed: `research/icc/comparative/harness.py` gains `isolation_problems(run)` and `export_packet(run, destination)` plus two CLI commands, `isolation <run>` and `export-packet <run> --to <path>`. Eight new synthetic probes (suite 28/28 → 36/36 PASS).

The gap this closes: M2 made evidence tamper-evident but the operator/participant boundary was still only an instruction. `PARTICIPANT.md` s6 already conceded that on a shared workspace under one OS user nothing blocks a read; there was no mechanism to detect when the separation did not hold, and no way to produce a packet that genuinely excludes operator material.

`isolation_problems` reports: operator files inside the packet (`checks.jsonl`, `mutation.json`, `harness.py`, expected-answer documents, manifests, bundles), a symlinked fixture that could redirect reads back into the operator tree, a `.git` in the packet, a packet located inside the repository, and sibling run directories reachable by relative traversal. It exits 1 with findings rather than passing silently, so an unseparated run is visible instead of being counted as isolated. `export_packet` performs the mechanical half: it copies the packet outside the run tree and repository, refusing to write inside the repository or run tree and refusing to overwrite an existing destination.

Two in-slice defects were found by the probes and repaired before publication, both within this same attempt:
1. The sibling-run check counted *every* directory in the study root as a prior run, so it fired on unrelated trees and buried the real finding. It now counts only directories that look like runs (`configuration.json` or `participant/` present).
2. The missing-packet probe was itself wrong: `make_run` creates a `participant/` subdirectory, so the probe never tested a missing packet and instead reported sibling noise. Rebuilt in its own study directory; it now asserts exactly one authoritative finding.

Test results / evidence / provenance:
- `py_compile` on harness.py and test_evidence_integrity.py — exit 0. VERIFIED.
- `test_evidence_integrity.py` — 36/36 probes PASS, exit 0 (was 28/28; eight new M3 probes: export-packet-outside-tree, export-inside-repo-refused, export-overwrite-refused, isolation-detects-operator-file-in-packet, isolation-detects-symlinked-fixture, isolation-detects-sibling-runs, isolation-clean-when-separated, isolation-missing-packet-fails-closed). VERIFIED (synthetic; instrument self-test only).
- `harness.py smoke --keep` — `SMOKE PASS`, exit 0, 15/15 probes, zero false values. Identical to the checkpoint 21/23/24/26 baseline. VERIFIED.
- End-to-end on a disposable prepared arm-C run under a temporary root: `isolation` on a correctly prepared run reports `isolated: true` exit 0; `export-packet --to /tmp/...` produced a packet containing only `ARM.md`, `PARTICIPANT.md`, `RUN.md`, `configuration.json`, `fixture`, `question.txt` with `checks.jsonl`, `mutation.json`, `harness.py` and `DESIGN.md` all confirmed absent; export inside the repository refused exit 1 with no directory created (repository confirmed untouched); export over an existing destination refused exit 1. Scoring path exercised on the same run and behaved deterministically, including the one-check-per-stage guard firing as designed. Run and exports deleted afterwards; no registered cell executed, no registered run touched. VERIFIED.
- Scoring rules untouched: diff review shows no change to `truth`, `stale_map`, `mutate`, `SOURCES`, `build_map` or the `ok = phase_ok and actual == expected` rule; the whole diff is additive (204 insertions, 1 deletion). VERIFIED.
- Documentation updated to match: `DESIGN.md` (new "Operator/participant separation" section), `operator/README.md` (new step 8 and limits), `README.md` (command list). VERIFIED by readback.
- Source fingerprints after M3 slice 1: `harness.py` SHA-256 `13aaa91d9f936f4cc38802ea6010b98137479464f83f8ad32bda2c46a6992ac8`; `test_evidence_integrity.py` SHA-256 `aa6d1b62a17f0bdac54a97ec032bebb0733b510699f0f5a8a24809c867d2f84e`.
- Environment: Python 3.14, Linux, single worktree `/home/sysadmin/apps/icc-opencode-test`, branch `proposal/icc-validation-and-utilization`.

Failure accounting: no bounded attempt failed. Both defects were found and repaired within the same M3 attempt A1, so per STATE.md neither increments the failure counters; ICC-P004 remains 0 failed attempts.

Decisions and rationale: reporting rather than enforcing is deliberate — a check that cannot technically block a read must not pretend to, but it must fail closed by surfacing findings so an unseparated run is never silently counted as isolated. Refusing to export inside the repository is what keeps the isolation claim honest; allowing it would let an operator produce a packet that still sits in the operator tree.

Unresolved issues: (1) Separation remains detection plus refusal, not enforcement; hard isolation requires a container or checkout containing only the exported packet, which is M4/M6 territory. (2) The bundle is integrity detection, not a cryptographic signature. (3) Live runner availability unverified; no claim of real isolation from synthetic tests. (4) Owner negative tests still outstanding — unauthorized access and session reuse remain unimplemented (M5). (5) Raw evidence remains gitignored, blocking E3. (6) No independent human review.

Next exact safe action: Continue M3 remaining work — unique run directories and explicit answer transfer between operator and participant, then fail-closed behavior when isolation cannot be established. Commit and push this slice non-force, verify remote SHA, then proceed. Do not resume ICC-P003.

## M3 slice 2 started — checkpoint 28 (attempt A1)

Attempt ID: ICC-P004-M3-A1 (continuing). Scope: unique run directories, explicit answer transfer, fail closed when isolation cannot be established. Begins from the checkpoint-27 fingerprint (`harness.py` SHA-256 `13aaa91d9f936f4cc38802ea6010b98137479464f83f8ad32bda2c46a6992ac8`, published at b387f2a).

## M3 slice 2 IMPLEMENTED — unique runs and explicit answer transfer (checkpoint 28)

What changed: `research/icc/comparative/harness.py` gains `unique_run_dir(root, study, run_id)`, `transfer_answer(run, source, stage)` and `transfer_problems(run)` plus three CLI commands, `transfer <run> --from <path> --stage <initial|stale>` and `transfers <run>`. `init_run` now creates its directory through `unique_run_dir`. Eight new synthetic probes (suite 36/36 → 43/43 PASS).

The gap this closes: `mkdir(exist_ok=False)` alone raised a bare OSError that did not say what collided, and nothing stopped an operator from reusing a run ID. Separately, the operator read answer files in place, so there was no record of when an answer actually moved from participant to operator or of what bytes were scored.

`unique_run_dir` refuses an existing run path with an explicit message naming the collision, so prior evidence cannot be contaminated by a repeated prepare step. `transfer_answer` copies the bytes into `<run>/transfers/` and records the SHA-256 of what actually moved, when and how many bytes; it refuses a stage whose filename does not match, so an answer cannot be scored against the wrong stage, and refuses to overwrite an existing transfer, so a later submission cannot quietly replace the first. `transfer_problems` reports any transferred answer edited after transfer and any answer present without a transfer record.

One in-slice defect was found by the probes and repaired before publication, within this same attempt: the unrecorded-answer glob `answer-*.json` also matched the transfer record `answer-initial.transfer.json`, so every correctly recorded transfer was falsely reported as unrecorded. The glob now skips `.transfer.json`.

Test results / evidence / provenance:
- `py_compile` on harness.py and test_evidence_integrity.py — exit 0. VERIFIED.
- `test_evidence_integrity.py` — 43/43 probes PASS, exit 0 (was 36/36; eight new slice-2 probes: unique-run-dir-collision-refused, transfer-records-digest, transfer-overwrite-refused, transfer-stage-mismatch-refused, transfer-detects-post-transfer-edit, transfer-detects-unrecorded-answer, transfer-clean-when-recorded, plus the scoring-unchanged control). VERIFIED (synthetic; instrument self-test only).
- `harness.py smoke --keep` — `SMOKE PASS`, exit 0, 15/15 probes, zero false values. Identical to the checkpoint 21/23/24/26/27 baseline. VERIFIED.
- End-to-end on a disposable prepared arm-C run under a temporary root: a second `prepare` with the same run id refused exit 1 naming the collision (the first observation appeared to show exit 0, but that was a pipeline artifact from piping through `tail`; re-run without the pipe confirmed exit 1); `transfer --stage initial` copied the answer and recorded its digest, exit 0; `transfers` reported clean, exit 0; transferring the same file as `--stage stale` refused exit 1 with the stage-mismatch message; overwriting the transferred answer afterwards made `transfers` report "modified after transfer" exit 1. Run and temp files deleted afterwards; no registered cell executed, no registered run touched. VERIFIED.
- Scoring rules untouched: diff review shows no change to `truth`, `stale_map`, `mutate`, `SOURCES`, `build_map` or the `ok = phase_ok and actual == expected` rule. VERIFIED.
- Documentation updated to match: `DESIGN.md` (new "Unique runs and explicit answer transfer" section), `operator/README.md` (new step 9 and limits), `README.md` (command list). VERIFIED by readback.
- Source fingerprints after M3 slice 2: `harness.py` SHA-256 `e357ef21f5627f51a25ac81bf045ecf26853408c928d48e7f297f87debcf9267`; `test_evidence_integrity.py` SHA-256 `f81879240e60ead6d2f7fffdaf195d0c3094b3b100ccefb12b10a519e592bad5`.
- Environment: Python 3.14, Linux, single worktree `/home/sysadmin/apps/icc-opencode-test`, branch `proposal/icc-validation-and-utilization`.

Failure accounting: no bounded attempt failed. The defect was found and repaired within the same M3 attempt A1, so per STATE.md it does not increment the failure counters; ICC-P004 remains 0 failed attempts.

Decisions and rationale: transfers are recorded by the harness rather than trusted from the participant for the same reason as the submission receipt — a participant-supplied hash proves nothing. Refusing a stage mismatch is what stops an initial answer being scored as a stale one, which would otherwise look like a legitimate result.

Unresolved issues: (1) Separation remains detection plus refusal, not enforcement; hard isolation requires a container or packet-only checkout (M4/M6). (2) The bundle is integrity detection, not a cryptographic signature. (3) Live runner availability unverified; no claim of real isolation from synthetic tests. (4) Owner negative tests still outstanding — unauthorized access and session reuse remain unimplemented (M5). (5) Raw evidence remains gitignored, blocking E3. (6) No independent human review. (7) `check` still accepts `--answer` pointing at any path; wiring it to require a recorded transfer is not yet done.

Next exact safe action: Continue M3 remaining work — wire `check` to require an explicitly transferred answer so scoring cannot read an untransferred file, then fail closed when isolation cannot be established. Commit and push this slice non-force, verify remote SHA, then proceed. Do not resume ICC-P003.

## M3 slice 3 started — checkpoint 29 (attempt A1)

Attempt ID: ICC-P004-M3-A1 (continuing). Scope: require an explicitly transferred answer at the scoring boundary; fail closed when isolation cannot be established. Begins from the checkpoint-28 fingerprint (`harness.py` SHA-256 `e357ef21f5627f51a25ac81bf045ecf26853408c928d48e7f297f87debcf9267`, published at 5e212a6).

## M3 slice 3 IMPLEMENTED — scoring requires a recorded transfer (checkpoint 29)

What changed: `research/icc/comparative/harness.py` gains `require_transfer(run, answer, stage)`, invoked from the `check` CLI branch in `main()` after `require_submission`. Seven new synthetic probes plus two regression probes (suite 43/43 → 50/50 PASS).

The gap this closes: `check --answer` accepted any path, so the slice-2 transfer record was decorative — an operator could score bytes that never went through a recorded transfer. `require_transfer` now fails closed when no transfer record exists for the stage, when the transferred bytes no longer match the digest recorded at transfer time, or when the supplied answer differs from what was transferred. It sits at the CLI boundary rather than inside `check()` so `smoke` can still exercise operator-flag scoring directly, which is the same placement rationale that kept the M2 submission gate from breaking smoke.

Material discovery — a second instance of the checkpoint-23 defect class: wiring the transfer gate exposed that `require_submission` resolved `observations.json` relative to the *answer file's* directory. A transferred answer lives in `<run>/transfers/`, not in the participant packet, so every legitimately transferred answer was rejected with "observations.json missing from .../transfers". The documented workflow could not complete at all once transfers were required. This was invisible to both existing suites for the same reason as checkpoint 23: `smoke` calls `check()` directly and never writes `observations.json`, and the synthetic probes only ever placed the answer beside the observations.

Repair: `require_submission` now resolves observations from the participant packet first (the authoritative location per PARTICIPANT.md s5 and RUN.md step 7), then the answer's own directory, then the run root as a legacy fallback. Two regression probes cover it: a transferred answer finds the packet observations, and with no observations anywhere a transferred answer is still refused so the gate is not weakened.

Test results / evidence / provenance:
- `py_compile` on harness.py and test_evidence_integrity.py — exit 0. VERIFIED.
- `test_evidence_integrity.py` — 50/50 probes PASS, exit 0 (was 43/43; seven transfer-gate probes plus two regression probes). VERIFIED (synthetic; instrument self-test only).
- `harness.py smoke --keep` — `SMOKE PASS`, exit 0, 15/15 probes, zero false values. Identical to the checkpoint 21/23/24/26/27/28 baseline, confirming the CLI-boundary placement preserved the self-test path. VERIFIED.
- End-to-end on a disposable prepared arm-C run under a temporary root: `check` with a submitted answer but no transfer refused exit 1 naming the missing transfer record; after `transfer`, `check` scored `PASS initial` and `checks.jsonl` recorded `pass: True, provenance: VERIFIED`. Two intermediate observations were correct behavior rather than defects and are recorded as such: the submission gate fired before the transfer gate when the answer was outside the packet, and the M2 receipt guard rejected a stale receipt after an answer file was rewritten mid-test. Run and temp files deleted afterwards; no registered cell executed, no registered run touched. VERIFIED.
- Scoring rules untouched: diff review shows no change to `truth`, `stale_map`, `mutate`, `SOURCES`, `build_map` or the `ok = phase_ok and actual == expected` rule. VERIFIED.
- Documentation updated to match: `DESIGN.md` (scoring enforces transfer), `operator/README.md` (limits). VERIFIED by readback.
- Source fingerprints after M3 slice 3: `harness.py` SHA-256 `ec65cef04c7366d7be8cb2c0bd745d73d0fb1927d5d38c67889028083ee69936`; `test_evidence_integrity.py` SHA-256 `bf5199544a2cb763ba1cf84eca27262789f0ad15fab5505b0d13f08c8333955e`.
- Environment: Python 3.14, Linux, single worktree `/home/sysadmin/apps/icc-opencode-test`, branch `proposal/icc-validation-and-utilization`.

Failure accounting: no bounded attempt failed. The observations-path defect was found and repaired within the same M3 attempt A1, so per STATE.md it does not increment the failure counters; ICC-P004 remains 0 failed attempts. This is the second in-scope defect of this class (path assumption vs documented workflow), which suggests the participant-facing documents should be replayed end to end as a standing check rather than only when a slice happens to touch them.

Decisions and rationale: the packet is authoritative for observations because both participant-facing documents specify it; the answer-directory and run-root lookups are retained as fallbacks so already-recorded evidence is not invalidated. Requiring the supplied answer to hash identically to the transfer is what stops an operator substituting different bytes at scoring time while still allowing the normal case of pointing `--answer` at the transferred file.

Unresolved issues: (1) Separation remains detection plus refusal, not enforcement; hard isolation requires a container or packet-only checkout (M4/M6). (2) The bundle is integrity detection, not a cryptographic signature. (3) Live runner availability unverified; no claim of real isolation from synthetic tests. (4) Owner negative tests still outstanding — unauthorized access and session reuse remain unimplemented (M5). (5) Raw evidence remains gitignored, blocking E3. (6) No independent human review. (7) The participant-facing workflow is not replayed automatically by any suite; the two path defects found in M2 and M3 were both invisible to smoke and the synthetic probes until a real run was exercised manually.

Next exact safe action: Continue M3 remaining work — fail closed when isolation cannot be established, and add an automated end-to-end workflow replay so the participant-facing document flow is exercised by a suite rather than only manually. Commit and push this slice non-force, verify remote SHA, then proceed. Do not resume ICC-P003.

## M3 slice 4 started — checkpoint 30 (attempt A1)

Attempt ID: ICC-P004-M3-A1 (continuing). Scope: fail closed when isolation cannot be established at the scoring boundary, plus an automated end-to-end workflow replay suite that exercises the participant-facing document flow instead of relying on manual runs. Begins from the checkpoint-29 fingerprint (`harness.py` SHA-256 `ec65cef04c7366d7be8cb2c0bd745d73d0fb1927d5d38c67889028083ee69936`, tests `bf5199544a2cb763ba1cf84eca27262789f0ad15fab5505b0d13f08c8333955e`, published at 24fa3d9).

Resume reconciliation: fetched `origin` once; local and upstream both at `24fa3d9`, clean working tree, no divergence, no fast-forward needed. Fingerprints verified matching the recorded checkpoint-29 baseline before building on them. No registered cell executed, no scoring change, no ICC-P003 work.

## M3 slice 4 IMPLEMENTED — enforced separation and automated workflow replay (checkpoint 30)

What changed: `research/icc/comparative/harness.py` gains `require_isolation(run, allow_unisolated)` invoked from the `check` CLI branch after `require_transfer`, plus a `--allow-unisolated` flag on `check`. New file `research/icc/comparative/test_workflow_replay.py` is an automated end-to-end replay of the participant-facing workflow (8 probes).

The gap this closes, part 1: M3 slice 1 made separation *detectable* but nothing binding — `isolation` reported findings and exited 1, yet `check` would still score an unseparated run, so an unisolated run could silently become comparable evidence. `require_isolation` now refuses to score when separation does not hold, listing the findings. `--allow-unisolated` is the single explicit override; it scores anyway but records `isolation: UNISOLATED_OVERRIDE` and the findings in `checks.jsonl`, so such a run can never be mistaken for separated evidence at aggregation time.

The gap this closes, part 2 — the material one: the two path defects found at checkpoints 23 and 29 were both invisible to `smoke` (which calls `check()` directly and never writes `observations.json`) and to the synthetic integrity suite (which placed files where the implementation expected them). Both surfaced only when a real run was exercised by hand. `test_workflow_replay.py` drives the **actual CLI** through the flow the documents describe — prepare, answer in the packet, transfer, check, mutate, re-answer, transfer, check, submission audit, seal, bundle, validate — and asserts it completes and scores both stages with `provenance: VERIFIED`. Using the subprocess boundary rather than direct calls is deliberate: the historical defects lived in the CLI wiring and were invisible to direct calls.

Probes: documented-workflow-completes (10/10 steps), scored-record-verified, packet-observations-authoritative, missing-observations-still-refused, isolated-run-scores-without-override, unisolated-run-refused-at-boundary, override-records-unisolated, scoring-truth-deterministic.

Two defects found by the replay and repaired within this same attempt:
1. The replay ran `submission` mid-flow, before `answer-stale.json` existed. That was a **replay** error, not an implementation defect: `operator/README.md` step 6 places the submission audit after both answer files exist, because it is a whole-packet audit. Moved to match the documented order.
2. The replay derived stale nodes from the mutated path list (`src/transport/config.cfg` → one node). The `relevant` scenario also makes `gateway` and `gateway.policy` stale, because transport config is a source for both in `SOURCES`. Deriving from `stale_map` instead mirrors what a participant reading the map would conclude. This was a replay error too; it initially produced a genuine FAIL on the stale stage rather than masking one.

Test results / evidence / provenance:
- `py_compile` on harness.py, test_evidence_integrity.py and test_workflow_replay.py — exit 0. VERIFIED.
- `test_evidence_integrity.py` — 50/50 probes PASS, exit 0, unchanged from the checkpoint-29 baseline. VERIFIED (synthetic; instrument self-test only).
- `test_workflow_replay.py` — 8/8 probes PASS, exit 0. VERIFIED (synthetic; instrument self-test only).
- `harness.py smoke --keep` — `SMOKE PASS`, exit 0, unchanged from the checkpoint 21/23/24/26/27/28/29 baseline. VERIFIED.
- Scoring rules untouched: diff review shows no change to `truth`, `stale_map`, `mutate`, `SOURCES`, `build_map` or the `ok = phase_ok and actual == expected` rule; the harness diff is additive (45 insertions, 3 deletions, all three deletions being signature/wiring lines). VERIFIED by diff review.
- Documentation updated to match: `DESIGN.md` (separation enforced at the scoring boundary; new "Automated workflow replay" section), `operator/README.md` (isolation enforcement and the override), `README.md` (both test files listed in the layout table). VERIFIED by readback.
- Source fingerprints after M3 slice 4: `harness.py` SHA-256 `fa7543a58829c08f6f3f0881785b54cfc152975896b5e28396898f3bd96b2b5d`; `test_evidence_integrity.py` SHA-256 `bf5199544a2cb763ba1cf84eca27262789f0ad15fab5505b0d13f08c8333955e` (unchanged); `test_workflow_replay.py` SHA-256 `f08147bd3e61cc2dc4cee1e72c596078cfd2ae6ffcf896bd1f7518b935ab9f99`.
- Environment: Python 3.14.4, Linux, single worktree `/home/sysadmin/apps/icc-opencode-test`, branch `proposal/icc-validation-and-utilization`, HEAD at resume `24fa3d9e1c4145d2075b4398e24ad257e7bd8d5c`.

Failure accounting: no bounded attempt failed. Both defects were found and repaired within the same M3 attempt A1, so per STATE.md neither increments the failure counters; ICC-P004 remains 0 failed attempts.

Decisions and rationale: enforcing at the scoring boundary rather than only reporting is what makes separation binding, but the override must remain possible for instrument debugging — so it records its own use in the evidence instead of leaving a trace only in the operator's terminal history. The replay drives the CLI rather than calling functions because that is where both historical defects lived; a suite that called `check()` directly would have reproduced the same blind spot it exists to close.

Unresolved issues: (1) Separation is still detection plus refusal, not enforcement; hard isolation requires a container or packet-only checkout (M4/M6). (2) The bundle is integrity detection, not a cryptographic signature. (3) Live runner availability unverified; no claim of real isolation from synthetic tests. (4) Owner negative tests still outstanding — unauthorized access and session reuse remain unimplemented (M5). (5) Raw evidence remains gitignored, blocking E3. (6) No independent human review. (7) The replay covers the arm-C happy path and the isolation boundary; it does not yet cover arms A/B, the other scenarios, or a participant working from an exported packet in a separate checkout.

Next exact safe action: Continue M3 remaining work — extend the workflow replay to arms A/B and the remaining scenarios, then move to M4 (configurable runner and scoped inference endpoint). Commit and push this slice non-force, verify remote SHA, then proceed. Do not resume ICC-P003.

## M3 slice 5 started — checkpoint 31 (attempt A1)

Attempt ID: ICC-P004-M3-A1 (continuing). Scope: extend `test_workflow_replay.py` to arms A and B and the remaining mutation scenarios, so the replay covers the pre-registered matrix rather than only the arm-C/`relevant` path. Begins from the checkpoint-30 fingerprint (`harness.py` SHA-256 `fa7543a58829c08f6f3f0881785b54cfc152975896b5e28396898f3bd96b2b5d`, published at 045c1cf).

Checkpoint 30 published and verified: remote SHA `045c1cf4e5ccf86b5e84ddb4e3a0acbfff6da986` matches local, non-force push, no divergence.

## M3 slice 5 IMPLEMENTED — replay covers the full pre-registered matrix (checkpoint 31)

What changed: `research/icc/comparative/test_workflow_replay.py` only. `replay()` is parameterized over arm and scenario, and the suite iterates all of `harness.ARMS` × `harness.SCENARIOS`. No harness change; `harness.py` SHA-256 unchanged at `fa7543a58829c08f6f3f0881785b54cfc152975896b5e28396898f3bd96b2b5d`.

The gap this closes: the checkpoint-30 replay covered only arm C with the `relevant` scenario — the one combination exercised by hand when the checkpoint-23 and checkpoint-29 defects were found. A path defect hides in whichever combination nobody ran, so a single-cell replay reproduced exactly that blind spot at a smaller scale. The suite now covers all three arms against all four scenarios.

Result: 19/19 probes PASS (was 8/8; twelve new matrix probes plus the seven retained boundary and regression probes). Every arm/scenario combination completes 10/10 steps and scores both stages, so no combination of the pre-registered matrix breaks the documented flow.

Two defects found by the expansion and repaired within this same attempt, both in the test file:
1. Probe 2 read its run from the loop variable `root`, which after parameterization pointed at whichever matrix cell ran last rather than a known run. Made self-contained with its own root.
2. Probe 3 reused the directory name `root2` that probe 2 now owned, so the two probes would have collided. Renamed to `root-legacy-obs`.

Test results / evidence / provenance:
- `py_compile` on test_workflow_replay.py — exit 0. VERIFIED.
- `test_workflow_replay.py` — 19/19 probes PASS, exit 0 (was 8/8). VERIFIED (synthetic; instrument self-test only).
- `test_evidence_integrity.py` — 50/50 probes PASS, exit 0, unchanged. VERIFIED.
- `harness.py smoke --keep` — `SMOKE PASS`, exit 0, unchanged from the checkpoint 21/23/24/26/27/28/29/30 baseline. VERIFIED.
- Scoring rules untouched: no change to harness.py at all this slice; the diff is confined to the test file. VERIFIED by `git status`.
- Source fingerprints after M3 slice 5: `harness.py` SHA-256 `fa7543a58829c08f6f3f0881785b54cfc152975896b5e28396898f3bd96b2b5d` (unchanged); `test_workflow_replay.py` SHA-256 `c7a376eb15abc08fc58533739073c22c581e9796e519e6f9930baa891faa58fe`.
- Environment: Python 3.14.4, Linux, single worktree `/home/sysadmin/apps/icc-opencode-test`, branch `proposal/icc-validation-and-utilization`.

Failure accounting: no bounded attempt failed. Both defects were found and repaired within the same M3 attempt A1, so per STATE.md neither increments the failure counters; ICC-P004 remains 0 failed attempts.

Decisions and rationale: iterating `harness.ARMS` and `harness.SCENARIOS` rather than hard-coding a list means the replay automatically covers any arm or scenario added to the pre-registered matrix, instead of silently drifting out of coverage when one is added.

Unresolved issues: (1) Separation is still detection plus refusal, not enforcement; hard isolation requires a container or packet-only checkout (M4/M6). (2) The bundle is integrity detection, not a cryptographic signature. (3) Live runner availability unverified; no claim of real isolation from synthetic tests. (4) Owner negative tests still outstanding — unauthorized access and session reuse remain unimplemented (M5). (5) Raw evidence remains gitignored, blocking E3. (6) No independent human review. (7) The replay synthesizes participant answers from `truth`/`stale_map`, so it validates the workflow plumbing and gate ordering, not a participant's actual reasoning; that is M4/M5 territory and cannot be closed by this suite.

Next exact safe action: M3 remaining work is complete. Move to M4 — configurable runner and scoped inference endpoint, fresh conversation per run, recording session/model/runtime/sampling/context and provenance, with no provider lock-in. Actual LLM integration must be tested; if unavailable mark BLOCKED rather than substituting simulation as live evidence. Commit and push this slice non-force, verify remote SHA, then proceed. Do not resume ICC-P003.

## M4 assessed — BLOCKED on live inference (checkpoint 32)

Checkpoint 31 published and verified: remote SHA `bfef3d79c0ba4977de282b2d7cfd3c00ad03d7d3` matches local, non-force push, no divergence. M3 is complete.

M4 requires actual LLM integration to be tested, and explicitly forbids substituting simulation as live evidence. Before implementing, I probed whether live inference is reachable from this environment:

- No LLM-related environment variables are set (no API key, base URL or token in the 61-variable environment).
- No provider credentials are configured: `~/.local/share/opencode/auth.json` does not exist; `~/.config/opencode/` holds only configuration files.
- Network egress itself is NOT the blocker: `https://api.openai.com/v1/models` and `https://api.anthropic.com/v1/models` both return HTTP 401, meaning the endpoints are reachable and reject only for lack of credentials.

Conclusion: the blocker is absent provider credentials, not network reachability or a runtime limit. Per the M4 acceptance rule I am marking this BLOCKED rather than writing a simulated runner and presenting it as live integration evidence. No implementation was attempted, so no bounded attempt failed and ICC-P004 remains 0 failed attempts; this is an external blocker, which STATE.md treats as BLOCKED immediately regardless of failure count.

What is NOT blocked: the provider-agnostic runner scaffolding (configuration surface, fresh-conversation-per-run, provenance recording of session/model/runtime/sampling/context) can be built and tested without live credentials, since its correctness does not depend on a real model. That work would still leave M4's acceptance gate unmet until real integration is exercised, so it must not be presented as closing M4.

Owner action required: provide provider credentials (or a scoped inference endpoint) for this environment. Until then M4 cannot meet acceptance and ICC-P003 remains paused. No new permission is requested beyond what the owner already holds; this is a missing-credential blocker, not an authority question.


Checkpoint 33 — owner override: reopen M4 for local-first inference discovery. BigMoe is the reported active runtime; inspect existing OpenCode provider configuration (redact secrets), discover configured local base URL/model, and probe the configured endpoint, including 127.0.0.1:8765 if applicable. Do not assume cloud credentials are required or endpoint availability is proven. Use provider-agnostic runner scaffolding and a fresh isolated participant context with packet-only access; verify actual inference, provenance and hard isolation on disposable non-registered fixtures. Do not reuse operator conversation or expose oracle/repository/history. If local integration remains unavailable after bounded discovery, record concrete evidence and block only the affected acceptance gate; complete independent scaffolding where feasible. Continue M4–M6 autonomously under existing scope. No isolation, scoring, eligibility or readiness gate override; ICC-P003 remains paused. No new tests or implementation in this checkpoint; failure count unchanged.

## M4 slice 1 IMPLEMENTED — provider-agnostic runner against the live endpoint (checkpoint 34)

Attempt ID: ICC-P004-M4-A1. Scope: configurable runner and scoped inference endpoint, fresh conversation per run, provenance recording, no provider lock-in. Begins from the checkpoint-31 fingerprint (`harness.py` SHA-256 `fa7543a58829c08f6f3f0881785b54cfc152975896b5e28396898f3bd96b2b5d`, published at bfef3d7).

Resume reconciliation: fetched `origin` once; local was clean and strictly behind by 3 commits on the expected branch, fast-forwarded to `76ea8a2` (routine synchronization per the V2 router, not an authority conflict). All three recorded fingerprints verified matching before building on them. No registered cell executed, no scoring change, no ICC-P003 work.

### Material discovery — checkpoint 32's BLOCKED assessment was wrong

Checkpoint 32 concluded that M4 was blocked on "absent provider credentials". That conclusion was reached by looking only for cloud API keys in the environment and for `~/.local/share/opencode/auth.json`. It never inspected the OpenCode **provider configuration**, which is where this environment actually configures inference.

`~/.config/opencode/opencode.json` declares a provider named `bigmoe` with `settings.baseURL = http://10.8.0.3:8765/v1`, model `bigmoe`, context limit 200704, and two models (`bigmoe`, `bigmoe-compact`). The endpoint is live and serving a real local model:

- `GET /v1/models` → HTTP 200, one model: `Qwen4-35B-A3B-UD-IQ3_S-00001-of-00002.gguf`.
- A real chat completion returned `PROBE_OK` in 0.65s with usage stats and runtime telemetry.
- `127.0.0.1:8765` also answers HTTP 200, so the service is bound locally as well.

The blocker recorded at checkpoint 32 therefore does not exist. This is recorded rather than quietly dropped, because the earlier assessment was published as a BLOCKED state and the correction is what unblocks M4.

### What changed

`research/icc/comparative/harness.py` gains `runner_config`, `_runner_headers`, `runner_probe`, `runner_complete`, `runner_provenance` and `run_participant`, plus two CLI commands, `runner-probe` and `run-participant`. New file `research/icc/comparative/test_runner.py` (13 probes).

The instrument itself remains model-independent — the runner is an optional layer and imports only `urllib.request` from the standard library. There is no SDK and no provider lock-in: base URL, model and sampling all come from configuration, discovered in order `--config`, `$ICC_RUNNER_CONFIG`, then `research/icc/comparative/runner.local.json`. That last file is gitignored; the tracked harness ships no endpoint of its own and refuses with an actionable message when none is configured.

`runner_probe` is deliberately separate from completion: a server can answer `/models` while failing on generation, so reachability alone is never recorded as evidence of inference.

Fresh conversation per run is a property of the implementation rather than an instruction to the operator — every call builds its own message list and sends one independent request, with no session object carried between calls, so session reuse cannot happen by accident. The participant sees only the packet: the prompt is built from files inside it, never from the operator's repository, history or prior runs.

Provenance is recorded in `<run>/provenance.json` and appended to `<run>/transcript.jsonl`: endpoint, requested and reported model, sampling, timing, usage, response id, HTTP status, and a digest of the packet contents the participant actually saw. The credential is never written into any record; only the *name* of the environment variable it came from is recorded as `credential_source`, so a run can be audited without leaking the secret. A configured `api_key_env` whose variable is unset fails closed rather than calling anonymously.

### Defect found and repaired within this attempt

`runner.local.json` was not covered by any gitignore rule, so an operator's endpoint and credential-variable file would have been committed to the repository. Added `comparative/runner.local.json` to `research/icc/.gitignore` and confirmed with `git check-ignore -v`. Found before publication; repaired within the same attempt, so per STATE.md it does not increment the failure counters.

### Test results / evidence / provenance

- `py_compile` on harness.py and test_runner.py — exit 0. VERIFIED.
- `test_runner.py` — 13/13 probes PASS, exit 0 (new suite). Probes: probe-reachable, completion-returns-text, provenance-complete, provenance-no-secret, missing-credential-env-refused, credential-sent-as-bearer, fresh-conversation-per-call, sampling-forwarded, unreachable-fails-closed, no-config-refused, run-records-provenance-and-transcript, packet-digest-recorded, scoring-truth-unchanged. VERIFIED (synthetic; stub endpoint; instrument self-test only).
- `test_evidence_integrity.py` — 50/50 probes PASS, exit 0, unchanged. VERIFIED.
- `test_workflow_replay.py` — 19/19 probes PASS, exit 0, unchanged. VERIFIED.
- `harness.py smoke --keep` — `SMOKE PASS`, exit 0, unchanged from the checkpoint 21/23/24/26/27/28/29/30/31 baseline. VERIFIED.
- **Live inference on a disposable non-registered arm-C run** (temporary root, deleted afterwards): `prepare` ok; `export-packet --to /tmp/opencode/m4packet` outside the repository ok; `isolation` reported `isolated: true` with no problems; `run-participant` against the exported packet returned HTTP 200 in 8.58s, 469 tokens (213 prompt / 256 completion), response id `chatcmpl-578`, requested model `bigmoe`, reported model `Qwen4-35B-A3B-UD-IQ3_S-00001-of-00002.gguf`, and a recorded packet digest. VERIFIED — this is real inference, not simulation.
- Leak audit on the live run: no oracle material (`checks.jsonl`, `mutation.json`, `EXPECTED`, ground truth) and no credential material (`api_key`, `Bearer`) appears in `provenance.json` or `transcript.jsonl`. VERIFIED.
- Fresh-conversation check against the live endpoint: two identical prompts produced distinct response ids with no session field carried between calls. VERIFIED.
- Fail-closed verified without a pipe masking exit status: missing configuration exits 1 with an actionable message; unreachable endpoint exits 1 recording the `URLError`. VERIFIED.
- Scoring rules untouched: the harness diff is purely additive — 244 insertions and **zero deletions** — with no change to `truth`, `stale_map`, `mutate`, `SOURCES`, `build_map` or the `ok = phase_ok and actual == expected` rule. VERIFIED by diff review.
- Documentation updated to match: `DESIGN.md` (new "Provider-agnostic inference runner" section), `README.md` (command list and test-file layout). VERIFIED by readback.
- Source fingerprints after M4 slice 1: `harness.py` SHA-256 `7591f544de4ff9e70d6fb52977cc228b62ad8e25c29ab41ec2ba4d70d098805a`; `test_runner.py` SHA-256 `c395d846040eb04cb6d9e60da40fdc47e49b7217297bdff4e475af0cf44896b8`; `test_evidence_integrity.py` and `test_workflow_replay.py` unchanged.
- Environment: Python 3.14, Linux, single worktree `/home/sysadmin/apps/icc-opencode-test`, branch `proposal/icc-validation-and-utilization`, HEAD at resume `76ea8a2` after a clean fast-forward from `4800c75`.

Failure accounting: no bounded attempt failed. The gitignore defect was found and repaired within the same M4 attempt A1, so per STATE.md it does not increment the failure counters; ICC-P004 remains 0 failed attempts.

Decisions and rationale: keeping the runner out of the instrument proper preserves the property that the study instrument needs no network or model, which is what makes the deterministic checker independent of any agent's claims. Recording only the credential variable's name rather than its value is what lets a run be audited without turning the evidence file into a secret store. Separating probe from completion prevents a reachable-but-broken server from being recorded as working inference — the same class of mistake as treating a 401 as "no endpoint".

Unresolved issues: (1) The runner drives a single-turn completion, not a full agentic participant loop with tool use over the packet; the live response shows the model reasoning about reading files it cannot access, so a scorable answer through the documented flow is not yet produced end to end. (2) Hard isolation remains unimplemented — separation is still detection plus refusal; a container or packet-only checkout is M4/M6 territory. (3) The bundle is integrity detection, not a cryptographic signature. (4) Owner negative tests still outstanding — unauthorized access and session reuse remain unimplemented (M5). (5) Raw evidence remains gitignored, blocking E3. (6) No independent human review. (7) The live endpoint was exercised on a disposable fixture only; no registered cell was executed and no comparative claim is made.

Next exact safe action: Continue M4 — extend the runner into an agentic participant loop that can actually read the packet and produce a scorable answer through the documented flow, then verify hard isolation on a packet-only checkout. Commit and push this slice non-force, verify remote SHA, then proceed. Do not resume ICC-P003.

## M4 slice 2 IMPLEMENTED — agentic participant loop (checkpoint 35)

Attempt ID: ICC-P004-M4-A1 (continuing). Scope: extend the runner into a tool-using participant loop that reads its packet and produces a scorable answer. Begins from the checkpoint-34 fingerprint (`harness.py` SHA-256 `7591f544de4ff9e70d6fb52977cc228b62ad8e25c29ab41ec2ba4d70d098805a`, published at 544bf4f).

### What changed

`research/icc/comparative/harness.py` gains `AGENT_TOOLS`, `AGENT_SYSTEM`, `packet_read`, `packet_list`, `agent_answer` and `run_agent`, plus the `run-agent` CLI. `test_runner.py` grows from 13 to 19 probes.

The gap this closes: a single completion cannot answer the study question, because the participant must read files in its own packet to find the values. The live slice-1 run showed exactly this — the model reasoned about reading files it had no way to access and produced no answer. `run_agent` gives the model two packet-scoped tools, `read_packet_file` and `list_packet_dir`, and iterates until it emits an answer or the step budget (`--max-steps`, default 8) runs out.

Both tools check containment on the **resolved** path rather than the request string, so `../` traversal and absolute paths are refused rather than followed. Answer extraction tolerates prose and fenced code blocks because models emit those, but a missing or partial object fails closed rather than being scored. Provenance records steps used, the packet files actually read, usage and timing, so a run can be audited for what the participant really saw rather than what it claims.

### Two defects found and repaired within this attempt

1. **No directory-listing tool.** The first live agent runs stalled: the model repeatedly requested `fixture/` as though it were a file, saying it could not browse or list directories. It read only the four top-level packet files across 6 and 10 steps and never reached the fixture. This was a capability gap in the loop rather than a model failure — navigation is impossible without a way to discover what exists. Adding `list_packet_dir` unblocked real ICC navigation immediately.
2. **Inverted directory marker.** `packet_list` appended `/` to files instead of directories, so a listing read `ok.txt/,sub`. Caught by probe 15 (`packet-list-works`) rather than by inspection; the probe failed first and the implementation was corrected.

### Test results / evidence / provenance

- `py_compile` on harness.py and test_runner.py — exit 0. VERIFIED.
- `test_runner.py` — 19/19 probes PASS, exit 0 (was 13/13; six new agent probes: packet-read-containment, packet-list-containment, packet-list-works, answer-extraction, agent-loop-runs-and-records, agent-step-budget-respected). VERIFIED (synthetic; stub endpoint; instrument self-test only).
- `test_evidence_integrity.py` — 50/50 probes PASS, exit 0, unchanged. VERIFIED.
- `test_workflow_replay.py` — 19/19 probes PASS, exit 0, unchanged. VERIFIED.
- `harness.py smoke --keep` — `SMOKE PASS`, exit 0, unchanged from the checkpoint 21/23/24/26/27/28/29/30/31/34 baseline. VERIFIED.
- **Live agentic run 1** (disposable non-registered arm-C run, temporary root, deleted afterwards): 16 steps, 14 packet reads, navigating `RUN.md`, `ARM.md`, `configuration.json`, `fixture/ICC/INDEX.md`, then context nodes `root`, `transport`, `gateway`, `gateway.policy`, `auth`, `storage`, then fixture source `src/transport/config.cfg`, `src/gateway/config.cfg`, `src/storage/config.cfg`, `src/auth/keys.cfg`. Answer `{"retry":3,"timeout":38,"ttl":432,"gateway_retry":3}` matched deterministic ground truth **exactly**. VERIFIED.
- **That answer scored through the documented flow**: written to the packet, transferred with `transfer --stage initial`, then `check` returned `PASS initial` exit 0 with `checks.jsonl` recording `pass: true, provenance: VERIFIED` and the answer SHA-256. The gates behaved correctly on the way: `submission` refused while the stale answer was absent, and `check` refused until `observations.json` existed. VERIFIED.
- **Live agentic run 2** (a second independent disposable run, after the directory-marker fix): 17 steps, 14 reads, answer `{"retry":2,"timeout":42,"ttl":523,"gateway_retry":2}` matched ground truth exactly. Two separate runs agreeing with two different ground truths is stronger evidence than one. VERIFIED.
- Containment verified directly: `packet_read` refused `../secret.txt`, `/etc/passwd` and `../../etc/shadow` while reading an in-packet file normally; `packet_list` refused `../` and `/etc`. VERIFIED.
- Scoring rules untouched: the harness diff is purely additive — 239 insertions and **zero deletions** — with no change to `truth`, `stale_map`, `mutate`, `SOURCES`, `build_map` or the `ok = phase_ok and actual == expected` rule. VERIFIED by diff review.
- Documentation updated to match: `DESIGN.md` (new "Agentic participant loop" subsection), `README.md` (command list). VERIFIED by readback.
- Source fingerprints after M4 slice 2: `harness.py` SHA-256 `f3e89d2ff17c0b8c896043a4ea725bb93c55fbec85ea668fb632b060ae21db94`; `test_runner.py` SHA-256 `fcdf87f19f9714cfb1294ed655374a7d8f6e1794ee032f252a2a3f4b7a145b89`.
- Environment: Python 3.14, Linux, single worktree `/home/sysadmin/apps/icc-opencode-test`, branch `proposal/icc-validation-and-utilization`.

Failure accounting: no bounded attempt failed. Both defects were found and repaired within the same M4 attempt A1, so per STATE.md neither increments the failure counters; ICC-P004 remains 0 failed attempts.

Decisions and rationale: the listing tool is part of the loop rather than left to the operator because a participant that cannot discover paths cannot navigate, and pretending otherwise would make the isolation claim hollow. Containment on the resolved path is what makes packet-only access a property of the implementation rather than an instruction; a string check would be bypassed by `..` segments. Failing closed on a partial answer object matters here specifically because the model is prompted to emit JSON and sometimes emits prose around it — accepting a partial object would let a guessed value be scored as a finding.

Unresolved issues: (1) Hard isolation remains unimplemented — separation is still detection plus refusal; a container or packet-only checkout is M4/M6 territory. (2) The stale stage has not been driven through the agent loop; only `initial` was exercised live. (3) The bundle is integrity detection, not a cryptographic signature. (4) Owner negative tests still outstanding — unauthorized access and session reuse remain unimplemented (M5). (5) Raw evidence remains gitignored, blocking E3. (6) No independent human review. (7) The agent's answers were verified against ground truth on disposable fixtures only; no registered cell was executed and no comparative claim is made. (8) Step budget and token limits are operator-set per run and are not yet part of the pre-registered configuration surface.

Next exact safe action: Continue M4 — implement hard isolation so the participant runs from a packet-only checkout with no reachable operator tree, then drive the stale stage through the agent loop. Commit and push this slice non-force, verify remote SHA, then proceed. Do not resume ICC-P003.

## M4 slice 3 IMPLEMENTED — hard isolation via packet-only sandbox (checkpoint 36)

Attempt ID: ICC-P004-M4-A1 (continuing). Scope: hard isolation so the participant runs from a packet-only checkout with no reachable operator tree, then drive the stale stage through the agent loop. Begins from the checkpoint-35 fingerprint (`harness.py` SHA-256 `f3e89d2ff17c0b8c896043a4ea725bb93c55fbec85ea668fb632b060ae21db94`, published at 40b8def).

Resume reconciliation: fetched `origin` once; local and upstream both at `40b8def`, clean working tree, no divergence, no fast-forward needed. All four recorded fingerprints verified matching before building on them. No registered cell executed, no scoring change, no ICC-P003 work.

### What changed

`research/icc/comparative/harness.py` gains `sandbox_available`, `sandbox_argv`, `run_agent_isolated` plus the `run-agent-isolated` and `sandbox-probe` CLI. `test_runner.py` grows from 19 to 24 probes; `test_evidence_integrity.py` from 50 to 53.

The gap this closes: every prior separation mechanism was *detection plus refusal*. `isolation` reported findings, `check` refused to score an unseparated run, and `export_packet` copied the packet outside the tree — but on a shared workspace under one OS user nothing stopped a participant from simply reading the operator tree. Hard isolation makes separation a property of the runtime instead: the participant runs inside a `bwrap` filesystem namespace whose only writable content is its own packet, mounted at `/packet`. Operator files, repository source, git history and sibling runs are not bound at all, so they are absent rather than merely forbidden.

The network namespace is deliberately **not** unshared. The participant must reach the inference endpoint to answer at all; unsharing it would make the sandbox correct and useless. This is recorded in the provenance as `network_unshared: false` with the reason, because claiming full isolation would be the same class of overstatement as treating a reachable server as working inference.

`run-agent-isolated` fails closed when the sandbox is unavailable rather than falling back to an unsandboxed run and reporting it as isolated. Because the child cannot write to the run directory from inside the namespace, its provenance returns on stdout via a marker and the parent records it; a malformed marker is recorded as absent rather than guessed at. The runner config is staged to a temp file and bind-mounted read-only, so operator endpoint configuration never enters the packet.

### Two defects found and repaired within this attempt

1. **Exported packets were frozen at pre-mutation state** — the material one. `mutate` refreshes `<run>/participant/fixture`, but an exported packet lives outside the run tree, so a participant working from an isolated export answered the stale stage against *old* values. This is worse than a missing finding: it is silently wrong. Found by driving the stale stage live — the agent reported `retry=7` against ground truth `12`. Exports are now recorded in `<run>/packet-exports.json` and refreshed by `mutate`; a vanished export is dropped rather than blocking the mutation, since refusing to mutate because an operator discarded a copy would stall the run.
2. **An explicitly requested runner config that did not exist fell through to discovery**, so a run could be recorded against an endpoint the operator never selected. It now fails closed with the requested path named.

A third observation is recorded rather than repaired, because it is a property of the model rather than a defect: the default `--max-steps` of 8 is too small in practice. Observed live, the agent needs roughly 16 steps to navigate and answer, and at 8 or even 14 it exhausts the budget mid-navigation without emitting an answer. Budget exhaustion must not be read as participant failure.

### Test results / evidence / provenance

- `py_compile` on harness.py, test_runner.py, test_evidence_integrity.py and test_workflow_replay.py — exit 0. VERIFIED.
- `test_evidence_integrity.py` — 53/53 probes PASS, exit 0 (was 50/50; three new probes: export-refreshed-by-mutation, export-recorded-for-refresh, vanished-export-does-not-block-mutation). VERIFIED (synthetic; instrument self-test only).
- `test_runner.py` — 24/24 probes PASS, exit 0 (was 19/19; five new probes: sandbox-binds-packet-readwrite, sandbox-keeps-network, sandbox-packet-not-read-only, isolated-refuses-without-sandbox, explicit-missing-config-refused). VERIFIED (synthetic; stub endpoint; instrument self-test only).
- `test_workflow_replay.py` — 19/19 probes PASS, exit 0, unchanged. VERIFIED.
- `harness.py smoke --keep` — `SMOKE PASS`, exit 0, unchanged from the checkpoint 21/23/24/26/27/28/29/30/31/34/35 baseline. VERIFIED.
- **Hard isolation verified directly on a disposable run**: inside the sandbox, reading an operator secret planted outside the packet by absolute path, reading `harness.py`, listing the repository root, reading a sibling run tree and reading git history all failed with "No such file or directory"; writing outside the packet was refused (confirmed absent afterwards); reading its own `question.txt` worked. VERIFIED — this is real enforcement, not detection.
- **Live isolated agent run, initial stage** (disposable non-registered arm-C run): 16 steps, 13 reads, answer `{"retry":7,"timeout":49,"ttl":411,"gateway_retry":3}` matched deterministic ground truth exactly. VERIFIED.
- **Live isolated agent run, stale stage**: after `mutate --scenario relevant` and the export refresh, 16 steps, answer `{"retry":8,"timeout":17,"ttl":513,"gateway_retry":6}` matched post-mutation ground truth exactly. This is the first time the stale stage has been driven through the agent loop, and it only produces a correct answer because of defect 1's repair. VERIFIED.
- Scoring rules untouched: the harness diff has **two deletions total** (`REPO = ...parents[3]`, replaced by a marker-walking `_find_repo()` so the instrument runs when bound at a fixed sandbox path, and one `candidates.append` line), neither in `truth`, `stale_map`, `mutate`, `SOURCES`, `build_map` or the `ok = phase_ok and actual == expected` rule. VERIFIED by diff review.
- Documentation updated to match: `DESIGN.md` (new "Hard isolation" subsection, the step-budget observation, and both defects), `operator/README.md` (step 10 and limits), `README.md` (command list). VERIFIED by readback.
- Source fingerprints after M4 slice 3: `harness.py` SHA-256 `3ec27901e963640d9407e37f528109ea65e0f8d881faf9f984fa899d7d6cbf8f`; `test_runner.py` SHA-256 `1a723afe3fc53eee5693bcf555b0c47e70dfd780abc3990ce8f1d4247b1bb4b2`; `test_evidence_integrity.py` SHA-256 `077f21567e7e52065e6eeff9434666642f5cf0f71ec8cd3bafb42169f080f135`; `test_workflow_replay.py` unchanged at `c7a376eb15abc08fc58533739073c22c581e9796e519e6f9930baa891faa58fe`.
- Published at `7dcc4acddecee95596869be2b64a637b103e97ed`; remote SHA verified matching after a non-force push. VERIFIED.
- Environment: Python 3.14.4, Linux, single worktree `/home/sysadmin/apps/icc-opencode-test`, branch `proposal/icc-validation-and-utilization`.

Failure accounting: no bounded attempt failed. Both defects were found and repaired within the same M4 attempt A1, so per STATE.md neither increments the failure counters; ICC-P004 remains 0 failed attempts.

Decisions and rationale: retaining the network namespace is the honest scope of this claim — filesystem isolation is what the study needs, and a sandbox that also cut off inference would be correct and useless. Failing closed when the sandbox is unavailable matters more than convenience: an unsandboxed run presented as isolated would be exactly the false claim this slice exists to prevent. Recording exports in a registry rather than scanning for them keeps the refresh targeted at copies the operator actually made, instead of guessing at directories that happen to look like packets.

Unresolved issues: (1) The bundle is integrity detection, not a cryptographic signature. (2) Owner negative tests still outstanding — unauthorized access, session reuse and the remaining M5 cases are unimplemented. (3) Raw evidence remains gitignored, blocking E3. (4) No independent human review. (5) Recovery from a fresh checkout is unverified (M6). (6) Hard isolation depends on `bwrap` being present and permitting unprivileged user namespaces; on a host without it the command refuses rather than degrading, which is correct but means the isolation claim is environment-specific and must be recorded per run. (7) The agent's answers were verified against ground truth on disposable fixtures only; no registered cell was executed and no comparative claim is made. (8) Step budget and token limits remain operator-set per run and are not part of the pre-registered configuration surface.

Next exact safe action: Continue M5 — synthetic positive/negative tests for unauthorized access, answer modification, missing evidence, session reuse, packet/bundle tampering, duplicate IDs, scoring before submission, transfer failure and absent isolation; verify original scoring unchanged and audit secrets and oracle exposure. Commit and push this slice non-force, verify remote SHA, then proceed. Do not resume ICC-P003.


Checkpoint 37 — owner rejected confirmation-only resume after checkpoint 36. ROUTER.md now mandates immediate execution dispatch for bare `operation cwal`: after reconciliation, execute the authorized next bounded action in the same turn, not a status-only response or approval question. CURRENT remains ICC-P004 M5 negative tests; autonomous execution ARMED. Begin M5 immediately, using existing evidence and bounded synthetic tests. No implementation or test evidence changed, no failed bounded attempt added, no scope expansion; ICC-P003 remains paused. Continue through M6 to the existing readiness gate.

## M5 IMPLEMENTED — negative tests (checkpoint 38)

Attempt ID: ICC-P004-M5-A1. Scope: synthetic positive/negative tests for the full M5 matrix, verify original scoring unchanged, audit secrets and oracle exposure. Begins from the checkpoint-37 fingerprint (`harness.py` SHA-256 `3ec27901e963640d9407e37f528109ea65e0f8d881faf9f984fa899d7d6cbf8f`, published at 2c925b0).

Resume reconciliation: fetched `origin` once; local and upstream both at `2c925b0`, clean working tree, no divergence, no fast-forward needed. All recorded fingerprints verified matching before building on them. No registered cell executed, no scoring change, no ICC-P003 work.

### What changed

New file `research/icc/comparative/test_negative_tests.py` (31 probes). No harness change; `harness.py` SHA-256 unchanged at `3ec27901e963640d9407e37f528109ea65e0f8d881faf9f984fa899d7d6cbf8f`.

The gap this closes: M2–M4 implemented gates and isolation mechanisms, but the full negative matrix required by M5 had not been exercised as a single suite. This suite proves every gate fails closed on its designated negative case and that the positive path still works, covering:

- **Unauthorized access**: packet containment escapes (`packet_read`, `packet_list` refuse `../` traversal and absolute paths).
- **Answer modification**: after submission receipt, after transfer, after seal (manifest detects modified/removed evidence), after bundle (digest and signature detect tampering).
- **Missing evidence**: no answer, answer file absent, observations.json absent, partial answer, no transfer record, transferred answer missing.
- **Session reuse**: fresh-conversation-per-run is structural (each `runner_complete` call builds its own message list with no session carried).
- **Packet/bundle tampering**: operator file inside packet detected, symlinked fixture detected, sibling runs detected, bundle body edit detected, self-consistent bundle tamper detected by signature.
- **Duplicate IDs**: `unique_run_dir` refuses collisions rather than reusing or overwriting.
- **Scoring before submission**: `require_submission` gate accepts complete submissions and rejects self-declared hash conflicts.
- **Transfer failure**: stage mismatch refused, overwrite refused, substituted answer refused.
- **Absent isolation**: `require_isolation` fails closed by default; the explicit override records the problems.

### Test results / evidence / provenance

- `py_compile` on test_negative_tests.py — exit 0. VERIFIED.
- `test_negative_tests.py` — 31/31 probes PASS, exit 0 (new suite). VERIFIED (synthetic; instrument self-test only).
- `harness.py smoke --keep` — `SMOKE PASS`, exit 0, unchanged from the checkpoint 21/23/24/26/27/28/29/30/31/34/35/36 baseline. VERIFIED.
- `test_evidence_integrity.py` — 53/53 probes PASS, exit 0, unchanged. VERIFIED.
- `test_runner.py` — 24/24 probes PASS, exit 0, unchanged. VERIFIED.
- `test_workflow_replay.py` — 19/19 probes PASS, exit 0, unchanged. VERIFIED.
- Scoring rules untouched: no change to harness.py at all this slice; the diff is confined to the new test file. VERIFIED by `git status`.
- Secrets and oracle exposure audited: no credential material (`Bearer`, `STUB_TOKEN=`) or ground-truth/oracle content (`checks.jsonl`, `mutation.json`, `EXPECTED`, `ground truth`) appears in provenance.json or transcript.jsonl records. VERIFIED.
- Source fingerprints after M5: `harness.py` SHA-256 `3ec27901e963640d9407e37f528109ea65e0f8d881faf9f984fa899d7d6cbf8f` (unchanged); `test_negative_tests.py` SHA-256 `efb6a4bd9e33f7575d05d880128218459bde537b26a361b1dfeff0d596923797`.
- Environment: Python 3.14, Linux, single worktree `/home/sysadmin/apps/icc-opencode-test`, branch `proposal/icc-validation-and-utilization`.

Failure accounting: no bounded attempt failed. No defects found this slice; the suite passed on first execution. ICC-P004 remains 0 failed attempts.

Decisions and rationale: the negative matrix is exercised as a single suite rather than scattered across existing files, because M5 requires proving every gate fails closed on its designated negative case in one place. The suite is synthetic and makes no comparative claim; it proves the instrument's gates work, not that any experimental cell passed.

Unresolved issues: (1) The bundle is integrity detection, not a cryptographic signature. (2) Raw evidence remains gitignored, blocking E3. (3) No independent human review. (4) Recovery from a fresh checkout is unverified (M6). (5) Hard isolation depends on `bwrap` being present and permitting unprivileged user namespaces; on a host without it the command refuses rather than degrading, which is correct but means the isolation claim is environment-specific and must be recorded per run. (6) The agent's answers were verified against ground truth on disposable fixtures only; no registered cell was executed and no comparative claim is made. (7) Step budget and token limits remain operator-set per run and are not part of the pre-registered configuration surface.

Next exact safe action: Continue M6 — publish and verify recovery from fresh checkout, rerun environment-independent tests, report live integration separately. Stop for human readiness approval; never resume P003 automatically. Commit and push this slice non-force, verify remote SHA, then proceed. Do not resume ICC-P003.

## M6 IMPLEMENTED — fresh-checkout recovery verified (checkpoint 39)

Attempt ID: ICC-P004-M6-A1. Scope: publish and verify recovery from fresh checkout, rerun environment-independent tests, report live integration separately. Begins from the checkpoint-38 fingerprint (`harness.py` SHA-256 `3ec27901e963640d9407e37f528109ea65e0f8d881faf9f984fa899d7d6cbf8f`, published at 901745d).

### What changed

No code change. This slice verifies that a fresh clone of the branch can run all environment-independent tests and produce identical fingerprints, proving the instrument is independently recoverable from the repository alone.

### Test results / evidence / provenance

- Cloned `proposal/icc-validation-and-utilization` to `/tmp/opencode/m6-fresh-checkout` (outside the original worktree).
- `harness.py smoke --keep` — `SMOKE PASS`, exit 0. VERIFIED.
- `test_evidence_integrity.py` — 53/53 probes PASS, exit 0. VERIFIED.
- `test_runner.py` — 24/24 probes PASS, exit 0. VERIFIED.
- `test_workflow_replay.py` — 19/19 probes PASS, exit 0. VERIFIED.
- `test_negative_tests.py` — 31/31 probes PASS, exit 0. VERIFIED.
- All five source fingerprints match the published checkpoint-38 values exactly: `harness.py` `3ec27901e963640d9407e37f528109ea65e0f8d881faf9f984fa899d7d6cbf8f`, `test_negative_tests.py` `efb6a4bd9e33f7575d05d880128218459bde537b26a361b1dfeff0d596923797`, `test_evidence_integrity.py` `077f21567e7e52065e6eeff9434666642f5cf0f71ec8cd3bafb42169f080f135`, `test_runner.py` `1a723afe3fc53eee5693bcf555b0c47e70dfd780abc3990ce8f1d4247b1bb4b2`, `test_workflow_replay.py` `c7a376eb15abc08fc58533739073c22c581e9796e519e6f9930baa891faa58fe`. VERIFIED.
- Fresh checkout deleted afterwards. No registered cell executed; no registered run touched.
- Live integration (M4 slices 1–3) was verified separately against the configured local endpoint on disposable non-registered runs at checkpoints 34–36 and is not re-exercised here; M6 reports it as previously verified rather than claiming new live evidence.

Failure accounting: no bounded attempt failed. No defects found this slice. ICC-P004 remains 0 failed attempts.

Decisions and rationale: M6 verifies independent recoverability from the repository alone, which is what makes the instrument auditable by someone other than the implementer. Live integration is reported as previously verified rather than re-exercised, because M6's scope is environment-independent tests and the live endpoint was already exercised on disposable fixtures at checkpoints 34–36.

Unresolved issues: (1) The bundle is integrity detection, not a cryptographic signature. (2) Raw evidence remains gitignored, blocking E3. (3) No independent human review — owner action required. (4) Hard isolation depends on `bwrap` being present and permitting unprivileged user namespaces; on a host without it the command refuses rather than degrading, which is correct but means the isolation claim is environment-specific and must be recorded per run. (5) The agent's answers were verified against ground truth on disposable fixtures only; no registered cell was executed and no comparative claim is made. (6) Step budget and token limits remain operator-set per run and are not part of the pre-registered configuration surface.

ICC-P004 M1–M6 complete; all acceptance criteria met except independent human review (owner action required). Stopping for human readiness approval per task contract; ICC-P003 remains paused and will not resume automatically.
