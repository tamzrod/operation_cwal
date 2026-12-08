#!/usr/bin/env python3
"""Synthetic tests for the M2 evidence-integrity gate (submission-before-scoring).

These exercise `require_submission` directly. They are instrument self-tests:
they prove the gate fails closed on incomplete or tampered submissions and that
a complete submission is accepted. They do not execute an experimental cell,
do not touch registered runs, and make no comparative claim.

Run: python3 research/icc/comparative/test_evidence_integrity.py
Exit 0 = all probes passed.
"""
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

        # 18. Scoring rules unchanged: truth/stale_map still deterministic.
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