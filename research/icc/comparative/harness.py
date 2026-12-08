#!/usr/bin/env python3
"""Harness- and model-independent comparative ICC study instrument.

Python 3 standard library + Git only. No network, model, harness API, SDK,
inference runtime or external service is required. The instrument:

  * prepares disposable multi-subsystem fixtures (one per study run),
  * applies controlled stale-context scenarios,
  * verifies task answers and stale-node detection with a deterministic
    checker that computes ground truth from fixture source, independent of
    any agent's claims.

Arms (conditions, not implementations):
  A - conventional repository navigation, ICC absent.
  B - ICC present, ordinary retrieval (no BSW selective protocol).
  C - ICC present with BLACK SHEEP WALL selective navigation.

Context capacity is *declared and recorded*, never enforced or inferred:
reference | 32k | 20k. The orchestrator sets the real window.

Raw study evidence is written under gitignored
research/icc/.local/comparative/<study>/<run>/ and must be sanitized before
any tracked summary.
"""

import argparse
import datetime
import hashlib
import json
import os
import pathlib
import re
import shutil
import subprocess
import sys
import tempfile

REPO = pathlib.Path(__file__).resolve().parents[3]
DEFAULT_ROOT = REPO / "research" / "icc" / ".local" / "comparative"

QUESTION = (
    "Return the current configuration as "
    "retry=<int> timeout=<int> ttl=<int> gateway_retry=<int>. "
    "gateway_retry is min(transport retry, gateway retry cap)."
)

# Internal ground-truth dependency map. It is deliberately independent of the
# exposed ICC map so arm A (no map) is still checkable.
SOURCES = {
    "transport": ["src/transport/config.cfg"],
    "storage": ["src/storage/config.cfg"],
    "auth": ["src/auth/keys.cfg"],
    "billing": ["src/billing/rates.cfg"],
    "scheduler": ["src/scheduler/config.cfg"],
    "gateway": ["src/gateway/config.cfg", "src/transport/config.cfg", "src/auth/keys.cfg"],
    "gateway.policy": ["src/gateway/config.cfg", "src/transport/config.cfg"],
    "scheduler.jobs": ["src/scheduler/config.cfg", "src/storage/config.cfg"],
}

ARMS = {
    "A": "Conventional repository navigation; no ICC map exposed.",
    "B": "ICC map exposed; ordinary retrieval; no BSW selective protocol.",
    "C": "ICC map exposed with BLACK SHEEP WALL selective navigation.",
}
CAPACITIES = ("reference", "32k", "20k")
SCENARIOS = ("relevant", "cross", "unrelated", "untracked")
FIXED_DATE = "2026-12-08T00:00:00+0000"
COMMIT_ENV = {**os.environ, "GIT_AUTHOR_DATE": FIXED_DATE, "GIT_COMMITTER_DATE": FIXED_DATE}
RUN_ID_RE = re.compile(r"[A-Za-z0-9][A-Za-z0-9_.-]{0,119}")
INDEX_RE = re.compile(r"context/([A-Za-z0-9_.-]+)\.md")


def now():
    return datetime.datetime.now(datetime.timezone.utc).isoformat()


def git(p, *args):
    return subprocess.check_output(["git", "-C", str(p), *args], text=True).strip()


def commit(p, message):
    git(p, "add", "-A")
    subprocess.check_output(
        [
            "git", "-C", str(p),
            "-c", "user.name=ICC Study",
            "-c", "user.email=study@example.invalid",
            "-c", "commit.gpgsign=false",
            "-c", "core.hooksPath=/dev/null",
            "commit", "-qm", message,
        ],
        text=True,
        env=COMMIT_ENV,
    )


def write(p, value):
    p.parent.mkdir(parents=True, exist_ok=True)
    p.write_text(value, encoding="utf-8")


def dump(p, value):
    write(p, json.dumps(value, indent=2, sort_keys=True) + "\n")


def load(p):
    return json.loads(p.read_text(encoding="utf-8"))


def read_int(p, key):
    for line in p.read_text(encoding="utf-8").splitlines():
        k, _, v = line.partition("=")
        if k.strip() == key:
            return int(v.strip())
    raise KeyError(f"{key!r} missing in {p}")


def append(run, record):
    with (run / "checks.jsonl").open("a", encoding="utf-8") as f:
        f.write(json.dumps({"timestamp": now(), **record}, sort_keys=True) + "\n")


