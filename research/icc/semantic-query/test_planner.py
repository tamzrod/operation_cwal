#!/usr/bin/env python3
"""R3 — Maintenance planner test suite.

Tests maintenance planning against synthetic fixtures covering all specified
conditions. Expected outcomes documented before tests run.
Python 3 stdlib + Git only.

Usage:
    python3 test_planner.py [run-id]
"""
import json
import pathlib
import subprocess
import sys
import time

ROOT = pathlib.Path(__file__).resolve().parent / ".local"
PLANNER = pathlib.Path(__file__).resolve().parent / "planner.py"


def now():
    import datetime
    return datetime.datetime.now(datetime.timezone.utc).isoformat()


def run_planner(repo_path, checkpoint=None):
    """Run planner and return (exit_code, parsed_output)."""
    cmd = [sys.executable, str(PLANNER), str(repo_path), "--json"]
    if checkpoint:
        cmd.extend(["--checkpoint", str(checkpoint)])
    result = subprocess.run(cmd, capture_output=True, text=True)
    try:
        output = json.loads(result.stdout)
    except json.JSONDecodeError:
        output = {"raw": result.stdout, "stderr": result.stderr}
    return result.returncode, output


def create_test_repo(p):
    """Create a test repo with V2 ICC structure."""
    p.mkdir(parents=True, exist_ok=True)
    subprocess.check_call(["git", "-C", str(p), "init", "-q"])

    # Create source files
    (p / "src").mkdir(exist_ok=True)
    (p / "src" / "alpha.cfg").write_text("value=1\n")
    (p / "src" / "beta.cfg").write_text("value=2\n")
    (p / "src" / "unrelated.cfg").write_text("theme=blue\n")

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

    # Create ICC structure
    icc_dir = p / "ICC"
    (icc_dir / "context").mkdir(parents=True, exist_ok=True)

    nodes = []
    for ident, parent, children, sources, fact in [
        ("root", None, ["alpha-node", "beta-node"], [],
         "Root node."),
        ("alpha-node", "root", [], ["src/alpha.cfg"],
         "Alpha value is 1."),
        ("beta-node", "root", [], ["src/beta.cfg"],
         "Beta value is 2."),
    ]:
        file = f"ICC/context/{ident}.md"
        (icc_dir / "context" / f"{ident}.md").write_text(f"# {ident}\n\n{fact}\n")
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


# ---------------------------------------------------------------------------
# Test case builders
# ---------------------------------------------------------------------------

def build_no_change(p):
    """P1: No changes — empty worklist expected."""
    return create_test_repo(p)


def build_single_source_change(p):
    """P2: Single source modified — one node stale."""
    repo = create_test_repo(p)
    (repo / "src" / "alpha.cfg").write_text("value=99\n")  # uncommitted change
    return repo


def build_multi_source_change(p):
    """P3: Multiple sources modified — multiple nodes stale."""
    repo = create_test_repo(p)
    (repo / "src" / "alpha.cfg").write_text("value=99\n")
    (repo / "src" / "beta.cfg").write_text("value=88\n")
    return repo


def build_unrelated_change(p):
    """P4: Unrelated file changed — no nodes affected."""
    repo = create_test_repo(p)
    (repo / "src" / "unrelated.cfg").write_text("theme=green\n")  # not a declared source
    return repo


def build_legacy_map(p):
    """P5: Legacy map detected."""
    p.mkdir(parents=True, exist_ok=True)
    subprocess.check_call(["git", "-C", str(p), "init", "-q"])

    (p / "src").mkdir(exist_ok=True)
    (p / "src" / "test.cfg").write_text("value=1\n")

    icc_dir = p / "ICC"
    (icc_dir / "context").mkdir(parents=True, exist_ok=True)
    (icc_dir / "INDEX.md").write_text("# Legacy\n- root: context/project.md\n")
    (icc_dir / "context" / "project.md").write_text("# Project\nKnowledge.\n")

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
        "commit", "-qm", "legacy"
    ])

    return p


def build_missing_source(p):
    """P6: Declared source missing."""
    repo = create_test_repo(p)
    (repo / "src" / "alpha.cfg").unlink()  # remove declared source
    return repo


# ---------------------------------------------------------------------------
# Issue #3 follow-up: committed-drift detection regressions
# ---------------------------------------------------------------------------

def git_run(repo, *args):
    """Helper for git commands in test builders."""
    return subprocess.check_output(
        ["git", "-C", str(repo),
         "-c", "user.name=Test", "-c", "user.email=test@example.invalid",
         "-c", "commit.gpgsign=false", "-c", "core.hooksPath=/dev/null",
         *args], text=True, stderr=subprocess.DEVNULL
    ).strip()


