# V3-P001-M3 Local Supervisor Implementation Plan

**Package:** V3-P001  
**Task:** V3-P001-M3 (Local supervisor)  
**Amendment:** V3-P001-AMENDMENT-001  
**Date:** 2026-12-12  
**Status:** IN_PROGRESS  

## Objective

Implement external single-worker controller with durable journal, session create/status/prompt/abort, lease and worktree isolation. Validate on mock harness then local OpenCode. Keep adapter model/harness-independent. Apply recursive self-learning focus from amendment.

## Architecture Design

### High-Level Components

```
┌─────────────────────────────────────────┐
│         Local Supervisor                │
│  (External to CWAL framework)           │
├─────────────────────────────────────────┤
│  ┌──────────────────────────────────┐   │
│  │  Session Manager                 │   │
│  │  - Create sessions               │   │
│  │  - Monitor status                │   │
│  │  - Abort stalled sessions        │   │
│  └──────────────────────────────────┘   │
│                                         │
│  ┌──────────────────────────────────┐   │
│  │  Durable Journal                 │   │
│  │  - Event recording               │   │
│  │  - Journal replay                │   │
│  │  - Crash recovery                │   │
│  └──────────────────────────────────┘   │
│                                         │
│  ┌──────────────────────────────────┐   │
│  │  Lease Manager                   │   │
│  │  - Worktree isolation            │   │
│  │  - Concurrent writer prevention  │   │
│  │  - Clean state management        │   │
│  └──────────────────────────────────┘   │
│                                         │
│  ┌──────────────────────────────────┐   │
│  │  Stall Detector                  │   │
│  │  - Timeout detection             │   │
│  │  - Progress monitoring           │   │
│  │  - Failure pattern recognition   │   │
│  └──────────────────────────────────┘   │
│                                         │
│  ┌──────────────────────────────────┐   │
│  │  Adapter Layer                   │   │
│  │  - Model independence            │   │
│  │  - Harness independence          │   │
│  │  - OpenCode integration          │   │
│  └──────────────────────────────────┘   │
└─────────────────────────────────────────┘
```

### Interface Boundaries

**Supervisor → Worker (CWAL):**
- Prompt: `operation cwal`
- Context: Current task, handoff, state
- Constraints: Time limits, context budget

**Worker → Supervisor:**
- Status updates via state.md and handoff.md
- Checkpoint notifications
- Completion signals

**Supervisor → OpenCode:**
- Session creation API
- Prompt issuance
- Status monitoring
- Abort capability

## Implementation Plan

### Phase 1: Core Infrastructure (M3.1)

**Deliverables:**
1. Supervisor main loop
2. Durable journal implementation
3. Basic session management
4. Configuration system

**Files:**
- `research/v3/supervisor/supervisor.py` - Main controller
- `research/v3/supervisor/journal.py` - Durable journal
- `research/v3/supervisor/config.py` - Configuration
- `research/v3/supervisor/README.md` - Documentation

### Phase 2: Session Management (M3.2)

**Deliverables:**
1. OpenCode session creation
2. Prompt issuance (`operation cwal`)
3. Status monitoring
4. Abort capability

**Files:**
- `research/v3/supervisor/session_manager.py` - Session lifecycle
- `research/v3/supervisor/opencode_adapter.py` - OpenCode integration

### Phase 3: Lease and Isolation (M3.3)

**Deliverables:**
1. Worktree isolation per run
2. Concurrent writer prevention
3. Clean state management
4. Lease acquisition/release

**Files:**
- `research/v3/supervisor/lease_manager.py` - Lease management
- `research/v3/supervisor/worktree_manager.py` - Worktree isolation

### Phase 4: Stall Detection (M3.4)

**Deliverables:**
1. Timeout detection
2. Progress monitoring
3. Failure pattern recognition
4. Automatic abort on stall

**Files:**
- `research/v3/supervisor/stall_detector.py` - Stall detection logic

### Phase 5: Recovery Mechanism (M3.5)

**Deliverables:**
1. Resume from durable checkpoints
2. Checkpoint integrity verification
3. Duplicate write prevention
4. Lost progress detection

**Files:**
- `research/v3/supervisor/recovery.py` - Recovery logic

### Phase 6: Validation (M3.6)

**Deliverables:**
1. Mock harness implementation
2. Mock harness validation
3. Local OpenCode integration test
4. Edge case testing

**Files:**
- `research/v3/supervisor/mock_harness.py` - Mock OpenCode
- `research/v3/supervisor/tests/` - Test suite

## Durable Journal Schema

### Event Types

```python
class EventType(Enum):
    SESSION_CREATED = "session_created"
    SESSION_STARTED = "session_started"
    SESSION_PROMPT_ISSUED = "session_prompt_issued"
    SESSION_STATUS_UPDATE = "session_status_update"
    SESSION_COMPLETED = "session_completed"
    SESSION_ABORTED = "session_aborted"
    SESSION_STALLED = "session_stalled"
    CHECKPOINT_RECORDED = "checkpoint_recorded"
    LEASE_ACQUIRED = "lease_acquired"
    LEASE_RELEASED = "lease_released"
    ERROR_OCCURRED = "error_occurred"
```

