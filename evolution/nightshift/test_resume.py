"""Independent regression tests for the E04 resume eligibility reader."""
import copy
import hashlib
import subprocess
import tempfile
import unittest
from pathlib import Path
from unittest.mock import patch

import resume

ATTEMPT = "V3-ROAD-005-E04-ATTEMPT-1"


class ResumeFixture(unittest.TestCase):
    def setUp(self):
        tmp = tempfile.TemporaryDirectory(prefix='e04-resume-')
        self.addCleanup(tmp.cleanup)
        self.base = Path(tmp.name)
        self.upstream = self.base / 'upstream.git'
        self.repo = self.base / 'work'
        self._git('init', '--bare', '-b', 'main', str(self.upstream))
        self._git('init', '-b', 'main', str(self.repo))
        self._git('remote', 'add', 'origin', str(self.upstream),
                  cwd=self.repo)
        (self.repo / 'state.md').write_text('# state\nAttempt: NONE\n')
        self._git('add', 'state.md', cwd=self.repo)
        self._commit('Base state', cwd=self.repo)
        parent = self._git('rev-parse', 'HEAD', cwd=self.repo).strip()
        (self.repo / 'state.md').write_text(
            '# state\nAttempt: ' + ATTEMPT + ' registered at ' + parent
            + '\n')
        self._git('add', 'state.md', cwd=self.repo)
        self._commit('Register ' + ATTEMPT, cwd=self.repo)
        self._git('push', '-u', 'origin', 'main', cwd=self.repo)
        self.draft_bytes = b'attempt draft bytes\n'
        self.draft = self.repo / 'draft-e04.bin'
        self.draft.write_bytes(self.draft_bytes)
        self.approved = self.repo

    def _git(self, *args, cwd=None):
        done = subprocess.run(
            ['git', '-c', 'user.name=e04',
             '-c', 'user.email=e04@example.invalid',
             '-c', 'commit.gpgsign=false', *args],
            cwd=str(cwd or self.base), check=True,
            capture_output=True, text=True)
        return done.stdout

    def _commit(self, message, cwd):
        self._git('commit', '-m', message, cwd=cwd)

    def make_observation(self, **overrides):
        registration = {'attempt': ATTEMPT,
                        'upstream': str(self.upstream), 'published': True}
        observation = {
            'attempt': ATTEMPT,
            'effect': 'none',
            'retries': 0,
            'summary_ok': True,
            'settled_idle': True,
            'writer_owned': True,
            'exclusive_writer': True,
            'pending': {'tools': 0, 'forms': 0, 'permissions': 0,
                        'inbox': 0},
            'registration': registration,
            'registrations': [registration],
            'drafts': ['draft-e04.bin'],
            'receipts': [{'evidence_id': ATTEMPT + '-R1',
                          'name': 'draft-e04.bin',
                          'sha256':
                              hashlib.sha256(self.draft_bytes).hexdigest(),
                          'completed': True}],
        }
        observation.update(overrides)
        return observation

    def verdict(self, observation=None, **kwargs):
        return resume.evaluate(self.repo,
                               observation if observation is not None
                               else self.make_observation(),
                               kwargs.get('trusted_remote',
                                          str(self.upstream)),
                               kwargs.get('branch', 'main'),
                               kwargs.get('approved_root', self.approved))


class EligibleFixture(ResumeFixture):
    def test_eligible_fixture_resumes(self):
        result = self.verdict()
        self.assertEqual(result['decision'], 'resume')
        self.assertEqual(result['reasons'], [])
        self.assertEqual(result['attempt'], ATTEMPT)
        self.assertEqual(result['retries'], 0)
        self.assertEqual(result['head'], result['remote_sha'])

    def test_retry_boundary_two_resumes_three_exhausts(self):
        self.assertEqual(self.verdict(
            self.make_observation(retries=2))['decision'], 'resume')
        held = self.verdict(self.make_observation(retries=3))
        self.assertEqual(held['decision'], 'hold')
        self.assertIn('retry limit of 3 reached', held['reasons'])

    def test_state_only_registration_is_the_published_head(self):
        result = self.verdict()
        self.assertEqual(result['head'],
                         self._git('rev-parse', 'HEAD', cwd=self.repo)
                         .strip())
        files = self._git('diff-tree', '--no-commit-id', '--name-only',
                          '-r', '--root', 'HEAD', cwd=self.repo).split('\n')
        self.assertEqual([f for f in files if f], ['state.md'])


