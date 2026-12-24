"""E13 standalone one-registration-per-invocation boundary verifier.

Compares the unsafe legacy behavior — a finish that directly arms the
successor unit — against the correct finished HOLD state. For one unit
invocation it validates the exact current unit, the registration
parent, exactly one checkpoint advance, a completed attempt and the
absence of an executable successor. Skipped units, duplicate
registrations, malformed fields, pending/dirty results and direct
re-arm are rejected with bounded codes.

Standard library only. No Git, no shell, no network; inputs are never
mutated and every verdict is a pure, replayable function of the state
texts. Diagnostics stay within MAX_DIAGNOSTIC characters.

E18 binds completion to the registered identity: the completed
Attempt must be exactly the canonical registered identity — the
V3-ROAD-005 roadmap, the exact unit and a canonical positive attempt
ordinal — registered at the same parent. Changed ordinals, malformed
identities, foreign roadmaps, duplicates and substitutions are
rejected; registration and completion are both verified.
"""

from __future__ import annotations

import re

MAX_DIAGNOSTIC = 160

# Fixed diagnostic codes.
OK = 'ok'
MISSING_FIELD = 'missing-field'
AMBIGUOUS_FIELD = 'ambiguous-field'
MALFORMED_FIELD = 'malformed-field'
WRONG_UNIT = 'wrong-unit'
SKIPPED_UNIT = 'skipped-unit'
DUPLICATE_REGISTRATION = 'duplicate-registration'
MISSING_REGISTRATION = 'missing-registration'
INVALID_PARENT = 'invalid-parent'
PENDING_RESULT = 'pending-result'
DIRECT_REARM = 'direct-rearm'
EXECUTABLE_SUCCESSOR = 'executable-successor'
CHECKPOINT_JUMP = 'checkpoint-jump'
# E18: the completion identity must be the exact registered identity.
IDENTITY_MISMATCH = 'identity-mismatch'

# E18: this boundary serves the V3-ROAD-005 roadmap only; a foreign
# roadmap in an attempt identity is rejected, not silently accepted.
REQUIRED_ROADMAP = '005'

_EXECUTABLE_RE = re.compile(r'\AExecute\s+\S+.*only\.\Z')
_SHA40_RE = re.compile(r'\A[0-9a-f]{40}\Z')
# E18: canonical identity — exact roadmap, exact unit and a canonical
# positive attempt ordinal (no leading zero, no sign, never zero).
_CANONICAL_ID_RE = re.compile(
    r'\AV3-ROAD-([0-9]+)-([A-Za-z0-9]+)-ATTEMPT-([1-9][0-9]*)\Z')
_REGISTERED_RE = re.compile(
    r'\A(V3-ROAD-\d+-[A-Za-z0-9]+-ATTEMPT-\d+) registered at '
    r'([0-9a-f]{40})\Z')
_COMPLETED_RE = re.compile(
    r'\A(V3-ROAD-\d+-[A-Za-z0-9]+-ATTEMPT-\d+) registered at '
    r'([0-9a-f]{40}) completed\Z')

REQUIRED_FIELDS = ('Package ID', 'Execution', 'Checkpoint', 'Microtask',
                   'Attempt', 'Next action')


class BoundaryError(ValueError):
    """Rejection with a bounded message; never exceeds MAX_DIAGNOSTIC."""

    def __init__(self, code, detail=''):
        self.code = code
        text = code if not detail else code + ': ' + str(detail)
        super().__init__(text[:MAX_DIAGNOSTIC])


def _allow(code, detail=''):
    return (True, code, str(detail)[:MAX_DIAGNOSTIC])


def _reject(code, detail=''):
    return (False, code, str(detail)[:MAX_DIAGNOSTIC])


def fields(text):
    """Parse the required control fields of one state text.

    Each required field must appear exactly once with a non-empty
    value; anything else raises BoundaryError with a bounded code.
    """
    out = {}
    for name in REQUIRED_FIELDS:
        values = re.findall(
            r'(?m)^[ \t]*' + re.escape(name) + r':[ \t]*([^\n]*)$', text)
        if len(values) > 1:
            raise BoundaryError(AMBIGUOUS_FIELD, name)
        if not values or not values[0].strip():
            raise BoundaryError(MISSING_FIELD, name)
        out[name] = values[0].strip()
    try:
        out['_checkpoint'] = int(out['Checkpoint'])
        if str(out['_checkpoint']) != out['Checkpoint']:
            raise ValueError
    except ValueError:
        raise BoundaryError(MALFORMED_FIELD, 'Checkpoint') from None
    return out


def _unit_of(fields_map, unit):
    """Reject when the Microtask does not name exactly this unit."""
    if fields_map['Microtask'].split(' ', 1)[0] != unit:
        return _reject(WRONG_UNIT, fields_map['Microtask'][:40])
    return None


def _identity_check(identity, unit):
    """E18: canonical identity must name this roadmap and exactly unit.

    A non-canonical identity (missing, signed, zero or leading-zero
    ordinal, stray content) is a malformed Attempt; a foreign roadmap
    or foreign unit is WRONG_UNIT. Returns None when canonical.
    """
    match = _CANONICAL_ID_RE.match(identity)
    if match is None:
        return _reject(MALFORMED_FIELD, 'Attempt identity')
    if match.group(1) != REQUIRED_ROADMAP or match.group(2) != unit:
        return _reject(WRONG_UNIT, identity[:40])
    return None


