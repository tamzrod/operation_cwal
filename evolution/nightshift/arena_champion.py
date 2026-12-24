"""E34 Frozen champion execution for the Mini Job Queue (AB01 side A).

A reusable, offline, fail-closed runner that drives the frozen champion
— the Night Shift OpenCode build workflow — against a fresh isolated
project governed by the unchanged Mini Job Queue brief. The owner
injects a transport that opens a fresh OpenCode build session per
verified unit and supplies the verified Git results; this module never
calls a model or a service, never imports candidate or exporter code,
and never touches the network.

Frozen champion behavior enforced here:

* Fresh OpenCode build session per verified unit — the transport is
  asked for exactly one session per unit, session identities must be
  unique, and a reused or missing identity stops the run.
* Literal ``operation cwal`` prompt — the dispatch packet always
  carries PROMPT verbatim; a request that tries to replace it is
  rejected before any session is opened.
* Original brief unchanged — the brief is bound by its exact SHA-256;
  a request whose brief text does not match the frozen hash, or whose
  brief or settings are not marked frozen, is rejected.
* Sequential local checkpoints — each verified unit writes one local
  checkpoint file in unit order, and verified checkpoint progress is
  required before the runner advances to the next unit.
* No candidate imports — only the Python standard library is imported.

The dispatch packet carries the current work, all supplied prior
evidence, the exact brief hash, the workspace binding, the limits and
the policy provenance. The injected transport must consume that packet:
a session that does not report the exact packet hash it consumed stops
the run.

A run stops (StopRun) on unknown effects, active or pending work,
mismatched identity or exhausted budgets, and on an unconsumed packet
or unverified checkpoint progress. Standard library only.

CLI — documented JSON stdin/stdout entry point::

    python3 -B arena_champion.py < request.json

The stdin JSON is ``{"request": {...}}``. The CLI never opens a
session: it validates the request, inspects the workspace binding and
the local checkpoint store, and prints the next action — either the
dispatch packet for the next unit without verified checkpoint
progress, or ``complete`` when every unit is verified. A stop or an
invalid request prints a ``stop``/``error`` verdict and exits non-zero.
"""
import hashlib
import json
import os
import re
import subprocess
import sys
from pathlib import Path

PROMPT = "operation cwal"
PACKET_KIND = "ab01-champion-dispatch"
PACKET_VERSION = 1
RESULT_KIND = "ab01-champion-result"
NEXT_KIND = "ab01-next-action"
CHECKPOINT_SUFFIX = ".checkpoint.json"
HEX40 = re.compile(r"^[0-9a-f]{40}$")
UNIT_ID = re.compile(r"^[A-Za-z0-9._-]+$")
KNOWN_EFFECTS = frozenset(
    ("file-write", "file-create", "git-commit", "checkpoint",
     "test-run", "session-log"))


class ChampionError(RuntimeError):
    """The champion runner refused the request or the run state."""


class RequestError(ChampionError):
    """The request does not satisfy the frozen champion contract."""


class StopRun(ChampionError):
    """The run must stop; reason names the frozen stop condition."""

    def __init__(self, reason, detail):
        super().__init__("%s: %s" % (reason, detail))
        self.reason = reason
        self.detail = detail


def _git(path, *args, allowed=(0,)):
    done = subprocess.run(["git", "-C", str(path), *args],
                          check=False, capture_output=True, text=True)
    if done.returncode not in allowed:
        raise ChampionError("git %s failed in %s: %s"
                            % (" ".join(args), path, done.stderr.strip()))
    return done.stdout


def _sha256_text(text):
    return hashlib.sha256(text.encode("utf-8")).hexdigest()


def _canonical_bytes(obj):
    return json.dumps(obj, sort_keys=True,
                      separators=(",", ":")).encode("utf-8")


def packet_sha256(packet):
    """Exact hash of a dispatch packet, excluding the hash field."""
    body = {k: v for k, v in packet.items() if k != "packet_sha256"}
    return hashlib.sha256(_canonical_bytes(body)).hexdigest()


