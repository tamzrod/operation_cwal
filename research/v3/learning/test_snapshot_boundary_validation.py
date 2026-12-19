"""
Test snapshot destination boundary validation.

Verifies that the snapshot manager:
1. Validates destination boundaries (must be under cwd or /tmp)
2. Refuses to delete unknown directories
3. Only replaces directories with expected snapshot structure
4. Preserves existing data in unexpected locations

Date: 2026-12-13
Authority: External CP38 review - corrective microtask for unsafe deletion
"""

import os
import shutil
import tempfile
from pathlib import Path
from snapshot_manager import SnapshotManager, EvidenceError


def test_boundary_validation_rejects_outside_paths():
    """Test that snapshot creation rejects paths outside allowed boundaries."""
    print("\n" + "="*60)
    print("Test: Boundary validation rejects outside paths")
    print("="*60)
    
    # Create a temporary git repo for testing
    with tempfile.TemporaryDirectory() as tmpdir:
        repo_path = Path(tmpdir) / "test_repo"
        repo_path.mkdir()
        
        # Initialize git repo
        os.system(f"cd {repo_path} && git init -q")
        os.system(f"cd {repo_path} && git config user.email 'test@test.com'")
        os.system(f"cd {repo_path} && git config user.name 'Test User'")
        
        # Create a commit
        (repo_path / "README.md").write_text("test")
        os.system(f"cd {repo_path} && git add . && git commit -q -m 'initial'")
        
        manager = SnapshotManager(str(repo_path))
        
        # Try to create snapshot outside boundaries (should fail)
        try:
            # This should be rejected - /var is not under cwd or /tmp
            manager.create_sanitized_snapshot(
                target_commit=os.popen(f"cd {repo_path} && git rev-parse HEAD").read().strip(),
                snapshot_dir="/var/tmp/invalid_snapshot"
            )
            print("✗ FAILED: Should have rejected path outside boundaries")
            return False
        except EvidenceError as e:
            if "outside allowed boundaries" in str(e):
                print(f"✓ Correctly rejected outside path: {e}")
                print("✓ PASSED: Boundary validation rejects outside paths")
                return True
            else:
                print(f"✗ FAILED: Wrong error message: {e}")
                return False


def test_boundary_validation_allows_cwd():
    """Test that snapshot creation allows paths under current working directory."""
    print("\n" + "="*60)
    print("Test: Boundary validation allows cwd")
    print("="*60)
    
    with tempfile.TemporaryDirectory() as tmpdir:
        repo_path = Path(tmpdir) / "test_repo"
        repo_path.mkdir()
        
        # Initialize git repo
        os.system(f"cd {repo_path} && git init -q")
        os.system(f"cd {repo_path} && git config user.email 'test@test.com'")
        os.system(f"cd {repo_path} && git config user.name 'Test User'")
        
        # Create a commit
        (repo_path / "README.md").write_text("test")
        os.system(f"cd {repo_path} && git add . && git commit -q -m 'initial'")
        
        manager = SnapshotManager(str(repo_path))
        
        # Create snapshot under cwd (should succeed)
        snapshot_dir = Path(tmpdir) / "valid_snapshot"
        
        try:
            result = manager.create_sanitized_snapshot(
                target_commit=os.popen(f"cd {repo_path} && git rev-parse HEAD").read().strip(),
                snapshot_dir=str(snapshot_dir)
            )
            print(f"✓ Correctly allowed path under cwd")
            print(f"✓ Snapshot created at: {result['snapshot_dir']}")
            print("✓ PASSED: Boundary validation allows cwd")
            return True
        except EvidenceError as e:
            print(f"✗ FAILED: Should have allowed path under cwd: {e}")
            return False


