"""E35 Contender execution for the Mini Job Queue (AB01 side B).

Side B of the arena: the same frozen request and transport contract as
the E34 champion runner (identical brief binding, literal ``operation
cwal`` prompt, unit objectives, permission and resource parity), but
planning and evidence are wired through the *actual pinned E33 product
modules* loaded from a verified isolated product export:

* ``budget.plan`` decides the next durable slice from phase costs and
  the remaining budget; a phase that cannot be afforded stops the run
  with ``hold`` before any session is opened — never an oversized or
  non-durable slice, and never a silent fallback to side A.
* ``evidence.fetch_evidence`` supplies one bounded evidence record
  (hard-bound to ``MAX_RESPONSE_BYTES``) fetched fresh from the real
  supplied artifact, in place of unbounded prior output. The model
  never sees the whole artifact.

The export must be complete and untampered: every pinned source
(``budget.py``, ``evidence.py``, ``baseline/lookup.py``) is read as
bytes, checked against the SHA-256 pin supplied with the request, and
executed from exactly those verified bytes. A missing, altered or
linked source fails closed before any dispatch. Module source hashes,
the artifact input digest, the selected slice, the evidence size and
the actual dispatch packet digest are recorded in every checkpoint and
in the run result.

Run-state stops reuse the frozen champion reasons (``active-work``,
``pending-work``, ``identity-mismatch``, ``packet-unconsumed``,
``unknown-effects``, ``checkpoint-unverified``, ``budget-exhausted``)
and add ``hold`` (phase unaffordable) and ``evidence-refused``
(altered, missing or ambiguous artifact evidence). Standard library
plus the frozen champion contract module only; no candidate or
exporter code is imported and nothing touches the network.
"""
import hashlib
import json
import os
import re
import sys
import types
from pathlib import Path

import arena_champion as ac

PACKET_KIND = "ab01-contender-dispatch"
PACKET_VERSION = 1
RESULT_KIND = "ab01-contender-result"
CHECKPOINT_SUFFIX = ".contender-checkpoint.json"
DEFAULT_CHECKPOINT_DIR = ".arena/contender-checkpoints"
PINNED_SOURCES = ("budget.py", "evidence.py", "baseline/lookup.py")
SHA256 = re.compile(r"^[0-9a-f]{64}$")


class ContenderError(RuntimeError):
    """The pinned export or its provenance could not be verified."""


def _sha256_bytes(data):
    return hashlib.sha256(data).hexdigest()


def validate_request(request):
    """Validate the shared E34 contract, then the contender extensions."""
    binding = ac.validate_request(request)
    if "checkpoint_dir" not in request:
        binding["checkpoint_dir"] = str(
            Path(binding["workspace"]["path"]) / DEFAULT_CHECKPOINT_DIR)
    budget = request.get("budget")
    if isinstance(budget, bool) or not isinstance(budget, int) or budget < 0:
        raise ac.RequestError("request.budget must be a non-negative int")
    binding["budget"] = budget
    units = []
    for unit in binding["units"]:
        cost = unit.get("cost", 0)
        if isinstance(cost, bool) or not isinstance(cost, int) or cost < 0:
            raise ac.RequestError("unit.cost must be a non-negative int")
        durable = unit.get("durable", True)
        if not isinstance(durable, bool):
            raise ac.RequestError("unit.durable must be a bool")
        normalized = dict(unit)
        normalized["cost"] = cost
        normalized["durable"] = durable
        units.append(normalized)
    binding["units"] = units
    evidence = request.get("evidence")
    if not isinstance(evidence, dict):
        raise ac.RequestError("request.evidence is required")
    artifact = evidence.get("artifact")
    if not isinstance(artifact, str) or not artifact:
        raise ac.RequestError("evidence.artifact is required")
    evidence_id = evidence.get("evidence_id")
    if not isinstance(evidence_id, str) or not evidence_id:
        raise ac.RequestError("evidence.evidence_id is required")
    expected = evidence.get("expected_sha256")
    if expected is not None and not (
            isinstance(expected, str) and SHA256.match(expected)):
        raise ac.RequestError("evidence.expected_sha256 is invalid")
    binding["evidence"] = {
        "artifact": artifact, "evidence_id": evidence_id,
        "expected_sha256": expected}
    export = request.get("export")
    if not isinstance(export, dict):
        raise ac.RequestError("request.export is required")
    path = export.get("path")
    if not isinstance(path, str) or not path:
        raise ac.RequestError("export.path is required")
    pins = export.get("pins")
    if not isinstance(pins, dict) or set(pins) != set(PINNED_SOURCES):
        raise ac.RequestError(
            "export.pins must pin exactly %s" % ", ".join(PINNED_SOURCES))
    for rel, digest in pins.items():
        if not isinstance(digest, str) or not SHA256.match(digest):
            raise ac.RequestError("export.pins[%s] is not a sha256" % rel)
    binding["export"] = {"path": path, "pins": dict(pins)}
    return binding


