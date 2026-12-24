"""Evolution-only acceptance. Use baseline.recovery for the red control."""
import unittest
import budget as recovery

def phase(name, cost, durable=True):
    return dict(name=name, cost=cost, durable=durable)

class EvolutionBudget(unittest.TestCase):
    def test_oversized_after_durable_split(self):
        phases = [phase("small", 1), phase("oversized", 37)]
        with self.assertRaises(recovery.RecoveryError):
            recovery.plan(phases, recovery.PUBLICATION_COST + 36)

    def test_exact_fit_after_split(self):
        phases = [phase("small", 1), phase("fits", 36)]
        self.assertEqual(recovery.plan(phases, recovery.PUBLICATION_COST + 36),
                         [["small"], ["fits"]])

    def test_no_split_at_volatile_boundary(self):
        with self.assertRaises(recovery.RecoveryError):
            recovery.plan([phase("volatile", 1, False), phase("next", 36)],
                          recovery.PUBLICATION_COST + 36)

    def test_each_slice_preserves_reserve_and_order(self):
        for first in (1, 14, 36):
            for second in (1, 35, 36, 37, 72):
                with self.subTest(first=first, second=second):
                    items = [phase("a", first), phase("b", second)]
                    budget = recovery.PUBLICATION_COST + 36
                    if second > 36:
                        with self.assertRaises(recovery.RecoveryError):
                            recovery.plan(items, budget)
                        continue
                    result = recovery.plan(items, budget)
                    costs = {p["name"]: p["cost"] for p in items}
                    self.assertEqual([n for part in result for n in part], ["a", "b"])
                    for part in result:
                        self.assertLessEqual(sum(costs[n] for n in part) +
                                             recovery.PUBLICATION_COST, budget)

if __name__ == "__main__":
    unittest.main()
