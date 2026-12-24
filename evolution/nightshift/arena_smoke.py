"""E36 offline smoke: matched AB01 runners and challenge readiness.

Executable offline smoke command for pair 1 preparation. Runs the real
side-A champion (``arena_champion.run``) and the real side-B contender
(``arena_contender.run``) through one shared recording transport, on the
exact benchmark brief (``evolution/benchmark/PROJECT.md``), inside
isolated fresh temporary Git workspaces under one private parent. Side B
loads the actual E33 product export produced by
``candidate.export_candidate`` under that private parent.

The smoke compares captured model-visible dispatch packets (identical
objectives, settings, prompt, limits and brief hash; independent
workspace state), varies evidence artifacts and phase budgets, and
proves fail-closed rejection of identical effective policies, inactive
candidate code, altered briefs, unsafe paths, uncertain effects and
mismatched settings. A disabled B intervention cannot fake a win via
labels, hashes or timing.

The readiness report is machine readable and carries hashes and path
receipts only. It never claims live results: sessions are simulated
recordings, and pair 1 stays gated behind independent verification of
the actual isolated transport, the acceptance harness and permissions.
Standard library only; offline; disposable fixtures.

CLI - from the checkout root::

    python3 -B evolution/nightshift/arena_smoke.py

prints the readiness JSON on stdout and exits 0 only when every gate
passed and every expected rejection was observed.
"""
import copy
import hashlib
import json
import subprocess
import sys
import tempfile
from pathlib import Path

NIGHTSHIFT = Path(__file__).resolve().parent
if str(NIGHTSHIFT) not in sys.path:
    sys.path.insert(0, str(NIGHTSHIFT))

import arena_champion as ac  # noqa: E402
import arena_contender as ct  # noqa: E402
import candidate as cd  # noqa: E402

BRIEF_PATH = NIGHTSHIFT.parent / "benchmark" / "PROJECT.md"
MAX_EVIDENCE_BYTES = 1024  # the pinned evidence.MAX_RESPONSE_BYTES bound
SETTINGS = {"frozen": True, "model": "qwen4-fast",
            "context": 102400, "output": 8192}
LIMITS = {"minutes": 45, "tokens": 250000}
UNITS = (
    {"id": "U1",
     "objective": "Queue core per brief: store, priority, retries and "
                  "deterministic simulated jobs",
     "cost": 40, "durable": True},
    {"id": "U2",
     "objective": "HTTP server, HTML dashboard, automated tests and "
                  "README per brief",
     "cost": 60, "durable": True},
)
POLICY_A = "E34 frozen champion policy"
POLICY_B = "E35 contender policy with pinned E33 planning and evidence"
OWNER_INVOCATION = ("python3 -B evolution/nightshift/arena_smoke.py "
                    "(offline, from the checkout root; disposable "
                    "temporary workspaces; exit 0 = every gate passed "
                    "and every expected rejection was observed)")
INTEGRATION_GAPS = [
    "sessions are simulated recordings; the owner must supply the real "
    "fresh OpenCode session transport with packet-consumption receipts",
    "the owner must supply isolated project governance and verified Git "
    "results; the smoke verifies orchestration and matching only",
    "units, costs and the budget are dispatch-parity placeholders; the "
    "owner freezes the real phase plan from the benchmark brief",
    "evidence artifacts must come from real saved outputs; the smoke "
    "uses disposable fixtures",
    "no AB01 scoring, no live adoption and no model sessions happen here",
]


class SmokeError(RuntimeError):
    """The smoke failed an internal expectation."""


def sha256_bytes(data):
    return hashlib.sha256(data).hexdigest()


def sha256_text(text):
    return hashlib.sha256(text.encode("utf-8")).hexdigest()


def git(repo, *args):
    done = subprocess.run(
        ["git", "-c", "user.name=e36",
         "-c", "user.email=e36@example.invalid",
         "-c", "commit.gpgsign=false", "-C", str(repo), *args],
        check=True, capture_output=True, text=True)
    return done.stdout


