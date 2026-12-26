"""E48 offline arena dashboard telemetry reconciliation.

Reconciles independently timestamped Node-RED, OpenCode, Adapter,
Repository and Grafana samples into one dashboard snapshot. A served
page alone never proves fresh telemetry: freshness derives strictly
from sample ``updated`` epoch-ms versus the injected clock age. Last
good values are kept with their age, source-specific errors and a
bounded automatic reconnect backoff. Actual running, paused, stopped
and complete states are separated from derived unknown/stale views.
Out-of-order updates, clock skew, session changes, absent GPU data,
idle zero and partial outages are all handled deterministically.

JSON-compatible API (standard library only, offline)::

    TELEMETRY_ID, SOURCES, RUN_STATES  vocabularies
    DEFAULT_MAX_AGE_MS, DEFAULT_SKEW_MS  freshness tolerances
    BACKOFF_BASE_MS, BACKOFF_CAP_MS, BACKOFF_MAX_ATTEMPTS  backoff bounds
    TelemetryError                     malformed input refusal
    Clock                              deterministic epoch-ms clock
    Ledger                             per-source reconciliation state
    Ledger.ingest(sample)              accept/reject one timestamped sample
    Ledger.switch_session(session)     isolated session rollover
    Ledger.page_served()               record delivery (never freshens)
    Ledger.mark_failure(source, reason)  record a partial outage
    Ledger.backoff_ms(source)          current bounded reconnect wait
    Ledger.retry_ready(source, now)    whether auto-retry is due
    render_status(ledger, now)         AB02 status view
    replay(events)                     deterministic timeline replay

``ingest`` sample keys: ``source`` (required, one of SOURCES),
``updated`` (required epoch-ms int), ``state`` (RUN_STATES or None),
``round`` (non-negative int), ``session``, ``stage``, ``side``,
``gpu`` (number or absent), ``official`` (default true). Rejections
carry a per-source reason: ``out-of-order``, ``clock-skew`` or
``session-changed``; accepted samples clear that source's errors and
failures. ``render_status`` returns the AB02 status keys ``stage``,
``side``, ``round``, ``updated`` (epoch ms), ``official_through`` and
``reason`` plus a per-source view. ``replay`` applies ``sample``,
``failure``, ``page`` and ``advance`` events in order and renders a
view after each, proving automatic recovery without browser refresh.
"""

TELEMETRY_ID = "v3-nightshift-arena-telemetry-e48"
SOURCES = ("node-red", "opencode", "adapter", "repository", "grafana")
RUN_STATES = ("running", "paused", "stopped", "complete")
DEFAULT_MAX_AGE_MS = 30000
DEFAULT_SKEW_MS = 1500
BACKOFF_BASE_MS = 250
BACKOFF_CAP_MS = 8000
BACKOFF_MAX_ATTEMPTS = 5


class TelemetryError(ValueError):
    """Malformed sample or invalid reconciliation request."""


class Clock:
    """Injectable deterministic epoch-millisecond clock."""

    def __init__(self, start=0):
        if not isinstance(start, int) or start < 0:
            raise TelemetryError("clock start must be a non-negative int")
        self._now = start

    def __call__(self):
        return self._now

    def advance(self, ms):
        if not isinstance(ms, int) or ms < 0:
            raise TelemetryError("clock advance must be a non-negative int")
        self._now += ms
        return self._now


def _check_sample(sample):
    if not isinstance(sample, dict):
        raise TelemetryError("sample must be a dict")
    if sample.get("source") not in SOURCES:
        raise TelemetryError("unknown source: %r" % (sample.get("source"),))
    updated = sample.get("updated")
    if not isinstance(updated, int) or updated < 0:
        raise TelemetryError("updated must be a non-negative epoch-ms int")
    state = sample.get("state")
    if state is not None and state not in RUN_STATES:
        raise TelemetryError("unknown state: %r" % (state,))
    round_no = sample.get("round")
    if round_no is not None and (not isinstance(round_no, int)
                                 or round_no < 0):
        raise TelemetryError("round must be a non-negative int")
    return sample


