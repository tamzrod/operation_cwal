# V3-P001-R6-SESSION-EXPORT-SHAPE-VERIFICATION

**Status**: TASK_IN_PROGRESS  
**Baseline**: 46136c3 (CP70)  
**Attempt**: 1  
**Created**: 2026-12-13

## Objective

Verify whether the runtime's `SessionExport`, `SessionInfo`, and `Message` structs in `runtime/v3/opencode_adapter.go` match the actual OpenCode v2.2.5 `session export` output shape, as defined by the pinned upstream schema files.

## Context

CP69 fixed a defect class where the runtime's watchdog event ingestion assumed an incorrect schema shape (legacy `{"tools":[...]}` format instead of the verified array-of-parts content). CP70 corrected unverified occupancy enforcement semantics. This task continues the bounded corrective microtask sequence by verifying another critical integration boundary: the session export envelope and message structure.

The runtime consumes session exports through `ExportSession()` in `opencode_adapter.go`, which parses JSON output from `opencode session export <id>`. The structs must match the actual wire format produced by OpenCode v2.2.5, or telemetry extraction will fail silently or produce incorrect values.

## Verification Scope

Compare runtime structs against pinned upstream schema files:
- `/tmp/opencode/cp54a/upstream/packages/schema/src/session-transfer.ts` (SessionTransfer.Data envelope)
- `/tmp/opencode/cp54a/upstream/packages/schema/src/session.ts` (Session.Info)
- `/tmp/opencode/cp54a/upstream/packages/schema/src/session-message.ts` (SessionMessage.Assistant, Base, AssistantContent)
- `/tmp/opencode/cp54a/upstream/packages/schema/src/token-usage.ts` (TokenUsage.Info)
- `/tmp/opencode/cp54a/upstream/packages/schema/src/location.ts` (Location.Ref, PublicRef)
- `/tmp/opencode/cp54a/upstream/packages/protocol/src/groups/session.ts` (PublicSessionTransfer, PublicSessionInfo)

## Expected Findings

### SessionExport envelope
Upstream `SessionTransfer.Data`:
```typescript
{
  info: Session.Info,
  messages: Schema.Array(SessionMessage.Info)
}
```

Runtime `SessionExport`:
```go
type SessionExport struct {
    Info     SessionInfo `json:"info"`
    Messages []Message   `json:"messages"`
}
```

**Status**: ✓ MATCH (envelope structure correct)

### SessionInfo fields
Upstream `Session.Info` (from session.ts lines 32-63):
- id: ID (required)
- parentID: ID (optional)
- fork: {sessionID, boundary} (optional)
- projectID: Project.ID (required)
- agent: Agent.ID (optional)
- model: Model.Ref (optional)
- cost: Money.USD (required, finite number)
- tokens: TokenUsage.Info (required)
- outcome: "succeeded"|"failed"|"interrupted" (optional, absent until terminal)
- time: {created, updated, busy?, idle?, viewed?, archived?} (required)
- title: string (optional)
- location: Location.Ref (required)
- subpath: RelativePath (optional)
- metadata: Metadata (optional)
- permissions: Permission.Ruleset (optional)
- revert: Revert (optional)

Runtime `SessionInfo`:
```go
type SessionInfo struct {
    ID        string    `json:"id"`
    ProjectID string    `json:"projectID"`
    Cost      float64   `json:"cost"`
    Tokens    TokenInfo `json:"tokens"`
    Outcome   string    `json:"outcome"`
    Time      TimeInfo  `json:"time"`
    Title     string    `json:"title"`
    Location  Location  `json:"location"`
}
```

**Status**: ✓ MATCH (subset of fields consumed by runtime; optional fields correctly omitted)

### TokenInfo structure
Upstream `TokenUsage.Info` (from token-usage.ts lines 6-14):
```typescript
{
  input: Schema.Finite,
  output: Schema.Finite,
  reasoning: Schema.Finite,
  cache: {
    read: Schema.Finite,
    write: Schema.Finite
  }
}
```

Runtime `TokenInfo`:
```go
type TokenInfo struct {
    Input     int       `json:"input"`
    Output    int       `json:"output"`
    Reasoning int       `json:"reasoning"`
    Cache     CacheInfo `json:"cache"`
}

type CacheInfo struct {
    Read  int `json:"read"`
    Write int `json:"write"`
}
```

**Status**: ✓ MATCH (all counters present, correct JSON tags)

### TimeInfo structure
Upstream `Session.Info.time` (from session.ts lines 46-55):
```typescript
{
  created: DateTimeUtcFromMillis,  // finite number (epoch millis)
  updated: DateTimeUtcFromMillis,
  busy?: DateTimeUtcFromMillis,
  idle?: DateTimeUtcFromMillis,
  viewed?: DateTimeUtcFromMillis,
  archived?: DateTimeUtcFromMillis
}
```

