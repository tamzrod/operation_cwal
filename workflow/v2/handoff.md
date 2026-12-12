# CWAL V2 Handoff
Package ID: V3-P001
Checkpoint: 28
Date: 2026-12-12

Owner authorized runtime-first roadmap, ARMED_AUTONOMOUS. Active: planning/V3-RUNTIME-FIRST-ROADMAP.md. CP26 preserved at 589a05ae34b7721c90e912f6d7d2a8518b3da8a0; RL-P1 suspended, zero eligible trials, independent fixture/evaluator review retained for R6. Findings: research/v3/learning/CP27-RUNTIME-FINDINGS.md.

**CP28 Progress:**
- R0 accepted: baseline pinned, evidence ledger classified, local evidence preservation recorded (four untracked artifacts verified), bounded inventory completed, no stale trial sessions (one running session identified as current owner interactive session via verified native CLI command `opencode api GET /api/session/active`)
- Runtime integration notes created at research/v3/runtime-integration-notes.md documenting verified OpenCode API access method and Go toolchain availability
- R1 promoted: deterministic state and authority controller in Go; task record defined at workflow/v2/tasks/V3-P001-R1.md with table-driven state transitions, fail-closed authority validation, CP26 blocked regression test, single writer enforcement, and context budget interface (enforcement deferred to R4)

**CURRENT V3-P001-R1:** Implement Go module structure and deterministic state machine under runtime/v3/. Begin with state definitions and table-driven transition logic. Add authority validation with fail-closed behavior. Write regression test for CP26 blocked scenario. Verify single writer enforcement. Define context budget interface without enforcement (R4 scope). No agent-launched model sessions, no service restart, no unrelated interruption. One writer, 20K context target, owner-managed fresh boundaries. Publish coherent significant progress atomically and verify remote once; continue armed within gates. Resume with operation cwal.
