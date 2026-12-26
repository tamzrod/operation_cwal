"""E47 offline arena pause and recovery state machine.

Binds a durable pause record to the E46 manifest identity, side, round,
head, session and an immutable receipt digest. A single resume is
granted only after confirmed quiescence, reconciled usage, a clean
matching checkpoint and exclusive ownership. Partial attempts and
review flags are preserved; uncertain external actions are never
repeated automatically. Transactional local storage and an injected
dispatcher keep every operation offline and deterministic.

JSON-compatible API (standard library only, offline)::

    RECOVERY_ID, PHASES, BIND_FIELDS, EFFECTS, FLAGS  vocabularies
    RecoveryError                                     gated refusal
    FileStore                                         transactional store
    FakeDispatcher                                    injected dispatcher
    claim(store, session)                             exclusive ownership
    request_pause(store, dispatcher, request)         pause a bound session
    request_resume(store, dispatcher, request)        single gated resume
    recover(store, dispatcher)                        crash reconciliation
    status(store)                                     current state view

``request_pause`` keys: every BIND_FIELDS entry, ``receipts`` (non-empty
list), ``owner`` (claim token), ``checkpoint`` (``{"manifest", "clean"}``)
and optional ``flags`` (e.g. ``["review-required"]``). ``request_resume``
keys: ``owner``, ``session`` and the identical binding fields; the
recorded receipt digest and checkpoint are immutable and re-checked.
``recover`` only reads dispatcher state and completes confirmed effects;
it never dispatches again and preserves unconfirmed intents.
"""
import hashlib
import json
import os
import uuid
from pathlib import Path

RECOVERY_ID = "v3-nightshift-arena-recovery-e47"
PHASES = ("active", "paused", "resumed")
BIND_FIELDS = ("manifest", "side", "round", "head", "session")
EFFECTS = ("pause", "resume")
FLAGS = ("review-required",)


class RecoveryError(ValueError):
    """Malformed binding, stale ownership or a gated resume violation."""


def _canonical(value):
    return json.dumps(value, sort_keys=True, separators=(",", ":"),
                      default=str)


def receipt_digest(receipts):
    """Immutable canonical digest of a non-empty receipt list."""
    if not isinstance(receipts, list) or not receipts:
        raise RecoveryError("receipts must be a non-empty list")
    return hashlib.sha256(_canonical(receipts).encode("utf-8")).hexdigest()


class FileStore:
    """Transactional JSON state: temp write then atomic rename."""

    def __init__(self, path):
        self.path = Path(path)

    def load(self):
        if not self.path.exists():
            return {"recovery": RECOVERY_ID, "phase": "active",
                    "owner": None, "binding": None, "attempts": [],
                    "effects": {}, "flags": [], "usage": None,
                    "checkpoint": None}
        state = json.loads(self.path.read_text(encoding="utf-8"))
        if state.get("recovery") != RECOVERY_ID:
            raise RecoveryError("store is not a %s store" % RECOVERY_ID)
        return state

    def save(self, state):
        tmp = self.path.with_name(self.path.name + ".tmp")
        tmp.write_text(json.dumps(state, sort_keys=True, indent=1),
                       encoding="utf-8")
        os.replace(tmp, self.path)
        return state


def _view(state):
    return {"recovery": RECOVERY_ID, "phase": state["phase"],
            "owner": state["owner"], "binding": state["binding"],
            "flags": list(state["flags"]),
            "attempts": len(state["attempts"]),
            "effects": {eid: e["status"]
                        for eid, e in sorted(state["effects"].items())}}


def status(store):
    """Current state view; JSON-compatible."""
    return _view(store.load())