def _registration(fields_map, unit, parent):
    """Parse the single registration entry; None on failure reasons."""
    raw = fields_map['Attempt']
    if raw == 'NONE':
        return None, _reject(MISSING_REGISTRATION)
    entries = [piece.strip() for piece in raw.split(';')]
    if len(entries) != 1:
        return None, _reject(DUPLICATE_REGISTRATION, raw[:40])
    match = _REGISTERED_RE.match(entries[0])
    if match is None:
        return None, _reject(MALFORMED_FIELD, 'Attempt')
    identity, found = match.group(1), match.group(2)
    bad = _identity_check(identity, unit)
    if bad:
        return None, bad
    if found != parent:
        return None, _reject(INVALID_PARENT, found[:40])
    return identity, None


def verify_registration(previous, updated, unit, parent):
    """Validate one pre-invocation -> registered transition.

    ``previous`` must carry Attempt NONE, ARMED_AUTONOMOUS and the
    exact unit Microtask; ``updated`` must append exactly one
    registration for ``unit`` at ``parent`` (a 40-hex SHA) while
    keeping the checkpoint, execution mode and next action unchanged.
    """
    if not _SHA40_RE.match(parent or ''):
        return _reject(INVALID_PARENT, str(parent)[:40])
    try:
        before = fields(previous)
        after = fields(updated)
    except BoundaryError as exc:
        return _reject(exc.code, exc)
    bad = _unit_of(before, unit)
    if bad:
        return bad
    if before['Attempt'] != 'NONE':
        return _reject(DUPLICATE_REGISTRATION, before['Attempt'][:40])
    if before['Execution'] != 'ARMED_AUTONOMOUS':
        return _reject(DIRECT_REARM, before['Execution'][:40])
    if not _EXECUTABLE_RE.match(before['Next action']):
        return _reject(MALFORMED_FIELD, 'Next action')
    bad = _unit_of(after, unit)
    if bad:
        return bad
    _, reason = _registration(after, unit, parent)
    if reason:
        return reason
    if after['Execution'] != 'ARMED_AUTONOMOUS':
        return _reject(DIRECT_REARM, after['Execution'][:40])
    if after['Checkpoint'] != before['Checkpoint']:
        return _reject(CHECKPOINT_JUMP, 'registration')
    if after['Next action'] != before['Next action']:
        return _reject(MALFORMED_FIELD, 'Next action')
    return _allow(OK)


def verify_completion(previous, finished, unit, parent):
    """Validate one registered -> finished transition.

    ``finished`` must hold for ``unit``: Execution HOLD, exactly one
    checkpoint advance, the completed attempt is exactly the
    canonical registered identity for ``unit`` at ``parent`` (E18)
    and no executable successor or re-arming. The unsafe legacy
    behavior of arming the successor unit directly is rejected.
    """
    try:
        before = fields(previous)
        after = fields(finished)
    except BoundaryError as exc:
        return _reject(exc.code, exc)
    bad = _unit_of(before, unit)
    if bad:
        return bad
    identity, reason = _registration(before, unit, parent)
    if reason:
        return reason
    if before['Execution'] != 'ARMED_AUTONOMOUS':
        return _reject(DIRECT_REARM, before['Execution'][:40])
    bad = _unit_of(after, unit)
    if bad:
        return bad
    if after['Execution'] != 'HOLD':
        return _reject(PENDING_RESULT, after['Execution'][:40])
    step = after['_checkpoint'] - before['_checkpoint']
    if step == 0:
        return _reject(PENDING_RESULT, 'checkpoint not advanced')
    if step != 1:
        return _reject(SKIPPED_UNIT, 'step %d' % step)
    raw = after['Attempt']
    entries = [piece.strip() for piece in raw.split(';')]
    if len(entries) != 1:
        return _reject(DUPLICATE_REGISTRATION, raw[:40])
    match = _COMPLETED_RE.match(entries[0])
    if match is None:
        return _reject(PENDING_RESULT, 'attempt not completed')
    completed = match.group(1)
    bad = _identity_check(completed, unit)
    if bad:
        return bad
    if completed != identity:
        return _reject(IDENTITY_MISMATCH, completed[:40])
    if match.group(2) != parent:
        return _reject(INVALID_PARENT, match.group(2)[:40])
    if _EXECUTABLE_RE.match(after['Next action']):
        return _reject(EXECUTABLE_SUCCESSOR, after['Next action'][:40])
    if after['Next action'] == before['Next action']:
        return _reject(PENDING_RESULT, 'next action unchanged')
    return _allow(OK)


def legacy_successor_state(finished, successor_unit, successor_title):
    """Build the unsafe legacy text that directly arms the successor.

    ``finished`` is the correct finished-HOLD text. The legacy
    behavior rewrites its CURRENT block to arm ``successor_unit``
    directly: ARMED_AUTONOMOUS, a fresh NONE attempt and an
    executable next action. The returned text must be rejected by
    verify_registration and verify_completion; callers compare it
    with the accepted finished-HOLD verdict.
    """
    head = finished.split('Microtask: ')[0]
    legacy = (head
              + 'Microtask: ' + successor_title + '\n'
              + 'Attempt: NONE\n'
              + 'Next action: Execute ' + successor_unit + ' only.')
    return legacy.replace('Execution: HOLD', 'Execution: ARMED_AUTONOMOUS')
