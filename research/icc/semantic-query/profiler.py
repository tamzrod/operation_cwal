#!/usr/bin/env python3
"""R6 — Internal cost profiling harness.

Measures CPU query/validation/render overhead with cold/warm repetitions,
context-size sweep, raw evidence and distributions. Inference/token/cache/
RAM/VRAM all UNAVAILABLE in this context. Python 3 stdlib + Git only.
No LLM, embeddings or GPU required.

Usage:
    python3 profiler.py <repo-path> [--repetitions N] [--sweep] [--json]

Exit codes:
    0 — profiling complete
    1 — error during profiling
    2 — usage error
"""
import argparse
import json
import pathlib
import statistics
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
# Measurement primitives
# ---------------------------------------------------------------------------

class OperationTimer:
    """Records wall time and metadata for a single operation."""

    def __init__(self, name, operation_type):
        self.name = name
        self.operation_type = operation_type
        self.start = None
        self.end = None
        self.success = False
        self.error = None

    def start_op(self):
        self.start = time.perf_counter()

    def end_op(self, success=True, error=None):
        self.end = time.perf_counter()
        self.success = success
        self.error = error

    @property
    def duration_ms(self):
        if self.start is None or self.end is None:
            return None
        return round((self.end - self.start) * 1000, 3)

    def to_dict(self):
        return {
            "name": self.name,
            "operation_type": self.operation_type,
            "duration_ms": self.duration_ms,
            "success": self.success,
            "error": self.error,
        }


class ProfilingRun:
    """Collects multiple measurements of the same operation."""

    def __init__(self, name, operation_type):
        self.name = name
        self.operation_type = operation_type
        self.measurements = []

    def add_measurement(self, timer):
        self.measurements.append(timer.to_dict())

    @property
    def durations(self):
        return [m["duration_ms"] for m in self.measurements if m["duration_ms"] is not None]

    def stats(self):
        durations = self.durations
        if not durations:
            return {"count": 0}

        return {
            "count": len(durations),
            "min_ms": min(durations),
            "max_ms": max(durations),
            "mean_ms": round(statistics.mean(durations), 3),
            "stdev_ms": round(statistics.stdev(durations), 3) if len(durations) > 1 else 0.0,
            "median_ms": round(statistics.median(durations), 3),
        }

    def to_dict(self):
        return {
            "name": self.name,
            "operation_type": self.operation_type,
            "stats": self.stats(),
            "measurements": self.measurements,
        }


# ---------------------------------------------------------------------------
# Fixture builders for scaling sweep
# ---------------------------------------------------------------------------

def build_fixture_at_scale(p, num_nodes=3):
    """Build a fixture with specified number of nodes for scaling tests."""
    p.mkdir(parents=True, exist_ok=True)
    git(p, "init", "-q")

    # Create source files
    (p / "src").mkdir(exist_ok=True)
    for i in range(num_nodes):
        (p / "src" / f"node{i}.cfg").write_text(f"value={i}\n")

    git(p, "-c", "user.name=Test", "-c", "user.email=test@example.invalid",
        "-c", "commit.gpgsign=false", "-c", "core.hooksPath=/dev/null", "add", "-A")
    git(p, "-c", "user.name=Test", "-c", "user.email=test@example.invalid",
        "-c", "commit.gpgsign=false", "-c", "core.hooksPath=/dev/null", "commit", "-qm", "baseline")

    base = git(p, "rev-parse", "HEAD")

    # Create ICC structure
    icc_dir = p / "ICC"
    (icc_dir / "context").mkdir(parents=True, exist_ok=True)

    nodes = []
    # Root node
    root_children = [f"node{i}" for i in range(num_nodes - 1)]
    root_file = "ICC/context/root.md"
    (icc_dir / "context" / "root.md").write_text("# root\n\nRoot node.\n")
    nodes.append({
        "id": "root", "file": root_file, "parent": None, "children": root_children,
        "connectors": [], "sources": [],
        "state": {"baseline": base, "overlay": "clean", "validity": "current"}
    })

    # Leaf nodes
    for i in range(num_nodes - 1):
        nid = f"node{i}"
        file = f"ICC/context/{nid}.md"
        (icc_dir / "context" / f"{nid}.md").write_text(f"# {nid}\n\nValue is {i}.\n")
        nodes.append({
            "id": nid, "file": file, "parent": "root", "children": [],
            "connectors": [], "sources": [f"src/{nid}.cfg"],
            "state": {"baseline": base, "overlay": "clean", "validity": "current"}
        })

    (icc_dir / "manifest.json").write_text(json.dumps({"nodes": nodes}, indent=2))

    index_lines = ["# Test ICC", "- root: context/root.md"]
    for i in range(num_nodes - 1):
        index_lines.append(f"  - node{i}: context/node{i}.md")
    (icc_dir / "INDEX.md").write_text("\n".join(index_lines) + "\n")

    git(p, "-c", "user.name=Test", "-c", "user.email=test@example.invalid",
        "-c", "commit.gpgsign=false", "-c", "core.hooksPath=/dev/null", "add", "-A")
    git(p, "-c", "user.name=Test", "-c", "user.email=test@example.invalid",
        "-c", "commit.gpgsign=false", "-c", "core.hooksPath=/dev/null", "commit", "-qm", "ICC map")

    return p


