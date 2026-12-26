"""E47 pause/recovery tests: synthetic bindings, disposable fixtures.

Standard library only; offline; no shell. Every store lives under a
private temporary path created and removed inside the tests, and the
dispatcher is always the injected FakeDispatcher.
"""
import shutil
import tempfile
import unittest
from pathlib import Path

from arena_recovery import (BIND_FIELDS, FileStore, FakeDispatcher,
                            RecoveryError, claim, recover, receipt_digest,
                            request_pause, request_resume, status)

MANIFEST = "d" * 64


def binding(session="s-1", **over):
    base = {"manifest": MANIFEST, "side": "champion", "round": 3,
            "head": "c" * 40, "session": session}
    base.update(over)
    return base


def checkpoint():
    return {"manifest": MANIFEST, "clean": True}


def pause_request(owner, **over):
    base = dict(binding(), receipts=["r-1", "r-2"],
                checkpoint=checkpoint())
    base["owner"] = owner
    base.update(over)
    return base


def resume_request(owner, **over):
    base = dict(binding(), receipts=["r-1", "r-2"],
                checkpoint=checkpoint())
    base["owner"] = owner
    base.update(over)
    return base


class RecoveryCase(unittest.TestCase):
    def setUp(self):
        root = tempfile.mkdtemp(prefix="e47-")
        self.addCleanup(shutil.rmtree, root, True)
        self.store = FileStore(Path(root) / "state.json")
        self.dispatcher = FakeDispatcher(usage={"calls": 4})

    def paused(self, session="s-1"):
        token = claim(self.store, session)
        request_pause(self.store, self.dispatcher,
                      pause_request(token, session=session))
        return token


class TestHappyPath(RecoveryCase):
    def test_pause_then_single_resume(self):
        token = self.paused()
        view = status(self.store)
        self.assertEqual(view["phase"], "paused")
        recorded = view["binding"]
        self.assertEqual(recorded["receipt_digest"],
                         receipt_digest(["r-1", "r-2"]))
        self.assertEqual(recorded["usage"], {"calls": 4})
        self.assertEqual(recorded["checkpoint"], checkpoint())
        view = request_resume(self.store, self.dispatcher,
                              resume_request(token))
        self.assertEqual(view["phase"], "resumed")
        self.assertIsNone(view["owner"])
        self.assertEqual(view["effects"], {"pause-1": "confirmed",
                                           "resume-2": "confirmed"})
        self.assertEqual([a["result"] for a in
                          self.store.load()["attempts"]],
                         ["paused", "resumed"])

    def test_binding_fields_required(self):
        token = claim(self.store, "s-1")
        for field in BIND_FIELDS:
            request = pause_request(token)
            request.pop(field)
            with self.assertRaises(RecoveryError) as caught:
                request_pause(self.store, self.dispatcher, request)
            self.assertIn("missing-binding:" + field, str(caught.exception))

    def test_receipts_must_be_a_list(self):
        token = claim(self.store, "s-1")
        with self.assertRaises(RecoveryError):
            request_pause(self.store, self.dispatcher,
                          pause_request(token, receipts="r-1"))


class TestOwnership(RecoveryCase):
    def test_concurrent_claims_conflict(self):
        claim(self.store, "s-1")
        with self.assertRaises(RecoveryError) as caught:
            claim(self.store, "s-2")
        self.assertIn("ownership-conflict", str(caught.exception))

    def test_reclaim_rotates_token_and_stale_owner_refused(self):
        first = claim(self.store, "s-1")
        second = claim(self.store, "s-1")  # re-claim by same session
        self.assertNotEqual(first, second)
        with self.assertRaises(RecoveryError) as caught:
            request_pause(self.store, self.dispatcher,
                          pause_request(first))
        self.assertEqual(str(caught.exception), "stale-owner")
        attempt = self.store.load()["attempts"][-1]
        self.assertEqual(attempt["result"], "refused:stale-owner")

    def test_duplicate_pause_refused(self):
        token = self.paused()
        with self.assertRaises(RecoveryError) as caught:
            request_pause(self.store, self.dispatcher,
                          pause_request(token))
        self.assertEqual(str(caught.exception), "duplicate-pause")

    def test_duplicate_resume_refused(self):
        token = self.paused()
        request_resume(self.store, self.dispatcher, resume_request(token))
        with self.assertRaises(RecoveryError) as caught:
            request_resume(self.store, self.dispatcher,
                           resume_request(token))
        self.assertEqual(str(caught.exception), "duplicate-resume")


