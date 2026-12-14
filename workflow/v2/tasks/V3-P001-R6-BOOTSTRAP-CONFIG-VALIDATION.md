# V3-P001-R6-BOOTSTRAP-CONFIG-VALIDATION

Package: V3-P001
Parent: R6 (corrective bootstrap integration)
Status: COMPLETE
Created: CP93
Authority: CP59 autonomous execution + post-CP79 deterministic bootstrap requirement
Attempt count: 1
Failed attempts: 0
Current attempt: CP93-ATTEMPT-1 (COMPLETE)
Split depth: 3

## Objective

Validate `BootstrapConfig` before any work so a nil or incoherent configuration produces a precise BLOCKED packet instead of a panic or misleading budget evaluation. `Bootstrap(ctx, nil)` currently dereferences the config immediately, and zero/negative token targets silently distort the budget gate.

## Scope and acceptance

**In scope:**
- Add `validateBootstrapConfig` and call it first in `Bootstrap`.
- Reject nil config, empty package ID, non-positive target/warning tokens, and warning >= target.
- Keep local-only operation valid (no required trusted upstream).
- Deterministic tests, including a nil-config call that must not panic.

**Out of scope:**
- Changing configured defaults, READY policy, or budget thresholds.
- Live sessions, model launches, cache reuse claims.
- Independent integration validation, main/PR/merge/force, permission escalation.

## Acceptance evidence

- Table-driven config validation tests plus a nil-config production-path guard.
- Full race-enabled suite and `go vet` clean.

## Completion evidence

- `runtime/v3/bootstrap.go`: added `validateBootstrapConfig` and invoked it as Phase 0 before any Git or filesystem work. It rejects nil config, empty/whitespace package ID, non-positive target or warning tokens, and warning >= target with precise reasons.
- `runtime/v3/bootstrap_config_test.go` (new): table-driven validation cases plus a nil-config production-path guard and an invalid-config guard that runs in a non-repository temp directory, proving validation precedes Git access.
- Focused tests pass (0.007s). Full race suite passes (`runtime/v3` 7.154s, `cmd/cwal-runtime` 7.192s). `go vet ./...` clean.
- No live sessions, model launches, independent-gate bypass, or self-certification.

## Next action

Checkpoint CP93 published; continue autonomous acceptance-driven corrections under the existing roadmap.
