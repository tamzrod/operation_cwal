"""E21-E27 isolation tests for the product candidate exporter.

Offline only: disposable fixtures, no network, no real branches or
PRs. The exported suite is exercised in isolation from a fresh
directory; the exporter never runs its own tests recursively. E24
adds synthetic-checkout refusal coverage: nothing inside the
repository root containing evolution is ever written. E25 adds the
integrated regression spanning the positive export and the
E22-E24 findings with no product code change. E26 adds the scratch
pinning regression: descriptor-anchored staging and cleanup with
ownership verification, replacement preservation and reported
cleanup failures. E27 adds the linked-source-root refusal: the
original lexical __file__ is validated before SOURCE_ROOT
resolution, so a real import through a linked module file or a
linked checkout root is refused at import with no writes. E28
adds combined failure regressions: parent rename, publication
failure, cleanup ownership, competing entries, linked module
roots and checkout exclusion exercised together beside the
deterministic 29-file export, with no product code change.
"""
import errno
import importlib.util
import os
import shutil
import subprocess
import sys
import tempfile
import unittest
from contextlib import ExitStack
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


class CheckoutExclusionTests(unittest.TestCase):
    """E24: every destination inside the repository root containing
    evolution is refused — sibling workflow, docs, runtime and
    hidden directories, the root itself and normalized aliases —
    while fresh external targets and similar path prefixes keep
    exporting. Disposable synthetic checkout roots throughout."""

    def setUp(self):
        tmp = tempfile.TemporaryDirectory(prefix='e24-checkout-')
        self.addCleanup(tmp.cleanup)
        self.base = Path(tmp.name)
        self.checkout = self.base / 'checkout'
        for name in ('evolution/nightshift', 'workflow', 'docs',
                     'runtime', '.hidden'):
            (self.checkout / name).mkdir(parents=True)
        patcher = patch.object(candidate, 'CHECKOUT_ROOT', self.checkout)
        patcher.start()
        self.addCleanup(patcher.stop)

    def assertRefused(self, destination):
        with self.assertRaises(candidate.ExportError):
            candidate.export_candidate(destination)
        self.assertFalse(Path(destination).exists())
        self.assertEqual(
            [p for p in self.checkout.iterdir()
             if p.name.startswith(candidate.STAGE_PREFIX)], [])

    def test_checkout_root_itself_refused(self):
        before = sorted(p.name for p in self.checkout.iterdir())
        with self.assertRaises(candidate.ExportError):
            candidate.export_candidate(self.checkout)
        self.assertEqual(sorted(p.name for p in self.checkout.iterdir()),
                         before)

    def test_checkout_sibling_targets_refused(self):
        for name in ('workflow', 'docs', 'runtime', '.hidden',
                     'evolution/nightshift'):
            with self.subTest(name=name):
                self.assertRefused(self.checkout / name / 'e24-out')

    def test_normalized_aliases_refused(self):
        root = str(self.checkout)
        for alias in (root + '/./docs/e24-out',
                      root + '//runtime/e24-out',
                      root + '/workflow/e24-out/',
                      root + '/docs/e24-out/./'):
            with self.subTest(alias=alias):
                self.assertRefused(alias)

    def test_external_similar_prefix_targets_export(self):
        for name in ('checkout_evolution', 'checkout2', 'checkout-x'):
            with self.subTest(name=name):
                dest = self.base / name / 'product'
                report = candidate.export_candidate(dest)
                self.assertEqual(report['counts']['total'],
                                 len(report['paths']))
                self.assertTrue((dest / 'boundary.py').is_file())

    def test_report_limits_declare_checkout_exclusion(self):
        report = candidate.export_candidate(self.base / 'product')
        self.assertIn('repository root', report['limits'])


class RealCheckoutRefusalTests(unittest.TestCase):
    """E24 against the real checkout: the root itself and sibling
    probes are refused before any write. Only paths that never
    exist are probed, so the checkout is never touched."""

    def test_real_checkout_root_and_siblings_refused(self):
        root = candidate.CHECKOUT_ROOT
        self.assertTrue((root / 'evolution' / 'nightshift'
                         / 'candidate.py').is_file())
        with self.assertRaises(candidate.ExportError):
            candidate.export_candidate(root)
        probes = (root / 'workflow' / '.e24-probe-out',
                  root / '.e24-probe-out',
                  root / 'evolution' / '.e24-probe-out')
        for probe in probes:
            with self.subTest(probe=str(probe)):
                self.assertFalse(probe.exists())
                with self.assertRaises(candidate.ExportError):
                    candidate.export_candidate(probe)
                self.assertFalse(probe.exists())


