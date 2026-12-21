#!/usr/bin/env python3
"""Disposable-fixture regression tests for the V2->V3 migration tool (M05).

Every test migrates/rolls back into a fresh, unrelated local Git repository
(temporary directory). No real downstream repository is touched. Covers:
dry-run plan without mutation, faithful migration (unfinished task, failure
lineage, ICC provenance, permissions), refusal on completed packages,
foreign V3 state, ambiguous states and dirty checkouts, backup/rollback,
interrupted-migration recovery, post-migration drift refusal and repeated
migration cycles.
"""

import hashlib
import json
import os
import subprocess
import sys
import tempfile
import unittest
from pathlib import Path

TESTS_DIR = Path(__file__).resolve().parent
MIGRATE = TESTS_DIR.parent / "migrate.py"

V2_STATE = """# CWAL V2 State
Version: 2
Package ID: DOWN-P001
Status: TASK_IN_PROGRESS
Execution: ARMED_AUTONOMOUS
Checkpoint: 121
Target repository: example/downstream
Branch: main
Trusted upstream: origin/main
Enrollment baseline: a89a770
Research baseline: 589a05ae34b7721c90e912f6d7d2a8518b3da8a0
Authority: Owner authorized bounded implementation under PLAN/EXECUTE. No permission escalation.
Scope: Bounded downstream package work; preserve V2 ICC and frozen criteria.
## CURRENT
Task: DOWN-001-RETRY
Status: IN_PROGRESS
Task record: workflow/v2/tasks/DOWN-001-RETRY.md
Role: bounded implementer
Attempt: 2 — DOWN-001-ATTEMPT-2 at parent abc1234
Next action: Continue the unfinished downstream task.
HEAD: 0f3f94fcc31c65fc8341bec93a3a1abc1948e9a9
Baseline meaning: immutable parent of CP121 promotion.
## Queued objectives
- R1 Deterministic task state and authority
## Failure accounting
Package failed attempts: 1
Current task failed attempts: 2
"""

V2_TASK = """# DOWN-001-RETRY — unfinished downstream task

Objective: finish the interrupted work. ICC provenance: see ICC-DOWN-001 node.
Failure lineage: two prior attempts preserved; no reset.
"""


def run_git(cwd, *args):
    result = subprocess.run(["git", "-C", str(cwd), *args], capture_output=True, text=True)
    assert result.returncode == 0, f"git {args} failed: {result.stderr}"
    return result.stdout.strip()


def sha256_file(path):
    return hashlib.sha256(Path(path).read_bytes()).hexdigest()


def make_v2_fixture(root, name="fixture", state=V2_STATE, task=V2_TASK, archive=True):
    fixture = Path(root) / name
    (fixture / "workflow/v2/tasks").mkdir(parents=True)
    if archive:
        (fixture / "workflow/v2/archive/ICC-DOWN-001").mkdir(parents=True)
        (fixture / "workflow/v2/archive/ICC-DOWN-001/README.md").write_text("# ICC-DOWN-001\n")
    (fixture / "workflow/v2/state.md").write_text(state)
    (fixture / "workflow/v2/tasks/DOWN-001-RETRY.md").write_text(task)
    run_git(fixture, "init", "-q")
    run_git(fixture, "symbolic-ref", "HEAD", "refs/heads/main")
    run_git(fixture, "config", "user.name", "Test")
    run_git(fixture, "config", "user.email", "test@example.invalid")
    run_git(fixture, "add", "-A")
    run_git(fixture, "commit", "-qm", "V2 package baseline")
    return fixture


def run_migrate(command, target, env=None):
    argv = [sys.executable, str(MIGRATE), command, "--target", str(target)]
    return subprocess.run(argv, capture_output=True, text=True,
                          env={**os.environ, **(env or {})})


