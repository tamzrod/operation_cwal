#!/usr/bin/env python3
"""Explicit V2 to V3 governance migration (V3-P002-M05).

Migrates an unfinished V2 package in a target repository to V3 governance:
the unfinished CURRENT task record, failure lineage, ICC provenance and
recorded permissions (execution mode, authority and scope text) are carried
into a new workflow/v3 state while the frozen workflow/v2 tree is preserved
byte-for-byte and never modified. Migration is a distinct, explicitly
authorized operation; it is never a side effect of bundle install/update
(M04) and never runs silently.

Contract (identical fail-closed shape to M03/M04): exit 2 with "REJECTED: ..."
on stderr; the target is untouched on missing/ambiguous or foreign state,
completed packages, pre-existing V3 state, dirty checkouts and unresolved
interrupted migrations. Nothing is dropped or silently rewritten: every V2
header field and section is carried verbatim except the two explicit,
recorded transformations (Version 2 -> 3, Checkpoint n -> n+1) and the task
record path rewrite (the original path is recorded alongside).

Managed state inside the target repository:
  .cwal/migration.json     completion record (source sha256, created files,
                           preserved permissions, ICC provenance)
  .cwal/migration/<seq>/   pre-migration backup manifest (created paths were
                           absent; V2 source sha256); consumed by rollback

Test-only fault injection hook: CWAL_MIGRATE_TEST_FAIL_AFTER=<n> raises a
simulated I/O failure after n applied writes during apply, exercising the
restore path. Not part of the operational contract.

Usage:
  migrate.py plan     --target <repo>   # dry-run; reports the exact plan
  migrate.py apply    --target <repo>   # backup, then migrate
  migrate.py rollback --target <repo>   # restore the pre-migration state
"""

import argparse
import hashlib
import json
import os
import re
import shutil
import sys
from datetime import datetime, timezone
from pathlib import Path

sys.path.insert(0, str(Path(__file__).resolve().parent))
import render  # M03 reference renderer: fail-closed reject/git helpers

V2_STATE_REL = "workflow/v2/state.md"
V3_STATE_REL = "workflow/v3/state.md"
MIG_RECORD_REL = ".cwal/migration.json"
MIG_BACKUP_REL = ".cwal/migration"
RECORD_VERSION = 1
UNFINISHED_STATUSES = ("IN_PROGRESS", "PENDING_REGISTRATION")
FIELD_RE = re.compile(r"(?m)^([A-Za-z][A-Za-z0-9 _-]*): (.*)$")


def now():
    return datetime.now(timezone.utc).isoformat(timespec="seconds")


def sha256_bytes(data):
    return hashlib.sha256(data).hexdigest()


def sha256_file(path):
    return sha256_bytes(Path(path).read_bytes())


def fields_of(text):
    """Ordered (key, value) pairs for single-line 'Key: value' lines."""
    return FIELD_RE.findall(text)


def field(pairs, key, where):
    values = [value for name, value in pairs if name == key]
    if len(values) != 1:
        render.reject(f"{where} field {key!r} is missing or ambiguous "
                      f"({len(values)} occurrences); refusing to guess")
    return values[0]


def parse_v2_state(text):
    if text.count("## CURRENT\n") != 1:
        render.reject("V2 state has no unique '## CURRENT' section; "
                      "ambiguous state refuses migration")
    header, rest = text.split("## CURRENT\n", 1)
    chunks = rest.split("\n## ")
    return fields_of(header), fields_of(chunks[0]), chunks[1:]


