"""E41 Kestrel adaptive planning tests.

Offline, standard library only, with disposable synthetic fixtures
(greenhouse irrigation) unrelated to any production domain.
"""
import copy
import json
import unittest

from kestrel_planning import PLANNING_COST, PlanningError, guidance, plan

OBJECTIVE = "irrigate the greenhouse beds before noon"


def phase(name, cost, durable=True, depends_on=None):
    return {"name": name, "cost": cost, "durable": durable,
            "depends_on": list(depends_on or [])}


def request(**overrides):
    req = {
        "objective": OBJECTIVE,
        "phases": [
            phase("soil_scan", 10),
            phase("pump_prime", 8, depends_on=["soil_scan"]),
            phase("irrigate", 20, depends_on=["pump_prime"]),
        ],
        "budget": 100,
        "overhead_cap": 500,
    }
    req.update(overrides)
    return req


def split_request(budget=38, **overrides):
    """Complex work whose only safe boundary is after 'prime'."""
    req = request(
        phases=[
            phase("scan", 10),
            phase("prime", 10, depends_on=["scan"]),
            phase("run", 30, depends_on=["scan", "prime"]),
        ],
        budget=budget,
    )
    req.update(overrides)
    return req


def lesson_report(selected=(), preserved=(), overflow=False, dropped=()):
    return {"selected": list(selected), "dropped": list(dropped),
            "overflow": overflow, "preserved_unresolved": list(preserved)}


def regression_report(tests, red):
    return {"tests": tests, "red": list(red)}


class FreshSessionTests(unittest.TestCase):
    def test_small_work_uses_single_fresh_session(self):
        report = plan(request())
        self.assertEqual(report["status"], "PLAN")
        self.assertEqual(report["mode"], "fresh")
        self.assertEqual(report["slices"],
                         [["soil_scan", "pump_prime", "irrigate"]])
        self.assertEqual(report["counts"], {"phases": 3, "slices": 1})
        self.assertEqual(report["reasons"], [])
        self.assertEqual(report["overhead"]["per_slice"], PLANNING_COST)
        self.assertIn(OBJECTIVE, report["guidance"])
        self.assertIn("single fresh session", report["guidance"])

    def test_zero_cost_phases_fit_when_overhead_fits(self):
        report = plan(request(
            phases=[phase("log", 0)], budget=PLANNING_COST))
        self.assertEqual(report["status"], "PLAN")
        self.assertEqual(report["mode"], "fresh")

    def test_guidance_accessor_returns_report_text(self):
        report = plan(request())
        self.assertEqual(guidance(report), report["guidance"])
        with self.assertRaises(PlanningError):
            guidance([])
        with self.assertRaises(PlanningError):
            guidance({"status": "PLAN"})


class SplitTests(unittest.TestCase):
    def test_splits_only_at_durable_dependency_safe_boundary(self):
        report = plan(split_request())
        self.assertEqual(report["status"], "PLAN")
        self.assertEqual(report["mode"], "split")
        self.assertEqual(report["slices"], [["scan", "prime"], ["run"]])
        self.assertEqual(report["counts"]["slices"], 2)

    def test_non_durable_boundary_holds_unsafe_split(self):
        report = plan(request(
            phases=[
                phase("soil_scan", 10),
                phase("pump_prime", 8, durable=False,
                      depends_on=["soil_scan"]),
                phase("irrigate", 20, depends_on=["pump_prime"]),
            ],
            budget=30))
        self.assertEqual(report["status"], "HOLD")
        self.assertEqual(report["reasons"],
                         ["unknown_effects", "unsafe_split"])
        self.assertEqual(report["unknown_effects"],
                         [{"kind": "dependency",
                           "id": "irrigate<-pump_prime"}])
        self.assertEqual(report["slices"], [])
        self.assertIsNone(report["mode"])
        self.assertIn("unsafe_split", report["guidance"])

    def test_cross_slice_dependency_on_nondurable_phase_holds(self):
        report = plan(request(
            phases=[
                phase("scan", 10, durable=False),
                phase("prime", 10, depends_on=["scan"]),
                phase("run", 30, depends_on=["scan", "prime"]),
            ],
            budget=38))
        self.assertEqual(report["status"], "HOLD")
        self.assertIn("unsafe_split", report["reasons"])
        self.assertEqual(report["unknown_effects"],
                         [{"kind": "dependency", "id": "run<-scan"}])

    def test_phase_too_large_for_fresh_slice_holds(self):
        report = plan(request(phases=[phase("flood", 60)], budget=40))
        self.assertEqual(report["status"], "HOLD")
        self.assertEqual(report["reasons"], ["insufficient_budget"])
        self.assertEqual(report["slices"], [])

    def test_budget_below_planning_overhead_holds(self):
        report = plan(request(budget=5))
        self.assertEqual(report["status"], "HOLD")
        self.assertEqual(report["reasons"], ["insufficient_budget"])


