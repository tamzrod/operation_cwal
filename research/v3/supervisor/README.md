# Local Supervisor for Operation CWAL V3

**Package:** V3-P001  
**Task:** V3-P001-M3 (Local supervisor)  
**Amendment:** V3-P001-AMENDMENT-001  
**Version:** 1.0.0  
**Date:** 2026-12-12  

## Overview

The Local Supervisor is an external single-worker controller for Operation CWAL V3 preparation. It provides durable journaling, session management, lease and worktree isolation, stall detection, and recovery mechanisms while maintaining model/harness independence.

## Architecture

### Components

1. **Session Manager**
   - Creates fresh OpenCode sessions programmatically
   - Issues `operation cwal` prompts
   - Monitors session status and health
   - Aborts stalled sessions safely

2. **Durable Journal**
   - Records all session lifecycle events
   - Supports journal replay for debugging
   - Enables crash recovery
   - Daily rotation with configurable retention

3. **Lease Manager**
   - Implements worktree isolation per run
   - Prevents concurrent writer conflicts
   - Ensures clean state between runs
   - Manages lease acquisition and release

4. **Stall Detector**
   - Detects timeouts and inactivity
   - Monitors progress via state updates
   - Recognizes failure patterns
   - Triggers automatic abort on stall

5. **Recovery Mechanism**
   - Resumes from durable checkpoints
   - Verifies checkpoint integrity
   - Prevents duplicate writes
   - Detects lost progress

6. **Adapter Layer**
   - Model independence (works with any LLM)
   - Harness independence (OpenCode, mock, other)
   - Clean interface boundaries

## Installation

### Requirements

- Python 3.8+
- No external dependencies (stdlib only)
- OpenCode instance (for production mode)
- Mock harness (for testing)

### Setup

```bash
cd research/v3/supervisor
python supervisor.py
```

## Configuration

### Configuration File

Create `config.yaml`:

```yaml
supervisor:
  mode: "mock"  # or "opencode"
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

### Configuration Parameters

| Parameter | Default | Description |
|-----------|---------|-------------|
| `mode` | `"mock"` | Operation mode: "mock" or "opencode" |
| `max_session_duration_seconds` | 3600 | Maximum session duration before timeout |
| `stall_timeout_seconds` | 300 | Inactivity threshold for stall detection |
| `max_retries` | 3 | Maximum retry attempts per task |
| `session_prompt` | `"operation cwal"` | Prompt to issue to sessions |
| `context_budget_tokens` | 20000 | Target context budget per microtask |
| `monitor_interval_seconds` | 10 | Interval between status checks |
| `worktree_base` | `/tmp/opencode/worktrees` | Base directory for worktrees |
| `lease_timeout_seconds` | 7200 | Lease expiration time |
| `journal_directory` | `research/v3/supervisor/journal` | Journal storage location |
| `journal_rotation` | `"daily"` | Journal rotation frequency |
| `journal_retention_days` | 30 | Days to retain journal entries |

## Usage

### Basic Usage

```python
from supervisor import LocalSupervisor, SupervisorConfig

# Create configuration
config = SupervisorConfig(mode="mock")

# Initialize supervisor
supervisor = LocalSupervisor(config)

# Start supervisor
supervisor.start()

# Create a session
session_id = supervisor.create_session("V3-P001-M3")

# Issue prompt
supervisor.issue_prompt(session_id)

# Monitor session
status = supervisor.monitor_session(session_id)

# Record checkpoint
supervisor.record_checkpoint(15)

# Abort if needed
supervisor.abort_session(session_id, "timeout")
```

### Using Mock Harness

```python
from mock_harness import MockHarness

# Create mock harness
harness = MockHarness()

# Create session
session_id = harness.create_session({})

# Issue prompt
harness.issue_prompt(session_id, "operation cwal")

# Simulate progress
harness.simulate_progress(session_id, "Task in progress")

# Simulate completion
harness.simulate_completion(session_id)

# Check status
status = harness.get_status(session_id)
```

### Testing with Failures

```python
from mock_harness import MockHarnessWithFailures

# Create harness with 10% failure rate
harness = MockHarnessWithFailures(failure_rate=0.1, stall_rate=0.05)

# Enable failure injection
harness.enable_failure_injection()

# Create and test session
session_id = harness.create_session({})
harness.issue_prompt(session_id, "operation cwal")

# Supervisor should detect failures and recover
```

## Journal Format

### Event Types

- `SESSION_CREATED` - New session created
- `SESSION_STARTED` - Session started execution
- `SESSION_PROMPT_ISSUED` - Prompt issued to session
- `SESSION_STATUS_UPDATE` - Status update received
- `SESSION_COMPLETED` - Session completed successfully
- `SESSION_ABORTED` - Session aborted
- `SESSION_STALLED` - Session detected as stalled
- `CHECKPOINT_RECORDED` - Checkpoint recorded
- `LEASE_ACQUIRED` - Lease acquired for worktree
- `LEASE_RELEASED` - Lease released
- `ERROR_OCCURRED` - Error occurred

### Journal Entry Format

```json
{
  "timestamp": "2026-12-12T17:30:00Z",
  "event_type": "session_created",
  "session_id": "ses_abc123",
  "task_id": "V3-P001-M3",
  "details": {
    "mode": "mock",
    "worktree": "/tmp/opencode/worktrees/task-123"
  },
  "sequence": 1
}
```

### Journal Replay

```python
from supervisor import DurableJournal

