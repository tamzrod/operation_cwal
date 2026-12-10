#!/usr/bin/env python3
"""
M2 Test Harness — Reproduce validity regression and no-change planner behavior

Creates synthetic ICC manifests with known states and tests:
1. Structural validation
2. Maintenance planning (no-change behavior)
3. Validity transition logic
4. Context usage measurements
"""

import json
import os
import shutil
import subprocess
import sys
import tempfile
from pathlib import Path
from typing import Dict, List, Any

# Add research engine to path
ENGINE_PATH = Path(__file__).parent.parent.parent.parent / "research" / "icc" / "semantic-query"
sys.path.insert(0, str(ENGINE_PATH))

try:
    from integration import main as integration_main
except ImportError:
    print("ERROR: Cannot import integration.py from", ENGINE_PATH)
    sys.exit(1)


def create_test_repo(base_dir: Path, nodes: List[Dict[str, Any]], sources_exist: bool = True):
    """Create a test repository with ICC manifest and optional source files."""
    icc_dir = base_dir / "ICC"
    icc_dir.mkdir(parents=True, exist_ok=True)
    
    # Create context directory
    context_dir = icc_dir / "context"
    context_dir.mkdir(exist_ok=True)
    
    # Write manifest
    manifest = {
        "version": "2.0",
        "baseline": "test-baseline-sha-12345",
        "nodes": nodes
    }
    
    manifest_path = icc_dir / "manifest.json"
    with open(manifest_path, 'w') as f:
        json.dump(manifest, f, indent=2)
    
    # Create source files if requested
    if sources_exist:
        for node in nodes:
            for source in node.get("sources", []):
                source_path = base_dir / source
                source_path.parent.mkdir(parents=True, exist_ok=True)
                if not source_path.exists():
                    source_path.write_text(f"# Test source for {node['id']}\n")
    
    return base_dir


def create_fixture_a_all_unverified(base_dir: Path):
    """Fixture A: All nodes unverified, overlay unknown, sources unchanged."""
    nodes = [
        {
            "id": "project",
            "file": "context/project.md",
            "parent": None,
            "children": ["backend"],
            "connectors": [],
            "sources": ["README.md"],
            "state": {
                "baseline": "test-baseline-sha-12345",
                "overlay": "unknown",
                "validity": "unverified"
            }
        },
        {
            "id": "backend",
            "file": "context/backend.md",
            "parent": "project",
            "children": [],
            "connectors": [],
            "sources": ["backend/"],
            "state": {
                "baseline": "test-baseline-sha-12345",
                "overlay": "unknown",
                "validity": "unverified"
            }
        }
    ]
    return create_test_repo(base_dir, nodes, sources_exist=True)


def create_fixture_b_mixed_validity(base_dir: Path):
    """Fixture B: Mixed validity (some current, some unverified), sources unchanged."""
    nodes = [
        {
            "id": "project",
            "file": "context/project.md",
            "parent": None,
            "children": ["backend"],
            "connectors": [],
            "sources": ["README.md"],
            "state": {
                "baseline": "test-baseline-sha-12345",
                "overlay": "clean",
                "validity": "current"
            }
        },
        {
            "id": "backend",
            "file": "context/backend.md",
            "parent": "project",
            "children": [],
            "connectors": [],
            "sources": ["backend/"],
            "state": {
                "baseline": "test-baseline-sha-12345",
                "overlay": "unknown",
                "validity": "unverified"
            }
        }
    ]
    return create_test_repo(base_dir, nodes, sources_exist=True)


def create_fixture_c_sources_changed(base_dir: Path):
    """Fixture C: Sources changed (simulate by having different baseline)."""
    nodes = [
        {
            "id": "project",
            "file": "context/project.md",
            "parent": None,
            "children": ["backend"],
            "connectors": [],
            "sources": ["README.md"],
            "state": {
                "baseline": "old-baseline-sha",  # Different from actual
                "overlay": "unknown",
                "validity": "unverified"
            }
        },
        {
            "id": "backend",
            "file": "context/backend.md",
            "parent": "project",
            "children": [],
            "connectors": [],
            "sources": ["backend/"],
            "state": {
                "baseline": "old-baseline-sha",
                "overlay": "unknown",
                "validity": "unverified"
            }
        }
    ]
    return create_test_repo(base_dir, nodes, sources_exist=True)


