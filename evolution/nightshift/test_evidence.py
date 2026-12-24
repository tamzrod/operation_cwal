"""Independent regression tests for the E03 bounded evidence reader."""
import ast
import hashlib
import json
import tempfile
import unittest
from pathlib import Path

import evidence


def wire_of(result):
    """Serialize exactly as the reader's wire format does."""
    return json.dumps(result, ensure_ascii=True,
                      separators=(',', ':')).encode('ascii') + b'\n'


def naive_line_limited(path, evidence_id, max_lines=1000):
    """Baseline-style reader bounded only by line count.

    Scans at most max_lines lines and returns the first line containing
    the ID as a serialized response, with no byte bound. This is the
    approach E03 replaces; the regressions below show its two failure
    modes on large saved diff/grep outputs.
    """
    id_bytes = evidence_id.encode('ascii')
    with open(path, 'rb') as fh:
        for _ in range(max_lines):
            line = fh.readline()
            if not line:
                break
            if id_bytes in line:
                return json.dumps(
                    {'line': line.decode('utf-8', 'replace')},
                    ensure_ascii=True).encode('ascii') + b'\n'
    return None


class EvidenceFixture(unittest.TestCase):
    def setUp(self):
        tmp = tempfile.TemporaryDirectory(prefix='e03-evidence-')
        self.addCleanup(tmp.cleanup)
        self.dir = Path(tmp.name)

    def fixture(self, name, data):
        path = self.dir / name
        path.write_bytes(data)
        return path


class BoundedRetrieval(EvidenceFixture):
    def test_exact_match_offset_and_full_source_digest(self):
        body = b'diff --git a/x b/x\n+attempt E03-1 recorded\n context\n'
        path = self.fixture('ledger.txt', body)
        result = evidence.fetch_evidence(path, 'E03-1')
        self.assertEqual(result['offset'], body.index(b'E03-1'))
        self.assertEqual(result['source_sha256'],
                         hashlib.sha256(body).hexdigest())
        wire = wire_of(result)
        self.assertEqual(result['encoded_bytes'], len(wire))
        self.assertLessEqual(len(wire), evidence.MAX_RESPONSE_BYTES)
        # Replayable offline: a second call returns the identical dict.
        self.assertEqual(evidence.fetch_evidence(path, 'E03-1'), result)

    def test_wire_counts_escapes_metadata_and_newline(self):
        # Surrounding text forces escaped quotes, a backslash, a tab and
        # a control character into the excerpt; the bound must cover them
        # all plus the metadata fields and the trailing newline.
        surround = b'val="quoted\\path"\tfield\x01 end '
        body = surround + b'E03-1' + b' tail ' + surround
        path = self.fixture('escaped.txt', body)
        result = evidence.fetch_evidence(path, 'E03-1', radius=64)
        wire = wire_of(result)
        self.assertTrue(wire.endswith(b'\n'))
        self.assertLessEqual(len(wire), evidence.MAX_RESPONSE_BYTES)
        decoded = json.loads(wire)
        self.assertEqual(decoded['evidence_id'], 'E03-1')
        self.assertIn('quoted', decoded['excerpt'])
        self.assertNotIn('\ufffd', decoded['excerpt'])

    def test_source_digest_covers_whole_file_in_fixed_chunks(self):
        body = bytes(range(256)) * 40  # 10240 bytes, several chunks
        path = self.fixture('digest.bin', body)
        self.assertEqual(evidence.source_digest(path),
                         hashlib.sha256(body).hexdigest())
        self.assertEqual(evidence.source_digest(path, chunk_size=7),
                         hashlib.sha256(body).hexdigest())
        with self.assertRaises(evidence.EvidenceError) as ctx:
            evidence.source_digest(path, chunk_size=0)
        self.assertEqual(str(ctx.exception), 'invalid chunk size')
        with self.assertRaises(evidence.EvidenceError) as ctx:
            evidence.source_digest(self.dir / 'absent.bin')
        self.assertEqual(str(ctx.exception), 'unreadable fixture')


