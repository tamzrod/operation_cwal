"""E35 regression tests for the contender runner (AB01 side B).

Disposable fixtures only: temporary Git projects, a disposable
isolated product export copied from the real checkout sources, and
saved artifacts. The injected recording transport captures every
dispatch packet so the planning and evidence gates are proven through
the real dispatch path. No network, hooks, live services or adoption.
"""
import ast
import hashlib
import json
import shutil
import subprocess
import sys
import tempfile
import unittest
from pathlib import Path

import arena_champion as ac
import arena_contender as ct

NIGHTSHIFT = Path(__file__).resolve().parent
BRIEF = ("Mini Job Queue Manager brief fixture: a self-contained "
         "Python 3 standard-library application.\n")
EVIDENCE_ID = "E35-EVIDENCE"
PUBLICATION = 64  # pinned budget.PUBLICATION_COST in every fixture run


def brief():
    return {"text": BRIEF,
            "sha256": hashlib.sha256(BRIEF.encode("utf-8")).hexdigest(),
            "frozen": True}


def git(repo, *args):
    done = subprocess.run(
        ["git", "-c", "user.name=e35",
         "-c", "user.email=e35@example.invalid",
         "-c", "commit.gpgsign=false", "-C", str(repo), *args],
        check=True, capture_output=True, text=True)
    return done.stdout


def make_export(base):
    """A disposable isolated product export from the real sources."""
    export = base / "export"
    (export / "baseline").mkdir(parents=True)
    shutil.copyfile(NIGHTSHIFT / "baseline" / "__init__.py",
                    export / "baseline" / "__init__.py")
    for rel in ct.PINNED_SOURCES:
        shutil.copyfile(NIGHTSHIFT / rel, export / rel)
    pins = {rel: hashlib.sha256((export / rel).read_bytes()).hexdigest()
            for rel in ct.PINNED_SOURCES}
    return export, pins


def make_artifact(base, name="artifact.txt", occurrences=1, huge=False):
    path = base / name
    if huge:
        line = "x" * 40000 + " " + EVIDENCE_ID + " " + "y" * 40000
        text = line + "\n" + "tail " * 200 + "\n"
    else:
        text = ("saved output\n" + " ".join([EVIDENCE_ID] * occurrences)
                + "\ncontext line\n")
    path.write_text(text, encoding="utf-8")
    return path


class RecordingSession:
    """Simulated fresh OpenCode build session: commits one unit file."""

    def __init__(self, transport, packet, identity=None):
        self.transport = transport
        self.packet = packet
        self.identity = (identity if identity is not None
                         else "session-%03d" % len(transport.opened))
        self.consumed_packet_sha256 = (
            packet["packet_sha256"] if transport.consume else "0" * 64)

    def result(self):
        unit = self.packet["unit"]
        name = "app-%s.py" % unit["id"].lower()
        target = self.transport.repo / name
        before = git(self.transport.repo, "rev-parse", "HEAD").strip()
        target.write_text("# %s built at %s\n" % (unit["id"], before))
        git(self.transport.repo, "add", name)
        git(self.transport.repo, "commit", "-m", "unit " + unit["id"])
        head = git(self.transport.repo, "rev-parse", "HEAD").strip()
        return {
            "identity": self.identity,
            "effects": [{"kind": "file-create", "path": str(target)},
                        {"kind": "git-commit"}],
            "git": {"head": head, "clean": True,
                    "workspace": str(self.transport.repo)},
            "usage": {"seconds": 60, "tokens": 1000},
            "checkpoint": {"unit": unit["id"], "verified": True,
                           "git_head": head},
        }


class RecordingTransport:
    """Injected owner transport that records every dispatch packet."""

    def __init__(self, repo, base_head, consume=True):
        self.repo = repo
        self.base_head = base_head
        self.consume = consume
        self.opened = []

    def open_session(self, packet):
        self.opened.append(packet)
        return RecordingSession(self, packet)