class FakeDispatcher:
    """Injected offline dispatcher with optional simulated crashes.

    ``crash`` is None, ``"before"`` (die before acknowledgement) or
    ``"after"`` (effect applied externally, then die before the store
    records it). ``effect_status`` answers the read-only queries used
    by ``recover``; it never re-dispatches.
    """

    def __init__(self, quiet=True, usage=None, crash=None):
        self.quiet_value = quiet
        self.usage_value = dict(usage or {})
        self.crash = crash
        self.calls = []
        self.applied = []
        self.queries = 0

    def quiet(self):
        return self.quiet_value

    def usage(self):
        return dict(self.usage_value)

    def effect_status(self, effect_id):
        self.queries += 1
        return "confirmed" if effect_id in self.applied else "unknown"

    def dispatch(self, effect, payload):
        self.calls.append((effect, payload))
        effect_id = payload["effect_id"]
        if self.crash == "before":
            raise RuntimeError("simulated crash before acknowledgement")
        self.applied.append(effect_id)
        if self.crash == "after":
            raise RuntimeError("simulated crash after acknowledgement")
        return "ack-%s" % effect_id


def claim(store, session):
    """Claim exclusive ownership; a foreign holder is a conflict."""
    if not session:
        raise RecoveryError("claim needs a session identity")
    state = store.load()
    owner = state["owner"]
    if owner is not None and owner["session"] != session:
        raise RecoveryError("ownership-conflict:%s" % session)
    token = uuid.uuid4().hex
    state["owner"] = {"token": token, "session": session}
    store.save(state)
    return token


def _binding_of(request):
    missing = [f for f in BIND_FIELDS if not request.get(f)]
    if missing:
        raise RecoveryError("missing-binding:%s" % ",".join(missing))
    return {f: request[f] for f in BIND_FIELDS}


def _start(store, state, kind, session):
    ordinal = len(state["attempts"]) + 1
    state["attempts"].append({"ordinal": ordinal, "kind": kind,
                              "session": session, "result": "started"})
    store.save(state)  # durable partial attempt survives a crash
    return ordinal


def _refuse(store, state, ordinal, reason):
    for attempt in state["attempts"]:
        if attempt["ordinal"] == ordinal:
            attempt["result"] = "refused:" + reason
    store.save(state)
    raise RecoveryError(reason)


def _record(store, state, ordinal, result):
    for attempt in state["attempts"]:
        if attempt["ordinal"] == ordinal:
            attempt["result"] = result
    store.save(state)
    return _view(state)


def _uncertain(state):
    return [eid for eid, e in sorted(state["effects"].items())
            if e["status"] in ("intent", "unconfirmed")]


def request_pause(store, dispatcher, request):
    """Pause the bound session; grants at most one paused record."""
    binding = _binding_of(request)
    owner = request.get("owner")
    if not owner:
        raise RecoveryError("missing-owner")
    digest = receipt_digest(request.get("receipts"))
    checkpoint = request.get("checkpoint")
    flags = [f for f in (request.get("flags") or ()) if f in FLAGS]
    state = store.load()
    ordinal = _start(store, state, "pause", binding["session"])
    current = state["owner"]
    if current is None or current["token"] != owner or \
            current["session"] != binding["session"]:
        _refuse(store, state, ordinal, "stale-owner")
    if state["phase"] != "active":
        _refuse(store, state, ordinal, "duplicate-pause")
    if _uncertain(state):
        _refuse(store, state, ordinal, "unreconciled-effect")
    if not dispatcher.quiet():
        _refuse(store, state, ordinal, "not-quiescent")
    if not isinstance(checkpoint, dict) or \
            checkpoint.get("manifest") != binding["manifest"] or \
            not checkpoint.get("clean"):
        _refuse(store, state, ordinal, "checkpoint-drift")
    effect_id = "pause-%d" % ordinal
    state["effects"][effect_id] = {
        "effect": "pause", "status": "intent", "ordinal": ordinal,
        "pending": {"phase": "paused",
                    "binding": dict(binding, receipt_digest=digest,
                                    usage=dispatcher.usage(),
                                    checkpoint=dict(checkpoint)),
                    "flags": flags, "release_owner": False}}
    store.save(state)  # durable intent before the external dispatch
    ack = dispatcher.dispatch("pause", {"effect_id": effect_id,
                                        **binding})
    state["effects"][effect_id].update(status="confirmed", ack=ack)
    pending = state["effects"][effect_id]["pending"]
    state["phase"] = pending["phase"]
    state["binding"] = pending["binding"]
    state["flags"] = sorted(set(state["flags"]) | set(pending["flags"]))
    return _record(store, state, ordinal, "paused")


