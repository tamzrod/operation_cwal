"""E50 offline night-shift loop recovery: progress detector and policy.

Pure standard library, offline. Consumes ordered tool receipts with
action/input/output fingerprints, durable progress flags and unique
operation IDs. Reproduces the 43 consecutive identical checkpoint-size
probes returning 2285 bytes for a 2048-byte limit, detects the third
unchanged probe as a stall, suggests one concrete alternate compact
checkpoint derived from structured evidence (UTF-8 size validated,
required identity preserved, counts and limits checked) and permits
exactly one verified idempotent recovery only with confirmed idle,
unchanged head and ownership. Unconfirmed writes are never replayed;
recurrence or uncertainty holds. Polling with progress is distinguished
from stalled polling.

JSON-compatible API (standard library only, offline)::

    LOOP_RECOVERY_ID, ACTIONS, PROBE_ACTION, WRITE_ACTION,
    RECOVERY_ACTION, STALL_THRESHOLD, PROBE_BYTES, LIMIT_BYTES,
    REQUIRED_IDENTITY, EVIDENCE_KEYS, PROOF_FIELDS, REASONS
    LoopRecoveryError                                  gated refusal
    fingerprint(action, payload)                      canonical SHA-256
    ReceiptLog                                        ordered receipts
    ProgressTracker                                   stall detector
    reproduce_identical_probes(count, value, limit)   E49 evidence
    collect_evidence(log)                             structured counts
    suggest_compact_checkpoint(evidence, identity, limit)
    attempt_recovery(log, tracker, request)           bounded policy

``ReceiptLog.begin`` registers a dispatch intent; ``confirm`` completes
it and assigns the next sequence number; ``record`` is the atomic
begin+confirm convenience. Redelivery of an identical operation ID is
idempotent; a conflicting redelivery is refused. ``ProgressTracker.
observe`` returns ``{"status", "unchanged", "threshold", "fingerprint",
"seq", "stalled_at"}`` with statuses ``watching``, ``progress``,
``repeating`` and ``stalled`` (third unchanged probe). ``attempt_
recovery`` request keys: ``op_id``, ``recorded`` (``{"head", "owner"}``),
``proof`` (``PROOF_FIELDS``) and optional ``proposal`` (the suggestion
dict). It returns a decision dict with ``status`` ``recovered`` or
``hold`` and a ``reason`` from ``REASONS``.
"""
import hashlib
import json

LOOP_RECOVERY_ID = "v3-nightshift-loop-recovery-e50"
PROBE_ACTION = "size-probe"
WRITE_ACTION = "checkpoint-write"
RECOVERY_ACTION = "recovery"
ACTIONS = (PROBE_ACTION, WRITE_ACTION, RECOVERY_ACTION)
STALL_THRESHOLD = 3
PROBE_BYTES = 2285
LIMIT_BYTES = 2048
REQUIRED_IDENTITY = ("package", "checkpoint")
EVIDENCE_KEYS = ("probes", "value", "limit", "unchanged")
PROOF_FIELDS = ("idle", "head", "owner")
DEFAULT_PROBE_PATH = "workflow/v3/checkpoints/V3-P004-E50.md"
REASONS = ("verified", "idempotent-replay", "missing-proof", "not-idle",
           "head-changed", "owner-changed", "unconfirmed-write",
           "recurrence", "no-stall")


class LoopRecoveryError(ValueError):
    """Malformed receipt, conflicting redelivery or policy violation."""


def _canonical(value):
    return json.dumps(value, sort_keys=True, separators=(",", ":"),
                      default=str)


def fingerprint(action, payload):
    """Canonical SHA-256 over the action and payload."""
    if not isinstance(action, str) or not action:
        raise LoopRecoveryError("action must be a non-empty string")
    return hashlib.sha256(
        _canonical({"action": action, "payload": payload}).encode("utf-8")
    ).hexdigest()


def _require_op_id(op_id):
    if not isinstance(op_id, str) or not op_id or isinstance(op_id, bool):
        raise LoopRecoveryError("op_id must be a non-empty string")


def _require_action(action):
    if action not in ACTIONS:
        raise LoopRecoveryError("unknown action %r" % (action,))


