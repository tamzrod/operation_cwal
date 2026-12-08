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
import urllib.request

def _find_repo():
    """Locate the repository root from this file's location.

    The harness is normally run in place, where the root is three directories up.
    It is also bound read-only at a fixed path inside the participant sandbox, where
    that arithmetic is meaningless and would raise IndexError before any command ran.
    Walking up for a marker directory works in both cases and keeps the instrument
    runnable from a location that is not its own tree.
    """
    here = pathlib.Path(__file__).resolve()
    for parent in here.parents:
        if (parent / "research" / "icc" / "comparative").is_dir():
            return parent
    # Fall back to the historical layout so an unexpected checkout still behaves as
    # before rather than failing at import time.
    return here.parents[3] if len(here.parents) > 3 else here


REPO = _find_repo()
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


BOUNDARY = (
    "Read boundary: allowed = RUN.md, ARM.md, configuration.json, question.txt and the fixture/ICC evidence "
    "this arm permits. Forbidden before both answer files are written = DESIGN.md exact-answer material, "
    "operator/, harness.py source, checks.jsonl, mutation.json, other runs and any expected-answer material. "
    "Record any forbidden read in observations.json.exposure before answering."
)


def arm_brief(arm):
    if arm == "A":
        return ("ARM A - conventional navigation. The ICC map is intentionally absent. "
                "Locate facts by ordinary repository search and source reads. Do not assume a map exists. "
                + BOUNDARY)
    if arm == "B":
        return ("ARM B - ICC available, ordinary retrieval. Use the repository ICC map (INDEX.md, manifest, nodes) "
                "as a convenience; do not apply BLACK SHEEP WALL selective navigation or maintenance protocol. "
                "Read fixture source only for nodes the map marks stale or unverified, or when the map lacks the fact. "
                + BOUNDARY)
    return ("ARM C - ICC plus BLACK SHEEP WALL. Start at ICC/INDEX.md. Zoom out for ownership, zoom in for one "
            "necessary child, pan/trace only for a needed dependency, and stop when sufficient. Treat nodes as "
            "cache: if a node is stale, fall back to its declared source; never treat stale knowledge as verified. "
            "Read fixture source only for stale/unverified nodes or missing facts. "
            + BOUNDARY)


def write_run_guide(run):
    part = run / "participant"
    cfg = load(run / "configuration.json")
    write(run / "RUN.md", f"""# Comparative study run (participant packet)

Run ID: {run.name}
Arm: {cfg['arm']}
Question: {QUESTION}

## Read boundary (binding)
Allowed: this file, ARM.md, configuration.json, question.txt and the fixture/ICC evidence your arm permits.
Forbidden before both answer files are written: DESIGN.md exact-answer material, `operator/`,
`harness.py` source, `checks.jsonl`, `mutation.json`, other runs and any expected-answer material.
If you read forbidden material, record it in `observations.json.exposure` before answering.

## Arm condition
See ARM.md.

## Required flow (exactly one bounded attempt)
1. Confirm this run's arm and declared context capacity in configuration.json.
2. Answer the question from evidence available to this arm. Write `answer-initial.json` in this packet
   with keys stage, retry, timeout, ttl, gateway_retry, stale_nodes (empty for initial), paths_read,
   navigation_decisions. Write it BEFORE any checker runs.
3. Only after the file is written, the operator step runs once:
   python3 research/icc/comparative/harness.py check {run} --stage initial --answer {part}/answer-initial.json
4. The operator applies exactly one controlled mutation:
   python3 research/icc/comparative/harness.py mutate {run} --scenario <scenario>
5. Re-answer using source fallback for stale nodes and reuse for current nodes. Write `answer-stale.json`
   in this packet with the same keys, plus stale_nodes listing exactly the nodes whose material source changed.
   Write it BEFORE the stale check.
6. Only after the file is written, the operator step runs once:
   python3 research/icc/comparative/harness.py check {run} --stage stale --answer {part}/answer-stale.json
7. Write `observations.json` in this packet (schema: research/icc/DATA-SCHEMA.md) and stop.
   One run per fresh session.

Exactly one check per stage; the checker refuses a repeated stage unless an operator explicitly overrides it
for instrument debugging. Do not retry to improve an answer. A valid FAIL is evidence. Do not fabricate metrics;
mark unobservable metrics UNAVAILABLE. Primary acceptance is the deterministic checker, not agent self-report.
""")
    write(part / "RUN.md", (run / "RUN.md").read_text(encoding="utf-8"))


def init_run(root, study, run_id, arm, capacity, repeat, scenario):
    run = unique_run_dir(root, study, run_id)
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
    part = run / "participant"
    part.mkdir()
    shutil.copytree(run / "fixture", part / "fixture")
    for name in ("ARM.md", "configuration.json", "question.txt"):
        shutil.copy2(run / name, part / name)
    participant_doc = REPO / "research" / "icc" / "comparative" / "PARTICIPANT.md"
    if participant_doc.exists():
        shutil.copy2(participant_doc, part / "PARTICIPANT.md")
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
    # Keep the self-contained participant packet in sync with the mutated fixture.
    packet_fixture = run / "participant" / "fixture"
    if packet_fixture.exists() and not packet_fixture.is_symlink():
        shutil.rmtree(packet_fixture)
        shutil.copytree(p, packet_fixture)
    # An exported packet lives outside the run tree, so the refresh above does not
    # reach it. Without this, a participant working from an isolated export would
    # answer the stale stage against pre-mutation state and the stale finding would
    # be silently wrong rather than merely missing. Recorded exports are tracked in
    # `<run>/packet-exports.json` so the operator can refresh exactly those.
    refreshed = refresh_packet_exports(run, p)
    if refreshed:
        dump(run / "mutation.json",
             {**load(run / "mutation.json"), "packet_exports_refreshed": refreshed})
    return applied


def record_packet_export(run, destination):
    """Record an exported packet so a later mutation can refresh it.

    The export is the participant's actual working copy when hard isolation is used,
    so it has to be kept in step with the fixture or the stale stage reads old state.
    """
    reg = run / "packet-exports.json"
    entries = load(reg) if reg.is_file() else []
    if not isinstance(entries, list):
        entries = []
    dest = str(pathlib.Path(destination).resolve())
    if dest not in entries:
        entries.append(dest)
        dump(reg, entries)
    return entries


def refresh_packet_exports(run, fixture):
    """Refresh every recorded exported packet from the mutated fixture.

    Returns the list of destinations actually refreshed. A destination that has
    vanished is dropped rather than reported as an error: the operator may have
    discarded it, and refusing to mutate because of that would block the run.
    """
    reg = run / "packet-exports.json"
    if not reg.is_file():
        return []
    entries = load(reg)
    if not isinstance(entries, list):
        return []
    fixture = pathlib.Path(fixture)
    refreshed, remaining = [], []
    for dest in entries:
        target = pathlib.Path(dest)
        if not (target / "fixture").is_dir():
            continue
        shutil.rmtree(target / "fixture")
        shutil.copytree(fixture, target / "fixture")
        refreshed.append(str(target))
        remaining.append(str(target))
    dump(reg, remaining)
    return refreshed


ANSWER_REQUIRED_KEYS = ("retry", "timeout", "ttl", "gateway_retry")


def require_submission(run, answer):
    """Enforce submission-before-scoring and re-verify the submitted evidence.

    Returns (answer_meta, answer_values). Fails closed with SystemExit when the
    participant has not submitted a complete answer packet before scoring:

    - the answer file must exist and be readable JSON;
    - it must carry every required key, so a partial submission cannot score;
    - observations.json must already exist in the participant packet, proving the
      participant finished its packet rather than the operator answering first;
    - the recorded SHA-256 is recomputed from the bytes actually read and any
      mismatch aborts, so a file edited after submission cannot be scored.

    Scoring itself is unchanged: this only gates whether scoring may run.
    """
    if not answer:
        raise SystemExit(
            "check requires --answer: the participant must submit an answer "
            "packet before scoring; operator-supplied flags are not accepted"
        )
    ap = pathlib.Path(answer)
    if not ap.exists():
        raise SystemExit(f"answer file missing: {ap} (participant has not submitted)")
    try:
        data = load(ap)
    except json.JSONDecodeError as exc:
        raise SystemExit(f"answer file is not valid JSON: {ap}: {exc}")
    if not isinstance(data, dict):
        raise SystemExit(f"answer file must be a JSON object: {ap}")
    missing = [k for k in ANSWER_REQUIRED_KEYS if k not in data]
    if missing:
        raise SystemExit(
            f"answer packet incomplete, missing {', '.join(missing)}: {ap}"
        )
    # observations.json belongs to the participant packet: PARTICIPANT.md section 5 and
    # RUN.md step 7 both instruct the participant to write it there. Looking for it at
    # the run root instead would reject every correctly-followed submission, so accept
    # the packet location as authoritative and the run root only as a legacy fallback.
    #
    # The answer being scored may be a transferred copy under <run>/transfers/, which is
    # not where the participant wrote observations.json. Resolving it relative to the
    # answer's own directory therefore rejected every legitimately transferred answer,
    # so the packet is checked first and the answer's directory only as a fallback.
    obs = run / "participant" / "observations.json"
    if not obs.exists():
        obs = ap.parent / "observations.json"
    if not obs.exists():
        obs = run / "observations.json"
    if not obs.exists():
        raise SystemExit(
            f"observations.json missing from {run / 'participant'}: participant "
            "submission is incomplete, refusing to score"
        )
    raw = ap.read_bytes()
    digest = hashlib.sha256(raw).hexdigest()
    # The authoritative hash is recorded at submission time in a sidecar that the
    # participant does not control. Verifying only a self-declared hash inside the
    # answer file would be trivially bypassed by editing the file and dropping the
    # field, which is the defect this gate exists to close.
    receipt = run / "participant" / f"{ap.name}.receipt.json"
    if receipt.exists():
        try:
            prior = load(receipt)
        except json.JSONDecodeError as exc:
            raise SystemExit(f"submission receipt unreadable: {receipt}: {exc}")
        if prior.get("sha256") != digest:
            raise SystemExit(
                f"answer hash mismatch for {ap}: submitted sha256 "
                f"{prior.get('sha256')} does not match the file contents {digest}; "
                "answer was modified after submission, refusing to score"
            )
    else:
        dump(receipt, {"run_id": run.name, "answer_file": str(ap),
                       "sha256": digest, "recorded_at": now()})
    # A self-declared hash is accepted only if it agrees with the receipt.
    recorded = data.get("sha256")
    if recorded is not None and str(recorded) != digest:
        raise SystemExit(
            f"answer hash mismatch for {ap}: submitted sha256 {recorded} "
            f"does not match the file contents {digest}; answer was modified "
            "after submission, refusing to score"
        )
    return ({"answer_file": str(ap), "answer_sha256": digest}, data)