def create_committed_drift_repo(p):
    """Issue #3 follow-up fixture: repo with committed drift from baseline.

    Creates a repo where:
    - Initial commit establishes baseline
    - Source file is modified and committed (drift from baseline)
    - Working tree is clean (no staged/unstaged/untracked changes)
    
    The manifest records the OLD baseline, so committed drift should be detected.
    """
    p.mkdir(parents=True, exist_ok=True)
    subprocess.check_call(["git", "-C", str(p), "init", "-q"])

    (p / "src").mkdir(exist_ok=True)
    (p / "src" / "alpha.cfg").write_text("value=1\n")
    (p / "src" / "beta.cfg").write_text("value=2\n")
    (p / "other").mkdir(exist_ok=True)
    (p / "other" / "unrelated.cfg").write_text("theme=blue\n")

    git_run(p, "add", "-A")
    git_run(p, "commit", "-qm", "baseline")
    baseline = git_run(p, "rev-parse", "HEAD")

    # Committed change to declared source (drift from baseline)
    (p / "src" / "alpha.cfg").write_text("value=99\n")
    git_run(p, "add", "-A")
    git_run(p, "commit", "-qm", "committed drift")

    icc_dir = p / "ICC"
    (icc_dir / "context").mkdir(parents=True, exist_ok=True)

    nodes = [{
        "id": "file-node",
        "file": "ICC/context/file-node.md",
        "parent": None,
        "children": [],
        "connectors": [],
        "sources": ["src/alpha.cfg"],
        "state": {
            "baseline": baseline,  # OLD baseline - before the committed drift
            "overlay": "audited",
            "validity": "current"
        }
    }]

    (icc_dir / "manifest.json").write_text(json.dumps({"nodes": nodes}, indent=2))
    (icc_dir / "context" / "file-node.md").write_text("# file-node\n")

    git_run(p, "add", "-A")
    git_run(p, "commit", "-qm", "ICC map")

    return p


def build_committed_drift_detected(p):
    """P13: Committed change after baseline — must be detected.

    Issue #3 follow-up regression: detect_source_changes compared working tree
    against HEAD only, missing committed changes between baseline and HEAD.
    """
    return create_committed_drift_repo(p)


def build_unrelated_committed_change(p):
    """P14: Unrelated committed change — REUSE preserved.

    Committed change to a file outside declared sources should not trigger
    maintenance for nodes that don't declare it.
    """
    p.mkdir(parents=True, exist_ok=True)
    subprocess.check_call(["git", "-C", str(p), "init", "-q"])

    (p / "src").mkdir(exist_ok=True)
    (p / "src" / "alpha.cfg").write_text("value=1\n")
    (p / "other").mkdir(exist_ok=True)
    (p / "other" / "unrelated.cfg").write_text("theme=blue\n")

    git_run(p, "add", "-A")
    git_run(p, "commit", "-qm", "baseline")
    baseline = git_run(p, "rev-parse", "HEAD")

    # Committed change to UNRELATED file
    (p / "other" / "unrelated.cfg").write_text("theme=green\n")
    git_run(p, "add", "-A")
    git_run(p, "commit", "-qm", "unrelated committed change")

    icc_dir = p / "ICC"
    (icc_dir / "context").mkdir(parents=True, exist_ok=True)

    nodes = [{
        "id": "file-node",
        "file": "ICC/context/file-node.md",
        "parent": None,
        "children": [],
        "connectors": [],
        "sources": ["src/alpha.cfg"],  # Only alpha declared
        "state": {
            "baseline": baseline,
            "overlay": "audited",
            "validity": "current"
        }
    }]

    (icc_dir / "manifest.json").write_text(json.dumps({"nodes": nodes}, indent=2))
    (icc_dir / "context" / "file-node.md").write_text("# file-node\n")

    git_run(p, "add", "-A")
    git_run(p, "commit", "-qm", "ICC map")

    return p


