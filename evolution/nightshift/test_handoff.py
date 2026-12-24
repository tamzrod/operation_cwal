"""Independent regression tests for the E14 handoff decision.

Pure offline verdicts on synthetic authenticated observations; no
Git, no shell, no network and no host interaction. Negative controls
differ from the clean positive in exactly one aspect each. The
E10-E12 three-units-in-one-session regression is replayed through
handoff.decide_chain.
"""
import unittest

import boundary
import handoff

UNIT = 'E13'
SUCCESSOR = 'E14'
PARENT = 'a' * 40
TIP = 'b' * 40
FRESH = 'inv-2'
OLD = 'inv-1'
TOKEN = 'tok-2'
OLD_TOKEN = 'tok-1'


def observation(**over):
    """One clean authenticated observation; defaults reject nothing."""
    base = dict(unit=UNIT, hold_verified=True, parent=PARENT,
                local_tip=TIP, remote_tip=TIP, tests_ok=True,
                settled_idle=True, pending=(),
                observed_invocations=(OLD,), used_tokens=(OLD_TOKEN,),
                checkpoint=13)
    base.update(over)
    return handoff.Observation(**base)


def request(**over):
    """One fresh state-only re-arm request for the successor unit."""
    base = dict(invocation=FRESH, unit=SUCCESSOR, checkpoint=14,
                parent=PARENT, state_only=True, token=TOKEN)
    base.update(over)
    return handoff.HandoffRequest(**base)


def state(attempt, execution, checkpoint, next_action, microtask=UNIT):
    """Synthetic V3-P004 state text matching the real layout."""
    return ('# CWAL V3 evolution state\n'
            'Version: 3\n'
            'Package ID: V3-P004\n'
            'Branch: v3-evolution-01\n'
            'Status: TASK_IN_PROGRESS\n'
            'Execution: ' + execution + '\n'
            'Checkpoint: ' + checkpoint + '\n'
            '\n'
            '## CURRENT\n'
            'Microtask: ' + microtask + ' Independent handoff regression\n'
            'Attempt: ' + attempt + '\n'
            'Next action: ' + next_action + '\n')


def registered():
    return state('V3-ROAD-005-E13-ATTEMPT-1 registered at ' + PARENT,
                 'ARMED_AUTONOMOUS', '13', 'Execute E13 only.')


def finished():
    return state('V3-ROAD-005-E13-ATTEMPT-1 registered at ' + PARENT
                 + ' completed', 'HOLD', '14', 'STOP for independent review.')


