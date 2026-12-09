#!/usr/bin/env python3
"""R2 — Validator test suite.

Tests the structural validator against synthetic fixtures covering all
specified conditions. Expected outcomes documented before tests run.
Python 3 stdlib + Git only.

Usage:
    python3 test_validator.py [run-id]
"""
import json
import pathlib
import subprocess
import sys
import time

ROOT = pathlib.Path(__file__).resolve().parent / ".local"
VALIDATOR = pathlib.Path(__file__).resolve().parent / "validator.py"
FIXTURES = pathlib.Path(__file__).resolve().parent / "fixtures.py"


def now():
    import datetime
    return datetime.datetime.now(datetime.timezone.utc).isoformat()


def run_validator(icc_dir):
    """Run validator and return (exit_code, parsed_output)."""
    result = subprocess.run(
        [sys.executable, str(VALIDATOR), str(icc_dir), "--json"],
        capture_output=True, text=True
    )
    try:
        output = json.loads(result.stdout)
    except json.JSONDecodeError:
        output = {"raw": result.stdout, "stderr": result.stderr}
    return result.returncode, output


def build_all_fixtures(run_dir):
    """Build all fixtures using the fixtures.py module."""
    sys.path.insert(0, str(pathlib.Path(__file__).resolve().parent))
    import fixtures

    fixture_ids = ["F1", "F2", "F3", "F4", "F5", "F6", "F7", "F8"]
    builders = {
        "F1": fixtures.build_f1,
        "F2": fixtures.build_f2,
        "F3": fixtures.build_f3,
        "F4": fixtures.build_f4,
        "F5": fixtures.build_f5,
        "F6": fixtures.build_f6,
        "F7": fixtures.build_f7,
        "F8": fixtures.build_f8,
    }

    for fid in fixture_ids:
        p = run_dir / "fixtures" / fid
        builders[fid](p)


# ---------------------------------------------------------------------------
# Expected outcomes (documented before tests)
# ---------------------------------------------------------------------------

EXPECTED = {
    "F1": {
        "description": "Valid current map (baseline)",
        "exit_code": 0,
        "valid": True,
        "issues_count": 0,
        "must_not_contain": [],
    },
    "F2": {
        "description": "Stale dependency (source changed)",
        "exit_code": 1,
        "valid": False,
        "issues_count_min": 1,
        "must_contain": ["declared validity 'current' but sources changed"],
    },
    "F3": {
        "description": "Dirty overlay (untracked files)",
        "exit_code": 0,
        "valid": True,
        "issues_count": 0,
        "must_not_contain": [],
    },
    "F4": {
        "description": "Legacy map (no manifest)",
        "exit_code": 1,
        "valid": False,
        "issues_count_min": 1,
        "must_contain": ["missing manifest.json"],
    },
    "F5": {
        "description": "Cyclic tree (invalid structure)",
        "exit_code": 1,
        "valid": False,
        "issues_count_min": 1,
        "must_contain": ["cycle detected"],
    },
    "F6": {
        "description": "Missing source file",
        "exit_code": 1,
        "valid": False,
        "issues_count_min": 1,
        "must_contain": ["declared source missing"],
    },
    "F7": {
        "description": "Unrelated dirty files (no node impact)",
        "exit_code": 0,
        "valid": True,
        "issues_count": 0,
        "must_not_contain": [],
    },
    "F8": {
        "description": "Combined stale + dirty overlay",
        "exit_code": 1,
        "valid": False,
        "issues_count_min": 1,
        "must_contain": ["declared validity 'current' but sources changed"],
    },
}


def run_tests(run_id):
    """Run all validator tests and record results."""
    run_dir = ROOT / run_id
    if run_dir.exists():
        print(f"Run directory already exists: {run_dir}")
        return 1

    run_dir.mkdir(parents=True)
    checks_path = run_dir / "checks.jsonl"

    # Build fixtures
    print("Building fixtures...")
    build_all_fixtures(run_dir)

    all_pass = True
    results_summary = []

    for fid, expected in EXPECTED.items():
        icc_dir = run_dir / "fixtures" / fid / "ICC"
        exit_code, output = run_validator(icc_dir)

        issues = output.get("issues", [])
        valid = output.get("valid", False)

        # Check exit code
        exit_ok = exit_code == expected["exit_code"]

        # Check valid flag
        valid_ok = valid == expected["valid"]

        # Check issue count
        if "issues_count" in expected:
            count_ok = len(issues) == expected["issues_count"]
        elif "issues_count_min" in expected:
            count_ok = len(issues) >= expected["issues_count_min"]
        else:
            count_ok = True

        # Check must_contain
        contain_ok = True
        for pattern in expected.get("must_contain", []):
            if not any(pattern in issue for issue in issues):
                contain_ok = False
                break

        # Check must_not_contain
        not_contain_ok = True
        for pattern in expected.get("must_not_contain", []):
            if any(pattern in issue for issue in issues):
                not_contain_ok = False
                break

        passed = exit_ok and valid_ok and count_ok and contain_ok and not_contain_ok

        record = {
            "fixture": fid,
            "description": expected["description"],
            "timestamp": now(),
            "exit_code": exit_code,
            "expected_exit_code": expected["exit_code"],
            "valid": valid,
            "expected_valid": expected["valid"],
            "issues": issues,
            "issues_count": len(issues),
            "checks": {
                "exit_code": exit_ok,
                "valid_flag": valid_ok,
                "issue_count": count_ok,
                "must_contain": contain_ok,
                "must_not_contain": not_contain_ok,
            },
            "pass": passed,
            "provenance": "VERIFIED",
        }

        with checks_path.open("a", encoding="utf-8") as f:
            f.write(json.dumps(record) + "\n")

        status = "PASS" if passed else "FAIL"
        print(f"{status} {fid}: {expected['description']}")
        if not passed:
            print(f"  exit: {exit_code} (expected {expected['exit_code']})")
            print(f"  valid: {valid} (expected {expected['valid']})")
            print(f"  issues: {issues}")
            failed_checks = [k for k, v in record["checks"].items() if not v]
            print(f"  failed checks: {failed_checks}")

        results_summary.append(record)
        if not passed:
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
    run_id = sys.argv[1] if len(sys.argv) > 1 else f"R2-TEST-{int(time.time())}"
    return run_tests(run_id)


if __name__ == "__main__":
    sys.exit(main())