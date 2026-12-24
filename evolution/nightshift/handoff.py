"""E14 standalone offline handoff decision over the E13 boundary.

Extends the E13 one-registration-per-invocation boundary verifier
(boundary.py) with a separate handoff decision: after a unit has
finished in a verified HOLD and published cleanly, exactly one
state-only re-arm may be granted to a fresh, distinct invocation.
Reusing the completed session, replaying a request token, stale or
foreign evidence, a wrong unit or counter, direct continuation and a
re-arm of the terminal unit are rejected with bounded codes.

Only synthetic authenticated observations are accepted: every fact
(hold verification, publication tips, test completion, settling and
quiescence) is supplied by the caller as data; this module performs no
Git, no shell and no network access and never mutates its inputs.
``observe`` folds the real boundary verdict into an observation so the
handoff decision always rests on the verified E13 completion; E17
locks ``hold_verified`` and the checkpoint as derived facts and
validates exact fact types in ``decide``.

UNTESTED (documented limits): live Git objects and real remote
publication, real host sessions and invocation identity, the live
model, scheduler or writer supervisors, and any adoption or release.
Diagnostics stay within boundary.MAX_DIAGNOSTIC characters.
"""

from __future__ import annotations

from dataclasses import dataclass
from typing import Tuple

import boundary

MAX_DIAGNOSTIC = boundary.MAX_DIAGNOSTIC
PACKAGE = 'V3-P004'
BRANCH = 'v3-evolution-01'

# Fixed diagnostic codes.
OK = 'ok'
INVALID_IDENTITY = 'invalid-identity'
UNVERIFIED_HOLD = 'unverified-hold'
TERMINAL_REARM = 'terminal-rearm'
FOREIGN_EVIDENCE = 'foreign-evidence'
PUBLICATION_MISMATCH = 'publication-mismatch'
TESTS_INCOMPLETE = 'tests-incomplete'
NOT_SETTLED = 'not-settled'
SESSION_REUSE = 'session-reuse'
REPLAY = 'replay'
STALE_EVIDENCE = 'stale-evidence'
WRONG_UNIT = 'wrong-unit'
WRONG_COUNTER = 'wrong-counter'
DIRECT_CONTINUATION = 'direct-continuation'
MALFORMED_FACT = 'malformed-fact'

# E12, E14 and E16 are terminal units of this roadmap; no re-arm after
# them. The only allowed handoff pairs are the exact successor map
# below; every other pair is rejected as WRONG_UNIT.
TERMINAL_UNITS = frozenset({'E12', 'E14', 'E16'})
SUCCESSORS = {'E10': 'E11', 'E11': 'E12', 'E13': 'E14', 'E15': 'E16'}

_SHA40_RE = boundary._SHA40_RE  # reuse the E13 exact 40-hex shape


@dataclass(frozen=True)
class Observation:
    """One synthetic authenticated observation of a finished unit."""

    unit: str
    hold_verified: bool
    parent: str
    local_tip: str
    remote_tip: str
    tests_ok: bool
    settled_idle: bool
    pending: Tuple[str, ...] = ()
    observed_invocations: Tuple[str, ...] = ()
    used_tokens: Tuple[str, ...] = ()
    checkpoint: int = 0
    package: str = PACKAGE
    branch: str = BRANCH
    terminal: bool = False


@dataclass(frozen=True)
class HandoffRequest:
    """One proposed state-only re-arm from a fresh invocation."""

    invocation: str
    unit: str
    checkpoint: int
    parent: str
    state_only: bool
    token: str


def _allow(code=OK, detail=''):
    return (True, code, str(detail)[:MAX_DIAGNOSTIC])


def _reject(code, detail=''):
    return (False, code, str(detail)[:MAX_DIAGNOSTIC])


def _valid_id(value):
    """True only for a bare, non-blank, unpadded string identity."""
    return (isinstance(value, str) and value != ''
            and value.strip() == value)


def _exact_bool(value):
    """True only for an exact bool; never int, str or None."""
    return type(value) is bool


def _exact_count(value):
    """True only for an exact nonnegative int counter."""
    return type(value) is int and value >= 0


def _valid_container(value):
    """True only for a tuple or list history/pending container."""
    return isinstance(value, (tuple, list))


def observe(previous, finished, unit, parent, **facts):
    """Build an observation from the E13 boundary completion verdict.

    ``previous`` and ``finished`` are state texts; ``hold_verified``
    is True only when boundary.verify_completion allows the
    registered -> finished transition for ``unit`` at ``parent``.
    ``hold_verified`` and ``checkpoint`` are derived, never supplied:
    the checkpoint comes from the verified finished state, and a
    conflicting fact for either raises TypeError. Remaining keyword
    facts default to the rejecting values so an unauthenticated
    observation never grants a handoff.
    """
    verdict = boundary.verify_completion(previous, finished, unit, parent)
    known = {f.name for f in Observation.__dataclass_fields__.values()}
    unknown = set(facts) - known
    if unknown:
        raise TypeError('unknown observation facts: ' + ','.join(sorted(unknown)))
    if 'hold_verified' in facts:
        raise TypeError('hold_verified is derived, not a fact')
    if 'checkpoint' in facts and (
            not verdict[0] or facts['checkpoint'] != _state_checkpoint(finished)):
        raise TypeError('conflicting checkpoint fact')
    base = dict(unit=unit, hold_verified=bool(verdict[0]), parent=parent,
                local_tip='', remote_tip='', tests_ok=False,
                settled_idle=False, checkpoint=0)
    if verdict[0]:
        base['checkpoint'] = _state_checkpoint(finished)
    base.update(facts)
    return Observation(**base)


