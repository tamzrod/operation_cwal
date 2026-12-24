"""Independent regression tests for the E06 ordinal validator."""
import unittest

import ordinal

PARENT = '7814473764a27cb67f33e7ff76b9d2b926f35eaa'
OTHER_PARENT = '68f1b149d2cdc1a7dc87dfbca99588fd4d6dc7f9'
ID_E05 = 'V3-ROAD-005-E05-ATTEMPT-1'
ID_E06 = 'V3-ROAD-005-E06-ATTEMPT-1'


def registration(identity=ID_E06, parent=PARENT):
    return '%s registered at %s' % (identity, parent)


def state(attempt='NONE', status='TASK_IN_PROGRESS', microtask='E06 x'):
    return (
        '# CWAL V3 State\n'
        'Version: 3\n'
        '## CURRENT\n'
        'Task: V3-P004-EVOLUTION\n'
        'Microtask: ' + microtask + '\n'
        'Attempt: ' + attempt + '\n'
        'Status: ' + status + '\n'
        'Next action: Execute E06 only.\n')


class LedgerBoundaryTests(unittest.TestCase):

    def test_state_only_followup_ledger_unchanged(self):
        previous = state(attempt=registration(), status='IN_PROGRESS')
        updated = state(attempt=registration(), status='TASK_IN_PROGRESS',
                        microtask='E06 y')
        verdict = ordinal.classify(previous, updated)
        self.assertTrue(verdict.allowed)
        self.assertEqual(verdict.code, ordinal.LEDGER_UNCHANGED)

    def test_registration_exact_id_and_parent(self):
        previous = state()
        updated = state(attempt=registration())
        verdict = ordinal.classify(previous, updated,
                                   expected_id=ID_E06,
                                   expected_parent=PARENT)
        self.assertTrue(verdict.allowed)
        self.assertEqual(verdict.code, ordinal.REGISTERED)

    def test_appended_wrong_parent_rejected(self):
        previous = state()
        updated = state(attempt=registration(parent=OTHER_PARENT))
        verdict = ordinal.classify(previous, updated,
                                   expected_id=ID_E06,
                                   expected_parent=PARENT)
        self.assertFalse(verdict.allowed)
        self.assertEqual(verdict.code, ordinal.WRONG_PARENT)

    def test_appended_unexpected_identity_rejected(self):
        previous = state()
        updated = state(attempt=registration(identity=ID_E05))
        verdict = ordinal.classify(previous, updated,
                                   expected_id=ID_E06,
                                   expected_parent=PARENT)
        self.assertFalse(verdict.allowed)
        self.assertEqual(verdict.code, ordinal.UNEXPECTED_IDENTITY)

    def test_duplicate_attempt_rejected(self):
        previous = state()
        updated = state(attempt=registration() + '; ' + registration())
        verdict = ordinal.classify(previous, updated)
        self.assertFalse(verdict.allowed)
        self.assertEqual(verdict.code, ordinal.DUPLICATE_ATTEMPT)


class MalformedOrdinalTests(unittest.TestCase):

    def _rejects(self, token, code):
        previous = state()
        updated = state(attempt='V3-ROAD-005-E06-ATTEMPT-%s registered at %s'
                        % (token, PARENT))
        with self.assertRaises(ordinal.OrdinalError) as caught:
            ordinal.classify(previous, updated)
        self.assertEqual(caught.exception.code, code)

    def test_zero_ordinal(self):
        self._rejects('0', ordinal.ZERO_ORDINAL)

    def test_negative_ordinal(self):
        self._rejects('-2', ordinal.NEGATIVE_ORDINAL)

    def test_nonnumeric_ordinal(self):
        self._rejects('x1', ordinal.NONNUMERIC_ORDINAL)

    def test_leading_zero_ordinal(self):
        self._rejects('01', ordinal.LEADING_ZERO_ORDINAL)

    def test_missing_ordinal(self):
        self._rejects('', ordinal.MISSING_ORDINAL)

    def test_invalid_identity_rejected(self):
        previous = state()
        updated = state(attempt='V3-ROAD--E06-ATTEMPT-1 registered at '
                        + PARENT)
        with self.assertRaises(ordinal.OrdinalError) as caught:
            ordinal.classify(previous, updated)
        self.assertEqual(caught.exception.code, ordinal.INVALID_IDENTITY)


class HistoricalMutationTests(unittest.TestCase):

    def test_replaced_entry_rejected(self):
        previous = state(attempt=registration(identity=ID_E05))
        updated = state(attempt=registration())
        verdict = ordinal.classify(previous, updated)
        self.assertFalse(verdict.allowed)
        self.assertEqual(verdict.code, ordinal.LEDGER_MUTATED)

    def test_removed_entry_rejected(self):
        previous = state(attempt=registration())
        updated = state()
        verdict = ordinal.classify(previous, updated)
        self.assertFalse(verdict.allowed)
        self.assertEqual(verdict.code, ordinal.LEDGER_MUTATED)

    def test_multiple_appends_rejected(self):
        previous = state()
        updated = state(attempt=registration(identity=ID_E05) + '; '
                        + registration())
        verdict = ordinal.classify(previous, updated)
        self.assertFalse(verdict.allowed)
        self.assertEqual(verdict.code, ordinal.LEDGER_MUTATED)


