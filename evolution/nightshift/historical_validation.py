"""E52 independent historical-record compatibility gate.

Validates ``arena_analysis`` output over a frozen redacted historical
record (``evolution/benchmark/ab02-redacted`` by default). Reference
totals are derived directly from the raw JSONL/JSON files with an
independent implementation of the documented evidence contract; the
analyzer is exercised only through its real CLI (JSON and Markdown).

The gate checks side and round counts, known cost and usage totals,
``official_through``, section labels and disputes, fixed fixture
identity, non-mutation and deterministic reruns. It returns a
machine-readable discrepancy list and fails closed: any doubt, parse
failure or missing evidence produces a discrepancy and a non-zero
verdict. No score adjudication: compatibility evidence only.

Offline, standard library only.
"""

import hashlib
import json
import os
import re
import statistics
import subprocess
import sys

FILES = ("rows.jsonl", "provisional.jsonl", "status.json")
SOURCES = (("rows.jsonl", "official"), ("provisional.jsonl", "provisional"))
REQUIRED_KEYS = ("side", "round", "head", "accepted", "elapsed_ms",
                 "requests", "fresh", "cached", "generated",
                 "summary_requests", "peak_context", "interventions",
                 "manual_review")
COUNT_KEYS = ("elapsed_ms", "requests", "fresh", "cached", "generated",
              "summary_requests", "peak_context", "interventions",
              "manual_review")
NUMERIC_KEYS = ("elapsed_ms", "requests", "fresh", "cached", "generated",
                "summary_requests", "peak_context", "interventions")
TOTAL_KEYS = tuple(key + "_total" for key in COUNT_KEYS) + (
    "rows", "elapsed_ms_median", "elapsed_ms_max", "peak_context_max")
SECTION_LABELS = ("pass", "failed", "review", "void")
REVIEW_STATES = ("pending", "owner-approved")
UNKNOWN = "unknown"
ANALYZER = os.path.join(os.path.dirname(os.path.abspath(__file__)),
                        "arena_analysis.py")
CLI_TIMEOUT = 120
PINNED_AB02 = {'provisional.jsonl': '9270c038a83bd9438d626bd4e6e4f765a1d4d5f09b2be29795aeeb4f50660068', 'rows.jsonl': '17504046c6d895ff948140fa344cb0d4144fed506a45de9a9f8a4570b16f545f', 'status.json': 'f2004becc45ebddb73ed57175b31419e31104a1f2d41b1ea853d8fb214251cbd'}


class ValidationError(ValueError):
    """Unusable gate input; the gate fails closed."""


def _sha256(path):
    with open(path, "rb") as handle:
        return hashlib.sha256(handle.read()).hexdigest()


def fixture_identity(directory):
    """sha256 of each evidence file; a missing file stays None."""
    identity = {}
    for name in FILES:
        path = os.path.join(directory, name)
        identity[name] = _sha256(path) if os.path.isfile(path) else None
    return identity


def _row_complete(row):
    """Independent completeness check over the documented row contract."""
    for key in REQUIRED_KEYS:
        if key not in row or row[key] is None:
            return False
    if not isinstance(row["side"], str) or not row["side"]:
        return False
    if isinstance(row["round"], bool) or not isinstance(row["round"], int) \
            or row["round"] < 0:
        return False
    if not isinstance(row["head"], str) or not row["head"]:
        return False
    if not isinstance(row["accepted"], bool):
        return False
    for key in NUMERIC_KEYS:
        value = row[key]
        if isinstance(value, bool) or not isinstance(value, (int, float)) \
                or value < 0:
            return False
    review = row["manual_review"]
    if isinstance(review, str):
        return review in REVIEW_STATES
    if isinstance(review, bool):
        return True
    return isinstance(review, (int, float)) and review >= 0


def _verdict_of(row):
    """Verdict label from the documented evidence contract, independently."""
    section = row.get("section")
    if section is None:
        if row.get("dispute"):
            return "disputed"
        return "accepted" if row["accepted"] is True else UNKNOWN
    if isinstance(section, str) and section.lower() in SECTION_LABELS:
        return section.lower()
    return UNKNOWN


def _key_label(row):
    return "side=%s:round=%s:head=%s" % (row.get("side", UNKNOWN),
                                         row.get("round", UNKNOWN),
                                         row.get("head", UNKNOWN))


