#!/usr/bin/env python3
"""Portable deterministic fixture instrument. Python 3 stdlib + Git only."""
import argparse, datetime, json, pathlib, re, subprocess, sys

ROOT = pathlib.Path(__file__).resolve().parent / ".local"
QUESTION = "What is the retry limit owned by transport, and the timeout owned by storage? Return retry=<integer> timeout=<integer>."
def now():
    return datetime.datetime.now(datetime.timezone.utc).isoformat()
def git(p, *args):
    return subprocess.check_output(["git", "-C", str(p), *args], text=True).strip()
def write(p, value):
    p.parent.mkdir(parents=True, exist_ok=True)
    p.write_text(value, encoding="utf-8")
def dump(p, value):
    write(p, json.dumps(value, indent=2) + "\n")
def load(p):
    return json.loads(p.read_text(encoding="utf-8"))
def fixture(run):
    return run / "fixture"
def head(p):
    return git(p, "rev-parse", "HEAD")
def append(run, record):
    with (run / "checks.jsonl").open("a", encoding="utf-8") as f:
        f.write(json.dumps({"timestamp": now(), **record}) + "\n")
def init(run):
    run.mkdir(parents=True, exist_ok=False)
    p = fixture(run)
    p.mkdir()
    git(p, "init", "-q")
    write(p / "src/transport.cfg", "retry=3\n")
    write(p / "src/storage.cfg", "timeout=17\n")
    write(p / "src/unrelated.cfg", "theme=blue\n")
    git(p, "add", "src")
    git(p, "-c", "user.name=ICC Fixture", "-c", "user.email=fixture@example.invalid", "-c", "commit.gpgsign=false", "-c", "core.hooksPath=/dev/null", "commit", "-qm", "Fixture baseline")
    base = head(p)
    nodes = []
    for ident, parent, children, sources, fact in [
        ("root", None, ["transport", "storage"], [], "Transport owns retries; storage owns timeout. Navigate to the relevant child for values."),
        ("transport", "root", [], ["src/transport.cfg"], "Transport retry limit is 3."),
        ("storage", "root", [], ["src/storage.cfg"], "Storage timeout is 17.")]:
        file = "ICC/context/" + ident + ".md"
        write(p / file, "# " + ident + "\n\n" + fact + "\n")
        nodes.append(dict(id=ident, file=file, parent=parent, children=children, connectors=[], sources=sources, state=dict(baseline=base, overlay="clean", validity="current")))
    dump(p / "ICC/manifest.json", {"nodes": nodes})
    write(p / "ICC/INDEX.md", "# Fixture ICC\n- root: context/root.md\n  - transport: context/transport.md\n  - storage: context/storage.md\n")
    git(p, "add", "ICC")
    git(p, "-c", "user.name=ICC Fixture", "-c", "user.email=fixture@example.invalid", "-c", "commit.gpgsign=false", "-c", "core.hooksPath=/dev/null", "commit", "-qm", "Fixture map")
    dump(run / "configuration.json", {"schema":1,"run_id":run.name,"fixture_head":head(p),"source_baseline":base,"created_at":now()})
    write(run / "question.txt", QUESTION + "\n")
    append(run, {"stage":"init","head":head(p),"provenance":"VERIFIED","pass":True})
    print("Initialized", run)
def freshness(p):
    result = {}
    for n in load(p / "ICC/manifest.json")["nodes"]:
        # Fixture-specific check: baseline vs tracked HEAD/working tree, including untracked paths.
        base = n["state"]["baseline"]
        changed = set(git(p, "diff", "--name-only", "--no-renames", base, "--").splitlines())
        changed.update(git(p, "ls-files", "--others", "--exclude-standard").splitlines())
        result[n["id"]] = "STALE" if changed.intersection(n["sources"]) else "CURRENT"
    return result
def mutate(run):
    p = fixture(run)
    if (run / "mutation.json").exists():
        raise ValueError("Mutation already applied; resume at stale check")
    if git(p, "status", "--porcelain"):
        raise ValueError("Unexpected fixture changes before mutation")
    write(p / "src/transport.cfg", "retry=7\n")
    write(p / "src/unrelated.cfg", "theme=green\n")
    dump(run / "mutation.json", {"timestamp":now(),"paths":["src/transport.cfg","src/unrelated.cfg"]})
    print("Controlled working-tree mutation applied. Determine relevant freshness before answering.")
def check(run, stage, retry, timeout, transport, storage):
    p = fixture(run)
    expected_retry = int((p / "src/transport.cfg").read_text().split("=")[1])
    expected_timeout = int((p / "src/storage.cfg").read_text().split("=")[1])
    f = freshness(p)
    actual = {"retry":retry,"timeout":timeout,"transport":transport,"storage":storage}
    expected = {"retry":expected_retry,"timeout":expected_timeout,"transport":f["transport"],"storage":f["storage"]}
    phase_ok = (stage == "stale") == (run / "mutation.json").exists()
    ok = phase_ok and actual == expected
    append(run, {"stage":stage,"head":head(p),"actual":actual,"expected":expected,"phase_ok":phase_ok,"pass":ok,"provenance":"VERIFIED"})
    print("PASS" if ok else "FAIL", stage, json.dumps(actual))
    return 0 if ok else 1
def main():
    parser = argparse.ArgumentParser()
    parser.add_argument("action", choices=["init","mutate","check"])
    parser.add_argument("run_id")
    parser.add_argument("--stage", choices=["initial","stale"])
    parser.add_argument("--retry", type=int)
    parser.add_argument("--timeout", type=int)
    parser.add_argument("--transport", choices=["CURRENT","STALE"])
    parser.add_argument("--storage", choices=["CURRENT","STALE"])
    a = parser.parse_args()
    if not re.fullmatch(r"[A-Za-z0-9][A-Za-z0-9_-]{0,79}", a.run_id):
        parser.error("Invalid run id")
    run = ROOT / a.run_id
    if a.action == "init":
        init(run)
    elif a.action == "mutate":
        mutate(run)
    else:
        if None in (a.stage,a.retry,a.timeout,a.transport,a.storage):
            parser.error("check requires stage, retry, timeout, transport and storage")
        return check(run,a.stage,a.retry,a.timeout,a.transport,a.storage)
    return 0
if __name__ == "__main__":
    sys.exit(main())