class HandoffDecisionTests(unittest.TestCase):

    def test_clean_handoff_allowed(self):
        verdict = handoff.decide(observation(), request())
        self.assertTrue(verdict[0], verdict)
        self.assertEqual(verdict[1], handoff.OK)

    def test_unverified_hold_rejected(self):
        verdict = handoff.decide(observation(hold_verified=False),
                                 request())
        self.assertFalse(verdict[0])
        self.assertEqual(verdict[1], handoff.UNVERIFIED_HOLD)

    def test_publication_mismatch_rejected(self):
        drifted = handoff.decide(observation(remote_tip='c' * 40),
                                 request())
        self.assertFalse(drifted[0])
        self.assertEqual(drifted[1], handoff.PUBLICATION_MISMATCH)
        stale_parent = handoff.decide(observation(parent='a' * 39),
                                      request())
        self.assertEqual(stale_parent[1], handoff.PUBLICATION_MISMATCH)

    def test_tests_incomplete_rejected(self):
        verdict = handoff.decide(observation(tests_ok=False), request())
        self.assertFalse(verdict[0])
        self.assertEqual(verdict[1], handoff.TESTS_INCOMPLETE)

    def test_not_settled_rejected(self):
        busy = handoff.decide(observation(settled_idle=False), request())
        self.assertEqual(busy[1], handoff.NOT_SETTLED)
        pending = handoff.decide(
            observation(pending=('tool-call', 'writer-lock')), request())
        self.assertEqual(pending[1], handoff.NOT_SETTLED)
        self.assertIn('writer-lock', pending[2])

    def test_session_reuse_rejected(self):
        verdict = handoff.decide(observation(),
                                 request(invocation=OLD))
        self.assertFalse(verdict[0])
        self.assertEqual(verdict[1], handoff.SESSION_REUSE)

    def test_replay_rejected(self):
        verdict = handoff.decide(observation(), request(token=OLD_TOKEN))
        self.assertFalse(verdict[0])
        self.assertEqual(verdict[1], handoff.REPLAY)

    def test_stale_evidence_rejected(self):
        verdict = handoff.decide(observation(),
                                 request(parent='c' * 40))
        self.assertFalse(verdict[0])
        self.assertEqual(verdict[1], handoff.STALE_EVIDENCE)

    def test_foreign_evidence_rejected(self):
        foreign = handoff.decide(observation(package='V3-P002'), request())
        self.assertEqual(foreign[1], handoff.FOREIGN_EVIDENCE)
        other_branch = handoff.decide(
            observation(branch='v3-release-preparation'), request())
        self.assertEqual(other_branch[1], handoff.FOREIGN_EVIDENCE)

    def test_wrong_unit_rejected(self):
        verdict = handoff.decide(observation(),
                                 request(unit=UNIT))
        self.assertFalse(verdict[0])
        self.assertEqual(verdict[1], handoff.WRONG_UNIT)

    def test_wrong_counter_rejected(self):
        skipped = handoff.decide(observation(), request(checkpoint=15))
        self.assertEqual(skipped[1], handoff.WRONG_COUNTER)
        same = handoff.decide(observation(), request(checkpoint=13))
        self.assertEqual(same[1], handoff.WRONG_COUNTER)

    def test_direct_continuation_rejected(self):
        verdict = handoff.decide(observation(),
                                 request(state_only=False))
        self.assertFalse(verdict[0])
        self.assertEqual(verdict[1], handoff.DIRECT_CONTINUATION)

    def test_terminal_e14_rearm_rejected(self):
        terminal = handoff.decide(observation(unit='E14'), request())
        self.assertFalse(terminal[0])
        self.assertEqual(terminal[1], handoff.TERMINAL_REARM)
        flagged = handoff.decide(observation(terminal=True), request())
        self.assertEqual(flagged[1], handoff.TERMINAL_REARM)

    def test_diagnostics_bounded(self):
        for over in ({'pending': ('x' * 400,)},):
            verdict = handoff.decide(observation(**over), request())
            self.assertLessEqual(len(verdict[2]), boundary.MAX_DIAGNOSTIC)


class ObserveIntegrationTests(unittest.TestCase):
    """observe() folds the real E13 boundary verdict into the fact."""

    def test_verified_completion_observed(self):
        obs = handoff.observe(registered(), finished(), UNIT, PARENT,
                              local_tip=TIP, remote_tip=TIP, tests_ok=True,
                              settled_idle=True, checkpoint=14)
        self.assertTrue(obs.hold_verified)
        verdict = handoff.decide(obs, request(checkpoint=15))
        self.assertTrue(verdict[0], verdict)

    def test_unverified_completion_observed(self):
        unsafe = finished().replace('Execution: HOLD',
                                    'Execution: ARMED_AUTONOMOUS')
        obs = handoff.observe(registered(), unsafe, UNIT, PARENT)
        self.assertFalse(obs.hold_verified)
        verdict = handoff.decide(obs, request())
        self.assertEqual(verdict[1], handoff.UNVERIFIED_HOLD)

    def test_unknown_fact_rejected(self):
        with self.assertRaises(TypeError):
            handoff.observe(registered(), finished(), UNIT, PARENT,
                            bogus=True)


