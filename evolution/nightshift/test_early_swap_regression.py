"""E33 early-staging-swap regression at the export boundary.

Independently exercises the E32 fail-closed staging acceptance
through ``export_candidate`` in disposable directories. The
interposition sits exactly between the creation-time ownership
anchor stat and the real directory open inside ``_make_staging``:
the fresh scratch is moved aside — so its identity stays live and
the replacement can never collide with the anchor — and a
replacement is planted under the same name.

With and without destination contention the exporter must refuse
before any write, preserve the aside original, the replacement
and any competing content byte-for-byte, and never report a
misleading success. Uncertain ownership (anchor unrecordable)
and repeated failures with descriptor accounting are covered.
Successful recovery after a refused swap is verified with two
byte-identical 29-file trees, the actual manifest and the
exported product suite run in isolation.

Remaining limits: the mkdir-to-anchor window stays bounded but
open (the anchor trusts the first observed identity); tests run
against live checkout sources, so allowlist drift changes the
29-file count; one process only. Offline: disposable fixtures,
no network, branches, hooks or live services.
"""
import errno
import os
import subprocess
import sys
import tempfile
import unittest
from unittest import mock

import candidate


FOREIGN = b'foreign\n'
COMPETING = b'competing\n'


def _aside_and_plant(parent_fd, name, marker=None):
    """E33 interposition between anchor stat and real open.

    Moves the fresh staging entry aside under ``name + '.aside'``
    and plants a replacement directory at ``name``, optionally
    carrying a foreign marker. The aside entry keeps the anchored
    inode live, so the replacement identity is guaranteed to
    differ from the anchor.
    """
    aside = name + '.aside'
    os.rename(name, aside, src_dir_fd=parent_fd, dst_dir_fd=parent_fd)
    os.mkdir(name, 0o700, dir_fd=parent_fd)
    if marker is not None:
        child = os.open(name, os.O_RDONLY | os.O_DIRECTORY,
                        dir_fd=parent_fd)
        try:
            candidate._write_rel(child, 'foreign.txt', marker)
        finally:
            os.close(child)
    return aside


def _contend(parent_fd, target_name):
    """Plant a competing destination entry with its own payload."""
    os.mkdir(target_name, dir_fd=parent_fd)
    child = os.open(target_name, os.O_RDONLY | os.O_DIRECTORY,
                    dir_fd=parent_fd)
    try:
        candidate._write_rel(child, 'keep.txt', COMPETING)
    finally:
        os.close(child)


def _early_swap_os(real_open, target_name, marker=None, contend=False):
    """Return a one-shot ``_open_dir_rel`` interposition."""
    state = {'done': False}

    def wrapper(parent_fd, name):
        if (not state['done']
                and name.startswith(candidate.STAGE_PREFIX)):
            state['done'] = True
            _aside_and_plant(parent_fd, name, marker)
            if contend:
                _contend(parent_fd, target_name)
        return real_open(parent_fd, name)

    return wrapper


class _AnchorFailsOs:
    """Namespace proxy failing the first staging stat only, so the
    creation-time anchor stays unrecordable while the release-path
    stat still observes the entry (uncertain ownership)."""

    def __init__(self):
        self.failed = False

    def __getattr__(self, name):
        return getattr(os, name)

    def stat(self, name, *args, **kwargs):
        if (not self.failed and isinstance(name, str)
                and name.startswith(candidate.STAGE_PREFIX)):
            self.failed = True
            raise OSError(errno.EIO, 'injected anchor stat failure')
        return os.stat(name, *args, **kwargs)


