"""E16 acceptance tests over the offline handoff matrix.

Every expectation is owned by acceptance_handoff (derived here from the
roadmap, never read back from handoff's internals). The suite verifies
the full ordered-pair matrix, the four original E15 failures, targeted
rejections, the A B A session-reuse regression, positive controls,
bounded diagnostics and input immutability.
"""

import unittest

import acceptance_handoff as m
import handoff as h


class OrderedPairMatrixTests(unittest.TestCase):
    def test_all_ordered_pairs_match_expectations(self):
        mismatches = []
        for name, obs, req, expected_allowed, expected_code in m.ordered_pairs():
            allowed, code, detail = h.decide(obs, req)
            if allowed is not expected_allowed or code != expected_code:
                mismatches.append((name, allowed, code, detail))
        self.assertEqual(mismatches, [])

    def test_granted_pairs_are_exactly_the_roadmap_map(self):
        granted = {(obs.unit, req.unit)
                   for _, obs, req, expected_allowed, _ in m.ordered_pairs()
                   if expected_allowed}
        self.assertEqual(granted, m.ALLOWED_PAIRS)
        self.assertEqual(dict(h.SUCCESSORS), {a: b for a, b in m.ALLOWED_PAIRS})

    def test_backward_pairs_are_never_granted(self):
        for name, obs, req, expected_allowed, expected_code in m.backward_pairs():
            with self.subTest(name=name):
                allowed, code, _ = h.decide(obs, req)
                self.assertFalse(allowed)
                self.assertEqual(code, expected_code)


class OriginalFailuresTests(unittest.TestCase):
    def test_four_original_failures_rejected_and_control_passes(self):
        for name, obs, req, expected_allowed, expected_code in m.original_failures():
            with self.subTest(name=name):
                allowed, code, _ = h.decide(obs, req)
                self.assertIs(allowed, expected_allowed)
                self.assertEqual(code, expected_code)


class TargetedRejectionTests(unittest.TestCase):
    def test_targeted_cases_rejected_with_exact_codes(self):
        for name, obs, req, expected_allowed, expected_code in m.targeted_cases():
            with self.subTest(name=name):
                allowed, code, _ = h.decide(obs, req)
                self.assertIs(allowed, expected_allowed)
                self.assertEqual(code, expected_code)

    def test_invalid_types_do_not_raise(self):
        for name, obs, req, _, _ in m.targeted_cases():
            if 'none' in name or 'int' in name or 'list' in name:
                with self.subTest(name=name):
                    allowed, code, _ = h.decide(obs, req)
                    self.assertFalse(allowed)
                    self.assertEqual(code, h.INVALID_IDENTITY)


class SessionReuseTests(unittest.TestCase):
    def test_session_reuse_a_b_a(self):
        self.assertEqual(m.session_reuse_aba(), m.EXPECTED_ABA)

    def test_distinct_invocations_each_allowed_once(self):
        verdicts = h.decide_chain(['E10', 'E11', 'E12'], ['A', 'B', 'C'])
        self.assertEqual(verdicts, [('E11', True, h.OK), ('E12', True, h.OK)])


class PurityAndBoundsTests(unittest.TestCase):
    def test_diagnostics_bounded_and_inputs_unchanged(self):
        for name, obs, req, _, _ in m.all_cases():
            with self.subTest(name=name):
                snapshot = (h.Observation(**obs.__dict__),
                            h.HandoffRequest(**req.__dict__))
                first = h.decide(obs, req)
                second = h.decide(obs, req)
                self.assertEqual(first, second)  # pure and replayable
                self.assertLessEqual(len(first[2]), h.MAX_DIAGNOSTIC)
                self.assertEqual(obs, snapshot[0])
                self.assertEqual(req, snapshot[1])
                self.assertEqual(obs.pending, ())
                self.assertEqual(obs.observed_invocations, snapshot[0].observed_invocations)


if __name__ == '__main__':
    unittest.main()
