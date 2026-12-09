#!/usr/bin/env python3
"""R5 — On-demand representation renderer.

Renders ICC knowledge in multiple formats while preserving constraints,
uncertainty, source references and exact code. No persistent compiled duplicate.
Explicit failure on budget exceeded. Python 3 stdlib + Git only.
No LLM required; deterministic transformation only.

Usage:
    python3 renderer.py <repo-path> <node-id> --format <fmt> [--budget <chars>] [--json]

Formats:
    english         — natural English prose
    structured      — structured English with labeled fields
    markdown        — Markdown with headers and lists
    json            — JSON representation
    relationships   — relationship notation (arrows, connectors)
    mixed           — combined format with all sections

Exit codes:
    0 — render successful
    1 — node not found or budget exceeded
    2 — usage error
"""
import argparse
import json
import pathlib
import sys


# ---------------------------------------------------------------------------
# Helpers
# ---------------------------------------------------------------------------

def load_json(p):
    return json.loads(p.read_text(encoding="utf-8"))


# ---------------------------------------------------------------------------
# Renderer
# ---------------------------------------------------------------------------

class Renderer:
    """On-demand ICC knowledge renderer."""

    def __init__(self, repo_path):
        self.repo_path = pathlib.Path(repo_path).resolve()
        self.icc_dir = self.repo_path / "ICC"

        manifest_path = self.icc_dir / "manifest.json"
        if not manifest_path.exists():
            raise FileNotFoundError(f"No manifest.json in {self.icc_dir}")

        self.manifest = load_json(manifest_path)
        self.nodes = {n["id"]: n for n in self.manifest.get("nodes", []) if "id" in n}

    def _get_node(self, node_id):
        return self.nodes.get(node_id)

    def _read_content(self, node):
        """Read node content from context file."""
        ctx_path = self.repo_path / node.get("file", "")
        if ctx_path.exists():
            return ctx_path.read_text(encoding="utf-8")
        return None

    def _extract_constraints(self, content):
        """Extract constraint markers from content (lines with MUST, MUST NOT, REQUIRED, etc.)."""
        constraints = []
        if not content:
            return constraints

        for line in content.split("\n"):
            stripped = line.strip()
            upper = stripped.upper()
            if any(kw in upper for kw in ["MUST", "REQUIRED", "SHALL", "MUST NOT", "SHOULD NOT", "NEVER", "ALWAYS"]):
                constraints.append(stripped)

        return constraints

    def _extract_uncertainty(self, content):
        """Extract uncertainty markers (TODO, TBD, UNVERIFIED, UNKNOWN, etc.)."""
        uncertainties = []
        if not content:
            return uncertainties

        for line in content.split("\n"):
            stripped = line.strip()
            upper = stripped.upper()
            if any(kw in upper for kw in ["TODO", "TBD", "UNVERIFIED", "UNKNOWN", "UNRESOLVED", "PENDING", "NOT SURE"]):
                uncertainties.append(stripped)

        return uncertainties

    def _check_budget(self, output, budget):
        """Check if output exceeds budget. Returns (ok, actual_size)."""
        size = len(output)
        if budget and size > budget:
            return False, size
        return True, size

    # --- Format renderers ---

    def render_english(self, node_id):
        """Render as natural English prose."""
        node = self._get_node(node_id)
        if not node:
            return {"error": "not_found", "node_id": node_id}

        content = self._read_content(node)
        if not content:
            return {"error": "no_content", "node_id": node_id}

        # Convert markdown to prose (simple transformation)
        lines = content.split("\n")
        prose_lines = []
        for line in lines:
            stripped = line.strip()
            if stripped.startswith("#"):
                # Header: convert to sentence case
                header_text = stripped.lstrip("#").strip()
                prose_lines.append(header_text + ".")
            elif stripped.startswith("- "):
                # List item: convert to prose
                prose_lines.append(stripped[2:] + ".")
            elif stripped:
                prose_lines.append(stripped)

        result = {
            "format": "english",
            "node_id": node_id,
            "content": " ".join(prose_lines),
            "sources": node.get("sources", []),
            "constraints": self._extract_constraints(content),
            "uncertainties": self._extract_uncertainty(content),
        }

        return result

    def render_structured(self, node_id):
        """Render as structured English with labeled fields."""
        node = self._get_node(node_id)
        if not node:
            return {"error": "not_found", "node_id": node_id}

        content = self._read_content(node)
        if not content:
            return {"error": "no_content", "node_id": node_id}

        result = {
            "format": "structured",
            "node_id": node_id,
            "fields": {
                "id": node["id"],
                "file": node.get("file"),
                "parent": node.get("parent"),
                "children": node.get("children", []),
                "sources": node.get("sources", []),
                "state": node.get("state", {}),
            },
            "content": content,
            "constraints": self._extract_constraints(content),
            "uncertainties": self._extract_uncertainty(content),
        }

        return result

    def render_markdown(self, node_id):
        """Render as Markdown (preserve original structure)."""
        node = self._get_node(node_id)
        if not node:
            return {"error": "not_found", "node_id": node_id}

        content = self._read_content(node)
        if not content:
            return {"error": "no_content", "node_id": node_id}

        # Build enhanced markdown with metadata section
        parts = [content]

        # Add metadata section
        parts.append("\n---\n")
        parts.append("## Metadata\n\n")
        parts.append(f"- **Node ID:** {node['id']}\n")
        parts.append(f"- **File:** {node.get('file')}\n")
        parts.append(f"- **Parent:** {node.get('parent') or 'none'}\n")
        parts.append(f"- **Children:** {', '.join(node.get('children', [])) or 'none'}\n")
        parts.append(f"- **Sources:** {', '.join(node.get('sources', [])) or 'none'}\n")

        state = node.get("state", {})
        parts.append(f"- **Baseline:** {state.get('baseline', 'unknown')}\n")
        parts.append(f"- **Overlay:** {state.get('overlay', 'unknown')}\n")
        parts.append(f"- **Validity:** {state.get('validity', 'unknown')}\n")

        # Add constraints section if any
        constraints = self._extract_constraints(content)
        if constraints:
            parts.append("\n## Constraints\n\n")
            for c in constraints:
                parts.append(f"- {c}\n")

        # Add uncertainties section if any
        uncertainties = self._extract_uncertainty(content)
        if uncertainties:
            parts.append("\n## Uncertainties\n\n")
            for u in uncertainties:
                parts.append(f"- {u}\n")

        result = {
            "format": "markdown",
            "node_id": node_id,
            "content": "".join(parts),
            "sources": node.get("sources", []),
        }

        return result

    def render_json(self, node_id):
        """Render as JSON representation."""
        node = self._get_node(node_id)
        if not node:
            return {"error": "not_found", "node_id": node_id}

        content = self._read_content(node)

        result = {
            "format": "json",
            "node_id": node_id,
            "data": {
                "id": node["id"],
                "file": node.get("file"),
                "parent": node.get("parent"),
                "children": node.get("children", []),
                "connectors": node.get("connectors", []),
                "sources": node.get("sources", []),
                "state": node.get("state", {}),
                "content": content,
            },
        }

        return result

    def render_relationships(self, node_id):
        """Render as relationship notation."""
        node = self._get_node(node_id)
        if not node:
            return {"error": "not_found", "node_id": node_id}

        relations = []

        # Parent relationship
        parent = node.get("parent")
        if parent:
            relations.append(f"{node_id} --[child_of]--> {parent}")

        # Children relationships
        for child in node.get("children", []):
            relations.append(f"{node_id} --[has_child]--> {child}")

        # Connector relationships
        for conn in node.get("connectors", []):
            target = conn.get("target")
            relation = conn.get("relation", "related_to")
            if target:
                relations.append(f"{node_id} --[{relation}]--> {target}")

        # Source relationships
        for src in node.get("sources", []):
            relations.append(f"{node_id} --[depends_on]--> {src}")

        result = {
            "format": "relationships",
            "node_id": node_id,
            "relations": relations,
            "count": len(relations),
        }

        return result

    def render_mixed(self, node_id):
        """Render as mixed format with all sections."""
        # Get all formats and combine
        english = self.render_english(node_id)
        structured = self.render_structured(node_id)
        markdown = self.render_markdown(node_id)
        json_repr = self.render_json(node_id)
        relationships = self.render_relationships(node_id)

        # Check for errors in any sub-render
        for r in [english, structured, markdown, json_repr, relationships]:
            if "error" in r:
                return r

        result = {
            "format": "mixed",
            "node_id": node_id,
            "sections": {
                "english": english.get("content"),
                "structured_fields": structured.get("fields"),
                "markdown": markdown.get("content"),
                "json_data": json_repr.get("data"),
                "relationships": relationships.get("relations"),
            },
        }

        return result

    # --- Main render dispatch ---

    def render(self, node_id, fmt, budget=None):
        """Render node in specified format."""
        renderers = {
            "english": self.render_english,
            "structured": self.render_structured,
            "markdown": self.render_markdown,
            "json": self.render_json,
            "relationships": self.render_relationships,
            "mixed": self.render_mixed,
        }

        renderer = renderers.get(fmt)
        if not renderer:
            return {"error": "invalid_format", "format": fmt, "valid_formats": list(renderers.keys())}

        result = renderer(node_id)

        if "error" in result:
            return result

        # Check budget
        output_str = json.dumps(result)
        ok, actual_size = self._check_budget(output_str, budget)

        if not ok:
            return {
                "error": "budget_exceeded",
                "node_id": node_id,
                "format": fmt,
                "budget": budget,
                "actual_size": actual_size,
                "message": f"Rendered output ({actual_size} chars) exceeds budget ({budget} chars). "
                           f"No silent truncation; explicit failure required.",
            }

        result["render_size"] = actual_size
        return result


# ---------------------------------------------------------------------------
# Main
# ---------------------------------------------------------------------------

def main():
    parser = argparse.ArgumentParser(description="ICC on-demand representation renderer")
    parser.add_argument("repo_path", help="Path to repository root")
    parser.add_argument("node_id", help="Node ID to render")
    parser.add_argument("--format", required=True,
                        choices=["english", "structured", "markdown", "json", "relationships", "mixed"],
                        help="Output format")
    parser.add_argument("--budget", type=int, help="Maximum output size in characters")
    parser.add_argument("--json", action="store_true", help="Output as JSON")
    a = parser.parse_args()

    repo_path = pathlib.Path(a.repo_path).resolve()
    if not repo_path.is_dir():
        print(f"Error: {repo_path} is not a directory", file=sys.stderr)
        return 2

    try:
        renderer = Renderer(repo_path)
    except FileNotFoundError as e:
        print(f"Error: {e}", file=sys.stderr)
        return 2

    result = renderer.render(a.node_id, a.format, budget=a.budget)

    if a.json or True:  # Always JSON for consistency
        print(json.dumps(result, indent=2))

    if "error" in result:
        return 1
    return 0


if __name__ == "__main__":
    sys.exit(main())