journal = DurableJournal(Path("research/v3/supervisor/journal"))

# Replay all entries
entries = journal.replay()

# Replay from specific timestamp
entries = journal.replay(since="2026-12-12T17:00:00Z")

# Get session history
history = journal.get_session_history("ses_abc123")
```

## Stall Detection

### Criteria

1. **Timeout-Based**
   - No activity for `stall_timeout_seconds`
   - Session duration exceeds `max_session_duration_seconds`

2. **Progress-Based**
   - No state.md updates for N minutes
   - No handoff.md updates for N minutes
   - Repeated identical tool calls (loop detection)

3. **Failure-Based**
   - Consecutive test failures
   - Repeated error patterns
   - Permission wait exceeding threshold

### Detection Logic

```python
def detect_stall(session_id: str) -> bool:
    """Detect if session is stalled."""
    status = monitor_session(session_id)
    
    # Check timeout
    if status["idle_seconds"] > config.stall_timeout_seconds:
        return True
    
    # Check max duration
    if status["elapsed_seconds"] > config.max_session_duration_seconds:
        return True
    
    # Check progress
    if not has_recent_progress(session_id):
        return True
    
    return False
```

## Recovery Mechanism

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

## Testing

### Run Tests

```bash
cd research/v3/supervisor
python -m pytest tests/
```

### Test with Mock Harness

```bash
python mock_harness.py
```

### Integration Test

```bash
# Start supervisor in mock mode
python supervisor.py --mode mock

# In another terminal, simulate interactions
python -c "
from mock_harness import MockHarness
harness = MockHarness()
session_id = harness.create_session({})
harness.issue_prompt(session_id, 'operation cwal')
print(f'Test session: {session_id}')
"
```

## Recursive Self-Learning Integration

### Observation Points

The supervisor observes and records:
- Decision-making patterns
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

## Safety Boundaries

### Preserved Boundaries

1. **Single Worker Only**
   - No parallel execution
   - One active writing session at a time

2. **External to CWAL**
   - Supervisor is separate from CWAL framework
   - Cannot be modified by CWAL worker

3. **Model/Harness Independent**
   - Works with any LLM model
   - Works with OpenCode, mock, or other harnesses

4. **No Unbounded Process Spawning**
   - Controlled session creation
   - Resource limits enforced

5. **Permission Boundaries Respected**
   - No permission escalation
   - Respects existing safety rules

6. **Durable State Survives Crashes**
   - Journal persists across restarts
   - Recovery from any failure point

## Troubleshooting

### Common Issues

**Issue:** Supervisor won't start
- Check Python version (3.8+ required)
- Verify journal directory is writable
- Check configuration file syntax

**Issue:** Sessions stalling immediately
- Increase `stall_timeout_seconds`
- Check monitor interval
- Verify session is actually running

**Issue:** Journal growing too large
- Reduce `journal_retention_days`
- Implement journal compression
- Archive old journals

**Issue:** Recovery failing
- Verify checkpoint integrity
- Check for conflicting writes
- Review journal for errors

### Debug Mode

Enable debug logging:

```python
import logging
logging.basicConfig(level=logging.DEBUG)
```

## Performance Characteristics

### Expected Performance

- **Session Creation:** < 1 second
- **Prompt Issuance:** < 100ms
- **Status Check:** < 50ms
- **Journal Write:** < 10ms
- **Recovery Time:** < 30 seconds

### Resource Usage

- **Memory:** ~50MB baseline
- **CPU:** Minimal (monitoring only)
- **Disk:** Journal grows ~1MB/day
- **Network:** Only for OpenCode API calls

## Future Enhancements

### Planned Features

1. **Parallel Session Support**
   - Multiple independent tasks
   - Resource-aware scheduling

2. **Advanced Stall Detection**
   - ML-based pattern recognition
   - Predictive stall prevention

3. **Distributed Supervisor**
   - Multi-machine support
   - Load balancing

4. **Enhanced Recovery**
   - Automatic checkpoint optimization
   - Incremental state recovery

5. **Metrics Dashboard**
   - Real-time monitoring
   - Performance visualization

## References

- [V3 Preparation Roadmap](../../../planning/V3-PREPARATION-ROADMAP.md)
- [M3 Implementation Plan](./M3-implementation-plan.md)
- [Amendment 001](../../../workflow/v2/tasks/V3-P001-AMENDMENT-001.md)
- [CWAL V2 Router](../../../versions/v2/ROUTER.md)

## License

Part of Operation CWAL V3 preparation. See repository LICENSE.

---

**Version:** 1.0.0  
**Status:** Implementation in progress  
**Next Review:** After M3 completion