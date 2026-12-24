"""E34 regression tests for the frozen Mini Job Queue champion runner."""
import ast
import hashlib
import json
import subprocess
import sys
import tempfile
import unittest
from pathlib import Path

import arena_champion as ac

BRIEF = ("Mini Job Queue Manager brief fixture: a self-contained "
         "Python 3 standard-library application.\n")


def brief():
    return {"text": BRIEF,
            "sha256": hashlib.sha256(BRIEF.encode("utf-8")).hexdigest(),
            "frozen": True}


def git(repo, *args):
    done = subprocess.run(
        ["git", "-c", "user.name=e34",
         "-c", "user.email=e34@example.invalid",
         "-c", "commit.gpgsign=false", "-C", str(repo), *args],
        check=True, capture_output=True, text=True)
    return done.stdout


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
        identity = "session-bogus" if self.transport.bad_identity \
            else self.identity
        effects = [{"kind": "file-create", "path": str(target)},
                   {"kind": "git-commit"}]
        if self.transport.extra_effect:
            effects.append(self.transport.extra_effect)
        if not self.transport.progress:
            head = self.transport.base_head
        return {
            "identity": identity,
            "effects": effects,
            "git": {"head": head, "clean": True,
                    "workspace": str(self.transport.repo)},
            "usage": {"seconds": 60, "tokens": 1000},
            "checkpoint": {"unit": unit["id"], "verified": True,
                           "git_head": head},
        }


class RecordingTransport:
    """Injected owner transport that records every dispatch packet."""

    def __init__(self, repo, base_head, consume=True, bad_identity=False,
                 extra_effect=None, progress=True, identity=None):
        self.repo = repo
        self.base_head = base_head
        self.consume = consume
        self.bad_identity = bad_identity
        self.extra_effect = extra_effect
        self.progress = progress
        self.identity = identity
        self.opened = []

    def open_session(self, packet):
        self.opened.append(packet)
        return RecordingSession(self, packet, self.identity)


class ChampionFixture(unittest.TestCase):
    def setUp(self):
        tmp = tempfile.TemporaryDirectory(prefix="e34-arena-")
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
        self.request = {
            "brief": brief(),
            "settings": {"frozen": True, "model": "qwen4-fast",
                         "context": 102400, "output": 8192},
            "units": [{"id": "U1", "objective": "First unit"},
                      {"id": "U2", "objective": "Second unit"}],
            "workspace": {"path": str(self.repo)},
            "limits": {"minutes": 45, "tokens": 250000},
            "policy": {"provenance": "E34 frozen champion policy"},
            "prior_evidence": [{"kind": "supplied", "value": "e34-seed"}],
            "checkpoint_dir": str(self.checkpoints),
        }

    def transport(self, **kwargs):
        return RecordingTransport(self.repo, self.head, **kwargs)

    def assertStop(self, reason, request=None, **kwargs):
        with self.assertRaises(ac.StopRun) as caught:
            ac.run(request if request is not None else self.request,
                   self.transport(**kwargs))
        self.assertEqual(caught.exception.reason, reason)
        return caught.exception


