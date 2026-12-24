"""Run in a disposable export of evolution/nightshift using python3 -B."""
import hashlib
import tempfile
import unittest
from pathlib import Path
import sys
sys.path.insert(0,str(Path(__file__).resolve().parent/"nightshift"))
import evidence, hooks, ordinal, test_resume, test_hooks, test_ordinal as o

class IndependentReview(unittest.TestCase):
    def test_response_boundary(self):
        with tempfile.TemporaryDirectory() as tmp:
            p = Path(tmp) / 'example'
            for n in (866, 867, 868):
                with self.subTest(n=n):
                    data = b'E03-1 ' + b'x' * n
                    p.write_bytes(data)
                    out = evidence.fetch_evidence(p, 'E03-1',
                        expected_sha256=hashlib.sha256(data).hexdigest(), radius=256)
                    self.assertEqual(out['offset'], 0)
                    self.assertEqual(out['encoded_bytes'], len(evidence._wire(out)))
                    self.assertLessEqual(out['encoded_bytes'], 1024)

    def fixture(self, cls):
        x = cls()
        self.addCleanup(x.doCleanups)
        x.setUp()
        return x

    def test_no_published_attempt(self):
        x = self.fixture(test_resume.EligibleFixture)
        if 'Attempt: NONE' not in x._git('show','HEAD:state.md',cwd=x.repo):
            (x.repo/'state.md').write_text('# state\nAttempt: NONE\n')
            x._git('add','state.md',cwd=x.repo)
            x._commit('Empty attempt',cwd=x.repo)
            x._git('push','origin','main',cwd=x.repo)
        self.assertIn('Attempt: NONE', x._git('show','HEAD:state.md',cwd=x.repo))
        self.assertEqual(x.verdict()['decision'], 'hold')

    def test_unrelated_tip(self):
        x = self.fixture(test_resume.EligibleFixture)
        (x.repo/'unrelated.txt').write_text('unrelated')
        x._git('add','unrelated.txt',cwd=x.repo)
        x._commit('unrelated',cwd=x.repo)
        self.assertEqual(x._git('remote','get-url','origin',cwd=x.repo).strip(), str(x.upstream))
        x._git('push','origin','main',cwd=x.repo)
        self.assertEqual(x.verdict()['decision'], 'hold')

    def test_preserve_later_edit(self):
        x = self.fixture(test_hooks.UpgradeRollbackTests)
        p = x.root / 'new'
        p.mkdir()
        hooks.upgrade(x.hooks_dir,p,test_hooks.BRANCH)
        f = x.hooks_dir / 'pre-push'
        f.write_bytes(b'new local edits')
        before = {a:a.read_bytes() for a in x.hooks_dir.rglob('*') if a.is_file()}
        try:
            hooks.rollback(x.hooks_dir)
        except hooks.HooksError:
            pass
        self.assertEqual(f.read_bytes(), b'new local edits')
        self.assertTrue(all(a.is_file() and a.read_bytes()==v for a,v in before.items()))

    def reject(self, text):
        try:
            result = ordinal.classify(o.state(),o.state(attempt=text),o.ID_E06,o.PARENT)
        except ordinal.OrdinalError:
            return
        self.assertFalse(result.allowed, result)

    def test_parent_suffix(self):
        self.reject(o.registration()+'Z')

    def test_malformed_registration(self):
        self.reject(o.registration().replace('E06','E-06'))

if __name__ == '__main__':
    units={'E08':['no_published_attempt','unrelated_tip'],'E09':['preserve_later_edit'],'E10':['parent_suffix','malformed_registration'],'E11':['response_boundary'],'E12':[]}
    if len(sys.argv)>1:
        sys.argv[1:]=['IndependentReview.test_'+name for name in units[sys.argv[1]]]
    unittest.main(verbosity=1)
