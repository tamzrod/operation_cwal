"""E44 referee deadline tests: fake clock plus real bounded subprocesses.

Disposable Python fixtures are written inside the tests under private
temporary directories. Standard library only; offline; no shell.
"""
import tempfile
import time
import unittest
from pathlib import Path

from arena_deadlines import (DEFAULT_CASE_SECONDS, DEFAULT_SUITE_SECONDS,
                             HARNESS_ID, FakeClock, SubprocessExecutor,
                             input_fingerprint, regrade, referee_run)


class FakeExecutor:
    """Advances the injected clock by a scripted duration per case."""

    def __init__(self, clock, durations):
        self.clock = clock
        self.durations = list(durations)
        self.budgets = []

    def execute(self, script, args, budget):
        self.budgets.append(budget)
        duration = self.durations.pop(0)
        self.clock.advance(duration)
        if duration > budget:
            return {"cleanup": True, "exit": None, "output": "",
                    "timed_out": True}
        return {"cleanup": True, "exit": 0, "output": "ok"}


def case(script="fake-case", args=(), case_seconds=None):
    spec = {"script": script, "args": list(args)}
    if case_seconds is not None:
        spec["case_seconds"] = case_seconds
    return spec


def write_fixture(root, name, body):
    path = Path(root) / name
    path.write_text(body, encoding="utf-8")
    return str(path)


class TestFakeClockGrading(unittest.TestCase):
    def test_cumulative_success_over_90s(self):
        # AB02's bug would have voided this suite under one 90s bound;
        # the separated per-case/suite bounds grade it successfully.
        clock = FakeClock()
        executor = FakeExecutor(clock, [40.0, 40.0, 30.0])
        report = referee_run([case()] * 3, clock=clock, executor=executor,
                             side="side-A", round_id=2, head="abc123")
        self.assertEqual(report["counts"], {"pass": 3})
        self.assertEqual(report["suite_elapsed"], 110.0)
        self.assertGreater(report["suite_elapsed"], DEFAULT_CASE_SECONDS)
        self.assertFalse(any(r["void"] for r in report["records"]))
        for record in report["records"]:
            self.assertIsNone(record["limit_hit"])
            self.assertEqual(record["side"], "side-A")
            self.assertEqual(record["round"], 2)
            self.assertEqual(record["head"], "abc123")
            self.assertEqual(record["harness"], HARNESS_ID)
            self.assertTrue(record["cleanup"])
            self.assertEqual(record["exit"], 0)

    def test_individual_case_expiry_scoped_void(self):
        clock = FakeClock()
        executor = FakeExecutor(clock, [95.0, 10.0])
        report = referee_run([case(), case()], clock=clock, executor=executor,
                             case_seconds=90.0, suite_seconds=600.0)
        first, second = report["records"]
        self.assertEqual(first["outcome"], "timeout")
        self.assertEqual(first["limit_hit"], "case")
        self.assertTrue(first["void"])
        self.assertGreater(first["elapsed"], 90.0)
        # Void is scoped to the affected record: side and round survive,
        # the remaining case still grades.
        self.assertEqual(second["outcome"], "pass")
        self.assertFalse(second["void"])
        self.assertEqual(report["counts"], {"timeout": 1, "pass": 1})

    def test_suite_total_expiry_and_clamped_budget(self):
        clock = FakeClock()
        executor = FakeExecutor(clock, [6.0, 6.0, 1.0])
        report = referee_run([case()] * 3, clock=clock, executor=executor,
                             case_seconds=90.0, suite_seconds=10.0)
        first, second, third = report["records"]
        self.assertEqual(first["outcome"], "pass")
        self.assertEqual(second["outcome"], "timeout")
        self.assertEqual(second["limit_hit"], "suite")
        # Third case never executed: suite budget already exhausted.
        self.assertEqual(executor.budgets, [10.0, 4.0])
        self.assertEqual(third["outcome"], "timeout")
        self.assertEqual(third["limit_hit"], "suite")
        self.assertTrue(third["void"])
        self.assertEqual(third["elapsed"], 0.0)

    def test_smaller_remaining_deadline_reaches_executor(self):
        clock = FakeClock()
        executor = FakeExecutor(clock, [50.0, 40.0])
        report = referee_run([case(), case()], clock=clock, executor=executor,
                             case_seconds=90.0, suite_seconds=100.0)
        # Second case gets the smaller remaining suite deadline, not 90s.
        self.assertEqual(executor.budgets, [90.0, 50.0])
        self.assertEqual(report["counts"], {"pass": 2})

    def test_rejects_nonpositive_deadlines(self):
        with self.assertRaises(ValueError):
            referee_run([case()], clock=FakeClock(), case_seconds=0.0)
        with self.assertRaises(ValueError):
            referee_run([case()], clock=FakeClock(), suite_seconds=-1.0)


