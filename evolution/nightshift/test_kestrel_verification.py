"""E42 tests for kestrel_verification; disposable fixtures only."""

import copy
import unittest

import kestrel_verification as kv


def make_check(check_id="c1", command=None, cost=5, focused=True,
               control=False, targets=()):
    return {"id": check_id,
            "command": command if command is not None
            else "run-" + check_id,
            "cost": cost, "focused": focused, "control": control,
            "targets": list(targets)}


def make_receipt(check_id="c1", status="pass", verified=True,
                 evidence=("ev-1",), code="code-1", tests="tests-1",
                 environment="env-1", command=None, policy="pol-1",
                 provenance="prov-1"):
    return {"check_id": check_id, "status": status, "verified": verified,
            "evidence": list(evidence),
            "fingerprint": {"code": code, "tests": tests,
                            "environment": environment,
                            "command": command if command is not None
                            else "run-" + check_id,
                            "policy": policy, "provenance": provenance}}


def make_request(**overrides):
    request = {"objective": "ship candidate", "phase": "publish",
               "code": "code-1", "tests": "tests-1",
               "environment": "env-1", "provenance": "prov-1",
               "policy": {"identity": "pol-1"},
               "checks": [make_check("c1", control=True)],
               "receipts": None, "regressions": None}
    request.update(overrides)
    return request


def regressions(red=(), passed=()):
    tests = [{"test_id": item, "red": True} for item in red]
    tests += [{"test_id": item, "red": False} for item in passed]
    return {"tests": tests, "red": list(red)}


def record(report, check_id):
    for item in report["records"]:
        if item["id"] == check_id:
            return item
    raise AssertionError("no record for " + check_id)


class SelectionTests(unittest.TestCase):
    def test_publish_selects_full_suite(self):
        checks = [make_check("c1", focused=False, control=True),
                  make_check("c2", focused=False),
                  make_check("c3", focused=True)]
        report = kv.verify(make_request(checks=checks))
        self.assertEqual(report["selection"], ["c1", "c2", "c3"])
        self.assertEqual(report["counts"]["selected"], 3)
        self.assertEqual(report["verdict"], "READY")
        self.assertEqual(report["status"], "PLAN")

    def test_edit_selects_focused_subset(self):
        checks = [make_check("c1", focused=True, control=True),
                  make_check("c2", focused=False)]
        report = kv.verify(make_request(phase="edit", checks=checks))
        self.assertEqual(report["selection"], ["c1"])
        self.assertEqual(report["verdict"], "EDIT_FEEDBACK")

    def test_edit_includes_checks_targeting_red(self):
        checks = [make_check("c1", focused=False, targets=["t1"]),
                  make_check("c2", focused=False, targets=["t2"])]
        report = kv.verify(make_request(phase="edit", checks=checks,
                                        regressions=regressions(red=["t1"])))
        self.assertEqual(report["selection"], ["c1"])
        self.assertEqual(record(report, "c1")["selected"], True)
        self.assertEqual(record(report, "c2")["selected"], False)

    def test_uncovered_red_holds(self):
        report = kv.verify(make_request(
            regressions=regressions(red=["ghost"])))
        self.assertEqual(report["status"], "HOLD")
        self.assertIn("uncovered_red", report["reasons"])
        self.assertEqual(report["uncovered_red"], ["ghost"])

    def test_inherited_red_never_becomes_pass(self):
        receipt = make_receipt("c1")
        request = make_request(
            checks=[make_check("c1", control=True, targets=["t1"])],
            receipts=[receipt],
            regressions=regressions(red=["t1"]))
        report = kv.verify(request)
        self.assertEqual(report["status"], "HOLD")
        self.assertEqual(report["verdict"], "HOLD")
        self.assertIn("inherited_red", report["reasons"])
        self.assertNotIn("uncovered_red", report["reasons"])
        self.assertEqual(report["avoided"]["ids"], [])
        item = record(report, "c1")
        self.assertEqual(item["action"], "run")
        self.assertEqual(item["invalidation"], ["inherited_red"])


