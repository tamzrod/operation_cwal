#!/usr/bin/env python3
"""Test script for Issue #3 corrections - dispatch convergence and integration path."""
import json
import pathlib
import shutil
import subprocess
import sys
import tempfile

def create_test_fixture():
    """Create a test fixture with unverified nodes."""
    tmpdir = pathlib.Path(tempfile.mkdtemp(prefix="issue3-test-"))
    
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
            },
            {
                "id": "node3",
                "title": "Test Node 3", 
                "sources": ["src/file3.md"],
                "state": {
                    "validity": "current",
                    "overlay": "clean"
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
    (src_dir / "file3.md").write_text("# File 3\nContent")
    
    return tmpdir

def test_dispatch_convergence():
    """Test that dispatch prevents convergence when verification is pending."""
    print("=" * 70)
    print("TEST 1: Dispatch Convergence Prevention")
    print("=" * 70)
    
    fixture_dir = create_test_fixture()
    
    try:
        # Run dispatch
        result = subprocess.run(
            ["python3", "research/icc/semantic-query/dispatch.py", 
             str(fixture_dir), "--dry-run", "--json"],
            capture_output=True,
            text=True,
            cwd="/home/sysadmin/apps/operation_cwal"
        )
        
        if result.returncode != 0:
            print(f"❌ Dispatch failed with exit code {result.returncode}")
            print(result.stderr)
            return False
        
        dispatch_result = json.loads(result.stdout)
        
        # Check that converged is false when verification is pending
        if dispatch_result.get("converged") == True:
            print("❌ FAIL: Dispatch reported convergence despite pending verification")
            print(json.dumps(dispatch_result, indent=2))
            return False
        
        # Check that operations were executed
        if dispatch_result.get("operations_executed", 0) == 0:
            print("❌ FAIL: No operations executed for unverified nodes")
            print(json.dumps(dispatch_result, indent=2))
            return False
        
        # Check that verification requirements are returned
        completed = dispatch_result.get("completed", [])
        requires_verification = [
            op for op in completed 
            if op.get("status") == "requires_verification"
        ]
        
        if len(requires_verification) == 0:
            print("❌ FAIL: No verification requirements returned")
            print(json.dumps(dispatch_result, indent=2))
            return False
        
        print(f"✅ PASS: Dispatch correctly prevents convergence")
        print(f"   - Operations executed: {dispatch_result['operations_executed']}")
        print(f"   - Verification requirements: {len(requires_verification)}")
        print(f"   - Converged: {dispatch_result['converged']}")
        
        return True
        
    finally:
        shutil.rmtree(fixture_dir)

def test_integration_path():
    """Test that integration actually uses dispatch."""
    print("\n" + "=" * 70)
    print("TEST 2: Integration Path Execution")
    print("=" * 70)
    
    fixture_dir = create_test_fixture()
    
    try:
        # Test that integration CLI has dispatch command
        result = subprocess.run(
            ["python3", "research/icc/semantic-query/integration.py", 
             str(fixture_dir), "--help"],
            capture_output=True,
            text=True,
            cwd="/home/sysadmin/apps/operation_cwal"
        )
        
        if "dispatch" not in result.stdout:
            print("❌ FAIL: Integration CLI does not expose dispatch command")
            print(result.stdout)
            return False
        
        # Test that dispatch command actually works through integration
        result = subprocess.run(
            ["python3", "research/icc/semantic-query/integration.py", 
             str(fixture_dir), "dispatch", "--json"],
            capture_output=True,
            text=True,
            cwd="/home/sysadmin/apps/operation_cwal"
        )
        
        if result.returncode != 0:
            print(f"❌ FAIL: Integration dispatch command failed")
            print(result.stderr)
            return False
        
        dispatch_result = json.loads(result.stdout)
        
        # Verify it actually executed dispatch logic
        if "operations_executed" not in dispatch_result:
            print("❌ FAIL: Integration dispatch did not execute dispatch logic")
            print(json.dumps(dispatch_result, indent=2))
            return False
        
        print(f"✅ PASS: Integration correctly exposes and executes dispatch")
        print(f"   - Operations executed: {dispatch_result['operations_executed']}")
        print(f"   - Converged: {dispatch_result['converged']}")
        
        return True
        
    finally:
        shutil.rmtree(fixture_dir)

def test_black_sheep_wall_invokes_dispatch():
    """Test that BLACK SHEEP WALL actually invokes dispatch."""
    print("\n" + "=" * 70)
    print("TEST 3: BLACK SHEEP WALL Dispatch Invocation")
    print("=" * 70)
    
    # This test verifies the integration layer properly routes to dispatch
    fixture_dir = create_test_fixture()
    
    try:
        # Import and test the integration class directly
        sys.path.insert(0, "research/icc/semantic-query")
        from integration import CWALIntegration
        
        integration = CWALIntegration(fixture_dir)
        
        # Check that dispatch method exists
        if not hasattr(integration, 'dispatch'):
            print("❌ FAIL: CWALIntegration does not have dispatch method")
            return False
        
        # Execute dispatch through integration
        result = integration.dispatch()
        
        # Verify it returns dispatch results
        if "operations_executed" not in result:
            print("❌ FAIL: Integration dispatch did not return dispatch results")
            print(json.dumps(result, indent=2))
            return False
        
        print(f"✅ PASS: BLACK SHEEP WALL correctly invokes dispatch")
        print(f"   - Operations executed: {result['operations_executed']}")
        print(f"   - Converged: {result['converged']}")
        
        return True
        
    finally:
        shutil.rmtree(fixture_dir)

def main():
    """Run all tests."""
    print("\n" + "=" * 70)
    print("ISSUE #3 CORRECTION VERIFICATION")
    print("=" * 70)
    
    tests = [
        test_dispatch_convergence,
        test_integration_path,
        test_black_sheep_wall_invokes_dispatch,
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
    print("SUMMARY")
    print("=" * 70)
    print(f"Tests passed: {sum(results)}/{len(results)}")
    
    if all(results):
        print("✅ All tests passed")
        return 0
    else:
        print("❌ Some tests failed")
        return 1

if __name__ == "__main__":
    sys.exit(main())
