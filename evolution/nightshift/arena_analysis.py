"""E49 Arena post-race analysis.

Read-only CLI plus a JSON and Markdown report over an operator-supplied
offline directory containing ``rows.jsonl``, ``provisional.jsonl`` and
``status.json``. AB02 row keys are validated; official, provisional,
void, incomplete and dispute evidence stay in separate sections.
Retries are preserved without double counting; gaps and duplicates are
detected. Comparable timing, token and request totals, recurring
failures and evidence-linked CWAL recommendations are reported. The
E44-E48 public APIs are integrated through one compact offline replay
built from synthetic receipts only.

Runnable from the checkout root (stdlib only; reads the directory and
prints to stdout, never writes into it):

    python3 -B evolution/nightshift/arena_analysis.py DIRECTORY
    python3 -B evolution/nightshift/arena_analysis.py DIRECTORY --markdown

Missing files, missing keys or missing values stay ``"unknown"``; they
are never zero-filled. No self-scoring, no titles, no live data.

API (JSON-compatible, stdlib only):

- ``ANALYSIS_ID``, ``REPLAY_ID``, ``UNKNOWN``, ``FILES``, ``ROW_KEYS``,
  ``OPTIONAL_ROW_KEYS``, ``LIMITS``, ``AnalysisError``
- ``load_directory(directory)``
- ``check_row(row)``, ``row_key(row)``
- ``offline_replay()``
- ``analyze(directory)``
- ``to_json(report)``, ``render_markdown(report)``
- ``main(argv=None)``
"""

import argparse
import json
import os
import statistics
import sys
import tempfile

import arena_attribution as attribution
import arena_deadlines as deadlines
import arena_experiments as experiments
import arena_recovery as recovery
import arena_telemetry as telemetry

ANALYSIS_ID = "v3-nightshift-arena-analysis-e49"
REPLAY_ID = "v3-nightshift-arena-replay-e49"
UNKNOWN = "unknown"
FILES = ("rows.jsonl", "provisional.jsonl", "status.json")
ROW_KEYS = ("side", "round", "head", "accepted", "elapsed_ms", "requests",
            "fresh", "cached", "generated", "summary_requests",
            "peak_context", "interventions", "manual_review")
OPTIONAL_ROW_KEYS = ("dispute", "review")
REVIEW_STATES = ("pending", "owner-approved")
SECTION_VALUES = ("pass", "failed", "review")
_COUNT_KEYS = ("elapsed_ms", "requests", "fresh", "cached", "generated",
               "summary_requests", "peak_context", "interventions",
               "manual_review")
_NUMERIC_KEYS = ("elapsed_ms", "requests", "fresh", "cached", "generated",
                 "summary_requests", "peak_context", "interventions")
LIMITS = (
    "offline historical records and synthetic replay only; no live data",
    "missing files, keys or values stay unknown; never zero-filled",
    "retries are preserved but excluded from totals; the latest row per "
    "side/round/head is authoritative",
    "provisional rows never enter official totals",
    "void and incomplete costs are reported separately, never summed",
    "no self-scoring and no titles",
    "E44-E48 replay uses synthetic receipts; the E47 store is a "
    "disposable temporary directory removed afterwards",
)


class AnalysisError(ValueError):
    """Bad directory or unusable evidence layout."""


def load_directory(directory):
    """Read the three evidence files read-only; missing stays unknown."""
    if not os.path.isdir(directory):
        raise AnalysisError("not a directory: %s" % directory)
    files = {}
    findings = []
    for name in FILES:
        path = os.path.join(directory, name)
        if not os.path.isfile(path):
            files[name] = {"present": False, "value": UNKNOWN}
            continue
        with open(path, "r", encoding="utf-8") as handle:
            text = handle.read()
        if name == "status.json":
            try:
                value = json.loads(text)
            except ValueError:
                value = UNKNOWN
            if not isinstance(value, dict):
                value = UNKNOWN
                findings.append("malformed:status.json")
            files[name] = {"present": True, "value": value}
            continue
        rows, bad = [], []
        for number, line in enumerate(text.splitlines(), 1):
            if not line.strip():
                continue
            try:
                row = json.loads(line)
            except ValueError:
                bad.append(number)
                continue
            if not isinstance(row, dict):
                bad.append(number)
                continue
            rows.append(row)
        if bad:
            findings.append("malformed:%s:lines=%s"
                            % (name, ",".join(str(b) for b in bad)))
        files[name] = {"present": True, "value": rows}
    return {"directory": directory, "files": files, "findings": findings}