def inspect(target):
    """Validate the target's unfinished V2 package; return migration inputs."""
    target = Path(target)
    if render.git(target, "rev-parse", "--show-toplevel").returncode != 0:
        render.reject("target is not a Git repository; migration provenance requires one")
    v2_path = target / V2_STATE_REL
    if not v2_path.is_file():
        render.reject(f"no V2 package state at {V2_STATE_REL}; nothing to migrate")
    try:
        text = v2_path.read_text(encoding="utf-8")
    except UnicodeDecodeError as exc:
        render.reject(f"V2 state is not valid UTF-8: {exc}")
    header_pairs, current_pairs, sections = parse_v2_state(text)
    version = field(header_pairs, "Version", "V2 state")
    if version != "2":
        render.reject(f"V2 state declares Version {version!r}; only Version 2 packages migrate")
    status = field(header_pairs, "Status", "V2 state")
    if status != "TASK_IN_PROGRESS":
        render.reject(f"only unfinished packages migrate; V2 package status is {status!r}")
    current_status = field(current_pairs, "Status", "V2 CURRENT")
    if current_status not in UNFINISHED_STATUSES:
        render.reject(f"unfinished task required; V2 CURRENT status is {current_status!r}")
    for key in ("Package ID", "Execution", "Checkpoint", "Authority", "Scope"):
        field(header_pairs, key, "V2 state")
    checkpoint = field(header_pairs, "Checkpoint", "V2 state")
    if not re.fullmatch(r"\d+", checkpoint):
        render.reject(f"V2 Checkpoint {checkpoint!r} is not a non-negative integer")
    task = field(current_pairs, "Task", "V2 CURRENT")
    record_rel = field(current_pairs, "Task record", "V2 CURRENT")
    for key in ("Role", "Attempt", "Next action"):
        field(current_pairs, key, "V2 CURRENT")
    if not record_rel.startswith("workflow/v2/tasks/") or not record_rel.endswith(".md"):
        render.reject(f"V2 task record path {record_rel!r} is outside workflow/v2/tasks/; "
                      "ambiguous provenance")
    name = Path(record_rel).name
    if name != task + ".md":
        render.reject(f"V2 CURRENT Task {task!r} does not match its task record file "
                      f"{name!r}; ambiguous state")
    record_path = target / record_rel
    if not record_path.is_file() or record_path.stat().st_size == 0:
        render.reject(f"V2 task record missing or empty: {record_rel}")
    if (target / MIG_RECORD_REL).exists():
        render.reject(f"target already carries a migration record at {MIG_RECORD_REL}; "
                      "already migrated; run rollback first or resolve manually")
    if (target / V3_STATE_REL).exists():
        render.reject(f"target already contains {V3_STATE_REL} without a migration record; "
                      "refusing to overwrite (foreign or pre-existing V3 state)")
    dirty = render.git(target, "status", "--porcelain",
                       "--untracked-files=all").stdout.strip()
    backup_root = target / MIG_BACKUP_REL
    pending = sorted(p.name for p in backup_root.iterdir()) if backup_root.is_dir() else []
    if pending:
        # An interrupted migration legitimately leaves untracked artifacts; the
        # specific recovery instruction takes precedence over the dirty check.
        render.reject(f"unresolved interrupted migration backup(s) present under "
                      f"{MIG_BACKUP_REL}/ ({', '.join(pending)}); run rollback first")
    if dirty:
        render.reject("target checkout is not clean; migration provenance requires a "
                      f"clean tree (first entries: {dirty.splitlines()[:5]})")
    tokens = sorted(set(re.findall(r"ICC-[A-Za-z0-9][A-Za-z0-9_.-]*",
                                   text + "\n" + record_path.read_text(encoding="utf-8"))))
    archive_dir = target / "workflow/v2/archive"
    entries = sorted(p.name for p in archive_dir.iterdir()) if archive_dir.is_dir() else []
    return {"target": target, "text": text, "header_pairs": header_pairs,
            "current_pairs": current_pairs, "sections": sections,
            "package": field(header_pairs, "Package ID", "V2 state"),
            "execution": field(header_pairs, "Execution", "V2 state"),
            "authority": field(header_pairs, "Authority", "V2 state"),
            "scope": field(header_pairs, "Scope", "V2 state"),
            "checkpoint": checkpoint, "task": task, "record_rel": record_rel,
            "current_status": current_status,
            "attempt": field(current_pairs, "Attempt", "V2 CURRENT"),
            "source_sha": sha256_file(v2_path), "icc_tokens": tokens,
            "archive_entries": entries}


