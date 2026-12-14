# V3-P001-R6-BOOTSTRAP-GIT-FAIL-CLOSED

Package: V3-P001
Parent: R6 (corrective bootstrap integration)
Status: COMPLETE
Created: CP94
Authority: CP59 autonomous execution + post-CP79 deterministic bootstrap requirement
Attempt count: 1
Failed attempts: 0
Current attempt: CP94-ATTEMPT-1 (COMPLETE)
Split depth: 3

## Objective

Bootstrap reconciliation must fail closed when the upstream comparison cannot be performed. `checkBootstrapGitStatus` treated every `git rev-list` error as "no upstream configured", so a resolved-but-unusable upstream or a repository error could be reported as a clean synchronized checkout. It also silently ignored malformed reconciliation output.

## Scope and acceptance

**In scope:**
- Compare against the upstream ref already verified by bootstrap instead of re-reading `@{upstream}`.
- Skip reconciliation only when the resolved upstream is empty (valid local-only work).
- Return an error for a failed or malformed comparison so `Bootstrap` emits BLOCKED.
- Deterministic temporary-repository tests for local-only, synchronized, ahead, behind, dirty, and unresolvable upstream.

**Out of scope:**
- Changing branch/upstream identity policy, READY policy, or budget thresholds.
- Live sessions, model launches, cache reuse claims.
- Independent integration validation, main/PR/merge/force, permission escalation.

## Acceptance evidence

- `runtime/v3/bootstrap.go`: `checkBootstrapGitStatus(upstream string)` uses `git rev-list ... <upstream>...HEAD`, returns explicit errors on failure or malformed output, and is called with the verified upstream.
- `runtime/v3/bootstrap_git_status_test.go` (new): six temporary-repository scenarios pass.
- Full race-enabled suite and `go vet` clean.
- No live sessions, model launches, independent-gate bypass, or self-certification.

## Next action

Checkpoint CP94 published; continue autonomous acceptance-driven corrections under the existing roadmap.