def _state_checkpoint(finished):
    """The Checkpoint integer of a verified finished state text."""
    return boundary.fields(finished)['_checkpoint']


def decide(observation, request):
    """Decide one handoff re-arm; pure and replayable.

    Grants exactly one state-only re-arm to a fresh invocation only
    when the prior unit holds a verified HOLD, publication matches the
    exact remote and parent, tests completed, the session is settled
    idle with no pending tool, form, permission or writer, and the
    request names the exact roadmap successor of the prior unit at
    checkpoint+1 with a fresh, well-formed token. Malformed, blank,
    padded or non-string identities (including history entries) are
    rejected with INVALID_IDENTITY without raising.

    E17: authorization flags must be exact bools, counters exact
    nonnegative ints, history/pending valid containers and
    identifiers/hashes strings; malformed input (including None
    history) is rejected with MALFORMED_FACT, never raised here.
    """
    obs, req = observation, request
    for flag in (obs.hold_verified, obs.tests_ok, obs.settled_idle,
                 obs.terminal, req.state_only):
        if not _exact_bool(flag):
            return _reject(MALFORMED_FACT, 'flag')
    for count in (obs.checkpoint, req.checkpoint):
        if not _exact_count(count):
            return _reject(MALFORMED_FACT, 'counter')
    for history in (obs.observed_invocations, obs.used_tokens, obs.pending):
        if not _valid_container(history):
            return _reject(MALFORMED_FACT, 'container')
    for value in (obs.package, obs.branch, obs.parent, obs.local_tip,
                  obs.remote_tip):
        if not isinstance(value, str):
            return _reject(MALFORMED_FACT, 'string')
    if not all(isinstance(entry, str) for entry in obs.pending):
        return _reject(MALFORMED_FACT, 'pending')
    if not all(_valid_id(v) for v in (obs.unit, req.unit,
                                      req.invocation, req.token)):
        return _reject(INVALID_IDENTITY, 'identity')
    if (not all(_valid_id(v) for v in obs.observed_invocations)
            or not all(_valid_id(v) for v in obs.used_tokens)):
        return _reject(INVALID_IDENTITY, 'history')
    if not obs.hold_verified:
        return _reject(UNVERIFIED_HOLD, obs.unit)
    if obs.unit in TERMINAL_UNITS or obs.terminal:
        return _reject(TERMINAL_REARM, obs.unit)
    if obs.package != PACKAGE or obs.branch != BRANCH:
        return _reject(FOREIGN_EVIDENCE, obs.package + '/' + obs.branch)
    if not (_SHA40_RE.match(obs.parent or '')
            and _SHA40_RE.match(obs.local_tip or '')
            and _SHA40_RE.match(obs.remote_tip or '')
            and obs.local_tip == obs.remote_tip):
        return _reject(PUBLICATION_MISMATCH,
                       'local=%s remote=%s' % (obs.local_tip, obs.remote_tip))
    if not obs.tests_ok:
        return _reject(TESTS_INCOMPLETE, obs.unit)
    if not obs.settled_idle or obs.pending:
        return _reject(NOT_SETTLED, ','.join(obs.pending) or 'idle')
    if req.invocation in obs.observed_invocations:
        return _reject(SESSION_REUSE, req.invocation)
    if req.token in obs.used_tokens:
        return _reject(REPLAY, req.token)
    if req.parent != obs.parent:
        return _reject(STALE_EVIDENCE, req.parent)
    if req.unit != SUCCESSORS.get(obs.unit):
        return _reject(WRONG_UNIT, req.unit)
    if req.checkpoint != obs.checkpoint + 1:
        return _reject(WRONG_COUNTER, str(req.checkpoint))
    if not req.state_only:
        return _reject(DIRECT_CONTINUATION, req.unit)
    return _allow()


def decide_chain(units, invocations):
    """Replay the E10-E12 three-units-in-one-session regression.

    ``units`` are the units executed in order and ``invocations`` the
    invocation ids that executed them. The handoff before unit j is
    decided after unit j-1 finished, against the invocations observed
    so far. A session that reuses one invocation across units is
    rejected from the first handoff onward; distinct invocations are
    each allowed exactly once. Returns (unit, allowed, code) tuples.
    """
    if len(units) != len(invocations) or len(units) < 2:
        raise ValueError('chain needs matching units/invocations')
    verdicts = []
    for j in range(1, len(units)):
        history = tuple(invocations[:j])
        obs = Observation(
            unit=units[j - 1], hold_verified=True, parent='a' * 40,
            local_tip='b' * 40, remote_tip='b' * 40, tests_ok=True,
            settled_idle=True, observed_invocations=history,
            used_tokens=tuple('T%d' % k for k in range(j)),
            checkpoint=j - 1)
        req = HandoffRequest(invocation=invocations[j], unit=units[j],
                             checkpoint=j, parent='a' * 40,
                             state_only=True, token='T%d' % j)
        allowed, code, _ = decide(obs, req)
        verdicts.append((units[j], allowed, code))
    return verdicts