class ReceiptLog:
    """Ordered durable tool receipts with idempotent dispatch."""

    def __init__(self):
        self._receipts = []
        self._pending = {}
        self._seen = {}
        self._next_seq = 0

    def begin(self, op_id, action, payload):
        """Register a dispatch intent; identical redelivery is idempotent."""
        _require_op_id(op_id)
        _require_action(action)
        if op_id in self._seen:
            prior = self._seen[op_id]
            same = (prior["action"] == action
                    and _canonical(prior["payload"]) == _canonical(payload))
            if not same:
                raise LoopRecoveryError("conflicting redelivery %r" % op_id)
            view = dict(prior)
            view["idempotent"] = True
            return view
        intent = {"op_id": op_id, "action": action, "payload": payload,
                  "state": "pending", "idempotent": False}
        self._pending[op_id] = intent
        self._seen[op_id] = intent
        return dict(intent)

    def confirm(self, op_id, output, progress):
        """Complete a pending intent; an identical re-confirmation is a no-op."""
        if not isinstance(progress, bool):
            raise LoopRecoveryError("progress must be a bool")
        intent = self._pending.get(op_id)
        if intent is None:
            for receipt in self._receipts:
                if receipt["op_id"] == op_id:
                    same = (_canonical(receipt["output"]) == _canonical(output)
                            and receipt["progress"] is progress)
                    if same:
                        view = dict(receipt)
                        view["idempotent"] = True
                        return view
                    raise LoopRecoveryError("conflicting confirm %r" % op_id)
            raise LoopRecoveryError("unknown op_id %r" % op_id)
        receipt = dict(intent)
        receipt["state"] = "confirmed"
        receipt["seq"] = self._next_seq
        self._next_seq += 1
        receipt["output"] = output
        receipt["progress"] = progress
        receipt["input_fp"] = fingerprint(receipt["action"], receipt["payload"])
        receipt["output_fp"] = fingerprint(receipt["action"], output)
        receipt["op_fp"] = fingerprint(receipt["action"],
                                       {"input_fp": receipt["input_fp"],
                                        "output_fp": receipt["output_fp"]})
        del self._pending[op_id]
        self._receipts.append(receipt)
        return dict(receipt)

    def record(self, op_id, action, payload, output, progress=False):
        """Atomic begin+confirm for offline receipts."""
        self.begin(op_id, action, payload)
        return self.confirm(op_id, output, progress)

    def unconfirmed(self):
        """Dispatch intents that never confirmed; never replayed."""
        return [dict(intent) for intent in self._pending.values()]

    def receipts(self, action=None):
        if action is None:
            return [dict(r) for r in self._receipts]
        return [dict(r) for r in self._receipts if r["action"] == action]

    def last(self, action=None):
        for receipt in reversed(self._receipts):
            if action is None or receipt["action"] == action:
                return dict(receipt)
        return None


class ProgressTracker:
    """Detects the third unchanged probe; polling with progress resets."""

    def __init__(self, threshold=STALL_THRESHOLD):
        if not isinstance(threshold, int) or isinstance(threshold, bool) \
                or threshold < 1:
            raise LoopRecoveryError("threshold must be a positive int")
        self.threshold = threshold
        self._last_fp = None
        self._unchanged = 0
        self._count = 0
        self._stalled_at = None
        self.last = None

    def observe(self, receipt):
        if not isinstance(receipt, dict) or not isinstance(
                receipt.get("output_fp"), str):
            raise LoopRecoveryError("receipt lacks output fingerprint")
        self._count += 1
        fp = receipt["output_fp"]
        if fp == self._last_fp and not receipt.get("progress"):
            self._unchanged += 1
        else:
            self._unchanged = 1
        self._last_fp = fp
        if self._count == 1:
            status = "watching"
        elif self._unchanged >= self.threshold:
            status = "stalled"
            if self._stalled_at is None:
                self._stalled_at = receipt.get("seq")
        elif self._unchanged > 1:
            status = "repeating"
        else:
            status = "progress"
        self.last = {"status": status, "unchanged": self._unchanged,
                     "threshold": self.threshold, "fingerprint": fp,
                     "seq": receipt.get("seq"), "stalled_at": self._stalled_at}
        return dict(self.last)


def reproduce_identical_probes(count=43, value=PROBE_BYTES, limit=LIMIT_BYTES,
                               path=DEFAULT_PROBE_PATH):
    """The E49 evidence: consecutive identical size probes over the limit."""
    if not isinstance(count, int) or isinstance(count, bool) or count < 1:
        raise LoopRecoveryError("count must be a positive int")
    log = ReceiptLog()
    for i in range(count):
        log.record("probe-%04d" % i, PROBE_ACTION,
                   {"path": path, "limit": limit},
                   {"bytes": value, "limit": limit}, False)
    return log


def collect_evidence(log):
    """Structured counts from an ordered probe log."""
    probes = log.receipts(PROBE_ACTION)
    if not probes:
        raise LoopRecoveryError("no probe receipts")
    last = probes[-1]
    if not isinstance(last["output"], dict) \
            or not isinstance(last["output"].get("bytes"), int):
        raise LoopRecoveryError("probe output lacks byte count")
    unchanged = 1
    for earlier, current in zip(probes, probes[1:]):
        if current["output_fp"] == earlier["output_fp"]:
            unchanged += 1
        else:
            unchanged = 1
    return {"probes": len(probes), "value": last["output"]["bytes"],
            "limit": last["payload"].get("limit", 0), "unchanged": unchanged}


