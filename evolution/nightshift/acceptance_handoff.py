"""E16 offline acceptance matrix over the E14/E15 handoff decision.

Every acceptance case is (name, observation, request, expected allowed,
expected code) built only from the public handoff interfaces
(Observation, HandoffRequest, decide, decide_chain) with expected values
derived here, independent of the module under test. No Git, no shell,
no network. ``decide`` is pure, so inputs are never mutated; the matrix
re-runs identically.

UNTESTED (documented limits): live Git objects and real remote
publication, real host sessions and invocation identity, the live
model, scheduler or writer supervisors, and any adoption or release.
"""

from __future__ import annotations

import handoff as h

UNITS = ('E10', 'E11', 'E12', 'E13', 'E14', 'E15', 'E16')
ALLOWED_PAIRS = frozenset({('E10', 'E11'), ('E11', 'E12'),
                           ('E13', 'E14'), ('E15', 'E16')})
PARENT = 'a' * 40
TIP = 'b' * 40

# Expected decide_chain verdicts for the A B A session-reuse regression:
# invocation 'A' runs E10 then E11 (fresh handoff), then reappears for
# the E11 -> E10 handoff and must be rejected as session reuse.
EXPECTED_ABA = [('E11', True, h.OK), ('E10', False, h.SESSION_REUSE)]


def base_observation(unit='E13', **over):
    """Clean authenticated observation; only named aspects may vary."""
    facts = dict(unit=unit, hold_verified=True, parent=PARENT,
                 local_tip=TIP, remote_tip=TIP, tests_ok=True,
                 settled_idle=True, observed_invocations=('prev',),
                 used_tokens=('first',), checkpoint=13)
    facts.update(over)
    return h.Observation(**facts)


def base_request(**over):
    """Clean re-arm request; only named aspects may vary."""
    fields = dict(invocation='fresh', unit='E14', checkpoint=14,
                  parent=PARENT, state_only=True, token='next')
    fields.update(over)
    return h.HandoffRequest(**fields)


def expected_code(a, b):
    """Independent expectation: terminal source, roadmap pair, else wrong."""
    if a in h.TERMINAL_UNITS:
        return h.TERMINAL_REARM
    if (a, b) in ALLOWED_PAIRS:
        return h.OK
    return h.WRONG_UNIT


def ordered_pairs():
    """All 21 ordered pairs of E10-E16 with derived expectations."""
    for i, a in enumerate(UNITS):
        for b in UNITS[i + 1:]:
            code = expected_code(a, b)
            yield ('pair-%s-%s' % (a, b),
                   base_observation(a, checkpoint=i),
                   base_request(unit=b, checkpoint=i + 1),
                   code == h.OK, code)


def backward_pairs():
    """All 21 reverse-ordered pairs; none may be granted."""
    for i, a in enumerate(UNITS):
        for b in UNITS[:i]:
            code = expected_code(a, b)
            yield ('backward-%s-%s' % (a, b),
                   base_observation(a, checkpoint=i),
                   base_request(unit=b, checkpoint=i + 1),
                   code == h.OK, code)


def original_failures():
    """The four E15 original failures plus the frozen positive control."""
    yield ('control', base_observation(), base_request(), True, h.OK)
    yield ('original-skip', base_observation(), base_request(unit='E99'),
           False, h.WRONG_UNIT)
    yield ('original-unit', base_observation(), base_request(unit=''),
           False, h.INVALID_IDENTITY)
    yield ('original-invocation', base_observation(),
           base_request(invocation=''), False, h.INVALID_IDENTITY)
    yield ('original-token', base_observation(), base_request(token=''),
           False, h.INVALID_IDENTITY)


def targeted_cases():
    """Unknown/backward units, terminals, malformed identities, staleness."""
    yield ('unknown-obs', base_observation('E99'), base_request(),
           False, h.WRONG_UNIT)
    yield ('terminal-e12', base_observation('E12', checkpoint=12),
           base_request(unit='E13', checkpoint=13), False, h.TERMINAL_REARM)
    yield ('terminal-e14', base_observation('E14', checkpoint=14),
           base_request(unit='E15', checkpoint=15), False, h.TERMINAL_REARM)
    yield ('terminal-e16', base_observation('E16', checkpoint=16),
           base_request(unit='E10', checkpoint=17), False, h.TERMINAL_REARM)
    yield ('terminal-flag', base_observation('E10', checkpoint=10, terminal=True),
           base_request(unit='E11', checkpoint=11), False, h.TERMINAL_REARM)
    yield ('blank-unit', base_observation(), base_request(unit=' '),
           False, h.INVALID_IDENTITY)
    yield ('padded-unit', base_observation(), base_request(unit=' E14 '),
           False, h.INVALID_IDENTITY)
    yield ('padded-invocation', base_observation(),
           base_request(invocation='fresh '), False, h.INVALID_IDENTITY)
    yield ('padded-token', base_observation(), base_request(token=' next'),
           False, h.INVALID_IDENTITY)
    yield ('none-token', base_observation(), base_request(token=None),
           False, h.INVALID_IDENTITY)
    yield ('int-invocation', base_observation(),
           base_request(invocation=42), False, h.INVALID_IDENTITY)
    yield ('list-unit', base_observation(), base_request(unit=['E14']),
           False, h.INVALID_IDENTITY)
    yield ('padded-history-token', base_observation(used_tokens=(' first',)),
           base_request(), False, h.INVALID_IDENTITY)
    yield ('padded-history-invocation',
           base_observation(observed_invocations=('prev', ' ')),
           base_request(), False, h.INVALID_IDENTITY)
    yield ('stale-parent', base_observation(),
           base_request(parent='c' * 40), False, h.STALE_EVIDENCE)
    yield ('replay-token', base_observation(), base_request(token='first'),
           False, h.REPLAY)
    yield ('wrong-counter', base_observation(), base_request(checkpoint=99),
           False, h.WRONG_COUNTER)
    yield ('direct-continuation', base_observation(),
           base_request(state_only=False), False, h.DIRECT_CONTINUATION)


def all_cases():
    for group in (ordered_pairs(), backward_pairs(), original_failures(),
                  targeted_cases()):
        for case in group:
            yield case


def run_matrix():
    """Decide every matrix case; returns (name, matches, code, detail)."""
    results = []
    for name, obs, req, expected_allowed, expected_code in all_cases():
        allowed, code, detail = h.decide(obs, req)
        results.append((name, allowed is expected_allowed and code == expected_code,
                        code, detail))
    return results


def session_reuse_aba():
    """Replay the A B A session-reuse regression through decide_chain."""
    return h.decide_chain(['E10', 'E11', 'E10'], ['A', 'B', 'A'])