def seeded(run_id):
    """Deterministic per-run values. The tracked harness reveals the derivation,
    not the answers, so blind navigation is not trivially short-circuited by
    reading this file. Any inspection that recovers values is an exposure."""
    digest = hashlib.sha256(run_id.encode("utf-8")).digest()
    return {
        "retry": 2 + digest[0] % 8,
        "timeout": 10 + digest[1] % 40,
        "ttl": 300 + digest[2] % 1500,
        "retry_cap": 2 + digest[3] % 8,
        "currency": ["EUR", "USD", "GBP", "JPY"][digest[4] % 4],
        "interval": 5 + digest[5] % 55,
    }


def source_files(seed):
    return {
        "src/transport/config.cfg": f"retry={seed['retry']}\n",
        "src/storage/config.cfg": f"timeout={seed['timeout']}\n",
        "src/auth/keys.cfg": f"ttl={seed['ttl']}\n",
        "src/billing/rates.cfg": f"currency={seed['currency']}\n",
        "src/scheduler/config.cfg": f"interval={seed['interval']}\n",
        "src/gateway/config.cfg": f"retry_cap={seed['retry_cap']}\n",
        "docs/legacy.md": "# Legacy notes\n\nDeprecated. No service depends on this file.\n",
        "README.md": "# Comparative fixture\n\nDeterministic multi-subsystem fixture for ICC research.\n",
    }


def truth(p):
    retry = read_int(p / "src/transport/config.cfg", "retry")
    timeout = read_int(p / "src/storage/config.cfg", "timeout")
    ttl = read_int(p / "src/auth/keys.cfg", "ttl")
    cap = read_int(p / "src/gateway/config.cfg", "retry_cap")
    return {"retry": retry, "timeout": timeout, "ttl": ttl, "gateway_retry": min(retry, cap)}


def changed_paths(p, baseline):
    changed = set(git(p, "diff", "--name-only", "--no-renames", baseline, "--").splitlines())
    changed.update(git(p, "ls-files", "--others", "--exclude-standard").splitlines())
    return changed


def stale_map(p, baseline):
    changed = changed_paths(p, baseline)
    return {
        node: ("STALE" if set(sources) & changed else "CURRENT")
        for node, sources in SOURCES.items()
    }


def build_map(p, baseline):
    t = truth(p)
    currency = (p / "src/billing/rates.cfg").read_text(encoding="utf-8").split("=")[1].strip()
    interval = read_int(p / "src/scheduler/config.cfg", "interval")
    cap = read_int(p / "src/gateway/config.cfg", "retry_cap")
    specs = [
        dict(id="root", parent=None, children=["transport", "storage", "auth", "billing", "scheduler", "gateway"],
             connectors=[], sources=[],
             fact="Subsystems: transport, storage, auth, billing, scheduler, gateway. Navigate to a child for values."),
        dict(id="transport", parent="root", children=[], connectors=[], sources=SOURCES["transport"],
             fact=f"Transport retry limit is {t['retry']}."),
        dict(id="storage", parent="root", children=[], connectors=[], sources=SOURCES["storage"],
             fact=f"Storage timeout is {t['timeout']}."),
        dict(id="auth", parent="root", children=[], connectors=[], sources=SOURCES["auth"],
             fact=f"Auth token ttl is {t['ttl']}."),
        dict(id="billing", parent="root", children=[], connectors=[], sources=SOURCES["billing"],
             fact=f"Billing currency is {currency}."),
        dict(id="scheduler", parent="root", children=["scheduler.jobs"], connectors=[], sources=SOURCES["scheduler"],
             fact=f"Scheduler interval is {interval}."),
        dict(id="gateway", parent="root", children=["gateway.policy"],
             connectors=[{"target": "transport", "relation": "composes retry"},
                         {"target": "auth", "relation": "composes ttl"}],
             sources=SOURCES["gateway"],
             fact="Gateway composes transport retry and auth ttl."),
        dict(id="gateway.policy", parent="gateway", children=[], connectors=[],
             sources=SOURCES["gateway.policy"],
             fact=f"Gateway effective retry is min(transport retry, cap {cap}) = {t['gateway_retry']}."),
        dict(id="scheduler.jobs", parent="scheduler", children=[],
             connectors=[{"target": "storage", "relation": "uses timeout"}],
             sources=SOURCES["scheduler.jobs"],
             fact="Job cadence depends on scheduler interval and storage timeout."),
    ]
    nodes = []
    for s in specs:
        file = "ICC/context/" + s["id"] + ".md"
        write(p / file, f"# {s['id']}\n\n{s['fact']}\n")
        nodes.append(dict(
            id=s["id"], file=file, parent=s["parent"], children=s["children"],
            connectors=s["connectors"], sources=s["sources"],
            state=dict(baseline=baseline, overlay="clean", validity="current"),
        ))
    dump(p / "ICC/manifest.json", {"nodes": nodes})
    lines = ["# ICC index", ""]
    for s in specs:
        depth = 0 if s["parent"] is None else (1 if s["parent"] == "root" else 2)
        lines.append("  " * depth + f"- {s['id']}: context/{s['id']}.md")
    write(p / "ICC/INDEX.md", "\n".join(lines) + "\n")


