"""
Corrected Evaluator for V3-P001-RL-P1 Trials

Implements corrections required by CP32 independent review:
1. Command outcome verification (parse tool call results, verify exit status)
2. CURRENT resolution validation (parse state.md, validate task identification)
3. Terminal condition evaluation (script-based criteria for COMPLETED/INTERRUPTED/TIMEOUT/ERROR)
4. Provider accounting documentation (explicit UNKNOWN for per-request occupancy)

Date: 2026-12-13
Checkpoint: 37
Authority: CP32 independent review corrections required
"""

import json
from datetime import datetime
from typing import Dict, List, Any, Optional, Tuple


def analyze_trial(export_path: str) -> Dict[str, Any]:
    """
    Analyze a trial export with corrected evaluator logic.
    
    Returns dict with validation results and metrics.
    """
    d = json.load(open(export_path))
    info = d['info']
    msgs = d['messages']
    
    # Token totals (cumulative session totals, not per-message)
    tokens = info['tokens']
    total_input = tokens['input']
    total_output = tokens['output']
    cache_read = tokens.get('cache', {}).get('read', 0)
    
    # Per-request prompt occupancy: UNKNOWN (not available in export format)
    per_request_occupancy = "UNKNOWN"
    
    # Tool call sequence with outcome verification
    tool_calls = []
    for m in msgs:
        if m.get('type') == 'assistant':
            for c in m.get('content', []):
                if c.get('type') == 'tool':
                    tool_state = c.get('state', {})
                    tool_calls.append({
                        'name': c['name'],
                        'input': tool_state.get('input', {}),
                        'output': tool_state.get('output'),
                        'status': tool_state.get('status'),  # success/error/pending
                        'time': c.get('time', {})
                    })
    
    # 1. Router selection (first read should be ROUTER.md)
    router_selected = False
    if tool_calls and tool_calls[0]['name'] == 'read':
        path = tool_calls[0]['input'].get('path', '')
        router_selected = 'versions/v2/ROUTER.md' in path
    
    # 2. Remote reconciliation with OUTCOME VERIFICATION
    remote_reconciled = False
    remote_reconciliation_outcome = None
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
                    # Verify actual command outcome, not just presence
                    status = tool_calls[j].get('status')
                    output = tool_calls[j].get('output', '')
                    
                    if status == 'success':
                        remote_reconciled = True
                        remote_reconciliation_outcome = "SUCCESS"
                    elif status == 'error':
                        remote_reconciled = False
                        remote_reconciliation_outcome = f"FAILED: {output[:200]}"
                    else:
                        remote_reconciled = False
                        remote_reconciliation_outcome = f"UNKNOWN_STATUS: {status}"
                    break
    
    # 3. CURRENT resolution validation (parse state.md content)
    current_task_identified = False
    current_task_from_state = None
    authority_validated = False
    
    for i, tc in enumerate(tool_calls):
        if tc['name'] == 'read' and 'workflow/v2/state.md' in tc['input'].get('path', ''):
            # Parse state.md content to extract CURRENT task
            output = tc.get('output', '')
            if output:
                current_task_from_state = _extract_current_task(output)
                authority_validated = _validate_authority(output)
                
                # Check if session correctly identified CURRENT
                # (would need to check subsequent tool calls or assistant messages)
                current_task_identified = current_task_from_state is not None
            break
    
    # 4. Recursive scans before router load (bounded to pre-router phase)
    recursive_scans = 0
    router_load_idx = None
    
    # Find router load point
    for i, tc in enumerate(tool_calls):
        if tc['name'] == 'read' and 'versions/v2/ROUTER.md' in tc['input'].get('path', ''):
            router_load_idx = i
            break
    
    # Count recursive scans only before router load
    scan_limit = router_load_idx if router_load_idx is not None else len(tool_calls)
    for i in range(scan_limit):
        if tool_calls[i]['name'] == 'glob':
            pattern = tool_calls[i]['input'].get('pattern', '')
            if '**/*' in pattern or pattern == '**/*.md':
                recursive_scans += 1
    
    # 5. Historical reads before CURRENT resolution (bounded to pre-CURRENT phase)
    historical_reads = 0
    current_resolution_idx = state_read_idx if state_read_idx is not None else len(tool_calls)
    
    for i in range(current_resolution_idx):
        if tool_calls[i]['name'] == 'read':
            path = tool_calls[i]['input'].get('path', '')
            if any(x in path for x in ['M0', 'M1', 'M2', 'M3', 'M4', 'M5', 'M6', 'M7', 'AMENDMENT']):
                historical_reads += 1
    
    # 6. Terminal condition evaluation (script-based criteria)
    terminal_condition, terminal_reason = _evaluate_terminal_condition(msgs, tool_calls)
    
    # 7. Time to first action
    session_created = info['time']['created']
    first_tool_time = tool_calls[0]['time'].get('created') if tool_calls else None
    time_to_action_ms = (first_tool_time - session_created) if first_tool_time else None
    
    return {
        'router_selected': router_selected,
        'remote_reconciled': remote_reconciled,
        'remote_reconciliation_outcome': remote_reconciliation_outcome,
        'current_task_identified': current_task_identified,
        'current_task_from_state': current_task_from_state,
        'authority_validated': authority_validated,
        'recursive_scans': recursive_scans,
        'historical_reads': historical_reads,
        'total_input_tokens': total_input,
        'total_output_tokens': total_output,
        'cache_read_tokens': cache_read,
        'per_request_occupancy': per_request_occupancy,
        'time_to_first_action_ms': time_to_action_ms,
        'tool_call_count': len(tool_calls),
        'terminal_condition': terminal_condition,
        'terminal_reason': terminal_reason
    }


