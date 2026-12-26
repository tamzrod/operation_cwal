"""E40 Kestrel regression attribution tests.

Offline, standard library only, with disposable synthetic fixtures
(weather station readings) unrelated to any production domain.
"""
import json
import unittest

from kestrel_lessons import LessonStoreError, add_lesson, new_store
from kestrel_regressions import RegressionError, compare, guidance

PROJECT = "weather"
LINEAGE = "road-005"


def receipt(test_id, unit="nightshift.runner", status="pass",
            verified=True, evidence=("ci/logs/1",)):
    return {"test_id": test_id, "unit": unit, "status": status,
            "verified": verified, "evidence": list(evidence)}


def fail_receipt(test_id, evidence, **overrides):
    base = {"status": "fail", "evidence": [evidence]}
    base.update(overrides)
    return receipt(test_id, **base)


def run(run_id, *receipts):
    return {"run_id": run_id, "receipts": list(receipts)}


def lesson_store(status="unresolved", test_id="t_a"):
    store = new_store(PROJECT, LINEAGE)
    return add_lesson(store, {
        "id": "L-REG",
        "project": PROJECT,
        "lineage": LINEAGE,
        "first_failing_unit": "nightshift.runner",
        "test_id": test_id,
        "introduced_by": "additive firmware field change",
        "triggered_by": None,
        "evidence": ["ci/logs/9"],
        "classification": "additive_response",
        "rule": "check required subsets, never freeze exact keys",
        "status": status,
    })


def record(report, test_id):
    for item in report["tests"]:
        if item["test_id"] == test_id:
            return item
    raise AssertionError("missing record %r" % (test_id,))


class RecurrenceTests(unittest.TestCase):
    """Two failures then three recurring failures must be counted."""

    def test_two_failures_then_three_recurrences(self):
        prior = [run("r1", fail_receipt("t_a", "ci/1")),
                 run("r2", fail_receipt("t_a", "ci/2"))]
        current = [run("r%d" % index, fail_receipt("t_a", "ci/%d" % index))
                   for index in (3, 4, 5)]
        report = compare(prior, current)
        item = record(report, "t_a")
        self.assertEqual(item["failures"], 5)
        self.assertEqual(item["recurrences"], 4)
        self.assertEqual(item["category"], "inherited")
        self.assertTrue(item["red"])
        self.assertEqual(item["cause"], "unknown")
        self.assertEqual(report["red"], ["t_a"])
        self.assertEqual(len(item["evidence"]), 5)

    def test_recurrence_count_is_zero_for_single_failure(self):
        report = compare([run("r1", fail_receipt("t_a", "ci/1"))], [])
        self.assertEqual(record(report, "t_a")["recurrences"], 0)


class RecoveryTests(unittest.TestCase):
    """A trusted pass is the only way a failure stops being red."""

    def test_genuine_recovery_is_fixed_and_not_red(self):
        prior = [run("r1", fail_receipt("t_a", "ci/1"))]
        current = [run("r2", receipt("t_a", evidence=("ci/2",)))]
        report = compare(prior, current)
        item = record(report, "t_a")
        self.assertEqual(item["category"], "fixed")
        self.assertFalse(item["red"])
        self.assertIsNone(item["cause"])
        self.assertEqual(report["red"], [])

    def test_private_pass_does_not_clear_failure(self):
        # verified=True but no citation: a private record, not evidence.
        prior = [run("r1", fail_receipt("t_a", "ci/1"))]
        current = [run("r2", receipt("t_a", verified=False)),
                   run("r3", receipt("t_a", evidence=()))]
        report = compare(prior, current)
        item = record(report, "t_a")
        self.assertEqual(item["category"], "unknown")
        self.assertTrue(item["red"])
        self.assertEqual(report["red"], ["t_a"])

    def test_unresolved_lesson_keeps_recovered_test_red(self):
        prior = [run("r1", fail_receipt("t_a", "ci/1"))]
        current = [run("r2", receipt("t_a", evidence=("ci/2",)))]
        report = compare(prior, current, store=lesson_store())
        item = record(report, "t_a")
        self.assertEqual(item["category"], "fixed")
        self.assertTrue(item["red"])
        self.assertEqual(item["lessons"], ["L-REG"])
        self.assertIn("ci/logs/9", item["evidence"])

    def test_resolved_lesson_does_not_block_recovery(self):
        prior = [run("r1", fail_receipt("t_a", "ci/1"))]
        current = [run("r2", receipt("t_a", evidence=("ci/2",)))]
        report = compare(prior, current,
                         store=lesson_store(status="resolved"))
        self.assertFalse(record(report, "t_a")["red"])


class CategoryTests(unittest.TestCase):
    def test_new_inherited_missing_and_unknown_separated(self):
        prior = [run("r1", receipt("t_same", evidence=("ci/1",)),
                     fail_receipt("t_gone", "ci/2"),
                     receipt("t_untrusted", verified=False))]
        current = [run("r2", receipt("t_same", evidence=("ci/3",)),
                     receipt("t_brand_new", evidence=("ci/4",)),
                     receipt("t_untrusted", verified=False))]
        report = compare(prior, current)
        self.assertEqual(record(report, "t_brand_new")["category"], "new")
        self.assertEqual(record(report, "t_same")["category"], "inherited")
        self.assertEqual(record(report, "t_gone")["category"], "missing")
        self.assertEqual(record(report, "t_untrusted")["category"],
                         "unknown")
        # A missing test that was failing stays red; one that passed
        # was not, and a vanished passing test is reported, not blamed.
        self.assertTrue(record(report, "t_gone")["red"])
        self.assertFalse(record(report, "t_same")["red"])
        self.assertEqual(record(report, "t_gone")["unit"],
                         "nightshift.runner")

    def test_missing_after_pass_is_not_red(self):
        prior = [run("r1", receipt("t_a", evidence=("ci/1",)))]
        report = compare(prior, [])
        item = record(report, "t_a")
        self.assertEqual(item["category"], "missing")
        self.assertFalse(item["red"])

    def test_prior_regression_is_inherited_and_red(self):
        prior = [run("r1", receipt("t_a", evidence=("ci/1",)))]
        current = [run("r2", fail_receipt("t_a", "ci/2"))]
        report = compare(prior, current)
        item = record(report, "t_a")
        self.assertEqual(item["category"], "inherited")
        self.assertTrue(item["red"])
        self.assertEqual(item["cause"], "unknown")


