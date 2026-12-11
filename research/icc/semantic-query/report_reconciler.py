#!/usr/bin/env python3
"""M5 — Report Reconciler.

Detects inconsistencies between reports (BOOTSTRAP_REPORT.md, MAINTENANCE_REPORT.md)
and manifest state. Flags conflicts for resolution.

Python 3 stdlib + Git only. No external dependencies, no network, no model.

Usage:
    python3 report_reconciler.py <repo-path> \
        --reports ICC/BOOTSTRAP_REPORT.md ICC/MAINTENANCE_REPORT.md \
        [--json]

Exit codes:
    0 — reports consistent with manifest
    1 — conflicts detected
    2 — usage error
"""
import argparse
import json
import pathlib
import re
import sys


# ---------------------------------------------------------------------------
# Helpers
# ---------------------------------------------------------------------------

def load_json(p):
    return json.loads(p.read_text(encoding="utf-8"))


# ---------------------------------------------------------------------------
# Report parsing
# ---------------------------------------------------------------------------

def extract_node_claims(report_path):
    """Extract node state claims from a report.
    
    Returns dict of node_id -> {"validity": str, "overlay": str, "claims": list}
    """
    if not report_path.exists():
        return {}
    
    try:
        text = report_path.read_text(encoding="utf-8")
    except Exception:
        return {}
    
    claims = {}
    
    # Pattern: "node X is current/unverified/partial/stale"
    validity_pattern = r'node\s+(\w+)\s+(?:is|has)\s+(current|unverified|partial|stale)'
    for match in re.finditer(validity_pattern, text, re.IGNORECASE):
        node_id = match.group(1)
        validity = match.group(2).lower()
        
        if node_id not in claims:
            claims[node_id] = {"validity": None, "overlay": None, "claims": []}
        
        claims[node_id]["validity"] = validity
        claims[node_id]["claims"].append(f"validity: {validity}")
    
    # Pattern: "node X has overlay clean/unknown/audited"
    overlay_pattern = r'node\s+(\w+)\s+has\s+overlay\s+(clean|unknown|audited)'
    for match in re.finditer(overlay_pattern, text, re.IGNORECASE):
        node_id = match.group(1)
        overlay = match.group(2).lower()
        
        if node_id not in claims:
            claims[node_id] = {"validity": None, "overlay": None, "claims": []}
        
        claims[node_id]["overlay"] = overlay
        claims[node_id]["claims"].append(f"overlay: {overlay}")
    
    # Pattern: "all nodes are unverified/current"
    all_pattern = r'all\s+(?:\d+\s+)?nodes?\s+(?:are|is)\s+(current|unverified|partial|stale)'
    for match in re.finditer(all_pattern, text, re.IGNORECASE):
        validity = match.group(1).lower()
        
        # This is a global claim, we'll handle it separately
        claims["__all__"] = {"validity": validity, "overlay": None, "claims": [f"all nodes: {validity}"]}
    
    return claims


# ---------------------------------------------------------------------------
# Reconciliation logic
# ---------------------------------------------------------------------------

