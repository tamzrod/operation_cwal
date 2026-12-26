"""E38 Kestrel pre-publication assumption review (standard library only).

Candidate for V3-P004 / V3-ROAD-005. Unit B once froze an entire table
list inside tests after additive response fields had already broken a
frozen-key assertion; the frozen list then rejected a compatible schema
addition and the tests were immutable. This module reviews proposed
assertions against *sourced requirements* before publication: exact
field/table/column/order constraints are flagged unless they match an
explicitly cited requirement (closed set or pinned order), while
required-subset checks run through ``kestrel_contract`` so compatible
schema additions pass and loss or corruption of required data fails.
The review never discards or weakens a check: every input check appears
in the report with a verdict, a reason, an action and structured
evidence the runner can consume.

Public API (JSON-compatible and deterministic):

``compile_requirements(requirements)``
    Validate a list of requirement objects and return a dict keyed by
    requirement id. Raises ``AssumptionReviewError`` on malformed input.

    Requirement keys: ``id`` (non-empty unique str), ``source``
    (non-empty str citation), optional ``closed``/``order`` bools,
    optional ``fields``/``tables``/``columns`` non-empty lists of unique
    non-empty strings, and optional ``spec`` (a ``kestrel_contract``
    spec, validated here). Unknown keys are rejected.

``review(requirements, checks)``
    Return the report ``{"ok", "summary", "checks"}``. Each reported
    check is ``{"id", "assertion", "requirement", "verdict", "reason",
    "action", "details"}`` with verdict ``supported``/``flagged``/
    ``failing``; ``checks`` is sorted by id and inputs are never
    mutated or dropped.

``guidance(report)``
    Render deterministic model-visible guidance from a ``review``
    report: one stable line per check plus a trailing summary.

Check grammar (all objects JSON-compatible):

    {"id": <non-empty unique str>,
     "assertion": "exact_fields"|"exact_tables"|"exact_columns"
                  |"order"|"subset",
     "requirement": <requirement id or null>,
     "values": <list of unique non-empty str; required for the four
                exact/order assertions, forbidden for subset>,
     "dimension": "fields"|"tables"|"columns"; required for "order"
                and forbidden elsewhere,
     "record": <optional object; only for "subset">}

Verdicts: an exact/order constraint is ``supported`` only when the
cited requirement explicitly grants it (``closed`` for exact sets,
``order`` for pinned sequences) and the frozen values match the
declared set exactly -- nothing extra (over-freezing) and nothing
missing (weakening). Otherwise the check is ``flagged`` with the
offending diff in ``details``. A subset check runs
``kestrel_contract.check`` on its sample record when present; check
errors make it ``failing``. Unsupported checks are reported, never
silently discarded or weakened.
"""
import copy

import kestrel_contract

__all__ = ["AssumptionReviewError", "compile_requirements", "review", "guidance"]


class AssumptionReviewError(ValueError):
    """Raised when proposed checks or sourced requirements are malformed."""


_ASSERTIONS = ("exact_fields", "exact_tables", "exact_columns", "order", "subset")
_DIMENSIONS = ("fields", "tables", "columns")
_FREEZE_DIM = {"exact_fields": "fields", "exact_tables": "tables",
               "exact_columns": "columns"}
_REQ_KEYS = ("id", "source", "closed", "order", "fields", "tables",
             "columns", "spec")
_CHECK_KEYS = ("id", "assertion", "requirement", "values", "dimension",
               "record")


def _require(condition, message):
    if not condition:
        raise AssumptionReviewError(message)


def _name_list(value, where):
    _require(isinstance(value, list) and value,
             "%s must be a non-empty list" % where)
    seen = set()
    for item in value:
        _require(isinstance(item, str) and item,
                 "%s entries must be non-empty strings" % where)
        _require(item not in seen, "%s has duplicate entry %r" % (where, item))
        seen.add(item)
    return list(value)


def compile_requirements(requirements):
    """Validate sourced requirements; return a dict keyed by requirement id."""
    _require(isinstance(requirements, list), "requirements must be a list")
    compiled = {}
    for entry in requirements:
        _require(isinstance(entry, dict), "requirement must be an object")
        for key in entry:
            _require(key in _REQ_KEYS, "unknown requirement key %r" % (key,))
        rid = entry.get("id")
        _require(isinstance(rid, str) and rid,
                 "requirement id must be a non-empty string")
        _require(rid not in compiled, "duplicate requirement id %r" % (rid,))
        source = entry.get("source")
        _require(isinstance(source, str) and source,
                 "requirement %r needs a non-empty 'source' citation" % rid)
        closed = entry.get("closed", False)
        _require(isinstance(closed, bool),
                 "requirement %r: 'closed' must be a bool" % rid)
        order = entry.get("order", False)
        _require(isinstance(order, bool),
                 "requirement %r: 'order' must be a bool" % rid)
        declared = {}
        for dim in _DIMENSIONS:
            if dim in entry:
                declared[dim] = _name_list(
                    entry[dim], "requirement %r %s" % (rid, dim))
        spec = entry.get("spec")
        if spec is not None:
            try:
                kestrel_contract.compile_spec(spec)
            except kestrel_contract.ContractSpecError as exc:
                raise AssumptionReviewError(
                    "requirement %r spec invalid: %s" % (rid, exc))
        compiled[rid] = {
            "id": rid, "source": source, "closed": closed, "order": order,
            "fields": declared.get("fields"), "tables": declared.get("tables"),
            "columns": declared.get("columns"), "spec": spec,
        }
    return compiled