def frozen_brief(text=None):
    if text is None:
        text = BRIEF_PATH.read_text(encoding="utf-8")
    return {"text": text, "sha256": sha256_text(text), "frozen": True}


class SmokeSession:
    """Simulated fresh owner session: commits one fixture unit file."""

    def __init__(self, transport, packet, mutate=None):
        self.transport = transport
        self.packet = packet
        self.identity = "%s-session-%03d" % (transport.side,
                                             len(transport.opened))
        self.consumed_packet_sha256 = (
            packet["packet_sha256"] if transport.consume else "0" * 64)
        self.mutate = mutate

    def result(self):
        unit = self.packet["unit"]
        name = "unit-%s.txt" % unit["id"].lower()
        target = self.transport.repo / name
        before = git(self.transport.repo, "rev-parse", "HEAD").strip()
        target.write_text("# %s built at %s\n" % (unit["id"], before),
                          encoding="utf-8")
        git(self.transport.repo, "add", name)
        git(self.transport.repo, "commit", "-m", "unit " + unit["id"])
        head = git(self.transport.repo, "rev-parse", "HEAD").strip()
        result = {
            "identity": self.identity,
            "effects": [{"kind": "file-create", "path": str(target)},
                        {"kind": "git-commit"}],
            "git": {"head": head, "clean": True,
                    "workspace": str(self.transport.repo)},
            "usage": {"seconds": 60, "tokens": 1000},
            "checkpoint": {"unit": unit["id"], "verified": True,
                           "git_head": head},
        }
        if self.mutate is not None:
            self.mutate(result)
        return result


class SmokeTransport:
    """The one recording transport class shared by both real policies."""

    def __init__(self, repo, side, consume=True, mutate=None):
        self.repo = repo
        self.side = side
        self.consume = consume
        self.mutate = mutate
        self.opened = []

    def open_session(self, packet):
        self.opened.append(packet)
        return SmokeSession(self, packet, mutate=self.mutate)


def seed_workspace(base, name, brief_text):
    repo = base / name
    repo.mkdir()
    git(repo, "init", "-b", "main")
    (repo / "PROJECT.md").write_text(brief_text, encoding="utf-8")
    git(repo, "add", "PROJECT.md")
    git(repo, "commit", "-m", "Seed frozen brief (%s)" % name)
    return repo, git(repo, "rev-parse", "HEAD").strip()


def make_artifact(base, name, evidence_id):
    path = base / name
    path.write_text("saved output\n" + evidence_id + "\ncontext line\n",
                    encoding="utf-8")
    return path


def product_export(base):
    """The actual E33 product export under the private parent."""
    destination = base / "product-export"
    report = cd.export_candidate(destination)
    pins = {rel: sha256_bytes((destination / rel).read_bytes())
            for rel in ct.PINNED_SOURCES}
    return destination, report, pins


def build_requests(base, brief, export, pins, artifact, evidence_id,
                   budget, policy_a=POLICY_A, policy_b=POLICY_B,
                   settings=None):
    """Seed both isolated workspaces and build the parity requests."""
    repo_a, head_a = seed_workspace(base, "side-a", brief["text"])
    repo_b, head_b = seed_workspace(base, "side-b", brief["text"])
    units = [dict(unit) for unit in UNITS]
    settings = dict(SETTINGS if settings is None else settings)
    common = {"brief": brief, "settings": settings, "units": units,
              "limits": dict(LIMITS),
              "prior_evidence": [{"kind": "supplied", "value": "e36-seed"}]}
    request_a = dict(common, policy={"provenance": policy_a},
                     workspace={"path": str(repo_a)},
                     checkpoint_dir=str(base / "checkpoints-a"))
    request_b = dict(common, policy={"provenance": policy_b},
                     workspace={"path": str(repo_b)},
                     checkpoint_dir=str(base / "checkpoints-b"),
                     budget=budget,
                     evidence={"artifact": str(artifact),
                               "evidence_id": evidence_id},
                     export={"path": str(export), "pins": dict(pins)})
    return (request_a, request_b,
            {"a": (repo_a, head_a), "b": (repo_b, head_b)})


