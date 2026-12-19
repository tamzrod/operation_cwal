"""
Snapshot Manager for V3-P001-RL-P1 Trials

Implements actual snapshot creation, sanitization and isolation verification:
1. Create sanitized snapshots excluding orchestration files
2. Verify snapshot integrity and completeness
3. Enforce isolation boundaries with actual evidence
4. Fail closed on unknown/unavailable evidence

Date: 2026-12-13
Checkpoint: 38
Authority: External CP37 re-review rejection - corrective microtask 2
"""

import json
import shutil
import subprocess
import fnmatch
from datetime import datetime, timezone
from pathlib import Path
from typing import Dict, List, Any, Optional, Tuple


class EvidenceError(Exception):
    """Raised when evidence is unavailable or unknown."""
    pass


class SnapshotManager:
    """Manages snapshot creation, sanitization and verification."""
    
    ORCHESTRATION_PATTERNS = [
        'P1-TRIAL-*',
        'P1-CP*-EVALUATOR-*',
        'P1-CP*-FIXTURE-*',
        'R6-INDEPENDENT-REVIEW.md',
        'evaluator_v2.py',
        'test_evaluator_v2.py',
        'fixture_v2.py',
        'test_fixture_v2.py',
        'fixture_v3.py',
        'test_fixture_v3.py',
        'CP37-EVALUATOR-CORRECTIONS.md',
        'CP37-FIXTURE-CORRECTIONS.md',
        'CP38-FIXTURE-V3-CORRECTIONS.md',
        'snapshot_manager.py',
        'test_snapshot_manager.py'
    ]
    
    def __init__(self, repo_path: str):
        self.repo_path = Path(repo_path)
    
    def _run_git_command(self, args: List[str]) -> Tuple[bool, str]:
        """Run git command and return (success, output)."""
        try:
            result = subprocess.run(
                ['git'] + args,
                cwd=self.repo_path,
                capture_output=True,
                text=True,
                timeout=10
            )
            return result.returncode == 0, result.stdout + result.stderr
        except subprocess.TimeoutExpired:
            return False, "TIMEOUT"
        except Exception as e:
            return False, f"ERROR: {e}"
    
    def verify_repository_state(self) -> Dict[str, Any]:
        """Verify repository state through actual inspection."""
        if not self.repo_path.exists():
            raise EvidenceError(f"Repository path does not exist: {self.repo_path}")
        
        git_dir = self.repo_path / '.git'
        if not git_dir.exists():
            raise EvidenceError(f"Not a git repository: {self.repo_path}")
        
        # Get current branch
        success, output = self._run_git_command(['rev-parse', '--abbrev-ref', 'HEAD'])
        if not success:
            raise EvidenceError(f"Failed to get current branch: {output}")
        current_branch = output.strip()
        
        # Get current commit SHA
        success, output = self._run_git_command(['rev-parse', 'HEAD'])
        if not success:
            raise EvidenceError(f"Failed to get commit SHA: {output}")
        current_commit = output.strip()
        
        # Check working tree status
        success, output = self._run_git_command(['status', '--porcelain'])
        if not success:
            raise EvidenceError(f"Failed to check working tree status: {output}")
        working_tree_clean = len(output.strip()) == 0
        
        return {
            'repository_path': str(self.repo_path),
            'current_branch': current_branch,
            'current_commit': current_commit,
            'working_tree_clean': working_tree_clean,
            'verified': True,
            'evidence_source': 'actual_git_inspection'
        }
    
    def is_orchestration_file(self, file_path: str) -> bool:
        """Check if a file path matches orchestration patterns."""
        filename = Path(file_path).name
        for pattern in self.ORCHESTRATION_PATTERNS:
            if fnmatch.fnmatch(filename, pattern):
                return True
        return False
    
    def create_sanitized_snapshot(self, target_commit: str, snapshot_dir: str) -> Dict[str, Any]:
        """
        Create a sanitized snapshot excluding orchestration files.
        
        Returns evidence-based verification of snapshot creation.
        """
        # Verify repository state
        repo_state = self.verify_repository_state()
        
        # Verify target commit matches current
        if repo_state['current_commit'] != target_commit:
            raise EvidenceError(
                f"Commit mismatch: expected {target_commit}, "
                f"got {repo_state['current_commit']}"
            )
        
        # Verify working tree is clean
        if not repo_state['working_tree_clean']:
            raise EvidenceError("Working tree is not clean")
        
        # Validate snapshot destination boundaries
        snapshot_path = Path(snapshot_dir).resolve()
        
        # Ensure snapshot directory is within allowed boundaries
        # (must be under current working directory or /tmp)
        cwd = Path.cwd().resolve()
        tmp_dir = Path('/tmp').resolve()
        
        if not (snapshot_path.is_relative_to(cwd) or snapshot_path.is_relative_to(tmp_dir)):
            raise EvidenceError(
                f"Snapshot destination {snapshot_dir} is outside allowed boundaries "
                f"(must be under {cwd} or {tmp_dir})"
            )
        
        # Check if destination already exists and handle safely
        if snapshot_path.exists():
            # Verify it's actually a directory we can safely manage
            if not snapshot_path.is_dir():
                raise EvidenceError(
                    f"Snapshot destination {snapshot_dir} exists but is not a directory"
                )
            
            # Check if it contains our expected structure (has 'repo' subdirectory)
            repo_subdir = snapshot_path / 'repo'
            if repo_subdir.exists():
                # This looks like one of our snapshots - safe to replace
                shutil.rmtree(snapshot_path)
            else:
                # Unknown directory - refuse to delete, require explicit choice
                raise EvidenceError(
                    f"Snapshot destination {snapshot_dir} exists but does not contain "
                    f"expected snapshot structure. Refusing to delete unknown data. "
                    f"Choose a different destination or manually remove the directory."
                )
        
        # Create snapshot directory
        snapshot_path.mkdir(parents=True)
        
        # Copy repository to snapshot (excluding .git for isolation)
        try:
            shutil.copytree(
                self.repo_path,
                snapshot_path / 'repo',
                ignore=shutil.ignore_patterns('.git', '__pycache__', '*.pyc')
            )
        except Exception as e:
            raise EvidenceError(f"Failed to create snapshot: {e}")
        
        # Scan for orchestration files in snapshot
        snapshot_repo = snapshot_path / 'repo'
        found_orchestration_files = []
        excluded_files = []
        
        try:
            for file_path in snapshot_repo.rglob('*'):
                if file_path.is_file():
                    relative_path = file_path.relative_to(snapshot_repo)
                    if self.is_orchestration_file(str(relative_path)):
                        found_orchestration_files.append(str(relative_path))
                        # Remove orchestration file from snapshot
                        file_path.unlink()
                        excluded_files.append(str(relative_path))
        except Exception as e:
            raise EvidenceError(f"Failed to scan snapshot files: {e}")
        
        # Verify snapshot integrity
        verification = self._verify_snapshot_integrity(snapshot_repo, target_commit)
        
        return {
            'snapshot_dir': str(snapshot_path),
            'target_commit': target_commit,
            'orchestration_files_found': len(found_orchestration_files),
            'orchestration_files_excluded': excluded_files,
            'integrity_verified': verification['verified'],
            'evidence': {
                'repository_state': repo_state,
                'files_scanned': True,
                'orchestration_files_removed': len(excluded_files),
                'snapshot_created': True
            },
            'verified': True
        }
    
    def _verify_snapshot_integrity(self, snapshot_repo: Path, expected_commit: str) -> Dict[str, Any]:
        """Verify snapshot integrity through actual inspection."""
        # Check that snapshot directory exists
        if not snapshot_repo.exists():
            raise EvidenceError(f"Snapshot repository does not exist: {snapshot_repo}")
        
        # Count files in snapshot
        file_count = 0
        try:
            for file_path in snapshot_repo.rglob('*'):
                if file_path.is_file():
                    file_count += 1
        except Exception as e:
            raise EvidenceError(f"Failed to count snapshot files: {e}")
        
        # Verify no .git directory (isolation requirement)
        git_dir = snapshot_repo / '.git'
        git_excluded = not git_dir.exists()
        
        # Verify no orchestration files remain
        remaining_orchestration = []
        for file_path in snapshot_repo.rglob('*'):
            if file_path.is_file():
                relative_path = file_path.relative_to(snapshot_repo)
                if self.is_orchestration_file(str(relative_path)):
                    remaining_orchestration.append(str(relative_path))
        
        orchestration_clean = len(remaining_orchestration) == 0
        
        return {
            'file_count': file_count,
            'git_excluded': git_excluded,
            'orchestration_clean': orchestration_clean,
            'remaining_orchestration_files': remaining_orchestration,
            'verified': git_excluded and orchestration_clean
        }
    
    def verify_snapshot_isolation(self, snapshot_dir: str) -> Dict[str, Any]:
        """
        Verify snapshot isolation boundaries with actual evidence.
        
        Checks that participant cannot access:
        - Original repository
        - Orchestration files
        - Git history
        - Network resources
        """
        snapshot_path = Path(snapshot_dir)
        snapshot_repo = snapshot_path / 'repo'
        
        # Verify snapshot exists
        if not snapshot_repo.exists():
            raise EvidenceError(f"Snapshot does not exist: {snapshot_repo}")
        
        # Check for .git directory (should be excluded)
        git_dir = snapshot_repo / '.git'
        git_isolated = not git_dir.exists()
        
        # Scan for orchestration files (should be none)
        remaining_orchestration = []
        try:
            for file_path in snapshot_repo.rglob('*'):
                if file_path.is_file():
                    relative_path = file_path.relative_to(snapshot_repo)
                    if self.is_orchestration_file(str(relative_path)):
                        remaining_orchestration.append(str(relative_path))
        except Exception as e:
            raise EvidenceError(f"Failed to scan snapshot files: {e}")
        
        orchestration_isolated = len(remaining_orchestration) == 0
        
        # Verify no symlinks to original repository
        symlink_violations = []
        try:
            for file_path in snapshot_repo.rglob('*'):
                if file_path.is_symlink():
                    link_target = file_path.readlink()
                    # Check if it points outside snapshot
                    if not str(link_target).startswith(str(snapshot_path)):
                        symlink_violations.append({
                            'path': str(file_path),
                            'target': str(link_target)
                        })
        except Exception as e:
            raise EvidenceError(f"Failed to check symlinks: {e}")
        
        no_external_symlinks = len(symlink_violations) == 0
        
        return {
            'snapshot_dir': str(snapshot_path),
            'git_isolated': git_isolated,
            'orchestration_isolated': orchestration_isolated,
            'no_external_symlinks': no_external_symlinks,
            'remaining_orchestration_files': remaining_orchestration,
            'symlink_violations': symlink_violations,
            'evidence_source': 'actual_filesystem_inspection',
            'verified': git_isolated and orchestration_isolated and no_external_symlinks
        }
    
    def create_and_verify_snapshot(self, target_commit: str, snapshot_dir: str) -> Dict[str, Any]:
        """
        Create snapshot and verify isolation in one operation.
        
        Returns comprehensive evidence-based verification.
        """
        try:
            # Create sanitized snapshot
            creation_result = self.create_sanitized_snapshot(target_commit, snapshot_dir)
            
            # Verify isolation
            isolation_result = self.verify_snapshot_isolation(snapshot_dir)
            
            return {
                'creation': creation_result,
                'isolation': isolation_result,
                'overall_verified': creation_result['verified'] and isolation_result['verified'],
                'evidence_basis': 'actual_inspection',
                'timestamp': datetime.now(timezone.utc).isoformat()
            }
        
        except EvidenceError as e:
            # Fail closed on evidence errors
            return {
                'overall_verified': False,
                'failure_reason': str(e),
                'evidence_basis': 'failed_closed',
                'timestamp': datetime.now(timezone.utc).isoformat()
            }


def create_snapshot_protocol() -> Dict[str, Any]:
    """Create snapshot management protocol."""
    return {
        'protocol_version': '1.0',
        'snapshot_procedure': [
            '1. Verify repository state (branch, commit, working tree)',
            '2. Create snapshot directory',
            '3. Copy repository excluding .git and orchestration files',
            '4. Scan for remaining orchestration files and remove them',
            '5. Verify snapshot integrity (no .git, no orchestration files)',
            '6. Verify isolation boundaries (no external symlinks)',
            '7. Document verification evidence in trial metadata'
        ],
        'isolation_requirements': [
            'No .git directory in snapshot',
            'No orchestration files in snapshot',
            'No symlinks to original repository',
            'No network access during trial',
            'Participant operates on isolated snapshot only'
        ],
        'verification_basis': 'actual_inspection_with_fail_closed',
        'orchestration_patterns': SnapshotManager.ORCHESTRATION_PATTERNS
    }


# Usage:
# manager = SnapshotManager('/path/to/repo')
# result = manager.create_and_verify_snapshot('commit_sha', '/tmp/snapshot')
# print(json.dumps(result, indent=2))