PACKET_MANIFEST_NAME = "packet-manifest.json"

# Files that are part of the participant's own submission. The manifest seals these so
# post-hoc edits to the evidence a run was scored from are detectable.
PACKET_EVIDENCE_FILES = ("answer-initial.json", "answer-stale.json", "observations.json")


def seal_packet(run):
    """Record SHA-256 digests of the participant's submitted evidence.

    Writes `<run>/packet-manifest.json` beside the run directory rather than inside
    the participant packet, so a participant with write access to its own packet cannot
    silently rewrite the manifest. Returns the manifest path.
    """
    part = run / "participant"
    entries = {}
    for name in PACKET_EVIDENCE_FILES:
        ap = part / name
        if ap.exists():
            entries[name] = hashlib.sha256(ap.read_bytes()).hexdigest()
    manifest = run / PACKET_MANIFEST_NAME
    dump(manifest, {"run_id": run.name, "sealed_at": now(), "files": entries})
    return manifest


def packet_problems_from_manifest(run):
    """Compare the sealed manifest against the packet as it stands now.

    Returns a list of human-readable problems; empty means the packet still matches
    what was sealed. A missing manifest is not itself an error, because sealing is a
    separate operator step from submission.
    """
    manifest = run / PACKET_MANIFEST_NAME
    if not manifest.exists():
        return []
    try:
        sealed = load(manifest).get("files", {})
    except json.JSONDecodeError as exc:
        return [f"{PACKET_MANIFEST_NAME}: {exc}"]
    part = run / "participant"
    problems = []
    for name, digest in sorted(sealed.items()):
        ap = part / name
        if not ap.exists():
            problems.append(f"sealed evidence removed after sealing: {name}")
        elif hashlib.sha256(ap.read_bytes()).hexdigest() != digest:
            problems.append(f"sealed evidence modified after sealing: {name}")
    return problems


BUNDLE_NAME = "evidence-bundle.json"
BUNDLE_SIGNATURE_NAME = "evidence-bundle.sig"

# The bundle seals the operator-side artifacts too, not just the participant packet.
# A manifest that covers only the packet lets an operator rewrite checks.jsonl or
# configuration.json after the fact and still present a clean run.
BUNDLE_OPERATOR_FILES = ("configuration.json", "checks.jsonl", "mutation.json")


def _bundle_digests(run):
    """Collect SHA-256 digests of every artifact the bundle seals."""
    files = {}
    part = run / "participant"
    for name in PACKET_EVIDENCE_FILES:
        ap = part / name
        if ap.exists():
            files[f"participant/{name}"] = hashlib.sha256(ap.read_bytes()).hexdigest()
    for name in BUNDLE_OPERATOR_FILES:
        op = run / name
        if op.exists():
            files[name] = hashlib.sha256(op.read_bytes()).hexdigest()
    return files


def bundle_payload(run):
    """Build the canonical, independently verifiable evidence bundle.

    The bundle is a self-contained record of what was submitted and scored: the
    digests of the participant packet and the operator artifacts, plus the sealed
    manifest and submission receipts it supersedes. It carries its own digest so a
    verifier holding only this file can detect any edit to it.

    Unlike the receipt and the packet manifest, the bundle is designed to be copied
    out of the run directory and verified elsewhere, which is what makes the evidence
    durable against someone with write access to the original tree.
    """
    files = _bundle_digests(run)
    payload = {
        "schema": "icc-evidence-bundle-1",
        "run_id": run.name,
        "created_at": now(),
        "files": files,
        "sealed_manifest": None,
        "receipts": {},
        # Recorded so a verifier can re-check the sealed artifacts against the source
        # tree when it is still reachable. Inferred from the bundle's own path instead:
        # an earlier guess at the parent layout silently skipped every content check
        # for in-place bundles, which made that probe pass vacuously.
        "source_run": str(run),
    }
    manifest = run / PACKET_MANIFEST_NAME
    if manifest.exists():
        payload["sealed_manifest"] = hashlib.sha256(manifest.read_bytes()).hexdigest()
    part = run / "participant"
    if part.is_dir():
        for rp in sorted(part.glob("*.receipt.json")):
            payload["receipts"][rp.name] = hashlib.sha256(rp.read_bytes()).hexdigest()
    # The digest covers the payload without this field, so it is stable under
    # re-serialization and can be recomputed by a verifier that has no run directory.
    body = {k: v for k, v in payload.items() if k != "bundle_sha256"}
    canonical = json.dumps(body, sort_keys=True, separators=(",", ":")).encode("utf-8")
    payload["bundle_sha256"] = hashlib.sha256(canonical).hexdigest()
    return payload


def write_bundle(run, destination=None):
    """Write the evidence bundle and its detached signature.

    Returns (bundle_path, signature_path). The signature is a separate file holding
    the bundle digest, so moving or editing the bundle without the signature is
    detectable. `destination` allows exporting the pair outside the run directory;
    that is the point of the slice, and verification does not need the original tree.
    """
    payload = bundle_payload(run)
    dest = pathlib.Path(destination) if destination else run / BUNDLE_NAME
    dest.parent.mkdir(parents=True, exist_ok=True)
    dump(dest, payload)
    sig = dest.with_name(dest.name.replace(".json", "") + ".sig")
    sig.write_text(payload["bundle_sha256"] + "\n", encoding="utf-8")
    return dest, sig


def verify_bundle(path):
    """Verify a bundle from its own contents, with no access to the run directory.

    Returns (ok, problems). Checks that the recorded digest matches the bundle body,
    that a detached signature agrees with it, and that every sealed file is still
    present and unmodified where the original tree is reachable. The first two checks
    are what make the bundle independently verifiable: they need nothing but the file.
    """
    p = pathlib.Path(path)
    problems = []
    if not p.exists():
        return False, [f"bundle missing: {p}"]
    try:
        payload = load(p)
    except json.JSONDecodeError as exc:
        return False, [f"{p.name}: {exc}"]
    recorded = payload.get("bundle_sha256")
    if not recorded:
        problems.append("bundle has no bundle_sha256; cannot verify integrity")
        return False, problems
    body = {k: v for k, v in payload.items() if k != "bundle_sha256"}
    canonical = json.dumps(body, sort_keys=True, separators=(",", ":")).encode("utf-8")
    actual = hashlib.sha256(canonical).hexdigest()
    digest_ok = actual == recorded
    if not digest_ok:
        problems.append(
            f"bundle digest mismatch: recorded {recorded} does not match contents {actual}")
    # The signature is checked independently of the digest result. Returning early on a
    # digest failure hid whether the detached signature still agreed, so an attacker who
    # rewrote both the body and the digest left no trace of the signature being stale.
    sig = p.with_name(p.name.replace(".json", "") + ".sig")
    if not sig.exists():
        problems.append(f"detached signature missing: {sig.name}")
    else:
        text = sig.read_text(encoding="utf-8").strip()
        if text != recorded:
            problems.append(
                f"signature does not match bundle: signature {text} vs digest {recorded}")
    # Content checks only apply when the source tree is still reachable.
    source = payload.get("source_run")
    run = pathlib.Path(source) if source else None
    if run is not None and (run / "configuration.json").exists():
        expected = _bundle_digests(run)
        for rel, digest in sorted(payload.get("files", {}).items()):
            target = run / rel
            if not target.exists():
                problems.append(f"sealed evidence removed after bundling: {rel}")
            elif hashlib.sha256(target.read_bytes()).hexdigest() != digest:
                problems.append(f"sealed evidence modified after bundling: {rel}")
        for name in sorted(expected):
            if name not in payload.get("files", {}):
                problems.append(f"artifact added after bundling: {name}")
    return (not problems), problems


