"""E51 Kestrel project evidence (standard library only).

Candidate for V3-P004 / V3-ROAD-005. E51 adds a separate, project-backed
Kestrel entry point on top of the existing E37-E43 modules. Everything is
caller-supplied: project, lineage, head-bound contract, sourced
requirements and checks, lesson store with query and byte cap, prior and
current regression receipts with attributions, phase budgets and
verification evidence. There are no hardcoded project fixtures and no
silent defaults: every bundle key is required, and any failure HOLDs
before any transport call.

Pipeline stages, each HOLDing with zero packets opened on failure:
bundle -> identity -> assumptions -> lessons -> regressions -> planning
-> verification -> dispatch.

Identity and freshness:

- ``project_identity`` binds ``"kestrel-project/<project>/<lineage>/<head>"``
  with a 40-char lowercase hex head.
- the contract spec must declare a required ``head`` field and the
  contract record's head must equal the bundle head (stale -> HOLD); the
  record must also satisfy the spec (``kestrel_contract``).
- the lesson store must bind to the session project and lineage
  (``kestrel_lessons.bind``; foreign or stale -> HOLD).
- every verification receipt fingerprint must carry the derived policy
  identity (stale or foreign evidence -> HOLD).

Real outputs feed planning and verification: the lesson retrieval report
goes into ``kestrel_planning``; the regression comparison feeds planning
(with causes) and verification (strict test_id/red projection). Planning
must return PLAN and verification must return PLAN; anything else HOLDs
before transport.

Dispatch preserves the champion: ``kestrel_runner.kestrel_request``
injects the policy additively into a copy of the champion request; the
public ``dispatch_gate`` proves parity fields, units (objective),
permissions (limits/settings), preserved supplied prior evidence and the
kestrel block. The packet carries the actual digest and the opened
session must consume exactly that digest.

Public API (JSON-compatible and deterministic):

``project_identity(project, lineage, head)``
    Return the bound identity string; raise ``KestrelProjectError`` on
    malformed inputs.

``run_bundle(bundle, transport)``
    Validate one caller bundle and, only when every stage passes, open
    exactly one session on the injected recording transport. Returns
    ``{"status": "SENT", ...}`` with identity, policy digest, actual
    packet digest, session identity and the six module reports, or
    ``{"status": "HOLD", "stage": ..., "reasons": [...]}`` with zero
    transport calls on any failure.

``dispatch_gate(champion, dispatched)``
    Return a sorted list of parity failures between the champion request
    and the dispatched request; empty means the champion objective,
    permissions and supplied evidence are preserved.
"""
import copy
import re

import kestrel_assumptions as ka
import kestrel_contract as kc
import kestrel_lessons as kl
import kestrel_planning as kp
import kestrel_regressions as kr
import kestrel_runner as kx
import kestrel_verification as kv

__all__ = ["KestrelProjectError", "project_identity", "run_bundle",
           "dispatch_gate"]


class KestrelProjectError(ValueError):
    """Raised when a bundle, identity or session binding is malformed."""


_BUNDLE_KEYS = (
    "project", "lineage", "head", "objective",
    "requirements", "checks", "contract",
    "lesson_store", "lesson_query", "lesson_byte_cap",
    "prior_receipts", "current_receipts", "attributions",
    "phases", "budget", "overhead_cap",
    "verification", "champion_request", "workspace", "checkpoint_dir",
)
_CONTRACT_KEYS = ("spec", "record")
_VERIFICATION_KEYS = ("phase", "code", "tests", "environment",
                      "provenance", "checks", "receipts")
_PHASES = ("edit", "publish")
_HEX40 = re.compile(r"^[0-9a-f]{40}$")


def _require(condition, message):
    if not condition:
        raise KestrelProjectError(message)


def _text(value, where):
    _require(isinstance(value, str) and value != "",
             "%s must be a non-empty string" % (where,))
    return value


def _keys(value, allowed, where):
    _require(isinstance(value, dict), "%s must be an object" % (where,))
    for key in value:
        _require(key in allowed, "unknown %s key %r" % (where, key))


def _int(value, where, minimum):
    _require(isinstance(value, int) and not isinstance(value, bool)
             and value >= minimum,
             "%s must be an int >= %d" % (where, minimum))
    return value


