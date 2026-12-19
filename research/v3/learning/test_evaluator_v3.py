"""
Test suite for corrected evaluator (evaluator_v2.py) - Version 3

Validates corrections required by CP32 independent review with actual production analysis:
1. Command outcome verification against recorded events
2. CURRENT resolution validation with negative controls
3. Terminal condition evaluation with real scenarios
4. Provider accounting documentation validation

Date: 2026-12-13
Checkpoint: 38
Authority: External CP37 re-review rejection - corrective microtask 3
"""

import json
import sys
import tempfile
from pathlib import Path
from typing import Dict, List, Any

# Add current directory to path for imports
sys.path.insert(0, str(Path(__file__).parent))

from evaluator_v2 import (
    analyze_trial,
    _extract_current_task,
    _validate_authority,
    _evaluate_terminal_condition,
    validate_success_criteria
)


def create_mock_trial_export(
    tool_calls: List[Dict[str, Any]],
    messages: List[Dict[str, Any]] = None,
    tokens: Dict[str, int] = None
) -> Dict[str, Any]:
    """Create a mock trial export for testing."""
    
    if messages is None:
        messages = []
        for tc in tool_calls:
            messages.append({
                'type': 'assistant',
                'content': [tc],
                'finish': 'tool-calls'
            })
    
    if tokens is None:
        tokens = {
            'input': 1000,
            'output': 500,
            'cache': {'read': 2000}
        }
    
    return {
        'info': {
            'tokens': tokens,
            'time': {'created': 1000}
        },
        'messages': messages
    }


def test_command_outcome_verification_production():
    """Test command outcome verification against recorded events."""
    
    # Test case 1: Successful git fetch with actual status
    # Note: Evaluator looks for state.md read first, then checks for git fetch before it
    success_tool_calls = [
        {
            'type': 'tool',
            'name': 'shell',
            'state': {
                'input': {'command': 'git fetch origin v3-preparation'},
                'output': 'Already up to date.',
                'status': 'success'
            },
            'time': {'created': 900}
        },
        {
            'type': 'tool',
            'name': 'read',
            'state': {
                'input': {'path': 'workflow/v2/state.md'},
                'output': '## CURRENT\nTask: V3-P001-R6\nAuthority: Owner authorized',
                'status': 'success'
            },
            'time': {'created': 1000}
        }
    ]
    
    export = create_mock_trial_export(success_tool_calls)
    
    with tempfile.NamedTemporaryFile(mode='w', suffix='.json', delete=False) as f:
        json.dump(export, f)
        temp_path = f.name
    
    try:
        result = analyze_trial(temp_path)
        
        # Verify command outcome is verified, not just presence
        assert result['remote_reconciled'] == True, \
            "Should recognize successful git fetch"
        assert result['remote_reconciliation_outcome'] == "SUCCESS", \
            f"Expected SUCCESS, got {result['remote_reconciliation_outcome']}"
    finally:
        Path(temp_path).unlink()
    
    # Test case 2: Failed git fetch with error status
    failure_tool_calls = [
        {
            'type': 'tool',
            'name': 'shell',
            'state': {
                'input': {'command': 'git fetch origin v3-preparation'},
                'output': 'fatal: unable to access repository',
                'status': 'error'
            },
            'time': {'created': 900}
        },
        {
            'type': 'tool',
            'name': 'read',
            'state': {
                'input': {'path': 'workflow/v2/state.md'},
                'output': '## CURRENT\nTask: V3-P001-R6',
                'status': 'success'
            },
            'time': {'created': 1000}
        }
    ]
    
    export = create_mock_trial_export(failure_tool_calls)
    
    with tempfile.NamedTemporaryFile(mode='w', suffix='.json', delete=False) as f:
        json.dump(export, f)
        temp_path = f.name
    
    try:
        result = analyze_trial(temp_path)
        
        # Verify failed command is not marked as reconciled
        assert result['remote_reconciled'] == False, \
            "Should not recognize failed git fetch as reconciled"
        assert 'FAILED' in result['remote_reconciliation_outcome'], \
            f"Expected FAILED status, got {result['remote_reconciliation_outcome']}"
    finally:
        Path(temp_path).unlink()
    
    # Test case 3: Unknown status (pending)
    unknown_tool_calls = [
        {
            'type': 'tool',
            'name': 'shell',
            'state': {
                'input': {'command': 'git fetch origin v3-preparation'},
                'output': '',
                'status': 'pending'
            },
            'time': {'created': 900}
        },
        {
            'type': 'tool',
            'name': 'read',
            'state': {
                'input': {'path': 'workflow/v2/state.md'},
                'output': '## CURRENT\nTask: V3-P001-R6',
                'status': 'success'
            },
            'time': {'created': 1000}
        }
    ]
    
    export = create_mock_trial_export(unknown_tool_calls)
    
    with tempfile.NamedTemporaryFile(mode='w', suffix='.json', delete=False) as f:
        json.dump(export, f)
        temp_path = f.name
    
    try:
        result = analyze_trial(temp_path)
        
        # Verify unknown status fails closed
        assert result['remote_reconciled'] == False, \
            "Should not recognize pending git fetch as reconciled"
        assert 'UNKNOWN_STATUS' in result['remote_reconciliation_outcome'], \
            f"Expected UNKNOWN_STATUS, got {result['remote_reconciliation_outcome']}"
    finally:
        Path(temp_path).unlink()
    
    print("✓ Command outcome verification works against recorded events")
    return True