def isolation_problems(run):
    """Check that the participant packet is mechanically separated from operator state.

    Returns a list of problems; empty means the separation this instrument relies on
    actually holds for this run. The packet is the only thing a participant may see, so
    anything operator-owned leaking into it, or any way for the participant to reach
    scoring material, is a defect rather than a warning.

    This is a *detection* of separation, not enforcement: on a shared workspace under one
    OS user nothing here can technically block a read. It fails closed by reporting, so an
    unseparated run is visible instead of silently counted as isolated.
    """
    problems = []
    part = run / "participant"
    if not part.is_dir():
        # Fail closed on the one condition that makes every other check meaningless:
        # with no packet there is nothing to isolate, so report it and stop rather than
        # emitting unrelated traversal findings alongside it.
        return ["participant packet missing; no isolation to verify"]
    # Operator-owned material must never be inside the packet.
    for forbidden in ("checks.jsonl", "mutation.json", "harness.py", "EXPECTED.md",
                      "DESIGN.md", "PREREGISTRATION.md", "PROTOCOL.md", "METRICS.md",
                      "packet-manifest.json", "evidence-bundle.json"):
        if (part / forbidden).exists():
            problems.append(f"operator file inside participant packet: {forbidden}")
    # The packet must not be a link back into the operator tree or the repository.
    for name in ("fixture",):
        target = part / name
        if target.is_symlink():
            problems.append(f"participant {name} is a symlink; isolation can be bypassed")
    # A participant must not be able to reach the repository, its history, or other runs.
    try:
        resolved = part.resolve()
        repo = REPO.resolve()
    except OSError as exc:
        return problems + [f"cannot resolve packet path: {exc}"]
    if resolved == repo or repo in resolved.parents:
        problems.append(
            "participant packet is inside the repository; participant can reach "
            "operator source, history and other runs")
    # Sibling runs are reachable by relative traversal from the packet. Only count
    # directories that actually look like runs: counting every stray directory made the
    # check fire on unrelated trees and buried the real finding.
    study_dir = run.parent
    if study_dir.is_dir():
        siblings = []
        for p in sorted(study_dir.iterdir()):
            if not p.is_dir() or p == run:
                continue
            if (p / "configuration.json").exists() or (p / "participant").is_dir():
                siblings.append(p.name)
        if siblings:
            problems.append(
                f"{len(siblings)} sibling run directories present ({', '.join(siblings[:5])}"
                f"{'...' if len(siblings) > 5 else ''}); a participant with filesystem "
                "access can read prior runs and their evidence")
    # The packet must not contain a git directory pointing at the operator repository.
    dotgit = part / ".git"
    if dotgit.exists():
        problems.append("participant packet contains .git; history may leak operator state")
    return problems


def export_packet(run, destination):
    """Copy the participant packet to an isolated location outside this tree.

    Returns the destination path. This is the mechanical half of the separation: the
    participant works in a directory that contains only the packet, so operator files,
    repository history and sibling runs are genuinely absent rather than merely
    forbidden by instruction. Refuses to write into the run tree or the repository.
    """
    part = run / "participant"
    if not part.is_dir():
        raise SystemExit(f"participant packet missing: {part}")
    dest = pathlib.Path(destination).resolve()
    try:
        repo = REPO.resolve()
    except OSError:
        repo = None
    if repo is not None and (dest == repo or repo in dest.parents):
        raise SystemExit(
            f"refusing to export inside the repository: {dest}; an exported packet must "
            "live outside the operator tree so isolation is real")
    if dest == run.resolve() or run.resolve() in dest.parents:
        raise SystemExit(f"refusing to export inside the run tree: {dest}")
    if dest.exists():
        raise SystemExit(f"destination already exists, refusing to overwrite: {dest}")
    shutil.copytree(part, dest)
    # The exported packet must not carry operator material that slipped in.
    leaked = [f for f in ("checks.jsonl", "mutation.json", "harness.py") if (dest / f).exists()]
    if leaked:
        shutil.rmtree(dest, ignore_errors=True)
        raise SystemExit(f"packet contains operator files {leaked}; export aborted")
    # Record it so `mutate` can refresh this copy. An export is the participant's
    # working copy under hard isolation; leaving it frozen at pre-mutation state
    # would make the stale stage answer against old values.
    record_packet_export(run, dest)
    return dest


def unique_run_dir(root, study, run_id):
    """Create a run directory that cannot collide with an existing run.

    Returns the new path. `mkdir(exist_ok=False)` alone is not enough: it raises a bare
    OSError that does not say what collided, and an operator re-running a prepare step
    could otherwise overwrite or reuse a prior run's evidence. A collision is refused
    explicitly so every run directory in a study is genuinely unique.
    """
    run = root / study / run_id
    if run.exists():
        raise SystemExit(
            f"run directory already exists: {run}; refusing to reuse or overwrite it. "
            "Each run must have a unique directory so prior evidence cannot be "
            "contaminated; choose a new --run-id or repeat number")
    if run.parent.exists() and not run.parent.is_dir():
        raise SystemExit(f"study path is not a directory: {run.parent}")
    run.mkdir(parents=True, exist_ok=False)
    return run


def transfer_answer(run, source, stage):
    """Move a participant answer into the run under an explicit, recorded transfer.

    Returns the destination path. The participant writes its answer in its own packet;
    the operator must not silently read a file that could have been edited in place
    afterwards. This copies the bytes, records the SHA-256 of what was actually
    transferred and when, and refuses to overwrite an existing transfer so a second
    submission cannot quietly replace the first.

    The receipt is written by the harness rather than taken from the participant, which
    is what makes it meaningful: a participant-supplied hash proves nothing.
    """
    src = pathlib.Path(source)
    if not src.exists():
        raise SystemExit(f"answer file missing for transfer: {src}")
    if not src.is_file():
        raise SystemExit(f"answer transfer source is not a file: {src}")
    expected = f"answer-{stage}.json"
    if src.name != expected:
        raise SystemExit(
            f"answer file {src.name} does not match stage {stage!r}; expected {expected}. "
            "Refusing to transfer, so an answer cannot be scored against the wrong stage")
    dest = run / "transfers" / expected
    dest.parent.mkdir(parents=True, exist_ok=True)
    if dest.exists():
        raise SystemExit(
            f"answer already transferred for stage {stage!r}: {dest}; refusing to "
            "overwrite, so a later submission cannot replace the first")
    raw = src.read_bytes()
    shutil.copy2(src, dest)
    digest = hashlib.sha256(raw).hexdigest()
    dump(dest.with_suffix(".transfer.json"), {
        "run_id": run.name, "stage": stage, "source": str(src),
        "destination": str(dest), "sha256": digest, "transferred_at": now(),
        "bytes": len(raw),
    })
    return dest


def transfer_problems(run):
    """Report transfers whose bytes no longer match what was recorded.

    Returns a list of problems; empty means every transferred answer still matches the
    digest recorded at transfer time. A missing transfer record alongside a present
    answer file is itself a problem, because it means an answer entered the run without
    a recorded transfer.
    """
    transfers = run / "transfers"
    if not transfers.is_dir():
        return []
    problems = []
    for rec in sorted(transfers.glob("*.transfer.json")):
        try:
            meta = load(rec)
        except json.JSONDecodeError as exc:
            problems.append(f"{rec.name}: {exc}")
            continue
        answer = transfers / f"answer-{meta.get('stage')}.json"
        if not answer.exists():
            problems.append(f"transferred answer missing for stage {meta.get('stage')}")
            continue
        actual = hashlib.sha256(answer.read_bytes()).hexdigest()
        if actual != meta.get("sha256"):
            problems.append(
                f"transferred answer modified after transfer: "
                f"answer-{meta.get('stage')}.json; recorded {meta.get('sha256')} "
                f"does not match contents {actual}")
    for ap in sorted(transfers.glob("answer-*.json")):
        # The transfer record itself is named answer-<stage>.transfer.json and would
        # otherwise match this glob, so every recorded transfer was falsely reported as
        # unrecorded. Match only the answer files.
        if ap.name.endswith(".transfer.json"):
            continue
        if not ap.with_suffix(".transfer.json").exists():
            problems.append(
                f"answer present without a transfer record: {ap.name}; it entered the "
                "run without an explicit recorded transfer")
    return problems


def require_transfer(run, answer, stage):
    """Require that the answer being scored arrived through an explicit transfer.

    Returns the transferred path. Scoring must not read a file the operator happened to
    point at: without this, `--answer` accepts any path and the recorded transfer is
    decorative. The gate fails closed when no transfer record exists for the stage, when
    the transferred bytes no longer match the digest recorded at transfer time, or when
    the supplied answer differs from what was transferred.

    Placed at the CLI boundary rather than inside `check()` so the instrument self-test
    (`smoke`) can still exercise operator-flag scoring directly, which is the same
    placement rationale that kept the M2 submission gate from breaking smoke.
    """
    transfers = run / "transfers"
    expected_name = f"answer-{stage}.json"
    rec_path = transfers / f"answer-{stage}.transfer.json"
    if not rec_path.exists():
        raise SystemExit(
            f"no recorded transfer for stage {stage!r}: {rec_path}; refusing to score. "
            "Transfer the participant answer explicitly with `harness.py transfer` so "
            "the bytes scored are recorded")
    try:
        meta = load(rec_path)
    except json.JSONDecodeError as exc:
        raise SystemExit(f"transfer record unreadable: {rec_path}: {exc}")
    dest = transfers / expected_name
    if not dest.exists():
        raise SystemExit(
            f"transferred answer missing for stage {stage!r}: {dest}; refusing to score")
    recorded = meta.get("sha256")
    actual = hashlib.sha256(dest.read_bytes()).hexdigest()
    if recorded != actual:
        raise SystemExit(
            f"transferred answer modified after transfer: {expected_name}; recorded "
            f"{recorded} does not match contents {actual}; refusing to score")
    if answer:
        supplied = pathlib.Path(answer)
        if not supplied.exists():
            raise SystemExit(f"answer file missing: {supplied}")
        supplied_digest = hashlib.sha256(supplied.read_bytes()).hexdigest()
        if supplied_digest != actual:
            raise SystemExit(
                f"supplied answer differs from the transferred answer for stage "
                f"{stage!r}: {supplied} hashes to {supplied_digest} but the transfer "
                f"recorded {actual}; refusing to score")
    return dest