def check_row(row):
    """Return ``(complete, problems)`` for one raw AB02 row."""
    problems = []
    for key in ROW_KEYS:
        if key not in row or row[key] is None:
            problems.append("missing:%s" % key)
    if not problems:
        if not isinstance(row["side"], str) or not row["side"]:
            problems.append("invalid:side")
        if isinstance(row["round"], bool) or not isinstance(row["round"], int) \
                or row["round"] < 0:
            problems.append("invalid:round")
        if not isinstance(row["head"], str) or not row["head"]:
            problems.append("invalid:head")
        if not isinstance(row["accepted"], bool):
            problems.append("invalid:accepted")
        for key in _NUMERIC_KEYS:
            value = row[key]
            if isinstance(value, bool) or not isinstance(value, (int, float)) \
                    or value < 0:
                problems.append("invalid:%s" % key)
        review = row["manual_review"]
        if isinstance(review, str):
            if review not in REVIEW_STATES:
                problems.append("invalid:manual_review")
        elif isinstance(review, bool):
            pass
        elif not isinstance(review, (int, float)) or review < 0:
            problems.append("invalid:manual_review")
    return (not problems), problems


def row_key(row):
    """Stable display label for one row, tolerant of missing fields."""
    return "side=%s:round=%s:head=%s" % (row.get("side", UNKNOWN),
                                         row.get("round", UNKNOWN),
                                         row.get("head", UNKNOWN))


def _key_of(row):
    return (row["side"], row["round"], row["head"])


def _label(key):
    return "side=%s:round=%d:head=%s" % key


def _split_retries(rows):
    """Latest row per key is authoritative; earlier retries are kept."""
    last = {}
    for index, row in enumerate(rows):
        last[_key_of(row)] = index
    kept, retries = [], []
    for index, row in enumerate(rows):
        key = _key_of(row)
        if last[key] == index:
            kept.append(row)
        else:
            retries.append({"key": _label(key),
                            "note": "retry preserved; superseded by the "
                                    "latest row; not double counted"})
    return kept, retries, len(rows) - len(kept)


def detect_gaps(kept):
    """Intra-side round holes plus side/round combinations never run."""
    gaps = []
    sides = {}
    for row in kept:
        sides.setdefault(row["side"], set()).add(row["round"])
    for side in sorted(sides):
        rounds = sorted(sides[side])
        for value in range(rounds[0], rounds[-1] + 1):
            if value not in sides[side]:
                gaps.append("gap:%s:%d" % (side, value))
    union = set()
    for rounds in sides.values():
        union |= rounds
    for side in sorted(sides):
        for value in sorted(union - sides[side]):
            gaps.append("cross-gap:%s:%d" % (side, value))
    return sorted(set(gaps))
def _totals(rows):
    """Sums over usable rows; unknown when nothing is usable."""
    if not rows:
        return UNKNOWN
    total = {"rows": len(rows)}
    for key in _COUNT_KEYS:
        total[key + "_total"] = sum(row[key] for row in rows
                                   if not isinstance(row[key], str))
    total["elapsed_ms_median"] = statistics.median(
        row["elapsed_ms"] for row in rows)
    total["elapsed_ms_max"] = max(row["elapsed_ms"] for row in rows)
    total["peak_context_max"] = max(row["peak_context"] for row in rows)
    return total


def _verdict(row):
    # Official acceptance is independent of provisional performance.
    section = row.get("section")
    if section is None:
        if row.get("dispute"):
            return "disputed"
        return "accepted" if row["accepted"] else UNKNOWN
    if isinstance(section, str):
        label = section.lower()
        if label in SECTION_VALUES or label == "void":
            return label
    return UNKNOWN


def _side_totals(kept):
    sides = {}
    for row in kept:
        sides.setdefault(row["side"], []).append(row)
    return {side: _totals([r for r in rows if _verdict(r) != "void"])
            for side, rows in sorted(sides.items())}


