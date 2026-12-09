#!/usr/bin/env python3
"""R6 — Profiler test suite.

Tests internal cost profiling harness functionality.
Expected outcomes documented before tests run.
Python 3 stdlib + Git only. No LLM required.

Usage:
    python3 test_profiler.py [run-id]
"""
import json
import pathlib
import subprocess
import sys
import time

ROOT = pathlib.Path(__file__).resolve().parent / ".local"
PROFILER = pathlib.Path(__file__).resolve().parent / "profiler.py"


def now():
    import datetime
    return datetime.datetime.now(datetime.timezone.utc).isoformat()


def run_profiler(repo_path, repetitions=2, sweep=False):
    """Run profiler and return (exit_code, parsed_output)."""
    cmd = [sys.executable, str(PROFILER), str(repo_path), "--repetitions", str(repetitions), "--json"]
    if sweep:
        cmd.append("--sweep")
    result = subprocess.run(cmd, capture_output=True, text=True)

    try:
        output = json.loads(result.stdout)
    except json.JSONDecodeError:
        output = {"raw": result.stdout, "stderr": result.stderr}

    return result.returncode, output


def create_test_repo(p):
    """Create a simple test repo for profiling."""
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
    (icc_dir / "context" / "root.md").write_text("# root\n\nRoot node.\n")

    nodes = [{
        "id": "root", "file": "ICC/context/root.md", "parent": None,
        "children": [], "connectors": [], "sources": ["src/test.cfg"],
        "state": {"baseline": base, "overlay": "clean", "validity": "current"}
    }]

    (icc_dir / "manifest.json").write_text(json.dumps({"nodes": nodes}, indent=2))
    (icc_dir / "INDEX.md").write_text("# Test\n- root: context/root.md\n")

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


# ---------------------------------------------------------------------------
# Test cases
# ---------------------------------------------------------------------------

def test_basic_profiling(repo):
    """PR1: Basic profiling produces valid results."""
    exit_code, output = run_profiler(repo, repetitions=2)

    operations = output.get("operations", {})
    has_all_ops = all(op in operations for op in ["validation", "query_lookup", "rendering", "maintenance_planning"])

    return {
        "test": "PR1",
        "description": "Basic profiling produces valid results",
        "exit_code": exit_code,
        "expected_exit_code": 0,
        "checks": {
            "exit_code": exit_code == 0,
            "has_operations": has_all_ops,
            "has_stats": all("stats" in operations.get(op, {}) for op in operations),
        },
        "pass": exit_code == 0 and has_all_ops,
    }


def test_repetitions(repo):
    """PR2: Repetition count matches requested."""
    reps = 3
    exit_code, output = run_profiler(repo, repetitions=reps)

    operations = output.get("operations", {})
    all_correct_count = True
    for op_name, op_data in operations.items():
        stats = op_data.get("stats", {})
        if stats.get("count") != reps:
            all_correct_count = False
            break

    return {
        "test": "PR2",
        "description": f"Repetition count matches requested ({reps})",
        "exit_code": exit_code,
        "expected_exit_code": 0,
        "checks": {
            "exit_code": exit_code == 0,
            "correct_repetition_count": all_correct_count,
        },
        "pass": exit_code == 0 and all_correct_count,
    }


def test_distribution_stats(repo):
    """PR3: Distribution statistics computed correctly."""
    exit_code, output = run_profiler(repo, repetitions=5)

    operations = output.get("operations", {})
    validation_stats = operations.get("validation", {}).get("stats", {})

    has_required_fields = all(
        field in validation_stats
        for field in ["count", "min_ms", "max_ms", "mean_ms", "stdev_ms", "median_ms"]
    )

    # Verify min <= mean <= max (for valid data)
    ordering_valid = (
        validation_stats.get("min_ms", 0) <= validation_stats.get("mean_ms", float("inf")) <= validation_stats.get("max_ms", 0)
    )

    return {
        "test": "PR3",
        "description": "Distribution statistics computed correctly",
        "exit_code": exit_code,
        "expected_exit_code": 0,
        "checks": {
            "exit_code": exit_code == 0,
            "has_required_fields": has_required_fields,
            "ordering_valid": ordering_valid,
        },
        "pass": exit_code == 0 and has_required_fields and ordering_valid,
    }