class MalformedLedgerFieldTests(unittest.TestCase):
    """E10: the full Attempt field must parse; nothing partial slips by."""

    def _rejects(self, attempt, code):
        previous = state()
        updated = state(attempt=attempt)
        with self.assertRaises(ordinal.OrdinalError) as caught:
            ordinal.classify(previous, updated,
                             expected_id=ID_E06, expected_parent=PARENT)
        self.assertEqual(caught.exception.code, code)

    # Negative controls.

    def test_parent_with_trailing_suffix_rejected(self):
        self._rejects(registration() + 'Z', ordinal.INVALID_PARENT)

    def test_parent_uppercase_rejected(self):
        self._rejects(registration(parent=PARENT.upper()),
                      ordinal.INVALID_PARENT)

    def test_short_parent_rejected(self):
        self._rejects(registration(parent=PARENT[:39]),
                      ordinal.INVALID_PARENT)

    def test_trailing_junk_after_registration_rejected(self):
        self._rejects(registration() + ' trailing',
                      ordinal.MALFORMED_ENTRY)

    def test_malformed_unit_not_silently_unchanged(self):
        # Previously an 'E-06' unit matched nothing and read as an empty
        # ledger, i.e. ledger-unchanged; now it must be rejected.
        self._rejects(registration().replace('E06', 'E-06'),
                      ordinal.MALFORMED_ENTRY)

    def test_partial_identity_token_rejected(self):
        self._rejects('ROAD-005-E06-ATTEMPT-1 registered at ' + PARENT,
                      ordinal.MALFORMED_ENTRY)

    def test_empty_piece_rejected(self):
        self._rejects(registration() + '; ', ordinal.MALFORMED_ENTRY)

    def test_none_with_junk_rejected(self):
        self._rejects('NONE ' + PARENT, ordinal.MALFORMED_ENTRY)

    # Positive controls.

    def test_exact_registration_still_accepted(self):
        previous = state()
        updated = state(attempt=registration())
        verdict = ordinal.classify(previous, updated,
                                   expected_id=ID_E06,
                                   expected_parent=PARENT)
        self.assertTrue(verdict.allowed)
        self.assertEqual(verdict.code, ordinal.REGISTERED)

    def test_multi_entry_field_parses(self):
        previous = state(attempt=registration(identity=ID_E05))
        updated = state(attempt=registration(identity=ID_E05) + '; '
                        + registration())
        verdict = ordinal.classify(previous, updated,
                                   expected_id=ID_E06,
                                   expected_parent=PARENT)
        self.assertTrue(verdict.allowed)
        self.assertEqual(verdict.code, ordinal.REGISTERED)

    def test_none_and_empty_stay_empty(self):
        self.assertEqual(ordinal.entries('NONE'), [])
        self.assertEqual(ordinal.entries(''), [])


class StructuralSectionTests(unittest.TestCase):

    def test_missing_current_rejected(self):
        with self.assertRaises(ordinal.OrdinalError) as caught:
            ordinal.classify('# CWAL V3 State\n', state())
        self.assertEqual(caught.exception.code, ordinal.MISSING_CURRENT)

    def test_ambiguous_current_rejected(self):
        doubled = state() + '\n## CURRENT\nAttempt: NONE\n'
        with self.assertRaises(ordinal.OrdinalError) as caught:
            ordinal.classify(state(), doubled)
        self.assertEqual(caught.exception.code, ordinal.AMBIGUOUS_CURRENT)

    def test_missing_attempt_rejected(self):
        broken = state().replace('Attempt: NONE\n', '')
        with self.assertRaises(ordinal.OrdinalError) as caught:
            ordinal.classify(state(), broken)
        self.assertEqual(caught.exception.code, ordinal.MISSING_FIELD)

    def test_ambiguous_attempt_rejected(self):
        broken = state() + 'Attempt: extra\n'
        with self.assertRaises(ordinal.OrdinalError) as caught:
            ordinal.classify(state(), broken)
        self.assertEqual(caught.exception.code, ordinal.AMBIGUOUS_FIELD)

    def test_diagnostics_are_bounded(self):
        error = ordinal.OrdinalError('code', 'x' * 10000)
        self.assertLessEqual(len(str(error)), ordinal.MAX_DIAGNOSTIC)
        long_identity = 'V3-ROAD-005-' + 'Z' * 5000 + '-ATTEMPT-1'
        previous = state()
        updated = state(attempt=registration(identity=long_identity))
        verdict = ordinal.classify(previous, updated,
                                   expected_id=ID_E06,
                                   expected_parent=PARENT)
        self.assertFalse(verdict.allowed)
        self.assertEqual(verdict.code, ordinal.UNEXPECTED_IDENTITY)
        self.assertLessEqual(len(verdict.detail), ordinal.MAX_DIAGNOSTIC)


if __name__ == '__main__':
    unittest.main()