def _comparisons(kept):
    """Per-round cross-side timing; comparable needs two or more sides."""
    by_round = {}
    for row in kept:
        if row["accepted"] and _verdict(row) in ("pass", "accepted"):
            by_round.setdefault(row["round"], {}).setdefault(
                row["side"], []).append(row)
    rounds = []
    for round_no in sorted(by_round):
        sides = {}
        for side in sorted(by_round[round_no]):
            rows = by_round[round_no][side]
            sides[side] = {
                "rows": len(rows),
                "elapsed_ms_median": statistics.median(
                    r["elapsed_ms"] for r in rows),
                "elapsed_ms_max": max(r["elapsed_ms"] for r in rows),
                "requests_total": sum(r["requests"] for r in rows),
            }
        rounds.append({"round": round_no, "comparable": len(sides) >= 2,
                       "sides": sides})
    return rounds


def _failure_signature(row):
    flags = []
    if not row["accepted"]:
        flags.append("not-accepted")
    if row["manual_review"] and row["manual_review"] != "owner-approved":
        flags.append("manual-review")
    if row["interventions"] > 0:
        flags.append("interventions")
    if row.get("dispute") is not None:
        flags.append("dispute")
    if row.get("review"):
        flags.append("review-flag")
    return ",".join(flags) or "unspecified"


def _recurring(rows):
    """Failure signatures seen at least twice across kept rows."""
    groups = {}
    for row in rows:
        if _verdict(row) in ("accepted", "pass"):
            continue
        groups.setdefault(_failure_signature(row), []).append(
            _label(_key_of(row)))
    return [{"signature": signature, "count": len(keys), "rows": keys}
            for signature, keys in sorted(groups.items()) if len(keys) >= 2]


def _section(raw, source):
    """One evidence file as an isolated section; missing stays unknown."""
    if raw is UNKNOWN:
        return {"source": source, "status": UNKNOWN}
    complete, incomplete = [], []
    for index, row in enumerate(raw):
        ok, problems = check_row(row)
        if ok:
            complete.append(row)
        else:
            incomplete.append({"index": index, "key": row_key(row),
                               "problems": problems})
    kept, retries, duplicates = _split_retries(complete)
    verdicts = {}
    for row in kept:
        verdicts.setdefault(_verdict(row), []).append(row_key(row))
    voids = [{"key": row_key(row), "note": "explicit void",
              "usage": _totals([row])} for row in kept
             if _verdict(row) == "void"]
    disputes = [{"key": _label(_key_of(row)), "dispute": row["dispute"]}
                for row in kept if row.get("dispute") is not None]
    reviews = [{"key": _label(_key_of(row)),
                "manual_review": row["manual_review"],
                "review": row.get("review")} for row in kept
               if row.get("review") or row["manual_review"]]
    return {
        "source": source,
        "status": "ok",
        "rows_total": len(raw),
        "incomplete": incomplete,
        "voids": voids,
        "verdicts": verdicts,
        "review_states": {state: sum(r["manual_review"] == state for r in kept)
                          for state in REVIEW_STATES},
        "disputes": disputes,
        "reviews": reviews,
        "retries": retries,
        "duplicates": duplicates,
        "gaps": detect_gaps(kept),
        "rounds": sorted({row["round"] for row in kept}),
        "sides": _side_totals(kept),
        "comparisons": _comparisons(kept),
        "recurring_failures": _recurring(kept),
    }


class _ScriptedExecutor:
    """Synthetic E44 executor: canned receipts, clock advanced per case."""

    def __init__(self, clock, results):
        self.clock = clock
        self.results = dict(results)
        self.calls = []

    def execute(self, fixture, args, budget):
        self.calls.append((fixture, list(args), budget))
        self.clock.advance(0.5)
        result = self.results.get(fixture)
        if result is None:
            return {"exit": 0, "output": "", "cleanup": True}
        return dict(result)


_PASS = {"exit": 0, "output": "", "cleanup": True}
_FAIL = {"exit": 1, "output": "AssertionError: synthetic replay failure",
         "cleanup": True}


def _replay_deadlines():
    clock = deadlines.FakeClock(start=0.0)
    prior_cases = [{"script": "alpha"}, {"script": "beta"}]
    prior = deadlines.referee_run(
        prior_cases, clock=clock,
        executor=_ScriptedExecutor(clock, {"alpha": _FAIL}),
        side="side-A", round_id=1, head="synthetic-prior")
    current_cases = [{"script": "alpha"}, {"script": "beta"},
                     {"script": "gamma"}, {"script": "delta"}]
    current = deadlines.referee_run(
        current_cases, clock=clock,
        executor=_ScriptedExecutor(clock, {"alpha": _FAIL,
                                           "gamma": _FAIL,
                                           "delta": _FAIL}),
        side="side-A", round_id=2, head="synthetic-current")
    return prior, current


