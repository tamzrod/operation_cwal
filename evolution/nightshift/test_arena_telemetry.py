"""E48 dashboard telemetry tests: synthetic samples, injected clock.

Standard library only; offline; no shell. Every ledger uses the
deterministic Clock and disposable in-memory fixtures only.
"""
import unittest

from arena_telemetry import (BACKOFF_BASE_MS, BACKOFF_CAP_MS,
                             BACKOFF_MAX_ATTEMPTS, DEFAULT_MAX_AGE_MS,
                             Clock, Ledger, SOURCES, TelemetryError,
                             render_status, replay)


def sample(source="node-red", updated=1000, state="running", **over):
    base = {"source": source, "updated": updated, "state": state,
            "round": 1, "session": "s-1", "gpu": 12.5, "official": True}
    base.update(over)
    return base


def full(now=1000, **over):
    return [sample(source=s, updated=now, **over) for s in SOURCES]


def ledger_at(now=0):
    clock = Clock(start=now)
    return Ledger(clock=clock), clock


class IngestTests(unittest.TestCase):
    def test_render_fresh_all_sources(self):
        ledger, clock = ledger_at(1000)
        for item in full(1000, side="champion"):
            ledger.ingest(item)
        view = render_status(ledger)
        self.assertEqual(view["reason"], "fresh")
        self.assertEqual(view["stage"], "arena")
        self.assertEqual(view["side"], "champion")
        self.assertEqual(view["updated"], 1000)
        self.assertEqual(view["official_through"], 1)
        self.assertIsNone(view["served_age_ms"])
        for source in SOURCES:
            entry = view["sources"][source]
            self.assertEqual(entry["state"], "running")
            self.assertEqual(entry["age_ms"], 0)
            self.assertEqual(entry["gpu"], 12.5)
            self.assertIsNone(entry["error"])
        clock.advance(1)
        self.assertEqual(render_status(ledger)["sources"]["node-red"]
                         ["age_ms"], 1)

    def test_out_of_order_rejected_keeps_last_good(self):
        ledger, _ = ledger_at(1000)
        ledger.ingest(sample(updated=1000, state="running"))
        result = ledger.ingest(sample(updated=900, state="paused"))
        self.assertEqual(result["reason"], "out-of-order")
        view = render_status(ledger)
        self.assertEqual(view["sources"]["node-red"]["state"], "running")
        self.assertEqual(view["sources"]["node-red"]["error"],
                         "out-of-order")
        self.assertEqual(
            ledger.ingest(sample(updated=1000, state="stopped"))["reason"],
            "out-of-order")
        self.assertEqual(
            ledger.ingest(sample(updated=1100, state="paused"))["reason"],
            "accepted")
        view = render_status(ledger)
        self.assertEqual(view["sources"]["node-red"]["state"], "paused")
        self.assertIsNone(view["sources"]["node-red"]["error"])

    def test_clock_skew_bounds(self):
        ledger, _ = ledger_at(1000)
        within = ledger.ingest(sample(updated=1000 + 1500))
        self.assertEqual(within["reason"], "accepted")
        future = ledger.ingest(sample(updated=1000 + 1501))
        self.assertEqual(future["reason"], "clock-skew")
        view = render_status(ledger)
        self.assertEqual(view["updated"], 2500)
        self.assertEqual(view["sources"]["node-red"]["error"],
                         "clock-skew")

    def test_session_change_isolated(self):
        ledger, _ = ledger_at(1000)
        for item in full(1000):
            ledger.ingest(item)
        rejected = ledger.ingest(sample(source="adapter", updated=1001,
                                        session="s-2"))
        self.assertEqual(rejected["reason"], "session-changed")
        ledger.switch_session("s-2")
        self.assertEqual(len(ledger.history), 5)
        view = render_status(ledger)
        self.assertEqual(view["reason"], "unknown")
        for item in full(1001, session="s-2"):
            ledger.ingest(item)
        self.assertEqual(render_status(ledger)["reason"], "fresh")
        stale = ledger.ingest(sample(source="adapter", updated=1002,
                                     session="s-1"))
        self.assertEqual(stale["reason"], "session-changed")


class BackoffTests(unittest.TestCase):
    def test_backoff_bounded_and_cleared(self):
        ledger, clock = ledger_at(1000)
        waits = []
        for _ in range(BACKOFF_MAX_ATTEMPTS):
            status = ledger.mark_failure("adapter", "timeout")
            waits.append(status["backoff_ms"])
            self.assertFalse(status["retry_ready"])
            clock.advance(status["backoff_ms"])
            self.assertTrue(ledger.retry_ready("adapter"))
        self.assertEqual(waits, [BACKOFF_BASE_MS * 2 ** i for i in range(5)])
        status = ledger.mark_failure("adapter", "timeout")
        self.assertTrue(status["exhausted"])
        self.assertEqual(status["backoff_ms"], BACKOFF_CAP_MS)
        clock.advance(BACKOFF_CAP_MS * 10)
        self.assertFalse(ledger.retry_ready("adapter"))
        ledger.ingest(sample(source="adapter", updated=clock()))
        status = ledger.backoff_status("adapter")
        self.assertEqual(status["attempts"], 0)
        self.assertEqual(status["backoff_ms"], 0)
        self.assertTrue(status["retry_ready"])
        self.assertIsNone(ledger.failures.get("adapter"))