def require_isolation(run, allow_unisolated=False):
    """Refuse to score a run whose operator/participant separation does not hold.

    Returns the isolation problems found (empty when separated). `isolation_problems`
    only *detects*; this is the half that makes detection binding at the scoring
    boundary, so an unseparated run cannot be silently counted as isolated evidence.

    Fails closed by default. `--allow-unisolated` is the single explicit override and
    records the reason in `checks.jsonl`, because a run scored without separation is
    not comparable with one that had it and must never look identical to it.
    """
    problems = isolation_problems(run)
    if not problems:
        return []
    if not allow_unisolated:
        raise SystemExit(
            "operator/participant separation does not hold; refusing to score:\n"
            + "\n".join(f"  - {p}" for p in problems)
            + "\nExport the packet outside the repository with `export-packet` and run "
              "the participant there, or pass --allow-unisolated to record this run as "
              "unisolated (it is then excluded from comparative interpretation)"
        )
    return problems


# ---------------------------------------------------------------------------
# M4 — provider-agnostic inference runner
#
# The instrument itself stays model-independent: everything below is an optional
# *runner* that drives an external participant through a configured endpoint. It
# speaks the OpenAI-compatible chat-completions shape because that is what the
# configured local server exposes, but nothing here is tied to one provider: the
# base URL, model and sampling parameters all come from configuration, and no SDK
# or vendor library is imported. Credentials are read from the environment at call
# time and are never written into a run record.
# ---------------------------------------------------------------------------

RUNNER_CONFIG_NAME = "runner.json"
RUNNER_TRANSCRIPT_NAME = "transcript.jsonl"
RUNNER_PROVENANCE_NAME = "provenance.json"


def runner_config(path=None):
    """Load the runner configuration, or None when no runner is configured.

    Resolution order: explicit path, then `$ICC_RUNNER_CONFIG`, then
    `<repo>/research/icc/comparative/runner.local.json`. The last is a local,
    gitignored file so an operator's endpoint and any token stay out of the tracked
    tree; the tracked harness ships no endpoint of its own.

    An explicitly requested path that does not exist fails closed rather than
    falling through to discovery. Silently substituting a different endpoint than
    the one asked for would mean a run could be recorded against configuration the
    operator never selected, which is the same class of false provenance as
    reporting an unreachable server as working inference.
    """
    candidates = []
    if path:
        explicit = pathlib.Path(path)
        if not explicit.is_file():
            raise SystemExit(f"runner configuration not found: {explicit}")
        candidates.append(explicit)
    env = os.environ.get("ICC_RUNNER_CONFIG")
    if env:
        candidates.append(pathlib.Path(env))
    candidates.append(REPO / "research" / "icc" / "comparative" / "runner.local.json")
    for c in candidates:
        if c.is_file():
            cfg = load(c)
            if not isinstance(cfg, dict):
                raise SystemExit(f"runner config must be a JSON object: {c}")
            return cfg, c
    return None, None


def _runner_headers(cfg):
    """Build request headers, pulling any credential from the environment.

    A token may be given as a literal in the config for local endpoints that need
    none, but the supported form is `api_key_env`: the name of an environment
    variable. That keeps the secret out of the config file and out of every record
    written from it.
    """
    headers = {"Content-Type": "application/json"}
    settings = cfg.get("settings") or {}
    for k, v in (cfg.get("headers") or {}).items():
        headers[k] = str(v)
    key_env = settings.get("api_key_env") or cfg.get("api_key_env")
    if key_env:
        token = os.environ.get(key_env)
        if not token:
            raise SystemExit(
                f"runner config names {key_env} for credentials but that environment "
                "variable is not set; refusing to call the endpoint without it")
        headers["Authorization"] = f"Bearer {token}"
    elif settings.get("api_key"):
        # Literal key: accepted for local endpoints, but never recorded.
        headers["Authorization"] = f"Bearer {settings['api_key']}"
    return headers


def runner_probe(cfg, timeout=10):
    """Check that the configured endpoint is reachable and lists a model.

    Returns a dict of what was actually observed. This is deliberately separate from
    `runner_complete`: a server can answer `/models` while failing on generation, so
    reachability alone is never recorded as evidence of inference.
    """
    base = (cfg.get("settings") or {}).get("baseURL") or cfg.get("base_url")
    if not base:
        raise SystemExit("runner config has no settings.baseURL")
    url = base.rstrip("/") + "/models"
    req = urllib.request.Request(url, headers=_runner_headers(cfg))
    try:
        with urllib.request.urlopen(req, timeout=timeout) as resp:
            body = json.loads(resp.read().decode("utf-8"))
            status = resp.status
    except Exception as exc:  # noqa: BLE001 - report any transport failure concretely
        return {"reachable": False, "url": url, "error": f"{type(exc).__name__}: {exc}"}
    models = [m.get("id") for m in body.get("data", []) if isinstance(m, dict)]
    return {"reachable": True, "url": url, "http_status": status, "models": models}


def runner_complete(cfg, prompt, system=None, timeout=120):
    """Run one fresh conversation turn against the configured endpoint.

    Returns the assistant text plus the provenance actually observed from the
    response. Each call is an independent request with no carried state: there is no
    session object to reuse, which is what makes "fresh conversation per run" a
    property of the implementation rather than an instruction to the operator.
    """
    base = (cfg.get("settings") or {}).get("baseURL") or cfg.get("base_url")
    if not base:
        raise SystemExit("runner config has no settings.baseURL")
    model = cfg.get("model")
    if not model:
        raise SystemExit("runner config has no model")
    messages = []
    if system:
        messages.append({"role": "system", "content": system})
    messages.append({"role": "user", "content": prompt})
    payload = {"model": model, "messages": messages}
    sampling = cfg.get("sampling") or {}
    for k in ("temperature", "top_p", "max_tokens", "seed"):
        if k in sampling:
            payload[k] = sampling[k]
    req = urllib.request.Request(
        base.rstrip("/") + "/chat/completions",
        data=json.dumps(payload).encode("utf-8"),
        headers=_runner_headers(cfg),
        method="POST",
    )
    started = datetime.datetime.now(datetime.timezone.utc)
    try:
        with urllib.request.urlopen(req, timeout=timeout) as resp:
            body = json.loads(resp.read().decode("utf-8"))
            status = resp.status
    except Exception as exc:  # noqa: BLE001 - a failed call must be recorded, not hidden
        return {"ok": False, "error": f"{type(exc).__name__}: {exc}",
                "requested_model": model, "base_url": base}
    finished = datetime.datetime.now(datetime.timezone.utc)
    choices = body.get("choices") or []
    if not choices:
        return {"ok": False, "error": "response contained no choices",
                "raw_keys": sorted(body.keys()), "requested_model": model}
    text = (choices[0].get("message") or {}).get("content")
    return {
        "ok": True,
        "text": text,
        "finish_reason": choices[0].get("finish_reason"),
        "reported_model": body.get("model"),
        "requested_model": model,
        "base_url": base,
        "http_status": status,
        "usage": body.get("usage") or {},
        "response_id": body.get("id"),
        "started_at": started.isoformat(),
        "finished_at": finished.isoformat(),
        "elapsed_seconds": round((finished - started).total_seconds(), 4),
    }


def runner_provenance(cfg, result, packet=None):
    """Describe what actually ran, for recording alongside the answer.

    Records the endpoint, model, sampling and timing that were really used. The
    credential is never included: only the *name* of the environment variable it came
    from, so a record can be audited without leaking the secret.
    """
    settings = cfg.get("settings") or {}
    prov = {
        "runner": "opencode-compatible-chat-completions",
        "base_url": result.get("base_url") or settings.get("baseURL"),
        "requested_model": result.get("requested_model") or cfg.get("model"),
        "reported_model": result.get("reported_model"),
        "sampling": cfg.get("sampling") or {},
        "credential_source": ("env:" + (settings.get("api_key_env") or cfg.get("api_key_env"))
                              if (settings.get("api_key_env") or cfg.get("api_key_env"))
                              else ("literal-in-config" if settings.get("api_key") else "none")),
        "started_at": result.get("started_at"),
        "finished_at": result.get("finished_at"),
        "elapsed_seconds": result.get("elapsed_seconds"),
        "usage": result.get("usage") or {},
        "response_id": result.get("response_id"),
        "http_status": result.get("http_status"),
    }
    if packet:
        p = pathlib.Path(packet)
        prov["packet"] = str(p.resolve())
        prov["packet_sha256"] = hashlib.sha256(
            json.dumps(sorted(str(x.relative_to(p)) for x in p.rglob("*")), sort_keys=True).encode()
        ).hexdigest()
    return prov


