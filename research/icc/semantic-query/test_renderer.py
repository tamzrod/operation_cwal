#!/usr/bin/env python3
"""R5 — Renderer test suite.

Tests on-demand representation rendering across all formats.
Expected outcomes documented before tests run.
Python 3 stdlib + Git only. No LLM required.

Usage:
    python3 test_renderer.py [run-id]
"""
import json
import pathlib
import subprocess
import sys
import time

ROOT = pathlib.Path(__file__).resolve().parent / ".local"
RENDERER = pathlib.Path(__file__).resolve().parent / "renderer.py"


def now():
    import datetime
    return datetime.datetime.now(datetime.timezone.utc).isoformat()


def run_renderer(repo_path, node_id, fmt, budget=None):
    """Run renderer and return (exit_code, parsed_output)."""
    cmd = [sys.executable, str(RENDERER), str(repo_path), node_id, "--format", fmt, "--json"]
    if budget:
        cmd.extend(["--budget", str(budget)])
    result = subprocess.run(cmd, capture_output=True, text=True)
    try:
        output = json.loads(result.stdout)
    except json.JSONDecodeError:
        output = {"raw": result.stdout, "stderr": result.stderr}
    return result.returncode, output


def create_test_repo(p):
    """Create a test repo with V2 ICC structure including constraints and uncertainties."""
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

    # Node with constraints and uncertainties
    alpha_content = """# alpha-node

Alpha value is 1. This is the alpha node.

## Constraints

- MUST preserve exact config values
- NEVER modify source files without authorization

## Details

More info about alpha. TODO: verify against production config.
UNRESOLVED: whether beta depends on alpha.

## Code Example

```python
config = {"retry": 3}
```
"""

    beta_content = """# beta-node

Beta value is 2. This is the beta node.

## Constraints

- SHOULD NOT change timeout without review

## Details

More info about beta. TBD: integration with alpha.
"""

    nodes = []
    for ident, parent, children, sources, content in [
        ("root", None, ["alpha-node", "beta-node"], [],
         "# root\n\nRoot node. Navigate to children for details.\n"),
        ("alpha-node", "root", [], ["src/alpha.cfg"], alpha_content),
        ("beta-node", "root", [], ["src/beta.cfg"], beta_content),
    ]:
        file = f"ICC/context/{ident}.md"
        (icc_dir / "context" / f"{ident}.md").write_text(content)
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
# Test cases
# ---------------------------------------------------------------------------

def test_english_format(repo):
    """R1: English prose format."""
    exit_code, output = run_renderer(repo, "alpha-node", "english")
    content = output.get("content", "")
    return {
        "test": "R1",
        "description": "English prose format",
        "exit_code": exit_code,
        "expected_exit_code": 0,
        "checks": {
            "exit_code": exit_code == 0,
            "has_content": len(content) > 0,
            "has_sources": len(output.get("sources", [])) > 0,
            "has_constraints": len(output.get("constraints", [])) > 0,
        },
        "pass": exit_code == 0 and len(content) > 0,
    }


def test_structured_format(repo):
    """R2: Structured English format."""
    exit_code, output = run_renderer(repo, "alpha-node", "structured")
    fields = output.get("fields", {})
    return {
        "test": "R2",
        "description": "Structured English format",
        "exit_code": exit_code,
        "expected_exit_code": 0,
        "checks": {
            "exit_code": exit_code == 0,
            "has_fields": len(fields) > 0,
            "has_id": fields.get("id") == "alpha-node",
            "has_constraints": len(output.get("constraints", [])) > 0,
        },
        "pass": exit_code == 0 and len(fields) > 0,
    }


def test_markdown_format(repo):
    """R3: Markdown format with metadata."""
    exit_code, output = run_renderer(repo, "alpha-node", "markdown")
    content = output.get("content", "")
    return {
        "test": "R3",
        "description": "Markdown format",
        "exit_code": exit_code,
        "expected_exit_code": 0,
        "checks": {
            "exit_code": exit_code == 0,
            "has_metadata": "## Metadata" in content,
            "has_constraints_section": "## Constraints" in content,
            "preserves_code": "```python" in content,
        },
        "pass": exit_code == 0 and "## Metadata" in content,
    }


def test_json_format(repo):
    """R4: JSON format."""
    exit_code, output = run_renderer(repo, "alpha-node", "json")
    data = output.get("data", {})
    return {
        "test": "R4",
        "description": "JSON format",
        "exit_code": exit_code,
        "expected_exit_code": 0,
        "checks": {
            "exit_code": exit_code == 0,
            "has_data": len(data) > 0,
            "has_content": data.get("content") is not None,
            "has_state": "state" in data,
        },
        "pass": exit_code == 0 and len(data) > 0,
    }


def test_relationships_format(repo):
    """R5: Relationship notation format."""
    exit_code, output = run_renderer(repo, "alpha-node", "relationships")
    relations = output.get("relations", [])
    return {
        "test": "R5",
        "description": "Relationship notation format",
        "exit_code": exit_code,
        "expected_exit_code": 0,
        "checks": {
            "exit_code": exit_code == 0,
            "has_relations": len(relations) > 0,
            "has_parent_rel": any("child_of" in r for r in relations),
            "has_source_rel": any("depends_on" in r for r in relations),
        },
        "pass": exit_code == 0 and len(relations) > 0,
    }