class AttributionTests(unittest.TestCase):
    """Causes come only from evidence-backed records, never names."""

    def attribution(self, **overrides):
        entry = {"test_id": "t_a", "cause": "product_regression",
                 "evidence": ["audit/1"]}
        entry.update(overrides)
        return entry

    def failing_report(self, **overrides):
        return compare([run("r1", fail_receipt("t_a", "ci/1"))], [],
                       **overrides)

    def test_evidence_backed_cause_is_reported(self):
        report = self.failing_report(
            attributions=[self.attribution()])
        item = record(report, "t_a")
        self.assertEqual(item["cause"], "product_regression")
        self.assertIn("audit/1", item["evidence"])

    def test_without_attribution_cause_is_unknown(self):
        self.assertEqual(record(self.failing_report(), "t_a")["cause"],
                         "unknown")

    def test_names_never_supply_cause(self):
        # Misleading names must not infer blame.
        prior = [run("r1", fail_receipt("test_product_regression", "ci/1"),
                     fail_receipt("test_infrastructure_issue", "ci/2"),
                     fail_receipt("test_design_flaw", "ci/3"))]
        report = compare(prior, [])
        for test_id in ("test_product_regression",
                        "test_infrastructure_issue", "test_design_flaw"):
            self.assertEqual(record(report, test_id)["cause"], "unknown")

    def test_attribution_without_evidence_rejected(self):
        with self.assertRaises(RegressionError):
            self.failing_report(
                attributions=[self.attribution(evidence=[])])

    def test_conflicting_causes_rejected(self):
        with self.assertRaises(RegressionError):
            self.failing_report(attributions=[
                self.attribution(),
                self.attribution(cause="infrastructure")])

    def test_unknown_cause_key_rejected(self):
        with self.assertRaises(RegressionError):
            self.failing_report(
                attributions=[self.attribution(cause="developer")])

    def test_attribution_order_does_not_change_outcome(self):
        entries = [self.attribution(evidence=["audit/2"]),
                   self.attribution(evidence=["audit/1"])]
        first = self.failing_report(attributions=entries)
        second = self.failing_report(attributions=list(reversed(entries)))
        self.assertEqual(json.dumps(first, sort_keys=True),
                         json.dumps(second, sort_keys=True))


class GrammarTests(unittest.TestCase):
    def test_unknown_receipt_key_rejected(self):
        bad = receipt("t_a")
        bad["owner"] = "ci"
        with self.assertRaises(RegressionError):
            compare([run("r1", bad)], [])

    def test_unknown_run_key_rejected(self):
        with self.assertRaises(RegressionError):
            compare([{"run_id": "r1", "receipts": [receipt("t_a")],
                      "label": "x"}], [])

    def test_empty_receipts_rejected(self):
        with self.assertRaises(RegressionError):
            compare([run("r1")], [])

    def test_duplicate_test_in_run_rejected(self):
        with self.assertRaises(RegressionError):
            compare([run("r1", receipt("t_a"), receipt("t_a"))], [])

    def test_duplicate_run_id_across_phases_rejected(self):
        with self.assertRaises(RegressionError):
            compare([run("r1", receipt("t_a"))],
                    [run("r1", receipt("t_b"))])

    def test_non_bool_verified_rejected(self):
        with self.assertRaises(RegressionError):
            compare([run("r1", receipt("t_a", verified="yes"))], [])

    def test_unknown_status_rejected(self):
        with self.assertRaises(RegressionError):
            compare([run("r1", receipt("t_a", status="skip"))], [])

    def test_empty_test_id_rejected(self):
        with self.assertRaises(RegressionError):
            compare([run("r1", receipt(""))], [])

    def test_non_list_phases_rejected(self):
        with self.assertRaises(RegressionError):
            compare(None, [])
        with self.assertRaises(RegressionError):
            compare([], {})

    def test_malformed_store_rejected(self):
        broken = {"project": PROJECT, "lineage": LINEAGE}
        with self.assertRaises(LessonStoreError):
            compare([], [], store=broken)
        with self.assertRaises(RegressionError):
            compare([], [], store="not-a-store")


class GuidanceTests(unittest.TestCase):
    def test_guidance_is_compact_and_grounded(self):
        prior = [run("r1", fail_receipt("t_a", "ci/1"))]
        report = compare(prior, [],
                         attributions=[{"test_id": "t_a",
                                        "cause": "infrastructure",
                                        "evidence": ["audit/1"]}])
        text = guidance(report)
        self.assertEqual(text, report["guidance"])
        self.assertIn("RED t_a", text)
        self.assertIn("cause=infrastructure", text)
        self.assertIn("1 red of 1 total", text)
        self.assertLess(len(text.encode("utf-8")), 1024)

    def test_guidance_without_failures(self):
        report = compare([run("r1", receipt("t_a"))], [])
        self.assertIn("no unresolved failures", guidance(report))


if __name__ == "__main__":
    unittest.main()