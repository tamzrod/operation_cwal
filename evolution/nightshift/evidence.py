"""Offline bounded evidence reader for large saved diff/grep outputs.

E03 candidate, built around baseline.lookup. The saved source is scanned
as raw bytes in fixed chunks — never loaded whole and never bounded by
line count — so a single >60KiB line cannot blow the response budget.
The full source is preserved via SHA-256 over every byte and every
match is reported at its exact byte offset. The serialized response,
escapes, metadata and trailing newline included, is hard-bounded to
MAX_RESPONSE_BYTES.

Standard library only. No shell, no Git, no network; inputs are never
mutated and every verdict is replayable offline.
"""

from __future__ import annotations

import hashlib
import json
import re

from baseline import lookup as _baseline

MAX_RESPONSE_BYTES = 1024
DEFAULT_CHUNK = _baseline.DEFAULT_CHUNK
DEFAULT_RADIUS = _baseline.DEFAULT_RADIUS

_SHA_RE = re.compile(r'\A[0-9a-f]{64}\Z')


class EvidenceError(ValueError):
    """Bounded, fixed-message failure. Messages are never fixture-derived."""


def _wire(result):
    return json.dumps(result, ensure_ascii=True, separators=(',', ':')).encode('ascii') + b'\n'


def source_digest(path, chunk_size=DEFAULT_CHUNK):
    """SHA-256 of the entire saved source, streamed in fixed chunks.

    Preserves the full-source fingerprint even when only a bounded
    excerpt is ever returned. Record it when the output is saved; verify
    it later to detect staleness. Raises EvidenceError('unreadable
    fixture') on OSError; the digest covers every byte, not a line prefix.
    """
    if chunk_size < 1:
        raise EvidenceError('invalid chunk size')
    digest = hashlib.sha256()
    try:
        with open(path, 'rb') as fh:
            while True:
                chunk = fh.read(chunk_size)
                if not chunk:
                    break
                digest.update(chunk)
    except OSError:
        raise EvidenceError('unreadable fixture')
    return digest.hexdigest()


def fetch_evidence(path, evidence_id, expected_sha256=None,
                   chunk_size=DEFAULT_CHUNK, radius=DEFAULT_RADIUS):
    """Return the bounded evidence dict for one exact ID in a saved source.

    Scanning delegates to baseline.lookup, which matches only whole IDs
    at exact byte boundaries, so near-colliding IDs (E03-1 inside
    E03-10) cannot prefix-match and duplicates are refused as ambiguous.
    The result is then guarded by the full-source digest:

    - missing/prefix-only IDs, duplicates, malformed UTF-8 and unreadable
      fixtures fail with fixed-message EvidenceError;
    - expected_sha256, when given, is compared against the SHA-256 of
      the entire source; a mismatch means the saved output changed after
      the digest was recorded and fails with 'stale digest';
    - the returned dict serializes (escapes, metadata and newline
      included) to at most MAX_RESPONSE_BYTES bytes. E11: when the bound
      is exceeded, a smaller excerpt is recomputed from the same
      verified source — the lookup is re-run at the halved radius and
      the digest is re-verified on every recomputation — until it fits;
      only an exhausted radius fails with 'result bound exceeded'.
    """
    if expected_sha256 is not None and not (
            isinstance(expected_sha256, str) and _SHA_RE.match(expected_sha256)):
        raise EvidenceError('invalid expected digest')
    limit = radius
    while True:
        try:
            hit = _baseline.lookup(path, evidence_id,
                                   chunk_size=chunk_size, radius=limit)
        except _baseline.LedgerLookupError as exc:
            raise EvidenceError(str(exc)) from None
        if expected_sha256 is not None and expected_sha256 != hit['source_sha256']:
            raise EvidenceError('stale digest')
        result = {
            'evidence_id': evidence_id,
            'offset': hit['offset'],
            'source_sha256': hit['source_sha256'],
            'excerpt': hit['excerpt'],
        }
        # Account for the size field itself, including digit changes.
        result['encoded_bytes'] = 0
        while (size := len(_wire(result))) != result['encoded_bytes']:
            result['encoded_bytes'] = size
        if size <= MAX_RESPONSE_BYTES:
            return result
        if not limit:
            raise EvidenceError('result bound exceeded')
        # Recompute a smaller excerpt from the same verified source.
        limit //= 2