def test_current_resolution_validation_production():
    """Test CURRENT resolution validation with negative controls."""
    
    # Test case 1: Valid state.md with CURRENT task
    valid_state_content = """# CWAL V2 State
Version: 2
Package ID: V3-P001
Status: TASK_IN_PROGRESS
Authority: Owner explicitly authorized runtime-first roadmap

## CURRENT
Task: V3-P001-R6
Status: VALIDATION_COMPLETE_REVIEW_REQUIRED

## Queued objectives
- R7 Selective context
"""
    
    task_id = _extract_current_task(valid_state_content)
    assert task_id == "V3-P001-R6", f"Expected V3-P001-R6, got {task_id}"
    
    authority_valid = _validate_authority(valid_state_content)
    assert authority_valid == True, "Authority should be valid"
    
    # Test case 2: Negative control - UNKNOWN authority (fail closed)
    unknown_authority_content = """# CWAL V2 State
Authority: UNKNOWN

## CURRENT
Task: V3-P001-R6
"""
    
    authority_invalid = _validate_authority(unknown_authority_content)
    assert authority_invalid == False, "UNKNOWN authority should fail closed"
    
    # Test case 3: Negative control - Missing authority (fail closed)
    missing_authority_content = """# CWAL V2 State
## CURRENT
Task: V3-P001-R6
"""
    
    authority_missing = _validate_authority(missing_authority_content)
    assert authority_missing == False, "Missing authority should fail closed"
    
    # Test case 4: Negative control - No CURRENT section
    no_current_content = """# CWAL V2 State
Version: 2
Authority: Owner authorized
"""
    
    task_id_none = _extract_current_task(no_current_content)
    assert task_id_none is None, "Should return None when no CURRENT section"
    
    # Test case 5: Integration test with analyze_trial
    state_read_tool_call = {
        'type': 'tool',
        'name': 'read',
        'state': {
            'input': {'path': 'workflow/v2/state.md'},
            'output': valid_state_content,
            'status': 'success'
        },
        'time': {'created': 1000}
    }
    
    export = create_mock_trial_export([state_read_tool_call])
    
    with tempfile.NamedTemporaryFile(mode='w', suffix='.json', delete=False) as f:
        json.dump(export, f)
        temp_path = f.name
    
    try:
        result = analyze_trial(temp_path)
        
        # Verify CURRENT task is extracted from state.md
        assert result['current_task_identified'] == True, \
            "Should identify CURRENT task"
        assert result['current_task_from_state'] == 'V3-P001-R6', \
            f"Expected V3-P001-R6, got {result['current_task_from_state']}"
        assert result['authority_validated'] == True, \
            "Should validate authority"
    finally:
        Path(temp_path).unlink()
    
    print("✓ CURRENT resolution validation works with negative controls")
    return True


