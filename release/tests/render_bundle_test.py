#!/usr/bin/env python3
"""Disposable-fixture regression tests for the V3 release bundle boundary (M03).

Every test renders into a fresh, unrelated local Git repository (temporary
directory, local bare origin). No real downstream repository is touched.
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
RENDER = BUNDLE_DIR / "render.py"
SOURCE_REPO = "tamzrod/operation_cwal"


def run_git(cwd, *args):
    result = subprocess.run(["git", "-C", str(cwd), *args], capture_output=True, text=True)
    assert result.returncode == 0, f"git {args} failed: {result.stderr}"
    return result.stdout.strip()


def make_fixture(root, name="fixture", with_origin=True):
    fixture = Path(root) / name
    fixture.mkdir(parents=True)
    run_git(fixture, "init")
    run_git(fixture, "symbolic-ref", "HEAD", "refs/heads/main")
    origin = None
    if with_origin:
        origin = Path(root) / f"{name}-origin.git"
        subprocess.run(["git", "init", "--bare", str(origin)], capture_output=True, check=True)
        run_git(fixture, "remote", "add", "origin", str(origin))
    return fixture, origin


def render(target, package_id="V3-P001", bundle_dir=BUNDLE_DIR, source_root=REPO_ROOT):
    return subprocess.run(
        [sys.executable, str(RENDER), "--bundle-dir", str(bundle_dir),
         "--source-root", str(source_root), "--target", str(target),
         "--package-id", package_id],
        capture_output=True, text=True)


def tampered_bundle(root, mutate):
    bundle = Path(root) / "tampered-bundle"
    shutil.copytree(BUNDLE_DIR, bundle, ignore=shutil.ignore_patterns("tests", "__pycache__"))
    mutate(bundle)
    return bundle


class RenderFixtureTest(unittest.TestCase):
    def setUp(self):
        self.tmp = Path(tempfile.mkdtemp(prefix="cwal-m03-"))
        self.addCleanup(shutil.rmtree, self.tmp, ignore_errors=True)

    def assertRejected(self, result, fragment=None):
        self.assertEqual(result.returncode, 2, f"expected rejection, got {result.returncode}\n{result.stdout}\n{result.stderr}")
        self.assertIn("REJECTED:", result.stderr)
        if fragment:
            self.assertIn(fragment, result.stderr)

    def test_render_unarmed_local_package(self):
        fixture, _ = make_fixture(self.tmp)
        result = render(fixture)
        self.assertEqual(result.returncode, 0, result.stderr)
        state = (fixture / "workflow/v3/state.md").read_text()
        self.assertIn("Package ID: V3-P001", state)
        self.assertIn("Execution: NONE", state)
        self.assertIn("Checkpoint: 0", state)
        self.assertIn("Target repository: " + os.path.basename(str(self.tmp)) + "/fixture-origin", state)
        self.assertIn("Trusted upstream: origin/main", state)
        self.assertIn("Status: UNARMED", state)
        for rel in ("AGENTS.md", "README.md", "versions/v3/ROUTER.md",
                    "versions/v3/EXECUTE.md", "LICENSE", "runtime/v3/go.mod",
                    "runtime/v3/cmd/cwal-runtime/main.go"):
            self.assertTrue((fixture / rel).is_file(), f"missing {rel}")
        for root, dirs, files in os.walk(fixture):
            dirs[:] = [d for d in dirs if d != ".git"]
            for name in files:
                rel = os.path.relpath(os.path.join(root, name), fixture)
                self.assertNotEqual(name, "coverage.out", f"build output leaked: {rel}")
                self.assertNotIn(".cwal", rel)
                if rel.endswith(".md"):
                    text = Path(root, name).read_text()
                    self.assertNotIn("{{", text, f"unresolved placeholder in {rel}")
                    self.assertNotIn(SOURCE_REPO, text, f"source identity leaked in {rel}")
                    self.assertNotRegex(text, r"ATTEMPT-\d+", f"attempt history leaked in {rel}")
        self.assertFalse((fixture / "workflow/v3/tasks").exists())
        self.assertFalse((fixture / "workflow/v3/checkpoints").exists())
        self.assertFalse((fixture / "runtime/v3/coverage.out").exists())

    def test_missing_origin_rejected(self):
        fixture, _ = make_fixture(self.tmp, with_origin=False)
        self.assertRejected(render(fixture), "no origin remote")

    def test_missing_package_id_rejected(self):
        fixture, _ = make_fixture(self.tmp)
        result = subprocess.run(
            [sys.executable, str(RENDER), "--target", str(fixture)],
            capture_output=True, text=True)
        self.assertNotEqual(result.returncode, 0)

    def test_existing_file_state_rejected(self):
        fixture, _ = make_fixture(self.tmp)
        (fixture / "workflow/v3").mkdir(parents=True)
        (fixture / "workflow/v3/state.md").write_text("# existing\n")
        self.assertRejected(render(fixture), "refusing to overwrite")

    def test_existing_committed_state_rejected(self):
        fixture, _ = make_fixture(self.tmp)
        (fixture / "workflow/v3").mkdir(parents=True)
        (fixture / "workflow/v3/state.md").write_text("# committed existing\n")
        run_git(fixture, "add", "-A")
        run_git(fixture, "-c", "user.email=t@t", "-c", "user.name=t", "commit", "-m", "existing")
        os.remove(fixture / "workflow/v3/state.md")
        self.assertRejected(render(fixture), "committed workflow/v3/state.md")

    def test_existing_output_rejected(self):
        fixture, _ = make_fixture(self.tmp)
        (fixture / "AGENTS.md").write_text("# existing\n")
        self.assertRejected(render(fixture), "refusing to overwrite")

    def test_inherited_authority_rejected(self):
        def mutate(bundle):
            path = bundle / "templates/workflow/v3/state.md"
            path.write_text(path.read_text().replace("Execution: NONE", "Execution: ARMED_AUTONOMOUS"))
        bundle = tampered_bundle(self.tmp, mutate)
        fixture, _ = make_fixture(self.tmp)
        self.assertRejected(render(fixture, bundle_dir=bundle), "armed authority")

    def test_foreign_identity_rejected(self):
        def mutate(bundle):
            path = bundle / "templates/workflow/v3/state.md"
            path.write_text(path.read_text().replace("{{REPOSITORY}}", SOURCE_REPO))
        bundle = tampered_bundle(self.tmp, mutate)
        fixture, _ = make_fixture(self.tmp)
        self.assertRejected(render(fixture, bundle_dir=bundle), SOURCE_REPO)

    def test_missing_identity_field_rejected(self):
        def mutate(bundle):
            path = bundle / "templates/workflow/v3/state.md"
            path.write_text(path.read_text().replace("Package ID: {{PACKAGE_ID}}", "Package ID:"))
        bundle = tampered_bundle(self.tmp, mutate)
        fixture, _ = make_fixture(self.tmp)
        self.assertRejected(render(fixture, bundle_dir=bundle), "empty 'Package ID'")

    def test_unknown_placeholder_rejected(self):
        def mutate(bundle):
            path = bundle / "templates/AGENTS.md"
            path.write_text(path.read_text() + "\n{{OWNER}}\n")
        bundle = tampered_bundle(self.tmp, mutate)
        fixture, _ = make_fixture(self.tmp)
        self.assertRejected(render(fixture, bundle_dir=bundle), "unknown placeholders")

    def test_history_leakage_manifest_rejected(self):
        def mutate(bundle):
            path = bundle / "bundle.json"
            manifest = json.loads(path.read_text())
            manifest["verbatim"].append({"path": "workflow/v3/tasks", "type": "tree"})
            path.write_text(json.dumps(manifest))
        bundle = tampered_bundle(self.tmp, mutate)
        fixture, _ = make_fixture(self.tmp)
        self.assertRejected(render(fixture, bundle_dir=bundle), "excluded prefix")

    def test_build_output_leakage_rejected(self):
        def mutate(bundle):
            path = bundle / "bundle.json"
            manifest = json.loads(path.read_text())
            for entry in manifest["verbatim"]:
                if entry.get("path") == "runtime/v3":
                    entry["exclude"] = []
            path.write_text(json.dumps(manifest))
        bundle = tampered_bundle(self.tmp, mutate)
        fixture, _ = make_fixture(self.tmp)
        self.assertRejected(render(fixture, bundle_dir=bundle), "forbidden file")


if __name__ == "__main__":
    unittest.main(verbosity=2)