# Checkpoint 53B: Token Accounting Semantics Calibration (bounded)

**Date:** 2026-12-13
**Package:** V3-P001
**Task:** V3-P001-R6 (CP53B sub-slice)
**Status:** CP53B_BLOCKED_CALIBRATION — evidence published, awaiting external review
**Scope:** Bounded telemetry calibration only, per owner authorization after CP53A external review PASS. Maximum five diagnostic tool calls after mandatory initialization. No SQLite schema rediscovery, no historical session-message enumeration, no runtime implementation, no model trials, no architecture or roadmap changes.

## Question under test

1. Does persisted `tokens.input` exclude cached input?
2. Are `tokens.cache.read` and `tokens.cache.write` disjoint from `tokens.input`?

## Execution accounting

- Diagnostic tool calls used: **5 of 5** (mandatory initialization excluded).
  1. Locate installed CLI, resolve real path, read version.
  2. Inspect installed package layout for shipped sources.
  3. Inspect `bin/`, `node_modules/`, `package.json`, runtime cache layout.
  4. Locate BigMoe configuration and provider package.
  5. Extract BigMoe provider block plus bundled usage-normalization fragments from the installed binary.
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

## Findings

- **F1 (VERIFIED, SDK layer):** At the normalization layer, cached input is a subset of the inclusive input total, with a computed exclusive `noCache` remainder and a separate `cacheRead`. The `noCache`/`cacheRead` split is disjoint **at that layer**.
- **F2 (UNVERIFIED, decisive):** Whether OpenCode persists `tokens.input` as `noCache` or as `total` was **not captured**. No fragment of the persisted-message assignment (`tokens:{input:...,cache:{read:...,write:...}}`) was obtained within the bound.
- **F3 (UNVERIFIED):** The `@opencode/ai/providers/openai-compatible` Chat Completions conversion for BigMoe (raw `prompt_tokens` / `prompt_tokens_details.cached_tokens`) was **not captured**. Disjointness for the actual BigMoe path is therefore not established, and whether `cache.write` is ever populated there is unknown.
- **F4 (consistency only):** `input=15` beside `cache.read=49634` is *consistent* with `input = noCache`, and would be inconsistent with `input = total` (which would be ≥ 49649). Consistency is not verification; no formula is certified.
- **F5 (scope distinction):** The counters are produced in the provider `finish` event with final usage and are persisted per assistant message. They are **completed-request telemetry**. They do not represent live in-flight occupancy, and they are not a pre-request occupancy measurement for the next prompt. The sample's write timing relative to read (freshness) remains unverified.

## Blocker (precise)

Verification requires two bounded extraction targets from the installed v2.2.5 binary (or upstream source at tag v2.2.5):

- **(a)** the OpenCode message-construction assignment that persists `tokens.input`, `tokens.cache.read`, `tokens.cache.write`;
- **(b)** the `openai-compatible` provider's usage conversion (`prompt_tokens`, `prompt_tokens_details.cached_tokens` → `inputTokens.total/noCache/cacheRead`).

Neither was reached because the authorized five-call diagnostic budget was consumed locating the compiled installation and identifying the provider integration. No further diagnostic calls were made beyond the bound.

## Fail-closed status (preserved)

- `tokens.input` semantics: **UNKNOWN**
- `cache.read` / `cache.write` disjointness from `input`: **UNKNOWN**
- `49649` prompt-occupancy certification: **NOT CERTIFIED**
- R4 context-budget enforcement continues to reject unverified telemetry (`HasVerifiedOccupancy` false → explicit UNKNOWN error). No estimation or formula change was introduced.
- Live and pre-request occupancy remain **UNKNOWN**; only completed-request telemetry is observed.

## Boundaries preserved

- Documentation only; no runtime implementation, no model trials, no child launches, no session interruption
- No SQLite schema rediscovery or historical session-message enumeration
- No telemetry/schema query repetition
- 20K target, single writer, owner-managed session lifecycle, V2 ICC, frozen research acceptance unchanged
- Independent review gate retained; ARMED_AUTONOMOUS preserved; no main/PR/merge/force, no permission escalation, no roadmap changes

## Next action

External review of this CP53B calibration evidence. If the review accepts the blocker, authorize **one** bounded follow-up slice (≤3 diagnostic calls) targeting (a) and (b) above, or supply upstream OpenCode source at v2.2.5. Until then, do not certify `tokens.input` semantics, do not certify 49649 as prompt occupancy, and do not resume R6 trials.