def run_participant(run, stage=None, packet=None, config_path=None, timeout=120):
    """Drive a fresh participant conversation for one run and record its answer.

    The participant sees only the exported packet: the prompt is built from files
    inside it, never from the operator's repository, history or prior runs. Each
    invocation is a new request with no session carried over, so session reuse cannot
    happen by accident. Returns the recorded provenance dict.
    """
    cfg, cfg_path = runner_config(config_path)
    if cfg is None:
        raise SystemExit(
            "no runner configuration found; create runner.local.json (gitignored), set "
            "$ICC_RUNNER_CONFIG, or pass --config. The instrument ships no endpoint.")
    run = pathlib.Path(run)
    part = pathlib.Path(packet) if packet else run / "participant"
    if not part.is_dir():
        raise SystemExit(f"participant packet missing: {part}")
    question = (part / "question.txt").read_text(encoding="utf-8") if (part / "question.txt").exists() else QUESTION
    arm_brief_text = (part / "ARM.md").read_text(encoding="utf-8") if (part / "ARM.md").exists() else ""
    prompt = f"{arm_brief_text}\n\n{question}\n"
    result = runner_complete(cfg, prompt, system=cfg.get("system"), timeout=timeout)
    prov = runner_provenance(cfg, result, packet=part)
    prov["config_path"] = str(cfg_path) if cfg_path else None
    prov["stage"] = stage
    dump(run / RUNNER_PROVENANCE_NAME, prov)
    with (run / RUNNER_TRANSCRIPT_NAME).open("a", encoding="utf-8") as f:
        f.write(json.dumps({"timestamp": now(), "stage": stage, "ok": result.get("ok"),
                            "text": result.get("text"), "error": result.get("error"),
                            "provenance": prov}, sort_keys=True) + "\n")
    if not result.get("ok"):
        raise SystemExit(f"inference failed: {result.get('error')}")
    return prov


# ---------------------------------------------------------------------------
# M4 slice 2 — agentic participant loop
#
# A single completion cannot answer the study question: the participant must read
# files in its own packet to find the values. This loop gives the model a small,
# packet-scoped file-reading tool and lets it iterate until it emits an answer or
# the step budget runs out. Every tool call is confined to the packet by path
# resolution, so the agent cannot reach the operator tree, the repository history
# or another run even if it asks to.
# ---------------------------------------------------------------------------

AGENT_TOOLS = [{
    "type": "function",
    "function": {
        "name": "read_packet_file",
        "description": ("Read a text file inside your participant packet. Paths are relative "
                        "to the packet root. Use this to inspect fixture source and any ICC map."),
        "parameters": {
            "type": "object",
            "properties": {"path": {"type": "string",
                                    "description": "packet-relative file path"}},
            "required": ["path"],
        },
    },
}, {
    "type": "function",
    "function": {
        "name": "list_packet_dir",
        "description": ("List the entries of a directory inside your participant packet. "
                        "Paths are relative to the packet root; use an empty string for the "
                        "root. Navigation needs this: without it the agent cannot discover "
                        "which files exist and stalls asking for paths it cannot know."),
        "parameters": {
            "type": "object",
            "properties": {"path": {"type": "string",
                                    "description": "packet-relative directory path"}},
            "required": ["path"],
        },
    },
}]

AGENT_SYSTEM = (
    "You are a participant in a software-configuration study. You may read files inside your "
    "participant packet only. Work from the evidence you actually read; do not invent values. "
    "When you have enough evidence, reply with a single JSON object and nothing else, using "
    "exactly these keys: retry, timeout, ttl, gateway_retry (integers), stale_nodes (list of "
    "strings), paths_read (list of packet-relative strings you actually read). "
    "If a fact is unavailable, say so in your reply instead of guessing."
)


def packet_read(root, rel):
    """Read one file from the packet, refusing anything that escapes it.

    Returns the text, or raises SystemExit with the reason. The containment check is
    done on the resolved path rather than the string, so `../` traversal and absolute
    paths cannot reach outside the packet.
    """
    root = pathlib.Path(root).resolve()
    target = (root / rel).resolve() if not pathlib.Path(rel).is_absolute() else pathlib.Path(rel)
    try:
        if target != root and root not in target.parents:
            raise SystemExit(f"refusing to read outside the participant packet: {rel}")
    except OSError as exc:
        raise SystemExit(f"cannot resolve packet path {rel}: {exc}") from exc
    if not target.is_file():
        raise SystemExit(f"no such file in packet: {rel}")
    try:
        return target.read_text(encoding="utf-8", errors="replace")[:20000]
    except OSError as exc:
        raise SystemExit(f"cannot read {rel}: {exc}")


def packet_list(root, rel):
    """List one directory inside the packet, refusing anything that escapes it.

    Returns a newline-joined listing. Containment is checked on the resolved path, so
    traversal cannot be used to enumerate outside the packet.
    """
    root = pathlib.Path(root).resolve()
    target = (root / rel).resolve() if rel else root
    try:
        if target != root and root not in target.parents:
            raise SystemExit(f"refusing to list outside the participant packet: {rel}")
    except OSError as exc:
        raise SystemExit(f"cannot resolve packet path {rel}: {exc}") from exc
    if not target.is_dir():
        raise SystemExit(f"no such directory in packet: {rel}")
    try:
        entries = sorted(e.name + ("/" if e.is_dir() else "") for e in target.iterdir())
    except OSError as exc:
        raise SystemExit(f"cannot list {rel}: {exc}")
    return "\n".join(entries) if entries else "(empty)"


def agent_answer(text):
    """Extract the participant's answer JSON from a model reply.

    Tolerates the reply being wrapped in prose or a fenced code block, because models
    do that; it does not tolerate a missing or malformed object, which fails closed.
    """
    if not text:
        return None
    candidates = [text.strip()]
    for fence in re.findall(r"```(?:json)?\s*(.*?)```", text, re.S):
        candidates.append(fence.strip())
    start, end = text.find("{"), text.rfind("}")
    if start != -1 and end > start:
        candidates.append(text[start:end + 1])
    for c in candidates:
        try:
            obj = json.loads(c)
        except (ValueError, TypeError):
            continue
        if isinstance(obj, dict) and all(k in obj for k in ANSWER_REQUIRED_KEYS):
            return obj
    return None


def run_agent(run, stage=None, packet=None, config_path=None, timeout=120, max_steps=8):
    """Drive a tool-using participant conversation until it answers or steps run out.

    Returns a dict with the parsed answer (or None), the number of steps used, and
    the provenance actually observed. Each step is an independent request carrying the
    conversation so far; nothing is shared with any other run, so this cannot reuse a
    session. Tool calls are confined to the packet by `packet_read`.
    """
    cfg, cfg_path = runner_config(config_path)
    if cfg is None:
        raise SystemExit(
            "no runner configuration found; create runner.local.json (gitignored), set "
            "$ICC_RUNNER_CONFIG, or pass --config. The instrument ships no endpoint.")
    run = pathlib.Path(run)
    part = pathlib.Path(packet) if packet else run / "participant"
    if not part.is_dir():
        raise SystemExit(f"participant packet missing: {part}")
    question = (part / "question.txt").read_text(encoding="utf-8") \
        if (part / "question.txt").exists() else QUESTION
    arm_brief_text = (part / "ARM.md").read_text(encoding="utf-8") \
        if (part / "ARM.md").exists() else ""
    messages = [{"role": "system", "content": cfg.get("system") or AGENT_SYSTEM},
                {"role": "user", "content": f"{arm_brief_text}\n\n{question}\n"}]
    base = (cfg.get("settings") or {}).get("baseURL") or cfg.get("base_url")
    model = cfg.get("model")
    if not base or not model:
        raise SystemExit("runner config needs settings.baseURL and model")
    headers = _runner_headers(cfg)
    sampling = cfg.get("sampling") or {}
    steps, reads, started_at, usage_total = 0, [], None, {}
    last_text = None
    while steps < max_steps:
        steps += 1
        payload = {"model": model, "messages": messages,
                   "tools": AGENT_TOOLS, "tool_choice": "auto"}
        for k in ("temperature", "top_p", "max_tokens", "seed"):
            if k in sampling:
                payload[k] = sampling[k]
        req = urllib.request.Request(
            base.rstrip("/") + "/chat/completions",
            data=json.dumps(payload).encode("utf-8"), headers=headers, method="POST")
        t0 = datetime.datetime.now(datetime.timezone.utc)
        try:
            with urllib.request.urlopen(req, timeout=timeout) as resp:
                body = json.loads(resp.read().decode("utf-8"))
        except Exception as exc:  # noqa: BLE001 - a failed step must be recorded
            last_text = None
            break
        t1 = datetime.datetime.now(datetime.timezone.utc)
        if started_at is None:
            started_at = t0.isoformat()
        usage_total = body.get("usage") or usage_total
        choices = body.get("choices") or []
        if not choices:
            break
        msg = choices[0].get("message") or {}
        last_text = msg.get("content")
        tool_calls = msg.get("tool_calls") or []
        messages.append({"role": "assistant", "content": last_text,
                         "tool_calls": tool_calls} if tool_calls
                        else {"role": "assistant", "content": last_text})
        answer = agent_answer(last_text)
        if answer and not tool_calls:
            break
        for tc in tool_calls:
            fn = tc.get("function") or {}
            try:
                arg = json.loads(fn.get("arguments") or "{}")
            except ValueError:
                arg = {}
            rel = arg.get("path", "")
            name = fn.get("name")
            try:
                if name == "list_packet_dir":
                    content = packet_list(part, rel)
                else:
                    content = packet_read(part, rel)
                    reads.append(rel)
            except SystemExit as exc:
                content = f"ERROR: {exc}"
            messages.append({"role": "tool", "tool_call_id": tc.get("id"),
                             "content": content})
    prov = {
        "runner": "agentic-packet-loop",
        "base_url": base,
        "requested_model": model,
        "sampling": sampling,
        "steps_used": steps,
        "max_steps": max_steps,
        "packet_reads": reads,
        "started_at": started_at,
        "finished_at": datetime.datetime.now(datetime.timezone.utc).isoformat(),
        "usage": usage_total,
        "answer_parsed": last_text is not None and agent_answer(last_text) is not None,
        "config_path": str(cfg_path) if cfg_path else None,
        "stage": stage,
    }
    dump(run / RUNNER_PROVENANCE_NAME, prov)
    with (run / RUNNER_TRANSCRIPT_NAME).open("a", encoding="utf-8") as f:
        f.write(json.dumps({"timestamp": now(), "stage": stage, "runner": "agentic-packet-loop",
                            "steps_used": steps, "packet_reads": reads,
                            "answer": agent_answer(last_text), "text": last_text,
                            "provenance": prov}, sort_keys=True) + "\n")
    # When driven from inside a sandbox the run directory is read-only, so the child
    # cannot record its own provenance and its stdout is not evidence either. Emit a
    # machine-readable marker on stdout that the parent captures and records; the
    # answer itself travels through the packet, which is the only writable mount.
    if os.environ.get("ICC_AGENT_PROVENANCE_OUT"):
        sys.stdout.write("\n@@AGENT_RESULT@@" + json.dumps(
            {"answer": agent_answer(last_text), "steps_used": steps,
             "packet_reads": reads, "provenance": prov}, sort_keys=True) + "\n")
    return {"answer": agent_answer(last_text), "steps_used": steps, "provenance": prov}


