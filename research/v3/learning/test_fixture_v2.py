"""
Test suite for corrected fixture (fixture_v2.py)

Validates corrections required by CP32 independent review:
1. Permission schema verification
2. Read-only .git conflict resolution
3. Orchestration file exclusion
4. Isolation verification enhancement

Date: 2026-12-13
Checkpoint: 37
"""

import json
import sys
from pathlib import Path

# Add current directory to path for imports
sys.path.insert(0, str(Path(__file__).parent))

from fixture_v2 import (
    PermissionEnforcement,
    GitIsolation,
    SnapshotSanitization,
    IsolationVerifier,
    create_trial_protocol
)


def test_permission_schema_verification():
    """Test permission schema verification and manual monitoring enforcement."""
    
    enforcement = PermissionEnforcement()
    
    # Test case 1: Verify enforcement method is manual monitoring
    result = enforcement.verify_enforcement('ses_test123')
    
    assert result['enforcement_method'] == 'manual_monitoring', \
        f"Expected manual_monitoring, got {result['enforcement_method']}"
    
    # Test case 2: Verify bypass vectors are documented
    assert len(result['bypass_vectors']) > 0, "Bypass vectors should be documented"
    assert 'Shell commands attempting writes' in result['bypass_vectors']
    assert 'Child session spawning attempts' in result['bypass_vectors']
    
    # Test case 3: Verify monitoring is required
    assert result['monitoring_required'] == True, "Monitoring should be required"
    
    # Test case 4: Verify violation recording
    enforcement.record_violation('ses_test123', 'write_attempt', 'Attempted to write file')
    assert len(enforcement.violations) == 1, "Violation should be recorded"
    assert enforcement.violations[0]['violation_type'] == 'write_attempt'
    
    print("✓ Permission schema verification tests passed")
    return True


def test_read_only_git_conflict_resolution():
    """Test read-only .git conflict resolution through pre-fetch approach."""
    
    git_isolation = GitIsolation('/tmp/test_repo')
    
    # Test case 1: Verify pre-fetch approach is chosen
    result = git_isolation.prepare_snapshot('b8775ee')
    
    assert result['approach'] == 'pre_fetch_read_only', \
        f"Expected pre_fetch_read_only, got {result['approach']}"
    
    # Test case 2: Verify fetch is performed by owner before trial
    assert result['fetch_performed_by'] == 'owner_before_trial', \
        "Fetch should be performed by owner before trial"
    
    # Test case 3: Verify participant has no network access
    assert result['participant_network_access'] == False, \
        "Participant should have no network access"
    
    # Test case 4: Verify participant has no git write access
    assert result['git_write_access'] == False, \
        "Participant should have no git write access"
    
    # Test case 5: Verify protocol is documented
    assert len(result['protocol']) > 0, "Protocol should be documented"
    assert any('Owner performs git fetch' in step for step in result['protocol'])
    
    print("✓ Read-only .git conflict resolution tests passed")
    return True


def test_orchestration_file_exclusion():
    """Test orchestration file exclusion through pattern-based sanitization."""
    
    sanitization = SnapshotSanitization()
    
    # Test case 1: Verify sanitization procedure is documented
    result = sanitization.sanitize_snapshot('b8775ee')
    
    assert result['sanitization_procedure'] == 'exclude_orchestration_patterns', \
        "Sanitization procedure should be pattern-based"
    
    # Test case 2: Verify orchestration patterns are defined
    assert len(result['excluded_patterns']) > 0, "Exclusion patterns should be defined"
    assert 'P1-TRIAL-*' in result['excluded_patterns']
    assert 'R6-INDEPENDENT-REVIEW.md' in result['excluded_patterns']
    
    # Test case 3: Verify participant access is blocked
    assert result['participant_access_blocked'] == True, \
        "Participant access should be blocked"
    
    # Test case 4: Verify orchestration file detection
    assert sanitization.is_orchestration_file('P1-TRIAL-LOG.md') == True
    assert sanitization.is_orchestration_file('R6-INDEPENDENT-REVIEW.md') == True
    assert sanitization.is_orchestration_file('evaluator_v2.py') == True
    
    # Test case 5: Verify non-orchestration files are not flagged
    assert sanitization.is_orchestration_file('README.md') == False
    assert sanitization.is_orchestration_file('workflow/v2/state.md') == False
    
    print("✓ Orchestration file exclusion tests passed")
    return True


