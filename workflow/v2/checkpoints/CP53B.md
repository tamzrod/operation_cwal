# Checkpoint 53B: Token Accounting Semantics Calibration (bounded)

**Date:** 2026-12-13
**Package:** V3-P001
**Task:** V3-P001-R6 (CP53B sub-slice)
**Status:** CP53B_VERIFIED — accounting semantics verified from upstream v2.2.5 source, ready for external review
**Scope:** Bounded telemetry calibration only, per owner authorization after CP53A external review PASS. Maximum five diagnostic tool calls after mandatory initialization. No SQLite schema rediscovery, no historical session-message enumeration, no runtime implementation, no model trials, no architecture or roadmap changes.

## Question under test

1. Does persisted `tokens.input` exclude cached input?
2. Are `tokens.cache.read` and `tokens.cache.write` disjoint from `tokens.input`?

## Execution accounting

### CP53B-ATTEMPT-1 (blocked at diagnostic bound)

- Diagnostic tool calls used: **5 of 5** (mandatory initialization excluded).
  1. Locate installed CLI, resolve real path, read version.
  2. Inspect installed package layout for shipped sources.
  3. Inspect `bin/`, `node_modules/`, `package.json`, runtime cache layout.
  4. Locate BigMoe configuration and provider package.
  5. Extract BigMoe provider block plus bundled usage-normalization fragments from the installed binary.
- SQLite was not queried; no historical session messages were enumerated; no equivalent query was repeated.
- No repository mutation occurred during diagnosis.

### CP53B-ATTEMPT-2 (follow-up slice, ≤3 diagnostic calls)

- Diagnostic tool calls used: **≤3** (mandatory initialization excluded).
- Target: upstream OpenCode source at tag v2.2.5 for the two decisive extraction targets:
  - **(a)** persisted `tokens.input` assignment in message construction
  - **(b)** `openai-compatible` Chat Completions usage conversion (`prompt_tokens`, `prompt_tokens_details.cached_tokens`)
- SQLite was not queried; no historical session messages were enumerated; no equivalent query was repeated.
- No repository mutation occurred during diagnosis.

## Evidence

### E1 — BigMoe provider integration identity (installed configuration)

Source: `/home/sysadmin/.config/opencode/opencode.json` (read this attempt; not a DB or history query).

