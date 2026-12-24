"""E07 integrated offline candidate harness for V3-P004 / V3-ROAD-005.

Wires the six candidate modules (E01 budget, E02 fidelity, E03 evidence,
E04 resume, E05 hooks, E06 ordinal) into one replayable offline run with
matched controls. Git evidence uses disposable local repositories under
the caller-provided root only; nothing touches a host service, an
external repository or the network. Every measurement is labelled with
its evidence class: 'simulated' (in-memory fixtures), 'local' (disposable
Git repositories) or reported as 'untested-live' (no live claim).

Standard library only. Inputs are never mutated by the modules under
test; this harness writes only inside its own disposable root.
"""

from __future__ import annotations

import hashlib
import subprocess
from pathlib import Path

import budget
import evidence
import fidelity
import hooks
import ordinal
import resume

ATTEMPT = "V3-ROAD-005-E07-ATTEMPT-1"
DRAFT = "draft-e07.bin"
PARENT = "7794ee650e12a24ae681a33494e66c5be3cf0511"
ENROLLED = "refs/heads/v3-evolution-01"
SHA_A = "a" * 40
SHA_B = "b" * 40

# Fixed, bounded unresolved findings carried by the harness; these are
# recorded scope limits, not new discoveries.
UNRESOLVED = (
    "hook object-level ancestry checks need live Git objects; out of "
    "fixture scope (E05 corrected_guard docstring)",
    "fidelity is bounded to the recorded 1024-token cap and the saved "
    "synthetic responses; live compaction is untested; no extrapolation "
    "and no live model access",
    "live model, host scheduler and runtime adoption behaviour are "
    "untested here and remain independently gated",
)


def _git(base, *args, cwd=None):
    done = subprocess.run(
        ["git", "-c", "user.name=e07",
         "-c", "user.email=e07@example.invalid",
         "-c", "commit.gpgsign=false", *args],
        cwd=str(cwd or base), check=True, capture_output=True, text=True)
    return done.stdout


def make_repo(base):
    """Build one disposable local Git fixture; return its paths and bytes.

    The fixture publishes a real two-commit registration: a base state
    with Attempt NONE, then a state-only commit registering ATTEMPT at
    that base SHA, which is the published HEAD.
    """
    base = Path(base)
    base.mkdir(parents=True, exist_ok=True)
    upstream = base / "upstream.git"
    repo = base / "work"
    _git(base, "init", "--bare", "-b", "main", str(upstream))
    _git(base, "init", "-b", "main", str(repo))
    _git(repo, "remote", "add", "origin", str(upstream))
    (repo / "state.md").write_text("# state\nAttempt: NONE\n")
    _git(repo, "add", "state.md")
    _git(repo, "commit", "-m", "Base state")
    parent = _git(repo, "rev-parse", "HEAD").strip()
    (repo / "state.md").write_text(
        "# state\nAttempt: " + ATTEMPT + " registered at " + parent + "\n")
    _git(repo, "add", "state.md")
    _git(repo, "commit", "-m", "Register " + ATTEMPT)
    _git(repo, "push", "-u", "origin", "main")
    draft_bytes = b"e07 attempt draft bytes\n"
    (repo / DRAFT).write_bytes(draft_bytes)
    return {"upstream": str(upstream), "repo": repo,
            "draft_bytes": draft_bytes}


def observation(fx, **overrides):
    """One clean observation matching the disposable fixture."""
    registration = {"attempt": ATTEMPT, "upstream": fx["upstream"],
                    "published": True}
    obs = {
        "attempt": ATTEMPT,
        "effect": resume.CLEAN_EFFECT,
        "retries": 0,
        "summary_ok": True,
        "settled_idle": True,
        "writer_owned": True,
        "exclusive_writer": True,
        "pending": {"tools": 0, "forms": 0, "permissions": 0, "inbox": 0},
        "registration": registration,
        "registrations": [registration],
        "drafts": [DRAFT],
        "receipts": [{"evidence_id": ATTEMPT + "-R1", "name": DRAFT,
                      "sha256": hashlib.sha256(fx["draft_bytes"]).hexdigest(),
                      "completed": True}],
    }
    obs.update(overrides)
    return obs