# ---------------------------------------------------------------------------
# Profiling operations
# ---------------------------------------------------------------------------

def profile_validation(repo_path, repetitions=3):
    """Profile structural validation operation."""
    run = ProfilingRun("validation", "validator")

    sys.path.insert(0, str(pathlib.Path(__file__).resolve().parent))
    from validator import validate_manifest

    icc_dir = repo_path / "ICC"

    for i in range(repetitions):
        timer = OperationTimer(f"validation_rep{i}", "validator")
        timer.start_op()
        try:
            valid, issues = validate_manifest(icc_dir)
            timer.end_op(success=valid or len(issues) == 0)
        except Exception as e:
            timer.end_op(success=False, error=str(e))
        run.add_measurement(timer)

    return run


def profile_query(repo_path, repetitions=3):
    """Profile query engine lookup operation."""
    run = ProfilingRun("query_lookup", "query_engine")

    sys.path.insert(0, str(pathlib.Path(__file__).resolve().parent))
    from query import QueryEngine

    engine = QueryEngine(repo_path)

    # Find a leaf node to lookup
    leaf_id = None
    for nid, node in engine.nodes.items():
        if not node.get("children"):
            leaf_id = nid
            break

    if not leaf_id:
        leaf_id = list(engine.nodes.keys())[0]

    for i in range(repetitions):
        timer = OperationTimer(f"query_rep{i}", "query_engine")
        timer.start_op()
        try:
            result = engine.lookup(leaf_id)
            success = "error" not in result
            timer.end_op(success=success)
        except Exception as e:
            timer.end_op(success=False, error=str(e))
        run.add_measurement(timer)

    return run


def profile_rendering(repo_path, repetitions=3):
    """Profile renderer operation."""
    run = ProfilingRun("render_markdown", "renderer")

    sys.path.insert(0, str(pathlib.Path(__file__).resolve().parent))
    from renderer import Renderer

    renderer = Renderer(repo_path)

    # Find a node with content
    node_id = None
    for nid, node in renderer.nodes.items():
        ctx_path = repo_path / node.get("file", "")
        if ctx_path.exists():
            node_id = nid
            break

    if not node_id:
        node_id = list(renderer.nodes.keys())[0]

    for i in range(repetitions):
        timer = OperationTimer(f"render_rep{i}", "renderer")
        timer.start_op()
        try:
            result = renderer.render(node_id, "markdown")
            success = "error" not in result
            timer.end_op(success=success)
        except Exception as e:
            timer.end_op(success=False, error=str(e))
        run.add_measurement(timer)

    return run


def profile_planning(repo_path, repetitions=3):
    """Profile maintenance planner operation."""
    run = ProfilingRun("maintenance_plan", "planner")

    sys.path.insert(0, str(pathlib.Path(__file__).resolve().parent))
    from planner import plan_maintenance

    for i in range(repetitions):
        timer = OperationTimer(f"plan_rep{i}", "planner")
        timer.start_op()
        try:
            plan = plan_maintenance(repo_path)
            success = "summary" in plan
            timer.end_op(success=success)
        except Exception as e:
            timer.end_op(success=False, error=str(e))
        run.add_measurement(timer)

    return run