def build_different_baselines(p):
    """P15: Different baselines across nodes — each uses its own.

    Two nodes with different baseline commits should each compare against
    their own recorded baseline, not a shared HEAD.
    """
    p.mkdir(parents=True, exist_ok=True)
    subprocess.check_call(["git", "-C", str(p), "init", "-q"])

    (p / "src").mkdir(exist_ok=True)
    (p / "src" / "alpha.cfg").write_text("value=1\n")
    (p / "src" / "beta.cfg").write_text("value=2\n")

    git_run(p, "add", "-A")
    git_run(p, "commit", "-qm", "baseline")
    baseline_initial = git_run(p, "rev-parse", "HEAD")

    # Change alpha and commit - node1 will use initial as baseline
    (p / "src" / "alpha.cfg").write_text("value=99\n")
    git_run(p, "add", "-A")
    git_run(p, "commit", "-qm", "alpha changed")
    baseline_after_alpha = git_run(p, "rev-parse", "HEAD")

    # Change beta and commit - node2 will use after-alpha as baseline
    (p / "src" / "beta.cfg").write_text("value=88\n")
    git_run(p, "add", "-A")
    git_run(p, "commit", "-qm", "beta changed")

    icc_dir = p / "ICC"
    (icc_dir / "context").mkdir(parents=True, exist_ok=True)

    nodes = [
        {
            "id": "node1",
            "file": "ICC/context/node1.md",
            "parent": None,
            "children": [],
            "connectors": [],
            "sources": ["src/alpha.cfg"],
            "state": {
                "baseline": baseline_initial,  # Before alpha changed
                "overlay": "audited",
                "validity": "current"
            }
        },
        {
            "id": "node2",
            "file": "ICC/context/node2.md",
            "parent": None,
            "children": [],
            "connectors": [],
            "sources": ["src/beta.cfg"],
            "state": {
                "baseline": baseline_after_alpha,  # After alpha changed, before beta
                "overlay": "audited",
                "validity": "current"
            }
        }
    ]

    (icc_dir / "manifest.json").write_text(json.dumps({"nodes": nodes}, indent=2))
    (icc_dir / "context" / "node1.md").write_text("# node1\n")
    (icc_dir / "context" / "node2.md").write_text("# node2\n")

    git_run(p, "add", "-A")
    git_run(p, "commit", "-qm", "ICC map")

    return p


def build_missing_baseline_commit(p):
    """P16: Missing baseline commit — prevent unsafe REUSE.

    When a node's recorded baseline commit doesn't exist (e.g., rebased away),
    the planner must conservatively treat sources as missing to prevent unsafe REUSE.
    """
    p.mkdir(parents=True, exist_ok=True)
    subprocess.check_call(["git", "-C", str(p), "init", "-q"])

    (p / "src").mkdir(exist_ok=True)
    (p / "src" / "alpha.cfg").write_text("value=1\n")

    git_run(p, "add", "-A")
    git_run(p, "commit", "-qm", "baseline")

    icc_dir = p / "ICC"
    (icc_dir / "context").mkdir(parents=True, exist_ok=True)

    fake_baseline = "0000000000000000000000000000000000000000"

    nodes = [{
        "id": "file-node",
        "file": "ICC/context/file-node.md",
        "parent": None,
        "children": [],
        "connectors": [],
        "sources": ["src/alpha.cfg"],
        "state": {
            "baseline": fake_baseline,  # Non-existent commit
            "overlay": "audited",
            "validity": "current"
        }
    }]

    (icc_dir / "manifest.json").write_text(json.dumps({"nodes": nodes}, indent=2))
    (icc_dir / "context" / "file-node.md").write_text("# file-node\n")

    git_run(p, "add", "-A")
    git_run(p, "commit", "-qm", "ICC map")

    return p


def build_combined_committed_and_worktree(p):
    """P17: Combined committed and working-tree changes — both detected.

    A source file has both a committed change (drift from baseline) and an
    additional uncommitted working-tree change on top.
    """
    p.mkdir(parents=True, exist_ok=True)
    subprocess.check_call(["git", "-C", str(p), "init", "-q"])

    (p / "src").mkdir(exist_ok=True)
    (p / "src" / "alpha.cfg").write_text("value=1\n")

    git_run(p, "add", "-A")
    git_run(p, "commit", "-qm", "baseline")
    baseline = git_run(p, "rev-parse", "HEAD")

    # Committed change
    (p / "src" / "alpha.cfg").write_text("value=2\n")
    git_run(p, "add", "-A")
    git_run(p, "commit", "-qm", "committed change")

    # Working tree change on top
    (p / "src" / "alpha.cfg").write_text("value=3\n")

    icc_dir = p / "ICC"
    (icc_dir / "context").mkdir(parents=True, exist_ok=True)

    nodes = [{
        "id": "file-node",
        "file": "ICC/context/file-node.md",
        "parent": None,
        "children": [],
        "connectors": [],
        "sources": ["src/alpha.cfg"],
        "state": {
            "baseline": baseline,
            "overlay": "audited",
            "validity": "current"
        }
    }]

    (icc_dir / "manifest.json").write_text(json.dumps({"nodes": nodes}, indent=2))
    (icc_dir / "context" / "file-node.md").write_text("# file-node\n")

    git_run(p, "add", "-A")
    git_run(p, "commit", "-qm", "ICC map")

    return p


