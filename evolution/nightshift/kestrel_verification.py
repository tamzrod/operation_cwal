"""E42 Kestrel verification policy (standard library only).

Candidate for V3-P004 / V3-ROAD-005. E41 planned the work; this module
selects the verification that guards it: focused feedback while
editing, the mandatory full suite at publication, and explicit
negative controls. A receipt may replace a command run only when code,
tests, environment, command, policy and provenance are all identical.

Deterministic rules:

- Edit phase allows a focused suite: the checks flagged ``focused``
  plus every check targeting a red signal from regression evidence.
  Publication selects the full suite; a focused-only request cannot
  hide checks from the publication gate.
- A receipt is reused only when it is verified, cites at least one
  piece of evidence, its status is ``pass`` and its fingerprint equals
  the current code, tests, environment, command, policy and provenance
  exactly. Any mismatch, missing result, unverified receipt, missing
  evidence or duplicate receipt for one check invalidates reuse: the
  check runs again.
- Inherited red is never turned into pass. A red signal keeps its
  checks selected, blocks receipt reuse for the checks that target it
  (fresh evidence is required) and HOLDs the release verdict with
  ``inherited_red``; a red signal no check targets HOLDs with
  ``uncovered_red``.
- Negative controls are explicit: at least one selected check must be
  flagged ``control`` or the publication verdict HOLDs with
  ``missing_negative_controls``.
- Duplicate commands avoided are counted from receipts alone. Cost
  figures stay labelled estimates; no speed or cost claims are made.

Public API (JSON-compatible and deterministic):

``verify(request)``
    Validate and select; return a report with ``status`` ("PLAN" or
    "HOLD"), ``phase``, ``verdict``, ``reasons``, ``selection``,
    ``records``, ``counts``, ``estimates``, ``avoided``, ``red_signals``
    and ``guidance``. Raises ``VerificationError`` on malformed
    grammar; never mutates the request.

``guidance(report)``
    Render deterministic model-visible guidance from a report.

Grammar (all objects JSON-compatible):

    request: {"objective": <non-empty str>,
              "phase": "edit"|"publish",
              "code": <non-empty str>,
              "tests": <non-empty str>,
              "environment": <non-empty str>,
              "provenance": <non-empty str>,
              "policy": {"identity": <non-empty str>},
              "checks": <non-empty list of check records>,
              "receipts": <list of receipt records or null, default []>,
              "regressions": <regression report or null>}
    check: {"id": <non-empty unique str>,
            "command": <non-empty unique str>,
            "cost": <int >= 0 estimate>,
            "focused": bool,
            "control": bool,
            "targets": <list of unique test ids, may be empty>}
    receipt: {"check_id": <non-empty str>,
              "status": "pass"|"fail",
              "verified": bool,
              "evidence": <list of unique non-empty citations, may be
              empty>,
              "fingerprint": {"code": <non-empty str>,
                              "tests": <non-empty str>,
                              "environment": <non-empty str>,
                              "command": <non-empty str>,
                              "policy": <non-empty str>,
                              "provenance": <non-empty str>}}
    regression report: {"tests": <list of {"test_id": <non-empty str>,
                        "red": bool}>, "red": <list of unique str>}

Unknown keys are rejected everywhere. Receipts may name a check
absent from the request (ignored, never selected); duplicates for one
check invalidate reuse for that check.
"""

from __future__ import annotations

__all__ = ["VerificationError", "verify", "guidance"]

_REQUEST_KEYS = ("objective", "phase", "code", "tests", "environment",
                 "provenance", "policy", "checks", "receipts", "regressions")
_CHECK_KEYS = ("id", "command", "cost", "focused", "control", "targets")
_RECEIPT_KEYS = ("check_id", "status", "verified", "evidence", "fingerprint")
_FINGERPRINT_KEYS = ("code", "tests", "environment", "command", "policy",
                     "provenance")
_PHASES = ("edit", "publish")
_STATUSES = ("pass", "fail")


class VerificationError(ValueError):
    """Raised when a request, check, receipt or report is malformed."""


def _require(condition, message):
    if not condition:
        raise VerificationError(message)


def _keys(value, allowed, where):
    _require(isinstance(value, dict), where + " must be an object")
    for key in value:
        _require(key in allowed, "unknown %s key %r" % (where, key))


def _text(value, where):
    _require(isinstance(value, str) and value != "",
             where + " must be a non-empty string")
    return value


def _int(value, where, minimum=0):
    _require(isinstance(value, int) and not isinstance(value, bool)
             and value >= minimum,
             "%s must be an int >= %d" % (where, minimum))
    return value


def _bool(value, where):
    _require(isinstance(value, bool), where + " must be a bool")
    return value


def _citations(value, where, allow_empty=False):
    _require(isinstance(value, list), where + " must be a list")
    if not allow_empty:
        _require(len(value) > 0, where + " must not be empty")
    seen = set()
    for item in value:
        _text(item, where + " entry")
        _require(item not in seen, "duplicate citation in " + where)
        seen.add(item)
    return list(value)