def _compile_check(entry, compiled):
    """Validate one proposed check; return a normalized copy."""
    _require(isinstance(entry, dict), "check must be an object")
    for key in entry:
        _require(key in _CHECK_KEYS, "unknown check key %r" % (key,))
    cid = entry.get("id")
    _require(isinstance(cid, str) and cid,
             "check id must be a non-empty string")
    assertion = entry.get("assertion")
    _require(assertion in _ASSERTIONS,
             "check %r: unknown assertion %r" % (cid, assertion))
    rid = entry.get("requirement")
    _require(rid is None or (isinstance(rid, str) and rid in compiled),
             "check %r references unknown requirement %r" % (cid, rid))
    values = entry.get("values")
    if assertion == "subset":
        _require(values is None,
                 "check %r: subset assertions take no 'values'" % cid)
        _require("dimension" not in entry,
                 "check %r: subset assertions take no 'dimension'" % cid)
    else:
        _require(values is not None,
                 "check %r: %s assertions need 'values'" % (cid, assertion))
        _name_list(values, "check %r values" % cid)
        if assertion == "order":
            _require(entry.get("dimension") in _DIMENSIONS,
                     "check %r: order assertions need a 'dimension'" % cid)
        else:
            _require("dimension" not in entry,
                     "check %r: only order assertions take 'dimension'" % cid)
    _require("record" not in entry or assertion == "subset",
             "check %r: only subset assertions take a 'record'" % cid)
    return {
        "id": cid, "assertion": assertion, "requirement": rid,
        "values": list(values) if values is not None else None,
        "dimension": entry.get("dimension"), "record": entry.get("record"),
    }


def _result(check, verdict, reason, action, details):
    return {
        "id": check["id"],
        "assertion": check["assertion"],
        "requirement": check["requirement"],
        "verdict": verdict,
        "reason": reason,
        "action": action,
        "details": details,
    }


def _review_freeze(check, compiled):
    """Review one exact field/table/column freeze against its requirement."""
    dim = _FREEZE_DIM[check["assertion"]]
    rid = check["requirement"]
    values = check["values"]
    if rid is None:
        return _result(check, "flagged",
                       "exact %s constraint cites no explicit requirement"
                       % dim,
                       "replace with a required-subset check (compatible "
                       "additions pass) or cite a sourced closed-set "
                       "requirement",
                       {"frozen": sorted(values)})
    req = compiled[rid]
    declared = req[dim]
    if not req["closed"]:
        return _result(check, "flagged",
                       "requirement %r is not an explicit closed set; an "
                       "exact %s freeze breaks on compatible additions"
                       % (rid, dim),
                       "convert to a required-subset check against %r or "
                       "cite a closed-set requirement" % rid,
                       {"frozen": sorted(values),
                        "declared": sorted(declared) if declared else None,
                        "source": req["source"]})
    if declared is None:
        return _result(check, "flagged",
                       "closed requirement %r declares no %s list" % (rid, dim),
                       "declare the cited %s set in %r or drop the exact "
                       "assertion" % (dim, rid),
                       {"frozen": sorted(values), "source": req["source"]})
    extra = sorted(set(values) - set(declared))
    missing = sorted(set(declared) - set(values))
    if not extra and not missing:
        return _result(check, "supported",
                       "exact %s matches the cited closed set in %r"
                       % (dim, rid),
                       "keep the check; the citation keeps the closed set "
                       "enforced",
                       {"frozen": sorted(values), "declared": sorted(declared),
                        "source": req["source"]})
    reason = ("exact %s freeze does not match the cited closed set in %r"
              % (dim, rid))
    if extra:
        reason += "; %d frozen entr%s beyond the citation" % (
            len(extra), "y" if len(extra) == 1 else "ies")
    if missing:
        reason += "; %d cited entr%s missing" % (
            len(missing), "y" if len(missing) == 1 else "ies")
    actions = []
    if extra:
        actions.append("restrict the assertion to the cited entries or add "
                       "a sourced citation for the extra entries")
    if missing:
        actions.append("restore the missing cited entries; do not weaken "
                       "the closed set")
    return _result(check, "flagged", reason, "; ".join(actions) + ".",
                   {"frozen": sorted(values), "declared": sorted(declared),
                    "unsupported": extra, "missing": missing,
                    "source": req["source"]})


