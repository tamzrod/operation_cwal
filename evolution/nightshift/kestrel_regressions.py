"""E40 Kestrel regression attribution (standard library only).

Candidate for V3-P004 / V3-ROAD-005. E39 recorded lessons; this module
attributes what happened to the tests between runs. A fresh session
compares verified prior and current test receipts, keeps unresolved
failures red, and only then may it name a cause.

Deterministic rules:

- A receipt is trustworthy only when ``verified`` is true and it cites
  at least one piece of evidence. Unverified or evidence-free receipts
  ("private" records) are counted but never resolve or clear anything,
  and blame is never inferred from test names.
- Categories separate new, inherited, fixed, missing and unknown tests.
  A test previously failing is fixed only by a trusted current pass;
  an untrusted pass leaves it unknown and red. A test that was present
  before and vanished is missing and stays red until verified again.
- Causes are evidence-backed only: an attribution record must cite
  evidence and may declare test_design, product_regression or
  infrastructure. Without one, a red test's cause is unknown.
- ``kestrel_lessons`` output feeds the comparison: lessons matched by
  test id contribute their cited evidence and rule, and an unresolved
  lesson keeps its test red even after a trusted pass.
- Recurrences count failing runs in sequence order across the whole
  prior-then-current timeline, so two failures followed by three
  recurring failures report five failures and four recurrences.

Public API (JSON-compatible and deterministic):

``compare(prior, current, store=None, attributions=None)``
    Compare prior and current run sequences; return a report with
    per-test records (category, red flag, recurrence counts, cause,
    merged evidence, matched lessons), sorted ``red`` ids and a
    compact grounded ``guidance``. Raises ``RegressionError`` on
    malformed grammar and ``LessonStoreError`` on a bad lesson store.

``guidance(report)``
    Render the report's deterministic guidance text.

Grammar (all objects JSON-compatible):

    run: {"run_id": <non-empty unique str>,
          "receipts": <non-empty list of receipts>}
    receipt: {"test_id": <non-empty str>, "unit": <non-empty str>,
              "status": "pass"|"fail", "verified": bool,
              "evidence": <list of unique non-empty citation strs>}
    attribution: {"test_id": <non-empty str>,
                  "cause": "test_design"|"product_regression"
                         |"infrastructure",
                  "evidence": <non-empty list of unique citations>}

Unknown keys are rejected everywhere. Prior and current runs share one
timeline: run ids must be unique across both, and within a run a test
id may appear at most once. The latest run containing a test gives its
state; the trusted outcome is the latest trusted receipt, with untrusted
receipts breaking ties deterministically by run order.
"""

__all__ = ["RegressionError", "compare", "guidance"]

import kestrel_lessons

_CAUSES = ("test_design", "product_regression", "infrastructure")
_STATUSES = ("pass", "fail")
_RUN_KEYS = ("run_id", "receipts")
_RECEIPT_KEYS = ("test_id", "unit", "status", "verified", "evidence")
_ATTRIBUTION_KEYS = ("test_id", "cause", "evidence")
# Trust ordering for a test with several same-status receipts in one run.
_TRUST_RANK = {"fail": 0, "pass": 1}


class RegressionError(ValueError):
    """Raised when a run, receipt or attribution record is malformed."""


def _require(condition, message):
    if not condition:
        raise RegressionError(message)


def _text(value, where):
    _require(isinstance(value, str) and value,
             "%s must be a non-empty string" % where)
    return value


def _citations(value, where, allow_empty=False):
    _require(isinstance(value, list), "%s must be a list" % where)
    if not value and not allow_empty:
        raise RegressionError("%s must not be empty" % where)
    seen = set()
    for item in value:
        _text(item, "%s entries" % where)
        _require(item not in seen,
                 "%s has duplicate citation %r" % (where, item))
        seen.add(item)
    return sorted(value)


def _compile_receipt(receipt, where):
    _require(isinstance(receipt, dict), "%s must be an object" % where)
    for key in receipt:
        _require(key in _RECEIPT_KEYS, "unknown receipt key %r" % (key,))
    for key in ("test_id", "unit", "status", "verified"):
        _require(key in receipt, "%s is missing %r" % (where, key))
    status = receipt["status"]
    _require(status in _STATUSES,
             "%s: unknown status %r" % (where, status))
    _require(isinstance(receipt["verified"], bool),
             "%s: verified must be a bool" % where)
    return {
        "test_id": _text(receipt["test_id"], "%s test_id" % where),
        "unit": _text(receipt["unit"], "%s unit" % where),
        "status": status,
        "verified": receipt["verified"],
        "evidence": _citations(receipt.get("evidence"),
                               "%s evidence" % where, allow_empty=True),
    }


