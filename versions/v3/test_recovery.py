"""Disposable Git fixtures for the release branch recovery entry points."""
from pathlib import Path
import subprocess
import sys
import tempfile
import unittest

CHECK = Path(__file__).resolve().with_name('recovery.py')
BRANCH = 'v3-release-preparation'
STATE = 'workflow/v3/state.md'
ATTEMPT = 'V3-ROAD-003-M05-ATTEMPT-1'


class RecoveryTest(unittest.TestCase):
    def git(self, *args):
        return subprocess.check_output(['git', *args], cwd=self.root, text=True).strip()

    def setUp(self):
        tmp = tempfile.TemporaryDirectory()
        self.addCleanup(tmp.cleanup)
        self.root = Path(tmp.name)
        self.git('init', '-q', '-b', BRANCH)
        self.git('config', 'user.name', 'Test')
        self.git('config', 'user.email', 'test@example.invalid')
        self.git('remote', 'add', 'origin', 'https://github.com/tamzrod/operation_cwal.git')
        self.state = self.root / STATE
        self.state.parent.mkdir(parents=True)
        self.state.write_text(f"""Package ID: V3-P002
Scope: V3-ROAD-003
Target repository: tamzrod/operation_cwal
Branch: {BRANCH}
Trusted upstream: origin/{BRANCH}
Execution: ARMED_AUTONOMOUS
Status: TASK_IN_PROGRESS
## CURRENT
Task: V3-P002-M05
Task record: workflow/v3/tasks/V3-P002-M05.md
Role: release engineering implementer
Status: PENDING_REGISTRATION
Attempt: 0 (pending)
Next action: Execute M05
""")
        self.git('add', STATE)
        self.git('commit', '-qm', 'base')
        self.parent = self.git('rev-parse', 'HEAD')
        self.git('update-ref', 'refs/remotes/origin/' + BRANCH, self.parent)
        self.git('branch', '-u', 'origin/' + BRANCH)
        self.state.write_text(self.state.read_text().replace('PENDING_REGISTRATION', 'IN_PROGRESS')
                              .replace('0 (pending)', f'1 {ATTEMPT} at {self.parent}'))
        self.git('commit', '-qam', 'registration')
        self.head = self.git('rev-parse', 'HEAD')
        self.ref = 'refs/cwal/recovery/' + self.head

    def check(self, ok=False, clean=True):
        result = subprocess.run([sys.executable, '-B', str(CHECK)] + (['--clean'] if clean else []),
                                cwd=self.root, capture_output=True, text=True)
        self.assertEqual(result.returncode, 0 if ok else 1, result)
        if not ok:
            self.assertIn('Recovery blocked:', result.stderr)
        return result.stdout.strip()

    def test_clean_read_only(self):
        self.assertEqual(self.check(True), ATTEMPT + ' ' + self.head)
        self.assertEqual(self.git('rev-parse', 'HEAD'), self.head)
        self.assertEqual(self.git('status', '--porcelain'), '')
        self.assertEqual(self.git('for-each-ref', self.ref), '')
        self.check(clean=False)

    def test_dirty_index_and_worktree(self):
        (self.root / 'foreign').touch()
        self.check()
        self.git('add', 'foreign')
        self.check()
        self.git('restore', '--staged', 'foreign')
        (self.root / 'foreign').unlink()
        self.state.write_text('changed')
        self.check()

    def test_hidden_changes(self):
        self.git('update-index', '--assume-unchanged', STATE)
        self.state.write_text('changed')
        self.check()

    def test_unfinished_merge(self):
        (self.root / '.git/MERGE_HEAD').write_text(self.parent + '\n')
        self.check()

    def test_extra_whitespace_in_registration(self):
        self.state.write_text(self.state.read_text() + '\n')
        self.git('commit', '--amend', '-qam', 'extra whitespace')
        self.check()

    def test_wrong_attempt(self):
        self.state.write_text(self.state.read_text().replace(ATTEMPT, ATTEMPT + '0'))
        self.git('commit', '--amend', '-qam', 'wrong attempt')
        self.check()

    def test_extra_commit(self):
        self.git('commit', '--allow-empty', '-qm', 'extra')
        self.check()

    def test_other_edits_in_registration(self):
        self.state.write_text(self.state.read_text() + 'Extra: changed\n')
        self.git('commit', '--amend', '-qam', 'extra')
        self.check()

    def test_wrong_origin(self):
        self.git('remote', 'set-url', 'origin', 'https://example.invalid/other')
        self.check()

    def test_snapshot_never_becomes_clean_retry(self):
        doc = self.root / 'docs/a.md'
        doc.parent.mkdir()
        doc.write_text('edit')
        self.git('add', 'docs')
        seal = self.git('commit-tree', self.git('write-tree'), '-p', self.head,
                        '-m', 'Interrupted ' + ATTEMPT)
        self.git('update-ref', self.ref, seal)
        self.git('restore', '--staged', 'docs')
        self.assertEqual(self.check(True, clean=False), ATTEMPT + ' ' + seal)
        self.check()
        doc.unlink()
        self.check()
        self.check(clean=False)


if __name__ == '__main__':
    unittest.main()