class Ledger:
    """Per-source reconciliation ledger with an injected clock."""

    def __init__(self, clock=None, max_age_ms=DEFAULT_MAX_AGE_MS,
                 skew_ms=DEFAULT_SKEW_MS):
        if not isinstance(max_age_ms, int) or max_age_ms < 0:
            raise TelemetryError("max_age_ms must be a non-negative int")
        if not isinstance(skew_ms, int) or skew_ms < 0:
            raise TelemetryError("skew_ms must be a non-negative int")
        self.clock = clock if clock is not None else Clock()
        self.max_age_ms = max_age_ms
        self.skew_ms = skew_ms
        self.session = None
        self.stage = "arena"
        self.side = None
        self.records = {}
        self.errors = {}
        self.failures = {}
        self.history = []
        self.last_served = None

    def _note(self, source, reason):
        self.errors[source] = {"reason": reason, "at": self.clock()}
        return {"accepted": False, "source": source, "reason": reason}

    def ingest(self, sample):
        _check_sample(sample)
        source = sample["source"]
        updated = sample["updated"]
        now = self.clock()
        if self.session is not None and sample.get("session") != self.session:
            return self._note(source, "session-changed")
        if updated > now + self.skew_ms:
            return self._note(source, "clock-skew")
        record = self.records.get(source)
        if record is not None and updated <= record["updated"]:
            return self._note(source, "out-of-order")
        stored = dict(sample)
        self.records[source] = stored
        if self.session is None:
            self.session = stored.get("session")
        if stored.get("stage"):
            self.stage = stored["stage"]
        if stored.get("side"):
            self.side = stored["side"]
        self.errors.pop(source, None)
        self.failures.pop(source, None)
        return {"accepted": True, "source": source, "reason": "accepted"}

    def switch_session(self, session):
        if not isinstance(session, str) or not session:
            raise TelemetryError("session must be a non-empty string")
        for record in self.records.values():
            self.history.append(dict(record, archived_session=self.session))
        self.records = {}
        self.errors = {}
        self.failures = {}
        self.session = session
        return {"session": session, "archived": len(self.history)}

    def page_served(self):
        self.last_served = self.clock()
        return {"served": True, "at": self.last_served}

    def mark_failure(self, source, reason="transport"):
        if source not in SOURCES:
            raise TelemetryError("unknown source: %r" % (source,))
        entry = self.failures.get(source, {"attempts": 0})
        entry["attempts"] += 1
        entry["reason"] = reason
        entry["at"] = self.clock()
        entry["exhausted"] = entry["attempts"] > BACKOFF_MAX_ATTEMPTS
        self.failures[source] = entry
        return self.backoff_status(source)

    def backoff_ms(self, source):
        entry = self.failures.get(source)
        if entry is None:
            return 0
        power = min(entry["attempts"], BACKOFF_MAX_ATTEMPTS + 1) - 1
        return min(BACKOFF_BASE_MS * (2 ** power), BACKOFF_CAP_MS)

    def retry_ready(self, source, now=None):
        entry = self.failures.get(source)
        if entry is None:
            return True
        if entry["exhausted"]:
            return False
        now = self.clock() if now is None else now
        return now >= entry["at"] + self.backoff_ms(source)

    def backoff_status(self, source):
        entry = self.failures.get(source)
        if entry is None:
            return {"source": source, "attempts": 0, "backoff_ms": 0,
                    "retry_ready": True, "exhausted": False, "reason": None}
        return {"source": source, "attempts": entry["attempts"],
                "backoff_ms": self.backoff_ms(source),
                "retry_ready": self.retry_ready(source),
                "exhausted": entry["exhausted"], "reason": entry["reason"]}


def render_status(ledger, now=None):
    """Render the AB02 status view from the ledger at ``now``."""
    now = ledger.clock() if now is None else now
    sources = {}
    failed, stale = [], []
    gpu, gpu_at = None, None
    latest_round = 0
    official_through = 0
    updated = None
    for source in SOURCES:
        record = ledger.records.get(source)
        failure = ledger.failures.get(source)
        error = ledger.errors.get(source)
        entry = {"state": "unknown", "gpu": None, "updated": None,
                 "age_ms": None, "error": None,
                 "backoff_ms": ledger.backoff_ms(source),
                 "retry_ready": ledger.retry_ready(source, now)}
        if failure is not None:
            entry["error"] = failure["reason"]
            failed.append(source)
        elif error is not None:
            entry["error"] = error["reason"]
        if record is not None:
            age = now - record["updated"]
            entry["updated"] = record["updated"]
            entry["age_ms"] = age
            entry["gpu"] = record.get("gpu")
            if updated is None or record["updated"] > updated:
                updated = record["updated"]
            if failure is None:
                if age > ledger.max_age_ms:
                    entry["state"] = "stale"
                    stale.append(source)
                else:
                    entry["state"] = record.get("state") or "unknown"
                    if record.get("gpu") is not None:
                        if gpu_at is None or record["updated"] > gpu_at:
                            gpu, gpu_at = record["gpu"], record["updated"]
            rnd = record.get("round")
            if isinstance(rnd, int):
                latest_round = max(latest_round, rnd)
                if record.get("official", True):
                    official_through = max(official_through, rnd)
        sources[source] = entry
    if not ledger.records:
        reason = "unknown"
    elif failed:
        reason = "partial-outage:" + ",".join(sorted(failed))
    elif stale:
        reason = "stale:" + ",".join(sorted(stale))
    elif gpu is None:
        reason = "gpu-absent"
    else:
        reason = "fresh"
    return {"stage": ledger.stage, "side": ledger.side,
            "round": latest_round, "updated": updated,
            "official_through": official_through, "reason": reason,
            "sources": sources,
            "served_age_ms": (now - ledger.last_served)
            if ledger.last_served is not None else None}


def replay(events):
    """Deterministic offline replay of a dashboard timeline.

    Event ops: ``sample`` (full ingest dict), ``failure`` (source and
    optional reason), ``page`` (dashboard delivery, never freshens)
    and ``advance`` (clock ms). A view is rendered after every event;
    recovery must follow from ingested samples alone, with no refresh
    operation. Returns ``{"views": [...], "ledger": ledger}``.
    """
    clock = Clock()
    ledger = Ledger(clock=clock)
    views = []
    for event in events:
        op = event.get("op")
        if op == "sample":
            ledger.ingest(event)
        elif op == "failure":
            ledger.mark_failure(event["source"],
                                event.get("reason", "transport"))
        elif op == "page":
            ledger.page_served()
        elif op == "advance":
            clock.advance(event["ms"])
        else:
            raise TelemetryError("unknown replay op: %r" % (op,))
        views.append(render_status(ledger))
    return {"views": views, "ledger": ledger}