def _replay_attribution(prior, current):
    contracts = (attribution.contract(
        deadlines.input_fingerprint({"script": "delta"}), "violated",
        "synthetic replay attestation"),)
    adjudication = attribution.adjudicate(prior, current, contracts)
    return {"harness": adjudication["adjudication"],
            "counts": adjudication["counts"],
            "verdicts": {fp: item["verdict"] for fp, item
                         in sorted(adjudication["attribution"].items())},
            "cost": adjudication["cost"]}


def _replay_experiments():
    spec = {
        "tasks": [{"task": "synthetic-task", "seed": 7,
                   "task_digest": "digest-synthetic",
                   "model_revision": "rev-1",
                   "limits": {"case_seconds": 90, "suite_seconds": 600},
                   "permissions": "perm-synthetic",
                   "evaluator": "eval-synthetic",
                   "context": "ctx-synthetic",
                   "environment": "env-synthetic"}],
        "rotations": 2,
        "workspaces": ["ws-%d" % i for i in range(7)],
        "policies": {"champion": "policy-champion",
                     "kestrel": "policy-kestrel",
                     "control": "policy-control"},
    }
    manifest = experiments.generate(spec)
    verification = experiments.verify(manifest)
    return manifest, {"manifest": verification["manifest"],
                      "digest_ok": verification["digest_ok"],
                      "findings": verification["findings"],
                      "confounds": verification["confounds"],
                      "comparable": verification["comparability"]["all"],
                      "counts": verification["counts"]}


def _replay_recovery(manifest):
    with tempfile.TemporaryDirectory(prefix="cwal-e49-replay-") as workdir:
        store = recovery.FileStore(os.path.join(workdir, "state.json"))
        dispatcher = recovery.FakeDispatcher(quiet=True,
                                             usage={"tokens": 0})
        token = recovery.claim(store, "synthetic-session")
        binding = {"manifest": manifest["digest"], "side": "champion",
                   "round": 1, "head": "synthetic-head",
                   "session": "synthetic-session"}
        checkpoint = {"manifest": manifest["digest"], "clean": True}
        receipts = [{"synthetic": True, "receipt": "r-1"}]
        pause_view = recovery.request_pause(
            store, dispatcher,
            dict(binding, owner=token, receipts=receipts,
                 checkpoint=checkpoint))
        resume_view = recovery.request_resume(
            store, dispatcher,
            dict(binding, owner=token, receipts=receipts,
                 checkpoint=checkpoint))
        recovered = recovery.recover(store, dispatcher)
        final = recovery.status(store)
    return {"recovery": final["recovery"], "phase": final["phase"],
            "pause": pause_view["phase"], "resume": resume_view["phase"],
            "attempts": final["attempts"], "effects": final["effects"],
            "recover_completed": list(recovered["completed"]),
            "recover_unconfirmed": list(recovered["unconfirmed"])}


def _replay_telemetry():
    events = [
        {"op": "sample", "source": "adapter", "updated": 1000,
         "state": "running", "session": "synthetic-session",
         "side": "champion", "round": 1},
        {"op": "failure", "source": "grafana", "reason": "transport"},
        {"op": "page"},
        {"op": "advance", "ms": 100},
        {"op": "sample", "source": "adapter", "updated": 1100,
         "state": "complete", "session": "synthetic-session",
         "side": "champion", "round": 2},
    ]
    timeline = telemetry.replay(events)
    views = timeline["views"]
    return {"telemetry": telemetry.TELEMETRY_ID, "views": len(views),
            "final": views[-1]}


def offline_replay():
    """Compact deterministic E44-E48 integration on synthetic receipts.

    Every receipt is JSON-compatible and self-contained; the E47 state
    lives in a disposable temporary directory that is removed here.
    Missing evidence stays unknown; nothing is scored and no title is
    granted.
    """
    prior, current = _replay_deadlines()
    manifest, e46 = _replay_experiments()
    return {
        "replay": REPLAY_ID,
        "synthetic": True,
        "E44": {"harness": prior["harness"],
                "prior_counts": prior["counts"],
                "current_counts": current["counts"],
                "prior_cost": prior["cost"],
                "current_cost": current["cost"]},
        "E45": _replay_attribution(prior, current),
        "E46": e46,
        "E47": _replay_recovery(manifest),
        "E48": _replay_telemetry(),
    }
