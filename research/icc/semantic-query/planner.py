#!/usr/bin/env python3
"""R3 — Maintenance planner.

Computes affected nodes, dependency deltas and finite maintenance worklist
from source changes. No repeated equivalent checks without changed inputs.
Python never certifies semantic truth from file existence alone.
Python 3 stdlib + Git only. No external dependencies, no network, no model.

Usage:
    python3 planner.py <repo-path> [--json] [--checkpoint <file>]

Exit codes:
    0 — maintenance plan generated (may be empty)
    1 — error or invalid state
    2 — usage error
"""
import argparse
import hashlib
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


def compute_input_hash(repo_path, manifest):
    """Compute a hash of the current input state to detect changes.

    This allows skipping equivalent checks when inputs haven't changed.
    """
    h = hashlib.sha256()

    # Hash manifest content
    h.update(json.dumps(manifest, sort_keys=True).encode())

    # Hash git state (HEAD, diff, untracked)
    head = git(repo_path, "rev-parse", "HEAD")
    h.update(head.encode())

    diff = git(repo_path, "diff", "--name-only", "--no-renames")
    h.update(diff.encode())

    untracked = git(repo_path, "ls-files", "--others", "--exclude-standard")
    h.update(untracked.encode())

    return h.hexdigest()


# ---------------------------------------------------------------------------
# Source change detection
# ---------------------------------------------------------------------------

def detect_source_changes(repo_path, manifest):
    """Detect which declared sources have changed since their baseline.

    Returns dict of source_path -> change_type:
        - "modified": tracked file changed (committed drift, staged or unstaged),
          or a file within a declared directory source was modified, deleted or renamed
        - "untracked": new untracked file (the source itself, or any file
          within a declared directory source)
        - "missing": declared source no longer exists, or baseline commit unavailable
        - "unchanged": no change detected

    Change detection compares the working tree against each node's recorded
    baseline commit to detect committed drift, plus staged/unstaged changes
    and untracked files. Directory sources (paths ending in "/") match any
    changed or untracked path under their prefix. Missing or invalid baselines
    prevent unsafe REUSE by treating all sources as missing.
    """
    changes = {}

    # Get all working tree changes (staged + unstaged vs HEAD)
    diff_output = git(repo_path, "diff", "--name-only", "--no-renames", "HEAD")
    untracked_output = git(repo_path, "ls-files", "--others", "--exclude-standard")

    changed_files = set(diff_output.splitlines()) if diff_output else set()
    untracked_files = set(untracked_output.splitlines()) if untracked_output else set()

    # Check each node's sources against its baseline
    for node in manifest.get("nodes", []):
        state = node.get("state", {})
        baseline = state.get("baseline")

        # If no baseline recorded, fall back to HEAD comparison only
        if not baseline:
            for src in node.get("sources", []):
                src_path = repo_path / src

                if not src_path.exists():
                    changes[src] = "missing"
                elif src.endswith("/"):
                    # Directory source: any changed/untracked path under the prefix
                    if any(p.startswith(src) for p in changed_files):
                        changes[src] = "modified"
                    elif any(p.startswith(src) for p in untracked_files):
                        changes[src] = "untracked"
                    else:
                        changes[src] = "unchanged"
                elif src in untracked_files:
                    changes[src] = "untracked"
                elif src in changed_files:
                    changes[src] = "modified"
                else:
                    changes[src] = "unchanged"
            continue

        # Verify baseline commit exists
        verify_result = git(repo_path, "rev-parse", "--verify", f"{baseline}^{{commit}}")
        if not verify_result:
            # Baseline doesn't exist - conservative: treat as missing to prevent unsafe REUSE
            for src in node.get("sources", []):
                changes[src] = "missing"
            continue

        # Get committed changes between baseline and HEAD (committed drift)
        committed_diff = git(repo_path, "diff", "--name-only", "--no-renames",
                             f"{baseline}..HEAD")
        committed_changed = set(committed_diff.splitlines()) if committed_diff else set()

        # Combine committed drift with working tree changes
        all_changed_files = changed_files | committed_changed

        for src in node.get("sources", []):
            src_path = repo_path / src

            if not src_path.exists():
                changes[src] = "missing"
            elif src.endswith("/"):
                # Directory source: any changed/untracked path under the prefix
                if any(p.startswith(src) for p in all_changed_files):
                    changes[src] = "modified"
                elif any(p.startswith(src) for p in untracked_files):
                    changes[src] = "untracked"
                else:
                    changes[src] = "unchanged"
            elif src in untracked_files:
                changes[src] = "untracked"
            elif src in all_changed_files:
                changes[src] = "modified"
            else:
                changes[src] = "unchanged"

    return changes


