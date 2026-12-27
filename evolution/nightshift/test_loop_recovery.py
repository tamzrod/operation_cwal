"""E50 offline tests: loop recovery detector and bounded policy."""
import unittest

import loop_recovery as lr


class ProgressDetection(unittest.TestCase):
    def test_reproduce_43_identical_probes_stall_at_third(self):
        log = lr.reproduce_identical_probes(43)
        tracker = lr.ProgressTracker()
        views = [tracker.observe(r) for r in log.receipts()]
        self.assertEqual(len(views), 43)
        self.assertEqual(views[0]["status"], "watching")
        self.assertEqual(views[1]["status"], "repeating")
        self.assertEqual(views[2]["status"], "stalled")
        self.assertEqual(views[2]["unchanged"], 3)
        self.assertEqual(views[2]["stalled_at"], 2)
        self.assertEqual(views[-1]["unchanged"], 43)
        fps = {r["output_fp"] for r in log.receipts()}
        self.assertEqual(len(fps), 1)
        self.assertEqual(log.last()["output"]["bytes"], 2285)
        self.assertEqual(log.last()["payload"]["limit"], 2048)

    def test_polling_with_progress_resets_stall(self):
        log = lr.ReceiptLog()
        for i, size in enumerate((2285, 2286, 2285, 2287)):
            log.record("p%d" % i, lr.PROBE_ACTION, {"path": "cp"},
                       {"bytes": size}, False)
        tracker = lr.ProgressTracker()
        views = [tracker.observe(r) for r in log.receipts()]
        self.assertNotIn("stalled", [v["status"] for v in views])
        self.assertEqual(views[-1]["unchanged"], 1)
        # A durable progress flag on an identical output also counts as
        # progress, distinguishing stalled polling from live polling.
        again = log.record("p4", lr.PROBE_ACTION, {"path": "cp"},
                           {"bytes": 2287}, True)
        view = tracker.observe(again)
        self.assertEqual(view["status"], "progress")
        self.assertEqual(view["unchanged"], 1)

    def test_tracker_requires_receipt_proof(self):
        tracker = lr.ProgressTracker()
        with self.assertRaises(lr.LoopRecoveryError):
            tracker.observe({"output": {"bytes": 2285}})

    def test_fingerprints_deterministic_and_distinct(self):
        a = lr.fingerprint("size-probe", {"path": "cp"})
        self.assertEqual(a, lr.fingerprint("size-probe", {"path": "cp"}))
        self.assertNotEqual(a, lr.fingerprint("size-probe", {"path": "other"}))
        receipt = lr.reproduce_identical_probes(1).last()
        for key in ("input_fp", "output_fp", "op_fp"):
            self.assertEqual(len(receipt[key]), 64)


class DispatchIntegrity(unittest.TestCase):
    def test_duplicate_dispatch_is_idempotent(self):
        log = lr.ReceiptLog()
        first = log.record("w1", lr.WRITE_ACTION, {"path": "cp"},
                           {"bytes": 900}, True)
        again = log.record("w1", lr.WRITE_ACTION, {"path": "cp"},
                           {"bytes": 900}, True)
        self.assertTrue(again["idempotent"])
        self.assertEqual(again["seq"], first["seq"])
        self.assertEqual(len(log.receipts()), 1)
        with self.assertRaises(lr.LoopRecoveryError):
            log.record("w1", lr.WRITE_ACTION, {"path": "cp"},
                       {"bytes": 901}, True)

    def test_interrupted_dispatch_stays_unconfirmed(self):
        log = lr.ReceiptLog()
        intent = log.begin("w1", lr.WRITE_ACTION, {"path": "cp"})
        self.assertEqual(intent["state"], "pending")
        self.assertEqual(len(log.unconfirmed()), 1)
        receipt = log.confirm("w1", {"bytes": 900}, True)
        self.assertEqual(receipt["state"], "confirmed")
        self.assertEqual(log.unconfirmed(), [])
        again = log.confirm("w1", {"bytes": 900}, True)
        self.assertTrue(again["idempotent"])
        self.assertEqual(len(log.receipts()), 1)
        with self.assertRaises(lr.LoopRecoveryError):
            log.begin("w1", lr.WRITE_ACTION, {"path": "other"})

    def test_unconfirmed_write_blocks_recovery_without_replay(self):
        log, tracker = self.stalled()
        log.begin("w9", lr.WRITE_ACTION, {"path": "cp"})
        before = len(log.receipts())
        decision = lr.attempt_recovery(log, tracker, self.request("rec-1"))
        self.assertEqual(decision["status"], "hold")
        self.assertEqual(decision["reason"], "unconfirmed-write")
        self.assertEqual(len(log.receipts()), before)
        self.assertEqual(log.receipts(lr.RECOVERY_ACTION), [])

    @staticmethod
    def stalled(count=43):
        log = lr.reproduce_identical_probes(count)
        tracker = lr.ProgressTracker()
        for receipt in log.receipts():
            tracker.observe(receipt)
        return log, tracker

    @staticmethod
    def request(op_id, **over):
        req = {"op_id": op_id,
               "recorded": {"head": "abc123", "owner": "night-1"},
               "proof": {"idle": True, "head": "abc123", "owner": "night-1"}}
        req.update(over)
        return req


