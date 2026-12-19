# V3-P001-R4-UNKNOWN-CAPACITY-ACCOUNTING

Package: V3-P001
Parent: R4 (Context limits and fresh-session recovery)
Status: COMPLETE
Created: CP90
Completed: CP90
Authority: CP59 autonomous execution + post-CP77 owner requirement clarification
Attempt count: 1
Failed attempts: 0
Current attempt: CP90-ATTEMPT-1
Split depth: 3

## Objective

Correct the context accounting path so unavailable operational/project attribution cannot be converted into a fabricated combined usage or inflated free physical capacity, and so the unverified placeholder model limit is not published as certified capacity. This is the bounded accounting correction required by the post-CP77 owner clarification ("explicit UNKNOWN for unavailable breakdowns", "combined physical context must fit verified limits").

## Scope and acceptance

**In scope:**
- `EvaluateContextBudget`: when either operational or project usage is UNKNOWN, report combined usage and remaining physical capacity as UNKNOWN rather than a partial sum.
- `CapacityInfo` / `GetPhysicalCapacityInfo`: expose `verified` and `status`; unverified default limits report `available_for_use` as UNKNOWN instead of certified headroom.
- Add deterministic regression tests for unknown operational, unknown project, both unknown, and unverified/verified capacity.
- Preserve measured-path behavior when both categories are known.

**Out of scope:**
- Live model trials or session launches.
- Claiming project-only occupancy from aggregate completed-request telemetry.
- Changing READY/BLOCKED bootstrap gating or current safety thresholds.
- Independent integration validation, main/PR/merge/force, permission escalation.

## Implementation

- `runtime/v3/context_accounting.go`
  - Added `UnknownUsage = -1` sentinel documented as UNKNOWN, never zero.
  - `ContextAccountingConfig.PhysicalCapacityVerified` records whether capacity was measured against the engine.
  - `EvaluateContextBudget` leaves `CombinedUsage` and `PhysicalCapacityRemaining` at UNKNOWN when either category is unknown.
  - `GetPhysicalCapacityInfo` reports `Verified`/`Status`; unverified capacity exposes `AvailableForUse = -1`.
- `runtime/v3/bootstrap.go`
  - `CapacityInfo` now carries `Verified` and `Status` so the packet cannot imply certified capacity from placeholders.
- `runtime/v3/context_accounting_test.go`
  - Verified-path capacity test sets `PhysicalCapacityVerified = true` and asserts VERIFIED status.
- `runtime/v3/context_capacity_accounting_test.go` (new)
  - 6 tests covering unknown operational/project/both, known-path guard, unverified and verified capacity.

## Regression evidence

Pre-fix arithmetic reproduced from `HEAD:runtime/v3/context_accounting.go` (CP89 baseline `900b190`):

```
operational=-1 project=-1    => combined=-2   remaining=124002
operational=-1 project=10000 => combined=9999 remaining=114001
operational=4000 project=-1  => combined=3999 remaining=120001
```

The `-1/-1` case reported 124002 tokens free against a 124000-token configured available capacity, inventing capacity from unknown data. Post-fix these cases report `-1` (UNKNOWN) for both combined usage and remaining capacity. The new tests assert exactly those values.

## Test evidence

- Focused: `go test -race -count=1 -run 'TestEvaluateContextBudget_Unknown|TestEvaluateContextBudget_BothUnknown|TestEvaluateContextBudget_KnownUsageStillComputed|TestPhysicalCapacityInfo_' -v .` → 7/7 pass (1.038s).
- Full race suite: `go test -race -count=1 ./...` → `runtime/v3` 6.485s, `cmd/cwal-runtime` 7.193s, all pass.
- `go vet ./...` clean.
- No live sessions, model launches or self-certification.

## Acceptance criteria verification

- ✅ Unknown attribution no longer fabricates combined usage or capacity.
- ✅ Unverified physical limits are explicit UNKNOWN, not certified.
- ✅ Known-usage accounting unchanged.
- ✅ Deterministic tests added and pass with race detection.
- ✅ No safety threshold, readiness gate, or publication authority changed.

## Next action

Continue autonomous acceptance-driven corrections under the existing roadmap. Next eligible work remains R7 selective context/ICC retrieval and other acceptance-critical corrective slices, elaborated and sized at the next checkpoint.