class ThreeUnitsOneSessionTests(unittest.TestCase):
    """E10-E12 regression: one session must not execute three units."""

    def test_single_session_rejected(self):
        verdicts = handoff.decide_chain(['E10', 'E11', 'E12'],
                                        ['S1', 'S1', 'S1'])
        self.assertEqual(len(verdicts), 2)
        self.assertEqual([v[1] for v in verdicts], [False, False])
        self.assertEqual({v[2] for v in verdicts}, {handoff.SESSION_REUSE})

    def test_distinct_invocations_allowed(self):
        verdicts = handoff.decide_chain(['E10', 'E11', 'E12'],
                                        ['S1', 'S2', 'S3'])
        self.assertEqual(len(verdicts), 2)
        self.assertTrue(all(v[1] for v in verdicts), verdicts)
        self.assertEqual([v[2] for v in verdicts], [handoff.OK, handoff.OK])

    def test_partial_reuse_rejected_from_reuse_point(self):
        verdicts = handoff.decide_chain(['E10', 'E11', 'E12'],
                                        ['S1', 'S2', 'S2'])
        self.assertEqual([v[1] for v in verdicts], [True, False])
        self.assertEqual(verdicts[1][2], handoff.SESSION_REUSE)

    def test_chain_shape_validated(self):
        with self.assertRaises(ValueError):
            handoff.decide_chain(['E10', 'E11'], ['S1'])


class SuccessorAndIdentityTests(unittest.TestCase):
    """E15: exact successor pairs and identity shape validation."""

    def test_roadmap_pairs_allowed(self):
        for prev, nxt, cp in (('E10', 'E11', 10), ('E11', 'E12', 11),
                              ('E13', 'E14', 13), ('E15', 'E16', 15)):
            verdict = handoff.decide(
                observation(unit=prev, checkpoint=cp),
                request(unit=nxt, checkpoint=cp + 1))
            self.assertTrue(verdict[0], (prev, nxt, verdict))
            self.assertEqual(verdict[1], handoff.OK)

    def test_other_pairs_rejected(self):
        for prev, nxt in (('E10', 'E12'), ('E11', 'E13'), ('E13', 'E15'),
                          ('E13', 'E13'), ('E15', 'E14'), ('E99', 'E14')):
            verdict = handoff.decide(
                observation(unit=prev, checkpoint=13),
                request(unit=nxt, checkpoint=14))
            self.assertFalse(verdict[0], (prev, nxt, verdict))
            self.assertEqual(verdict[1], handoff.WRONG_UNIT)

    def test_terminal_e12_e16_rejected(self):
        for unit in ('E12', 'E16'):
            verdict = handoff.decide(
                observation(unit=unit, checkpoint=13),
                request(unit='E13', checkpoint=14))
            self.assertFalse(verdict[0], unit)
            self.assertEqual(verdict[1], handoff.TERMINAL_REARM)

    def test_invalid_identities_rejected(self):
        for bad in ('', '   ', ' E14', 'E14 ', None, 42):
            verdict = handoff.decide(observation(), request(unit=bad))
            self.assertFalse(verdict[0], bad)
            self.assertEqual(verdict[1], handoff.INVALID_IDENTITY)
            verdict = handoff.decide(observation(),
                                     request(invocation=bad))
            self.assertEqual(verdict[1], handoff.INVALID_IDENTITY)
            verdict = handoff.decide(observation(), request(token=bad))
            self.assertEqual(verdict[1], handoff.INVALID_IDENTITY)
            verdict = handoff.decide(observation(unit=bad), request())
            self.assertEqual(verdict[1], handoff.INVALID_IDENTITY)

    def test_invalid_history_identities_rejected(self):
        for bad in ('', ' x', None, 7):
            verdict = handoff.decide(
                observation(observed_invocations=('prev', bad)), request())
            self.assertFalse(verdict[0], bad)
            self.assertEqual(verdict[1], handoff.INVALID_IDENTITY)
            verdict = handoff.decide(
                observation(used_tokens=('first', bad)), request())
            self.assertEqual(verdict[1], handoff.INVALID_IDENTITY)

    def test_padded_used_identity_is_invalid_not_replay(self):
        verdict = handoff.decide(observation(), request(token=' tok-1'))
        self.assertFalse(verdict[0])
        self.assertEqual(verdict[1], handoff.INVALID_IDENTITY)