class ChampionRunTests(ChampionFixture):
    def test_run_executes_units_with_fresh_sessions(self):
        transport = self.transport()
        result = ac.run(self.request, transport)
        self.assertEqual(result["status"], "complete")
        self.assertEqual(result["executed"], ["U1", "U2"])
        self.assertEqual(result["verified"], ["U1", "U2"])
        self.assertEqual(len(transport.opened), 2)
        self.assertEqual(
            [p["unit"]["id"] for p in transport.opened], ["U1", "U2"])
        for packet in transport.opened:
            self.assertEqual(packet["prompt"], "operation cwal")
        files = sorted(self.checkpoints.glob("*" + ac.CHECKPOINT_SUFFIX))
        self.assertEqual([p.name for p in files],
                         ["000-U1" + ac.CHECKPOINT_SUFFIX,
                          "001-U2" + ac.CHECKPOINT_SUFFIX])
        for name in ("000-U1", "001-U2"):
            record = json.loads(
                (self.checkpoints / (name + ac.CHECKPOINT_SUFFIX))
                .read_text())
            self.assertIs(record["verified"], True)

    def test_dispatch_packet_carries_frozen_fields(self):
        transport = self.transport()
        ac.run(self.request, transport)
        first = transport.opened[0]
        self.assertEqual(first["kind"], ac.PACKET_KIND)
        self.assertEqual(first["brief_sha256"], brief()["sha256"])
        self.assertEqual(first["workspace"]["path"], str(self.repo))
        self.assertEqual(first["workspace"]["head"], self.head)
        self.assertEqual(first["limits"], self.request["limits"])
        self.assertEqual(first["policy"]["provenance"],
                         "E34 frozen champion policy")
        self.assertEqual(first["settings"], self.request["settings"])
        self.assertEqual(first["prior_evidence"],
                         self.request["prior_evidence"])
        self.assertEqual(first["unit"],
                         {"index": 0, "id": "U1",
                          "objective": "First unit"})
        self.assertEqual(first["packet_sha256"], ac.packet_sha256(first))
        second = transport.opened[1]
        self.assertEqual(second["prior_evidence"][0],
                         self.request["prior_evidence"][0])
        self.assertEqual(second["prior_evidence"][1]["unit"], "U1")

    def test_unfrozen_or_tampered_contract_is_rejected(self):
        cases = {
            "unfrozen brief": dict(brief=dict(brief(), frozen=False)),
            "tampered brief": dict(brief=dict(brief(), text=BRIEF + "x")),
            "missing hash": dict(brief=dict(brief(), sha256=None)),
            "unfrozen settings": dict(settings={"frozen": False}),
            "no policy": dict(policy=None),
            "empty units": dict(units=[]),
            "duplicate units": dict(units=[{"id": "U1", "objective": "a"},
                                           {"id": "U1", "objective": "b"}]),
            "unsafe unit id": dict(
                units=[{"id": "../escape", "objective": "a"}]),
            "bad limits": dict(limits={"minutes": 0, "tokens": 1}),
        }
        for label, changes in cases.items():
            with self.subTest(case=label):
                request = dict(self.request)
                request.update(changes)
                with self.assertRaises(ac.RequestError):
                    ac.run(request, self.transport())

    def test_prompt_cannot_be_replaced(self):
        request = dict(self.request, prompt="build the project now")
        with self.assertRaises(ac.RequestError):
            ac.run(request, self.transport())


class ChampionStopTests(ChampionFixture):
    def test_transport_must_consume_the_packet(self):
        transport = self.transport(consume=False)
        with self.assertRaises(ac.StopRun) as caught:
            ac.run(self.request, transport)
        self.assertEqual(caught.exception.reason, "packet-unconsumed")
        self.assertEqual(len(transport.opened), 1)
        written = (list(self.checkpoints.glob("*"))
                   if self.checkpoints.exists() else [])
        self.assertEqual(written, [])

    def test_mismatched_identity_stops(self):
        self.assertStop("identity-mismatch", bad_identity=True)

    def test_reused_session_identity_stops(self):
        transport = self.transport(identity="shared-session")
        with self.assertRaises(ac.StopRun) as caught:
            ac.run(self.request, transport)
        self.assertEqual(caught.exception.reason, "identity-mismatch")
        self.assertEqual(len(transport.opened), 2)

    def test_unknown_effect_kinds_stop(self):
        for effect in ({"kind": "delete-everything"},
                       {"kind": "file-write", "path": "/etc/hosts"},
                       "not-an-object"):
            with self.subTest(effect=effect):
                self.checkpoints.mkdir(parents=True, exist_ok=True)
                for stale in self.checkpoints.glob("*"):
                    stale.unlink()
                self.assertStop("unknown-effects", extra_effect=effect)

    def test_active_work_stops_before_any_session(self):
        (self.repo / "untracked.txt").write_text("pending\n")
        transport = self.transport()
        self.assertStop("active-work")
        self.assertEqual(transport.opened, [])

    def test_pending_work_stops_before_any_session(self):
        self.checkpoints.mkdir(parents=True)
        (self.checkpoints / ("000-U1" + ac.CHECKPOINT_SUFFIX)).write_text(
            json.dumps({"index": 0, "unit": "U1", "verified": False,
                        "git_head": self.head}))
        transport = self.transport()
        self.assertStop("pending-work")
        self.assertEqual(transport.opened, [])

    def test_unverified_progress_stops(self):
        # A session that reports no new git head cannot advance the run.
        self.assertStop("checkpoint-unverified", progress=False)


