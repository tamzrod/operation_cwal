"""E45 failure attribution tests: synthetic receipts plus real E44 runs.

Disposable fixtures stay inside the tests under private temporary
directories. Standard library only; offline; no shell.
"""
import json
import tempfile
import unittest
from pathlib import Path

import arena_deadlines as deadlines
from arena_attribution import (ADJUDICATION_ID, AttributionError,
                               DuplicateScoring, adjudicate, contract,
                               evidence_index, integrity_review,
                               void_records)

VOIDS = ("timeout", "infra_error")


def rec(fp, outcome, side="side-A", round_id=1, head="h1", cleanup=True):
    return {"side": side, "round": round_id, "head": head,
            "fingerprint": fp, "harness": deadlines.HARNESS_ID,
            "elapsed": 0.1, "limit_hit": None,
            "exit": 0 if outcome == "pass" else 1, "outcome": outcome,
            "void": outcome in VOIDS, "cleanup": cleanup}


def report(records, head="h1", side="side-A", round_id=1, cost=0.5):
    return {"harness": deadlines.HARNESS_ID, "side": side, "round": round_id,
            "head": head, "case_seconds": 90.0, "suite_seconds": 600.0,
            "suite_elapsed": 0.5, "counts": {}, "cost": cost,
            "records": records}


class TestSyntheticAttribution(unittest.TestCase):
    def test_fixed_and_inherited(self):
        prior = report([rec("a", "assertion_failure"), rec("b", "crash"),
                        rec("c", "pass")])
        current = report([rec("a", "pass"), rec("b", "crash"),
                          rec("c", "pass")], head="h2")
        out = adjudicate(prior, current)
        self.assertEqual(out["adjudication"], ADJUDICATION_ID)
        self.assertEqual(out["attribution"]["a"]["verdict"], "fixed")
        self.assertEqual(out["attribution"]["b"]["verdict"], "inherited")
        self.assertEqual(out["attribution"]["c"]["verdict"], "pass")

    def test_missing_and_new(self):
        prior = report([rec("a", "pass"), rec("gone", "pass")])
        current = report([rec("a", "pass"), rec("brand", "pass")], head="h2")
        out = adjudicate(prior, current)
        verdicts = {fp: item["verdict"]
                    for fp, item in out["attribution"].items()}
        self.assertEqual(verdicts, {"a": "pass", "gone": "missing",
                                    "brand": "new"})
        self.assertEqual(out["attribution"]["brand"]["lineage"], "new")
        self.assertEqual(out["attribution"]["gone"]["lineage"], "prior")

    def test_evidence_gated_causes(self):
        prior = report([rec("x", "pass"), rec("y", "pass"), rec("z", "pass")])
        current = report([rec("x", "assertion_failure"),
                          rec("y", "assertion_failure"),
                          rec("z", "crash")], head="h2")
        contracts = [contract("x", "violated", "required field dropped"),
                     contract("y", "valid", "additive response still valid")]
        out = adjudicate(prior, current, contracts)
        self.assertEqual(out["attribution"]["x"]["verdict"],
                         "product_regression")
        self.assertEqual(out["attribution"]["y"]["verdict"],
                         "test_design_defect")
        self.assertEqual(out["attribution"]["z"]["verdict"], "unknown")
        self.assertIsNone(out["attribution"]["z"]["evidence"])
        self.assertEqual(out["attribution"]["x"]["evidence"]["note"],
                         "required field dropped")

    def test_unknown_survives_hidden_passes(self):
        # A hidden scenario passing must never erase the unattributed
        # failure: no contract evidence means the verdict stays unknown.
        prior = report([rec("a", "pass"), rec("hidden", "pass")])
        current = report([rec("hidden", "pass"), rec("broken", "crash")],
                         head="h2")
        out = adjudicate(prior, current)
        self.assertEqual(out["counts"].get("pass"), 1)
        self.assertEqual(out["attribution"]["broken"]["verdict"], "unknown")
        self.assertEqual(out["attribution"]["a"]["verdict"], "missing")

    def test_new_failing_case_gated(self):
        prior = report([])
        current = report([rec("n1", "assertion_failure"),
                          rec("n2", "crash"),
                          rec("n3", "assertion_failure")], head="h2")
        contracts = [contract("n1", "valid"), contract("n2", "violated")]
        out = adjudicate(prior, current, contracts)
        self.assertEqual(out["attribution"]["n1"]["verdict"],
                         "test_design_defect")
        self.assertEqual(out["attribution"]["n2"]["verdict"],
                         "product_regression")
        self.assertEqual(out["attribution"]["n3"]["verdict"], "unknown")
        self.assertTrue(all(item["lineage"] == "new"
                            for item in out["attribution"].values()))

    def test_duplicate_fingerprint_blocked(self):
        dup = report([rec("a", "pass"), rec("a", "pass")])
        self.assertIn("duplicate-fingerprint:a", integrity_review(dup))
        with self.assertRaises(DuplicateScoring):
            adjudicate(report([rec("a", "pass")]), dup)

    def test_readjudication_blocked(self):
        prior = report([rec("a", "pass")])
        current = report([rec("a", "pass")], head="h2")
        out = adjudicate(prior, current)
        with self.assertRaises(DuplicateScoring):
            adjudicate(out, current)
        with self.assertRaises(DuplicateScoring):
            adjudicate(prior, out)

    def test_contradictory_evidence_rejected(self):
        with self.assertRaises(DuplicateScoring):
            evidence_index([contract("a", "valid"), contract("a", "violated")])
        index = evidence_index([contract("a", "valid", "n"),
                                contract("a", "valid", "n")])
        self.assertEqual(list(index), ["a"])
        with self.assertRaises(AttributionError):
            contract("", "valid")
        with self.assertRaises(AttributionError):
            contract("a", "maybe")


