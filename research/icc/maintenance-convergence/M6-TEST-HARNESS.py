#!/usr/bin/env python3
"""M6 Test Harness — Comprehensive Convergence Regression Testing

Executes all test scenarios from the M6 test matrix and generates a report.
"""

import json
import os
import shutil
import subprocess
import sys
import tempfile
from pathlib import Path
from datetime import datetime, timezone

# Add research engine to path
# Test harness is at: research/icc/maintenance-convergence/M6-TEST-HARNESS.py
# Engine is at: research/icc/semantic-query/
ENGINE_PATH = Path(__file__).parent.parent / "semantic-query"
sys.path.insert(0, str(ENGINE_PATH))


def create_test_repo(base_dir: Path, nodes_config: list, sources_content: dict = None):
    """Create a test repository with ICC manifest and source files."""
    base_dir.mkdir(parents=True, exist_ok=True)
    
    # Initialize git repo
    subprocess.run(["git", "init"], cwd=base_dir, capture_output=True)
    subprocess.run(["git", "config", "user.email", "test@test.com"], cwd=base_dir, capture_output=True)
    subprocess.run(["git", "config", "user.name", "Test"], cwd=base_dir, capture_output=True)
    
    # Create ICC directory
    icc_dir = base_dir / "ICC"
    icc_dir.mkdir(exist_ok=True)
    context_dir = icc_dir / "context"
    context_dir.mkdir(exist_ok=True)
    
    # Create manifest
    nodes = []
    for node_cfg in nodes_config:
        node = {
            "id": node_cfg["id"],
            "file": f"context/{node_cfg['id']}.md",
            "parent": node_cfg.get("parent"),
            "children": node_cfg.get("children", []),
            "connectors": [],
            "sources": node_cfg.get("sources", []),
            "state": {
                "baseline": node_cfg.get("baseline"),
                "overlay": node_cfg.get("overlay", "unknown"),
                "validity": node_cfg.get("validity", "unverified")
            }
        }
        nodes.append(node)
        
        # Create context file
        context_file = icc_dir / f"context/{node_cfg['id']}.md"
        context_file.write_text(f"# {node_cfg['id']}\n\nTest node.\n")
    
    manifest = {
        "version": "2.0",
        "baseline": nodes_config[0].get("baseline") if nodes_config else None,
        "nodes": nodes
    }
    
    manifest_path = icc_dir / "manifest.json"
    with open(manifest_path, 'w') as f:
        json.dump(manifest, f, indent=2)
    
    # Create INDEX.md
    index_content = "# ICC Index\n\n"
    for node in nodes:
        index_content += f"- **{node['id']}** — {node['file']}\n"
    (icc_dir / "INDEX.md").write_text(index_content)
    
    # Create source files
    if sources_content:
        for src_path, content in sources_content.items():
            full_path = base_dir / src_path
            full_path.parent.mkdir(parents=True, exist_ok=True)
            full_path.write_text(content)
    
    # Commit everything
    subprocess.run(["git", "add", "."], cwd=base_dir, capture_output=True)
    subprocess.run(["git", "commit", "-m", "Initial commit"], cwd=base_dir, capture_output=True)
    
    return base_dir


def run_command(cmd: list, cwd: Path) -> dict:
    """Run a command and capture results."""
    try:
        proc = subprocess.run(
            cmd,
            cwd=cwd,
            capture_output=True,
            text=True,
            timeout=30
        )
        return {
            "exit_code": proc.returncode,
            "stdout": proc.stdout,
            "stderr": proc.stderr
        }
    except Exception as e:
        return {
            "exit_code": -1,
            "stdout": "",
            "stderr": str(e)
        }


