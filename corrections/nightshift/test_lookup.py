"""Isolated tests for corrections/nightshift/lookup.py (V3-P003-NIGHTSHIFT C01).

Fixtures are disposable synthetic files under a temp directory; long lines are
never printed into context, only measured as byte counts.
"""
import hashlib
import json
import os
import subprocess
import sys
import tempfile
import unittest

sys.path.insert(0, os.path.dirname(os.path.abspath(__file__)))
import lookup as lu

ID_1 = 'V3-ROAD-004-C01-ATTEMPT-1'
ID_10 = 'V3-ROAD-004-C01-ATTEMPT-10'


class LookupTest(unittest.TestCase):
    def setUp(self):
        self._tmp = tempfile.TemporaryDirectory(prefix='cwal-c01-')
        self.addCleanup(self._tmp.cleanup)
        self.dir = self._tmp.name

    def fixture(self, name, data):
        path = os.path.join(self.dir, name)
        with open(path, 'wb') as fh:
            fh.write(data)
        return path

    def test_long_single_line_bounded_vs_naive(self):
        # Single line over 60 KiB containing exactly one exact ID.
        pad = b'ledger padding entry ' * 3000  # ~63 KiB
        line = pad + b' ' + ID_1.encode() + b' trailing tail\n'
        self.assertGreater(len(line), 60 * 1024)
        path = self.fixture('long.txt', line)
        result = lu.lookup(path, ID_1)
        self.assertEqual(line[result['offset']:result['offset'] + len(ID_1)],
                         ID_1.encode())
        self.assertEqual(result['source_sha256'],
                         hashlib.sha256(line).hexdigest())
        self.assertLessEqual(result['encoded_bytes'], lu.MAX_RESULT_BYTES)
        # Naive line lookup: substring test then full-line emission.
        naive = b''
        with open(path, 'rb') as fh:
            for candidate in fh:
                if ID_1.encode() in candidate:
                    naive += candidate
        self.assertGreater(len(naive), 60 * 1024)
        self.assertLess(result['encoded_bytes'], len(naive) // 60)
        # Chunk-boundary straddle: tiny chunks must not change the answer.
        for size in (1, 3, 7, 16, 65536):
            again = lu.lookup(path, ID_1, chunk_size=size)
            self.assertEqual(again['offset'], result['offset'])
            self.assertEqual(again['source_sha256'], result['source_sha256'])

    def test_near_colliding_ids(self):
        line = (b'row alpha ' + ID_10.encode() + b' row beta\n'
                b'row gamma ' + ID_1.encode() + b' row delta\n')
        path = self.fixture('collide.txt', line)
        # Exact search for ID_1 finds only the exact occurrence.
        result = lu.lookup(path, ID_1)
        self.assertEqual(line[result['offset']:], ID_1.encode() + b' row delta\n')
        result10 = lu.lookup(path, ID_10)
        self.assertEqual(line[result10['offset']:result10['offset'] + len(ID_10)],
                         ID_10.encode())
        self.assertEqual(line[result10['offset'] + len(ID_10)], ord(' '))
        # Prefix-only: ID_1 must not match inside ID_10.
        prefix_only = self.fixture('prefix.txt',
                                   b'row alpha ' + ID_10.encode() + b' end\n')
        with self.assertRaises(lu.LedgerLookupError) as ctx:
            lu.lookup(prefix_only, ID_1)
        self.assertEqual(str(ctx.exception), 'missing or prefix-only id')
        # Naive substring lookup would false-positive on the same fixture.
        with open(prefix_only, 'rb') as fh:
            self.assertIn(ID_1.encode(), fh.read())

    def test_duplicate_exact_ids_ambiguous(self):
        line = ID_1.encode() + b' first\n' + ID_1.encode() + b' second\n'
        path = self.fixture('dup.txt', line)
        with self.assertRaises(lu.LedgerLookupError) as ctx:
            lu.lookup(path, ID_1)
        self.assertEqual(str(ctx.exception), 'ambiguous id: 2 matches')

    def test_missing_id(self):
        path = self.fixture('miss.txt', b'unrelated content only\n')
        with self.assertRaises(lu.LedgerLookupError) as ctx:
            lu.lookup(path, ID_1)
        self.assertEqual(str(ctx.exception), 'missing or prefix-only id')

    def test_invalid_ids_rejected_before_read(self):
        for bad in ('', 'bad id', 'id;rm', 'id\n', '-lead', '.lead',
                    'x' * 129, 'tab\tid', 'id/sep'):
            with self.assertRaises(lu.LedgerLookupError) as ctx:
                lu.lookup(os.path.join(self.dir, 'absent.txt'), bad)
            self.assertEqual(str(ctx.exception), 'invalid attempt id')

    def test_malformed_utf8(self):
        data = (b'valid row ' + ID_1.encode() + b'\n'
                b'\xff\xfe broken row\n')
        path = self.fixture('bad8.txt', data)
        with self.assertRaises(lu.LedgerLookupError) as ctx:
            lu.lookup(path, ID_1)
        self.assertEqual(str(ctx.exception), 'malformed utf-8')
        # Truncated multibyte sequence at EOF is also malformed.
        path2 = self.fixture('bad8b.txt', ID_1.encode() + b' \xc3')
        with self.assertRaises(lu.LedgerLookupError):
            lu.lookup(path2, ID_1)

    def test_multibyte_excerpt_and_offset(self):
        prefix = 'héllo ☃ snowman ünïcode '.encode('utf-8')
        line = prefix + ID_1.encode() + ' merged ✓\n'.encode('utf-8')
        path = self.fixture('uni.txt', line)
        result = lu.lookup(path, ID_1)
        self.assertEqual(result['offset'], len(prefix))
        self.assertIn('héllo', result['excerpt'])
        self.assertIn('ünïcode', result['excerpt'])
        # Excerpt is valid UTF-8 and the whole result stays bounded.
        result['excerpt'].encode('utf-8').decode('utf-8')
        self.assertLessEqual(result['encoded_bytes'], lu.MAX_RESULT_BYTES)
        self.assertEqual(len(json.dumps(result, separators=(',', ':'))
                             .encode('utf-8')) + 1, result['encoded_bytes'])

    def test_result_bound_with_wide_context(self):
        pad = ('多字节 ' * 4000).encode('utf-8')  # ~44 KiB multibyte pad
        line = pad + ID_1.encode() + pad + b'\n'
        path = self.fixture('wide.txt', line)
        result = lu.lookup(path, ID_1, radius=4096)
        self.assertLessEqual(result['encoded_bytes'], lu.MAX_RESULT_BYTES)
        self.assertEqual(line[result['offset']:result['offset'] + len(ID_1)],
                         ID_1.encode())

    def test_id_at_file_edges(self):
        # ID as the very first bytes and as the very last bytes (no newline).
        path = self.fixture('edge1.txt', ID_1.encode() + b' tail\n')
        self.assertEqual(lu.lookup(path, ID_1)['offset'], 0)
        path2 = self.fixture('edge2.txt', b'lead ' + ID_1.encode())
        self.assertEqual(lu.lookup(path2, ID_1)['offset'], 5)
        # Match straddling an EOF-adjacent chunk edge.
        for size in (1, 4, 9):
            self.assertEqual(lu.lookup(path2, ID_1, chunk_size=size)['offset'], 5)

    def test_unreadable_fixture(self):
        with self.assertRaises(lu.LedgerLookupError) as ctx:
            lu.lookup(os.path.join(self.dir, 'absent.txt'), ID_1)
        self.assertEqual(str(ctx.exception), 'unreadable fixture')

    def test_cli_size_includes_metadata_escaping_and_newline(self):
        script = os.path.join(os.path.dirname(os.path.abspath(__file__)),
                              'lookup.py')
        key = 'V3-ROAD-004-C01-ATTEMPT-1'
        for n in (137, 138, 139, 140, 141, 142):
            with self.subTest(n=n):
                data = b' ' + key.encode() + b' ' + bytes([1]) * n
                path = self.fixture('escapes.txt', data)
                proc = subprocess.run([sys.executable, '-B', script, path, key],
                                      capture_output=True, check=True, timeout=10)
                self.assertEqual(proc.stderr, b'')
                self.assertLessEqual(len(proc.stdout), lu.MAX_RESULT_BYTES)
                self.assertTrue(proc.stdout.endswith(b'\n'))
                result = json.loads(proc.stdout)
                self.assertEqual(result['encoded_bytes'], len(proc.stdout))
                self.assertIn(key, result['excerpt'])
                self.assertEqual(result['offset'], 1)

    def test_cli_exit_codes(self):
        path = self.fixture('cli.txt', b'row ' + ID_1.encode() + b' end\n')
        script = os.path.join(os.path.dirname(os.path.abspath(__file__)),
                              'lookup.py')
        ok = subprocess.run([sys.executable, '-B', script, path, ID_1],
                            capture_output=True, timeout=30)
        self.assertEqual(ok.returncode, 0)
        payload = json.loads(ok.stdout)
        self.assertEqual(payload['attempt_id'], ID_1)
        bad = subprocess.run([sys.executable, '-B', script, path, 'bad id'],
                             capture_output=True, timeout=30)
        self.assertEqual(bad.returncode, 1)
        self.assertEqual(json.loads(bad.stdout), {'error': 'invalid attempt id'})
        usage = subprocess.run([sys.executable, '-B', script],
                               capture_output=True, timeout=30)
        self.assertEqual(usage.returncode, 2)


if __name__ == '__main__':
    unittest.main()
