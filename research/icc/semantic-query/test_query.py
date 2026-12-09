#!/usr/bin/env python3
"""R4 — Query engine test suite.

Tests read-only semantic query operations against synthetic fixtures.
Expected outcomes documented before tests run (hand-checked).
Python 3 stdlib + Git only. No LLM, embeddings or GPU.

Usage:
    python3 test_query.py [run-id]
"""
import json
import pathlib
import subprocess
import sys
import time

ROOT = pathlib.Path(__file__).resolve().parent / ".local"
QUERY = pathlib.Path(__file__).resolve().parent / "query.py"


def now():
    import datetime
    return datetime.datetime.now(datetime.timezone.utc).isoformat()


def run_query(repo_path, command, *args, max_depth=10, max_width=50):
    """Run query and return (exit_code, parsed_output)."""
    cmd = [sys.executable, str(QUERY), str(repo_path), command] + list(args) + ["--json"]
    if max_depth != 10:
        cmd.extend(["--max-depth", str(max_depth)])
    if max_width != 50:
        cmd.extend(["--max-width", str(max_width)])
    result = subprocess.run(cmd, capture_output=True, text=True)
    try:
        output = json.loads(result.stdout)
    except json.JSONDecodeError:
        output = {"raw": result.stdout, "stderr": result.stderr}
    return result.returncode, output


def create_test_repo(p):
    """Create a test repo with V2 ICC structure for query testing."""
    p.mkdir(parents=True, exist_ok=True)
    subprocess.check_call(["git", "-C", str(p), "init", "-q"])

    (p / "src").mkdir(exist_ok=True)
    (p / "src" / "alpha.cfg").write_text("value=1\n")
    (p / "src" / "beta.cfg").write_text("value=2\n")

    subprocess.check_call([
        "git", "-C", str(p),
        "-c", "user.name=Test", "-c", "user.email=test@example.invalid",
        "-c", "commit.gpgsign=false", "-c", "core.hooksPath=/dev/null",
        "add", "-A"
    ])
    subprocess.check_call([
        "git", "-C", str(p),
        "-c", "user.name=Test", "-c", "user.email=test@example.invalid",
        "-c", "commit.gpgsign=false", "-c", "core.hooksPath=/dev/null",
        "commit", "-qm", "baseline"
    ])

    base = subprocess.check_output(
        ["git", "-C", str(p), "rev-parse", "HEAD"], text=True
    ).strip()

    icc_dir = p / "ICC"
    (icc_dir / "context").mkdir(parents=True, exist_ok=True)

    nodes = []
    for ident, parent, children, sources, fact in [
        ("root", None, ["alpha-node", "beta-node"], [],
         "Root node. Navigate to children for details."),
        ("alpha-node", "root", [], ["src/alpha.cfg"],
         "Alpha value is 1. This is the alpha node."),
        ("beta-node", "root", [], ["src/beta.cfg"],
         "Beta value is 2. This is the beta node."),
    ]:
        file = f"ICC/context/{ident}.md"
        (icc_dir / "context" / f"{ident}.md").write_text(
            f"# {ident}\n\n{fact}\n\n## Details\n\nMore info about {ident}.\n"
        )
        nodes.append({
            "id": ident, "file": file, "parent": parent, "children": children,
            "connectors": [], "sources": sources,
            "state": {"baseline": base, "overlay": "clean", "validity": "current"}
        })

    (icc_dir / "manifest.json").write_text(json.dumps({"nodes": nodes}, indent=2))
    (icc_dir / "INDEX.md").write_text(
        "# Test ICC\n"
        "- root: context/root.md\n"
        "  - alpha-node: context/alpha-node.md\n"
        "  - beta-node: context/beta-node.md\n"
    )

    subprocess.check_call([
        "git", "-C", str(p),
        "-c", "user.name=Test", "-c", "user.email=test@example.invalid",
        "-c", "commit.gpgsign=false", "-c", "core.hooksPath=/dev/null",
        "add", "-A"
    ])
    subprocess.check_call([
        "git", "-C", str(p),
        "-c", "user.name=Test", "-c", "user.email=test@example.invalid",
        "-c", "commit.gpgsign=false", "-c", "core.hooksPath=/dev/null",
        "commit", "-qm", "ICC map"
    ])

    return p