class SymlinkTraversalTests(unittest.TestCase):
    """E22 refusals: symlinked lexical components anywhere in source
    and destination paths, '..' traversal, and preservation of
    ordinary exports beside disposable synthetic links."""

    def setUp(self):
        tmp = tempfile.TemporaryDirectory(prefix='e22-symlink-')
        self.addCleanup(tmp.cleanup)
        self.base = Path(tmp.name)
        self.dest = self.base / 'product'

    def _fake_source(self, **overrides):
        fake = self.base / 'fake-nightshift'
        fake.mkdir()
        plan = {'SOURCE_ROOT': fake, 'MODULES': (), 'TESTS': (),
                'BASELINE': (), 'FIXTURES': {}}
        plan.update(overrides)
        return fake, plan

    def _export_with(self, plan):
        with ExitStack() as stack:
            for key, value in plan.items():
                stack.enter_context(
                    patch.object(candidate, key, value))
            with self.assertRaises(candidate.ExportError):
                candidate.export_candidate(self.dest)
        self.assertFalse(self.dest.exists())

    def test_destination_symlinked_ancestor_refused(self):
        real = self.base / 'realdir'
        real.mkdir()
        link = self.base / 'link'
        link.symlink_to(real, target_is_directory=True)
        with self.assertRaises(candidate.ExportError):
            candidate.export_candidate(link / 'product')
        self.assertFalse((real / 'product').exists())

    def test_dangling_destination_symlink_refused(self):
        dangling = self.base / 'dangling'
        dangling.symlink_to(self.base / 'nowhere')
        with self.assertRaises(candidate.ExportError):
            candidate.export_candidate(dangling)
        self.assertFalse((self.base / 'nowhere').exists())

    def test_parent_traversal_refused(self):
        with self.assertRaises(candidate.ExportError):
            candidate.export_candidate(str(self.dest) + '/../product')
        self.assertFalse(self.dest.exists())

    def test_symlinked_source_ancestor_refused(self):
        fake, plan = self._fake_source(MODULES=('link/boundary.py',))
        (fake / 'real').mkdir()
        (fake / 'real' / 'boundary.py').write_text('X = 1\n')
        (fake / 'link').symlink_to(fake / 'real',
                                   target_is_directory=True)
        self._export_with(plan)

    def test_symlinked_baseline_parent_refused(self):
        fake, plan = self._fake_source(BASELINE=('baseline/lookup.py',))
        real = self.base / 'real-baseline'
        real.mkdir()
        (real / 'lookup.py').write_text('X = 1\n')
        (fake / 'baseline').symlink_to(real, target_is_directory=True)
        self._export_with(plan)

    def test_dangling_fixture_source_refused(self):
        fake, plan = self._fake_source()
        plan['FIXTURES'] = {'tests/fixtures/transition.py':
                            fake / 'transition.py'}
        (fake / 'transition.py').symlink_to(self.base / 'absent')
        self._export_with(plan)

    def test_ordinary_export_survives_unrelated_symlinks(self):
        (self.base / 'unrelated').symlink_to(self.base)
        report = candidate.export_candidate(self.dest)
        self.assertEqual(report['counts']['total'],
                         len(report['paths']))
        self.assertTrue((self.dest / 'boundary.py').is_file())
        self.assertTrue((self.dest / 'tests/fixtures/transition.py')
                        .is_file())


class LinkedSourceRootTests(unittest.TestCase):
    """E27 refusals: the original lexical __file__ is validated
    before SOURCE_ROOT resolution. A linked module file, a linked
    checkout ancestor or '..' traversal is refused at import time
    before any export write, while direct imports and disposable
    source copies keep working."""

    def setUp(self):
        tmp = tempfile.TemporaryDirectory(prefix='e27-linked-')
        self.addCleanup(tmp.cleanup)
        self.base = Path(tmp.name)

    def _load(self, path, name):
        spec = importlib.util.spec_from_file_location(name, str(path))
        module = importlib.util.module_from_spec(spec)
        spec.loader.exec_module(module)
        return module

    def _snapshot(self):
        entries = []
        for root, dirs, files in os.walk(self.base, followlinks=False):
            for name in dirs + files:
                entries.append(
                    str((Path(root) / name).relative_to(self.base)))
        return sorted(entries)

    def test_direct_import_control_loads_real_module(self):
        module = self._load(candidate.SOURCE_ROOT / 'candidate.py',
                            'e27-direct-control')
        self.assertEqual(module.SOURCE_ROOT, candidate.SOURCE_ROOT)
        self.assertTrue(callable(module.export_candidate))

    def test_linked_module_file_refused_at_import(self):
        real = self.base / 'real'
        real.mkdir()
        shutil.copyfile(candidate.SOURCE_ROOT / 'candidate.py',
                        real / 'candidate.py')
        alias = self.base / 'alias'
        alias.mkdir()
        (alias / 'candidate.py').symlink_to(real / 'candidate.py')
        before = self._snapshot()
        # The partial module raises its own ExportError class object,
        # which is not the parent module's class.
        with self.assertRaises(RuntimeError) as caught:
            self._load(alias / 'candidate.py', 'e27-linked-file')
        refused = caught.exception
        self.assertEqual(type(refused).__name__, 'ExportError')
        self.assertIn('symlinked path refused', str(refused))
        self.assertIn('candidate.py', str(refused))
        self.assertEqual(self._snapshot(), before)

    def test_linked_checkout_ancestor_refused_at_import(self):
        real = self.base / 'real'
        (real / 'evolution' / 'nightshift').mkdir(parents=True)
        shutil.copyfile(candidate.SOURCE_ROOT / 'candidate.py',
                        real / 'evolution' / 'nightshift'
                        / 'candidate.py')
        outer = self.base / 'outer'
        outer.symlink_to(real, target_is_directory=True)
        before = self._snapshot()
        with self.assertRaises(RuntimeError) as caught:
            self._load(outer / 'evolution' / 'nightshift'
                       / 'candidate.py', 'e27-linked-root')
        self.assertEqual(type(caught.exception).__name__, 'ExportError')
        self.assertIn('symlinked path refused', str(caught.exception))
        self.assertEqual(self._snapshot(), before)

    def test_traversal_module_path_refused_before_resolution(self):
        traversed = (self.base / 'nightshift' / '..' / 'nightshift'
                     / 'candidate.py')
        with self.assertRaises(candidate.ExportError) as caught:
            candidate._validated_source_root(str(traversed))
        self.assertIn('traversal refused', str(caught.exception))
        self.assertEqual(self._snapshot(), [])

    def test_disposable_copy_imports_and_exports(self):
        checkout = self.base / 'checkout'
        nightshift = checkout / 'evolution' / 'nightshift'
        shutil.copytree(candidate.SOURCE_ROOT, nightshift,
                        ignore=shutil.ignore_patterns('__pycache__'))
        shutil.copyfile(candidate.FIXTURES['tests/fixtures/transition.py'],
                        checkout / 'evolution' / 'transition.py')
        module = self._load(nightshift / 'candidate.py', 'e27-copy')
        self.assertEqual(module.SOURCE_ROOT, nightshift)
        dest = self.base / 'product'
        report = module.export_candidate(dest)
        expected = sorted(list(module.MODULES) + list(module.TESTS)
                          + list(module.BASELINE) + list(module.FIXTURES))
        self.assertEqual(report['paths'], expected)
        self.assertEqual(report['counts']['total'], len(expected))
        self.assertTrue((dest / 'tests/fixtures/transition.py')
                        .is_file())
        boundary = (dest / module.BOUNDARY).read_bytes()
        self.assertEqual(boundary.count(module.BOUNDARY_NEW.encode()), 1)

    def test_linked_root_refused_leaves_real_tree_untouched(self):
        real = self.base / 'real'
        shutil.copytree(candidate.SOURCE_ROOT, real / 'nightshift',
                        ignore=shutil.ignore_patterns('__pycache__'))
        shutil.copyfile(candidate.FIXTURES['tests/fixtures/transition.py'],
                        real / 'transition.py')
        alias = self.base / 'alias'
        alias.symlink_to(real, target_is_directory=True)
        before = self._snapshot()
        with self.assertRaises(RuntimeError) as caught:
            self._load(alias / 'nightshift' / 'candidate.py', 'e27-alias')
        self.assertEqual(type(caught.exception).__name__, 'ExportError')
        self.assertIn('symlinked path refused', str(caught.exception))
        self.assertEqual(self._snapshot(), before)
        self.assertFalse(list(real.rglob('.e23-stage-*')))


