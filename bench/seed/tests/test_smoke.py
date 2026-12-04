import tempfile
import unittest
from pathlib import Path
from ticketdesk import Store

class Smoke(unittest.TestCase):
    def test_lifecycle(self):
        with tempfile.TemporaryDirectory() as d:
            p=Path(d)/"tickets.db"
            s=Store(p)
            i=s.create("alpha","Example")
            self.assertEqual(s.list("alpha"), [{"id":i,"title":"Example","closed":False}])
            self.assertEqual(s.list("beta"), [])
            self.assertTrue(s.close("alpha",i))
            s.shutdown()
            s=Store(p)
            self.assertTrue(s.list("alpha")[0]["closed"])
            s.shutdown()