class ContenderFixture(unittest.TestCase):
    def setUp(self):
        tmp = tempfile.TemporaryDirectory(prefix="e35-arena-")
        self.addCleanup(tmp.cleanup)
        self.base = Path(tmp.name)
        self.repo = self.base / "project"
        self.repo.mkdir()
        git(self.repo, "init", "-b", "main")
        (self.repo / "PROJECT.md").write_text(BRIEF)
        git(self.repo, "add", "PROJECT.md")
        git(self.repo, "commit", "-m", "Seed brief")
        self.head = git(self.repo, "rev-parse", "HEAD").strip()
        self.checkpoints = self.base / "checkpoints"
        self.export, self.pins = make_export(self.base)
        self.artifact = make_artifact(self.base)
        self.request = {
            "brief": brief(),
            "settings": {"frozen": True, "model": "qwen4-fast",
                         "context": 102400, "output": 8192},
            "units": [{"id": "U1", "objective": "First unit", "cost": 10},
                      {"id": "U2", "objective": "Second unit",
                       "cost": 20, "durable": True}],
            "workspace": {"path": str(self.repo)},
            "limits": {"minutes": 45, "tokens": 250000},
            "policy": {"provenance": "E35 contender policy"},
            "prior_evidence": [{"kind": "supplied", "value": "e35-seed"}],
            "checkpoint_dir": str(self.checkpoints),
            "budget": 300,
            "evidence": {"artifact": str(self.artifact),
                         "evidence_id": EVIDENCE_ID},
            "export": {"path": str(self.export), "pins": dict(self.pins)},
        }

    def transport(self, **kwargs):
        return RecordingTransport(self.repo, self.head, **kwargs)

    def run_contender(self, request=None, **kwargs):
        return ct.run(request if request is not None else self.request,
                      self.transport(**kwargs))


class ContenderRunTests(ContenderFixture):
    def test_run_executes_units_and_records_provenance(self):
        transport = self.transport()
        result = ct.run(self.request, transport)
        self.assertEqual(result["status"], "complete")
        self.assertEqual(result["executed"], ["U1", "U2"])
        self.assertEqual(result["spent"], 2 * PUBLICATION + 30)
        self.assertEqual(result["modules"], self.pins)
        self.assertEqual(result["selected_slice"], ["U2"])
        self.assertLessEqual(result["evidence"]["encoded_bytes"], 1024)
        self.assertEqual(result["evidence"]["source_sha256"],
                         hashlib.sha256(self.artifact.read_bytes())
                         .hexdigest())
        self.assertEqual(len(transport.opened), 2)
        for packet in transport.opened:
            # Exact parity: literal prompt, brief, limits, settings, policy.
            self.assertEqual(packet["prompt"], "operation cwal")
            self.assertEqual(packet["kind"], ct.PACKET_KIND)
            self.assertEqual(packet["brief_sha256"], brief()["sha256"])
            self.assertEqual(packet["limits"], self.request["limits"])
            self.assertEqual(packet["settings"], self.request["settings"])
            self.assertEqual(packet["policy"]["provenance"],
                             "E35 contender policy")
            self.assertNotIn("prior_evidence", packet)
            self.assertEqual(packet["packet_sha256"],
                             ac.packet_sha256(packet))
            self.assertLessEqual(packet["evidence"]["encoded_bytes"], 1024)
        self.assertEqual(transport.opened[0]["unit"],
                         {"index": 0, "id": "U1", "objective": "First unit",
                          "cost": 10, "durable": True})
        self.assertEqual(transport.opened[0]["planning"]["selected_slice"],
                         ["U1", "U2"])
        files = sorted(self.checkpoints.glob("*" + ct.CHECKPOINT_SUFFIX))
        self.assertEqual([p.name for p in files],
                         ["000-U1" + ct.CHECKPOINT_SUFFIX,
                          "001-U2" + ct.CHECKPOINT_SUFFIX])
        record = json.loads(files[0].read_text())
        self.assertEqual(record["spent"], PUBLICATION + 10)
        self.assertEqual(record["slice"], ["U1", "U2"])
        self.assertEqual(record["verified"], True)
        second = json.loads(files[1].read_text())
        self.assertEqual(second["spent"], 2 * PUBLICATION + 30)

    def test_large_artifact_changes_packet_but_stays_bounded(self):
        huge = make_artifact(self.base, name="huge.txt", huge=True)
        small_request = dict(self.request)
        small_transport = self.transport()
        small_result = ct.run(small_request, small_transport)
        huge_request = dict(self.request, checkpoint_dir=str(self.base / "ck2"),
                            evidence={"artifact": str(huge),
                                      "evidence_id": EVIDENCE_ID})
        huge_transport = self.transport()
        huge_result = ct.run(huge_request, huge_transport)
        small_packet = small_transport.opened[0]
        huge_packet = huge_transport.opened[0]
        # The model-visible packet really changes with the evidence.
        self.assertNotEqual(small_packet["packet_sha256"],
                            huge_packet["packet_sha256"])
        self.assertNotEqual(small_packet["evidence"]["source_sha256"],
                            huge_packet["evidence"]["source_sha256"])
        # The >80KiB artifact never reaches the packet unbounded.
        wire = json.dumps(huge_packet)
        self.assertNotIn("x" * 1000, wire)
        self.assertNotIn("y" * 1000, wire)
        self.assertIn(EVIDENCE_ID, huge_packet["evidence"]["excerpt"])
        self.assertLessEqual(huge_packet["evidence"]["encoded_bytes"], 1024)
        self.assertEqual(huge_result["evidence"]["encoded_bytes"],
                         huge_packet["evidence"]["encoded_bytes"])

    def test_contract_violations_are_rejected_before_any_session(self):
        cases = {
            "missing budget": dict(budget=None),
            "negative budget": dict(budget=-1),
            "boolean budget": dict(budget=True),
            "missing evidence": dict(evidence=None),
            "empty artifact": dict(evidence={"artifact": "",
                                             "evidence_id": EVIDENCE_ID}),
            "bad expected digest": dict(
                evidence={"artifact": str(self.artifact),
                          "evidence_id": EVIDENCE_ID,
                          "expected_sha256": "nothex"}),
            "missing export": dict(export=None),
            "incomplete pins": dict(export={"path": str(self.export),
                                            "pins": {"budget.py": "0" * 64}}),
            "malformed pin": dict(export={"path": str(self.export),
                                          "pins": dict(self.pins,
                                                       **{"evidence.py": "zz"})}),
            "negative unit cost": dict(
                units=[{"id": "U1", "objective": "a", "cost": -1}]),
            "non-bool durable": dict(
                units=[{"id": "U1", "objective": "a", "durable": "yes"}]),
        }
        for label, changes in cases.items():
            with self.subTest(case=label):
                request = json.loads(json.dumps(self.request))
                request.update(changes)
                transport = self.transport()
                with self.assertRaises(ac.RequestError):
                    ct.run(request, transport)
                self.assertEqual(transport.opened, [])