class EarlySwapExportTests(unittest.TestCase):
    """Swap-before-open regressions at the export boundary."""

    def setUp(self):
        tmp = tempfile.TemporaryDirectory(prefix='e33-swap-')
        self.addCleanup(tmp.cleanup)
        self.base = tmp.name

    def _dest(self, name='product'):
        return os.path.join(self.base, name)

    def _prefix_entries(self):
        return sorted(n for n in os.listdir(self.base)
                      if n.startswith(candidate.STAGE_PREFIX))

    def _files(self):
        found = []
        for root, _dirs, names in os.walk(self.base):
            for name in names:
                found.append(os.path.join(root, name))
        return sorted(found)

    def _fd_count(self):
        try:
            return len(os.listdir('/proc/self/fd'))
        except FileNotFoundError:
            return None

    def _tree(self, dest):
        view = {}
        for root, _dirs, names in os.walk(dest):
            for name in names:
                full = os.path.join(root, name)
                rel = os.path.relpath(full, dest)
                with open(full, 'rb') as handle:
                    view[rel] = handle.read()
        return view

    def test_early_swap_empty_replacement_refused_before_writes(self):
        """An empty replacement is refused; nothing is written and
        every preserved entry survives untouched."""
        dest = self._dest()
        before = self._fd_count()
        with mock.patch.object(
                candidate, '_open_dir_rel',
                _early_swap_os(candidate._open_dir_rel, 'product')):
            with self.assertRaises(candidate.ExportError) as caught:
                candidate.export_candidate(dest)
        self.assertIn('identity mismatch', str(caught.exception))
        notes = list(getattr(caught.exception, '__notes__', []))
        self.assertTrue(any('entry replaced, preserved' in n
                            for n in notes), notes)
        self.assertFalse(os.path.exists(dest),
                         'no published target, no false success')
        entries = self._prefix_entries()
        self.assertEqual(2, len(entries), 'aside and replacement kept')
        self.assertEqual([], self._files(), 'refused before any write')
        for name in entries:
            full = os.path.join(self.base, name)
            self.assertTrue(os.path.isdir(full))
            self.assertEqual([], os.listdir(full))
        after = self._fd_count()
        if before is not None and after is not None:
            self.assertLessEqual(after, before)

    def test_early_swap_marked_replacement_with_destination_contention(
            self):
        """With a competing destination the refusal preserves the
        competitor, the marker and the aside original exactly."""
        dest = self._dest()
        with mock.patch.object(
                candidate, '_open_dir_rel',
                _early_swap_os(candidate._open_dir_rel, 'product',
                               marker=FOREIGN, contend=True)):
            with self.assertRaises(candidate.ExportError) as caught:
                candidate.export_candidate(dest)
        self.assertIn('identity mismatch', str(caught.exception))
        self.assertEqual(['keep.txt'], sorted(os.listdir(dest)),
                         'competitor untouched, nothing merged in')
        with open(os.path.join(dest, 'keep.txt'), 'rb') as handle:
            self.assertEqual(COMPETING, handle.read())
        markers = [path for path in self._files()
                   if path.endswith('foreign.txt')]
        self.assertEqual(1, len(markers), 'marker preserved once')
        with open(markers[0], 'rb') as handle:
            self.assertEqual(FOREIGN, handle.read())
        entries = self._prefix_entries()
        self.assertEqual(2, len(entries),
                         'aside and replacement kept')

    def test_early_swap_repeated_failures_descriptor_accounting(self):
        """Three consecutive refused swaps close every descriptor
        and preserve every planted and aside entry."""
        before = self._fd_count()
        for index in range(3):
            dest = self._dest('product%d' % index)
            with mock.patch.object(
                    candidate, '_open_dir_rel',
                    _early_swap_os(candidate._open_dir_rel,
                                   'product%d' % index)):
                with self.assertRaises(candidate.ExportError) as caught:
                    candidate.export_candidate(dest)
            self.assertIn('identity mismatch', str(caught.exception))
            self.assertFalse(os.path.exists(dest))
            after = self._fd_count()
            if before is not None and after is not None:
                self.assertLessEqual(after, before,
                                     'no descriptor growth per run')
        entries = self._prefix_entries()
        self.assertEqual(6, len(entries),
                         'three asides and three replacements kept')
        self.assertEqual([], self._files(), 'no write across runs')

    def test_uncertain_ownership_preserves_scratch(self):
        """An unrecordable anchor refuses the staging and the
        ownership of the empty scratch stays uncertain: it is
        preserved, never deleted."""
        dest = self._dest()
        proxy = _AnchorFailsOs()
        with mock.patch.object(candidate, 'os', proxy):
            with self.assertRaises(candidate.ExportError) as caught:
                candidate.export_candidate(dest)
        self.assertIn('anchor missing', str(caught.exception))
        notes = list(getattr(caught.exception, '__notes__', []))
        self.assertTrue(any('ownership uncertain' in n for n in notes),
                        notes)
        self.assertFalse(os.path.exists(dest), 'nothing published')
        entries = self._prefix_entries()
        self.assertEqual(1, len(entries), 'uncertain scratch kept')
        scratch = os.path.join(self.base, entries[0])
        self.assertEqual([], os.listdir(scratch), 'scratch stayed empty')
        self.assertEqual([], self._files(), 'refused before any write')

    def test_recovery_two_identical_trees_and_manifest(self):
        """After a refused swap, two clean exports recover into
        byte-identical 29-file trees matching the actual manifest;
        the refused attempt's entries stay preserved."""
        failed = self._dest('product-fail')
        with mock.patch.object(
                candidate, '_open_dir_rel',
                _early_swap_os(candidate._open_dir_rel,
                               'product-fail', marker=FOREIGN)):
            with self.assertRaises(candidate.ExportError):
                candidate.export_candidate(failed)
        self.assertFalse(os.path.exists(failed))
        self.assertEqual(2, len(self._prefix_entries()),
                         'refused attempt preserved')
        first = self._dest('product-a')
        second = self._dest('product-b')
        report_a = candidate.export_candidate(first)
        report_b = candidate.export_candidate(second)
        manifest = sorted(list(candidate.MODULES) + list(candidate.TESTS)
                          + list(candidate.BASELINE)
                          + list(candidate.FIXTURES))
        self.assertEqual(29, len(manifest))
        self.assertEqual(manifest, report_a['paths'])
        self.assertEqual(report_a, report_b)
        self.assertEqual(29, report_a['counts']['total'])
        tree_a = self._tree(first)
        tree_b = self._tree(second)
        self.assertEqual(29, len(tree_a))
        self.assertEqual(tree_a, tree_b, 'trees byte-identical')
        self.assertEqual(manifest, sorted(tree_a),
                         'manifest matches the real tree')
        self.assertEqual(2, len(self._prefix_entries()),
                         'only the preserved attempt entries remain')

    def test_recovered_export_product_suite_passes_in_isolation(self):
        """The tree recovered after a refused swap runs its own
        product suite in isolation with a clean exit."""
        failed = self._dest('product-fail')
        with mock.patch.object(
                candidate, '_open_dir_rel',
                _early_swap_os(candidate._open_dir_rel,
                               'product-fail')):
            with self.assertRaises(candidate.ExportError):
                candidate.export_candidate(failed)
        dest = self._dest('product')
        report = candidate.export_candidate(dest)
        self.assertNotIn('candidate.py', report['paths'])
        self.assertNotIn('test_candidate.py', report['paths'])
        done = subprocess.run(
            [sys.executable, '-B', '-m', 'unittest', 'discover',
             '-s', '.', '-p', 'test_*.py', '-q'],
            cwd=dest, capture_output=True, text=True)
        self.assertEqual(done.returncode, 0, done.stdout + done.stderr)
        self.assertIn('OK', done.stderr)
        self.assertEqual([], list(_iter_pycache(dest)),
                         'isolated run leaves no bytecode')
        self.assertEqual(2, len(self._prefix_entries()),
                         'no scratch leak from the recovered run')


def _iter_pycache(dest):
    for root, _dirs, names in os.walk(dest):
        if '__pycache__' in names or '__pycache__' in root:
            yield root


if __name__ == '__main__':
    unittest.main()