def reconcile_reports(repo_path, report_paths):
    """Reconcile report claims with manifest state.
    
    Returns dict with:
        - consistent: bool
        - conflicts: list of conflict dicts
        - recommendations: list of strings
    """
    result = {
        "consistent": True,
        "conflicts": [],
        "recommendations": [],
    }
    
    icc_dir = repo_path / "ICC"
    manifest_path = icc_dir / "manifest.json"
    
    if not manifest_path.exists():
        result["consistent"] = False
        result["conflicts"].append({
            "node_id": None,
            "report_claim": "N/A",
            "manifest_state": "N/A",
            "severity": "error",
            "message": "manifest.json not found"
        })
        return result
    
    try:
        manifest = load_json(manifest_path)
    except json.JSONDecodeError as e:
        result["consistent"] = False
        result["conflicts"].append({
            "node_id": None,
            "report_claim": "N/A",
            "manifest_state": "N/A",
            "severity": "error",
            "message": f"manifest.json is not valid JSON: {e}"
        })
        return result
    
    # Build manifest state map
    manifest_state = {}
    for node in manifest.get("nodes", []):
        nid = node.get("id")
        if not nid:
            continue
        
        state = node.get("state", {})
        manifest_state[nid] = {
            "validity": state.get("validity"),
            "overlay": state.get("overlay"),
        }
    
    # Extract claims from all reports
    all_claims = {}
    for report_path in report_paths:
        claims = extract_node_claims(report_path)
        for node_id, claim_data in claims.items():
            if node_id not in all_claims:
                all_claims[node_id] = {"validity": None, "overlay": None, "claims": []}
            
            # Merge claims (later reports override earlier ones)
            if claim_data["validity"]:
                all_claims[node_id]["validity"] = claim_data["validity"]
            if claim_data["overlay"]:
                all_claims[node_id]["overlay"] = claim_data["overlay"]
            all_claims[node_id]["claims"].extend(claim_data["claims"])
    
    # Check for conflicts
    for node_id, claim_data in all_claims.items():
        if node_id == "__all__":
            # Global claim about all nodes
            global_validity = claim_data["validity"]
            
            # Check against each node in manifest
            for nid, mstate in manifest_state.items():
                if mstate["validity"] and mstate["validity"] != global_validity:
                    result["consistent"] = False
                    result["conflicts"].append({
                        "node_id": nid,
                        "report_claim": f"all nodes are {global_validity}",
                        "manifest_state": f"validity: {mstate['validity']}",
                        "severity": "warning",
                        "message": f"Report claims all nodes are {global_validity}, but {nid} is {mstate['validity']}"
                    })
            continue
        
        # Node-specific claim
        if node_id not in manifest_state:
            result["consistent"] = False
            result["conflicts"].append({
                "node_id": node_id,
                "report_claim": str(claim_data["claims"]),
                "manifest_state": "node not found",
                "severity": "error",
                "message": f"Report mentions node '{node_id}' but it's not in manifest"
            })
            continue
        
        mstate = manifest_state[node_id]
        
        # Check validity conflict
        if claim_data["validity"] and mstate["validity"]:
            if claim_data["validity"] != mstate["validity"]:
                result["consistent"] = False
                result["conflicts"].append({
                    "node_id": node_id,
                    "report_claim": f"validity: {claim_data['validity']}",
                    "manifest_state": f"validity: {mstate['validity']}",
                    "severity": "error",
                    "message": f"Validity conflict for {node_id}: report says {claim_data['validity']}, manifest says {mstate['validity']}"
                })
        
        # Check overlay conflict
        if claim_data["overlay"] and mstate["overlay"]:
            if claim_data["overlay"] != mstate["overlay"]:
                result["consistent"] = False
                result["conflicts"].append({
                    "node_id": node_id,
                    "report_claim": f"overlay: {claim_data['overlay']}",
                    "manifest_state": f"overlay: {mstate['overlay']}",
                    "severity": "warning",
                    "message": f"Overlay conflict for {node_id}: report says {claim_data['overlay']}, manifest says {mstate['overlay']}"
                })
    
    # Generate recommendations
    if not result["consistent"]:
        error_count = sum(1 for c in result["conflicts"] if c["severity"] == "error")
        warning_count = sum(1 for c in result["conflicts"] if c["severity"] == "warning")
        
        if error_count > 0:
            result["recommendations"].append(
                f"Resolve {error_count} error-level conflict(s) before proceeding"
            )
        
        if warning_count > 0:
            result["recommendations"].append(
                f"Review {warning_count} warning-level conflict(s)"
            )
        
        result["recommendations"].append(
            "Update either the reports or the manifest to achieve consistency"
        )
    
    return result


# ---------------------------------------------------------------------------
# CLI
# ---------------------------------------------------------------------------

def main():
    parser = argparse.ArgumentParser(description="ICC report reconciler")
    parser.add_argument("repo_path", help="Path to repository root")
    parser.add_argument("--reports", nargs="+", required=True, help="Report file paths")
    parser.add_argument("--json", action="store_true", help="Output as JSON")
    a = parser.parse_args()
    
    repo_path = pathlib.Path(a.repo_path).resolve()
    if not repo_path.is_dir():
        print(f"Error: {repo_path} is not a directory", file=sys.stderr)
        return 2
    
    report_paths = [repo_path / r for r in a.reports]
    
    result = reconcile_reports(repo_path, report_paths)
    
    if a.json:
        print(json.dumps(result, indent=2))
    else:
        if result["consistent"]:
            print("PASS: Reports are consistent with manifest")
        else:
            print(f"FAIL: {len(result['conflicts'])} conflict(s) detected:")
            for conflict in result["conflicts"]:
                severity = conflict["severity"].upper()
                print(f"  [{severity}] {conflict['message']}")
            
            if result["recommendations"]:
                print("\nRecommendations:")
                for rec in result["recommendations"]:
                    print(f"  - {rec}")
    
    return 0 if result["consistent"] else 1


if __name__ == "__main__":
    sys.exit(main())