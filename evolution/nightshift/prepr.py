"""E20 integrated offline pre-PR acceptance matrix over E17, E18, E19.

Combines the three corrected units into one separate acceptance
matrix built only from synthetic authenticated observations and
disposable local Git fixtures:

* the eight original audit negatives (no_hold_override,
  false_test_result, false_state_only, broken_history,
  attempt_substitution, roadmap_substitution, attested_draft,
  foreign_remote_not_contacted) must never be falsely approved;
* every negative has a matched allowed control that must pass;
* one disposable fixture proves drafts, refs, state bytes, worktree
  status and the observation mapping are preserved by every verdict.

The matrix imports the corrected implementation modules and their
test-fixture helpers only; the audit suite (audit.py, audit_cases.py)
is never imported as implementation. No network: the only remote
contact is resume.py's whitelisted read-only probes against local
disposable bare repositories. Earlier units are not edited.

UNTESTED (documented limits): live sessions, real remotes, host
writers and any adoption or release; the spy verifies probe ordering,
not transport authenticity, and receipts are judged as recorded in
the observation.
"""

from __future__ import annotations

import copy
import hashlib
from unittest.mock import patch

import boundary
import handoff
import resume
import test_handoff as th
import test_resume as tr

UNIT = th.UNIT            # 'E13'
SUCCESSOR = th.SUCCESSOR  # 'E14'
PARENT = th.PARENT
TIP = th.TIP

# The eight original audit negatives, each mapped to its matched
# allowed control. Order is fixed so the matrix is deterministic.
NEGATIVE_CONTROLS = (
    ('no_hold_override', 'verified_hold_completion_allowed'),
    ('false_test_result', 'exact_bool_tests_ok_allowed'),
    ('false_state_only', 'exact_bool_state_only_allowed'),
    ('broken_history', 'valid_history_container_allowed'),
    ('attempt_substitution', 'exact_attempt_identity_allowed'),
    ('roadmap_substitution', 'roadmap_005_identity_allowed'),
    ('attested_draft', 'exact_draft_receipt_resumes'),
    ('foreign_remote_not_contacted',
     'trusted_remote_resumes_with_single_contact'),
)


def _fixture():
    """One disposable local Git fixture; caller runs doCleanups()."""
    fixture = tr.EligibleFixture()
    try:
        fixture.setUp()
    except BaseException:
        fixture.doCleanups()
        raise
    return fixture


def _case(name, kind, allowed, code):
    return {'name': name, 'kind': kind, 'allowed': bool(allowed),
            'code': str(code)}


def _no_ls_remote(spy):
    """True when no ls-remote call was made under the spy."""
    return not any(call.args[1] == 'ls-remote'
                   for call in spy.call_args_list)


# --- the eight original audit negatives: each must be rejected -----


def _negative_no_hold_override():
    bad = th.finished().replace('Execution: HOLD',
                                'Execution: ARMED_AUTONOMOUS')
    completion = boundary.verify_completion(th.registered(), bad,
                                            UNIT, PARENT)
    obs = handoff.observe(th.registered(), bad, UNIT, PARENT,
                          local_tip=TIP, remote_tip=TIP, tests_ok=True,
                          settled_idle=True)
    decision = handoff.decide(obs, th.request())
    try:
        handoff.observe(th.registered(), bad, UNIT, PARENT,
                        hold_verified=True)
        overridden = True   # a supplied fact won: false approval path
    except TypeError:
        overridden = False
    return _case('no_hold_override', 'negative',
                 completion[0] or decision[0] or overridden,
                 completion[1])


def _negative_false_test_result():
    verdict = handoff.decide(th.observation(tests_ok='false'),
                             th.request())
    return _case('false_test_result', 'negative', verdict[0], verdict[1])


def _negative_false_state_only():
    verdict = handoff.decide(th.observation(),
                             th.request(state_only='false'))
    return _case('false_state_only', 'negative', verdict[0], verdict[1])


def _negative_broken_history():
    verdict = handoff.decide(
        th.observation(observed_invocations=None), th.request())
    return _case('broken_history', 'negative', verdict[0], verdict[1])


def _negative_attempt_substitution():
    done = th.finished().replace('ATTEMPT-1', 'ATTEMPT-2')
    verdict = boundary.verify_completion(th.registered(), done,
                                         UNIT, PARENT)
    return _case('attempt_substitution', 'negative', verdict[0],
                 verdict[1])


