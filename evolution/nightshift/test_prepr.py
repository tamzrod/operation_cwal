"""Independent regression tests for the E20 integrated pre-PR matrix.

Exercises prepr.run_matrix() only: the eight original audit negatives
must never be falsely approved, every negative has a matched allowed
control, drafts and refs are preserved, and the matrix is
deterministic and free of audit-suite imports. Synthetic observations
and disposable local Git fixtures only; no network.
"""
import sys
import unittest

import prepr


class MatrixTests(unittest.TestCase):

    @classmethod
    def setUpClass(cls):
        cls.report = prepr.run_matrix()

    def test_matrix_overall_ok(self):
        self.assertTrue(self.report['ok'], self.report)

    def test_eight_audit_negatives_never_falsely_approved(self):
        negatives = self.report['negatives']
        self.assertEqual(len(negatives), 8)
        for case in negatives:
            with self.subTest(case=case['name']):
                self.assertFalse(case['allowed'], case)
                self.assertEqual(case['kind'], 'negative')

    def test_every_negative_has_a_matched_allowed_control(self):
        mapping = self.report['negative_controls']
        self.assertEqual(len(mapping), 8)
        allowed = {case['name']: case['allowed']
                   for case in self.report['controls']}
        self.assertEqual(set(allowed), set(mapping.values()))
        for negative, control in mapping.items():
            with self.subTest(negative=negative):
                self.assertTrue(allowed[control], control)

    def test_controls_counts_and_kinds(self):
        self.assertEqual(self.report['counts'],
                         {'negatives': 8, 'controls': 8,
                          'preservation': 1})
        for case in self.report['controls']:
            self.assertEqual(case['kind'], 'control')
            self.assertTrue(case['allowed'], case)

    def test_drafts_refs_and_state_preserved(self):
        case = self.report['preservation']
        self.assertEqual(case['kind'], 'preservation')
        self.assertTrue(case['allowed'], case)
        self.assertEqual(case['code'], 'preserved')

    def test_matrix_is_deterministic(self):
        again = prepr.run_matrix()
        self.assertEqual(again['ok'], self.report['ok'])
        self.assertEqual(again['counts'], self.report['counts'])
        self.assertEqual([c['name'] for c in again['negatives']],
                         [c['name'] for c in self.report['negatives']])
        self.assertEqual([c['allowed'] for c in again['negatives']],
                         [False] * 8)
        self.assertTrue(all(c['allowed'] for c in again['controls']))
        self.assertTrue(again['preservation']['allowed'])

    def test_no_audit_suite_imported_as_implementation(self):
        source = prepr.__file__.replace('.pyc', '.py')
        with open(source, 'r', encoding='utf-8') as handle:
            text = handle.read()
        for line in text.splitlines():
            stripped = line.strip()
            if stripped.startswith('import ') or stripped.startswith('from '):
                self.assertNotIn('audit', stripped, line)
        self.assertFalse(hasattr(prepr, 'audit'))
        self.assertNotIn('audit_cases', sys.modules)


if __name__ == '__main__':
    unittest.main()