def _dedupe(complete):
    """Last row per (side, round, head) is authoritative; earlier are retries."""
    last = {}
    for index, row in enumerate(complete):
        last[(row["side"], row["round"], row["head"])] = index
    kept, retries = [], 0
    for index, row in enumerate(complete):
        if last[(row["side"], row["round"], row["head"])] == index:
            kept.append(row)
        else:
            retries += 1
    return kept, retries


def _side_totals(rows):
    """Reference totals for one side's non-void rows, straight from raw values."""
    usable = [row for row in rows if _verdict_of(row) != "void"]
    if not usable:
        return UNKNOWN
    total = {"rows": len(usable)}
    for key in COUNT_KEYS:
        total[key + "_total"] = sum(row[key] for row in usable
                                    if not isinstance(row[key], str))
    total["elapsed_ms_median"] = statistics.median(
        row["elapsed_ms"] for row in usable)
    total["elapsed_ms_max"] = max(row["elapsed_ms"] for row in usable)
    total["peak_context_max"] = max(row["peak_context"] for row in usable)
    return total

def reference_totals(directory):
    """Reference derived directly from the raw files, independent of the analyzer."""
    if not os.path.isdir(directory):
        raise ValidationError("not a directory: %s" % directory)
    reference = {"directory": os.path.abspath(directory),
                 "identity": fixture_identity(directory), "sections": {}}
    status_path = os.path.join(directory, "status.json")
    status = None
    if os.path.isfile(status_path):
        try:
            with open(status_path, "r", encoding="utf-8") as handle:
                value = json.load(handle)
            status = value if isinstance(value, dict) else None
        except ValueError:
            status = None
    reference["status"] = status
    official_through = (status or {}).get("official_through")
    reference["official_through"] = (UNKNOWN if official_through is None
                                     else official_through)
    for name, _section_name in SOURCES:
        path = os.path.join(directory, name)
        section = {"present": os.path.isfile(path), "lines": 0,
                   "rows_total": 0, "malformed": 0, "incomplete": 0,
                   "duplicates": 0, "retries": 0, "voids": 0,
                   "verdicts": {}, "disputes": [], "sides": {},
                   "rounds": [], "review_states": dict.fromkeys(REVIEW_STATES, 0)}
        if section["present"]:
            complete = []
            with open(path, "r", encoding="utf-8") as handle:
                for line in handle:
                    if not line.strip():
                        continue
                    section["lines"] += 1
                    try:
                        row = json.loads(line)
                    except ValueError:
                        section["malformed"] += 1
                        continue
                    if not isinstance(row, dict):
                        section["malformed"] += 1
                        continue
                    section["rows_total"] += 1
                    if not _row_complete(row):
                        section["incomplete"] += 1
                        continue
                    complete.append(row)
            kept, retries = _dedupe(complete)
            section["retries"] = retries
            section["duplicates"] = len(complete) - len(kept)
            grouped = {}
            for row in kept:
                label = _verdict_of(row)
                if label == "void":
                    section["voids"] += 1
                section["verdicts"].setdefault(label, []).append(
                    _key_label(row))
                grouped.setdefault(row["side"], []).append(row)
                if row.get("review") or row["manual_review"]:
                    for state in REVIEW_STATES:
                        if row["manual_review"] == state:
                            section["review_states"][state] += 1
            section["verdicts"] = {label: keys for label, keys
                                   in sorted(section["verdicts"].items())}
            section["disputes"] = sorted(
                _key_label(row) for row in kept
                if row.get("dispute") is not None)
            section["sides"] = {side: _side_totals(rows)
                                for side, rows in sorted(grouped.items())}
            section["rounds"] = sorted({row["round"] for row in kept})
        reference["sections"][name] = section
    return reference


def _discrepancy(check, expected, actual):
    return {"check": check, "expected": expected, "actual": actual}


def _compare_totals(actual, expected, check):
    problems = []
    if not isinstance(actual, dict):
        return [_discrepancy(check, "dict-of-totals",
                             type(actual).__name__)]
    for key in TOTAL_KEYS:
        if actual.get(key) != expected[key]:
            problems.append(_discrepancy("%s:%s" % (check, key),
                                         expected[key], actual.get(key)))
    return problems


