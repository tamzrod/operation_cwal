# CWAL V2 Handoff
Package ID: V3-P001
Checkpoint: 53
Date: 2026-12-13

Execution: ARMED_AUTONOMOUS
CURRENT: V3-P001-R6
Status: CP53B_BLOCKED_CALIBRATION
Active roadmap: planning/V3-RUNTIME-FIRST-ROADMAP.md
CP52 baseline: 5df92e8 (CP52 fail-closed context budget correction published)
CP53 baseline: e074df5 (CP53A evidence and failure accounting published; CP53A external review PASS)
Owner authorized CP53B as a bounded telemetry calibration task only. CP53 prior handoff preserved in Git.

## CP53B — bounded token accounting calibration — BLOCKED at diagnostic bound

**Authorization:** CP53A external review PASS. CP53B limited to determining the token accounting semantics of the installed OpenCode and BigMoe provider integration, with a maximum of five diagnostic tool calls after mandatory initialization; no SQLite schema rediscovery, no historical session-message enumeration, no repeated equivalent queries, no runtime implementation, no model trials, no architecture or roadmap changes.

### Execution accounting

- Diagnostic tool calls: **5 of 5** used, all distinct; no SQLite query; no historical session enumeration; no repository mutation during diagnosis.
- Budget was consumed locating the compiled installation and provider integration before the decisive mapping could be extracted.

### Verified implementation evidence

- **Provider integration (installed config):** `providers.bigmoe.package = @opencode/ai/providers/openai-compatible`; `baseURL = http://10.8.0.3:8765/v1`; models `bigmoe`, `bigmoe-compact` with `limit.context = 200704`; default model `bigmoe/bigmoe`.
- **Installed version:** OpenCode **v2.2.5**, a 252 MB Bun-compiled binary at `~/.local/lib/node_modules/@opencode/cli/bin/opencode.exe`, with **no shipped JS sources**.
- **Bundled normalization (authoritative, v2.2.5):** `inputTokens.total` is inclusive; `noCache = total - cacheRead`; `cacheRead` is separate; `cacheWrite` exists but is `undefined` on the observed Responses-style path (`input_tokens_details.cached_tokens`). This establishes the SDK-layer convention only.

### Not verified — decisive gap

- The OpenCode message-construction assignment that persists `tokens.input` / `tokens.cache.read` / `tokens.cache.write` was **not captured**.
- The `openai-compatible` Chat Completions conversion used by BigMoe (`prompt_tokens`, `prompt_tokens_details.cached_tokens`) was **not captured**.

Therefore `tokens.input` exclusion of cached input, `cache.read`/`cache.write` disjointness from `input`, `49649` occupancy, and telemetry freshness all remain **fail-closed UNKNOWN**. The sample `input=15`, `cache.read=49634` is consistent with an exclusive `input`, but consistency is not verification.

### Completed-request vs live/pre-request occupancy

The counters are emitted in the provider `finish` event with final usage and persisted per assistant message: they are **completed-request telemetry**. They do not establish live in-flight occupancy or the prompt occupancy of the next request. R4 continues to reject unverified occupancy.

### Blocker for follow-up authorization

Two bounded extraction targets, either from the installed v2.2.5 binary or upstream source at tag v2.2.5: **(a)** the persisted message `tokens` assignment; **(b)** the `openai-compatible` usage conversion. Full detail in `workflow/v2/checkpoints/CP53B.md`.

## CP53A evidence checkpoint — COMPLETE (published at e074df5)

Recorded the owner-provided SQLite telemetry evidence and preserved both interrupted CP53 attempts. No runtime implementation, new prompt-occupancy telemetry discovery, model trials, historical Git investigation, or roadmap changes.

### Recorded evidence (owner-provided; not re-discovered)

- Database: `~/.local/share/opencode/opencode.db` (OpenCode v2.2.5)
- Table: `session_message` (columns `id`, `session_id`, `type`, `seq`, `data`)
- Assistant message JSON fields: `$.tokens.input`, `$.tokens.cache.read`, `$.tokens.cache.write`, `$.tokens.output`
- Source sample: session `ses_d91dfb1d7ffeLcc78Pu5BQxbCd`, `seq=1492`
- Values: `input=15`, `cache.read=49634`, `cache.write=0`, `output=89`
- Candidate occupancy: **49649 tokens** (`15 + 49634 + 0`; output excluded)
- **Unverified:** provider token accounting semantics and telemetry freshness. The occupancy formula is **not certified**.

### Prior CP53 attempts and failure accounting

- **CP53-ATTEMPT-1 FAILED:** repeated per-message SQLite telemetry queries (222 shell calls, no edits) instead of bounded schema inspection. Interrupted with no durable repository change; its verified sample is retained above.
- **CP53-ATTEMPT-2 FAILED:** after the owner supplied the evidence, repeated historical Git-log inspection (79 shell calls, no edits) instead of documentation edits. Interrupted with no state/task/handoff update.
- Per-task failed attempts: **4** (2 prior + 2 CP53). Threshold: **3**.

### Decomposition at threshold

- **CP53A** evidence and failure-accounting record — **COMPLETE** (published at e074df5; external review PASS).
- **CP53B** accounting-semantics calibration — **EXECUTED under owner authorization, BLOCKED at the five-diagnostic-call bound** with a precise blocker published at `workflow/v2/checkpoints/CP53B.md`.
- R6 parent remains not accepted; no trial approval.

### Scope boundaries maintained

- 20K target and warning threshold preserved
- Single writer and owner-managed session lifecycle preserved
- V2 ICC and frozen research acceptance unchanged
- Independent review gate retained
- No live trial, live interrupt, model launch, permission escalation, main/PR/merge/force operations, or roadmap changes

## Next exact action

External review of the CP53B calibration evidence and blocker. Do not certify `tokens.input` semantics, cache disjointness, or `49649` as prompt occupancy. If the blocker is accepted, authorize one bounded follow-up slice (≤3 diagnostic calls) targeting the persisted `tokens` assignment and the `openai-compatible` usage conversion, or supply upstream OpenCode source at v2.2.5. No R6 trial approval until accounting semantics are verified. Read only the R6 task record and CP53B evidence. Resume with `operation cwal` alone for the next authorized bounded action.

Preserve 20K target, one writer, owner-managed session lifecycle, V2 ICC, frozen research acceptance, and independent review gate. No live trial, live interrupt, child launch, permission escalation, main/PR/merge/force operations. No changes to the roadmap.
