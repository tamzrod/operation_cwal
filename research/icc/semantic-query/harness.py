#!/usr/bin/env python3
"""R1.3 bounded baseline measurement harness.

Measures mechanical ICC operations separately: source inspection, composition,
verification. Inference telemetry is UNAVAILABLE (no LLM in this context).
Python 3 stdlib + Git only. No external dependencies, no network, no model.

Usage:
    python3 harness.py measure <run_id> [--fixture F1..F8]
    python3 harness.py report <run_id>
"""
import argparse
import datetime
import json
import pathlib
import subprocess
import sys
import time

ROOT = pathlib.Path(__file__).resolve().parent / ".local"


def now():
    return datetime.datetime.now(datetime.timezone.utc).isoformat()


def git(p, *args):
    return subprocess.check_output(
        ["git", "-C", str(p), *args], text=True
    ).strip()


def load(p):
    return json.loads(p.read_text(encoding="utf-8"))


def dump(p, value):
    p.parent.mkdir(parents=True, exist_ok=True)
    p.write_text(json.dumps(value, indent=2) + "\n", encoding="utf-8")


# ---------------------------------------------------------------------------
# Measurement primitives
# ---------------------------------------------------------------------------

class PhaseTimer:
    """Records wall time and operation count for a measurement phase."""

    def __init__(self, name):
        self.name = name
        self.start = None
        self.end = None
        self.operations = 0
        self.bytes_read = 0
        self.bytes_written = 0

    def start_phase(self):
        self.start = time.perf_counter()

    def end_phase(self):
        self.end = time.perf_counter()

    @property
    def duration_ms(self):
        if self.start is None or self.end is None:
            return None
        return round((self.end - self.start) * 1000, 3)

    def record_op(self, bytes_read=0, bytes_written=0):
        self.operations += 1
        self.bytes_read += bytes_read
        self.bytes_written += bytes_written

    def to_dict(self):
        return {
            "phase": self.name,
            "duration_ms": self.duration_ms,
            "operations": self.operations,
            "bytes_read": self.bytes_read,
            "bytes_written": self.bytes_written,
        }


# ---------------------------------------------------------------------------
# Measurement phases
# ---------------------------------------------------------------------------

def measure_source_inspection(p):
    """Measure cost of inspecting source files and git state.

    Operations: git diff, git ls-files, file existence checks, file reads.
    """
    timer = PhaseTimer("source_inspection")
    timer.start_phase()

    manifest = load(p / "ICC" / "manifest.json")
    timer.record_op(bytes_read=len(json.dumps(manifest)))

    for node in manifest["nodes"]:
        # Check source file existence and read content
        for src in node.get("sources", []):
            src_path = p / src
            if src_path.exists():
                content = src_path.read_text(encoding="utf-8")
                timer.record_op(bytes_read=len(content))
            else:
                timer.record_op()  # existence check only

        # Git diff against baseline
        base = node["state"]["baseline"]
        diff_output = git(p, "diff", "--name-only", "--no-renames", base, "--")
        timer.record_op(bytes_read=len(diff_output))

        # Untracked files
        untracked = git(p, "ls-files", "--others", "--exclude-standard")
        timer.record_op(bytes_read=len(untracked))

    timer.end_phase()
    return timer


def measure_composition(p):
    """Measure cost of composing context from ICC nodes.

    Operations: manifest parsing, node selection, context file reads,
    string assembly.
    """
    timer = PhaseTimer("composition")
    timer.start_phase()

    manifest = load(p / "ICC" / "manifest.json")
    timer.record_op(bytes_read=len(json.dumps(manifest)))

    composed_parts = []
    for node in manifest["nodes"]:
        # Read context file
        ctx_path = p / node["file"]
        if ctx_path.exists():
            content = ctx_path.read_text(encoding="utf-8")
            timer.record_op(bytes_read=len(content))
            composed_parts.append(f"# {node['id']}\n{content}")

        # Include source references (not full content, just paths)
        for src in node.get("sources", []):
            composed_parts.append(f"source: {src}")
            timer.record_op()

    composed = "\n\n".join(composed_parts)
    timer.record_op(bytes_written=len(composed))

    timer.end_phase()
    return timer