def project_identity(project, lineage, head):
    """Bind the session identity from project, lineage and git head."""
    _text(project, "'project'")
    _text(lineage, "'lineage'")
    _require(isinstance(head, str) and _HEX40.match(head),
             "'head' must be a 40-char lowercase hex digest")
    return "kestrel-project/%s/%s/%s" % (project, lineage, head)


def _validate_bundle(bundle):
    """Validate the closed bundle grammar; return a deep copy."""
    _keys(bundle, _BUNDLE_KEYS, "bundle")
    for key in _BUNDLE_KEYS:
        _require(key in bundle, "bundle is missing %r" % (key,))
    _text(bundle["project"], "bundle 'project'")
    _text(bundle["lineage"], "bundle 'lineage'")
    _require(isinstance(bundle["head"], str)
             and _HEX40.match(bundle["head"]),
             "bundle 'head' must be a 40-char lowercase hex digest")
    _text(bundle["objective"], "bundle 'objective'")
    for key in ("requirements", "checks", "prior_receipts",
                "current_receipts", "attributions", "phases"):
        _require(isinstance(bundle[key], list),
                 "bundle %r must be a list" % (key,))
    _int(bundle["budget"], "bundle 'budget'", 0)
    _int(bundle["overhead_cap"], "bundle 'overhead_cap'", 1)
    _int(bundle["lesson_byte_cap"], "bundle 'lesson_byte_cap'", 1)
    contract = bundle["contract"]
    _keys(contract, _CONTRACT_KEYS, "bundle 'contract'")
    for key in _CONTRACT_KEYS:
        _require(key in contract, "contract is missing %r" % (key,))
    _keys(contract["spec"], ("contract", "fields", "closed", "citation"),
          "contract 'spec'")
    _require(isinstance(contract["spec"].get("fields"), dict)
             and "head" in contract["spec"]["fields"],
             "contract spec must declare a required 'head' field")
    _require(isinstance(contract["record"], dict),
             "contract 'record' must be an object")
    _require(contract["record"].get("head") == bundle["head"],
             "contract record head is stale or missing")
    _keys(bundle["lesson_query"], ("unit", "test_id"),
          "bundle 'lesson_query'")
    for key in ("unit", "test_id"):
        value = bundle["lesson_query"].get(key)
        _require(value is None or (isinstance(value, str) and value),
                 "lesson query %r must be a non-empty string or null"
                 % (key,))
    verification = bundle["verification"]
    _keys(verification, _VERIFICATION_KEYS, "bundle 'verification'")
    for key in _VERIFICATION_KEYS:
        _require(key in verification,
                 "verification is missing %r" % (key,))
    _require(verification["phase"] in _PHASES,
             "verification 'phase' must be edit or publish")
    for key in ("code", "tests", "environment", "provenance"):
        _text(verification[key], "verification %r" % (key,))
    _require(isinstance(verification["checks"], list)
             and verification["checks"],
             "verification 'checks' must be a non-empty list")
    _require(isinstance(verification["receipts"], list),
             "verification 'receipts' must be a list")
    champion = bundle["champion_request"]
    _require(isinstance(champion, dict) and champion,
             "bundle 'champion_request' must be a non-empty object")
    _require(isinstance(champion.get("units"), list) and champion["units"],
             "champion request must carry a non-empty 'units' list")
    _require(isinstance(champion.get("limits"), dict),
             "champion request must carry a 'limits' permissions dict")
    _text(bundle["workspace"], "bundle 'workspace'")
    _text(bundle["checkpoint_dir"], "bundle 'checkpoint_dir'")
    return copy.deepcopy(bundle)


def _stage_identity(bundle, identity):
    """Bind the lesson store and prove the contract is head-bound."""
    bound_store = kl.bind(bundle["lesson_store"], bundle["project"],
                          bundle["lineage"])
    report = kc.check(copy.deepcopy(bundle["contract"]["record"]),
                      bundle["contract"]["spec"])
    _require(report["ok"],
             "contract record violates the head-bound spec: %s"
             % ([error["path"] for error in report["errors"]],))
    return bound_store, report


def _stage_assumptions(bundle):
    review = ka.review(copy.deepcopy(bundle["requirements"]),
                       copy.deepcopy(bundle["checks"]))
    _require(review["ok"],
             "assumption review not ok: %r" % (review["summary"],))
    return review