def run_both(request_a, request_b, workspaces):
    """Run both real policies through the same recording transport."""
    transport_a = SmokeTransport(workspaces["a"][0], "A")
    transport_b = SmokeTransport(workspaces["b"][0], "B")
    result_a = ac.run(request_a, transport_a)
    result_b = ct.run(request_b, transport_b)
    return result_a, result_b, transport_a, transport_b


def match_gate(packets_a, packets_b, pins=None):
    """Compare captured model-visible payloads; return failure strings.

    Content-based only: prompt, brief hash, unit objective, settings,
    limits and independent workspace bindings must match across sides,
    side-B packets must carry the active pinned-candidate receipts
    (planning, bounded evidence, module provenance) and the effective
    policies must be distinct. Timing and usage fields are never
    compared. An empty list means the pair is matched.
    """
    failures = []
    if len(packets_a) != len(packets_b):
        failures.append("session-count-mismatch: %d != %d"
                        % (len(packets_a), len(packets_b)))
    for index, (packet_a, packet_b) in enumerate(
            zip(packets_a, packets_b)):
        tag = "unit-%d" % index
        for side, packet in (("A", packet_a), ("B", packet_b)):
            if packet.get("packet_sha256") != ac.packet_sha256(packet):
                failures.append("%s:%s: packet hash inconsistent"
                                % (tag, side))
        if packet_a.get("kind") != ac.PACKET_KIND:
            failures.append("%s:A: champion packet kind missing" % tag)
        if packet_b.get("kind") != ct.PACKET_KIND:
            failures.append("%s:B: contender packet kind missing" % tag)
        for field in ("prompt", "brief_sha256", "settings", "limits"):
            if packet_a.get(field) != packet_b.get(field):
                failures.append("%s: %s differs across sides"
                                % (tag, field))
        unit_a = packet_a.get("unit")
        unit_b = packet_b.get("unit")
        if not isinstance(unit_a, dict) or not isinstance(unit_b, dict):
            failures.append("%s: unit payload missing" % tag)
        else:
            for field in ("index", "id", "objective"):
                if unit_a.get(field) != unit_b.get(field):
                    failures.append("%s: unit.%s differs across sides"
                                    % (tag, field))
        path_a = (packet_a.get("workspace") or {}).get("path")
        path_b = (packet_b.get("workspace") or {}).get("path")
        if not path_a or not path_b or path_a == path_b:
            failures.append("%s: workspace bindings not independent" % tag)
        provenance_a = (packet_a.get("policy") or {}).get("provenance")
        provenance_b = (packet_b.get("policy") or {}).get("provenance")
        if not provenance_a or not provenance_b or provenance_a == provenance_b:
            failures.append("%s: effective policies not distinct" % tag)
        planning = packet_b.get("planning")
        if (not isinstance(planning, dict) or not planning.get("slices")
                or not planning.get("selected_slice")):
            failures.append("%s:B: planning receipt missing" % tag)
        evidence = packet_b.get("evidence")
        if (not isinstance(evidence, dict)
                or not evidence.get("evidence_id")
                or not isinstance(evidence.get("source_sha256"), str)
                or not isinstance(evidence.get("encoded_bytes"), int)
                or isinstance(evidence.get("encoded_bytes"), bool)
                or evidence["encoded_bytes"] > MAX_EVIDENCE_BYTES):
            failures.append("%s:B: bounded evidence receipt missing" % tag)
        modules = (packet_b.get("provenance") or {}).get("modules")
        if pins is None:
            if not isinstance(modules, dict) or not modules:
                failures.append("%s:B: module provenance missing" % tag)
        elif modules != pins:
            failures.append("%s:B: module provenance differs from the "
                            "product export pins" % tag)
    return sorted(failures)


