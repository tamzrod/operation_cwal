#!/usr/bin/env python3
"""M5 — Dispatch Orchestrator.

Controls the flow from plan to execution with bounded operations.
Integrates planner, transition engine, and overlay validator into cohesive workflow.

Python 3 stdlib + Git only. No external dependencies, no network, no model.

Usage:
    python3 dispatch.py <repo-path> \
        [--max-operations 10] \
        [--dry-run] \
        [--json]

Exit codes:
    0 — dispatch completed (converged or max operations reached)
    1 — dispatch failed
    2 — usage error
"""
import argparse
import json
import pathlib
import sys
from datetime import datetime, timezone

# Import sibling modules
sys.path.insert(0, str(pathlib.Path(__file__).parent))

from planner import plan_maintenance
from transition import transition_validity
from overlay_validator import validate_overlay


# ---------------------------------------------------------------------------
# Dispatch orchestration
# ---------------------------------------------------------------------------

def orchestrate_dispatch(repo_path, max_operations=10, dry_run=False):
    """Orchestrate maintenance dispatch with bounded operations.
    
    Returns dict with:
        - operations_executed: int
        - operations_remaining: int
        - completed: list of operation results
        - next_actions: list of remaining worklist items
        - converged: bool (True if no more operations needed)
    """
    result = {
        "operations_executed": 0,
        "operations_remaining": 0,
        "completed": [],
        "next_actions": [],
        "converged": False,
    }
    
    # Run planner to get worklist
    plan = plan_maintenance(repo_path)
    
    if plan.get("legacy_detected"):
        result["completed"].append({
            "node_id": None,
            "action": "migration_check",
            "status": "failed",
            "evidence": {"message": "Legacy map detected. Migration required."}
        })
        return result
    
    worklist = plan.get("worklist", [])
    
    if not worklist:
        result["converged"] = True
        result["completed"].append({
            "node_id": None,
            "action": "check_convergence",
            "status": "success",
            "evidence": {"message": "No maintenance required. All nodes current."}
        })
        return result
    
    # Execute bounded operations
    while worklist and result["operations_executed"] < max_operations:
        # Select highest priority item (worklist is already sorted by priority)
        item = worklist.pop(0)
        node_id = item["node_id"]
        
        operation_result = {
            "node_id": node_id,
            "action": item.get("suggested_action", "unknown"),
            "status": "failed",
            "evidence": {},
        }
        
        # Handle unverified nodes specially (priority 0)
        if item.get("priority") == 0:
            # Unverified nodes require semantic verification
            # For now, mark as requiring manual intervention
            operation_result["status"] = "requires_verification"
            operation_result["evidence"] = {
                "message": "Node requires semantic verification before transition to current",
                "reason": item.get("reason"),
                "suggested_action": item.get("suggested_action"),
            }
            result["completed"].append(operation_result)
            result["operations_executed"] += 1
            continue
        
        # Step 1: Validate overlay state
        overlay_result = validate_overlay(repo_path, node_id)
        
        if not overlay_result["valid"]:
            operation_result["status"] = "skipped"
            operation_result["evidence"] = {
                "overlay_validation": overlay_result,
                "message": f"Overlay validation failed: {overlay_result['mismatches']}"
            }
            result["completed"].append(operation_result)
            continue
        
        # Step 2: Check node's current validity state before attempting transition
        # This prevents transitioning unverified nodes through non-priority-0 paths
        icc_dir = repo_path / "ICC"
        manifest_path = icc_dir / "manifest.json"
        node_is_unverified = False
        
        if manifest_path.exists():
            try:
                manifest = json.loads(manifest_path.read_text(encoding="utf-8"))
                for node in manifest.get("nodes", []):
                    if node.get("id") == node_id:
                        node_state = node.get("state", {})
                        node_validity = node_state.get("validity")
                        
                        # If node is still unverified, don't transition it
                        if node_validity == "unverified":
                            node_is_unverified = True
                        break
            except Exception:
                pass
        
        # If node is unverified, mark as requiring verification and skip transition
        if node_is_unverified:
            operation_result["status"] = "requires_verification"
            operation_result["evidence"] = {
                "message": "Node is unverified and requires semantic verification before transition",
                "overlay_validation": overlay_result,
            }
            result["completed"].append(operation_result)
            result["operations_executed"] += 1
            continue
        
        # Step 3: Transition validity with evidence
        # For now, we'll transition to "current" if sources are unchanged
        # In a real scenario, this would require actual semantic verification
        
        source_changes = plan.get("source_changes", {})
        node_sources = []
        
        # Find the node's sources from the manifest
        icc_dir = repo_path / "ICC"
        manifest_path = icc_dir / "manifest.json"
        if manifest_path.exists():
            try:
                manifest = json.loads(manifest_path.read_text(encoding="utf-8"))
                for node in manifest.get("nodes", []):
                    if node.get("id") == node_id:
                        node_sources = node.get("sources", [])
                        break
            except Exception:
                pass
        
        # Check if any sources changed
        changed_sources = [s for s in node_sources if source_changes.get(s) != "unchanged"]
        
        if not changed_sources:
            # Sources unchanged, can transition to current
            evidence = {
                "timestamp": datetime.now(timezone.utc).isoformat(),
                "sources_checked": node_sources,
                "verifier": "dispatch-orchestrator",
                "notes": f"Auto-transitioned: sources unchanged. Reason: {item.get('reason', 'unknown')}"
            }
            
            transition_result = transition_validity(
                repo_path,
                node_id,
                "current",
                evidence,
                dry_run=dry_run
            )
            
            if transition_result["success"]:
                operation_result["status"] = "success"
                operation_result["evidence"] = {
                    "overlay_validation": overlay_result,
                    "transition": transition_result,
                    "message": f"Successfully transitioned to current"
                }
            else:
                operation_result["status"] = "failed"
                operation_result["evidence"] = {
                    "overlay_validation": overlay_result,
                    "transition": transition_result,
                    "message": f"Transition failed: {transition_result['errors']}"
                }
        else:
            # Sources changed, cannot auto-transition
            operation_result["status"] = "skipped"
            operation_result["evidence"] = {
                "overlay_validation": overlay_result,
                "message": f"Sources changed: {changed_sources}. Manual verification required."
            }
        
        result["completed"].append(operation_result)
        result["operations_executed"] += 1
    
    # Update remaining operations
    result["operations_remaining"] = len(worklist)
    result["next_actions"] = worklist
    
    # Check convergence - only if no verification requirements remain pending
    has_pending_verification = any(
        op.get("status") == "requires_verification" 
        for op in result["completed"]
    )
    
    if not worklist and not has_pending_verification:
        result["converged"] = True
    
    return result