class AtomicPublishTests(unittest.TestCase):
    """E23: private same-filesystem staging and one atomic
    renameat2 RENAME_NOREPLACE publication. Raced-in targets of
    any kind are refused and left untouched; failures clean only
    the exporter's own scratch; unsupported platforms fail closed;
    the parent directory identity is pinned for publication."""

    def setUp(self):
        tmp = tempfile.TemporaryDirectory(prefix='e23-atomic-')
        self.addCleanup(tmp.cleanup)
        self.base = Path(tmp.name)
        self.dest = self.base / 'product'

    def assertNoScratch(self):
        leftovers = [p.name for p in self.base.iterdir()
                     if p.name.startswith(candidate.STAGE_PREFIX)]
        self.assertEqual(leftovers, [])

    def _raced(self, mutate):
        """Patch the publisher so mutate() plants a competing
        entry at the destination immediately before the rename."""
        real = candidate._publish_function()
        self.assertIsNotNone(real)

        def publish(olddirfd, oldpath, newdirfd, newpath, flags):
            mutate()
            return real(olddirfd, oldpath, newdirfd, newpath, flags)

        return patch.object(candidate, '_publish_function',
                            lambda: publish)

    def test_success_publishes_whole_tree_without_scratch(self):
        report = candidate.export_candidate(self.dest)
        self.assertEqual(report['counts']['total'],
                         len(report['paths']))
        self.assertTrue(self.dest.is_dir())
        self.assertTrue((self.dest / 'boundary.py').is_file())
        self.assertEqual(
            (self.dest / 'tests/fixtures/transition.py').read_bytes(),
            candidate.FIXTURES['tests/fixtures/transition.py']
            .read_bytes())
        self.assertNoScratch()

    def test_unsupported_platform_fails_closed(self):
        with patch.object(candidate, '_publish_function',
                          lambda: None):
            with self.assertRaises(candidate.ExportError):
                candidate.export_candidate(self.dest)
        self.assertFalse(self.dest.exists())
        self.assertNoScratch()

    def test_raced_file_refused_and_preserved(self):
        with self._raced(lambda: self.dest.write_text('competing')):
            with self.assertRaises(candidate.ExportError):
                candidate.export_candidate(self.dest)
        self.assertEqual(self.dest.read_text(), 'competing')
        self.assertNoScratch()

    def test_raced_empty_directory_refused_and_preserved(self):
        def mutate():
            self.dest.mkdir()

        with self._raced(mutate):
            with self.assertRaises(candidate.ExportError):
                candidate.export_candidate(self.dest)
        self.assertTrue(self.dest.is_dir())
        self.assertEqual(list(self.dest.iterdir()), [])
        self.assertNoScratch()

    def test_raced_populated_directory_refused_and_preserved(self):
        def mutate():
            self.dest.mkdir()
            (self.dest / 'keep.txt').write_text('keep')

        with self._raced(mutate):
            with self.assertRaises(candidate.ExportError):
                candidate.export_candidate(self.dest)
        self.assertEqual((self.dest / 'keep.txt').read_text(), 'keep')
        self.assertFalse((self.dest / 'boundary.py').exists())
        self.assertNoScratch()

    def test_raced_symlink_refused_and_preserved(self):
        elsewhere = self.base / 'elsewhere'
        elsewhere.mkdir()

        def mutate():
            self.dest.symlink_to(elsewhere, target_is_directory=True)

        with self._raced(mutate):
            with self.assertRaises(candidate.ExportError):
                candidate.export_candidate(self.dest)
        self.assertTrue(self.dest.is_symlink())
        self.assertEqual(list(elsewhere.iterdir()), [])
        self.assertNoScratch()

    def test_injected_publish_failure_cleans_owned_scratch(self):
        def publish(olddirfd, oldpath, newdirfd, newpath, flags):
            raise candidate.PublishError(errno.EACCES, 'injected')

        with patch.object(candidate, '_publish_function',
                          lambda: publish):
            with self.assertRaises(candidate.ExportError):
                candidate.export_candidate(self.dest)
        self.assertFalse(self.dest.exists())
        self.assertNoScratch()

    def test_pinned_parent_survives_path_swap(self):
        outer = self.base / 'outer'
        outer.mkdir()
        dest = outer / 'product'

        def mutate():
            outer.rename(self.base / 'moved')
            outer.mkdir()

        with self._raced(mutate):
            candidate.export_candidate(dest)
        self.assertTrue((self.base / 'moved' / 'product'
                         / 'boundary.py').is_file())
        self.assertEqual(list(outer.iterdir()), [])

    def test_pin_parent_refuses_symlink_and_missing(self):
        real = self.base / 'real'
        real.mkdir()
        link = self.base / 'link'
        link.symlink_to(real, target_is_directory=True)
        with self.assertRaises(candidate.ExportError):
            candidate._pin_parent(link)
        with self.assertRaises(candidate.ExportError):
            candidate._pin_parent(self.base / 'absent')
        self.assertTrue(real.is_dir())


