"""Independent regression tests for the E13 one-registration boundary.

Text verdicts run offline on synthetic state; fixture tests drive the
real evolution/transition.py register and finish inside a disposable
temporary Git checkout with a local tracking ref. No network is ever
used and fixture mutations never touch the real checkout.
"""
import subprocess
import sys
import tempfile
import unittest
from pathlib import Path

import boundary

TRANSITION = (Path(__file__).resolve().parents[2]
              / 'evolution' / 'transition.py')
UNIT = 'E13'
TITLE = 'E13 One registration per invocation'
SUCCESSOR_UNIT = 'E14'
SUCCESSOR_TITLE = 'E14 Independent handoff regression'
REG = 'V3-ROAD-005-E13-ATTEMPT-1 registered at '
BASE_SHA = 'a' * 40
OTHER_SHA = 'b' * 40
TRUSTED = 'https://github.com/tamzrod/operation_cwal.git'


def state(attempt='NONE', execution='ARMED_AUTONOMOUS', checkpoint='12',
          next_action='Execute E13 only.', microtask=TITLE):
    """One synthetic V3-P004 state text matching the real layout."""
    return ('# CWAL V3 evolution state\n'
            'Version: 3\n'
            'Package ID: V3-P004\n'
            'Branch: v3-evolution-01\n'
            'Trusted upstream: origin/v3-evolution-01\n'
            'Target repository: tamzrod/operation_cwal\n'
            'Scope: V3-ROAD-005\n'
            'Baseline: ' + '0' * 40 + '\n'
            'Status: TASK_IN_PROGRESS\n'
            'Execution: ' + execution + '\n'
            'Checkpoint: ' + checkpoint + '\n'
            '\n'
            '## CURRENT\n'
            'Task: V3-P004-EVOLUTION\n'
            'Task record: workflow/v3/tasks/V3-P004-EVOLUTION.md\n'
            'Role: candidate implementer only\n'
            'Status: IN_PROGRESS\n'
            'Microtask: ' + microtask + '\n'
            'Attempt: ' + attempt + '\n'
            'Next action: ' + next_action + '\n')


def registered(parent=BASE_SHA):
    return state(attempt=REG + parent)


def finished(parent=BASE_SHA):
    return state(attempt=REG + parent + ' completed', execution='HOLD',
                 checkpoint='13', next_action='STOP for independent review.')


