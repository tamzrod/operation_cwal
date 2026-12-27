"""Independent controls for the frozen AB02 historical validation gate."""
import copy
import json
from pathlib import Path
import shutil
import tempfile
import unittest
from unittest.mock import patch

import historical_validation as gate

ROOT = Path(__file__).resolve().parents[1] / "benchmark" / "ab02-redacted"


class HistoricalValidation(unittest.TestCase):
    @classmethod
    def setUpClass(cls):
        cls.reference = gate.reference_totals(ROOT)
        cls.original = json.loads(gate._run_cli(ROOT, False).stdout)
        cls.markdown = gate._run_cli(ROOT, True).stdout

    def test_real_gate(self):
        before = gate.fixture_identity(ROOT)
        result = gate.run_gate(ROOT)
        self.assertTrue(result["ok"], result)
        self.assertEqual(result["official_through"], 4)
        self.assertEqual(before, gate.PINNED_AB02)
        self.assertEqual(before, gate.fixture_identity(ROOT))
        self.assertEqual(self.original["official"]["rows_total"], 12)
        self.assertEqual(self.original["provisional"]["rows_total"], 18)

    def setUp(self):
        self.report = copy.deepcopy(self.original)

    def reject(self):
        self.assertTrue(gate.compare_report(self.report, self.reference))

    def test_silent_loss(self):
        for key in ("official", "provisional"):
            self.report[key]["incomplete"] = [{}] * self.report[key]["rows_total"]
        self.reject()

    def test_false_void(self):
        self.report["provisional"]["voids"].append({"key": "B5"})
        self.reject()

    def test_promotion(self):
        self.report["official_through"] = 10
        self.reject()

    def test_hidden_cost(self):
        self.report["provisional"]["sides"]["B"]["generated_total"] = 0
        self.reject()

    def test_duplicate_scoring(self):
        keys = self.report["provisional"]["verdicts"]["pass"]
        keys[0] = keys[1]
        self.reject()

    def test_disputes(self):
        self.report["provisional"]["disputes"].clear()
        self.reject()

    def test_missing_and_modified(self):
        with tempfile.TemporaryDirectory() as tmp:
            self.assertFalse(gate.run_gate(tmp)["ok"])
            shutil.copytree(ROOT, tmp, dirs_exist_ok=True)
            with (Path(tmp) / "status.json").open("a") as file:
                file.write(" ")
            self.assertFalse(gate.run_gate(tmp)["ok"])

    def test_markdown(self):
        self.assertFalse(gate.compare_markdown(self.markdown, self.reference))
        for field in ("total time (ms)", "side=A:round=", "pass (10)"):
            self.assertIn(field, self.markdown)
            broken = self.markdown.replace(field, "missing")
            self.assertTrue(gate.compare_markdown(broken, self.reference))

    def test_empty_json(self):
        original = gate._run_cli

        def broken(directory, markdown):
            data = original(directory, markdown)
            if not markdown:
                data.stdout = ""
            return data

        with patch.object(gate, "_run_cli", broken):
            self.assertFalse(gate.run_gate(ROOT)["ok"])