class ScratchPinningTests(unittest.TestCase):
    """E26: staging creation, writes and cleanup are directory-
    relative operations anchored to the pinned parent and staging
    descriptors. A parent renamed mid-publication loses no owned
    scratch; replacement entries are preserved; cleanup failures
    are reported instead of ignored. Separate failure and success
    controls are included."""

    def setUp(self):
        tmp = tempfile.TemporaryDirectory(prefix='e26-pin-')
        self.addCleanup(tmp.cleanup)
        self.base = Path(tmp.name)
        self.dest = self.base / 'product'

    def _scratch_names(self, directory):
        return sorted(p.name for p in directory.iterdir()
                      if p.name.startswith(candidate.STAGE_PREFIX))

    def test_moved_parent_publish_failure_removes_all_scratch(self):
        # Failure control: the parent is renamed while publication
        # is in flight and the publisher then fails. All owned
        # scratch must disappear from the moved parent.
        outer = self.base / 'outer'
        outer.mkdir()
        dest = outer / 'product'

        def publish(olddirfd, oldpath, newdirfd, newpath, flags):
            outer.rename(self.base / 'moved')
            raise candidate.PublishError(errno.EACCES, 'injected')

        with patch.object(candidate, '_publish_function',
                          lambda: publish):
            with self.assertRaises(candidate.ExportError):
                candidate.export_candidate(dest)
        moved = self.base / 'moved'
        self.assertTrue(moved.is_dir())
        self.assertFalse((moved / 'product').exists())
        self.assertEqual(list(moved.iterdir()), [])
        self.assertEqual(self._scratch_names(self.base), [])

    def test_replaced_staging_entry_is_preserved(self):
        # Ownership control: the staging name is taken over by a
        # foreign entry before the publisher fails; cleanup must
        # preserve the replacement and touch nothing else there.
        seen = []

        def publish(olddirfd, oldpath, newdirfd, newpath, flags):
            seen.append(oldpath)
            os.rename(oldpath, 'taken', src_dir_fd=olddirfd,
                      dst_dir_fd=olddirfd)
            os.mkdir(oldpath, 0o700, dir_fd=olddirfd)
            holder = os.open(oldpath, os.O_RDONLY | os.O_DIRECTORY,
                             dir_fd=olddirfd)
            try:
                candidate._write_rel(holder, 'foreign.txt', b'foreign')
            finally:
                os.close(holder)
            raise candidate.PublishError(errno.EACCES, 'injected')

        with patch.object(candidate, '_publish_function',
                          lambda: publish):
            with self.assertRaises(candidate.ExportError):
                candidate.export_candidate(self.dest)
        self.assertEqual(len(seen), 1)
        name = seen[0]
        self.assertTrue(name.startswith(candidate.STAGE_PREFIX))
        replacement = self.base / name
        self.assertEqual((replacement / 'foreign.txt').read_bytes(),
                         b'foreign')
        # The renamed original stays under its new foreign name:
        # ownership is name-and-identity based, so it is not
        # deleted through a name it no longer holds.
        self.assertTrue((self.base / 'taken' / 'boundary.py')
                        .is_file())

    def test_cleanup_failure_is_reported_not_ignored(self):
        # Failure control: the parent becomes unwritable during
        # publication, so the staging entry cannot be removed;
        # the failure must surface instead of being ignored.
        def publish(olddirfd, oldpath, newdirfd, newpath, flags):
            self.base.chmod(0o500)
            raise candidate.PublishError(errno.EACCES, 'injected')

        try:
            with patch.object(candidate, '_publish_function',
                              lambda: publish):
                with self.assertRaises(candidate.ExportError) as caught:
                    candidate.export_candidate(self.dest)
            self.assertIn('cleanup failures', str(caught.exception))
            self.assertEqual(len(self._scratch_names(self.base)), 1)
        finally:
            self.base.chmod(0o700)

    def test_cleanup_helper_success_control(self):
        # Success control: a full staging tree written through
        # descriptors is removed completely, with no failures.
        parent_fd = os.open(str(self.base), os.O_RDONLY
                            | os.O_DIRECTORY)
        try:
            staging = candidate._make_staging(parent_fd)
            candidate._write_tree(staging[1], {
                'boundary.py': b'ours',
                'tests/fixtures/transition.py': b'fixture',
            })
            failures = []
            candidate._cleanup_scratch(parent_fd, staging, failures)
            os.close(staging[1])
            self.assertEqual(failures, [])
            self.assertEqual(self._scratch_names(self.base), [])
        finally:
            os.close(parent_fd)

    def test_cleanup_helper_preserves_foreign_replacement(self):
        # Ownership control: a same-named replacement planted
        # after staging creation is preserved untouched.
        parent_fd = os.open(str(self.base), os.O_RDONLY
                            | os.O_DIRECTORY)
        try:
            name, descriptor, identity = candidate._make_staging(
                parent_fd)
            candidate._write_rel(descriptor, 'marker.py', b'ours')
            os.rename(str(self.base / name), str(self.base / 'aside'))
            os.mkdir(name, 0o700, dir_fd=parent_fd)
            holder = os.open(name, os.O_RDONLY | os.O_DIRECTORY,
                             dir_fd=parent_fd)
            try:
                candidate._write_rel(holder, 'foreign.txt', b'foreign')
            finally:
                os.close(holder)
            failures = []
            candidate._cleanup_scratch(
                parent_fd, (name, descriptor, identity), failures)
            os.close(descriptor)
            self.assertEqual(failures, [])
            replacement = self.base / name
            self.assertEqual((replacement / 'foreign.txt').read_bytes(),
                             b'foreign')
            self.assertEqual(
                (self.base / 'aside' / 'marker.py').read_bytes(),
                b'ours')
        finally:
            os.close(parent_fd)

    def test_normal_publish_success_control(self):
        # Success control: the ordinary export still publishes the
        # whole tree atomically and leaves no scratch behind.
        report = candidate.export_candidate(self.dest)
        self.assertEqual(report['counts']['total'], 29)
        self.assertEqual(len(report['paths']), 29)
        self.assertTrue((self.dest / 'boundary.py').is_file())
        self.assertTrue(
            (self.dest / 'tests/fixtures/transition.py').is_file())
        self.assertEqual(self._scratch_names(self.base), [])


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


