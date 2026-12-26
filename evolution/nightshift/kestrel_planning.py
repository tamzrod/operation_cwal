"""E41 Kestrel adaptive planning (standard library only).

Candidate for V3-P004 / V3-ROAD-005. The frozen champion stays simple:
small work runs in one fresh session. This module adds a deterministic
planner that keeps that fresh-session simplicity for small work and
splits complex work only when the remaining budget, durable boundaries
and phase dependencies allow it.

Deterministic rules:

- Work is described as ordered phases with estimated costs, durability
  flags and ``depends_on`` links that must name earlier phases. Cost
  records may supply verified costs; a record is trusted only when
  ``verified`` is true and it cites at least one piece of evidence.
  Token counts or other unverified proxies are counted but never used
  as proof of planner cost.
- Estimates and consumption are recorded separately: ``estimates``
  holds the planned per-phase figures, ``consumption`` the verified
  actuals; the two are never summed together.
- Each slice reserves ``PLANNING_COST`` before its phases. A phase that
  does not fit even alone in a fresh slice makes the plan HOLD with
  ``insufficient_budget`` instead of emitting an oversized slice.
- A slice may only close at a durable dependency-safe boundary: the
  closing phase must be ``durable`` and no phase in the next slice may
  depend on a non-durable phase of the previous slice. Such a
  dependency is an unknown effect (its outcome did not persist) and
  makes the plan HOLD with ``unsafe_split``.
- Lesson and regression reports are consumed: selected lessons and red
  signals shape the model-visible guidance; a red test whose cause is
  unknown, or preserved unresolved lessons, is an unknown effect and
  makes the plan HOLD with ``unknown_effects``.
- Guidance is bounded by ``overhead_cap``. The objective, status and
  unknown-effect lines are essential; detail lines are dropped when
  the cap is reached (``overhead.overflow``). If even the essential
  lines do not fit, the plan HOLDs with ``overhead_cap``.
- The original objective is carried through unchanged in every plan,
  fresh or split; only the selected work and instructions change with
  complexity and budget.

Public API (JSON-compatible and deterministic):

``plan(request)``
    Validate and plan; return a report with ``status`` ("PLAN" or
    "HOLD"), ``reasons``, ``mode`` ("fresh" or "split"), ``slices``,
    ``estimates``, ``consumption``, ``lessons_used``, ``red_signals``,
    ``unknown_effects``, ``guidance``, ``overhead`` and ``counts``.
    Raises ``PlanningError`` on malformed grammar; never mutates input.

``guidance(report)``
    Render deterministic model-visible guidance from a report.

Grammar (all objects JSON-compatible):

    request: {"objective": <non-empty str>,
              "phases": <non-empty list of phases>,
              "costs": <list of cost records or null, default []>,
              "budget": <int >= 0>,
              "overhead_cap": <int > 0>,
              "lessons": <lesson retrieval report or null>,
              "regressions": <regression report or null>}
    phase: {"name": <non-empty unique str>,
            "cost": <int >= 0 estimate>,
            "durable": bool,
            "depends_on": <list of unique earlier phase names>}
    cost record: {"phase": <name of a phase>,
                  "cost": <int >= 0>,
                  "verified": bool,
                  "evidence": <list of unique non-empty citations>}
"""

from __future__ import annotations

PLANNING_COST = 8

_REQUEST_KEYS = ("objective", "phases", "costs", "budget", "overhead_cap",
                 "lessons", "regressions")
_PHASE_KEYS = ("name", "cost", "durable", "depends_on")
_COST_KEYS = ("phase", "cost", "verified", "evidence")


class PlanningError(ValueError):
    """Raised when a request, phase list or cost record is malformed."""


def _require(condition, message):
    if not condition:
        raise PlanningError(message)


def _text(value, where):
    _require(isinstance(value, str) and value != "",
             where + " must be a non-empty string")
    return value


