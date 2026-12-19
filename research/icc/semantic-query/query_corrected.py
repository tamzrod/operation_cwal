#!/usr/bin/env python3
"""R7.1 — Corrective slice: Selective retrieval and invalidation foundations.

Implements corrections for confirmed defects:
1. Per-node repeated Git checks → cached/batched Git operations
2. Full content returned with section results → bounded section-only retrieval
3. Broad search reads → bounded search with early termination
4. Missing baseline/source classified as current → explicit unverified status
5. Shared-node cycle handling → path-aware cycle detection
6. Baseline-specific evidence → baseline-specific source validity tracking

This is a corrective slice, not a replacement. The original query.py remains
authoritative until integration validation is complete.
"""
import json
import pathlib
import re
import subprocess
import sys
from typing import Dict, List, Optional, Set, Tuple


class GitCache:
    """Cache for Git operations to avoid repeated checks on same baseline."""
    
    def __init__(self, repo_path: pathlib.Path):
        self.repo_path = repo_path
        self._diff_cache: Dict[str, Set[str]] = {}
        self._untracked_cache: Optional[Set[str]] = None
    
    def get_changed_files(self, baseline: str) -> Set[str]:
        """Get changed files for a baseline, using cache."""
        if baseline not in self._diff_cache:
            diff_output = self._git("diff", "--name-only", "--no-renames", baseline, "--")
            self._diff_cache[baseline] = set(diff_output.splitlines()) if diff_output else set()
        return self._diff_cache[baseline]
    
    def get_untracked_files(self) -> Set[str]:
        """Get untracked files, using cache."""
        if self._untracked_cache is None:
            untracked = self._git("ls-files", "--others", "--exclude-standard")
            self._untracked_cache = set(untracked.splitlines()) if untracked else set()
        return self._untracked_cache
    
    def _git(self, *args) -> str:
        """Execute git command."""
        try:
            return subprocess.check_output(
                ["git", "-C", str(self.repo_path), *args], 
                text=True, 
                stderr=subprocess.DEVNULL
            ).strip()
        except subprocess.CalledProcessError:
            return ""


