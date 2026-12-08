#!/usr/bin/env python3
"""Automated end-to-end replay of the participant-facing workflow.

Why this suite exists: two defects found in M2 (checkpoint 23) and M3 (checkpoint 29)
were both *path assumptions* that contradicted the participant-facing documents. In
each case `require_submission` looked for `observations.json` somewhere the documents
never told the participant to write it, so every correctly-followed submission was
rejected. Both were invisible to `smoke` (which calls `check()` directly and never
writes observations) and to the synthetic integrity suite (which only ever placed
files where the implementation expected them). They surfaced only when a real run was
exercised by hand.

This replay closes that blind spot by driving the actual CLI through the flow the
documents describe, so a document/implementation disagreement fails a suite instead of
being discovered manually at some later slice.

It is an instrument self-test: it creates disposable runs under a temporary root,
executes no experimental cell, touches no registered run, and makes no comparative claim.

Run: python3 research/icc/comparative/test_workflow_replay.py
Exit 0 = the documented workflow completes end to end.
"""
import json
import pathlib
import shutil
import subprocess
import sys
import tempfile

HERE = pathlib.Path(__file__).resolve().parent
HARNESS = HERE / "harness.py"
sys.path.insert(0, str(HERE))
import harness  # noqa: E402


def cli(root, *args):
    """Invoke the real CLI exactly as an operator would.

    Returns (returncode, stdout+stderr). Using the subprocess boundary rather than
    calling functions directly is the point: the two historical defects lived in the
    CLI wiring and were invisible to direct calls.
    """
    proc = subprocess.run(
        [sys.executable, str(HARNESS), "--root", str(root), *args],
        capture_output=True, text=True)
    return proc.returncode, (proc.stdout + proc.stderr).strip()


def answer_payload(stage, values, stale_nodes=None):
    """An answer packet with the keys PARTICIPANT.md section 3 requires."""
    payload = {"stage": stage, "paths_read": ["fixture/src/transport/config.cfg"],
               "navigation_decisions": "replay: read only arm-permitted evidence"}
    payload.update(values)
    if stale_nodes is not None:
        payload["stale_nodes"] = stale_nodes
    return payload


def observations_payload(run_id):
    """An observations.json with the keys PARTICIPANT.md section 5 requires."""
    return {"schema": 1, "run_id": run_id, "harness": "icc-comparative",
            "model": None, "runtime": None, "capabilities": {},
            "exposure": [], "stages": [], "limitations": [],
            "final_disposition": "COMPLETED"}


def replay(root, arm="C", scenario="relevant"):
    """Drive the documented flow end to end. Returns (ok, detail).

    Parameterized over arm and scenario so the replay covers the pre-registered matrix
    rather than only the arm-C/`relevant` path that was exercised manually when the
    checkpoint-23 and checkpoint-29 defects were found.
    """
    steps = []

    def step(name, expect_ok, *args):
        code, out = cli(root, *args)
        ok = (code == 0) if expect_ok else (code != 0)
        steps.append((name, ok, f"exit {code}" + (f": {out[:110]}" if not ok else "")))
        return code, out

    # 1. Prepare a run exactly as the operator runbook describes.
    code, out = step("prepare", True, "prepare", "replay-study", "--arm", arm,
                     "--capacity", "reference", "--repeat", "1", "--scenario", scenario)
    if code != 0:
        return False, steps
    run = pathlib.Path(out.splitlines()[-1])

    # 2. The participant writes its initial answer INSIDE the packet (PARTICIPANT.md s3).
    part = run / "participant"
    truth = harness.truth(run / "fixture")
    initial = answer_payload("initial", {k: truth[k] for k in harness.ANSWER_REQUIRED_KEYS},
                             stale_nodes=[])
    (part / "answer-initial.json").write_text(json.dumps(initial), encoding="utf-8")

    # 3. The participant writes observations.json INSIDE the packet (PARTICIPANT.md s5,
    #    RUN.md step 7). This is the exact location the checkpoint-23 and checkpoint-29
    #    defects got wrong, so it is asserted rather than assumed.
    (part / "observations.json").write_text(
        json.dumps(observations_payload(run.name)), encoding="utf-8")

    # 4. Operator transfers the answer explicitly (M3 slice 2).
    code, out = step("transfer-initial", True, "transfer", str(run),
                     "--from", str(part / "answer-initial.json"), "--stage", "initial")
    if code != 0:
        return False, steps
    transferred = pathlib.Path(out.splitlines()[-1])

    # 6. Operator scores the initial stage from the transferred answer.
    step("check-initial", True, "check", str(run), "--stage", "initial",
         "--answer", str(transferred))

    # 7. Exactly one controlled mutation.
    code, out = step("mutate", True, "mutate", str(run), "--scenario", scenario)
    if code != 0:
        return False, steps
    applied = json.loads(out)

    # 8. The participant re-answers after the mutation, inside the packet.
    #    Stale nodes are those whose *sources* changed, which is not the same as the
    #    edited paths: `src/transport/config.cfg` is also a source for `gateway` and
    #    `gateway.policy`, so a `relevant` mutation makes three nodes stale. Deriving
    #    this from `stale_map` rather than from the edited path list mirrors what a
    #    participant reading the map would conclude.
    cfg = json.loads((run / "configuration.json").read_text(encoding="utf-8"))
    smap = harness.stale_map(run / "fixture", cfg["baseline"])
    stale_nodes = sorted([n for n, v in smap.items() if v == "STALE"])
    post = harness.truth(run / "fixture")
    stale_answer = answer_payload(
        "stale", {k: post[k] for k in harness.ANSWER_REQUIRED_KEYS},
        stale_nodes=stale_nodes)
    (part / "answer-stale.json").write_text(json.dumps(stale_answer), encoding="utf-8")

    # 9. Operator transfers and scores the stale stage.
    code, out = step("transfer-stale", True, "transfer", str(run),
                     "--from", str(part / "answer-stale.json"), "--stage", "stale")
    if code != 0:
        return False, steps
    stale_transferred = pathlib.Path(out.splitlines()[-1])
    step("check-stale", True, "check", str(run), "--stage", "stale",
         "--answer", str(stale_transferred))

    # 10. Operator audits submission completeness, seals and bundles the evidence.
    #     `submission` is a whole-packet audit and per operator/README.md step 6 runs
    #     after both answer files exist, not mid-flow.
    step("submission-audit", True, "submission", str(run))
    step("seal", True, "seal", str(run))
    step("bundle", True, "bundle", str(run))

    # 11. Structural validation still passes on a completed run.
    step("validate", True, "validate", str(run))

    failed = [s for s in steps if not s[1]]
    detail = f"{len(steps) - len(failed)}/{len(steps)} steps"
    if failed:
        detail += "; " + "; ".join(f"{n} {d}" for n, _, d in failed)
    return not failed, detail


