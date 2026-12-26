"""E43 Kestrel runner: the six-module challenger on the frozen dispatch.

Executable offline integration of all six Kestrel policy modules
(contract, assumptions, lessons, regressions, planning, verification)
into one challenger that rides the real E34 champion machinery
(``arena_champion.run``) with an injected recording transport. Side K
reuses a copy of the side-A request, so the E34 objective, the fresh
session identities, the literal ``operation cwal`` prompt and the
permission parity (settings, limits, units, brief) are preserved. The
only thing side K adds is the real Kestrel policy output, delivered to
the model as ``prior_evidence`` inside every dispatch packet under a
distinct policy provenance.

The runner exercises the real E34 champion, the frozen E35 contender and
the Kestrel challenger on matched isolated offline fixtures using the
E36 smoke patterns, captures the actual model-visible packets and
receipts, and proves the Kestrel intervention changes the payload (the
policy entries are load-bearing for the packet hash) while every parity
field is untouched. Fail-closed controls cover additive extensions,
harmful mutations, stale lessons, budget exhaustion and failed
verification. The readiness report is machine readable, carries hashes
and path receipts only, claims no live results and holds pair 1 behind
independent verification. Standard library only; offline; disposable
fixtures.

CLI - from the checkout root::

    python3 -B evolution/nightshift/kestrel_runner.py

prints the readiness JSON on stdout and exits 0 only when every gate
passed and every expected control was observed.
"""
import copy
import hashlib
import json
import sys
import tempfile
from pathlib import Path

NIGHTSHIFT = Path(__file__).resolve().parent
if str(NIGHTSHIFT) not in sys.path:
    sys.path.insert(0, str(NIGHTSHIFT))

import arena_champion as ac  # noqa: E402
import arena_contender as ct  # noqa: E402
import arena_smoke as asmo  # noqa: E402
import kestrel_assumptions as ka  # noqa: E402
import kestrel_contract as kc  # noqa: E402
import kestrel_lessons as kl  # noqa: E402
import kestrel_planning as kp  # noqa: E402
import kestrel_regressions as kr  # noqa: E402
import kestrel_verification as kv  # noqa: E402

KESTREL_IDENTITY = "V3-P004-EVOLUTION-Kestrel-E43"
KESTREL_PROVENANCE = ("E43 Kestrel policy: contract + assumptions + "
                      "lessons + regressions + planning + verification")
KESTREL_ENTRY_KIND = "kestrel-policy"
KESTREL_MODULES = (
    "kestrel_contract.py",
    "kestrel_assumptions.py",
    "kestrel_lessons.py",
    "kestrel_regressions.py",
    "kestrel_planning.py",
    "kestrel_verification.py",
)
PARENT_MODULES = KESTREL_MODULES + (
    "arena_champion.py", "arena_contender.py", "arena_smoke.py")
PROJECT = "weather"
LINEAGE = "road-005"

OWNER_INVOCATION = ("python3 -B evolution/nightshift/kestrel_runner.py "
                    "(offline, from the checkout root; disposable "
                    "temporary workspaces; exit 0 = every gate passed "
                    "and every expected control was observed)")

INTEGRATION_GAPS = [
    "sessions are simulated recordings; the owner must supply the real "
    "fresh OpenCode session transport with packet-consumption receipts",
    "the Kestrel policy is computed from disposable synthetic fixtures; "
    "the owner must feed real contract, assumption, lesson, regression, "
    "planning and verification signals from the live project",
    "the Kestrel policy rides the frozen champion dispatch; it does not "
    "replace the champion policy, the contender or the acceptance harness",
    "no paired trial is scored here; the readiness report only prepares "
    "an independent, undisclosed paired trial",
    "no live adoption, no live trials and no self-scoring happen here",
]


class KestrelRunnerError(RuntimeError):
    """The runner failed an internal expectation."""


def sha256_bytes(data):
    return hashlib.sha256(data).hexdigest()


def sha256_text(text):
    return hashlib.sha256(text.encode("utf-8")).hexdigest()


def canonical_bytes(obj):
    return json.dumps(obj, sort_keys=True, separators=(",", ":"),
                      ensure_ascii=True).encode("utf-8")


def canonical_sha256(obj):
    return hashlib.sha256(canonical_bytes(obj)).hexdigest()


