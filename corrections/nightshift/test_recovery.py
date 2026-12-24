"""Synthetic tests for the C03 offline recovery decisions.

No network, no Git, no live systems. Each rule is covered by a real
failure case plus a matched passing control, and every verdict must
preserve the attempt identity and counters unchanged.
"""

import copy
import unittest

from recovery import (CLEAN_EFFECT, MAX_RETRIES, PUBLICATION_COST,
                      RecoveryError, TRUSTED_REMOTE, decide, plan, reserve)

ATTEMPT = "V3-ROAD-004-C03-ATTEMPT-1"
UPSTREAM = "7" * 40


def make_observation(**over):
    """One clean registered attempt: published registration plus one draft."""
    observation = {
        "attempt": ATTEMPT,
        "retries": 0,
        "effect": CLEAN_EFFECT,
        "receipts_verified": True,
        "byte_match": True,
        "registration": {"attempt": ATTEMPT, "upstream": UPSTREAM,
                         "published": True},
        "upstream": UPSTREAM,
        "remote": TRUSTED_REMOTE,
        "exclusive_writer": True,
        "settled_idle": True,
        "queued_inputs": 0,
        "summary_ok": True,
        "drafts": ["recovery.py"],
    }
    observation.update(over)
    return observation


def phase(name, cost, durable):
    return {"name": name, "cost": cost, "durable": durable}


class TestReserve(unittest.TestCase):
    def test_reserve_returns_remaining(self):
        self.assertEqual(reserve(100, PUBLICATION_COST), 100 - PUBLICATION_COST)

    def test_reserve_refuses_over_budget(self):
        with self.assertRaises(RecoveryError):
            reserve(PUBLICATION_COST - 1, PUBLICATION_COST)

    def test_reserve_rejects_malformed(self):
        for budget, cost in ((-1, 0), (True, 0), (10, -1), (10, 1.5)):
            with self.assertRaises(RecoveryError):
                reserve(budget, cost)


class TestPlan(unittest.TestCase):
    def test_plan_reserves_publication_first(self):
        slices = plan([phase("a", 0, True)], 2 * PUBLICATION_COST)
        self.assertEqual(slices, [["a"]])
        with self.assertRaises(RecoveryError):
            plan([phase("a", 0, True)], PUBLICATION_COST - 1)

    def test_plan_splits_only_at_durable_boundary(self):
        phases = [phase("a", 40, True), phase("b", 40, True),
                  phase("c", 40, False), phase("d", 40, True)]
        budget = PUBLICATION_COST + 80
        self.assertEqual(plan(phases, budget), [["a", "b"], ["c", "d"]])

    def test_plan_refuses_non_durable_split(self):
        phases = [phase("a", 40, False), phase("b", 40, True),
                  phase("c", 40, True)]
        with self.assertRaises(RecoveryError):
            plan(phases, PUBLICATION_COST + 40)

    def test_plan_refuses_oversized_phase(self):
        with self.assertRaises(RecoveryError):
            plan([phase("a", PUBLICATION_COST + 1, True)], PUBLICATION_COST)

    def test_plan_rejects_malformed(self):
        for phases in ([], "a", [{}], [phase("a", -1, True)],
                       [phase("a", True, True)]):
            with self.assertRaises(RecoveryError):
                plan(phases, 4 * PUBLICATION_COST)


class TestClean(unittest.TestCase):
    def test_clean_proceeds_with_one_draft(self):
        result = decide(make_observation(), 4 * PUBLICATION_COST)
        self.assertEqual(result["decision"], "proceed")
        self.assertEqual(result["reasons"], [])

    def test_decision_never_claims_publication(self):
        result = decide(make_observation(), 4 * PUBLICATION_COST)
        self.assertEqual(set(result), {"decision", "reasons", "attempt",
                                       "retries"})
        self.assertIn(result["decision"], ("proceed", "review"))

    def test_decide_is_pure(self):
        observation = make_observation()
        before = copy.deepcopy(observation)
        decide(observation, 4 * PUBLICATION_COST)
        self.assertEqual(observation, before)