class HugeLineRegression(EvidenceFixture):
    def _huge_fixture(self):
        # One single line of >60KiB; the ID straddles the default 64KiB
        # chunk boundary (it occupies bytes 65532..65536).
        data = b'x' * 65531 + b' E03-1' + b' y' * 2048
        self.assertGreater(len(data), 60 * 1024)
        self.assertNotIn(b'\n', data)
        return self.fixture('huge-line.txt', data), data

    def test_bounded_reader_handles_single_line_over_60kib(self):
        path, data = self._huge_fixture()
        for chunk in (1, 7, 64, evidence.DEFAULT_CHUNK):
            with self.subTest(chunk=chunk):
                result = evidence.fetch_evidence(path, 'E03-1',
                                                 chunk_size=chunk)
                self.assertEqual(result['offset'], 65532)
                self.assertEqual(data[result['offset']:result['offset'] + 5],
                                 b'E03-1')
                self.assertEqual(result['source_sha256'],
                                 hashlib.sha256(data).hexdigest())
                self.assertLessEqual(len(wire_of(result)),
                                     evidence.MAX_RESPONSE_BYTES)

    def test_line_limit_alone_fails_on_single_huge_line(self):
        # Regression: a reader bounded only by line count cannot bound the
        # response. The single >60KiB line containing the ID serializes to
        # far more than MAX_RESPONSE_BYTES, while the byte-bounded reader
        # stays inside the bound with an exact offset.
        path, _data = self._huge_fixture()
        naive = naive_line_limited(path, 'E03-1')
        self.assertIsNotNone(naive)
        self.assertGreater(len(naive), evidence.MAX_RESPONSE_BYTES)
        result = evidence.fetch_evidence(path, 'E03-1')
        self.assertLessEqual(len(wire_of(result)),
                             evidence.MAX_RESPONSE_BYTES)

    def test_line_limit_alone_loses_evidence_beyond_line_horizon(self):
        # Regression: bounding by line count also drops evidence beyond
        # the line horizon even though every byte is present.
        lines = [b'line %04d padding' % i for i in range(5000)]
        lines[4000] = b'line 4000 hit E03-1 here'
        data = b'\n'.join(lines) + b'\n'
        path = self.fixture('many-lines.txt', data)
        self.assertIsNone(naive_line_limited(path, 'E03-1', max_lines=1000))
        result = evidence.fetch_evidence(path, 'E03-1')
        self.assertEqual(result['offset'], data.index(b'E03-1'))


class MultibyteEdges(EvidenceFixture):
    def test_excerpt_trims_to_character_boundaries(self):
        # 4-, 3- and 2-byte characters adjacent to the ID; tiny radii cut
        # the byte window through the middle of characters. The excerpt
        # must stay valid UTF-8 at every radius, never replacement text.
        body = (b'A' * 40 + '\U0001f600é€'.encode('utf-8')
                + b'E03-1' + '€é\U0001f600'.encode('utf-8') + b'B' * 40)
        path = self.fixture('multibyte.txt', body)
        reference = evidence.fetch_evidence(path, 'E03-1', radius=2)
        for radius in range(0, 9):
            with self.subTest(radius=radius):
                result = evidence.fetch_evidence(path, 'E03-1', radius=radius)
                self.assertEqual(result['offset'], reference['offset'])
                self.assertNotIn('\ufffd', result['excerpt'])
                self.assertEqual(result['excerpt'].encode('utf-8').decode('utf-8'),
                                 result['excerpt'])
        self.assertEqual(body[reference['offset']:reference['offset'] + 5],
                         b'E03-1')


