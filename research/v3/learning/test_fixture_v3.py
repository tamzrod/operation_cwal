"""
Test suite for evidence-based fixture (fixture_v3.py)

Validates that verification is evidence-based and fails closed:
1. Actual repository state inspection
2. Real snapshot creation and sanitization
3. Evidence-based isolation verification
4. Fail closed on unknown/unavailable evidence

Date: 2026-12-13
Checkpoint: 38
"""

import json
import sys
import tempfile
import shutil
from pathlib import Path

# Add current directory to path for imports
sys.path.insert(0, str(Path(__file__).parent))

from fixture_v3 import (
    PermissionEnforcement,
    GitIsolation,
    SnapshotSanitization,
    IsolationVerifier,
    EvidenceError,
    create_trial_protocol
)


def test_permission_enforcement_documents_limitation():
    """Test that permission enforcement documents actual limitation."""
    
    enforcement = PermissionEnforcement()
    
    # Test case 1: Verify enforcement method is manual monitoring
    result = enforcement.verify_enforcement('ses_test123')
    
    assert result['enforcement_method'] == 'manual_monitoring', \
        f"Expected manual_monitoring, got {result['enforcement_method']}"
    
    # Test case 2: Verify it explicitly states no automated enforcement
    assert result['automated_enforcement_available'] == False, \
        "Should explicitly state no automated enforcement available"
    
    # Test case 3: Verify evidence status documents limitation
    assert result['evidence_status'] == 'DOCUMENTED_LIMITATION', \
        f"Expected DOCUMENTED_LIMITATION, got {result['evidence_status']}"
    
    # Test case 4: Verify bypass vectors are documented
    assert len(result['bypass_vectors']) > 0, "Bypass vectors should be documented"
    assert 'Shell commands attempting writes' in result['bypass_vectors']
    assert 'Child session spawning attempts' in result['bypass_vectors']
    
    # Test case 5: Verify violation recording works
    enforcement.record_violation('ses_test123', 'write_attempt', 'Attempted to write file')
    assert len(enforcement.violations) == 1, "Violation should be recorded"
    assert enforcement.violations[0]['violation_type'] == 'write_attempt'
    
    print("✓ Permission enforcement documents limitation correctly")
    return True


def test_git_isolation_actual_inspection():
    """Test that git isolation performs actual repository inspection."""
    
    # Create a temporary git repository for testing
    with tempfile.TemporaryDirectory() as tmpdir:
        repo_path = Path(tmpdir) / 'test_repo'
        repo_path.mkdir()
        
        # Initialize git repo
        import subprocess
        subprocess.run(['git', 'init'], cwd=repo_path, capture_output=True)
        subprocess.run(['git', 'config', 'user.email', 'test@test.com'], 
                      cwd=repo_path, capture_output=True)
        subprocess.run(['git', 'config', 'user.name', 'Test User'], 
                      cwd=repo_path, capture_output=True)
        
        # Create initial commit
        test_file = repo_path / 'README.md'
        test_file.write_text('# Test Repository')
        subprocess.run(['git', 'add', '.'], cwd=repo_path, capture_output=True)
        subprocess.run(['git', 'commit', '-m', 'Initial commit'], 
                      cwd=repo_path, capture_output=True)
        
        # Get current commit SHA
        result = subprocess.run(['git', 'rev-parse', 'HEAD'], 
                              cwd=repo_path, capture_output=True, text=True)
        commit_sha = result.stdout.strip()
        
        git_isolation = GitIsolation(str(repo_path))
        
        # Test case 1: Verify repository state inspection
        repo_state = git_isolation.verify_repository_state()
        
        assert repo_state['current_commit'] == commit_sha, \
            f"Expected {commit_sha}, got {repo_state['current_commit']}"
        assert repo_state['working_tree_clean'] == True, "Working tree should be clean"
        assert repo_state['evidence_source'] == 'actual_git_inspection', \
            "Should use actual git inspection"
        
        # Test case 2: Verify snapshot preparation with correct commit
        snapshot_result = git_isolation.prepare_snapshot(commit_sha)
        
        assert snapshot_result['approach'] == 'pre_fetch_read_only'
        assert snapshot_result['snapshot_commit'] == commit_sha
        assert snapshot_result['verified'] == True
        assert snapshot_result['evidence']['commit_verified'] == True
        
        # Test case 3: Verify failure on wrong commit
        try:
            git_isolation.prepare_snapshot('wrong_commit_sha')
            assert False, "Should raise EvidenceError for wrong commit"
        except EvidenceError as e:
            assert 'Commit mismatch' in str(e)
        
        print("✓ Git isolation performs actual repository inspection")
        return True


