"""E31 combined publication and cleanup regression tests.

E29 publication identity and E30 stage-acquisition cleanup are
combined here in one disposable fixture against the real
export_candidate(destination) path: a real no-replace renameat2
runs inside the wrapper after a staging swap; a parent renamed
during the acquisition window is cleaned from its new location;
foreign entries and competing destinations are preserved; a
refused export recovers into two byte-identical 29-file exports;
the published files are independently verified byte for byte
against the allowlisted sources and the isolated product tree;
descriptors and scratch do not leak across failure and success;
and the report carries the exclusions and limits. Test-only
unit; excluded from the export allowlist like the exporter.
"""
import errno
import os
import tempfile
import unittest
from pathlib import Path
from unittest import mock

import candidate


class CombinedPublicationCleanupTests(unittest.TestCase):
    """E29 identity bound to E30 cleanup in one export fixture."""

    def setUp(self):
        tmp = tempfile.TemporaryDirectory(prefix='e31-combined-')
        self.addCleanup(tmp.cleanup)
        self.base = Path(tmp.name)
        self.dest = self.base / 'product'

    def _scratch_names(self, directory=None):
        directory = directory or self.base
        return sorted(p.name for p in directory.iterdir()
                      if p.name.startswith(candidate.STAGE_PREFIX))

    def _fd_count(self):
        try:
            return len(os.listdir('/proc/self/fd'))
        except FileNotFoundError:
            return None

    @staticmethod
    def _emfile(parent_fd, name):
        raise OSError(errno.EMFILE, 'Too many open files')

    def test_real_publish_after_staging_swap_refused_foreign_kept(self):
        # The genuine staged tree is moved aside and a foreign
        # directory takes its name; the real no-replace publisher
        # must refuse at the boundary instead of returning a
        # 29-file success. The foreign entry is preserved, the
        # moved-aside tree survives and no descriptor leaks.
        real = candidate._publish_function()
        self.assertIsNotNone(real)
        before = self._fd_count()

        def publish(olddirfd, oldpath, newdirfd, newpath, flags):
            os.rename(oldpath, 'aside', src_dir_fd=olddirfd,
                      dst_dir_fd=olddirfd)
            os.mkdir(oldpath, 0o700, dir_fd=olddirfd)
            holder = os.open(oldpath, os.O_RDONLY | os.O_DIRECTORY,
                             dir_fd=olddirfd)
            try:
                candidate._write_rel(holder, 'foreign.txt', b'foreign')
            finally:
                os.close(holder)
            return real(olddirfd, oldpath, newdirfd, newpath, flags)

        with mock.patch.object(candidate, '_publish_function',
                               lambda: publish):
            with self.assertRaises(candidate.ExportError) as caught:
                candidate.export_candidate(self.dest)
        self.assertIn('publish source identity refused',
                      str(caught.exception))
        self.assertFalse(self.dest.exists())
        names = self._scratch_names()
        self.assertEqual(1, len(names), 'foreign entry must be preserved')
        self.assertEqual((self.base / names[0] / 'foreign.txt')
                         .read_bytes(), b'foreign')
        self.assertTrue((self.base / 'aside' / 'boundary.py').is_file())
        after = self._fd_count()
        if before is not None and after is not None:
            self.assertLessEqual(after, before)
        self.assertIsNone(candidate._PUBLISH_BIND.get())

    def test_parent_rename_acquisition_failure_cleans_moved_parent(self):
        # A parent renamed mid-acquisition leaves the owned empty
        # scratch behind in the moved parent; cleanup follows the
        # pinned descriptor, the primary EMFILE surfaces unnoted
        # and no target is created.
        parent = self.base / 'parent'
        parent.mkdir()
        dest = parent / 'product'
        moved = self.base / 'moved'
        before = self._fd_count()

        def rename_then_emfile(parent_fd, name):
            os.rename(str(parent), str(moved))
            raise OSError(errno.EMFILE, 'Too many open files')

        with mock.patch.object(candidate, '_open_dir_rel',
                               rename_then_emfile):
            with self.assertRaises(OSError) as caught:
                candidate.export_candidate(dest)
        self.assertEqual(errno.EMFILE, caught.exception.errno)
        self.assertEqual([], list(getattr(caught.exception, '__notes__',
                                          [])))
        self.assertFalse(parent.exists())
        self.assertTrue(moved.is_dir())
        self.assertEqual([], self._scratch_names(moved))
        self.assertFalse(dest.exists())
        after = self._fd_count()
        if before is not None and after is not None:
            self.assertLessEqual(after, before)

    def test_destination_contention_preserved_and_scratch_cleaned(self):
        # A competing entry planted at the destination just before
        # the real rename is refused by RENAME_NOREPLACE and kept
        # byte for byte; the genuine staged tree is cleaned and
        # the bind context is cleared.
        real = candidate._publish_function()

        def publish(olddirfd, oldpath, newdirfd, newpath, flags):
            (self.base / newpath).write_bytes(b'competing\x00bytes')
            return real(olddirfd, oldpath, newdirfd, newpath, flags)

        with mock.patch.object(candidate, '_publish_function',
                               lambda: publish):
            with self.assertRaises(candidate.ExportError) as caught:
                candidate.export_candidate(self.dest)
        self.assertIn('raced target refused', str(caught.exception))
        self.assertEqual((self.base / 'product').read_bytes(),
                         b'competing\x00bytes')
        self.assertEqual([], self._scratch_names())
        self.assertIsNone(candidate._PUBLISH_BIND.get())

    def test_post_publish_swap_refused_trees_preserved(self):
        # The real publisher succeeds, then the wrapper swaps the
        # published target for a foreign entry; the final
        # verification against the pinned tree refuses success,
        # preserves the foreign entry and the published tree, and
        # leaks no scratch from the renamed-away staging name.
        real = candidate._publish_function()

        def publish(olddirfd, oldpath, newdirfd, newpath, flags):
            real(olddirfd, oldpath, newdirfd, newpath, flags)
            os.rename(newpath, 'published-aside', src_dir_fd=newdirfd,
                      dst_dir_fd=newdirfd)
            os.mkdir(newpath, 0o700, dir_fd=newdirfd)
            holder = os.open(newpath, os.O_RDONLY | os.O_DIRECTORY,
                             dir_fd=newdirfd)
            try:
                candidate._write_rel(holder, 'foreign.txt', b'foreign')
            finally:
                os.close(holder)

        with mock.patch.object(candidate, '_publish_function',
                               lambda: publish):
            with self.assertRaises(candidate.ExportError) as caught:
                candidate.export_candidate(self.dest)
        self.assertIn('published target identity refused',
                      str(caught.exception))
        self.assertEqual((self.dest / 'foreign.txt').read_bytes(),
                         b'foreign')
        self.assertTrue((self.base / 'published-aside' / 'boundary.py')
                        .is_file())
        self.assertEqual([], self._scratch_names())
        self.assertIsNone(candidate._PUBLISH_BIND.get())

    def test_recovery_two_byte_identical_29_file_exports(self):
        # After a refused export the exporter recovers: two clean
        # exports to fresh destinations both publish the whole
        # 29-file tree and are byte-identical to each other and to
        # the allowlist plan; no scratch survives anywhere.
        real = candidate._publish_function()

        def contested(olddirfd, oldpath, newdirfd, newpath, flags):
            (self.base / newpath).write_text('competing')
            return real(olddirfd, oldpath, newdirfd, newpath, flags)

        with mock.patch.object(candidate, '_publish_function',
                               lambda: contested):
            with self.assertRaises(candidate.ExportError):
                candidate.export_candidate(self.dest)
        first = self.base / 'first'
        second = self.base / 'second'
        report_a = candidate.export_candidate(first)
        report_b = candidate.export_candidate(second)
        self.assertEqual(29, report_a['counts']['total'])
        self.assertEqual(29, report_b['counts']['total'])
        expected = sorted(rel for rel, _ in candidate._plan())
        self.assertEqual(expected, report_a['paths'])
        self.assertEqual(report_a['paths'], report_b['paths'])
        self.assertEqual(expected,
                         sorted(str(p.relative_to(first))
                                for p in first.rglob('*')
                                if p.is_file()))
        for rel in expected:
            self.assertEqual((first / rel).read_bytes(),
                             (second / rel).read_bytes(), rel)
        self.assertEqual([], self._scratch_names())

    def test_published_files_independently_verified_and_isolated(self):
        # The published tree is checked independently: every file
        # matches its allowlisted source byte for byte (only the
        # documented boundary relocation differs), the tree is
        # isolated from exporter, exporter tests, caches, git and
        # workflow state, and the report carries the exact
        # exclusions and limits.
        report = candidate.export_candidate(self.dest)
        plan = sorted(rel for rel, _ in candidate._plan())
        self.assertEqual(plan, report['paths'])
        self.assertEqual(29, len(report['paths']))
        self.assertEqual({'modules': len(candidate.MODULES),
                          'tests': len(candidate.TESTS),
                          'baseline': len(candidate.BASELINE),
                          'fixtures': len(candidate.FIXTURES),
                          'total': 29}, report['counts'])
        published = sorted(str(p.relative_to(self.dest))
                           for p in self.dest.rglob('*') if p.is_file())
        self.assertEqual(plan, published)
        for rel, src in candidate._plan():
            data = src.read_bytes()
            if rel == candidate.BOUNDARY:
                old = candidate.BOUNDARY_OLD.encode()
                self.assertEqual(1, data.count(old))
                data = data.replace(old, candidate.BOUNDARY_NEW.encode())
            self.assertEqual(data, (self.dest / rel).read_bytes(), rel)
        for name in candidate.SELF_EXCLUDED:
            self.assertFalse((self.dest / name).exists())
        for name in ('test_publish_identity.py', 'test_stage_acquire.py',
                     'test_export_combined.py', '__pycache__', '.git',
                     'workflow'):
            self.assertFalse((self.dest / name).exists(), name)
        self.assertEqual(sorted(candidate.SELF_EXCLUDED) + ['__pycache__'],
                         report['exclusions'])
        self.assertEqual(candidate.LIMITS, report['limits'])
        self.assertEqual([], self._scratch_names())
        self.assertIsNone(candidate._PUBLISH_BIND.get())

    def test_descriptor_and_scratch_cleanup_across_failure_success(self):
        # An injected EMFILE failure in the acquisition window is
        # followed by a genuine success: descriptors return to
        # baseline, no scratch survives the failure or the success
        # and the bind context stays cleared.
        before = self._fd_count()
        with mock.patch.object(candidate, '_open_dir_rel', self._emfile):
            with self.assertRaises(OSError) as caught:
                candidate.export_candidate(self.dest)
        self.assertEqual(errno.EMFILE, caught.exception.errno)
        self.assertEqual([], self._scratch_names())
        self.assertFalse(self.dest.exists())
        report = candidate.export_candidate(self.dest)
        self.assertEqual(29, report['counts']['total'])
        after = self._fd_count()
        if before is not None and after is not None:
            self.assertLessEqual(after, before)
        self.assertEqual([], self._scratch_names())
        self.assertIsNone(candidate._PUBLISH_BIND.get())


if __name__ == '__main__':
    unittest.main()