def _int(value, where, minimum=0):
    _require(isinstance(value, int) and not isinstance(value, bool)
             and value >= minimum,
             "%s must be an int >= %d" % (where, minimum))
    return value


def _keys(value, allowed, where):
    _require(isinstance(value, dict), where + " must be an object")
    for key in value:
        _require(key in allowed, "unknown %s key %r" % (where, key))


def _citations(value, where, allow_empty=False):
    _require(isinstance(value, list), where + " must be a list")
    if not allow_empty:
        _require(len(value) > 0, where + " must not be empty")
    result = []
    seen = set()
    for item in value:
        _text(item, where + " entry")
        _require(item not in seen, "duplicate citation in " + where)
        seen.add(item)
        result.append(item)
    return result


def _escape(text):
    return (text.replace("\\", "\\\\").replace("\n", "\\n")
            .replace("\r", "\\r").replace("\x00", "\\0"))
def _compile_phase(phase, index, earlier):
    where = "phase %d" % index
    _keys(phase, _PHASE_KEYS, where)
    name = _text(phase.get("name"), where + " 'name'")
    _require(name not in earlier, "duplicate phase name %r" % (name,))
    _int(phase.get("cost"), where + " 'cost'")
    _require(isinstance(phase.get("durable"), bool),
             where + " 'durable' must be a bool")
    deps = phase.get("depends_on")
    _require(isinstance(deps, list), where + " 'depends_on' must be a list")
    compiled = []
    seen = set()
    for dep in deps:
        _text(dep, where + " dependency")
        _require(dep not in seen,
                 "duplicate dependency %r in %s" % (dep, where))
        seen.add(dep)
        _require(dep in earlier,
                 "%s dependency %r must name an earlier phase" % (where, dep))
        compiled.append(dep)
    return {"name": name, "cost": phase["cost"],
            "durable": phase["durable"], "depends_on": compiled}


def _compile_costs(costs, names):
    _require(isinstance(costs, list), "'costs' must be a list or null")
    trusted = {}
    records = 0
    untrusted = 0
    seen = set()
    for index, record in enumerate(costs):
        where = "cost record %d" % index
        _keys(record, _COST_KEYS, where)
        phase = _text(record.get("phase"), where + " 'phase'")
        _require(phase in names, "%s names unknown phase %r" % (where, phase))
        _require(phase not in seen,
                 "duplicate cost record for phase %r" % (phase,))
        seen.add(phase)
        cost = _int(record.get("cost"), where + " 'cost'")
        verified = record.get("verified")
        _require(isinstance(verified, bool),
                 where + " 'verified' must be a bool")
        evidence = _citations(record.get("evidence"),
                              where + " 'evidence'", allow_empty=True)
        records += 1
        if verified and evidence:
            trusted[phase] = cost
        else:
            untrusted += 1
    return trusted, records, untrusted


def _check_lessons(report):
    _require(isinstance(report, dict), "'lessons' must be an object or null")
    for key in ("selected", "dropped", "overflow", "preserved_unresolved"):
        _require(key in report, "lesson report is missing %r" % (key,))
    _require(isinstance(report["overflow"], bool),
             "lesson 'overflow' must be a bool")
    ids = []
    for entry in report["selected"]:
        _require(isinstance(entry, dict)
                 and isinstance(entry.get("id"), str)
                 and entry["id"] != "",
                 "lesson selection entry must carry an id")
        ids.append(entry["id"])
    return {"ids": ids,
            "overflow": report["overflow"],
            "preserved": _citations(report["preserved_unresolved"],
                                    "lesson 'preserved_unresolved'",
                                    allow_empty=True)}


