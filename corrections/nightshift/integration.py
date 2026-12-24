"""Offline integration of the C01 lookup, C02 evaluator and C03 decisions.

Combines the three isolated Night Shift correction units over matched,
disposable synthetic fixtures. Pure and offline: standard library only,
no network, no Git, no subprocess, no host access, no registration, no
publication and no mutation of its inputs. Each C03 call reserves its own
publication cost under its own contract; the integration never merges or
doubles those budgets. The combined verdict is evidence only: it never
claims live acceptance, and independent decision is required before any
live use.
"""

from __future__ import annotations

import copy

import lookup as c01
import recovery as c03
import summary as c02

PROCEED = "proceed"
REVIEW = "review"

MISSING_EVIDENCE = "missing or prefix-only evidence"
AMBIGUOUS_EVIDENCE = "ambiguous evidence"
INVALID_ID = "invalid attempt id"
UNREADABLE_FIXTURE = "unreadable fixture"
MALFORMED_FIXTURE = "malformed fixture encoding"
BOUND_EXCEEDED = "result bound exceeded"
LOOKUP_REFUSED = "lookup refused"

FIDELITY_FAILED = "summary fidelity failed"
PLAN_REFUSED = "phase plan refused"

NOTE = ("Offline bounded combination of C01 lookup, C02 evaluator and C03 "
        "decisions over disposable synthetic fixtures only. Verdict is "
        "evidence, never live acceptance; independent decision is required "
        "before any live use.")

# Fixed lookup failure messages mapped to review reasons. Only the
# ambiguous message carries a count; every other message is fixed by C01.
_LOOKUP_REASONS = {
    "missing or prefix-only id": MISSING_EVIDENCE,
    "invalid attempt id": INVALID_ID,
    "unreadable fixture": UNREADABLE_FIXTURE,
    "malformed utf-8": MALFORMED_FIXTURE,
    "result bound exceeded": BOUND_EXCEEDED,
}


def find_evidence(path, attempt_id, chunk_size=c01.DEFAULT_CHUNK,
                  radius=c01.DEFAULT_RADIUS):
    """C01 bounded lookup with a fixed review vocabulary.

    Returns {"found": True, "result": ...} or {"found": False, "reason":
    ...}. The result obeys the C01 byte ceiling including its metadata;
    ambiguity fails closed instead of guessing a match.
    """
    try:
        result = c01.lookup(path, attempt_id,
                            chunk_size=chunk_size, radius=radius)
    except c01.LedgerLookupError as exc:
        message = str(exc)
        if message.startswith("ambiguous"):
            reason = AMBIGUOUS_EVIDENCE
        else:
            reason = _LOOKUP_REASONS.get(message, LOOKUP_REFUSED)
        return {"found": False, "reason": reason}
    return {"found": True, "result": result}


def evaluate_fidelity(samples, cap=c02.CAP):
    """C02 evaluation with a fixed failure vocabulary.

    Returns {"faithful": True, "report": ...} or {"faithful": False,
    "error": ...}. A report is faithful only when every matched pair is.
    """
    try:
        report = c02.evaluate(samples, cap)
    except c02.SampleError as exc:
        return {"faithful": False, "error": FIDELITY_FAILED,
                "detail": str(exc)}
    unfaithful = [c["fixture"] for c in report["comparisons"]
                  if not c["faithful"]]
    if unfaithful:
        return {"faithful": False, "error": FIDELITY_FAILED,
                "unfaithful": unfaithful}
    return {"faithful": True, "report": report}


def phase_plan(phases, budget):
    """C03 durable-boundary splitting with a fixed failure vocabulary."""
    try:
        slices = c03.plan(phases, budget)
    except c03.RecoveryError as exc:
        return {"slices": None, "error": PLAN_REFUSED, "detail": str(exc)}
    return {"slices": slices, "error": None}


def integrate(ledger_path, attempt_id, samples, observation, budget,
              phases=None, cap=c02.CAP, chunk_size=c01.DEFAULT_CHUNK,
              radius=c01.DEFAULT_RADIUS):
    """One bounded offline verdict combining C01, C02 and C03.

    Steps, in order: bounded ledger lookup (C01), fidelity evaluation
    (C02), recovery decision (C03) and optional durable-boundary phase
    plan (C03). Inputs are deep-copied before use and never mutated; the
    attempt identity and retry counters are echoed unchanged. The verdict
    is PROCEED only when every stage is clean, otherwise REVIEW with
    explicit reasons.
    """
    observation = copy.deepcopy(observation)
    samples = copy.deepcopy(samples)
    phases = copy.deepcopy(phases)
    reasons = []

    evidence = find_evidence(ledger_path, attempt_id,
                             chunk_size=chunk_size, radius=radius)
    if not evidence["found"]:
        reasons.append(evidence["reason"])

    fidelity = evaluate_fidelity(samples, cap)
    if not fidelity["faithful"]:
        reasons.append(fidelity["error"])

    verdict = c03.decide(observation, budget)
    reasons.extend(verdict["reasons"])

    plan = phase_plan(phases, budget) if phases is not None else None
    if plan is not None:
        if plan["error"] is not None:
            reasons.append(PLAN_REFUSED)

    return {
        "decision": PROCEED if not reasons else REVIEW,
        "reasons": reasons,
        "attempt": attempt_id,
        "retries": observation["retries"],
        "evidence": evidence,
        "fidelity": fidelity,
        "phases": plan["slices"] if plan else None,
        "note": NOTE,
    }
