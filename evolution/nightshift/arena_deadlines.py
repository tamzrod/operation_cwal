"""E44 offline referee deadlines: per-case and suite budgets.

AB02 mistakenly applied a single 90 second bound to the whole cumulative
suite and seven timeouts had to be regraded on unchanged commits. This
module separates the two bounds: a per-case deadline (default 90s) and a
suite deadline (default 600s). Before each case the referee passes the
smaller of the remaining case budget and the remaining suite budget to
the executor.

The clock and the sandbox executor are injected: long cases are graded
with a fake clock, and real bounded subprocess runs execute trusted
disposable Python fixtures without a shell. Every executed case records
elapsed, limit hit, exit, side, round, head and harness identity, and
requires cleanup proof. Outcomes distinguish assertion failure, timeout
and infrastructure error. Voids are scoped to the affected side and
round: one timeout never voids the rest of the suite. Uncertain effects
are never retried inside a run; explicit same-input regrades preserve
the original receipts and cost accounting.

JSON-compatible API (standard library only, offline)::

    HARNESS_ID                       harness identity string
    DEFAULT_CASE_SECONDS  = 90.0     per-case bound
    DEFAULT_SUITE_SECONDS = 600.0    cumulative suite bound
    FakeClock(start=0.0)             injectable monotonic clock, advance(dt)
    SubprocessExecutor().execute(fixture, args, budget)
                                     bounded no-shell subprocess run;
                                     returns cleanup/exit/output/timed_out
    referee_run(cases, clock=None, executor=None, side=..., round_id=...,
                head=..., case_seconds=..., suite_seconds=...)
                                     grades a cumulative suite; returns a
                                     report with per-case records
    regrade(report, cases, head=None, run=None)
                                     explicit regrade; same input keeps
                                     receipts and cost, new input reruns
    input_fingerprint(case)          stable hash of a case specification

Each case is ``{"script": path, "args": [...], "case_seconds": optional
per-case override}``. Each record carries side, round, head, elapsed,
limit_hit (``"case"``/``"suite"``/None), exit, outcome
(``"pass"``/``"assertion_failure"``/``"crash"``/``"timeout"``/
``"infra_error"``), void, cleanup, fingerprint and harness.
"""
import hashlib
import json
import shutil
import subprocess
import sys
import tempfile
import time
from pathlib import Path

HARNESS_ID = "v3-nightshift-arena-deadlines-e44"
DEFAULT_CASE_SECONDS = 90.0
DEFAULT_SUITE_SECONDS = 600.0


class FakeClock:
    """Injectable monotonic clock. Call for the current time; advance(dt)."""

    def __init__(self, start=0.0):
        self._now = float(start)

    def __call__(self):
        return self._now

    def advance(self, dt):
        self._now += float(dt)


def input_fingerprint(case):
    """Stable JSON-compatible hash of one case specification."""
    payload = {
        "script": str(case["script"]),
        "args": [str(a) for a in case.get("args", [])],
        "case_seconds": case.get("case_seconds"),
    }
    return hashlib.sha256(
        json.dumps(payload, sort_keys=True).encode("utf-8")).hexdigest()


class SubprocessExecutor:
    """Sandbox executor: bounded subprocess on a disposable fixture.

    Runs ``[sys.executable, -B, fixture, ...args]`` without a shell in a
    fresh private working directory and requires cleanup proof. Returns
    ``{"cleanup", "exit", "output", "timed_out"?}`` or an
    ``infra_error`` record when the fixture is missing.
    """

    def execute(self, fixture, args, budget):
        script = Path(fixture)
        if not script.is_file():
            return {"cleanup": False, "exit": None, "output": "",
                    "infra_error": "missing fixture: %s" % script}
        workdir = tempfile.mkdtemp(prefix="arena-deadlines-")
        record = {"cleanup": False, "exit": None, "output": ""}
        try:
            proc = subprocess.run(
                [sys.executable, "-B", str(script)] + [str(a) for a in args],
                cwd=workdir, timeout=max(float(budget), 0.0), shell=False,
                capture_output=True, text=True)
            record["exit"] = proc.returncode
            record["output"] = (proc.stdout or "") + (proc.stderr or "")
        except subprocess.TimeoutExpired:
            record["timed_out"] = True
        finally:
            shutil.rmtree(workdir, ignore_errors=True)
            record["cleanup"] = not Path(workdir).exists()
        return record