class RejectedEvidence(ResumeFixture):
    def test_stale_receipt_bytes_rejected(self):
        self.draft.write_bytes(b'tampered draft bytes\n')
        held = self.verdict()
        self.assertEqual(held['decision'], 'hold')
        self.assertIn('receipt bytes do not match', held['reasons'])

    def test_foreign_evidence_rejected(self):
        observation = self.make_observation()
        observation['receipts'][0]['evidence_id'] = 'V3-ROAD-005-E03-ATTEMPT-1-R1'
        held = self.verdict(observation)
        self.assertIn('evidence is foreign', held['reasons'])

    def test_empty_attempt_and_evidence_ids_rejected(self):
        observation = self.make_observation(
            attempt='', registration={'attempt': '',
                                      'upstream': str(self.upstream),
                                      'published': True})
        observation['receipts'][0]['evidence_id'] = ''
        held = self.verdict(observation)
        self.assertIn('attempt identity is empty', held['reasons'])
        self.assertIn('evidence identity is empty', held['reasons'])

    def test_missing_receipt_rejected(self):
        held = self.verdict(self.make_observation(receipts=[]))
        self.assertIn('no completed receipt', held['reasons'])

    def test_duplicate_evidence_identity_rejected(self):
        observation = self.make_observation()
        duplicate = dict(observation['receipts'][0])
        observation['receipts'].append(duplicate)
        held = self.verdict(observation)
        self.assertIn('duplicate evidence identity', held['reasons'])


class RejectedPaths(ResumeFixture):
    def test_escaping_draft_path_rejected(self):
        held = self.verdict(self.make_observation(drafts=['../escape.bin']))
        self.assertIn('draft path is not confined', held['reasons'])
        self.assertIn('untracked set differs from approved drafts',
                      held['reasons'])

    def test_missing_draft_rejected(self):
        held = self.verdict(self.make_observation(drafts=['missing.bin']))
        self.assertIn('draft path is not confined', held['reasons'])

    def test_symlink_draft_rejected(self):
        outside = self.base / 'outside.bin'
        outside.write_bytes(self.draft_bytes)
        link = self.repo / 'draft-e04.bin'
        link.unlink()
        link.symlink_to(outside)
        held = self.verdict()
        self.assertIn('draft path is not confined', held['reasons'])

    def test_receipt_outside_approved_root_rejected(self):
        outside = self.base / 'receipt.bin'
        outside.write_bytes(self.draft_bytes)
        observation = self.make_observation(
            receipts=[{'evidence_id': ATTEMPT + '-R1',
                       'name': '../receipt.bin',
                       'sha256':
                           hashlib.sha256(self.draft_bytes).hexdigest(),
                       'completed': True}])
        held = self.verdict(observation)
        self.assertIn('receipt path is not confined', held['reasons'])

    def test_subdirectory_approved_root_confines(self):
        drafts = self.repo / 'drafts'
        drafts.mkdir()
        inner = drafts / 'draft-e04.bin'
        inner.write_bytes(self.draft_bytes)
        self.draft.unlink()
        self._git('add', 'drafts/draft-e04.bin', cwd=self.repo)
        observation = self.make_observation(
            drafts=['drafts/draft-e04.bin'],
            receipts=[{'evidence_id': ATTEMPT + '-R1',
                       'name': 'drafts/draft-e04.bin',
                       'sha256':
                           hashlib.sha256(self.draft_bytes).hexdigest(),
                       'completed': True}])
        held = self.verdict(observation, approved_root=drafts)
        self.assertIn('tracked changes are pending', held['reasons'])
        self.assertNotIn('draft path is not confined', held['reasons'])
        self.assertNotIn('receipt path is not confined', held['reasons'])
        self.assertNotIn('receipt bytes do not match', held['reasons'])


