"""E49 arena_analysis offline tests; redacted historical and disposable fixtures."""

import contextlib
import io
import json
import os
import tempfile
import unittest

import arena_deadlines as deadlines
from arena_analysis import (ANALYSIS_ID, REPLAY_ID, UNKNOWN, analyze,
                            check_row, load_directory, main,
                            offline_replay, render_markdown, to_json)


def _row(side="champion", round_no=1, head="h1", accepted=True,
         elapsed_ms=100, requests=5, fresh=10, cached=20, generated=30,
         summary_requests=1, peak_context=4096, interventions=0,
         manual_review=False, **extra):
    row = {"side": side, "round": round_no, "head": head,
           "accepted": accepted, "elapsed_ms": elapsed_ms,
           "requests": requests, "fresh": fresh, "cached": cached,
           "generated": generated, "summary_requests": summary_requests,
           "peak_context": peak_context, "interventions": interventions,
           "manual_review": manual_review}
    row.update(extra)
    return row


class _Fixture(unittest.TestCase):
    def setUp(self):
        self.workdir = tempfile.mkdtemp(prefix="cwal-e49-test-")
        self.addCleanup(self._cleanup)

    def _cleanup(self):
        import shutil
        shutil.rmtree(self.workdir, ignore_errors=True)

    def _write(self, name, lines):
        path = os.path.join(self.workdir, name)
        with open(path, "w", encoding="utf-8") as handle:
            for line in lines:
                handle.write(json.dumps(line) + "\n")
        return path

    def _write_text(self, name, text):
        path = os.path.join(self.workdir, name)
        with open(path, "w", encoding="utf-8") as handle:
            handle.write(text)
        return path


class TestLoading(_Fixture):
    def test_missing_files_stay_unknown(self):
        loaded = load_directory(self.workdir)
        for name in ("rows.jsonl", "provisional.jsonl", "status.json"):
            self.assertFalse(loaded["files"][name]["present"])
            self.assertEqual(loaded["files"][name]["value"], UNKNOWN)
        report = analyze(self.workdir)
        self.assertEqual(report["official_through"], UNKNOWN)
        self.assertEqual(report["official"]["status"], UNKNOWN)
        self.assertEqual(report["provisional"]["status"], UNKNOWN)

    def test_malformed_lines_are_findings(self):
        self._write_text("rows.jsonl",
                         json.dumps(_row()) + "\nnot json\n[1,2]\n")
        loaded = load_directory(self.workdir)
        self.assertTrue(any(f.startswith("malformed:rows.jsonl")
                            for f in loaded["findings"]))
        self.assertEqual(len(loaded["files"]["rows.jsonl"]["value"]), 1)

    def test_check_row_validates_ab02_keys(self):
        self.assertEqual(check_row(_row()), (True, []))
        self.assertEqual(check_row(_row(dispute={"by": "operator"}))[0],
                         True)
        row = _row()
        del row["fresh"]
        complete, problems = check_row(row)
        self.assertFalse(complete)
        self.assertIn("missing:fresh", problems)
        self.assertIn("invalid:accepted",
                      check_row(_row(accepted="yes"))[1])
        self.assertIn("invalid:round", check_row(_row(round_no=True))[1])
        self.assertIn("invalid:elapsed_ms",
                      check_row(_row(elapsed_ms=-1))[1])