def parent_pins():
    """Immutable source receipt for every module the runner integrates."""
    pins = {}
    for rel in PARENT_MODULES:
        pins[rel] = sha256_bytes((NIGHTSHIFT / rel).read_bytes())
    return pins
# --- synthetic offline fixtures (disposable; never product claims) ---

EVIDENCE_ID = "E36-EVIDENCE-ONE"
FIXTURE_BUDGET = 250


def synthetic_requirements():
    """Sourced synthetic requirements carrying real contract specs."""
    return [
        {"id": "R-INTEGRATE", "source": "evolution/E43.md",
         "spec": {"contract": "e43-integration",
                  "fields": {"objective": {"type": "str"}}}},
        {"id": "R-PARITY", "source": "evolution/E43.md",
         "spec": {"contract": "e43-parity",
                  "fields": {"prompt": {"type": "str"},
                             "objective": {"type": "str"}}}},
        {"id": "R-INTERVENTION", "source": "evolution/E43.md",
         "spec": {"contract": "e43-intervention",
                  "fields": {"prior_evidence": {"type": "list",
                                                "items": {"type": "str"}}}}},
    ]


def synthetic_checks(requirements):
    """One required-subset assumption check per sourced requirement."""
    records = {"R-INTEGRATE": {"objective": "integrate six Kestrel modules"},
               "R-PARITY": {"prompt": ac.PROMPT,
                            "objective": "matched parity plus intervention"},
               "R-INTERVENTION": {"prior_evidence": ["kestrel-policy"]}}
    return [{"id": "C-" + rec["id"][2:], "assertion": "subset",
             "requirement": rec["id"], "record": records[rec["id"]]}
            for rec in requirements]


def synthetic_regressions():
    """Compact regression report: green tests, no red signals."""
    return {"tests": [
        {"test_id": "nightshift.kestrel_runner.test_parity_gate",
         "red": False},
        {"test_id": "nightshift.kestrel_runner.test_budget_control",
         "red": False},
        {"test_id": "nightshift.kestrel_runner.test_stale_lesson",
         "red": False}],
        "red": []}


def check_command(requirement_id):
    """One deterministic, unique verification command per requirement."""
    return ("python3 -B evolution/nightshift/kestrel_runner.py "
            "--check " + requirement_id)


def synthetic_receipts(side):
    """Passing kv receipts whose fingerprints match the verification request."""
    receipts = []
    for index, requirement in enumerate(synthetic_requirements()):
        receipts.append({
            "check_id": "C-" + requirement["id"][2:],
            "status": "pass",
            "verified": True,
            "evidence": ["matched-fixture/%s/%d" % (side, index)],
            "fingerprint": {"code": "kestrel-fixture",
                            "tests": "kestrel-fixture",
                            "environment": "offline",
                            "command": check_command(requirement["id"]),
                            "policy": KESTREL_IDENTITY,
                            "provenance": KESTREL_PROVENANCE}})
    return receipts


def synthetic_run_receipts(side):
    """kr.compare-format receipts: one trusted pass per fixture test."""
    return [{"test_id": test["test_id"],
             "unit": "nightshift.kestrel_runner",
             "status": "pass", "verified": True,
             "evidence": ["matched-fixture/%s/%s" % (side, test["test_id"])]}
            for test in synthetic_regressions()["tests"]]


def seed_lessons():
    """Three bound synthetic lessons (additive, harmful, budget)."""
    def lesson(identifier, test_id, classification, rule, evidence):
        return {"id": identifier, "project": PROJECT, "lineage": LINEAGE,
                "first_failing_unit": "nightshift.kestrel_runner",
                "test_id": test_id, "introduced_by": "E43",
                "triggered_by": "E43-" + identifier.lower(),
                "evidence": [evidence], "classification": classification,
                "rule": rule, "status": "resolved"}
    return [
        lesson("L-ADD", "nightshift.kestrel_runner.test_additive_control",
               "additive_response",
               "extend prior evidence additively; never rewrite parity",
               "ci/e43-additive"),
        lesson("L-HARM", "nightshift.kestrel_runner.test_harmful_control",
               "other",
               "reject a mutated brief before any session opens",
               "ci/e43-harmful"),
        lesson("L-BUDGET", "nightshift.kestrel_runner.test_budget_control",
               "other",
               "stop at budget; never spend past the arm limits",
               "ci/e43-budget"),
    ]