class ContenderGateTests(ContenderFixture):
    def test_unaffordable_phase_prevents_dispatch(self):
        request = dict(self.request, budget=PUBLICATION + 10,
                       units=[{"id": "U1", "objective": "a", "cost": 10},
                              {"id": "U2", "objective": "b", "cost": 10000}])
        transport = self.transport()
        with self.assertRaises(ac.StopRun) as caught:
            ct.run(request, transport)
        self.assertEqual(caught.exception.reason, "hold")
        self.assertEqual(transport.opened, [])
        written = (list(self.checkpoints.glob("*"))
                   if self.checkpoints.exists() else [])
        self.assertEqual(written, [])

    def test_budget_runs_out_after_first_unit_and_holds(self):
        # Budget 150 affords the whole plan up front, but after paying the
        # publication reserve plus U1 only 76 remain — U2 no longer fits.
        request = dict(self.request, budget=150)
        transport = self.transport()
        with self.assertRaises(ac.StopRun) as caught:
            ct.run(request, transport)
        self.assertEqual(caught.exception.reason, "hold")
        self.assertEqual(len(transport.opened), 1)
        self.assertEqual(transport.opened[0]["unit"]["id"], "U1")
        record = json.loads(
            (self.checkpoints / ("000-U1" + ct.CHECKPOINT_SUFFIX))
            .read_text())
        self.assertEqual(record["spent"], PUBLICATION + 10)

    def test_tampered_export_fails_closed(self):
        (self.export / "budget.py").write_bytes(
            (self.export / "budget.py").read_bytes() + b"# tampered\n")
        transport = self.transport()
        with self.assertRaises(ct.ContenderError) as caught:
            ct.run(self.request, transport)
        self.assertIn("altered", str(caught.exception))
        self.assertEqual(transport.opened, [])
        self.assertFalse(self.checkpoints.exists())

    def test_missing_pinned_source_fails_closed(self):
        (self.export / "baseline" / "lookup.py").unlink()
        transport = self.transport()
        with self.assertRaises(ct.ContenderError) as caught:
            ct.run(self.request, transport)
        self.assertIn("missing", str(caught.exception))
        self.assertEqual(transport.opened, [])

    def test_missing_export_directory_fails_closed(self):
        request = dict(self.request,
                       export={"path": str(self.base / "nowhere"),
                               "pins": dict(self.pins)})
        transport = self.transport()
        with self.assertRaises(ct.ContenderError):
            ct.run(request, transport)
        self.assertEqual(transport.opened, [])

    def test_stale_artifact_digest_fails_closed(self):
        request = dict(self.request,
                       evidence={"artifact": str(self.artifact),
                                 "evidence_id": EVIDENCE_ID,
                                 "expected_sha256": "0" * 64})
        transport = self.transport()
        with self.assertRaises(ac.StopRun) as caught:
            ct.run(request, transport)
        self.assertEqual(caught.exception.reason, "evidence-refused")
        self.assertEqual(transport.opened, [])

    def test_missing_or_ambiguous_artifact_fails_closed(self):
        missing = dict(self.request,
                       evidence={"artifact": str(self.base / "gone.txt"),
                                 "evidence_id": EVIDENCE_ID})
        with self.assertRaises(ac.StopRun) as caught:
            ct.run(missing, self.transport())
        self.assertEqual(caught.exception.reason, "evidence-refused")
        ambiguous = make_artifact(self.base, name="dup.txt", occurrences=2)
        request = dict(self.request,
                       evidence={"artifact": str(ambiguous),
                                 "evidence_id": EVIDENCE_ID})
        with self.assertRaises(ac.StopRun) as caught:
            ct.run(request, self.transport())
        self.assertEqual(caught.exception.reason, "evidence-refused")

    def test_transport_must_consume_the_packet(self):
        transport = self.transport(consume=False)
        with self.assertRaises(ac.StopRun) as caught:
            ct.run(self.request, transport)
        self.assertEqual(caught.exception.reason, "packet-unconsumed")
        self.assertEqual(len(transport.opened), 1)
        written = (list(self.checkpoints.glob("*"))
                   if self.checkpoints.exists() else [])
        self.assertEqual(written, [])

    def test_candidate_error_never_falls_back_to_champion(self):
        (self.export / "evidence.py").write_bytes(
            (self.export / "evidence.py").read_bytes() + b"# tampered\n")
        original = ac.run
        calls = []

        def spy(*args, **kwargs):
            calls.append((args, kwargs))
            raise AssertionError("contender must not fall back to side A")

        ac.run = spy
        try:
            with self.assertRaises(ct.ContenderError):
                ct.run(self.request, self.transport())
        finally:
            ac.run = original
        self.assertEqual(calls, [])