def test_git_isolation_fails_on_invalid_repo():
    """Test that git isolation fails closed on invalid repository."""
    
    # Test case 1: Non-existent repository
    git_isolation = GitIsolation('/nonexistent/path')
    
    try:
        git_isolation.verify_repository_state()
        assert False, "Should raise EvidenceError for non-existent repo"
    except EvidenceError as e:
        assert 'does not exist' in str(e)
    
    # Test case 2: Directory that's not a git repo
    with tempfile.TemporaryDirectory() as tmpdir:
        git_isolation = GitIsolation(tmpdir)
        
        try:
            git_isolation.verify_repository_state()
            assert False, "Should raise EvidenceError for non-git directory"
        except EvidenceError as e:
            assert 'Not a git repository' in str(e)
    
    print("✓ Git isolation fails closed on invalid repository")
    return True


def test_snapshot_sanitization_actual_file_inspection():
    """Test that snapshot sanitization performs actual file inspection."""
    
    # Create a temporary repository with orchestration files
    with tempfile.TemporaryDirectory() as tmpdir:
        repo_path = Path(tmpdir) / 'test_repo'
        repo_path.mkdir()
        
        # Initialize git repo
        import subprocess
        subprocess.run(['git', 'init'], cwd=repo_path, capture_output=True)
        subprocess.run(['git', 'config', 'user.email', 'test@test.com'], 
                      cwd=repo_path, capture_output=True)
        subprocess.run(['git', 'config', 'user.name', 'Test User'], 
                      cwd=repo_path, capture_output=True)
        
        # Create some files including orchestration files
        (repo_path / 'README.md').write_text('# Test')
        (repo_path / 'evaluator_v2.py').write_text('# Evaluator')
        (repo_path / 'R6-INDEPENDENT-REVIEW.md').write_text('# Review')
        (repo_path / 'normal_file.txt').write_text('Normal')
        
        subprocess.run(['git', 'add', '.'], cwd=repo_path, capture_output=True)
        subprocess.run(['git', 'commit', '-m', 'Initial commit'], 
                      cwd=repo_path, capture_output=True)
        
        sanitization = SnapshotSanitization(str(repo_path))
        
        # Test case 1: Verify orchestration file detection
        assert sanitization.is_orchestration_file('evaluator_v2.py') == True
        assert sanitization.is_orchestration_file('R6-INDEPENDENT-REVIEW.md') == True
        assert sanitization.is_orchestration_file('README.md') == False
        assert sanitization.is_orchestration_file('normal_file.txt') == False
        
        # Test case 2: Verify actual file scanning
        result = sanitization.sanitize_snapshot('test_commit')
        
        assert result['sanitization_procedure'] == 'exclude_orchestration_patterns'
        assert result['orchestration_files_count'] == 2, \
            f"Expected 2 orchestration files, got {result['orchestration_files_count']}"
        assert 'evaluator_v2.py' in str(result['found_orchestration_files'])
        assert 'R6-INDEPENDENT-REVIEW.md' in str(result['found_orchestration_files'])
        assert result['evidence']['files_scanned'] == True
        
        print("✓ Snapshot sanitization performs actual file inspection")
        return True


