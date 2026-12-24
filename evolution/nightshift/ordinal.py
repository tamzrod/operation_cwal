"""E06 standalone ordinal and registration-boundary validator.

Candidate for V3-P004 / V3-ROAD-005. Resolves the CP239 A4 ambiguity at
runtime/v3/publication.py plan() lines 155-175: a state-only commit whose
Attempt ledger is unchanged is a legitimate follow-up, while a new,
duplicate or historically mutated Attempt entry is a registration that
must be exact (ID and parent) or rejected.

Integration point (recorded only; this unit changes no release or shared
hook): inside plan(), after the ``state == prior`` branch and before the
``unexpected registration`` require at lines 155-162 — call
``classify(previous, updated, expected_id, expected_parent)`` and reject
whenever ``verdict.allowed`` is False, using ``verdict.code`` as the
bounded diagnostic. The state-only follow-up lineage check at lines
168-175 stays authoritative for Git ancestry.

Standard library only. No shell, no Git, no network; inputs are never
mutated and every verdict is replayable offline. Diagnostics are bounded
to MAX_DIAGNOSTIC characters and drawn from a fixed code set.
"""

from __future__ import annotations

import re
from collections import namedtuple

MAX_DIAGNOSTIC = 160

CURRENT_HEADER = '## CURRENT\n'
SECTION_BREAK = '\n## '
ATTEMPT_FIELD = 'Attempt'

# E10: every Attempt field piece must parse in full. The captures stay
# loose so that malformed ordinals, identities and parents yield distinct
# bounded codes, but \A...\Z forbids partial matches, trailing junk and
# unparsed content; the parent token is then checked as a complete
# lowercase 40-hex SHA.
_ENTRY_RE = re.compile(
    r'\A(V3-ROAD-([0-9]*)-([A-Za-z0-9]*)-ATTEMPT-([^\s,;]+)'
    r'(?:[ \t]+registered[ \t]+at[ \t]+([^\s,;]*))?)\Z')
_DANGLING_RE = re.compile(r'ATTEMPT-(?![^\s,;])')
_HEX40_RE = re.compile(r'\A[0-9a-f]{40}\Z')

# Fixed diagnostic codes.
LEDGER_UNCHANGED = 'ledger-unchanged'
REGISTERED = 'registered'
MISSING_CURRENT = 'missing-current'
AMBIGUOUS_CURRENT = 'ambiguous-current'
MISSING_FIELD = 'missing-field'
AMBIGUOUS_FIELD = 'ambiguous-field'
MISSING_ORDINAL = 'missing-ordinal'
ZERO_ORDINAL = 'zero-ordinal'
NEGATIVE_ORDINAL = 'negative-ordinal'
NONNUMERIC_ORDINAL = 'nonnumeric-ordinal'
LEADING_ZERO_ORDINAL = 'leading-zero-ordinal'
INVALID_IDENTITY = 'invalid-identity'
MALFORMED_ENTRY = 'malformed-entry'
INVALID_PARENT = 'invalid-parent'
DUPLICATE_ATTEMPT = 'duplicate-attempt'
LEDGER_MUTATED = 'ledger-mutated'
UNEXPECTED_IDENTITY = 'unexpected-identity'
WRONG_PARENT = 'wrong-parent'

Verdict = namedtuple('Verdict', 'allowed code detail')


class OrdinalError(ValueError):
    """Rejection with a bounded message; never exceeds MAX_DIAGNOSTIC."""

    def __init__(self, code, detail=''):
        self.code = code
        text = code if not detail else code + ': ' + str(detail)
        super().__init__(text[:MAX_DIAGNOSTIC])


def _allow(code, detail=''):
    return Verdict(True, code, detail[:MAX_DIAGNOSTIC])


def _reject(code, detail=''):
    return Verdict(False, code, detail[:MAX_DIAGNOSTIC])


def current_section(text):
    """Return the single CURRENT section, or raise a bounded OrdinalError."""
    if CURRENT_HEADER not in text:
        raise OrdinalError(MISSING_CURRENT)
    parts = text.split(CURRENT_HEADER)[1:]
    if len(parts) > 1:
        raise OrdinalError(AMBIGUOUS_CURRENT, len(parts))
    return parts[0].split(SECTION_BREAK)[0]