# ---------------------------------------------------------------------------
# Affected node computation
# ---------------------------------------------------------------------------

def compute_affected_nodes(manifest, source_changes):
    """Compute which nodes are affected by source changes or validity state.

    Returns dict of node_id -> list of affected sources with change types.
    Includes nodes with:
        - validity=unverified or overlay=unknown (highest priority)
        - at least one non-unchanged source
    """
    affected = {}

    for node in manifest.get("nodes", []):
        nid = node.get("id")
        if not nid:
            continue

        state = node.get("state", {})
        validity = state.get("validity")
        overlay = state.get("overlay")

        # Check validity state first (highest priority)
        if validity == "unverified" or overlay == "unknown":
            affected[nid] = [{"source": "state", "change": "unverified"}]
            continue

        # Existing source change detection
        node_changes = []
        for src in node.get("sources", []):
            change_type = source_changes.get(src, "unchanged")
            if change_type != "unchanged":
                node_changes.append({"source": src, "change": change_type})

        if node_changes:
            affected[nid] = node_changes

    return affected


# ---------------------------------------------------------------------------
# Dependency delta tracking
# ---------------------------------------------------------------------------

def compute_dependency_deltas(manifest, affected_nodes):
    """Compute dependency deltas for affected nodes.

    For each affected node, determine:
        - What changed (source paths and change types)
        - Whether parent/children are also affected (transitive)
        - Whether connectors point to affected nodes

    Returns dict of node_id -> delta info.
    """
    deltas = {}
    node_map = {n["id"]: n for n in manifest.get("nodes", []) if "id" in n}

    for nid, changes in affected_nodes.items():
        node = node_map.get(nid)
        if not node:
            continue

        delta = {
            "node": nid,
            "source_changes": changes,
            "parent_affected": False,
            "children_affected": [],
            "connectors_to_affected": [],
        }

        # Check if parent is affected
        parent = node.get("parent")
        if parent and parent in affected_nodes:
            delta["parent_affected"] = True

        # Check if children are affected
        for child in node.get("children", []):
            if child in affected_nodes:
                delta["children_affected"].append(child)

        # Check connectors to affected nodes
        for conn in node.get("connectors", []):
            target = conn.get("target")
            if target and target in affected_nodes:
                delta["connectors_to_affected"].append({
                    "target": target,
                    "relation": conn.get("relation"),
                })

        deltas[nid] = delta

    return deltas


# ---------------------------------------------------------------------------
# Maintenance worklist generation
# ---------------------------------------------------------------------------

def generate_worklist(manifest, affected_nodes, dependency_deltas):
    """Generate a finite maintenance worklist.

    Worklist items are ordered by:
        0. Nodes with validity=unverified or overlay=unknown (highest priority)
        1. Nodes with missing sources
        2. Nodes with modified sources
        3. Nodes with untracked sources
        4. Parent nodes (if children affected)
        5. Connector targets

    Each item includes:
        - node_id
        - reason (why maintenance is needed)
        - suggested_action (what to do)
        - priority (0=highest, higher numbers = lower priority)

    Returns list of worklist items. Bounded — no unbounded retry loops.
    """
    worklist = []
    node_map = {n["id"]: n for n in manifest.get("nodes", []) if "id" in n}

    # Priority 0: Unverified nodes (highest priority)
    for nid, changes in affected_nodes.items():
        state_changes = [c for c in changes if c["change"] == "unverified"]
        if state_changes:
            node = node_map.get(nid, {})
            state = node.get("state", {})
            validity = state.get("validity")
            overlay = state.get("overlay")

            worklist.append({
                "node_id": nid,
                "reason": f"node requires individual verification (validity={validity}, overlay={overlay})",
                "suggested_action": "verify semantic facts against sources and transition to current",
                "priority": 0,
            })

    # Priority 1: Missing sources
    for nid, changes in affected_nodes.items():
        missing = [c for c in changes if c["change"] == "missing"]
        if missing:
            worklist.append({
                "node_id": nid,
                "reason": f"missing source(s): {[c['source'] for c in missing]}",
                "suggested_action": "restore or remove declared source dependency",
                "priority": 1,
            })

    # Priority 2: Modified sources
    for nid, changes in affected_nodes.items():
        modified = [c for c in changes if c["change"] == "modified"]
        if modified:
            worklist.append({
                "node_id": nid,
                "reason": f"modified source(s): {[c['source'] for c in modified]}",
                "suggested_action": "verify semantic facts against updated source",
                "priority": 2,
            })

    # Priority 3: Untracked sources
    for nid, changes in affected_nodes.items():
        untracked = [c for c in changes if c["change"] == "untracked"]
        if untracked:
            worklist.append({
                "node_id": nid,
                "reason": f"untracked source(s): {[c['source'] for c in untracked]}",
                "suggested_action": "add to git or remove from manifest sources",
                "priority": 3,
            })

    # Priority 4: Parent nodes with affected children
    for nid, delta in dependency_deltas.items():
        if delta["children_affected"]:
            worklist.append({
                "node_id": nid,
                "reason": f"children affected: {delta['children_affected']}",
                "suggested_action": "review parent context for consistency with children",
                "priority": 4,
            })

    # Priority 5: Connector targets that are affected
    for nid, delta in dependency_deltas.items():
        if delta["connectors_to_affected"]:
            targets = [c["target"] for c in delta["connectors_to_affected"]]
            worklist.append({
                "node_id": nid,
                "reason": f"connector targets affected: {targets}",
                "suggested_action": "review connector relationships",
                "priority": 5,
            })

    # Sort by priority, then by node_id for deterministic ordering
    worklist.sort(key=lambda x: (x["priority"], x["node_id"]))

    return worklist