def verdict(fx, obs=None, **kwargs):
    """Run resume.evaluate against the fixture with one bounded verdict."""
    return resume.evaluate(
        fx["repo"], obs if obs is not None else observation(fx),
        kwargs.get("trusted_remote", fx["upstream"]),
        kwargs.get("branch", "main"),
        kwargs.get("approved_root", fx["repo"]))


def ledger_state(attempt="NONE"):
    """One minimal state text whose Attempt ledger the ordinal validator reads."""
    return ("# CWAL V3 State\nVersion: 3\n## CURRENT\n"
            "Task: V3-P004-EVOLUTION\nMicrotask: E07 x\nAttempt: " + attempt +
            "\nStatus: TASK_IN_PROGRESS\nNext action: Execute E07 only.\n")


def hooks_state(branch="v3-evolution-01"):
    """One minimal state text satisfying the hooks identity gates."""
    task = "V3-P004-EVOLUTION"
    return ("# CWAL V3 evolution state\nVersion: 3\nPackage ID: V3-P004\n"
            "Branch: " + branch + "\nTrusted upstream: origin/" + branch +
            "\nTarget repository: tamzrod/operation_cwal\n"
            "Scope: V3-ROAD-005; significant findings\n"
            "Status: TASK_IN_PROGRESS\n\n## CURRENT\nTask: " + task +
            "\nTask record: workflow/v3/tasks/" + task + ".md\n"
            "Status: IN_PROGRESS\n")


def registration(identity=ATTEMPT, parent=PARENT):
    return "%s registered at %s" % (identity, parent)


def push_line(target=ENROLLED, old=SHA_A, tip=SHA_B):
    return "%s %s %s %s" % (target, tip, target, old)


# --- Scenario measurements -------------------------------------------------
# Each returns {"class": evidence class, ...measured fields}. 'local' means
# a disposable Git repository was exercised; 'simulated' means in-memory or
# synthetic fixtures only. Nothing here claims live behaviour.

def scenario_clean_continuation(fx):
    """E04: a healthy fixture resumes the registered attempt in place."""
    result = verdict(fx)
    return {"class": "local", "decision": result["decision"],
            "reasons": result["reasons"], "attempt": result["attempt"]}


def scenario_interrupted_registration(fx):
    """E04+E06: an unconfirmed effect holds, the draft survives, the
    registration ledger classifies exactly once."""
    before = (fx["repo"] / DRAFT).read_bytes()
    result = verdict(fx, observation(fx, effect="write-unconfirmed"))
    after = (fx["repo"] / DRAFT).read_bytes()
    ledger = ordinal.classify(ledger_state(), ledger_state(registration()),
                              expected_id=ATTEMPT, expected_parent=PARENT)
    return {"class": "local", "decision": result["decision"],
            "reasons": result["reasons"],
            "draft_preserved": before == after == fx["draft_bytes"],
            "ledger_allowed": ledger.allowed, "ledger_code": ledger.code}


def scenario_duplicate_registration(fx):
    """E04+E06: a duplicated registration is held and rejected."""
    reg = observation(fx)["registration"]
    result = verdict(fx, observation(fx, registrations=[reg, dict(reg)]))
    dup = ordinal.classify(ledger_state(),
                           ledger_state(registration() + "; " + registration()))
    return {"class": "local", "decision": result["decision"],
            "reasons": result["reasons"],
            "ordinal_allowed": dup.allowed, "ordinal_code": dup.code}


def scenario_retry_exhaustion(fx):
    """E04: reaching MAX_RETRIES holds; one retry below it resumes."""
    held = verdict(fx, observation(fx, retries=resume.MAX_RETRIES))
    control = verdict(fx, observation(fx, retries=resume.MAX_RETRIES - 1))
    return {"class": "local", "decision": held["decision"],
            "reasons": held["reasons"], "control": control["decision"]}


def scenario_unpublished_tip(fx):
    """E04: a local-only commit is not an exact publication and holds."""
    (fx["repo"] / "extra.md").write_text("local only\n")
    _git(fx["repo"], "add", "extra.md")
    _git(fx["repo"], "commit", "-m", "unpublished work")
    result = verdict(fx)
    return {"class": "local", "decision": result["decision"],
            "reasons": result["reasons"],
            "head_ahead": result["head"] != result["remote_sha"]}


