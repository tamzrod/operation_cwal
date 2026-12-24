"""Fixture-only tests for the E05 hook upgrade and rollback checks.

Every test runs against disposable temporary fixtures only: synthetic
state text, synthetic push protocol lines and synthetic hook directories.
No installed hook is read or written, no live Git config is touched and
no network is used.
"""

import hashlib
import json
import os
import stat
import tempfile
import unittest
from pathlib import Path

import hooks

SHA_A = "a" * 40
SHA_B = "b" * 40
BRANCH = "v3-evolution-01"
ENROLLED = "refs/heads/" + BRANCH


def state_text(branch=BRANCH, package="V3-P004", task=None, upstream=None,
               scope="V3-ROAD-005; significant findings"):
    task = task or package + "-EVOLUTION"
    upstream = "origin/" + branch if upstream is None else upstream
    return (
        "# CWAL V3 evolution state\n"
        "Version: 3\n"
        f"Package ID: {package}\n"
        f"Branch: {branch}\n"
        f"Trusted upstream: {upstream}\n"
        "Target repository: tamzrod/operation_cwal\n"
        f"Scope: {scope}\n"
        "Status: TASK_IN_PROGRESS\n"
        "\n"
        "## CURRENT\n"
        f"Task: {task}\n"
        f"Task record: workflow/v3/tasks/{task}.md\n"
        "Status: IN_PROGRESS\n"
    )


def push_line(target=ENROLLED, old=SHA_A, tip=SHA_B, ref="refs/heads/" + BRANCH):
    return f"{ref} {tip} {target} {old}"


class FixtureCase(unittest.TestCase):
    def setUp(self):
        self._tmp = tempfile.TemporaryDirectory()
        self.addCleanup(self._tmp.cleanup)
        self.root = Path(self._tmp.name).resolve()
        self.hooks_dir = self.root / "hooks"
        self.hooks_dir.mkdir()

    def expected(self, name, root=None, branch=BRANCH):
        root = self.root if root is None else root
        return hooks.hook_script(root, branch, name, self.hooks_dir.resolve())

    def read(self, name):
        return (self.hooks_dir / name).read_bytes()


class IdentityTests(FixtureCase):
    def test_identity_valid(self):
        self.assertEqual(
            hooks.identity(state_text()),
            ("tamzrod/operation_cwal", "V3-P004", BRANCH, "V3-ROAD-005",
             "workflow/v3/tasks/V3-P004-EVOLUTION.md"))

    def test_enrolled_ref(self):
        self.assertEqual(hooks.enrolled_ref(state_text()), ENROLLED)

    def test_identity_rejects_wrong_upstream(self):
        with self.assertRaises(hooks.HooksError):
            hooks.identity(state_text(upstream="origin/other-branch"))

    def test_identity_rejects_missing_upstream(self):
        text = state_text().replace("Trusted upstream: origin/" + BRANCH
                                    + "\n", "")
        with self.assertRaises(hooks.HooksError):
            hooks.identity(text)

    def test_identity_rejects_degenerate_branch(self):
        for branch in ("-refs/heads/x", "refs/heads/" + BRANCH):
            with self.subTest(branch=branch):
                with self.assertRaises(hooks.HooksError):
                    hooks.identity(state_text(branch=branch,
                                              upstream="origin/x"))

    def test_identity_rejects_task_mismatch(self):
        with self.assertRaises(hooks.HooksError):
            hooks.identity(state_text(task="V3-P999-EVOLUTION"))

    def test_identity_rejects_ambiguous_current(self):
        text = state_text() + "\n## CURRENT\nTask: V3-P004-EVOLUTION\n"
        with self.assertRaises(hooks.HooksError):
            hooks.identity(text)

    def test_identity_rejects_bad_scope(self):
        with self.assertRaises(hooks.HooksError):
            hooks.identity(state_text(scope="V3-ROAD-"))