def field(section, name):
    """Return the single non-empty ``name:`` field value of a section."""
    values = re.findall(
        r'(?m)^[ \t]*' + re.escape(name) + r':[ \t]*([^\n]*)$', section)
    if len(values) > 1:
        raise OrdinalError(AMBIGUOUS_FIELD, name)
    if not values or not values[0].strip():
        raise OrdinalError(MISSING_FIELD, name)
    return values[0].strip()


Entry = namedtuple('Entry', 'identity ordinal parent')


def _ordinal_code(raw):
    """Classify a raw ordinal token; None means canonical."""
    if raw == '':
        return MISSING_ORDINAL
    if raw[0] in '+-':
        return NEGATIVE_ORDINAL
    if not (raw.isascii() and raw.isdigit()):
        return NONNUMERIC_ORDINAL
    if raw == '0':
        return ZERO_ORDINAL
    if raw[0] == '0':
        return LEADING_ZERO_ORDINAL
    return None


def entries(field):
    """Parse a full Attempt field value into ledger entries, in order.

    E10: the entire field must parse. ``NONE`` or an empty value means no
    entries; otherwise every ``;``-separated piece must be one complete
    entry with exact token boundaries — no partial matches, trailing junk
    or unparsed changed content. Malformed identities, ordinals, parents
    (a ``registered at`` parent must be a complete lowercase 40-hex SHA)
    raise OrdinalError with a bounded code. The parent is kept verbatim
    (empty when the entry carries no registration suffix).
    """
    text = field.strip()
    if not text or text == 'NONE':
        return []
    if _DANGLING_RE.search(text):
        raise OrdinalError(MISSING_ORDINAL)
    out = []
    for piece in text.split(';'):
        piece = piece.strip()
        match = _ENTRY_RE.match(piece)
        if not match:
            raise OrdinalError(MALFORMED_ENTRY, piece[:40])
        scope, unit, raw, parent = (match.group(2), match.group(3),
                                    match.group(4), match.group(5))
        if not (scope.isascii() and scope.isdigit()) or not unit:
            raise OrdinalError(INVALID_IDENTITY, match.group(1)[:40])
        code = _ordinal_code(raw)
        if code:
            raise OrdinalError(code, raw)
        if parent is not None and not _HEX40_RE.match(parent):
            raise OrdinalError(INVALID_PARENT, parent[:40])
        identity = 'V3-ROAD-%s-%s-ATTEMPT-%s' % (scope, unit, raw)
        out.append(Entry(identity, raw, parent or ''))
    return out


def attempt_section(text):
    """CURRENT section plus its single Attempt field value."""
    section = current_section(text)
    return section, field(section, ATTEMPT_FIELD)


def classify(previous, updated, expected_id=None, expected_parent=None):
    """Classify a prior -> updated state transition of the Attempt ledger.

    Structural problems (missing/ambiguous CURRENT or Attempt field,
    malformed entries, invalid parents, duplicates) raise OrdinalError
    with a bounded code. Ledger-level outcomes return a Verdict:

    * unchanged ledger -> ``ledger-unchanged`` (legitimate state-only
      follow-up; control fields may differ freely),
    * exactly one appended entry matching ``expected_id``/
      ``expected_parent`` (when supplied) -> ``registered``,
    * any deletion, reorder, rewrite or extra append -> ``ledger-mutated``,
    * appended entry with wrong identity or parent -> dedicated reject.

    ``previous`` and ``updated`` are full state texts; inputs are never
    mutated and the verdict is a pure function of the two texts.
    """
    _, prev_field = attempt_section(previous)
    _, upd_field = attempt_section(updated)
    prev_entries = entries(prev_field)
    upd_entries = entries(upd_field)
    seen = set()
    for entry in upd_entries:
        if entry.identity in seen:
            return _reject(DUPLICATE_ATTEMPT, entry.identity)
        seen.add(entry.identity)
    if prev_entries == upd_entries:
        return _allow(LEDGER_UNCHANGED)
    if (len(upd_entries) == len(prev_entries) + 1
            and upd_entries[:-1] == prev_entries):
        added = upd_entries[-1]
        if expected_id is not None and added.identity != expected_id:
            return _reject(UNEXPECTED_IDENTITY, added.identity)
        if expected_parent is not None and added.parent != expected_parent:
            return _reject(WRONG_PARENT, added.parent or '(none)')
        return _allow(REGISTERED, added.identity)
    return _reject(LEDGER_MUTATED)