# ---------------------------------------------------------------------------
# Legacy migration detection
# ---------------------------------------------------------------------------

def detect_legacy_map(icc_dir):
    """Detect if an ICC directory uses legacy structure.

    Returns (is_legacy, details).
    """
    manifest_path = icc_dir / "manifest.json"
    index_path = icc_dir / "INDEX.md"
    context_dir = icc_dir / "context"

    has_manifest = manifest_path.exists()
    has_index = index_path.exists()
    has_context = context_dir.exists() and any(context_dir.glob("*.md"))

    if not has_manifest and (has_index or has_context):
        return True, {
            "pattern": "legacy",
            "has_manifest": False,
            "has_index": has_index,
            "has_context": has_context,
            "migration_required": True,
        }

    return False, {"pattern": "v2", "has_manifest": True}


def generate_migration_plan(icc_dir):
    """Generate an explicit migration plan for legacy maps.

    Returns dict with migration steps and requirements.
    """
    is_legacy, details = detect_legacy_map(icc_dir)

    if not is_legacy:
        return {"migration_required": False, "current_format": True}

    # Analyze legacy structure
    index_path = icc_dir / "INDEX.md"
    context_dir = icc_dir / "context"

    legacy_files = []
    if context_dir.exists():
        for f in context_dir.glob("*.md"):
            legacy_files.append(str(f.relative_to(icc_dir.parent)))

    return {
        "migration_required": True,
        "current_format": False,
        "legacy_pattern": details["pattern"],
        "legacy_files": legacy_files,
        "migration_steps": [
            "1. Parse legacy INDEX.md to extract node references",
            "2. Identify material source dependencies for each concept",
            "3. Create V2 manifest.json with proper node structure",
            "4. Split combined context files into individual node files",
            "5. Establish complete material dependency coverage",
            "6. Set initial state to unverified (not current)",
            "7. Verify each node individually before marking current",
            "8. Update INDEX.md to match V2 structure",
        ],
        "requirements": [
            "Complete material dependency coverage before marking current",
            "Individual node verification required",
            "No automatic semantic truth certification from file existence",
            "Preserve original knowledge during migration",
        ],
    }


# ---------------------------------------------------------------------------
# Checkpoint support
# ---------------------------------------------------------------------------

def save_checkpoint(checkpoint_path, plan):
    """Save maintenance plan to checkpoint file for interruption-safe resumption."""
    checkpoint_path.parent.mkdir(parents=True, exist_ok=True)
    checkpoint_path.write_text(json.dumps(plan, indent=2) + "\n", encoding="utf-8")


def load_checkpoint(checkpoint_path):
    """Load a previously saved checkpoint. Returns None if not found."""
    if not checkpoint_path.exists():
        return None
    try:
        return load_json(checkpoint_path)
    except (json.JSONDecodeError, KeyError):
        return None


# ---------------------------------------------------------------------------
# Main planner
# ---------------------------------------------------------------------------