def build(target, info):
    """Construct the exact V3 state text and verbatim task record bytes."""
    lines = ["# CWAL V3 State"]
    for key, value in info["header_pairs"]:
        if key == "Version":
            lines.append("Version: 3")
        elif key == "Checkpoint":
            lines.append(f"Checkpoint: {int(value) + 1}")
            lines.append(f"Migrated from: CP{value} ({V2_STATE_REL} sha256 "
                         f"{info['source_sha']}, frozen and preserved)")
        else:
            lines.append(f"{key}: {value}")
    lines.append("## CURRENT")
    for key, value in info["current_pairs"]:
        if key == "Task record":
            lines.append(f"Task record: workflow/v3/tasks/{info['task']}.md")
            lines.append(f"Original task record: {value} (frozen; preserved verbatim)")
        else:
            lines.append(f"{key}: {value}")
    for chunk in info["sections"]:
        name, _, body = chunk.partition("\n")
        lines.append("")
        lines.append(f"## {name}")
        if body.strip():
            lines.append(body.rstrip("\n"))
    tokens, entries = info["icc_tokens"], info["archive_entries"]
    lines += ["", "## ICC provenance",
              "Preserved references; the frozen workflow/v2 tree is never modified "
              "by migration.",
              f"- ICC references in V2 state/task text: "
              f"{', '.join(tokens) if tokens else 'none recorded'}",
              f"- workflow/v2/archive entries preserved: "
              f"{', '.join(entries) if entries else 'none'}"]
    v3_state = "\n".join(lines) + "\n"
    task_bytes = (Path(target) / info["record_rel"]).read_bytes()
    return v3_state, task_bytes


def next_seq(target):
    root = Path(target) / MIG_BACKUP_REL
    if not root.is_dir():
        return 1
    used = [int(p.name) for p in root.iterdir() if p.is_dir() and p.name.isdigit()]
    return (max(used) + 1) if used else 1


def prune_dirs(target, rels):
    for rel in rels:  # child before parent; non-empty or absent dirs are left untouched
        try:
            os.rmdir(Path(target) / rel)
        except OSError:
            pass


def cleanup(target, applied, backup):
    """Best-effort restore of the pre-migration state after a failed apply."""
    for rel in reversed(applied):
        try:
            path = Path(target) / rel
            if path.is_file():
                os.remove(path)
        except OSError:
            pass
    shutil.rmtree(backup, ignore_errors=True)
    prune_dirs(target, ["workflow/v3/tasks", "workflow/v3", ".cwal/migration", ".cwal"])


def source_block(info):
    return {"state": V2_STATE_REL, "sha256": info["source_sha"],
            "checkpoint": int(info["checkpoint"])}


def permissions_block(info):
    return {"execution": info["execution"],
            "authority_sha256": sha256_bytes(info["authority"].encode("utf-8")),
            "scope_sha256": sha256_bytes(info["scope"].encode("utf-8"))}


def cmd_plan(args):
    target = Path(args.target)
    info = inspect(target)
    v3_state, task_bytes = build(target, info)
    task_rel = f"workflow/v3/tasks/{info['task']}.md"
    print(f"PLAN: explicit V2 to V3 migration (dry-run; nothing mutated)")
    print(f"  target:           {target}")
    print(f"  package:          {info['package']}")
    print(f"  source state:     {V2_STATE_REL} sha256 {info['source_sha']} "
          f"(CP{info['checkpoint']}, Version 2, frozen and preserved)")
    print(f"  execution:        {info['execution']} — preserved verbatim "
          f"(sha256 {sha256_bytes(info['execution'].encode('utf-8'))})")
    print(f"  authority:        preserved verbatim (sha256 "
          f"{sha256_bytes(info['authority'].encode('utf-8'))})")
    print(f"  scope:            preserved verbatim (sha256 "
          f"{sha256_bytes(info['scope'].encode('utf-8'))})")
    print(f"  unfinished task:  {info['task']} ({info['current_status']})")
    print(f"    record:         {info['record_rel']} -> {task_rel} "
          f"(verbatim copy, sha256 {sha256_bytes(task_bytes)})")
    print(f"    attempt:        {info['attempt']} (preserved verbatim)")
    print(f"  failure lineage:  V2 sections carried verbatim into the V3 state; "
          "nothing dropped or silently rewritten")
    print(f"  ICC provenance:   tokens: "
          f"{', '.join(info['icc_tokens']) if info['icc_tokens'] else 'none recorded'}; "
          f"archive entries preserved under workflow/v2/archive/: "
          f"{', '.join(info['archive_entries']) if info['archive_entries'] else 'none'}")
    print(f"  creates:          {V3_STATE_REL} (sha256 "
          f"{sha256_bytes(v3_state.encode('utf-8'))}), {task_rel}, {MIG_RECORD_REL}")
    print(f"  backup:           {MIG_BACKUP_REL}/<seq>/ pre-migration manifest "
          "(created paths absent; source sha256)")
    print("  modifies:         nothing; the frozen workflow/v2 tree is never touched")
    print("  permissions:      execution/authority/scope preserved byte-identical; "
          "no escalation; V2 file modes untouched")
    print(f"  rollback:         migrate.py rollback --target {target} restores the "
          "pre-migration state")


