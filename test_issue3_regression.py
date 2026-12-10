#!/usr/bin/env python3
"""Regression tests for Issue #3 corrections.

Tests the two failed independent verification criteria:
1. Dispatch convergence prevention
2. Execution path integration
"""
import json
import pathlib
import shutil
import subprocess
import sys
import tempfile

def create_test_fixture_with_unverified_nodes():
    """Create a test fixture with unverified nodes."""
    tmpdir = pathlib.Path(tempfile.mkdtemp(prefix="issue3-regression-"))
    
    # Create ICC directory structure
    icc_dir = tmpdir / "ICC"
    icc_dir.mkdir(parents=True)
    
    # Create manifest with unverified nodes
    manifest = {
        "version": "2.0",
        "nodes": [
            {
                "id": "node1",
                "title": "Test Node 1",
                "sources": ["src/file1.md"],
                "state": {
                    "validity": "unverified",
                    "overlay": "unknown"
                }
            },
            {
                "id": "node2", 
                "title": "Test Node 2",
                "sources": ["src/file2.md"],
                "state": {
                    "validity": "unverified",
                    "overlay": "unknown"
                }
            }
        ]
    }
    
    manifest_path = icc_dir / "manifest.json"
    manifest_path.write_text(json.dumps(manifest, indent=2))
    
    # Create source files
    src_dir = tmpdir / "src"
    src_dir.mkdir()
    (src_dir / "file1.md").write_text("# File 1\nContent")
    (src_dir / "file2.md").write_text("# File 2\nContent")
    
    return tmpdir

def test_dispatch_convergence_regression():
    """Regression test: Dispatch must not converge when verification is pending."""
    print("REGRESSION TEST 1: Dispatch Convergence Prevention")
    print("-" * 70)
    
    fixture_dir = create_test_fixture_with_unverified_nodes()
    
    try:
        # Run dispatch multiple times to ensure consistent behavior
        for iteration in range(3):
            result = subprocess.run(
                ["python3", "research/icc/semantic-query/dispatch.py", 
                 str(fixture_dir), "--dry-run", "--json"],
                capture_output=True,
                text=True,
                cwd="/home/sysadmin/apps/operation_cwal"
            )
            
            if result.returncode != 0:
                print(f"❌ FAIL: Dispatch failed on iteration {iteration+1}")
                return False
            
            dispatch_result = json.loads(result.stdout)
            
            # Verify convergence is prevented
            if dispatch_result.get("converged") == True:
                print(f"❌ FAIL: Dispatch converged on iteration {iteration+1} despite pending verification")
                return False
            
            # Verify verification requirements are returned
            completed = dispatch_result.get("completed", [])
            requires_verification = [
                op for op in completed 
                if op.get("status") == "requires_verification"
            ]
            
            if len(requires_verification) == 0:
                print(f"❌ FAIL: No verification requirements on iteration {iteration+1}")
                return False
        
        print("✅ PASS: Dispatch consistently prevents convergence across multiple invocations")
        return True
        
    finally:
        shutil.rmtree(fixture_dir)

def test_integration_dispatch_path_regression():
    """Regression test: Integration must actually execute dispatch, not just import it."""
    print("\nREGRESSION TEST 2: Integration Execution Path")
    print("-" * 70)
    
    fixture_dir = create_test_fixture_with_unverified_nodes()
    
    try:
        # Test CLI path
        result = subprocess.run(
            ["python3", "research/icc/semantic-query/integration.py", 
             str(fixture_dir), "dispatch", "--json"],
            capture_output=True,
            text=True,
            cwd="/home/sysadmin/apps/operation_cwal"
        )
        
        if result.returncode != 0:
            print(f"❌ FAIL: Integration dispatch CLI failed")
            print(result.stderr)
            return False
        
        cli_result = json.loads(result.stdout)
        
        # Verify it actually executed dispatch logic
        if "operations_executed" not in cli_result:
            print("❌ FAIL: Integration dispatch did not execute dispatch logic via CLI")
            return False
        
        # Test Python API path
        sys.path.insert(0, "research/icc/semantic-query")
        from integration import CWALIntegration
        
        integration = CWALIntegration(fixture_dir)
        
        if not hasattr(integration, 'dispatch'):
            print("❌ FAIL: CWALIntegration does not have dispatch method")
            return False
        
        api_result = integration.dispatch()
        
        # Verify API returns same structure as CLI
        if "operations_executed" not in api_result:
            print("❌ FAIL: Integration dispatch API did not return dispatch results")
            return False
        
        # Verify both paths produce consistent results
        if cli_result.get("operations_executed") != api_result.get("operations_executed"):
            print("❌ FAIL: CLI and API dispatch results are inconsistent")
            return False
        
        print("✅ PASS: Integration correctly executes dispatch via both CLI and API paths")
        print(f"   - CLI operations executed: {cli_result['operations_executed']}")
        print(f"   - API operations executed: {api_result['operations_executed']}")
        return True
        
    finally:
        shutil.rmtree(fixture_dir)