class ReceiptTests(unittest.TestCase):
    def test_reuse_only_when_all_fields_identical(self):
        report = kv.verify(make_request(receipts=[make_receipt("c1")]))
        self.assertEqual(record(report, "c1")["action"], "reuse")
        self.assertEqual(record(report, "c1")["invalidation"], [])
        self.assertEqual(report["avoided"],
                         {"commands": 1, "ids": ["c1"],
                          "claims": "no speed or cost claims"})
        self.assertEqual(report["verdict"], "READY")

    def test_mismatches_invalidate(self):
        cases = {"code": {"code": "code-2"}, "tests": {"tests": "tests-2"},
                 "environment": {"environment": "env-2"},
                 "command": {"command": "run-other"},
                 "policy": {"policy": "pol-2"},
                 "provenance": {"provenance": "prov-2"}}
        for key, change in cases.items():
            with self.subTest(field=key):
                report = kv.verify(
                    make_request(receipts=[make_receipt("c1", **change)]))
                item = record(report, "c1")
                self.assertEqual(item["action"], "run")
                self.assertIn("mismatch_" + key, item["invalidation"])

    def test_unverified_or_evidence_free_receipts_run(self):
        report = kv.verify(make_request(
            receipts=[make_receipt("c1", verified=False, evidence=())]))
        item = record(report, "c1")
        self.assertEqual(item["action"], "run")
        self.assertEqual(item["invalidation"],
                         ["missing_evidence", "unverified"])

    def test_failed_receipt_runs_again(self):
        report = kv.verify(
            make_request(receipts=[make_receipt("c1", status="fail")]))
        item = record(report, "c1")
        self.assertEqual(item["action"], "run")
        self.assertEqual(item["invalidation"], ["not_passed"])

    def test_duplicate_receipts_are_uncertain(self):
        report = kv.verify(make_request(
            receipts=[make_receipt("c1"), make_receipt("c1")]))
        item = record(report, "c1")
        self.assertEqual(item["action"], "run")
        self.assertEqual(item["invalidation"], ["duplicate_receipt"])

    def test_receipt_for_unselected_check_is_ignored(self):
        checks = [make_check("c1", focused=True, control=True),
                  make_check("c2", focused=False)]
        report = kv.verify(make_request(phase="edit", checks=checks,
                                        receipts=[make_receipt("c2")]))
        self.assertEqual(report["selection"], ["c1"])
        self.assertEqual(record(report, "c2")["action"], "-")
        self.assertEqual(report["counts"]["avoided"], 0)

    def test_avoided_counts_without_cost_claims(self):
        checks = [make_check("c1", control=True, cost=3),
                  make_check("c2", cost=4)]
        report = kv.verify(make_request(
            checks=checks, receipts=[make_receipt("c1")]))
        self.assertEqual(report["counts"]["reuse"], 1)
        self.assertEqual(report["counts"]["run"], 1)
        self.assertEqual(report["avoided"]["commands"], 1)
        self.assertEqual(report["estimates"]["run"], 4)
        self.assertEqual(report["estimates"]["selected"], 7)
        self.assertIn("no speed or cost claims", report["guidance"])


class PolicyTests(unittest.TestCase):
    def test_publish_requires_explicit_negative_controls(self):
        report = kv.verify(make_request(
            checks=[make_check("c1", control=False)]))
        self.assertEqual(report["status"], "HOLD")
        self.assertIn("missing_negative_controls", report["reasons"])

    def test_edit_phase_does_not_require_controls(self):
        report = kv.verify(make_request(
            phase="edit", checks=[make_check("c1", control=False)]))
        self.assertEqual(report["status"], "PLAN")
        self.assertEqual(report["verdict"], "EDIT_FEEDBACK")

    def test_red_declared_only_in_red_list_counts(self):
        report = kv.verify(make_request(
            phase="edit", regressions={"tests": [], "red": ["t9"]}))
        self.assertEqual(report["red_signals"], ["t9"])
        self.assertIn("uncovered_red", report["reasons"])


