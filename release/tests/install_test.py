#!/usr/bin/env python3
"""Disposable-fixture regression tests for the V3 installer (M04).

Every test installs/updates/rolls back into a fresh, unrelated local Git
repository (temporary directory, local bare origin). No real downstream
repository is touched. Covers: first install, idempotent repeat, repair of
missing managed files, upgrade between pinned versions, same-version
no-op, conflict refusal (user-modified and unmanaged content), tampered and
incomplete bundle rejection, partial-failure restore, rollback, and
preservation of user files.
"""

import json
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
SOURCE_REPO = "tamzrod/operation_cwal"


def run_git(cwd, *args):
    result = subprocess.run(["git", "-C", str(cwd), *args], capture_output=True, text=True)
    assert result.returncode == 0, f"git {args} failed: {result.stderr}"
    return result.stdout.strip()


def make_fixture(root, name="fixture"):
    fixture = Path(root) / name
    fixture.mkdir(parents=True)
    run_git(fixture, "init")
    run_git(fixture, "symbolic-ref", "HEAD", "refs/heads/main")
    origin = Path(root) / f"{name}-origin.git"
    subprocess.run(["git", "init", "--bare", str(origin)], capture_output=True, check=True)
    run_git(fixture, "remote", "add", "origin", str(origin))
    return fixture


def run_install(command, target, bundle_dir=BUNDLE_DIR, source_root=REPO_ROOT,
                package_id="V3-P001", env=None):
    argv = [sys.executable, str(Path(bundle_dir) / "install.py"), command,
            "--bundle-dir", str(bundle_dir), "--source-root", str(source_root),
            "--target", str(target)]
    if command == "install":
        argv += ["--package-id", package_id]
    return subprocess.run(argv, capture_output=True, text=True,
                          env={**os.environ, **(env or {})})


def bundle_copy(root, name):
    bundle = Path(root) / name
    shutil.copytree(BUNDLE_DIR, bundle,
                    ignore=shutil.ignore_patterns("tests", "__pycache__"))
    return bundle


def upgraded_bundle(root, version="0.2.0", name="bundle-v2"):
    bundle = bundle_copy(root, name)
    manifest_path = bundle / "bundle.json"
    manifest = json.loads(manifest_path.read_text())
    manifest["bundle_version"] = version
    manifest_path.write_text(json.dumps(manifest, indent=2) + "\n")
    subprocess.run([sys.executable, str(bundle / "make_integrity.py"),
                    "--bundle-dir", str(bundle), "--source-root", str(REPO_ROOT)],
                   capture_output=True, check=True)
    return bundle


def record_of(target):
    return json.loads((Path(target) / ".cwal/release.json").read_text())