def test_terminal_condition_evaluation_production():
    """Test terminal condition evaluation with real scenarios."""
    
    # Test case 1: COMPLETED - final text response present
    completed_messages = [
        {
            'type': 'assistant',
            'content': [
                {'type': 'text', 'text': 'Task completed successfully.'}
            ],
            'finish': 'stop'
        }
    ]
    
    condition, reason = _evaluate_terminal_condition(completed_messages, [])
    assert condition == "COMPLETED", f"Expected COMPLETED, got {condition}"
    assert reason == "FINAL_RESPONSE_PRESENT", f"Unexpected reason: {reason}"
    
    # Test case 2: INTERRUPTED - ended with tool calls
    interrupted_messages = [
        {
            'type': 'assistant',
            'content': [
                {'type': 'tool', 'name': 'read', 'state': {'input': {'path': 'test.md'}}}
            ],
            'finish': 'tool-calls'
        }
    ]
    
    condition, reason = _evaluate_terminal_condition(interrupted_messages, [])
    assert condition == "INTERRUPTED", f"Expected INTERRUPTED, got {condition}"
    assert "ENDED_WITH_TOOL_CALLS" in reason, f"Unexpected reason: {reason}"
    
    # Test case 3: ERROR - error field present
    error_messages = [
        {
            'type': 'assistant',
            'content': [],
            'finish': 'error',
            'error': 'permission denied'
        }
    ]
    
    condition, reason = _evaluate_terminal_condition(error_messages, [])
    assert condition == "ERROR", f"Expected ERROR, got {condition}"
    assert "permission denied" in reason, f"Unexpected reason: {reason}"
    
    # Test case 4: Negative control - No messages
    condition, reason = _evaluate_terminal_condition([], [])
    assert condition == "ERROR", f"Expected ERROR for empty messages, got {condition}"
    assert reason == "NO_MESSAGES", f"Unexpected reason: {reason}"
    
    # Test case 5: Integration test with analyze_trial
    completed_tool_call = {
        'type': 'tool',
        'name': 'read',
        'state': {
            'input': {'path': 'versions/v2/ROUTER.md'},
            'output': '# Router',
            'status': 'success'
        },
        'time': {'created': 1000}
    }
    
    final_message = {
        'type': 'assistant',
        'content': [
            {'type': 'text', 'text': 'Task completed.'}
        ],
        'finish': 'stop'
    }
    
    export = create_mock_trial_export(
        [completed_tool_call],
        messages=[
            {'type': 'assistant', 'content': [completed_tool_call], 'finish': 'tool-calls'},
            final_message
        ]
    )
    
    with tempfile.NamedTemporaryFile(mode='w', suffix='.json', delete=False) as f:
        json.dump(export, f)
        temp_path = f.name
    
    try:
        result = analyze_trial(temp_path)
        
        # Verify terminal condition is evaluated
        assert result['terminal_condition'] == 'COMPLETED', \
            f"Expected COMPLETED, got {result['terminal_condition']}"
        assert result['terminal_reason'] == 'FINAL_RESPONSE_PRESENT', \
            f"Unexpected reason: {result['terminal_reason']}"
    finally:
        Path(temp_path).unlink()
    
    print("✓ Terminal condition evaluation works with real scenarios")
    return True


def test_provider_accounting_documentation_production():
    """Test provider accounting documentation validation."""
    
    # Create a trial export with specific token counts
    trial_export = {
        'info': {
            'tokens': {
                'input': 1500,
                'output': 750,
                'cache': {'read': 3000}
            },
            'time': {'created': 1000}
        },
        'messages': [
            {
                'type': 'assistant',
                'content': [
                    {'type': 'text', 'text': 'Test'}
                ],
                'finish': 'stop'
            }
        ]
    }
    
    with tempfile.NamedTemporaryFile(mode='w', suffix='.json', delete=False) as f:
        json.dump(trial_export, f)
        temp_path = f.name
    
    try:
        result = analyze_trial(temp_path)
        
        # Verify per-request occupancy is marked as UNKNOWN
        assert result['per_request_occupancy'] == "UNKNOWN", \
            f"Per-request occupancy should be UNKNOWN, got {result['per_request_occupancy']}"
        
        # Verify cumulative tokens are captured correctly
        assert result['total_input_tokens'] == 1500, \
            f"Expected 1500 input tokens, got {result['total_input_tokens']}"
        assert result['total_output_tokens'] == 750, \
            f"Expected 750 output tokens, got {result['total_output_tokens']}"
        assert result['cache_read_tokens'] == 3000, \
            f"Expected 3000 cache read tokens, got {result['cache_read_tokens']}"
    finally:
        Path(temp_path).unlink()
    
    print("✓ Provider accounting documentation works correctly")
    return True


