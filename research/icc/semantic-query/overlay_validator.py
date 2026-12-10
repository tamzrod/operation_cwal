#!/usr/bin/env python3
"""M4 — Overlay Validator.

Validates that declared overlay state matches actual Git working tree state.
Detects mismatches between declared overlay and reality.

Python 3 stdlib + Git only. No external dependencies, no network, no model.

Usage:
    python3 overlay_validator.py <repo-path> <node-id> [--json]

Exit codes:
    0 — overlay valid or consistent
    1 — overlay invalid or mismatch detected
    2 — usage error
"""
import argparse
import json
import pathlib
import subprocess
import sys


# ---------------------------------------------------------------------------
# Helpers
# ---------------------------------------------------------------------------

def load_json(p):
    return json.loads(p.read_text(encoding="utf-8"))


def git(p, *args):
    try:
        return subprocess.check_output(
            ["git", "-C", str(p), *args], text=True, stderr=subprocess.DEVNULL
        ).strip()
    except subprocess.CalledProcessError:
        return ""


# ---------------------------------------------------------------------------
# Overlay validation logic
# ---------------------------------------------------------------------------

VALID_OVERLAYS = {"unknown", "clean", "audited"}


def compute_actual_overlay(repo_path, sources):
    """Compute the actual overlay state from Git working tree.
    
    Returns:
        - "clean": no sources modified or untracked
        - "dirty": some sources modified or untracked
        - "unknown": cannot determine (e.g., not a git repo)
    """
    if not (repo_path / ".git").exists():
        return "unknown"
    
    # Get changed and untracked files
    diff_output = git(repo_path, "diff", "--name-only", "--no-renames")
    untracked_output = git(repo_path, "ls-files", "--others", "--exclude-standard")
    
    changed_files = set(diff_output.splitlines()) if diff_output else set()
    untracked_files = set(untracked_output.splitlines()) if untracked_output else set()
    
    # Check if any sources are affected
    for src in sources:
        src_path = repo_path / src
        
        # Check if source is modified
        if src in changed_files:
            return "dirty"
        
        # Check if source is untracked
        if src in untracked_files:
            return "dirty"
        
        # Check if source is missing (could be considered dirty)
        if not src_path.exists():
            return "dirty"
    
    return "clean"


def validate_overlay(repo_path, node_id):
    """Validate that declared overlay matches actual Git state.
    
    Returns dict with:
        - valid: bool
        - declared_overlay: str
        - actual_state: str
        - mismatches: list
        - recommendation: str
    """
    result = {
        "valid": False,
        "declared_overlay": None,
        "actual_state": None,
        "mismatches": [],
        "recommendation": "",
    }
    
    icc_dir = repo_path / "ICC"
    manifest_path = icc_dir / "manifest.json"
    
    if not manifest_path.exists():
        result["mismatches"].append("manifest.json not found")
        return result
    
    try:
        manifest = load_json(manifest_path)
    except json.JSONDecodeError as e:
        result["mismatches"].append(f"manifest.json is not valid JSON: {e}")
        return result
    
    # Find the node
    node = None
    for n in manifest.get("nodes", []):
        if n.get("id") == node_id:
            node = n
            break
    
    if not node:
        result["mismatches"].append(f"node '{node_id}' not found in manifest")
        return result
    
    # Get declared overlay
    state = node.get("state", {})
    declared_overlay = state.get("overlay")
    result["declared_overlay"] = declared_overlay
    
    if declared_overlay not in VALID_OVERLAYS:
        result["mismatches"].append(f"invalid declared overlay: {declared_overlay}")
        return result
    
    # Get sources
    sources = node.get("sources", [])
    
    # Compute actual state
    actual_state = compute_actual_overlay(repo_path, sources)
    result["actual_state"] = actual_state
    
    # Validate based on declared overlay
    if declared_overlay == "unknown":
        # Always valid (no assertion)
        result["valid"] = True
        result["recommendation"] = "Overlay is 'unknown', no validation needed"
    
    elif declared_overlay == "clean":
        # Should match actual clean state
        if actual_state == "clean":
            result["valid"] = True
            result["recommendation"] = "Overlay 'clean' matches actual Git state"
        else:
            result["mismatches"].append(
                f"declared overlay is 'clean' but actual state is '{actual_state}'"
            )
            result["recommendation"] = (
                f"Update overlay to reflect actual state, or clean working tree"
            )
    
    elif declared_overlay == "audited":
        # Require fingerprints object in state
        fingerprints = state.get("fingerprints")
        if not fingerprints:
            result["mismatches"].append(
                "declared overlay is 'audited' but no fingerprints object in state"
            )
            result["recommendation"] = (
                "Add fingerprints object to state, or change overlay to 'clean'"
            )
        else:
            # Audited with fingerprints is valid regardless of actual state
            result["valid"] = True
            result["recommendation"] = "Overlay 'audited' with fingerprints is valid"
    
    return result


# ---------------------------------------------------------------------------
# CLI
# ---------------------------------------------------------------------------

def main():
    parser = argparse.ArgumentParser(description="ICC overlay validator")
    parser.add_argument("repo_path", help="Path to repository root")
    parser.add_argument("node_id", help="Node ID to validate")
    parser.add_argument("--json", action="store_true", help="Output as JSON")
    a = parser.parse_args()
    
    repo_path = pathlib.Path(a.repo_path).resolve()
    if not repo_path.is_dir():
        print(f"Error: {repo_path} is not a directory", file=sys.stderr)
        return 2
    
    result = validate_overlay(repo_path, a.node_id)
    
    if a.json:
        print(json.dumps(result, indent=2))
    else:
        if result["valid"]:
            print(f"PASS: Node '{a.node_id}' overlay is valid")
            print(f"  Declared: {result['declared_overlay']}")
            print(f"  Actual: {result['actual_state']}")
            print(f"  {result['recommendation']}")
        else:
            print(f"FAIL: Node '{a.node_id}' overlay validation failed:")
            for mismatch in result["mismatches"]:
                print(f"  - {mismatch}")
            if result["recommendation"]:
                print(f"  Recommendation: {result['recommendation']}")
    
    return 0 if result["valid"] else 1


if __name__ == "__main__":
    sys.exit(main())