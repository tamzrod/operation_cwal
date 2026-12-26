"""E43 tests for kestrel_runner; disposable fixtures only."""

import copy
import tempfile
import unittest
from pathlib import Path

import arena_champion as ac
import arena_smoke as asmo
import kestrel_runner as krt
import kestrel_verification as kv


class KestrelRunnerTests(unittest.TestCase):
    """Matched-fixture integration; one shared run_sides fixture."""

    @classmethod
    def setUpClass(cls):
        cls._tmp = tempfile.TemporaryDirectory(prefix="e43-tests-")
        cls.base = Path(cls._tmp.name)
        cls.fixture = krt.run_sides(cls.base)
        cls.policy = cls.fixture["policy"]
        cls.supplied = list(cls.fixture["request_a"].get(
            "prior_evidence") or [])
        cls.kestrel = krt.kestrel_prior_evidence(cls.policy)

    @classmethod
    def tearDownClass(cls):
        cls._tmp.cleanup()

    def test_policy_integrates_six_modules(self):
        self.assertEqual(self.policy["modules"], list(krt.KESTREL_MODULES))
        self.assertEqual(len(self.policy["modules"]), 6)
        kinds = {entry["module"]: entry["kind"]
                 for entry in self.policy["guidance"]}
        self.assertEqual(kinds, {
            "kestrel_assumptions": "review",
            "kestrel_contract": "contracts",
            "kestrel_lessons": "lessons",
            "kestrel_regressions": "compare",
            "kestrel_planning": "plan",
            "kestrel_verification": "verification"})
        for entry in self.policy["guidance"]:
            self.assertTrue(entry["value"])
        self.assertEqual(len(self.policy["policy_sha256"]), 64)
        self.assertEqual(self.policy["lessons_used"],
                         ["L-ADD", "L-BUDGET", "L-HARM"])
        pins = self.policy["parent_pins"]
        self.assertEqual(len(pins), 9)
        for digest in pins.values():
            self.assertEqual(len(digest), 64)

    def test_gates_pass_on_matched_fixture(self):
        self.assertEqual(krt.gates(self.fixture), [])

    def test_kestrel_request_preserves_parity_and_is_additive(self):
        request_a = self.fixture["request_a"]
        before = copy.deepcopy(request_a)
        workspace = Path(self.base) / "parity-check"
        checkpoints = Path(self.base) / "parity-checkpoints"
        request_k = krt.kestrel_request(request_a, self.policy,
                                        workspace, checkpoints)
        self.assertEqual(request_a, before)
        for field in krt.PARITY_FIELDS:
            self.assertEqual(request_k.get(field), request_a.get(field))
        self.assertEqual(request_k["policy"],
                         {"provenance": krt.KESTREL_PROVENANCE})
        self.assertNotEqual(request_a["policy"]["provenance"],
                            krt.KESTREL_PROVENANCE)
        self.assertEqual(request_k["workspace"], {"path": str(workspace)})
        self.assertEqual(request_k["checkpoint_dir"], str(checkpoints))
        self.assertEqual(request_k["prior_evidence"][:len(self.supplied)],
                         self.supplied)
        tail = request_k["prior_evidence"][len(self.supplied):]
        self.assertEqual(len(tail), 6)
        self.assertTrue(all(entry["kind"] == krt.KESTREL_ENTRY_KIND
                            for entry in tail))
        for packet in self.fixture["transport_k"].opened:
            self.assertEqual(packet["prompt"], ac.PROMPT)

    def test_parity_gate_accepts_matched_pair_and_rejects_tampering(self):
        packets_a = self.fixture["transport_a"].opened
        packets_k = self.fixture["transport_k"].opened
        self.assertEqual(len(packets_a), len(asmo.UNITS))
        self.assertEqual(len(packets_k), len(asmo.UNITS))
        self.assertEqual(
            krt.parity_gate(packets_a, packets_k, self.supplied,
                            self.kestrel), [])
        tampered = copy.deepcopy(packets_k)
        tampered[0]["limits"] = {"minutes": 99, "tokens": 99}
        failures = krt.parity_gate(packets_a, tampered, self.supplied,
                                   self.kestrel)
        self.assertTrue(any("limits" in failure for failure in failures))
        tampered = copy.deepcopy(packets_k)
        tampered[0]["prior_evidence"][len(self.supplied)]["value"] = \
            "altered"
        failures = krt.parity_gate(packets_a, tampered, self.supplied,
                                   self.kestrel)
        self.assertTrue(any("Kestrel prior evidence" in failure
                            for failure in failures))
        tampered = copy.deepcopy(packets_k)
        tampered[0]["workspace"] = copy.deepcopy(packets_a[0]["workspace"])
        failures = krt.parity_gate(packets_a, tampered, self.supplied,
                                   self.kestrel)
        self.assertTrue(any("workspace bindings not independent"
                            in failure for failure in failures))
        failures = krt.parity_gate(packets_a[:1], packets_k, self.supplied,
                                   self.kestrel)
        self.assertTrue(any("session-count-mismatch" in failure
                            for failure in failures))

    def test_intervention_is_load_bearing(self):
        receipts = krt.intervention_receipt(
            self.fixture["transport_a"].opened,
            self.fixture["transport_k"].opened, self.policy)
        self.assertEqual([receipt["unit"] for receipt in receipts],
                         [unit["id"] for unit in asmo.UNITS])
        for receipt in receipts:
            self.assertEqual(receipt["kestrel_entries"], 6)
            self.assertTrue(receipt["load_bearing"])
            self.assertTrue(receipt["parity_without_kestrel"])
            self.assertNotEqual(receipt["packet_sha256"],
                                receipt["stripped_packet_sha256"])

    def test_additive_extension_control(self):
        report = krt.control_additive(self.fixture)
        self.assertTrue(report["accepted"])
        self.assertEqual(report["sessions"], len(asmo.UNITS))
        self.assertTrue(report["extra_entry_carried"])
        self.assertTrue(report["parity_preserved"])

    def test_harmful_mutation_fails_closed(self):
        report = krt.control_harmful(self.fixture)
        self.assertTrue(report["rejected"])
        self.assertEqual(report["error"], "RequestError")
        self.assertEqual(report["sessions"], 0)

    def test_stale_lesson_is_rejected(self):
        report = krt.control_stale_lesson()
        self.assertTrue(report["rejected"])
        self.assertFalse(report["leaked_into_payload"])

    def test_budget_control_stops_after_one_unit(self):
        report = krt.control_budget(self.fixture)
        self.assertTrue(report["stopped"])
        self.assertEqual(report["reason"], "budget-exhausted")
        self.assertEqual(report["sessions"], 1)

    def test_failed_verification_holds(self):
        report = krt.control_failed_verification()
        self.assertTrue(report["held"])
        self.assertEqual(report["status"], "HOLD")
        self.assertIn("uncovered_red", report["reasons"])
        plan = kv.verify(krt.verification_request())
        self.assertEqual(plan["status"], "PLAN")

    def test_readiness_report_claims_no_live_results(self):
        with tempfile.TemporaryDirectory(prefix="e43-readiness-") as tmp:
            report = krt.smoke(Path(tmp))
        self.assertEqual(report["verdict"], "ready-for-independent-review")
        self.assertFalse(report["live_results_claimed"])
        self.assertTrue(report["sessions_simulated"])
        self.assertEqual(report["gate_failures"], [])
        self.assertEqual(report["pair_1_status"],
                         "HOLD - independent review required")
        self.assertEqual(set(report["sides"]), {"a", "b", "k"})
        for record in report["sides"].values():
            self.assertEqual(record["status"], "complete")
            self.assertEqual(record["sessions"], len(asmo.UNITS))
            self.assertEqual(record["executed"],
                             [unit["id"] for unit in asmo.UNITS])
            self.assertEqual(len(record["packet_sha256"]), len(asmo.UNITS))
        self.assertEqual(len(report["controls"]), 5)
        self.assertEqual(
            sorted(control["control"] for control in report["controls"]),
            ["additive-extension", "budget-exhaustion",
             "failed-verification", "harmful-mutation", "stale-lesson"])
        protocol = report["paired_trial_protocol"]
        self.assertEqual(protocol["trials_run_here"], 0)
        self.assertTrue(protocol["self_scoring"].startswith("none"))
        self.assertEqual(protocol["protocol"]["measures"][0], "correctness")
        self.assertEqual(len(report["parent_pins"]), 9)
        self.assertEqual(len(report["policy_sha256"]), 64)
        self.assertTrue(report["brief"]["frozen"])

    def test_cli_rejects_unexpected_arguments(self):
        self.assertEqual(krt.main(["--bogus"]), 2)
        self.assertEqual(krt.main(["--help"]), 0)


if __name__ == "__main__":
    unittest.main()