def create_fixture_d_invalid_structure(base_dir: Path):
    """Fixture D: Invalid structure (missing reciprocal links)."""
    nodes = [
        {
            "id": "project",
            "file": "context/project.md",
            "parent": None,
            "children": [],  # Missing backend in children
            "connectors": [],
            "sources": ["README.md"],
            "state": {
                "baseline": "test-baseline-sha-12345",
                "overlay": "unknown",
                "validity": "unverified"
            }
        },
        {
            "id": "backend",
            "file": "context/backend.md",
            "parent": "project",  # Parent exists but not in project's children
            "children": [],
            "connectors": [],
            "sources": ["backend/"],
            "state": {
                "baseline": "test-baseline-sha-12345",
                "overlay": "unknown",
                "validity": "unverified"
            }
        }
    ]
    return create_test_repo(base_dir, nodes, sources_exist=True)


def run_command(cmd: List[str], cwd: Path) -> Dict[str, Any]:
    """Run a command and capture results."""
    result = {
        "exit_code": None,
        "stdout": "",
        "stderr": ""
    }
    
    try:
        proc = subprocess.run(
            cmd,
            cwd=cwd,
            capture_output=True,
            text=True,
            timeout=30
        )
        result["exit_code"] = proc.returncode
        result["stdout"] = proc.stdout
        result["stderr"] = proc.stderr
    except subprocess.TimeoutExpired:
        result["stderr"] = "TIMEOUT"
    except Exception as e:
        result["stderr"] = str(e)
    
    return result


def test_fixture(name: str, fixture_path: Path):
    """Test a single fixture with validation and planning."""
    print(f"\n{'='*60}")
    print(f"Testing Fixture: {name}")
    print(f"{'='*60}")
    
    results = {"fixture": name, "path": str(fixture_path)}
    
    # Test 1: Structural validation
    print("\n1. Structural Validation:")
    validate_cmd = [
        "python3",
        str(ENGINE_PATH / "integration.py"),
        str(fixture_path),
        "validate",
        "--json"
    ]
    validate_result = run_command(validate_cmd, fixture_path)
    results["validate"] = validate_result
    
    print(f"   Exit code: {validate_result['exit_code']}")
    if validate_result['stdout']:
        try:
            validate_json = json.loads(validate_result['stdout'])
            print(f"   Valid: {validate_json.get('valid', 'unknown')}")
            if not validate_json.get('valid'):
                print(f"   Errors: {validate_json.get('errors', [])}")
        except json.JSONDecodeError:
            print(f"   Output: {validate_result['stdout'][:200]}")
    
    # Test 2: Maintenance planning
    print("\n2. Maintenance Planning:")
    plan_cmd = [
        "python3",
        str(ENGINE_PATH / "integration.py"),
        str(fixture_path),
        "plan",
        "--json"
    ]
    plan_result = run_command(plan_cmd, fixture_path)
    results["plan"] = plan_result
    
    print(f"   Exit code: {plan_result['exit_code']}")
    if plan_result['stdout']:
        try:
            plan_json = json.loads(plan_result['stdout'])
            actions = plan_json.get('actions', [])
            print(f"   Actions proposed: {len(actions)}")
            for action in actions[:3]:  # Show first 3
                print(f"     - {action.get('type', 'unknown')}: {action.get('node', 'unknown')}")
        except json.JSONDecodeError:
            print(f"   Output: {plan_result['stdout'][:200]}")
    
    return results


def main():
    """Run all M2 tests."""
    print("M2 Test Harness — Validity Regression and No-Change Planner Behavior")
    print("="*60)
    
    # Create temporary directory for test fixtures
    with tempfile.TemporaryDirectory() as tmpdir:
        tmp_path = Path(tmpdir)
        
        all_results = []
        
        # Test Fixture A: All unverified
        fixture_a = create_fixture_a_all_unverified(tmp_path / "fixture_a")
        results_a = test_fixture("A: All Unverified", fixture_a)
        all_results.append(results_a)
        
        # Test Fixture B: Mixed validity
        fixture_b = create_fixture_b_mixed_validity(tmp_path / "fixture_b")
        results_b = test_fixture("B: Mixed Validity", fixture_b)
        all_results.append(results_b)
        
        # Test Fixture C: Sources changed
        fixture_c = create_fixture_c_sources_changed(tmp_path / "fixture_c")
        results_c = test_fixture("C: Sources Changed", fixture_c)
        all_results.append(results_c)
        
        # Test Fixture D: Invalid structure
        fixture_d = create_fixture_d_invalid_structure(tmp_path / "fixture_d")
        results_d = test_fixture("D: Invalid Structure", fixture_d)
        all_results.append(results_d)
        
        # Save results
        output_dir = Path(__file__).parent
        results_file = output_dir / "M2-TEST-RESULTS.json"
        with open(results_file, 'w') as f:
            json.dump(all_results, f, indent=2)
        
        print(f"\n{'='*60}")
        print(f"All tests completed. Results saved to {results_file}")
        print(f"{'='*60}")


if __name__ == "__main__":
    main()