def plan_maintenance(repo_path, checkpoint_path=None):
    """Run the full maintenance planning pipeline.

    Returns a plan dict with:
        - input_hash: hash of current inputs for change detection
        - legacy_detected: whether legacy map pattern found
        - migration_plan: explicit migration steps if legacy
        - source_changes: detected changes per source
        - affected_nodes: nodes with non-unchanged sources
        - dependency_deltas: transitive impact analysis
        - worklist: finite maintenance worklist (ordered by priority)
        - summary: human-readable summary
    """
    icc_dir = repo_path / "ICC"

    # Check for legacy map
    is_legacy, legacy_details = detect_legacy_map(icc_dir)
    migration_plan = generate_migration_plan(icc_dir) if is_legacy else None

    # Load manifest (skip if legacy)
    if is_legacy:
        return {
            "input_hash": None,
            "legacy_detected": True,
            "migration_plan": migration_plan,
            "source_changes": {},
            "affected_nodes": {},
            "dependency_deltas": {},
            "worklist": [],
            "summary": "Legacy map detected. Migration required before maintenance planning.",
        }

    manifest_path = icc_dir / "manifest.json"
    if not manifest_path.exists():
        return {
            "input_hash": None,
            "legacy_detected": False,
            "migration_plan": None,
            "source_changes": {},
            "affected_nodes": {},
            "dependency_deltas": {},
            "worklist": [],
            "summary": "Error: no manifest.json found and not detected as legacy.",
        }

    manifest = load_json(manifest_path)

    # Compute input hash for change detection
    input_hash = compute_input_hash(repo_path, manifest)

    # Check if we can skip (inputs unchanged since last checkpoint)
    if checkpoint_path:
        prev_checkpoint = load_checkpoint(checkpoint_path)
        if prev_checkpoint and prev_checkpoint.get("input_hash") == input_hash:
            return {
                "input_hash": input_hash,
                "legacy_detected": False,
                "migration_plan": None,
                "source_changes": prev_checkpoint.get("source_changes", {}),
                "affected_nodes": prev_checkpoint.get("affected_nodes", {}),
                "dependency_deltas": prev_checkpoint.get("dependency_deltas", {}),
                "worklist": prev_checkpoint.get("worklist", []),
                "summary": "No input changes detected. Reusing previous plan.",
                "skipped": True,
            }

    # Detect source changes
    source_changes = detect_source_changes(repo_path, manifest)

    # Compute affected nodes
    affected_nodes = compute_affected_nodes(manifest, source_changes)

    # Compute dependency deltas
    dependency_deltas = compute_dependency_deltas(manifest, affected_nodes)

    # Generate worklist
    worklist = generate_worklist(manifest, affected_nodes, dependency_deltas)

    # Build summary
    if not worklist:
        summary = "No maintenance required. All nodes current."
    else:
        summary = f"Maintenance required for {len(worklist)} item(s): " + ", ".join(
            f"{w['node_id']} (priority {w['priority']})" for w in worklist[:5]
        )
        if len(worklist) > 5:
            summary += f" ... and {len(worklist) - 5} more"

    plan = {
        "input_hash": input_hash,
        "legacy_detected": False,
        "migration_plan": None,
        "source_changes": source_changes,
        "affected_nodes": affected_nodes,
        "dependency_deltas": dependency_deltas,
        "worklist": worklist,
        "summary": summary,
    }

    # Save checkpoint if requested
    if checkpoint_path:
        save_checkpoint(checkpoint_path, plan)

    return plan


def main():
    parser = argparse.ArgumentParser(description="ICC maintenance planner")
    parser.add_argument("repo_path", help="Path to repository root")
    parser.add_argument("--json", action="store_true", help="Output as JSON")
    parser.add_argument("--checkpoint", help="Checkpoint file for interruption-safe resumption")
    a = parser.parse_args()

    repo_path = pathlib.Path(a.repo_path).resolve()
    if not repo_path.is_dir():
        print(f"Error: {repo_path} is not a directory", file=sys.stderr)
        return 2

    checkpoint_path = pathlib.Path(a.checkpoint) if a.checkpoint else None

    plan = plan_maintenance(repo_path, checkpoint_path)

    if a.json:
        print(json.dumps(plan, indent=2))
    else:
        print(plan["summary"])
        if plan.get("worklist"):
            print("\nWorklist:")
            for item in plan["worklist"]:
                print(f"  [{item['priority']}] {item['node_id']}: {item['reason']}")
                print(f"      Action: {item['suggested_action']}")

    return 0


if __name__ == "__main__":
    sys.exit(main())