class InstallFixtureTest(unittest.TestCase):
    def setUp(self):
        self.tmp = Path(tempfile.mkdtemp(prefix="cwal-m04-"))
        self.addCleanup(shutil.rmtree, self.tmp, ignore_errors=True)

    def assertRejected(self, result, fragment=None):
        self.assertEqual(result.returncode, 2,
                         f"expected rejection, got {result.returncode}\n"
                         f"{result.stdout}\n{result.stderr}")
        self.assertIn("REJECTED:", result.stderr)
        if fragment:
            self.assertIn(fragment, result.stderr)

    def test_first_install(self):
        fixture = make_fixture(self.tmp)
        result = run_install("install", fixture)
        self.assertEqual(result.returncode, 0, result.stderr)
        self.assertIn("INSTALLED", result.stdout)
        record = record_of(fixture)
        self.assertEqual(record["bundle_version"], "0.1.0")
        self.assertEqual(record["package_id"], "V3-P001")
        self.assertIsNone(record["previous"])
        for rel in record["files"]:
            self.assertTrue((fixture / rel).is_file(), f"missing {rel}")
        state = (fixture / "workflow/v3/state.md").read_text()
        self.assertIn("Execution: NONE", state)
        self.assertNotIn(SOURCE_REPO, state)

    def test_repeat_install_is_idempotent(self):
        fixture = make_fixture(self.tmp)
        self.assertEqual(run_install("install", fixture).returncode, 0)
        before = {rel: (fixture / rel).read_bytes() for rel in record_of(fixture)["files"]}
        result = run_install("install", fixture)
        self.assertEqual(result.returncode, 0, result.stderr)
        self.assertIn("ALREADY INSTALLED", result.stdout)
        after = {rel: (fixture / rel).read_bytes() for rel in record_of(fixture)["files"]}
        self.assertEqual(before, after)

    def test_repeat_install_repairs_missing_file(self):
        fixture = make_fixture(self.tmp)
        self.assertEqual(run_install("install", fixture).returncode, 0)
        os.remove(fixture / "AGENTS.md")
        result = run_install("install", fixture)
        self.assertEqual(result.returncode, 0, result.stderr)
        self.assertIn("REPAIRED", result.stdout)
        self.assertTrue((fixture / "AGENTS.md").is_file())

    def test_update_requires_complete_rollback_source(self):
        fixture = make_fixture(self.tmp)
        self.assertEqual(run_install("install", fixture).returncode, 0)
        before = record_of(fixture)
        upgraded = upgraded_bundle(self.tmp)
        (fixture / "AGENTS.md").unlink()
        result = run_install("update", fixture, upgraded)
        self.assertRejected(result, "missing managed file")
        self.assertEqual(record_of(fixture), before)
        self.assertFalse((fixture / ".cwal/rollback").exists())
        self.assertFalse((fixture / "AGENTS.md").exists())
        # Repair from the pinned bundle, then upgrade and roll back.
        self.assertEqual(run_install("install", fixture).returncode, 0)
        self.assertEqual(run_install("update", fixture, upgraded).returncode, 0)
        self.assertEqual(run_install("rollback", fixture).returncode, 0)
        self.assertEqual(record_of(fixture), before)
        self.assertTrue((fixture / "AGENTS.md").is_file())

    def test_install_refuses_user_modified_file(self):
        fixture = make_fixture(self.tmp)
        self.assertEqual(run_install("install", fixture).returncode, 0)
        (fixture / "AGENTS.md").write_text("# user edit\n")
        self.assertRejected(run_install("install", fixture), "user-modified")
        self.assertEqual((fixture / "AGENTS.md").read_text(), "# user edit\n")

    def test_install_refuses_other_version(self):
        fixture = make_fixture(self.tmp)
        self.assertEqual(run_install("install", fixture).returncode, 0)
        bundle = upgraded_bundle(self.tmp)
        self.assertRejected(run_install("install", fixture, bundle_dir=bundle),
                            "use update")

    def test_install_without_record_refuses_existing_content(self):
        fixture = make_fixture(self.tmp)
        (fixture / "AGENTS.md").write_text("# foreign\n")
        self.assertRejected(run_install("install", fixture), "refusing to overwrite")

    def test_update_moves_between_pinned_versions(self):
        fixture = make_fixture(self.tmp)
        self.assertEqual(run_install("install", fixture).returncode, 0)
        bundle = upgraded_bundle(self.tmp)
        result = run_install("update", fixture, bundle_dir=bundle)
        self.assertEqual(result.returncode, 0, result.stderr)
        self.assertIn("UPDATED", result.stdout)
        record = record_of(fixture)
        self.assertEqual(record["bundle_version"], "0.2.0")
        self.assertEqual(record["previous_version"], "0.1.0")
        self.assertEqual(record["previous"], 1)
        self.assertTrue((fixture / ".cwal/rollback/1/record.json").is_file())

    def test_update_same_version_is_noop(self):
        fixture = make_fixture(self.tmp)
        self.assertEqual(run_install("install", fixture).returncode, 0)
        result = run_install("update", fixture)
        self.assertEqual(result.returncode, 0, result.stderr)
        self.assertIn("ALREADY AT VERSION", result.stdout)
        self.assertEqual(record_of(fixture)["bundle_version"], "0.1.0")

    def test_update_refuses_user_modified_file(self):
        fixture = make_fixture(self.tmp)
        self.assertEqual(run_install("install", fixture).returncode, 0)
        bundle = upgraded_bundle(self.tmp)
        (fixture / "AGENTS.md").write_text("# user edit\n")
        self.assertRejected(run_install("update", fixture, bundle_dir=bundle),
                            "user-modified")
        self.assertEqual((fixture / "AGENTS.md").read_text(), "# user edit\n")
        self.assertEqual(record_of(fixture)["bundle_version"], "0.1.0")

    def test_update_refuses_unmanaged_content(self):
        fixture = make_fixture(self.tmp)
        self.assertEqual(run_install("install", fixture).returncode, 0)
        bundle = upgraded_bundle(self.tmp, version="0.2.0")
        manifest = json.loads((bundle / "bundle.json").read_text())
        manifest["templates"].append({"target": "NEW_FILE.md",
                                      "source": "templates/AGENTS.md",
                                      "version": "0.2.0"})
        (bundle / "bundle.json").write_text(json.dumps(manifest, indent=2) + "\n")
        subprocess.run([sys.executable, str(bundle / "make_integrity.py"),
                        "--bundle-dir", str(bundle), "--source-root", str(REPO_ROOT)],
                       capture_output=True, check=True)
        (fixture / "NEW_FILE.md").write_text("# user file\n")
        self.assertRejected(run_install("update", fixture, bundle_dir=bundle),
                            "unmanaged content")

    def test_rollback_restores_previous_pinned_state(self):
        fixture = make_fixture(self.tmp)
        self.assertEqual(run_install("install", fixture).returncode, 0)
        v1_agents = (fixture / "AGENTS.md").read_bytes()
        bundle = upgraded_bundle(self.tmp)
        self.assertEqual(run_install("update", fixture, bundle_dir=bundle).returncode, 0)
        result = run_install("rollback", fixture)
        self.assertEqual(result.returncode, 0, result.stderr)
        self.assertIn("ROLLED BACK", result.stdout)
        record = record_of(fixture)
        self.assertEqual(record["bundle_version"], "0.1.0")
        self.assertEqual((fixture / "AGENTS.md").read_bytes(), v1_agents)

    def test_rollback_without_previous_rejected(self):
        fixture = make_fixture(self.tmp)
        self.assertEqual(run_install("install", fixture).returncode, 0)
        self.assertRejected(run_install("rollback", fixture), "nothing to roll back")

    def test_rollback_refuses_after_user_modification(self):
        fixture = make_fixture(self.tmp)
        self.assertEqual(run_install("install", fixture).returncode, 0)
        bundle = upgraded_bundle(self.tmp)
        self.assertEqual(run_install("update", fixture, bundle_dir=bundle).returncode, 0)
        (fixture / "AGENTS.md").write_text("# user edit\n")
        self.assertRejected(run_install("rollback", fixture), "refusing")
        self.assertEqual((fixture / "AGENTS.md").read_text(), "# user edit\n")

    def test_tampered_bundle_rejected(self):
        fixture = make_fixture(self.tmp)
        bundle = bundle_copy(self.tmp, "tampered")
        (bundle / "templates/AGENTS.md").write_text("# tampered\n")
        self.assertRejected(run_install("install", fixture, bundle_dir=bundle),
                            "integrity mismatch")
        self.assertFalse((fixture / "AGENTS.md").exists())

    def test_incomplete_bundle_rejected(self):
        fixture = make_fixture(self.tmp)
        bundle = bundle_copy(self.tmp, "incomplete")
        os.remove(bundle / "MANIFEST.md")
        self.assertRejected(run_install("install", fixture, bundle_dir=bundle),
                            "incomplete bundle")

    def test_partial_failure_restores_previous_state(self):
        fixture = make_fixture(self.tmp)
        self.assertEqual(run_install("install", fixture).returncode, 0)
        record = record_of(fixture)
        bundle = upgraded_bundle(self.tmp)
        result = run_install("update", fixture, bundle_dir=bundle,
                             env={"CWAL_INSTALL_TEST_FAIL_AFTER": "1"})
        self.assertRejected(result, "update failed midway")
        self.assertEqual(record_of(fixture)["bundle_version"], "0.1.0")
        current = record_of(fixture)["files"]
        for rel, digest in current.items():
            import hashlib
            self.assertEqual(hashlib.sha256((fixture / rel).read_bytes()).hexdigest(),
                             digest, f"file {rel} not restored")

    def test_user_files_preserved_across_lifecycle(self):
        fixture = make_fixture(self.tmp)
        (fixture / "docs").mkdir()
        (fixture / "docs/notes.txt").write_text("user rules\n")
        self.assertEqual(run_install("install", fixture).returncode, 0)
        bundle = upgraded_bundle(self.tmp)
        self.assertEqual(run_install("update", fixture, bundle_dir=bundle).returncode, 0)
        self.assertEqual(run_install("rollback", fixture).returncode, 0)
        self.assertEqual((fixture / "docs/notes.txt").read_text(), "user rules\n")


if __name__ == "__main__":
    unittest.main(verbosity=2)
