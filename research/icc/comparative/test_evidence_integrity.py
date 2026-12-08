#!/usr/bin/env python3
"""Synthetic tests for the M2 evidence-integrity gate (submission-before-scoring).

These exercise `require_submission` directly. They are instrument self-tests:
they prove the gate fails closed on incomplete or tampered submissions and that
a complete submission is accepted. They do not execute an experimental cell,
do not touch registered runs, and make no comparative claim.

Run: python3 research/icc/comparative/test_evidence_integrity.py
Exit 0 = all probes passed.
"""
import hashlib
import json
import pathlib
import shutil
import sys
import tempfile

sys.path.insert(0, str(pathlib.Path(__file__).resolve().parent))
import harness  # noqa: E402

COMPLETE = {"retry": 1, "timeout": 2, "ttl": 3, "gateway_retry": 4,
            "stale_nodes": [], "stage": "initial"}


def make_run(tmp, name="run"):
    """Minimal run directory with the artifacts the gate inspects."""
    run = pathlib.Path(tmp) / name
    (run / "participant").mkdir(parents=True, exist_ok=True)
    return run


def seed_fixture(fixture):
    """Create a minimal git-tracked fixture that `mutate` can operate on.

    `mutate` refuses to run on a dirty or missing fixture, so the export-refresh
    probes need a real one rather than the bare directory `make_run` creates.
    """
    fixture = pathlib.Path(fixture)
    (fixture / "src/transport").mkdir(parents=True, exist_ok=True)
    (fixture / "src/storage").mkdir(parents=True, exist_ok=True)
    (fixture / "src/auth").mkdir(parents=True, exist_ok=True)
    (fixture / "src/gateway").mkdir(parents=True, exist_ok=True)
    (fixture / "docs").mkdir(parents=True, exist_ok=True)
    for rel, key, val in (("src/transport/config.cfg", "retry", 3),
                          ("src/storage/config.cfg", "timeout", 17),
                          ("src/auth/keys.cfg", "ttl", 513),
                          ("src/gateway/config.cfg", "retry_cap", 9)):
        (fixture / rel).write_text(f"{key}={val}\n", encoding="utf-8")
    (fixture / "docs/legacy.md").write_text("# Legacy notes\n", encoding="utf-8")
    harness.git(fixture, "init", "-q")
    harness.git(fixture, "config", "user.email", "t@e.st")
    harness.git(fixture, "config", "user.name", "t")
    harness.git(fixture, "add", "-A")
    harness.git(fixture, "commit", "-qm", "fixture baseline")
    return fixture


def write_answer(run, payload, name="answer-initial.json", raw=None):
    ap = run / "participant" / name
    if raw is not None:
        ap.write_bytes(raw)
    else:
        ap.write_text(json.dumps(payload), encoding="utf-8")
    return ap


def expect_reject(label, fn):
    """Probe: the gate must raise SystemExit (fail closed)."""
    try:
        fn()
    except SystemExit as exc:
        return (label, True, str(exc)[:90])
    except Exception as exc:  # noqa: BLE001 - wrong failure type is a test failure
        return (label, False, f"raised {type(exc).__name__}: {exc}")
    return (label, False, "accepted; gate did not fire")


def expect_accept(label, fn):
    """Probe: the gate must return normally."""
    try:
        meta, data = fn()
    except SystemExit as exc:
        return (label, False, f"rejected: {exc}")
    except Exception as exc:  # noqa: BLE001
        return (label, False, f"raised {type(exc).__name__}: {exc}")
    if "answer_sha256" not in meta:
        return (label, False, "accepted but no answer_sha256 recorded")
    return (label, True, meta["answer_sha256"][:16])