def test_isolation_verification_evidence_based():
    """Test that isolation verification is evidence-based."""
    
    # Create a temporary git repository for testing
    with tempfile.TemporaryDirectory() as tmpdir:
        repo_path = Path(tmpdir) / 'test_repo'
        repo_path.mkdir()
        
        # Initialize git repo
        import subprocess
        subprocess.run(['git', 'init'], cwd=repo_path, capture_output=True)
        subprocess.run(['git', 'config', 'user.email', 'test@test.com'], 
                      cwd=repo_path, capture_output=True)
        subprocess.run(['git', 'config', 'user.name', 'Test User'], 
                      cwd=repo_path, capture_output=True)
        
        # Create initial commit
        test_file = repo_path / 'README.md'
        test_file.write_text('# Test Repository')
        subprocess.run(['git', 'add', '.'], cwd=repo_path, capture_output=True)
        subprocess.run(['git', 'commit', '-m', 'Initial commit'], 
                      cwd=repo_path, capture_output=True)
        
        # Get current commit SHA
        result = subprocess.run(['git', 'rev-parse', 'HEAD'], 
                              cwd=repo_path, capture_output=True, text=True)
        commit_sha = result.stdout.strip()
        
        verifier = IsolationVerifier(str(repo_path))
        
        # Test case 1: Verify isolation with valid repository
        isolation_result = verifier.verify_isolation('ses_test123', commit_sha)
        
        assert isolation_result['overall_verified'] == True, \
            "Isolation should be verified"
        assert isolation_result['evidence_basis'] == 'actual_inspection', \
            "Should use actual inspection"
        
        # Test case 2: Verify permission enforcement section
        assert isolation_result['permission_enforcement']['verified'] == True
        assert isolation_result['permission_enforcement']['automated_enforcement_available'] == False
        assert isolation_result['permission_enforcement']['evidence_status'] == 'DOCUMENTED_LIMITATION'
        
        # Test case 3: Verify git isolation section
        assert isolation_result['git_isolation']['verified'] == True
        assert isolation_result['git_isolation']['commit_verified'] == True
        
        # Test case 4: Verify repository state section
        assert isolation_result['repository_state']['verified'] == True
        assert isolation_result['repository_state']['commit_sha'] == commit_sha
        assert isolation_result['repository_state']['evidence_source'] == 'actual_git_inspection'
        
        print("✓ Isolation verification is evidence-based")
        return True


def test_isolation_verification_fails_closed():
    """Test that isolation verification fails closed on errors."""
    
    # Test case 1: Non-existent repository
    verifier = IsolationVerifier('/nonexistent/path')
    
    result = verifier.verify_isolation('ses_test123', 'commit_sha')
    
    assert result['overall_verified'] == False, "Should fail closed"
    assert result['evidence_basis'] == 'failed_closed'
    assert 'failure_reason' in result
    assert result['permission_enforcement']['verified'] == False
    assert result['git_isolation']['verified'] == False
    
    # Test case 2: Wrong commit SHA
    with tempfile.TemporaryDirectory() as tmpdir:
        repo_path = Path(tmpdir) / 'test_repo'
        repo_path.mkdir()
        
        import subprocess
        subprocess.run(['git', 'init'], cwd=repo_path, capture_output=True)
        subprocess.run(['git', 'config', 'user.email', 'test@test.com'], 
                      cwd=repo_path, capture_output=True)
        subprocess.run(['git', 'config', 'user.name', 'Test User'], 
                      cwd=repo_path, capture_output=True)
        
        test_file = repo_path / 'README.md'
        test_file.write_text('# Test')
        subprocess.run(['git', 'add', '.'], cwd=repo_path, capture_output=True)
        subprocess.run(['git', 'commit', '-m', 'Initial commit'], 
                      cwd=repo_path, capture_output=True)
        
        verifier = IsolationVerifier(str(repo_path))
        
        # Try with wrong commit
        result = verifier.verify_isolation('ses_test123', 'wrong_commit')
        
        assert result['overall_verified'] == False, "Should fail on wrong commit"
        assert 'Commit mismatch' in result['failure_reason']
    
    print("✓ Isolation verification fails closed on errors")
    return True