def _compare_section(section, expected, name):
    """One analyzer section against the independent raw reference."""
    problems = []
    if not expected["present"]:
        return [_discrepancy("section:%s" % name, "present", "missing")]
    if not isinstance(section, dict):
        return [_discrepancy("section:%s" % name, "dict",
                             type(section).__name__)]
    if section.get("rows_total") != expected["rows_total"]:
        problems.append(_discrepancy("section:%s:rows_total" % name,
                                     expected["rows_total"],
                                     section.get("rows_total")))
    for field, key in (("incomplete", "incomplete"), ("voids", "voids"),
                       ("duplicates", "duplicates")):
        actual = section.get(field)
        actual = len(actual) if isinstance(actual, list) else actual
        if actual != expected[key]:
            problems.append(_discrepancy("section:%s:%s" % (name, key),
                                         expected[key], actual))
    retries = section.get("retries")
    retries = len(retries) if isinstance(retries, list) else retries
    if retries != expected["retries"]:
        problems.append(_discrepancy("section:%s:retries" % name,
                                     expected["retries"], retries))
    if section.get("review_states") != expected["review_states"]:
        problems.append(_discrepancy("review-states", expected["review_states"],
                                     section.get("review_states")))
    verdicts = section.get("verdicts")
    if not isinstance(verdicts, dict):
        problems.append(_discrepancy("section:%s:verdicts" % name, "dict",
                                     type(verdicts).__name__))
    else:
        actual_labels = {label: len(keys)
                         for label, keys in verdicts.items()}
        expected_labels = {label: len(keys)
                           for label, keys in expected["verdicts"].items()}
        if actual_labels != expected_labels:
            problems.append(_discrepancy("section:%s:verdict-labels" % name,
                                         expected_labels, actual_labels))
        for label, keys in expected["verdicts"].items():
            actual_keys = sorted(verdicts.get(label, []))
            if actual_keys != sorted(keys):
                problems.append(_discrepancy(
                    "section:%s:verdict-keys:%s" % (name, label),
                    sorted(keys), actual_keys))
    disputes = section.get("disputes")
    if not isinstance(disputes, list):
        problems.append(_discrepancy("section:%s:disputes" % name, "list",
                                     type(disputes).__name__))
    else:
        actual_disputes = sorted(entry["key"] for entry in disputes
                                 if isinstance(entry, dict)
                                 and "key" in entry)
        if actual_disputes != expected["disputes"]:
            problems.append(_discrepancy("section:%s:disputes" % name,
                                         expected["disputes"],
                                         actual_disputes))
    rounds = section.get("rounds")
    rounds = sorted(rounds) if isinstance(rounds, list) else None
    if rounds != expected["rounds"]:
        problems.append(_discrepancy("section:%s:rounds" % name,
                                     expected["rounds"], rounds))
    sides = section.get("sides")
    if not isinstance(sides, dict) or sorted(sides) != sorted(expected["sides"]):
        problems.append(_discrepancy("section:%s:sides" % name,
                                     sorted(expected["sides"]),
                                     sorted(sides) if isinstance(sides, dict)
                                     else type(sides).__name__))
    else:
        for side, total in expected["sides"].items():
            problems += _compare_totals(
                sides[side], total, "section:%s:sides:%s" % (name, side))
    return problems


def compare_report(report, reference):
    """Full report comparison; returns the machine-readable discrepancy list."""
    if not isinstance(report, dict):
        return [_discrepancy("report", "dict", type(report).__name__)]
    problems = []
    if report.get("official_through") != reference["official_through"]:
        problems.append(_discrepancy(
            "official_through", reference["official_through"],
            report.get("official_through")))
    files = report.get("files")
    if not isinstance(files, dict):
        problems.append(_discrepancy("files", "dict", type(files).__name__))
    else:
        for name in FILES:
            expected = reference["identity"][name] is not None
            if files.get(name) is not expected:
                problems.append(_discrepancy("files:%s" % name, expected,
                                             files.get(name)))
    for name, section_name in SOURCES:
        problems += _compare_section(report.get(section_name),
                                     reference["sections"][name], name)
    return problems


_SUMMARY_RE = re.compile(
    r"^- rows: (\d+); duplicates: (\d+); voids: (\d+); disputes: (\d+); "
    r"retries preserved: (\d+); incomplete: (\d+)$", re.M)
_VERDICT_RE = re.compile(r"^- ([A-Za-z-]+) \((\d+)\): ", re.M)
_STATE_RE = re.compile(r"^- ([a-z-]+): (\d+)$", re.M)
_THROUGH_RE = re.compile(r"^- official_through: (.+)$", re.M)


def _markdown_section(text, name, section_name):
    """Lines of one ``## <section> (<file>)`` block, up to the next heading."""
    lines = text.splitlines()
    start = None
    for index, line in enumerate(lines):
        if line.startswith("## %s (%s)" % (section_name, name)):
            start = index + 1
            break
    if start is None:
        return None
    block = []
    for line in lines[start:]:
        if line.startswith("## "):
            break
        block.append(line)
    return block


