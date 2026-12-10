#!/usr/bin/env python3
"""R4 — Read-only semantic query engine.

Explicit node/section selectors, zoom/pan/trace, bounded traversal,
deterministic ordering, validity/provenance and explicit missing/stale results.
No LLM, embeddings or GPU required. Python 3 stdlib + Git only.

Usage:
    python3 query.py <repo-path> <command> [args] [--json]

Commands:
    lookup <node-id>           — direct node lookup by ID
    section <node-id> <header> — query specific section of node content
    children <node-id>         — list direct children (pan level)
    parent <node-id>           — get parent node
    trace <node-id>            — follow connectors and relationships
    zoom-in <node-id>          — navigate to children (bounded)
    zoom-out <node-id>         — navigate to parent
    search <pattern>           — search nodes by ID or content pattern

Exit codes:
    0 — query successful
    1 — node not found, stale, or invalid
    2 — usage error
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
# Query engine
# ---------------------------------------------------------------------------

class QueryEngine:
    """Read-only ICC query engine with bounded traversal."""

    def __init__(self, repo_path, max_depth=10, max_width=50):
        self.repo_path = pathlib.Path(repo_path).resolve()
        self.icc_dir = self.repo_path / "ICC"
        self.max_depth = max_depth
        self.max_width = max_width

        # Load manifest
        manifest_path = self.icc_dir / "manifest.json"
        if not manifest_path.exists():
            raise FileNotFoundError(f"No manifest.json in {self.icc_dir}")

        self.manifest = load_json(manifest_path)
        self.nodes = {n["id"]: n for n in self.manifest.get("nodes", []) if "id" in n}

    def _get_node(self, node_id):
        """Get node by ID. Returns None if not found."""
        return self.nodes.get(node_id)

    def _check_freshness(self, node):
        """Check if node is fresh. Returns (is_fresh, details)."""
        state = node.get("state", {})
        validity = state.get("validity")

        # Unverified nodes are never fresh
        if validity == "unverified":
            return False, {
                "status": "unverified",
                "reason": "node requires individual verification before certification"
            }

        baseline = state.get("baseline")
        sources = node.get("sources", [])

        if not baseline or not sources:
            return True, {"status": "current", "reason": "no baseline or no sources"}

        # Check for changed sources
        diff_output = git(self.repo_path, "diff", "--name-only", "--no-renames", baseline, "--")
        untracked = git(self.repo_path, "ls-files", "--others", "--exclude-standard")

        changed_files = set(diff_output.splitlines()) if diff_output else set()
        untracked_files = set(untracked.splitlines()) if untracked else set()
        all_changes = changed_files | untracked_files

        # Check for missing sources
        missing = [s for s in sources if not (self.repo_path / s).exists()]
        if missing:
            return False, {"status": "stale", "reason": f"missing sources: {missing}"}

        # Check for changed sources
        changed_sources = [s for s in sources if s in all_changes]
        if changed_sources:
            return False, {"status": "stale", "reason": f"changed sources: {changed_sources}"}

        return True, {"status": "current", "reason": "all sources unchanged"}

    def _build_result(self, node, include_content=True):
        """Build a query result with validity/provenance."""
        if not node:
            return None

        is_fresh, freshness = self._check_freshness(node)

        result = {
            "id": node["id"],
            "file": node.get("file"),
            "parent": node.get("parent"),
            "children": node.get("children", []),
            "connectors": node.get("connectors", []),
            "sources": node.get("sources", []),
            "state": node.get("state", {}),
            "freshness": freshness,
        }

        if include_content:
            ctx_path = self.repo_path / node.get("file", "")
            if ctx_path.exists():
                result["content"] = ctx_path.read_text(encoding="utf-8")
            else:
                result["content"] = None
                result["content_error"] = "context file not found"

        return result

    # --- Query operations ---

    def lookup(self, node_id):
        """Direct node lookup by ID."""
        node = self._get_node(node_id)
        if not node:
            return {"error": "not_found", "node_id": node_id}
        return self._build_result(node)

    def section(self, node_id, header):
        """Query specific section of node content by markdown header."""
        node = self._get_node(node_id)
        if not node:
            return {"error": "not_found", "node_id": node_id}

        result = self._build_result(node, include_content=True)
        if not result or not result.get("content"):
            return {"error": "no_content", "node_id": node_id}

        # Extract section by header
        content = result["content"]
        lines = content.split("\n")

        # Find the header (case-insensitive match)
        header_pattern = re.compile(r"^#+\s*" + re.escape(header), re.IGNORECASE)
        start_idx = None
        for i, line in enumerate(lines):
            if header_pattern.match(line.strip()):
                start_idx = i
                break

        if start_idx is None:
            return {"error": "section_not_found", "node_id": node_id, "header": header}

        # Extract until next header of same or higher level
        header_level = len(lines[start_idx]) - len(lines[start_idx].lstrip("#"))
        section_lines = [lines[start_idx]]

        for line in lines[start_idx + 1:]:
            stripped = line.strip()
            if stripped.startswith("#"):
                current_level = len(stripped) - len(stripped.lstrip("#"))
                if current_level <= header_level:
                    break
            section_lines.append(line)

        result["section"] = {
            "header": header,
            "content": "\n".join(section_lines),
        }

        return result

    def children(self, node_id):
        """List direct children (pan at current level)."""
        node = self._get_node(node_id)
        if not node:
            return {"error": "not_found", "node_id": node_id}

        child_ids = node.get("children", [])[:self.max_width]
        results = []
        for cid in child_ids:
            child_node = self._get_node(cid)
            if child_node:
                results.append(self._build_result(child_node, include_content=False))
            else:
                results.append({"error": "not_found", "node_id": cid})

        return {"parent": node_id, "children": results, "count": len(results)}

    def parent(self, node_id):
        """Get parent node."""
        node = self._get_node(node_id)
        if not node:
            return {"error": "not_found", "node_id": node_id}

        parent_id = node.get("parent")
        if not parent_id:
            return {"node_id": node_id, "parent": None, "message": "root node"}

        parent_node = self._get_node(parent_id)
        if not parent_node:
            return {"error": "not_found", "node_id": parent_id, "referenced_by": node_id}

        return self._build_result(parent_node, include_content=False)

    def trace(self, node_id, max_depth=None):
        """Follow connectors and parent/child relationships with cycle detection."""
        if max_depth is None:
            max_depth = self.max_depth

        node = self._get_node(node_id)
        if not node:
            return {"error": "not_found", "node_id": node_id}

        visited = set()
        traces = []

        def traverse(nid, depth, path):
            if depth > max_depth:
                traces.append({"node": nid, "status": "depth_limit", "path": path})
                return
            if nid in visited:
                traces.append({"node": nid, "status": "cycle_detected", "path": path})
                return

            visited.add(nid)
            current_path = path + [nid]
            n = self._get_node(nid)
            if not n:
                traces.append({"node": nid, "status": "not_found", "path": current_path})
                return

            result = self._build_result(n, include_content=False)
            result["trace_path"] = current_path
            result["depth"] = depth
            traces.append(result)

            # Follow children
            for child in n.get("children", [])[:self.max_width]:
                traverse(child, depth + 1, current_path)

            # Follow connectors
            for conn in n.get("connectors", []):
                target = conn.get("target")
                if target:
                    traverse(target, depth + 1, current_path)

        traverse(node_id, 0, [])
        return {"start": node_id, "traces": traces, "count": len(traces)}

    def zoom_in(self, node_id):
        """Navigate to children (bounded)."""
        return self.children(node_id)

    def zoom_out(self, node_id):
        """Navigate to parent."""
        return self.parent(node_id)

    def search(self, pattern):
        """Search nodes by ID or content pattern."""
        results = []
        pattern_re = re.compile(pattern, re.IGNORECASE)

        for nid, node in sorted(self.nodes.items()):  # deterministic ordering
            match = False
            matched_fields = []

            # Search ID
            if pattern_re.search(nid):
                match = True
                matched_fields.append("id")

            # Search content
            ctx_path = self.repo_path / node.get("file", "")
            if ctx_path.exists():
                content = ctx_path.read_text(encoding="utf-8")
                if pattern_re.search(content):
                    match = True
                    matched_fields.append("content")

            # Search sources
            for src in node.get("sources", []):
                if pattern_re.search(src):
                    match = True
                    matched_fields.append("sources")
                    break

            if match:
                result = self._build_result(node, include_content=False)
                result["matched_fields"] = matched_fields
                results.append(result)

        return {"pattern": pattern, "results": results, "count": len(results)}


# ---------------------------------------------------------------------------
# Main
# ---------------------------------------------------------------------------

def main():
    parser = argparse.ArgumentParser(description="ICC read-only query engine")
    parser.add_argument("repo_path", help="Path to repository root")
    parser.add_argument("command", choices=["lookup", "section", "children", "parent",
                                             "trace", "zoom-in", "zoom-out", "search"])
    parser.add_argument("args", nargs="*", help="Command arguments")
    parser.add_argument("--json", action="store_true", help="Output as JSON")
    parser.add_argument("--max-depth", type=int, default=10, help="Maximum traversal depth")
    parser.add_argument("--max-width", type=int, default=50, help="Maximum traversal width")
    a = parser.parse_args()

    repo_path = pathlib.Path(a.repo_path).resolve()
    if not repo_path.is_dir():
        print(f"Error: {repo_path} is not a directory", file=sys.stderr)
        return 2

    try:
        engine = QueryEngine(repo_path, max_depth=a.max_depth, max_width=a.max_width)
    except FileNotFoundError as e:
        print(f"Error: {e}", file=sys.stderr)
        return 2

    cmd = a.command
    args = a.args

    if cmd == "lookup":
        if not args:
            print("Error: lookup requires node-id", file=sys.stderr)
            return 2
        result = engine.lookup(args[0])

    elif cmd == "section":
        if len(args) < 2:
            print("Error: section requires node-id and header", file=sys.stderr)
            return 2
        result = engine.section(args[0], args[1])

    elif cmd == "children":
        if not args:
            print("Error: children requires node-id", file=sys.stderr)
            return 2
        result = engine.children(args[0])

    elif cmd == "parent":
        if not args:
            print("Error: parent requires node-id", file=sys.stderr)
            return 2
        result = engine.parent(args[0])

    elif cmd == "trace":
        if not args:
            print("Error: trace requires node-id", file=sys.stderr)
            return 2
        result = engine.trace(args[0])

    elif cmd == "zoom-in":
        if not args:
            print("Error: zoom-in requires node-id", file=sys.stderr)
            return 2
        result = engine.zoom_in(args[0])

    elif cmd == "zoom-out":
        if not args:
            print("Error: zoom-out requires node-id", file=sys.stderr)
            return 2
        result = engine.zoom_out(args[0])

    elif cmd == "search":
        if not args:
            print("Error: search requires pattern", file=sys.stderr)
            return 2
        result = engine.search(args[0])

    if a.json:
        print(json.dumps(result, indent=2))
    else:
        if "error" in result:
            print(f"Error: {result['error']}", file=sys.stderr)
            if "node_id" in result:
                print(f"  node_id: {result['node_id']}", file=sys.stderr)
            return 1
        print(json.dumps(result, indent=2))

    # Determine exit code
    if "error" in result:
        return 1
    return 0


if __name__ == "__main__":
    sys.exit(main())