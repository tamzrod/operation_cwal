# V3-P001-R6-BOOTSTRAP-PACKAGE-IDENTITY

Package: V3-P001
Parent: R6 (corrective bootstrap integration)
Status: COMPLETE
Created: CP95
Authority: CP59 autonomous execution + post-CP79 deterministic bootstrap requirement
Attempt count: 1
Failed attempts: 0
Current attempt: CP95-ATTEMPT-1 (COMPLETE)
Split depth: 3

## Objective

Bootstrap must verify that `workflow/v2/state.md` belongs to the configured package before trusting its CURRENT task, authority, or checkpoint. Previously `config.PackageID` was used for controller/adapter construction while the state's `Package ID:` header was never compared, so a packet could be assembled from another package's state.

## Scope and acceptance

**In scope:**
- Extract the state `Package ID:` value.
- Block when it is missing or does not exactly match `config.PackageID`.
- Deterministic tests for matching, mismatched, missing, empty, and whitespace values.

**Out of scope:**
- Changing branch/upstream identity policy, READY policy, or budget thresholds.
- Live sessions, model launches, cache reuse claims.
- Independent integration validation, main/PR/merge/force, permission escalation.

## Acceptance evidence

- `runtime/v3/bootstrap.go`: added `extractBootstrapPackageID` and `validateBootstrapPackageID`, invoked after state read and before CURRENT extraction.
- `runtime/v3/bootstrap_package_identity_test.go` (new): validator and extractor tables pass.
- Full race-enabled suite and `go vet` clean.
- No live sessions, model launches, independent-gate bypass, or self-certification.

## Next action

Checkpoint CP95 published; continue autonomous acceptance-driven corrections under the existing roadmap.
