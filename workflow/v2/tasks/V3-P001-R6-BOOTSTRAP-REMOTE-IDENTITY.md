# V3-P001-R6-BOOTSTRAP-REMOTE-IDENTITY

Package: V3-P001
Parent: R6 (corrective bootstrap integration)
Status: COMPLETE
Created: CP97
Authority: CP59 autonomous execution + post-CP79 deterministic bootstrap requirement
Attempt count: 1
Failed attempts: 0
Current attempt: CP97-ATTEMPT-1 (COMPLETE)
Split depth: 3

## Objective

Bootstrap repository identity must be correct for every supported Git remote form. The previous slash-splitting parser attached the host to the owner for scp-like SSH remotes (`git@github.com:tamzrod/operation_cwal.git` became `git@github.com:tamzrod/operation_cwal`) and mis-handled other URL shapes, so the packet's repository field could be wrong.

## Scope and acceptance

**In scope:**
- Parse owner/repository from scheme URLs, scp-like SSH remotes, credentialed URLs, trailing slashes, `.git` suffixes, and plain paths.
- Reject empty or path-less remotes with a precise error.
- Deterministic table-driven tests.

**Out of scope:**
- Changing branch/upstream identity policy, READY policy, or thresholds.
- Live sessions, model launches, cache reuse claims.
- Independent integration validation, main/PR/merge/force, permission escalation.

## Acceptance evidence

- `runtime/v3/bootstrap.go`: added `parseBootstrapRepositoryName` and used it in `resolveRepositoryIdentity`.
- `runtime/v3/bootstrap_remote_url_test.go` (new): 11 remote forms including valid and invalid cases.
- Full race-enabled suite and `go vet` clean.
- No live sessions, model launches, independent-gate bypass, or self-certification.

## Next action

Checkpoint CP97 published; continue autonomous acceptance-driven corrections under the existing roadmap.