def _compile_check(check, index):
    where = "check %d" % index
    _keys(check, _CHECK_KEYS, where)
    for key in ("id", "command", "cost", "focused", "control", "targets"):
        _require(key in check, "%s is missing %r" % (where, key))
    _text(check["id"], where + " 'id'")
    _text(check["command"], where + " 'command'")
    _int(check["cost"], where + " 'cost'")
    _bool(check["focused"], where + " 'focused'")
    _bool(check["control"], where + " 'control'")
    targets = _citations(check["targets"], where + " 'targets'",
                         allow_empty=True)
    return {"id": check["id"], "command": check["command"],
            "cost": check["cost"], "focused": check["focused"],
            "control": check["control"], "targets": targets}


def _compile_fingerprint(fingerprint, where):
    _keys(fingerprint, _FINGERPRINT_KEYS, where)
    for key in _FINGERPRINT_KEYS:
        _text(fingerprint.get(key), "%s %r" % (where, key))
    return {key: fingerprint[key] for key in _FINGERPRINT_KEYS}


def _compile_receipt(receipt, index):
    where = "receipt %d" % index
    _keys(receipt, _RECEIPT_KEYS, where)
    for key in _RECEIPT_KEYS:
        _require(key in receipt, "%s is missing %r" % (where, key))
    _text(receipt["check_id"], where + " 'check_id'")
    _require(receipt["status"] in _STATUSES,
             "%s: unknown status %r" % (where, receipt["status"]))
    _bool(receipt["verified"], where + " 'verified'")
    evidence = _citations(receipt.get("evidence"), where + " 'evidence'",
                          allow_empty=True)
    fingerprint = _compile_fingerprint(receipt["fingerprint"],
                                       where + " 'fingerprint'")
    return {"check_id": receipt["check_id"], "status": receipt["status"],
            "verified": receipt["verified"], "evidence": evidence,
            "fingerprint": fingerprint}


def _check_regressions(report):
    _require(isinstance(report, dict),
             "'regressions' must be an object or null")
    for key in ("tests", "red"):
        _require(key in report, "regression report is missing %r" % (key,))
    tests = report["tests"]
    _require(isinstance(tests, list), "regression 'tests' must be a list")
    seen = set()
    red_ids = []
    for index, entry in enumerate(tests):
        where = "regression test %d" % index
        _keys(entry, ("test_id", "red"), where)
        _require("test_id" in entry and "red" in entry,
                 "%s is missing keys" % where)
        test_id = _text(entry["test_id"], where + " 'test_id'")
        _require(test_id not in seen,
                 "duplicate regression test %r" % (test_id,))
        seen.add(test_id)
        _bool(entry["red"], where + " 'red'")
        if entry["red"]:
            red_ids.append(test_id)
    declared = _citations(report["red"], "regression 'red'",
                          allow_empty=True)
    red = sorted(set(red_ids) | set(declared))
    return {"tests": sorted(seen), "red": red}


def _receipt_action(receipts, current):
    """Return (action, invalidation reasons) for one selected check."""
    if not receipts:
        return "run", []
    if len(receipts) > 1:
        return "run", ["duplicate_receipt"]
    receipt = receipts[0]
    reasons = []
    if not receipt["verified"]:
        reasons.append("unverified")
    if not receipt["evidence"]:
        reasons.append("missing_evidence")
    if receipt["status"] != "pass":
        reasons.append("not_passed")
    for key in _FINGERPRINT_KEYS:
        if receipt["fingerprint"][key] != current[key]:
            reasons.append("mismatch_" + key)
    if reasons:
        return "run", sorted(set(reasons))
    return "reuse", []


def _escape(text):
    return (text.replace("\\", "\\\\").replace("\n", "\\n")
            .replace("\r", "\\r").replace("\x00", "\\0"))


def _render(objective, phase, status, verdict, reasons, selected, records,
            counts, red_signals):
    lines = ["Verification plan for objective: %s" % _escape(objective),
             "phase=%s status=%s verdict=%s reasons=%s"
             % (phase, status, verdict, ", ".join(reasons) or "-")]
    to_run = [record["id"] for record in records
              if record["action"] == "run"]
    lines.append("- selected: %d of %d; reuse %d, run %d"
                 % (len(selected), counts["checks"], counts["reuse"],
                    counts["run"]))
    lines.append("- run now: %s" % (", ".join(to_run) or "-"))
    reuse = [record["id"] for record in records if record["action"] == "reuse"]
    lines.append("- reused receipts: %s" % (", ".join(reuse) or "-"))
    if red_signals:
        lines.append("- inherited red: %s (never turned into pass)"
                     % ", ".join(_escape(item) for item in red_signals))
    controls = [record["id"] for record in records
                if record["control"] and record["selected"]]
    lines.append("- negative controls: %s" % (", ".join(controls) or "-"))
    lines.append("- avoided %d duplicate command run(s); estimates only, "
                 "no speed or cost claims" % counts["avoided"])
    return "\n".join(lines)