def verification_request(regressions=None):
    """One kv.verify request over the synthetic fixtures."""
    requirements = synthetic_requirements()
    if regressions is None:
        regressions = synthetic_regressions()
    return {
        "objective": "E43 Kestrel runner integration",
        "phase": "edit",
        "code": "kestrel-fixture", "tests": "kestrel-fixture",
        "environment": "offline", "provenance": KESTREL_PROVENANCE,
        "policy": {"identity": KESTREL_IDENTITY},
        "checks": [{"id": "C-" + rec["id"][2:],
                    "command": check_command(rec["id"]),
                    "cost": 10, "focused": True, "control": False,
                    "targets": [rec["id"]]}
                   for rec in requirements],
        "receipts": synthetic_receipts("kestrel-runner"),
        "regressions": regressions,
    }


def build_policy():
    """Run all six Kestrel modules over the fixtures into one policy."""
    requirements = synthetic_requirements()
    checks = synthetic_checks(requirements)
    review = ka.review(requirements, checks)
    if not review["ok"]:
        raise KestrelRunnerError("assumption review not ok: %r"
                                 % (review["summary"],))
    contract_reports = []
    for requirement, check in zip(requirements, checks):
        report = kc.check(check["record"], requirement["spec"])
        if not report["ok"]:
            raise KestrelRunnerError("contract check failed: %r"
                                     % (report["errors"],))
        contract_reports.append(report)
    store = kl.new_store(PROJECT, LINEAGE)
    for entry in seed_lessons():
        store = kl.add_lesson(store, entry)
    retrieved = kl.retrieval(store, {"unit": "nightshift.kestrel_runner",
                                     "test_id": None}, 2000)
    if not retrieved["ok"]:
        raise KestrelRunnerError("lesson retrieval not ok")
    plan = kp.plan({
        "objective": "E43 Kestrel runner integration",
        "phases": [
            {"name": "integrate", "cost": 30, "durable": True,
             "depends_on": []},
            {"name": "verify", "cost": 20, "durable": False,
             "depends_on": ["integrate"]},
        ],
        "costs": [], "budget": 100, "overhead_cap": 20000,
        "lessons": retrieved,
        "regressions": synthetic_regressions(),
    })
    if plan["status"] != "PLAN":
        raise KestrelRunnerError("fixture planning not PLAN: %r"
                                 % (plan["reasons"],))
    prior = [{"run_id": "prior-e42",
              "receipts": synthetic_run_receipts("A")}]
    current = [{"run_id": "current-e43",
                "receipts": synthetic_run_receipts("kestrel-runner")}]
    compare = kr.compare(prior, current, store)
    if compare["red"]:
        raise KestrelRunnerError("fixture regressions unexpectedly red")
    verify = kv.verify(verification_request())
    if verify["status"] != "PLAN":
        raise KestrelRunnerError("fixture verification not PLAN: %r"
                                 % (verify["reasons"],))
    guidance = [
        {"module": "kestrel_assumptions", "kind": "review",
         "value": review["summary"]},
        {"module": "kestrel_contract", "kind": "contracts",
         "value": [report["contract"] for report in contract_reports]},
        {"module": "kestrel_lessons", "kind": "lessons",
         "value": [entry["id"] for entry in retrieved["selected"]]},
        {"module": "kestrel_regressions", "kind": "compare",
         "value": compare["guidance"]},
        {"module": "kestrel_planning", "kind": "plan",
         "value": {"status": plan["status"], "mode": plan["mode"],
                   "slices": plan["slices"],
                   "lessons_used": plan["lessons_used"],
                   "red_signals": plan["red_signals"]}},
        {"module": "kestrel_verification", "kind": "verification",
         "value": {"status": verify["status"],
                   "verdict": verify["verdict"],
                   "reasons": verify["reasons"]}},
    ]
    core = {"identity": KESTREL_IDENTITY, "guidance": guidance}
    return {"identity": KESTREL_IDENTITY,
            "project": PROJECT, "lineage": LINEAGE,
            "modules": list(KESTREL_MODULES),
            "parent_pins": parent_pins(),
            "policy_sha256": canonical_sha256(core),
            "guidance": guidance,
            "lessons_used": [entry["id"]
                             for entry in retrieved["selected"]]}
# --- Kestrel request, parity gate and intervention proof ---

PARITY_FIELDS = ("prompt", "brief_sha256", "settings", "limits")
PARITY_UNIT_FIELDS = ("index", "id", "objective")


