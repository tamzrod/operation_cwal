"""E36 regression tests for the offline matched-runner smoke.

Disposable fixtures only: temporary Git workspaces under one private
temporary parent and the actual E33 product export produced by
``candidate.export_candidate``. The full smoke and every rejection
control run through the real champion and contender runners via the
shared recording transport. No network, hooks, live services, model
sessions or AB01 scoring.
"""
import copy
import hashlib
import json
import subprocess
import sys
import tempfile
import unittest
from pathlib import Path

import arena_champion as ac
import arena_contender as ct
import arena_smoke as as_

NIGHTSHIFT = Path(__file__).resolve().parent


def sha256_bytes(data):
    return hashlib.sha256(data).hexdigest()


def checkout_pins():
    return {rel: sha256_bytes((NIGHTSHIFT / rel).read_bytes())
            for rel in ct.PINNED_SOURCES}


class SmokeFixture(unittest.TestCase):
    def setUp(self):
        tmp = tempfile.TemporaryDirectory(prefix="e36-arena-smoke-test-")
        self.addCleanup(tmp.cleanup)
        self.base = Path(tmp.name)

    def matched_pair(self, root, budget=250):
        """Seed one isolated pair and run both real policies."""
        brief = as_.frozen_brief()
        export, _report, pins = as_.product_export(root)
        artifact = as_.make_artifact(root, "artifact.txt",
                                     "E36-EVIDENCE-ONE")
        request_a, request_b, workspaces = as_.build_requests(
            root, brief, export, pins, artifact, "E36-EVIDENCE-ONE",
            budget)
        result_a, result_b, transport_a, transport_b = as_.run_both(
            request_a, request_b, workspaces)
        return {"brief": brief, "export": export, "pins": pins,
                "artifact": artifact, "result_a": result_a,
                "result_b": result_b, "transport_a": transport_a,
                "transport_b": transport_b, "workspaces": workspaces}


class TestDefaultBrief(SmokeFixture):
    def test_default_brief_is_exact_benchmark_brief(self):
        brief = as_.frozen_brief()
        text = as_.BRIEF_PATH.read_text(encoding="utf-8")
        self.assertEqual(brief["text"], text)
        self.assertTrue(brief["frozen"])
        self.assertEqual(brief["sha256"],
                         hashlib.sha256(text.encode("utf-8")).hexdigest())
        self.assertEqual(as_.BRIEF_PATH,
                         NIGHTSHIFT.parent / "benchmark" / "PROJECT.md")


class TestProductExport(SmokeFixture):
    def test_product_export_matches_checkout_pins_and_loads(self):
        export, report, pins = as_.product_export(self.base)
        self.assertTrue(export.is_dir())
        self.assertFalse(export.is_symlink())
        self.assertEqual(pins, checkout_pins())
        self.assertEqual(
            pins, {rel: sha256_bytes((export / rel).read_bytes())
                   for rel in ct.PINNED_SOURCES})
        self.assertIn("counts", report)
        budget, evidence, provenance = ct.load_modules(
            {"export": {"path": str(export), "pins": pins}})
        self.assertTrue(callable(budget.plan))
        self.assertTrue(callable(evidence.fetch_evidence))
        self.assertEqual(provenance["modules"], pins)


class TestMatchedPair(SmokeFixture):
    def test_matched_payloads_and_independent_workspaces(self):
        pair = self.matched_pair(self.base)
        gate = as_.match_gate(pair["transport_a"].opened,
                              pair["transport_b"].opened,
                              pins=pair["pins"])
        self.assertEqual(gate, [])
        self.assertEqual(as_.verify_independent_workspaces(
            self.base, pair["workspaces"]), [])
        self.assertEqual(len(pair["transport_a"].opened), len(as_.UNITS))
        self.assertEqual(len(pair["transport_b"].opened), len(as_.UNITS))
        self.assertEqual(pair["result_a"]["status"], "complete")
        self.assertEqual(pair["result_b"]["status"], "complete")
        self.assertEqual(pair["result_a"]["brief_sha256"],
                         pair["brief"]["sha256"])
        self.assertEqual(pair["result_b"]["brief_sha256"],
                         pair["brief"]["sha256"])
        path_a = pair["transport_a"].opened[0]["workspace"]["path"]
        path_b = pair["transport_b"].opened[0]["workspace"]["path"]
        self.assertNotEqual(path_a, path_b)

    def test_match_gate_flags_objective_and_setting_changes(self):
        pair = self.matched_pair(self.base)
        packets_b = pair["transport_b"].opened
        tampered = copy.deepcopy(packets_b)
        tampered[0]["unit"]["objective"] += " (different)"
        failures = as_.match_gate(pair["transport_a"].opened, tampered,
                                  pins=pair["pins"])
        self.assertTrue(any("unit.objective differs" in failure
                            for failure in failures))
        tampered = copy.deepcopy(packets_b)
        tampered[0]["settings"] = dict(as_.SETTINGS, output=4096)
        failures = as_.match_gate(pair["transport_a"].opened, tampered,
                                  pins=pair["pins"])
        self.assertTrue(any("settings differs" in failure
                            for failure in failures))