class RejectedState(ResumeFixture):
    def test_unknown_and_unconfirmed_effects_rejected(self):
        held = self.verdict(self.make_observation(effect='teleport'))
        self.assertIn('unknown effect', held['reasons'])
        held = self.verdict(self.make_observation(effect='write-unconfirmed'))
        self.assertIn('effect is unconfirmed', held['reasons'])

    def test_masked_summary_failure_rejected(self):
        held = self.verdict(self.make_observation(summary_ok=False))
        self.assertIn('failed summary masked by idle success',
                      held['reasons'])

    def test_plain_summary_failure_rejected(self):
        held = self.verdict(self.make_observation(summary_ok=False,
                                                  settled_idle=False))
        self.assertIn('failed summary', held['reasons'])
        self.assertIn('worker is not settled idle', held['reasons'])

    def test_writer_ownership_rejected(self):
        held = self.verdict(self.make_observation(exclusive_writer=False))
        self.assertIn('writer ownership is not exclusive', held['reasons'])
        held = self.verdict(self.make_observation(writer_owned=False))
        self.assertIn('writer ownership is not exclusive', held['reasons'])

    def test_pending_work_rejected(self):
        pending = {'tools': 0, 'forms': 1, 'permissions': 0, 'inbox': 2}
        held = self.verdict(self.make_observation(pending=pending))
        self.assertIn('pending forms work remains', held['reasons'])
        self.assertIn('pending inbox work remains', held['reasons'])

    def test_duplicate_attempt_registration_rejected(self):
        observation = self.make_observation()
        observation['registrations'].append(dict(observation['registration']))
        held = self.verdict(observation)
        self.assertIn('duplicate attempt registration', held['reasons'])

    def test_unpublished_registration_rejected(self):
        registration = {'attempt': ATTEMPT,
                        'upstream': str(self.upstream), 'published': False}
        observation = self.make_observation(registration=registration,
                                            registrations=[registration])
        held = self.verdict(observation)
        self.assertIn('registration is not published', held['reasons'])

    def test_ahead_of_upstream_rejected(self):
        (self.repo / 'state.md').write_text('# state\nAttempt: x\n')
        self._git('add', 'state.md', cwd=self.repo)
        self._commit('Unpublished change', cwd=self.repo)
        held = self.verdict()
        self.assertIn('publication is not exact', held['reasons'])

    def test_tracked_change_pending_rejected(self):
        (self.repo / 'state.md').write_text('# dirty\n')
        held = self.verdict()
        self.assertIn('tracked changes are pending', held['reasons'])

    def test_extra_untracked_file_rejected(self):
        (self.repo / 'extra.txt').write_bytes(b'x')
        held = self.verdict()
        self.assertIn('untracked set differs from approved drafts',
                      held['reasons'])

    def test_untrusted_remote_rejected(self):
        other = self.base / 'other.git'
        self._git('init', '--bare', '-b', 'main', str(other))
        self._git('remote', 'set-url', 'origin', str(other), cwd=self.repo)
        self._git('push', 'origin', 'main', cwd=self.repo)
        held = self.verdict()
        self.assertIn('remote is not the trusted one', held['reasons'])
        self.assertNotIn('publication is not exact', held['reasons'])


