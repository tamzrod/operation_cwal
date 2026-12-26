"""E46 offline arena matched experiments: deterministic trial manifests.

Generates and verifies matched Champion/Kestrel trial manifests. Every
task pair carries equal unseen task digest, model revision, limits,
permissions, evaluator, context and environment; the independent Raw
continuous track is tracked separately with a matched fresh control so
session strategy can be isolated. Workspaces are distinct and clean,
policy identities are independently pinned per side, order rotations are
balanced and seeds are persisted.

Verification detects drift on resume, leaked briefs, missing evidence,
mismatched budgets, altered manifests, duplicate or incomplete cells,
workspace/policy collisions and unbalanced rotations, and reports
comparability and confounds only. No live trials, no winner claims.

JSON-compatible API (standard library only, offline)::

    MANIFEST_ID, SIDES, CONTROL, TRACKS        vocabulary constants
    MATCHED_FIELDS, REQUIRED_CELL_KEYS         structural vocabularies
    ExperimentError                            malformed spec/manifest
    generate(spec)                             build the trial manifest
    manifest_digest(manifest)                  canonical content hash
    attach_evidence(manifest, evidence)        bind receipts to cells
    verify(manifest)                           findings/comparability report
    resume(manifest, resumed)                  drift detection on resume

``generate`` spec keys: ``tasks`` (each with ``task``, ``digest`` and
every MATCHED_FIELDS entry plus ``seed``), ``rotations`` (even, >= 2),
``workspaces`` (distinct), ``policies`` (champion/kestrel pinned,
distinct) and optional ``briefs`` {task: text}. ``verify`` report keys
always include ``titles: []`` and ``live_trials: False``.
"""
import hashlib
import json

MANIFEST_ID = "v3-nightshift-arena-experiments-e46"
SIDES = ("champion", "kestrel")
CONTROL = "control"
TRACKS = ("task", "raw_continuous")
MATCHED_FIELDS = ("task_digest", "model_revision", "limits",
                  "permissions", "evaluator", "context", "environment")
REQUIRED_CELL_KEYS = ("cell_id", "task", "side", "track", "rotation",
                      "order", "seed", "workspace", "policy", "matched",
                      "limits", "evidence")
CONFOUND_PREFIXES = ("workspace-collision", "policy-", "unbalanced-",
                     "digest-reuse")


class ExperimentError(ValueError):
    """Malformed spec or manifest."""


def _canonical(value):
    return json.dumps(value, sort_keys=True, separators=(",", ":"),
                      default=str)


def manifest_digest(manifest):
    """Deterministic content hash; the ``digest`` field is excluded."""
    body = {k: v for k, v in manifest.items() if k != "digest"}
    return hashlib.sha256(_canonical(body).encode("utf-8")).hexdigest()


def _matched_of(task):
    missing = [f for f in MATCHED_FIELDS if task.get(f) in (None, "")]
    if missing:
        raise ExperimentError("task %s missing matched fields: %s"
                              % (task.get("task"), missing))
    return {f: task[f] for f in MATCHED_FIELDS}