def _compile_run(run, position):
    where = "run %d" % position
    _require(isinstance(run, dict), "%s must be an object" % where)
    for key in run:
        _require(key in _RUN_KEYS, "unknown run key %r" % (key,))
    _require("run_id" in run, "%s is missing 'run_id'" % where)
    _require("receipts" in run, "%s is missing 'receipts'" % where)
    run_id = _text(run["run_id"], "%s run_id" % where)
    receipts = run["receipts"]
    _require(isinstance(receipts, list) and receipts,
             "%s receipts must be a non-empty list" % where)
    compiled = []
    seen = set()
    for index, entry in enumerate(receipts):
        receipt = _compile_receipt(entry, "%s receipt %d" % (where, index))
        _require(receipt["test_id"] not in seen,
                 "%s repeats test id %r" % (where, receipt["test_id"]))
        seen.add(receipt["test_id"])
        compiled.append(receipt)
    return {"run_id": run_id, "receipts": compiled}


def _compile_timeline(prior, current):
    _require(isinstance(prior, list), "'prior' must be a list")
    _require(isinstance(current, list), "'current' must be a list")
    runs = ([_compile_run(run, index) for index, run in enumerate(prior)]
            + [_compile_run(run, len(prior) + index)
               for index, run in enumerate(current)])
    seen = set()
    for run in runs:
        _require(run["run_id"] not in seen,
                 "duplicate run id %r" % (run["run_id"],))
        seen.add(run["run_id"])
    return runs


def _compile_attributions(attributions):
    _require(attributions is None or isinstance(attributions, list),
             "'attributions' must be a list or null")
    compiled = []
    causes = {}
    if attributions is None:
        return compiled
    for index, entry in enumerate(attributions):
        where = "attribution %d" % index
        _require(isinstance(entry, dict), "%s must be an object" % where)
        for key in entry:
            _require(key in _ATTRIBUTION_KEYS,
                     "unknown attribution key %r" % (key,))
        for key in _ATTRIBUTION_KEYS:
            _require(key in entry, "%s is missing %r" % (where, key))
        test_id = _text(entry["test_id"], "%s test_id" % where)
        cause = entry["cause"]
        _require(cause in _CAUSES,
                 "%s: unknown cause %r" % (where, cause))
        evidence = _citations(entry["evidence"],
                              "%s evidence" % where)
        previous = causes.get(test_id)
        _require(previous is None or previous == cause,
                 "conflicting evidence-backed causes for test %r" % test_id)
        causes[test_id] = cause
        compiled.append({"test_id": test_id, "cause": cause,
                         "evidence": evidence})
    return compiled


def _trusted(receipt):
    return receipt["verified"] and bool(receipt["evidence"])


def _bind_store(store):
    if store is None:
        return None
    _require(isinstance(store, dict), "'store' must be an object or null")
    return kestrel_lessons.bind(store, store.get("project"),
                                store.get("lineage"))


def _lessons_for(store, test_id):
    if store is None:
        return []
    return [lesson for lesson in store["lessons"]
            if lesson["test_id"] == test_id]


def _resolve(sequence, test_id):
    """Return (state, trusted_status, failure_count, evidence, unit).

    state is "absent", "untrusted", "pass" or "fail". The trusted
    outcome is the latest trusted receipt; when receipts share a
    trust level, the later run wins, and same-run ties rank fail
    before pass so uncertainty never clears a failure.
    """
    state = "absent"
    trusted_status = None
    failures = 0
    evidence = []
    unit = None
    best_key = None
    for index, run in enumerate(sequence):
        for receipt in run["receipts"]:
            if receipt["test_id"] != test_id:
                continue
            unit = receipt["unit"]
            if receipt["status"] == "fail":
                failures += 1
            evidence.extend(receipt["evidence"])
            if not _trusted(receipt):
                continue
            key = (index, 1 - _TRUST_RANK[receipt["status"]])
            if best_key is None or key > best_key:
                best_key = key
                trusted_status = receipt["status"]
    if trusted_status is None:
        state = "fail" if failures else ("untrusted" if unit else "absent")
    else:
        state = trusted_status
    return state, trusted_status, failures, sorted(set(evidence)), unit