def test_1_1_unchanged_sources():
    """Test 1.1: Unchanged Sources → REUSE"""
    with tempfile.TemporaryDirectory() as tmpdir:
        repo = Path(tmpdir) / "repo"
        
        # Create repo with unverified nodes and unchanged sources
        create_test_repo(
            repo,
            [
                {"id": "node1", "sources": ["src1.txt"], "validity": "unverified"},
                {"id": "node2", "sources": ["src2.txt"], "validity": "unverified"},
            ],
            {"src1.txt": "content1", "src2.txt": "content2"}
        )
        
        # Run dispatch orchestrator
        result = run_command(
            ["python3", str(ENGINE_PATH / "dispatch.py"), str(repo), "--json"],
            repo
        )
        
        if result["exit_code"] != 0:
            return {"pass": False, "error": f"Dispatch failed: {result['stderr']}"}
        
        try:
            dispatch_result = json.loads(result["stdout"])
            
            # Verify no operations executed and converged
            if dispatch_result.get("operations_executed") == 0 and dispatch_result.get("converged"):
                return {"pass": True, "message": "Convergence achieved with unchanged sources"}
            else:
                return {
                    "pass": False, 
                    "error": f"Expected convergence, got: {dispatch_result}"
                }
        except json.JSONDecodeError as e:
            return {"pass": False, "error": f"Invalid JSON output: {e}"}


def test_3_1_clean_overlay_clean_tree():
    """Test 3.1: Clean Overlay + Clean Working Tree"""
    with tempfile.TemporaryDirectory() as tmpdir:
        repo = Path(tmpdir) / "repo"
        
        # Create repo with clean overlay and committed sources
        create_test_repo(
            repo,
            [{"id": "node1", "sources": ["src1.txt"], "overlay": "clean"}],
            {"src1.txt": "content1"}
        )
        
        # Run overlay validator
        result = run_command(
            ["python3", str(ENGINE_PATH / "overlay_validator.py"), str(repo), "node1", "--json"],
            repo
        )
        
        if result["exit_code"] != 0:
            return {"pass": False, "error": f"Validator failed: {result['stderr']}"}
        
        try:
            validation = json.loads(result["stdout"])
            
            if validation.get("valid"):
                return {"pass": True, "message": "Clean overlay validated against clean tree"}
            else:
                return {"pass": False, "error": f"Expected valid, got: {validation}"}
        except json.JSONDecodeError as e:
            return {"pass": False, "error": f"Invalid JSON output: {e}"}


def test_3_2_clean_overlay_dirty_tree():
    """Test 3.2: Clean Overlay + Dirty Working Tree"""
    with tempfile.TemporaryDirectory() as tmpdir:
        repo = Path(tmpdir) / "repo"
        
        # Create repo with clean overlay
        create_test_repo(
            repo,
            [{"id": "node1", "sources": ["src1.txt"], "overlay": "clean"}],
            {"src1.txt": "content1"}
        )
        
        # Modify source file (make tree dirty)
        (repo / "src1.txt").write_text("modified content")
        
        # Run overlay validator
        result = run_command(
            ["python3", str(ENGINE_PATH / "overlay_validator.py"), str(repo), "node1", "--json"],
            repo
        )
        
        if result["exit_code"] == 0:
            return {"pass": False, "error": "Expected validation to fail for dirty tree"}
        
        try:
            validation = json.loads(result["stdout"])
            
            if not validation.get("valid") and validation.get("actual_state") == "dirty":
                return {"pass": True, "message": "Dirty tree detected with clean overlay"}
            else:
                return {"pass": False, "error": f"Expected invalid/dirty, got: {validation}"}
        except json.JSONDecodeError as e:
            return {"pass": False, "error": f"Invalid JSON output: {e}"}


def test_7_1_current_without_sources():
    """Test 7.1: Current Without Sources Checked"""
    with tempfile.TemporaryDirectory() as tmpdir:
        repo = Path(tmpdir) / "repo"
        
        # Create repo
        create_test_repo(
            repo,
            [{"id": "node1", "sources": ["src1.txt"]}],
            {"src1.txt": "content1"}
        )
        
        # Try to transition to current without sources_checked
        evidence = json.dumps({
            "timestamp": datetime.now(timezone.utc).isoformat(),
            "verifier": "test"
        })
        
        result = run_command(
            ["python3", str(ENGINE_PATH / "transition.py"), str(repo), "node1", "current", 
             "--evidence", evidence],
            repo
        )
        
        if result["exit_code"] != 0:
            return {"pass": True, "message": "Transition correctly rejected without sources_checked"}
        else:
            return {"pass": False, "error": "Expected transition to fail without sources_checked"}