def _stage_lessons(bundle, bound_store):
    retrieved = kl.retrieval(bound_store,
                             copy.deepcopy(bundle["lesson_query"]),
                             bundle["lesson_byte_cap"])
    _require(retrieved["ok"],
             "lesson retrieval overflowed the byte cap: dropped %r"
             % (retrieved["dropped"],))
    return retrieved


def _stage_regressions(bundle, bound_store):
    return kr.compare(copy.deepcopy(bundle["prior_receipts"]),
                      copy.deepcopy(bundle["current_receipts"]),
                      bound_store,
                      copy.deepcopy(bundle["attributions"]))


def _planning_projection(compare):
    """Feed the real comparison (with causes) into kestrel_planning."""
    return {"tests": [{"test_id": record["test_id"], "red": record["red"],
                       "cause": record["cause"]}
                      for record in compare["tests"]],
            "red": list(compare["red"])}


def _verification_projection(compare):
    """Strict kestrel_verification projection: test_id/red only."""
    return {"tests": [{"test_id": record["test_id"], "red": record["red"]}
                      for record in compare["tests"]],
            "red": list(compare["red"])}


def _stage_planning(bundle, retrieved, compare):
    plan = kp.plan({
        "objective": bundle["objective"],
        "phases": copy.deepcopy(bundle["phases"]),
        "costs": [],
        "budget": bundle["budget"],
        "overhead_cap": bundle["overhead_cap"],
        "lessons": retrieved,
        "regressions": _planning_projection(compare),
    })
    _require(plan["status"] == "PLAN",
             "planning status %r: %r" % (plan["status"], plan["reasons"]))
    return plan


def _stage_verification(bundle, identity, compare):
    receipts = bundle["verification"]["receipts"]
    for index, receipt in enumerate(receipts):
        fingerprint = (receipt.get("fingerprint")
                       if isinstance(receipt, dict) else None)
        policy = (fingerprint.get("policy")
                  if isinstance(fingerprint, dict) else None)
        _require(policy == identity,
                 "verification receipt %d carries stale or foreign "
                 "evidence" % (index,))
    report = kv.verify({
        "objective": bundle["objective"],
        "phase": bundle["verification"]["phase"],
        "code": bundle["verification"]["code"],
        "tests": bundle["verification"]["tests"],
        "environment": bundle["verification"]["environment"],
        "provenance": bundle["verification"]["provenance"],
        "policy": {"identity": identity},
        "checks": copy.deepcopy(bundle["verification"]["checks"]),
        "receipts": copy.deepcopy(receipts),
        "regressions": _verification_projection(compare),
    })
    _require(report["status"] == "PLAN",
             "verification status %r: %r" % (report["status"],
                                             report["reasons"]))
    return report


def _guidance(identity, review, contract_report, retrieved, compare, plan,
              verify_report):
    """One Kestrel policy dict: six real module outputs, E43 shape."""
    guidance = [
        {"module": "kestrel_assumptions", "kind": "review",
         "value": review["summary"]},
        {"module": "kestrel_contract", "kind": "contracts",
         "value": [contract_report["contract"]]},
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
         "value": {"status": verify_report["status"],
                   "verdict": verify_report["verdict"],
                   "reasons": verify_report["reasons"]}},
    ]
    return {"identity": identity, "guidance": guidance}


def dispatch_gate(champion, dispatched):
    """Parity failures between the champion and dispatched requests.

    Empty means the champion prompt, brief, settings, limits, units
    (objective), supplied prior evidence and the additive kestrel block
    are all preserved.
    """
    if not isinstance(champion, dict) or not isinstance(dispatched, dict):
        return ["dispatch gate requires two request objects"]
    failures = []
    for field in kx.PARITY_FIELDS:
        if champion.get(field) != dispatched.get(field):
            failures.append("parity field %r differs" % (field,))
    if champion.get("units") != dispatched.get("units"):
        failures.append("champion units (objective) not preserved")
    supplied = list(champion.get("prior_evidence") or [])
    evidence = list(dispatched.get("prior_evidence") or [])
    if evidence[:len(supplied)] != supplied:
        failures.append("supplied prior evidence not preserved")
    block = evidence[len(supplied):]
    kestrel_block = [entry for entry in block
                     if isinstance(entry, dict)
                     and entry.get("kind") == kx.KESTREL_ENTRY_KIND]
    if not kestrel_block:
        failures.append("kestrel prior evidence missing")
    if (dispatched.get("policy") or {}).get("provenance") \
            != kx.KESTREL_PROVENANCE:
        failures.append("kestrel policy provenance missing")
    return sorted(failures)