class GuardTests(FixtureCase):
    def test_parse_push_line_valid(self):
        self.assertEqual(hooks.parse_push_line(push_line()),
                         ("refs/heads/" + BRANCH, SHA_B, ENROLLED, SHA_A))

    def test_parse_push_line_rejects_malformed(self):
        for bad in ("only three sha_a sha_b", push_line(tip="xyz"),
                    push_line(old=""), push_line() + " extra"):
            with self.subTest(bad=bad):
                with self.assertRaises(hooks.HooksError):
                    hooks.parse_push_line(bad)

    def test_old_guard_accepts_enrolled_target(self):
        self.assertEqual(hooks.old_guard(push_line(), ENROLLED), "accept")

    def test_old_guard_silently_skips_wrong_target(self):
        line = push_line(target="refs/heads/other")
        self.assertEqual(hooks.old_guard(line, ENROLLED), "skip")

    def test_corrected_guard_rejects_wrong_target(self):
        with self.assertRaises(hooks.WrongTargetError):
            hooks.corrected_guard(push_line(target="refs/heads/other"),
                                  ENROLLED)

    def test_corrected_guard_rejects_stale_baseline(self):
        with self.assertRaises(hooks.StaleBaselineError):
            hooks.corrected_guard(push_line(old=hooks.ZERO), ENROLLED)
        with self.assertRaises(hooks.StaleBaselineError):
            hooks.corrected_guard(push_line(tip=hooks.ZERO), ENROLLED)

    def test_corrected_guard_accepts_enrolled_target(self):
        self.assertEqual(hooks.corrected_guard(push_line(), ENROLLED),
                         "accept")

    def test_compare_exposes_exact_divergence(self):
        lines = [push_line(),
                 push_line(target="refs/heads/other"),
                 push_line(old=hooks.ZERO),
                 push_line(tip=hooks.ZERO)]
        rows = hooks.compare(lines, ENROLLED)
        self.assertEqual(
            [(row[1], row[2]) for row in rows],
            [("accept", "accept"), ("skip", "reject:WrongTargetError"),
             ("accept", "reject:StaleBaselineError"),
             ("accept", "reject:StaleBaselineError")])


class InstallTests(FixtureCase):
    def test_install_creates_both_hooks_byte_exact(self):
        created = hooks.install(self.hooks_dir, self.root, BRANCH)
        self.assertEqual(created, ["pre-commit", "pre-push"])
        for name in hooks.MANAGED:
            self.assertEqual(self.read(name), self.expected(name))
            mode = stat.S_IMODE(os.stat(self.hooks_dir / name).st_mode)
            self.assertEqual(mode, hooks.MODE)

    def test_install_is_idempotent(self):
        hooks.install(self.hooks_dir, self.root, BRANCH)
        before = {name: self.read(name) for name in hooks.MANAGED}
        self.assertEqual(hooks.install(self.hooks_dir, self.root, BRANCH), [])
        self.assertEqual({name: self.read(name) for name in hooks.MANAGED},
                         before)

    def test_install_refuses_unknown_existing_file(self):
        (self.hooks_dir / "mystery").write_text("x")
        with self.assertRaises(hooks.HooksError):
            hooks.install(self.hooks_dir, self.root, BRANCH)
        self.assertEqual(sorted(p.name for p in self.hooks_dir.iterdir()),
                         ["mystery"])

    def test_install_refuses_unknown_hook_content(self):
        (self.hooks_dir / "pre-push").write_text("#!/bin/sh\nold\n")
        with self.assertRaises(hooks.HooksError):
            hooks.install(self.hooks_dir, self.root, BRANCH)
        self.assertEqual(self.read("pre-push"), b"#!/bin/sh\nold\n")

    def test_install_refuses_symlinked_hook(self):
        target = self.root / "outside"
        target.write_text("#!/bin/sh\n")
        os.symlink(target, self.hooks_dir / "pre-commit")
        with self.assertRaises(hooks.HooksError):
            hooks.install(self.hooks_dir, self.root, BRANCH)
        self.assertEqual(target.read_text(), "#!/bin/sh\n")