def test_unavailable_metrics(repo):
    """PR4: Unavailable metrics marked UNAVAILABLE, not zero."""
    exit_code, output = run_profiler(repo, repetitions=2)

    unavailable = output.get("unavailable_metrics", {})
    all_unavailable = all(v == "UNAVAILABLE" for v in unavailable.values())

    expected_keys = ["inference_calls", "input_tokens", "output_tokens", "cache_hits",
                     "ram_usage", "vram_usage", "gpu_utilization", "energy_wh"]
    has_all_keys = all(k in unavailable for k in expected_keys)

    return {
        "test": "PR4",
        "description": "Unavailable metrics marked UNAVAILABLE, not zero",
        "exit_code": exit_code,
        "expected_exit_code": 0,
        "checks": {
            "exit_code": exit_code == 0,
            "has_all_keys": has_all_keys,
            "all_unavailable": all_unavailable,
        },
        "pass": exit_code == 0 and has_all_keys and all_unavailable,
    }


def test_scaling_sweep(repo):
    """PR5: Scaling sweep produces results for multiple scales."""
    exit_code, output = run_profiler(repo, repetitions=2, sweep=True)

    sweep = output.get("scaling_sweep", [])
    has_multiple_scales = len(sweep) >= 2

    # Check that each scale has operation results
    all_have_ops = True
    for scale_result in sweep:
        ops = scale_result.get("operations", {})
        if not ops:
            all_have_ops = False
            break

    return {
        "test": "PR5",
        "description": "Scaling sweep produces results for multiple scales",
        "exit_code": exit_code,
        "expected_exit_code": 0,
        "checks": {
            "exit_code": exit_code == 0,
            "has_multiple_scales": has_multiple_scales,
            "all_scales_have_operations": all_have_ops,
        },
        "pass": exit_code == 0 and has_multiple_scales and all_have_ops,
    }


def test_correctness_verified(repo):
    """PR6: Correctness verified alongside timing (success flags)."""
    exit_code, output = run_profiler(repo, repetitions=3)

    operations = output.get("operations", {})
    all_success = True
    for op_name, op_data in operations.items():
        measurements = op_data.get("measurements", [])
        for m in measurements:
            if not m.get("success", False):
                all_success = False
                break

    return {
        "test": "PR6",
        "description": "Correctness verified alongside timing",
        "exit_code": exit_code,
        "expected_exit_code": 0,
        "checks": {
            "exit_code": exit_code == 0,
            "all_operations_succeeded": all_success,
        },
        "pass": exit_code == 0 and all_success,
    }


def test_raw_evidence_preserved(repo):
    """PR7: Raw evidence preserved (individual measurements recorded)."""
    reps = 4
    exit_code, output = run_profiler(repo, repetitions=reps)

    operations = output.get("operations", {})
    validation_measurements = operations.get("validation", {}).get("measurements", [])

    has_individual_records = len(validation_measurements) == reps
    each_has_duration = all(m.get("duration_ms") is not None for m in validation_measurements)

    return {
        "test": "PR7",
        "description": "Raw evidence preserved (individual measurements)",
        "exit_code": exit_code,
        "expected_exit_code": 0,
        "checks": {
            "exit_code": exit_code == 0,
            "correct_measurement_count": has_individual_records,
            "each_has_duration": each_has_duration,
        },
        "pass": exit_code == 0 and has_individual_records and each_has_duration,
    }


# ---------------------------------------------------------------------------
# Test runner
# ---------------------------------------------------------------------------

def run_tests(run_id):
    """Run all profiler tests and record results."""
    run_dir = ROOT / run_id
    if run_dir.exists():
        print(f"Run directory already exists: {run_dir}")
        return 1

    run_dir.mkdir(parents=True)
    checks_path = run_dir / "checks.jsonl"

    # Build test repo
    print("Building test repository...")
    repo = create_test_repo(run_dir / "repos" / "standard")

    all_pass = True
    results_summary = []

    tests = [
        test_basic_profiling,
        test_repetitions,
        test_distribution_stats,
        test_unavailable_metrics,
        test_scaling_sweep,
        test_correctness_verified,
        test_raw_evidence_preserved,
    ]

    for test_func in tests:
        result = test_func(repo)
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
    run_id = sys.argv[1] if len(sys.argv) > 1 else f"R6-TEST-{int(time.time())}"
    return run_tests(run_id)


if __name__ == "__main__":
    sys.exit(main())