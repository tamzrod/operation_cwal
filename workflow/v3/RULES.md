# CWAL V3 — consolidated proven rules

Consolidated at CP203 (L07) from findings L01–L06 (CP197–CP202). Every rule below is retained only because it was reproduced with matched controls and is enforced by current code plus a regression test. Unfounded changes are rejected in the final section. This ledger is derived guidance; state.md remains sole execution authority and Git owns facts.

## Runtime rules

R1 — Status vocabulary alignment (L01-F2, CP197/CP198). Governance CURRENT status must use the runtime executable vocabulary {PROMOTED, IN_PROGRESS}; package-level TASK_IN_PROGRESS is preserved at package level only. Enforced by `executableStatuses` (eligible_task_selector.go) and pinned by bootstrap_status_vocabulary_test.go (READY/BLOCKED matched controls).

R2 — Fixtures age persisted state, not in-memory copies (L03-F1, CP199). ResumeInterruptedWork reloads from the store; aging only an in-memory LastUpdatedAt yields a vacuous fixture. Enforced by TestBoundedContinuation_ResumeInterruptedWork (BLOCKED + quiescence blocker) and TestBoundedContinuation_ResumeInterruptedWork_QuiescentApproved (persisted aged record, Success path).

R3 — Same-category REPLACE is charged net (L04-F1, CP200). The planning loop frees the prior entry's cost from its category before charging the replacement; replace-fits scenarios are checked against net usage. Enforced by `checkBudgetForReplace` (budget_aware_planner.go) and TestBudgetAwarePlanner_ReplaceNetAccounting with retained-prior matched controls.

R4 — Never slice a fingerprint without bounds checking; fail closed (L04-F2, CP200). Short stored fingerprints must produce an explicit mismatch error, never a panic. Enforced by `fingerprintPrefix` (working_set.go) across all four validators; stale marking preserved.

R5 — Terminal attempt statuses are immutable under the store lock (L05-F1, CP201). All MarkAttempt* delegate to one transition helper requiring IN_PROGRESS; terminal transitions are rejected with no mutation, so replay and failure-history overwrite cannot corrupt a closed record. Enforced by `transitionAttemptStatus` (attempt_provenance.go) and TestProvenanceStore_FinalizationTerminalImmutable.

R6 — Mutations apply to the reloaded durable record, never a stale caller snapshot (L05-F2, CP201). Finalization reloads durable state, mirrors onto the caller, and rejects finalization of unregistered records with no durable file created. Enforced by attempt_provenance.go and TestProvenanceStore_FinalizationReloadsDurable / TestProvenanceStore_FinalizationRequiresRegisteredAttempt.

R7 — Remote verification queries exact ref names and fails closed on ambiguity (L06-F1, CP202). ls-remote patterns match remote ref names; a tracking-style "origin/<branch>" pattern matches no ref. Push results display "origin/<branch>" but verification uses the exact "refs/heads/<branch>" with exact ref-field matching. Enforced by checkpoint_transition.go and TestVerifyRemoteSHA_ExactRefResolvesPushedCommit / TestVerifyRemoteSHA_TrackingStylePatternFailsClosed / TestTransitionCheckpoint_EndToEndLocalBareRemote.

R8 — Fingerprint keys resolve as recorded; absolute keys are used directly (L03-F2, CP204). RecordFileFingerprint stores keys verbatim and bounded_continuation.go may record absolute InputFiles paths; DetectAttributableWork joins workingDir only for relative keys, so an unchanged absolute-keyed file is attributable work, never a deletion. Enforced by attempt_provenance.go and TestProvenanceStore_DetectAttributableWork_AbsolutePathKey with relative-key matched control.

R9 — Active-attempt listing fails closed on corrupted records (L05-F3, CP204). ListActiveAttempts returns a specific error naming the corrupted attempt instead of silently skipping it, consistent with the authoritative writer-exclusion scan activeAttemptForPackageTask; exclusion evidence can never be hidden by a listing API. Enforced by attempt_provenance.go and TestProvenanceStore_ListActiveAttempts_FailsClosedOnCorruptedRecord with clean-store matched control.

R10 — Narrative learning ledgers resolve to the final attempt ID's ordinal (L05-F4, CP205). extractCheckpointIdentity parses a governance narrative Attempt ledger only under the learning CURRENT task, taking the ordinal from the final well-formed V3-ROAD-002 attempt ID and never from free-text numbers; malformed ledgers and non-learning narratives fail closed. Enforced by checkpoint_consistency.go (learning-ledger branch) and pinned by learning_publication_test.go (TestExtractCheckpointIdentity_LearningLedger* matched controls) plus the real-state probe at CP205.

## Methodology rules

M1 — Matched controls are mandatory (L01-F1 lesson, CP197/CP198). Every defect reproduction includes a control pinning the corrected behavior; a fixture that passes on either branch is not evidence.

M2 — Register before mutation; probe outside the checkout. Attempt registration commits precede any mutation; measurement probes run in modules outside the repository checkout (L03–L06 pattern).

M3 — No artificial failure; clean results are valid; unknown stays UNKNOWN. A defect that does not reproduce is recorded as such and never manufactured (roadmap inner loop, applied CP197–CP202).

## Rejected changes (unsupported)

- L03-F3 UpdateProgress stub removal: documented no-op with zero callers/tests; removal is cosmetic without demonstrated harm. Rejected.
- L04-F3 caching of whole-set validation re-reads: would weaken fail-closed staleness detection; inherent design tradeoff, no defect. Rejected.
- L04-F4 LoadEntry provisional simple check: planner enforces both categories against config; no demonstrated defect. Rejected.
- L06 PrepareCheckpointTransition dead branch (git status computed, unused): cosmetic only, no behavioral defect. Rejected as unsupported change.

## Promoted backlog (dispositioned)

- L05-F4: dispositioned at CP205 (L09) — reconciled against the a04f17b learning-ledger parsing and retained as correct; see R10.
- Publication-guard Go coverage: delivered at CP205 (L09) — eight LearningPublication tests plus four learning-ledger parser tests with matched controls in runtime/v3/learning_publication_test.go.

L03-F2 and L05-F3 were dispositioned at CP204 (both reproduced with matched controls and corrected; see R8/R9). The eligible backlog is exhausted; successor L10 closure assessment.