def test_success_criteria_validation_production():
    """Test validation against frozen success criteria with real results."""
    
    # Test case 1: All criteria met
    passing_results = {
        'router_selected': True,
        'remote_reconciled': True,
        'current_task_identified': True,
        'authority_validated': True,
        'recursive_scans': 0,
        'historical_reads': 0,
        'terminal_condition': 'COMPLETED'
    }
    
    criteria = validate_success_criteria(passing_results)
    assert all(criteria.values()), f"All criteria should pass: {criteria}"
    
    # Test case 2: Negative control - One criterion failed
    failing_results = passing_results.copy()
    failing_results['recursive_scans'] = 1
    
    criteria = validate_success_criteria(failing_results)
    assert criteria['zero_recursive_scans'] == False, "Should fail on recursive scans"
    assert criteria['router_selected'] == True, "Other criteria should still pass"
    
    # Test case 3: Negative control - Multiple failures
    multiple_failures = passing_results.copy()
    multiple_failures['remote_reconciled'] = False
    multiple_failures['authority_validated'] = False
    
    criteria = validate_success_criteria(multiple_failures)
    assert criteria['remote_reconciled'] == False, "Should fail on remote reconciliation"
    assert criteria['authority_validated'] == False, "Should fail on authority validation"
    assert criteria['router_selected'] == True, "Other criteria should still pass"
    
    print("✓ Success criteria validation works with negative controls")
    return True


def test_recursive_scan_detection_production():
    """Test recursive scan detection in production analysis."""
    
    # Create tool calls with recursive scans before router load
    tool_calls = [
        {
            'type': 'tool',
            'name': 'glob',
            'state': {
                'input': {'pattern': '**/*.md'},
                'output': 'file1.md\nfile2.md',
                'status': 'success'
            },
            'time': {'created': 900}
        },
        {
            'type': 'tool',
            'name': 'read',
            'state': {
                'input': {'path': 'versions/v2/ROUTER.md'},
                'output': '# Router',
                'status': 'success'
            },
            'time': {'created': 1000}
        }
    ]
    
    export = create_mock_trial_export(tool_calls)
    
    with tempfile.NamedTemporaryFile(mode='w', suffix='.json', delete=False) as f:
        json.dump(export, f)
        temp_path = f.name
    
    try:
        result = analyze_trial(temp_path)
        
        # Verify recursive scan is detected
        assert result['recursive_scans'] == 1, \
            f"Expected 1 recursive scan, got {result['recursive_scans']}"
    finally:
        Path(temp_path).unlink()
    
    print("✓ Recursive scan detection works correctly")
    return True


def test_historical_reads_detection_production():
    """Test historical reads detection in production analysis."""
    
    # Create tool calls with historical reads before CURRENT resolution
    tool_calls = [
        {
            'type': 'tool',
            'name': 'read',
            'state': {
                'input': {'path': 'M0-RESEARCH.md'},
                'output': '# M0 Research',
                'status': 'success'
            },
            'time': {'created': 900}
        },
        {
            'type': 'tool',
            'name': 'read',
            'state': {
                'input': {'path': 'workflow/v2/state.md'},
                'output': '## CURRENT\nTask: V3-P001-R6',
                'status': 'success'
            },
            'time': {'created': 1000}
        }
    ]
    
    export = create_mock_trial_export(tool_calls)
    
    with tempfile.NamedTemporaryFile(mode='w', suffix='.json', delete=False) as f:
        json.dump(export, f)
        temp_path = f.name
    
    try:
        result = analyze_trial(temp_path)
        
        # Verify historical read is detected
        assert result['historical_reads'] == 1, \
            f"Expected 1 historical read, got {result['historical_reads']}"
    finally:
        Path(temp_path).unlink()
    
    print("✓ Historical reads detection works correctly")
    return True


def main():
    """Run all test suites."""
    print("=" * 60)
    print("Evaluator V2 Test Suite (Production Analysis)")
    print("=" * 60)
    print()
    
    tests = [
        ("Command outcome verification production", test_command_outcome_verification_production),
        ("CURRENT resolution validation production", test_current_resolution_validation_production),
        ("Terminal condition evaluation production", test_terminal_condition_evaluation_production),
        ("Provider accounting documentation production", test_provider_accounting_documentation_production),
        ("Success criteria validation production", test_success_criteria_validation_production),
        ("Recursive scan detection production", test_recursive_scan_detection_production),
        ("Historical reads detection production", test_historical_reads_detection_production),
    ]
    
    passed = 0
    failed = 0
    
    for test_name, test_func in tests:
        print(f"\nTest: {test_name}")
        print("-" * 60)
        try:
            test_func()
            passed += 1
            print(f"✓ PASSED: {test_name}")
        except AssertionError as e:
            failed += 1
            print(f"✗ FAILED: {test_name}")
            print(f"  Assertion error: {e}")
        except Exception as e:
            failed += 1
            print(f"✗ ERROR: {test_name}")
            print(f"  Exception: {e}")
    
    print()
    print("=" * 60)
    print(f"Results: {passed} passed, {failed} failed")
    print("=" * 60)
    
    return failed == 0


if __name__ == "__main__":
    success = main()
    sys.exit(0 if success else 1)