# ---------------------------------------------------------------------------
# Scaling sweep
# ---------------------------------------------------------------------------

def run_scaling_sweep(base_dir, repetitions=3):
    """Run profiling at different fixture scales."""
    scales = [3, 5, 10, 20]  # number of nodes
    results = []

    for scale in scales:
        repo = build_fixture_at_scale(base_dir / f"scale_{scale}", num_nodes=scale)

        scale_result = {
            "scale": scale,
            "num_nodes": scale,
            "operations": {},
        }

        # Profile each operation
        for op_name, op_func in [
            ("validation", profile_validation),
            ("query", profile_query),
            ("rendering", profile_rendering),
            ("planning", profile_planning),
        ]:
            run = op_func(repo, repetitions=repetitions)
            scale_result["operations"][op_name] = run.stats()

        results.append(scale_result)

    return results


# ---------------------------------------------------------------------------
# Main profiler
# ---------------------------------------------------------------------------

def run_profiling(repo_path, repetitions=3, do_sweep=False):
    """Run full profiling suite."""
    repo_path = pathlib.Path(repo_path).resolve()

    results = {
        "repo_path": str(repo_path),
        "timestamp": time.strftime("%Y-%m-%dT%H:%M:%SZ", time.gmtime()),
        "repetitions": repetitions,
        "operations": {},
        "unavailable_metrics": {
            "inference_calls": "UNAVAILABLE",
            "input_tokens": "UNAVAILABLE",
            "output_tokens": "UNAVAILABLE",
            "cache_hits": "UNAVAILABLE",
            "ram_usage": "UNAVAILABLE",
            "vram_usage": "UNAVAILABLE",
            "gpu_utilization": "UNAVAILABLE",
            "energy_wh": "UNAVAILABLE",
        },
    }

    # Profile each operation
    for op_name, op_func in [
        ("validation", profile_validation),
        ("query_lookup", profile_query),
        ("rendering", profile_rendering),
        ("maintenance_planning", profile_planning),
    ]:
        print(f"Profiling {op_name}...", file=sys.stderr)
        run = op_func(repo_path, repetitions=repetitions)
        results["operations"][op_name] = run.to_dict()

    # Scaling sweep if requested
    if do_sweep:
        print("Running scaling sweep...", file=sys.stderr)
        sweep_dir = repo_path.parent / ".profiler-sweep"
        results["scaling_sweep"] = run_scaling_sweep(sweep_dir, repetitions=repetitions)

    return results


def main():
    parser = argparse.ArgumentParser(description="ICC internal cost profiler")
    parser.add_argument("repo_path", help="Path to repository root")
    parser.add_argument("--repetitions", type=int, default=3, help="Number of repetitions per operation")
    parser.add_argument("--sweep", action="store_true", help="Run context-size scaling sweep")
    parser.add_argument("--json", action="store_true", help="Output as JSON")
    a = parser.parse_args()

    repo_path = pathlib.Path(a.repo_path).resolve()
    if not repo_path.is_dir():
        print(f"Error: {repo_path} is not a directory", file=sys.stderr)
        return 2

    results = run_profiling(repo_path, repetitions=a.repetitions, do_sweep=a.sweep)

    if a.json:
        print(json.dumps(results, indent=2))
    else:
        print(f"Profiling complete: {len(results['operations'])} operations profiled", file=sys.stderr)
        for op_name, op_data in results["operations"].items():
            stats = op_data.get("stats", {})
            if stats.get("count", 0) > 0:
                print(f"  {op_name}: mean={stats['mean_ms']}ms, stdev={stats['stdev_ms']}ms, "
                      f"min={stats['min_ms']}ms, max={stats['max_ms']}ms", file=sys.stderr)
        print(f"\nUnavailable metrics: {len(results['unavailable_metrics'])} (all marked UNAVAILABLE)", file=sys.stderr)

    return 0


if __name__ == "__main__":
    sys.exit(main())