class LessonAndRegressionTests(unittest.TestCase):
    def test_unknown_cause_regression_holds(self):
        report = plan(request(regressions=regression_report(
            [{"test_id": "t1", "red": True, "cause": "unknown"},
             {"test_id": "t2", "red": True,
              "cause": "product_regression"}],
            ["t1", "t2"])))
        self.assertEqual(report["status"], "HOLD")
        self.assertEqual(report["reasons"], ["unknown_effects"])
        self.assertEqual(report["unknown_effects"],
                         [{"kind": "regression", "id": "t1"}])
        self.assertEqual(report["red_signals"], ["t1", "t2"])
        self.assertIn("red signals: t1, t2", report["guidance"])

    def test_attributed_red_signal_does_not_hold(self):
        report = plan(request(regressions=regression_report(
            [{"test_id": "t1", "red": True,
              "cause": "product_regression"}], ["t1"])))
        self.assertEqual(report["status"], "PLAN")
        self.assertEqual(report["red_signals"], ["t1"])
        self.assertEqual(report["unknown_effects"], [])

    def test_preserved_unresolved_lessons_hold(self):
        report = plan(request(lessons=lesson_report(
            preserved=["L-1"], overflow=True, dropped=["L-1"])))
        self.assertEqual(report["status"], "HOLD")
        self.assertEqual(report["unknown_effects"],
                         [{"kind": "lesson", "id": "L-1"}])

    def test_selected_lessons_appear_in_guidance(self):
        report = plan(request(lessons=lesson_report(
            selected=[{"id": "L-A"}, {"id": "L-B"}])))
        self.assertEqual(report["status"], "PLAN")
        self.assertEqual(report["lessons_used"], ["L-A", "L-B"])
        self.assertIn("lessons: L-A, L-B apply", report["guidance"])

    def test_overflow_without_preserved_unresolved_does_not_hold(self):
        report = plan(request(lessons=lesson_report(
            overflow=True, dropped=["L-1"])))
        self.assertEqual(report["status"], "PLAN")
        self.assertEqual(report["unknown_effects"], [])
class CostTrustTests(unittest.TestCase):
    def test_verified_cost_replaces_estimate_for_budgeting(self):
        report = plan(request(
            phases=[phase("flood", 10)],
            costs=[{"phase": "flood", "cost": 60, "verified": True,
                    "evidence": ["run/7"]}],
            budget=40))
        self.assertEqual(report["status"], "HOLD")
        self.assertEqual(report["reasons"], ["insufficient_budget"])
        self.assertEqual(report["estimates"], {"flood": 10})
        self.assertEqual(report["consumption"]["verified"], {"flood": 60})
        self.assertEqual(report["consumption"]["verified_total"], 60)

    def test_unverified_cost_record_is_counted_not_used(self):
        report = plan(request(
            phases=[phase("flood", 10)],
            costs=[{"phase": "flood", "cost": 6000, "verified": False,
                    "evidence": ["reasoning tokens: 6000"]}],
            budget=40))
        self.assertEqual(report["status"], "PLAN")
        self.assertEqual(report["consumption"]["untrusted"], 1)
        self.assertEqual(report["consumption"]["verified"], {})
        self.assertEqual(report["consumption"]["verified_total"], 0)
        self.assertEqual(report["slices"], [["flood"]])

    def test_estimates_and_consumption_stay_separate(self):
        report = plan(request(
            costs=[{"phase": "soil_scan", "cost": 25, "verified": True,
                    "evidence": ["bench/2"]}],
            budget=100))
        estimates = sum(report["estimates"].values())
        self.assertEqual(estimates, 38)
        self.assertEqual(report["consumption"]["verified_total"], 25)
        self.assertEqual(report["consumption"]["records"], 1)
        self.assertNotEqual(estimates, report["consumption"]["verified_total"])
        self.assertIn("estimates tracked separately", report["guidance"])


class AdaptivityTests(unittest.TestCase):
    def test_complexity_changes_instructions_objective_preserved(self):
        simple = plan(request())
        complex_plan = plan(split_request())
        self.assertEqual(simple["mode"], "fresh")
        self.assertEqual(complex_plan["mode"], "split")
        self.assertNotEqual(simple["guidance"], complex_plan["guidance"])
        for report in (simple, complex_plan):
            self.assertEqual(report["objective"], OBJECTIVE)
            self.assertTrue(
                report["guidance"].startswith("Plan for objective: "
                                              + OBJECTIVE))

    def test_budget_changes_plan_shape(self):
        ample = plan(split_request(budget=100))
        tight = plan(split_request(budget=38))
        self.assertEqual(ample["mode"], "fresh")
        self.assertEqual(tight["mode"], "split")
        self.assertEqual(len(tight["slices"]), 2)
        self.assertNotEqual(ample["guidance"], tight["guidance"])
        self.assertEqual(ample["objective"], tight["objective"])