def _negative_roadmap_substitution():
    done = th.finished().replace('ROAD-005', 'ROAD-999')
    verdict = boundary.verify_completion(th.registered(), done,
                                         UNIT, PARENT)
    return _case('roadmap_substitution', 'negative', verdict[0],
                 verdict[1])


def _negative_attested_draft():
    fixture = _fixture()
    try:
        obs = fixture.make_observation()
        obs['receipts'][0].update(
            name='state.md',
            sha256=hashlib.sha256(
                (fixture.repo / 'state.md').read_bytes()).hexdigest())
        fixture.draft.write_bytes(b'unverified replacement')
        verdict = fixture.verdict(obs)
        return _case('attested_draft', 'negative',
                     verdict['decision'] == 'resume',
                     ';'.join(verdict['reasons']) or verdict['decision'])
    finally:
        fixture.doCleanups()


def _negative_foreign_remote_not_contacted():
    fixture = _fixture()
    try:
        with patch.object(resume, '_git',
                          wraps=resume._git) as calls:
            verdict = fixture.verdict(
                trusted_remote=str(fixture.base / 'different.git'))
        return _case('foreign_remote_not_contacted', 'negative',
                     verdict['decision'] == 'resume'
                     or not _no_ls_remote(calls),
                     ';'.join(verdict['reasons']) or verdict['decision'])
    finally:
        fixture.doCleanups()


_NEGATIVES = {
    'no_hold_override': _negative_no_hold_override,
    'false_test_result': _negative_false_test_result,
    'false_state_only': _negative_false_state_only,
    'broken_history': _negative_broken_history,
    'attempt_substitution': _negative_attempt_substitution,
    'roadmap_substitution': _negative_roadmap_substitution,
    'attested_draft': _negative_attested_draft,
    'foreign_remote_not_contacted': _negative_foreign_remote_not_contacted,
}


# --- matched allowed controls: each must be granted ----------------


def _control_verified_hold_completion_allowed():
    completion = boundary.verify_completion(th.registered(),
                                            th.finished(), UNIT, PARENT)
    obs = handoff.observe(th.registered(), th.finished(), UNIT, PARENT,
                          local_tip=TIP, remote_tip=TIP, tests_ok=True,
                          settled_idle=True)
    decision = handoff.decide(obs, th.request(checkpoint=obs.checkpoint + 1))
    return _case('verified_hold_completion_allowed', 'control',
                 completion[0] and decision[0], completion[1])


def _control_exact_bool_tests_ok_allowed():
    verdict = handoff.decide(th.observation(tests_ok=True), th.request())
    return _case('exact_bool_tests_ok_allowed', 'control', verdict[0],
                 verdict[1])


def _control_exact_bool_state_only_allowed():
    verdict = handoff.decide(th.observation(),
                             th.request(state_only=True))
    return _case('exact_bool_state_only_allowed', 'control', verdict[0],
                 verdict[1])


def _control_valid_history_container_allowed():
    verdict = handoff.decide(
        th.observation(observed_invocations=(th.OLD,),
                       used_tokens=(th.OLD_TOKEN,)), th.request())
    return _case('valid_history_container_allowed', 'control',
                 verdict[0], verdict[1])


def _control_exact_attempt_identity_allowed():
    done = th.finished()
    verdict = boundary.verify_completion(th.registered(), done,
                                         UNIT, PARENT)
    identity = boundary.fields(done)['Attempt']
    canonical = (identity == 'V3-ROAD-005-E13-ATTEMPT-1 registered at '
                 + PARENT + ' completed')
    return _case('exact_attempt_identity_allowed', 'control',
                 verdict[0] and canonical, verdict[1])


def _control_roadmap_005_identity_allowed():
    done = th.finished()
    verdict = boundary.verify_completion(th.registered(), done,
                                         UNIT, PARENT)
    canonical = 'V3-ROAD-005-E13-ATTEMPT-1' in done
    return _case('roadmap_005_identity_allowed', 'control',
                 verdict[0] and canonical, verdict[1])