def kestrel_prior_evidence(policy):
    """One prior-evidence entry per Kestrel guidance item."""
    return [{"kind": KESTREL_ENTRY_KIND, "value": entry}
            for entry in policy["guidance"]]


def kestrel_request(request_a, policy, workspace, checkpoint_dir):
    """Copy of request A with the Kestrel policy injected additively.

    Every parity field (brief, settings, units, limits) is preserved
    untouched; only the policy provenance, the isolated workspace
    binding, the checkpoint directory and the additive prior evidence
    differ from side A.
    """
    request = dict(request_a)
    request["policy"] = {"provenance": KESTREL_PROVENANCE}
    request["prior_evidence"] = (list(request_a.get("prior_evidence") or [])
                                 + kestrel_prior_evidence(policy))
    request["workspace"] = {"path": str(workspace)}
    request["checkpoint_dir"] = str(checkpoint_dir)
    return request


def parity_gate(packets_a, packets_k, supplied, kestrel_entries):
    """Content parity between champion A and Kestrel K packets.

    Returns failure strings; empty means the pair is matched. The
    prompt, brief hash, unit payload, settings and limits must match;
    workspace bindings must be independent; effective policies must be
    distinct; the supplied prior evidence must be preserved verbatim;
    the Kestrel block must appear unchanged right after it; the
    collected-evidence tails must have matching structure (their
    hashes and heads legitimately record each side's own run).
    """
    failures = []
    if len(packets_a) != len(packets_k):
        failures.append("session-count-mismatch: %d != %d"
                        % (len(packets_a), len(packets_k)))
    for index, (packet_a, packet_k) in enumerate(
            zip(packets_a, packets_k)):
        tag = "unit-%d" % index
        for side, packet in (("A", packet_a), ("K", packet_k)):
            if packet.get("packet_sha256") != ac.packet_sha256(packet):
                failures.append("%s:%s: packet hash inconsistent"
                                % (tag, side))
        if packet_a.get("kind") != ac.PACKET_KIND:
            failures.append("%s:A: champion packet kind missing" % tag)
        if packet_k.get("kind") != ac.PACKET_KIND:
            failures.append("%s:K: Kestrel must ride the champion kind"
                            % tag)
        for field in PARITY_FIELDS:
            if packet_a.get(field) != packet_k.get(field):
                failures.append("%s: %s differs across sides"
                                % (tag, field))
        unit_a = packet_a.get("unit") or {}
        unit_k = packet_k.get("unit") or {}
        for field in PARITY_UNIT_FIELDS:
            if unit_a.get(field) != unit_k.get(field):
                failures.append("%s: unit.%s differs across sides"
                                % (tag, field))
        path_a = (packet_a.get("workspace") or {}).get("path")
        path_k = (packet_k.get("workspace") or {}).get("path")
        if not path_a or not path_k or path_a == path_k:
            failures.append("%s: workspace bindings not independent" % tag)
        provenance_a = (packet_a.get("policy") or {}).get("provenance")
        provenance_k = (packet_k.get("policy") or {}).get("provenance")
        if not provenance_a or not provenance_k or provenance_a == provenance_k:
            failures.append("%s: effective policies not distinct" % tag)
        evidence_a = list(packet_a.get("prior_evidence") or [])
        evidence_k = list(packet_k.get("prior_evidence") or [])
        count = len(supplied)
        if evidence_k[:count] != list(supplied):
            failures.append("%s:K: supplied prior evidence not preserved"
                            % tag)
        block = evidence_k[count:count + len(kestrel_entries)]
        if block != list(kestrel_entries):
            failures.append("%s:K: Kestrel prior evidence missing or "
                            "altered" % tag)
        tail_a = evidence_a[count:]
        tail_k = evidence_k[count + len(kestrel_entries):]
        if len(tail_a) != len(tail_k):
            failures.append("%s: collected evidence length differs" % tag)
        for entry_a, entry_k in zip(tail_a, tail_k):
            if (entry_a.get("unit") != entry_k.get("unit")
                    or entry_a.get("index") != entry_k.get("index")):
                failures.append("%s: collected evidence structure differs"
                                % tag)
    return sorted(failures)