class BoundaryTextTests(unittest.TestCase):
    """Pure offline verdicts; no Git and no filesystem access."""

    def test_registration_transition_allowed(self):
        verdict = boundary.verify_registration(state(), registered(),
                                               UNIT, BASE_SHA)
        self.assertTrue(verdict[0], verdict)
        self.assertEqual(verdict[1], boundary.OK)

    def test_completion_transition_allowed(self):
        verdict = boundary.verify_completion(registered(), finished(),
                                             UNIT, BASE_SHA)
        self.assertTrue(verdict[0], verdict)
        self.assertEqual(verdict[1], boundary.OK)

    def test_duplicate_registration_rejected(self):
        duplicate = state(attempt=REG + BASE_SHA + '; ' + REG + BASE_SHA)
        verdict = boundary.verify_registration(state(), duplicate,
                                               UNIT, BASE_SHA)
        self.assertFalse(verdict[0])
        self.assertEqual(verdict[1], boundary.DUPLICATE_REGISTRATION)

    def test_malformed_fields_rejected(self):
        broken = state(checkpoint='twelve')
        verdict = boundary.verify_registration(state(), broken,
                                               UNIT, BASE_SHA)
        self.assertFalse(verdict[0])
        self.assertEqual(verdict[1], boundary.MALFORMED_FIELD)
        missing = state().replace('Attempt: NONE\n', '')
        verdict = boundary.verify_registration(state(), missing,
                                               UNIT, BASE_SHA)
        self.assertFalse(verdict[0])
        self.assertEqual(verdict[1], boundary.MISSING_FIELD)

    def test_wrong_unit_and_parent_rejected(self):
        foreign = state(attempt='V3-ROAD-005-E14-ATTEMPT-1 registered at '
                         + BASE_SHA)
        verdict = boundary.verify_registration(state(), foreign,
                                               UNIT, BASE_SHA)
        self.assertFalse(verdict[0])
        self.assertEqual(verdict[1], boundary.WRONG_UNIT)
        stale = state(attempt=REG + OTHER_SHA)
        verdict = boundary.verify_registration(state(), stale,
                                               UNIT, BASE_SHA)
        self.assertFalse(verdict[0])
        self.assertEqual(verdict[1], boundary.INVALID_PARENT)

    def test_skipped_unit_rejected(self):
        jumped = state(attempt=REG + BASE_SHA + ' completed',
                       execution='HOLD', checkpoint='14',
                       next_action='STOP for independent review.')
        verdict = boundary.verify_completion(registered(), jumped,
                                             UNIT, BASE_SHA)
        self.assertFalse(verdict[0])
        self.assertEqual(verdict[1], boundary.SKIPPED_UNIT)
        wrong = state(microtask=SUCCESSOR_TITLE)
        verdict = boundary.verify_registration(state(), wrong,
                                               UNIT, BASE_SHA)
        self.assertFalse(verdict[0])
        self.assertEqual(verdict[1], boundary.WRONG_UNIT)

    def test_pending_dirty_result_rejected(self):
        armed = state(attempt=REG + BASE_SHA + ' completed',
                      checkpoint='13',
                      next_action='STOP for independent review.')
        verdict = boundary.verify_completion(registered(), armed,
                                             UNIT, BASE_SHA)
        self.assertFalse(verdict[0])
        self.assertEqual(verdict[1], boundary.PENDING_RESULT)
        pending = state(attempt=REG + BASE_SHA, execution='HOLD',
                        checkpoint='13',
                        next_action='STOP for independent review.')
        verdict = boundary.verify_completion(registered(), pending,
                                             UNIT, BASE_SHA)
        self.assertFalse(verdict[0])
        self.assertEqual(verdict[1], boundary.PENDING_RESULT)

    def test_executable_successor_rejected(self):
        armed = state(attempt=REG + BASE_SHA + ' completed',
                      execution='HOLD', checkpoint='13',
                      next_action='Execute E14 only.')
        verdict = boundary.verify_completion(registered(), armed,
                                             UNIT, BASE_SHA)
        self.assertFalse(verdict[0])
        self.assertEqual(verdict[1], boundary.EXECUTABLE_SUCCESSOR)

    def test_legacy_direct_rearm_rejected_against_hold(self):
        good = boundary.verify_completion(registered(), finished(),
                                          UNIT, BASE_SHA)
        self.assertTrue(good[0], good)
        legacy = boundary.legacy_successor_state(finished(), SUCCESSOR_UNIT,
                                                 SUCCESSOR_TITLE)
        self.assertIn('Execution: ARMED_AUTONOMOUS', legacy)
        self.assertIn('Execute E14 only.', legacy)
        rearm = boundary.verify_registration(finished(), legacy,
                                             UNIT, BASE_SHA)
        self.assertFalse(rearm[0])
        self.assertEqual(rearm[1], boundary.DUPLICATE_REGISTRATION)
        foreign = boundary.verify_registration(finished(), legacy,
                                               SUCCESSOR_UNIT, BASE_SHA)
        self.assertFalse(foreign[0])
        self.assertEqual(foreign[1], boundary.WRONG_UNIT)
        crossed = boundary.verify_completion(registered(), legacy,
                                             UNIT, BASE_SHA)
        self.assertFalse(crossed[0])
        self.assertEqual(crossed[1], boundary.WRONG_UNIT)