def fake_win_controls(packets_a):
    """A disabled B intervention cannot fake a win via labels, hashes
    or timing: relabeled, rehashed and timing-decorated copies of the
    champion packets must all be rejected, and the gate outcome for
    the timing decoy must equal the plain hash decoy's."""
    label = copy.deepcopy(packets_a)
    for packet in label:
        packet["kind"] = ct.PACKET_KIND
    hash_fake = copy.deepcopy(label)
    for packet in hash_fake:
        packet["packet_sha256"] = ac.packet_sha256(packet)
    timing_fake = copy.deepcopy(hash_fake)
    for packet in timing_fake:
        packet["duration_seconds"] = 1
        packet["usage"] = {"seconds": 1, "tokens": 1}
        packet["clock"] = "2026-12-25T00:00:00Z"
        packet["packet_sha256"] = ac.packet_sha256(packet)
    observed = {}
    for name, fake in (("label", label), ("hash", hash_fake),
                       ("timing", timing_fake)):
        failures = match_gate(packets_a, fake, pins=None)
        if not failures:
            raise SmokeError("fake win via %s was not rejected" % name)
        observed[name] = failures
    if observed["timing"] != observed["hash"]:
        raise SmokeError("gate outcome depends on timing fields")
    return {"control": "fake-win", "rejected": True,
            "note": "timing failure set equals hash failure set",
            "failures": observed}


def verify_independent_workspaces(base, workspaces):
    """Prove both sides ran in their own fresh, independently advanced
    workspace state; return failure strings (empty means independent)."""
    failures = []
    (repo_a, seed_a) = workspaces["a"]
    (repo_b, seed_b) = workspaces["b"]
    if seed_a == seed_b:
        failures.append("seed heads identical")
    head_a = git(repo_a, "rev-parse", "HEAD").strip()
    head_b = git(repo_b, "rev-parse", "HEAD").strip()
    if head_a == seed_a or head_b == seed_b or head_a == head_b:
        failures.append("workspace heads not independently advanced")
    for name, repo in (("a", repo_a), ("b", repo_b)):
        log = git(repo, "log", "--format=%s", "--reverse").splitlines()
        expected = ["Seed frozen brief (side-%s)" % name,
                    "unit U1", "unit U2"]
        if log != expected:
            failures.append("workspace %s commit history deviates" % name)
        if git(repo, "status", "--porcelain").strip():
            failures.append("workspace %s left dirty" % name)
        for unit in ("unit-u1.txt", "unit-u2.txt"):
            if not (repo / unit).is_file():
                failures.append("workspace %s missing %s" % (name, unit))
    for name, suffix in (("a", ac.CHECKPOINT_SUFFIX),
                         ("b", ct.CHECKPOINT_SUFFIX)):
        directory = base / ("checkpoints-" + name)
        records = sorted(directory.glob("*" + suffix)) if directory.is_dir() \
            else []
        if len(records) != len(UNITS):
            failures.append("checkpoint store %s incomplete" % name)
    return failures


def scenario_base(base, name):
    """One scenario gets its own isolated subdirectory under the parent."""
    root = base / name
    root.mkdir()
    return root


def _setup(root, evidence_id="E36-EVIDENCE-ONE", budget=250,
           policy_a=POLICY_A, policy_b=POLICY_B, settings=None):
    brief = frozen_brief()
    export, _report, pins = product_export(root)
    artifact = make_artifact(root, "artifact.txt", evidence_id)
    request_a, request_b, workspaces = build_requests(
        root, brief, export, pins, artifact, evidence_id, budget,
        policy_a=policy_a, policy_b=policy_b, settings=settings)
    return brief, export, pins, artifact, request_a, request_b, workspaces


def _expect_stop(function, reason):
    """Run ``function``; require a StopRun with ``reason``; return the
    receipt detail."""
    try:
        function()
    except ac.StopRun as exc:
        if exc.reason != reason:
            raise SmokeError("stop reason %r != expected %r"
                             % (exc.reason, reason))
        return {"reason": exc.reason, "detail": exc.detail}
    raise SmokeError("expected StopRun %r was not raised" % reason)