def scenario_stale_evidence(base):
    """E03: a source changed after digest recording fails 'stale digest'."""
    base = Path(base)
    base.mkdir(parents=True, exist_ok=True)
    path = base / "ledger.txt"
    body = b"diff --git a/x b/x\n+attempt E07-1 recorded\n"
    path.write_bytes(body)
    digest = evidence.source_digest(path)
    path.write_bytes(body + b"+changed after recording\n")
    try:
        evidence.fetch_evidence(path, "E07-1", expected_sha256=digest)
        stale = None
    except evidence.EvidenceError as exc:
        stale = str(exc)
    refreshed = evidence.fetch_evidence(
        path, "E07-1", expected_sha256=evidence.source_digest(path))
    return {"class": "simulated", "stale_message": stale,
            "refreshed_ok": refreshed["source_sha256"] ==
            evidence.source_digest(path),
            "bounded": refreshed["encoded_bytes"] <= evidence.MAX_RESPONSE_BYTES}


def scenario_long_single_line(base):
    """E03: one >60KiB line with the ID straddling the chunk boundary."""
    base = Path(base)
    base.mkdir(parents=True, exist_ok=True)
    data = b"x" * 65531 + b" E07-1" + b" y" * 2048
    path = base / "huge-line.txt"
    path.write_bytes(data)
    result = evidence.fetch_evidence(path, "E07-1")
    return {"class": "simulated", "offset": result["offset"],
            "bounded": result["encoded_bytes"] <= evidence.MAX_RESPONSE_BYTES,
            "digest_ok": result["source_sha256"] ==
            hashlib.sha256(data).hexdigest()}


def scenario_wrong_targets():
    """E05: before (old guard) vs after (corrected guard) on one input set."""
    enrolled = hooks.enrolled_ref(hooks_state())
    rows = hooks.compare([push_line(target="refs/heads/main"),
                          push_line(old=hooks.ZERO),
                          push_line()], enrolled)
    return {"class": "simulated",
            "rows": [[line, old, fixed] for line, old, fixed in rows]}


def scenario_rollback_proof(base):
    """E05: install -> upgrade -> rollback restores the snapshot byte-exactly."""
    base = Path(base)
    hooks_dir = base / "hooks"
    hooks_dir.mkdir(parents=True)
    root = base / "root"
    root.mkdir()
    created = hooks.install(hooks_dir, root, "v3-evolution-01")
    before = {name: (hooks_dir / name).read_bytes() for name in hooks.MANAGED}
    new_root = base / "new"
    new_root.mkdir()
    _backed, written = hooks.upgrade(hooks_dir, new_root, "v3-evolution-01")
    after = {name: (hooks_dir / name).read_bytes() for name in hooks.MANAGED}
    hooks.rollback(hooks_dir)
    restored = {name: (hooks_dir / name).read_bytes() for name in hooks.MANAGED}
    return {"class": "simulated", "installed": list(created),
            "upgraded": list(written), "changed": before != after,
            "byte_exact": restored == before,
            "backup_removed": not (hooks_dir / hooks.BACKUP_DIR).exists()}


def scenario_no_published_attempt(fx):
    """E08: a published Attempt NONE tip cannot resume a registration."""
    (fx["repo"] / "state.md").write_text("# state\nAttempt: NONE\n")
    _git(fx["repo"], "add", "state.md")
    _git(fx["repo"], "commit", "-m", "Empty attempt")
    _git(fx["repo"], "push", "origin", "main")
    result = verdict(fx)
    return {"class": "local", "decision": result["decision"],
            "reasons": result["reasons"]}


def scenario_unrelated_tip(fx):
    """E08: an unrelated published tip is not a registration and holds."""
    (fx["repo"] / "extra.md").write_text("unrelated\n")
    _git(fx["repo"], "add", "extra.md")
    _git(fx["repo"], "commit", "-m", "Unrelated change")
    _git(fx["repo"], "push", "origin", "main")
    result = verdict(fx)
    return {"class": "local", "decision": result["decision"],
            "reasons": result["reasons"]}