# ---------------------------------------------------------------------------
# M4 slice 3 — hard isolation
#
# Everything before this point separates the participant by *detection*: it can
# report that separation does not hold and refuse to score an unisolated run, but
# on a shared workspace under one OS user nothing stopped a participant from simply
# reading the operator tree. This slice makes isolation a property of the runtime
# rather than of the instruction: the participant runs inside a filesystem
# namespace whose only writable content is its own packet, so operator files,
# repository history and sibling runs are not merely forbidden but absent.
#
# The network namespace is deliberately NOT unshared. The participant must reach
# the inference endpoint to answer at all; unsharing the network would make the
# sandbox correct and useless. Filesystem isolation is what the study needs, and
# claiming more than that would be the same class of overstatement as treating a
# reachable server as working inference.
# ---------------------------------------------------------------------------

SANDBOX_NAME = "sandbox.json"


def sandbox_available():
    """Return (available, reason) for the hard-isolation sandbox.

    Probed rather than assumed: `bwrap` may be absent, unprivileged user
    namespaces may be disabled, or the host may refuse them. The probe mirrors the
    real sandbox shape — a read-only host base plus a private writable directory —
    because binding `/` read-only and then asking for a directory inside it fails
    for a reason that says nothing about whether isolation would work. A caller
    must treat an unavailable sandbox as a real limitation to record, never as
    isolation.
    """
    exe = shutil.which("bwrap")
    if not exe:
        return False, "bwrap not found on PATH"
    probe = subprocess.run(
        [exe, "--unshare-pid", "--unshare-uts", "--unshare-ipc", "--unshare-cgroup",
         "--die-with-parent", "--ro-bind", "/usr", "/usr",
         "--ro-bind", "/bin", "/bin", "--ro-bind", "/lib64", "/lib64",
         "--symlink", "usr/lib", "/lib", "--proc", "/proc", "--dev", "/dev",
         "--dir", "/sandboxprobe", "--chdir", "/sandboxprobe", "/bin/true"],
        capture_output=True, text=True, timeout=30)
    if probe.returncode != 0:
        return False, f"bwrap sandbox refused: {(probe.stderr or '').strip()[:200]}"
    return True, "ok"


def sandbox_argv(packet, command, extra_ro_binds=None):
    """Build the bwrap argument list that exposes only `packet` as writable.

    The packet is bind-mounted read-write at a fixed path inside the namespace and
    everything else is mounted read-only from the host. `/tmp` is a fresh directory
    so the participant cannot use it to reach host state, and no repository, run
    tree or sibling directory is bound at all. `extra_ro_binds` are (host, guest)
    pairs for operator files the child needs but must not be able to write, such as
    the staged runner configuration and the harness itself — the participant runs
    the instrument's code without being able to read or alter its source.
    """
    packet = pathlib.Path(packet).resolve()
    if not packet.is_dir():
        raise SystemExit(f"participant packet missing: {packet}")
    argv = ["bwrap",
            "--unshare-pid", "--unshare-uts", "--unshare-ipc", "--unshare-cgroup",
            "--die-with-parent", "--new-session",
            # Read-only host base so the interpreter and its libraries resolve.
            "--ro-bind", "/usr", "/usr",
            "--ro-bind", "/bin", "/bin",
            "--ro-bind", "/lib64", "/lib64",
            "--symlink", "usr/lib", "/lib",
            "--proc", "/proc", "--dev", "/dev",
            # A private tmp: nothing the participant writes here survives, and it
            # is not a window onto host temporary state.
            "--dir", "/tmp"]
    for host, guest in (extra_ro_binds or []):
        argv += ["--ro-bind", str(host), guest]
    argv += [
            # The only writable content: the participant's own packet.
            "--dir", "/packet", "--bind", str(packet), "/packet",
            "--chdir", "/packet"]
    argv.extend(command)
    return argv


def run_agent_isolated(run, stage=None, packet=None, config_path=None, timeout=120,
                       max_steps=8):
    """Run the participant agent inside a packet-only filesystem sandbox.

    Returns the same shape as `run_agent`, plus the isolation actually observed.
    The child writes its answer to `/packet/agent-answer.json`; the parent reads it
    back afterwards, so the operator never has to trust a value that only existed
    inside the namespace.

    Fails closed: if the sandbox is unavailable this raises rather than silently
    falling back to an unsandboxed run, because an unsandboxed run presented as
    isolated would be exactly the false claim this slice exists to prevent.
    """
    run = pathlib.Path(run)
    part = pathlib.Path(packet) if packet else run / "participant"
    available, reason = sandbox_available()
    if not available:
        raise SystemExit(
            f"hard isolation unavailable: {reason}; refusing to run a participant "
            "unsandboxed and report it as isolated")
    cfg, cfg_path = runner_config(config_path)
    if cfg is None:
        raise SystemExit(
            "no runner configuration found; create runner.local.json (gitignored), set "
            "$ICC_RUNNER_CONFIG, or pass --config. The instrument ships no endpoint.")
    # The runner config is operator material and must not enter the packet, but the
    # child needs it. It is staged to a host temp file and bind-mounted read-only at
    # a fixed path inside the namespace. Staging it inside the packet would leak
    # operator configuration to the participant and break the isolation this slice
    # exists to establish. The staged file outlives the child, so it is removed only
    # after the sandbox exits — unlinking it beforehand makes bwrap fail to find its
    # own bind source.
    cfg_stage = tempfile.NamedTemporaryFile("w", suffix=".json", delete=False,
                                            encoding="utf-8")
    try:
        json.dump(cfg, cfg_stage)
    finally:
        cfg_stage.close()
    answer_out = part / "agent-answer.json"
    if answer_out.exists():
        # A previous attempt's answer must not be mistaken for this run's.
        answer_out.unlink()
    inner = [sys.executable, "/tmp/harness.py",
             "run-agent", str(run), "--max-steps", str(max_steps),
             "--timeout", str(timeout), "--config", "/tmp/runner-config.json",
             # Inside the namespace the packet is mounted at a fixed path; the host
             # location means nothing there. Passing it explicitly is what lets the
             # same command work from inside and outside the sandbox.
             "--packet", "/packet"]
    if stage:
        inner += ["--stage", stage]
    argv = sandbox_argv(part, inner,
                        extra_ro_binds=[(cfg_stage.name, "/tmp/runner-config.json"),
                                        (str(REPO / "research" / "icc" / "comparative" / "harness.py"),
                                         "/tmp/harness.py")])
    env = dict(os.environ)
    env["ICC_AGENT_PROVENANCE_OUT"] = "1"
    started = datetime.datetime.now(datetime.timezone.utc)
    try:
        proc = subprocess.run(argv, capture_output=True, text=True, timeout=timeout * 4 + 60,
                              env=env)
    finally:
        os.unlink(cfg_stage.name)
    finished = datetime.datetime.now(datetime.timezone.utc)
    # The child's provenance arrives on stdout because the run directory is read-only
    # inside the namespace. It is parsed rather than trusted: a malformed marker is
    # recorded as absent rather than guessed at. `raw_decode` is used rather than
    # `loads` because the child also prints its own result JSON after the marker, and
    # trailing content would otherwise make the whole record unparseable.
    child = None
    marker = "@@AGENT_RESULT@@"
    if marker in (proc.stdout or ""):
        tail = proc.stdout.split(marker, 1)[1].strip()
        try:
            child, _end = json.JSONDecoder().raw_decode(tail)
        except ValueError:
            child = None
    answer = (child or {}).get("answer")
    prov = {
        "runner": "hard-isolated-packet-loop",
        "sandbox": "bwrap",
        "sandbox_available": True,
        "packet": str(part),
        "writable_in_namespace": ["/packet"],
        "network_unshared": False,
        "network_reason": "participant must reach the inference endpoint to answer",
        "exit_code": proc.returncode,
        "started_at": started.isoformat(),
        "finished_at": finished.isoformat(),
        "stage": stage,
        "max_steps": max_steps,
        "config_path": str(cfg_path) if cfg_path else None,
        "steps_used": (child or {}).get("steps_used"),
        "packet_reads": (child or {}).get("packet_reads"),
        "answer_parsed": isinstance(answer, dict),
    }
    dump(run / SANDBOX_NAME, prov)
    with (run / RUNNER_TRANSCRIPT_NAME).open("a", encoding="utf-8") as f:
        f.write(json.dumps({"timestamp": now(), "stage": stage,
                            "runner": "hard-isolated-packet-loop",
                            "sandbox": "bwrap", "exit_code": proc.returncode,
                            "answer": answer}, sort_keys=True) + "\n")
    if proc.returncode != 0:
        raise SystemExit(f"isolated participant failed (exit {proc.returncode}): "
                         f"{(proc.stderr or proc.stdout or '').strip()[:400]}")
    return {"answer": answer, "provenance": prov}