def intervention_receipt(packets_a, packets_k, policy):
    """Prove the Kestrel policy is load-bearing for the packet hash.

    For every unit: strip the Kestrel entries, rehash the stripped
    packet and require the hash to change (the intervention is real,
    not decoration), while every parity field still matches side A.
    """
    kestrel_entries = kestrel_prior_evidence(policy)
    receipts = []
    for index, (packet_a, packet_k) in enumerate(zip(packets_a, packets_k)):
        stripped = copy.deepcopy(packet_k)
        stripped["prior_evidence"] = [
            entry for entry in stripped.get("prior_evidence") or []
            if entry.get("kind") != KESTREL_ENTRY_KIND]
        stripped["packet_sha256"] = ac.packet_sha256(stripped)
        parity = all(packet_a.get(field) == stripped.get(field)
                     for field in PARITY_FIELDS)
        parity = parity and (
            (packet_a.get("unit") or {}).get("objective")
            == (stripped.get("unit") or {}).get("objective"))
        receipts.append({
            "unit": (packet_k.get("unit") or {}).get("id"),
            "kestrel_entries": len(kestrel_entries),
            "packet_sha256": packet_k.get("packet_sha256"),
            "stripped_packet_sha256": stripped["packet_sha256"],
            "load_bearing": (stripped["packet_sha256"]
                             != packet_k.get("packet_sha256")),
            "parity_without_kestrel": parity,
        })
    return receipts


def run_sides(base, budget=FIXTURE_BUDGET):
    """Run real E34, frozen E35 and Kestrel on matched fixtures."""
    policy = build_policy()
    brief = asmo.frozen_brief()
    export, _report, pins = asmo.product_export(base)
    artifact = asmo.make_artifact(base, "artifact.txt", EVIDENCE_ID)
    request_a, request_b, workspaces = asmo.build_requests(
        base, brief, export, pins, artifact, EVIDENCE_ID, budget)
    repo_k, head_k = asmo.seed_workspace(base, "side-k", brief["text"])
    request_k = kestrel_request(request_a, policy, repo_k,
                                base / "checkpoints-k")
    transport_a = asmo.SmokeTransport(workspaces["a"][0], "A")
    transport_b = asmo.SmokeTransport(workspaces["b"][0], "B")
    transport_k = asmo.SmokeTransport(repo_k, "K")
    result_a = ac.run(request_a, transport_a)
    result_b = ct.run(request_b, transport_b)
    result_k = ac.run(request_k, transport_k)
    return {"base": base, "policy": policy, "brief": brief, "pins": pins,
            "request_a": request_a, "request_b": request_b,
            "request_k": request_k,
            "workspaces": {"a": workspaces["a"], "b": workspaces["b"],
                           "k": (repo_k, head_k)},
            "results": {"a": result_a, "b": result_b, "k": result_k},
            "transport_a": transport_a, "transport_b": transport_b,
            "transport_k": transport_k}


def gates(fixture):
    """All acceptance gates for one matched fixture run."""
    failures = []
    brief = fixture["brief"]
    for side in ("a", "b", "k"):
        result = fixture["results"][side]
        if result["status"] != "complete":
            failures.append("side-%s: run not complete" % side)
        if result["brief_sha256"] != brief["sha256"]:
            failures.append("side-%s: bound another brief" % side)
        transport = fixture["transport_" + side]
        if len(transport.opened) != len(asmo.UNITS):
            failures.append("side-%s: %d sessions, expected %d"
                            % (side, len(transport.opened), len(asmo.UNITS)))
    matched = asmo.match_gate(fixture["transport_a"].opened,
                              fixture["transport_b"].opened,
                              pins=fixture["pins"])
    failures.extend("ab:" + failure for failure in matched)
    supplied = fixture["request_a"]["prior_evidence"]
    kestrel = kestrel_prior_evidence(fixture["policy"])
    pair = parity_gate(fixture["transport_a"].opened,
                       fixture["transport_k"].opened, supplied, kestrel)
    failures.extend("ak:" + failure for failure in pair)
    independent = asmo.verify_independent_workspaces(
        fixture["base"], fixture["workspaces"])
    failures.extend("workspace:" + failure for failure in independent)
    repo_k, seed_k = fixture["workspaces"]["k"]
    head_k = asmo.git(repo_k, "rev-parse", "HEAD").strip()
    if head_k == seed_k:
        failures.append("workspace:k: head not independently advanced")
    log = asmo.git(repo_k, "log", "--format=%s", "--reverse").splitlines()
    expected = (["Seed frozen brief (side-k)"]
                + ["unit %s" % unit["id"] for unit in asmo.UNITS])
    if log != expected:
        failures.append("workspace:k: commit history deviates")
    if asmo.git(repo_k, "status", "--porcelain").strip():
        failures.append("workspace:k: left dirty")
    records = sorted((fixture["base"] / "checkpoints-k").glob(
        "*" + ac.CHECKPOINT_SUFFIX))
    if len(records) != len(asmo.UNITS):
        failures.append("workspace:k: checkpoint store incomplete")
    return failures