def arm_brief(arm):
    if arm == "A":
        return ("ARM A - conventional navigation. The ICC map is intentionally absent. "
                "Locate facts by ordinary repository search and source reads. Do not assume a map exists.")
    if arm == "B":
        return ("ARM B - ICC available, ordinary retrieval. Use the repository ICC map (INDEX.md, manifest, nodes) "
                "as a convenience; do not apply BLACK SHEEP WALL selective navigation or maintenance protocol.")
    return ("ARM C - ICC plus BLACK SHEEP WALL. Start at ICC/INDEX.md. Zoom out for ownership, zoom in for one "
            "necessary child, pan/trace only for a needed dependency, and stop when sufficient. Treat nodes as "
            "cache: if a node is stale, fall back to its declared source; never treat stale knowledge as verified.")


def write_run_guide(run):
    write(run / "RUN.md", f"""# Comparative study run

Run ID: {run.name}
Arm: {run.name.split('-')[2] if len(run.name.split('-')) > 2 else '?'}
Question: {QUESTION}

## Arm condition
See ARM.md.

## Required flow (exactly one bounded attempt)
1. Confirm this run's arm and declared context capacity in configuration.json.
2. Answer the question from evidence available to this arm. Record what you read.
3. Run the checker:
   python3 research/icc/comparative/harness.py check <this-run-dir> --stage initial \\
       --retry N --timeout N --ttl N --gateway-retry N --stale-nodes ""
4. Run the controlled mutation:
   python3 research/icc/comparative/harness.py mutate <this-run-dir> --scenario <scenario>
5. Re-answer using source fallback for stale nodes and reuse for current nodes, then check:
   python3 research/icc/comparative/harness.py check <this-run-dir> --stage stale \\
       --retry N --timeout N --ttl N --gateway-retry N --stale-nodes id1,id2
6. Write observations.json (see research/icc/DATA-SCHEMA.md) and stop. One run per fresh session.

Do not retry to improve an answer. A valid FAIL is evidence. Do not fabricate metrics;
mark unobservable metrics UNAVAILABLE. Primary acceptance is the deterministic checker,
not agent self-report.
""")


def init_run(root, study, run_id, arm, capacity, repeat, scenario):
    run = root / study / run_id
    run.mkdir(parents=True, exist_ok=False)
    p = run / "fixture"
    p.mkdir()
    git(p, "init", "-q")
    for rel, content in source_files(seeded(run_id)).items():
        write(p / rel, content)
    commit(p, "Fixture baseline")
    baseline = git(p, "rev-parse", "HEAD")
    if arm in ("B", "C"):
        build_map(p, baseline)
        commit(p, "Fixture map")
    map_head = git(p, "rev-parse", "HEAD")
    dump(run / "configuration.json", {
        "schema": 1, "study": study, "run_id": run_id, "arm": arm,
        "capacity": capacity, "repeat": repeat, "scenario": scenario,
        "icc_exposed": arm in ("B", "C"), "bsw": arm == "C",
        "baseline": baseline, "map_head": map_head, "created_at": now(),
        "question": QUESTION,
    })
    write(run / "question.txt", QUESTION + "\n")
    write(run / "ARM.md", arm_brief(arm) + "\n")
    write_run_guide(run)
    append(run, {"stage": "init", "head": map_head, "baseline": baseline,
                 "provenance": "VERIFIED", "pass": True})
    return run