class PublishedRegistration(ResumeFixture):
    """E08: eligibility is bound to the actual published registration."""

    def _variant_repo(self, name, tip_line, extra_file=None,
                      base_line='Attempt: NONE', commits=2):
        """One disposable repo publishing a single registration variant."""
        upstream = self.base / (name + '.git')
        repo = self.base / name
        self._git('init', '--bare', '-b', 'main', str(upstream))
        self._git('init', '-b', 'main', str(repo))
        self._git('remote', 'add', 'origin', str(upstream), cwd=repo)
        (repo / 'state.md').write_text('# state\n' + base_line + '\n')
        self._git('add', 'state.md', cwd=repo)
        self._commit('Base state', cwd=repo)
        if commits == 2:
            parent = self._git('rev-parse', 'HEAD', cwd=repo).strip()
            line = tip_line(parent) if callable(tip_line) else tip_line
            (repo / 'state.md').write_text('# state\n' + line + '\n')
            self._git('add', 'state.md', cwd=repo)
            if extra_file is not None:
                (repo / extra_file).write_text('extra\n')
                self._git('add', extra_file, cwd=repo)
            self._commit('Register ' + ATTEMPT, cwd=repo)
        self._git('push', '-u', 'origin', 'main', cwd=repo)
        (repo / 'draft-e04.bin').write_bytes(self.draft_bytes)
        return upstream, repo

    def _held(self, upstream, repo):
        observation = self.make_observation()
        observation['registration']['upstream'] = str(upstream)
        observation['registrations'] = [observation['registration']]
        held = resume.evaluate(repo, observation,
                               str(upstream), 'main', repo)
        self.assertEqual(held['decision'], 'hold')
        return held

    def test_matched_control_published_registration_resumes(self):
        result = self.verdict()
        self.assertEqual(result['decision'], 'resume')
        self.assertEqual(result['reasons'], [])

    def test_legacy_attempt_none_root_tip_holds(self):
        # Original finding reproduced: the first eligible fixture was a
        # single root commit publishing Attempt NONE and it resumed.
        upstream, repo = self._variant_repo('legacy', 'Attempt: NONE',
                                            commits=1)
        held = self._held(upstream, repo)
        self.assertEqual(held['reasons'], ['published tip has no parent'])

    def test_published_none_after_registration_holds(self):
        upstream, repo = self._variant_repo(
            'nonetip', 'Attempt: NONE',
            base_line='Attempt: ' + ATTEMPT + ' registered at ' + 'f' * 40)
        held = self._held(upstream, repo)
        self.assertEqual(held['reasons'], ['published tip is unrelated'])

    def test_unrelated_published_tip_holds(self):
        # Original finding reproduced: a later unrelated published tip
        # also resumed under the old checks.
        (self.repo / 'unrelated.txt').write_text('unrelated\n')
        self._git('add', 'unrelated.txt', cwd=self.repo)
        self._commit('unrelated', cwd=self.repo)
        self._git('push', 'origin', 'main', cwd=self.repo)
        held = self.verdict()
        self.assertEqual(held['decision'], 'hold')
        self.assertEqual(held['reasons'],
                         ['published tip is not a registration'])

    def test_duplicate_published_registration_holds(self):
        upstream, repo = self._variant_repo(
            'dup',
            lambda p: ('Attempt: ' + ATTEMPT + ' registered at ' + p
                       + '\nAttempt: ' + ATTEMPT + ' registered at ' + p))
        held = self._held(upstream, repo)
        self.assertEqual(held['reasons'], ['duplicate registration'])

    def test_malformed_published_registration_holds(self):
        upstream, repo = self._variant_repo(
            'malformed', lambda p: 'Attempt: ' + ATTEMPT)
        held = self._held(upstream, repo)
        self.assertEqual(held['reasons'], ['registration is malformed'])

    def test_foreign_published_registration_holds(self):
        upstream, repo = self._variant_repo(
            'foreign',
            lambda p: 'Attempt: V3-ROAD-005-E03-ATTEMPT-1 registered at ' + p)
        held = self._held(upstream, repo)
        self.assertEqual(held['reasons'],
                         ['published registration is foreign'])

    def test_stale_published_registration_holds(self):
        upstream, repo = self._variant_repo(
            'stale',
            lambda p: 'Attempt: ' + ATTEMPT + ' registered at ' + '0' * 40)
        held = self._held(upstream, repo)
        self.assertEqual(held['reasons'], ['registration is stale'])

    def test_extra_files_in_registration_commit_hold(self):
        upstream, repo = self._variant_repo(
            'extra', lambda p: 'Attempt: ' + ATTEMPT + ' registered at ' + p,
            extra_file='notes.txt')
        held = self._held(upstream, repo)
        self.assertEqual(held['reasons'],
                         ['published tip changes extra files'])

    def test_multiple_parent_published_tip_holds(self):
        self._git('checkout', '-b', 'side', cwd=self.repo)
        (self.repo / 'side.txt').write_text('side\n')
        self._git('add', 'side.txt', cwd=self.repo)
        self._commit('side', cwd=self.repo)
        self._git('checkout', 'main', cwd=self.repo)
        (self.repo / 'main2.txt').write_text('main\n')
        self._git('add', 'main2.txt', cwd=self.repo)
        self._commit('main tip', cwd=self.repo)
        self._git('merge', 'side', '-m', 'merge', cwd=self.repo)
        self._git('push', 'origin', 'main', cwd=self.repo)
        held = self.verdict()
        self.assertEqual(held['decision'], 'hold')
        self.assertEqual(held['reasons'],
                         ['published tip has multiple parents'])