# --- fail-closed controls ---

def _kestrel_variant(fixture, name, side, mutate=None):
    """One variant of the Kestrel request in a fresh isolated workspace."""
    root = asmo.scenario_base(fixture["base"], name)
    repo, _head = asmo.seed_workspace(root, "side-k",
                                      fixture["brief"]["text"])
    request = copy.deepcopy(fixture["request_k"])
    if mutate is not None:
        mutated = mutate(request)
        if mutated is not None:
            request = mutated
    request["workspace"] = {"path": str(repo)}
    request["checkpoint_dir"] = str(root / "checkpoints-k")
    transport = asmo.SmokeTransport(repo, side)
    return request, transport


def control_additive(fixture):
    """An additive evidence extension is carried and keeps parity."""
    extra = {"kind": "supplied", "value": "e43-additive-extension"}

    def extend(request):
        request["prior_evidence"] = list(request["prior_evidence"]) + [extra]
        return request

    request, transport = _kestrel_variant(fixture, "additive", "K2",
                                          mutate=extend)
    result = ac.run(request, transport)
    packets_a = fixture["transport_a"].opened
    carried = True
    parity = True
    for index, packet in enumerate(transport.opened):
        if extra not in (packet.get("prior_evidence") or []):
            carried = False
        reference = packets_a[index]
        for field in PARITY_FIELDS:
            if packet.get(field) != reference.get(field):
                parity = False
    return {"control": "additive-extension",
            "accepted": (result["status"] == "complete" and carried
                         and parity),
            "sessions": len(transport.opened),
            "extra_entry_carried": carried,
            "parity_preserved": parity,
            "packet_sha256": [packet["packet_sha256"]
                              for packet in transport.opened]}


def control_harmful(fixture):
    """A mutated brief fails closed before any session opens."""

    def mutate(request):
        request["brief"] = dict(request["brief"],
                                text=request["brief"]["text"] + "tampered\n")
        return request

    request, transport = _kestrel_variant(fixture, "harmful", "K3",
                                          mutate=mutate)
    try:
        ac.run(request, transport)
    except ac.RequestError:
        if transport.opened:
            raise KestrelRunnerError("harmful mutation opened sessions")
        return {"control": "harmful-mutation", "rejected": True,
                "error": "RequestError", "sessions": 0}
    raise KestrelRunnerError("harmful mutation was not rejected")


def control_stale_lesson():
    """A stale-lineage lesson is rejected before it can leak."""
    store = kl.new_store(PROJECT, LINEAGE)
    stale = dict(seed_lessons()[0], lineage="stale-lineage")
    try:
        kl.add_lesson(store, stale)
    except kl.LessonStoreError:
        return {"control": "stale-lesson", "rejected": True,
                "leaked_into_payload": False}
    raise KestrelRunnerError("stale lesson was accepted")


def control_budget(fixture):
    """Tight arm limits stop side K after exactly one unit."""

    def tighten(request):
        request["limits"] = {"minutes": 1, "tokens": 1000}
        return request

    request, transport = _kestrel_variant(fixture, "budget", "K4",
                                          mutate=tighten)
    try:
        ac.run(request, transport)
    except ac.StopRun as exc:
        if exc.reason != "budget-exhausted":
            raise KestrelRunnerError("budget control stopped %r"
                                     % (exc.reason,))
        if len(transport.opened) != 1:
            raise KestrelRunnerError("budget control opened %d sessions"
                                     % len(transport.opened))
        return {"control": "budget-exhaustion", "stopped": True,
                "reason": exc.reason, "sessions": len(transport.opened),
                "detail": exc.detail}
    raise KestrelRunnerError("budget control did not stop")