def measure_verification(p):
    """Measure cost of structural validation and freshness checks.

    Operations: manifest parsing, ID collection, file existence checks,
    parent/child validation, cycle detection, index parity, freshness diff.
    """
    timer = PhaseTimer("verification")
    timer.start_phase()

    manifest_path = p / "ICC" / "manifest.json"
    if not manifest_path.exists():
        # Legacy or invalid fixture — measure the detection cost only
        timer.record_op()  # existence check
        timer.end_phase()
        return timer

    manifest = load(manifest_path)
    nodes = manifest.get("nodes", [])
    timer.record_op(bytes_read=len(json.dumps(manifest)))

    # Collect IDs
    ids = set()
    for node in nodes:
        nid = node.get("id")
        if nid:
            ids.add(nid)
        timer.record_op()

    # Validate each node
    node_map = {n["id"]: n for n in nodes if "id" in n}
    for node in nodes:
        nid = node.get("id")
        if not nid:
            continue

        # File existence
        fpath = p / node.get("file", "")
        file_exists = fpath.exists()
        timer.record_op()

        # Children validation
        for child in node.get("children", []):
            timer.record_op()

        # Source existence
        for src in node.get("sources", []):
            (p / src).exists()
            timer.record_op()

        # State fields
        state = node.get("state", {})
        for field in ["baseline", "overlay", "validity"]:
            field in state
            timer.record_op()

    # Reciprocal tree check
    for nid, node in node_map.items():
        parent = node.get("parent")
        if parent is not None and parent in node_map:
            parent_node = node_map[parent]
            nid in parent_node.get("children", [])
            timer.record_op()

    # Cycle detection (parent direction)
    for start_id in node_map:
        visited = set()
        current = start_id
        while current is not None and current in node_map:
            if current in visited:
                break
            visited.add(current)
            current = node_map[current].get("parent")
            timer.record_op()

    # Cycle detection (children direction)
    for start_id in node_map:
        stack = [start_id]
        visited = set()
        while stack:
            current = stack.pop()
            if current in visited:
                break
            visited.add(current)
            node = node_map.get(current)
            if node:
                for child in node.get("children", []):
                    if child in node_map:
                        stack.append(child)
            timer.record_op()

    # Index parity
    index_path = p / "ICC" / "INDEX.md"
    if index_path.exists():
        index_text = index_path.read_text(encoding="utf-8")
        timer.record_op(bytes_read=len(index_text))
        for nid in ids:
            nid in index_text
            timer.record_op()

    # Freshness check
    for node in nodes:
        base = node["state"]["baseline"]
        diff_output = git(p, "diff", "--name-only", "--no-renames", base, "--")
        timer.record_op(bytes_read=len(diff_output))
        untracked = git(p, "ls-files", "--others", "--exclude-standard")
        timer.record_op(bytes_read=len(untracked))

    timer.end_phase()
    return timer


def measure_inference():
    """Inference telemetry is UNAVAILABLE in this context.

    No LLM, model API, token counter or inference runtime is available.
    This is recorded as UNAVAILABLE, not zero cost.
    """
    return {
        "phase": "inference",
        "status": "UNAVAILABLE",
        "reason": "No LLM, model API, token counter or inference runtime available in this research context.",
        "duration_ms": None,
        "operations": 0,
        "input_tokens": None,
        "output_tokens": None,
        "inference_calls": None,
    }


# ---------------------------------------------------------------------------
# Fixture builders (imported from fixtures.py logic, reimplemented here
# to avoid circular dependency and keep harness self-contained)
# ---------------------------------------------------------------------------

def build_fixture(p, fixture_id):
    """Build a fixture using the same logic as fixtures.py."""
    # Import and use the builders from fixtures.py
    sys.path.insert(0, str(pathlib.Path(__file__).resolve().parent))
    import fixtures

    builder_map = {
        "F1": fixtures.build_f1,
        "F2": fixtures.build_f2,
        "F3": fixtures.build_f3,
        "F4": fixtures.build_f4,
        "F5": fixtures.build_f5,
        "F6": fixtures.build_f6,
        "F7": fixtures.build_f7,
        "F8": fixtures.build_f8,
    }

    builder = builder_map[fixture_id]
    builder(p)


# ---------------------------------------------------------------------------
# Main measurement
# ---------------------------------------------------------------------------

