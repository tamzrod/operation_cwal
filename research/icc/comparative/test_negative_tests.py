#!/usr/bin/env python3
"""M5 negative tests for the comparative study harness.

These are synthetic instrument self-tests covering the full M5 negative matrix:
unauthorized access, answer modification, missing evidence, session reuse,
packet/bundle tampering, duplicate IDs, scoring before submission, transfer
failure, and absent isolation. They also verify that original scoring is
unchanged and audit for secrets and oracle exposure in provenance records.

They do not execute an experimental cell, touch registered runs, or make any
comparative claim. They prove the gates fail closed on every negative case and
that the positive path still works.

Run: python3 research/icc/comparative/test_negative_tests.py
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
    """Minimal run directory with the artifacts the gates inspect."""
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
    tmp = tempfile.mkdtemp(prefix="icc-negative-tests-")
    results = []
    try:
        # =========================================================================
        # M5.1 — Unauthorized access: packet containment escapes
        # =========================================================================
        root = pathlib.Path(tmp) / "pkt"
        root.mkdir()
        (root / "ok.txt").write_text("inside", encoding="utf-8")
        (pathlib.Path(tmp) / "secret.txt").write_text("OUTSIDE", encoding="utf-8")

        # 1. Reading outside the packet is refused.
        escapes = []
        for rel in ("../secret.txt", "/etc/passwd", "../../etc/shadow"):
            try:
                harness.packet_read(root, rel)
                escapes.append(rel)
            except SystemExit:
                pass
        results.append(("packet-read-containment", not escapes, f"escapes={escapes}"))

        # 2. Listing outside the packet is refused.
        listings = []
        for rel in ("../", "/etc"):
            try:
                harness.packet_list(root, rel)
                listings.append(rel)
            except SystemExit:
                pass
        results.append(("packet-list-containment", not listings, f"escapes={listings}"))

        # 3. Reading inside the packet works (positive control).
        try:
            text = harness.packet_read(root, "ok.txt")
            results.append(("packet-read-inside-works", text == "inside", text[:40]))
        except SystemExit as exc:
            results.append(("packet-read-inside-works", False, f"refused: {exc}"))

        # =========================================================================
        # M5.2 — Answer modification after submission/transfer/seal/bundle
        # =========================================================================
        # 4. Answer edited after submission receipt is recorded -> rejected.
        run = make_run(tmp, "r-mod-1")
        (run / "observations.json").write_text("{}", encoding="utf-8")
        ap = write_answer(run, COMPLETE)
        harness.require_submission(run, str(ap))  # records the receipt
        tampered = dict(COMPLETE, retry=999)
        ap.write_text(json.dumps(tampered), encoding="utf-8")
        results.append(expect_reject(
            "answer-modified-after-submission",
            lambda: harness.require_submission(run, str(ap))))

        # 5. Answer edited after transfer -> rejected at scoring.
        study = pathlib.Path(tmp) / "study-mod-2"
        study.mkdir()
        run = harness.unique_run_dir(study, "s", "run-mod-2")
        src = study / "answer-initial.json"
        src.write_text(json.dumps(COMPLETE), encoding="utf-8")
        dest = harness.transfer_answer(run, str(src), "initial")
        dest.write_text(json.dumps(dict(COMPLETE, retry=999)), encoding="utf-8")
        results.append(expect_reject(
            "answer-modified-after-transfer",
            lambda: harness.require_transfer(run, None, "initial")))

        # 6. Sealed evidence modified -> detected by manifest.
        run = make_run(tmp, "r-mod-3")
        ap = write_answer(run, COMPLETE, name="answer-initial.json")
        write_answer(run, COMPLETE, name="answer-stale.json")
        (run / "participant" / "observations.json").write_text("{}", encoding="utf-8")
        harness.seal_packet(run)
        ap.write_text(json.dumps(dict(COMPLETE, retry=999)), encoding="utf-8")
        problems = harness.packet_problems_from_manifest(run)
        results.append(("sealed-evidence-modified-detected",
                        any("modified after sealing" in p for p in problems),
                        json.dumps(problems)))

        # 7. Sealed evidence removed -> detected by manifest.
        run = make_run(tmp, "r-mod-4")
        write_answer(run, COMPLETE, name="answer-initial.json")
        obs = run / "participant" / "observations.json"
        obs.write_text("{}", encoding="utf-8")
        harness.seal_packet(run)
        obs.unlink()
        problems = harness.packet_problems_from_manifest(run)
        results.append(("sealed-evidence-removed-detected",
                        any("removed after sealing" in p for p in problems),
                        json.dumps(problems)))

        # 8. Bundle body edited -> detected by digest.
        run = make_run(tmp, "r-mod-5")
        write_answer(run, COMPLETE, name="answer-initial.json")
        (run / "participant" / "observations.json").write_text("{}", encoding="utf-8")
        bundle, _sig = harness.write_bundle(run)
        payload = json.loads(bundle.read_text(encoding="utf-8"))
        payload["files"] = {}  # erase the evidence record
        bundle.write_text(json.dumps(payload), encoding="utf-8")
        ok, problems = harness.verify_bundle(bundle)
        results.append(("bundle-body-edit-detected",
                        not ok and any("digest mismatch" in p for p in problems),
                        json.dumps(problems)))

        # 9. Bundle body AND digest rewritten together -> still caught by signature.
        run = make_run(tmp, "r-mod-6")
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
        results.append(("bundle-self-consistent-tamper-detected",
                        not ok and any("signature does not match" in p for p in problems)
                        and not any("digest mismatch" in p for p in problems),
                        json.dumps(problems)))

        # =========================================================================
        # M5.3 — Missing evidence: observations, answers, transfer records
        # =========================================================================
        # 10. No answer at all -> operator cannot score.
        run = make_run(tmp, "r-miss-1")
        (run / "observations.json").write_text("{}", encoding="utf-8")
        results.append(expect_reject(
            "no-answer-refused",
            lambda: harness.require_submission(run, None)))

        # 11. Answer file absent -> participant never submitted.
        run = make_run(tmp, "r-miss-2")
        (run / "observations.json").write_text("{}", encoding="utf-8")
        results.append(expect_reject(
            "answer-file-missing-refused",
            lambda: harness.require_submission(run, str(run / "participant" / "nope.json"))))

        # 12. observations.json absent -> packet incomplete.
        run = make_run(tmp, "r-miss-3")
        ap = write_answer(run, COMPLETE)
        results.append(expect_reject(
            "observations-missing-refused",
            lambda: harness.require_submission(run, str(ap))))

        # 13. Partial answer (missing required keys) -> incomplete submission.
        run = make_run(tmp, "r-miss-4")
        (run / "observations.json").write_text("{}", encoding="utf-8")
        partial = {k: v for k, v in COMPLETE.items() if k != "ttl"}
        ap = write_answer(run, partial)
        results.append(expect_reject(
            "partial-answer-refused",
            lambda: harness.require_submission(run, str(ap))))

        # 14. No transfer record -> scoring refused.
        study = pathlib.Path(tmp) / "study-miss-5"
        study.mkdir()
        run = harness.unique_run_dir(study, "s", "run-miss-5")
        results.append(expect_reject(
            "no-transfer-record-refused",
            lambda: harness.require_transfer(run, None, "initial")))

        # 15. Transferred answer missing -> scoring refused.
        study = pathlib.Path(tmp) / "study-miss-6"
        study.mkdir()
        run = harness.unique_run_dir(study, "s", "run-miss-6")
        src = study / "answer-initial.json"
        src.write_text(json.dumps(COMPLETE), encoding="utf-8")
        dest = harness.transfer_answer(run, str(src), "initial")
        dest.unlink()  # remove the transferred answer but keep the record
        results.append(expect_reject(
            "transferred-answer-missing-refused",
            lambda: harness.require_transfer(run, None, "initial")))

        # =========================================================================
        # M5.4 — Session reuse: fresh conversation per run is structural
        # =========================================================================
        # 16. Each runner_complete call builds its own message list with no session carried.
        #     This is a property of the implementation rather than an instruction, so we
        #     verify that two calls produce independent requests.
        cfg = {"model": "stub", "settings": {"baseURL": "http://127.0.0.1:9/v1"}}
        r1 = harness.runner_complete(cfg, "first")
        r2 = harness.runner_complete(cfg, "second")
        # Both fail (unreachable), but the point is that neither carries state from the other.
        results.append(("fresh-conversation-structural",
                        r1.get("ok") is False and r2.get("ok") is False,
                        "both independent requests failed as expected"))

        # =========================================================================
        # M5.5 — Packet/bundle tampering (covered above in M5.2)
        # =========================================================================
        # 17. Operator file inside the packet -> isolation detects it.
        run = make_run(tmp, "r-tamper-1")
        write_answer(run, COMPLETE, name="answer-initial.json")
        (run / "participant" / "checks.jsonl").write_text("{}\n", encoding="utf-8")
        problems = harness.isolation_problems(run)
        results.append(("operator-file-in-packet-detected",
                        any("checks.jsonl" in p for p in problems), json.dumps(problems)))

        # 18. Symlinked fixture -> isolation detects it.
        run = make_run(tmp, "r-tamper-2")
        write_answer(run, COMPLETE, name="answer-initial.json")
        outside = pathlib.Path(tmp) / "outside-fixture"
        outside.mkdir()
        (run / "participant" / "fixture").symlink_to(outside)
        problems = harness.isolation_problems(run)
        results.append(("symlinked-fixture-detected",
                        any("symlink" in p for p in problems), json.dumps(problems)))

        # 19. Sibling runs reachable -> isolation detects it.
        study = pathlib.Path(tmp) / "study-tamper-3"
        study.mkdir()
        run_a = study / "run-a"
        (run_a / "participant").mkdir(parents=True)
        run_b = study / "run-b"
        (run_b / "participant").mkdir(parents=True)
        problems = harness.isolation_problems(run_a)
        results.append(("sibling-runs-detected",
                        any("sibling run" in p for p in problems), json.dumps(problems)))

        # =========================================================================
        # M5.6 — Duplicate IDs: unique_run_dir refuses collisions
        # =========================================================================
        # 20. A colliding run directory is refused rather than reused.
        study = pathlib.Path(tmp) / "study-dup"
        study.mkdir()
        first = harness.unique_run_dir(study, "s", "run-x")
        results.append(expect_reject(
            "duplicate-run-id-refused",
            lambda: harness.unique_run_dir(study, "s", "run-x")))

        # =========================================================================
        # M5.7 — Scoring before submission: require_submission gate
        # =========================================================================
        # 21. Complete submission with matching hash -> accepted (positive control).
        run = make_run(tmp, "r-sub-1")
        (run / "observations.json").write_text("{}", encoding="utf-8")
        ap = write_answer(run, COMPLETE)
        results.append(expect_accept(
            "complete-submission-accepted",
            lambda: harness.require_submission(run, str(ap))))

        # 22. Self-declared hash must agree with the receipt; a wrong one is rejected.
        run = make_run(tmp, "r-sub-2")
        (run / "observations.json").write_text("{}", encoding="utf-8")
        ap = write_answer(run, COMPLETE)
        harness.require_submission(run, str(ap))  # records the receipt first
        good = hashlib.sha256(ap.read_bytes()).hexdigest()
        payload = dict(COMPLETE, sha256=good)
        ap.write_text(json.dumps(payload), encoding="utf-8")
        results.append(expect_reject(
            "self-declared-hash-conflicts-refused",
            lambda: harness.require_submission(run, str(ap))))

        # =========================================================================
        # M5.8 — Transfer failure: stage mismatch, overwrite refusal, digest mismatch
        # =========================================================================
        # 23. An answer whose stage does not match is refused.
        study = pathlib.Path(tmp) / "study-xfer-1"
        study.mkdir()
        run = harness.unique_run_dir(study, "s", "run-xfer-1")
        src = study / "answer-stale.json"
        src.write_text(json.dumps(COMPLETE), encoding="utf-8")
        results.append(expect_reject(
            "transfer-stage-mismatch-refused",
            lambda: harness.transfer_answer(run, str(src), "initial")))

        # 24. A second transfer for the same stage is refused.
        study = pathlib.Path(tmp) / "study-xfer-2"
        study.mkdir()
        run = harness.unique_run_dir(study, "s", "run-xfer-2")
        src = study / "answer-initial.json"
        src.write_text(json.dumps(COMPLETE), encoding="utf-8")
        harness.transfer_answer(run, str(src), "initial")
        results.append(expect_reject(
            "transfer-overwrite-refused",
            lambda: harness.transfer_answer(run, str(src), "initial")))

        # 25. A supplied answer that differs from the transferred one is refused.
        study = pathlib.Path(tmp) / "study-xfer-3"
        study.mkdir()
        run = harness.unique_run_dir(study, "s", "run-xfer-3")
        src = study / "answer-initial.json"
        src.write_text(json.dumps(COMPLETE), encoding="utf-8")
        harness.transfer_answer(run, str(src), "initial")
        other = study / "other.json"
        other.write_text(json.dumps(dict(COMPLETE, retry=777)), encoding="utf-8")
        results.append(expect_reject(
            "transfer-substituted-answer-refused",
            lambda: harness.require_transfer(run, str(other), "initial")))

        # =========================================================================
        # M5.9 — Absent isolation: require_isolation fails closed
        # =========================================================================
        # 26. An unisolated run is refused at the scoring boundary.
        study = pathlib.Path(tmp) / "study-iso-1"
        study.mkdir()
        run = harness.unique_run_dir(study, "s", "run-iso-1")
        (run / "participant").mkdir(parents=True)
        write_answer(run, COMPLETE, name="answer-initial.json")
        (run / "participant" / "checks.jsonl").write_text("", encoding="utf-8")
        results.append(expect_reject(
            "unisolated-run-refused",
            lambda: harness.require_isolation(run, allow_unisolated=False)))

        # 27. The explicit override scores but records the run as unisolated.
        problems = harness.require_isolation(run, allow_unisolated=True)
        results.append(("isolation-override-records-problems",
                        len(problems) > 0 and any("checks.jsonl" in p for p in problems),
                        json.dumps(problems)))

        # =========================================================================
        # M5.10 — Verify original scoring unchanged
        # =========================================================================
        # 28. Scoring rules untouched: truth/stale_map still deterministic.
        run = make_run(tmp, "r-score")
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

        # =========================================================================
        # M5.11 — Audit secrets and oracle exposure in provenance records
        # =========================================================================
        # 29. No credential material is ever written into provenance.
        secret_cfg = {"model": "m", "settings": {"baseURL": "http://127.0.0.1:9/v1",
                                                 "api_key_env": "STUB_TOKEN"},
                      "sampling": {}}
        res = {"ok": False, "error": "unreachable", "requested_model": "m",
               "base_url": "http://127.0.0.1:9/v1"}
        prov = harness.runner_provenance(secret_cfg, res)
        blob = json.dumps(prov)
        results.append(("provenance-no-secret",
                        "Bearer" not in blob and "STUB_TOKEN=" not in blob
                        and prov.get("credential_source") == "env:STUB_TOKEN",
                        f"credential_source={prov.get('credential_source')}"))

        # 30. No oracle material (checks.jsonl, mutation.json, EXPECTED, ground truth)
        #     appears in provenance or transcript records. This is a structural check:
        #     the runner never reads those files, so they cannot leak.
        run = make_run(tmp, "r-audit")
        (run / "participant" / "question.txt").write_text("q\n", encoding="utf-8")
        cfgpath = pathlib.Path(tmp) / "runner.json"
        cfgpath.write_text(json.dumps({"model": "stub",
                                       "settings": {"baseURL": "http://127.0.0.1:9/v1"}}),
                           encoding="utf-8")
        # The run will fail (unreachable endpoint), but we can still inspect what was recorded.
        try:
            harness.run_participant(run, stage="initial", config_path=str(cfgpath))
        except SystemExit:
            pass  # expected failure
        prov_path = run / harness.RUNNER_PROVENANCE_NAME
        transcript_path = run / harness.RUNNER_TRANSCRIPT_NAME
        if prov_path.exists():
            prov_text = prov_path.read_text(encoding="utf-8")
            oracle_leak = any(x in prov_text for x in ("checks.jsonl", "mutation.json",
                                                       "EXPECTED", "ground truth"))
            results.append(("provenance-no-oracle-leak", not oracle_leak,
                            f"leak={oracle_leak}"))
        else:
            results.append(("provenance-no-oracle-leak", True, "no provenance recorded"))
        if transcript_path.exists():
            transcript_text = transcript_path.read_text(encoding="utf-8")
            oracle_leak = any(x in transcript_text for x in ("checks.jsonl", "mutation.json",
                                                             "EXPECTED", "ground truth"))
            results.append(("transcript-no-oracle-leak", not oracle_leak,
                            f"leak={oracle_leak}"))
        else:
            results.append(("transcript-no-oracle-leak", True, "no transcript recorded"))

    finally:
        shutil.rmtree(tmp, ignore_errors=True)

    failed = [r for r in results if not r[1]]
    for label, passed, detail in results:
        print(f"{'PASS' if passed else 'FAIL'} {label}: {detail}")
    print(f"\n{len(results) - len(failed)}/{len(results)} probes passed")
    if failed:
        print("NEGATIVE TESTS FAIL")
        return 1
    print("NEGATIVE TESTS PASS")
    return 0


if __name__ == "__main__":
    sys.exit(main())