def validate_request(request):
    """Validate the frozen champion contract; return a normalized binding."""
    if not isinstance(request, dict):
        raise RequestError("request must be a JSON object")
    brief = request.get("brief")
    if not isinstance(brief, dict):
        raise RequestError("request.brief is required")
    if brief.get("frozen") is not True:
        raise RequestError("brief must be frozen")
    text = brief.get("text")
    if not isinstance(text, str) or not text:
        raise RequestError("brief.text must be a nonempty string")
    frozen_hash = brief.get("sha256")
    if not isinstance(frozen_hash, str):
        raise RequestError("brief.sha256 is required")
    if _sha256_text(text) != frozen_hash:
        raise RequestError("brief text does not match the frozen hash")
    settings = request.get("settings")
    if not isinstance(settings, dict) or settings.get("frozen") is not True:
        raise RequestError("settings must be a frozen object")
    if "prompt" in request and request["prompt"] != PROMPT:
        raise RequestError("the champion prompt is frozen")
    units = request.get("units")
    if not isinstance(units, list) or not units:
        raise RequestError("request.units is required")
    seen = set()
    for unit in units:
        if not isinstance(unit, dict):
            raise RequestError("each unit must be an object")
        uid = unit.get("id")
        if (not isinstance(uid, str) or not UNIT_ID.match(uid)
                or uid in seen):
            raise RequestError("unit ids must be unique safe tokens")
        objective = unit.get("objective")
        if not isinstance(objective, str) or not objective:
            raise RequestError("unit.objective is required")
        seen.add(uid)
    workspace = request.get("workspace")
    if not isinstance(workspace, dict):
        raise RequestError("request.workspace is required")
    path = workspace.get("path")
    if not isinstance(path, str) or not path:
        raise RequestError("workspace.path is required")
    root = Path(path).resolve()
    if not root.is_dir():
        raise RequestError("workspace path must exist")
    _git(root, "rev-parse", "--is-inside-work-tree")
    limits = request.get("limits")
    if not isinstance(limits, dict):
        raise RequestError("request.limits is required")
    for key in ("minutes", "tokens"):
        value = limits.get(key)
        if (isinstance(value, bool) or not isinstance(value, (int, float))
                or value <= 0):
            raise RequestError("limits.%s must be positive" % key)
    policy = request.get("policy")
    if (not isinstance(policy, dict)
            or not isinstance(policy.get("provenance"), str)
            or not policy["provenance"]):
        raise RequestError("policy.provenance is required")
    prior_evidence = request.get("prior_evidence", [])
    if not isinstance(prior_evidence, list):
        raise RequestError("prior_evidence must be a list")
    checkpoint_dir = request.get("checkpoint_dir")
    if checkpoint_dir is None:
        checkpoint_dir = str(root / ".arena" / "checkpoints")
    elif not isinstance(checkpoint_dir, str) or not checkpoint_dir:
        raise RequestError("checkpoint_dir must be a nonempty string")
    head = _git(root, "rev-parse", "--verify", "--quiet", "HEAD",
                allowed=(0, 1)).strip() or None
    return {
        "brief_sha256": frozen_hash,
        "units": [dict(unit) for unit in units],
        "workspace": {"path": str(root), "head": head},
        "limits": {"minutes": limits["minutes"], "tokens": limits["tokens"]},
        "policy": {"provenance": policy["provenance"]},
        "prior_evidence": list(prior_evidence),
        "checkpoint_dir": str(Path(checkpoint_dir).resolve()),
    }


def _checkpoint_path(directory, index, unit_id):
    return Path(directory) / ("%03d-%s%s" % (index, unit_id, CHECKPOINT_SUFFIX))


def _verified_prefix(binding, brief_sha256):
    """Load verified checkpoint records; refuse pending or foreign work."""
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
            raise StopRun("checkpoint-unverified",
                          "unreadable checkpoint %s: %s" % (entry.name, exc))
        if not isinstance(record, dict):
            raise StopRun("checkpoint-unverified",
                          "checkpoint %s is not an object" % entry.name)
        if (position >= len(units)
                or record.get("index") != position
                or record.get("unit") != units[position]["id"]):
            raise StopRun("pending-work",
                          "checkpoint %s does not continue the units"
                          % entry.name)
        if record.get("verified") is not True:
            raise StopRun("pending-work",
                          "checkpoint %s is not verified" % entry.name)
        if record.get("brief_sha256") != brief_sha256:
            raise StopRun("checkpoint-unverified",
                          "checkpoint %s is bound to another brief"
                          % entry.name)
        if not HEX40.match(str(record.get("git_head") or "")):
            raise StopRun("checkpoint-unverified",
                          "checkpoint %s lacks a verified git head"
                          % entry.name)
        verified.append(record)
    return verified


def build_packet(binding, settings, index, unit, prior_evidence,
                 collected_evidence):
    """Build the real dispatch packet for one unit of current work."""
    packet = {
        "kind": PACKET_KIND,
        "version": PACKET_VERSION,
        "prompt": PROMPT,
        "unit": {"index": index, "id": unit["id"],
                 "objective": unit["objective"]},
        "brief_sha256": binding["brief_sha256"],
        "prior_evidence": list(prior_evidence) + list(collected_evidence),
        "workspace": dict(binding["workspace"]),
        "limits": dict(binding["limits"]),
        "policy": {"provenance": binding["policy"]["provenance"]},
        "settings": dict(settings),
    }
    packet["packet_sha256"] = packet_sha256(packet)
    return packet


