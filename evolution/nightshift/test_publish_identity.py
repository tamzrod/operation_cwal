"""E29 publication identity tests.

The staged tree must be the only source the exporter can
publish: the rename is bound to the owned private staging
directory by a pinned (device, inode) identity verified at the
actual publication boundary, and the final target is verified
against that pinned tree before success. A swapped, missing,
linked or flag-substituted source is refused, foreign entries
and competing destinations are preserved, unverified entries
are never deleted, and genuine success still publishes the
whole 29-file tree. Test-only unit; excluded from the export
allowlist like the exporter itself.
"""
import os
import stat
import tempfile
import unittest
from pathlib import Path
from unittest.mock import patch

import candidate


class PublishIdentityTests(unittest.TestCase):
    """CP28 false-success regressions and success controls."""

    def setUp(self):
        tmp = tempfile.TemporaryDirectory(prefix='e29-identity-')
        self.addCleanup(tmp.cleanup)
        self.base = Path(tmp.name)
        self.dest = self.base / 'product'

    def _scratch_names(self, directory=None):
        directory = directory or self.base
        return sorted(p.name for p in directory.iterdir()
                      if p.name.startswith(candidate.STAGE_PREFIX))

    def _identity_of(self, path):
        info = os.stat(str(path))
        return (info.st_dev, info.st_ino)

    def _swap_with_foreign(self, real, marker=b'foreign'):
        """Move the staged tree aside and plant a foreign
        directory under the staging name before the real call."""
        def publish(olddirfd, oldpath, newdirfd, newpath, flags):
            os.rename(oldpath, 'aside', src_dir_fd=olddirfd,
                      dst_dir_fd=olddirfd)
            os.mkdir(oldpath, 0o700, dir_fd=olddirfd)
            holder = os.open(oldpath, os.O_RDONLY | os.O_DIRECTORY,
                             dir_fd=olddirfd)
            try:
                candidate._write_rel(holder, 'foreign.txt', marker)
            finally:
                os.close(holder)
            return real(olddirfd, oldpath, newdirfd, newpath, flags)

        return publish

    def test_swapped_staged_tree_refused_not_false_success(self):
        # CP28 regression: the staged tree is moved aside and a
        # foreign directory takes its name; the real publisher
        # must refuse instead of returning a 29-file success for
        # the replacement. The foreign entry is preserved and
        # the moved-aside tree is untouched.
        real = candidate._publish_function()
        self.assertIsNotNone(real)
        with patch.object(candidate, '_publish_function',
                          lambda: self._swap_with_foreign(real)):
            with self.assertRaises(candidate.ExportError) as caught:
                candidate.export_candidate(self.dest)
        self.assertIn('publish source identity refused',
                      str(caught.exception))
        self.assertFalse(self.dest.exists())
        name = self._scratch_names()[0]
        self.assertEqual((self.base / name / 'foreign.txt').read_bytes(),
                         b'foreign')
        self.assertTrue((self.base / 'aside' / 'boundary.py').is_file())

    def test_missing_source_refused(self):
        # The staging entry is removed before the real publisher
        # runs; publication must fail closed without success.
        real = candidate._publish_function()
        seen = []

        def publish(olddirfd, oldpath, newdirfd, newpath, flags):
            seen.append(oldpath)
            os.rename(oldpath, 'gone', src_dir_fd=olddirfd,
                      dst_dir_fd=olddirfd)
            return real(olddirfd, oldpath, newdirfd, newpath, flags)

        with patch.object(candidate, '_publish_function',
                          lambda: publish):
            with self.assertRaises(candidate.ExportError) as caught:
                candidate.export_candidate(self.dest)
        self.assertIn('publish source unusable', str(caught.exception))
        self.assertEqual(len(seen), 1)
        self.assertFalse(self.dest.exists())
        self.assertEqual(self._scratch_names(), [])

    def test_linked_source_refused(self):
        # A symlink at the staging name pointing at a foreign
        # directory is not the pinned tree; publication is
        # refused and the link plus foreign content survive.
        real = candidate._publish_function()
        elsewhere = self.base / 'elsewhere'
        elsewhere.mkdir()
        (elsewhere / 'keep.txt').write_text('keep')

        def publish(olddirfd, oldpath, newdirfd, newpath, flags):
            os.rename(oldpath, 'aside', src_dir_fd=olddirfd,
                      dst_dir_fd=olddirfd)
            os.symlink('aside', oldpath, dir_fd=olddirfd)
            return real(olddirfd, oldpath, newdirfd, newpath, flags)

        with patch.object(candidate, '_publish_function',
                          lambda: publish):
            with self.assertRaises(candidate.ExportError) as caught:
                candidate.export_candidate(self.dest)
        # The link entry is not the pinned directory tree.
        self.assertIn('publish source not a directory',
                      str(caught.exception))
        self.assertFalse(self.dest.exists())
        self.assertEqual((self.base / 'elsewhere' / 'keep.txt')
                         .read_text(), 'keep')
        self.assertTrue((self.base / 'aside' / 'boundary.py').is_file())

    def test_destination_contention_still_refused(self):
        # The existing no-replace contract is preserved: a
        # competing entry at the destination is refused and
        # preserved even though the source is the genuine
        # pinned tree.
        real = candidate._publish_function()

        def publish(olddirfd, oldpath, newdirfd, newpath, flags):
            (self.base / newpath).write_text('competing')
            return real(olddirfd, oldpath, newdirfd, newpath, flags)

        with patch.object(candidate, '_publish_function',
                          lambda: publish):
            with self.assertRaises(candidate.ExportError) as caught:
                candidate.export_candidate(self.dest)
        self.assertIn('raced target refused', str(caught.exception))
        self.assertEqual(self.dest.read_text(), 'competing')
        self.assertEqual(self._scratch_names(), [])

    def test_genuine_success_publishes_pinned_tree(self):
        # Success control: an unmodified wrapper publishes the
        # whole tree; the target directory is the very inode of
        # the staged tree captured before the rename.
        real = candidate._publish_function()
        captured = []

        def publish(olddirfd, oldpath, newdirfd, newpath, flags):
            info = os.stat(oldpath, dir_fd=olddirfd,
                           follow_symlinks=False)
            captured.append((info.st_dev, info.st_ino))
            self.assertTrue(stat.S_ISDIR(info.st_mode))
            return real(olddirfd, oldpath, newdirfd, newpath, flags)

        with patch.object(candidate, '_publish_function',
                          lambda: publish):
            report = candidate.export_candidate(self.dest)
        self.assertEqual(report['counts']['total'], 29)
        self.assertEqual(len(report['paths']), 29)
        self.assertEqual(self._identity_of(self.dest), captured[0])
        self.assertTrue((self.dest / 'boundary.py').is_file())
        self.assertFalse((self.dest / 'foreign.txt').exists())
        self.assertEqual(self._scratch_names(), [])
        self.assertIsNone(candidate._PUBLISH_BIND.get())

    def test_flag_substitution_refused_at_boundary(self):
        # A wrapper that relaxes RENAME_NOREPLACE cannot reach
        # the syscall: the seam itself is refused at the
        # publication boundary.
        real = candidate._publish_function()

        def publish(olddirfd, oldpath, newdirfd, newpath, flags):
            (self.base / newpath).write_text('competing')
            return real(olddirfd, oldpath, newdirfd, newpath, 0)

        with patch.object(candidate, '_publish_function',
                          lambda: publish):
            with self.assertRaises(candidate.ExportError) as caught:
                candidate.export_candidate(self.dest)
        self.assertIn('publish seam substitution refused',
                      str(caught.exception))
        self.assertEqual(self.dest.read_text(), 'competing')
        self.assertEqual(self._scratch_names(), [])

    def test_post_publish_swap_refused_by_final_verification(self):
        # The real publisher succeeds, then the wrapper swaps
        # the published target for a foreign directory; the
        # final verification against the pinned tree refuses
        # success and preserves the foreign entry.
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

        with patch.object(candidate, '_publish_function',
                          lambda: publish):
            with self.assertRaises(candidate.ExportError) as caught:
                candidate.export_candidate(self.dest)
        self.assertIn('published target identity refused',
                      str(caught.exception))
        self.assertEqual((self.dest / 'foreign.txt').read_bytes(),
                         b'foreign')
        self.assertTrue((self.base / 'published-aside'
                         / 'boundary.py').is_file())
        self.assertIsNone(candidate._PUBLISH_BIND.get())

    def test_bind_context_cleared_after_failure(self):
        # The scoped context variable is cleaned up in finally
        # after a refused publication, not left armed.
        real = candidate._publish_function()

        def publish(olddirfd, oldpath, newdirfd, newpath, flags):
            raise candidate.PublishError(2, 'injected')

        with patch.object(candidate, '_publish_function',
                          lambda: publish):
            with self.assertRaises(candidate.ExportError):
                candidate.export_candidate(self.dest)
        self.assertIsNone(candidate._PUBLISH_BIND.get())

    def test_unbound_seam_call_still_works(self):
        # The five-argument publisher seam is preserved: outside
        # a bound export the real publisher still renames
        # relative to directory descriptors.
        real = candidate._publish_function()
        parent_fd = os.open(str(self.base), os.O_RDONLY
                            | os.O_DIRECTORY)
        try:
            os.mkdir('unbound-src', dir_fd=parent_fd)
            real(parent_fd, 'unbound-src', parent_fd, 'unbound-dst',
                 candidate.RENAME_NOREPLACE)
        finally:
            os.close(parent_fd)
        self.assertTrue((self.base / 'unbound-dst').is_dir())
        self.assertFalse((self.base / 'unbound-src').exists())


if __name__ == '__main__':
    unittest.main()