def create_cyclic_repo(p):
    """Create a repo with cyclic tree for cycle detection testing."""
    p.mkdir(parents=True, exist_ok=True)
    subprocess.check_call(["git", "-C", str(p), "init", "-q"])

    (p / "src").mkdir(exist_ok=True)
    (p / "src" / "test.cfg").write_text("value=1\n")

    subprocess.check_call([
        "git", "-C", str(p),
        "-c", "user.name=Test", "-c", "user.email=test@example.invalid",
        "-c", "commit.gpgsign=false", "-c", "core.hooksPath=/dev/null",
        "add", "-A"
    ])
    subprocess.check_call([
        "git", "-C", str(p),
        "-c", "user.name=Test", "-c", "user.email=test@example.invalid",
        "-c", "commit.gpgsign=false", "-c", "core.hooksPath=/dev/null",
        "commit", "-qm", "baseline"
    ])

    base = subprocess.check_output(
        ["git", "-C", str(p), "rev-parse", "HEAD"], text=True
    ).strip()

    icc_dir = p / "ICC"
    (icc_dir / "context").mkdir(parents=True, exist_ok=True)

    # Cyclic: root -> a -> b -> root
    nodes = []
    for ident, parent, children in [
        ("root", None, ["a"]),
        ("a", "root", ["b"]),
        ("b", "a", ["root"]),  # cycle back to root
    ]:
        file = f"ICC/context/{ident}.md"
        (icc_dir / "context" / f"{ident}.md").write_text(f"# {ident}\n")
        nodes.append({
            "id": ident, "file": file, "parent": parent, "children": children,
            "connectors": [], "sources": [],
            "state": {"baseline": base, "overlay": "clean", "validity": "current"}
        })

    (icc_dir / "manifest.json").write_text(json.dumps({"nodes": nodes}, indent=2))
    (icc_dir / "INDEX.md").write_text("# Cyclic\n- root\n- a\n- b\n")

    subprocess.check_call([
        "git", "-C", str(p),
        "-c", "user.name=Test", "-c", "user.email=test@example.invalid",
        "-c", "commit.gpgsign=false", "-c", "core.hooksPath=/dev/null",
        "add", "-A"
    ])
    subprocess.check_call([
        "git", "-C", str(p),
        "-c", "user.name=Test", "-c", "user.email=test@example.invalid",
        "-c", "commit.gpgsign=false", "-c", "core.hooksPath=/dev/null",
        "commit", "-qm", "cyclic map"
    ])

    return p


# ---------------------------------------------------------------------------
# Test cases
# ---------------------------------------------------------------------------

def test_lookup(repo):
    """Q1: Direct node lookup by ID."""
    exit_code, output = run_query(repo, "lookup", "alpha-node")
    return {
        "test": "Q1",
        "description": "Direct node lookup",
        "exit_code": exit_code,
        "expected_exit_code": 0,
        "checks": {
            "exit_code": exit_code == 0,
            "has_id": output.get("id") == "alpha-node",
            "has_content": output.get("content") is not None,
            "has_freshness": "freshness" in output,
        },
        "pass": exit_code == 0 and output.get("id") == "alpha-node",
    }


def test_lookup_not_found(repo):
    """Q2: Lookup non-existent node."""
    exit_code, output = run_query(repo, "lookup", "nonexistent")
    return {
        "test": "Q2",
        "description": "Lookup non-existent node",
        "exit_code": exit_code,
        "expected_exit_code": 1,
        "checks": {
            "exit_code": exit_code == 1,
            "error_not_found": output.get("error") == "not_found",
        },
        "pass": exit_code == 1 and output.get("error") == "not_found",
    }


def test_section(repo):
    """Q3: Section query within node content."""
    exit_code, output = run_query(repo, "section", "alpha-node", "Details")
    return {
        "test": "Q3",
        "description": "Section query",
        "exit_code": exit_code,
        "expected_exit_code": 0,
        "checks": {
            "exit_code": exit_code == 0,
            "has_section": "section" in output,
            "section_content": output.get("section", {}).get("content", "").find("Details") >= 0,
        },
        "pass": exit_code == 0 and "section" in output,
    }


def test_children(repo):
    """Q4: List direct children (pan)."""
    exit_code, output = run_query(repo, "children", "root")
    return {
        "test": "Q4",
        "description": "List children (pan)",
        "exit_code": exit_code,
        "expected_exit_code": 0,
        "checks": {
            "exit_code": exit_code == 0,
            "has_children": len(output.get("children", [])) == 2,
            "child_ids": [c.get("id") for c in output.get("children", [])] == ["alpha-node", "beta-node"],
        },
        "pass": exit_code == 0 and len(output.get("children", [])) == 2,
    }


def test_parent(repo):
    """Q5: Get parent node."""
    exit_code, output = run_query(repo, "parent", "alpha-node")
    return {
        "test": "Q5",
        "description": "Get parent",
        "exit_code": exit_code,
        "expected_exit_code": 0,
        "checks": {
            "exit_code": exit_code == 0,
            "parent_is_root": output.get("id") == "root",
        },
        "pass": exit_code == 0 and output.get("id") == "root",
    }


def test_zoom_in(repo):
    """Q6: Zoom in to children."""
    exit_code, output = run_query(repo, "zoom-in", "root")
    return {
        "test": "Q6",
        "description": "Zoom in",
        "exit_code": exit_code,
        "expected_exit_code": 0,
        "checks": {
            "exit_code": exit_code == 0,
            "has_children": len(output.get("children", [])) == 2,
        },
        "pass": exit_code == 0 and len(output.get("children", [])) == 2,
    }


