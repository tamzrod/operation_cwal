"""Offline bounded lookup of a literal attempt ID in a local ledger file.

Evidence only; never a replacement for CURRENT. Standard library only.
No subprocess, no Git, no network. The file is streamed in fixed chunks so
a single oversized line never occupies more than one chunk beyond the scan
buffer, and the encoded result is hard-bounded to MAX_RESULT_BYTES.
"""
import codecs
import hashlib
import json
import re
import sys

MAX_RESULT_BYTES = 1024
DEFAULT_CHUNK = 65536
DEFAULT_RADIUS = 80  # characters of context around the match

_ID_RE = re.compile(r'[A-Za-z0-9][A-Za-z0-9_.-]{0,127}\Z')
_ID_BYTES = frozenset(
    b'abcdefghijklmnopqrstuvwxyzABCDEFGHIJKLMNOPQRSTUVWXYZ0123456789_.-')


class LedgerLookupError(Exception):
    """Bounded, fixed-message failure. Messages are never fixture-derived."""


def _validate_id(attempt_id):
    if not isinstance(attempt_id, str) or not _ID_RE.match(attempt_id):
        raise LedgerLookupError('invalid attempt id')


def _scan(fh, id_bytes, chunk_size):
    """Stream fh; return (match_offsets, sha256_hex). Raises on bad UTF-8."""
    id_len = len(id_bytes)
    keep = id_len  # a deferred match may start as early as len(buf)-id_len
    digest = hashlib.sha256()
    decoder = codecs.getincrementaldecoder('utf-8')('strict')
    matches = []
    carry = b''
    carry_base = 0
    prev_byte = None  # byte immediately before carry_base; None at file start
    final = False
    while not final:
        chunk = fh.read(chunk_size)
        final = not chunk
        if not final:
            digest.update(chunk)
            try:
                decoder.decode(chunk)
            except UnicodeDecodeError:
                raise LedgerLookupError('malformed utf-8')
        buf = carry + chunk
        base = carry_base
        pos = 0
        while True:
            p = buf.find(id_bytes, pos)
            if p < 0:
                break
            end = p + id_len
            if end < len(buf):
                if p == 0:
                    left_ok = prev_byte is None or prev_byte not in _ID_BYTES
                else:
                    left_ok = buf[p - 1] not in _ID_BYTES
                if left_ok and buf[end] not in _ID_BYTES:
                    matches.append(base + p)
                pos = p + 1
            elif final:
                # Match ends at EOF: right boundary satisfied.
                if p == 0:
                    left_ok = prev_byte is None or prev_byte not in _ID_BYTES
                else:
                    left_ok = buf[p - 1] not in _ID_BYTES
                if left_ok:
                    matches.append(base + p)
                pos = p + 1
            else:
                break  # straddles the chunk edge; rechecked next round
        if final:
            break
        new_keep = min(keep, len(buf))
        carry = buf[len(buf) - new_keep:]
        if new_keep < len(buf):
            prev_byte = buf[len(buf) - new_keep - 1]
        carry_base = base + len(buf) - new_keep
    try:
        decoder.decode(b'', final=True)
    except UnicodeDecodeError:
        raise LedgerLookupError('malformed utf-8')
    return matches, digest.hexdigest()


def _excerpt(path, offset, id_len, radius):
    """Valid-UTF-8 slice around the match, trimmed to character boundaries."""
    span = radius * 4  # bytes; multibyte chars shrink the character count
    start = max(0, offset - span)
    end = offset + id_len + span
    with open(path, 'rb') as fh:
        fh.seek(start)
        data = fh.read(end - start)
    lead = 0
    while lead < len(data) and (data[lead] & 0xC0) == 0x80:
        lead += 1
    trail = len(data)
    while trail > lead:
        try:
            return data[lead:trail].decode('utf-8')
        except UnicodeDecodeError:
            trail -= 1
    return ''


def _wire(result):
    return json.dumps(result, ensure_ascii=True, separators=(',', ':')).encode('ascii') + b'\n'


def lookup(path, attempt_id, chunk_size=DEFAULT_CHUNK, radius=DEFAULT_RADIUS):
    """Return the bounded result dict for one exact attempt-ID match.

    Rejects invalid IDs, missing IDs, ambiguous (duplicate) exact matches and
    malformed UTF-8 with fixed-message LedgerLookupError. Prefix-only
    occurrences (e.g. ID-1 inside ID-10) are not exact matches.
    """
    _validate_id(attempt_id)
    if chunk_size < 1 or radius < 0:
        raise LedgerLookupError('invalid lookup parameters')
    id_bytes = attempt_id.encode('ascii')
    try:
        with open(path, 'rb') as fh:
            matches, source_sha = _scan(fh, id_bytes, chunk_size)
    except OSError:
        raise LedgerLookupError('unreadable fixture')
    if not matches:
        raise LedgerLookupError('missing or prefix-only id')
    if len(matches) > 1:
        raise LedgerLookupError('ambiguous id: %d matches' % len(matches))
    offset = matches[0]
    result = {
        'attempt_id': attempt_id,
        'offset': offset,
        'excerpt': _excerpt(path, offset, len(id_bytes), radius),
        'source_sha256': source_sha,
    }
    while True:
        # Account for the size field itself, including decimal digit changes.
        result['encoded_bytes'] = 0
        while (size := len(_wire(result))) != result['encoded_bytes']:
            result['encoded_bytes'] = size
        if size <= MAX_RESULT_BYTES:
            return result
        if not radius:
            raise LedgerLookupError('result bound exceeded')
        radius //= 2
        result['excerpt'] = _excerpt(path, offset, len(id_bytes), radius)


def main(argv):
    if len(argv) != 3:
        print(json.dumps({'error': 'usage: lookup.py FIXTURE ATTEMPT_ID'}))
        return 2
    try:
        result = lookup(argv[1], argv[2])
    except LedgerLookupError as exc:
        print(json.dumps({'error': str(exc)}))
        return 1
    sys.stdout.buffer.write(_wire(result))
    return 0


if __name__ == '__main__':
    sys.exit(main(sys.argv))
