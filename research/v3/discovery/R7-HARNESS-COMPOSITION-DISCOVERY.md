# OpenCode v2.2.5 Prompt/Request Composition Discovery

**Date:** 2026-12-14  
**Source:** `/tmp/opencode/cp54a/upstream/` (commit 9bbb8ce18c80f099e0e448775f59d965ead40a21, tag v2.2.5)  
**Task:** V3-P001-R7-HARNESS-REQUEST-COMPOSITION  

## Executive Summary

OpenCode v2.2.5 provides a **structured prompt composition pipeline** through the SessionContext and SessionModelRequest services. The architecture supports logical composition of system prompts, instructions, and message history, but does **not expose arbitrary KV-cache mutation or physical cache control APIs**.

## Discovered Composition Architecture

### 1. Two-Phase Context Resolution

**SessionContext Interface** (`packages/core/src/session/context.ts:50-68`):
```typescript
interface Interface {
  select: (sessionID) => Effect<Selection>  // Phase 1: Fix session, agent, instructions, tools
  load: (selection) => Effect<Loaded>        // Phase 2: Add model and active history
}
```

**Selection** contains:
- `session`: SessionSchema.Info
- `agent`: Agent.Selection & { info: Agent.Info }
- `instructions`: Instructions.List (ordered from most to least shared)
- `tools`: Tool.Snapshot

**Loaded** adds:
- `model`: SessionRunnerModel.Resolved
- `initial`: ReadonlyArray<Instructions.Rendered>
- `messages`: ReadonlyArray<SessionMessage.Info>

### 2. Instruction Ordering Strategy

**Critical finding** (`context.ts:152-163`):
```typescript
// Ordered from most to least shared across sessions so the baseline stays a reusable
// prompt-cache prefix: user-level catalog and guidance, then project instructions, then
// the date and environment, which vary by day and directory.
instructions: Instructions.combine([
  CodeModeInstructions.make(loaded.tools.codeModeCatalog),
  loaded.mcp,
  loaded.references,
  loaded.skills,
  loaded.discovery,
  loaded.builtins,
  loaded.entries,
])
```

**Implication:** OpenCode already implements **cache-friendly instruction ordering** by placing stable, reusable content first and volatile content last. This aligns with R7.4's "stable operational prefix" hypothesis.

### 3. Base Transcript Construction

**SessionModelRequest.baseTranscript()** (`model-request.ts:101-124`):
```typescript
export const baseTranscript = (input: {
  agent: Agent.Info
  model: SessionRunnerModel.Resolved
  tools: Tool.Snapshot
  initial: ReadonlyArray<Instructions.Rendered>
  messages: ReadonlyArray<SessionMessage.Info>
}) => ({
  providerMetadataKey,
  system: [
    SystemPart.make(agent.system || SessionSystemPrompt.make(toolNames)),
    { ...SystemPart.make(Instructions.join(initial)), metadata: { experimental: { instructions: initial } } },
  ].filter(part => part.text.length > 0),
  messages: toLLMMessages(messages, model.ref, providerMetadataKey),
})
```

**Structure:**
- **System parts:** Agent system prompt + rendered instructions (with experimental metadata)
- **Messages:** Converted from SessionMessage.Info via `toLLMMessages()`

### 4. Request Generation Flow

**SessionGenerate.generate()** (`generate.ts:26-67`):
```typescript
const context = yield* SessionContext.Service
const selection = yield* context.select(session.id)
const model = yield* context.resolveModel(selection.session)
const history = yield* SessionHistory.preview(db, session.id, instructions, model.ref)
const transcript = SessionModelRequest.baseTranscript({
  agent: selection.agent.info,
  model,
  tools: selection.tools,
  initial: history.initial,
  messages: history.messages,
})
const prepared = yield* context.request.generate({
  session, agent, model, tools,
  system: transcript.system,
  messages: [...transcript.messages, Message.user(prompt)],
})
const response = yield* llm.generate(prepared.request, prepared.options)
```