def _read_pinned(export_root, rel, expected):
    """Read one pinned source as verified bytes; refuse links and drift."""
    full = export_root / rel
    node = full
    while node != node.parent:
        if node.is_symlink():
            raise ContenderError("linked source refused: %s" % rel)
        if node == export_root:
            break
        node = node.parent
    if not full.is_file():
        raise ContenderError("missing pinned source: %s" % rel)
    try:
        data = full.read_bytes()
    except OSError:
        raise ContenderError("unreadable pinned source: %s" % rel) from None
    if _sha256_bytes(data) != expected:
        raise ContenderError("altered pinned source: %s" % rel)
    return data


def _exec_module(name, data, filename):
    module = types.ModuleType(name)
    module.__file__ = filename
    exec(compile(data, filename, "exec"), module.__dict__)
    return module


def load_modules(binding):
    """Load the pinned E33 modules from the verified isolated export.

    Returns ``(budget, evidence, provenance)``. Every module executes
    from the exact bytes that matched its SHA-256 pin; the ``baseline``
    package name is only borrowed for the duration of the evidence
    load and is always restored.
    """
    export = Path(binding["export"]["path"])
    if export.is_symlink() or not export.is_dir():
        raise ContenderError("export path is not a real directory")
    pins = binding["export"]["pins"]
    data = {rel: _read_pinned(export, rel, pins[rel])
            for rel in PINNED_SOURCES}
    package = types.ModuleType("baseline")
    package.__path__ = [str(export / "baseline")]
    package.lookup = _exec_module(
        "baseline.lookup", data["baseline/lookup.py"],
        str(export / "baseline" / "lookup.py"))
    borrowed = ("baseline", "baseline.lookup")
    saved = {name: sys.modules.get(name) for name in borrowed}
    sys.modules["baseline"] = package
    sys.modules["baseline.lookup"] = package.lookup
    try:
        evidence = _exec_module(
            "ab01_e35_evidence", data["evidence.py"],
            str(export / "evidence.py"))
    finally:
        for name, previous in saved.items():
            if previous is None:
                sys.modules.pop(name, None)
            else:
                sys.modules[name] = previous
    budget = _exec_module(
        "ab01_e35_budget", data["budget.py"], str(export / "budget.py"))
    for module, attribute in ((budget, "plan"),
                              (evidence, "fetch_evidence")):
        if not callable(getattr(module, attribute, None)):
            raise ContenderError("pinned module lacks %s" % attribute)
    provenance = {"modules": {rel: _sha256_bytes(data[rel])
                              for rel in PINNED_SOURCES}}
    return budget, evidence, provenance


def _checkpoint_path(directory, index, unit_id):
    return Path(directory) / ("%03d-%s%s" % (index, unit_id, CHECKPOINT_SUFFIX))