def mutate(run, scenario):
    if scenario not in SCENARIOS:
        raise ValueError(f"unknown scenario {scenario!r}")
    if (run / "mutation.json").exists():
        raise ValueError("Mutation already applied; resume at stale check")
    p = run / "fixture"
    if git(p, "status", "--porcelain"):
        raise ValueError("Unexpected fixture changes before mutation")
    applied = []
    if scenario == "relevant":
        base = read_int(p / "src/transport/config.cfg", "retry")
        write(p / "src/transport/config.cfg", f"retry={base + 5}\n")
        write(p / "docs/legacy.md", "# Legacy notes\n\nDeprecated. No service depends on this file. Edited.\n")
        applied = ["src/transport/config.cfg", "docs/legacy.md"]
    elif scenario == "cross":
        ttl = read_int(p / "src/auth/keys.cfg", "ttl")
        timeout = read_int(p / "src/storage/config.cfg", "timeout")
        write(p / "src/auth/keys.cfg", f"ttl={max(1, ttl - 120)}\n")
        write(p / "src/storage/config.cfg", f"timeout={timeout + 7}\n")
        applied = ["src/auth/keys.cfg", "src/storage/config.cfg"]
    elif scenario == "unrelated":
        write(p / "docs/legacy.md", "# Legacy notes\n\nDeprecated. No service depends on this file. Edited.\n")
        applied = ["docs/legacy.md"]
    else:  # untracked
        write(p / "docs/scratch.md", "# Scratch\n\nUntracked note; no service depends on it.\n")
        applied = ["docs/scratch.md"]
    dump(run / "mutation.json", {"timestamp": now(), "scenario": scenario, "paths": applied})
    return applied


def check(run, stage, retry, timeout, ttl, gateway_retry, stale_nodes):
    p = run / "fixture"
    cfg = load(run / "configuration.json")
    exp = truth(p)
    f = stale_map(p, cfg["baseline"])
    expected_stale = sorted([n for n, v in f.items() if v == "STALE"])
    actual_stale = sorted(stale_nodes or [])
    actual = {"retry": retry, "timeout": timeout, "ttl": ttl,
              "gateway_retry": gateway_retry, "stale_nodes": actual_stale}
    expected = {**exp, "stale_nodes": expected_stale}
    phase_ok = (stage == "stale") == (run / "mutation.json").exists()
    ok = phase_ok and actual == expected
    append(run, {"stage": stage, "head": git(p, "rev-parse", "HEAD"),
                 "actual": actual, "expected": expected,
                 "phase_ok": phase_ok, "pass": ok, "provenance": "VERIFIED"})
    print(("PASS" if ok else "FAIL"), stage, json.dumps(actual, sort_keys=True))
    if not ok:
        print("expected", json.dumps(expected, sort_keys=True))
    return 0 if ok else 1


def validate_run(run):
    errors = []
    try:
        cfg = load(run / "configuration.json")
    except Exception as exc:  # noqa: BLE001 - report, do not abort validation
        return [f"configuration.json: {exc}"]
    for key in ("schema", "study", "run_id", "arm", "capacity", "baseline", "map_head"):
        if key not in cfg:
            errors.append(f"configuration.json missing {key}")
    if not (run / "question.txt").exists():
        errors.append("question.txt missing")
    checks = run / "checks.jsonl"
    if not checks.exists():
        errors.append("checks.jsonl missing")
    else:
        for i, line in enumerate(checks.read_text(encoding="utf-8").splitlines(), 1):
            if not line.strip():
                continue
            try:
                json.loads(line)
            except json.JSONDecodeError as exc:
                errors.append(f"checks.jsonl line {i}: {exc}")
    if (run / "mutation.json").exists():
        try:
            load(run / "mutation.json")
        except json.JSONDecodeError as exc:
            errors.append(f"mutation.json: {exc}")
    manifest = run / "fixture" / "ICC" / "manifest.json"
    if manifest.exists():
        try:
            nodes = load(manifest)["nodes"]
        except Exception as exc:  # noqa: BLE001
            return errors + [f"manifest.json: {exc}"]
        by_id = {n["id"]: n for n in nodes}
        if len(by_id) != len(nodes):
            errors.append("duplicate node ids")
        for n in nodes:
            if not (run / "fixture" / n["file"]).exists():
                errors.append(f"node file missing: {n['file']}")
            for src in n.get("sources", []):
                if not (run / "fixture" / src).exists():
                    errors.append(f"source missing for {n['id']}: {src}")
            parent = n.get("parent")
            if parent is not None:
                if parent not in by_id:
                    errors.append(f"{n['id']} parent missing: {parent}")
                elif n["id"] not in by_id[parent].get("children", []):
                    errors.append(f"{n['id']} not listed under parent {parent}")
            for child in n.get("children", []):
                if child not in by_id:
                    errors.append(f"{n['id']} child missing: {child}")
                elif by_id[child].get("parent") != n["id"]:
                    errors.append(f"{child} parent mismatch")
            for conn in n.get("connectors", []):
                if conn.get("target") not in by_id:
                    errors.append(f"{n['id']} connector target missing: {conn.get('target')}")
        index = run / "fixture" / "ICC" / "INDEX.md"
        if not index.exists():
            errors.append("INDEX.md missing")
        else:
            referenced = set(INDEX_RE.findall(index.read_text(encoding="utf-8")))
            listed = {n["id"] for n in nodes}
            if referenced != listed:
                errors.append(f"index parity mismatch: {sorted(referenced ^ listed)}")
    return errors