class IntegratedExporterRegressionTests(unittest.TestCase):
    """E25: one integrated offline regression spanning the positive
    export and the three E22-E24 findings: deterministic byte
    identity across two exports, the exact 29-path inventory and
    exclusions, the relocated boundary reference, the isolated
    exported suite and combined negative controls. Test-only unit;
    no product code change."""

    def setUp(self):
        tmp = tempfile.TemporaryDirectory(prefix='e25-integrated-')
        self.addCleanup(tmp.cleanup)
        self.base = Path(tmp.name)

    def _no_scratch(self):
        leftovers = [p.name for p in self.base.iterdir()
                     if p.name.startswith(candidate.STAGE_PREFIX)]
        self.assertEqual(leftovers, [])

    def test_two_exports_are_byte_identical(self):
        first = self.base / 'first'
        second = self.base / 'second'
        report_one = candidate.export_candidate(first)
        report_two = candidate.export_candidate(second)
        self.assertEqual(report_one, report_two)
        self.assertEqual(report_one['paths'], report_two['paths'])
        for rel in report_one['paths']:
            with self.subTest(rel=rel):
                self.assertEqual((first / rel).read_bytes(),
                                 (second / rel).read_bytes())
        self._no_scratch()

    def test_exact_29_paths_and_exclusions(self):
        dest = self.base / 'product'
        report = candidate.export_candidate(dest)
        self.assertEqual(len(report['paths']), 29)
        self.assertEqual(report['counts']['total'], 29)
        actual = sorted(str(p.relative_to(dest))
                        for p in dest.rglob('*') if p.is_file())
        self.assertEqual(actual, report['paths'])
        self.assertEqual(report['exclusions'],
                         sorted(candidate.SELF_EXCLUDED)
                         + ['__pycache__'])
        for name in candidate.SELF_EXCLUDED:
            self.assertFalse((dest / name).exists())
        self.assertFalse([p for p in dest.rglob('*')
                          if '__pycache__' in p.parts])
        self._no_scratch()

    def test_relocated_boundary_reference_in_both_exports(self):
        for name in ('first', 'second'):
            dest = self.base / name
            candidate.export_candidate(dest)
            text = (dest / candidate.BOUNDARY).read_text()
            with self.subTest(export=name):
                self.assertIn(candidate.BOUNDARY_NEW, text)
                self.assertNotIn(candidate.BOUNDARY_OLD, text)
                self.assertTrue((dest / 'tests/fixtures/transition.py')
                                .is_file())
        original = (candidate.SOURCE_ROOT / candidate.BOUNDARY).read_text()
        self.assertIn(candidate.BOUNDARY_OLD, original)
        self._no_scratch()

    def test_isolated_suite_leaves_export_untouched(self):
        first = self.base / 'first'
        second = self.base / 'second'
        report = candidate.export_candidate(first)
        candidate.export_candidate(second)
        self.assertNotIn('candidate.py', report['paths'])
        self.assertNotIn('test_candidate.py', report['paths'])
        done = subprocess.run(
            [sys.executable, '-B', '-m', 'unittest', 'discover',
             '-s', '.', '-p', 'test_*.py', '-q'],
            cwd=str(first), capture_output=True, text=True)
        self.assertEqual(done.returncode, 0, done.stdout + done.stderr)
        self.assertIn('OK', done.stderr)
        self.assertIn('test_boundary', ' '.join(report['paths']))
        for rel in report['paths']:
            with self.subTest(rel=rel):
                self.assertEqual((first / rel).read_bytes(),
                                 (second / rel).read_bytes())
        self.assertFalse(list(first.rglob('__pycache__')))
        self._no_scratch()

    def test_report_counts_match_tree_and_limits(self):
        dest = self.base / 'product'
        report = candidate.export_candidate(dest)
        self.assertEqual(
            report['counts'],
            {'modules': len(candidate.MODULES),
             'tests': len(candidate.TESTS),
             'baseline': len(candidate.BASELINE),
             'fixtures': len(candidate.FIXTURES),
             'total': len(report['paths'])})
        self.assertEqual(
            sum(report['counts'][key]
                for key in ('modules', 'tests', 'baseline',
                            'fixtures')),
            report['counts']['total'])
        self.assertTrue(report['limits'])
        for forbidden in ('state', 'workflow', 'roadmap', 'AGENTS',
                          'instructions', 'hooks', '.git',
                          'repository root'):
            self.assertIn(forbidden, report['limits'])
        self._no_scratch()

    def test_combined_negative_controls(self):
        checkout = self.base / 'checkout'
        (checkout / 'evolution' / 'nightshift').mkdir(parents=True)
        dest = self.base / 'product'
        report = candidate.export_candidate(dest)
        self.assertEqual(report['counts']['total'], len(report['paths']))
        # E21 finding: an existing target is refused, untouched.
        with self.assertRaises(candidate.ExportError):
            candidate.export_candidate(dest)
        self.assertTrue((dest / 'boundary.py').is_file())
        # E22 finding: symlinked destination ancestor and traversal
        # are refused before any write.
        real = self.base / 'real'
        real.mkdir()
        link = self.base / 'link'
        link.symlink_to(real, target_is_directory=True)
        with self.assertRaises(candidate.ExportError):
            candidate.export_candidate(link / 'product')
        self.assertEqual(list(real.iterdir()), [])
        with self.assertRaises(candidate.ExportError):
            candidate.export_candidate(str(dest) + '/../product')
        # E23 finding: a raced-in populated target is refused and
        # preserved; only exporter scratch is cleaned.
        raced = self.base / 'raced'
        real_publish = candidate._publish_function()
        self.assertIsNotNone(real_publish)

        def publish(olddirfd, oldpath, newdirfd, newpath, flags):
            raced.mkdir()
            (raced / 'keep.txt').write_text('keep')
            return real_publish(olddirfd, oldpath, newdirfd, newpath,
                                flags)

        with patch.object(candidate, '_publish_function',
                          lambda: publish):
            with self.assertRaises(candidate.ExportError):
                candidate.export_candidate(raced)
        self.assertEqual((raced / 'keep.txt').read_text(), 'keep')
        self.assertFalse((raced / 'boundary.py').exists())
        # E24 finding: a destination inside the checkout root is
        # refused even with similar external prefixes available.
        with patch.object(candidate, 'CHECKOUT_ROOT', checkout):
            with self.assertRaises(candidate.ExportError):
                candidate.export_candidate(checkout / 'workflow-out')
        self.assertFalse((checkout / 'workflow-out').exists())
        self.assertTrue((dest / 'boundary.py').is_file())
        self._no_scratch()


