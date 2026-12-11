#!/usr/bin/env python3
"""R8.1 — Research-only CWAL integration with legacy migration safeguards.

Composes R1-R7 deliverables into bounded research integration:
- Structural validation (R2 validator)
- Maintenance planning (R3 planner)
- Semantic query (R4 query engine)
- Representation rendering (R5 renderer)
- Legacy migration detection and safeguards (R3 + explicit safeguards)

Research-only: no production adoption, no external repo mutation.
Python 3 stdlib + Git only. No external dependencies, no network, no model.

Usage:
    python3 integration.py <repo-path> <command> [args] [--json]

Commands:
    validate              — run structural validation (R2)
    plan                  — generate maintenance plan (R3)
    query <node-id>       — lookup node with freshness (R4)
    render <node-id>      — render node in specified format (R5)
    migrate-check         — check for legacy map and migration requirements
    pilot-baseline        — measure integration baseline cost

Exit codes:
    0 — operation successful
    1 — operation failed or validation errors
    2 — usage error
"""
import argparse
import json
import pathlib
import subprocess
import sys
import time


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
# Integration layer
# ---------------------------------------------------------------------------

class CWALIntegration:
    """Research-only CWAL integration composing R1-R7 deliverables."""

    def __init__(self, repo_path):
        self.repo_path = pathlib.Path(repo_path).resolve()
        self.icc_dir = self.repo_path / "ICC"

        # Import components from research modules
        sys.path.insert(0, str(pathlib.Path(__file__).resolve().parent))
        import validator
        import planner
        import query
        import renderer

        self.validator = validator
        self.planner = planner
        self.query = query
        self.renderer = renderer

        # Detect map type
        self.is_legacy, self.legacy_details = planner.detect_legacy_map(self.icc_dir)

    def validate(self):
        """Run structural validation (R2)."""
        if self.is_legacy:
            return {
                "status": "legacy_detected",
                "message": "Legacy map detected. Migration required before validation.",
                "migration_required": True,
            }

        valid, issues = self.validator.validate_manifest(self.icc_dir)
        return {
            "status": "valid" if valid else "invalid",
            "valid": valid,
            "issues": issues,
            "issue_count": len(issues),
        }

    def plan(self):
        """Generate maintenance plan (R3)."""
        return self.planner.plan_maintenance(self.repo_path)

    def query_node(self, node_id):
        """Lookup node with freshness check (R4)."""
        if self.is_legacy:
            return {
                "error": "legacy_map",
                "message": "Query unavailable for legacy maps. Migration required.",
            }

        try:
            engine = self.query.QueryEngine(self.repo_path)
            return engine.lookup(node_id)
        except FileNotFoundError as e:
            return {"error": "no_manifest", "message": str(e)}

    def render_node(self, node_id, fmt="markdown", budget=None):
        """Render node in specified format (R5)."""
        if self.is_legacy:
            return {
                "error": "legacy_map",
                "message": "Rendering unavailable for legacy maps. Migration required.",
            }

        try:
            rend = self.renderer.Renderer(self.repo_path)
            return rend.render(node_id, fmt, budget=budget)
        except FileNotFoundError as e:
            return {"error": "no_manifest", "message": str(e)}

    def migrate_check(self):
        """Check for legacy map and migration requirements."""
        if not self.is_legacy:
            return {
                "migration_required": False,
                "current_format": True,
                "message": "V2 manifest detected. No migration required.",
            }

        migration_plan = self.planner.generate_migration_plan(self.icc_dir)
        return {
            "migration_required": True,
            "current_format": False,
            "legacy_pattern": self.legacy_details.get("pattern"),
            "migration_steps": migration_plan.get("migration_steps", []),
            "requirements": migration_plan.get("requirements", []),
            "message": "Legacy map detected. Explicit migration required.",
        }

    def pilot_baseline(self):
        """Measure integration baseline cost for R8.2 validation."""
        timer_start = time.perf_counter()
        operations = 0

        # Phase 1: Map detection
        _ = self.is_legacy
        operations += 1

        # Phase 2: Validation (if V2)
        if not self.is_legacy:
            valid, issues = self.validator.validate_manifest(self.icc_dir)
            operations += len(issues) + 1  # validation + issue count

        # Phase 3: Planning
        plan = self.planner.plan_maintenance(self.repo_path)
        operations += len(plan.get("worklist", [])) + 1

        timer_end = time.perf_counter()
        duration_ms = round((timer_end - timer_start) * 1000, 3)

        return {
            "baseline_ms": duration_ms,
            "operations": operations,
            "legacy_detected": self.is_legacy,
            "validation_performed": not self.is_legacy,
            "planning_performed": True,
            "worklist_size": len(plan.get("worklist", [])),
        }

    def dispatch(self, max_operations=10, dry_run=False):
        """Execute maintenance dispatch with bounded operations.
        
        Integrates the corrected dispatch module into the integration interface.
        Returns dispatch results including convergence status and verification requirements.
        """
        if self.is_legacy:
            return {
                "error": "legacy_map",
                "message": "Dispatch unavailable for legacy maps. Migration required.",
                "operations_executed": 0,
                "converged": False,
            }

        # Import dispatch module
        import dispatch
        
        return dispatch.orchestrate_dispatch(
            self.repo_path,
            max_operations=max_operations,
            dry_run=dry_run
        )