def _review_order(check, compiled):
    """Review one sequence assertion against a pinned-order requirement."""
    dim = check["dimension"]
    rid = check["requirement"]
    values = check["values"]
    if rid is None:
        return _result(check, "flagged",
                       "order constraint cites no explicit requirement",
                       "drop the sequence assumption or cite a sourced "
                       "requirement that pins %s order" % dim,
                       {"frozen": list(values), "dimension": dim})
    req = compiled[rid]
    declared = req[dim]
    if not req["order"]:
        return _result(check, "flagged",
                       "requirement %r does not pin %s order" % (rid, dim),
                       "drop the sequence assumption or cite a requirement "
                       "that pins %s order" % dim,
                       {"frozen": list(values), "dimension": dim,
                        "source": req["source"]})
    if declared is None:
        return _result(check, "flagged",
                       "order-pinned requirement %r declares no %s list"
                       % (rid, dim),
                       "declare the cited %s set in %r or drop the order "
                       "assertion" % (dim, rid),
                       {"frozen": list(values), "dimension": dim,
                        "source": req["source"]})
    if values == declared:
        return _result(check, "supported",
                       "order matches the pinned %s sequence in %r"
                       % (dim, rid),
                       "keep the check; %r pins the order" % rid,
                       {"frozen": list(values), "declared": list(declared),
                        "source": req["source"]})
    return _result(check, "flagged",
                   "order does not match the pinned %s sequence in %r"
                   % (dim, rid),
                   "reorder or restrict the assertion to the pinned "
                   "sequence",
                   {"frozen": list(values), "declared": list(declared),
                    "unsupported": sorted(set(values) - set(declared)),
                    "missing": sorted(set(declared) - set(values)),
                    "source": req["source"]})


def _review_subset(check, compiled):
    """Review one required-subset check through kestrel_contract."""
    rid = check["requirement"]
    if rid is None:
        return _result(check, "flagged",
                       "subset check cites no sourced requirement",
                       "cite the sourced requirement whose contract this "
                       "check enforces", {})
    req = compiled[rid]
    if req["spec"] is None:
        return _result(check, "flagged",
                       "requirement %r carries no contract spec" % rid,
                       "attach a sourced contract spec (kestrel_contract "
                       "grammar) to %r" % rid,
                       {"source": req["source"]})
    record = check["record"]
    if record is None:
        return _result(check, "supported",
                       "required-subset spec compiled from %r; records are "
                       "validated at run time" % rid,
                       "keep the check; the runner supplies records",
                       {"source": req["source"], "record": None})
    result = kestrel_contract.check(copy.deepcopy(record), req["spec"])
    if result["ok"]:
        return _result(check, "supported",
                       "sample record satisfies the required subset of %r"
                       % rid,
                       "keep the check; compatible additions keep passing",
                       {"source": req["source"], "check": result})
    return _result(check, "failing",
                   "sample record breaks the required subset of %r" % rid,
                   "fix the record or the requirement; every reported path "
                   "is actionable",
                   {"source": req["source"], "check": result,
                    "guidance": kestrel_contract.guidance(result)})


def review(requirements, checks):
    """Review proposed checks against sourced requirements; never mutate."""
    compiled = compile_requirements(requirements)
    _require(isinstance(checks, list), "checks must be a list")
    seen = set()
    normalized = []
    for entry in checks:
        check = _compile_check(entry, compiled)
        _require(check["id"] not in seen,
                 "duplicate check id %r" % (check["id"],))
        seen.add(check["id"])
        normalized.append(check)
    reports = []
    for check in normalized:
        if check["assertion"] in _FREEZE_DIM:
            reports.append(_review_freeze(check, compiled))
        elif check["assertion"] == "order":
            reports.append(_review_order(check, compiled))
        else:
            reports.append(_review_subset(check, compiled))
    reports.sort(key=lambda item: item["id"])
    summary = {"total": len(reports), "supported": 0, "flagged": 0,
               "failing": 0}
    for report in reports:
        summary[report["verdict"]] += 1
    return {
        "ok": summary["flagged"] == 0 and summary["failing"] == 0,
        "summary": summary,
        "checks": reports,
    }


def guidance(report):
    """Render deterministic model-visible guidance for a review report."""
    lines = ["Assumption review guidance:"]
    for item in report.get("checks") or []:
        lines.append("- %s [%s] %s" % (item["id"], item["verdict"],
                                       item["reason"]))
        if item["verdict"] != "supported":
            lines.append("  action: %s" % item["action"])
    summary = report.get("summary") or {}
    lines.append("%d supported, %d flagged, %d failing, %d total"
                 % (summary.get("supported", 0), summary.get("flagged", 0),
                    summary.get("failing", 0), summary.get("total", 0)))
    return "\n".join(lines)