class ChampionBudgetTests(ChampionFixture):
    def test_exhausted_token_budget_stops(self):
        request = dict(self.request,
                       limits={"minutes": 45, "tokens": 900})
        transport = self.transport()
        with self.assertRaises(ac.StopRun) as caught:
            ac.run(request, transport)
        self.assertEqual(caught.exception.reason, "budget-exhausted")
        self.assertEqual(len(transport.opened), 1)

    def test_exact_budget_fit_with_single_unit_completes(self):
        request = dict(self.request,
                       units=[self.request["units"][0]],
                       limits={"minutes": 45, "tokens": 1000})
        result = ac.run(request, self.transport())
        self.assertEqual(result["status"], "complete")
        self.assertEqual(result["usage"], {"seconds": 60, "tokens": 1000})

    def test_resume_requires_and_reuses_verified_progress(self):
        single = dict(self.request, units=[self.request["units"][0]])
        first = ac.run(single, self.transport())
        self.assertEqual(first["executed"], ["U1"])
        resumed = dict(self.request)
        result = ac.run(resumed, self.transport())
        self.assertEqual(result["executed"], ["U2"])
        self.assertEqual(result["verified"], ["U1", "U2"])

    def test_resume_rejects_foreign_brief(self):
        single = dict(self.request, units=[self.request["units"][0]])
        ac.run(single, self.transport())
        other = dict(self.request,
                     units=list(self.request["units"]),
                     brief=dict(brief(), text=BRIEF + "tail",
                                sha256=hashlib.sha256(
                                    (BRIEF + "tail").encode()).hexdigest()))
        self.assertStop("checkpoint-unverified", request=other)


class ChampionIsolationTests(ChampionFixture):
    def test_module_imports_no_candidate_or_exporter_code(self):
        tree = ast.parse(Path(ac.__file__).read_text(encoding="utf-8"))
        roots = set()
        for node in ast.walk(tree):
            if isinstance(node, ast.Import):
                roots.update(alias.name.split(".")[0] for alias in node.names)
            elif isinstance(node, ast.ImportFrom) and node.module:
                roots.add(node.module.split(".")[0])
        allowed = {"hashlib", "json", "os", "re", "subprocess", "sys",
                   "pathlib", "__future__"}
        self.assertTrue(roots <= allowed, sorted(roots - allowed))
        for banned in ("candidate", "export", "audit", "evidence", "hooks"):
            self.assertNotIn(banned, roots)


class ChampionCliTests(ChampionFixture):
    def run_cli(self, stdin, args=()):
        return subprocess.run(
            [sys.executable, "-B", str(Path(ac.__file__)), *args],
            input=stdin, capture_output=True, text=True,
            cwd=str(self.base))

    def test_cli_prints_next_dispatch_action(self):
        done = self.run_cli(json.dumps({"request": self.request}))
        self.assertEqual(done.returncode, 0, done.stderr)
        verdict = json.loads(done.stdout)
        self.assertEqual(verdict["action"], "dispatch")
        self.assertEqual(verdict["unit"]["id"], "U1")
        packet = verdict["dispatch"]
        self.assertEqual(packet["prompt"], "operation cwal")
        self.assertEqual(packet["packet_sha256"], verdict["dispatch_sha256"])
        self.assertEqual(ac.packet_sha256(packet), packet["packet_sha256"])

    def test_cli_reports_complete_after_full_run(self):
        ac.run(self.request, self.transport())
        done = self.run_cli(json.dumps({"request": self.request}))
        self.assertEqual(done.returncode, 0, done.stderr)
        verdict = json.loads(done.stdout)
        self.assertEqual(verdict["action"], "complete")
        self.assertEqual(verdict["verified_units"], 2)

    def test_cli_stops_on_active_work(self):
        (self.repo / "untracked.txt").write_text("pending\n")
        done = self.run_cli(json.dumps({"request": self.request}))
        self.assertEqual(done.returncode, 2)
        verdict = json.loads(done.stdout)
        self.assertEqual(verdict["action"], "stop")
        self.assertEqual(verdict["reason"], "active-work")

    def test_cli_rejects_malformed_input(self):
        done = self.run_cli("not json at all")
        self.assertEqual(done.returncode, 2)
        self.assertEqual(json.loads(done.stdout)["action"], "error")


if __name__ == "__main__":
    unittest.main()