def control_altered_brief(base):
    """An altered brief body without the frozen hash fails closed."""
    root = scenario_base(base, "altered-brief")
    (_brief, _export, _pins, _artifact,
     request_a, request_b, workspaces) = _setup(root)
    tampered = dict(request_b["brief"],
                    text=request_b["brief"]["text"] + " tampered\n")
    request_b = dict(request_b, brief=tampered)
    transport_b = SmokeTransport(workspaces["b"][0], "B")
    try:
        ct.run(request_b, transport_b)
    except ac.RequestError as exc:
        if transport_b.opened:
            raise SmokeError("altered brief opened sessions")
        return {"control": "altered-brief", "rejected": True,
                "error": type(exc).__name__, "sessions": 0}
    raise SmokeError("altered brief was not rejected")


def control_linked_export(base):
    """A symlinked export path is an unsafe path and fails closed."""
    root = scenario_base(base, "linked-export")
    (_brief, export, _pins, _artifact,
     _request_a, request_b, workspaces) = _setup(root)
    link = root / "export-link"
    link.symlink_to(export, target_is_directory=True)
    request_b = dict(request_b,
                     export=dict(request_b["export"], path=str(link)))
    transport_b = SmokeTransport(workspaces["b"][0], "B")
    try:
        ct.run(request_b, transport_b)
    except ct.ContenderError as exc:
        if "not a real directory" not in str(exc):
            raise SmokeError("linked export refused for the wrong reason")
        if transport_b.opened:
            raise SmokeError("linked export opened sessions")
        return {"control": "linked-export", "rejected": True,
                "error": type(exc).__name__, "sessions": 0}
    raise SmokeError("linked export was not rejected")


def control_tampered_pins(base):
    """A pinned source altered after export fails closed on its hash."""
    root = scenario_base(base, "tampered-export")
    (_brief, export, pins, _artifact,
     _request_a, request_b, workspaces) = _setup(root)
    module = export / "budget.py"
    module.write_bytes(module.read_bytes() + b"\n# tampered\n")
    transport_b = SmokeTransport(workspaces["b"][0], "B")
    try:
        ct.run(request_b, transport_b)
    except ct.ContenderError as exc:
        if "altered pinned source" not in str(exc):
            raise SmokeError("tampered export refused for the wrong reason")
        if transport_b.opened:
            raise SmokeError("tampered export opened sessions")
        return {"control": "tampered-pins", "rejected": True,
                "error": type(exc).__name__, "sessions": 0,
                "pins": pins}
    raise SmokeError("tampered pinned source was not rejected")


def control_unknown_effect(base):
    """An uncertain effect kind stops the run fail-closed."""
    root = scenario_base(base, "unknown-effect")
    (_brief, _export, _pins, _artifact,
     _request_a, request_b, workspaces) = _setup(root)

    def mutate(result):
        result["effects"].append({"kind": "detonate"})

    transport_b = SmokeTransport(workspaces["b"][0], "B", mutate=mutate)
    detail = _expect_stop(lambda: ct.run(request_b, transport_b),
                          "unknown-effects")
    return dict(detail, control="unknown-effect", rejected=True,
                sessions=len(transport_b.opened))


def control_escaping_effect(base):
    """An effect path escaping the workspace binding stops the run."""
    root = scenario_base(base, "escaping-effect")
    (_brief, _export, _pins, _artifact,
     _request_a, request_b, workspaces) = _setup(root)
    escape = root / "escape.txt"

    def mutate(result):
        result["effects"].append({"kind": "file-write",
                                  "path": str(escape)})

    transport_b = SmokeTransport(workspaces["b"][0], "B", mutate=mutate)
    detail = _expect_stop(lambda: ct.run(request_b, transport_b),
                          "unknown-effects")
    return dict(detail, control="escaping-effect", rejected=True,
                sessions=len(transport_b.opened))