def _recommendations(report):
    """Actionable CWAL recommendations, each linked to its evidence."""
    recs = []

    def add(action, evidence):
        recs.append({"id": "rec-%02d" % (len(recs) + 1),
                     "action": action, "evidence": [str(e) for e in evidence]})

    for name in ("official", "provisional"):
        section = report[name]
        if section.get("status") != "ok":
            add("Recover %s from the operator; its evidence stays unknown"
                % section["source"], [section["source"]])
            continue
        for gap in section["gaps"]:
            add("Re-run the missing coverage before treating totals as "
                "complete", [gap])
        for retry in section["retries"]:
            add("Confirm retry intent; totals count the latest row only",
                [retry["key"]])
        for void in section["voids"]:
            add("Re-run the voided side and round as an infrastructure "
                "void; its cost stays excluded", [void["key"]])
        for dispute in section["disputes"]:
            add("Route the dispute to independent review; block adoption "
                "while it is open", [dispute["key"]])
        for item in section["recurring_failures"]:
            add("Add a regression case for the recurring failure "
                "signature", [item["signature"]] + item["rows"][:3])
        if section["incomplete"]:
            add("Restore missing row fields; incomplete costs stay "
                "excluded from totals",
                ["%s (%s)" % (item["key"], ",".join(item["problems"]))
                 for item in section["incomplete"]])
        sides = section["sides"]
        intervened = [side for side, total in sides.items()
                      if total is not UNKNOWN
                      and total.get("interventions_total", 0) > 0]
        if intervened:
            add("Investigate manual interventions before the next round",
                intervened)
    if report["official_through"] == UNKNOWN:
        add("Recover official_through from status.json; the official "
            "cutoff stays unknown", ["status.json"])
    verdicts = report["replay"]["E45"]["counts"]
    if verdicts.get("unknown"):
        add("Attach attestation contracts to unresolved replay failures",
            ["replay:E45"])
    if report["findings"]:
        add("Resolve loader findings before trusting the report",
            report["findings"])
    return recs


def analyze(directory):
    """Full read-only analysis of one operator-supplied directory."""
    loaded = load_directory(directory)
    files = loaded["files"]
    findings = list(loaded["findings"])

    def raw(name):
        return files[name]["value"] if files[name]["present"] else UNKNOWN

    official = _section(raw("rows.jsonl"), "rows.jsonl")
    provisional = _section(raw("provisional.jsonl"), "provisional.jsonl")
    status_value = raw("status.json")
    official_through = UNKNOWN
    if isinstance(status_value, dict):
        official_through = status_value.get("official_through", UNKNOWN)
    if isinstance(official_through, int) and provisional.get("status") == "ok":
        beyond = [r for r in provisional["rounds"] if r > official_through]
        if beyond:
            findings.append("provisional-beyond-official-through:%s"
                            % ",".join(str(r) for r in beyond))
    report = {
        "analysis": ANALYSIS_ID,
        "directory": os.path.abspath(directory),
        "files": {name: files[name]["present"] for name in FILES},
        "findings": sorted(set(findings)),
        "official_through": official_through,
        "official": official,
        "provisional": provisional,
        "replay": offline_replay(),
        "self_scored": False,
        "titles": [],
        "live_data": False,
        "limits": list(LIMITS),
    }
    report["recommendations"] = _recommendations(report)
    return report


def to_json(report):
    """Canonical deterministic JSON text for one report."""
    return json.dumps(report, sort_keys=True, indent=1, default=str) + "\n"


def _md(value):
    return UNKNOWN if value is UNKNOWN else str(value)


