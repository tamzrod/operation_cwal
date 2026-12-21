#!/usr/bin/env python3
"""Disposable-fixture regression tests for the V3 default (V3-P002-M06).

Every test installs/renders into a fresh, unrelated local Git repository
(temporary directory, local bare origin) or inspects documentation in this
checkout. No real downstream repository is touched. Covers: V3 default
selection for new packages, bare-prompt router selection, preservation of
explicit V1/V2 and unfinished version pins (refusal, never auto-migration),
documentation alignment with the installed default, no authority escalation
and no active-state overwrite in any tested path.
"""

import os
import shutil
import subprocess
import sys
import tempfile
import unittest
from pathlib import Path

TESTS_DIR = Path(__file__).resolve().parent
BUNDLE_DIR = TESTS_DIR.parent
REPO_ROOT = BUNDLE_DIR.parent
INSTALL = BUNDLE_DIR / "install.py"
RENDER = BUNDLE_DIR / "render.py"
SOURCE_REPO = "tamzrod/operation_cwal"
ARMED_TOKENS = ("ARMED_AUTONOMOUS", "OWNER_AUTHORIZED")

V2_STATE = """# CWAL V2 State
Version: 2
Package ID: DOWN-P001
Status: TASK_IN_PROGRESS
Execution: ARMED_AUTONOMOUS
Checkpoint: 7
Target repository: owner/downstream
Branch: main
Trusted upstream: origin/main
## CURRENT
Task: DOWN-001-RETRY
Status: IN_PROGRESS
"""


def run_git(cwd, *args):
    result = subprocess.run(["git", "-C", str(cwd), *args], capture_output=True, text=True)
    assert result.returncode == 0, f"git {args} failed: {result.stderr}"
    return result.stdout.strip()


def make_fixture(root, name="fixture"):
    fixture = Path(root) / name
    fixture.mkdir(parents=True)
    run_git(fixture, "init", "-q")
    run_git(fixture, "symbolic-ref", "HEAD", "refs/heads/main")
    run_git(fixture, "config", "user.name", "Test")
    run_git(fixture, "config", "user.email", "test@example.invalid")
    origin = Path(root) / f"{name}-origin.git"
    subprocess.run(["git", "init", "--bare", str(origin)], capture_output=True, check=True)
    run_git(fixture, "remote", "add", "origin", str(origin))
    return fixture


def run_install(command, target, package_id="DOWN-P001"):
    argv = [sys.executable, str(INSTALL), command,
            "--bundle-dir", str(BUNDLE_DIR), "--source-root", str(REPO_ROOT),
            "--target", str(target)]
    if command == "install":
        argv += ["--package-id", package_id]
    return subprocess.run(argv, capture_output=True, text=True)


def run_render(target, package_id="DOWN-P001"):
    argv = [sys.executable, str(RENDER), "--bundle-dir", str(BUNDLE_DIR),
            "--source-root", str(REPO_ROOT), "--target", str(target),
            "--package-id", package_id]
    return subprocess.run(argv, capture_output=True, text=True)


def snapshot(root):
    """Map every file under root to its bytes (for preservation checks)."""
    out = {}
    for path in sorted(Path(root).rglob("*")):
        if path.is_file() and ".git" not in path.relative_to(root).parts:
            out[str(path.relative_to(root))] = path.read_bytes()
    return out


class DefaultSelectionTest(unittest.TestCase):
    def setUp(self):
        self.tmp = Path(tempfile.mkdtemp(prefix="cwal-m06-"))
        self.addCleanup(shutil.rmtree, self.tmp, ignore_errors=True)

    def assertRejected(self, result, fragment=None):
        self.assertEqual(result.returncode, 2,
                         f"expected rejection, got {result.returncode}\n"
                         f"{result.stdout}\n{result.stderr}")
        self.assertIn("REJECTED:", result.stderr)
        if fragment:
            self.assertIn(fragment, result.stderr)

    def assertV3Default(self, fixture):
        agents = (fixture / "AGENTS.md").read_text()
        # Bare prompt selects the correct router for a V3-default target.
        self.assertIn("For `operation cwal`, read only `versions/v3/ROUTER.md`", agents)
        self.assertTrue((fixture / "versions/v3/ROUTER.md").is_file())
        state = (fixture / "workflow/v3/state.md").read_text()
        self.assertIn("Version: 3", state)
        self.assertIn("Execution: NONE", state)
        # No authority escalation: nothing armed is rendered in state or
        # governance assets. versions/v3/ROUTER.md is excluded per the M03
        # contract (it descriptively names the armed execution mode; the
        # renderer's validate_governance applies the same exclusion).
        for rel, data in snapshot(fixture).items():
            if rel.endswith(".md") and rel != "versions/v3/ROUTER.md":
                text = data.decode("utf-8")
                for token in ARMED_TOKENS:
                    self.assertNotIn(token, text, f"{rel} carries {token}")

    def test_install_selects_v3_default(self):
        fixture = make_fixture(self.tmp)
        result = run_install("install", fixture)
        self.assertEqual(result.returncode, 0, result.stderr)
        self.assertIn("INSTALLED", result.stdout)
        self.assertV3Default(fixture)

    def test_render_selects_v3_default(self):
        fixture = make_fixture(self.tmp)
        result = run_render(fixture)
        self.assertEqual(result.returncode, 0, result.stderr)
        self.assertIn("RENDERED", result.stdout)
        self.assertV3Default(fixture)

    def test_no_authority_escalation_and_user_files_preserved(self):
        fixture = make_fixture(self.tmp)
        (fixture / "USER.md").write_text("# project rules\nkeep me\n")
        before = snapshot(fixture)
        result = run_install("install", fixture)
        self.assertEqual(result.returncode, 0, result.stderr)
        self.assertEqual((fixture / "USER.md").read_bytes(), before["USER.md"])
        for token in ARMED_TOKENS:
            self.assertNotIn(token, (fixture / "AGENTS.md").read_text())
            self.assertNotIn(token, (fixture / "README.md").read_text())