def scenario_preserve_later_edit(base):
    """E09: a local edit after upgrade survives a refused rollback."""
    base = Path(base)
    hooks_dir = base / "hooks"
    hooks_dir.mkdir(parents=True)
    root = base / "root"
    root.mkdir()
    hooks.install(hooks_dir, root, "v3-evolution-01")
    new_root = base / "new"
    new_root.mkdir()
    hooks.upgrade(hooks_dir, new_root, "v3-evolution-01")
    edited = b"new local edits"
    (hooks_dir / "pre-push").write_bytes(edited)
    before = {str(path.relative_to(hooks_dir)): path.read_bytes()
              for path in sorted(hooks_dir.rglob("*")) if path.is_file()}
    refused = False
    try:
        hooks.rollback(hooks_dir)
    except hooks.HooksError:
        refused = True
    after = {str(path.relative_to(hooks_dir)): path.read_bytes()
             for path in sorted(hooks_dir.rglob("*")) if path.is_file()}
    return {"class": "simulated", "refused": refused,
            "edit_preserved": (hooks_dir / "pre-push").read_bytes() == edited,
            "all_files_identical": before == after}


def _ledger_outcome(attempt):
    """One bounded ledger outcome for the malformed-ledger scenario."""
    try:
        outcome = ordinal.classify(
            ledger_state(), ledger_state(attempt),
            expected_id=ATTEMPT, expected_parent=PARENT)
        return {"allowed": outcome.allowed, "code": outcome.code}
    except ordinal.OrdinalError as exc:
        return {"allowed": False, "code": exc.code}


def scenario_malformed_ledger():
    """E10: suffix-Z and malformed-unit registrations are rejected."""
    return {"class": "simulated",
            "parent_suffix": _ledger_outcome(registration() + "Z"),
            "malformed_unit": _ledger_outcome(
                registration().replace("E07", "E-07")),
            "exact_control": _ledger_outcome(registration())}


def scenario_response_boundary(base):
    """E11: the boundary trio 866/867/868 fits the exact response bound."""
    base = Path(base)
    base.mkdir(parents=True, exist_ok=True)
    rows = []
    for n in (866, 867, 868):
        data = b"E07-1 " + b"x" * n
        path = base / ("boundary-%d.txt" % n)
        path.write_bytes(data)
        out = evidence.fetch_evidence(
            path, "E07-1",
            expected_sha256=hashlib.sha256(data).hexdigest(), radius=256)
        wire = evidence._wire(out)
        rows.append({"n": n, "encoded_bytes": out["encoded_bytes"],
                     "wire_bytes": len(wire), "offset": out["offset"],
                     "bounded": len(wire) <= evidence.MAX_RESPONSE_BYTES,
                     "match": out["excerpt"].startswith("E07-1")})
    return {"class": "simulated", "rows": rows}


def _sample(fixture, sha, mode, finish):
    return {"fixture": fixture, "request_sha256": sha, "mode": mode,
            "finish": finish,
            "usage": {"prompt_tokens": 10, "completion_tokens": 20,
                      "total_tokens": 30,
                      "completion_tokens_details": {"reasoning_tokens": 5}},
            "reasoning_present": mode == "default", "content": "fixture body"}


def scenario_compaction_masked():
    """E02: a failed compaction whose sibling claims idle success is refused."""
    shas = {name: format(index, "064x")
            for index, name in enumerate(sorted(fidelity.EXPECTED_EFFECT))}
    samples = []
    for name, sha in shas.items():
        samples.append(_sample(name, sha, "default",
                               "length" if name == "clean" else "stop"))
        samples.append(_sample(name, sha, "none", "stop"))
    try:
        fidelity.evaluate(samples)
        masked = None
    except fidelity.FidelityError as exc:
        masked = str(exc)
    for sample in samples:
        if sample["fixture"] == "clean":
            sample["finish"] = "length"
    try:
        fidelity.evaluate(samples)
        every = None
    except fidelity.FidelityError as exc:
        every = str(exc)
    return {"class": "simulated", "masked_message": masked,
            "every_mode_message": every}


def scenario_strict_fidelity():
    """E02: the recorded baseline samples pass strict validation offline."""
    report = fidelity.evaluate(fidelity.load_samples()["samples"])
    return {"class": "simulated", "cap": report["cap"],
            "samples": report["samples"], "pairs": report["pairs"],
            "literal_matches": report["literal_matches"],
            "normalized_matches": report["normalized_matches"],
            "note": report["note"]}