def generate(spec):
    """Build a balanced matched trial manifest from a deterministic spec."""
    tasks = spec.get("tasks")
    if not isinstance(tasks, list) or not tasks:
        raise ExperimentError("spec needs a non-empty tasks list")
    rotations = spec.get("rotations", 2)
    if not isinstance(rotations, int) or rotations < 2 or rotations % 2:
        raise ExperimentError("rotations must be an even integer >= 2")
    workspaces = list(spec.get("workspaces") or ())
    if not workspaces or len(set(workspaces)) != len(workspaces):
        raise ExperimentError("workspaces must be a non-empty distinct list")
    policies = dict(spec.get("policies") or {})
    pins = [policies.get(s) for s in SIDES]
    control_pin = policies.get(CONTROL)
    if not all(pins) or not control_pin:
        raise ExperimentError("every side needs an independently pinned "
                              "policy identity")
    if len(set(pins + [control_pin])) != 3:
        raise ExperimentError("policy identities must be pairwise distinct")
    briefs = dict(spec.get("briefs") or {})
    seen_tasks, seen_digests, table = set(), {}, {}
    for task in tasks:
        name = task.get("task")
        if not name or name in seen_tasks:
            raise ExperimentError("duplicate or unnamed task")
        seen_tasks.add(name)
        if task.get("seed") is None:
            raise ExperimentError("task %s needs a persisted seed" % name)
        matched = _matched_of(task)
        fp = matched["task_digest"]
        if fp in seen_digests:
            raise ExperimentError("task digest reused across tasks: %s" % fp)
        seen_digests[fp] = name
        table[name] = matched
    cells, seeds = [], {}

    def add(name, side, track, rotation, order, matched, limits):
        cell_id = "%s-r%d-%s-%s" % (name, rotation, side, track)
        cells.append({"cell_id": cell_id, "task": name, "side": side,
                      "track": track, "rotation": rotation,
                      "order": list(order), "seed": seeds[name],
                      "workspace": None, "policy": policies.get(side),
                      "matched": dict(matched), "limits": dict(limits),
                      "evidence": []})

    for task in tasks:
        name = task.get("task")
        matched = table[name]
        seeds[name] = task.get("seed")
        for rotation in range(rotations):
            order = SIDES if rotation % 2 == 0 else tuple(reversed(SIDES))
            for side in order:
                add(name, side, "task", rotation, order, matched,
                    matched["limits"])
        for side in SIDES:  # independent Raw continuous track
            add(name, side, "raw_continuous", 0, (side,), matched,
                matched["limits"])
        add(name, CONTROL, "raw_continuous", 0, (CONTROL,), matched,
            matched["limits"])  # matched fresh control
    if len(workspaces) < len(cells):
        raise ExperimentError("need one distinct clean workspace per cell")
    for cell, workspace in zip(cells, workspaces):
        cell["workspace"] = workspace
    manifest = {"manifest": MANIFEST_ID, "tasks": table, "seeds": seeds,
                "rotations": rotations, "briefs": briefs, "cells": cells,
                "counts": {"cells": len(cells), "tasks": len(tasks),
                           "rotations": rotations}}
    manifest["digest"] = manifest_digest(manifest)
    return manifest


def attach_evidence(manifest, evidence):
    """Bind receipts ({cell_id: [receipt, ...]}) to cells; returns manifest."""
    known = {c["cell_id"]: c for c in manifest["cells"]}
    for cell_id, receipts in (evidence or {}).items():
        if cell_id not in known:
            raise ExperimentError("unknown cell: %s" % cell_id)
        known[cell_id]["evidence"] = list(receipts)
    manifest["digest"] = manifest_digest(manifest)
    return manifest


def _structural(manifest):
    findings = []
    cells = manifest.get("cells")
    if not isinstance(cells, list):
        raise ExperimentError("manifest needs a cells list")
    tasks = manifest.get("tasks") or {}
    seen_ids, seen_wsp, seen_pol = set(), {}, {}
    digest_owner = {}
    for cell in cells:
        if not isinstance(cell, dict):
            findings.append("malformed-cell")
            continue
        missing = [k for k in REQUIRED_CELL_KEYS if k not in cell]
        if missing:
            findings.append("incomplete-cell:%s" % cell.get("cell_id"))
            continue
        cell_id = cell["cell_id"]
        if cell_id in seen_ids:
            findings.append("duplicate-cell:%s" % cell_id)
        seen_ids.add(cell_id)
        wsp = cell["workspace"]
        if wsp in seen_wsp:
            findings.append("workspace-collision:%s" % wsp)
        seen_wsp[wsp] = cell_id
        pol = cell["policy"]
        if pol in (None, ""):
            findings.append("policy-not-pinned:%s" % cell_id)
        elif pol in seen_pol and seen_pol[pol] != cell["side"]:
            findings.append("policy-collision:%s" % pol)
        seen_pol[pol] = cell["side"]
        task = tasks.get(cell["task"])
        if task is None:
            findings.append("unknown-task:%s" % cell_id)
            continue
        fp = cell["matched"].get("task_digest")
        if fp in digest_owner and digest_owner[fp] != cell["task"]:
            findings.append("digest-reuse:%s" % fp)
        digest_owner[fp] = cell["task"]
        for field in MATCHED_FIELDS:
            if cell["matched"].get(field) != task.get(field):
                findings.append("matched-mismatch:%s:%s"
                                % (cell_id, field))
        if cell["limits"] != task.get("limits"):
            findings.append("budget-mismatch:%s" % cell_id)
        if cell["seed"] != (manifest.get("seeds") or {}).get(cell["task"]):
            findings.append("seed-mismatch:%s" % cell_id)
    return findings