class GrammarTests(unittest.TestCase):
    def assert_rejected(self, request):
        with self.assertRaises(kv.VerificationError):
            kv.verify(request)

    def test_malformed_requests(self):
        base = make_request(checks=[make_check("c1", control=True)])
        bad = [
            ("missing objective", {"objective": None}),
            ("empty objective", {"objective": ""}),
            ("unknown request key", {"extra": 1}),
            ("bad phase", {"phase": "stage"}),
            ("bool code", {"code": True}),
            ("empty provenance", {"provenance": ""}),
            ("policy not object", {"policy": "pol-1"}),
            ("policy missing identity", {"policy": {}}),
            ("policy unknown key", {"policy": {"identity": "p", "x": 1}}),
            ("checks not list", {"checks": {}}),
            ("checks empty", {"checks": []}),
            ("check missing key", {"checks": [{"id": "c1"}]}),
            ("check unknown key", {"checks": [dict(make_check(), x=1)]}),
            ("duplicate check id", {"checks": [make_check("c1"),
                                               make_check("c1")]}),
            ("duplicate command", {"checks": [make_check("c1"),
                                              make_check("c2",
                                                         command="run-c1")]}),
            ("negative cost", {"checks": [make_check("c1", cost=-1)]}),
            ("bool cost", {"checks": [make_check("c1", cost=True)]}),
            ("non-bool focused", {"checks": [make_check("c1", focused=1)]}),
            ("non-bool control", {"checks": [make_check("c1", control=0)]}),
            ("targets not list", {"checks": [dict(make_check("c1"),
                                                  targets="t")]}),
            ("duplicate target", {"checks": [make_check("c1",
                                                        targets=["t", "t"])]}),
            ("receipts not list", {"receipts": {}}),
            ("receipt unknown key", {"receipts": [dict(make_receipt(),
                                                       x=1)]}),
            ("receipt missing fingerprint",
             {"receipts": [{"check_id": "c1", "status": "pass",
                            "verified": True, "evidence": []}]}),
            ("bad receipt status",
             {"receipts": [make_receipt("c1", status="skip")]}),
            ("non-bool verified",
             {"receipts": [{"check_id": "c1", "status": "pass",
                            "verified": 1, "evidence": [],
                            "fingerprint": make_receipt()["fingerprint"]}]}),
            ("duplicate evidence",
             {"receipts": [make_receipt("c1", evidence=("e", "e"))]}),
            ("fingerprint missing key",
             {"receipts": [{"check_id": "c1", "status": "pass",
                            "verified": True, "evidence": [],
                            "fingerprint": {"code": "code-1"}}]}),
            ("fingerprint empty value",
             {"receipts": [{"check_id": "c1", "status": "pass",
                            "verified": True, "evidence": [],
                            "fingerprint": dict(make_receipt()["fingerprint"],
                                                tests="")}]}),
            ("fingerprint unknown key",
             {"receipts": [{"check_id": "c1", "status": "pass",
                            "verified": True, "evidence": [],
                            "fingerprint": dict(make_receipt()["fingerprint"],
                                                extra="x")}]}),
            ("regressions not object", {"regressions": []}),
            ("regressions missing tests", {"regressions": {"red": []}}),
            ("regressions missing red", {"regressions": {"tests": []}}),
            ("regression test missing red",
             {"regressions": {"tests": [{"test_id": "t"}], "red": []}}),
            ("duplicate regression test",
             {"regressions": {"tests": [{"test_id": "t", "red": True},
                                        {"test_id": "t", "red": False}],
                              "red": []}}),
            ("non-bool regression red",
             {"regressions": {"tests": [{"test_id": "t", "red": 1}],
                              "red": []}}),
            ("duplicate red citation",
             {"regressions": {"tests": [], "red": ["t", "t"]}}),
        ]
        for label, change in bad:
            with self.subTest(case=label):
                request = copy.deepcopy(base)
                request.update(change)
                if "extra" in change:
                    request["extra"] = change["extra"]
                self.assert_rejected(request)

    def test_input_not_mutated_and_deterministic(self):
        request = make_request(receipts=[make_receipt("c1")])
        before = copy.deepcopy(request)
        first = kv.verify(request)
        second = kv.verify(request)
        self.assertEqual(request, before)
        self.assertEqual(first, second)

    def test_guidance_rendering(self):
        report = kv.verify(make_request(receipts=[make_receipt("c1")]))
        text = kv.guidance(report)
        self.assertIn("phase=publish", text)
        self.assertIn("verdict=READY", text)
        self.assertIn("negative controls: c1", text)
        with self.assertRaises(kv.VerificationError):
            kv.guidance({})


if __name__ == "__main__":
    unittest.main()