class E18IdentityBindingTests(unittest.TestCase):
    """E18: completion binds to the exact canonical registered identity."""

    ID = 'V3-ROAD-005-E13-ATTEMPT-1'

    def registered_id(self, identity, parent=BASE_SHA):
        return state(attempt=identity + ' registered at ' + parent)

    def finished_id(self, identity, parent=BASE_SHA):
        return state(attempt=identity + ' registered at ' + parent
                     + ' completed', execution='HOLD', checkpoint='13',
                     next_action='STOP for independent review.')

    def test_changed_ordinal_rejected(self):
        done = self.finished_id('V3-ROAD-005-E13-ATTEMPT-2')
        verdict = boundary.verify_completion(
            self.registered_id(self.ID), done, UNIT, BASE_SHA)
        self.assertFalse(verdict[0])
        self.assertEqual(verdict[1], boundary.IDENTITY_MISMATCH)

    def test_foreign_roadmap_rejected_in_both_verdicts(self):
        foreign = 'V3-ROAD-999-E13-ATTEMPT-1'
        reg = boundary.verify_registration(
            state(), self.registered_id(foreign), UNIT, BASE_SHA)
        self.assertFalse(reg[0])
        self.assertEqual(reg[1], boundary.WRONG_UNIT)
        done = boundary.verify_completion(
            self.registered_id(self.ID), self.finished_id(foreign),
            UNIT, BASE_SHA)
        self.assertFalse(done[0])
        self.assertEqual(done[1], boundary.WRONG_UNIT)

    def test_substituted_unit_rejected(self):
        done = self.finished_id('V3-ROAD-005-E14-ATTEMPT-1')
        verdict = boundary.verify_completion(
            self.registered_id(self.ID), done, UNIT, BASE_SHA)
        self.assertFalse(verdict[0])
        self.assertEqual(verdict[1], boundary.WRONG_UNIT)

    def test_noncanonical_ordinals_rejected(self):
        for ordinal in ('0', '01'):
            bad = 'V3-ROAD-005-E13-ATTEMPT-' + ordinal
            reg = boundary.verify_registration(
                state(), self.registered_id(bad), UNIT, BASE_SHA)
            self.assertFalse(reg[0], bad)
            self.assertEqual(reg[1], boundary.MALFORMED_FIELD, bad)
            done = boundary.verify_completion(
                self.registered_id(self.ID), self.finished_id(bad),
                UNIT, BASE_SHA)
            self.assertFalse(done[0], bad)
            self.assertEqual(done[1], boundary.MALFORMED_FIELD, bad)
        junk = 'V3-ROAD-005-E13-ATTEMPT-1x'
        reg = boundary.verify_registration(
            state(), self.registered_id(junk), UNIT, BASE_SHA)
        self.assertFalse(reg[0])
        self.assertEqual(reg[1], boundary.MALFORMED_FIELD)

    def test_multigit_canonical_ordinal_allowed(self):
        identity = 'V3-ROAD-005-E13-ATTEMPT-12'
        reg = boundary.verify_registration(
            state(), self.registered_id(identity), UNIT, BASE_SHA)
        self.assertTrue(reg[0], reg)
        self.assertEqual(reg[1], boundary.OK)
        done = boundary.verify_completion(
            self.registered_id(identity), self.finished_id(identity),
            UNIT, BASE_SHA)
        self.assertTrue(done[0], done)
        self.assertEqual(done[1], boundary.OK)

    def test_completion_preserves_registered_parent(self):
        done = self.finished_id(self.ID, parent=OTHER_SHA)
        verdict = boundary.verify_completion(
            self.registered_id(self.ID), done, UNIT, BASE_SHA)
        self.assertFalse(verdict[0])
        self.assertEqual(verdict[1], boundary.INVALID_PARENT)

    def test_duplicate_completed_entries_rejected(self):
        entry = self.ID + ' registered at ' + BASE_SHA + ' completed'
        dup = state(attempt=entry + '; ' + entry, execution='HOLD',
                    checkpoint='13',
                    next_action='STOP for independent review.')
        verdict = boundary.verify_completion(
            self.registered_id(self.ID), dup, UNIT, BASE_SHA)
        self.assertFalse(verdict[0])
        self.assertEqual(verdict[1], boundary.DUPLICATE_REGISTRATION)