def _rotations(manifest):
    findings = []
    per_task = {}
    for cell in manifest["cells"]:
        if cell.get("track") != "task" or "order" not in cell:
            continue
        per_task.setdefault(cell["task"], {}).setdefault(
            cell["rotation"], cell["order"])
    for name, rounds in per_task.items():
        firsts = {}
        for order in rounds.values():
            if not order:
                findings.append("unbalanced-rotations:%s" % name)
                continue
            firsts[order[0]] = firsts.get(order[0], 0) + 1
        values = sorted(firsts.values())
        if len(set(values)) != 1 or values[0] * 2 != len(rounds):
            findings.append("unbalanced-rotations:%s" % name)
    return findings


def _evidence_findings(manifest):
    findings = []
    briefs = manifest.get("briefs") or {}
    for cell in manifest["cells"]:
        receipts = cell.get("evidence") or []
        if not receipts:
            findings.append("missing-evidence:%s" % cell["cell_id"])
        brief = briefs.get(cell.get("task"))
        for receipt in receipts:
            text = receipt if isinstance(receipt, str) else _canonical(receipt)
            if brief and str(brief) in text:
                findings.append("leaked-brief:%s" % cell["cell_id"])
    return findings


def verify(manifest):
    """Report findings, comparability and confounds; never a winner."""
    if not isinstance(manifest, dict):
        raise ExperimentError("manifest must be a dict")
    digest_ok = manifest.get("digest") == manifest_digest(manifest)
    findings = [] if digest_ok else ["tampered-manifest"]
    if isinstance(manifest.get("cells"), list):
        findings += _structural(manifest)
        findings += _rotations(manifest)
        findings += _evidence_findings(manifest)
    tasks = manifest.get("tasks") or {}
    comparable = {name: all(tasks[name].get(f) not in (None, "")
                            for f in MATCHED_FIELDS) for name in tasks}
    confounds = sorted(f for f in findings
                       if f.startswith(CONFOUND_PREFIXES))
    findings = sorted(set(findings))
    return {"manifest": MANIFEST_ID, "digest_ok": digest_ok,
            "findings": findings, "confounds": confounds,
            "comparability": {"fields": list(MATCHED_FIELDS),
                              "tasks": comparable,
                              "all": all(comparable.values()) if comparable
                              else False},
            "counts": {"findings": len(findings),
                       "confounds": len(confounds)},
            "titles": [], "live_trials": False}


def resume(manifest, resumed):
    """Detect drift between a persisted manifest and a resumed candidate."""
    findings = []
    if not isinstance(resumed, dict) or resumed.get("digest") != \
            manifest.get("digest"):
        findings.append("drift:manifest")
        return {"resumable": False, "findings": findings}
    original = {c["cell_id"]: c for c in manifest["cells"]}
    for cell in resumed.get("cells") or ():
        prior = original.get(cell.get("cell_id"))
        if prior is None:
            findings.append("drift:unknown-cell:%s" % cell.get("cell_id"))
            continue
        for field in ("seed", "order", "workspace", "policy", "matched"):
            if cell.get(field) != prior.get(field):
                findings.append("drift:%s:%s" % (cell["cell_id"], field))
    for cell_id in original:
        if cell_id not in {c.get("cell_id") for c in resumed.get("cells") or ()}:
            findings.append("drift:lost-cell:%s" % cell_id)
    return {"resumable": not findings, "findings": sorted(findings)}