def _require_idle_workspace(binding):
    status = _git(binding["workspace"]["path"], "status", "--porcelain")
    if status.strip():
        raise StopRun("active-work",
                      "workspace has uncommitted or untracked work")


def _check_budget(used, limits):
    return (used["seconds"] >= limits["minutes"] * 60
            or used["tokens"] >= limits["tokens"])


def _validate_result(unit, session_identity, result, binding, last_head):
    """Validate an owner-supplied session result; return (head, usage)."""
    if not isinstance(result, dict):
        raise StopRun("identity-mismatch", "session result is not an object")
    identity = result.get("identity")
    if not isinstance(identity, str) or not identity:
        raise StopRun("identity-mismatch", "result carries no identity")
    if identity != session_identity:
        raise StopRun("identity-mismatch",
                      "result identity does not match the fresh session")
    effects = result.get("effects")
    if not isinstance(effects, list):
        raise StopRun("unknown-effects", "session effects must be a list")
    root = Path(binding["workspace"]["path"])
    for effect in effects:
        if not isinstance(effect, dict):
            raise StopRun("unknown-effects", "effect must be an object")
        kind = effect.get("kind")
        if kind not in KNOWN_EFFECTS:
            raise StopRun("unknown-effects",
                          "unknown effect kind %r" % (kind,))
        path = effect.get("path")
        if path is not None:
            resolved = Path(str(path)).resolve()
            if resolved != root and root not in resolved.parents:
                raise StopRun("unknown-effects",
                              "effect path escapes the workspace binding")
    git_result = result.get("git")
    if not isinstance(git_result, dict):
        raise StopRun("checkpoint-unverified", "no verified git result")
    head = git_result.get("head")
    if not isinstance(head, str) or not HEX40.match(head):
        raise StopRun("checkpoint-unverified",
                      "verified git result lacks a head")
    if head == last_head:
        raise StopRun("checkpoint-unverified",
                      "verified git result shows no progress")
    bound = git_result.get("workspace")
    if bound is not None and str(bound) != binding["workspace"]["path"]:
        raise StopRun("checkpoint-unverified",
                      "git result is bound to another workspace")
    usage = result.get("usage")
    if not isinstance(usage, dict):
        raise StopRun("budget-exhausted", "session usage is missing")
    for key in ("seconds", "tokens"):
        value = usage.get(key)
        if isinstance(value, bool) or not isinstance(value, int) or value < 0:
            raise StopRun("budget-exhausted",
                          "invalid usage field %s" % key)
    checkpoint = result.get("checkpoint")
    if not isinstance(checkpoint, dict):
        raise StopRun("checkpoint-unverified", "checkpoint record missing")
    if (checkpoint.get("unit") != unit["id"]
            or checkpoint.get("verified") is not True
            or checkpoint.get("git_head") != head):
        raise StopRun("checkpoint-unverified",
                      "checkpoint progress is not verified")
    return head, usage


def _write_checkpoint(directory, index, unit, record):
    path = _checkpoint_path(directory, index, unit["id"])
    path.parent.mkdir(parents=True, exist_ok=True)
    tmp = path.parent / (path.name + ".tmp")
    tmp.write_text(json.dumps(record, sort_keys=True, indent=1),
                   encoding="utf-8")
    os.replace(str(tmp), str(path))