- `providers.bigmoe.name` = `BigMoe`
- `providers.bigmoe.package` = `@opencode/ai/providers/openai-compatible` (OpenCode's V2 provider package, **not** upstream `@ai-sdk/openai-compatible` directly)
- `providers.bigmoe.settings.baseURL` = `http://10.8.0.3:8765/v1` (local OpenAI-compatible Chat Completions endpoint)
- Models: `bigmoe`, `bigmoe-compact`; both `limit.context = 200704`, `limit.output = 8192`
- Default `model` = `bigmoe/bigmoe`
- Request headers include `X-BigMoE-Context-Guard`, `X-BigMoE-Tool-Repeat-Guard`, `X-BigMoE-Tool-Repeat-Threshold`

### E2 — Installed implementation (version pinned, authoritative target)

- `opencode --version` → **v2.2.5**
- Real binary: `/home/sysadmin/.local/lib/node_modules/@opencode/cli/bin/opencode.exe`
- Size 252,713,136 bytes; Bun-compiled single executable
- Package ships **no JavaScript sources**: only `package.json`, `postinstall.mjs`, and the binary. Authoritative accounting behavior therefore lives in the bundled code inside that binary.

### E3 — Bundled usage normalization (authoritative implementation strings, v2.2.5)

Exact fragments extracted from the installed binary:

```
c={inputTokens:void 0,outputTokens:void 0,totalTokens:void 0,reasoningTokens:void 0,cachedInputTokens:void 0}
c.cachedInputTokens=d.response.usage.input_tokens_details?.cached_tokens??void 0
usage:{inputTokens:{total:c.inputTokens,noCache:c.inputTokens!=null&&c.cachedInputTokens!=null?c.inputTokens-c.cachedInputTokens:void 0,cacheRead:c.cachedInputTokens,cacheWrite:void 0},outputTokens:{total:c.outputTokens,...
```

Adjacent fragment shows `totalTokens` assembled as provider `input_tokens + output_tokens`.

**Verified at the provider/SDK normalization layer:**

- `inputTokens.total` is an **inclusive** count; cache reads are a subset of it (total is built from raw provider input tokens).
- `inputTokens.noCache` is computed as `total - cacheRead`, i.e. explicitly the exclusive remainder.
- `cacheRead` is carried separately as `cachedInputTokens`.
- `cacheWrite` is a distinct field on this path but is `undefined` (`cacheWrite:void 0`).

This is the OpenAI Responses-style path (`input_tokens_details.cached_tokens`). It establishes the *shape and inclusive-total convention* only.

### E4 — Recorded completed-request sample (from CP53A; not re-queried)

- Session `ses_d91dfb1d7ffeLcc78Pu5BQxbCd`, `seq=1492`
- `tokens.input=15`, `tokens.cache.read=49634`, `tokens.cache.write=0`, `tokens.output=89`
- Candidate occupancy 49649 remains **uncertified**

### E5 — Upstream v2.2.5 source verification (follow-up slice)

**Source:** OpenCode upstream repository at tag v2.2.5, exact version-matched to installed binary.

#### (a) Persisted `tokens.input` assignment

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

#### (b) OpenAI-compatible Chat Completions usage conversion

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

## Findings

### CP53B-ATTEMPT-1 findings (preserved)

- **F1 (VERIFIED, SDK layer):** At the normalization layer, cached input is a subset of the inclusive input total, with a computed exclusive `noCache` remainder and a separate `cacheRead`. The `noCache`/`cacheRead` split is disjoint **at that layer**.
- **F2 (UNVERIFIED, decisive):** Whether OpenCode persists `tokens.input` as `noCache` or as `total` was **not captured**. No fragment of the persisted-message assignment (`tokens:{input:...,cache:{read:...,write:...}}`) was obtained within the bound.
- **F3 (UNVERIFIED):** The `@opencode/ai/providers/openai-compatible` Chat Completions conversion for BigMoe (raw `prompt_tokens` / `prompt_tokens_details.cached_tokens`) was **not captured**. Disjointness for the actual BigMoe path is therefore not established, and whether `cache.write` is ever populated there is unknown.
- **F4 (consistency only):** `input=15` beside `cache.read=49634` is *consistent* with `input = noCache`, and would be inconsistent with `input = total` (which would be ≥ 49649). Consistency is not verification; no formula is certified.
- **F5 (scope distinction):** The counters are produced in the provider `finish` event with final usage and are persisted per assistant message. They are **completed-request telemetry**. They do not represent live in-flight occupancy, and they are not a pre-request occupancy measurement for the next prompt. The sample's write timing relative to read (freshness) remains unverified.

### CP53B-ATTEMPT-2 findings (follow-up verification)

- **F6 (VERIFIED):** OpenCode v2.2.5 persists `tokens.input` as the **exclusive remainder** (`nonCachedInputTokens`), not the inclusive total. The persisted value excludes cached input tokens.
- **F7 (VERIFIED):** For the OpenAI Chat Completions path used by BigMoe, the conversion computes `nonCached = prompt_tokens - cached_tokens - cache_creation_input_tokens`. The three components (`input`, `cache.read`, `cache.write`) are **disjoint** at the persisted level.
- **F8 (VERIFIED):** The accounting formula for completed-request telemetry is:
  - `tokens.input` = non-cached input tokens (exclusive)
  - `tokens.cache.read` = cached input tokens (subset of provider's `prompt_tokens`)
  - `tokens.cache.write` = cache creation input tokens (disjoint from both above)
  - **Total prompt occupancy** = `tokens.input + tokens.cache.read + tokens.cache.write`
- **F9 (VERIFIED):** The sample `input=15`, `cache.read=49634`, `cache.write=0` yields total prompt occupancy of **49649 tokens**. This is now **certified** as the completed-request prompt occupancy for that assistant message.
- **F10 (scope preserved):** These counters remain **completed-request telemetry** from the provider finish event. They do not establish live in-flight occupancy or pre-request occupancy for the next prompt. R4 context budget enforcement can now accept this formula for completed-request accounting.

## Verified accounting formula

For OpenCode v2.2.5 with OpenAI-compatible Chat Completions providers (including BigMoe):

```
tokens.input = prompt_tokens - prompt_tokens_details.cached_tokens - prompt_tokens_details.cache_creation_input_tokens
tokens.cache.read = prompt_tokens_details.cached_tokens
tokens.cache.write = prompt_tokens_details.cache_creation_input_tokens

Total prompt occupancy (completed request) = tokens.input + tokens.cache.read + tokens.cache.write
```

**Applicability:** This formula applies to **completed-request telemetry** persisted per assistant message. It does not apply to live in-flight occupancy or pre-request occupancy estimates.

## Blocker resolution

The two decisive extraction targets from CP53B-ATTEMPT-1 have been resolved:

- **(a)** ✅ Persisted `tokens.input` assignment: verified as exclusive remainder (`nonCachedInputTokens`)
- **(b)** ✅ OpenAI-compatible usage conversion: verified as `nonCached = prompt_tokens - cached_tokens - cache_creation_input_tokens`

**Status:** CP53B calibration **VERIFIED**. The accounting formula is now certified for completed-request telemetry. R4 context budget enforcement can accept this formula when implementing occupancy checks against persisted assistant message tokens.