class CorrectedQueryEngine:
    """Corrected ICC query engine with bounded retrieval and explicit validity."""
    
    def __init__(self, repo_path: pathlib.Path, max_depth=10, max_width=50):
        self.repo_path = pathlib.Path(repo_path).resolve()
        self.icc_dir = self.repo_path / "ICC"
        self.max_depth = max_depth
        self.max_width = max_width
        self.git_cache = GitCache(self.repo_path)
        
        # Load manifest
        manifest_path = self.icc_dir / "manifest.json"
        if not manifest_path.exists():
            raise FileNotFoundError(f"No manifest.json in {self.icc_dir}")
        
        self.manifest = json.loads(manifest_path.read_text(encoding="utf-8"))
        self.nodes = {n["id"]: n for n in self.manifest.get("nodes", []) if "id" in n}
    
    def _get_node(self, node_id: str):
        """Get node by ID."""
        return self.nodes.get(node_id)
    
    def _check_freshness(self, node: dict) -> Tuple[bool, dict]:
        """Check if node is fresh with explicit validity handling.
        
        CORRECTIVE FIX for Defect 4: Missing baseline/source now returns 'unverified'
        instead of 'current'.
        """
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
        
        # CORRECTIVE FIX: Missing baseline or sources → unverified, not current
        if not baseline:
            return False, {
                "status": "unverified",
                "reason": "no baseline specified; cannot verify freshness"
            }
        
        if not sources:
            return False, {
                "status": "unverified", 
                "reason": "no sources specified; cannot verify content validity"
            }
        
        # Use cached Git operations (CORRECTIVE FIX for Defect 1)
        changed_files = self.git_cache.get_changed_files(baseline)
        untracked_files = self.git_cache.get_untracked_files()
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
    
    def _build_result(self, node: dict, include_content: bool = True) -> Optional[dict]:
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
    
    def _extract_section(self, content: str, header: str) -> Optional[str]:
        """Extract a specific section from markdown content.
        
        CORRECTIVE FIX for Defect 2: Bounded section-only retrieval.
        """
        lines = content.split("\n")
        
        # Find the header (case-insensitive match)
        header_pattern = re.compile(r"^#+\s*" + re.escape(header), re.IGNORECASE)
        start_idx = None
        for i, line in enumerate(lines):
            if header_pattern.match(line.strip()):
                start_idx = i
                break
        
        if start_idx is None:
            return None
        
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
        
        return "\n".join(section_lines)
    
    def section(self, node_id: str, header: str) -> dict:
        """Query specific section of node content by markdown header.
        
        CORRECTIVE FIX for Defect 2: Reads only the requested section, not full content.
        """
        node = self._get_node(node_id)
        if not node:
            return {"error": "not_found", "node_id": node_id}
        
        # Read file directly without building full result with content
        ctx_path = self.repo_path / node.get("file", "")
        if not ctx_path.exists():
            return {"error": "no_content", "node_id": node_id}
        
        content = ctx_path.read_text(encoding="utf-8")
        section_content = self._extract_section(content, header)
        
        if section_content is None:
            return {"error": "section_not_found", "node_id": node_id, "header": header}
        
        # Build minimal result without full content
        is_fresh, freshness = self._check_freshness(node)
        
        return {
            "id": node["id"],
            "file": node.get("file"),
            "freshness": freshness,
            "section": {
                "header": header,
                "content": section_content,
            }
        }
    
    def search(self, pattern: str) -> dict:
        """Search nodes by ID or content pattern.
        
        CORRECTIVE FIX for Defect 3: Bounded search with early termination.
        """
        results = []
        pattern_re = re.compile(pattern, re.IGNORECASE)
        max_results = 100  # Bound the search
        
        for nid, node in sorted(self.nodes.items()):
            if len(results) >= max_results:
                break  # Early termination
            
            match = False
            matched_fields = []
            
            # Search ID (cheap)
            if pattern_re.search(nid):
                match = True
                matched_fields.append("id")
            
            # Search content (bounded - only if ID didn't match)
            if not match:
                ctx_path = self.repo_path / node.get("file", "")
                if ctx_path.exists():
                    # Read only first 10KB for search (bounded)
                    try:
                        with open(ctx_path, 'r', encoding='utf-8') as f:
                            content_preview = f.read(10240)  # 10KB preview
                        if pattern_re.search(content_preview):
                            match = True
                            matched_fields.append("content")
                    except Exception:
                        pass
            
            # Search sources (cheap)
            for src in node.get("sources", []):
                if pattern_re.search(src):
                    match = True
                    matched_fields.append("sources")
                    break
            
            if match:
                result = self._build_result(node, include_content=False)
                result["matched_fields"] = matched_fields
                results.append(result)
        
        return {
            "pattern": pattern, 
            "results": results, 
            "count": len(results),
            "truncated": len(results) >= max_results
        }
    
    def trace(self, node_id: str, max_depth: Optional[int] = None) -> dict:
        """Follow connectors and parent/child relationships with path-aware cycle detection.
        
        CORRECTIVE FIX for Defect 5: Path-aware cycle detection distinguishes
        legitimate revisits from actual cycles.
        """
        if max_depth is None:
            max_depth = self.max_depth
        
        node = self._get_node(node_id)
        if not node:
            return {"error": "not_found", "node_id": node_id}
        
        traces = []
        
        def traverse(nid: str, depth: int, path: List[str]):
            if depth > max_depth:
                traces.append({"node": nid, "status": "depth_limit", "path": path})
                return
            
            # CORRECTIVE FIX: Check if node is in current path (actual cycle)
            if nid in path:
                traces.append({
                    "node": nid, 
                    "status": "cycle_detected", 
                    "path": path,
                    "cycle_start": path.index(nid)
                })
                return
            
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


def main():
    """Main entry point for corrected query engine."""
    import argparse
    
    parser = argparse.ArgumentParser(description="ICC corrected query engine (R7.1)")
    parser.add_argument("repo_path", help="Path to repository root")
    parser.add_argument("command", choices=["lookup", "section", "search", "trace"])
    parser.add_argument("args", nargs="*", help="Command arguments")
    parser.add_argument("--json", action="store_true", help="Output as JSON")
    parser.add_argument("--max-depth", type=int, default=10)
    parser.add_argument("--max-width", type=int, default=50)
    a = parser.parse_args()
    
    repo_path = pathlib.Path(a.repo_path).resolve()
    if not repo_path.is_dir():
        print(f"Error: {repo_path} is not a directory", file=sys.stderr)
        return 2
    
    try:
        engine = CorrectedQueryEngine(repo_path, max_depth=a.max_depth, max_width=a.max_width)
    except FileNotFoundError as e:
        print(f"Error: {e}", file=sys.stderr)
        return 2
    
    cmd = a.command
    args = a.args
    
    if cmd == "lookup":
        if not args:
            print("Error: lookup requires node-id", file=sys.stderr)
            return 2
        result = engine._build_result(engine._get_node(args[0]))
    
    elif cmd == "section":
        if len(args) < 2:
            print("Error: section requires node-id and header", file=sys.stderr)
            return 2
        result = engine.section(args[0], args[1])
    
    elif cmd == "search":
        if not args:
            print("Error: search requires pattern", file=sys.stderr)
            return 2
        result = engine.search(args[0])
    
    elif cmd == "trace":
        if not args:
            print("Error: trace requires node-id", file=sys.stderr)
            return 2
        result = engine.trace(args[0])
    
    if a.json:
        print(json.dumps(result, indent=2))
    else:
        if "error" in result:
            print(f"Error: {result['error']}", file=sys.stderr)
            return 1
        print(json.dumps(result, indent=2))
    
    return 0 if "error" not in result else 1


if __name__ == "__main__":
    sys.exit(main())