def run(request, transport):
    """Execute the frozen champion workflow over the requested units."""
    binding = validate_request(request)
    settings = dict(request["settings"])
    units = binding["units"]
    _require_idle_workspace(binding)
    verified = _verified_prefix(binding, binding["brief_sha256"])
    directory = Path(binding["checkpoint_dir"])
    used = {"seconds": 0, "tokens": 0}
    identities = set()
    collected = [record["evidence"] for record in verified
                 if isinstance(record.get("evidence"), dict)]
    last_head = (verified[-1]["git_head"] if verified
                 else binding["workspace"]["head"])
    for index in range(len(verified), len(units)):
        unit = units[index]
        if index > 0:
            previous = units[index - 1]
            path = _checkpoint_path(directory, index - 1, previous["id"])
            try:
                record = json.loads(path.read_text(encoding="utf-8"))
            except (OSError, ValueError) as exc:
                raise StopRun("checkpoint-unverified",
                              "cannot re-read checkpoint for %s: %s"
                              % (previous["id"], exc))
            if (not isinstance(record, dict)
                    or record.get("verified") is not True
                    or record.get("git_head") != last_head):
                raise StopRun("checkpoint-unverified",
                              "no verified checkpoint progress before %s"
                              % unit["id"])
        if _check_budget(used, binding["limits"]):
            raise StopRun("budget-exhausted",
                          "arm budget exhausted before unit %s" % unit["id"])
        packet = build_packet(binding, settings, index, unit,
                              binding["prior_evidence"], collected)
        session = transport.open_session(packet)
        identity = getattr(session, "identity", None)
        if not isinstance(identity, str) or not identity:
            raise StopRun("identity-mismatch",
                          "fresh session carries no identity")
        if identity in identities:
            raise StopRun("identity-mismatch",
                          "session identity reused across units")
        identities.add(identity)
        consumed = getattr(session, "consumed_packet_sha256", None)
        if consumed != packet["packet_sha256"]:
            raise StopRun("packet-unconsumed",
                          "transport did not consume the dispatch packet")
        result = session.result()
        head, usage = _validate_result(unit, identity, result, binding,
                                       last_head)
        evidence = {"unit": unit["id"], "index": index,
                    "packet_sha256": packet["packet_sha256"],
                    "git_head": head, "usage": dict(usage),
                    "effects": result.get("effects")}
        _write_checkpoint(directory, index, unit, {
            "index": index, "unit": unit["id"],
            "brief_sha256": binding["brief_sha256"],
            "packet_sha256": packet["packet_sha256"],
            "git_head": head, "verified": True,
            "usage": dict(usage), "evidence": evidence})
        collected.append(evidence)
        used["seconds"] += usage["seconds"]
        used["tokens"] += usage["tokens"]
        last_head = head
        if index < len(units) - 1 and _check_budget(used, binding["limits"]):
            raise StopRun("budget-exhausted",
                          "arm budget exhausted after unit %s" % unit["id"])
    return {
        "kind": RESULT_KIND,
        "status": "complete",
        "executed": [unit["id"] for unit in units[len(verified):]],
        "verified": [unit["id"] for unit in units],
        "usage": used,
        "brief_sha256": binding["brief_sha256"],
    }


def next_action(request):
    """Compute the next dispatch action without opening any session."""
    binding = validate_request(request)
    _require_idle_workspace(binding)
    verified = _verified_prefix(binding, binding["brief_sha256"])
    units = binding["units"]
    if len(verified) >= len(units):
        return {"kind": NEXT_KIND, "action": "complete",
                "verified_units": len(verified)}
    index = len(verified)
    unit = units[index]
    collected = [record["evidence"] for record in verified
                 if isinstance(record.get("evidence"), dict)]
    packet = build_packet(binding, dict(request["settings"]), index, unit,
                          binding["prior_evidence"], collected)
    return {"kind": NEXT_KIND, "action": "dispatch",
            "unit": {"index": index, "id": unit["id"],
                     "objective": unit["objective"]},
            "dispatch": packet,
            "dispatch_sha256": packet["packet_sha256"]}


def main(argv=None):
    """JSON stdin/stdout CLI for the next champion action."""
    args = list(sys.argv[1:] if argv is None else argv)
    if args and args[0] in ("--help", "-h"):
        print("usage: python3 -B arena_champion.py < request.json")
        print('stdin JSON: {"request": {...}}; stdout JSON: next action.')
        return 0
    if args:
        print(json.dumps({"kind": NEXT_KIND, "action": "error",
                          "error": "unexpected arguments"}))
        return 2
    try:
        payload = json.loads(sys.stdin.read())
    except ValueError as exc:
        print(json.dumps({"kind": NEXT_KIND, "action": "error",
                          "error": "stdin is not valid JSON: %s" % exc}))
        return 2
    request = payload.get("request") if isinstance(payload, dict) else None
    if not isinstance(request, dict):
        print(json.dumps({"kind": NEXT_KIND, "action": "error",
                          "error": 'expected {"request": {...}}'}))
        return 2
    try:
        verdict = next_action(request)
    except StopRun as stop:
        verdict = {"kind": NEXT_KIND, "action": "stop",
                   "reason": stop.reason, "detail": stop.detail}
        code = 2
    except ChampionError as exc:
        verdict = {"kind": NEXT_KIND, "action": "error", "error": str(exc)}
        code = 2
    else:
        code = 0
    print(json.dumps(verdict, sort_keys=True))
    return code


if __name__ == "__main__":
    sys.exit(main())