class CombinedRegressionTests(unittest.TestCase):
    """E28: independent combined regressions. One disposable
    workspace per test chains the earlier findings together —
    parent rename, injected publication failure, cleanup
    ownership, competing entries, linked module roots and
    checkout exclusion — beside the deterministic 29-file
    export, the isolated exported suite and exporter self-
    exclusion. Test-only unit; no product code change."""

    def setUp(self):
        tmp = tempfile.TemporaryDirectory(prefix='e28-combined-')
        self.addCleanup(tmp.cleanup)
        self.base = Path(tmp.name)
        self.dest = self.base / 'product'

    def _stage_names(self, directory=None):
        directory = directory or self.base
        return sorted(p.name for p in directory.iterdir()
                      if p.name.startswith(candidate.STAGE_PREFIX))

    def test_cascade_parent_move_takeover_and_competing_entry(self):
        # Combined failure cascade: the pinned parent is renamed
        # mid-publication, the staging name is taken over by a
        # foreign entry and a competing file occupies the
        # destination before the publisher fails. Everything the
        # exporter does not own is preserved; a fresh export then
        # still publishes the full 29-file tree.
        outer = self.base / 'outer'
        outer.mkdir()
        dest = outer / 'product'
        seen = []

        def publish(olddirfd, oldpath, newdirfd, newpath, flags):
            seen.append(oldpath)
            outer.rename(self.base / 'moved')
            os.rename(oldpath, 'taken', src_dir_fd=olddirfd,
                      dst_dir_fd=olddirfd)
            os.mkdir(oldpath, 0o700, dir_fd=olddirfd)
            holder = os.open(oldpath, os.O_RDONLY | os.O_DIRECTORY,
                             dir_fd=olddirfd)
            try:
                candidate._write_rel(holder, 'foreign.txt', b'foreign')
            finally:
                os.close(holder)
            (self.base / 'moved' / newpath).write_text('competing')
            raise candidate.PublishError(errno.EACCES, 'injected')

        with patch.object(candidate, '_publish_function',
                          lambda: publish):
            with self.assertRaises(candidate.ExportError) as caught:
                candidate.export_candidate(dest)
        self.assertIn('publication failed', str(caught.exception))
        moved = self.base / 'moved'
        self.assertTrue(moved.is_dir())
        self.assertEqual((moved / 'product').read_text(), 'competing')
        self.assertTrue((moved / 'taken' / 'boundary.py').is_file())
        self.assertEqual(len(seen), 1)
        name = seen[0]
        self.assertTrue(name.startswith(candidate.STAGE_PREFIX))
        self.assertEqual((moved / name / 'foreign.txt').read_bytes(),
                         b'foreign')
        report = candidate.export_candidate(self.base / 'fresh')
        self.assertEqual(report['counts']['total'], 29)
        self.assertEqual(len(report['paths']), 29)
        self.assertTrue((self.base / 'fresh' / 'boundary.py').is_file())
        self.assertEqual(self._stage_names(moved), [name])
        self.assertEqual(sorted(p.name for p in self.base.iterdir()),
                         ['fresh', 'moved'])

    def test_checkout_exclusion_and_deterministic_redo(self):
        # Combined exclusion + determinism: inside the synthetic
        # checkout root every target is refused before any write,
        # while similar external prefixes export the same 29 files
        # byte-for-byte twice and never contain the exporter.
        checkout = self.base / 'checkout'
        for name in ('evolution/nightshift', 'workflow', 'docs'):
            (checkout / name).mkdir(parents=True)
        with patch.object(candidate, 'CHECKOUT_ROOT', checkout):
            targets = (checkout / 'out',
                       checkout / 'workflow' / 'out',
                       str(checkout) + '/./docs/out')
            for target in targets:
                with self.subTest(target=str(target)):
                    with self.assertRaises(candidate.ExportError):
                        candidate.export_candidate(target)
                    self.assertFalse(Path(target).exists())
            self.assertEqual(self._stage_names(checkout), [])
        first = self.base / 'checkout_evolution' / 'product'
        second = self.base / 'checkout2' / 'product'
        report_one = candidate.export_candidate(first)
        report_two = candidate.export_candidate(second)
        self.assertEqual(report_one, report_two)
        self.assertEqual(report_one['counts']['total'], 29)
        self.assertEqual(len(report_one['paths']), 29)
        for rel in report_one['paths']:
            with self.subTest(rel=rel):
                self.assertEqual((first / rel).read_bytes(),
                                 (second / rel).read_bytes())
        for name in candidate.SELF_EXCLUDED:
            self.assertFalse((first / name).exists())
        self.assertEqual(self._stage_names(), [])

    def test_linked_root_refusal_then_disposable_export(self):
        # Combined linked-root control: importing through a
        # symlinked checkout ancestor is refused at import time
        # with zero writes, then a direct load of the disposable
        # copy exports the full tree with the relocated boundary.
        real = self.base / 'real'
        (real / 'evolution').mkdir(parents=True)
        shutil.copytree(candidate.SOURCE_ROOT,
                        real / 'evolution' / 'nightshift',
                        ignore=shutil.ignore_patterns('__pycache__'))
        shutil.copyfile(
            candidate.FIXTURES['tests/fixtures/transition.py'],
            real / 'evolution' / 'transition.py')
        alias = self.base / 'alias'
        alias.symlink_to(real, target_is_directory=True)

        def snapshot():
            entries = []
            for root, dirs, files in os.walk(self.base,
                                             followlinks=False):
                for name in dirs + files:
                    entries.append(str((Path(root) / name)
                                       .relative_to(self.base)))
            return sorted(entries)

        before = snapshot()
        spec = importlib.util.spec_from_file_location(
            'e28-alias', str(alias / 'evolution' / 'nightshift'
                             / 'candidate.py'))
        partial = importlib.util.module_from_spec(spec)
        with self.assertRaises(RuntimeError) as caught:
            spec.loader.exec_module(partial)
        self.assertEqual(type(caught.exception).__name__, 'ExportError')
        self.assertIn('symlinked path refused', str(caught.exception))
        self.assertEqual(snapshot(), before)
        self.assertEqual(
            list(self.base.rglob(candidate.STAGE_PREFIX + '*')), [])
        direct = importlib.util.spec_from_file_location(
            'e28-direct', str(real / 'evolution' / 'nightshift'
                              / 'candidate.py'))
        loaded = importlib.util.module_from_spec(direct)
        direct.loader.exec_module(loaded)
        self.assertEqual(loaded.SOURCE_ROOT,
                         real / 'evolution' / 'nightshift')
        report = loaded.export_candidate(self.dest)
        self.assertEqual(report['counts']['total'], 29)
        self.assertEqual(len(report['paths']), 29)
        text = (self.dest / loaded.BOUNDARY).read_text()
        self.assertIn(loaded.BOUNDARY_NEW, text)
        self.assertNotIn(loaded.BOUNDARY_OLD, text)
        self.assertEqual(
            list(self.base.rglob(candidate.STAGE_PREFIX + '*')), [])

    def test_positive_export_isolation_and_negative_controls(self):
        # Combined positive/negative control: one successful
        # 29-file export whose suite passes in isolation with the
        # exporter excluded from its own output, then existing-
        # target, traversal and checkout-root refusals in the
        # same workspace leaving no scratch behind.
        report = candidate.export_candidate(self.dest)
        self.assertEqual(report['counts']['total'], 29)
        self.assertEqual(len(report['paths']), 29)
        self.assertNotIn('candidate.py', report['paths'])
        self.assertNotIn('test_candidate.py', report['paths'])
        for name in candidate.SELF_EXCLUDED:
            self.assertFalse((self.dest / name).exists())
        self.assertFalse(list(self.dest.rglob('__pycache__')))
        done = subprocess.run(
            [sys.executable, '-B', '-m', 'unittest', 'discover',
             '-s', '.', '-p', 'test_*.py', '-q'],
            cwd=str(self.dest), capture_output=True, text=True)
        self.assertEqual(done.returncode, 0, done.stdout + done.stderr)
        self.assertIn('OK', done.stderr)
        with self.assertRaises(candidate.ExportError):
            candidate.export_candidate(self.dest)
        with self.assertRaises(candidate.ExportError):
            candidate.export_candidate(str(self.dest) + '/../product')
        checkout = self.base / 'checkout'
        (checkout / 'evolution' / 'nightshift').mkdir(parents=True)
        with patch.object(candidate, 'CHECKOUT_ROOT', checkout):
            with self.assertRaises(candidate.ExportError):
                candidate.export_candidate(checkout / 'out')
        self.assertFalse((checkout / 'out').exists())
        self.assertEqual(self._stage_names(), [])

    def test_staging_takeover_preserved_after_raced_failure(self):
        # Combined ownership control: the staging slot is taken
        # over before an EEXIST publication failure; the foreign
        # replacement and the renamed original are both preserved
        # and a later export to a fresh target is unaffected.
        seen = []

        def publish(olddirfd, oldpath, newdirfd, newpath, flags):
            seen.append(oldpath)
            os.rename(oldpath, 'aside', src_dir_fd=olddirfd,
                      dst_dir_fd=olddirfd)
            os.mkdir(oldpath, 0o700, dir_fd=olddirfd)
            holder = os.open(oldpath, os.O_RDONLY | os.O_DIRECTORY,
                             dir_fd=olddirfd)
            try:
                candidate._write_rel(holder, 'foreign.txt', b'foreign')
            finally:
                os.close(holder)
            raise candidate.PublishError(errno.EEXIST, 'raced')

        with patch.object(candidate, '_publish_function',
                          lambda: publish):
            with self.assertRaises(candidate.ExportError) as caught:
                candidate.export_candidate(self.dest)
        self.assertIn('raced target refused', str(caught.exception))
        self.assertEqual(len(seen), 1)
        name = seen[0]
        self.assertEqual((self.base / name / 'foreign.txt').read_bytes(),
                         b'foreign')
        self.assertTrue((self.base / 'aside' / 'boundary.py').is_file())
        self.assertEqual(self._stage_names(), [name])
        report = candidate.export_candidate(self.base / 'fresh')
        self.assertEqual(report['counts']['total'], 29)
        self.assertEqual(self._stage_names(), [name])

    def test_cleanup_failure_reported_beside_competing_entry(self):
        # Combined failure reporting: a competing entry is planted
        # and the parent becomes unwritable while publication is
        # in flight, so the exporter must report its cleanup
        # failure, preserve the competing entry and leave the one
        # owned scratch directory reported; a fresh export after
        # the directory is writable again still succeeds.
        def publish(olddirfd, oldpath, newdirfd, newpath, flags):
            (self.base / newpath).write_text('competing')
            self.base.chmod(0o500)
            raise candidate.PublishError(errno.EACCES, 'injected')

        try:
            with patch.object(candidate, '_publish_function',
                              lambda: publish):
                with self.assertRaises(candidate.ExportError) as caught:
                    candidate.export_candidate(self.dest)
            message = str(caught.exception)
            self.assertIn('publication failed', message)
            self.assertIn('cleanup failures', message)
            self.assertEqual(self.dest.read_text(), 'competing')
            self.assertEqual(len(self._stage_names()), 1)
        finally:
            self.base.chmod(0o700)
        report = candidate.export_candidate(self.base / 'fresh')
        self.assertEqual(report['counts']['total'], 29)
        self.assertEqual(len(self._stage_names()), 1)


if __name__ == '__main__':
    unittest.main()
