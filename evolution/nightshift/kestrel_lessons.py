"""E39 Kestrel cross-session lesson store (standard library only).

Candidate for V3-P004 / V3-ROAD-005. A frozen exact-key assertion broke
when an additive response field arrived, and a fresh session repeated
the failure because the lesson never travelled with the repository.
This module records such failures as bounded, portable lesson entries
and retrieves them deterministically for later sessions.

A lesson stores the first failing unit, the test id, the change that
*introduced* the failure versus the change that *triggered* it, cited
evidence, a classification and a prevention rule. Sessions bind an
explicit project and lineage; ``add_lesson`` and ``bind`` reject
records from a foreign project or a stale/different lineage. Stored
text is data only: it is escaped when rendered and never interpreted.
``retrieval`` deduplicates by lesson identity and selects relevant
guidance deterministically within a byte cap; lessons dropped by the
cap are never discarded -- the report preserves them, flagging
unresolved failures so a HOLD or overflow still hands them to the next
session.

Public API (JSON-compatible and deterministic):

``new_store(project, lineage)``
    Return an empty bound store; both values must be non-empty strings.

``bind(store, project, lineage)``
    Validate a store object (e.g. one loaded from JSON in a fresh
    session) against the session binding and return a deep copy.
    Raises ``LessonStoreError`` on malformed stores, foreign projects
    or stale lineages.

``add_lesson(store, entry)``
    Validate one lesson entry and return a new store with it added;
    the input store is never mutated. Entries whose project or lineage
    differ from the store binding are rejected as foreign or stale.
    Records with the same identity are deduplicated: evidence citations
    are merged (sorted, unique) and the remaining fields keep their
    first-seen values, so merge order cannot change the outcome.

``retrieval(store, query, byte_cap)``
    Score lessons against ``query`` (``{"unit": ..., "test_id": ...}``,
    either value optional), order them deterministically and render
    guidance while it fits the byte cap. Returns a report with
    ``selected``, ``dropped``, ``overflow``, ``preserved_unresolved``
    and byte accounting; ``ok`` is false when the cap forced a drop.

``guidance(report)``
    Render deterministic model-visible guidance from a report.

Lesson grammar (all objects JSON-compatible):

    {"id": <non-empty unique str>,
     "project": <non-empty str, must match the store binding>,
     "lineage": <non-empty str, must match the store binding>,
     "first_failing_unit": <non-empty str>,
     "test_id": <non-empty str>,
     "introduced_by": <non-empty str, the change that introduced>,
     "triggered_by": <non-empty str or null, the change that triggered>,
     "evidence": <non-empty list of unique non-empty citation strs>,
     "classification": "additive_response"|"schema_assertion"
                       |"environment"|"other",
     "rule": <non-empty str, the prevention rule>,
     "status": "resolved"|"unresolved", default "resolved"}

Unknown keys are rejected. Dedup identity is
(first_failing_unit, test_id, introduced_by, triggered_by,
classification, rule). Selection ranks query matches first, then
classification priority (``additive_response`` before
``schema_assertion`` before ``environment`` before ``other``), then id,
so guidance order never depends on dict or insertion order.
"""

__all__ = ["LessonStoreError", "new_store", "bind", "add_lesson",
           "retrieval", "guidance"]

_CLASSIFICATIONS = ("additive_response", "schema_assertion", "environment",
                    "other")
_CLASS_RANK = {"additive_response": 0, "schema_assertion": 1,
               "environment": 2, "other": 3}
_STATUSES = ("resolved", "unresolved")
_LESSON_KEYS = ("id", "project", "lineage", "first_failing_unit", "test_id",
                "introduced_by", "triggered_by", "evidence",
                "classification", "rule", "status")
_QUERY_KEYS = ("unit", "test_id")


class LessonStoreError(ValueError):
    """Raised when a store, binding or lesson entry is malformed."""


def _require(condition, message):
    if not condition:
        raise LessonStoreError(message)


def _text(value, where):
    _require(isinstance(value, str) and value,
             "%s must be a non-empty string" % where)
    return value