def _verified_prefix(binding):
    """Load verified contender checkpoints; refuse pending or foreign work."""
    units = binding["units"]
    directory = Path(binding["checkpoint_dir"])
    verified = []
    if not directory.is_dir():
        return verified
    for position, entry in enumerate(
            sorted(directory.glob("*" + CHECKPOINT_SUFFIX))):
        try:
            record = json.loads(entry.read_text(encoding="utf-8"))
        except (OSError, ValueError) as exc:
            raise ac.StopRun("checkpoint-unverified",
                             "unreadable checkpoint %s: %s" % (entry.name, exc))
        if not isinstance(record, dict):
            raise ac.StopRun("checkpoint-unverified",
                             "checkpoint %s is not an object" % entry.name)
        if (position >= len(units)
                or record.get("index") != position
                or record.get("unit") != units[position]["id"]):
            raise ac.StopRun("pending-work",
                             "checkpoint %s does not continue the units"
                             % entry.name)
        if record.get("verified") is not True:
            raise ac.StopRun("pending-work",
                             "checkpoint %s is not verified" % entry.name)
        if record.get("brief_sha256") != binding["brief_sha256"]:
            raise ac.StopRun("checkpoint-unverified",
                             "checkpoint %s is bound to another brief"
                             % entry.name)
        if not ac.HEX40.match(str(record.get("git_head") or "")):
            raise ac.StopRun("checkpoint-unverified",
                             "checkpoint %s lacks a verified git head"
                             % entry.name)
        spent = record.get("spent")
        if (isinstance(spent, bool) or not isinstance(spent, int)
                or spent < 0):
            raise ac.StopRun("checkpoint-unverified",
                             "checkpoint %s lacks a verified spent budget"
                             % entry.name)
        verified.append(record)
    return verified


def build_packet(binding, settings, index, unit, planning, evidence):
    """Build the real dispatch packet: bounded evidence, never unbounded."""
    packet = {
        "kind": PACKET_KIND,
        "version": PACKET_VERSION,
        "prompt": ac.PROMPT,
        "unit": {"index": index, "id": unit["id"],
                 "objective": unit["objective"],
                 "cost": unit["cost"], "durable": unit["durable"]},
        "brief_sha256": binding["brief_sha256"],
        "evidence": dict(evidence),
        "planning": dict(planning),
        "provenance": dict(binding["provenance"]),
        "workspace": dict(binding["workspace"]),
        "limits": dict(binding["limits"]),
        "policy": {"provenance": binding["policy"]["provenance"]},
        "settings": dict(settings),
    }
    packet["packet_sha256"] = ac.packet_sha256(packet)
    return packet


def _write_checkpoint(directory, index, unit, record):
    path = _checkpoint_path(directory, index, unit["id"])
    path.parent.mkdir(parents=True, exist_ok=True)
    tmp = path.parent / (path.name + ".tmp")
    tmp.write_text(json.dumps(record, sort_keys=True, indent=1),
                   encoding="utf-8")
    os.replace(str(tmp), str(path))