class ExactBoundaryFit(EvidenceFixture):
    """E11: the response bound holds at the exact serializing sizes."""

    def _fetch(self, name, data, **kwargs):
        path = self.fixture(name, data)
        result = evidence.fetch_evidence(path, 'E03-1', **kwargs)
        wire = wire_of(result)
        self.assertTrue(wire.endswith(b'\n'))
        self.assertEqual(result['encoded_bytes'], len(wire))
        self.assertLessEqual(len(wire), evidence.MAX_RESPONSE_BYTES)
        self.assertEqual(result['source_sha256'],
                         hashlib.sha256(data).hexdigest())
        self.assertIn('E03-1', result['excerpt'])
        self.assertEqual(result['excerpt'].encode('utf-8').decode('utf-8'),
                         result['excerpt'])
        return result

    def test_sizes_around_the_exact_boundary(self):
        # n=866 serializes to exactly 1024 bytes at radius=256; n=867
        # exceeds it by the renamed evidence_id key and must recompute a
        # smaller excerpt from the same verified source instead of
        # failing with 'result bound exceeded'.
        data = lambda n: b'E03-1 ' + b'x' * n  # noqa: E731
        digest = lambda n: hashlib.sha256(data(n)).hexdigest()  # noqa: E731
        exact = self._fetch('boundary-866.txt', data(866), radius=256,
                            expected_sha256=digest(866))
        self.assertEqual(exact['offset'], 0)
        self.assertEqual(exact['encoded_bytes'], 1024)
        shrunk = self._fetch('boundary-867.txt', data(867), radius=256,
                             expected_sha256=digest(867))
        self.assertEqual(shrunk['offset'], 0)
        self.assertLess(shrunk['encoded_bytes'], exact['encoded_bytes'])
        grown = self._fetch('boundary-868.txt', data(868), radius=256,
                            expected_sha256=digest(868))
        self.assertEqual(grown['offset'], 0)
        self.assertLessEqual(grown['encoded_bytes'],
                             evidence.MAX_RESPONSE_BYTES)

    def test_escaped_multibyte_text_fits(self):
        # Multibyte characters expand to \uXXXX escapes; the bound must
        # cover the escaped serialization including the newline, with the
        # excerpt recomputed until it fits and staying valid UTF-8.
        body = ('hit \u20ac\U0001f600 E03-1 ' + '\u00e9' * 900).encode('utf-8')
        result = self._fetch('escaped-multibyte.txt', body, radius=256)
        self.assertEqual(result['offset'], body.index(b'E03-1'))
        self.assertNotIn('\ufffd', result['excerpt'])

    def test_stale_source_rejected_while_shrinking(self):
        # A source that needs recomputation must still fail on a stale
        # digest rather than return a smaller excerpt.
        data = b'E03-1 ' + b'x' * 867
        recorded = hashlib.sha256(data).hexdigest()
        path = self.fixture('stale-boundary.txt', data)
        with open(path, 'ab') as fh:
            fh.write(b'grown\n')
        with self.assertRaises(evidence.EvidenceError) as ctx:
            evidence.fetch_evidence(path, 'E03-1', radius=256,
                                    expected_sha256=recorded)
        self.assertEqual(str(ctx.exception), 'stale digest')


class MalformedInputs(EvidenceFixture):
    def test_malformed_utf8_rejected(self):
        path = self.fixture('malformed.txt', b'ok E03-1 ok \xff\xfe tail')
        with self.assertRaises(evidence.EvidenceError) as ctx:
            evidence.fetch_evidence(path, 'E03-1')
        self.assertEqual(str(ctx.exception), 'malformed utf-8')

    def test_truncated_multibyte_sequence_rejected(self):
        # Drop the final continuation byte of a 3-byte character: the
        # sequence is truncated at EOF and strict decoding must refuse it.
        body = 'hit E03-1 €'.encode('utf-8')[:-1]
        path = self.fixture('truncated.txt', body)
        with self.assertRaises(evidence.EvidenceError) as ctx:
            evidence.fetch_evidence(path, 'E03-1')
        self.assertEqual(str(ctx.exception), 'malformed utf-8')


class DigestGuard(EvidenceFixture):
    def test_stale_digest_rejected_then_refreshed(self):
        body = b'first E03-1 line\n'
        path = self.fixture('ledger.txt', body)
        recorded = evidence.source_digest(path)
        result = evidence.fetch_evidence(path, 'E03-1',
                                         expected_sha256=recorded)
        self.assertEqual(result['source_sha256'], recorded)
        # The saved output changes after the digest was recorded.
        with open(path, 'ab') as fh:
            fh.write(b'appended\n')
        with self.assertRaises(evidence.EvidenceError) as ctx:
            evidence.fetch_evidence(path, 'E03-1', expected_sha256=recorded)
        self.assertEqual(str(ctx.exception), 'stale digest')
        # Without an expectation the fresh digest is reported; the match
        # offset is unchanged because the append sits after it.
        fresh = evidence.fetch_evidence(path, 'E03-1')
        self.assertNotEqual(fresh['source_sha256'], recorded)
        self.assertEqual(fresh['source_sha256'], evidence.source_digest(path))
        self.assertEqual(fresh['offset'], result['offset'])
        # The refreshed digest verifies against the changed source.
        again = evidence.fetch_evidence(path, 'E03-1',
                                        expected_sha256=fresh['source_sha256'])
        self.assertEqual(again['offset'], result['offset'])

    def test_invalid_expected_digest_fixed_message(self):
        path = self.fixture('ledger.txt', b'E03-1\n')
        for bad in ('', 'short', 'A' * 64, 'g' * 64, 12345):
            with self.subTest(bad=bad):
                with self.assertRaises(evidence.EvidenceError) as ctx:
                    evidence.fetch_evidence(path, 'E03-1',
                                            expected_sha256=bad)
                self.assertEqual(str(ctx.exception), 'invalid expected digest')


