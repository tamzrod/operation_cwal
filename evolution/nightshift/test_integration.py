"""Independent regression tests for the E07 integrated offline harness.

Every assertion reflects a measurement produced by integration.run_all on
one disposable root; the tests never touch host services or claim live
behaviour.
"""
import tempfile
import unittest

import integration


class IntegrationReportTests(unittest.TestCase):

    @classmethod
    def setUpClass(cls):
        cls._tmp = tempfile.TemporaryDirectory(prefix="e07-report-")
        cls.report = integration.run_all(cls._tmp.name)

    @classmethod
    def tearDownClass(cls):
        cls._tmp.cleanup()

    def test_clean_continuation_resumes_in_place(self):
        result = self.report["clean_continuation"]
        self.assertEqual(result["class"], "local")
        self.assertEqual(result["decision"], "resume")
        self.assertEqual(result["reasons"], [])
        self.assertEqual(result["attempt"], integration.ATTEMPT)

    def test_interrupted_registration_holds_and_preserves_draft(self):
        result = self.report["interrupted_registration"]
        self.assertEqual(result["class"], "local")
        self.assertEqual(result["decision"], "hold")
        self.assertEqual(result["reasons"], ["effect is unconfirmed"])
        self.assertTrue(result["draft_preserved"])
        self.assertTrue(result["ledger_allowed"])
        self.assertEqual(result["ledger_code"], "registered")

    def test_duplicate_registration_is_held_and_rejected(self):
        result = self.report["duplicate_registration"]
        self.assertEqual(result["class"], "local")
        self.assertEqual(result["decision"], "hold")
        self.assertEqual(
            result["reasons"], ["duplicate attempt registration"])
        self.assertFalse(result["ordinal_allowed"])
        self.assertEqual(result["ordinal_code"], "duplicate-attempt")

    def test_retry_exhaustion_holds_with_resume_control(self):
        result = self.report["retry_exhaustion"]
        self.assertEqual(result["class"], "local")
        self.assertEqual(result["decision"], "hold")
        self.assertEqual(result["reasons"], ["retry limit of 3 reached"])
        self.assertEqual(result["control"], "resume")

    def test_unpublished_tip_holds(self):
        result = self.report["unpublished_tip"]
        self.assertEqual(result["class"], "local")
        self.assertEqual(result["decision"], "hold")
        self.assertEqual(result["reasons"], ["publication is not exact"])
        self.assertTrue(result["head_ahead"])

    def test_stale_evidence_is_refused_until_refresh(self):
        result = self.report["stale_evidence"]
        self.assertEqual(result["class"], "simulated")
        self.assertEqual(result["stale_message"], "stale digest")
        self.assertTrue(result["refreshed_ok"])
        self.assertTrue(result["bounded"])

    def test_long_single_line_is_bounded_and_verified(self):
        result = self.report["long_single_line"]
        self.assertEqual(result["class"], "simulated")
        self.assertEqual(result["offset"], 65532)
        self.assertTrue(result["bounded"])
        self.assertTrue(result["digest_ok"])

    def test_wrong_targets_rejected_by_corrected_guard(self):
        rows = self.report["wrong_targets"]["rows"]
        self.assertEqual(len(rows), 3)
        self.assertEqual(rows[0][1], "skip")
        self.assertEqual(rows[0][2], "reject:WrongTargetError")
        self.assertEqual(rows[1][1], "accept")
        self.assertEqual(rows[1][2], "reject:StaleBaselineError")
        self.assertEqual(rows[2][1], "accept")
        self.assertEqual(rows[2][2], "accept")

    def test_rollback_restores_snapshots_byte_exactly(self):
        result = self.report["rollback_proof"]
        self.assertEqual(result["class"], "simulated")
        self.assertEqual(result["installed"], ["pre-commit", "pre-push"])
        self.assertEqual(result["upgraded"], ["pre-commit", "pre-push"])
        self.assertTrue(result["changed"])
        self.assertTrue(result["byte_exact"])
        self.assertTrue(result["backup_removed"])

    def test_failed_compaction_masked_by_idle_is_refused(self):
        result = self.report["compaction_masked"]
        self.assertEqual(result["class"], "simulated")
        self.assertTrue(result["masked_message"].startswith(
            "failed compaction masked by idle success for "))
        self.assertTrue(result["every_mode_message"].startswith(
            "compaction failed for every mode of "))

    def test_strict_fidelity_over_recorded_samples(self):
        result = self.report["strict_fidelity"]
        self.assertEqual(result["class"], "simulated")
        self.assertEqual(result["cap"], 1024)
        self.assertEqual(result["samples"], 6)
        self.assertEqual(result["pairs"], 3)
        self.assertEqual(result["literal_matches"], 5)
        self.assertEqual(result["normalized_matches"], 6)
        self.assertIn("1024-token cap", result["note"])

    def test_budget_reserves_publication_and_honors_boundaries(self):
        result = self.report["budget"]
        self.assertEqual(result["class"], "simulated")
        self.assertEqual(result["slices"], [["p0", "p1", "p2"],
                                            ["p3", "p4", "p5"]])
        self.assertTrue(result["all_phases_once"])
        self.assertTrue(result["slices_fit"])
        self.assertEqual(
            result["boundary_error"],
            "cannot split before phase 2 at a non-durable boundary")
        self.assertTrue(result["reserve_exhausted"])

    def test_invariants_hold(self):
        invariants = self.report["invariants"]
        self.assertTrue(invariants["no_lost_work"])
        self.assertTrue(invariants["no_duplicate_registration"])
        self.assertTrue(invariants["no_unverified_publication"])

    def test_report_labels_every_measurement(self):
        self.assertEqual(self.report["attempt"], integration.ATTEMPT)
        sections = ("clean_continuation", "interrupted_registration",
                    "duplicate_registration", "retry_exhaustion",
                    "unpublished_tip", "stale_evidence", "long_single_line",
                    "wrong_targets", "rollback_proof", "compaction_masked",
                    "strict_fidelity", "budget")
        for name in sections:
            self.assertIn(self.report[name]["class"], ("local", "simulated"))
        self.assertTrue(self.report["live_behavior"].startswith(
            "untested-live"))
        self.assertEqual(len(self.report["unresolved_findings"]), 3)


if __name__ == "__main__":
    unittest.main()