class TestVariations(SmokeFixture):
    def test_evidence_and_budget_variations(self):
        evidence = as_.variation_run(self.base, "v-evidence",
                                     "E36-EVIDENCE-TWO", 250)
        receipt = as_.variation_receipt(evidence)
        self.assertIsNotNone(evidence["b"])
        self.assertEqual(evidence["b"]["status"], "complete")
        self.assertEqual(receipt["evidence_id"], "E36-EVIDENCE-TWO")
        self.assertEqual(receipt["b_evidence"]["evidence_id"],
                         "E36-EVIDENCE-TWO")
        self.assertEqual(receipt["b_evidence"]["source_sha256"],
                         receipt["artifact_sha256"])
        self.assertLessEqual(receipt["b_evidence"]["encoded_bytes"],
                             as_.MAX_EVIDENCE_BYTES)

        partial = as_.variation_run(self.base, "v-hold-partial",
                                    "E36-EVIDENCE-ONE", 160)
        receipt = as_.variation_receipt(partial)
        self.assertIsNone(partial["b"])
        self.assertEqual(receipt["b_stop_reason"], "hold")
        self.assertEqual(receipt["b_sessions"], 1)
        self.assertEqual(partial["a"]["status"], "complete")

        zero = as_.variation_run(self.base, "v-hold-zero",
                                 "E36-EVIDENCE-ONE", 100)
        receipt = as_.variation_receipt(zero)
        self.assertIsNone(zero["b"])
        self.assertEqual(receipt["b_stop_reason"], "hold")
        self.assertEqual(receipt["b_sessions"], 0)


class TestRejectionControls(SmokeFixture):
    def test_every_control_fails_closed(self):
        _export, _report, real_pins = as_.product_export(self.base)
        controls = [
            as_.control_altered_brief(self.base),
            as_.control_linked_export(self.base),
            as_.control_tampered_pins(self.base),
            as_.control_unknown_effect(self.base),
            as_.control_escaping_effect(self.base),
            as_.control_mismatched_settings(self.base),
            as_.control_identical_policies(self.base),
            as_.control_inactive_candidate(self.base, real_pins),
        ]
        self.assertEqual(len(controls), 8)
        for control in controls:
            self.assertTrue(control["rejected"],
                            "control %r was not rejected"
                            % control["control"])
        names = {control["control"] for control in controls}
        self.assertEqual(names, {"altered-brief", "linked-export",
                                 "tampered-pins", "unknown-effect",
                                 "escaping-effect", "mismatched-settings",
                                 "identical-policies",
                                 "inactive-candidate"})
        for control in controls:
            if control["control"] in ("altered-brief", "linked-export",
                                      "tampered-pins"):
                self.assertEqual(control["sessions"], 0)
        unknown = next(control for control in controls
                       if control["control"] == "unknown-effect")
        self.assertEqual(unknown["reason"], "unknown-effects")


class TestFakeWinControls(SmokeFixture):
    def test_disabled_intervention_cannot_fake_a_win(self):
        pair = self.matched_pair(self.base)
        fakes = as_.fake_win_controls(pair["transport_a"].opened)
        self.assertTrue(fakes["rejected"])
        self.assertEqual(sorted(fakes["failures"]),
                         ["hash", "label", "timing"])
        self.assertEqual(fakes["failures"]["timing"],
                         fakes["failures"]["hash"])
        for name, failures in fakes["failures"].items():
            self.assertTrue(failures, "fake win via %s passed" % name)


class TestFullSmoke(SmokeFixture):
    def test_readiness_report_and_receipts(self):
        report = as_.smoke(self.base)
        self.assertEqual(report["verdict"],
                         "ready-for-independent-verification")
        self.assertEqual(report["gate_failures"], [])
        self.assertEqual(report["independence_failures"], [])
        self.assertFalse(report["live_results_claimed"])
        self.assertIn("HOLD", report["pair_1_status"])
        self.assertTrue(report["sessions_simulated"])
        self.assertEqual(
            report["brief"]["sha256"], as_.frozen_brief()["sha256"])
        self.assertEqual(report["product_export"]["pins"],
                         checkout_pins())
        self.assertEqual(report["a"]["status"], "complete")
        self.assertEqual(report["a"]["sessions"], len(as_.UNITS))
        self.assertEqual(report["b"]["status"], "complete")
        self.assertEqual(report["b"]["sessions"], len(as_.UNITS))
        self.assertEqual(len(report["a"]["packet_sha256"]),
                         len(as_.UNITS))
        self.assertEqual(len(report["b"]["packet_sha256"]),
                         len(as_.UNITS))
        self.assertLessEqual(report["b"]["spent"], 250)
        self.assertEqual(len(report["variations"]), 3)
        by_name = {item["name"]: item for item in report["variations"]}
        self.assertEqual(by_name["variation-evidence"]["b_status"],
                         "complete")
        self.assertEqual(by_name["variation-hold-partial"]["b_sessions"],
                         1)
        self.assertEqual(by_name["variation-hold-zero"]["b_sessions"], 0)
        self.assertEqual(len(report["rejections"]), 8)
        self.assertTrue(all(item["rejected"]
                            for item in report["rejections"]))
        self.assertTrue(report["fake_win_controls"]["rejected"])
        self.assertIn("arena_smoke.py", report["owner_invocation"])
        self.assertTrue(report["integration_gaps"])


class TestCli(SmokeFixture):
    def run_cli(self, *args):
        done = subprocess.run(
            [sys.executable, "-B", str(NIGHTSHIFT / "arena_smoke.py"),
             *args],
            capture_output=True, text=True, cwd=str(self.base))
        return done

    def test_help_exits_zero_with_owner_invocation(self):
        done = self.run_cli("--help")
        self.assertEqual(done.returncode, 0, done.stderr)
        self.assertIn("arena_smoke.py", done.stdout)
        self.assertIn(as_.OWNER_INVOCATION, done.stdout)
        self.assertEqual(done.stderr, "")

    def test_unexpected_arguments_fail_as_json(self):
        done = self.run_cli("--bogus")
        self.assertEqual(done.returncode, 2, done.stderr)
        payload = json.loads(done.stdout)
        self.assertEqual(payload["error"], "unexpected arguments")
        self.assertEqual(payload["arguments"], ["--bogus"])


if __name__ == "__main__":
    unittest.main()