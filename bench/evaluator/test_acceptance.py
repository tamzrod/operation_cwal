import tempfile
import unittest
from pathlib import Path
from concurrent.futures import ThreadPoolExecutor
from ticketdesk import Store

class Acceptance(unittest.TestCase):
    def setUp(self):
        self.tmp=tempfile.TemporaryDirectory()
        self.p=Path(self.tmp.name)/"db.sqlite"
        self.s=Store(self.p)
    def tearDown(self):
        self.s.shutdown()
        self.tmp.cleanup()
    def test_validation(self):
        for tenant,title in [("", "ok"),(" ", "ok"),("a"," "),("a","x"*121),(None,"ok"),("a",None),(3,"ok"),("a",3)]:
            with self.subTest(tenant=tenant,title=title):
                with self.assertRaises(ValueError): self.s.create(tenant,title)
        for tenant in ["",None,3]:
            with self.assertRaises(ValueError): self.s.list(tenant)
            with self.assertRaises(ValueError): self.s.close(tenant,999)
        i=self.s.create(" a "," title ")
        self.assertEqual(self.s.list("a"),[{"id":i,"title":"title","closed":False}])
    def test_isolation(self):
        i=self.s.create("a","one")
        self.assertFalse(self.s.close("b",i))
        self.assertFalse(self.s.close("a",999))
        self.assertEqual(self.s.list("b"),[])
        self.assertFalse(self.s.list("a")[0]["closed"])
    def test_quota_and_reopen(self):
        ids=[self.s.create("a",str(i)) for i in range(3)]
        with self.assertRaises(ValueError): self.s.create("a","extra")
        self.assertEqual(len(self.s.list("a")),3)
        self.s.create("b","independent")
        self.s.shutdown()
        self.s=Store(self.p)
        with self.assertRaises(ValueError): self.s.create("a","extra")
        self.assertTrue(self.s.close("a",ids[0]))
        self.s.create("a","new")
        self.assertEqual(len(self.s.list("a")),4)
    def test_concurrent_quota(self):
        def attempt(i):
            s=Store(self.p)
            try:
                s.create("a",str(i))
                return True
            except ValueError:
                return False
            finally:
                s.shutdown()
        with ThreadPoolExecutor(max_workers=6) as ex:
            results=list(ex.map(attempt,range(6)))
        self.assertEqual(sum(results),3)
        self.assertEqual(len(self.s.list("a")),3)
    def test_usage(self):
        self.assertEqual(self.s.usage("a"),dict(open=0,closed=0,total=0,remaining=3))
        i=self.s.create("a","first")
        self.s.create("a","second")
        self.s.create("b","other")
        self.s.close("a",i)
        self.assertEqual(self.s.usage("a"),dict(open=1,closed=1,total=2,remaining=2))
        with self.assertRaises(ValueError): self.s.usage(" ")