class TestInterrupted(unittest.TestCase):
    def test_unconfirmed_write_effect(self):
        result = decide(make_observation(effect="write-unconfirmed"),
                        4 * PUBLICATION_COST)
        self.assertEqual(result["decision"], "review")
        self.assertIn("unconfirmed write effect", result["reasons"])

    def test_conflicting_and_unknown_effects(self):
        for effect in ("conflict", "weird (annotated)"):
            result = decide(make_observation(effect=effect),
                            4 * PUBLICATION_COST)
            self.assertEqual(result["decision"], "review")
            self.assertTrue(result["reasons"])

    def test_stale_evidence_effect(self):
        result = decide(make_observation(effect="stale-evidence"),
                        4 * PUBLICATION_COST)
        self.assertIn("stale evidence effect", result["reasons"])

    def test_failed_summary_masked_by_idle_success(self):
        result = decide(make_observation(summary_ok=False),
                        4 * PUBLICATION_COST)
        self.assertEqual(result["decision"], "review")
        self.assertIn("failed summary masked by idle success",
                      result["reasons"])

    def test_failed_summary_without_idle_control(self):
        result = decide(make_observation(summary_ok=False,
                                         settled_idle=False),
                        4 * PUBLICATION_COST)
        self.assertIn("summary failed", result["reasons"])
        self.assertNotIn("failed summary masked by idle success",
                         result["reasons"])

    def test_retry_limit(self):
        result = decide(make_observation(retries=MAX_RETRIES),
                        4 * PUBLICATION_COST)
        self.assertEqual(result["decision"], "review")
        self.assertIn("retry limit of %d reached" % MAX_RETRIES,
                      result["reasons"])

    def test_retry_below_limit_control(self):
        result = decide(make_observation(retries=MAX_RETRIES - 1),
                        4 * PUBLICATION_COST)
        self.assertEqual(result["decision"], "proceed")

    def test_queued_inputs(self):
        result = decide(make_observation(queued_inputs=1),
                        4 * PUBLICATION_COST)
        self.assertIn("queued inputs are present", result["reasons"])

    def test_budget_exhausted_before_phase(self):
        result = decide(make_observation(), PUBLICATION_COST - 1)
        self.assertEqual(result["decision"], "review")
        self.assertIn("publication budget exhausted before the phase",
                      result["reasons"])


class TestNegativeGates(unittest.TestCase):
    def test_each_required_gate_refuses(self):
        broken = {
            "receipts_verified": "receipts are not verified",
            "byte_match": "evidence bytes do not match",
            "exclusive_writer": "no exclusive writer",
            "settled_idle": "worker is not settled idle",
        }
        for field, reason in broken.items():
            with self.subTest(field=field):
                result = decide(make_observation(**{field: False}),
                                4 * PUBLICATION_COST)
                self.assertEqual(result["decision"], "review")
                self.assertIn(reason, result["reasons"])

    def test_registration_and_remote_must_be_exact(self):
        cases = (
            ({"registration": {"attempt": "other", "upstream": UPSTREAM,
                               "published": True}},
             "registration is not exact"),
            ({"registration": {"attempt": ATTEMPT, "upstream": "f" * 40,
                               "published": True}},
             "registration is not exact"),
            ({"remote": "https://example.invalid/other.git"},
             "remote is not the trusted one"),
        )
        for over, reason in cases:
            with self.subTest(over=over):
                result = decide(make_observation(**over),
                                4 * PUBLICATION_COST)
                self.assertEqual(result["decision"], "review")
                self.assertIn(reason, result["reasons"])

    def test_unpublished_registration_with_draft(self):
        registration = {"attempt": ATTEMPT, "upstream": UPSTREAM,
                        "published": False}
        result = decide(make_observation(registration=registration),
                        4 * PUBLICATION_COST)
        self.assertEqual(result["decision"], "review")
        self.assertIn("drafts exist before the registration is published",
                      result["reasons"])

    def test_unpublished_registration_without_draft(self):
        registration = {"attempt": ATTEMPT, "upstream": UPSTREAM,
                        "published": False}
        result = decide(make_observation(registration=registration, drafts=[]),
                        4 * PUBLICATION_COST)
        self.assertIn("registration is not published", result["reasons"])

    def test_multiple_drafts_conflict(self):
        result = decide(make_observation(drafts=["a.py", "b.py"]),
                        4 * PUBLICATION_COST)
        self.assertIn("multiple drafts conflict", result["reasons"])

    def test_published_without_draft_or_completion_evidence(self):
        result = decide(make_observation(drafts=[], byte_match=False),
                        4 * PUBLICATION_COST)
        self.assertIn("registered attempt has no draft and no completion "
                      "evidence", result["reasons"])

    def test_published_without_draft_with_completion_evidence_control(self):
        result = decide(make_observation(drafts=[]), 4 * PUBLICATION_COST)
        self.assertEqual(result["decision"], "proceed")

    def test_malformed_observation(self):
        for over in ({"attempt": 1}, {"retries": -1}, {"queued_inputs": True},
                     {"byte_match": "yes"}, {"registration": None},
                     {"drafts": "a.py"}, {"drafts": [1]}):
            with self.subTest(over=over):
                with self.assertRaises(RecoveryError):
                    decide(make_observation(**over), 4 * PUBLICATION_COST)


class TestPreservedIdentity(unittest.TestCase):
    def test_attempt_and_counters_echoed(self):
        cases = (
            make_observation(),
            make_observation(effect="write-unconfirmed", retries=2),
            make_observation(retries=MAX_RETRIES),
        )
        for observation in cases:
            with self.subTest(effect=observation["effect"],
                              retries=observation["retries"]):
                result = decide(observation, 4 * PUBLICATION_COST)
                self.assertEqual(result["attempt"], observation["attempt"])
                self.assertEqual(result["retries"], observation["retries"])

    def test_counters_survive_budget_refusal(self):
        result = decide(make_observation(retries=2), PUBLICATION_COST - 1)
        self.assertEqual(result["retries"], 2)
        self.assertEqual(result["attempt"], ATTEMPT)


if __name__ == "__main__":
    unittest.main()