def _check_regressions(report):
    _require(isinstance(report, dict),
             "'regressions' must be an object or null")
    for key in ("tests", "red"):
        _require(key in report, "regression report is missing %r" % (key,))
    tests = report["tests"]
    _require(isinstance(tests, list), "regression 'tests' must be a list")
    compiled = []
    seen = set()
    for entry in tests:
        _require(isinstance(entry, dict),
                 "regression test entry must be an object")
        test_id = _text(entry.get("test_id"), "regression 'test_id'")
        _require(test_id not in seen,
                 "duplicate regression test %r" % (test_id,))
        seen.add(test_id)
        red = entry.get("red")
        _require(isinstance(red, bool), "regression 'red' must be a bool")
        cause = entry.get("cause")
        _require(cause is None or (isinstance(cause, str) and cause != ""),
                 "regression 'cause' must be a string or null")
        compiled.append({"test_id": test_id, "red": red, "cause": cause})
    red_ids = _citations(report["red"], "regression 'red'", allow_empty=True)
    return {"tests": compiled, "red": red_ids}


def _effect_key(effect):
    return (effect["kind"], effect["id"])


def _slice(phases, effective, durable_map, budget):
    """Pack phases into slices; return (slices, reasons, unknown).

    Slices may only close at a durable dependency-safe boundary: the
    closing phase must be durable and no later phase may depend on a
    non-durable phase of the closing slice. A phase that does not fit
    even alone in a fresh slice refuses the plan instead of opening an
    oversized slice. Inputs are not mutated.
    """
    reasons = set()
    unknown = []
    slices = []
    current = []
    used = PLANNING_COST
    for index, phase in enumerate(phases):
        cost = effective[phase["name"]]
        if used + cost > budget:
            if PLANNING_COST + cost > budget:
                reasons.add("insufficient_budget")
                return [], sorted(reasons), unknown
            old = {item["name"] for item in current}
            unsafe = not current or not current[-1]["durable"]
            for later in phases[index:]:
                for dep in later["depends_on"]:
                    if dep in old and not durable_map[dep]:
                        unknown.append({"kind": "dependency",
                                        "id": "%s<-%s" % (later["name"], dep)})
                        unsafe = True
            if unsafe:
                reasons.add("unsafe_split")
                return [], sorted(reasons), sorted(unknown, key=_effect_key)
            slices.append(current)
            current, used = [], PLANNING_COST
        current.append(phase)
        used += cost
    slices.append(current)
    return slices, sorted(reasons), sorted(unknown, key=_effect_key)
def _render_guidance(objective, status, reasons, mode, slice_names,
                     effective, lessons_used, red_signals, effects,
                     consumption, cap):
    """Render bounded guidance; return (text, overflow, bytes, essential_ok).

    Essential lines (objective, status, unknown effects) must fit;
    detail lines are dropped deterministically when the cap is reached.
    """
    essential = ["Plan for objective: %s" % _escape(objective)]
    if status == "PLAN":
        essential.append("status=PLAN mode=%s slices=%d"
                         % (mode, len(slice_names)))
    else:
        essential.append("status=HOLD reasons=%s" % ", ".join(reasons))
    for effect in effects:
        essential.append("unknown effect: %s %s"
                         % (effect["kind"], _escape(effect["id"])))
    detail = []
    if status == "PLAN":
        for position, names in enumerate(slice_names, 1):
            total = sum(effective[name] for name in names)
            label = ("single fresh session" if mode == "fresh"
                     else "slice %d" % position)
            detail.append("- %s: %s (est %d)" % (label, ", ".join(names), total))
    if lessons_used:
        detail.append("- lessons: %s apply" % ", ".join(lessons_used))
    if red_signals:
        detail.append("- red signals: %s" % ", ".join(red_signals))
    detail.append("- consumption: verified %d from %d record(s), "
                  "%d untrusted; estimates tracked separately"
                  % (consumption["verified_total"], consumption["records"],
                     consumption["untrusted"]))
    lines = []
    used = 0
    overflow = False
    for position, line in enumerate(essential + detail):
        size = len(line.encode("utf-8")) + 1
        if used + size > cap:
            if position < len(essential):
                return "", True, 0, False
            overflow = True
            continue
        lines.append(line)
        used += size
    return "\n".join(lines), overflow, used, True


