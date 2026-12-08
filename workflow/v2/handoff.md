# V2 latest handoff
Package reference: ICC-RESEARCH-COMPARATIVE-002
Checkpoint reference: 22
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

## Autonomous operation armed — checkpoint 22
Owner instruction: `now arm autonomous operation cwal`. Continue all remaining ICC-P004 slices M2–M6 automatically within existing scope. After each significant milestone persist state, handoff, task progress and actual artifacts, publish non-force and verify remote; then continue without waiting for a user turn. On context exhaustion or runtime guard termination, recover in a fresh session using `operation cwal` alone. Stop at genuine blocker, authority/role boundary or final readiness gate. ICC-P003 remains paused. No new tests or implementation changes in this authorization checkpoint.