def render_markdown(report):
    """Markdown rendering of the same evidence sections as the JSON."""
    lines = ["# Arena post-race analysis (E49)", ""]
    lines.append("- analysis: %s" % report["analysis"])
    lines.append("- directory: %s" % report["directory"])
    lines.append("- official_through: %s" % _md(report["official_through"]))
    lines.append("- self-scored: no; titles: none; live data: no")
    if report["findings"]:
        lines.append("- findings: %s" % ", ".join(report["findings"]))
    for name in ("official", "provisional"):
        section = report[name]
        lines += ["", "## %s (%s)" % (name, section["source"])]
        if section.get("status") != "ok":
            lines.append("- status: unknown")
            continue
        lines.append("- rows: %d; duplicates: %d; voids: %d; disputes: %d; "
                     "retries preserved: %d; incomplete: %d"
                     % (section["rows_total"], section["duplicates"],
                        len(section["voids"]), len(section["disputes"]),
                        len(section["retries"]), len(section["incomplete"])))
        for verdict, keys in sorted(section["verdicts"].items()):
            lines.append("- %s (%d): %s" % (verdict, len(keys), ", ".join(keys)))
        for state, count in section["review_states"].items():
            lines.append("- %s: %d" % (state, count))
        lines.append("- gaps: %s" % (", ".join(section["gaps"]) or "none"))
        lines.append("- recurring failures: %d"
                     % len(section["recurring_failures"]))
        lines += ["", "| side | rows | elapsed median | elapsed max | "
                  "requests | summary requests | fresh | cached | generated "
                  "| peak ctx | interventions | manual review |",
                  "|---|---|---|---|---|---|---|---|---|---|---|---|"]
        for side, total in section["sides"].items():
            if total is UNKNOWN:
                lines.append("| %s | %s |" % (side, " | unknown " * 11))
                continue
            lines.append("| %s | %d | %s | %d | %d | %d | %d | %d | %d "
                         "| %d | %d | %d |"
                         % (side, total["rows"], total["elapsed_ms_median"],
                            total["elapsed_ms_max"], total["requests_total"],
                            total["summary_requests_total"],
                            total["fresh_total"], total["cached_total"],
                            total["generated_total"],
                            total["peak_context_max"],
                            total["interventions_total"],
                            total["manual_review_total"]))
        for side, total in section["sides"].items():
            if total is not UNKNOWN:
                lines.append("- %s total time (ms): %s" % (side, total["elapsed_ms_total"]))
        for item in section["comparisons"]:
            if item["comparable"]:
                lines.append("- round %d: comparable across %d sides"
                             % (item["round"], len(item["sides"])))
        for item in section["recurring_failures"]:
            lines.append("- recurring %s x%d: %s"
                         % (item["signature"], item["count"],
                            ", ".join(item["rows"])))
    replay = report["replay"]
    lines += ["", "## Replay receipts (synthetic, %s)" % replay["replay"]]
    lines.append("- E44 deadlines: prior %s; current %s"
                 % (replay["E44"]["prior_counts"],
                    replay["E44"]["current_counts"]))
    lines.append("- E45 attribution: %s" % replay["E45"]["counts"])
    lines.append("- E46 experiments: digest_ok=%s findings=%s comparable=%s"
                 % (replay["E46"]["digest_ok"], replay["E46"]["findings"],
                    replay["E46"]["comparable"]))
    lines.append("- E47 recovery: %s (pause=%s resume=%s attempts=%d)"
                 % (replay["E47"]["phase"], replay["E47"]["pause"],
                    replay["E47"]["resume"], replay["E47"]["attempts"]))
    lines.append("- E48 telemetry: %d views; final round=%s reason=%s"
                 % (replay["E48"]["views"], replay["E48"]["final"]["round"],
                    replay["E48"]["final"]["reason"]))
    lines += ["", "## Recommendations"]
    for rec in report["recommendations"]:
        lines.append("- %s: %s (evidence: %s)"
                     % (rec["id"], rec["action"], ", ".join(rec["evidence"])))
    lines += ["", "## Limits"]
    for limit in report["limits"]:
        lines.append("- %s" % limit)
    lines += ["", "## Runnable command", "```",
              "python3 -B evolution/nightshift/arena_analysis.py DIRECTORY",
              "python3 -B evolution/nightshift/arena_analysis.py "
              "DIRECTORY --markdown", "```", ""]
    return "\n".join(lines)


def main(argv=None):
    """CLI: print the JSON report, or Markdown with ``--markdown``."""
    parser = argparse.ArgumentParser(
        prog="arena_analysis",
        description="Read-only E49 Arena post-race analysis over an "
                    "offline evidence directory.")
    parser.add_argument("directory",
                        help="operator-supplied directory holding "
                             "rows.jsonl, provisional.jsonl, status.json")
    parser.add_argument("--markdown", action="store_true",
                        help="render Markdown instead of JSON")
    args = parser.parse_args(argv)
    try:
        report = analyze(args.directory)
    except AnalysisError as exc:
        print("analysis error: %s" % exc, file=sys.stderr)
        return 2
    if args.markdown:
        print(render_markdown(report), end="")
    else:
        print(to_json(report), end="")
    return 0


if __name__ == "__main__":
    raise SystemExit(main())