class TestRealSubprocess(unittest.TestCase):
    def setUp(self):
        self._tmp = tempfile.TemporaryDirectory(prefix="e44-tests-")
        self.root = self._tmp.name
        self.addCleanup(self._tmp.cleanup)
        self.executor = SubprocessExecutor()

    def test_fast_fixture_passes_with_cleanup_proof(self):
        script = write_fixture(self.root, "fast.py",
                               "print('ok')\nraise SystemExit(0)\n")
        report = referee_run([case(script)], executor=self.executor,
                             head="deadbee")
        record = report["records"][0]
        self.assertEqual(record["outcome"], "pass")
        self.assertEqual(record["exit"], 0)
        self.assertTrue(record["cleanup"])
        self.assertEqual(report["head"], "deadbee")

    def test_slow_fixture_hits_real_bounded_timeout(self):
        script = write_fixture(self.root, "slow.py",
                               "import time\nprint('start')\n"
                               "time.sleep(30)\nprint('never')\n")
        started = time.monotonic()
        record = self.executor.execute(script, [], 0.05)
        wall = time.monotonic() - started
        self.assertTrue(record["timed_out"])
        self.assertTrue(record["cleanup"])
        self.assertLess(wall, 10.0)  # bounded, no shell, killed promptly
        report = referee_run([case(script)], executor=self.executor,
                             case_seconds=0.05, suite_seconds=600.0)
        self.assertEqual(report["records"][0]["outcome"], "timeout")
        self.assertEqual(report["records"][0]["limit_hit"], "case")

    def test_assertion_failure_crash_and_infra_error_distinguished(self):
        assertion = write_fixture(self.root, "assert_fail.py",
                                  "raise AssertionError('nope')\n")
        crash = write_fixture(self.root, "crash.py",
                              "raise RuntimeError('boom')\n")
        missing = str(Path(self.root) / "missing.py")
        report = referee_run(
            [case(assertion), case(crash), case(missing)],
            executor=self.executor, case_seconds=10.0, suite_seconds=600.0)
        outcomes = [r["outcome"] for r in report["records"]]
        self.assertEqual(outcomes, ["assertion_failure", "crash",
                                    "infra_error"])
        self.assertEqual(report["records"][0]["exit"], 1)
        self.assertTrue(report["records"][2]["void"])
        self.assertIn("missing fixture",
                      report["records"][2].get("error", "") or
                      str(report["records"][2]))


class TestRegrade(unittest.TestCase):
    def _report(self, durations=(5.0, 5.0), head="abc123"):
        clock = FakeClock()
        executor = FakeExecutor(clock, list(durations))
        cases = [case(), case()]
        report = referee_run(cases, clock=clock, executor=executor,
                             head=head)
        return cases, report

    def test_same_input_regrade_preserves_receipts_and_cost(self):
        cases, report = self._report()
        out = regrade(report, cases, head="abc123")
        self.assertFalse(out["rerun"])
        self.assertTrue(out["regraded"])
        self.assertEqual(out["cost"], report["cost"])
        self.assertEqual(out["records"], report["records"])
        self.assertGreater(out["cost"], 0.0)

    def test_changed_commit_reruns_and_carries_cost(self):
        cases, report = self._report()
        clock = FakeClock()
        executor = FakeExecutor(clock, [1.0, 1.0])
        out = regrade(report, cases, head="999aaa", clock=clock,
                      executor=executor)
        self.assertTrue(out["rerun"])
        self.assertEqual(out["head"], "999aaa")
        self.assertEqual(out["prior_cost"], report["cost"])
        # Cost accounting preserved: prior run cost plus the rerun cost.
        self.assertEqual(out["cost"], report["cost"] + 2.0)
        self.assertNotEqual([r["elapsed"] for r in out["records"]],
                            [r["elapsed"] for r in report["records"]])

    def test_changed_case_input_reruns(self):
        cases, report = self._report()
        changed = [case("other-case")]
        clock = FakeClock()
        executor = FakeExecutor(clock, [2.0])
        out = regrade(report, changed, head="abc123", clock=clock,
                      executor=executor)
        self.assertTrue(out["rerun"])
        self.assertNotEqual(out["records"][0]["fingerprint"],
                            report["records"][0]["fingerprint"])
        self.assertEqual(out["records"][0]["fingerprint"],
                         input_fingerprint(changed[0]))


if __name__ == "__main__":
    unittest.main()