### 5. History Loading

**SessionHistory.entriesForRunner()** (`history.ts`):
- Loads initial instructions (rendered)
- Loads message entries for the session
- Returns `{ initial: Instructions.Rendered[], entries: SessionMessage.Info[] }`

## Supported Composition Capabilities

### ✅ Logical Composition
- **System prompt assembly:** Agent system + instructions + tools
- **Message history:** Full session history with instruction updates
- **Instruction ordering:** Cache-friendly stable-to-volatile ordering
- **Tool integration:** Tool definitions included in system prompt

### ✅ Request Preparation
- **Model resolution:** Provider/model/variant selection
- **Output limit fitting:** Automatic adjustment based on input tokens and context window
- **Media handling:** Image resizing, unsupported media replacement
- **Retry logic:** Model retry with exponential backoff

### ❌ NOT Supported (Explicit Absence)
- **Arbitrary KV-cache mutation:** No API for in-place cache surgery
- **Physical cache control:** No explicit cache eviction/pinning APIs
- **Partial message replacement:** No API for replacing individual messages in history
- **Cross-session cache transfer:** No mechanism to share physical cache state
- **Custom prompt assembly:** No hook to inject arbitrary content into middle of transcript

## Integration Opportunities with Working-Set Management

### 1. Instruction Delta Tracking
**Opportunity:** Track which instructions change between working-set snapshots and map to OpenCode's instruction ordering.

**Implementation:**
- Working-set entries with `type: "instruction"` can be tracked for ADD/REMOVE/REPLACE
- Map to OpenCode's `Instructions.combine()` ordering
- Validate that logical changes align with actual system prompt changes

### 2. Message History Validation
**Opportunity:** Verify that working-set message deltas correspond to actual history changes.

**Implementation:**
- Compare working-set message entries with `SessionHistory.entriesForRunner()` output
- Detect discrepancies between logical planning and actual history
- Report UNKNOWN when history API is unavailable

### 3. Cache-Friendly Ordering Validation
**Opportunity:** Validate that working-set composition respects OpenCode's cache-friendly ordering.

**Implementation:**
- Check that stable operational content appears before volatile project content
- Verify instruction ordering matches OpenCode's strategy
- Report violations as warnings, not blockers

## Deterministic Fixture Strategy

### Fixture 1: Instruction Composition
```go
// Test that working-set instruction deltas map to OpenCode instruction ordering
func TestInstructionCompositionMapping(t *testing.T) {
    // Create working set with instructions in stable-to-volatile order
    // Verify mapping to Instructions.combine() ordering
    // Assert cache-friendly prefix preservation
}
```

### Fixture 2: History Validation
```go
// Test that working-set message deltas match actual history
func TestHistoryDeltaValidation(t *testing.T) {
    // Create prior and desired working sets with message changes
    // Compute delta plan
    // Validate against expected history entries
    // Report discrepancies
}
```

### Fixture 3: Unsupported Operation Detection
```go
// Test that unsupported cache operations are explicitly rejected
func TestUnsupportedCacheOperations(t *testing.T) {
    // Attempt to request KV-cache mutation
    // Assert explicit UNSUPPORTED error
    // Verify no silent fallback or assumption
}
```

## Conclusion

OpenCode v2.2.5 provides **structured logical composition** but **no physical cache control**. The existing instruction ordering strategy is already cache-friendly. Integration with working-set management should focus on:

1. **Validating logical deltas** against actual composition
2. **Respecting existing ordering** rather than imposing new strategies
3. **Explicitly reporting unsupported operations** rather than assuming capabilities
4. **Using deterministic fixtures** to validate integration without live models

The absence of arbitrary cache mutation APIs is **not a blocker**; it's an explicit boundary that should be documented and respected. Working-set management remains valid for logical planning regardless of physical cache support.