def test_isolation_verification_enhancement():
    """Test comprehensive isolation verification enhancement."""
    
    verifier = IsolationVerifier('/tmp/test_repo')
    
    # Test case 1: Verify comprehensive checklist
    result = verifier.verify_isolation('ses_test123', 'b8775ee')
    
    # Test case 2: Verify permission enforcement is checked
    assert 'permission_enforcement' in result
    assert result['permission_enforcement']['verified'] == True
    assert result['permission_enforcement']['owner_ready_to_monitor'] == True
    
    # Test case 3: Verify git isolation is checked
    assert 'git_isolation' in result
    assert result['git_isolation']['verified'] == True
    assert result['git_isolation']['participant_network_access'] == False
    
    # Test case 4: Verify snapshot sanitization is checked
    assert 'snapshot_sanitization' in result
    assert result['snapshot_sanitization']['orchestration_files_excluded'] == True
    assert result['snapshot_sanitization']['verified'] == True
    
    # Test case 5: Verify repository state is checked
    assert 'repository_state' in result
    assert result['repository_state']['commit_sha'] == 'b8775ee'
    assert result['repository_state']['working_tree_clean'] == True
    assert result['repository_state']['verified'] == True
    
    print("✓ Isolation verification enhancement tests passed")
    return True


def test_trial_metadata_generation():
    """Test structured trial metadata generation with isolation verification."""
    
    verifier = IsolationVerifier('/tmp/test_repo')
    
    # Test case 1: Generate trial metadata
    metadata = verifier.generate_trial_metadata(
        'P1-T1-20261213-120000',
        'ses_test123',
        'b8775ee'
    )
    
    # Test case 2: Verify required fields are present
    assert metadata['trial_id'] == 'P1-T1-20261213-120000'
    assert metadata['session_id'] == 'ses_test123'
    assert metadata['starting_commit'] == 'b8775ee'
    assert metadata['branch'] == 'v3-preparation'
    assert metadata['prompt'] == 'operation cwal'
    
    # Test case 3: Verify isolation verification is included
    assert 'isolation_verification' in metadata
    assert metadata['isolation_verification']['permission_enforcement']['verified'] == True
    
    # Test case 4: Verify terminal condition fields are initialized
    assert metadata['terminal_condition'] is None
    assert metadata['terminal_reason'] is None
    
    # Test case 5: Verify permission violations list is initialized
    assert metadata['permission_violations'] == []
    
    print("✓ Trial metadata generation tests passed")
    return True


def test_pre_trial_checklist_validation():
    """Test pre-trial checklist validation."""
    
    protocol = create_trial_protocol()
    
    # Test case 1: Verify protocol version
    assert protocol['protocol_version'] == '2.0'
    
    # Test case 2: Verify all corrections are implemented
    assert len(protocol['corrections_implemented']) == 4
    assert 'permission_schema_verification' in protocol['corrections_implemented']
    assert 'read_only_git_conflict_resolution' in protocol['corrections_implemented']
    assert 'orchestration_file_exclusion' in protocol['corrections_implemented']
    assert 'isolation_verification_enhancement' in protocol['corrections_implemented']
    
    # Test case 3: Verify pre-trial checklist is complete
    assert len(protocol['pre_trial_checklist']) == 8
    assert any('git fetch' in item for item in protocol['pre_trial_checklist'])
    assert any('commit SHA' in item for item in protocol['pre_trial_checklist'])
    assert any('orchestration files' in item for item in protocol['pre_trial_checklist'])
    
    # Test case 4: Verify during-trial monitoring is documented
    assert len(protocol['during_trial_monitoring']) > 0
    assert any('real-time' in item for item in protocol['during_trial_monitoring'])
    
    # Test case 5: Verify post-trial verification is documented
    assert len(protocol['post_trial_verification']) > 0
    assert any('Export session transcript' in item for item in protocol['post_trial_verification'])
    
    print("✓ Pre-trial checklist validation tests passed")
    return True


def main():
    """Run all test suites."""
    print("=" * 60)
    print("Fixture V2 Test Suite")
    print("=" * 60)
    print()
    
    tests = [
        ("Permission schema verification", test_permission_schema_verification),
        ("Read-only .git conflict resolution", test_read_only_git_conflict_resolution),
        ("Orchestration file exclusion", test_orchestration_file_exclusion),
        ("Isolation verification enhancement", test_isolation_verification_enhancement),
        ("Trial metadata generation", test_trial_metadata_generation),
        ("Pre-trial checklist validation", test_pre_trial_checklist_validation),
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