def measure_fixture(run_dir, fixture_id):
    """Measure all phases for a single fixture."""
    p = run_dir / "measurements" / fixture_id

    # Build fixture
    build_fixture(p, fixture_id)

    results = {
        "fixture": fixture_id,
        "timestamp": now(),
        "head": git(p, "rev-parse", "HEAD"),
    }

    # Measure each phase
    phases = []

    # Source inspection (skip for F4 legacy — no manifest)
    if fixture_id != "F4":
        si = measure_source_inspection(p)
        phases.append(si.to_dict())
    else:
        phases.append({
            "phase": "source_inspection",
            "status": "SKIPPED",
            "reason": "legacy fixture, no manifest to inspect",
            "duration_ms": None,
            "operations": 0,
        })

    # Composition (skip for F4 legacy)
    if fixture_id != "F4":
        comp = measure_composition(p)
        phases.append(comp.to_dict())
    else:
        phases.append({
            "phase": "composition",
            "status": "SKIPPED",
            "reason": "legacy fixture, no manifest to compose from",
            "duration_ms": None,
            "operations": 0,
        })

    # Verification (run for all, including F4 to measure legacy detection cost)
    ver = measure_verification(p)
    phases.append(ver.to_dict())

    # Inference (always UNAVAILABLE)
    inf = measure_inference()
    phases.append(inf)

    results["phases"] = phases

    # Summary
    measured_phases = [ph for ph in phases if ph.get("duration_ms") is not None]
    total_ms = sum(ph["duration_ms"] for ph in measured_phases)
    total_ops = sum(ph["operations"] for ph in measured_phases)

    results["summary"] = {
        "total_measured_ms": round(total_ms, 3),
        "total_operations": total_ops,
        "phases_measured": len(measured_phases),
        "phases_unavailable": sum(1 for ph in phases if ph.get("status") == "UNAVAILABLE"),
        "phases_skipped": sum(1 for ph in phases if ph.get("status") == "SKIPPED"),
    }

    return results


def run_measurements(run_id, fixture_ids=None):
    """Run measurements for specified fixtures or all."""
    run_dir = ROOT / run_id
    if run_dir.exists():
        print(f"Run directory already exists: {run_dir}")
        return 1

    run_dir.mkdir(parents=True)

    if fixture_ids is None:
        fixture_ids = ["F1", "F2", "F3", "F4", "F5", "F6", "F7", "F8"]

    all_results = []
    for fid in fixture_ids:
        print(f"Measuring {fid}...")
        result = measure_fixture(run_dir, fid)
        all_results.append(result)
        s = result["summary"]
        print(f"  {fid}: {s['total_measured_ms']}ms, {s['total_operations']} ops, "
              f"{s['phases_measured']} measured, {s['phases_unavailable']} unavailable")

    # Save results
    dump(run_dir / "measurements.json", all_results)

    # Generate summary report
    report = {
        "run_id": run_id,
        "timestamp": now(),
        "fixtures_measured": len(all_results),
        "total_time_ms": round(sum(r["summary"]["total_measured_ms"] for r in all_results), 3),
        "total_operations": sum(r["summary"]["total_operations"] for r in all_results),
        "inference_status": "UNAVAILABLE",
        "per_fixture": {
            r["fixture"]: r["summary"] for r in all_results
        },
    }
    dump(run_dir / "report.json", report)

    print(f"\nDone. {report['fixtures_measured']} fixtures measured in {report['total_time_ms']}ms total.")
    print(f"Inference telemetry: UNAVAILABLE (no LLM in this context)")

    return 0


def run_report(run_id):
    """Print a summary report for a previous measurement run."""
    run_dir = ROOT / run_id
    report_path = run_dir / "report.json"
    if not report_path.exists():
        print(f"No report found for {run_id}")
        return 1

    report = load(report_path)
    print(json.dumps(report, indent=2))
    return 0


def main():
    parser = argparse.ArgumentParser(
        description="R1.3 bounded baseline measurement harness"
    )
    sub = parser.add_subparsers(dest="command")

    meas = sub.add_parser("measure", help="Run measurements")
    meas.add_argument("run_id")
    meas.add_argument("--fixture", nargs="*", help="Specific fixtures to measure (default: all)")

    rep = sub.add_parser("report", help="Print report for a run")
    rep.add_argument("run_id")

    a = parser.parse_args()

    if a.command == "measure":
        return run_measurements(a.run_id, a.fixture)
    elif a.command == "report":
        return run_report(a.run_id)
    else:
        parser.print_help()
        return 1


if __name__ == "__main__":
    sys.exit(main())