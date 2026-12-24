"""E21 isolation tests for the product candidate exporter.

Offline only: disposable fixtures, no network, no real branches or
PRs. The exported suite is exercised in isolation from a fresh
directory; the exporter never runs its own tests recursively.
"""
import subprocess
import sys
import tempfile
import unittest
from pathlib import Path
from unittest.mock import patch

import candidate


class ExportTreeTests(unittest.TestCase):
    """Allowlist, layout, exclusions and report correctness."""

    def setUp(self):
        tmp = tempfile.TemporaryDirectory(prefix='e21-export-')
        self.addCleanup(tmp.cleanup)
        self.base = Path(tmp.name)
        self.dest = self.base / 'product'

    def export(self):
        return candidate.export_candidate(self.dest)

    def test_export_creates_exact_tree_and_report(self):
        report = self.export()
        expected = sorted(list(candidate.MODULES) + list(candidate.TESTS)
                          + list(candidate.BASELINE)
                          + list(candidate.FIXTURES))
        self.assertEqual(report['paths'], expected)
        actual = sorted(str(p.relative_to(self.dest))
                        for p in self.dest.rglob('*') if p.is_file())
        self.assertEqual(actual, expected)
        for key, seq in (('modules', candidate.MODULES),
                         ('tests', candidate.TESTS),
                         ('baseline', candidate.BASELINE),
                         ('fixtures', candidate.FIXTURES)):
            self.assertEqual(report['counts'][key], len(seq))
        self.assertEqual(report['counts']['total'], len(expected))

    def test_exporter_and_tests_excluded_from_output(self):
        report = self.export()
        for name in candidate.SELF_EXCLUDED:
            self.assertFalse((self.dest / name).exists())
            self.assertIn(name, report['exclusions'])
        self.assertIn('__pycache__', report['exclusions'])
        self.assertFalse([p for p in self.dest.rglob('*')
                          if '__pycache__' in p.parts])

    def test_exported_bytes_match_sources(self):
        self.export()
        for name in list(candidate.MODULES) + list(candidate.BASELINE):
            with self.subTest(name=name):
                self.assertEqual(
                    (self.dest / name).read_bytes(),
                    (candidate.SOURCE_ROOT / name).read_bytes())
        self.assertEqual(
            (self.dest / 'tests/fixtures/transition.py').read_bytes(),
            candidate.FIXTURES['tests/fixtures/transition.py'].read_bytes())

    def test_boundary_reference_relocated_only(self):
        self.export()
        text = (self.dest / candidate.BOUNDARY).read_text()
        self.assertIn(candidate.BOUNDARY_NEW, text)
        self.assertNotIn(candidate.BOUNDARY_OLD, text)
        self.assertNotIn('parents[2]', text)
        self.assertTrue((self.dest / 'tests/fixtures/transition.py')
                        .is_file())
        original = (candidate.SOURCE_ROOT / candidate.BOUNDARY).read_text()
        self.assertIn(candidate.BOUNDARY_OLD, original)

    def test_report_exclusions_and_limits(self):
        report = self.export()
        self.assertEqual(
            report['exclusions'],
            sorted(candidate.SELF_EXCLUDED) + ['__pycache__'])
        self.assertTrue(report['limits'])
        for forbidden in ('state', 'workflow', 'roadmap', 'AGENTS',
                          'instructions', 'hooks', '.git'):
            self.assertIn(forbidden, report['limits'])


class ExportRefusalTests(unittest.TestCase):
    """Symlink, collision, target and self-inclusion refusals."""

    def setUp(self):
        tmp = tempfile.TemporaryDirectory(prefix='e21-refuse-')
        self.addCleanup(tmp.cleanup)
        self.base = Path(tmp.name)
        self.dest = self.base / 'product'

    def test_existing_target_refused(self):
        candidate.export_candidate(self.dest)
        with self.assertRaises(candidate.ExportError):
            candidate.export_candidate(self.dest)
        plain = self.base / 'plain'
        plain.write_text('x')
        with self.assertRaises(candidate.ExportError):
            candidate.export_candidate(plain)
        self.assertTrue((self.dest / 'boundary.py').is_file())

    def test_checkout_target_refused(self):
        with self.assertRaises(candidate.ExportError):
            candidate.export_candidate(candidate.SOURCE_ROOT / 'e21-out')
        self.assertFalse((candidate.SOURCE_ROOT / 'e21-out').exists())

    def test_symlink_source_refused(self):
        fake = self.base / 'fake-nightshift'
        fake.mkdir()
        real = self.base / 'real.py'
        real.write_text('X = 1\n')
        (fake / 'boundary.py').symlink_to(real)
        with patch.object(candidate, 'SOURCE_ROOT', fake), \
                patch.object(candidate, 'MODULES', ('boundary.py',)), \
                patch.object(candidate, 'TESTS', ()), \
                patch.object(candidate, 'BASELINE', ()), \
                patch.object(candidate, 'FIXTURES', {}):
            with self.assertRaises(candidate.ExportError):
                candidate.export_candidate(self.dest)
        self.assertFalse(self.dest.exists())

    def test_missing_source_refused(self):
        fake = self.base / 'fake-nightshift'
        fake.mkdir()
        with patch.object(candidate, 'SOURCE_ROOT', fake), \
                patch.object(candidate, 'MODULES', ('absent.py',)), \
                patch.object(candidate, 'TESTS', ()), \
                patch.object(candidate, 'BASELINE', ()), \
                patch.object(candidate, 'FIXTURES', {}):
            with self.assertRaises(candidate.ExportError):
                candidate.export_candidate(self.dest)
        self.assertFalse(self.dest.exists())

    def test_collision_refused(self):
        with patch.object(candidate, 'MODULES',
                          ('boundary.py', 'boundary.py')), \
                patch.object(candidate, 'TESTS', ()), \
                patch.object(candidate, 'BASELINE', ()), \
                patch.object(candidate, 'FIXTURES', {}):
            with self.assertRaises(candidate.ExportError):
                candidate.export_candidate(self.dest)
        self.assertFalse(self.dest.exists())

    def test_self_inclusion_refused(self):
        for name in candidate.SELF_EXCLUDED:
            with patch.object(candidate, 'MODULES', (name,)), \
                    patch.object(candidate, 'TESTS', ()), \
                    patch.object(candidate, 'BASELINE', ()), \
                    patch.object(candidate, 'FIXTURES', {}):
                with self.assertRaises(candidate.ExportError):
                    candidate.export_candidate(self.dest)
        self.assertFalse(self.dest.exists())


class ExportedSuiteTests(unittest.TestCase):
    """The exported product suite runs in isolation, including
    boundary tests; the exporter is never in its own output."""

    def test_exported_suite_passes_in_isolation(self):
        tmp = tempfile.TemporaryDirectory(prefix='e21-suite-')
        self.addCleanup(tmp.cleanup)
        dest = Path(tmp.name) / 'product'
        report = candidate.export_candidate(dest)
        self.assertNotIn('test_candidate.py', report['paths'])
        done = subprocess.run(
            [sys.executable, '-B', '-m', 'unittest', 'discover',
             '-s', '.', '-p', 'test_*.py', '-q'],
            cwd=str(dest), capture_output=True, text=True)
        self.assertEqual(done.returncode, 0, done.stdout + done.stderr)
        self.assertIn('OK', done.stderr)
        self.assertIn('test_boundary', ' '.join(report['paths']))
        self.assertFalse(list(dest.rglob('__pycache__')))


if __name__ == '__main__':
    unittest.main()
