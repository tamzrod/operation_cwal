"""Standalone C03 phase planner (E01 replacement for baseline.recovery.plan).

Pure decision functions only. The publication budget is reserved before any
phase runs and work is split only at durable boundaries. A phase that does
not fit the budget even alone in a fresh slice is refused instead of opening
an oversized slice. Nothing here touches Git, writes files, mutates its
inputs or uses the network; the module imports no dependencies.
"""

from __future__ import annotations

PUBLICATION_COST = 64


class RecoveryError(ValueError):
    """Raised when a phase list, budget or split point is malformed."""


def _require_int(name, value):
    if not isinstance(value, int) or isinstance(value, bool) or value < 0:
        raise RecoveryError(name + " is not a non-negative int")


def reserve(budget, cost):
    """Reserve cost from budget and return the remaining budget.

    Raising keeps the caller from starting a phase it cannot afford to
    publish. Neither argument is mutated.
    """
    _require_int("budget", budget)
    _require_int("cost", cost)
    if cost > budget:
        raise RecoveryError("publication budget exhausted")
    return budget - cost


def plan(phases, budget):
    """Split phases into publishable slices, reserving the publication cost first.

    Each slice costs PUBLICATION_COST plus its phase costs and must fit the
    budget, both before any split and after every split: a phase that does
    not fit even alone in a fresh slice is refused instead of opening an
    oversized slice. A slice may only end at a durable boundary: closing a
    slice before a phase whose predecessor is not durable is refused. Order
    is preserved, every phase appears exactly once and inputs are not
    mutated. Returns the list of slices, each a list of phase names.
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
            # The phase overflows the current slice. It must still fit in a
            # fresh slice carrying only the publication reserve, otherwise no
            # valid plan exists and an oversized slice must not be returned.
            if PUBLICATION_COST + phase["cost"] > budget:
                raise RecoveryError("phase %d does not fit the budget" % index)
            if current and not current[-1]["durable"]:
                raise RecoveryError(
                    "cannot split before phase %d at a non-durable boundary"
                    % index)
            if current:
                slices.append(current)
                current, used = [], PUBLICATION_COST
        current.append(phase)
        used += phase["cost"]
    slices.append(current)
    return [[phase["name"] for phase in group] for group in slices]