class TestSeparationAndPreservation(unittest.TestCase):
    def test_voids_separated_from_functional(self):
        prior = report([rec("a", "pass"), rec("t", "pass")])
        current = report([rec("a", "pass", head="h2"),
                          rec("t", "timeout", head="h2", cleanup=False)],
                         head="h2")
        out = adjudicate(prior, current)
        self.assertNotIn("t", out["attribution"])
        self.assertEqual(out["attribution"]["a"]["verdict"], "pass")
        self.assertEqual(out["voids"]["unresolved"], ["t"])
        self.assertEqual(len(out["voids"]["current"]), 1)
        self.assertEqual(out["voids"]["current"][0]["side"], "side-A")
        self.assertEqual(out["voids"]["current"][0]["round"], 1)
        self.assertEqual(len(void_records(current)), 1)
        self.assertEqual(void_records(prior), [])
        # integrity stays a separate section from functional attribution
        self.assertEqual(out["integrity"]["current"], [])

    def test_integrity_findings(self):
        bad = report([{"side": "side-A", "round": 1, "head": "h1",
                       "fingerprint": "m", "harness": "other",
                       "outcome": "pass", "void": False, "cleanup": False,
                       "elapsed": 0.0, "limit_hit": None, "exit": 0}])
        findings = integrity_review(bad)
        self.assertIn("harness-mismatch:m", findings)
        self.assertIn("missing-cleanup-proof:m", findings)
        self.assertIn("scope-mismatch:s:side",
                      integrity_review(report([rec("s", "pass",
                                                   side="side-B")])))
        self.assertIn("invalid-cost", integrity_review(report(
            [rec("c", "pass")], cost=-1)))
        self.assertEqual(integrity_review(report([rec("ok", "pass")])), [])

    def test_cost_and_superseded_preserved(self):
        prior = report([rec("a", "pass")], head="h1", cost=1.25)
        current = report([rec("a", "pass")], head="h2", cost=2.5)
        before = json.dumps(prior["records"], sort_keys=True)
        out = adjudicate(prior, current)
        self.assertEqual(out["cost"], {"prior": 1.25, "current": 2.5,
                                       "total": 3.75})
        self.assertEqual(out["superseded"]["head"], "h1")
        self.assertEqual(out["superseded"]["records"], prior["records"])
        self.assertEqual(json.dumps(prior["records"], sort_keys=True),
                         before)

    def test_never_grants_title(self):
        prior = report([rec("a", "pass")])
        current = report([rec("a", "pass")], head="h2")
        out = adjudicate(prior, current)
        self.assertEqual(out["titles"], [])

        def walk(node):
            if isinstance(node, dict):
                for key, value in node.items():
                    self.assertNotIn(key.lower(),
                                     ("title", "champion", "winner"))
                    walk(value)
            elif isinstance(node, list):
                for item in node:
                    walk(item)
        walk(out)


