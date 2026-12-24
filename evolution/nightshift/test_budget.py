"""Independent regression tests for the E01 budget planner replacement."""
import unittest

import budget


def phase(name, cost, durable=True):
    return dict(name=name, cost=cost, durable=durable)


class BudgetRegression(unittest.TestCase):
    def test_oversized_second_phase_after_durable_split(self):
        # C03 bug: the planner split at the durable boundary and then opened
        # a second slice the oversized phase could never fit into.
        phases = [phase("small", 1), phase("oversized", 37)]
        with self.assertRaises(budget.RecoveryError):
            budget.plan(phases, budget.PUBLICATION_COST + 36)

    def test_oversized_phase_alone_is_refused(self):
        with self.assertRaises(budget.RecoveryError):
            budget.plan([phase("huge", 65)], budget.PUBLICATION_COST + 36)

    def test_exact_fit_after_split(self):
        phases = [phase("small", 1), phase("fits", 36)]
        self.assertEqual(budget.plan(phases, budget.PUBLICATION_COST + 36),
                         [["small"], ["fits"]])

    def test_no_split_at_volatile_boundary(self):
        with self.assertRaises(budget.RecoveryError):
            budget.plan([phase("volatile", 1, False), phase("next", 36)],
                        budget.PUBLICATION_COST + 36)

    def test_slices_fit_order_and_partition(self):
        # Property check: every returned slice fits after reserving the
        # publication cost, order is preserved and no phase is lost or added.
        names = ["p%d" % i for i in range(6)]
        for first in (0, 1, 14, 36):
            for rest in (0, 1, 35, 36):
                with self.subTest(first=first, rest=rest):
                    items = [phase(names[0], first)]
                    items += [phase(names[i], rest) for i in range(1, 6)]
                    cap = budget.PUBLICATION_COST + 36
                    result = budget.plan(items, cap)
                    costs = {p["name"]: p["cost"] for p in items}
                    flat = [n for part in result for n in part]
                    self.assertEqual(flat, names)
                    self.assertEqual(len(flat), len(set(flat)))
                    for part in result:
                        self.assertLessEqual(
                            sum(costs[n] for n in part)
                            + budget.PUBLICATION_COST, cap)

    def test_invalid_or_negative_costs_are_rejected(self):
        bad_phases = [
            [],
            "not-a-list",
            [phase("ok", 1), phase("negative", -1)],
            [phase("bool-cost", True)],
            [phase("float-cost", 1.5)],
            [{"name": "no-cost", "durable": True}],
            [{"cost": 1, "durable": True}],
            [{"name": "x", "durable": True}],
        ]
        for phases in bad_phases:
            with self.subTest(phases=phases):
                with self.assertRaises(budget.RecoveryError):
                    budget.plan(phases, budget.PUBLICATION_COST + 36)

    def test_invalid_budgets_are_rejected(self):
        for bad in (-1, 63, True, 64.5):
            with self.subTest(budget=bad):
                with self.assertRaises(budget.RecoveryError):
                    budget.plan([phase("a", 1)], bad)

    def test_inputs_are_not_mutated(self):
        items = [phase("a", 1), phase("b", 36)]
        snapshot = [dict(p) for p in items]
        budget.plan(items, budget.PUBLICATION_COST + 36)
        self.assertEqual(items, snapshot)


if __name__ == "__main__":
    unittest.main()