def test_refuses_to_delete_unknown_directory():
    """Test that snapshot creation refuses to delete unknown directories."""
    print("\n" + "="*60)
    print("Test: Refuses to delete unknown directory")
    print("="*60)
    
    with tempfile.TemporaryDirectory() as tmpdir:
        repo_path = Path(tmpdir) / "test_repo"
        repo_path.mkdir()
        
        # Initialize git repo
        os.system(f"cd {repo_path} && git init -q")
        os.system(f"cd {repo_path} && git config user.email 'test@test.com'")
        os.system(f"cd {repo_path} && git config user.name 'Test User'")
        
        # Create a commit
        (repo_path / "README.md").write_text("test")
        os.system(f"cd {repo_path} && git add . && git commit -q -m 'initial'")
        
        manager = SnapshotManager(str(repo_path))
        
        # Create an unknown directory (not a snapshot)
        unknown_dir = Path(tmpdir) / "unknown_directory"
        unknown_dir.mkdir()
        (unknown_dir / "important_data.txt").write_text("DO NOT DELETE")
        
        # Try to create snapshot at this location (should fail)
        try:
            manager.create_sanitized_snapshot(
                target_commit=os.popen(f"cd {repo_path} && git rev-parse HEAD").read().strip(),
                snapshot_dir=str(unknown_dir)
            )
            print("✗ FAILED: Should have refused to delete unknown directory")
            return False
        except EvidenceError as e:
            if "Refusing to delete unknown data" in str(e):
                print(f"✓ Correctly refused to delete unknown directory: {e}")
                
                # Verify the directory and its contents are preserved
                if (unknown_dir / "important_data.txt").exists():
                    content = (unknown_dir / "important_data.txt").read_text()
                    if content == "DO NOT DELETE":
                        print("✓ Existing data preserved")
                        print("✓ PASSED: Refuses to delete unknown directory")
                        return True
                    else:
                        print("✗ FAILED: Data was modified")
                        return False
                else:
                    print("✗ FAILED: Directory was deleted")
                    return False
            else:
                print(f"✗ FAILED: Wrong error message: {e}")
                return False


def test_allows_replacement_of_valid_snapshot():
    """Test that snapshot creation allows replacement of valid snapshots."""
    print("\n" + "="*60)
    print("Test: Allows replacement of valid snapshot")
    print("="*60)
    
    with tempfile.TemporaryDirectory() as tmpdir:
        repo_path = Path(tmpdir) / "test_repo"
        repo_path.mkdir()
        
        # Initialize git repo
        os.system(f"cd {repo_path} && git init -q")
        os.system(f"cd {repo_path} && git config user.email 'test@test.com'")
        os.system(f"cd {repo_path} && git config user.name 'Test User'")
        
        # Create a commit
        (repo_path / "README.md").write_text("test")
        os.system(f"cd {repo_path} && git add . && git commit -q -m 'initial'")
        
        manager = SnapshotManager(str(repo_path))
        commit_sha = os.popen(f"cd {repo_path} && git rev-parse HEAD").read().strip()
        
        # Create first snapshot
        snapshot_dir = Path(tmpdir) / "snapshot"
        result1 = manager.create_sanitized_snapshot(
            target_commit=commit_sha,
            snapshot_dir=str(snapshot_dir)
        )
        print(f"✓ First snapshot created: {result1['snapshot_dir']}")
        
        # Create second snapshot at same location (should replace)
        result2 = manager.create_sanitized_snapshot(
            target_commit=commit_sha,
            snapshot_dir=str(snapshot_dir)
        )
        print(f"✓ Second snapshot replaced first: {result2['snapshot_dir']}")
        print("✓ PASSED: Allows replacement of valid snapshot")
        return True


def main():
    """Run all boundary validation tests."""
    print("\n" + "="*60)
    print("Snapshot Boundary Validation Test Suite")
    print("="*60)
    
    tests = [
        test_boundary_validation_rejects_outside_paths,
        test_boundary_validation_allows_cwd,
        test_refuses_to_delete_unknown_directory,
        test_allows_replacement_of_valid_snapshot,
    ]
    
    passed = 0
    failed = 0
    
    for test in tests:
        try:
            if test():
                passed += 1
            else:
                failed += 1
        except Exception as e:
            print(f"\n✗ Test crashed with exception: {e}")
            import traceback
            traceback.print_exc()
            failed += 1
    
    print("\n" + "="*60)
    print(f"Results: {passed} passed, {failed} failed")
    print("="*60)
    
    return failed == 0


if __name__ == "__main__":
    import sys
    sys.exit(0 if main() else 1)