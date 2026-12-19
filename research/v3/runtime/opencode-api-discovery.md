# OpenCode v2.2.5 API Discovery — V3-P001-R2

**Date:** 2026-12-12  
**Checkpoint:** 30  
**Role:** Runtime implementer, API discovery and verification

## Discovery Summary

OpenCode v2.2.5 provides a background service with HTTP API at `http://10.8.0.3:4096`. The CLI provides multiple interfaces for session and service management.

## Service Architecture

### Background Service
- **Status command:** `opencode service status` → returns service URL
- **Current URL:** `http://10.8.0.3:4096`
- **Management commands:**
  - `opencode service start` — Start background server
  - `opencode service restart` — Restart background server
  - `opencode service stop` — Stop background server
  - `opencode service status` — Show background server status
  - `opencode service get` — Get service configuration
  - `opencode service set` — Set service configuration
  - `opencode service unset` — Unset service configuration

### API Access
- **Direct API:** `opencode api <operation | method path...>`
- **Flags:**
  - `--data, -d` — Request body
  - `--header, -H` — Request header in name:value form
  - `--param key=value` — OpenAPI path or query parameter

### Session Management
- **List sessions:** `opencode session list`
- **Export session:** `opencode session export <session-id>`
- **Delete session:** `opencode session delete <session-id>`
- **Import session:** `opencode session import <file-or-url>`

### Server Modes
- **Standalone mode:** `opencode --standalone` — Run with private server instead of background service
- **Server connection:** `opencode --server <url>` — Connect to specific server URL
- **Serve command:** `opencode serve` — Start v2 API and web server
  - Flags: `--hostname`, `--port`, `--cors`, `--service`, `--stdio`

## Session Data Structure

Session export provides comprehensive telemetry:

```json
{
  "info": {
    "id": "ses_d9613cab8ffe8XKYFvrW2sjZJj",
    "projectID": "8e53ba577efcc59e5449f03f27c4cba79ee163d5",
    "cost": 0,
    "tokens": {
      "input": 268557,
      "output": 3955,
      "reasoning": 0,
      "cache": {
        "read": 234045,
        "write": 0
      }
    },
    "outcome": "interrupted",
    "time": {
      "created": 1797073417547,
      "updated": 1797076173882,
      "busy": 1797075890350,
      "idle": 1797076173885
    },
    "title": "P1-Trial-1",
    "location": {
      "directory": "/home/sysadmin/apps/operation_cwal_v3"
    }
  },
  "messages": [...]
}
```

### Key Telemetry Fields
- **Token counts:** input, output, reasoning, cache (read/write)
- **Timing:** created, updated, busy, idle timestamps
- **Outcome:** session completion status (e.g., "interrupted", "completed")
- **Location:** directory context

## Message Structure

Messages contain:
- **Type:** user, assistant
- **Content:** text, tool calls, files
- **Tokens:** per-message token usage
- **Timing:** created, streamed, completed timestamps
- **Agent/Model:** agent type and model information
- **Snapshot:** git state (start/end commits, files)

## Tool Call Structure

Tool calls in assistant messages include:
- **Name:** tool identifier (read, shell, glob, etc.)
- **State:** status, input, content, metadata
- **Timing:** created, ran, completed timestamps
- **Executed:** boolean flag

## API Limitations Discovered

### Authentication Required
Direct HTTP access to `http://10.8.0.3:4096/api/v2/openapi.json` returns:
```json
{"_tag":"UnauthorizedError","message":"Authentication required"}
```

The CLI handles authentication internally; direct API access requires proper credentials.

### Operation Discovery
`opencode api list` failed with "Operation not found: list" — the API does not expose a simple operation listing command.

### Web Interface
GET requests to `/session` return HTML web interface, not JSON API responses.

## Service/Process/Session/Engine Distinction

### Service
- Background HTTP server process
- Managed by `opencode service` commands
- Provides API endpoint for all operations

### Process
- Individual CLI invocations
- Can run standalone or connect to background service
- Each process has its own lifecycle

### Session
- Persistent conversation context
- Identified by unique session ID (e.g., `ses_d9613cab8ffe8XKYFvrW2sjZJj`)
- Contains message history and telemetry
- Can be exported/imported

### Engine
- Model execution engine (not directly exposed in CLI)
- Handles inference and tool execution
- Telemetry available through session export

## Quiescence Verification

Session export provides timing data for quiescence detection:
- **busy timestamp:** Last time session was actively processing
- **idle timestamp:** Last time session entered idle state
- **outcome field:** Final session status

Quiescence can be inferred when:
1. `outcome` is "completed" or "interrupted"
2. `idle` timestamp is recent and stable
3. No new messages being added

## Integration Points for R2

### Available Interfaces
1. **Session listing:** `opencode session list`
2. **Session export:** `opencode session export <id>`
3. **Service status:** `opencode service status`
4. **API requests:** `opencode api <method> <path>`

### Missing/Unknown Interfaces
1. **Active session detection:** No direct "is session active?" command
2. **Interrupt mechanism:** No explicit interrupt command discovered
3. **Event streaming:** No event subscription interface found
4. **Create session:** Session creation happens implicitly via `opencode run`
5. **Prompt interface:** Prompt provided via `--prompt` flag to `opencode run`

### Inferred Capabilities
- Sessions can be created by running `opencode run "prompt"`
- Sessions can be continued with `--session <id>` or `--continue`
- Service can be controlled via `opencode service` commands
- Telemetry available through session export

## Constraints and Safety

### Preserved Boundaries
- ✅ No autonomous model child launches
- ✅ No service restarts without authorization
- ✅ No unrelated session interruption
- ✅ Single writer enforcement maintained
- ✅ 20K context target preserved

### Unknown Telemetry
- Live event interface not discovered
- Real-time session status not directly available
- Must rely on session export for historical telemetry
- Cannot claim enforcement of unknown interfaces

## Next Steps

1. **Verify interrupt mechanism:** Test if sessions can be interrupted via API or service commands
2. **Discover create/prompt interfaces:** Document how to programmatically create and prompt sessions
3. **Map to controller:** Integrate discovered interfaces with R1 controller
4. **Write integration tests:** Test adapter without launching actual model sessions
5. **Document gaps:** Record unknown interfaces as blockers for enforcement claims

## Evidence Artifacts

- Service status: `http://10.8.0.3:4096`
- Session list: 20+ sessions available
- Session export structure: Complete telemetry available
- API authentication: Required for direct HTTP access
- CLI interfaces: Comprehensive session and service management

## Conclusion

OpenCode v2.2.5 provides robust session management and telemetry through CLI commands. The background service architecture separates service lifecycle from session lifecycle. Direct API access requires authentication handled by the CLI. Key gaps exist in real-time event streaming and explicit interrupt mechanisms, which must be discovered or documented as blockers for enforcement claims.

**Ready to proceed:** Map discovered interfaces to R1 controller and write integration tests without launching actual model sessions.