def _hold(stage, reasons):
    return {"status": "HOLD", "stage": stage, "reasons": sorted(set(reasons))}


def _run_stages(prepared):
    """Run bundle stages in order; each failure HOLDs with its stage name."""
    identity = project_identity(prepared["project"], prepared["lineage"],
                                prepared["head"])
    results = {}

    def stage_identity():
        bound_store, contract_report = _stage_identity(prepared, identity)
        results["bound_store"] = bound_store
        results["contract_report"] = contract_report
        return contract_report

    def stage_lessons():
        return _stage_lessons(prepared, results["bound_store"])

    def stage_regressions():
        return _stage_regressions(prepared, results["bound_store"])

    steps = (
        ("identity", stage_identity),
        ("assumptions", lambda: _stage_assumptions(prepared)),
        ("lessons", stage_lessons),
        ("regressions", stage_regressions),
    )
    try:
        for stage, step in steps:
            try:
                results[stage] = step()
            except ValueError as exc:
                return None, stage, [str(exc)]
    except (TypeError, AttributeError, KeyError) as exc:
        return None, "bundle", [f"invalid stage input: {exc}"]
    results["identity"] = identity
    try:
        results["planning"] = _stage_planning(
            prepared, results["lessons"], results["regressions"])
    except ValueError as exc:
        return None, "planning", [str(exc)]
    except (TypeError, AttributeError, KeyError) as exc:
        return None, "planning", [f"invalid planning input: {exc}"]
    try:
        results["verification"] = _stage_verification(
            prepared, identity, results["regressions"])
    except ValueError as exc:
        return None, "verification", [str(exc)]
    except (TypeError, AttributeError, KeyError) as exc:
        return None, "verification", [f"invalid verification input: {exc}"]
    return results, None, []


def run_bundle(bundle, transport):
    """Run one head-bound Kestrel project flow; return HOLD on failure."""
    try:
        prepared = _validate_bundle(bundle)
    except ValueError as exc:
        return _hold("bundle", [str(exc)])
    except (TypeError, AttributeError, KeyError) as exc:
        return _hold("bundle", [f"invalid bundle shape: {exc}"])

    results, stage, reasons = _run_stages(prepared)
    if stage is not None:
        return _hold(stage, reasons)
    identity = results["identity"]
    assumptions = results["assumptions"]
    lessons = results["lessons"]
    regressions = results["regressions"]
    planning = results["planning"]
    verification = results["verification"]

    if not callable(getattr(transport, "open_session", None)):
        return _hold("dispatch", ["transport.open_session missing"])

    policy = _guidance(identity, assumptions, results["contract_report"],
                       lessons, regressions, planning, verification)
    try:
        dispatched = kx.kestrel_request(prepared["champion_request"], policy,
                                        prepared["workspace"],
                                        prepared["checkpoint_dir"])
    except (ValueError, TypeError, AttributeError, KeyError) as exc:
        return _hold("dispatch", [f"champion request rejected: {exc}"])

    failures = dispatch_gate(prepared["champion_request"], dispatched)
    if failures:
        return _hold("dispatch", failures)

    body = {
        "kind": "kestrel-project-dispatch",
        "identity": identity,
        "objective": prepared["objective"],
        "policy_sha256": kx.canonical_sha256(policy),
        "request": dispatched,
    }
    packet = dict(body)
    packet["packet_sha256"] = kx.canonical_sha256(body)

    session = transport.open_session(packet)
    consumed = getattr(session, "consumed_packet_sha256", None)
    if (not isinstance(getattr(session, "identity", None), str)
            or not session.identity
            or consumed != packet["packet_sha256"]):
        return _hold("dispatch", ["session did not consume the exact packet"])

    return {
        "status": "SENT",
        "identity": identity,
        "project": prepared["project"],
        "lineage": prepared["lineage"],
        "head": prepared["head"],
        "policy_sha256": kx.canonical_sha256(policy),
        "packet_sha256": packet["packet_sha256"],
        "session_identity": session.identity,
        "reports": {
            "assumptions": assumptions,
            "lessons": lessons,
            "regressions": regressions,
            "planning": planning,
            "verification": verification,
            "dispatch_gate": {"failures": []},
        },
    }