class RecoveryPolicy(unittest.TestCase):
    def test_missing_proof_holds(self):
        log, tracker = DispatchIntegrity.stalled()
        for proof in ({}, {"idle": True}, {"idle": True, "head": "abc123"}):
            decision = lr.attempt_recovery(log, tracker,
                                           DispatchIntegrity.request(
                                               "rec-1", proof=proof))
            self.assertEqual(decision["status"], "hold")
            self.assertEqual(decision["reason"], "missing-proof")
        self.assertEqual(log.receipts(lr.RECOVERY_ACTION), [])

    def test_single_verified_recovery_is_idempotent_then_recurrence_holds(self):
        log, tracker = DispatchIntegrity.stalled()
        first = lr.attempt_recovery(log, tracker,
                                    DispatchIntegrity.request("rec-1"))
        self.assertEqual(first["status"], "recovered")
        self.assertEqual(first["reason"], "verified")
        self.assertFalse(first["replayed"])
        replay = lr.attempt_recovery(log, tracker,
                                     DispatchIntegrity.request("rec-1"))
        self.assertEqual(replay["reason"], "idempotent-replay")
        self.assertTrue(replay["replayed"])
        self.assertEqual(len(log.receipts(lr.RECOVERY_ACTION)), 1)
        second = lr.attempt_recovery(log, tracker,
                                     DispatchIntegrity.request("rec-2"))
        self.assertEqual(second["status"], "hold")
        self.assertEqual(second["reason"], "recurrence")

    def test_idle_head_and_owner_gates(self):
        log, tracker = DispatchIntegrity.stalled()
        cases = (("not-idle", {"idle": False}),
                 ("head-changed", {"head": "def456"}),
                 ("owner-changed", {"owner": "night-2"}))
        for i, (reason, over) in enumerate(cases):
            proof = dict(DispatchIntegrity.request("rec-x")["proof"])
            proof.update(over)
            decision = lr.attempt_recovery(
                log, tracker, DispatchIntegrity.request("rec-%d" % i,
                                                        proof=proof))
            self.assertEqual(decision["reason"], reason)
            self.assertEqual(decision["status"], "hold")
        self.assertEqual(log.receipts(lr.RECOVERY_ACTION), [])

    def test_recovery_requires_detected_stall(self):
        log = lr.reproduce_identical_probes(2)
        tracker = lr.ProgressTracker()
        for receipt in log.receipts():
            tracker.observe(receipt)
        decision = lr.attempt_recovery(log, tracker,
                                       DispatchIntegrity.request("rec-1"))
        self.assertEqual(decision["reason"], "no-stall")

    def test_recovery_with_proposal_records_byte_count(self):
        log, tracker = DispatchIntegrity.stalled()
        evidence = lr.collect_evidence(log)
        proposal = lr.suggest_compact_checkpoint(
            evidence, {"package": "V3-P004", "checkpoint": "E50"})
        decision = lr.attempt_recovery(
            log, tracker, DispatchIntegrity.request("rec-1",
                                                    proposal=proposal))
        self.assertEqual(decision["status"], "recovered")
        self.assertEqual(log.last(lr.RECOVERY_ACTION)["payload"]
                         ["proposal_bytes"], proposal["bytes"])


class CompactCheckpoint(unittest.TestCase):
    def test_suggestion_derived_from_evidence_within_limit(self):
        log = lr.reproduce_identical_probes(43)
        evidence = lr.collect_evidence(log)
        self.assertEqual(evidence, {"probes": 43, "value": 2285,
                                    "limit": 2048, "unchanged": 43})
        out = lr.suggest_compact_checkpoint(
            evidence, {"package": "V3-P004", "checkpoint": "E50"})
        self.assertTrue(out["utf8"])
        self.assertTrue(out["within_limit"])
        self.assertLessEqual(out["bytes"], 2048)
        self.assertEqual(out["bytes"], len(out["text"].encode("utf-8")))
        self.assertEqual(out["counts"], evidence)
        self.assertIn("V3-P004 E50", out["text"])
        self.assertIn("probes=43", out["text"])

    def test_nonascii_identity_validated_in_utf8_bytes(self):
        evidence = {"probes": 43, "value": 2285, "limit": 2048,
                    "unchanged": 43}
        identity = {"package": "V3-P004", "checkpoint": "E50-夜間"}
        out = lr.suggest_compact_checkpoint(evidence, identity)
        data = out["text"].encode("utf-8")
        self.assertEqual(out["bytes"], len(data))
        self.assertGreater(len(data), len(out["text"]))
        exact = lr.suggest_compact_checkpoint(evidence, identity,
                                              limit=len(data))
        self.assertEqual(exact["bytes"], len(data))
        with self.assertRaises(lr.LoopRecoveryError):
            lr.suggest_compact_checkpoint(evidence, identity,
                                          limit=len(data) - 1)

    def test_oversize_is_refused_never_truncated(self):
        evidence = {"probes": 43, "value": 2285, "limit": 2048,
                    "unchanged": 43}
        identity = {"package": "V3-P004", "checkpoint": "E50"}
        with self.assertRaises(lr.LoopRecoveryError):
            lr.suggest_compact_checkpoint(evidence, identity, limit=8)
        bad = dict(evidence, unchanged=44)
        with self.assertRaises(lr.LoopRecoveryError):
            lr.suggest_compact_checkpoint(bad, identity)
        with self.assertRaises(lr.LoopRecoveryError):
            lr.suggest_compact_checkpoint(evidence, {"package": "V3-P004"})
        with self.assertRaises(lr.LoopRecoveryError):
            lr.suggest_compact_checkpoint(evidence,
                                          {"package": "", "checkpoint": "E50"})

    def test_collect_evidence_requires_probe_receipts(self):
        with self.assertRaises(lr.LoopRecoveryError):
            lr.collect_evidence(lr.ReceiptLog())


if __name__ == "__main__":
    unittest.main()