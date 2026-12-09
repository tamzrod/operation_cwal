#!/usr/bin/env python3
"""R2 — Deterministic ICC structural validator.

Validates V2 ICC manifest structure without claiming semantic truth.
Python 3 stdlib + Git only. No external dependencies, no network, no model.

Usage:
    python3 validator.py <path-to-icc-dir> [--json]

Exit codes:
    0 — structurally valid
    1 — structural errors found
    2 — usage or I/O error
"""
import argparse
import json
import pathlib
import re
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
# Validation checks
# ---------------------------------------------------------------------------

SHA_PATTERN = re.compile(r"^[0-9a-f]{40}$")
VALID_OVERLAYS = {"unknown", "clean", "audited"}
VALID_VALIDITIES = {"unverified", "partial", "stale", "current"}


def validate_manifest(icc_dir):
    """Run all structural validation checks. Returns (valid, issues)."""
    issues = []

    manifest_path = icc_dir / "manifest.json"
    if not manifest_path.exists():
        return False, ["missing manifest.json"]

    try:
        manifest = load_json(manifest_path)
    except json.JSONDecodeError as e:
        return False, [f"manifest.json is not valid JSON: {e}"]

    nodes = manifest.get("nodes")
    if not isinstance(nodes, list) or not nodes:
        return False, ["manifest.nodes is missing or empty"]

    # --- Pass 1: collect IDs and check uniqueness ---
    ids = set()
    for i, node in enumerate(nodes):
        nid = node.get("id")
        if not nid or not isinstance(nid, str):
            issues.append(f"node[{i}]: missing or invalid id")
            continue
        if nid in ids:
            issues.append(f"duplicate id: {nid}")
        ids.add(nid)

    # --- Pass 2: per-node field validation ---
    node_map = {}
    for i, node in enumerate(nodes):
        nid = node.get("id")
        if not nid:
            continue
        node_map[nid] = node

        # File path
        fpath = node.get("file")
        if not fpath or not isinstance(fpath, str):
            issues.append(f"node {nid}: missing or invalid file")
        else:
            full = icc_dir.parent / fpath  # ICC dir is typically repo/ICC
            # Try relative to repo root (parent of ICC/)
            if not full.exists():
                # Also try relative to icc_dir itself
                alt = icc_dir / fpath
                if not alt.exists():
                    issues.append(f"node {nid}: context file not found: {fpath}")

        # Parent reference
        parent = node.get("parent")
        if parent is not None:
            if not isinstance(parent, str):
                issues.append(f"node {nid}: parent must be string or null")
            elif parent not in ids:
                issues.append(f"node {nid}: parent '{parent}' not found in manifest")

        # Children references
        children = node.get("children", [])
        if not isinstance(children, list):
            issues.append(f"node {nid}: children must be a list")
        else:
            for child in children:
                if not isinstance(child, str):
                    issues.append(f"node {nid}: child must be string")
                elif child not in ids:
                    issues.append(f"node {nid}: child '{child}' not found in manifest")

        # Connectors
        connectors = node.get("connectors", [])
        if not isinstance(connectors, list):
            issues.append(f"node {nid}: connectors must be a list")
        else:
            for conn in connectors:
                if not isinstance(conn, dict):
                    issues.append(f"node {nid}: connector must be an object")
                    continue
                target = conn.get("target")
                relation = conn.get("relation")
                if not target or not isinstance(target, str):
                    issues.append(f"node {nid}: connector missing target")
                elif target not in ids:
                    issues.append(f"node {nid}: connector target '{target}' not found")
                if not relation or not isinstance(relation, str):
                    issues.append(f"node {nid}: connector missing relation")

        # Sources
        sources = node.get("sources", [])
        if not isinstance(sources, list):
            issues.append(f"node {nid}: sources must be a list")
        else:
            for src in sources:
                if not isinstance(src, str):
                    issues.append(f"node {nid}: source must be string")
                    continue
                # Check source file exists (relative to repo root)
                repo_root = icc_dir.parent
                if not (repo_root / src).exists():
                    issues.append(f"node {nid}: declared source missing: {src}")

        # State
        state = node.get("state")
        if not isinstance(state, dict):
            issues.append(f"node {nid}: state must be an object")
            continue

        baseline = state.get("baseline")
        if baseline is not None:
            if not isinstance(baseline, str) or not SHA_PATTERN.match(baseline):
                issues.append(f"node {nid}: baseline must be null or 40-char hex SHA")

        overlay = state.get("overlay")
        if overlay not in VALID_OVERLAYS:
            issues.append(f"node {nid}: invalid overlay '{overlay}', expected one of {VALID_OVERLAYS}")

        validity = state.get("validity")
        if validity not in VALID_VALIDITIES:
            issues.append(f"node {nid}: invalid validity '{validity}', expected one of {VALID_VALIDITIES}")

        # Fingerprint check for audited overlay
        if overlay == "audited":
            fingerprints = state.get("fingerprints")
            if not fingerprints or not isinstance(fingerprints, dict):
                issues.append(f"node {nid}: audited overlay requires fingerprints object")

    # --- Pass 3: reciprocal tree check ---
    for nid, node in node_map.items():
        parent = node.get("parent")
        if parent is not None and parent in node_map:
            parent_node = node_map[parent]
            children = parent_node.get("children", [])
            if nid not in children:
                issues.append(
                    f"node {nid}: parent '{parent}' does not list '{nid}' as child"
                )

    # --- Pass 4: cycle detection (parent direction) ---
    for start_id in node_map:
        visited = set()
        current = start_id
        while current is not None and current in node_map:
            if current in visited:
                issues.append(f"cycle detected in parent chain involving: {current}")
                break
            visited.add(current)
            current = node_map[current].get("parent")

    # --- Pass 5: cycle detection (children direction) ---
    for start_id in node_map:
        stack = [start_id]
        visited = set()
        while stack:
            current = stack.pop()
            if current in visited:
                issues.append(f"cycle detected in children chain involving: {current}")
                break
            visited.add(current)
            node = node_map.get(current)
            if node:
                for child in node.get("children", []):
                    if child in node_map:
                        stack.append(child)

    # --- Pass 6: index parity ---
    index_path = icc_dir / "INDEX.md"
    if not index_path.exists():
        issues.append("missing INDEX.md")
    else:
        index_text = index_path.read_text(encoding="utf-8")
        for nid in ids:
            if nid not in index_text:
                issues.append(f"node '{nid}' not referenced in INDEX.md")

    # --- Pass 7: state plausibility (freshness vs declared validity) ---
    repo_root = icc_dir.parent
    for nid, node in node_map.items():
        state = node.get("state", {})
        validity = state.get("validity")
        baseline = state.get("baseline")
        sources = node.get("sources", [])

        if validity == "current" and baseline and sources:
            # Check if any source has changed since baseline
            diff_output = git(repo_root, "diff", "--name-only", "--no-renames", baseline, "--")
            untracked = git(repo_root, "ls-files", "--others", "--exclude-standard")
            all_changes = set(diff_output.splitlines()) | set(untracked.splitlines())

            changed_sources = [s for s in sources if s in all_changes]
            missing_sources = [s for s in sources if not (repo_root / s).exists()]

            if changed_sources or missing_sources:
                issues.append(
                    f"node {nid}: declared validity 'current' but sources changed or missing: "
                    f"{changed_sources + missing_sources}"
                )

    return len(issues) == 0, issues


# ---------------------------------------------------------------------------
# Main
# ---------------------------------------------------------------------------

def main():
    parser = argparse.ArgumentParser(description="V2 ICC structural validator")
    parser.add_argument("icc_dir", help="Path to ICC directory (containing manifest.json)")
    parser.add_argument("--json", action="store_true", help="Output results as JSON")
    a = parser.parse_args()

    icc_dir = pathlib.Path(a.icc_dir).resolve()
    if not icc_dir.is_dir():
        print(f"Error: {icc_dir} is not a directory", file=sys.stderr)
        return 2

    valid, issues = validate_manifest(icc_dir)

    if a.json:
        result = {"valid": valid, "issues": issues, "icc_dir": str(icc_dir)}
        print(json.dumps(result, indent=2))
    else:
        if valid:
            print("PASS: structurally valid")
        else:
            print(f"FAIL: {len(issues)} issue(s) found:")
            for issue in issues:
                print(f"  - {issue}")

    return 0 if valid else 1


if __name__ == "__main__":
    sys.exit(main())