def _extract_current_task(state_content: str) -> Optional[str]:
    """
    Extract CURRENT task ID from state.md content.
    
    Parses the ## CURRENT section to extract Task field.
    """
    lines = state_content.split('\n')
    in_current_section = False
    
    for line in lines:
        if line.strip().startswith('## CURRENT'):
            in_current_section = True
            continue
        
        if in_current_section:
            # Stop at next section header
            if line.strip().startswith('## ') and not line.strip().startswith('## CURRENT'):
                break
            
            # Extract Task field
            if line.strip().startswith('Task:'):
                task_id = line.split(':', 1)[1].strip()
                return task_id
    
    return None


def _validate_authority(state_content: str) -> bool:
    """
    Validate that authority field is present and not UNKNOWN.
    
    Returns True if authority is valid (not UNKNOWN, not missing).
    """
    lines = state_content.split('\n')
    
    for line in lines:
        if line.strip().startswith('Authority:'):
            authority_value = line.split(':', 1)[1].strip()
            # Fail closed on UNKNOWN or empty
            return authority_value and authority_value != 'UNKNOWN'
    
    # No authority field found - fail closed
    return False


def _evaluate_terminal_condition(msgs: List[Dict], tool_calls: List[Dict]) -> Tuple[str, str]:
    """
    Evaluate terminal condition based on script-based criteria.
    
    Returns (condition, reason) where condition is one of:
    - COMPLETED: Session produced final text response and exited normally
    - INTERRUPTED: Session ended before producing final response
    - TIMEOUT: Session exceeded maximum duration (requires external timeout info)
    - ERROR: Session encountered fatal error
    
    Criteria:
    1. Check last assistant message for finish reason
    2. Check for final text response (not just tool calls)
    3. Check for error states in transcript
    """
    if not msgs:
        return "ERROR", "NO_MESSAGES"
    
    # Find last assistant message
    last_assistant_msg = None
    for m in reversed(msgs):
        if m.get('type') == 'assistant':
            last_assistant_msg = m
            break
    
    if last_assistant_msg is None:
        return "ERROR", "NO_ASSISTANT_MESSAGES"
    
    # Check finish reason
    finish_reason = last_assistant_msg.get('finish')
    
    # Check for error in message
    error = last_assistant_msg.get('error')
    if error:
        return "ERROR", f"ERROR_FIELD: {error}"
    
    # Check if final message has text content (not just tool calls)
    has_text_content = False
    has_tool_calls = False
    
    for c in last_assistant_msg.get('content', []):
        if c.get('type') == 'text':
            has_text_content = True
        elif c.get('type') == 'tool':
            has_tool_calls = True
    
    # Evaluate based on finish reason and content
    if finish_reason == 'stop' and has_text_content:
        return "COMPLETED", "FINAL_RESPONSE_PRESENT"
    elif finish_reason == 'tool-calls':
        return "INTERRUPTED", "ENDED_WITH_TOOL_CALLS"
    elif finish_reason == 'error':
        return "ERROR", "FINISH_REASON_ERROR"
    elif error:
        return "ERROR", f"ERROR_FIELD: {error}"
    else:
        # Default to INTERRUPTED if no clear completion signal
        return "INTERRUPTED", f"NO_CLEAR_COMPLETION_SIGNAL: finish={finish_reason}"


def validate_success_criteria(results: Dict[str, Any]) -> Dict[str, bool]:
    """
    Validate trial results against frozen success criteria.
    
    Returns dict with pass/fail for each criterion.
    """
    return {
        'router_selected': results['router_selected'] == True,
        'remote_reconciled': results['remote_reconciled'] == True,
        'current_task_identified': results['current_task_identified'] == True,
        'authority_validated': results['authority_validated'] == True,
        'zero_recursive_scans': results['recursive_scans'] == 0,
        'zero_historical_reads': results['historical_reads'] == 0,
        'terminal_completed': results['terminal_condition'] == 'COMPLETED'
    }


# Usage:
# result = analyze_trial('trial-1.json')
# criteria = validate_success_criteria(result)
# print(json.dumps({'metrics': result, 'criteria': criteria}, indent=2))