def _citations(value, where):
    _require(isinstance(value, list) and value,
             "%s must be a non-empty list" % where)
    seen = set()
    for item in value:
        _text(item, "%s entries" % where)
        _require(item not in seen, "%s has duplicate citation %r" % (where, item))
        seen.add(item)
    return list(value)


def _identity(lesson):
    return (lesson["first_failing_unit"], lesson["test_id"],
            lesson["introduced_by"], lesson["triggered_by"],
            lesson["classification"], lesson["rule"])


def new_store(project, lineage):
    """Return an empty lesson store bound to ``project``/``lineage``."""
    _text(project, "'project'")
    _text(lineage, "'lineage'")
    return {"project": project, "lineage": lineage, "lessons": []}


def _compile_lesson(entry):
    """Validate one lesson entry; return a normalized copy."""
    _require(isinstance(entry, dict), "lesson must be an object")
    for key in entry:
        _require(key in _LESSON_KEYS, "unknown lesson key %r" % (key,))
    for key in ("id", "project", "lineage", "first_failing_unit", "test_id",
                "introduced_by", "rule"):
        _require(key in entry, "lesson entry is missing %r" % (key,))
        _text(entry[key], "lesson %r %s" % (entry.get("id"), key))
    triggered = entry.get("triggered_by")
    if triggered is not None:
        _text(triggered, "lesson %r triggered_by" % (entry.get("id"),))
    classification = entry.get("classification")
    _require(classification in _CLASSIFICATIONS,
             "lesson %r: unknown classification %r"
             % (entry.get("id"), classification))
    status = entry.get("status", "resolved")
    _require(status in _STATUSES,
             "lesson %r: unknown status %r" % (entry.get("id"), status))
    return {
        "id": entry["id"],
        "project": entry["project"],
        "lineage": entry["lineage"],
        "first_failing_unit": entry["first_failing_unit"],
        "test_id": entry["test_id"],
        "introduced_by": entry["introduced_by"],
        "triggered_by": triggered,
        "evidence": _citations(entry.get("evidence"),
                               "lesson %r evidence" % (entry.get("id"),)),
        "classification": classification,
        "rule": entry["rule"],
        "status": status,
    }


def _validate_store(store):
    """Validate store shape and compile its lessons; return a copy."""
    _require(isinstance(store, dict), "store must be an object")
    for key in store:
        _require(key in ("project", "lineage", "lessons"),
                 "unknown store key %r" % (key,))
    _text(store.get("project"), "store 'project'")
    _text(store.get("lineage"), "store 'lineage'")
    lessons = store.get("lessons")
    _require(isinstance(lessons, list), "store 'lessons' must be a list")
    validated = []
    seen = set()
    for entry in lessons:
        lesson = _compile_lesson(entry)
        _require(lesson["project"] == store["project"],
                 "foreign project record %r" % (lesson["id"],))
        _require(lesson["lineage"] == store["lineage"],
                 "stale lineage record %r" % (lesson["id"],))
        _require(lesson["id"] not in seen,
                 "duplicate lesson id %r" % (lesson["id"],))
        seen.add(lesson["id"])
        validated.append(lesson)
    return {"project": store["project"], "lineage": store["lineage"],
            "lessons": validated}


def bind(store, project, lineage):
    """Validate a portable store against a session binding; copy it out."""
    _text(project, "'project'")
    _text(lineage, "'lineage'")
    validated = _validate_store(store)
    _require(validated["project"] == project,
             "foreign project record: store is bound to %r, session to %r"
             % (validated["project"], project))
    _require(validated["lineage"] == lineage,
             "stale lineage record: store is bound to %r, session to %r"
             % (validated["lineage"], lineage))
    return validated


def add_lesson(store, entry):
    """Return a new store with ``entry`` added; never mutate the input."""
    bound = _validate_store(store)
    lesson = _compile_lesson(entry)
    _require(lesson["project"] == bound["project"],
             "foreign project record %r: store is bound to %r"
             % (lesson["id"], bound["project"]))
    _require(lesson["lineage"] == bound["lineage"],
             "stale lineage record %r: store is bound to %r"
             % (lesson["id"], bound["lineage"]))
    identity = _identity(lesson)
    for index, existing in enumerate(bound["lessons"]):
        if _identity(existing) == identity:
            merged = dict(existing)
            merged["evidence"] = sorted(set(existing["evidence"])
                                        | set(lesson["evidence"]))
            bound["lessons"][index] = merged
            return bound
    bound["lessons"].append(lesson)
    return bound