class IdentityBoundaries(EvidenceFixture):
    def test_duplicate_exact_matches_ambiguous(self):
        path = self.fixture('dupes.txt', b'row one E03-1\nrow two E03-1\n')
        with self.assertRaises(evidence.EvidenceError) as ctx:
            evidence.fetch_evidence(path, 'E03-1')
        self.assertEqual(str(ctx.exception), 'ambiguous id: 2 matches')

    def test_near_colliding_ids_are_not_prefix_matched(self):
        body = b'id E03-1 alone\nid E03-10 alone\nid xE03-1 glued\n'
        path = self.fixture('collide.txt', body)
        one = evidence.fetch_evidence(path, 'E03-1')
        ten = evidence.fetch_evidence(path, 'E03-10')
        self.assertEqual(body[one['offset']:one['offset'] + 5], b'E03-1')
        self.assertEqual(body[ten['offset']:ten['offset'] + 6], b'E03-10')
        self.assertNotEqual(one['offset'], ten['offset'])
        # 'E03' occurs only as a prefix of longer IDs: never an exact match.
        with self.assertRaises(evidence.EvidenceError) as ctx:
            evidence.fetch_evidence(path, 'E03')
        self.assertEqual(str(ctx.exception), 'missing or prefix-only id')

    def test_invalid_id_fixed_message(self):
        path = self.fixture('ledger.txt', b'E03-1\n')
        with self.assertRaises(evidence.EvidenceError) as ctx:
            evidence.fetch_evidence(path, 'bad id!')
        self.assertEqual(str(ctx.exception), 'invalid attempt id')

    def test_unreadable_fixture_fixed_message(self):
        with self.assertRaises(evidence.EvidenceError) as ctx:
            evidence.fetch_evidence(self.dir / 'absent.txt', 'E03-1')
        self.assertEqual(str(ctx.exception), 'unreadable fixture')


class NoShellExecution(unittest.TestCase):
    FORBIDDEN_IMPORT_ROOTS = frozenset({
        'subprocess', 'os', 'shlex', 'pty', 'socket', 'http', 'urllib',
        'ftplib', 'telnetlib', 'smtplib', 'multiprocessing', 'threading',
    })
    FORBIDDEN_NAME_CALLS = frozenset({'eval', 'exec', '__import__'})
    FORBIDDEN_ATTR_CALLS = frozenset({
        'system', 'popen', 'spawn', 'fork', 'execv', 'execve', 'execl',
        'execlp', 'execvp', 'forkpty', 'startfile', 'kill', 'killpg',
    })

    def test_reader_source_has_no_shell_or_network_constructs(self):
        source = Path(evidence.__file__).read_text(encoding='utf-8')
        tree = ast.parse(source)
        for node in ast.walk(tree):
            if isinstance(node, ast.Import):
                for alias in node.names:
                    root = alias.name.split('.')[0]
                    self.assertNotIn(root, self.FORBIDDEN_IMPORT_ROOTS,
                                     'import of %s' % alias.name)
            elif isinstance(node, ast.ImportFrom):
                root = (node.module or '').split('.')[0]
                self.assertNotIn(root, self.FORBIDDEN_IMPORT_ROOTS,
                                 'from-import of %s' % node.module)
            elif isinstance(node, ast.Call):
                func = node.func
                if isinstance(func, ast.Name):
                    self.assertNotIn(func.id, self.FORBIDDEN_NAME_CALLS)
                elif isinstance(func, ast.Attribute):
                    self.assertNotIn(func.attr, self.FORBIDDEN_ATTR_CALLS)


if __name__ == '__main__':
    unittest.main()
