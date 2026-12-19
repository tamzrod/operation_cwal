# Retire redundant handoff — priority corrective slice
Status: SPLIT_PENDING
Task: V3-P001-HANDOFF-RETIREMENT
Checkpoint: 121
Authority: CP59 and owner-approved CP117
Baseline: 966e24449a1ddf6d95c67f7a2f4878d6b868579e
Attempt: 1

Objective: remove independent handoff ownership, not optimize its narrative. State is authoritative for current task, status and registered attempt; task records contain actionable progress and unresolved obligations; ICC retrieves relevant knowledge; roadmap and Git remain authoritative for their respective facts.

First bounded action: inspect existing state/task/attempt parsing and handoff consumers in runtime/v3 and versions/v2 using targeted searches. Implement the smallest state-only continuation slice with deterministic tests; reuse existing counters and validators. Preserve CP116 task history and prior unresolved obligations, especially clean-exit finalization and independent integration. No separate handoff reconciliation engine. Existing legacy compatibility view remains until validated migration; derive it from state, never maintain narrative or duplicate truth. Attempt registration is not failure accounting.

Progress:
- Attempt 1 registered at CP117 baseline
- Inspected handoff consumers: checkpoint_consistency.go, bootstrap.go, main.go
- Implemented attempt extraction from state.md CURRENT section (supports "N" and "N (description)" formats)
- Made handoff.md optional in checkpoint consistency validation (state-only continuation supported)
- Added comprehensive test suite: TestStateOnlyContinuationWithoutHandoff, TestStateOnlyContinuationWithAttemptExtraction, TestStateOnlyContinuationWithAttemptDescription, TestStateOnlyContinuationWithStaleHandoff
- All tests pass including race detection
- Made handoff.md optional in bootstrap context assembly (state-only continuation for bootstrap)
- Added TestAssembleBootstrapContextPayload_WithoutHandoff test
- Updated error messages to distinguish required vs optional references
- Fixed related tests to match new error message format
- Full test suite with race detection passing
- Verified atomic checkpoint publication coherence
- Implementer reported completion; independent source review at CP121 rejected retirement acceptance. Corrective child: V3-P001-HANDOFF-RETIREMENT-CORRECTION

Acceptance: state-only continuation resolves current task/status/attempt; attempt 1 registered exactly once, replay does not increment, failure counters preserved; missing legacy handoff supported in candidate path, stale/conflicting legacy view cannot override state; mandatory authority and unresolved task obligations retained; unknown evidence blocks; checkpoint/remote publication and clean exit coherent. Scope runtime/v3, versions/v2 and workflow/v2 relevant files only; preserve old entry path until independent migration validation. Run focused tests and relevant race/vet on changed inputs. Continue bounded priority slices for checkpoint/bootstrap integration and independent review before ordinary R8. No live trials, launches, main/merge/force or authority expansion. No claim of completed migration from unit tests. Owner reports prior local changes discarded; verify checkout before mutation, do not discard unrelated work.