class TestSections(_Fixture):
    def test_retries_preserved_without_double_counting(self):
        self._write("rows.jsonl", [
            _row(elapsed_ms=100, requests=5),
            _row(elapsed_ms=300, requests=7),
        ])
        report = analyze(self.workdir)
        official = report["official"]
        self.assertEqual(official["duplicates"], 1)
        self.assertEqual(len(official["retries"]), 1)
        self.assertIn("not double counted",
                      official["retries"][0]["note"])
        totals = official["sides"]["champion"]
        self.assertEqual(totals["rows"], 1)
        self.assertEqual(totals["elapsed_ms_total"], 300)
        self.assertEqual(totals["requests_total"], 7)

    def test_sections_stay_separated(self):
        self._write("rows.jsonl", [
            _row(round_no=1, elapsed_ms=100),
            _row(round_no=2, accepted=False, section="void", elapsed_ms=999),
            _row(side="kestrel", round_no=1, elapsed_ms=200,
                 dispute={"by": "operator", "note": "sync"}),
        ])
        self._write("provisional.jsonl", [
            _row(round_no=9, elapsed_ms=50),
        ])
        self._write_text("status.json",
                         json.dumps({"official_through": 2}))
        report = analyze(self.workdir)
        official = report["official"]
        self.assertEqual(len(official["voids"]), 1)
        self.assertEqual(len(official["disputes"]), 1)
        self.assertEqual(official["sides"]["champion"]["rows"], 1)
        self.assertNotIn("kestrel", official["sides"]["champion"])
        provisional = report["provisional"]
        self.assertEqual(provisional["status"], "ok")
        self.assertEqual(provisional["sides"]["champion"]["rows"], 1)
        self.assertEqual(official["sides"]["champion"]["elapsed_ms_total"],
                         100)
        self.assertEqual(report["official_through"], 2)
        self.assertIn("provisional-beyond-official-through:9",
                      report["findings"])

    def test_incomplete_costs_excluded(self):
        row = _row()
        del row["generated"]
        self._write("rows.jsonl", [_row(), row])
        report = analyze(self.workdir)
        official = report["official"]
        self.assertEqual(len(official["incomplete"]), 1)
        self.assertIn("missing:generated",
                      official["incomplete"][0]["problems"])
        self.assertEqual(official["sides"]["champion"]["rows"], 1)

    def test_gaps_and_recurring_failures(self):
        self._write("rows.jsonl", [
            _row(side="side-A", round_no=1),
            _row(side="side-A", round_no=3),
            _row(side="side-B", round_no=2),
            _row(side="side-A", round_no=4, accepted=False,
                 manual_review=True),
            _row(side="side-B", round_no=5, accepted=False,
                 manual_review=True),
        ])
        report = analyze(self.workdir)
        gaps = report["official"]["gaps"]
        self.assertIn("gap:side-A:2", gaps)
        self.assertIn("cross-gap:side-B:1", gaps)
        self.assertIn("cross-gap:side-B:3", gaps)
        recurring = report["official"]["recurring_failures"]
        signatures = {item["signature"] for item in recurring}
        self.assertIn("not-accepted,manual-review", signatures)
class TestReplay(_Fixture):
    def test_replay_integrates_e44_e48_with_synthetic_receipts(self):
        replay = offline_replay()
        self.assertTrue(replay["synthetic"])
        self.assertEqual(replay["replay"], REPLAY_ID)
        self.assertEqual(replay["E44"]["harness"], deadlines.HARNESS_ID)
        self.assertEqual(replay["E44"]["prior_counts"],
                         {"assertion_failure": 1, "pass": 1})
        self.assertEqual(replay["E45"]["counts"],
                         {"inherited": 1, "pass": 1,
                          "product_regression": 1, "unknown": 1})
        self.assertTrue(replay["E46"]["digest_ok"])
        self.assertTrue(replay["E46"]["comparable"])
        self.assertTrue(any(f.startswith("missing-evidence")
                            for f in replay["E46"]["findings"]))
        self.assertEqual(replay["E47"]["phase"], "resumed")
        self.assertEqual(replay["E47"]["pause"], "paused")
        self.assertEqual(replay["E47"]["resume"], "resumed")
        self.assertEqual(replay["E47"]["attempts"], 2)
        self.assertEqual(set(replay["E47"]["effects"].values()),
                         {"confirmed"})
        self.assertEqual(replay["E48"]["views"], 5)
        self.assertEqual(replay["E48"]["final"]["reason"],
                         "partial-outage:grafana")

    def test_replay_is_deterministic_and_json_compatible(self):
        first = to_json(offline_replay())
        second = to_json(offline_replay())
        self.assertEqual(first, second)
        self.assertEqual(json.loads(first)["replay"], REPLAY_ID)

    def test_no_temp_state_survives_the_replay(self):
        offline_replay()
        leftovers = [name for name in os.listdir(tempfile.gettempdir())
                     if name.startswith("cwal-e49-replay-")]
        self.assertEqual(leftovers, [])