class TestCrashRecovery(RecoveryCase):
    def test_crash_before_ack_leaves_intent_and_blocks(self):
        token = claim(self.store, "s-1")
        self.dispatcher.crash = "before"
        with self.assertRaises(RuntimeError):
            request_pause(self.store, self.dispatcher,
                          pause_request(token))
        state = self.store.load()
        self.assertEqual(state["phase"], "active")
        self.assertEqual(state["effects"]["pause-1"]["status"], "intent")
        calls_before = len(self.dispatcher.calls)
        report = recover(self.store, self.dispatcher)
        self.assertEqual(report["unconfirmed"], ["pause-1"])
        self.assertFalse(report["dispatched_again"])
        self.assertEqual(len(self.dispatcher.calls), calls_before)
        self.assertEqual(self.store.load()["effects"]["pause-1"]["status"],
                         "unconfirmed")
        self.assertIn("review-required", status(self.store)["flags"])
        with self.assertRaises(RecoveryError) as caught:
            request_pause(self.store, self.dispatcher,
                          pause_request(token))
        self.assertEqual(str(caught.exception), "unreconciled-effect")

    def test_crash_after_ack_reconciles_and_completes_pause(self):
        token = claim(self.store, "s-1")
        self.dispatcher.crash = "after"
        with self.assertRaises(RuntimeError):
            request_pause(self.store, self.dispatcher,
                          pause_request(token))
        self.assertEqual(self.store.load()["phase"], "active")
        report = recover(self.store, self.dispatcher)
        self.assertEqual(report["completed"], ["pause-1"])
        self.assertEqual(report["phase"], "paused")
        state = self.store.load()
        self.assertEqual(state["binding"]["receipt_digest"],
                         receipt_digest(["r-1", "r-2"]))
        self.assertIsNotNone(state["owner"])  # pause keeps ownership
        self.dispatcher.crash = None  # dispatcher settled after recovery
        view = request_resume(self.store, self.dispatcher,
                              resume_request(token))
        self.assertEqual(view["phase"], "resumed")

    def test_recover_never_repeats_uncertain_resume(self):
        token = self.paused()
        self.dispatcher.crash = "before"
        with self.assertRaises(RuntimeError):
            request_resume(self.store, self.dispatcher,
                           resume_request(token))
        calls_before = len(self.dispatcher.calls)
        report = recover(self.store, self.dispatcher)
        self.assertEqual(report["unconfirmed"], ["resume-2"])
        self.assertEqual(report["phase"], "paused")
        self.assertEqual(len(self.dispatcher.calls), calls_before)
        with self.assertRaises(RecoveryError) as caught:
            request_resume(self.store, self.dispatcher,
                           resume_request(token))
        self.assertEqual(str(caught.exception), "unreconciled-effect")


class TestGates(RecoveryCase):
    def test_config_drift_per_field(self):
        token = self.paused()
        for field in ("manifest", "side", "round", "head"):
            over = {field: "drifted"}
            with self.assertRaises(RecoveryError) as caught:
                request_resume(self.store, self.dispatcher,
                               resume_request(token, **over))
            self.assertEqual(str(caught.exception),
                             "config-drift:" + field)
        with self.assertRaises(RecoveryError) as caught:
            request_resume(self.store, self.dispatcher,
                           resume_request(token, session="s-2"))
        self.assertEqual(str(caught.exception), "stale-owner")

    def test_receipt_and_checkpoint_drift(self):
        token = self.paused()
        with self.assertRaises(RecoveryError) as caught:
            request_resume(self.store, self.dispatcher,
                           resume_request(token, receipts=["r-9"]))
        self.assertEqual(str(caught.exception), "receipt-drift")
        with self.assertRaises(RecoveryError) as caught:
            request_resume(self.store, self.dispatcher,
                           resume_request(
                               token,
                               checkpoint={"manifest": "e" * 64,
                                           "clean": True}))
        self.assertEqual(str(caught.exception), "checkpoint-drift")
        with self.assertRaises(RecoveryError) as caught:
            request_resume(self.store, self.dispatcher,
                           resume_request(
                               token,
                               checkpoint={"manifest": MANIFEST,
                                           "clean": False}))
        self.assertEqual(str(caught.exception), "checkpoint-drift")

    def test_usage_and_quiescence_gates(self):
        token = self.paused()
        self.dispatcher.usage_value["calls"] = 5  # work during pause
        with self.assertRaises(RecoveryError) as caught:
            request_resume(self.store, self.dispatcher,
                           resume_request(token))
        self.assertEqual(str(caught.exception), "usage-drift")
        self.dispatcher.usage_value["calls"] = 4
        self.dispatcher.quiet_value = False
        with self.assertRaises(RecoveryError) as caught:
            request_resume(self.store, self.dispatcher,
                           resume_request(token))
        self.assertEqual(str(caught.exception), "not-quiescent")

    def test_pause_refused_while_not_quiet(self):
        token = claim(self.store, "s-1")
        self.dispatcher.quiet_value = False
        with self.assertRaises(RecoveryError) as caught:
            request_pause(self.store, self.dispatcher,
                          pause_request(token))
        self.assertEqual(str(caught.exception), "not-quiescent")
        self.assertEqual(self.store.load()["attempts"][-1]["result"],
                         "refused:not-quiescent")

    def test_review_flag_preserved_and_blocks_resume(self):
        token = claim(self.store, "s-1")
        request_pause(self.store, self.dispatcher,
                      pause_request(token, flags=["review-required"]))
        self.assertEqual(status(self.store)["flags"], ["review-required"])
        with self.assertRaises(RecoveryError) as caught:
            request_resume(self.store, self.dispatcher,
                           resume_request(token))
        self.assertEqual(str(caught.exception), "review-required")
        self.assertEqual(self.store.load()["flags"], ["review-required"])

    def test_store_is_transactional_json(self):
        self.paused()
        self.assertFalse(self.store.path.with_name(
            self.store.path.name + ".tmp").exists())
        reloaded = FileStore(self.store.path).load()
        self.assertEqual(reloaded["phase"], "paused")
        foreign = self.store.path.parent / "foreign.json"
        foreign.write_text('{"recovery": "foreign"}', encoding="utf-8")
        with self.assertRaises(RecoveryError):
            FileStore(foreign).load()