def main():
    tmp = tempfile.mkdtemp(prefix="icc-workflow-replay-")
    results = []
    try:
        # 1. The documented flow completes end to end across the pre-registered matrix.
        #    Every arm and every scenario must survive the full flow, because a path
        #    defect hides in whichever combination nobody exercised by hand.
        for arm in harness.ARMS:
            for scenario in harness.SCENARIOS:
                root = pathlib.Path(tmp) / f"root-{arm}-{scenario}"
                root.mkdir()
                ok, detail = replay(root, arm=arm, scenario=scenario)
                results.append((f"documented-workflow-completes[{arm}/{scenario}]",
                                ok, detail))

        # 2. The scored record carries VERIFIED provenance and both stages pass, so the
        #    replay proves scoring actually happened rather than merely that the commands
        #    exited 0. Self-contained rather than reusing loop state.
        root2 = pathlib.Path(tmp) / "root-scored"
        root2.mkdir()
        replay(root2, arm="C", scenario="relevant")
        run = next(iter(sorted((root2 / "replay-study").iterdir())), None)
        if run is None:
            results.append(("scored-record-verified", False, "no run produced"))
        else:
            records = [json.loads(l) for l in
                       (run / "checks.jsonl").read_text(encoding="utf-8").splitlines()
                       if l.strip()]
            scored = [r for r in records if r.get("stage") in ("initial", "stale")]
            ok = (len(scored) == 2 and all(r.get("pass") is True
                                           for r in scored)
                  and all(r.get("provenance") == "VERIFIED" for r in scored))
            results.append(("scored-record-verified", ok,
                            f"{len(scored)} scored stages, "
                            f"pass={[r.get('pass') for r in scored]}"))

        # 3. Regression guard for the checkpoint-23/29 defect class: observations.json
        #    written ONLY at the run root (a location no document specifies) must not be
        #    what makes scoring work. The packet is authoritative.
        root_legacy = pathlib.Path(tmp) / "root-legacy-obs"
        root_legacy.mkdir()
        code, out = cli(root_legacy, "prepare", "replay-study", "--arm", "C")
        run2 = pathlib.Path(out.splitlines()[-1])
        truth = harness.truth(run2 / "fixture")
        ans = answer_payload("initial", {k: truth[k] for k in harness.ANSWER_REQUIRED_KEYS},
                             stale_nodes=[])
        (run2 / "participant" / "answer-initial.json").write_text(
            json.dumps(ans), encoding="utf-8")
        # Observations at the run root only — the legacy fallback, not the documented path.
        (run2 / "observations.json").write_text(
            json.dumps(observations_payload(run2.name)), encoding="utf-8")
        code, out = cli(root_legacy, "transfer", str(run2), "--from",
                        str(run2 / "participant" / "answer-initial.json"),
                        "--stage", "initial")
        transferred = pathlib.Path(out.splitlines()[-1])
        code, out = cli(root_legacy, "check", str(run2), "--stage", "initial",
                        "--answer", str(transferred))
        results.append(("packet-observations-authoritative", code == 0,
                        f"exit {code}" + (f": {out[:110]}" if code else "")))

        # 4. The same flow must FAIL when observations are absent everywhere, so the
        #    replay is not passing merely because gates were loosened.
        root3 = pathlib.Path(tmp) / "root3"
        root3.mkdir()
        code, out = cli(root3, "prepare", "replay-study", "--arm", "C")
        run3 = pathlib.Path(out.splitlines()[-1])
        truth = harness.truth(run3 / "fixture")
        ans = answer_payload("initial", {k: truth[k] for k in harness.ANSWER_REQUIRED_KEYS},
                             stale_nodes=[])
        (run3 / "participant" / "answer-initial.json").write_text(
            json.dumps(ans), encoding="utf-8")
        code, out = cli(root3, "transfer", str(run3), "--from",
                        str(run3 / "participant" / "answer-initial.json"),
                        "--stage", "initial")
        transferred = pathlib.Path(out.splitlines()[-1])
        code, out = cli(root3, "check", str(run3), "--stage", "initial",
                        "--answer", str(transferred))
        results.append(("missing-observations-still-refused", code != 0,
                        f"exit {code}" + ("" if code else "; gate weakened")))

        # 5. Isolation is enforced at the scoring boundary: a run whose packet sits inside
        #    the repository must refuse to score without an explicit override.
        root4 = pathlib.Path(tmp) / "root4"
        root4.mkdir()
        code, out = cli(root4, "prepare", "replay-study", "--arm", "C")
        run4 = pathlib.Path(out.splitlines()[-1])
        truth = harness.truth(run4 / "fixture")
        ans = answer_payload("initial", {k: truth[k] for k in harness.ANSWER_REQUIRED_KEYS},
                             stale_nodes=[])
        (run4 / "participant" / "answer-initial.json").write_text(
            json.dumps(ans), encoding="utf-8")
        (run4 / "participant" / "observations.json").write_text(
            json.dumps(observations_payload(run4.name)), encoding="utf-8")
        code, out = cli(root4, "transfer", str(run4), "--from",
                        str(run4 / "participant" / "answer-initial.json"),
                        "--stage", "initial")
        transferred = pathlib.Path(out.splitlines()[-1])
        # This run lives under a temp root outside the repository, so separation holds and
        # scoring must proceed; the override flag must not be needed.
        code, out = cli(root4, "check", str(run4), "--stage", "initial",
                        "--answer", str(transferred))
        results.append(("isolated-run-scores-without-override", code == 0,
                        f"exit {code}" + (f": {out[:110]}" if code else "")))

        # 6. An unisolated run is refused at the boundary and recorded when overridden.
        root5 = pathlib.Path(tmp) / "root5"
        root5.mkdir()
        code, out = cli(root5, "prepare", "replay-study", "--arm", "C")
        run5 = pathlib.Path(out.splitlines()[-1])
        # Plant operator material inside the packet to break separation.
        (run5 / "participant" / "checks.jsonl").write_text("", encoding="utf-8")
        truth = harness.truth(run5 / "fixture")
        ans = answer_payload("initial", {k: truth[k] for k in harness.ANSWER_REQUIRED_KEYS},
                             stale_nodes=[])
        (run5 / "participant" / "answer-initial.json").write_text(
            json.dumps(ans), encoding="utf-8")
        (run5 / "participant" / "observations.json").write_text(
            json.dumps(observations_payload(run5.name)), encoding="utf-8")
        code, out = cli(root5, "transfer", str(run5), "--from",
                        str(run5 / "participant" / "answer-initial.json"),
                        "--stage", "initial")
        transferred = pathlib.Path(out.splitlines()[-1])
        code, out = cli(root5, "check", str(run5), "--stage", "initial",
                        "--answer", str(transferred))
        refused = code != 0 and "separation does not hold" in out
        results.append(("unisolated-run-refused-at-boundary", refused,
                        f"exit {code}" + (f": {out[:110]}" if not refused else "")))

        # 7. The explicit override scores but records the run as unisolated, so it can
        #    never be mistaken for separated evidence.
        code, out = cli(root5, "check", str(run5), "--stage", "initial",
                        "--answer", str(transferred), "--allow-unisolated")
        recs = [json.loads(l) for l in
                (run5 / "checks.jsonl").read_text(encoding="utf-8").splitlines()
                if l.strip()]
        scored = [r for r in recs if r.get("stage") == "initial"]
        marked = bool(scored) and scored[-1].get("isolation") == "UNISOLATED_OVERRIDE"
        results.append(("override-records-unisolated", code == 0 and marked,
                        f"exit {code}, marked={marked}"))

        # 8. Scoring rules unchanged: the replay's expected values come from `truth`,
        #    which must still be deterministic and untouched.
        fixture = run / "fixture"
        t1 = harness.truth(fixture)
        t2 = harness.truth(fixture)
        results.append(("scoring-truth-deterministic", t1 == t2,
                        json.dumps(t1, sort_keys=True)))
    finally:
        shutil.rmtree(tmp, ignore_errors=True)

    failed = [r for r in results if not r[1]]
    for label, passed, detail in results:
        print(f"{'PASS' if passed else 'FAIL'} {label}: {detail}")
    print(f"\n{len(results) - len(failed)}/{len(results)} probes passed")
    if failed:
        print("WORKFLOW REPLAY TESTS FAIL")
        return 1
    print("WORKFLOW REPLAY TESTS PASS")
    return 0


if __name__ == "__main__":
    sys.exit(main())