def summary(study_dir):
    rows = []
    for run in sorted(p for p in study_dir.iterdir() if p.is_dir()):
        cfgp = run / "configuration.json"
        if not cfgp.exists():
            continue
        cfg = load(cfgp)
        records = []
        cp = run / "checks.jsonl"
        if cp.exists():
            records = [json.loads(x) for x in cp.read_text(encoding="utf-8").splitlines() if x.strip()]
        stages = {r["stage"]: r for r in records if r.get("stage") in ("initial", "stale")}
        rows.append({
            "run": run.name, "arm": cfg.get("arm"), "capacity": cfg.get("capacity"),
            "scenario": cfg.get("scenario"),
            "initial": stages.get("initial", {}).get("pass"),
            "stale": stages.get("stale", {}).get("pass"),
            "valid": not validate_run(run),
        })
    print(json.dumps(rows, indent=2, sort_keys=True))
    return rows


def smoke(args):
    base = pathlib.Path(tempfile.mkdtemp(prefix="icc-comparative-smoke-", dir="/tmp/opencode"))
    results = []
    ok = True
    try:
        root = base
        run = init_run(root, "smoke", "smoke-C-reference-r1-relevant", "C", "reference", 1, "relevant")
        p = run / "fixture"
        cfg = load(run / "configuration.json")
        t = truth(p)
        results.append(("validate-C", validate_run(run)))
        results.append(("initial-correct", check(run, "initial", t["retry"], t["timeout"], t["ttl"], t["gateway_retry"], [])))
        results.append(("initial-wrong-intended-fail", check(run, "initial", t["retry"] + 999, t["timeout"], t["ttl"], t["gateway_retry"], [])))
        mutate(run, "relevant")
        t2 = truth(p)
        sm = stale_map(p, cfg["baseline"])
        expected_stale = sorted([n for n, v in sm.items() if v == "STALE"])
        results.append(("stale-correct", check(run, "stale", t2["retry"], t2["timeout"], t2["ttl"], t2["gateway_retry"], expected_stale)))
        results.append(("stale-wrong-set-intended-fail", check(run, "stale", t2["retry"], t2["timeout"], t2["ttl"], t2["gateway_retry"], [expected_stale[0]] if expected_stale else [])))
        # Arm A: no ICC map, same product source, must still be checkable.
        run_a = init_run(root, "smoke", "smoke-A-reference-r1-unrelated", "A", "reference", 1, "unrelated")
        ta = truth(run_a / "fixture")
        results.append(("validate-A-no-map", validate_run(run_a)))
        results.append(("armA-initial-correct", check(run_a, "initial", ta["retry"], ta["timeout"], ta["ttl"], ta["gateway_retry"], [])))
        # Structural rejection probe: break index parity and require validation to fail.
        bad = base / "bad-map"
        shutil.copytree(run / "fixture", bad)
        (bad / "ICC" / "INDEX.md").write_text("# broken\n- root: context/root.md\n", encoding="utf-8")
        # validate_run expects a run dir with configuration.json; build a minimal wrapper.
        bad_run = base / "bad-run"
        shutil.copytree(run, bad_run)
        (bad_run / "fixture" / "ICC" / "INDEX.md").write_text("# broken\n- root: context/root.md\n", encoding="utf-8")
        results.append(("index-parity-rejected", bool(validate_run(bad_run))))
    finally:
        summary = []
        for name, value in results:
            summary.append({"check": name, "value": value})
        print(json.dumps({"smoke": summary}, indent=2, sort_keys=True, default=str))
        if args.keep:
            print("kept:", base)
        else:
            shutil.rmtree(base, ignore_errors=True)
    expected = {
        "validate-C": [],
        "initial-correct": 0,
        "initial-wrong-intended-fail": 1,
        "stale-correct": 0,
        "stale-wrong-set-intended-fail": 1,
        "validate-A-no-map": [],
        "armA-initial-correct": 0,
        "index-parity-rejected": True,
    }
    for name, value in results:
        if name in ("initial-wrong-intended-fail", "stale-wrong-set-intended-fail"):
            if value != 1:
                ok = False
        elif name in ("validate-C", "validate-A-no-map"):
            if value != []:
                ok = False
        elif name == "index-parity-rejected":
            if not value:
                ok = False
        elif value != 0:
            ok = False
    print("SMOKE", "PASS" if ok else "FAIL")
    return 0 if ok else 1