def control_mismatched_settings(base):
    """Mismatched settings across sides are rejected by the gate."""
    root = scenario_base(base, "mismatched-settings")
    (_brief, _export, pins, _artifact,
     request_a, request_b, workspaces) = _setup(root)
    request_b = dict(request_b,
                     settings=dict(SETTINGS, output=4096))
    result_a, result_b, transport_a, transport_b = run_both(
        request_a, request_b, workspaces)
    failures = match_gate(transport_a.opened, transport_b.opened,
                          pins=pins)
    if not any("settings differs" in failure for failure in failures):
        raise SmokeError("mismatched settings was not rejected")
    return {"control": "mismatched-settings", "rejected": True,
            "failures": failures}


def control_identical_policies(base):
    """A contender disguised with the champion policy is not a pair."""
    root = scenario_base(base, "identical-policies")
    (_brief, _export, pins, _artifact,
     request_a, request_b, workspaces) = _setup(root, policy_b=POLICY_A)
    result_a, result_b, transport_a, transport_b = run_both(
        request_a, request_b, workspaces)
    failures = match_gate(transport_a.opened, transport_b.opened,
                          pins=pins)
    if not any("effective policies not distinct" in failure
               for failure in failures):
        raise SmokeError("identical effective policies were not rejected")
    return {"control": "identical-policies", "rejected": True,
            "failures": failures}


STUB_MODULES = {
    "budget.py": (
        "PUBLICATION_COST = 64\n"
        "\n"
        "\nclass RecoveryError(ValueError):\n"
        "    pass\n"
        "\n"
        "\ndef plan(phases, budget):\n"
        "    return [[phase['name'] for phase in phases]]\n"),
    "evidence.py": (
        "class EvidenceError(ValueError):\n"
        "    pass\n"
        "\n"
        "\ndef fetch_evidence(path, evidence_id, expected_sha256=None):\n"
        "    return {'evidence_id': evidence_id, 'offset': 0,\n"
        "            'source_sha256': '0' * 64, 'excerpt': '',\n"
        "            'encoded_bytes': 64}\n"),
    "baseline/lookup.py": "STUB = True\n",
}


def control_inactive_candidate(base, real_pins):
    """Candidate code that is not the pinned E33 product is inactive:
    a stub export completes, but the gate rejects its provenance
    against the real product export pins."""
    root = scenario_base(base, "inactive-candidate")
    brief = frozen_brief()
    stub = root / "stub-export"
    (stub / "baseline").mkdir(parents=True)
    pins = {}
    for rel, text in STUB_MODULES.items():
        (stub / rel).write_text(text, encoding="utf-8")
        pins[rel] = sha256_text(text)
    artifact = make_artifact(root, "artifact.txt", "E36-EVIDENCE-ONE")
    request_a, request_b, workspaces = build_requests(
        root, brief, stub, pins, artifact, "E36-EVIDENCE-ONE", 250)
    result_a, result_b, transport_a, transport_b = run_both(
        request_a, request_b, workspaces)
    failures = match_gate(transport_a.opened, transport_b.opened,
                          pins=real_pins)
    if not any("product export pins" in failure for failure in failures):
        raise SmokeError("inactive candidate code was not rejected")
    return {"control": "inactive-candidate", "rejected": True,
            "failures": failures, "stub_modules": sorted(STUB_MODULES)}


def variation_run(base, name, evidence_id, budget):
    """One evidence/budget variation through the real runners."""
    root = scenario_base(base, name)
    (_brief, _export, pins, artifact,
     request_a, request_b, workspaces) = _setup(
        root, evidence_id=evidence_id, budget=budget)
    transport_a = SmokeTransport(workspaces["a"][0], "A")
    transport_b = SmokeTransport(workspaces["b"][0], "B")
    result_a = ac.run(request_a, transport_a)
    result_b = None
    stop = None
    try:
        result_b = ct.run(request_b, transport_b)
    except ac.StopRun as exc:
        stop = exc
    return {"name": name, "evidence_id": evidence_id, "budget": budget,
            "artifact": str(artifact), "pins": pins, "root": root,
            "artifact_sha256": sha256_bytes(artifact.read_bytes()),
            "a": result_a, "b": result_b, "stop": stop,
            "transport_a": transport_a, "transport_b": transport_b}


