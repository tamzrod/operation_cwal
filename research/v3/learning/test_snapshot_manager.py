"""
Test suite for snapshot manager (snapshot_manager.py)

Validates actual snapshot creation, sanitization and isolation verification:
1. Create sanitized snapshots excluding orchestration files
2. Verify snapshot integrity and completeness
3. Enforce isolation boundaries with actual evidence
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

from snapshot_manager import (
    SnapshotManager,
    EvidenceError,
    create_snapshot_protocol
)


def test_repository_state_verification():
    """Test actual repository state verification."""
    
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
        
        manager = SnapshotManager(str(repo_path))
        
        # Test case 1: Verify repository state
        repo_state = manager.verify_repository_state()
        
        assert repo_state['current_commit'] == commit_sha
        assert repo_state['working_tree_clean'] == True
        assert repo_state['evidence_source'] == 'actual_git_inspection'
        assert repo_state['verified'] == True
        
        print("✓ Repository state verification works correctly")
        return True


def test_repository_state_fails_on_invalid_repo():
    """Test that repository state verification fails closed on invalid repos."""
    
    # Test case 1: Non-existent repository
    manager = SnapshotManager('/nonexistent/path')
    
    try:
        manager.verify_repository_state()
        assert False, "Should raise EvidenceError for non-existent repo"
    except EvidenceError as e:
        assert 'does not exist' in str(e)
    
    # Test case 2: Directory that's not a git repo
    with tempfile.TemporaryDirectory() as tmpdir:
        manager = SnapshotManager(tmpdir)
        
        try:
            manager.verify_repository_state()
            assert False, "Should raise EvidenceError for non-git directory"
        except EvidenceError as e:
            assert 'Not a git repository' in str(e)
    
    print("✓ Repository state verification fails closed on invalid repos")
    return True


def test_orchestration_file_detection():
    """Test orchestration file pattern detection."""
    
    with tempfile.TemporaryDirectory() as tmpdir:
        manager = SnapshotManager(tmpdir)
        
        # Test case 1: Orchestration files should be detected
        assert manager.is_orchestration_file('evaluator_v2.py') == True
        assert manager.is_orchestration_file('fixture_v3.py') == True
        assert manager.is_orchestration_file('R6-INDEPENDENT-REVIEW.md') == True
        assert manager.is_orchestration_file('P1-TRIAL-LOG.md') == True
        
        # Test case 2: Non-orchestration files should not be detected
        assert manager.is_orchestration_file('README.md') == False
        assert manager.is_orchestration_file('main.go') == False
        assert manager.is_orchestration_file('workflow/v2/state.md') == False
    
    print("✓ Orchestration file detection works correctly")
    return True


def test_sanitized_snapshot_creation():
    """Test actual sanitized snapshot creation."""
    
    # Create a temporary git repository with orchestration files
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
        
        # Create files including orchestration files
        (repo_path / 'README.md').write_text('# Test')
        (repo_path / 'main.go').write_text('package main')
        (repo_path / 'evaluator_v2.py').write_text('# Evaluator')
        (repo_path / 'R6-INDEPENDENT-REVIEW.md').write_text('# Review')
        
        subprocess.run(['git', 'add', '.'], cwd=repo_path, capture_output=True)
        subprocess.run(['git', 'commit', '-m', 'Initial commit'], 
                      cwd=repo_path, capture_output=True)
        
        # Get current commit SHA
        result = subprocess.run(['git', 'rev-parse', 'HEAD'], 
                              cwd=repo_path, capture_output=True, text=True)
        commit_sha = result.stdout.strip()
        
        manager = SnapshotManager(str(repo_path))
        snapshot_dir = Path(tmpdir) / 'snapshot'
        
        # Test case 1: Create sanitized snapshot
        creation_result = manager.create_sanitized_snapshot(commit_sha, str(snapshot_dir))
        
        assert creation_result['verified'] == True
        assert creation_result['target_commit'] == commit_sha
        assert creation_result['orchestration_files_found'] == 2
        assert len(creation_result['orchestration_files_excluded']) == 2
        assert creation_result['evidence']['files_scanned'] == True
        
        # Test case 2: Verify orchestration files were removed
        snapshot_repo = snapshot_dir / 'repo'
        assert not (snapshot_repo / 'evaluator_v2.py').exists()
        assert not (snapshot_repo / 'R6-INDEPENDENT-REVIEW.md').exists()
        
        # Test case 3: Verify non-orchestration files remain
        assert (snapshot_repo / 'README.md').exists()
        assert (snapshot_repo / 'main.go').exists()
        
        print("✓ Sanitized snapshot creation works correctly")
        return True


def test_snapshot_creation_fails_on_wrong_commit():
    """Test that snapshot creation fails on wrong commit."""
    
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
        
        manager = SnapshotManager(str(repo_path))
        snapshot_dir = Path(tmpdir) / 'snapshot'
        
        # Try with wrong commit
        try:
            manager.create_sanitized_snapshot('wrong_commit', str(snapshot_dir))
            assert False, "Should raise EvidenceError for wrong commit"
        except EvidenceError as e:
            assert 'Commit mismatch' in str(e)
    
    print("✓ Snapshot creation fails on wrong commit")
    return True


def test_snapshot_integrity_verification():
    """Test snapshot integrity verification."""
    
    with tempfile.TemporaryDirectory() as tmpdir:
        repo_path = Path(tmpdir) / 'test_repo'
        repo_path.mkdir()
        
        import subprocess
        subprocess.run(['git', 'init'], cwd=repo_path, capture_output=True)
        subprocess.run(['git', 'config', 'user.email', 'test@test.com'], 
                      cwd=repo_path, capture_output=True)
        subprocess.run(['git', 'config', 'user.name', 'Test User'], 
                      cwd=repo_path, capture_output=True)
        
        (repo_path / 'README.md').write_text('# Test')
        (repo_path / 'evaluator_v2.py').write_text('# Evaluator')
        
        subprocess.run(['git', 'add', '.'], cwd=repo_path, capture_output=True)
        subprocess.run(['git', 'commit', '-m', 'Initial commit'], 
                      cwd=repo_path, capture_output=True)
        
        result = subprocess.run(['git', 'rev-parse', 'HEAD'], 
                              cwd=repo_path, capture_output=True, text=True)
        commit_sha = result.stdout.strip()
        
        manager = SnapshotManager(str(repo_path))
        snapshot_dir = Path(tmpdir) / 'snapshot'
        
        # Create snapshot
        manager.create_sanitized_snapshot(commit_sha, str(snapshot_dir))
        
        # Verify integrity
        snapshot_repo = snapshot_dir / 'repo'
        integrity = manager._verify_snapshot_integrity(snapshot_repo, commit_sha)
        
        assert integrity['verified'] == True
        assert integrity['git_excluded'] == True
        assert integrity['orchestration_clean'] == True
        assert integrity['file_count'] > 0
    
    print("✓ Snapshot integrity verification works correctly")
    return True


def test_snapshot_isolation_verification():
    """Test snapshot isolation boundary verification."""
    
    with tempfile.TemporaryDirectory() as tmpdir:
        repo_path = Path(tmpdir) / 'test_repo'
        repo_path.mkdir()
        
        import subprocess
        subprocess.run(['git', 'init'], cwd=repo_path, capture_output=True)
        subprocess.run(['git', 'config', 'user.email', 'test@test.com'], 
                      cwd=repo_path, capture_output=True)
        subprocess.run(['git', 'config', 'user.name', 'Test User'], 
                      cwd=repo_path, capture_output=True)
        
        (repo_path / 'README.md').write_text('# Test')
        
        subprocess.run(['git', 'add', '.'], cwd=repo_path, capture_output=True)
        subprocess.run(['git', 'commit', '-m', 'Initial commit'], 
                      cwd=repo_path, capture_output=True)
        
        result = subprocess.run(['git', 'rev-parse', 'HEAD'], 
                              cwd=repo_path, capture_output=True, text=True)
        commit_sha = result.stdout.strip()
        
        manager = SnapshotManager(str(repo_path))
        snapshot_dir = Path(tmpdir) / 'snapshot'
        
        # Create snapshot
        manager.create_sanitized_snapshot(commit_sha, str(snapshot_dir))
        
        # Verify isolation
        isolation = manager.verify_snapshot_isolation(str(snapshot_dir))
        
        assert isolation['verified'] == True
        assert isolation['git_isolated'] == True
        assert isolation['orchestration_isolated'] == True
        assert isolation['no_external_symlinks'] == True
        assert isolation['evidence_source'] == 'actual_filesystem_inspection'
    
    print("✓ Snapshot isolation verification works correctly")
    return True


def test_combined_snapshot_creation_and_verification():
    """Test combined snapshot creation and isolation verification."""
    
    with tempfile.TemporaryDirectory() as tmpdir:
        repo_path = Path(tmpdir) / 'test_repo'
        repo_path.mkdir()
        
        import subprocess
        subprocess.run(['git', 'init'], cwd=repo_path, capture_output=True)
        subprocess.run(['git', 'config', 'user.email', 'test@test.com'], 
                      cwd=repo_path, capture_output=True)
        subprocess.run(['git', 'config', 'user.name', 'Test User'], 
                      cwd=repo_path, capture_output=True)
        
        (repo_path / 'README.md').write_text('# Test')
        (repo_path / 'evaluator_v2.py').write_text('# Evaluator')
        
        subprocess.run(['git', 'add', '.'], cwd=repo_path, capture_output=True)
        subprocess.run(['git', 'commit', '-m', 'Initial commit'], 
                      cwd=repo_path, capture_output=True)
        
        result = subprocess.run(['git', 'rev-parse', 'HEAD'], 
                              cwd=repo_path, capture_output=True, text=True)
        commit_sha = result.stdout.strip()
        
        manager = SnapshotManager(str(repo_path))
        snapshot_dir = Path(tmpdir) / 'snapshot'
        
        # Create and verify in one operation
        combined_result = manager.create_and_verify_snapshot(commit_sha, str(snapshot_dir))
        
        assert combined_result['overall_verified'] == True
        assert combined_result['evidence_basis'] == 'actual_inspection'
        assert 'creation' in combined_result
        assert 'isolation' in combined_result
        assert combined_result['creation']['verified'] == True
        assert combined_result['isolation']['verified'] == True
    
    print("✓ Combined snapshot creation and verification works correctly")
    return True


def test_combined_fails_closed_on_error():
    """Test that combined operation fails closed on errors."""
    
    # Test with non-existent repository
    manager = SnapshotManager('/nonexistent/path')
    snapshot_dir = '/tmp/test_snapshot'
    
    result = manager.create_and_verify_snapshot('commit_sha', snapshot_dir)
    
    assert result['overall_verified'] == False
    assert result['evidence_basis'] == 'failed_closed'
    assert 'failure_reason' in result
    
    print("✓ Combined operation fails closed on errors")
    return True


def test_snapshot_protocol():
    """Test snapshot management protocol."""
    
    protocol = create_snapshot_protocol()
    
    assert protocol['protocol_version'] == '1.0'
    assert len(protocol['snapshot_procedure']) == 7
    assert len(protocol['isolation_requirements']) == 5
    assert protocol['verification_basis'] == 'actual_inspection_with_fail_closed'
    assert len(protocol['orchestration_patterns']) > 0
    
    print("✓ Snapshot protocol is complete")
    return True


def main():
    """Run all test suites."""
    print("=" * 60)
    print("Snapshot Manager Test Suite")
    print("=" * 60)
    print()
    
    tests = [
        ("Repository state verification", test_repository_state_verification),
        ("Repository state fails on invalid repo", test_repository_state_fails_on_invalid_repo),
        ("Orchestration file detection", test_orchestration_file_detection),
        ("Sanitized snapshot creation", test_sanitized_snapshot_creation),
        ("Snapshot creation fails on wrong commit", test_snapshot_creation_fails_on_wrong_commit),
        ("Snapshot integrity verification", test_snapshot_integrity_verification),
        ("Snapshot isolation verification", test_snapshot_isolation_verification),
        ("Combined snapshot creation and verification", test_combined_snapshot_creation_and_verification),
        ("Combined fails closed on error", test_combined_fails_closed_on_error),
        ("Snapshot protocol", test_snapshot_protocol),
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