def request_resume(store, dispatcher, request):
    """Grant the single resume once every gate passes."""
    binding = _binding_of(request)
    owner = request.get("owner")
    if not owner:
        raise RecoveryError("missing-owner")
    state = store.load()
    ordinal = _start(store, state, "resume", binding["session"])
    if state["phase"] == "resumed":
        _refuse(store, state, ordinal, "duplicate-resume")
    if state["phase"] != "paused":
        _refuse(store, state, ordinal, "not-paused")
    if _uncertain(state):
        _refuse(store, state, ordinal, "unreconciled-effect")
    current = state["owner"]
    if current is None or current["token"] != owner or \
            current["session"] != binding["session"]:
        _refuse(store, state, ordinal, "stale-owner")
    recorded = state["binding"] or {}
    for field in BIND_FIELDS:
        if recorded.get(field) != binding[field]:
            _refuse(store, state, ordinal, "config-drift:%s" % field)
    if receipt_digest(request.get("receipts")) != \
            recorded.get("receipt_digest"):
        _refuse(store, state, ordinal, "receipt-drift")
    if state["flags"]:
        _refuse(store, state, ordinal, "review-required")
    if not dispatcher.quiet():
        _refuse(store, state, ordinal, "not-quiescent")
    if dispatcher.usage() != recorded.get("usage"):
        _refuse(store, state, ordinal, "usage-drift")
    checkpoint = request.get("checkpoint")
    if not isinstance(checkpoint, dict) or \
            checkpoint != recorded.get("checkpoint") or \
            not checkpoint.get("clean"):
        _refuse(store, state, ordinal, "checkpoint-drift")
    effect_id = "resume-%d" % ordinal
    state["effects"][effect_id] = {
        "effect": "resume", "status": "intent", "ordinal": ordinal,
        "pending": {"phase": "resumed", "release_owner": True}}
    store.save(state)  # durable intent before the external dispatch
    ack = dispatcher.dispatch("resume", {"effect_id": effect_id,
                                         **binding})
    state["effects"][effect_id].update(status="confirmed", ack=ack)
    state["phase"] = "resumed"
    state["owner"] = None
    return _record(store, state, ordinal, "resumed")


def _apply_pending(state, effect):
    pending = effect["pending"]
    state["phase"] = pending["phase"]
    if "binding" in pending:
        state["binding"] = pending["binding"]
        state["flags"] = sorted(set(state["flags"])
                                | set(pending.get("flags") or ()))
    if pending.get("release_owner"):
        state["owner"] = None


def recover(store, dispatcher):
    """Reconcile after a crash; never dispatch uncertain effects again."""
    state = store.load()
    completed, unconfirmed = [], []
    for effect_id in sorted(state["effects"]):
        effect = state["effects"][effect_id]
        if effect["status"] != "intent":
            continue
        if dispatcher.effect_status(effect_id) == "confirmed":
            effect["status"] = "confirmed"
            effect["ack"] = "reconciled"
            _apply_pending(state, effect)
            completed.append(effect_id)
        else:
            effect["status"] = "unconfirmed"  # preserved, never retried
            state["flags"] = sorted(set(state["flags"])
                                    | {"review-required"})
            unconfirmed.append(effect_id)
    store.save(state)
    return {"recovery": RECOVERY_ID, "phase": state["phase"],
            "completed": completed, "unconfirmed": unconfirmed,
            "dispatched_again": False}