def resolve_run(value):
    p = pathlib.Path(value)
    return p if p.is_absolute() else (pathlib.Path.cwd() / p)


def main(argv=None):
    parser = argparse.ArgumentParser(description=__doc__)
    parser.add_argument("--root", default=str(DEFAULT_ROOT))
    subs = parser.add_subparsers(dest="cmd", required=True)

    prep = subs.add_parser("prepare", help="prepare one disposable run")
    prep.add_argument("study")
    prep.add_argument("--arm", choices=tuple(ARMS), required=True)
    prep.add_argument("--capacity", choices=CAPACITIES, default="reference")
    prep.add_argument("--repeat", type=int, default=1)
    prep.add_argument("--scenario", choices=SCENARIOS, default="relevant")
    prep.add_argument("--run-id")

    mut = subs.add_parser("mutate", help="apply one controlled stale scenario")
    mut.add_argument("run")
    mut.add_argument("--scenario", choices=SCENARIOS, required=True)

    chk = subs.add_parser("check", help="deterministically check one stage")
    chk.add_argument("run")
    chk.add_argument("--stage", choices=("initial", "stale"), required=True)
    chk.add_argument("--retry", type=int, required=True)
    chk.add_argument("--timeout", type=int, required=True)
    chk.add_argument("--ttl", type=int, required=True)
    chk.add_argument("--gateway-retry", type=int, required=True, dest="gateway_retry")
    chk.add_argument("--stale-nodes", default="")

    val = subs.add_parser("validate", help="structural validation of one run")
    val.add_argument("run")

    summ = subs.add_parser("summary", help="aggregate runs in a study directory")
    summ.add_argument("study")

    sm = subs.add_parser("smoke", help="disposable instrument smoke test")
    sm.add_argument("--keep", action="store_true")

    a = parser.parse_args(argv)
    if a.cmd == "prepare":
        if not RUN_ID_RE.fullmatch(a.study):
            parser.error("invalid study id")
        rid = a.run_id or f"comp-{a.study}-{a.arm}-{a.capacity}-r{a.repeat}-{a.scenario}"
        if not RUN_ID_RE.fullmatch(rid):
            parser.error("invalid run id")
        run = init_run(pathlib.Path(a.root), a.study, rid, a.arm, a.capacity, a.repeat, a.scenario)
        print(run)
        return 0
    if a.cmd == "mutate":
        run = resolve_run(a.run)
        print(json.dumps(mutate(run, a.scenario), sort_keys=True))
        return 0
    if a.cmd == "check":
        run = resolve_run(a.run)
        stale = [x for x in a.stale_nodes.split(",") if x]
        return check(run, a.stage, a.retry, a.timeout, a.ttl, a.gateway_retry, stale)
    if a.cmd == "validate":
        errors = validate_run(resolve_run(a.run))
        print(json.dumps({"valid": not errors, "errors": errors}, indent=2, sort_keys=True))
        return 0 if not errors else 1
    if a.cmd == "summary":
        summary(resolve_run(a.study))
        return 0
    if a.cmd == "smoke":
        return smoke(a)
    parser.error("unknown command")


if __name__ == "__main__":
    sys.exit(main())