class VersionPinPreservationTest(unittest.TestCase):
    def setUp(self):
        self.tmp = Path(tempfile.mkdtemp(prefix="cwal-m06-pin-"))
        self.addCleanup(shutil.rmtree, self.tmp, ignore_errors=True)

    def assertRejected(self, result, fragment=None):
        self.assertEqual(result.returncode, 2,
                         f"expected rejection, got {result.returncode}\n"
                         f"{result.stdout}\n{result.stderr}")
        self.assertIn("REJECTED:", result.stderr)
        if fragment:
            self.assertIn(fragment, result.stderr)

    def test_v2_package_pin_preserved(self):
        fixture = make_fixture(self.tmp)
        (fixture / "workflow/v2").mkdir(parents=True)
        (fixture / "workflow/v2/state.md").write_text(V2_STATE)
        before = snapshot(fixture)
        result = run_install("install", fixture)
        self.assertRejected(result, "explicit V2 package pin")
        self.assertEqual(snapshot(fixture), before)  # preserved byte-for-byte
        self.assertFalse((fixture / "workflow/v3").exists())
        self.assertFalse((fixture / "AGENTS.md").exists())

    def test_committed_v2_state_refused(self):
        fixture = make_fixture(self.tmp)
        (fixture / "workflow/v2").mkdir(parents=True)
        (fixture / "workflow/v2/state.md").write_text(V2_STATE)
        run_git(fixture, "add", "-A")
        run_git(fixture, "commit", "-qm", "V2 package baseline")
        os.remove(fixture / "workflow/v2/state.md")  # HEAD still carries it
        result = run_install("install", fixture)
        self.assertRejected(result, "committed V2 package pin")

    def test_v1_v2_bundle_pins_preserved(self):
        fixture = make_fixture(self.tmp)
        (fixture / "versions/v1").mkdir(parents=True)
        (fixture / "versions/v1/README.md").write_text("# V1 snapshot\n")
        (fixture / "versions/v2").mkdir(parents=True)
        (fixture / "versions/v2/README.md").write_text("# V2 specification\n")
        before = snapshot(fixture)
        result = run_install("install", fixture)
        self.assertRejected(result, "explicit V1/V2 governance bundle pin")
        self.assertEqual(snapshot(fixture), before)

    def test_unfinished_migration_pin_refused(self):
        fixture = make_fixture(self.tmp)
        backup = fixture / ".cwal/migration/1/files"
        backup.mkdir(parents=True)
        (backup / "state.md").write_text("# interrupted migration\n")
        before = snapshot(fixture)
        result = run_install("install", fixture)
        self.assertRejected(result, "unresolved migration backups")
        self.assertEqual(snapshot(fixture), before)

    def test_migration_record_pin_refused(self):
        fixture = make_fixture(self.tmp)
        (fixture / ".cwal").mkdir(parents=True)
        (fixture / ".cwal/migration.json").write_text('{"record_version": 1}\n')
        before = snapshot(fixture)
        result = run_install("install", fixture)
        self.assertRejected(result, "migration record")
        self.assertEqual(snapshot(fixture), before)

    def test_update_refuses_when_v2_pin_appears(self):
        fixture = make_fixture(self.tmp)
        self.assertEqual(run_install("install", fixture).returncode, 0)
        v3_state_before = (fixture / "workflow/v3/state.md").read_bytes()
        (fixture / "workflow/v2").mkdir(parents=True)
        (fixture / "workflow/v2/state.md").write_text(V2_STATE)
        result = run_install("update", fixture)
        self.assertRejected(result, "explicit V2 package pin")
        # No active-state overwrite: the installed V3 state is untouched.
        self.assertEqual((fixture / "workflow/v3/state.md").read_bytes(), v3_state_before)

    def test_repeat_install_refuses_when_v2_pin_appears(self):
        fixture = make_fixture(self.tmp)
        self.assertEqual(run_install("install", fixture).returncode, 0)
        (fixture / "workflow/v2").mkdir(parents=True)
        (fixture / "workflow/v2/state.md").write_text(V2_STATE)
        result = run_install("install", fixture)
        self.assertRejected(result, "explicit V2 package pin")


class DocumentationAlignmentTest(unittest.TestCase):
    def test_root_readme_aligned_with_installed_default(self):
        readme = (REPO_ROOT / "README.md").read_text()
        self.assertIn("**Default for new packages: Version 3**", readme)
        self.assertIn("never auto-migrated", readme)
        self.assertNotIn("`use CWAL v2` (default)", readme)

    def test_root_agents_aligned_with_installed_default(self):
        agents = (REPO_ROOT / "AGENTS.md").read_text()
        self.assertIn("V3 is the default governance for newly initialized "
                      "downstream packages", agents)
        self.assertIn("never auto-migrated", agents)

    def test_runtime_readme_aligned_with_installed_default(self):
        readme = (REPO_ROOT / "runtime/v3/README.md").read_text()
        self.assertIn("installs V3 as the default governance for newly "
                      "initialized downstream packages", readme)

    def test_rendered_templates_declare_v3_default(self):
        agents = (BUNDLE_DIR / "templates/AGENTS.md").read_text()
        readme = (BUNDLE_DIR / "templates/README.md").read_text()
        self.assertIn("V3 is the default governance for this package", agents)
        self.assertIn("never auto-migrated", agents)
        self.assertIn("V3 is the default governance for newly initialized packages",
                      readme)


if __name__ == "__main__":
    unittest.main(verbosity=2)