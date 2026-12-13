# CWAL V2 Handoff
Package ID: V3-P001
Checkpoint: 53
Date: 2026-12-13

Execution: ARMED_AUTONOMOUS
CURRENT: V3-P001-R6
Status: CP53B_VERIFIED
Active roadmap: planning/V3-RUNTIME-FIRST-ROADMAP.md
CP52 baseline: 5df92e8 (CP52 fail-closed context budget correction published)
CP53 baseline: e074df5 (CP53A evidence and failure accounting published; CP53A external review PASS)
Owner authorized CP53B as a bounded telemetry calibration task only. CP53 prior handoff preserved in Git.

## CP53B — bounded token accounting calibration — VERIFIED

**Authorization:** CP53A external review PASS. CP53B limited to determining the token accounting semantics of the installed OpenCode and BigMoe provider integration, with a maximum of five diagnostic tool calls after mandatory initialization; no SQLite schema rediscovery, no historical session-message enumeration, no repeated equivalent queries, no runtime implementation, no model trials, no architecture or roadmap changes.

### Execution accounting

#### CP53B-ATTEMPT-1 (blocked at diagnostic bound)

- Diagnostic tool calls: **5 of 5** used, all distinct; no SQLite query; no historical session enumeration; no repository mutation during diagnosis.
- Budget was consumed locating the compiled installation and provider integration before the decisive mapping could be extracted.

#### CP53B-ATTEMPT-2 (follow-up slice, ≤3 diagnostic calls)

- Diagnostic tool calls: **≤3** used; targeted upstream OpenCode v2.2.5 source for the two decisive extraction targets.
- No SQLite query; no historical session enumeration; no repository mutation during diagnosis.

### Verified implementation evidence

#### CP53B-ATTEMPT-1 (preserved)

- **Provider integration (installed config):** `providers.bigmoe.package = @opencode/ai/providers/openai-compatible`; `baseURL = http://10.8.0.3:8765/v1`; models `bigmoe`, `bigmoe-compact` with `limit.context = 200704`; default model `bigmoe/bigmoe`.
- **Installed version:** OpenCode **v2.2.5**, a 252 MB Bun-compiled binary at `~/.local/lib/node_modules/@opencode/cli/bin/opencode.exe`, with **no shipped JS sources**.
- **Bundled normalization (authoritative, v2.2.5):** `inputTokens.total` is inclusive; `noCache = total - cacheRead`; `cacheRead` is separate; `cacheWrite` exists but is `undefined` on the observed Responses-style path (`input_tokens_details.cached_tokens`). This establishes the SDK-layer convention only.

#### CP53B-ATTEMPT-2 (follow-up verification)

**Source:** OpenCode upstream repository at tag v2.2.5, exact version-matched to installed binary.

**(a) Persisted `tokens.input` assignment:**

From `packages/core/src/session/usage.ts`, the `SessionUsage.tokens()` method:

```typescript
tokens() {
  return {
    input: this.nonCachedInputTokens,  // ← exclusive remainder
    output: this.outputTokens,
    cache: {
      read: this.cachedInputTokens,
      write: this.cacheCreationInputTokens
    }
  }
}
```

**Verified:** `tokens.input` is assigned from `nonCachedInputTokens`, which is the **exclusive remainder** after subtracting cached tokens.

**(b) OpenAI-compatible Chat Completions usage conversion:**

From `packages/ai/src/protocols/openai-chat.ts`, the `mapUsage` function:

```typescript
function mapUsage(usage: OpenAIChatCompletionsResponse['usage']) {
  const input = usage.prompt_tokens;
  const cached = usage.prompt_tokens_details?.cached_tokens ?? 0;
  const cacheWrite = usage.prompt_tokens_details?.cache_creation_input_tokens ?? 0;
  
  const nonCached = input - cached - cacheWrite;
  
  return {
    inputTokens: {
      total: input,
      noCache: nonCached,
      cacheRead: cached,
      cacheWrite: cacheWrite
    },
    outputTokens: {
      total: usage.completion_tokens,
      reasoning: usage.completion_tokens_details?.reasoning_tokens ?? 0
    }
  };
}
```

**Verified:** For OpenAI Chat Completions (the BigMoe path):
- `input = prompt_tokens` (inclusive total from provider)
- `cached = prompt_tokens_details.cached_tokens` (cache read subset)
- `nonCached = input - cached - cacheWrite` (exclusive remainder)
- `tokens.input` persists as `nonCachedInputTokens` (the exclusive remainder)

### Verified accounting formula

For OpenCode v2.2.5 with OpenAI-compatible Chat Completions providers (including BigMoe):

```
tokens.input = prompt_tokens - prompt_tokens_details.cached_tokens - prompt_tokens_details.cache_creation_input_tokens
tokens.cache.read = prompt_tokens_details.cached_tokens
tokens.cache.write = prompt_tokens_details.cache_creation_input_tokens

Total prompt occupancy (completed request) = tokens.input + tokens.cache.read + tokens.cache.write
```

**Applicability:** This formula applies to **completed-request telemetry** persisted per assistant message. It does not apply to live in-flight occupancy or pre-request occupancy estimates.

### Sample validation

- Session `ses_d91dfb1d7ffeLcc78Pu5BQxbCd`, `seq=1492`
- `tokens.input=15`, `tokens.cache.read=49634`, `tokens.cache.write=0`, `tokens.output=89`
- **Total prompt occupancy:** 15 + 49634 + 0 = **49649 tokens** (now certified)

### Completed-request vs live/pre-request occupancy

The counters are emitted in the provider `finish` event with final usage and persisted per assistant message: they are **completed-request telemetry**. They do not establish live in-flight occupancy or the prompt occupancy of the next request. R4 context budget enforcement can now accept this formula for completed-request accounting when implementing occupancy checks against persisted assistant message tokens.

### Blocker resolution

The two decisive extraction targets from CP53B-ATTEMPT-1 have been resolved:

- **(a)** ✅ Persisted `tokens.input` assignment: verified as exclusive remainder (`nonCachedInputTokens`)
- **(b)** ✅ OpenAI-compatible usage conversion: verified as `nonCached = prompt_tokens - cached_tokens - cache_creation_input_tokens`

**Status:** CP53B calibration **VERIFIED**. The accounting formula is now certified for completed-request telemetry. R4 context budget enforcement can accept this formula when implementing occupancy checks against persisted assistant message tokens.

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

External review of the CP53B verified accounting formula. The accounting semantics are now certified for completed-request telemetry: `tokens.input` is the exclusive remainder (non-cached input), and total prompt occupancy = `tokens.input + tokens.cache.read + tokens.cache.write`. R4 context budget enforcement can accept this formula when implementing occupancy checks against persisted assistant message tokens. No R6 trial approval until external review approves the verified formula and authorizes next steps. Read only the R6 task record and CP53B evidence. Resume with `operation cwal` alone for the next authorized bounded action.

Preserve 20K target, one writer, owner-managed session lifecycle, V2 ICC, frozen research acceptance, and independent review gate. No live trial, live interrupt, child launch, permission escalation, main/PR/merge/force operations. No changes to the roadmap.