class E19Binding(ResumeFixture):
    """E19: origin verified before contact; receipts bound to the draft."""

    def _spy_git(self):
        return patch.object(resume, '_git', wraps=resume._git)

    def test_untrusted_remote_makes_no_remote_contact(self):
        with self._spy_git() as calls:
            held = self.verdict(
                trusted_remote=str(self.base / 'elsewhere.git'))
        self.assertEqual(held['decision'], 'hold')
        self.assertIn('remote is not the trusted one', held['reasons'])
        self.assertNotIn('publication is not exact', held['reasons'])
        self.assertFalse(any(c.args[1] == 'ls-remote'
                             for c in calls.call_args_list))

    def test_trusted_remote_contacts_origin_once(self):
        with self._spy_git() as calls:
            result = self.verdict()
        self.assertEqual(result['decision'], 'resume')
        listing = [c for c in calls.call_args_list if c.args[1] == 'ls-remote']
        self.assertEqual(len(listing), 1)
        self.assertEqual(listing[0].args[2:], ('origin', 'refs/heads/main'))

    def test_unrelated_receipt_does_not_attest_draft(self):
        observation = self.make_observation()
        state_sha = hashlib.sha256(
            (self.repo / 'state.md').read_bytes()).hexdigest()
        observation['receipts'][0].update(name='state.md', sha256=state_sha)
        held = self.verdict(observation)
        self.assertEqual(held['decision'], 'hold')
        self.assertIn('receipt does not attest an approved draft',
                      held['reasons'])
        self.assertIn('no completed receipt', held['reasons'])

    def test_incompleted_draft_receipt_rejected(self):
        observation = self.make_observation()
        observation['receipts'][0]['completed'] = False
        held = self.verdict(observation)
        self.assertEqual(held['decision'], 'hold')
        self.assertIn('receipt is not completed', held['reasons'])
        self.assertIn('no completed receipt', held['reasons'])

    def test_probe_flags_untrusted_without_contact(self):
        with self._spy_git() as calls:
            pub = resume.probe(self.repo, 'main',
                               trusted_remote=str(self.base / 'elsewhere.git'))
        self.assertFalse(pub['trusted'])
        self.assertEqual(pub['remote_sha'], '')
        self.assertFalse(any(c.args[1] == 'ls-remote'
                             for c in calls.call_args_list))

    def test_probe_trusted_control_reports_remote_sha(self):
        with self._spy_git() as calls:
            pub = resume.probe(self.repo, 'main',
                               trusted_remote=str(self.upstream))
        self.assertTrue(pub['trusted'])
        self.assertEqual(pub['remote_sha'],
                         self._git('rev-parse', 'HEAD', cwd=self.repo).strip())
        self.assertTrue(any(c.args[1] == 'ls-remote'
                            for c in calls.call_args_list))


class Preservation(ResumeFixture):
    def test_identity_counters_draft_and_refs_preserved(self):
        observation = self.make_observation()
        before_obs = copy.deepcopy(observation)
        state_before = (self.repo / 'state.md').read_bytes()
        draft_before = self.draft.read_bytes()
        refs_before = self._git('show-ref', cwd=self.repo)
        status_before = self._git('status', '--porcelain', '-uall',
                                  cwd=self.repo)
        result = resume.evaluate(self.repo, observation,
                                 str(self.upstream), 'main', self.approved)
        self.assertEqual(result['decision'], 'resume')
        self.assertEqual(result['attempt'], ATTEMPT)
        self.assertEqual(result['retries'], 0)
        self.assertEqual(observation, before_obs)
        self.assertEqual((self.repo / 'state.md').read_bytes(),
                         state_before)
        self.assertEqual(self.draft.read_bytes(), draft_before)
        self.assertEqual(self._git('show-ref', cwd=self.repo), refs_before)
        self.assertEqual(self._git('status', '--porcelain', '-uall',
                                   cwd=self.repo), status_before)

    def test_held_verdict_also_preserves_everything(self):
        observation = self.make_observation(retries=3)
        before_obs = copy.deepcopy(observation)
        refs_before = self._git('show-ref', cwd=self.repo)
        result = resume.evaluate(self.repo, observation,
                                 str(self.upstream), 'main', self.approved)
        self.assertEqual(result['decision'], 'hold')
        self.assertEqual(result['attempt'], ATTEMPT)
        self.assertEqual(result['retries'], 3)
        self.assertEqual(observation, before_obs)
        self.assertEqual(self._git('show-ref', cwd=self.repo), refs_before)

    def test_non_repo_directory_rejected(self):
        plain = self.base / 'plain'
        plain.mkdir()
        with self.assertRaises(resume.ResumeError):
            resume.evaluate(plain, self.make_observation(),
                            str(self.upstream), 'main', plain)

    def test_probe_rejects_mutating_git_commands(self):
        with self.assertRaises(resume.ResumeError):
            resume._git(self.repo, 'push', 'origin', 'main')
        with self.assertRaises(resume.ResumeError):
            resume._git(self.repo, 'commit', '-m', 'x')

    def test_malformed_observation_rejected(self):
        for broken in ([], {}, self.make_observation(retries=True),
                       self.make_observation(effect=None),
                       self.make_observation(registration=None),
                       self.make_observation(drafts='draft-e04.bin'),
                       self.make_observation(receipts=[{'evidence_id': 'x'}]),
                       self.make_observation(
                           pending={'tools': 0, 'forms': 0,
                                    'permissions': 0})):
            with self.subTest(broken=repr(broken)[:40]):
                with self.assertRaises(resume.ResumeError):
                    resume.evaluate(self.repo, broken,
                                    str(self.upstream), 'main',
                                    self.approved)


if __name__ == '__main__':
    unittest.main()