class E17TypeValidationTests(unittest.TestCase):
    """E17: derived HOLD/checkpoint and exact fact types."""

    def test_observe_cannot_override_hold_verified(self):
        with self.assertRaises(TypeError):
            handoff.observe(registered(), finished(), UNIT, PARENT,
                            hold_verified=True)
        unsafe = finished().replace('Execution: HOLD',
                                    'Execution: ARMED_AUTONOMOUS')
        with self.assertRaises(TypeError):
            handoff.observe(registered(), unsafe, UNIT, PARENT,
                            hold_verified=True)

    def test_observe_derives_checkpoint_from_finished_state(self):
        obs = handoff.observe(registered(), finished(), UNIT, PARENT,
                              local_tip=TIP, remote_tip=TIP, tests_ok=True,
                              settled_idle=True)
        self.assertEqual(obs.checkpoint, 14)
        verdict = handoff.decide(obs, request(checkpoint=15))
        self.assertTrue(verdict[0], verdict)

    def test_observe_rejects_conflicting_checkpoint(self):
        with self.assertRaises(TypeError):
            handoff.observe(registered(), finished(), UNIT, PARENT,
                            checkpoint=99)
        with self.assertRaises(TypeError):
            handoff.observe(registered(), finished(), UNIT, PARENT,
                            checkpoint='14')

    def test_non_bool_authorization_flags_rejected(self):
        for bad in ('true', 1, None):
            verdict = handoff.decide(observation(hold_verified=bad),
                                     request())
            self.assertFalse(verdict[0], bad)
            self.assertEqual(verdict[1], handoff.MALFORMED_FACT)
        self.assertEqual(
            handoff.decide(observation(tests_ok='false'),
                           request())[1], handoff.MALFORMED_FACT)
        self.assertEqual(
            handoff.decide(observation(settled_idle=None),
                           request())[1], handoff.MALFORMED_FACT)
        self.assertEqual(
            handoff.decide(observation(), request(state_only='false'))[1],
            handoff.MALFORMED_FACT)

    def test_nonnegative_integer_counters_required(self):
        for bad in (-1, '14', 14.0, True, None):
            verdict = handoff.decide(observation(checkpoint=bad), request())
            self.assertFalse(verdict[0], bad)
            self.assertEqual(verdict[1], handoff.MALFORMED_FACT)
            verdict = handoff.decide(observation(), request(checkpoint=bad))
            self.assertFalse(verdict[0], bad)
            self.assertEqual(verdict[1], handoff.MALFORMED_FACT)

    def test_broken_history_containers_rejected_without_raising(self):
        for bad in (None, 'inv-1', 7, {'a': 1}):
            verdict = handoff.decide(
                observation(observed_invocations=bad), request())
            self.assertFalse(verdict[0], bad)
            self.assertEqual(verdict[1], handoff.MALFORMED_FACT)
            verdict = handoff.decide(
                observation(used_tokens=bad), request())
            self.assertFalse(verdict[0], bad)
            self.assertEqual(verdict[1], handoff.MALFORMED_FACT)
        pending = handoff.decide(observation(pending=None), request())
        self.assertFalse(pending[0])
        self.assertEqual(pending[1], handoff.MALFORMED_FACT)

    def test_non_string_identifiers_and_hashes_rejected(self):
        for bad in (None, 42, ['a']):
            verdict = handoff.decide(observation(parent=bad), request())
            self.assertFalse(verdict[0], bad)
            self.assertEqual(verdict[1], handoff.MALFORMED_FACT)
            verdict = handoff.decide(observation(local_tip=bad), request())
            self.assertFalse(verdict[0], bad)
            self.assertEqual(verdict[1], handoff.MALFORMED_FACT)
        self.assertEqual(
            handoff.decide(observation(package=None), request())[1],
            handoff.MALFORMED_FACT)
        self.assertEqual(
            handoff.decide(observation(pending=(1,)), request())[1],
            handoff.MALFORMED_FACT)

    def test_clean_controls_still_allowed(self):
        verdict = handoff.decide(observation(), request())
        self.assertTrue(verdict[0], verdict)
        self.assertEqual(verdict[1], handoff.OK)


if __name__ == '__main__':
    unittest.main()