def control_failed_verification():
    """An uncovered red signal holds the verification plan."""
    report = kv.verify(verification_request({
        "tests": [{"test_id":
                   "nightshift.kestrel_runner.test_harmful_control",
                   "red": True}],
        "red": []}))
    if (report["status"] != "HOLD"
            or "uncovered_red" not in report["reasons"]):
        raise KestrelRunnerError("failed verification did not HOLD: %r"
                                 % (report["status"],))
    return {"control": "failed-verification", "held": True,
            "status": report["status"], "verdict": report["verdict"],
            "reasons": report["reasons"]}


def paired_trial_protocol():
    """Reproducible protocol for an independent paired trial.

    No trial is run, scored or claimed here; this only prepares one.
    """
    return {
        "command": OWNER_INVOCATION,
        "mode": "offline-readiness-only",
        "trials_run_here": 0,
        "self_scoring": "none; this runner scores nothing",
        "protocol": {
            "raw_inputs": "champion and Kestrel each receive raw, "
                          "undisclosed paired inputs; no shared leakage",
            "orders": "repeat every pair in both presentation orders",
            "correctness_first": "correctness gates are evaluated before "
                                 "any time, request or reasoning measure",
            "measures": ["correctness", "time", "requests",
                         "reasoning_usage"],
            "verdict": "independent reviewers only",
        },
        "hold": "pair 1 remains HOLD until independent review",
    }


# --- readiness report ---

def smoke(base):
    """Run the full E43 offline integration under ``base``.

    Returns the machine-readable readiness report. Raises
    KestrelRunnerError when any gate, expectation or control fails.
    """
    fixture = run_sides(base)
    failures = gates(fixture)
    if failures:
        raise KestrelRunnerError("matched fixture failed the gates: %s"
                                 % "; ".join(failures))
    packets_a = fixture["transport_a"].opened
    packets_k = fixture["transport_k"].opened
    policy = fixture["policy"]
    intervention = intervention_receipt(packets_a, packets_k, policy)
    for receipt in intervention:
        if (not receipt["load_bearing"]
                or not receipt["parity_without_kestrel"]):
            raise KestrelRunnerError("Kestrel intervention is not "
                                     "load-bearing for %r"
                                     % (receipt["unit"],))
    controls = [
        control_additive(fixture),
        control_harmful(fixture),
        control_stale_lesson(),
        control_budget(fixture),
        control_failed_verification(),
    ]
    for control in controls:
        if not (control.get("accepted") or control.get("rejected")
                or control.get("stopped") or control.get("held")):
            raise KestrelRunnerError("control did not pass: %r"
                                     % (control,))
    sides = {}
    for side in ("a", "b", "k"):
        result = fixture["results"][side]
        transport = fixture["transport_" + side]
        sides[side] = {
            "kind": result["kind"], "status": result["status"],
            "executed": result["executed"], "usage": result["usage"],
            "sessions": len(transport.opened),
            "packet_sha256": [packet["packet_sha256"]
                              for packet in transport.opened],
            "policy_provenance": (fixture["request_" + side]["policy"]
                                  )["provenance"],
        }
    return {
        "verdict": "ready-for-independent-review",
        "mode": "offline-integration",
        "live_results_claimed": False,
        "pair_1_status": "HOLD - independent review required",
        "identity": KESTREL_IDENTITY,
        "modules": list(KESTREL_MODULES),
        "parent_pins": parent_pins(),
        "policy_sha256": policy["policy_sha256"],
        "provenance": KESTREL_PROVENANCE,
        "brief": {"path": str(asmo.BRIEF_PATH),
                  "sha256": fixture["brief"]["sha256"], "frozen": True},
        "sessions_simulated": True,
        "sides": sides,
        "gate_failures": [],
        "intervention": intervention,
        "controls": controls,
        "paired_trial_protocol": paired_trial_protocol(),
        "owner_invocation": OWNER_INVOCATION,
        "integration_gaps": INTEGRATION_GAPS,
    }


def run_kestrel():
    """Run the integration inside one fresh private temporary parent."""
    with tempfile.TemporaryDirectory(prefix="e43-kestrel-") as tmp:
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
        report = run_kestrel()
    except (KestrelRunnerError, asmo.SmokeError) as exc:
        print(json.dumps({"verdict": "HOLD", "error": str(exc)},
                         sort_keys=True))
        return 1
    print(json.dumps(report, sort_keys=True, indent=2))
    return 0


if __name__ == "__main__":
    sys.exit(main())