def plan(request):
    """Validate one planning request and return its deterministic report.

    The request is never mutated. Malformed grammar raises
    ``PlanningError``; unplanable work returns a HOLD report instead.
    """
    _keys(request, _REQUEST_KEYS, "request")
    objective = _text(request.get("objective"), "request 'objective'")
    raw_phases = request.get("phases")
    _require(isinstance(raw_phases, list) and raw_phases,
             "'phases' must be a non-empty list")
    phases = []
    earlier = set()
    for index, raw in enumerate(raw_phases):
        compiled = _compile_phase(raw, index, earlier)
        phases.append(compiled)
        earlier.add(compiled["name"])
    names = [phase["name"] for phase in phases]
    durable_map = {phase["name"]: phase["durable"] for phase in phases}
    raw_costs = request.get("costs")
    if raw_costs is None:
        raw_costs = []
    trusted, records, untrusted = _compile_costs(raw_costs, earlier)
    budget = _int(request.get("budget"), "request 'budget'")
    cap = _int(request.get("overhead_cap"),
               "request 'overhead_cap'", minimum=1)
    lessons = (_check_lessons(request["lessons"])
               if request.get("lessons") is not None else None)
    regressions = (_check_regressions(request["regressions"])
                   if request.get("regressions") is not None else None)

    effective = {phase["name"]: trusted.get(phase["name"], phase["cost"])
                 for phase in phases}
    consumption = {"verified_total": sum(trusted.values()),
                   "verified": dict(sorted(trusted.items())),
                   "records": records, "untrusted": untrusted}
    estimates = {phase["name"]: phase["cost"] for phase in phases}

    lessons_used = lessons["ids"] if lessons is not None else []
    red_signals = []
    effects = []
    if lessons is not None and lessons["overflow"] and lessons["preserved"]:
        effects.extend({"kind": "lesson", "id": lesson_id}
                       for lesson_id in lessons["preserved"])
    if regressions is not None:
        for test in regressions["tests"]:
            if test["red"]:
                red_signals.append(test["test_id"])
            if test["red"] and test["cause"] == "unknown":
                effects.append({"kind": "regression", "id": test["test_id"]})

    slices, reasons, dependency_effects = _slice(phases, effective,
                                                 durable_map, budget)
    effects = sorted(effects + dependency_effects, key=_effect_key)
    if effects:
        reasons = sorted(set(reasons) | {"unknown_effects"})

    status = "HOLD" if reasons else "PLAN"
    mode = None
    slice_names = [[phase["name"] for phase in group] for group in slices]
    if status == "PLAN":
        mode = "fresh" if len(slice_names) == 1 else "split"

    text, overflow, used_bytes, essential_ok = _render_guidance(
        objective, status, reasons, mode, slice_names, effective,
        lessons_used, red_signals, effects, consumption, cap)
    if not essential_ok:
        status = "HOLD"
        reasons = sorted(set(reasons) | {"overhead_cap"})
        mode = None
        slice_names = []
        text, overflow, used_bytes = "", True, 0

    return {
        "status": status,
        "reasons": reasons,
        "mode": mode,
        "objective": objective,
        "slices": slice_names,
        "estimates": estimates,
        "consumption": consumption,
        "lessons_used": lessons_used,
        "red_signals": red_signals,
        "unknown_effects": effects,
        "guidance": text,
        "overhead": {"cap": cap, "bytes": used_bytes, "overflow": overflow,
                     "per_slice": PLANNING_COST, "slices": len(slice_names)},
        "counts": {"phases": len(phases), "slices": len(slice_names)},
    }


def guidance(report):
    """Render deterministic model-visible guidance from a report."""
    _require(isinstance(report, dict), "report must be an object")
    _require("guidance" in report, "report is missing 'guidance'")
    return report["guidance"]