def _classify(record):
    if record.get("infra_error"):
        return "infra_error"
    if record.get("timed_out"):
        return "timeout"
    if not record.get("cleanup"):
        return "infra_error"
    if record.get("exit") == 0:
        return "pass"
    if "AssertionError" in record.get("output", ""):
        return "assertion_failure"
    return "crash"


def _stamp(case, side, round_id, head):
    return {"side": side, "round": round_id, "head": head,
            "fingerprint": input_fingerprint(case), "harness": HARNESS_ID}


def referee_run(cases, clock=None, executor=None, side="side-A", round_id=1,
                head="unknown", case_seconds=DEFAULT_CASE_SECONDS,
                suite_seconds=DEFAULT_SUITE_SECONDS):
    """Grade a cumulative suite under separate per-case and suite bounds.

    Never retries an uncertain effect: a timeout voids only the affected
    record (that side and round) and grading continues with the remaining
    cases under the still-shrinking suite budget.
    """
    clock = clock or time.monotonic
    executor = executor or SubprocessExecutor()
    case_seconds = float(case_seconds)
    suite_seconds = float(suite_seconds)
    if case_seconds <= 0 or suite_seconds <= 0:
        raise ValueError("deadlines must be positive")
    suite_start = clock()
    suite_deadline = suite_start + suite_seconds
    records = []
    for case in cases:
        now = clock()
        remaining_suite = suite_deadline - now
        if remaining_suite <= 0:
            record = _stamp(case, side, round_id, head)
            record.update({"elapsed": 0.0, "limit_hit": "suite",
                           "exit": None, "outcome": "timeout", "void": True,
                           "cleanup": None})
            records.append(record)
            continue
        budget = min(case_seconds, remaining_suite)
        case_seconds_used = float(case.get("case_seconds", case_seconds))
        case_budget = min(case_seconds_used, budget)
        started = clock()
        try:
            raw = executor.execute(case["script"], case.get("args", []),
                                   case_budget)
        except Exception as exc:  # executor infrastructure failure
            record = _stamp(case, side, round_id, head)
            record.update({"elapsed": clock() - started, "limit_hit": None,
                           "exit": None, "outcome": "infra_error",
                           "void": True, "cleanup": None,
                           "error": str(exc)})
            records.append(record)
            continue
        elapsed = clock() - started
        outcome = _classify(raw)
        limit_hit = None
        if outcome == "timeout":
            limit_hit = "suite" if remaining_suite <= case_seconds_used else "case"
        record = _stamp(case, side, round_id, head)
        record.update({"elapsed": elapsed, "limit_hit": limit_hit,
                       "exit": raw.get("exit"), "outcome": outcome,
                       "void": outcome in ("timeout", "infra_error"),
                       "cleanup": raw.get("cleanup")})
        if raw.get("infra_error"):
            record["error"] = raw["infra_error"]
        records.append(record)
    suite_elapsed = clock() - suite_start
    counts = {}
    for record in records:
        counts[record["outcome"]] = counts.get(record["outcome"], 0) + 1
    cost = sum(r["elapsed"] for r in records
               if r["outcome"] not in ("timeout", "infra_error"))
    return {
        "harness": HARNESS_ID, "side": side, "round": round_id,
        "head": head, "case_seconds": case_seconds,
        "suite_seconds": suite_seconds, "suite_elapsed": suite_elapsed,
        "counts": counts, "cost": cost, "records": records,
    }


def regrade(report, cases, head=None, run=None, **run_kwargs):
    """Explicit regrade under stated inputs.

    Same commit and same case fingerprints: keep the original receipts
    and cost untouched and do not rerun. Changed commit or changed case
    inputs: rerun through ``run`` (default ``referee_run``) and carry the
    prior cost forward so accounting is preserved across the regrade.
    """
    run = run or referee_run
    head = report["head"] if head is None else head
    same = (head == report["head"] and
            all(r["fingerprint"] == input_fingerprint(c)
                for r, c in zip(report["records"], cases)) and
            len(report["records"]) == len(cases))
    if same:
        out = dict(report)
        out["regraded"] = True
        out["rerun"] = False
        return out
    fresh = run(cases, side=report["side"], round_id=report["round"],
                head=head, **run_kwargs)
    fresh["regraded"] = True
    fresh["rerun"] = True
    fresh["prior_cost"] = report.get("cost", 0.0)
    fresh["cost"] = report.get("cost", 0.0) + fresh.get("cost", 0.0)
    return fresh