class UpgradeRollbackTests(FixtureCase):
    def setUp(self):
        super().setUp()
        self.old_root = self.root / "old"
        self.old_root.mkdir()
        hooks.install(self.hooks_dir, self.old_root, BRANCH)
        self.old_bytes = {name: self.read(name) for name in hooks.MANAGED}

    def test_upgrade_snapshots_then_replaces(self):
        new_root = self.root / "new"
        new_root.mkdir()
        backed, written = hooks.upgrade(self.hooks_dir, new_root, BRANCH)
        self.assertEqual(backed, ("pre-commit", "pre-push"))
        self.assertEqual(written, ("pre-commit", "pre-push"))
        for name in hooks.MANAGED:
            self.assertEqual(self.read(name),
                             hooks.hook_script(new_root, BRANCH, name,
                                               self.hooks_dir.resolve()))
        receipt = json.loads(
            (self.hooks_dir / hooks.BACKUP_DIR / hooks.RECEIPT).read_text())
        for name in hooks.MANAGED:
            self.assertEqual(receipt[name]["sha256"],
                             hashlib.sha256(
                                 self.old_bytes[name]).hexdigest())

    def test_rollback_is_byte_exact_and_removes_backup(self):
        new_root = self.root / "new"
        new_root.mkdir()
        hooks.upgrade(self.hooks_dir, new_root, BRANCH)
        hooks.rollback(self.hooks_dir)
        self.assertEqual({name: self.read(name) for name in hooks.MANAGED},
                         self.old_bytes)
        self.assertFalse((self.hooks_dir / hooks.BACKUP_DIR).exists())
        self.assertEqual(sorted(p.name for p in self.hooks_dir.iterdir()),
                         ["pre-commit", "pre-push"])

    def test_rollback_refuses_missing_backup(self):
        with self.assertRaises(hooks.HooksError):
            hooks.rollback(self.hooks_dir)
        self.assertEqual({name: self.read(name) for name in hooks.MANAGED},
                         self.old_bytes)

    def test_rollback_refuses_partial_backup(self):
        new_root = self.root / "new"
        new_root.mkdir()
        hooks.upgrade(self.hooks_dir, new_root, BRANCH)
        (self.hooks_dir / hooks.BACKUP_DIR / "pre-push").unlink()
        with self.assertRaises(hooks.HooksError):
            hooks.rollback(self.hooks_dir)
        self.assertEqual({name: self.read(name) for name in hooks.MANAGED},
                         {name: hooks.hook_script(new_root, BRANCH, name,
                                                  self.hooks_dir.resolve())
                          for name in hooks.MANAGED})
        self.assertTrue((self.hooks_dir / hooks.BACKUP_DIR).is_dir())

    def test_rollback_refuses_tampered_backup(self):
        new_root = self.root / "new"
        new_root.mkdir()
        hooks.upgrade(self.hooks_dir, new_root, BRANCH)
        backup = self.hooks_dir / hooks.BACKUP_DIR
        (backup / "pre-commit").write_bytes(b"tampered")
        before = {name: self.read(name) for name in hooks.MANAGED}
        with self.assertRaises(hooks.HooksError):
            hooks.rollback(self.hooks_dir)
        self.assertEqual({name: self.read(name) for name in hooks.MANAGED},
                         before)

    def test_rollback_refuses_unknown_backup_file(self):
        new_root = self.root / "new"
        new_root.mkdir()
        hooks.upgrade(self.hooks_dir, new_root, BRANCH)
        (self.hooks_dir / hooks.BACKUP_DIR / "extra").write_text("x")
        with self.assertRaises(hooks.HooksError):
            hooks.rollback(self.hooks_dir)

    def backup_bytes(self, name):
        return (self.hooks_dir / hooks.BACKUP_DIR / name).read_bytes()

    def test_rollback_refuses_hook_edited_after_upgrade(self):
        new_root = self.root / "new"
        new_root.mkdir()
        hooks.upgrade(self.hooks_dir, new_root, BRANCH)
        for name in hooks.MANAGED:
            with self.subTest(name=name):
                path = self.hooks_dir / name
                original = path.read_bytes()
                edited = original + b"# local edit\n"
                path.write_bytes(edited)
                with self.assertRaises(hooks.HooksError):
                    hooks.rollback(self.hooks_dir)
                self.assertEqual(path.read_bytes(), edited)
                for other in hooks.MANAGED:
                    if other != name:
                        self.assertEqual(self.read(other),
                                         hooks.hook_script(
                                             new_root, BRANCH, other,
                                             self.hooks_dir.resolve()))
                for other in hooks.MANAGED:
                    self.assertEqual(self.backup_bytes(other),
                                     self.old_bytes[other])
                path.write_bytes(original)

    def test_rollback_refuses_missing_hook_after_upgrade(self):
        new_root = self.root / "new"
        new_root.mkdir()
        hooks.upgrade(self.hooks_dir, new_root, BRANCH)
        (self.hooks_dir / "pre-push").unlink()
        with self.assertRaises(hooks.HooksError):
            hooks.rollback(self.hooks_dir)
        self.assertEqual(self.read("pre-commit"),
                         hooks.hook_script(new_root, BRANCH, "pre-commit",
                                           self.hooks_dir.resolve()))
        self.assertTrue((self.hooks_dir / hooks.BACKUP_DIR).is_dir())
        self.assertEqual(self.backup_bytes("pre-push"),
                         self.old_bytes["pre-push"])

    def test_rollback_refuses_symlinked_hook_after_upgrade(self):
        new_root = self.root / "new"
        new_root.mkdir()
        hooks.upgrade(self.hooks_dir, new_root, BRANCH)
        outside = self.root / "outside"
        outside.write_text("#!/bin/sh\n")
        path = self.hooks_dir / "pre-commit"
        path.unlink()
        os.symlink(outside, path)
        with self.assertRaises(hooks.HooksError):
            hooks.rollback(self.hooks_dir)
        self.assertTrue(path.is_symlink())
        self.assertEqual(outside.read_text(), "#!/bin/sh\n")
        self.assertTrue((self.hooks_dir / hooks.BACKUP_DIR).is_dir())
        self.assertEqual(self.backup_bytes("pre-commit"),
                         self.old_bytes["pre-commit"])

    def test_rollback_refuses_unknown_file_after_upgrade(self):
        new_root = self.root / "new"
        new_root.mkdir()
        hooks.upgrade(self.hooks_dir, new_root, BRANCH)
        (self.hooks_dir / "stray").write_text("x")
        with self.assertRaises(hooks.HooksError):
            hooks.rollback(self.hooks_dir)
        self.assertEqual((self.hooks_dir / "stray").read_text(), "x")
        self.assertTrue((self.hooks_dir / hooks.BACKUP_DIR).is_dir())

    def test_rollback_refuses_missing_expected_digests(self):
        new_root = self.root / "new"
        new_root.mkdir()
        hooks.upgrade(self.hooks_dir, new_root, BRANCH)
        before = {name: self.read(name) for name in hooks.MANAGED}
        (self.hooks_dir / hooks.BACKUP_DIR / hooks.EXPECTED).unlink()
        with self.assertRaises(hooks.HooksError):
            hooks.rollback(self.hooks_dir)
        self.assertEqual({name: self.read(name) for name in hooks.MANAGED},
                         before)
        self.assertTrue((self.hooks_dir / hooks.BACKUP_DIR).is_dir())

    def test_rollback_refuses_corrupt_expected_digests(self):
        new_root = self.root / "new"
        new_root.mkdir()
        hooks.upgrade(self.hooks_dir, new_root, BRANCH)
        before = {name: self.read(name) for name in hooks.MANAGED}
        (self.hooks_dir / hooks.BACKUP_DIR / hooks.EXPECTED).write_text(
            "not json")
        with self.assertRaises(hooks.HooksError):
            hooks.rollback(self.hooks_dir)
        self.assertEqual({name: self.read(name) for name in hooks.MANAGED},
                         before)
        self.assertTrue((self.hooks_dir / hooks.BACKUP_DIR).is_dir())

    def test_clean_rollback_then_reinstall_and_reupgrade(self):
        new_root = self.root / "new"
        new_root.mkdir()
        hooks.upgrade(self.hooks_dir, new_root, BRANCH)
        hooks.rollback(self.hooks_dir)
        self.assertEqual({name: self.read(name) for name in hooks.MANAGED},
                         self.old_bytes)
        self.assertEqual(
            hooks.install(self.hooks_dir, self.old_root, BRANCH), [])
        self.assertEqual({name: self.read(name) for name in hooks.MANAGED},
                         self.old_bytes)
        hooks.upgrade(self.hooks_dir, new_root, BRANCH)
        hooks.rollback(self.hooks_dir)
        self.assertEqual({name: self.read(name) for name in hooks.MANAGED},
                         self.old_bytes)
        self.assertFalse((self.hooks_dir / hooks.BACKUP_DIR).exists())

    def test_upgrade_refuses_stale_backup(self):
        new_root = self.root / "new"
        new_root.mkdir()
        hooks.upgrade(self.hooks_dir, new_root, BRANCH)
        before = {name: self.read(name) for name in hooks.MANAGED}
        with self.assertRaises(hooks.HooksError):
            hooks.upgrade(self.hooks_dir, new_root, BRANCH)
        self.assertEqual({name: self.read(name) for name in hooks.MANAGED},
                         before)

    def test_upgrade_refuses_incomplete_install(self):
        (self.hooks_dir / "pre-push").unlink()
        with self.assertRaises(hooks.HooksError):
            hooks.upgrade(self.hooks_dir, self.root, BRANCH)
        self.assertFalse((self.hooks_dir / hooks.BACKUP_DIR).exists())

    def test_upgrade_refuses_unknown_existing_file(self):
        (self.hooks_dir / "stray").write_text("x")
        with self.assertRaises(hooks.HooksError):
            hooks.upgrade(self.hooks_dir, self.root, BRANCH)
        self.assertFalse((self.hooks_dir / hooks.BACKUP_DIR).exists())


class StateDrivenTests(FixtureCase):
    def test_enrolled_ref_from_state_gates_push_lines(self):
        enrolled = hooks.enrolled_ref(state_text())
        rows = hooks.compare([push_line(),
                              push_line(target="refs/heads/other")],
                             enrolled)
        self.assertEqual([row[2] for row in rows],
                         ["accept", "reject:WrongTargetError"])

    def test_state_upstream_must_be_exact(self):
        with self.assertRaises(hooks.HooksError):
            hooks.enrolled_ref(state_text(upstream="https://example/"
                                          + BRANCH))


if __name__ == "__main__":
    unittest.main()
