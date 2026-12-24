"""E30 stage-acquisition cleanup regressions for the V3-P004 candidate.

``_make_staging`` mkdirs the private scratch entry against the pinned
parent descriptor, anchors its identity with a creation-time stat and
then opens and pins it with ``_open_dir_rel`` plus ``os.fstat``. E30
fixes the CP28 leak where any failure inside that window abandoned
the open descriptor or the private scratch entry under the parent.

These tests inject each failure at the exact window and verify:

* no scratch entry survives a failed acquisition it verifiably owns;
* entries not verifiably owned (replaced, uncertain, not removable)
  are preserved, with the cleanup outcome surfaced beside the
  primary failure as a note;
* open descriptors do not grow across repeated failures;
* a later acquisition succeeds normally afterwards.

Offline only: disposable fixtures, no network, no branches.
"""
import errno
import os
import tempfile
import unittest
from pathlib import Path
from unittest import mock

import candidate


def _emfile(parent_fd, name):
    """Injected EMFILE at the exact ``_open_dir_rel`` window."""
    raise OSError(errno.EMFILE, "Too many open files")


class ScratchInjectionTests(unittest.TestCase):
    """E30 injection battery for the staging acquisition window."""

    def setUp(self):
        tmp = tempfile.TemporaryDirectory(prefix="e30-acquire-")
        self.addCleanup(tmp.cleanup)
        self.base = Path(tmp.name)
        self.source = self.base / "source"
        self.source.mkdir()
        self.pfd = os.open(str(self.source), os.O_RDONLY | os.O_DIRECTORY)
        self.addCleanup(os.close, self.pfd)

    def _scratch_names(self, directory):
        return sorted(n for n in os.listdir(str(directory))
                      if n.startswith(candidate.STAGE_PREFIX))

    def _fd_count(self):
        try:
            return len(os.listdir("/proc/self/fd"))
        except FileNotFoundError:
            return None

    def _notes(self, exc):
        return list(getattr(exc, "__notes__", []))

    def test_emfile_on_open_removes_scratch(self):
        """CP28 repro: EMFILE at _open_dir_rel leaves neither fd nor scratch."""
        before = self._fd_count()
        with mock.patch.object(candidate, "_open_dir_rel", _emfile):
            with self.assertRaises(OSError) as caught:
                candidate._make_staging(self.pfd)
        self.assertEqual(errno.EMFILE, caught.exception.errno)
        self.assertEqual([], self._scratch_names(self.source))
        self.assertEqual([], self._notes(caught.exception))
        after = self._fd_count()
        if before is not None and after is not None:
            self.assertLessEqual(after, before)

    def test_fstat_error_closes_descriptor_and_removes_scratch(self):
        """An fstat error after a successful open leaks nothing."""
        before = self._fd_count()

        def failing_fstat(fd):
            raise OSError(errno.EIO, "injected fstat error")

        with mock.patch.object(candidate.os, "fstat", failing_fstat):
            with self.assertRaises(OSError) as caught:
                candidate._make_staging(self.pfd)
        self.assertEqual(errno.EIO, caught.exception.errno)
        self.assertEqual([], self._scratch_names(self.source))
        after = self._fd_count()
        if before is not None and after is not None:
            self.assertLessEqual(after, before)

    def test_renamed_parent_scratch_cleaned_from_moved_parent(self):
        """A parent renamed mid-window is cleaned from its new location."""
        moved = self.base / "moved"

        def rename_then_emfile(parent_fd, name):
            os.rename(str(self.source), str(moved))
            raise OSError(errno.EMFILE, "Too many open files")

        with mock.patch.object(candidate, "_open_dir_rel",
                              rename_then_emfile):
            with self.assertRaises(OSError) as caught:
                candidate._make_staging(self.pfd)
        self.assertFalse(self.source.exists())
        self.assertTrue(moved.is_dir())
        self.assertEqual([], self._scratch_names(moved))
        self.assertEqual([], self._notes(caught.exception))
    def test_empty_replacement_entry_preserved(self):
        """An entry replacing our scratch after anchoring is kept."""
        original_mkdir = os.mkdir

        def replace_then_emfile(parent_fd, name):
            os.rmdir(name, dir_fd=parent_fd)
            original_mkdir(name, 0o700, dir_fd=parent_fd)
            raise OSError(errno.EMFILE, "Too many open files")

        with mock.patch.object(candidate, "_open_dir_rel",
                              replace_then_emfile):
            with self.assertRaises(OSError) as caught:
                candidate._make_staging(self.pfd)
        scratch = self._scratch_names(self.source)
        self.assertEqual(1, len(scratch), "replacement must be preserved")
        self.assertTrue(os.path.isdir(self.source / scratch[0]))
        notes = self._notes(caught.exception)
        self.assertTrue(any("replaced" in n for n in notes), notes)

    def test_populated_replacement_preserved(self):
        """A replacement carrying foreign content is preserved intact."""
        original_mkdir = os.mkdir

        def replace_populated_then_emfile(parent_fd, name):
            os.rmdir(name, dir_fd=parent_fd)
            original_mkdir(name, 0o700, dir_fd=parent_fd)
            child = os.open(name, os.O_RDONLY | os.O_DIRECTORY,
                            dir_fd=parent_fd)
            try:
                candidate._write_rel(child, "planted.txt", b"foreign\n")
            finally:
                os.close(child)
            raise OSError(errno.EMFILE, "Too many open files")

        with mock.patch.object(candidate, "_open_dir_rel",
                              replace_populated_then_emfile):
            with self.assertRaises(OSError):
                candidate._make_staging(self.pfd)
        scratch = self._scratch_names(self.source)
        self.assertEqual(1, len(scratch))
        with open(self.source / scratch[0] / "planted.txt", "rb") as f:
            self.assertEqual(b"foreign\n", f.read())

    def test_file_replacement_preserved(self):
        """A file entry replacing the scratch directory is preserved."""
        def replace_with_file_then_emfile(parent_fd, name):
            os.rmdir(name, dir_fd=parent_fd)
            fd = os.open(name, os.O_WRONLY | os.O_CREAT | os.O_NOFOLLOW,
                         0o600, dir_fd=parent_fd)
            try:
                os.write(fd, b"not a directory\n")
            finally:
                os.close(fd)
            raise OSError(errno.EMFILE, "Too many open files")

        with mock.patch.object(candidate, "_open_dir_rel",
                              replace_with_file_then_emfile):
            with self.assertRaises(OSError) as caught:
                candidate._make_staging(self.pfd)
        scratch = self._scratch_names(self.source)
        self.assertEqual(1, len(scratch))
        self.assertTrue((self.source / scratch[0]).is_file())
        notes = self._notes(caught.exception)
        self.assertTrue(any("replaced" in n for n in notes), notes)

    def test_foreign_planting_blocks_removal_with_note(self):
        """Foreign entries planted in the window block cleanup; noted."""
        def plant_then_emfile(parent_fd, name):
            child = os.open(name, os.O_RDONLY | os.O_DIRECTORY,
                            dir_fd=parent_fd)
            try:
                candidate._write_rel(child, "planted.txt", b"planted\n")
            finally:
                os.close(child)
            raise OSError(errno.EMFILE, "Too many open files")

        with mock.patch.object(candidate, "_open_dir_rel", plant_then_emfile):
            with self.assertRaises(OSError) as caught:
                candidate._make_staging(self.pfd)
        scratch = self._scratch_names(self.source)
        self.assertEqual(1, len(scratch), "non-empty scratch must be kept")
        with open(self.source / scratch[0] / "planted.txt", "rb") as f:
            self.assertEqual(b"planted\n", f.read())
        notes = self._notes(caught.exception)
        self.assertTrue(any("removal refused" in n for n in notes), notes)

    def test_parent_readonly_refusal_noted_and_scratch_kept(self):
        """When rmdir fails (EACCES), the scratch is kept and noted."""
        def chmod_then_emfile(parent_fd, name):
            os.chmod(str(self.source), 0o500)
            raise OSError(errno.EMFILE, "Too many open files")

        try:
            with mock.patch.object(candidate, "_open_dir_rel",
                                  chmod_then_emfile):
                with self.assertRaises(OSError) as caught:
                    candidate._make_staging(self.pfd)
        finally:
            os.chmod(str(self.source), 0o700)
        self.assertEqual(1, len(self._scratch_names(self.source)),
                         "refused removal kept")
        notes = self._notes(caught.exception)
        self.assertTrue(any("removal refused" in n for n in notes), notes)

    def test_unverifiable_ownership_keeps_scratch(self):
        """If the ownership stat fails, the entry is preserved with a note."""
        real_stat = os.stat
        calls = []

        def flaky_stat(*args, **kwargs):
            calls.append(1)
            if len(calls) > 1:
                raise OSError(errno.EIO, "injected stat error")
            return real_stat(*args, **kwargs)

        with mock.patch.object(candidate.os, "stat", flaky_stat):
            with mock.patch.object(candidate, "_open_dir_rel", _emfile):
                with self.assertRaises(OSError) as caught:
                    candidate._make_staging(self.pfd)
        self.assertEqual(1, len(self._scratch_names(self.source)),
                         "unverifiable entry must be preserved")
        notes = self._notes(caught.exception)
        self.assertTrue(any("unverifiable" in n for n in notes), notes)

    def test_entry_already_removed_is_silent(self):
        """If the entry vanished before cleanup, nothing is noted."""
        def remove_then_emfile(parent_fd, name):
            os.rmdir(name, dir_fd=parent_fd)
            raise OSError(errno.EMFILE, "Too many open files")

        with mock.patch.object(candidate, "_open_dir_rel",
                              remove_then_emfile):
            with self.assertRaises(OSError) as caught:
                candidate._make_staging(self.pfd)
        self.assertEqual([], self._scratch_names(self.source))
        self.assertEqual([], self._notes(caught.exception),
                         "vanished entry must be silent")

    def test_repeated_failures_no_descriptor_growth(self):
        """Repeated EMFILE failures do not grow open descriptors."""
        before = self._fd_count()
        for _ in range(8):
            with mock.patch.object(candidate, "_open_dir_rel", _emfile):
                with self.assertRaises(OSError):
                    candidate._make_staging(self.pfd)
        after = self._fd_count()
        if before is not None and after is not None:
            self.assertEqual(before, after, "descriptors must not grow")
        self.assertEqual([], self._scratch_names(self.source))

    def test_normal_acquisition_after_failures(self):
        """After injected failures, a normal acquisition works."""
        for _ in range(3):
            with mock.patch.object(candidate, "_open_dir_rel", _emfile):
                with self.assertRaises(OSError):
                    candidate._make_staging(self.pfd)
        staging = candidate._make_staging(self.pfd)
        try:
            candidate._write_rel(staging[1], "payload.txt", b"ok\n")
            with open(self.source / staging[0] / "payload.txt", "rb") as f:
                self.assertEqual(b"ok\n", f.read())
        finally:
            failures = []
            candidate._cleanup_scratch(self.pfd, staging, failures)
        self.assertEqual([], failures)
        self.assertEqual([], self._scratch_names(self.source))