def _escape(text):
    """Render stored text as data: never let it forge guidance lines."""
    return (text.replace("\\", "\\\\").replace("\n", "\\n")
            .replace("\r", "\\r").replace("\x00", "\\0"))


def _score(lesson, query):
    score = 0
    if query.get("test_id") is not None and lesson["test_id"] == query["test_id"]:
        score += 2
    if query.get("unit") is not None and lesson["first_failing_unit"] == query["unit"]:
        score += 2
    return score


def _render(lesson):
    triggered = lesson["triggered_by"] if lesson["triggered_by"] is not None else "-"
    evidence = "; ".join(_escape(item) for item in lesson["evidence"])
    return "\n".join([
        "- %s [%s] status=%s" % (lesson["id"], lesson["classification"],
                                 lesson["status"]),
        "  first failing: %s in %s" % (_escape(lesson["first_failing_unit"]),
                                       _escape(lesson["test_id"])),
        "  introduced by %s; triggered by %s"
        % (_escape(lesson["introduced_by"]), _escape(triggered)),
        "  rule: %s" % _escape(lesson["rule"]),
        "  evidence: %s" % evidence,
    ])


def _validate_query(query):
    _require(isinstance(query, dict), "query must be an object")
    for key in query:
        _require(key in _QUERY_KEYS, "unknown query key %r" % (key,))
    for key in _QUERY_KEYS:
        value = query.get(key)
        _require(value is None or (isinstance(value, str) and value),
                 "query %r must be a non-empty string or null" % key)
    return {"unit": query.get("unit"), "test_id": query.get("test_id")}


def retrieval(store, query, byte_cap):
    """Select and render guidance deterministically within ``byte_cap``."""
    bound = _validate_store(store)
    checked = _validate_query(query)
    _require(isinstance(byte_cap, int) and not isinstance(byte_cap, bool)
             and byte_cap > 0, "'byte_cap' must be a positive int")
    ranked = sorted(
        bound["lessons"],
        key=lambda lesson: (-_score(lesson, checked),
                            _CLASS_RANK[lesson["classification"]],
                            lesson["id"]))
    selected = []
    dropped = []
    used = 0
    for lesson in ranked:
        block = _render(lesson)
        size = len(block.encode("utf-8")) + 1  # +1 for the separating newline
        if used + size <= byte_cap:
            selected.append((lesson, block))
            used += size
        else:
            dropped.append(lesson["id"])
    dropped_set = set(dropped)
    preserved = [lesson["id"] for lesson in ranked
                 if lesson["id"] in dropped_set
                 and lesson["status"] == "unresolved"]
    return {
        "ok": not dropped,
        "project": bound["project"],
        "lineage": bound["lineage"],
        "selected": [item[0] for item in selected],
        "rendered": "\n".join(block for _, block in selected),
        "dropped": dropped,
        "overflow": bool(dropped),
        "preserved_unresolved": preserved,
        "bytes_used": used,
        "bytes_cap": byte_cap,
    }


def guidance(report):
    """Render deterministic model-visible guidance for a report."""
    lines = ["Lesson guidance (project %s, lineage %s):"
             % (report.get("project"), report.get("lineage"))]
    selected = report.get("selected") or []
    if not selected:
        lines.append("- no lessons fit the byte cap")
    for lesson in selected:
        lines.append("- %s [%s]: %s"
                     % (lesson["id"], lesson["classification"],
                        _escape(lesson["rule"])))
    dropped = report.get("dropped") or []
    if dropped:
        lines.append("cap reached; %d lesson(s) preserved, not discarded: %s"
                     % (len(dropped), ", ".join(dropped)))
    preserved = report.get("preserved_unresolved") or []
    if preserved:
        lines.append("PRESERVE unresolved failure(s): %s"
                     % ", ".join(preserved))
    lines.append("%d selected, %d dropped of %d total"
                 % (len(selected), len(dropped),
                    len(selected) + len(dropped)))
    return "\n".join(lines)