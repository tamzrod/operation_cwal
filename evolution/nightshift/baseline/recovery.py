"""Offline recovery decisions for Night Shift C03 interrupted attempts.

Pure decision functions only. The publication budget is reserved before
any phase runs and work is split only at durable boundaries. A registered
attempt with one draft is modelled explicitly: the verdict either allows
resuming that attempt in place or stops for review with explicit reasons.
Nothing here infers that a publication happened, touches Git, writes
files, mutates its inputs or uses the network; the module imports no
dependencies and every verdict can be replayed offline.
"""

from __future__ import annotations

TRUSTED_REMOTE = "https://github.com/tamzrod/operation_cwal.git"
MAX_RETRIES = 3
PUBLICATION_COST = 64
CLEAN_EFFECT = "none"

_REVIEW_EFFECTS = {
    "write-unconfirmed": "unconfirmed write effect",
    "stale-evidence": "stale evidence effect",
    "conflict": "conflicting effects",
}

_STR_FIELDS = ("attempt", "effect", "upstream", "remote")
_INT_FIELDS = ("retries", "queued_inputs")
_BOOL_FIELDS = ("receipts_verified", "byte_match", "exclusive_writer",
                "settled_idle", "summary_ok")


class RecoveryError(ValueError):
    """Raised when an observation, budget or phase list is malformed."""


def _require(observation):
    """Validate one observation mapping; return it unchanged."""
    if not isinstance(observation, dict):
        raise RecoveryError("observation is not a mapping")
    for name in _STR_FIELDS + _INT_FIELDS + _BOOL_FIELDS:
        if name not in observation:
            raise RecoveryError("observation is missing " + name)
    for name in _STR_FIELDS:
        if not isinstance(observation[name], str):
            raise RecoveryError(name + " is not a string")
    for name in _INT_FIELDS:
        value = observation[name]
        if not isinstance(value, int) or isinstance(value, bool) or value < 0:
            raise RecoveryError(name + " is not a non-negative int")
    for name in _BOOL_FIELDS:
        if not isinstance(observation[name], bool):
            raise RecoveryError(name + " is not a bool")
    registration = observation.get("registration")
    if (not isinstance(registration, dict)
            or not isinstance(registration.get("attempt"), str)
            or not isinstance(registration.get("upstream"), str)
            or not isinstance(registration.get("published"), bool)):
        raise RecoveryError("registration is malformed")
    drafts = observation.get("drafts")
    if not isinstance(drafts, list) or any(not isinstance(d, str) for d in drafts):
        raise RecoveryError("drafts is not a list of names")
    return observation


def reserve(budget, cost):
    """Reserve cost from budget and return the remaining budget.

    Raising keeps the caller from starting a phase it cannot afford to
    publish. Neither argument is mutated.
    """
    for name, value in (("budget", budget), ("cost", cost)):
        if not isinstance(value, int) or isinstance(value, bool) or value < 0:
            raise RecoveryError(name + " is not a non-negative int")
    if cost > budget:
        raise RecoveryError("publication budget exhausted")
    return budget - cost


def plan(phases, budget):
    """Split phases into publishable slices, reserving the publication cost first.

    Each slice costs PUBLICATION_COST plus its phase costs and must fit the
    budget. A slice may only end at a durable boundary: closing a slice
    before a phase whose predecessor is not durable is refused, and a phase
    that does not fit the budget even alone is refused. Returns the list of
    slices, each a list of phase names; inputs are not mutated.
    """
    if not isinstance(phases, list) or not phases:
        raise RecoveryError("phases is not a non-empty list")
    for index, phase in enumerate(phases):
        if (not isinstance(phase, dict)
                or not isinstance(phase.get("name"), str)
                or not isinstance(phase.get("durable"), bool)
                or not isinstance(phase.get("cost"), int)
                or isinstance(phase.get("cost"), bool)
                or phase.get("cost") < 0):
            raise RecoveryError("phase %d is malformed" % index)
    reserve(budget, PUBLICATION_COST)  # publication is reserved before phases
    slices, current, used = [], [], PUBLICATION_COST
    for index, phase in enumerate(phases):
        if used + phase["cost"] > budget:
            if not current:
                raise RecoveryError("phase %d does not fit the budget" % index)
            if not current[-1]["durable"]:
                raise RecoveryError(
                    "cannot split before phase %d at a non-durable boundary"
                    % index)
            slices.append(current)
            current, used = [], PUBLICATION_COST
        current.append(phase)
        used += phase["cost"]
    slices.append(current)
    return [[phase["name"] for phase in group] for group in slices]


def _effect_reason(effect):
    return _REVIEW_EFFECTS.get(effect, "unknown effect %r" % effect)


def decide(observation, budget):
    """Return one bounded recovery verdict for a registered attempt.

    The publication budget is reserved before the phase decision. The
    verdict is 'proceed' (resume the registered attempt in place) or
    'review' (stop for independent review) with explicit reasons. Attempt
    identity and counters are echoed unchanged; the verdict never claims
    that a publication happened and never mutates its inputs.
    """
    _require(observation)
    reasons = []
    try:
        reserve(budget, PUBLICATION_COST)
    except RecoveryError:
        reasons.append("publication budget exhausted before the phase")
    if observation["effect"] != CLEAN_EFFECT:
        reasons.append(_effect_reason(observation["effect"]))
    if not observation["receipts_verified"]:
        reasons.append("receipts are not verified")
    if not observation["byte_match"]:
        reasons.append("evidence bytes do not match")
    registration = observation["registration"]
    if (registration["attempt"] != observation["attempt"]
            or registration["upstream"] != observation["upstream"]):
        reasons.append("registration is not exact")
    if observation["remote"] != TRUSTED_REMOTE:
        reasons.append("remote is not the trusted one")
    if not observation["exclusive_writer"]:
        reasons.append("no exclusive writer")
    if not observation["settled_idle"]:
        reasons.append("worker is not settled idle")
    if observation["queued_inputs"] != 0:
        reasons.append("queued inputs are present")
    if observation["retries"] >= MAX_RETRIES:
        reasons.append("retry limit of %d reached" % MAX_RETRIES)
    if not observation["summary_ok"]:
        if observation["settled_idle"]:
            reasons.append("failed summary masked by idle success")
        else:
            reasons.append("summary failed")
    drafts = observation["drafts"]
    if not registration["published"]:
        if drafts:
            reasons.append("drafts exist before the registration is published")
        else:
            reasons.append("registration is not published")
    elif len(drafts) > 1:
        reasons.append("multiple drafts conflict")
    elif not drafts and not (observation["receipts_verified"]
                             and observation["byte_match"]):
        reasons.append("registered attempt has no draft and no completion evidence")
    decision = "review" if reasons else "proceed"
    return {"decision": decision, "reasons": reasons,
            "attempt": observation["attempt"],
            "retries": observation["retries"]}
