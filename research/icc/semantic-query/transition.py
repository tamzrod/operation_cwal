#!/usr/bin/env python3
"""M4 — Validity Transition Engine.

Automates validity state transitions based on verified evidence.
Records evidence for auditability and prevents unsupported transitions.

Python 3 stdlib + Git only. No external dependencies, no network, no model.

Usage:
    python3 transition.py <repo-path> <node-id> <new-validity> \
        --evidence '{"timestamp": "...", "sources_checked": [...], "verifier": "..."}' \
        [--dry-run] [--json]

Exit codes:
    0 — transition successful (or dry-run validation passed)
    1 — transition failed or invalid
    2 — usage error
"""
import argparse
import json
import pathlib
import sys
from datetime import datetime, timezone


# ---------------------------------------------------------------------------
# Helpers
# ---------------------------------------------------------------------------

def load_json(p):
    return json.loads(p.read_text(encoding="utf-8"))


def save_json(p, data):
    p.parent.mkdir(parents=True, exist_ok=True)
    p.write_text(json.dumps(data, indent=2) + "\n", encoding="utf-8")


# ---------------------------------------------------------------------------
# Validation rules
# ---------------------------------------------------------------------------

VALID_VALIDITIES = {"unverified", "partial", "stale", "current"}


def validate_transition(old_validity, new_validity, evidence):
    """Validate that a transition is allowed given the evidence.
    
    Returns (valid, errors).
    """
    errors = []
    
    # Check validity values
    if old_validity not in VALID_VALIDITIES:
        errors.append(f"invalid old validity: {old_validity}")
    if new_validity not in VALID_VALIDITIES:
        errors.append(f"invalid new validity: {new_validity}")
    
    # Cannot transition to "current" without evidence of source verification
    if new_validity == "current":
        if not evidence.get("sources_checked"):
            errors.append("cannot transition to 'current' without sources_checked in evidence")
        if not evidence.get("verifier"):
            errors.append("cannot transition to 'current' without verifier in evidence")
        if not evidence.get("timestamp"):
            errors.append("cannot transition to 'current' without timestamp in evidence")
    
    # Cannot transition from "current" to "unverified" without explicit reason
    if old_validity == "current" and new_validity == "unverified":
        if not evidence.get("reason"):
            errors.append("cannot transition from 'current' to 'unverified' without reason in evidence")
    
    return len(errors) == 0, errors


# ---------------------------------------------------------------------------
# Transition log
# ---------------------------------------------------------------------------

def load_transition_log(icc_dir):
    """Load the transition log, or create empty if doesn't exist."""
    log_path = icc_dir / "transition-log.json"
    if log_path.exists():
        try:
            return load_json(log_path)
        except json.JSONDecodeError:
            pass
    return {"transitions": []}


def record_transition(icc_dir, node_id, old_validity, new_validity, evidence):
    """Record a transition in the log."""
    log = load_transition_log(icc_dir)
    
    entry = {
        "timestamp": datetime.now(timezone.utc).isoformat(),
        "node_id": node_id,
        "old_validity": old_validity,
        "new_validity": new_validity,
        "evidence": evidence,
    }
    
    log["transitions"].append(entry)
    save_json(icc_dir / "transition-log.json", log)
    
    return entry


# ---------------------------------------------------------------------------
# Main transition logic
# ---------------------------------------------------------------------------

def transition_validity(repo_path, node_id, new_validity, evidence, dry_run=False):
    """Transition a node's validity state with recorded evidence.
    
    Returns dict with:
        - success: bool
        - old_validity: str
        - new_validity: str
        - evidence_recorded: bool
        - manifest_updated: bool
        - errors: list
    """
    result = {
        "success": False,
        "old_validity": None,
        "new_validity": new_validity,
        "evidence_recorded": False,
        "manifest_updated": False,
        "errors": [],
    }
    
    icc_dir = repo_path / "ICC"
    manifest_path = icc_dir / "manifest.json"
    
    if not manifest_path.exists():
        result["errors"].append("manifest.json not found")
        return result
    
    try:
        manifest = load_json(manifest_path)
    except json.JSONDecodeError as e:
        result["errors"].append(f"manifest.json is not valid JSON: {e}")
        return result
    
    # Find the node
    node = None
    for n in manifest.get("nodes", []):
        if n.get("id") == node_id:
            node = n
            break
    
    if not node:
        result["errors"].append(f"node '{node_id}' not found in manifest")
        return result
    
    # Get current validity
    state = node.get("state", {})
    old_validity = state.get("validity")
    result["old_validity"] = old_validity
    
    # Validate transition
    valid, errors = validate_transition(old_validity, new_validity, evidence)
    if not valid:
        result["errors"].extend(errors)
        return result
    
    if dry_run:
        result["success"] = True
        result["evidence_recorded"] = False
        result["manifest_updated"] = False
        return result
    
    # Update manifest
    state["validity"] = new_validity
    node["state"] = state
    
    try:
        save_json(manifest_path, manifest)
        result["manifest_updated"] = True
    except Exception as e:
        result["errors"].append(f"failed to update manifest: {e}")
        return result
    
    # Record transition
    try:
        record_transition(icc_dir, node_id, old_validity, new_validity, evidence)
        result["evidence_recorded"] = True
    except Exception as e:
        result["errors"].append(f"failed to record transition: {e}")
        # Don't fail the whole operation if logging fails
    
    result["success"] = True
    return result


# ---------------------------------------------------------------------------
# CLI
# ---------------------------------------------------------------------------

def main():
    parser = argparse.ArgumentParser(description="ICC validity transition engine")
    parser.add_argument("repo_path", help="Path to repository root")
    parser.add_argument("node_id", help="Node ID to transition")
    parser.add_argument("new_validity", help="New validity state (unverified|partial|stale|current)")
    parser.add_argument("--evidence", required=True, help="JSON evidence object")
    parser.add_argument("--dry-run", action="store_true", help="Validate without making changes")
    parser.add_argument("--json", action="store_true", help="Output as JSON")
    a = parser.parse_args()
    
    repo_path = pathlib.Path(a.repo_path).resolve()
    if not repo_path.is_dir():
        print(f"Error: {repo_path} is not a directory", file=sys.stderr)
        return 2
    
    try:
        evidence = json.loads(a.evidence)
    except json.JSONDecodeError as e:
        print(f"Error: --evidence must be valid JSON: {e}", file=sys.stderr)
        return 2
    
    result = transition_validity(
        repo_path,
        a.node_id,
        a.new_validity,
        evidence,
        dry_run=a.dry_run
    )
    
    if a.json:
        print(json.dumps(result, indent=2))
    else:
        if result["success"]:
            print(f"SUCCESS: {a.node_id} validity transitioned from '{result['old_validity']}' to '{result['new_validity']}'")
            if result["evidence_recorded"]:
                print("Evidence recorded in ICC/transition-log.json")
            if a.dry_run:
                print("(dry-run: no changes made)")
        else:
            print(f"FAILED: {a.node_id} validity transition failed:")
            for error in result["errors"]:
                print(f"  - {error}")
    
    return 0 if result["success"] else 1


if __name__ == "__main__":
    sys.exit(main())