"""E53 tests for the integrated correction replay; offline only.

Every guarantee is checked against one real, fully executed replay
report built in setUpClass: the actual loop_recovery, historical
validation, Kestrel project dispatch and intervention APIs. No
network, hooks, live services or scoring; disposable fixtures only.
"""
import io
import json
import tempfile
import unittest
from contextlib import redirect_stdout
from pathlib import Path

import correction_replay as cr
import historical_validation as hv
import loop_recovery as lr
import test_kestrel_project as tkp


class CorrectionReplayTests(unittest.TestCase):
    """One shared real report; deterministic JSON over real APIs."""

    @classmethod
    def setUpClass(cls):
        cls.report = cr.build_report()
        cls.sections = cls.report["sections"]

    def test_loop_stops_at_third_probe_without_replaying_writes(self):
        loop = self.sections["loop_recovery"]
        self.assertEqual(loop["probes_total"], 43)
        self.assertEqual(loop["stopped_after"], lr.STALL_THRESHOLD)
        self.assertTrue(loop["stopped_early"])
        self.assertEqual(loop["write_receipts"], 0)
        self.assertFalse(loop["writes_replayed"])
        self.assertEqual(loop["evidence"]["value"], lr.PROBE_BYTES)
        self.assertEqual(loop["evidence"]["limit"], lr.LIMIT_BYTES)
        self.assertEqual(loop["missing_proof"]["reason"], "missing-proof")
        self.assertEqual(loop["verified_recovery"]["reason"], "verified")
        self.assertTrue(loop["idempotent_replay"]["replayed"])
        self.assertEqual(loop["recurrence"]["reason"], "recurrence")

    def test_historical_projection_passes_independent_gate(self):
        gate = self.sections["historical_gate"]
        self.assertTrue(gate["ok"])
        self.assertEqual(gate["discrepancies"], 0)
        self.assertGreater(gate["identity_files"], 0)
        self.assertEqual(len(gate["identity_digest"]), 64)
        self.assertEqual(gate["fixture"], "benchmark/ab02-redacted")

    def test_validated_signal_changes_packet_under_matching_settings(self):
        project = self.sections["project_dispatch"]
        self.assertEqual(project["status"], "SENT")
        self.assertEqual(project["changed_status"], "SENT")
        self.assertTrue(project["settings_matched"])
        self.assertTrue(project["packet_changed"])
        self.assertTrue(project["captured_actual_digest"])
        self.assertNotEqual(project["packet_sha256"],
                            project["changed_packet_sha256"])

    def test_project_negatives_hold_before_transport(self):
        negatives = self.sections["negatives"]
        for name in ("invalid_contract", "stale_evidence", "inherited_red"):
            self.assertEqual(negatives[name]["status"], "HOLD", name)
            self.assertEqual(negatives[name]["packets_opened"], 0, name)
            self.assertTrue(negatives[name]["stage"], name)

    def test_malformed_history_fails_closed(self):
        malformed = self.sections["negatives"]["malformed_history"]
        self.assertFalse(malformed["ok"])
        self.assertTrue(malformed["checks"])

    def test_disabled_intervention_is_rejected(self):
        intervention = self.sections["intervention"]
        self.assertTrue(intervention["load_bearing_all"])
        self.assertTrue(intervention["parity_without_kestrel_all"])
        self.assertTrue(intervention["digest_changed_all"])
        self.assertFalse(intervention["disabled_load_bearing_any"])
        self.assertTrue(intervention["disabled_parity_all"])
        disabled = self.sections["negatives"]["disabled_intervention"]
        self.assertTrue(disabled["rejected"])
        self.assertTrue(disabled["parity_preserved"])

    def test_report_is_deterministic_and_self_describing(self):
        first = json.dumps(self.report, sort_keys=True)
        again = json.dumps(cr.build_report(), sort_keys=True)
        self.assertEqual(first, again)
        self.assertEqual(self.report["command"], cr.COMMAND)
        self.assertEqual(self.report["status"], "STOP_FOR_INDEPENDENT_REVIEW")
        self.assertTrue(self.report["blockers"])
        self.assertTrue(self.report["limitations"])
        self.assertTrue(self.report["passed"])
        self.assertEqual(sorted(self.report["evidence_digests"]),
                         sorted(self.sections))
        for digest in self.report["evidence_digests"].values():
            self.assertEqual(len(digest), 64)

    def test_main_prints_report_and_exit_codes(self):
        buffer = io.StringIO()
        with redirect_stdout(buffer):
            code = cr.main([], build=lambda: self.report)
        self.assertEqual(code, 0)
        printed = json.loads(buffer.getvalue())
        self.assertEqual(printed["replay"], cr.REPLAY_ID)
        with redirect_stdout(io.StringIO()):
            self.assertEqual(cr.main(["unexpected"]), 2)

    def test_injected_directory_keeps_fixture_label_honest(self):
        with tempfile.TemporaryDirectory(prefix="e53-test-") as tmp:
            gate = cr.replay_historical_gate(Path(tmp))
        self.assertFalse(gate["ok"])
        self.assertEqual(gate["fixture"], "injected")
        self.assertTrue(hv.PINNED_AB02)
        self.assertEqual(tkp.make_bundle()["head"], tkp.ATLAS_HEAD)


if __name__ == "__main__":
    unittest.main()