def compare(prior, current, store=None, attributions=None):
    """Compare prior and current receipts deterministically."""
    runs = _compile_timeline(prior, current)
    prior_runs = runs[:len(prior)]
    current_runs = runs[len(prior):]
    bound = _bind_store(store)
    compiled_attrs = _compile_attributions(attributions)
    attribution_by_test = {}
    for entry in compiled_attrs:
        attribution_by_test.setdefault(entry["test_id"], []).append(entry)

    prior_ids = []
    seen = set()
    for run in prior_runs:
        for receipt in run["receipts"]:
            if receipt["test_id"] not in seen:
                seen.add(receipt["test_id"])
                prior_ids.append(receipt["test_id"])
    current_ids = []
    seen = set()
    for run in current_runs:
        for receipt in run["receipts"]:
            if receipt["test_id"] not in seen:
                seen.add(receipt["test_id"])
                current_ids.append(receipt["test_id"])

    timeline = prior_runs + current_runs
    records = []
    for test_id in sorted(set(prior_ids) | set(current_ids)):
        in_prior = test_id in prior_ids
        in_current = test_id in current_ids
        prior_state = _resolve(prior_runs, test_id)[0]
        current_state = _resolve(current_runs, test_id)[0]
        _, _, failures, evidence, unit = _resolve(timeline, test_id)
        lessons = _lessons_for(bound, test_id)
        lesson_evidence = [citation for lesson in lessons
                           for citation in lesson["evidence"]]
        unresolved = any(lesson["status"] == "unresolved"
                         for lesson in lessons)

        if not in_current:
            category = "missing"
        elif not in_prior:
            category = "new"
        elif prior_state == "fail" and current_state == "pass":
            category = "fixed"
        elif current_state == "untrusted" or prior_state == "untrusted":
            category = "unknown"
        else:
            category = "inherited"

        # Red: an unresolved failure until verified evidence clears it.
        # A trusted pass (category "fixed") is the only recovery; an
        # unresolved lesson keeps the test red on its own.
        red = unresolved or (failures > 0 and category != "fixed")

        cause = "unknown"
        cause_evidence = []
        entries = attribution_by_test.get(test_id, [])
        if entries and red:
            cause = entries[0]["cause"]
            cause_evidence = [citation for entry in entries
                              for citation in entry["evidence"]]

        records.append({
            "test_id": test_id,
            "unit": unit,
            "category": category,
            "red": bool(red),
            "failures": failures,
            "recurrences": max(0, failures - 1),
            "prior_state": prior_state,
            "current_state": current_state,
            "cause": cause if red else None,
            "evidence": sorted(set(evidence) | set(lesson_evidence)
                               | set(cause_evidence)),
            "lessons": [lesson["id"] for lesson in lessons],
        })

    red_ids = sorted(record["test_id"] for record in records if record["red"])
    report = {
        "project": bound["project"] if bound else None,
        "lineage": bound["lineage"] if bound else None,
        "tests": records,
        "red": red_ids,
        "guidance": _render(records, red_ids, bound),
    }
    return report


def _escape(text):
    return (text.replace("\\", "\\\\").replace("\n", "\\n")
            .replace("\r", "\\r").replace("\x00", "\\0"))


def _render(records, red_ids, bound):
    """Compact grounded guidance; evidence ids keep every line checkable."""
    lines = ["Regression report (project %s, lineage %s):"
             % (bound["project"] if bound else "-",
                bound["lineage"] if bound else "-")]
    counts = {}
    for record in records:
        counts[record["category"]] = counts.get(record["category"], 0) + 1
    lines.append("- %d test(s): %s" % (
        len(records),
        ", ".join("%s=%d" % (key, counts[key])
                  for key in sorted(counts))))
    for test_id in red_ids:
        record = next(item for item in records if item["test_id"] == test_id)
        lines.append("- RED %s [%s] %s failures, %s recurrence(s), cause=%s"
                     % (_escape(test_id), record["category"],
                        record["failures"], record["recurrences"],
                        record["cause"]))
        for lesson_id in record["lessons"]:
            lines.append("  lesson %s applies" % _escape(lesson_id))
    if not red_ids:
        lines.append("- no unresolved failures")
    lines.append("%d red of %d total" % (len(red_ids), len(records)))
    return "\n".join(lines)


def guidance(report):
    """Render deterministic model-visible guidance from a report."""
    _require(isinstance(report, dict), "report must be an object")
    _require("guidance" in report, "report is missing 'guidance'")
    return report["guidance"]