def _compare_side_row(cells, total, side):
    problems = []
    if total == UNKNOWN:
        return [_discrepancy("markdown:sides:%s" % side, "unknown row",
                             cells)]
    if len(cells) != 12:
        return [_discrepancy("markdown:sides:%s:columns" % side, 12,
                             len(cells))]
    expected = [side, str(total["rows"]),
                str(total["elapsed_ms_median"]),
                str(total["elapsed_ms_max"]),
                str(total["requests_total"]),
                str(total["summary_requests_total"]),
                str(total["fresh_total"]), str(total["cached_total"]),
                str(total["generated_total"]),
                str(total["peak_context_max"]),
                str(total["interventions_total"]),
                str(total["manual_review_total"])]
    for column, want, got in zip(("side", "rows", "median", "max",
                                  "requests", "summary", "fresh", "cached",
                                  "generated", "peak", "interventions",
                                  "review"), expected, cells):
        if got != want:
            problems.append(_discrepancy("markdown:sides:%s:%s"
                                         % (side, column), want, got))
    return problems


def compare_markdown(text, reference):
    """Markdown CLI rendering against the same independent reference."""
    if not isinstance(text, str):
        return [_discrepancy("markdown", "str", type(text).__name__)]
    problems = []
    through = _THROUGH_RE.search(text)
    expected_through = reference["official_through"]
    want_through = UNKNOWN if expected_through is None else str(
        expected_through)
    got_through = through.group(1).strip() if through else None
    if got_through != want_through:
        problems.append(_discrepancy("markdown:official_through",
                                     want_through, got_through))
    for name, section_name in SOURCES:
        block = _markdown_section(text, name, section_name)
        expected = reference["sections"][name]
        if block is None:
            problems.append(_discrepancy("markdown:section:%s" % name,
                                         "present", "missing"))
            continue
        summary = _SUMMARY_RE.search("\n".join(block))
        if summary is None:
            problems.append(_discrepancy("markdown:section:%s:summary" % name,
                                         "present", "missing"))
            continue
        rows, duplicates, voids, disputes, retries, incomplete = (
            int(group) for group in summary.groups())
        for field, got, want in (
                ("rows", rows, expected["rows_total"]),
                ("duplicates", duplicates, expected["duplicates"]),
                ("voids", voids, expected["voids"]),
                ("disputes", disputes, len(expected["disputes"])),
                ("retries", retries, expected["retries"]),
                ("incomplete", incomplete, expected["incomplete"])):
            if got != want:
                problems.append(_discrepancy(
                    "markdown:section:%s:%s" % (name, field), want, got))
        text_block = "\n".join(block)
        verdict_counts = {}
        for match in _VERDICT_RE.finditer(text_block):
            verdict_counts[match.group(1)] = int(match.group(2))
        expected_verdicts = {label: len(keys) for label, keys
                             in expected["verdicts"].items()}
        if verdict_counts != expected_verdicts:
            problems.append(_discrepancy(
                "markdown:section:%s:verdicts" % name,
                expected_verdicts, verdict_counts))
        state_counts = {match.group(1): int(match.group(2))
                        for match in _STATE_RE.finditer(text_block)}
        if state_counts != expected["review_states"]:
            problems.append(_discrepancy(
                "markdown:section:%s:review_states" % name,
                expected["review_states"], state_counts))
        for label, keys in expected["verdicts"].items():
            prefix = "- %s (%s): " % (label, len(keys))
            found = [line[len(prefix):] for line in block if line.startswith(prefix)]
            if len(found) != 1 or sorted(found[0].split(", ")) != sorted(keys):
                problems.append(_discrepancy("markdown:keys:" + label, keys, found))
        for side, totals in expected["sides"].items():
            prefix = "- %s total time (ms): " % side
            times = [line[len(prefix):] for line in block if line.startswith(prefix)]
            if times != [str(totals["elapsed_ms_total"])]:
                problems.append(_discrepancy("markdown:elapsed:" + side,
                                             totals["elapsed_ms_total"], times))
        sides = {}
        for line in block:
            if not line.startswith("| ") or line.startswith("| side") \
                    or set(line) <= set("|- "):
                continue
            cells = [cell.strip() for cell in
                     line.strip().strip("|").split("|")]
            if cells[0] in sides:
                problems.append(_discrepancy("markdown:duplicate", 1, cells[0]))
            sides[cells[0]] = cells
        if sorted(sides) != sorted(expected["sides"]):
            problems.append(_discrepancy(
                "markdown:section:%s:sides" % name,
                sorted(expected["sides"]), sorted(sides)))
        else:
            for side, total in expected["sides"].items():
                problems += _compare_side_row(sides[side], total, side)
    return problems