EXACT = ('import json, sys\n'
         'data = json.load(open(sys.argv[1]))\n'
         'assert data == {"version": 1, "payload": {"value": 42}}, "exact"\n')
KEYS = ('import json, sys\n'
        'data = json.load(open(sys.argv[1]))\n'
        'assert set(data) == {"version", "payload"}, "keys"\n')
VERSION_OK = ('import json, sys\n'
              'data = json.load(open(sys.argv[1]))\n'
              'assert data["version"] in (1, 2), "version"\n')
TABLE = ('import json, sys\n'
         'data = json.load(open(sys.argv[1]))\n'
         'assert all("id" in row for row in data["table"]["rows"]), "id"\n')
RESPONSE_V1 = {"version": 1, "payload": {"value": 42}}
RESPONSE_V2 = {"version": 2, "payload": {"value": 42}, "extra": "added",
               "table": {"rows": [{"name": "n"}]}}


class TestRealE44Integration(unittest.TestCase):
    def _fixture(self, root):
        resp = root / "response.json"
        scripts = {}
        for name, body in (("exact", EXACT), ("keys", KEYS),
                           ("version_ok", VERSION_OK), ("table", TABLE)):
            path = root / (name + ".py")
            path.write_text(body, encoding="utf-8")
            scripts[name] = str(path)
        return resp, scripts

    def test_reproduction_two_defects_one_regression(self):
        with tempfile.TemporaryDirectory() as tmp:
            root = Path(tmp)
            resp, scripts = self._fixture(root)
            resp.write_text(json.dumps(RESPONSE_V1), encoding="utf-8")
            prior_cases = [{"script": scripts[name], "args": [str(resp)]}
                           for name in ("exact", "keys", "version_ok")]
            prior = deadlines.referee_run(prior_cases, side="side-A",
                                          round_id=1, head="h1")
            self.assertEqual(prior["counts"], {"pass": 3})
            # valid additive response plus a defective new table
            resp.write_text(json.dumps(RESPONSE_V2), encoding="utf-8")
            current_cases = prior_cases + [
                {"script": scripts["table"], "args": [str(resp)]}]
            current = deadlines.referee_run(current_cases, side="side-A",
                                            round_id=2, head="h2")
            self.assertEqual(current["counts"],
                             {"assertion_failure": 3, "pass": 1})
            fingerprints = {name: deadlines.input_fingerprint(case)
                            for name, case
                            in zip(("exact", "keys", "version_ok"),
                                   prior_cases)}
            table_fp = deadlines.input_fingerprint(current_cases[-1])
            contracts = [
                contract(fingerprints["exact"], "valid", "additive contract"),
                contract(fingerprints["keys"], "valid", "additive contract"),
                contract(table_fp, "violated", "table needs an id column")]
            out = adjudicate(prior, current, contracts)
            items = out["attribution"]
            self.assertEqual(items[fingerprints["exact"]]["verdict"],
                             "test_design_defect")
            self.assertEqual(items[fingerprints["keys"]]["verdict"],
                             "test_design_defect")
            self.assertEqual(items[table_fp]["verdict"], "product_regression")
            self.assertEqual(items[table_fp]["lineage"], "new")
            self.assertEqual(items[fingerprints["version_ok"]]["verdict"],
                             "pass")
            self.assertEqual(out["counts"]["test_design_defect"], 2)
            self.assertEqual(out["cost"]["total"],
                             prior["cost"] + current["cost"])
            self.assertEqual(out["superseded"]["records"], prior["records"])
            self.assertEqual(out["titles"], [])

    def test_same_commit_regrade_preserves_receipts(self):
        with tempfile.TemporaryDirectory() as tmp:
            root = Path(tmp)
            script = root / "ok.py"
            script.write_text("print('ok')\n", encoding="utf-8")
            cases = [{"script": str(script), "args": []}]
            run = deadlines.referee_run(cases, head="commit-1")
            regraded = deadlines.regrade(run, cases, head="commit-1")
            self.assertTrue(regraded["regraded"])
            self.assertFalse(regraded["rerun"])
            self.assertEqual(regraded["records"], run["records"])
            self.assertEqual(regraded["cost"], run["cost"])
            out = adjudicate(run, regraded)
            self.assertEqual(out["counts"], {"pass": 1})
            self.assertEqual(out["cost"]["total"], 2 * run["cost"])
            self.assertEqual(out["superseded"]["records"], run["records"])