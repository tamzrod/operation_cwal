# V3-P001-R6-BOOTSTRAP-IDENTITY-VERIFICATION

Package: V3-P001
Parent: R6 (corrective bootstrap integration)
Status: COMPLETE
Created: CP92
Completed: CP92
Authority: CP59 autonomous execution + post-CP79 deterministic bootstrap requirement
Attempt count: 1
Failed attempts: 0
Current attempt: CP92-ATTEMPT-1
Split depth: 3

## Objective

Make the bootstrap packet report verified repository identity. The packet currently sets `Upstream` from configuration without resolving the actual upstream, and it does not reject a branch or upstream mismatch. A READY packet must reflect evidence rather than the requested configuration.

## Scope and acceptance

**In scope:**
- Resolve the actual upstream ref (`git rev-parse --abbrev-ref --symbolic-full-name @{upstream}`).
- Fail closed when the actual branch differs from the configured branch.
- Fail closed when a configured trusted upstream cannot be resolved or does not match the actual upstream.
- Report the resolved upstream in the packet, not the configured string.
- Allow local-only work when no trusted upstream is configured.
- Deterministic unit tests for the identity comparison.

**Out of scope:**
- Changing reconciliation/fast-forward policy or writing Git state.
- Live sessions, model launches, cache reuse claims.
- Independent integration validation, main/PR/merge/force, permission escalation.

## Implementation

- `runtime/v3/bootstrap.go`
  - Added `resolveBootstrapUpstream` using `git rev-parse --abbrev-ref --symbolic-full-name @{upstream}`.
  - Added `validateBootstrapIdentity` comparing verified branch/upstream with configuration.
  - `Bootstrap` now resolves the actual upstream before Git reconciliation, blocks on a configured-but-unresolvable upstream, blocks on branch/upstream mismatch, and reports the resolved upstream instead of the configured string.
- `runtime/v3/bootstrap_identity_test.go` (new)
  - Table-driven identity cases plus nil-input guards.

## Acceptance evidence

- Focused race run: all identity subtests pass (1.012s).
- Full race suite: `runtime/v3` 6.240s; `cmd/cwal-runtime` 7.208s; pass.
- `go vet ./...` clean.
- Local-only work remains allowed when no trusted upstream is configured; no Git state is written.

## Next action

Continue autonomous acceptance-driven corrections under the existing roadmap.