# ---------------------------------------------------------------------------
# Legacy migration safeguards
# ---------------------------------------------------------------------------

MIGRATION_SAFEGUARDS = {
    "description": "Explicit safeguards for legacy ICC map migration",
    "safeguards": [
        {
            "id": "MS-1",
            "name": "No automatic semantic truth certification",
            "rule": "Migration must not certify semantic correctness from file existence alone",
            "enforcement": "All migrated nodes start with validity='unverified'",
        },
        {
            "id": "MS-2",
            "name": "Complete material dependency coverage",
            "rule": "Every concept must have explicit source dependencies before marking current",
            "enforcement": "Validator rejects nodes with missing sources",
        },
        {
            "id": "MS-3",
            "name": "Individual node verification",
            "rule": "Each node requires individual verification before validity='current'",
            "enforcement": "Batch migration cannot skip per-node checks",
        },
        {
            "id": "MS-4",
            "name": "Preserve original knowledge",
            "rule": "Migration must not lose or alter original context content",
            "enforcement": "Original files preserved; new manifest references existing content",
        },
        {
            "id": "MS-5",
            "name": "Explicit migration plan required",
            "rule": "Legacy maps require explicit migration plan before any changes",
            "enforcement": "Planner generates migration_steps for legacy detection",
        },
        {
            "id": "MS-6",
            "name": "No silent truncation or lossy transformation",
            "rule": "Migration must not silently truncate or lose information",
            "enforcement": "Renderer fails explicitly on budget exceeded; no implicit truncation",
        },
    ],
    "verification_requirements": [
        "Structural validation passes after migration",
        "All nodes have explicit sources",
        "No cycles in parent/child relationships",
        "Index parity maintained",
        "Freshness checks functional",
    ],
}


# ---------------------------------------------------------------------------
# Main
# ---------------------------------------------------------------------------

def main():
    parser = argparse.ArgumentParser(description="R8.1 research-only CWAL integration")
    parser.add_argument("repo_path", help="Path to repository root")
    parser.add_argument("command", choices=["validate", "plan", "query", "render",
                                            "migrate-check", "pilot-baseline", "dispatch"])
    parser.add_argument("args", nargs="*", help="Command arguments")
    parser.add_argument("--format", default="markdown", help="Render format (for render command)")
    parser.add_argument("--budget", type=int, help="Budget in chars (for render command)")
    parser.add_argument("--max-operations", type=int, default=10, help="Maximum operations for dispatch")
    parser.add_argument("--dry-run", action="store_true", help="Validate without making changes (for dispatch)")
    parser.add_argument("--json", action="store_true", help="Output as JSON")
    a = parser.parse_args()

    repo_path = pathlib.Path(a.repo_path).resolve()
    if not repo_path.is_dir():
        print(f"Error: {repo_path} is not a directory", file=sys.stderr)
        return 2

    try:
        integration = CWALIntegration(repo_path)
    except Exception as e:
        print(f"Error initializing integration: {e}", file=sys.stderr)
        return 2

    cmd = a.command
    args = a.args

    if cmd == "validate":
        result = integration.validate()

    elif cmd == "plan":
        result = integration.plan()

    elif cmd == "query":
        if not args:
            print("Error: query requires node-id", file=sys.stderr)
            return 2
        result = integration.query_node(args[0])

    elif cmd == "render":
        if not args:
            print("Error: render requires node-id", file=sys.stderr)
            return 2
        result = integration.render_node(args[0], fmt=a.format, budget=a.budget)

    elif cmd == "migrate-check":
        result = integration.migrate_check()

    elif cmd == "pilot-baseline":
        result = integration.pilot_baseline()
    elif cmd == "dispatch":
        result = integration.dispatch(
            max_operations=a.max_operations,
            dry_run=a.dry_run
        )


    if a.json or True:  # Always JSON for consistency
        print(json.dumps(result, indent=2))

    # Determine exit code
    if isinstance(result, dict):
        if result.get("error") or result.get("status") == "invalid":
            return 1
    return 0


if __name__ == "__main__":
    sys.exit(main())