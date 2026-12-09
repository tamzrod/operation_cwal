#!/usr/bin/env python3
"""R2.2 — Validator edge case tests.

Tests additional structural validation edge cases beyond the R1 fixture conditions.
Expected outcomes documented before tests run.
Python 3 stdlib + Git only.

Usage:
    python3 test_validator_edge_cases.py [run-id]
"""
import json
import pathlib
import subprocess
import sys
import time

ROOT = pathlib.Path(__file__).resolve().parent / ".local"
VALIDATOR = pathlib.Path(__file__).resolve().parent / "validator.py"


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


def create_minimal_repo(p):
    """Create a minimal git repo with ICC structure."""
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
    return subprocess.check_output(
        ["git", "-C", str(p), "rev-parse", "HEAD"], text=True
    ).strip()


def write_manifest(p, nodes):
    """Write a manifest.json with given nodes."""
    icc_dir = p / "ICC"
    icc_dir.mkdir(exist_ok=True)
    (icc_dir / "manifest.json").write_text(json.dumps({"nodes": nodes}, indent=2))
    # Write minimal INDEX.md
    index_lines = ["# Test ICC"]
    for node in nodes:
        if "id" in node:
            index_lines.append(f"- {node['id']}: {node.get('file', 'unknown')}")
    (icc_dir / "INDEX.md").write_text("\n".join(index_lines) + "\n")
    return icc_dir


# ---------------------------------------------------------------------------
# Edge case builders
# ---------------------------------------------------------------------------

def build_invalid_overlay(p):
    """E1: Invalid overlay value."""
    base = create_minimal_repo(p)
    nodes = [{
        "id": "root", "file": "ICC/context/root.md", "parent": None,
        "children": [], "connectors": [], "sources": [],
        "state": {"baseline": base, "overlay": "invalid_value", "validity": "current"}
    }]
    (p / "ICC" / "context").mkdir(parents=True, exist_ok=True)
    (p / "ICC" / "context" / "root.md").write_text("# root\n")
    icc_dir = write_manifest(p, nodes)
    return icc_dir


def build_invalid_validity(p):
    """E2: Invalid validity value."""
    base = create_minimal_repo(p)
    nodes = [{
        "id": "root", "file": "ICC/context/root.md", "parent": None,
        "children": [], "connectors": [], "sources": [],
        "state": {"baseline": base, "overlay": "clean", "validity": "bogus"}
    }]
    (p / "ICC" / "context").mkdir(parents=True, exist_ok=True)
    (p / "ICC" / "context" / "root.md").write_text("# root\n")
    icc_dir = write_manifest(p, nodes)
    return icc_dir


def build_invalid_baseline(p):
    """E3: Invalid baseline SHA format."""
    base = create_minimal_repo(p)
    nodes = [{
        "id": "root", "file": "ICC/context/root.md", "parent": None,
        "children": [], "connectors": [], "sources": [],
        "state": {"baseline": "not-a-sha", "overlay": "clean", "validity": "current"}
    }]
    (p / "ICC" / "context").mkdir(parents=True, exist_ok=True)
    (p / "ICC" / "context" / "root.md").write_text("# root\n")
    icc_dir = write_manifest(p, nodes)
    return icc_dir


def build_missing_state_field(p):
    """E4: Missing state field."""
    base = create_minimal_repo(p)
    nodes = [{
        "id": "root", "file": "ICC/context/root.md", "parent": None,
        "children": [], "connectors": [], "sources": [],
        "state": {"baseline": base, "overlay": "clean"}  # missing validity
    }]
    (p / "ICC" / "context").mkdir(parents=True, exist_ok=True)
    (p / "ICC" / "context" / "root.md").write_text("# root\n")
    icc_dir = write_manifest(p, nodes)
    return icc_dir


def build_audited_no_fingerprints(p):
    """E5: Audited overlay without fingerprints."""
    base = create_minimal_repo(p)
    nodes = [{
        "id": "root", "file": "ICC/context/root.md", "parent": None,
        "children": [], "connectors": [], "sources": [],
        "state": {"baseline": base, "overlay": "audited", "validity": "current"}
    }]
    (p / "ICC" / "context").mkdir(parents=True, exist_ok=True)
    (p / "ICC" / "context" / "root.md").write_text("# root\n")
    icc_dir = write_manifest(p, nodes)
    return icc_dir


def build_audited_with_fingerprints(p):
    """E6: Audited overlay with fingerprints (should pass)."""
    base = create_minimal_repo(p)
    nodes = [{
        "id": "root", "file": "ICC/context/root.md", "parent": None,
        "children": [], "connectors": [], "sources": [],
        "state": {
            "baseline": base, "overlay": "audited", "validity": "current",
            "fingerprints": {"src/test.cfg": "abc123"}
        }
    }]
    (p / "ICC" / "context").mkdir(parents=True, exist_ok=True)
    (p / "ICC" / "context" / "root.md").write_text("# root\n")
    icc_dir = write_manifest(p, nodes)
    return icc_dir


def build_invalid_connector_target(p):
    """E7: Connector with invalid target."""
    base = create_minimal_repo(p)
    nodes = [{
        "id": "root", "file": "ICC/context/root.md", "parent": None,
        "children": [],
        "connectors": [{"target": "nonexistent", "relation": "depends_on"}],
        "sources": [],
        "state": {"baseline": base, "overlay": "clean", "validity": "current"}
    }]
    (p / "ICC" / "context").mkdir(parents=True, exist_ok=True)
    (p / "ICC" / "context" / "root.md").write_text("# root\n")
    icc_dir = write_manifest(p, nodes)
    return icc_dir