def test_6_1_transition_evidence():
    """Test 6.1: Transition Evidence Complete"""
    with tempfile.TemporaryDirectory() as tmpdir:
        repo = Path(tmpdir) / "repo"
        
        # Create repo
        create_test_repo(
            repo,
            [{"id": "node1", "sources": ["src1.txt"]}],
            {"src1.txt": "content1"}
        )
        
        # Transition with complete evidence
        evidence = json.dumps({
            "timestamp": datetime.now(timezone.utc).isoformat(),
            "sources_checked": ["src1.txt"],
            "verifier": "test-agent",
            "notes": "Test transition"
        })
        
        result = run_command(
            ["python3", str(ENGINE_PATH / "transition.py"), str(repo), "node1", "current", 
             "--evidence", evidence],
            repo
        )
        
        if result["exit_code"] != 0:
            return {"pass": False, "error": f"Transition failed: {result['stderr']}"}
        
        # Check transition log
        log_path = repo / "ICC" / "transition-log.json"
        if not log_path.exists():
            return {"pass": False, "error": "Transition log not created"}
        
        try:
            log = json.loads(log_path.read_text())
            
            if len(log.get("transitions", [])) > 0:
                entry = log["transitions"][0]
                required_fields = ["timestamp", "node_id", "old_validity", "new_validity", "evidence"]
                
                if all(field in entry for field in required_fields):
                    return {"pass": True, "message": "Transition evidence recorded correctly"}
                else:
                    return {"pass": False, "error": f"Missing fields in log entry: {entry}"}
            else:
                return {"pass": False, "error": "No transitions in log"}
        except json.JSONDecodeError as e:
            return {"pass": False, "error": f"Invalid JSON in log: {e}"}


def main():
    """Run all M6 tests."""
    print("M6 Test Harness — Comprehensive Convergence Regression Testing")
    print("="*70)
    
    tests = [
        ("1.1", "Unchanged Sources → REUSE", test_1_1_unchanged_sources),
        ("3.1", "Clean Overlay + Clean Tree", test_3_1_clean_overlay_clean_tree),
        ("3.2", "Clean Overlay + Dirty Tree", test_3_2_clean_overlay_dirty_tree),
        ("6.1", "Transition Evidence Complete", test_6_1_transition_evidence),
        ("7.1", "Current Without Sources Checked", test_7_1_current_without_sources),
    ]
    
    results = []
    passed = 0
    failed = 0
    
    for test_id, test_name, test_func in tests:
        print(f"\nTest {test_id}: {test_name}")
        print("-" * 70)
        
        try:
            result = test_func()
            results.append({
                "id": test_id,
                "name": test_name,
                "result": result
            })
            
            if result["pass"]:
                print(f"✅ PASS: {result.get('message', 'Test passed')}")
                passed += 1
            else:
                print(f"❌ FAIL: {result.get('error', 'Test failed')}")
                failed += 1
                
        except Exception as e:
            print(f"❌ ERROR: {str(e)}")
            results.append({
                "id": test_id,
                "name": test_name,
                "result": {"pass": False, "error": str(e)}
            })
            failed += 1
    
    # Generate summary
    print("\n" + "="*70)
    print("TEST SUMMARY")
    print("="*70)
    print(f"Total tests: {len(tests)}")
    print(f"Passed: {passed}")
    print(f"Failed: {failed}")
    print(f"Pass rate: {passed/len(tests)*100:.1f}%")
    
    # Save results
    output_dir = Path(__file__).parent
    results_file = output_dir / "M6-TEST-RESULTS.json"
    with open(results_file, 'w') as f:
        json.dump({
            "timestamp": datetime.now(timezone.utc).isoformat(),
            "total_tests": len(tests),
            "passed": passed,
            "failed": failed,
            "pass_rate": passed/len(tests),
            "results": results
        }, f, indent=2)
    
    print(f"\nResults saved to: {results_file}")
    
    return 0 if failed == 0 else 1


if __name__ == "__main__":
    sys.exit(main())