### Journal Entry Format

```json
{
  "timestamp": "2026-12-12T17:30:00Z",
  "event_type": "session_created",
  "session_id": "ses_abc123",
  "task_id": "V3-P001-M3",
  "details": {
    "worktree": "/path/to/worktree",
    "config": {...}
  },
  "sequence": 1
}
```

### Journal Storage

- **Location:** `research/v3/supervisor/journal/`
- **Format:** JSON Lines (one event per line)
- **Rotation:** Daily rotation with timestamp suffix
- **Retention:** Keep last 30 days

## Configuration Schema

```yaml
# research/v3/supervisor/config.yaml
supervisor:
  mode: "mock" | "opencode"
  max_session_duration_seconds: 3600
  stall_timeout_seconds: 300
  max_retries: 3
  
session:
  prompt: "operation cwal"
  context_budget_tokens: 20000
  monitor_interval_seconds: 10
  
lease:
  worktree_base: "/tmp/opencode/worktrees"
  lease_timeout_seconds: 7200
  
journal:
  directory: "research/v3/supervisor/journal"
  rotation: "daily"
  retention_days: 30
  
recovery:
  checkpoint_verification: true
  prevent_duplicate_writes: true
  detect_lost_progress: true
```

## Stall Detection Criteria

### Timeout-Based
- No session activity for `stall_timeout_seconds`
- Session duration exceeds `max_session_duration_seconds`

### Progress-Based
- No state.md updates for N minutes
- No handoff.md updates for N minutes
- Repeated identical tool calls (loop detection)

### Failure-Based
- Consecutive test failures
- Repeated error patterns
- Permission wait exceeding threshold

## Recovery Strategy

### Checkpoint Verification
1. Read current checkpoint from state.md
2. Verify checkpoint exists in journal
3. Validate checkpoint integrity (SHA, status)
4. Confirm no conflicting writes

### Resume Protocol
1. Acquire lease for worktree
2. Create fresh session
3. Issue `operation cwal` prompt
4. Monitor for successful resume
5. Record recovery event in journal

### Duplicate Write Prevention
1. Check journal for recent writes
2. Verify no concurrent sessions
3. Validate worktree state before write
4. Record write intent before execution

## Mock Harness Design

### Purpose
- Test supervisor logic without OpenCode dependency
- Simulate session lifecycle
- Inject failures and stalls
- Validate recovery mechanisms

### Capabilities
- Create mock sessions
- Simulate progress and completion
- Inject stalls and failures
- Record all interactions

### Interface
```python
class MockHarness:
    def create_session(self, config) -> str
    def issue_prompt(self, session_id, prompt) -> None
    def get_status(self, session_id) -> dict
    def abort_session(self, session_id) -> None
    def simulate_stall(self, session_id) -> None
    def simulate_failure(self, session_id, error_type) -> None
```

## Validation Plan

### Mock Harness Validation
1. Test session creation and lifecycle
2. Test stall detection with simulated stalls
3. Test recovery from various failure modes
4. Test journal replay and integrity
5. Test lease management and isolation

### Local OpenCode Validation
1. Test real session creation
2. Test prompt issuance and monitoring
3. Test abort capability on real sessions
4. Test recovery from real failures
5. Test integration with CWAL framework

## Recursive Self-Learning Integration

### Observation Points
- Supervisor decision-making patterns
- Session management efficiency
- Stall detection accuracy
- Recovery success rate
- Journal overhead and utility

### Measurement Metrics
- Sessions per accepted task
- Time to recovery
- False positive stall detections
- Journal size and query performance
- Lease contention incidents

### Improvement Opportunities
- Optimize stall detection thresholds
- Improve recovery strategies
- Reduce journal overhead
- Enhance session management efficiency
- Better failure pattern recognition

## Evidence Requirements

### Source Code
- Supervisor implementation (Python)
- Mock harness implementation
- Test suite
- Configuration files

### Documentation
- Architecture documentation
- API documentation
- Configuration guide
- Usage examples

### Validation Logs
- Mock harness test results
- Local OpenCode integration logs
- Stall detection test results
- Recovery mechanism test results

### Journal Samples
- Sample journal entries
- Journal replay demonstration
- Crash recovery demonstration

## Success Criteria

M3 is complete when:

1. ✅ Supervisor architecture implemented and documented
2. ✅ Durable journal recording all lifecycle events
3. ✅ Session management working with OpenCode
4. ✅ Lease and worktree isolation functional
5. ✅ Stall detection accurate and reliable
6. ✅ Recovery mechanism tested and verified
7. ✅ Mock harness validation complete
8. ✅ Local OpenCode integration validated
9. ✅ Documentation complete
10. ✅ All tests passing

## Next Steps After M3

1. Proceed to M4 (Recursive recovery)
2. Inject various failure scenarios
3. Verify recovery from each scenario
4. Test with fresh sessions
5. Validate no duplicate writes or lost progress
6. Continue recursive self-learning cycle

---

**Status:** IN_PROGRESS  
**Phase:** 1 (Core Infrastructure)  
**Next Action:** Implement supervisor main loop and durable journal