Runtime `TimeInfo`:
```go
type TimeInfo struct {
    Created int64 `json:"created"`
    Updated int64 `json:"updated"`
    Busy    int64 `json:"busy"`
    Idle    int64 `json:"idle"`
}
```

**Status**: ✓ MATCH (required fields present; optional busy/idle correctly typed as int64 with zero-value semantics)

### Location structure
Upstream `Location.Ref` (from location.ts lines 9-12):
```typescript
{
  directory: AbsolutePath,  // branded string
  workspaceID?: WorkspaceID
}
```

Public wire format `Location.PublicRef` (line 14-16): omits `workspaceID`.

Runtime `Location`:
```go
type Location struct {
    Directory string `json:"directory"`
}
```

**Status**: ✓ MATCH (public wire format consumed; workspaceID correctly omitted)

### Message structure
Upstream `SessionMessage.Assistant` (from session-message.ts lines 221-246):
```typescript
{
  ...Base,  // {id, metadata?, time: {created}}
  type: "assistant",
  agent: Agent.ID,
  model: Model.Ref,
  content: AssistantContent[],  // union of text/reasoning/tool
  snapshot?: {...},
  finish?: FinishReason,
  rawFinish?: string,
  native?: Native,
  cost?: Money.USD,
  tokens?: TokenUsage.Info,
  error?: SessionError.Error,
  retry?: AssistantRetry,
  time: {
    created: DateTimeUtcFromMillis,
    streamed?: DateTimeUtcFromMillis,
    completed?: DateTimeUtcFromMillis
  }
}
```

Runtime `Message`:
```go
type Message struct {
    ID      string          `json:"id"`
    Time    MessageTime     `json:"time"`
    Text    string          `json:"text,omitempty"`
    Type    string          `json:"type"`
    Content json.RawMessage `json:"content,omitempty"`
    Tokens  *MessageTokens  `json:"tokens,omitempty"`
}

type MessageTime struct {
    Created   int64 `json:"created"`
    Streamed  int64 `json:"streamed,omitempty"`
    Completed int64 `json:"completed,omitempty"`
}
```

**Status**: ⚠ PARTIAL MATCH (critical fields present, but `Text` field is non-standard)

**Analysis**:
- ✓ `id`, `type`, `time.created`, `time.streamed`, `time.completed` all match
- ✓ `content` correctly typed as `json.RawMessage` for flexible parsing of AssistantContent union
- ✓ `tokens` correctly optional pointer to `*MessageTokens` (defined in completed_request_telemetry.go)
- ⚠ `Text string` field does not exist in upstream schema; assistant messages carry text inside `content[]` array as `{type: "text", text: "..."}` objects

**Impact**: The `Text` field is never populated by the JSON unmarshaler (no matching wire field), so it remains empty. This is a dead field, not a defect. The runtime correctly extracts assistant text from `Content` via CP69's watchdog event ingestion logic.

### MessageTokens structure
Upstream `TokenUsage.Info` (same as session-level tokens):
```typescript
{
  input: Schema.Finite,
  output: Schema.Finite,
  reasoning: Schema.Finite,
  cache: {read, write}
}
```

Runtime `MessageTokens` (from completed_request_telemetry.go lines 35-40):
```go
type MessageTokens struct {
    Input     *int                `json:"input"`
    Output    *int                `json:"output"`
    Reasoning *int                `json:"reasoning"`
    Cache     *MessageCacheTokens `json:"cache"`
}

type MessageCacheTokens struct {
    Read  *int `json:"read"`
    Write *int `json:"write"`
}
```

**Status**: ✓ MATCH (pointer semantics correctly distinguish missing counters from real zeros)

## Conclusion

**VERIFIED**: The runtime's session export structs match the OpenCode v2.2.5 wire format for all fields consumed by the runtime. The envelope structure, session info fields, token counters, timing data, location context, and message structure are all correct.

The only anomaly is the unused `Text` field in the `Message` struct, which is a dead field (never populated) but does not cause defects because the runtime correctly extracts assistant text from the `Content` array via CP69's event ingestion logic.

**No corrective action required.** The session export integration boundary is sound.

## Evidence

- Upstream schema files verified at `/tmp/opencode/cp54a/upstream/packages/schema/src/` (commit 9bbb8ce18c80f099e0e448775f59d965ead40a21, tag v2.2.5)
- Runtime structs inspected at `runtime/v3/opencode_adapter.go` lines 26-86 and `runtime/v3/completed_request_telemetry.go` lines 28-40
- Field-by-field comparison completed for SessionExport, SessionInfo, TokenInfo, TimeInfo, Location, Message, MessageTime, MessageTokens

## Next Steps

Proceed to next candidate: delayed-feedback integration coverage verification (CP72).

---

**Completed**: 2026-12-13  
**Result**: VERIFIED — no defect found; session export structs match upstream schema.