class ContenderIsolationTests(ContenderFixture):
    def test_module_imports_no_candidate_or_exporter_code(self):
        tree = ast.parse(Path(ct.__file__).read_text(encoding="utf-8"))
        roots = set()
        for node in ast.walk(tree):
            if isinstance(node, ast.Import):
                roots.update(alias.name.split(".")[0] for alias in node.names)
            elif isinstance(node, ast.ImportFrom) and node.module:
                roots.add(node.module.split(".")[0])
        allowed = {"hashlib", "json", "os", "re", "sys", "types",
                   "pathlib", "arena_champion", "__future__"}
        self.assertTrue(roots <= allowed, sorted(roots - allowed))
        for banned in ("candidate", "export", "audit", "hooks", "budget",
                       "evidence", "integration"):
            self.assertNotIn(banned, roots)

    def test_pinned_modules_load_from_export_bytes_only(self):
        binding = ct.validate_request(self.request)
        budget, evidence, provenance = ct.load_modules(binding)
        self.assertEqual(provenance["modules"], self.pins)
        self.assertTrue(callable(budget.plan))
        self.assertTrue(callable(evidence.fetch_evidence))
        # The borrowed baseline names are restored after the load.
        self.assertNotIn("ab01_e35_evidence", sys.modules)
        self.assertTrue(evidence.MAX_RESPONSE_BYTES >= 1024)


if __name__ == "__main__":
    unittest.main()