class TestRenderingAndCli(_Fixture):
    def _populated(self):
        self._write("rows.jsonl", [_row(), _row(side="kestrel")])
        self._write_text("status.json",
                         json.dumps({"official_through": 1}))
        return analyze(self.workdir)

    def test_markdown_renders_all_sections(self):
        report = self._populated()
        markdown = render_markdown(report)
        for heading in ("# Arena post-race analysis", "## official",
                        "## provisional", "## Replay receipts",
                        "## Recommendations", "## Limits",
                        "## Runnable command"):
            self.assertIn(heading, markdown)
        self.assertIn("unknown", markdown)  # provisional file missing
        self.assertNotIn("winner", markdown.lower())

    def test_cli_is_read_only_and_prints_json(self):
        self._populated()
        before = sorted(os.listdir(self.workdir))
        stdout = io.StringIO()
        with contextlib.redirect_stdout(stdout):
            code = main([self.workdir])
        self.assertEqual(code, 0)
        report = json.loads(stdout.getvalue())
        self.assertEqual(report["analysis"], ANALYSIS_ID)
        self.assertFalse(report["self_scored"])
        self.assertEqual(report["titles"], [])
        self.assertEqual(sorted(os.listdir(self.workdir)), before)
        stdout = io.StringIO()
        with contextlib.redirect_stdout(stdout):
            code = main([self.workdir, "--markdown"])
        self.assertEqual(code, 0)
        self.assertIn("# Arena post-race analysis", stdout.getvalue())

    def test_cli_rejects_missing_directory(self):
        stderr = io.StringIO()
        with contextlib.redirect_stderr(stderr):
            code = main([os.path.join(self.workdir, "nope")])
        self.assertEqual(code, 2)
        self.assertIn("not a directory", stderr.getvalue())

    def test_recommendations_link_evidence(self):
        self._write("rows.jsonl", [
            _row(side="side-A", round_no=1, accepted=False, section="void"),
            _row(side="side-B", round_no=1, accepted=False, section="void"),
            _row(side="side-A", round_no=3),
        ])
        report = analyze(self.workdir)
        actions = " ".join(rec["action"] for rec in report["recommendations"])
        self.assertIn("regression case", actions)
        self.assertIn("Recover official_through from status.json",
                      actions)
        for rec in report["recommendations"]:
            self.assertTrue(rec["evidence"])
        void_recs = [rec for rec in report["recommendations"]
                     if "void" in rec["action"]]
        self.assertTrue(void_recs)


class HistoricalTests(unittest.TestCase):
    @classmethod
    def setUpClass(cls):
        from pathlib import Path
        cls.root = Path(__file__).resolve().parents[1] / "benchmark" / "ab02-redacted"
        cls.report = analyze(cls.root)

    def test_coverage(self):
        self.assertEqual(self.report["official_through"], 4)
        for name, count in (("official", 12), ("provisional", 18)):
            section = self.report[name]
            self.assertEqual(section["rows_total"], count)
            self.assertEqual(section["incomplete"], [])
            self.assertEqual(section["voids"], [])

    def test_verdicts(self):
        verdicts = self.report["provisional"]["verdicts"]
        self.assertEqual({k: len(v) for k, v in verdicts.items()},
                         {"pass": 10, "failed": 4, "review": 3, "disputed": 1})
        self.assertIn("side=B:round=5:", verdicts["disputed"][0])

    def test_costs(self):
        for name, file in (("official", "rows"), ("provisional", "provisional")):
            rows = list(map(json.loads, (self.root / (file + ".jsonl")).read_text().splitlines()))
            for side in "ABC":
                totals = self.report[name]["sides"][side]
                for k in ("elapsed_ms", "requests", "fresh", "cached", "generated"):
                    self.assertEqual(totals[k + "_total"],
                                     sum(r[k] for r in rows if r["side"] == side))

    def test_review_states(self):
        self.assertFalse(check_row(_row(manual_review="invalid"))[0])
        self.assertEqual(self.report["official"]["review_states"],
                         {"pending": 11, "owner-approved": 1})
        self.assertTrue(check_row(_row(manual_review=2))[0])

    def test_unknown_is_not_void(self):
        from arena_analysis import _section
        section = _section([_row(accepted=False)], "provisional.jsonl")
        self.assertEqual(section["voids"], [])
        self.assertEqual(len(section["verdicts"][UNKNOWN]), 1)

    def test_markdown(self):
        text = render_markdown(self.report)
        self.assertIn("pass (10)", text)
        self.assertIn("disputed (1)", text)
        self.assertIn("voids: 0", text)


if __name__ == "__main__":
    unittest.main()
