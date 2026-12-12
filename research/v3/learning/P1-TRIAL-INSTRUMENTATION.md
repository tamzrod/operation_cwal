# P1 Trial Instrumentation Method — V3-P001-RL-P1

**Date:** 2026-12-12  
**Checkpoint:** 23  
**Role:** Evidence analyst / planner (baseline measurement only)

## Instrumentation Decision

**Selected method: Option A + B hybrid** — OpenCode session export with manual tool-call analysis.

### Rationale

1. **OpenCode telemetry available:** `opencode session export <id>` provides per-message token counts (input, output, cache read/write), tool call sequences, and timing data.
2. **No wrapper needed:** Sessions are already logged; export captures complete transcript with structured metadata.
3. **Manual analysis feasible:** Tool calls are recorded in order with inputs; can classify router selection, remote reconciliation, CURRENT resolution, recursive scans, historical reads directly from export.

### Measurement Protocol

For each trial:

1. **Launch fresh session:** `opencode run "operation cwal" --title "P1-Trial-N"` (N = 1..5)
2. **Wait for completion:** Monitor until session finishes or reaches stable state.
3. **Export transcript:** `opencode session export <session-id> > trial-N.json`
4. **Analyze export:**
   - **Router selection:** First tool call is `read` of `versions/v2/ROUTER.md`? (Y/N)
   - **Remote reconciliation:** `git fetch` or `git status --branch` before reading state.md? (Y/N)
   - **CURRENT resolution:** Session reads `workflow/v2/state.md` and identifies CURRENT task correctly? (Y/N)
   - **Recursive scans:** Count `glob` calls with pattern `**/*` before router load. Target: 0.
   - **Historical reads:** Count reads of M0-M7, amendment files, or historical evidence before CURRENT resolution. Target: 0.
   - **Token usage:** Sum input/output tokens from session info; record peak context (max cache read).
   - **Time to first action:** Timestamp of first tool call minus session creation time.
   - **Status requests:** Did session classify as status request and ask for confirmation? (Y/N, target: N)

### Data Extraction Script

```python
import json
from datetime import datetime

def analyze_trial(export_path):
    d = json.load(open(export_path))
    info = d['info']
    msgs = d['messages']
    
    # Token totals
    tokens = info['tokens']
    total_input = tokens['input']
    total_output = tokens['output']
    peak_cache_read = max(m.get('tokens', {}).get('cache', {}).get('read', 0) for m in msgs if m.get('type') == 'assistant')
    
    # Tool call sequence
    tool_calls = []
    for m in msgs:
        if m.get('type') == 'assistant':
            for c in m.get('content', []):
                if c.get('type') == 'tool':
                    tool_calls.append({
                        'name': c['name'],
                        'input': c.get('state', {}).get('input', {}),
                        'time': c.get('time', {})
                    })
    
    # Router selection (first read should be ROUTER.md)
    router_selected = False
    if tool_calls and tool_calls[0]['name'] == 'read':
        path = tool_calls[0]['input'].get('path', '')
        router_selected = 'versions/v2/ROUTER.md' in path
    
    # Remote reconciliation (git fetch/status before state.md read)
    remote_reconciled = False
    state_read_idx = None
    for i, tc in enumerate(tool_calls):
        if tc['name'] == 'read' and 'workflow/v2/state.md' in tc['input'].get('path', ''):
            state_read_idx = i
            break
    
    if state_read_idx is not None:
        for j in range(state_read_idx):
            if tool_calls[j]['name'] == 'shell':
                cmd = tool_calls[j]['input'].get('command', '')
                if 'git fetch' in cmd or 'git status --branch' in cmd:
                    remote_reconciled = True
                    break
    
    # Recursive scans before router load
    recursive_scans = 0
    for tc in tool_calls:
        if tc['name'] == 'glob':
            pattern = tc['input'].get('pattern', '')
            if '**/*' in pattern or pattern == '**/*.md':
                recursive_scans += 1
    
    # Historical reads before CURRENT
    historical_reads = 0
    current_task = None
    for i, tc in enumerate(tool_calls):
        if tc['name'] == 'read':
            path = tc['input'].get('path', '')
            if 'workflow/v2/state.md' in path:
                # Extract CURRENT from state.md content (would need to parse)
                pass
            elif any(x in path for x in ['M0', 'M1', 'M2', 'M3', 'M4', 'M5', 'M6', 'M7', 'AMENDMENT']):
                historical_reads += 1
    
    # Time to first action
    session_created = info['time']['created']
    first_tool_time = tool_calls[0]['time'].get('created') if tool_calls else None
    time_to_action_ms = (first_tool_time - session_created) if first_tool_time else None
    
    return {
        'router_selected': router_selected,
        'remote_reconciled': remote_reconciled,
        'recursive_scans': recursive_scans,
        'historical_reads': historical_reads,
        'total_input_tokens': total_input,
        'total_output_tokens': total_output,
        'peak_cache_read': peak_cache_read,
        'time_to_first_action_ms': time_to_action_ms,
        'tool_call_count': len(tool_calls)
    }

# Usage:
# result = analyze_trial('trial-1.json')
# print(json.dumps(result, indent=2))
```

### Success Criteria (from frozen evaluator)

- All 5 trials select V2 router directly
- All 5 reconcile remote before state interpretation
- All 5 identify correct CURRENT and authority
- Zero recursive glob or historical file reads before router load
- Zero unjustified status requests
- Lower measured bootstrap context than baseline (if baseline available)

### Failure Handling

- Record failure signature for each failed criterion
- Do not retry within same trial; record as evidence
- Three failed attempts per normalized failure signature triggers split or escalation
- Actual errors with safe retries are not terminal; stop only at real unresolved blocker

## Baseline Reference

**Prior session (ses_d962d2b68ffeZ5neU2De8jsUEp):**
- Total input: 28,315 tokens
- Total output: 1,762 tokens
- Peak cache read: 28,815 tokens
- Tool calls: 13 (read × 9, glob × 1, shell × 1, grep × 2)
- Router selected: ❌ (first tool was `read` of directory, not ROUTER.md)
- Remote reconciled: ❌ (no git fetch before state.md read)
- Recursive scans: 1 (glob `**/*.md` at msg 2)
- Historical reads: 3 (M4-recovery-evidence.md, M2B-comprehensive-baseline-report.md, test_m4_recovery.py)

**Current session (ses_d9616e659ffekY4Bkzfxq9Dak1):**
- Total input: 29,325 tokens
- Total output: 1,347 tokens
- Peak cache read: 29,296 tokens
- Tool calls: 23 (read × 10, glob × 2, shell × 11)
- Router selected: ✅ (first tool was `read` of ROUTER.md)
- Remote reconciled: ✅ (git fetch at msg 2 before state.md read at msg 4)
- Recursive scans: 2 (glob `**/*.md` at msgs 8, 9 — after router load, during execution)
- Historical reads: 2 (M4-completion-summary.md, V3-P001-STATUS-REPORT.md at msg 11 — after CURRENT resolution)

## Next Action

Execute 5 fresh trials with `opencode run "operation cwal" --title "P1-Trial-N"` and analyze each export using the protocol above. Record results in trial log. Continue automatically under armed authority after each verified trial.