def _run_cli(directory, markdown):
    command = [sys.executable, "-B", ANALYZER, str(directory)]
    if markdown:
        command.append("--markdown")
    return subprocess.run(command, capture_output=True, text=True,
                          timeout=CLI_TIMEOUT)


def run_gate(directory):
    """Full compatibility gate; returns a machine-readable result dict."""
    result = {"gate": "historical_validation", "directory": str(directory),
              "ok": False, "discrepancies": [], "identity": {},
              "official_through": None}
    try:
        reference = reference_totals(directory)
        result["identity"] = reference["identity"]
        result["official_through"] = reference["official_through"]
        problems = []
        for name in FILES:
            if reference["identity"][name] is None:
                problems.append(_discrepancy("missing-evidence", name, None))
        for name in reference["sections"]:
            section = reference["sections"][name]
            if section["malformed"]:
                problems.append(_discrepancy("malformed-raw:%s" % name,
                                             0, section["malformed"]))
        before = fixture_identity(directory)
        if before != PINNED_AB02 or before != reference["identity"]:
            problems.append(_discrepancy("fixture-identity", PINNED_AB02, before))
            result["discrepancies"] = problems
            return result
        json_outputs = []
        for _attempt in range(2):
            completed = _run_cli(directory, markdown=False)
            if completed.returncode != 0:
                problems.append(_discrepancy(
                    "cli:json:exit", 0, completed.returncode))
            if completed.stderr.strip():
                problems.append(_discrepancy(
                    "cli:json:stderr", "", completed.stderr.strip()))
            json_outputs.append(completed.stdout)
        markdown_run = _run_cli(directory, markdown=True)
        again = _run_cli(directory, markdown=True)
        if again.returncode or again.stderr.strip() or again.stdout != markdown_run.stdout:
            problems.append(_discrepancy("markdown-rerun", "identical", "different"))
        if markdown_run.returncode != 0:
            problems.append(_discrepancy(
                "cli:markdown:exit", 0, markdown_run.returncode))
        if markdown_run.stderr.strip():
            problems.append(_discrepancy(
                "cli:markdown:stderr", "", markdown_run.stderr.strip()))
        after = fixture_identity(directory)
        result["identity"] = after
        if before != after:
            problems.append(_discrepancy("fixture-mutation", before, after))
        if json_outputs[0] != json_outputs[1]:
            problems.append(_discrepancy("deterministic-rerun", "identical",
                                         "differing"))
        report = None
        if json_outputs[0]:
            try:
                report = json.loads(json_outputs[0])
            except ValueError as exc:
                problems.append(_discrepancy("cli:json:parse", "json",
                                             str(exc)))
        if report is None:
            problems.append(_discrepancy("cli:json:missing", "object", None))
        else:
            problems += compare_report(report, reference)
        if markdown_run.returncode == 0:
            problems += compare_markdown(markdown_run.stdout, reference)
        result["discrepancies"] = problems
        result["ok"] = not problems
    except ValidationError as exc:
        result["discrepancies"].append(
            _discrepancy("gate-error", "valid-directory", str(exc)))
    except Exception as exc:  # fail closed on any doubt
        result["discrepancies"].append(
            _discrepancy("gate-error", "clean-run",
                         "%s: %s" % (type(exc).__name__, exc)))
    return result


def main(argv=None):
    """CLI: print the machine-readable gate result; exit 0 only when clean."""
    import argparse
    default = os.path.join(os.path.dirname(os.path.abspath(__file__)),
                           os.pardir, "benchmark", "ab02-redacted")
    parser = argparse.ArgumentParser(
        prog="historical_validation",
        description="E52 independent offline compatibility gate for "
                    "arena_analysis over a frozen historical record.")
    parser.add_argument("directory", nargs="?", default=default,
                        help="evidence directory (default: the frozen "
                             "ab02-redacted fixture)")
    args = parser.parse_args(argv)
    result = run_gate(args.directory)
    print(json.dumps(result, sort_keys=True, indent=1) + "\n", end="")
    return 0 if result["ok"] else 1


if __name__ == "__main__":
    raise SystemExit(main())