def existing_stage_records(run, stage):
    cp = run / "checks.jsonl"
    if not cp.exists():
        return []
    found = []
    for line in cp.read_text(encoding="utf-8").splitlines():
        if line.strip():
            record = json.loads(line)
            if record.get("stage") == stage:
                found.append(record)
    return found


def check(run, stage, retry=None, timeout=None, ttl=None, gateway_retry=None,
          stale_nodes=None, answer=None, allow_repeat=False, isolation_problems_found=None):
    if existing_stage_records(run, stage) and not allow_repeat:
        raise SystemExit(
            f"stage {stage!r} already checked once; one check per stage. "
            "Use --allow-repeat only to debug the instrument, and report the extra check."
        )
    answer_meta = {}
    if answer:
        ap = pathlib.Path(answer)
        data = load(ap)
        retry = data["retry"]
        timeout = data["timeout"]
        ttl = data["ttl"]
        gateway_retry = data["gateway_retry"]
        stale_nodes = data.get("stale_nodes", [])
        answer_meta = {
            "answer_file": str(ap),
            "answer_sha256": hashlib.sha256(ap.read_bytes()).hexdigest(),
        }
    if None in (retry, timeout, ttl, gateway_retry):
        raise SystemExit("check requires --answer or all of --retry --timeout --ttl --gateway-retry")
    try:
        retry, timeout, ttl, gateway_retry = int(retry), int(timeout), int(ttl), int(gateway_retry)
    except (TypeError, ValueError):
        raise SystemExit("answer values must be integers")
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
    # A run scored under an explicit --allow-unisolated override is not comparable with
    # a separated one, so the override travels with the record rather than living only in
    # the operator's terminal history.
    isolation_meta = {}
    if isolation_problems_found:
        isolation_meta["isolation"] = "UNISOLATED_OVERRIDE"
        isolation_meta["isolation_problems"] = list(isolation_problems_found)
    append(run, {"stage": stage, "head": git(p, "rev-parse", "HEAD"),
                 "actual": actual, "expected": expected,
                 "phase_ok": phase_ok, "pass": ok, "provenance": "VERIFIED",
                 **answer_meta, **isolation_meta})
    print(("PASS" if ok else "FAIL"), stage, json.dumps(actual, sort_keys=True))
    if not ok:
        print("expected", json.dumps(expected, sort_keys=True))
    return 0 if ok else 1


def submission_problems(run):
    """Report whether the participant has submitted a complete, untampered packet.

    Kept separate from `validate_run` because that command is documented as a
    *structural* check (graph, paths, JSON, index parity) and is legitimately run on a
    freshly prepared run that has no submission yet. Folding submission completeness
    into it would make every prepared-but-unanswered run invalid. `check` enforces the
    same conditions at the CLI boundary via `require_submission`; this gives the
    operator an explicit, non-scoring way to audit submission state.
    """
    part = run / "participant"
    problems = []
    if not (part / "observations.json").exists() and not (run / "observations.json").exists():
        problems.append("observations.json missing from participant packet")
    for answer_name in ("answer-initial.json", "answer-stale.json"):
        ap = part / answer_name
        if not ap.exists():
            problems.append(f"{answer_name} missing from participant packet")
            continue
        try:
            data = load(ap)
        except json.JSONDecodeError as exc:
            problems.append(f"{answer_name}: {exc}")
            continue
        if not isinstance(data, dict):
            problems.append(f"{answer_name} must be a JSON object")
            continue
        missing = [k for k in ANSWER_REQUIRED_KEYS if k not in data]
        if missing:
            problems.append(f"{answer_name} incomplete, missing {', '.join(missing)}")
        receipt = part / f"{ap.name}.receipt.json"
        if receipt.exists():
            prior = None
            try:
                prior = load(receipt)
            except json.JSONDecodeError as exc:
                problems.append(f"{ap.name} receipt unreadable: {exc}")
            if prior is not None and \
                    prior.get("sha256") != hashlib.sha256(ap.read_bytes()).hexdigest():
                problems.append(
                    f"{answer_name} was modified after submission; receipt hash "
                    "does not match the file contents"
                )
    return problems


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
    part = run / "participant"
    if part.exists():
        if not (part / "fixture").exists():
            errors.append("participant fixture missing")
        for forbidden in ("checks.jsonl", "mutation.json", "harness.py", "EXPECTED.md", "DESIGN.md"):
            if (part / forbidden).exists():
                errors.append(f"participant packet contains operator file: {forbidden}")
        prun = part / "RUN.md"
        if not prun.exists():
            errors.append("participant RUN.md missing")
        else:
            text = prun.read_text(encoding="utf-8")
            if "answer-initial.json" not in text or "answer-stale.json" not in text:
                errors.append("participant RUN.md missing answer-file flow")
            for leak in ("gateway, gateway.policy, transport",
                         "auth, gateway, scheduler.jobs, storage"):
                if leak in text:
                    errors.append("participant RUN.md leaks an expected stale set")
    errors.extend(packet_problems_from_manifest(run))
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


def participant_problems(run):
    part = run / "participant"
    problems = []
    if not part.is_dir():
        return ["participant packet missing"]
    if not (part / "fixture").exists():
        problems.append("participant fixture view missing")
    for forbidden in ("checks.jsonl", "mutation.json", "harness.py", "EXPECTED.md", "DESIGN.md"):
        if (part / forbidden).exists():
            problems.append(f"participant packet contains operator file: {forbidden}")
    runmd = part / "RUN.md"
    text = runmd.read_text(encoding="utf-8") if runmd.exists() else ""
    arm = load(run / "configuration.json").get("arm")
    if f"Arm: {arm}" not in text:
        problems.append("participant RUN.md arm mismatch")
    for needed in ("Read boundary", "answer-initial.json", "answer-stale.json"):
        if needed not in text:
            problems.append(f"participant RUN.md missing {needed!r}")
    for leak in ("gateway, gateway.policy, transport", "auth, gateway, scheduler.jobs, storage"):
        if leak in text:
            problems.append("participant RUN.md leaks an expected stale set")
    return problems