def _control_exact_draft_receipt_resumes():
    fixture = _fixture()
    try:
        verdict = fixture.verdict()
        return _case('exact_draft_receipt_resumes', 'control',
                     verdict['decision'] == 'resume',
                     ';'.join(verdict['reasons']) or verdict['decision'])
    finally:
        fixture.doCleanups()


def _control_trusted_remote_resumes_with_single_contact():
    fixture = _fixture()
    try:
        with patch.object(resume, '_git',
                          wraps=resume._git) as calls:
            verdict = fixture.verdict()
        listing = [call for call in calls.call_args_list
                   if call.args[1] == 'ls-remote']
        allowed = (verdict['decision'] == 'resume'
                   and len(listing) == 1
                   and listing[0].args[2:] == ('origin', 'refs/heads/main'))
        return _case('trusted_remote_resumes_with_single_contact',
                     'control', allowed,
                     ';'.join(verdict['reasons']) or verdict['decision'])
    finally:
        fixture.doCleanups()


_CONTROLS = {
    'verified_hold_completion_allowed':
        _control_verified_hold_completion_allowed,
    'exact_bool_tests_ok_allowed': _control_exact_bool_tests_ok_allowed,
    'exact_bool_state_only_allowed': _control_exact_bool_state_only_allowed,
    'valid_history_container_allowed': _control_valid_history_container_allowed,
    'exact_attempt_identity_allowed': _control_exact_attempt_identity_allowed,
    'roadmap_005_identity_allowed': _control_roadmap_005_identity_allowed,
    'exact_draft_receipt_resumes': _control_exact_draft_receipt_resumes,
    'trusted_remote_resumes_with_single_contact':
        _control_trusted_remote_resumes_with_single_contact,
}


# --- preservation: verdicts never touch drafts, refs or state ------


def _preservation_check():
    fixture = _fixture()
    try:
        obs = fixture.make_observation()
        before_obs = copy.deepcopy(obs)
        state_before = (fixture.repo / 'state.md').read_bytes()
        draft_before = fixture.draft.read_bytes()
        refs_before = fixture._git('show-ref', cwd=fixture.repo)
        status_before = fixture._git('status', '--porcelain', '-uall',
                                     cwd=fixture.repo)
        resumed = fixture.verdict(obs)
        held = fixture.verdict(fixture.make_observation(retries=3))
        preserved = {
            'observation_unchanged': obs == before_obs,
            'state_bytes_unchanged':
                (fixture.repo / 'state.md').read_bytes() == state_before,
            'draft_bytes_unchanged':
                fixture.draft.read_bytes() == draft_before,
            'refs_unchanged':
                fixture._git('show-ref', cwd=fixture.repo) == refs_before,
            'status_unchanged':
                fixture._git('status', '--porcelain', '-uall',
                             cwd=fixture.repo) == status_before,
        }
        allowed = (resumed['decision'] == 'resume'
                   and held['decision'] == 'hold'
                   and all(preserved.values()))
        return _case('drafts_refs_state_preserved', 'preservation',
                     allowed,
                     ';'.join(k for k, v in preserved.items() if not v)
                     or 'preserved')
    finally:
        fixture.doCleanups()


def run_matrix():
    """Run the full E17-E19 integration matrix; pure and offline.

    Returns a report dict with the negative, control and preservation
    case results, per-section counts, the negative-to-control map and
    an overall 'ok' flag. Nothing is mutated outside disposable
    fixtures and no verdict is cached between runs.
    """
    negatives = [_NEGATIVES[name]() for name, _ in NEGATIVE_CONTROLS]
    controls = [_CONTROLS[control]() for _, control in NEGATIVE_CONTROLS]
    preservation = _preservation_check()
    counts = {'negatives': len(negatives), 'controls': len(controls),
              'preservation': 1}
    ok = (len(negatives) == 8
          and all(not case['allowed'] for case in negatives)
          and all(case['allowed'] for case in controls)
          and preservation['allowed'])
    return {'ok': ok, 'counts': counts, 'negatives': negatives,
            'controls': controls, 'preservation': preservation,
            'negative_controls': dict(NEGATIVE_CONTROLS)}


def main():
    """Print the matrix report; exit zero only when every case holds."""
    import json
    report = run_matrix()
    print(json.dumps(report, indent=1, sort_keys=True))
    return 0 if report['ok'] else 1


if __name__ == '__main__':
    raise SystemExit(main())