def run(request, transport):
    """Execute side B over the requested units with pinned planning."""
    binding = validate_request(request)
    settings = dict(request["settings"])
    budget, evidence_mod, provenance = load_modules(binding)
    binding["provenance"] = provenance
    units = binding["units"]
    ac._require_idle_workspace(binding)
    verified = _verified_prefix(binding)
    used = {"seconds": 0, "tokens": 0}
    identities = set()
    spent = 0
    for record in verified:
        spent = record["spent"]
    last_head = (verified[-1]["git_head"] if verified
                 else binding["workspace"]["head"])
    directory = Path(binding["checkpoint_dir"])
    publication = budget.PUBLICATION_COST
    if not isinstance(publication, int) or isinstance(publication, bool):
        raise ContenderError("pinned budget lacks PUBLICATION_COST")
    selected_slice = None
    slices = None
    last_evidence = None
    last_packet = None
    for index in range(len(verified), len(units)):
        unit = units[index]
        if index > 0:
            previous = units[index - 1]
            path = _checkpoint_path(directory, index - 1, previous["id"])
            try:
                record = json.loads(path.read_text(encoding="utf-8"))
            except (OSError, ValueError) as exc:
                raise ac.StopRun("checkpoint-unverified",
                                 "cannot re-read checkpoint for %s: %s"
                                 % (previous["id"], exc))
            if (not isinstance(record, dict)
                    or record.get("verified") is not True
                    or record.get("git_head") != last_head
                    or record.get("spent") != spent):
                raise ac.StopRun("checkpoint-unverified",
                                 "no verified checkpoint progress before %s"
                                 % unit["id"])
        if ac._check_budget(used, binding["limits"]):
            raise ac.StopRun("budget-exhausted",
                             "arm budget exhausted before unit %s"
                             % unit["id"])
        phases = [{"name": item["id"], "durable": item["durable"],
                   "cost": item["cost"]} for item in units[index:]]
        remaining = binding["budget"] - spent
        try:
            slices = budget.plan(phases, remaining)
        except budget.RecoveryError as exc:
            raise ac.StopRun("hold",
                             "unit %s cannot be afforded: %s"
                             % (unit["id"], exc))
        selected_slice = slices[0]
        try:
            evidence = evidence_mod.fetch_evidence(
                binding["evidence"]["artifact"],
                binding["evidence"]["evidence_id"],
                binding["evidence"]["expected_sha256"])
        except evidence_mod.EvidenceError as exc:
            raise ac.StopRun("evidence-refused",
                             "artifact evidence for %s: %s"
                             % (unit["id"], exc))
        if not isinstance(evidence, dict):
            raise ac.StopRun("evidence-refused",
                             "bounded evidence is not an object")
        planning = {"budget": binding["budget"], "spent": spent,
                    "remaining": remaining, "slices": slices,
                    "selected_slice": selected_slice}
        packet = build_packet(binding, settings, index, unit, planning,
                              evidence)
        session = transport.open_session(packet)
        identity = getattr(session, "identity", None)
        if not isinstance(identity, str) or not identity:
            raise ac.StopRun("identity-mismatch",
                             "fresh session carries no identity")
        if identity in identities:
            raise ac.StopRun("identity-mismatch",
                             "session identity reused across units")
        identities.add(identity)
        consumed = getattr(session, "consumed_packet_sha256", None)
        if consumed != packet["packet_sha256"]:
            raise ac.StopRun("packet-unconsumed",
                             "transport did not consume the dispatch packet")
        result = session.result()
        head, usage = ac._validate_result(unit, identity, result, binding,
                                          last_head)
        spent += publication + unit["cost"]
        used["seconds"] += usage["seconds"]
        used["tokens"] += usage["tokens"]
        last_evidence = {
            "evidence_id": evidence["evidence_id"],
            "source_sha256": evidence["source_sha256"],
            "encoded_bytes": evidence["encoded_bytes"]}
        last_packet = packet["packet_sha256"]
        _write_checkpoint(directory, index, unit, {
            "index": index, "unit": unit["id"],
            "brief_sha256": binding["brief_sha256"],
            "packet_sha256": packet["packet_sha256"],
            "git_head": head, "verified": True,
            "usage": dict(usage), "spent": spent,
            "slice": selected_slice, "evidence": last_evidence})
        last_head = head
        if index < len(units) - 1 and ac._check_budget(used, binding["limits"]):
            raise ac.StopRun("budget-exhausted",
                             "arm budget exhausted after unit %s"
                             % unit["id"])
    return {
        "kind": RESULT_KIND,
        "status": "complete",
        "executed": [unit["id"] for unit in units[len(verified):]],
        "verified": [unit["id"] for unit in units],
        "usage": used,
        "brief_sha256": binding["brief_sha256"],
        "budget": binding["budget"],
        "spent": spent,
        "slices": slices,
        "selected_slice": selected_slice,
        "modules": provenance["modules"],
        "evidence": last_evidence,
        "packet_sha256": last_packet,
    }