def build_audited_unchanged_overlay(p):
    """P18: Previously audited unchanged overlay — REUSE preserved.

    When a node's baseline matches HEAD and there are no working-tree changes,
    the overlay should be considered unchanged and REUSE preserved.
    """
    p.mkdir(parents=True, exist_ok=True)
    subprocess.check_call(["git", "-C", str(p), "init", "-q"])

    (p / "src").mkdir(exist_ok=True)
    (p / "src" / "alpha.cfg").write_text("value=1\n")

    git_run(p, "add", "-A")
    git_run(p, "commit", "-qm", "baseline")
    baseline = git_run(p, "rev-parse", "HEAD")

    # No changes at all - working tree matches HEAD and baseline

    icc_dir = p / "ICC"
    (icc_dir / "context").mkdir(parents=True, exist_ok=True)

    nodes = [{
        "id": "file-node",
        "file": "ICC/context/file-node.md",
        "parent": None,
        "children": [],
        "connectors": [],
        "sources": ["src/alpha.cfg"],
        "state": {
            "baseline": baseline,  # Matches HEAD
            "overlay": "audited",
            "validity": "current"
        }
    }]

    (icc_dir / "manifest.json").write_text(json.dumps({"nodes": nodes}, indent=2))
    (icc_dir / "context" / "file-node.md").write_text("# file-node\n")

    git_run(p, "add", "-A")
    git_run(p, "commit", "-qm", "ICC map")

    return p


# ---------------------------------------------------------------------------
# Expected outcomes
# ---------------------------------------------------------------------------

EXPECTED = {
    "P1": {
        "description": "No changes — empty worklist",
        "builder": build_no_change,
        "exit_code": 0,
        "worklist_empty": True,
        "legacy_detected": False,
        "summary_contains": "No maintenance required",
    },
    "P2": {
        "description": "Single source modified — one node stale",
        "builder": build_single_source_change,
        "exit_code": 0,
        "worklist_min_length": 1,
        "affected_nodes_contains": ["alpha-node"],
        "affected_nodes_not_contains": ["beta-node"],
        "legacy_detected": False,
        "summary_contains": "Maintenance required",
    },
    "P3": {
        "description": "Multiple sources modified — multiple nodes stale",
        "builder": build_multi_source_change,
        "exit_code": 0,
        "worklist_min_length": 2,
        "affected_nodes_contains": ["alpha-node", "beta-node"],
        "legacy_detected": False,
        "summary_contains": "Maintenance required",
    },
    "P4": {
        "description": "Unrelated file changed — no nodes affected",
        "builder": build_unrelated_change,
        "exit_code": 0,
        "worklist_empty": True,
        "affected_nodes_empty": True,
        "legacy_detected": False,
        "summary_contains": "No maintenance required",
    },
    "P5": {
        "description": "Legacy map detected",
        "builder": build_legacy_map,
        "exit_code": 0,
        "legacy_detected": True,
        "migration_required": True,
        "worklist_empty": True,
        "summary_contains": "Legacy map detected",
    },
    "P6": {
        "description": "Declared source missing",
        "builder": build_missing_source,
        "exit_code": 0,
        "worklist_min_length": 1,
        "affected_nodes_contains": ["alpha-node"],
        "legacy_detected": False,
        "summary_contains": "Maintenance required",
    },
    # --- Issue #3 follow-up: committed-drift detection regressions ---
    "P13": {
        "description": "Committed change after baseline — detected",
        "builder": build_committed_drift_detected,
        "exit_code": 0,
        "worklist_min_length": 1,
        "affected_nodes_contains": ["file-node"],
        "legacy_detected": False,
        "summary_contains": "Maintenance required",
    },
    "P14": {
        "description": "Unrelated committed change — REUSE preserved",
        "builder": build_unrelated_committed_change,
        "exit_code": 0,
        "worklist_empty": True,
        "affected_nodes_empty": True,
        "legacy_detected": False,
        "summary_contains": "No maintenance required",
    },
    "P15": {
        "description": "Different baselines across nodes — each uses its own",
        "builder": build_different_baselines,
        "exit_code": 0,
        "worklist_min_length": 2,
        "affected_nodes_contains": ["node1", "node2"],
        "legacy_detected": False,
        "summary_contains": "Maintenance required",
    },
    "P16": {
        "description": "Missing baseline commit — prevent unsafe REUSE",
        "builder": build_missing_baseline_commit,
        "exit_code": 0,
        "worklist_min_length": 1,
        "affected_nodes_contains": ["file-node"],
        "legacy_detected": False,
        "summary_contains": "Maintenance required",
    },
    "P17": {
        "description": "Combined committed and working-tree changes — detected",
        "builder": build_combined_committed_and_worktree,
        "exit_code": 0,
        "worklist_min_length": 1,
        "affected_nodes_contains": ["file-node"],
        "legacy_detected": False,
        "summary_contains": "Maintenance required",
    },
    "P18": {
        "description": "Previously audited unchanged overlay — REUSE preserved",
        "builder": build_audited_unchanged_overlay,
        "exit_code": 0,
        "worklist_empty": True,
        "affected_nodes_empty": True,
        "legacy_detected": False,
        "summary_contains": "No maintenance required",
    },
}


