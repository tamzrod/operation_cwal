"""E32 staging-ownership acceptance regressions for the candidate.

CP31 ``_make_staging`` anchored the created entry with a
creation-time stat, but then accepted whatever ``_open_dir_rel``
returned and pinned *that* descriptor's identity as the staging
identity. A directory swapped in before the real open was
therefore adopted as owned: the export could publish a tree
carrying foreign content while reporting the plan's 29 paths, or
a later cleanup could delete the foreign marker when a competing
target blocked publication.

E32 fails closed instead: the anchor must exist, the opened
descriptor and the current entry must both carry the anchored
identity, and the accepted staging must be empty. A replacement
is never adopted, and only verified owned empty scratch is ever
removed.

These tests reproduce both CP31 failures at the export boundary
(marker preserved, no false success), plus missing anchor,
descriptor identity mismatch, unexpected contents, descriptor
stability and genuine success controls. Offline only: disposable
fixtures, no network, no branches.
"""
import errno
import os
import tempfile
import unittest
from unittest import mock

import candidate


def _plant(parent_fd, name, marker=b'foreign\n'):
    """Replace the entry at ``name`` with a foreign-marked dir."""
    os.rmdir(name, dir_fd=parent_fd)
    os.mkdir(name, 0o700, dir_fd=parent_fd)
    child = os.open(name, os.O_RDONLY | os.O_DIRECTORY,
                    dir_fd=parent_fd)
    try:
        candidate._write_rel(child, 'foreign.txt', marker)
    finally:
        os.close(child)


def _swap_then_open(parent_fd, name):
    """CP31 repro: swap the fresh staging before the real open."""
    _plant(parent_fd, name)
    return os.open(name, os.O_RDONLY | os.O_DIRECTORY
                   | os.O_NOFOLLOW, dir_fd=parent_fd)


def _swap_empty_then_open(parent_fd, name):
    """Swap for an empty foreign directory (identity mismatch)."""
    os.rmdir(name, dir_fd=parent_fd)
    os.mkdir(name, 0o700, dir_fd=parent_fd)
    return os.open(name, os.O_RDONLY | os.O_DIRECTORY
                   | os.O_NOFOLLOW, dir_fd=parent_fd)


class _NoStatOs:
    """Namespace proxy whose stat always fails (missing anchor)."""

    def __getattr__(self, name):
        return getattr(os, name)

    def stat(self, *args, **kwargs):
        raise OSError(errno.EIO, 'injected stat failure')


class _SwapAfterMkdirOs:
    """Proxy whose mkdir plants foreign content right after the
    staging entry is created, inside the mkdir-to-anchor window."""

    def __init__(self):
        pass

    def __getattr__(self, name):
        return getattr(os, name)

    def mkdir(self, name, mode, dir_fd):
        os.mkdir(name, mode, dir_fd=dir_fd)
        if name.startswith(candidate.STAGE_PREFIX):
            _plant(dir_fd, name)


class AcquisitionOwnershipTests(unittest.TestCase):
    """Unit-level injections against ``_make_staging``."""

    def setUp(self):
        tmp = tempfile.TemporaryDirectory(prefix='e32-own-')
        self.addCleanup(tmp.cleanup)
        self.base = tmp.name
        self.pfd = os.open(self.base, os.O_RDONLY | os.O_DIRECTORY)
        self.addCleanup(os.close, self.pfd)

    def _scratch(self):
        return sorted(n for n in os.listdir(self.base)
                      if n.startswith(candidate.STAGE_PREFIX))

    def _fd_count(self):
        try:
            return len(os.listdir('/proc/self/fd'))
        except FileNotFoundError:
            return None

    def test_swap_with_foreign_marker_refused(self):
        """CP31 repro 1: a marked swap before open is never adopted."""
        with mock.patch.object(candidate, '_open_dir_rel',
                               _swap_then_open):
            with self.assertRaises(candidate.ExportError) as caught:
                candidate._make_staging(self.pfd)
        self.assertIn('identity mismatch', str(caught.exception))
        scratch = self._scratch()
        self.assertEqual(1, len(scratch), 'replacement preserved')
        with open(os.path.join(self.base, scratch[0],
                               'foreign.txt'), 'rb') as f:
            self.assertEqual(b'foreign\n', f.read())

    def test_swap_empty_replacement_refused_no_fd_growth(self):
        """A foreign empty directory mismatches the anchor; fds close."""
        before = self._fd_count()
        with mock.patch.object(candidate, '_open_dir_rel',
                               _swap_empty_then_open):
            with self.assertRaises(candidate.ExportError) as caught:
                candidate._make_staging(self.pfd)
        self.assertIn('identity mismatch', str(caught.exception))
        self.assertEqual(1, len(self._scratch()),
                         'replacement preserved')
        after = self._fd_count()
        if before is not None and after is not None:
            self.assertLessEqual(after, before)

    def test_missing_anchor_fails_closed(self):
        """Without a creation-time anchor the staging is refused."""
        with mock.patch.object(candidate, 'os', _NoStatOs()):
            with self.assertRaises(candidate.ExportError) as caught:
                candidate._make_staging(self.pfd)
        self.assertIn('anchor missing', str(caught.exception))
        self.assertEqual(1, len(self._scratch()),
                         'unverified scratch preserved')
        notes = list(getattr(caught.exception, '__notes__', []))
        self.assertTrue(any('unverifiable' in n for n in notes), notes)

    def test_unexpected_contents_refused(self):
        """A populated entry is refused even when its identity
        anchors cleanly, and its content is preserved."""
        with mock.patch.object(candidate, 'os', _SwapAfterMkdirOs()):
            with self.assertRaises(candidate.ExportError) as caught:
                candidate._make_staging(self.pfd)
        self.assertIn('contents unexpected', str(caught.exception))
        scratch = self._scratch()
        self.assertEqual(1, len(scratch), 'populated scratch kept')
        with open(os.path.join(self.base, scratch[0],
                               'foreign.txt'), 'rb') as f:
            self.assertEqual(b'foreign\n', f.read())
        notes = list(getattr(caught.exception, '__notes__', []))
        self.assertTrue(any('removal refused' in n for n in notes),
                        notes)

    def test_genuine_acquisition_identity_stable(self):
        """A clean acquisition pins exactly the anchored identity."""
        staging = candidate._make_staging(self.pfd)
        try:
            name, descriptor, identity = staging
            view = os.fstat(descriptor)
            self.assertEqual((view.st_dev, view.st_ino), identity)
            entry = os.stat(name, dir_fd=self.pfd,
                            follow_symlinks=False)
            self.assertEqual((entry.st_dev, entry.st_ino), identity)
            candidate._write_rel(descriptor, 'payload.txt', b'ok\n')
        finally:
            failures = []
            candidate._cleanup_scratch(self.pfd, staging, failures)
        self.assertEqual([], failures)
        self.assertEqual([], self._scratch())