def verify(request):
    """Validate one verification request and return its report."""
    _keys(request, _REQUEST_KEYS, "request")
    for key in _REQUEST_KEYS:
        _require(key in request, "request is missing %r" % (key,))
    objective = _text(request["objective"], "request 'objective'")
    phase = request["phase"]
    _require(phase in _PHASES, "request 'phase' must be edit or publish")
    current = {"code": _text(request["code"], "request 'code'"),
               "tests": _text(request["tests"], "request 'tests'"),
               "environment": _text(request["environment"],
                                    "request 'environment'"),
               "provenance": _text(request["provenance"],
                                   "request 'provenance'")}
    policy = request["policy"]
    _keys(policy, ("identity",), "request 'policy'")
    _require("identity" in policy, "policy is missing 'identity'")
    policy_identity = _text(policy["identity"], "policy 'identity'")
    current["policy"] = policy_identity

    raw_checks = request["checks"]
    _require(isinstance(raw_checks, list) and raw_checks,
             "'checks' must be a non-empty list")
    checks = []
    ids = set()
    commands = set()
    for index, raw in enumerate(raw_checks):
        check = _compile_check(raw, index)
        _require(check["id"] not in ids, "duplicate check id %r"
                 % (check["id"],))
        _require(check["command"] not in commands,
                 "duplicate check command %r" % (check["command"],))
        ids.add(check["id"])
        commands.add(check["command"])
        checks.append(check)

    raw_receipts = request["receipts"]
    if raw_receipts is None:
        raw_receipts = []
    _require(isinstance(raw_receipts, list), "'receipts' must be a list")
    receipts = [_compile_receipt(item, index)
                for index, item in enumerate(raw_receipts)]
    by_check = {}
    for receipt in receipts:
        by_check.setdefault(receipt["check_id"], []).append(receipt)

    regressions = (_check_regressions(request["regressions"])
                   if request["regressions"] is not None else None)
    red_signals = regressions["red"] if regressions else []

    if phase == "publish":
        selected = list(checks)
    else:
        selected = []
        for check in checks:
            if check["focused"] or any(target in red_signals
                                       for target in check["targets"]):
                selected.append(check)

    records = []
    for check in checks:
        chosen = check in selected
        action, invalid = ("-", [])
        if chosen:
            current_check = dict(current)
            current_check["command"] = check["command"]
            action, invalid = _receipt_action(
                by_check.get(check["id"], []), current_check)
            if action == "reuse" and any(target in red_signals
                                         for target in check["targets"]):
                action = "run"
                invalid = sorted(set(invalid) | {"inherited_red"})
        records.append({"id": check["id"], "command": check["command"],
                        "cost": check["cost"], "focused": check["focused"],
                        "control": check["control"],
                        "targets": list(check["targets"]),
                        "selected": chosen, "action": action,
                        "invalidation": invalid})

    reuse = [record for record in records if record["action"] == "reuse"]
    run = [record for record in records if record["action"] == "run"]
    controls = [record for record in records if record["control"]
                and record["selected"]]
    red_targeted = sorted({target for record in records if record["selected"]
                           for target in record["targets"]
                           if target in red_signals})
    uncovered = sorted(set(red_signals) - set(red_targeted))

    reasons = []
    if uncovered:
        reasons.append("uncovered_red")
    if red_signals:
        reasons.append("inherited_red")
    if phase == "publish" and not controls:
        reasons.append("missing_negative_controls")
    status = "HOLD" if reasons else "PLAN"

    counts = {"checks": len(checks), "selected": len(selected),
              "reuse": len(reuse), "run": len(run),
              "avoided": len(reuse), "controls": len(controls)}
    estimates = {"run": sum(record["cost"] for record in run),
                 "selected": sum(record["cost"] for record in selected)}
    verdict = ("HOLD" if reasons else
               ("READY" if phase == "publish" else "EDIT_FEEDBACK"))

    return {
        "status": status,
        "phase": phase,
        "verdict": verdict,
        "reasons": sorted(reasons),
        "objective": objective,
        "selection": [record["id"] for record in selected],
        "records": records,
        "counts": counts,
        "estimates": estimates,
        "avoided": {"commands": len(reuse),
                    "ids": sorted(record["id"] for record in reuse),
                    "claims": "no speed or cost claims"},
        "red_signals": red_signals,
        "uncovered_red": uncovered,
        "guidance": _render(objective, phase, status, verdict,
                            sorted(reasons), selected, records, counts,
                            red_signals),
    }


def guidance(report):
    """Render deterministic model-visible guidance from a report."""
    _require(isinstance(report, dict), "report must be an object")
    _require("guidance" in report, "report is missing 'guidance'")
    return report["guidance"]