def test_mixed_format(repo):
    """R6: Mixed format with all sections."""
    exit_code, output = run_renderer(repo, "alpha-node", "mixed")
    sections = output.get("sections", {})
    return {
        "test": "R6",
        "description": "Mixed format",
        "exit_code": exit_code,
        "expected_exit_code": 0,
        "checks": {
            "exit_code": exit_code == 0,
            "has_english": sections.get("english") is not None,
            "has_structured": sections.get("structured_fields") is not None,
            "has_markdown": sections.get("markdown") is not None,
            "has_json": sections.get("json_data") is not None,
            "has_relationships": sections.get("relationships") is not None,
        },
        "pass": exit_code == 0 and len(sections) == 5,
    }


def test_constraints_preserved(repo):
    """R7: Constraints preserved across formats."""
    # Check english format
    _, eng = run_renderer(repo, "alpha-node", "english")
    eng_constraints = eng.get("constraints", [])

    # Check structured format
    _, stru = run_renderer(repo, "alpha-node", "structured")
    stru_constraints = stru.get("constraints", [])

    # Check markdown format (should have Constraints section)
    _, md = run_renderer(repo, "alpha-node", "markdown")
    md_content = md.get("content", "")

    return {
        "test": "R7",
        "description": "Constraints preserved across formats",
        "exit_code": 0,
        "expected_exit_code": 0,
        "checks": {
            "english_has_constraints": len(eng_constraints) > 0,
            "structured_has_constraints": len(stru_constraints) > 0,
            "markdown_has_constraints_section": "## Constraints" in md_content,
            "constraints_consistent": len(eng_constraints) == len(stru_constraints),
        },
        "pass": (len(eng_constraints) > 0 and len(stru_constraints) > 0
                 and "## Constraints" in md_content),
    }


def test_uncertainty_preserved(repo):
    """R8: Uncertainty markers retained."""
    _, eng = run_renderer(repo, "alpha-node", "english")
    uncertainties = eng.get("uncertainties", [])

    return {
        "test": "R8",
        "description": "Uncertainty markers retained",
        "exit_code": 0,
        "expected_exit_code": 0,
        "checks": {
            "has_uncertainties": len(uncertainties) > 0,
            "has_todo": any("TODO" in u.upper() for u in uncertainties),
            "has_unresolved": any("UNRESOLVED" in u.upper() for u in uncertainties),
        },
        "pass": len(uncertainties) > 0,
    }


def test_source_references(repo):
    """R9: Source references included."""
    _, eng = run_renderer(repo, "alpha-node", "english")
    sources = eng.get("sources", [])

    return {
        "test": "R9",
        "description": "Source references included",
        "exit_code": 0,
        "expected_exit_code": 0,
        "checks": {
            "has_sources": len(sources) > 0,
            "source_path_correct": "src/alpha.cfg" in sources,
        },
        "pass": len(sources) > 0 and "src/alpha.cfg" in sources,
    }


def test_exact_code_preserved(repo):
    """R10: Exact code preserved."""
    _, md = run_renderer(repo, "alpha-node", "markdown")
    content = md.get("content", "")

    return {
        "test": "R10",
        "description": "Exact code preserved",
        "exit_code": 0,
        "expected_exit_code": 0,
        "checks": {
            "has_code_block": "```python" in content,
            "code_content_preserved": '"retry": 3' in content,
        },
        "pass": "```python" in content and '"retry": 3' in content,
    }


def test_budget_exceeded(repo):
    """R11: Budget exceeded triggers explicit failure."""
    exit_code, output = run_renderer(repo, "alpha-node", "mixed", budget=10)

    return {
        "test": "R11",
        "description": "Budget exceeded triggers explicit failure",
        "exit_code": exit_code,
        "expected_exit_code": 1,
        "checks": {
            "exit_code": exit_code == 1,
            "error_budget_exceeded": output.get("error") == "budget_exceeded",
            "has_message": "message" in output,
            "no_silent_truncation": output.get("actual_size", 0) > 10,
        },
        "pass": exit_code == 1 and output.get("error") == "budget_exceeded",
    }


def test_no_persistent_duplicate(repo):
    """R12: No persistent compiled duplicate created."""
    # Run renderer twice and check no new files created in repo
    import hashlib

    def hash_dir(d):
        h = hashlib.sha256()
        for f in sorted(d.rglob("*")):
            if f.is_file():
                h.update(str(f.relative_to(d)).encode())
                h.update(f.read_bytes())
        return h.hexdigest()

    before = hash_dir(repo)

    run_renderer(repo, "alpha-node", "markdown")
    run_renderer(repo, "alpha-node", "json")

    after = hash_dir(repo)

    return {
        "test": "R12",
        "description": "No persistent compiled duplicate",
        "exit_code": 0,
        "expected_exit_code": 0,
        "checks": {
            "repo_unchanged": before == after,
        },
        "pass": before == after,
    }


# ---------------------------------------------------------------------------
# Test runner
# ---------------------------------------------------------------------------

def run_tests(run_id):
    """Run all renderer tests and record results."""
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
        test_english_format,
        test_structured_format,
        test_markdown_format,
        test_json_format,
        test_relationships_format,
        test_mixed_format,
        test_constraints_preserved,
        test_uncertainty_preserved,
        test_source_references,
        test_exact_code_preserved,
        test_budget_exceeded,
        test_no_persistent_duplicate,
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
    run_id = sys.argv[1] if len(sys.argv) > 1 else f"R5-TEST-{int(time.time())}"
    return run_tests(run_id)


if __name__ == "__main__":
    sys.exit(main())