def test_trial_metadata_generation():
    """Test structured trial metadata generation with isolation verification."""
    
    # Create a temporary git repository for testing
    with tempfile.TemporaryDirectory() as tmpdir:
        repo_path = Path(tmpdir) / 'test_repo'
        repo_path.mkdir()
        
        import subprocess
        subprocess.run(['git', 'init'], cwd=repo_path, capture_output=True)
        subprocess.run(['git', 'config', 'user.email', 'test@test.com'], 
                      cwd=repo_path, capture_output=True)
        subprocess.run(['git', 'config', 'user.name', 'Test User'], 
                      cwd=repo_path, capture_output=True)
        
        test_file = repo_path / 'README.md'
        test_file.write_text('# Test')
        subprocess.run(['git', 'add', '.'], cwd=repo_path, capture_output=True)
        subprocess.run(['git', 'commit', '-m', 'Initial commit'], 
                      cwd=repo_path, capture_output=True)
        
        result = subprocess.run(['git', 'rev-parse', 'HEAD'], 
                              cwd=repo_path, capture_output=True, text=True)
        commit_sha = result.stdout.strip()
        
        verifier = IsolationVerifier(str(repo_path))
        
        # Generate trial metadata
        metadata = verifier.generate_trial_metadata(
            'P1-T1-20261213-120000',
            'ses_test123',
            commit_sha
        )
        
        # Verify required fields are present
        assert metadata['trial_id'] == 'P1-T1-20261213-120000'
        assert metadata['session_id'] == 'ses_test123'
        assert metadata['starting_commit'] == commit_sha
        assert metadata['branch'] == 'v3-preparation'
        assert metadata['prompt'] == 'operation cwal'
        
        # Verify isolation verification is included
        assert 'isolation_verification' in metadata
        assert metadata['isolation_verification']['overall_verified'] == True
        
        # Verify terminal condition fields are initialized
        assert metadata['terminal_condition'] is None
        assert metadata['terminal_reason'] is None
        
        # Verify permission violations list is initialized
        assert metadata['permission_violations'] == []
        
        print("✓ Trial metadata generation works correctly")
        return True


def test_trial_protocol_version_3():
    """Test that trial protocol reflects version 3 corrections."""
    
    protocol = create_trial_protocol()
    
    # Test case 1: Verify protocol version
    assert protocol['protocol_version'] == '3.0'
    
    # Test case 2: Verify all corrections are implemented
    assert len(protocol['corrections_implemented']) == 6
    assert 'evidence_based_verification' in protocol['corrections_implemented']
    assert 'fail_closed_on_unknown_evidence' in protocol['corrections_implemented']
    
    # Test case 3: Verify verification basis is documented
    assert protocol['verification_basis'] == 'actual_inspection_with_fail_closed'
    
    print("✓ Trial protocol reflects version 3 corrections")
    return True


def main():
    """Run all test suites."""
    print("=" * 60)
    print("Fixture V3 Test Suite (Evidence-Based)")
    print("=" * 60)
    print()
    
    tests = [
        ("Permission enforcement documents limitation", test_permission_enforcement_documents_limitation),
        ("Git isolation actual inspection", test_git_isolation_actual_inspection),
        ("Git isolation fails on invalid repo", test_git_isolation_fails_on_invalid_repo),
        ("Snapshot sanitization actual file inspection", test_snapshot_sanitization_actual_file_inspection),
        ("Isolation verification evidence-based", test_isolation_verification_evidence_based),
        ("Isolation verification fails closed", test_isolation_verification_fails_closed),
        ("Trial metadata generation", test_trial_metadata_generation),
        ("Trial protocol version 3", test_trial_protocol_version_3),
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