def cmd_apply(args):
    target = Path(args.target)
    info = inspect(target)
    v3_state, task_bytes = build(target, info)
    created = {f"workflow/v3/tasks/{info['task']}.md": task_bytes,
               V3_STATE_REL: v3_state.encode("utf-8")}
    for rel in sorted(created):
        if (target / rel).exists():
            render.reject(f"created path {rel} already exists; refusing to overwrite")
    seq = next_seq(target)
    backup = target / MIG_BACKUP_REL / str(seq)
    backup.mkdir(parents=True)
    (backup / "record.json").write_text(json.dumps(
        {"record_version": RECORD_VERSION, "package_id": info["package"],
         "source": source_block(info), "created_at": now(),
         "created_paths": sorted(created) + [MIG_RECORD_REL],
         "permissions": permissions_block(info)}, indent=2, sort_keys=True) + "\n",
        encoding="utf-8")
    applied = []
    fail_after = os.environ.get("CWAL_MIGRATE_TEST_FAIL_AFTER")
    try:
        for rel in sorted(created):
            dest = target / rel
            dest.parent.mkdir(parents=True, exist_ok=True)
            dest.write_bytes(created[rel])
            applied.append(rel)
            if fail_after is not None and len(applied) == int(fail_after):
                raise OSError(f"injected partial failure after {len(applied)} file(s) "
                              "(test hook CWAL_MIGRATE_TEST_FAIL_AFTER)")
        record = {"record_version": RECORD_VERSION, "package_id": info["package"],
                  "source": source_block(info), "created_at": now(),
                  "backup_seq": seq, "permissions": permissions_block(info),
                  "icc": {"tokens": info["icc_tokens"],
                          "archive_entries": info["archive_entries"]},
                  "files": {rel: sha256_bytes(data) for rel, data in sorted(created.items())}}
        record_path = target / MIG_RECORD_REL
        record_path.parent.mkdir(parents=True, exist_ok=True)
        tmp = record_path.with_suffix(".json.tmp")
        tmp.write_text(json.dumps(record, indent=2, sort_keys=True) + "\n", encoding="utf-8")
        os.replace(tmp, record_path)
    except OSError as exc:
        cleanup(target, applied, backup)
        render.reject(f"migration failed midway ({exc}); pre-migration state restored "
                      f"from {backup.relative_to(target)}")
    for rel, data in created.items():
        path = target / rel
        if not path.is_file() or sha256_file(path) != sha256_bytes(data):
            cleanup(target, applied, backup)
            render.reject(f"post-write verification failed for {rel}; pre-migration "
                          "state restored")
    if sha256_file(target / V2_STATE_REL) != info["source_sha"]:
        cleanup(target, applied, backup)
        render.reject("V2 source state changed during migration; refusing to complete")
    print(f"MIGRATED {target}: unfinished V2 package -> V3 governance")
    print(f"  package:    {info['package']} (from CP{info['checkpoint']}, "
          f"{V2_STATE_REL} sha256 {info['source_sha']})")
    print(f"  created:    {V3_STATE_REL}, "
          f"workflow/v3/tasks/{info['task']}.md, {MIG_RECORD_REL}")
    print(f"  backup:     {backup.relative_to(target)} (rollback restores it)")
    print("  preserved:  unfinished task, failure lineage, ICC provenance and "
          "permissions verbatim; frozen workflow/v2 tree untouched")