def run_tests(run_id):
    """Run all planner tests and record results."""
    run_dir = ROOT / run_id
    if run_dir.exists():
        print(f"Run directory already exists: {run_dir}")
        return 1

    run_dir.mkdir(parents=True)
    checks_path = run_dir / "checks.jsonl"

    all_pass = True
    results_summary = []

    for pid, expected in EXPECTED.items():
        p = run_dir / "planner_tests" / pid
        repo = expected["builder"](p)

        checkpoint = run_dir / "checkpoints" / f"{pid}.json"
        exit_code, output = run_planner(repo, checkpoint)

        worklist = output.get("worklist", [])
        affected_nodes = output.get("affected_nodes", {})
        legacy_detected = output.get("legacy_detected", False)
        summary = output.get("summary", "")

        # Check exit code
        exit_ok = exit_code == expected["exit_code"]

        # Check legacy detection
        legacy_ok = legacy_detected == expected["legacy_detected"]

        # Check worklist conditions
        worklist_ok = True
        if expected.get("worklist_empty"):
            worklist_ok = len(worklist) == 0
        elif "worklist_min_length" in expected:
            worklist_ok = len(worklist) >= expected["worklist_min_length"]

        # Check affected nodes
        affected_ok = True
        if expected.get("affected_nodes_empty"):
            affected_ok = len(affected_nodes) == 0
        elif "affected_nodes_contains" in expected:
            for nid in expected["affected_nodes_contains"]:
                if nid not in affected_nodes:
                    affected_ok = False
                    break
        if "affected_nodes_not_contains" in expected:
            for nid in expected["affected_nodes_not_contains"]:
                if nid in affected_nodes:
                    affected_ok = False
                    break

        # Check summary
        summary_ok = expected["summary_contains"] in summary

        # Check migration required (for legacy)
        migration_ok = True
        if "migration_required" in expected:
            migration_plan = output.get("migration_plan")
            if expected["migration_required"]:
                migration_ok = migration_plan is not None and migration_plan.get("migration_required", False)
            else:
                migration_ok = migration_plan is None or not migration_plan.get("migration_required", False)

        passed = exit_ok and legacy_ok and worklist_ok and affected_ok and summary_ok and migration_ok

        record = {
            "test": pid,
            "description": expected["description"],
            "timestamp": now(),
            "exit_code": exit_code,
            "expected_exit_code": expected["exit_code"],
            "legacy_detected": legacy_detected,
            "worklist_length": len(worklist),
            "affected_nodes": list(affected_nodes.keys()),
            "summary": summary,
            "checks": {
                "exit_code": exit_ok,
                "legacy_detection": legacy_ok,
                "worklist": worklist_ok,
                "affected_nodes": affected_ok,
                "summary": summary_ok,
                "migration": migration_ok,
            },
            "pass": passed,
            "provenance": "VERIFIED",
        }

        with checks_path.open("a", encoding="utf-8") as f:
            f.write(json.dumps(record) + "\n")

        status = "PASS" if passed else "FAIL"
        print(f"{status} {pid}: {expected['description']}")
        if not passed:
            print(f"  exit: {exit_code} (expected {expected['exit_code']})")
            print(f"  legacy: {legacy_detected} (expected {expected['legacy_detected']})")
            print(f"  worklist: {len(worklist)} items")
            print(f"  affected: {list(affected_nodes.keys())}")
            print(f"  summary: {summary}")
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
    run_id = sys.argv[1] if len(sys.argv) > 1 else f"R3-TEST-{int(time.time())}"
    return run_tests(run_id)


if __name__ == "__main__":
    sys.exit(main())