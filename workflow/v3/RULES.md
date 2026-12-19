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

## Methodology rules

M1 — Matched controls are mandatory (L01-F1 lesson, CP197/CP198). Every defect reproduction includes a control pinning the corrected behavior; a fixture that passes on either branch is not evidence.

M2 — Register before mutation; probe outside the checkout. Attempt registration commits precede any mutation; measurement probes run in modules outside the repository checkout (L03–L06 pattern).

M3 — No artificial failure; clean results are valid; unknown stays UNKNOWN. A defect that does not reproduce is recorded as such and never manufactured (roadmap inner loop, applied CP197–CP202).

## Rejected changes (unsupported)

- L03-F3 UpdateProgress stub removal: documented no-op with zero callers/tests; removal is cosmetic without demonstrated harm. Rejected.
- L04-F3 caching of whole-set validation re-reads: would weaken fail-closed staleness detection; inherent design tradeoff, no defect. Rejected.
- L04-F4 LoadEntry provisional simple check: planner enforces both categories against config; no demonstrated defect. Rejected.
- L06 PrepareCheckpointTransition dead branch (git status computed, unused): cosmetic only, no behavioral defect. Rejected as unsupported change.

## Promoted backlog (evidence-driven, not yet corrected)

- L03-F2: DetectAttributableWork filepath.Join misresolves absolute-path fingerprint keys (unchanged files reported deleted; no production callers outside bounded_continuation.go).
- L05-F3: ListActiveAttempts silently skips corrupted records (no production callers; authoritative exclusion scan fails closed).

Both are promoted to slice L08 for reproduction with matched controls and correct-or-reject disposition.