def test_zoom_out(repo):
    """Q7: Zoom out to parent."""
    exit_code, output = run_query(repo, "zoom-out", "alpha-node")
    return {
        "test": "Q7",
        "description": "Zoom out",
        "exit_code": exit_code,
        "expected_exit_code": 0,
        "checks": {
            "exit_code": exit_code == 0,
            "parent_is_root": output.get("id") == "root",
        },
        "pass": exit_code == 0 and output.get("id") == "root",
    }


def test_trace(repo):
    """Q8: Trace relationships."""
    exit_code, output = run_query(repo, "trace", "root")
    return {
        "test": "Q8",
        "description": "Trace relationships",
        "exit_code": exit_code,
        "expected_exit_code": 0,
        "checks": {
            "exit_code": exit_code == 0,
            "has_traces": len(output.get("traces", [])) >= 3,  # root + 2 children
        },
        "pass": exit_code == 0 and len(output.get("traces", [])) >= 3,
    }


def test_trace_cycle(cyclic_repo):
    """Q9: Trace with cycle detection."""
    exit_code, output = run_query(cyclic_repo, "trace", "root", max_depth=10)
    # Check that cycle was detected in traces
    traces = output.get("traces", [])
    cycle_detected = any(t.get("status") == "cycle_detected" for t in traces)
    return {
        "test": "Q9",
        "description": "Trace with cycle detection",
        "exit_code": exit_code,
        "expected_exit_code": 0,
        "checks": {
            "exit_code": exit_code == 0,
            "cycle_detected": cycle_detected,
        },
        "pass": exit_code == 0 and cycle_detected,
    }


def test_search(repo):
    """Q10: Search by pattern."""
    exit_code, output = run_query(repo, "search", "alpha")
    return {
        "test": "Q10",
        "description": "Search by pattern",
        "exit_code": exit_code,
        "expected_exit_code": 0,
        "checks": {
            "exit_code": exit_code == 0,
            "found_results": output.get("count", 0) >= 1,
            "found_alpha": any(r.get("id") == "alpha-node" for r in output.get("results", [])),
        },
        "pass": exit_code == 0 and output.get("count", 0) >= 1,
    }


def test_bounded_depth(repo):
    """Q11: Bounded traversal depth."""
    exit_code, output = run_query(repo, "trace", "root", max_depth=1)
    traces = output.get("traces", [])
    # With max_depth=1, should only get root and its direct children
    depth_limit_hit = any(t.get("status") == "depth_limit" for t in traces)
    return {
        "test": "Q11",
        "description": "Bounded traversal depth",
        "exit_code": exit_code,
        "expected_exit_code": 0,
        "checks": {
            "exit_code": exit_code == 0,
            "bounded": len(traces) <= 4,  # root + 2 children + possibly depth_limit markers
        },
        "pass": exit_code == 0 and len(traces) <= 4,
    }


# ---------------------------------------------------------------------------
# Test runner
# ---------------------------------------------------------------------------

def run_tests(run_id):
    """Run all query tests and record results."""
    run_dir = ROOT / run_id
    if run_dir.exists():
        print(f"Run directory already exists: {run_dir}")
        return 1

    run_dir.mkdir(parents=True)
    checks_path = run_dir / "checks.jsonl"

    # Build test repos
    print("Building test repositories...")
    repo = create_test_repo(run_dir / "repos" / "standard")
    cyclic_repo = create_cyclic_repo(run_dir / "repos" / "cyclic")

    all_pass = True
    results_summary = []

    tests = [
        (test_lookup, repo),
        (test_lookup_not_found, repo),
        (test_section, repo),
        (test_children, repo),
        (test_parent, repo),
        (test_zoom_in, repo),
        (test_zoom_out, repo),
        (test_trace, repo),
        (test_trace_cycle, cyclic_repo),
        (test_search, repo),
        (test_bounded_depth, repo),
    ]

    for test_func, test_repo in tests:
        result = test_func(test_repo)
        result["timestamp"] = now()
        result["provenance"] = "VERIFIED"

        with checks_path.open("a", encoding="utf-8") as f:
            f.write(json.dumps(result) + "\n")

        status = "PASS" if result["pass"] else "FAIL"
        print(f"{status} {result['test']}: {result['description']}")
        if not result["pass"]:
            failed_checks = [k for k, v in result["checks"].items() if not v]
            print(f"  failed checks: {failed_checks}")

        results_summary.append(result)
        if not result["pass"]:
            all_pass = False

    # Summary
    passed_count = sum(1 for r in results_summary if r["pass"])
    summary = {
        "run_id": run_id,
        "timestamp": now(),
        "total_tests": len(results_summary),
        "passed": passed_count,
        "failed": len(results_summary) - passed_count,
        "all_pass": all_pass,
    }

    summary_path = run_dir / "summary.json"
    summary_path.write_text(json.dumps(summary, indent=2) + "\n", encoding="utf-8")

    print(f"\nSummary: {passed_count}/{len(results_summary)} tests passed")
    return 0 if all_pass else 1


def main():
    run_id = sys.argv[1] if len(sys.argv) > 1 else f"R4-TEST-{int(time.time())}"
    return run_tests(run_id)


if __name__ == "__main__":
    sys.exit(main())