class OverheadTests(unittest.TestCase):
    def test_cap_drops_detail_lines_but_keeps_plan(self):
        report = plan(request(overhead_cap=100))
        self.assertEqual(report["status"], "PLAN")
        self.assertTrue(report["overhead"]["overflow"])
        self.assertEqual(len(report["guidance"].splitlines()), 2)
        self.assertIn(OBJECTIVE, report["guidance"])
        self.assertLessEqual(report["overhead"]["bytes"], 100)

    def test_cap_below_essential_lines_holds(self):
        report = plan(request(overhead_cap=10))
        self.assertEqual(report["status"], "HOLD")
        self.assertIn("overhead_cap", report["reasons"])
        self.assertEqual(report["guidance"], "")
        self.assertEqual(report["slices"], [])
        self.assertIsNone(report["mode"])
        self.assertTrue(report["overhead"]["overflow"])


class MalformedTests(unittest.TestCase):
    def assertRejected(self, req):
        with self.assertRaises(PlanningError):
            plan(req)

    def test_malformed_requests_are_rejected(self):
        cases = {
            "missing objective": {"phases": [phase("a", 1)], "budget": 8,
                                  "overhead_cap": 100},
            "empty objective": request(objective=""),
            "empty phases": request(phases=[]),
            "phases not list": request(phases="a"),
            "negative cost": request(phases=[phase("a", -1)]),
            "bool cost": request(phases=[phase("a", True)]),
            "non-bool durable": request(
                phases=[{"name": "a", "cost": 1, "durable": "yes",
                         "depends_on": []}]),
            "duplicate name": request(phases=[phase("a", 1), phase("a", 2)]),
            "unknown dependency": request(
                phases=[phase("a", 1, depends_on=["ghost"])]),
            "forward dependency": request(
                phases=[phase("a", 1, depends_on=["b"]), phase("b", 1)]),
            "self dependency": request(
                phases=[phase("a", 1, depends_on=["a"])]),
            "duplicate dependency": request(
                phases=[phase("a", 1, depends_on=["a", "a"])]),
            "unknown phase key": request(
                phases=[dict(phase("a", 1), extra=1)]),
            "negative budget": request(budget=-1),
            "bool budget": request(budget=True),
            "zero cap": request(overhead_cap=0),
            "unknown request key": request(extra=1),
            "costs not list": request(costs="x"),
            "cost unknown phase": request(
                costs=[{"phase": "ghost", "cost": 1, "verified": True,
                        "evidence": ["e"]}]),
            "cost duplicate phase": request(costs=[
                {"phase": "soil_scan", "cost": 1, "verified": False,
                 "evidence": []},
                {"phase": "soil_scan", "cost": 2, "verified": False,
                 "evidence": []}]),
            "cost negative": request(
                costs=[{"phase": "soil_scan", "cost": -1,
                        "verified": False, "evidence": []}]),
            "cost non-bool verified": request(
                costs=[{"phase": "soil_scan", "cost": 1, "verified": "yes",
                        "evidence": []}]),
            "duplicate citation": request(
                costs=[{"phase": "soil_scan", "cost": 1, "verified": True,
                        "evidence": ["e", "e"]}]),
            "lessons missing key": request(lessons={"selected": []}),
            "lessons bad overflow": request(
                lessons=lesson_report(overflow="yes")),
            "lessons entry without id": request(
                lessons=lesson_report(selected=[{"nope": 1}])),
            "regressions missing key": request(regressions={"red": []}),
            "regression non-bool red": request(regressions=regression_report(
                [{"test_id": "t", "red": "yes", "cause": None}], [])),
            "regression empty id": request(regressions=regression_report(
                [{"test_id": "", "red": False, "cause": None}], [])),
            "regression duplicate id": request(regressions=regression_report(
                [{"test_id": "t", "red": False, "cause": None},
                 {"test_id": "t", "red": True, "cause": "unknown"}], [])),
            "regression bad cause": request(regressions=regression_report(
                [{"test_id": "t", "red": True, "cause": 7}], [])),
        }
        for label, req in cases.items():
            with self.subTest(label):
                self.assertRejected(req)


class PurityTests(unittest.TestCase):
    def test_inputs_are_not_mutated_and_plans_are_deterministic(self):
        req = split_request(costs=[{"phase": "scan", "cost": 12,
                                    "verified": True,
                                    "evidence": ["bench/1"]}])
        snapshot = copy.deepcopy(req)
        first = plan(req)
        self.assertEqual(req, snapshot)
        second = plan(req)
        self.assertEqual(json.dumps(first, sort_keys=True),
                         json.dumps(second, sort_keys=True))
        self.assertEqual(json.loads(json.dumps(first)), first)


if __name__ == "__main__":
    unittest.main()