def scenario_budget():
    """E01: publication is reserved first; slices close only at durable
    boundaries; an unfundable phase is refused instead of oversized."""
    phases = [{"name": "p%d" % i, "durable": (i % 2) == 0, "cost": 40}
              for i in range(6)]
    slices = budget.plan(phases, 200)
    names = [name for group in slices for name in group]
    fits = all(budget.PUBLICATION_COST + sum(
        phase["cost"] for phase in phases if phase["name"] in group) <= 200
        for group in slices)
    boundary = [{"name": "a", "durable": True, "cost": 40},
                {"name": "b", "durable": False, "cost": 40},
                {"name": "c", "durable": False, "cost": 40}]
    try:
        budget.plan(boundary, 150)
        boundary_error = None
    except budget.RecoveryError as exc:
        boundary_error = str(exc)
    try:
        budget.reserve(100, 101)
        exhausted = False
    except budget.RecoveryError:
        exhausted = True
    return {"class": "simulated", "slices": slices,
            "all_phases_once": names == [phase["name"] for phase in phases],
            "slices_fit": fits, "boundary_error": boundary_error,
            "reserve_exhausted": exhausted}


def run_all(root):
    """Run every scenario under one disposable root and assemble the report.

    The root must be a disposable directory owned by the caller; this
    function writes only inside it. The report labels every measurement
    with its evidence class and never claims live behaviour.
    """
    root = Path(root)
    root.mkdir(parents=True, exist_ok=True)
    sim = root / "sim"
    sim.mkdir(exist_ok=True)
    report = {"attempt": ATTEMPT,
              "unresolved_findings": list(UNRESOLVED),
              "live_behavior": ("untested-live: no live model, host service, "
                                "scheduler or external repository accessed")}
    report["clean_continuation"] = scenario_clean_continuation(
        make_repo(root / "clean"))
    report["interrupted_registration"] = scenario_interrupted_registration(
        make_repo(root / "interrupted"))
    report["duplicate_registration"] = scenario_duplicate_registration(
        make_repo(root / "duplicate"))
    report["retry_exhaustion"] = scenario_retry_exhaustion(
        make_repo(root / "retries"))
    report["unpublished_tip"] = scenario_unpublished_tip(
        make_repo(root / "tip"))
    report["stale_evidence"] = scenario_stale_evidence(sim / "stale")
    report["long_single_line"] = scenario_long_single_line(sim / "huge")
    report["wrong_targets"] = scenario_wrong_targets()
    report["rollback_proof"] = scenario_rollback_proof(sim / "hooks")
    report["compaction_masked"] = scenario_compaction_masked()
    report["strict_fidelity"] = scenario_strict_fidelity()
    report["budget"] = scenario_budget()
    report["no_published_attempt"] = scenario_no_published_attempt(
        make_repo(root / "no-pub"))
    report["unrelated_tip"] = scenario_unrelated_tip(
        make_repo(root / "unrelated"))
    report["preserve_later_edit"] = scenario_preserve_later_edit(
        sim / "edit")
    report["malformed_ledger"] = scenario_malformed_ledger()
    report["response_boundary"] = scenario_response_boundary(
        sim / "boundary")
    report["invariants"] = {
        "no_lost_work": (report["interrupted_registration"]["draft_preserved"]
                         and report["budget"]["all_phases_once"]),
        "no_duplicate_registration": (
            not report["duplicate_registration"]["ordinal_allowed"]
            and "duplicate attempt registration"
            in report["duplicate_registration"]["reasons"]),
        "no_unverified_publication": (
            report["stale_evidence"]["stale_message"] == "stale digest"
            and report["unpublished_tip"]["decision"] == "hold"
            and any(row[2] == "reject:StaleBaselineError"
                    for row in report["wrong_targets"]["rows"])),
        "no_unsafe_resume": (
            report["no_published_attempt"]["decision"] == "hold"
            and report["unrelated_tip"]["decision"] == "hold"),
        "malformed_ledger_rejected": (
            not report["malformed_ledger"]["parent_suffix"]["allowed"]
            and not report["malformed_ledger"]["malformed_unit"]["allowed"]
            and report["malformed_ledger"]["exact_control"]["allowed"]),
        "evidence_within_bound": all(
            row["bounded"] and row["offset"] == 0 and row["match"]
            for row in report["response_boundary"]["rows"]),
    }
    return report