class MigrateTest(unittest.TestCase):
    def setUp(self):
        tmp = tempfile.TemporaryDirectory()
        self.addCleanup(tmp.cleanup)
        self.root = Path(tmp.name)

    def fixture(self, **kwargs):
        return make_v2_fixture(self.root, **kwargs)

    # --- old state: valid unfinished V2 package -------------------------

    def test_plan_reports_exact_plan_without_mutation(self):
        fixture = self.fixture()
        before = sha256_file(fixture / "workflow/v2/state.md")
        result = run_migrate("plan", fixture)
        self.assertEqual(result.returncode, 0, result.stderr)
        for expected in ("PLAN:", "DOWN-P001", before, "CP121",
                       "workflow/v2/tasks/DOWN-001-RETRY.md -> "
                       "workflow/v3/tasks/DOWN-001-RETRY.md",
                       "ICC-DOWN-001", "preserved verbatim", "nothing mutated"):
            self.assertIn(expected, result.stdout)
        self.assertEqual(run_git(fixture, "status", "--porcelain"), "")
        self.assertFalse((fixture / "workflow/v3").exists())
        self.assertFalse((fixture / ".cwal").exists())
        self.assertEqual(sha256_file(fixture / "workflow/v2/state.md"), before)

    def test_apply_migrates_faithfully(self):
        fixture = self.fixture()
        v2_state_before = sha256_file(fixture / "workflow/v2/state.md")
        task_before = (fixture / "workflow/v2/tasks/DOWN-001-RETRY.md").read_bytes()
        result = run_migrate("apply", fixture)
        self.assertEqual(result.returncode, 0, result.stderr)
        v3 = (fixture / "workflow/v3/state.md").read_text(encoding="utf-8")
        for expected in ("Version: 3", "Checkpoint: 122", "Migrated from: CP121",
                       "Package ID: DOWN-P001", "Execution: ARMED_AUTONOMOUS",
                       "Authority: Owner authorized bounded implementation under "
                       "PLAN/EXECUTE. No permission escalation.",
                       "Scope: Bounded downstream package work; preserve V2 ICC and "
                       "frozen criteria.",
                       "Task: DOWN-001-RETRY",
                       "Attempt: 2 — DOWN-001-ATTEMPT-2 at parent abc1234",
                       "Next action: Continue the unfinished downstream task.",
                       "Task record: workflow/v3/tasks/DOWN-001-RETRY.md",
                       "Original task record: workflow/v2/tasks/DOWN-001-RETRY.md",
                       "- R1 Deterministic task state and authority",
                       "Package failed attempts: 1",
                       "Current task failed attempts: 2",
                       "ICC references in V2 state/task text: ICC-DOWN-001",
                       "workflow/v2/archive entries preserved: ICC-DOWN-001"):
            self.assertIn(expected, v3)
        self.assertEqual((fixture / "workflow/v3/tasks/DOWN-001-RETRY.md").read_bytes(),
                         task_before)
        record = json.loads((fixture / ".cwal/migration.json").read_text(encoding="utf-8"))
        for rel, digest in record["files"].items():
            self.assertEqual(sha256_file(fixture / rel), digest)
        self.assertEqual(record["source"]["sha256"], v2_state_before)
        # frozen V2 tree untouched: no tracked modification, only new untracked files
        self.assertEqual(run_git(fixture, "diff", "--name-only"), "")
        status = run_git(fixture, "status", "--porcelain")
        self.assertTrue(status.startswith("?? .cwal/") or "?? .cwal/" in status)
        self.assertNotIn("workflow/v2/", status)

    def test_rollback_restores_and_reapply_succeeds(self):
        fixture = self.fixture()
        self.assertEqual(run_migrate("apply", fixture).returncode, 0)
        result = run_migrate("rollback", fixture)
        self.assertEqual(result.returncode, 0, result.stderr)
        self.assertFalse((fixture / "workflow/v3").exists())
        self.assertFalse((fixture / ".cwal/migration.json").exists())
        self.assertFalse((fixture / ".cwal/migration").exists())
        self.assertEqual(run_git(fixture, "diff", "--name-only"), "")
        self.assertEqual(run_migrate("apply", fixture).returncode, 0)

    def test_rollback_without_migration_rejects(self):
        fixture = self.fixture()
        result = run_migrate("rollback", fixture)
        self.assertEqual(result.returncode, 2)
        self.assertIn("nothing to roll back", result.stderr)

    # --- new state: already on V3 ---------------------------------------

    def test_foreign_v3_state_rejects(self):
        fixture = self.fixture()
        (fixture / "workflow/v3").mkdir(parents=True)
        (fixture / "workflow/v3/state.md").write_text("# foreign\n")
        run_git(fixture, "add", "-A")
        run_git(fixture, "commit", "-qm", "foreign V3 state")
        result = run_migrate("apply", fixture)
        self.assertEqual(result.returncode, 2)
        self.assertIn("refusing to overwrite", result.stderr)

    def test_apply_twice_rejects(self):
        fixture = self.fixture()
        self.assertEqual(run_migrate("apply", fixture).returncode, 0)
        result = run_migrate("apply", fixture)
        self.assertEqual(result.returncode, 2)
        self.assertIn("already migrated", result.stderr)

    # --- ambiguous states -------------------------------------------------

    def test_ambiguous_states_reject(self):
        cases = {
            "two CURRENT sections": V2_STATE + "\n## CURRENT\nTask: X\n",
            "missing Authority": V2_STATE.replace(
                "Authority: Owner authorized bounded implementation under PLAN/EXECUTE. "
                "No permission escalation.\n", ""),
            "Version 1": V2_STATE.replace("Version: 2", "Version: 1"),
            "completed CURRENT": V2_STATE.replace(
                "Task: DOWN-001-RETRY\nStatus: IN_PROGRESS",
                "Task: DOWN-001-RETRY\nStatus: COMPLETED"),
        }
        for label, state in cases.items():
            with self.subTest(label):
                fixture = self.fixture(name="amb-" + str(abs(hash(label)) % 10**8),
                                       state=state)
                for command in ("plan", "apply"):
                    result = run_migrate(command, fixture)
                    self.assertEqual(result.returncode, 2, f"{label}: {result.stdout}")
                    self.assertIn("REJECTED", result.stderr)
        # task record file missing
        fixture = self.fixture(name="amb-missing-record")
        (fixture / "workflow/v2/tasks/DOWN-001-RETRY.md").unlink()
        run_git(fixture, "add", "-A")
        run_git(fixture, "commit", "-qm", "remove record")
        result = run_migrate("apply", fixture)
        self.assertEqual(result.returncode, 2)
        self.assertIn("missing or empty", result.stderr)

    def test_completed_package_rejects(self):
        fixture = self.fixture(state=V2_STATE.replace(
            "Status: TASK_IN_PROGRESS", "Status: COMPLETED"))
        for command in ("plan", "apply"):
            result = run_migrate(command, fixture)
            self.assertEqual(result.returncode, 2)
            self.assertIn("only unfinished packages migrate", result.stderr)

    def test_dirty_checkout_rejects(self):
        fixture = self.fixture()
        (fixture / "workflow/v2/state.md").write_text(V2_STATE + "\n# stray edit\n")
        for command in ("plan", "apply"):
            result = run_migrate(command, fixture)
            self.assertEqual(result.returncode, 2)
            self.assertIn("not clean", result.stderr)

    # --- interrupted migration -------------------------------------------

    def test_interrupted_apply_restores_pre_migration_state(self):
        fixture = self.fixture()
        result = run_migrate("apply", fixture,
                             env={"CWAL_MIGRATE_TEST_FAIL_AFTER": "1"})
        self.assertEqual(result.returncode, 2)
        self.assertIn("REJECTED", result.stderr)
        self.assertFalse((fixture / "workflow/v3").exists())
        self.assertFalse((fixture / ".cwal/migration.json").exists())
        self.assertFalse((fixture / ".cwal/migration").exists())
        self.assertEqual(run_git(fixture, "status", "--porcelain"), "")
        self.assertEqual(run_migrate("apply", fixture).returncode, 0)

    def test_unresolved_backup_blocks_apply_until_rollback(self):
        fixture = self.fixture()
        backup = fixture / ".cwal/migration/1"
        backup.mkdir(parents=True)
        (backup / "record.json").write_text(json.dumps({
            "record_version": 1, "package_id": "DOWN-P001",
            "source": {"state": "workflow/v2/state.md",
                       "sha256": sha256_file(fixture / "workflow/v2/state.md"),
                       "checkpoint": 121},
            "created_at": "2026-12-21T00:00:00+00:00",
            "created_paths": ["workflow/v3/state.md",
                              "workflow/v3/tasks/DOWN-001-RETRY.md",
                              ".cwal/migration.json"],
            "permissions": {"execution": "ARMED_AUTONOMOUS"}}), encoding="utf-8")
        result = run_migrate("apply", fixture)
        self.assertEqual(result.returncode, 2)
        self.assertIn("run rollback first", result.stderr)
        # partial artifact from the interrupted attempt is present
        (fixture / "workflow/v3").mkdir(parents=True)
        (fixture / "workflow/v3/state.md").write_text("# partial\n")
        result = run_migrate("rollback", fixture)
        self.assertEqual(result.returncode, 0, result.stderr)
        self.assertIn("interrupted migration", result.stdout)
        self.assertFalse((fixture / "workflow/v3").exists())
        self.assertFalse((fixture / ".cwal/migration").exists())
        self.assertEqual(run_migrate("apply", fixture).returncode, 0)

    def test_ambiguous_multiple_backups_reject(self):
        fixture = self.fixture()
        for seq in ("1", "2"):
            backup = fixture / ".cwal/migration" / seq
            backup.mkdir(parents=True)
            (backup / "record.json").write_text("{}")
        result = run_migrate("rollback", fixture)
        self.assertEqual(result.returncode, 2)
        self.assertIn("multiple unresolved migration backups", result.stderr)

    def test_rollback_refuses_post_migration_drift(self):
        fixture = self.fixture()
        self.assertEqual(run_migrate("apply", fixture).returncode, 0)
        (fixture / "workflow/v3/state.md").write_text("# edited after migration\n")
        result = run_migrate("rollback", fixture)
        self.assertEqual(result.returncode, 2)
        self.assertIn("ambiguous state", result.stderr)

    # --- permissions ------------------------------------------------------

    def test_permissions_preserved_without_escalation(self):
        fixture = self.fixture()
        self.assertEqual(run_migrate("apply", fixture).returncode, 0)
        v2_lines = (fixture / "workflow/v2/state.md").read_text(encoding="utf-8")
        v3_lines = (fixture / "workflow/v3/state.md").read_text(encoding="utf-8")
        for key in ("Execution", "Authority", "Scope"):
            v2_value = next(line for line in v2_lines.splitlines()
                            if line.startswith(key + ": "))
            self.assertIn(v2_value, v3_lines.splitlines())
        header_keys = lambda text: {line.split(":")[0] for line in text.split("## CURRENT")[0].splitlines()
                                    if line and not line.startswith("#") and ": " in line}
        added = header_keys(v3_lines) - header_keys(v2_lines)
        self.assertEqual(added, {"Migrated from"})


if __name__ == "__main__":
    unittest.main()