def cmd_rollback(args):
    target = Path(args.target)
    record_path = target / MIG_RECORD_REL
    backup_root = target / MIG_BACKUP_REL
    backups = sorted(p for p in backup_root.iterdir() if p.is_dir()) \
        if backup_root.is_dir() else []
    if record_path.is_file():
        try:
            record = json.loads(record_path.read_text(encoding="utf-8"))
        except (json.JSONDecodeError, UnicodeDecodeError) as exc:
            render.reject(f"migration record is not valid JSON: {exc}")
        if record.get("record_version") != RECORD_VERSION:
            render.reject(f"unsupported migration record version "
                          f"{record.get('record_version')!r}")
        for rel, digest in sorted(record["files"].items()):
            path = target / rel
            if not path.is_file() or sha256_file(path) != digest:
                render.reject(f"post-migration drift at {rel} (missing or modified); "
                              "refusing to roll back over an ambiguous state")
        src = record["source"]
        v2_path = target / src["state"]
        if not v2_path.is_file() or sha256_file(v2_path) != src["sha256"]:
            render.reject("V2 source state changed since migration; refusing to roll back")
        backup = backup_root / str(record["backup_seq"])
        if not (backup / "record.json").is_file():
            render.reject(f"rollback backup missing: {backup}")
        for rel in sorted(record["files"], reverse=True):
            os.remove(target / rel)
        os.remove(record_path)
        shutil.rmtree(backup)
        prune_dirs(target, ["workflow/v3/tasks", "workflow/v3", ".cwal/migration", ".cwal"])
        if sha256_file(v2_path) != src["sha256"]:
            render.reject("V2 source state verification failed after rollback")
        print(f"ROLLED BACK {target}: pre-migration state restored; migration record "
              f"and backup consumed; frozen workflow/v2 tree verified intact")
    elif backups:
        if len(backups) > 1:
            render.reject(f"multiple unresolved migration backups "
                          f"({', '.join(p.name for p in backups)}); resolve manually")
        backup = backups[0]
        try:
            brec = json.loads((backup / "record.json").read_text(encoding="utf-8"))
        except (json.JSONDecodeError, UnicodeDecodeError) as exc:
            render.reject(f"interrupted-migration backup record is not valid JSON: {exc}")
        src = brec["source"]
        v2_path = target / src["state"]
        if not v2_path.is_file() or sha256_file(v2_path) != src["sha256"]:
            render.reject("V2 source state does not match the interrupted backup; "
                          "refusing to roll back")
        removed = []
        for rel in brec["created_paths"]:
            path = target / rel
            if path.is_file():
                os.remove(path)
                removed.append(rel)
        shutil.rmtree(backup)
        prune_dirs(target, ["workflow/v3/tasks", "workflow/v3", ".cwal/migration", ".cwal"])
        print(f"ROLLED BACK interrupted migration {brec['package_id']}: removed "
              f"partial artifact(s) {', '.join(removed) if removed else 'none'}; "
              "pre-migration state restored")
    else:
        render.reject("no migration record or backup; nothing to roll back")


def main():
    parser = argparse.ArgumentParser(description=__doc__,
                                     formatter_class=argparse.RawDescriptionHelpFormatter)
    sub = parser.add_subparsers(dest="command", required=True)
    for name in ("plan", "apply", "rollback"):
        p = sub.add_parser(name)
        p.add_argument("--target", required=True, help="downstream Git repository")
    args = parser.parse_args()
    {"plan": cmd_plan, "apply": cmd_apply, "rollback": cmd_rollback}[args.command](args)


if __name__ == "__main__":
    main()