def variation_receipt(variation):
    """Machine-readable receipt for one evidence/budget variation."""
    stop = variation["stop"]
    result_b = variation["b"]
    receipt = {
        "name": variation["name"],
        "evidence_id": variation["evidence_id"],
        "budget": variation["budget"],
        "artifact": variation["artifact"],
        "artifact_sha256": variation["artifact_sha256"],
        "a_status": variation["a"]["status"],
        "a_executed": variation["a"]["executed"],
        "a_sessions": len(variation["transport_a"].opened),
        "b_status": result_b["status"] if result_b else "stopped",
        "b_stop_reason": stop.reason if stop else None,
        "b_sessions": len(variation["transport_b"].opened),
        "b_spent": result_b["spent"] if result_b else None,
        "b_evidence": result_b["evidence"] if result_b else None,
        "b_slices": result_b["slices"] if result_b else None,
    }
    if stop is not None:
        receipt["b_stop_detail"] = stop.detail
    return receipt


def smoke(base, brief_text=None):
    """Run the full E36 offline smoke under ``base``.

    Returns the machine-readable readiness report. Raises SmokeError
    when any expectation, gate or rejection control fails.
    """
    brief = frozen_brief(brief_text)
    export, report, pins = product_export(base)
    artifact = make_artifact(base, "artifact.txt", "E36-EVIDENCE-ONE")

    # 1. The matched pair: both real policies, one recording transport
    #    class, the exact brief, fresh isolated workspaces, the actual
    #    E33 product export under the private parent.
    request_a, request_b, workspaces = build_requests(
        base, brief, export, pins, artifact, "E36-EVIDENCE-ONE", 250)
    result_a, result_b, transport_a, transport_b = run_both(
        request_a, request_b, workspaces)
    gate = match_gate(transport_a.opened, transport_b.opened, pins=pins)
    if gate:
        raise SmokeError("matched pair failed the gate: %s" % "; ".join(gate))
    independent = verify_independent_workspaces(base, workspaces)
    if independent:
        raise SmokeError("workspace independence failed: %s"
                         % "; ".join(independent))
    for result in (result_a, result_b):
        if result["status"] != "complete":
            raise SmokeError("matched run did not complete")
        if result["brief_sha256"] != brief["sha256"]:
            raise SmokeError("matched run bound another brief")
    if result_b["evidence"]["evidence_id"] != "E36-EVIDENCE-ONE":
        raise SmokeError("side B did not fetch the supplied evidence")
    if (result_b["evidence"]["source_sha256"]
            != sha256_bytes(artifact.read_bytes())):
        raise SmokeError("side B evidence digest does not match the "
                         "supplied artifact")
    if result_b["evidence"]["encoded_bytes"] > MAX_EVIDENCE_BYTES:
        raise SmokeError("side B evidence exceeds the bounded size")

    # 2. Evidence and phase-budget variations through the real runners.
    variations = []
    evidence_variation = variation_run(base, "variation-evidence",
                                       "E36-EVIDENCE-TWO", 250)
    ev_result = evidence_variation["b"]
    if ev_result is None or ev_result["status"] != "complete":
        raise SmokeError("evidence variation did not complete")
    if ev_result["evidence"]["evidence_id"] != "E36-EVIDENCE-TWO":
        raise SmokeError("evidence variation ignored the new artifact")
    if (ev_result["evidence"]["source_sha256"]
            != evidence_variation["artifact_sha256"]):
        raise SmokeError("evidence variation digest mismatch")
    variation_gate = match_gate(evidence_variation["transport_a"].opened,
                                evidence_variation["transport_b"].opened,
                                pins=evidence_variation["pins"])
    if variation_gate:
        raise SmokeError("evidence variation failed the gate: %s"
                         % "; ".join(variation_gate))
    variations.append(variation_receipt(evidence_variation))

    for name, budget, expected_sessions in (
            ("variation-hold-partial", 160, 1),
            ("variation-hold-zero", 100, 0)):
        hold = variation_run(base, name, "E36-EVIDENCE-ONE", budget)
        if hold["a"]["status"] != "complete":
            raise SmokeError("%s: side A must complete" % name)
        if hold["b"] is not None or hold["stop"] is None:
            raise SmokeError("%s: side B must hold at budget %d"
                             % (name, budget))
        if hold["stop"].reason != "hold":
            raise SmokeError("%s: unexpected stop %r"
                             % (name, hold["stop"].reason))
        if len(hold["transport_b"].opened) != expected_sessions:
            raise SmokeError("%s: side B opened %d sessions, expected %d"
                             % (name, len(hold["transport_b"].opened),
                                expected_sessions))
        variations.append(variation_receipt(hold))

    # 3. Fail-closed rejection controls (each raises SmokeError when its
    #    scenario is not rejected).
    rejections = [
        control_altered_brief(base),
        control_linked_export(base),
        control_tampered_pins(base),
        control_unknown_effect(base),
        control_escaping_effect(base),
        control_mismatched_settings(base),
        control_identical_policies(base),
        control_inactive_candidate(base, pins),
    ]

    # 4. A disabled B intervention cannot fake a win via labels, hashes
    #    or timing.
    fakes = fake_win_controls(transport_a.opened)

    return {
        "verdict": "ready-for-independent-verification",
        "mode": "offline-smoke",
        "live_results_claimed": False,
        "pair_1_status": "HOLD — independent verification required",
        "brief": {"path": str(BRIEF_PATH), "sha256": brief["sha256"],
                  "frozen": True},
        "product_export": {"path": str(export), "counts": report["counts"],
                           "pins": pins},
        "artifact": {"path": str(artifact),
                     "sha256": sha256_bytes(artifact.read_bytes()),
                     "evidence_id": "E36-EVIDENCE-ONE"},
        "policy_a": POLICY_A,
        "policy_b": POLICY_B,
        "sessions_simulated": True,
        "a": {"result_kind": result_a["kind"],
              "status": result_a["status"],
              "executed": result_a["executed"],
              "usage": result_a["usage"],
              "sessions": len(transport_a.opened),
              "packet_sha256": [packet["packet_sha256"]
                                for packet in transport_a.opened]},
        "b": {"result_kind": result_b["kind"],
              "status": result_b["status"],
              "executed": result_b["executed"],
              "usage": result_b["usage"],
              "budget": result_b["budget"], "spent": result_b["spent"],
              "slices": result_b["slices"],
              "selected_slice": result_b["selected_slice"],
              "modules": result_b["modules"],
              "evidence": result_b["evidence"],
              "sessions": len(transport_b.opened),
              "packet_sha256": [packet["packet_sha256"]
                                for packet in transport_b.opened]},
        "gate_failures": gate,
        "independence_failures": independent,
        "variations": variations,
        "rejections": rejections,
        "fake_win_controls": fakes,
        "owner_invocation": OWNER_INVOCATION,
        "integration_gaps": INTEGRATION_GAPS,
    }


def run_smoke():
    """Run the smoke inside one fresh private temporary parent."""
    with tempfile.TemporaryDirectory(prefix="e36-arena-smoke-") as tmp:
        return smoke(Path(tmp))


def main(argv=None):
    argv = list(sys.argv[1:] if argv is None else argv)
    if "-h" in argv or "--help" in argv:
        print(__doc__.strip().split("\n\n")[0])
        print("")
        print(OWNER_INVOCATION)
        return 0
    if argv:
        print(json.dumps({"error": "unexpected arguments",
                          "arguments": argv}))
        return 2
    try:
        readiness = run_smoke()
    except SmokeError as exc:
        print(json.dumps({"verdict": "smoke-failed", "error": str(exc)}))
        return 1
    print(json.dumps(readiness, indent=1, sort_keys=True))
    return 0


if __name__ == "__main__":
    sys.exit(main())