class TransitionFixtureTests(unittest.TestCase):
    """Drives the real transition.py in a disposable offline fixture."""

    def setUp(self):
        tmp = tempfile.TemporaryDirectory(prefix='e13-boundary-')
        self.addCleanup(tmp.cleanup)
        self.base = Path(tmp.name)
        self.repo = self.base / 'work'
        self.repo.mkdir()
        self.state_path = self.repo / 'workflow' / 'v3' / 'state.md'
        self._git('init', '-b', 'v3-evolution-01', str(self.repo))
        self._git('remote', 'add', 'origin', TRUSTED)
        self._write_state(state())
        self._git('add', 'workflow/v3/state.md')
        self._commit('Base state')
        self.parent = self._git('rev-parse', 'HEAD').strip()
        self._git('update-ref', 'refs/remotes/origin/v3-evolution-01',
                  self.parent)
        self._git('config', 'branch.v3-evolution-01.remote', 'origin')
        self._git('config', 'branch.v3-evolution-01.merge',
                  'refs/heads/v3-evolution-01')

    def _git(self, *args):
        done = subprocess.run(
            ['git', '-c', 'user.name=e13',
             '-c', 'user.email=e13@example.invalid',
             '-c', 'commit.gpgsign=false', *args],
            cwd=str(self.repo), check=True, capture_output=True, text=True)
        return done.stdout

    def _commit(self, message):
        self._git('commit', '-m', message)

    def _write_state(self, text):
        self.state_path.parent.mkdir(parents=True, exist_ok=True)
        self.state_path.write_text(text)

    def _run(self, action):
        return subprocess.run(
            [sys.executable, '-B', str(TRANSITION), action],
            cwd=str(self.repo), capture_output=True, text=True)

    def _register(self):
        done = self._run('register')
        self.assertEqual(done.returncode, 0, done.stderr)
        text = self.state_path.read_text()
        self._git('add', 'workflow/v3/state.md')
        self._commit('Register V3-ROAD-005-E13-ATTEMPT-1')
        return text

    def _finish(self):
        checkpoint = (self.repo / 'workflow' / 'v3'
                      / 'checkpoints' / 'V3-P004-E13.md')
        checkpoint.parent.mkdir(parents=True, exist_ok=True)
        checkpoint.write_text('# E13 checkpoint\n')
        done = self._run('finish')
        self.assertEqual(done.returncode, 0, done.stderr)
        return self.state_path.read_text()

    def test_transition_publishes_hold_and_boundary_accepts(self):
        before = state()
        reg = self._register()
        self.assertIn('Attempt: ' + REG + self.parent, reg)
        self.assertTrue(
            boundary.verify_registration(before, reg, UNIT, self.parent)[0])
        done = self._finish()
        self.assertIn('Execution: HOLD', done)
        self.assertIn('Checkpoint: 13', done)
        self.assertIn(REG + self.parent + ' completed', done)
        self.assertIn('Next action: STOP for independent review.', done)
        self.assertTrue(
            boundary.verify_completion(reg, done, UNIT, self.parent)[0])

    def test_second_register_after_finish_refused(self):
        self._register()
        done_text = self._finish()
        self._git('add', 'workflow/v3/state.md')
        self._commit('Finish E13')
        before_bytes = self.state_path.read_bytes()
        refs_before = self._git('show-ref')
        done = self._run('register')
        self.assertNotEqual(done.returncode, 0)
        self.assertIn('refused', done.stderr)
        self.assertEqual(self.state_path.read_bytes(), before_bytes)
        self.assertEqual(self._git('show-ref'), refs_before)
        rearm = boundary.verify_registration(done_text, done_text,
                                             UNIT, self.parent)
        self.assertFalse(rearm[0])
        self.assertEqual(rearm[1], boundary.DUPLICATE_REGISTRATION)


if __name__ == '__main__':
    unittest.main()