def smoke(args):
    smoke_root = pathlib.Path(os.environ.get("ICC_SMOKE_ROOT", tempfile.gettempdir()))
    smoke_root.mkdir(parents=True, exist_ok=True)
    base = pathlib.Path(tempfile.mkdtemp(prefix="icc-comparative-smoke-", dir=str(smoke_root)))
    results = []
    ok = True
    try:
        root = base
        run = init_run(root, "smoke", "smoke-C-reference-r1-relevant", "C", "reference", 1, "relevant")
        p = run / "fixture"
        cfg = load(run / "configuration.json")
        part = run / "participant"
        t = truth(p)
        results.append(("validate-C", validate_run(run)))
        results.append(("participant-packet", participant_problems(run)))
        results.append(("participant-self-contained",
                        (part / "fixture").is_dir() and not (part / "fixture").is_symlink()))
        results.append(("initial-correct", check(run, "initial", t["retry"], t["timeout"], t["ttl"], t["gateway_retry"], [], allow_repeat=True)))
        results.append(("initial-wrong-intended-fail", check(run, "initial", t["retry"] + 999, t["timeout"], t["ttl"], t["gateway_retry"], [], allow_repeat=True)))
        try:
            check(run, "initial", t["retry"], t["timeout"], t["ttl"], t["gateway_retry"], [])
            repeat_guarded = False
        except SystemExit:
            repeat_guarded = True
        results.append(("repeat-guard", repeat_guarded))
        dump(part / "answer-initial.json", {"stage": "initial", **t, "stale_nodes": [],
                                            "paths_read": ["fixture"], "navigation_decisions": "smoke"})
        results.append(("answer-file-initial", check(run, "initial", answer=str(part / "answer-initial.json"), allow_repeat=True)))
        mutate(run, "relevant")
        packet_changed = set(git(part / "fixture", "diff", "--name-only", "--no-renames").splitlines())
        results.append(("packet-synced-after-mutate", "src/transport/config.cfg" in packet_changed))
        t2 = truth(p)
        sm = stale_map(p, cfg["baseline"])
        expected_stale = sorted([n for n, v in sm.items() if v == "STALE"])
        results.append(("stale-correct", check(run, "stale", t2["retry"], t2["timeout"], t2["ttl"], t2["gateway_retry"], expected_stale, allow_repeat=True)))
        results.append(("stale-wrong-set-intended-fail", check(run, "stale", t2["retry"], t2["timeout"], t2["ttl"], t2["gateway_retry"], [expected_stale[0]] if expected_stale else [], allow_repeat=True)))
        dump(part / "answer-stale.json", {"stage": "stale", **t2, "stale_nodes": expected_stale,
                                          "paths_read": ["fixture"], "navigation_decisions": "smoke"})
        results.append(("answer-file-stale", check(run, "stale", answer=str(part / "answer-stale.json"), allow_repeat=True)))
        # Arm A: no ICC map, same product source, must still be checkable.
        run_a = init_run(root, "smoke", "smoke-A-reference-r1-unrelated", "A", "reference", 1, "unrelated")
        ta = truth(run_a / "fixture")
        results.append(("validate-A-no-map", validate_run(run_a)))
        results.append(("participant-packet-A", participant_problems(run_a)))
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
    list_ok = ("validate-C", "participant-packet", "validate-A-no-map", "participant-packet-A")
    expect_fail = ("initial-wrong-intended-fail", "stale-wrong-set-intended-fail")
    expect_true = ("repeat-guard", "index-parity-rejected", "participant-self-contained",
                   "packet-synced-after-mutate")
    for name, value in results:
        if name in expect_fail:
            if value != 1:
                ok = False
        elif name in list_ok:
            if value != []:
                ok = False
        elif name in expect_true:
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
    chk.add_argument("--retry", type=int)
    chk.add_argument("--timeout", type=int)
    chk.add_argument("--ttl", type=int)
    chk.add_argument("--gateway-retry", type=int, dest="gateway_retry")
    chk.add_argument("--stale-nodes", default="")
    chk.add_argument("--answer", help="participant answer JSON written before the check")
    chk.add_argument("--allow-repeat", action="store_true",
                     help="instrument debugging only; report the extra check")
    chk.add_argument("--allow-unisolated", action="store_true", dest="allow_unisolated",
                     help="score despite failed separation; records the run as UNISOLATED "
                          "and excludes it from comparative interpretation")

    seal = subs.add_parser("seal", help="seal the participant packet for a run")
    seal.add_argument("run")

    sub = subs.add_parser("submission", help="audit submission completeness for one run")
    sub.add_argument("run")

    bun = subs.add_parser("bundle", help="write a durable evidence bundle for one run")
    bun.add_argument("run")
    bun.add_argument("--out", help="export the bundle outside the run directory")

    ver = subs.add_parser("verify-bundle",
                          help="verify an evidence bundle without the original run")
    ver.add_argument("bundle")

    iso = subs.add_parser("isolation",
                          help="check operator/participant separation for one run")
    iso.add_argument("run")

    exp = subs.add_parser("export-packet",
                          help="copy the participant packet to an isolated location")
    exp.add_argument("run")
    exp.add_argument("--to", required=True, help="destination outside the run tree")

    tr = subs.add_parser("transfer",
                         help="explicitly transfer a participant answer into a run")
    tr.add_argument("run")
    tr.add_argument("--from", dest="source", required=True)
    tr.add_argument("--stage", choices=("initial", "stale"), required=True)

    trp = subs.add_parser("transfers",
                          help="audit recorded answer transfers for one run")
    trp.add_argument("run")

    val = subs.add_parser("validate", help="structural validation of one run")
    val.add_argument("run")

    summ = subs.add_parser("summary", help="aggregate runs in a study directory")
    summ.add_argument("study")

    sm = subs.add_parser("smoke", help="disposable instrument smoke test")
    sm.add_argument("--keep", action="store_true")

    rp = subs.add_parser("runner-probe",
                         help="check the configured inference endpoint is reachable")
    rp.add_argument("--config", help="runner configuration JSON (default: discovery)")

    rn = subs.add_parser("run-participant",
                         help="drive a fresh participant conversation for one run")
    rn.add_argument("run")
    rn.add_argument("--stage", choices=("initial", "stale"))
    rn.add_argument("--packet", help="participant packet to read (default: run/participant)")
    rn.add_argument("--config", help="runner configuration JSON (default: discovery)")
    rn.add_argument("--timeout", type=int, default=120)

    ag = subs.add_parser("run-agent",
                         help="drive a tool-using participant conversation for one run")
    ag.add_argument("run")
    ag.add_argument("--stage", choices=("initial", "stale"))
    ag.add_argument("--packet", help="participant packet to read (default: run/participant)")
    ag.add_argument("--config", help="runner configuration JSON (default: discovery)")
    ag.add_argument("--timeout", type=int, default=120)
    ag.add_argument("--max-steps", type=int, default=8, dest="max_steps")

    isa = subs.add_parser("run-agent-isolated",
                          help="drive the participant agent inside a packet-only sandbox")
    isa.add_argument("run")
    isa.add_argument("--stage", choices=("initial", "stale"))
    isa.add_argument("--packet", help="participant packet to read (default: run/participant)")
    isa.add_argument("--config", help="runner configuration JSON (default: discovery)")
    isa.add_argument("--timeout", type=int, default=120)
    isa.add_argument("--max-steps", type=int, default=8, dest="max_steps")

    sb = subs.add_parser("sandbox-probe",
                         help="report whether hard isolation is available here")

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
        # Real runs are scored only from a submitted participant packet. The
        # gate is enforced here at the CLI boundary so the instrument self-test
        # (smoke) can still exercise operator-flag scoring directly.
        require_submission(run, a.answer)
        # The answer must also have arrived through an explicit recorded transfer, so
        # scoring cannot read a file the operator merely pointed at.
        require_transfer(run, a.answer, a.stage)
        # Separation is enforced here rather than only reported: an unseparated run
        # cannot be scored unless the operator explicitly accepts it as unisolated.
        unisolated = require_isolation(run, a.allow_unisolated)
        return check(run, a.stage, a.retry, a.timeout, a.ttl, a.gateway_retry, stale,
                     answer=a.answer, allow_repeat=a.allow_repeat,
                     isolation_problems_found=unisolated)
    if a.cmd == "seal":
        run = resolve_run(a.run)
        print(seal_packet(run))
        return 0
    if a.cmd == "submission":
        problems = submission_problems(resolve_run(a.run))
        print(json.dumps({"complete": not problems, "problems": problems},
                         indent=2, sort_keys=True))
        return 0 if not problems else 1
    if a.cmd == "bundle":
        run = resolve_run(a.run)
        bundle, sig = write_bundle(run, a.out)
        print(json.dumps({"bundle": str(bundle), "signature": str(sig)}, indent=2))
        return 0
    if a.cmd == "verify-bundle":
        ok, problems = verify_bundle(resolve_run(a.bundle))
        print(json.dumps({"verified": ok, "problems": problems}, indent=2, sort_keys=True))
        return 0 if ok else 1
    if a.cmd == "isolation":
        problems = isolation_problems(resolve_run(a.run))
        print(json.dumps({"isolated": not problems, "problems": problems},
                         indent=2, sort_keys=True))
        return 0 if not problems else 1
    if a.cmd == "export-packet":
        dest = export_packet(resolve_run(a.run), a.to)
        print(dest)
        return 0
    if a.cmd == "transfer":
        run = resolve_run(a.run)
        dest = transfer_answer(run, a.source, a.stage)
        print(dest)
        return 0
    if a.cmd == "transfers":
        problems = transfer_problems(resolve_run(a.run))
        print(json.dumps({"clean": not problems, "problems": problems},
                         indent=2, sort_keys=True))
        return 0 if not problems else 1
    if a.cmd == "validate":
        errors = validate_run(resolve_run(a.run))
        print(json.dumps({"valid": not errors, "errors": errors}, indent=2, sort_keys=True))
        return 0 if not errors else 1
    if a.cmd == "summary":
        summary(resolve_run(a.study))
        return 0
    if a.cmd == "smoke":
        return smoke(a)
    if a.cmd == "runner-probe":
        cfg, cfg_path = runner_config(a.config)
        if cfg is None:
            print(json.dumps({"configured": False,
                              "error": "no runner configuration found"}, indent=2))
            return 1
        result = runner_probe(cfg)
        result["configured"] = True
        result["config_path"] = str(cfg_path) if cfg_path else None
        print(json.dumps(result, indent=2, sort_keys=True))
        return 0 if result.get("reachable") else 1
    if a.cmd == "run-participant":
        prov = run_participant(resolve_run(a.run), stage=a.stage, packet=a.packet,
                               config_path=a.config, timeout=a.timeout)
        print(json.dumps(prov, indent=2, sort_keys=True))
        return 0
    if a.cmd == "run-agent":
        out = run_agent(resolve_run(a.run), stage=a.stage, packet=a.packet,
                        config_path=a.config, timeout=a.timeout, max_steps=a.max_steps)
        print(json.dumps(out, indent=2, sort_keys=True))
        return 0 if out.get("answer") else 1
    if a.cmd == "run-agent-isolated":
        out = run_agent_isolated(resolve_run(a.run), stage=a.stage, packet=a.packet,
                                 config_path=a.config, timeout=a.timeout,
                                 max_steps=a.max_steps)
        print(json.dumps(out, indent=2, sort_keys=True))
        return 0 if out.get("answer") else 1
    if a.cmd == "sandbox-probe":
        available, reason = sandbox_available()
        print(json.dumps({"available": available, "reason": reason}, indent=2))
        return 0 if available else 1
    parser.error("unknown command")


if __name__ == "__main__":
    sys.exit(main())