def suggest_compact_checkpoint(evidence, identity, limit=LIMIT_BYTES):
    """One concrete alternate compact checkpoint from structured evidence.

    Validates UTF-8 byte size against ``limit``, preserves the required
    identity and checks counts. Never truncates: an oversized proposal is
    refused with ``LoopRecoveryError``.
    """
    if not isinstance(evidence, dict):
        raise LoopRecoveryError("evidence must be a dict")
    for key in EVIDENCE_KEYS:
        val = evidence.get(key)
        if not isinstance(val, int) or isinstance(val, bool) or val < 0:
            raise LoopRecoveryError("evidence %r must be a non-negative int"
                                    % key)
    if evidence["unchanged"] > evidence["probes"]:
        raise LoopRecoveryError("unchanged exceeds probes")
    if not isinstance(limit, int) or isinstance(limit, bool) or limit < 1:
        raise LoopRecoveryError("limit must be a positive int")
    if not isinstance(identity, dict):
        raise LoopRecoveryError("identity must be a dict")
    for key in REQUIRED_IDENTITY:
        val = identity.get(key)
        if not isinstance(val, str) or not val:
            raise LoopRecoveryError("identity %r must be a non-empty string"
                                    % key)
    text = "\n".join([
        "%s %s" % (identity["package"], identity["checkpoint"]),
        "probes=%d value=%d limit=%d unchanged=%d" % (
            evidence["probes"], evidence["value"], evidence["limit"],
            evidence["unchanged"]),
        "status=stalled compact-replacement",
        "source=reproduced-identical-probes"])
    data = text.encode("utf-8")
    if len(data) > limit:
        raise LoopRecoveryError("compact checkpoint exceeds %d bytes" % limit)
    if data.decode("utf-8") != text:
        raise LoopRecoveryError("compact checkpoint is not valid UTF-8")
    return {"text": text, "bytes": len(data), "utf8": True,
            "identity": {k: identity[k] for k in REQUIRED_IDENTITY},
            "counts": {k: evidence[k] for k in EVIDENCE_KEYS},
            "within_limit": True}


def attempt_recovery(log, tracker, request):
    """Bounded policy: one verified idempotent recovery, then HOLD."""
    if not isinstance(request, dict):
        raise LoopRecoveryError("request must be a dict")
    for key in ("op_id", "recorded", "proof"):
        if key not in request:
            raise LoopRecoveryError("malformed recovery request")
    op_id = request["op_id"]
    _require_op_id(op_id)
    recorded = request["recorded"]
    if not isinstance(recorded, dict) or not all(
            isinstance(recorded.get(k), str) and recorded.get(k)
            for k in ("head", "owner")):
        raise LoopRecoveryError("recorded head/owner must be non-empty strings")
    for receipt in log.receipts(RECOVERY_ACTION):
        if receipt["op_id"] == op_id:
            return {"status": "recovered", "reason": "idempotent-replay",
                    "op_id": op_id, "replayed": True, "seq": receipt["seq"]}
    proof = request["proof"]
    if not isinstance(proof, dict) or any(k not in proof for k in PROOF_FIELDS):
        return {"status": "hold", "reason": "missing-proof", "op_id": op_id,
                "replayed": False}
    if not isinstance(proof["idle"], bool) or not all(
            isinstance(proof[k], str) and proof[k] for k in ("head", "owner")):
        raise LoopRecoveryError("invalid proof")
    proposal = request.get("proposal")
    if proposal is not None:
        if not isinstance(proposal, dict) or not isinstance(
                proposal.get("text"), str) or not isinstance(
                proposal.get("bytes"), int):
            raise LoopRecoveryError("invalid proposal")
    if not proof["idle"]:
        return {"status": "hold", "reason": "not-idle", "op_id": op_id,
                "replayed": False}
    if proof["head"] != recorded["head"]:
        return {"status": "hold", "reason": "head-changed", "op_id": op_id,
                "replayed": False}
    if proof["owner"] != recorded["owner"]:
        return {"status": "hold", "reason": "owner-changed", "op_id": op_id,
                "replayed": False}
    if log.unconfirmed():
        return {"status": "hold", "reason": "unconfirmed-write", "op_id": op_id,
                "replayed": False}
    if log.receipts(RECOVERY_ACTION):
        return {"status": "hold", "reason": "recurrence", "op_id": op_id,
                "replayed": False}
    if tracker.last is None or tracker.last["status"] != "stalled":
        return {"status": "hold", "reason": "no-stall", "op_id": op_id,
                "replayed": False}
    payload = {"head": proof["head"], "owner": proof["owner"],
               "proposal_bytes": proposal["bytes"] if proposal else None}
    receipt = log.record(op_id, RECOVERY_ACTION, payload,
                         {"status": "recovered"}, True)
    return {"status": "recovered", "reason": "verified", "op_id": op_id,
            "replayed": False, "seq": receipt["seq"]}