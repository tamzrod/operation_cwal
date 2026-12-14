# V3-P001-R6-BOOTSTRAP-BUDGET-VALIDATION

Package: V3-P001
Parent: R6 (corrective bootstrap integration)
Status: COMPLETE
Created: CP98
Authority: CP59 autonomous execution + post-CP79 deterministic bootstrap requirement
Attempt count: 1
Failed attempts: 0
Current attempt: CP98-ATTEMPT-1 (COMPLETE)
Split depth: 3

## Objective

Bootstrap budget validation must check the configured budget against verified evidence only. Two coupled gaps existed in Phase 6:

1. The separate context accounting configuration was always `DefaultContextAccountingConfig()`, so a caller-supplied project target/warning was never the value validated (or used) in Phase 6.
2. `ValidateBootstrapBudgets` always called `ValidateCombinedCapacity`, which uses `ModelLimit` even when `PhysicalCapacityVerified` is false. The default 128000/4000 values are explicitly planning placeholders (CP90), so an unverified placeholder could reject a coherent configured budget as if it were measured capacity.

## Scope and acceptance

**In scope:**
- Derive Phase 6 context accounting from the bootstrap configuration: operational budget keeps conservative defaults, project target/warning come from the caller.
- Apply the combined physical capacity check only when capacity is verified; always keep coherence checks (positive targets, warning below target, positive model limit, non-negative reserve).
- Deterministic tests for configured threshold propagation, unverified-capacity non-gating, verified-capacity gating, and the production bootstrap path with a large configured budget.

**Out of scope:**
- Changing the 20000/16000 owner thresholds, READY policy, or identity policy.
- Certifying physical capacity or measuring the engine limit.
- Live sessions, model launches, cache reuse claims, main/PR/merge/force, permission escalation.

## Acceptance evidence

- `runtime/v3/bootstrap.go`: Phase 6 uses `newBootstrapContextAccountingConfig(config)`; helper added.
- `runtime/v3/context_accounting.go`: `ValidateBootstrapBudgets` skips the combined capacity check when `PhysicalCapacityVerified` is false and documents why.
- `runtime/v3/bootstrap_context_budget_test.go` (new): 4 tests.
- Regression at baseline `fcf993c`: `TestValidateBootstrapBudgets_UnverifiedCapacityDoesNotGate` fails with `combined budget 208000 exceeds physical capacity 124000 (model limit 128000 - reserve 4000)`; it passes after the correction.
- Production-path coverage: a configured 200000/160000 budget reaches READY, carries the configured project thresholds, and reports physical capacity as explicit UNKNOWN (`-1`).
- Focused race run passes (1.056s); full race suite passes (`runtime/v3` 6.634s, `cmd/cwal-runtime` 7.176s); `go vet` clean.
- No live sessions, model launches, independent-gate bypass, or self-certification.

## Next action

Checkpoint CP98 published; continue autonomous acceptance-driven corrections under the existing roadmap.