# ---------------------------------------------------------------------------
# CLI
# ---------------------------------------------------------------------------

def main():
    parser = argparse.ArgumentParser(description="ICC dispatch orchestrator")
    parser.add_argument("repo_path", help="Path to repository root")
    parser.add_argument("--max-operations", type=int, default=10, help="Maximum operations to execute")
    parser.add_argument("--dry-run", action="store_true", help="Validate without making changes")
    parser.add_argument("--json", action="store_true", help="Output as JSON")
    a = parser.parse_args()
    
    repo_path = pathlib.Path(a.repo_path).resolve()
    if not repo_path.is_dir():
        print(f"Error: {repo_path} is not a directory", file=sys.stderr)
        return 2
    
    result = orchestrate_dispatch(repo_path, max_operations=a.max_operations, dry_run=a.dry_run)
    
    if a.json:
        print(json.dumps(result, indent=2))
    else:
        print(f"Dispatch completed:")
        print(f"  Operations executed: {result['operations_executed']}")
        print(f"  Operations remaining: {result['operations_remaining']}")
        print(f"  Converged: {result['converged']}")
        
        if result["completed"]:
            print(f"\nCompleted operations:")
            for op in result["completed"]:
                status = op["status"].upper()
                print(f"  [{status}] {op['node_id']}: {op['action']}")
                if op["evidence"].get("message"):
                    print(f"         {op['evidence']['message']}")
        
        if result["next_actions"]:
            print(f"\nRemaining actions ({len(result['next_actions'])}):")
            for item in result["next_actions"][:5]:
                print(f"  [{item['priority']}] {item['node_id']}: {item['reason']}")
            if len(result["next_actions"]) > 5:
                print(f"  ... and {len(result['next_actions']) - 5} more")
    
    return 0


if __name__ == "__main__":
    sys.exit(main())