def test_verification_requirements_persistence():
    """Test that verification requirements persist across invocations."""
    print("\nREGRESSION TEST 3: Verification Requirements Persistence")
    print("-" * 70)
    
    fixture_dir = create_test_fixture_with_unverified_nodes()
    
    try:
        # Run dispatch twice and verify requirements are consistent
        results = []
        for i in range(2):
            result = subprocess.run(
                ["python3", "research/icc/semantic-query/dispatch.py", 
                 str(fixture_dir), "--dry-run", "--json"],
                capture_output=True,
                text=True,
                cwd="/home/sysadmin/apps/operation_cwal"
            )
            
            dispatch_result = json.loads(result.stdout)
            results.append(dispatch_result)
        
        # Verify both runs produced verification requirements
        for i, res in enumerate(results):
            completed = res.get("completed", [])
            requires_verification = [
                op for op in completed 
                if op.get("status") == "requires_verification"
            ]
            
            if len(requires_verification) == 0:
                print(f"❌ FAIL: Run {i+1} did not produce verification requirements")
                return False
        
        # Verify the requirements are for the same nodes
        run1_nodes = set(op["node_id"] for op in results[0]["completed"] 
                        if op.get("status") == "requires_verification")
        run2_nodes = set(op["node_id"] for op in results[1]["completed"] 
                        if op.get("status") == "requires_verification")
        
        if run1_nodes != run2_nodes:
            print(f"❌ FAIL: Verification requirements inconsistent across runs")
            print(f"   Run 1 nodes: {run1_nodes}")
            print(f"   Run 2 nodes: {run2_nodes}")
            return False
        
        print("✅ PASS: Verification requirements persist consistently across invocations")
        print(f"   - Nodes requiring verification: {sorted(run1_nodes)}")
        return True
        
    finally:
        shutil.rmtree(fixture_dir)

def test_no_false_convergence_with_mixed_states():
    """Test that dispatch doesn't false-converge with mixed node states."""
    print("\nREGRESSION TEST 4: Mixed State Convergence Prevention")
    print("-" * 70)
    
    # Create fixture with mixed states
    tmpdir = pathlib.Path(tempfile.mkdtemp(prefix="issue3-mixed-"))
    icc_dir = tmpdir / "ICC"
    icc_dir.mkdir(parents=True)
    
    manifest = {
        "version": "2.0",
        "nodes": [
            {
                "id": "verified-node",
                "title": "Verified Node",
                "sources": ["src/verified.md"],
                "state": {
                    "validity": "current",
                    "overlay": "clean"
                }
            },
            {
                "id": "unverified-node",
                "title": "Unverified Node",
                "sources": ["src/unverified.md"],
                "state": {
                    "validity": "unverified",
                    "overlay": "unknown"
                }
            }
        ]
    }
    
    manifest_path = icc_dir / "manifest.json"
    manifest_path.write_text(json.dumps(manifest, indent=2))
    
    src_dir = tmpdir / "src"
    src_dir.mkdir()
    (src_dir / "verified.md").write_text("# Verified\nContent")
    (src_dir / "unverified.md").write_text("# Unverified\nContent")
    
    try:
        result = subprocess.run(
            ["python3", "research/icc/semantic-query/dispatch.py", 
             str(tmpdir), "--dry-run", "--json"],
            capture_output=True,
            text=True,
            cwd="/home/sysadmin/apps/operation_cwal"
        )
        
        dispatch_result = json.loads(result.stdout)
        
        # Verify convergence is prevented due to unverified node
        if dispatch_result.get("converged") == True:
            print("❌ FAIL: Dispatch converged despite having unverified nodes")
            return False
        
        # Verify the unverified node requires verification
        completed = dispatch_result.get("completed", [])
        unverified_ops = [
            op for op in completed 
            if op.get("node_id") == "unverified-node" and 
               op.get("status") == "requires_verification"
        ]
        
        if len(unverified_ops) == 0:
            print("❌ FAIL: Unverified node not marked as requiring verification")
            return False
        
        print("✅ PASS: Dispatch correctly prevents convergence with mixed states")
        return True
        
    finally:
        shutil.rmtree(tmpdir)

def main():
    """Run all regression tests."""
    print("\n" + "=" * 70)
    print("ISSUE #3 REGRESSION TEST SUITE")
    print("=" * 70)
    
    tests = [
        test_dispatch_convergence_regression,
        test_integration_dispatch_path_regression,
        test_verification_requirements_persistence,
        test_no_false_convergence_with_mixed_states,
    ]
    
    results = []
    for test in tests:
        try:
            results.append(test())
        except Exception as e:
            print(f"❌ ERROR: {test.__name__} raised exception: {e}")
            import traceback
            traceback.print_exc()
            results.append(False)
    
    print("\n" + "=" * 70)
    print("REGRESSION TEST SUMMARY")
    print("=" * 70)
    print(f"Tests passed: {sum(results)}/{len(results)}")
    
    if all(results):
        print("✅ All regression tests passed")
        return 0
    else:
        print("❌ Some regression tests failed")
        return 1

if __name__ == "__main__":
    sys.exit(main())