class FreshnessTests(unittest.TestCase):
    def test_unknown_then_stale_keeps_last_good(self):
        ledger, clock = ledger_at(1000)
        view = render_status(ledger)
        self.assertEqual(view["reason"], "unknown")
        self.assertIsNone(view["updated"])
        for source in SOURCES:
            self.assertEqual(view["sources"][source]["state"], "unknown")
        for item in full(1000):
            ledger.ingest(item)
        clock.advance(DEFAULT_MAX_AGE_MS)
        view = render_status(ledger)
        self.assertEqual(view["sources"]["node-red"]["state"], "running")
        clock.advance(1)
        view = render_status(ledger)
        for source in SOURCES:
            entry = view["sources"][source]
            self.assertEqual(entry["state"], "stale")
            self.assertEqual(entry["age_ms"], DEFAULT_MAX_AGE_MS + 1)
            self.assertEqual(entry["gpu"], 12.5)
        self.assertTrue(view["reason"].startswith("stale:"))

    def test_gpu_absent_distinct_from_zero_idle(self):
        ledger, _ = ledger_at(1000)
        for item in full(1000):
            item.pop("gpu")
            ledger.ingest(item)
        view = render_status(ledger)
        self.assertEqual(view["reason"], "gpu-absent")
        for source in SOURCES:
            self.assertIsNone(view["sources"][source]["gpu"])
        ledger.ingest(sample(source="grafana", updated=1001, gpu=0))
        view = render_status(ledger)
        self.assertEqual(view["reason"], "fresh")
        self.assertEqual(view["sources"]["grafana"]["gpu"], 0)
        self.assertIsNotNone(view["sources"]["grafana"]["gpu"])

    def test_page_served_never_proves_fresh(self):
        ledger, clock = ledger_at(1000)
        for item in full(1000):
            ledger.ingest(item)
        ledger.page_served()
        clock.advance(DEFAULT_MAX_AGE_MS * 2)
        view = render_status(ledger)
        self.assertEqual(view["served_age_ms"], DEFAULT_MAX_AGE_MS * 2)
        self.assertEqual(view["sources"]["node-red"]["state"], "stale")
        self.assertTrue(view["reason"].startswith("stale:"))

    def test_partial_outage_reason_and_recovery(self):
        ledger, _ = ledger_at(1000)
        for item in full(1000):
            ledger.ingest(item)
        ledger.mark_failure("grafana", "timeout")
        ledger.mark_failure("repository", "refused")
        view = render_status(ledger)
        self.assertEqual(view["reason"],
                         "partial-outage:grafana,repository")
        self.assertEqual(view["sources"]["grafana"]["error"], "timeout")
        self.assertEqual(view["sources"]["repository"]["error"], "refused")
        ledger.ingest(sample(source="grafana", updated=1001))
        view = render_status(ledger)
        self.assertEqual(view["reason"], "partial-outage:repository")
        self.assertIsNone(view["sources"]["grafana"]["error"])


class ReplayTests(unittest.TestCase):
    def test_replay_recovers_without_refresh(self):
        events = [{"op": "advance", "ms": 1000}]
        events += [{"op": "sample", **item} for item in full(1000)]
        events.append({"op": "failure", "source": "grafana",
                       "reason": "timeout"})
        events.append({"op": "advance", "ms": DEFAULT_MAX_AGE_MS * 2})
        events.append({"op": "page"})
        mid = render_status_from(events, -2)
        self.assertTrue(mid["reason"].startswith(("partial-outage",
                                                  "stale:")))
        events += [{"op": "sample", **item}
                   for item in full(1000 + DEFAULT_MAX_AGE_MS * 2)]
        result = replay(events)
        last = result["views"][-1]
        self.assertEqual(last["reason"], "fresh")
        self.assertIsNone(last["sources"]["grafana"]["error"])
        self.assertEqual(result["views"], replay(events)["views"])

    def test_replay_rejects_unknown_op(self):
        with self.assertRaises(TelemetryError):
            replay([{"op": "refresh"}])


def render_status_from(events, index):
    return replay(events[:index])["views"][-1]


class ContractTests(unittest.TestCase):
    def test_ab02_status_keys_and_types(self):
        ledger, _ = ledger_at(1000)
        ledger.ingest(sample(round=3, official=False))
        ledger.ingest(sample(source="adapter", round=2))
        view = render_status(ledger)
        for key in ("stage", "side", "round", "updated",
                    "official_through", "reason"):
            self.assertIn(key, view)
        self.assertIsInstance(view["stage"], str)
        self.assertIsInstance(view["round"], int)
        self.assertIsInstance(view["updated"], int)
        self.assertIsInstance(view["official_through"], int)
        self.assertIsInstance(view["reason"], str)
        self.assertEqual(view["round"], 3)
        self.assertEqual(view["official_through"], 2)

    def test_malformed_samples_rejected(self):
        ledger, _ = ledger_at(1000)
        for bad in ({"source": "unknown", "updated": 1},
                    {"source": "grafana", "updated": -5},
                    {"source": "grafana", "updated": "now"},
                    {"source": "grafana", "updated": 1, "state": "halt"},
                    {"source": "grafana", "updated": 1, "round": -1},
                    "not-a-dict"):
            with self.assertRaises(TelemetryError):
                ledger.ingest(bad)
        self.assertEqual(ledger.records, {})


if __name__ == "__main__":
    unittest.main()