def main():
    tmp = tempfile.mkdtemp(prefix="icc-evidence-integrity-")
    results = []
    try:
        # 1. No answer at all -> operator cannot score without a submission.
        run = make_run(tmp, f"r{len(results)+100}")
        (run / "observations.json").write_text("{}", encoding="utf-8")
        results.append(expect_reject("no-answer", lambda: harness.require_submission(run, None)))

        # 2. Answer file absent -> participant never submitted.
        run = make_run(tmp, f"r{len(results)+100}")
        (run / "observations.json").write_text("{}", encoding="utf-8")
        results.append(expect_reject(
            "answer-file-missing",
            lambda: harness.require_submission(run, str(run / "participant" / "nope.json"))))

        # 3. observations.json absent -> packet incomplete, refuse to score.
        run = make_run(tmp, f"r{len(results)+100}")
        ap = write_answer(run, COMPLETE)
        results.append(expect_reject(
            "observations-missing",
            lambda: harness.require_submission(run, str(ap))))

        # 4. Partial answer (missing required keys) -> incomplete submission.
        run = make_run(tmp, f"r{len(results)+100}")
        (run / "observations.json").write_text("{}", encoding="utf-8")
        partial = {k: v for k, v in COMPLETE.items() if k != "ttl"}
        ap = write_answer(run, partial)
        results.append(expect_reject(
            "partial-answer",
            lambda: harness.require_submission(run, str(ap))))

        # 5. Malformed JSON -> not a scorable packet.
        run = make_run(tmp, f"r{len(results)+100}")
        (run / "observations.json").write_text("{}", encoding="utf-8")
        ap = write_answer(run, None, raw=b"{not json")
        results.append(expect_reject(
            "malformed-json",
            lambda: harness.require_submission(run, str(ap))))

        # 6. Answer edited after submission -> receipt hash no longer matches.
        run = make_run(tmp, "r6")
        (run / "observations.json").write_text("{}", encoding="utf-8")
        ap = write_answer(run, COMPLETE)
        harness.require_submission(run, str(ap))  # records the receipt
        tampered = dict(COMPLETE, retry=999)
        ap.write_text(json.dumps(tampered), encoding="utf-8")
        results.append(expect_reject(
            "hash-mismatch-after-edit",
            lambda: harness.require_submission(run, str(ap))))

        # 6b. Edit that also drops any self-declared hash -> still caught by receipt.
        run = make_run(tmp, "r6b")
        (run / "observations.json").write_text("{}", encoding="utf-8")
        ap = write_answer(run, COMPLETE)
        harness.require_submission(run, str(ap))  # records the receipt
        ap.write_text(json.dumps(dict(COMPLETE, retry=999)), encoding="utf-8")
        results.append(expect_reject(
            "edit-with-hash-field-dropped",
            lambda: harness.require_submission(run, str(ap))))

        # 6c. Re-submitting the identical file is accepted (idempotent receipt).
        run = make_run(tmp, "r6c")
        (run / "observations.json").write_text("{}", encoding="utf-8")
        ap = write_answer(run, COMPLETE)
        harness.require_submission(run, str(ap))
        results.append(expect_accept(
            "resubmit-identical-accepted",
            lambda: harness.require_submission(run, str(ap))))

        # 7. Complete submission with matching hash -> accepted, hash recorded.
        run = make_run(tmp, f"r{len(results)+100}")
        (run / "observations.json").write_text("{}", encoding="utf-8")
        ap = write_answer(run, COMPLETE)
        results.append(expect_accept(
            "complete-answer-accepted",
            lambda: harness.require_submission(run, str(ap))))

        # 8. Self-declared hash must agree with the receipt; a wrong one is rejected.
        run = make_run(tmp, "r8")
        (run / "observations.json").write_text("{}", encoding="utf-8")
        ap = write_answer(run, COMPLETE)
        harness.require_submission(run, str(ap))  # records the receipt first
        import hashlib
        good = hashlib.sha256(ap.read_bytes()).hexdigest()
        # Correct self-declared hash: recompute over the file *including* the field
        # is impossible, so verify agreement against the receipt instead.
        payload = dict(COMPLETE, sha256=good)
        ap.write_text(json.dumps(payload), encoding="utf-8")
        results.append(expect_reject(
            "self-declared-hash-conflicts-with-receipt",
            lambda: harness.require_submission(run, str(ap))))

        # 9. Regression (checkpoint 23): observations.json written in the participant
        # packet, exactly as PARTICIPANT.md s5 and RUN.md step 7 instruct, must be
        # accepted. Slice 1 looked only at the run root and rejected every correctly
        # followed submission.
        run = make_run(tmp, "r9")
        (run / "observations.json").write_text("{}", encoding="utf-8")
        ap = write_answer(run, COMPLETE)
        results.append(expect_accept(
            "observations-at-run-root-accepted",
            lambda: harness.require_submission(run, str(ap))))

        # 10. The documented location: observations.json inside the participant packet.
        run = make_run(tmp, "r10")
        ap = write_answer(run, COMPLETE)
        (run / "participant" / "observations.json").write_text("{}", encoding="utf-8")
        results.append(expect_accept(
            "observations-in-packet-accepted",
            lambda: harness.require_submission(run, str(ap))))

        # 11. Neither location -> still fails closed; the fix must not weaken the gate.
        run = make_run(tmp, "r11")
        ap = write_answer(run, COMPLETE)
        results.append(expect_reject(
            "observations-absent-everywhere-rejected",
            lambda: harness.require_submission(run, str(ap))))

        # 12. Slice 2: submission_problems reports a fresh run as incomplete.
        run = make_run(tmp, "r12")
        problems = harness.submission_problems(run)
        results.append(("submission-fresh-incomplete",
                        len(problems) == 3, json.dumps(sorted(problems))))

        # 13. Slice 2: a complete packet reports no problems.
        run = make_run(tmp, "r13")
        write_answer(run, COMPLETE, name="answer-initial.json")
        write_answer(run, COMPLETE, name="answer-stale.json")
        (run / "participant" / "observations.json").write_text("{}", encoding="utf-8")
        problems = harness.submission_problems(run)
        results.append(("submission-complete-clean", not problems, json.dumps(problems)))

        # 14. Slice 2: an answer edited after its receipt is reported.
        run = make_run(tmp, "r14")
        ap = write_answer(run, COMPLETE, name="answer-initial.json")
        write_answer(run, COMPLETE, name="answer-stale.json")
        (run / "participant" / "observations.json").write_text("{}", encoding="utf-8")
        harness.require_submission(run, str(ap))  # records the receipt
        ap.write_text(json.dumps(dict(COMPLETE, retry=999)), encoding="utf-8")
        problems = harness.submission_problems(run)
        results.append(("submission-tampered-answer-reported",
                        any("modified after submission" in p for p in problems),
                        json.dumps(problems)))

        # 15. Slice 2: sealing then editing sealed evidence is detected by validate.
        run = make_run(tmp, "r15")
        ap = write_answer(run, COMPLETE, name="answer-initial.json")
        write_answer(run, COMPLETE, name="answer-stale.json")
        (run / "participant" / "observations.json").write_text("{}", encoding="utf-8")
        harness.seal_packet(run)
        results.append(("seal-clean-before-tamper",
                        not harness.packet_problems_from_manifest(run), "sealed"))
        ap.write_text(json.dumps(dict(COMPLETE, retry=999)), encoding="utf-8")
        problems = harness.packet_problems_from_manifest(run)
        results.append(("seal-detects-modified-evidence",
                        any("modified after sealing" in p for p in problems),
                        json.dumps(problems)))

        # 16. Slice 2: removing sealed evidence is detected.
        run = make_run(tmp, "r16")
        write_answer(run, COMPLETE, name="answer-initial.json")
        write_answer(run, COMPLETE, name="answer-stale.json")
        obs = run / "participant" / "observations.json"
        obs.write_text("{}", encoding="utf-8")
        harness.seal_packet(run)
        obs.unlink()
        problems = harness.packet_problems_from_manifest(run)
        results.append(("seal-detects-removed-evidence",
                        any("removed after sealing" in p for p in problems),
                        json.dumps(problems)))

        # 17. Slice 2: an unsealed run has no manifest complaints (sealing is optional).
        run = make_run(tmp, "r17")
        results.append(("unsealed-run-no-manifest-errors",
                        harness.packet_problems_from_manifest(run) == [], "no manifest"))

        # 18. Slice 3: a bundle written in place verifies with no problems.
        run = make_run(tmp, "r18")
        write_answer(run, COMPLETE, name="answer-initial.json")
        write_answer(run, COMPLETE, name="answer-stale.json")
        (run / "participant" / "observations.json").write_text("{}", encoding="utf-8")
        harness.write_bundle(run)
        ok, problems = harness.verify_bundle(run / harness.BUNDLE_NAME)
        results.append(("bundle-clean-verifies", ok, json.dumps(problems)))

        # 19. Slice 3: editing the bundle body is detected by its own digest.
        run = make_run(tmp, "r19")
        write_answer(run, COMPLETE, name="answer-initial.json")
        (run / "participant" / "observations.json").write_text("{}", encoding="utf-8")
        bundle, _sig = harness.write_bundle(run)
        payload = json.loads(bundle.read_text(encoding="utf-8"))
        payload["files"] = {}  # erase the evidence record
        bundle.write_text(json.dumps(payload), encoding="utf-8")
        ok, problems = harness.verify_bundle(bundle)
        results.append(("bundle-detects-body-edit",
                        not ok and any("digest mismatch" in p for p in problems),
                        json.dumps(problems)))

        # 20. Slice 3: a bundle whose body AND digest were rewritten together is still
        # caught by the detached signature. Rewriting only the body would trip the
        # digest check first and never exercise the signature at all.
        run = make_run(tmp, "r20")
        write_answer(run, COMPLETE, name="answer-initial.json")
        (run / "participant" / "observations.json").write_text("{}", encoding="utf-8")
        bundle, sig = harness.write_bundle(run)
        payload = json.loads(bundle.read_text(encoding="utf-8"))
        payload["files"] = {}
        body = {k: v for k, v in payload.items() if k != "bundle_sha256"}
        canonical = json.dumps(body, sort_keys=True, separators=(",", ":")).encode("utf-8")
        payload["bundle_sha256"] = hashlib.sha256(canonical).hexdigest()  # self-consistent
        bundle.write_text(json.dumps(payload), encoding="utf-8")
        ok, problems = harness.verify_bundle(bundle)
        results.append(("bundle-detects-signature-mismatch",
                        not ok and any("signature does not match" in p for p in problems)
                        and not any("digest mismatch" in p for p in problems),
                        json.dumps(problems)))

        # 21. Slice 3: a missing detached signature is reported.
        run = make_run(tmp, "r21")
        write_answer(run, COMPLETE, name="answer-initial.json")
        (run / "participant" / "observations.json").write_text("{}", encoding="utf-8")
        bundle, sig = harness.write_bundle(run)
        sig.unlink()
        ok, problems = harness.verify_bundle(bundle)
        results.append(("bundle-detects-missing-signature",
                        not ok and any("signature missing" in p for p in problems),
                        json.dumps(problems)))

        # 22. Slice 3: the durability claim — a bundle exported outside the run tree
        # still verifies from its own contents alone, with no original directory.
        export = pathlib.Path(tmp) / "exported"
        run = make_run(tmp, "r22")
        write_answer(run, COMPLETE, name="answer-initial.json")
        (run / "participant" / "observations.json").write_text("{}", encoding="utf-8")
        bundle, _sig = harness.write_bundle(run, export / "evidence-bundle.json")
        shutil.rmtree(run)  # the original tree is gone entirely
        ok, problems = harness.verify_bundle(bundle)
        results.append(("bundle-verifies-after-export-and-source-deletion",
                        ok, json.dumps(problems)))

        # 23. Slice 3: tampering with an exported bundle is still caught.
        export = pathlib.Path(tmp) / "exported2"
        run = make_run(tmp, "r23")
        write_answer(run, COMPLETE, name="answer-initial.json")
        (run / "participant" / "observations.json").write_text("{}", encoding="utf-8")
        bundle, _sig = harness.write_bundle(run, export / "evidence-bundle.json")
        shutil.rmtree(run)
        payload = json.loads(bundle.read_text(encoding="utf-8"))
        payload["run_id"] = "some-other-run"
        bundle.write_text(json.dumps(payload), encoding="utf-8")
        ok, problems = harness.verify_bundle(bundle)
        results.append(("exported-bundle-tamper-detected",
                        not ok and any("digest mismatch" in p for p in problems),
                        json.dumps(problems)))

        # 24. Slice 3: the bundle seals operator artifacts too, so a rewritten
        # checks.jsonl is detected when the source tree is still reachable.
        run = make_run(tmp, "r24")
        write_answer(run, COMPLETE, name="answer-initial.json")
        (run / "participant" / "observations.json").write_text("{}", encoding="utf-8")
        (run / "configuration.json").write_text('{"schema":1}', encoding="utf-8")
        harness.write_bundle(run)
        (run / "configuration.json").write_text('{"schema":2}', encoding="utf-8")
        ok, problems = harness.verify_bundle(run / harness.BUNDLE_NAME)
        results.append(("bundle-detects-operator-artifact-edit",
                        not ok and any("configuration.json" in p for p in problems),
                        json.dumps(problems)))

        # 26. M3: a packet exported outside the repository is genuinely isolated.
        iso_root = pathlib.Path(tmp) / "isolated"
        iso_root.mkdir()
        run = make_run(tmp, "r26")
        write_answer(run, COMPLETE, name="answer-initial.json")
        (run / "participant" / "observations.json").write_text("{}", encoding="utf-8")
        dest = harness.export_packet(run, iso_root / "packet")
        results.append(("export-packet-outside-tree",
                        dest.is_dir() and (dest / "answer-initial.json").exists(),
                        str(dest)))

        # 27. M3: exporting inside the repository is refused, so isolation cannot be
        # faked by copying the packet back into the operator tree.
        run = make_run(tmp, "r27")
        write_answer(run, COMPLETE, name="answer-initial.json")
        try:
            harness.export_packet(run, str(harness.REPO / "fake-packet"))
            results.append(("export-inside-repo-refused", False, "accepted; no refusal"))
        except SystemExit as exc:
            results.append(("export-inside-repo-refused", True, str(exc)[:80]))

        # 28. M3: exporting over an existing destination is refused rather than
        # silently replacing evidence.
        run = make_run(tmp, "r28")
        write_answer(run, COMPLETE, name="answer-initial.json")
        dest = harness.export_packet(run, iso_root / "packet2")
        try:
            harness.export_packet(run, str(dest))
            results.append(("export-overwrite-refused", False, "accepted; no refusal"))
        except SystemExit as exc:
            results.append(("export-overwrite-refused", True, str(exc)[:80]))

        # 29. M3: an operator file inside the packet is reported, not ignored.
        run = make_run(tmp, "r29")
        write_answer(run, COMPLETE, name="answer-initial.json")
        (run / "participant" / "checks.jsonl").write_text("{}\n", encoding="utf-8")
        problems = harness.isolation_problems(run)
        results.append(("isolation-detects-operator-file-in-packet",
                        any("checks.jsonl" in p for p in problems), json.dumps(problems)))

        # 30. M3: a packet that is a symlink back into the operator tree is reported,
        # because it lets the participant bypass directory separation entirely.
        run = make_run(tmp, "r30")
        write_answer(run, COMPLETE, name="answer-initial.json")
        outside = pathlib.Path(tmp) / "outside-fixture"
        outside.mkdir()
        (run / "participant" / "fixture").symlink_to(outside)
        problems = harness.isolation_problems(run)
        results.append(("isolation-detects-symlinked-fixture",
                        any("symlink" in p for p in problems), json.dumps(problems)))

        # 31. M3: sibling runs are reported, since a participant can read prior runs
        # and their evidence by relative traversal.
        study = pathlib.Path(tmp) / "study31"
        study.mkdir()
        run_a = study / "run-a"
        (run_a / "participant").mkdir(parents=True)
        run_b = study / "run-b"
        (run_b / "participant").mkdir(parents=True)
        problems = harness.isolation_problems(run_a)
        results.append(("isolation-detects-sibling-runs",
                        any("sibling run" in p for p in problems), json.dumps(problems)))

        # 32. M3: a lone packet with no operator material reports clean, so the check
        # is not simply always-failing.
        study = pathlib.Path(tmp) / "study32"
        study.mkdir()
        run = study / "only-run"
        (run / "participant").mkdir(parents=True)
        write_answer(run, COMPLETE, name="answer-initial.json")
        problems = harness.isolation_problems(run)
        results.append(("isolation-clean-when-separated", not problems, json.dumps(problems)))

        # 33. M3: a missing packet fails closed rather than reporting clean. Built in its
        # own study directory so no sibling runs dilute the finding.
        study = pathlib.Path(tmp) / "study33"
        study.mkdir()
        run = study / "no-packet-run"
        run.mkdir()
        (run / "configuration.json").write_text('{"schema":1}', encoding="utf-8")
        problems = harness.isolation_problems(run)
        results.append(("isolation-missing-packet-fails-closed",
                        len(problems) == 1 and "missing" in problems[0],
                        json.dumps(problems)))

        # 34. M3 slice 2: a colliding run directory is refused rather than reused.
        study = pathlib.Path(tmp) / "study34"
        study.mkdir()
        first = harness.unique_run_dir(study, "s", "run-x")
        try:
            harness.unique_run_dir(study, "s", "run-x")
            results.append(("unique-run-dir-collision-refused", False, "accepted; no refusal"))
        except SystemExit as exc:
            results.append(("unique-run-dir-collision-refused",
                            first.is_dir() and "already exists" in str(exc), str(exc)[:70]))

        # 35. M3 slice 2: an explicit transfer records the digest of what moved.
        study = pathlib.Path(tmp) / "study35"
        study.mkdir()
        run = harness.unique_run_dir(study, "s", "run-t")
        src = study / "packet" / "answer-initial.json"
        src.parent.mkdir(parents=True)
        src.write_text(json.dumps(COMPLETE), encoding="utf-8")
        dest = harness.transfer_answer(run, str(src), "initial")
        rec = json.loads(dest.with_suffix(".transfer.json").read_text(encoding="utf-8"))
        results.append(("transfer-records-digest",
                        dest.exists() and rec["sha256"] ==
                        hashlib.sha256(json.dumps(COMPLETE).encode()).hexdigest(),
                        rec["sha256"][:16]))

        # 36. M3 slice 2: a second transfer for the same stage is refused, so a later
        # submission cannot quietly replace the first.
        try:
            harness.transfer_answer(run, str(src), "initial")
            results.append(("transfer-overwrite-refused", False, "accepted; no refusal"))
        except SystemExit as exc:
            results.append(("transfer-overwrite-refused", True, str(exc)[:70]))

        # 37. M3 slice 2: an answer whose stage does not match is refused, so an answer
        # cannot be scored against the wrong stage.
        study = pathlib.Path(tmp) / "study37"
        study.mkdir()
        run = harness.unique_run_dir(study, "s", "run-m")
        src = study / "answer-stale.json"
        src.write_text(json.dumps(COMPLETE), encoding="utf-8")
        try:
            harness.transfer_answer(run, str(src), "initial")
            results.append(("transfer-stage-mismatch-refused", False, "accepted; no refusal"))
        except SystemExit as exc:
            results.append(("transfer-stage-mismatch-refused", True, str(exc)[:70]))

        # 38. M3 slice 2: editing a transferred answer after transfer is reported.
        study = pathlib.Path(tmp) / "study38"
        study.mkdir()
        run = harness.unique_run_dir(study, "s", "run-e")
        src = study / "answer-initial.json"
        src.write_text(json.dumps(COMPLETE), encoding="utf-8")
        dest = harness.transfer_answer(run, str(src), "initial")
        dest.write_text(json.dumps(dict(COMPLETE, retry=999)), encoding="utf-8")
        problems = harness.transfer_problems(run)
        results.append(("transfer-detects-post-transfer-edit",
                        any("modified after transfer" in p for p in problems),
                        json.dumps(problems)))

        # 39. M3 slice 2: an answer with no transfer record is reported, because it
        # entered the run without an explicit recorded transfer.
        study = pathlib.Path(tmp) / "study39"
        study.mkdir()
        run = harness.unique_run_dir(study, "s", "run-n")
        tdir = run / "transfers"
        tdir.mkdir(parents=True)
        (tdir / "answer-initial.json").write_text(json.dumps(COMPLETE), encoding="utf-8")
        problems = harness.transfer_problems(run)
        results.append(("transfer-detects-unrecorded-answer",
                        any("without a transfer record" in p for p in problems),
                        json.dumps(problems)))

        # 40. M3 slice 2: a clean run with one recorded transfer reports no problems, so
        # the audit is not simply always-failing.
        study = pathlib.Path(tmp) / "study40"
        study.mkdir()
        run = harness.unique_run_dir(study, "s", "run-c")
        src = study / "answer-initial.json"
        src.write_text(json.dumps(COMPLETE), encoding="utf-8")
        harness.transfer_answer(run, str(src), "initial")
        problems = harness.transfer_problems(run)
        results.append(("transfer-clean-when-recorded", not problems, json.dumps(problems)))

        # 41. M3 slice 3: scoring without a recorded transfer is refused.
        study = pathlib.Path(tmp) / "study41"
        study.mkdir()
        run = harness.unique_run_dir(study, "s", "run-g1")
        try:
            harness.require_transfer(run, None, "initial")
            results.append(("transfer-gate-no-record-refused", False, "accepted; no refusal"))
        except SystemExit as exc:
            results.append(("transfer-gate-no-record-refused", True, str(exc)[:70]))

        # 42. M3 slice 3: a recorded transfer lets scoring proceed.
        study = pathlib.Path(tmp) / "study42"
        study.mkdir()
        run = harness.unique_run_dir(study, "s", "run-g2")
        src = study / "answer-initial.json"
        src.write_text(json.dumps(COMPLETE), encoding="utf-8")
        harness.transfer_answer(run, str(src), "initial")
        try:
            dest = harness.require_transfer(run, None, "initial")
            results.append(("transfer-gate-recorded-accepted", dest.exists(), str(dest)))
        except SystemExit as exc:
            results.append(("transfer-gate-recorded-accepted", False, f"rejected: {exc}"))

        # 43. M3 slice 3: an answer edited after transfer is refused at scoring.
        study = pathlib.Path(tmp) / "study43"
        study.mkdir()
        run = harness.unique_run_dir(study, "s", "run-g3")
        src = study / "answer-initial.json"
        src.write_text(json.dumps(COMPLETE), encoding="utf-8")
        dest = harness.transfer_answer(run, str(src), "initial")
        dest.write_text(json.dumps(dict(COMPLETE, retry=999)), encoding="utf-8")
        try:
            harness.require_transfer(run, None, "initial")
            results.append(("transfer-gate-post-transfer-edit-refused", False,
                            "accepted; no refusal"))
        except SystemExit as exc:
            results.append(("transfer-gate-post-transfer-edit-refused", True, str(exc)[:70]))

        # 44. M3 slice 3: a supplied answer that differs from the transferred one is
        # refused, so the operator cannot substitute different bytes at scoring time.
        study = pathlib.Path(tmp) / "study44"
        study.mkdir()
        run = harness.unique_run_dir(study, "s", "run-g4")
        src = study / "answer-initial.json"
        src.write_text(json.dumps(COMPLETE), encoding="utf-8")
        harness.transfer_answer(run, str(src), "initial")
        other = study / "other.json"
        other.write_text(json.dumps(dict(COMPLETE, retry=777)), encoding="utf-8")
        try:
            harness.require_transfer(run, str(other), "initial")
            results.append(("transfer-gate-substituted-answer-refused", False,
                            "accepted; no refusal"))
        except SystemExit as exc:
            results.append(("transfer-gate-substituted-answer-refused", True, str(exc)[:70]))

        # 45. M3 slice 3: the identical supplied answer is accepted, so the gate does not
        # merely reject everything.
        study = pathlib.Path(tmp) / "study45"
        study.mkdir()
        run = harness.unique_run_dir(study, "s", "run-g5")
        src = study / "answer-initial.json"
        src.write_text(json.dumps(COMPLETE), encoding="utf-8")
        dest = harness.transfer_answer(run, str(src), "initial")
        try:
            got = harness.require_transfer(run, str(dest), "initial")
            results.append(("transfer-gate-identical-answer-accepted",
                            got == dest, str(got)))
        except SystemExit as exc:
            results.append(("transfer-gate-identical-answer-accepted", False, f"rejected: {exc}"))

        # 46. M3 slice 3 regression: scoring a transferred answer must still find
        # observations.json in the participant packet. The gate resolved it beside the
        # answer file, so every legitimately transferred answer was rejected.
        study = pathlib.Path(tmp) / "study46"
        study.mkdir()
        run = harness.unique_run_dir(study, "s", "run-xfer")
        (run / "participant").mkdir(parents=True)
        (run / "participant" / "observations.json").write_text("{}", encoding="utf-8")
        src = run / "participant" / "answer-initial.json"
        src.write_text(json.dumps(COMPLETE), encoding="utf-8")
        dest = harness.transfer_answer(run, str(src), "initial")
        try:
            meta, data = harness.require_submission(run, str(dest))
            results.append(("transferred-answer-finds-packet-observations",
                            "answer_sha256" in meta, meta["answer_sha256"][:16]))
        except SystemExit as exc:
            results.append(("transferred-answer-finds-packet-observations", False,
                            f"rejected: {exc}"))

        # 47. M3 slice 3 regression: the fix must not weaken the gate — with no
        # observations anywhere, a transferred answer is still refused.
        study = pathlib.Path(tmp) / "study47"
        study.mkdir()
        run = harness.unique_run_dir(study, "s", "run-noobs")
        src = study / "answer-initial.json"
        src.write_text(json.dumps(COMPLETE), encoding="utf-8")
        dest = harness.transfer_answer(run, str(src), "initial")
        try:
            harness.require_submission(run, str(dest))
            results.append(("transferred-answer-still-needs-observations", False,
                            "accepted; gate weakened"))
        except SystemExit as exc:
            results.append(("transferred-answer-still-needs-observations", True,
                            str(exc)[:70]))

        # 48b. An exported packet is refreshed by mutation, so an isolated participant
        # cannot answer the stale stage against pre-mutation state.
        exp_run = make_run(tmp, f"r{len(results)+200}")
        # `mutate` operates on the run fixture and refreshes the packet copy from it,
        # so both need a real tracked fixture for the export-refresh path to be real.
        seed_fixture(exp_run / "fixture")
        shutil.copytree(exp_run / "fixture", exp_run / "participant" / "fixture")
        export = pathlib.Path(tmp) / "export"
        harness.export_packet(exp_run, export)
        before = (export / "fixture/src/transport/config.cfg").read_text()
        harness.mutate(exp_run, "relevant")
        after = (export / "fixture/src/transport/config.cfg").read_text()
        results.append(("export-refreshed-by-mutation", before != after,
                        f"before={before.strip()} after={after.strip()}"))
        reg = exp_run / "packet-exports.json"
        results.append(("export-recorded-for-refresh",
                        reg.is_file() and str(export.resolve()) in json.loads(reg.read_text()),
                        "registry tracks the export"))

        # 48c. A vanished export is dropped rather than blocking the mutation.
        gone_run = make_run(tmp, f"r{len(results)+300}")
        seed_fixture(gone_run / "fixture")
        gone = pathlib.Path(tmp) / "gone"
        harness.export_packet(gone_run, gone)
        shutil.rmtree(gone)
        applied = harness.mutate(gone_run, "unrelated")
        results.append(("vanished-export-does-not-block-mutation", bool(applied),
                        f"applied={applied}"))

        # 48. Scoring rules unchanged: truth/stale_map still deterministic.
        run = make_run(tmp, f"r{len(results)+100}")
        fixture = run / "fixture"
        for rel, key, val in (
            ("src/transport/config.cfg", "retry", 1),
            ("src/storage/config.cfg", "timeout", 2),
            ("src/auth/keys.cfg", "ttl", 3),
            ("src/gateway/config.cfg", "retry_cap", 4),
        ):
            path = fixture / rel
            path.parent.mkdir(parents=True, exist_ok=True)
            path.write_text(f"{key}={val}\n", encoding="utf-8")
        t = harness.truth(fixture)
        ok = (t["retry"] == 1 and t["timeout"] == 2
              and t["ttl"] == 3 and t["gateway_retry"] == min(1, 4))
        results.append(("scoring-truth-unchanged", ok, json.dumps(t, sort_keys=True)))
    finally:
        shutil.rmtree(tmp, ignore_errors=True)

    failed = [r for r in results if not r[1]]
    for label, passed, detail in results:
        print(f"{'PASS' if passed else 'FAIL'} {label}: {detail}")
    print(f"\n{len(results) - len(failed)}/{len(results)} probes passed")
    if failed:
        print("EVIDENCE INTEGRITY TESTS FAIL")
        return 1
    print("EVIDENCE INTEGRITY TESTS PASS")
    return 0


if __name__ == "__main__":
    sys.exit(main())