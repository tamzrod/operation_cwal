"""Offline regression using the immutable CP203 tree, index and a disposable remote."""
from pathlib import Path
import os
import shutil
import subprocess
import tempfile
import unittest

ROOT=Path(__file__).resolve().parents[2]
BAD='1f7ca97e1ca5550597273c3ef5ffcbbadea6138d'
STATE='workflow/v3/state.md'
BRANCH='v3-preparation'


class Publication(unittest.TestCase):
    def git(self,*args,fail=False):
        p=subprocess.run(['git',*args],cwd=self.repo,capture_output=True)
        if fail:
            self.assertNotEqual(p.returncode,0)
            self.assertIn(b'Checkpoint publication blocked',p.stderr)
        else:
            self.assertEqual(p.returncode,0,p.stderr)
        return p.stdout.decode().strip()

    def setUp(self):
        tmp=tempfile.TemporaryDirectory()
        self.addCleanup(tmp.cleanup)
        self.repo=Path(tmp.name)/'work'
        self.remote=Path(tmp.name)/'remote'
        subprocess.run(['git','clone','-q','--no-hardlinks','--no-checkout',ROOT,self.repo],check=True)
        self.git('remote','set-url','origin',str(self.remote))
        self.git('config','user.name','test')
        self.git('config','user.email','fixture@example.invalid')
        self.git('checkout','-q','-B',BRANCH,BAD+'^')
        self.git('init','-q','--bare',str(self.remote))
        self.git('push','-q','origin',BRANCH)
        self.git('read-tree','--reset','-u',BAD)
        hooks=self.repo/'.git/hooks'
        tools=hooks/'v3-publication'
        tools.mkdir()
        subprocess.run(['go','build','-o',tools/'checkpoint-guard','./cmd/checkpoint-guard'],
                       cwd=ROOT/'runtime/v3',check=True)
        shutil.copyfile(ROOT/'runtime/v3/publication.py',tools/'publication.py')
        for name in ('pre-commit','pre-push'):
            h=hooks/name
            h.write_text(f'#!/bin/sh\nexec python3 .git/hooks/v3-publication/publication.py {name} "$@"\n')
            h.chmod(0o755)

    def test_cp203(self):
        self.assertEqual(self.git('write-tree'),self.git('rev-parse',BAD+'^{tree}'))
        self.git('commit','-qm','publication')
        self.assertEqual(self.git('show','HEAD:'+STATE),self.git('show',BAD+':'+STATE).replace(
            '\nCheckpoint: 202\n','\nCheckpoint: 203\n'))
        self.assertEqual(self.git('diff','--name-only',BAD,'HEAD'),STATE)
        self.assertEqual(self.git('status','--porcelain'),'')
        self.git('push','origin',BRANCH)

    def test_interrupted_registration(self):
        self.git('read-tree','--reset','-u','HEAD')
        registration=self.git('rev-parse','HEAD')
        f=self.repo/'runtime/v3/recovered_test.go'
        f.write_text('package v3\n')
        self.git('add',str(f))
        self.git('commit','-qm','Preserve interrupted tests','-m','Interrupted-registration: '+registration)
        def stage():
            self.git('checkout',BAD,'--','workflow/v3')
        stage()
        self.git('commit','-qm','unpublished interruption',fail=True)
        self.git('read-tree','--reset','-u','HEAD')
        self.git('push','origin',BRANCH)
        stage()
        self.git('commit','-qm','resume')
        self.git('push','origin',BRANCH)
        self.assertIn('Checkpoint: 203\n',(self.repo/STATE).read_text())
        self.assertEqual(f.read_text(),'package v3\n')

    def test_push_committed_omission(self):
        self.git('push','origin',BAD+':refs/heads/'+BRANCH,fail=True)

    def test_ambiguous_or_unstaged(self):
        state=self.repo/STATE
        old=state.read_text()
        for text in [old.replace('Microtask: L08','Microtask: L09'),
                     old.replace('completed at CP203','completed at CP204'),
                     old.replace('Checkpoint: 202','Checkpoint: 201'),
                     old+'\nCheckpoint: 203\n']:
            state.write_text(text)
            self.git('add',STATE)
            self.git('commit','-qm','ambiguous',fail=True)
            self.assertEqual(state.read_text(),text)
        state.write_text(old)
        self.git('add',STATE)
        state.write_text(old+'\nuser edit')
        self.git('commit','-qm','unstaged',fail=True)
        self.assertTrue(state.read_text().endswith('user edit'))

    def test_missing_pointers(self):
        state=self.repo/STATE
        state.write_text(''.join(line for line in state.read_text().splitlines(True)
                                 if not line.startswith(('Checkpoint:','Checkpoint record:'))))
        self.git('add',STATE)
        self.git('commit','-qm','omissions')
        self.assertIn('Checkpoint record: workflow/v3/checkpoints/CP203.md',state.read_text())
        self.assertIn('Checkpoint: 203\n',state.read_text())

if __name__=='__main__':
    unittest.main()
