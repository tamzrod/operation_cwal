# CWAL V2 Handoff
Package ID: V3-P001
Checkpoint: 56
Date: 2026-12-13
Execution: ARMED_AUTONOMOUS
CURRENT: V3-P001-R6
Status: CP54B_COMPLETE
Active roadmap: planning/V3-RUNTIME-FIRST-ROADMAP.md
Baseline: 1c9af540ff29433d092adc2071e85ef285b719b9
Prior CP55/CP54/CP53B handoff and evidence retained in Git at baseline, workflow/v2/checkpoints/CP55.md, workflow/v2/checkpoints/CP54.md and workflow/v2/checkpoints/CP53B.md.

## CP54 — owner-authorized autonomous continuation

Owner explicitly rearmed on 2026-12-13 after stopping session ses_d914435c4ffenpJUkldauF5iwZ. This CP54 authority supersedes earlier slice-only stopping instructions, not independent validation or safety gates. Ordinary engineering changes, focused tests and coherent non-force publication to v3-preparation are authorized within the active roadmap. No model trials, child launches, live interruption tests, unrelated session controls, permission escalation, main/PR/merge/force, or changes to frozen criteria. Preserve 20K target, 16K warning, single writer, owner-managed fresh sessions and existing supervised bounds. No certification from the rearm itself.

Execute CP54A: resolve immutable upstream provenance and actual BigMoe accounting path for CP53B using targeted evidence; do not repeat schema discovery or historical audits. If verified, checkpoint and autonomously promote CP54B (completed-request telemetry integration and deterministic tests), then continue eligible in-scope runtime corrections under PLAN/EXECUTE. If unavailable, record precise blocker, retain UNKNOWN and stop unless a genuinely independent authorized correction can proceed. No routine external review after ordinary successful slices; mandatory independent research/readiness gates remain binding.

### Reduced work units (parent V3-P001-R6, depth 2)

- CP54A CURRENT, attempt CP54A-1: verify or refute the two reported source excerpts against immutable version-matched source and actual provider usage mapping. Acceptance: exact source repository, commit, path, relevant code and applicability; distinguish completed-request data from live/pre-request occupancy. A precise unavailable-evidence blocker is not acceptance. Existing CP53 schema/sample evidence is reused.
- CP54B QUEUED, dependent on CP54A: implement session-attributed completed-request telemetry in the existing adapter, with explicit freshness, missing/invalid counter handling, deterministic tests and 16K/20K warning/trip semantics appropriate to delayed feedback. Do not treat historical completed requests as verified current/pre-request occupancy. Preserve fail-closed unknown for unsupported enforcement. No live trials.
- Subsequent eligible corrections: elaborate only when promoted under PLAN.md, against existing roadmap acceptance. No parent acceptance from child completion. R4 telemetry work supports R6 provider-accounting evidence and readiness; evaluator correction, fixture isolation, original matched trials, independent verification and all other parent criteria remain pending where not verified.

Failure accounting: retain four prior failures and record the newly stopped loop once (parent total five, threshold three). No counter reset. Meaningful decomposition isolates source provenance from code changes; no identical retry. Apply existing threshold/depth rules to future failures. Read only current authority and necessary evidence; unchanged overlapping read ranges are not new progress. Checkpoint and continue on ordinary success; stop at genuine blockers, mandatory role/readiness gates, resource bounds or completion. No additional human acknowledgement per ordinary checkpoint.

CP53B publication accepted as evidence of reported findings, not independently certified source provenance. Candidate 49,649 remains conditional until CP54A verifies the mapping. Historical records below are retained evidence, not current instructions.

## CP55 — CP54A immutable upstream provenance verified

Immutable identity: repository `https://github.com/anomalyco/opencode`, tag `v2.2.5`, commit `9bbb8ce18c80f099e0e448775f59d965ead40a21`. Exact paths, source excerpts, persistence chain, BigMoe route and applicability are recorded in `workflow/v2/checkpoints/CP55.md`.

CP53B's literal excerpts are **refuted** (standalone `tokens()` function, wrong cache-write field name, omitted cached-token fallbacks and zero clamp). Their semantic conclusion is **verified**: persisted `tokens.input = nonCachedInputTokens`; `nonCached = max(0, prompt_tokens - (cached + cacheWrite))`; `tokens.input`, `cache.read` and `cache.write` are disjoint. BigMoe's OpenAI-compatible route reuses `OpenAIChat.protocol` end-to-end. Persistence occurs only on provider finish, so this is **completed-request telemetry**, not live or pre-request occupancy. Sample 15 + 49634 + 0 = 49649 is certified for completed-request accounting only. CP54A accepted; CP54B promoted.

## CP56 — CP54B completed-request telemetry complete

Implemented session-attributed completed-request telemetry in `runtime/v3/completed_request_telemetry.go` and added the optional parsed token field to `runtime/v3/opencode_adapter.go`. Details and evidence are in `workflow/v2/checkpoints/CP56.md`.

- Pointer counters distinguish missing from zero; missing/negative/malformed counters fail explicitly.
- Latest completed assistant message only; streaming/interrupted messages ignored.
- 60s default freshness bound, injectable clock; future timestamps are not fresh.
- Occupancy = `tokens.input + tokens.cache.read + tokens.cache.write`.
- Fresh telemetry yields verified/warning/trip at 16K/20K; stale telemetry is non-enforceable and never claimed as current/pre-request occupancy.
- `GetSessionContextOccupancy` remains fail-closed UNKNOWN for live/pre-request occupancy.
- Deterministic fake-runner tests and the full race-enabled suite pass. No live trials or model launches.
- R6 parent is not accepted. Evaluator correction, fixture isolation, matched trials and independent verification remain mandatory role/readiness gates.

## Next exact action
CP54A and CP54B are complete and published. Stop at the mandatory R6 readiness/role gate: independent evaluator review, fixture isolation review, matched live trials and independent verification are not authorized to be self-certified or bypassed. Resume with `operation cwal` only after the owner supplies independent review/trial authorization or promotes a genuinely independent in-scope correction under PLAN.md. Preserve completed-request telemetry as delayed feedback, never as current/pre-request occupancy.

Resume with operation cwal alone. Follow remote-first reconciliation. No routine confirmation.