class ExportOwnershipTests(unittest.TestCase):
    """Both CP31 reproductions and controls at the export boundary."""

    def setUp(self):
        tmp = tempfile.TemporaryDirectory(prefix='e32-export-')
        self.addCleanup(tmp.cleanup)
        self.base = tmp.name
        self.dest = os.path.join(self.base, 'product')

    def _scratch_dirs(self):
        return sorted(n for n in os.listdir(self.base)
                      if n.startswith(candidate.STAGE_PREFIX))

    def _marker_paths(self):
        found = []
        for root, _dirs, files in os.walk(self.base):
            for name in files:
                if name == 'foreign.txt':
                    found.append(os.path.join(root, name))
        return found

    def test_export_reproduction_marker_survives_refusal(self):
        """CP31 repro 1: the swapped marked staging is refused and
        its marker preserved; no tree is published."""
        with mock.patch.object(candidate, '_open_dir_rel',
                               _swap_then_open):
            with self.assertRaises(candidate.ExportError) as caught:
                candidate.export_candidate(self.dest)
        self.assertIn('refused', str(caught.exception))
        self.assertFalse(os.path.exists(self.dest),
                         'no published target')
        markers = self._marker_paths()
        self.assertEqual(1, len(markers), 'foreign marker preserved')
        with open(markers[0], 'rb') as f:
            self.assertEqual(b'foreign\n', f.read())

    def test_export_reproduction_raced_target_keeps_marker(self):
        """CP31 repro 2: with a competing target blocking publication
        the marker and the competitor both survive untouched."""
        real_open = candidate._open_dir_rel
        state = {'swapped': False}

        def swap_and_contend(parent_fd, name):
            if not state['swapped']:
                state['swapped'] = True
                _plant(parent_fd, name)
                os.mkdir('product', dir_fd=parent_fd)
                child = os.open('product', os.O_RDONLY
                                | os.O_DIRECTORY, dir_fd=parent_fd)
                try:
                    candidate._write_rel(child, 'keep.txt',
                                         b'competing\n')
                finally:
                    os.close(child)
            return real_open(parent_fd, name)

        with mock.patch.object(candidate, '_open_dir_rel',
                               swap_and_contend):
            with self.assertRaises(candidate.ExportError):
                candidate.export_candidate(self.dest)
        self.assertEqual(1, len(self._marker_paths()),
                         'foreign marker preserved')
        with open(os.path.join(self.dest, 'keep.txt'), 'rb') as f:
            self.assertEqual(b'competing\n', f.read())

    def test_export_genuine_success_control(self):
        """The clean export still publishes every planned path."""
        report = candidate.export_candidate(self.dest)
        expected = sorted(list(candidate.MODULES) + list(candidate.TESTS)
                          + list(candidate.BASELINE)
                          + list(candidate.FIXTURES))
        self.assertEqual(report['paths'], expected)
        self.assertEqual(report['counts']['total'], len(expected))
        actual = sorted(os.path.relpath(os.path.join(root, name),
                                        self.dest)
                        for root, _dirs, files in os.walk(self.dest)
                        for name in files)
        self.assertEqual(expected, actual)
        self.assertEqual([], self._scratch_dirs(), 'no scratch leaks')


if __name__ == '__main__':
    unittest.main()