def build_empty_nodes(p):
    """E8: Empty nodes list."""
    create_minimal_repo(p)
    icc_dir = p / "ICC"
    icc_dir.mkdir(exist_ok=True)
    (icc_dir / "manifest.json").write_text(json.dumps({"nodes": []}))
    (icc_dir / "INDEX.md").write_text("# Empty\n")
    return icc_dir


def build_malformed_json(p):
    """E9: Malformed JSON in manifest."""
    create_minimal_repo(p)
    icc_dir = p / "ICC"
    icc_dir.mkdir(exist_ok=True)
    (icc_dir / "manifest.json").write_text("{invalid json}")
    (icc_dir / "INDEX.md").write_text("# Broken\n")
    return icc_dir


def build_duplicate_ids(p):
    """E10: Duplicate node IDs."""
    base = create_minimal_repo(p)
    nodes = [
        {
            "id": "dup", "file": "ICC/context/dup.md", "parent": None,
            "children": [], "connectors": [], "sources": [],
            "state": {"baseline": base, "overlay": "clean", "validity": "current"}
        },
        {
            "id": "dup", "file": "ICC/context/dup2.md", "parent": None,
            "children": [], "connectors": [], "sources": [],
            "state": {"baseline": base, "overlay": "clean", "validity": "current"}
        }
    ]
    (p / "ICC" / "context").mkdir(parents=True, exist_ok=True)
    (p / "ICC" / "context" / "dup.md").write_text("# dup\n")
    (p / "ICC" / "context" / "dup2.md").write_text("# dup2\n")
    icc_dir = write_manifest(p, nodes)
    return icc_dir


# ---------------------------------------------------------------------------
# Expected outcomes
# ---------------------------------------------------------------------------

EXPECTED = {
    "E1": {
        "description": "Invalid overlay value",
        "builder": build_invalid_overlay,
        "exit_code": 1,
        "valid": False,
        "must_contain": ["invalid overlay"],
    },
    "E2": {
        "description": "Invalid validity value",
        "builder": build_invalid_validity,
        "exit_code": 1,
        "valid": False,
        "must_contain": ["invalid validity"],
    },
    "E3": {
        "description": "Invalid baseline SHA format",
        "builder": build_invalid_baseline,
        "exit_code": 1,
        "valid": False,
        "must_contain": ["baseline must be null or 40-char hex SHA"],
    },
    "E4": {
        "description": "Missing state field (validity)",
        "builder": build_missing_state_field,
        "exit_code": 1,
        "valid": False,
        "must_contain": ["invalid validity"],  # None is not in VALID_VALIDITIES
    },
    "E5": {
        "description": "Audited overlay without fingerprints",
        "builder": build_audited_no_fingerprints,
        "exit_code": 1,
        "valid": False,
        "must_contain": ["audited overlay requires fingerprints"],
    },
    "E6": {
        "description": "Audited overlay with fingerprints (valid)",
        "builder": build_audited_with_fingerprints,
        "exit_code": 0,
        "valid": True,
        "must_not_contain": ["audited overlay requires fingerprints"],
    },
    "E7": {
        "description": "Connector with invalid target",
        "builder": build_invalid_connector_target,
        "exit_code": 1,
        "valid": False,
        "must_contain": ["connector target 'nonexistent' not found"],
    },
    "E8": {
        "description": "Empty nodes list",
        "builder": build_empty_nodes,
        "exit_code": 1,
        "valid": False,
        "must_contain": ["manifest.nodes is missing or empty"],
    },
    "E9": {
        "description": "Malformed JSON in manifest",
        "builder": build_malformed_json,
        "exit_code": 1,
        "valid": False,
        "must_contain": ["not valid JSON"],
    },
    "E10": {
        "description": "Duplicate node IDs",
        "builder": build_duplicate_ids,
        "exit_code": 1,
        "valid": False,
        "must_contain": ["duplicate id"],
    },
}


def run_tests(run_id):
    """Run all edge case tests and record results."""
    run_dir = ROOT / run_id
    if run_dir.exists():
        print(f"Run directory already exists: {run_dir}")
        return 1

    run_dir.mkdir(parents=True)
    checks_path = run_dir / "checks.jsonl"

    all_pass = True
    results_summary = []

    for eid, expected in EXPECTED.items():
        p = run_dir / "edge_cases" / eid
        icc_dir = expected["builder"](p)

        exit_code, output = run_validator(icc_dir)
        issues = output.get("issues", [])
        valid = output.get("valid", False)

        # Check exit code
        exit_ok = exit_code == expected["exit_code"]

        # Check valid flag
        valid_ok = valid == expected["valid"]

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

        passed = exit_ok and valid_ok and contain_ok and not_contain_ok

        record = {
            "edge_case": eid,
            "description": expected["description"],
            "timestamp": now(),
            "exit_code": exit_code,
            "expected_exit_code": expected["exit_code"],
            "valid": valid,
            "expected_valid": expected["valid"],
            "issues": issues,
            "checks": {
                "exit_code": exit_ok,
                "valid_flag": valid_ok,
                "must_contain": contain_ok,
                "must_not_contain": not_contain_ok,
            },
            "pass": passed,
            "provenance": "VERIFIED",
        }

        with checks_path.open("a", encoding="utf-8") as f:
            f.write(json.dumps(record) + "\n")

        status = "PASS" if passed else "FAIL"
        print(f"{status} {eid}: {expected['description']}")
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
    run_id = sys.argv[1] if len(sys.argv) > 1 else f"R2.2-TEST-{int(time.time())}"
    return run_tests(run_id)


if __name__ == "__main__":
    sys.exit(main())