class ExportTests(unittest.TestCase):
    """Export-level injections and their success/failure controls."""

    def setUp(self):
        tmp = tempfile.TemporaryDirectory(prefix="e30-export-")
        self.addCleanup(tmp.cleanup)
        self.base = Path(tmp.name)
        self.dest = self.base / "product"

    def _scratch_names(self, directory):
        return sorted(n for n in os.listdir(str(directory))
                      if n.startswith(candidate.STAGE_PREFIX))

    def test_emfile_survives_export_candidate(self):
        """EMFILE in the acquisition window leaks nothing through export."""
        with mock.patch.object(candidate, "_open_dir_rel", _emfile):
            with self.assertRaises(OSError) as caught:
                candidate.export_candidate(self.dest)
        self.assertEqual(errno.EMFILE, caught.exception.errno)
        self.assertEqual([], self._scratch_names(self.base))
        self.assertFalse(self.dest.exists())
        self.assertEqual([], list(getattr(caught.exception, "__notes__", [])))

    def test_renamed_parent_via_export(self):
        """A destination parent renamed mid-window is cleaned in place."""
        parent = self.base / "parent"
        parent.mkdir()
        dest = parent / "product"
        moved = self.base / "moved"

        def rename_then_emfile(parent_fd, name):
            os.rename(str(parent), str(moved))
            raise OSError(errno.EMFILE, "Too many open files")

        with mock.patch.object(candidate, "_open_dir_rel",
                              rename_then_emfile):
            with self.assertRaises(OSError) as caught:
                candidate.export_candidate(dest)
        self.assertEqual(errno.EMFILE, caught.exception.errno)
        self.assertFalse(parent.exists())
        self.assertTrue(moved.is_dir())
        self.assertEqual([], self._scratch_names(moved))
        self.assertFalse(dest.exists())

    def test_export_success_control(self):
        """Normal export still succeeds end to end with 29 paths."""
        report = candidate.export_candidate(self.dest)
        expected = sorted(list(candidate.MODULES) + list(candidate.TESTS)
                          + list(candidate.BASELINE)
                          + list(candidate.FIXTURES))
        self.assertEqual(report['paths'], expected)
        self.assertEqual(29, report['counts']['total'])
        actual = sorted(str(p.relative_to(self.dest))
                        for p in self.dest.rglob('*') if p.is_file())
        self.assertEqual(expected, actual)
        for name in candidate.SELF_EXCLUDED:
            self.assertFalse((self.dest / name).exists())
        self.assertEqual([], self._scratch_names(self.base))

    def test_publish_failure_control(self):
        """A publish failure leaves no scratch and reports publication."""
        def publish(olddirfd, oldpath, newdirfd, newpath, flags):
            raise candidate.PublishError(errno.EACCES, "injected")

        with mock.patch.object(candidate, "_publish_function",
                               lambda: publish):
            with self.assertRaises(candidate.ExportError) as caught:
                candidate.export_candidate(self.dest)
        self.assertIn("publication failed", str(caught.exception))
        self.assertFalse(self.dest.exists())
        self.assertEqual([], self._scratch_names(self.base))


if __name__ == "__main__":
    unittest.main()
