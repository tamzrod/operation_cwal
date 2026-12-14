# V3-P001-R6-BOOTSTRAP-FIXTURE-INJECTION

Package: V3-P001
Parent: R6 (corrective bootstrap integration)
Status: COMPLETE
Created: CP96
Authority: CP59 autonomous execution + post-CP79 deterministic bootstrap requirement
Attempt count: 1
Failed attempts: 0
Current attempt: CP96-ATTEMPT-1 (COMPLETE)
Split depth: 3

## Objective

The roadmap requires deterministic fixture tests for clean synchronized state, dirty/divergent or unavailable repository, inconsistent authority, and missing context. The existing fixture tests duplicated bootstrap logic with their own helpers and never exercised the production path. Bootstrap now accepts an injected command source so fixtures drive the real production phases.

## Scope and acceptance

**In scope:**
- Add a `bootstrapCommandRunner` seam used by production Git and state reads.
- Keep `Bootstrap` as the production entry point using the exec-backed runner.
- Exercise the production bootstrap path with deterministic fixtures.
- Cover READY and BLOCKED cases: clean synchronized, dirty, diverged, reconciliation unavailable, missing repository, unresolvable upstream, branch mismatch, missing state, package mismatch, missing CURRENT, unknown/insufficient authority, and missing context reference.
- Assert unavailable telemetry and unverified capacity stay explicit UNKNOWN.

**Out of scope:**
- Changing READY policy, thresholds, attribution, or capacity verification.
- Live sessions, model launches, cache reuse claims.
- Independent integration validation, main/PR/merge/force, permission escalation.

## Acceptance evidence

- `runtime/v3/bootstrap.go`: production command seam and internal `bootstrapWithRunner`; `Bootstrap` delegates with `execBootstrapCommandRunner`.
- `runtime/v3/bootstrap_production_fixture_test.go` (new): production READY fixture plus 12 BLOCKED fixtures.
- `runtime/v3/bootstrap_git_status_test.go`: updated for the injected runner.
- Full race-enabled suite and `go vet` clean.
- No live sessions, model launches, independent-gate bypass, or self-certification.

## Next action

Checkpoint CP96 published; continue autonomous acceptance-driven corrections under the existing roadmap.
