# V3-P001-R7-VERIFIED-CONTEXT-PAYLOAD

Package: V3-P001
Parent: R7 (Selective context and ICC intelligence)
Status: COMPLETE
Created: CP91
Completed: CP91
Authority: CP59 autonomous execution + post-CP79 deterministic bootstrap requirement
Attempt count: 1
Failed attempts: 0
Current attempt: CP91-ATTEMPT-1
Split depth: 3

## Objective

Make the bootstrap context payload a verified reference set instead of an unconditional hardcoded list. A READY packet must not point at missing, empty, or unsafe context references. This is the bounded targeted-retrieval prerequisite for R7: references are validated on disk before being exposed; loading them into model context remains a separate, unclaimed step.

## Scope and acceptance

**In scope:**
- Add a deterministic `assembleBootstrapContextPayload` helper used by `Bootstrap` Phase 8.
- Validate each reference (state, handoff, CURRENT task record, roadmap): exists, is a regular file, non-empty.
- Reject unsafe CURRENT task identifiers (path traversal) before constructing the task path.
- Include observed byte sizes so the payload reports measured reference size, not just a claim.
- Fail closed with a precise BLOCKED reason when a reference is unavailable.

**Out of scope:**
- Reading/loading reference bodies into the packet or claiming they occupy model context.
- Physical cache-reuse claims, live sessions or model launches.
- READY/BLOCKED policy changes beyond the payload prerequisite.
- Independent integration validation, main/PR/merge/force, permission escalation.

## Dependencies

- `Bootstrap` Phase 8 in `runtime/v3/bootstrap.go`.
- Existing state/handoff/task/roadmap paths.

## Implementation

- `runtime/v3/bootstrap.go`
  - Phase 8 now calls `assembleBootstrapContextPayload` instead of emitting unconditional paths.
  - Added `bootstrapTaskIDPattern` (alphanumeric first character; no path separators) to reject traversal in CURRENT task identifiers.
  - Added `assembleBootstrapContextPayload`: validates each of state, handoff, CURRENT task record and roadmap as an existing non-empty regular file; reports path plus observed byte size; returns a precise error otherwise.
- `runtime/v3/bootstrap_context_payload_test.go` (new)
  - All-present payload with measured sizes and no embedded bodies.
  - Missing task record, empty handoff, directory reference, and unsafe task IDs.

## Acceptance evidence

- Focused race run: 5/5 pass (1.013s).
- Full race suite: `runtime/v3` 6.267s; `cmd/cwal-runtime` 7.205s; pass.
- `go vet ./...` clean.
- No reference body content is embedded; only path and byte size are reported.

## Next action

Continue autonomous acceptance-driven corrections under the existing roadmap. Remaining R7 work includes actual selective load/unload and ICC retrieval with measured correctness/cost; keep claims separate from reference validation.
