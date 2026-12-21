#!/usr/bin/env python3
"""Installer for the CWAL V3 release bundle (V3-P002-M04).

Idempotent install, version-pinned update and rollback built on the M03
bundle boundary (bundle.json, versioned unarmed templates, verbatim assets).
The M03 reference renderer is reused as a library; the fail-closed contract
is unchanged: exit 2 with "REJECTED: ..." on stderr and the target untouched
on missing/ambiguous or foreign identity, armed authority, unknown
placeholders, excluded/forbidden paths, and conflicts. Never overwrites
silently; files outside the managed set (project rules, user files) are
never touched. Version pins (M06): explicit V1/V2 governance pins and
unfinished migration pins are preserved — install and update refuse rather
than overwrite or auto-migrate; the V3 default applies only to fresh targets.

Managed state inside the target repository:
  .cwal/release.json        current pin record (bundle version, identity,
                            sha256 of every managed file)
  .cwal/rollback/<seq>/     backup of the replaced pinned state (update)
                            plus the pin record it replaced (record.json)

Bundle integrity: every bundle asset (manifest, templates, scripts) and
every verbatim source asset selected by the manifest is covered by
release/integrity.json (generate with release/make_integrity.py). Install
and update verify it and reject tampered or incomplete bundles. This
detects corruption and content drift; it does not establish author
authenticity (signing is out of scope).

Test-only fault injection hook: CWAL_INSTALL_TEST_FAIL_AFTER=<n> raises a
simulated I/O failure after n applied files during update, exercising the
restore path. Not part of the operational contract.

Usage:
  install.py install  --target <repo> --package-id <id> [--bundle-dir D] [--source-root R]
  install.py update   --target <repo> [--bundle-dir D] [--source-root R]
  install.py rollback --target <repo>
"""

import argparse
import hashlib
import json
import os
import shutil
import sys
import tempfile
from datetime import datetime, timezone
from pathlib import Path

sys.path.insert(0, str(Path(__file__).resolve().parent))
import render  # M03 reference renderer, reused as a library

RECORD_REL = ".cwal/release.json"
ROLLBACK_REL = ".cwal/rollback"
INTEGRITY_NAME = "integrity.json"
INTEGRITY_EXCLUDE_DIRS = {"tests", "__pycache__"}
RECORD_VERSION = 1


def now():
    return datetime.now(timezone.utc).isoformat(timespec="seconds")


def sha256_bytes(data):
    return hashlib.sha256(data).hexdigest()


def sha256_file(path):
    return sha256_bytes(Path(path).read_bytes())


def read_record(target):
    path = Path(target) / RECORD_REL
    if not path.is_file():
        return None
    try:
        record = json.loads(path.read_text(encoding="utf-8"))
    except json.JSONDecodeError as exc:
        render.reject(f"pin record is not valid JSON: {exc}")
    if record.get("record_version") != RECORD_VERSION:
        render.reject(f"unsupported pin record version {record.get('record_version')!r}")
    for key in ("bundle_version", "package_id", "identity", "files", "previous"):
        if key not in record:
            render.reject(f"pin record missing required key {key!r}")
    return record


def write_record(target, record):
    path = Path(target) / RECORD_REL
    path.parent.mkdir(parents=True, exist_ok=True)
    tmp = path.with_suffix(".json.tmp")
    tmp.write_text(json.dumps(record, indent=2, sort_keys=True) + "\n", encoding="utf-8")
    os.replace(tmp, path)


def bundle_asset_files(bundle_dir):
    out = {}
    for dirpath, dirnames, filenames in os.walk(bundle_dir):
        dirnames[:] = sorted(d for d in dirnames if d not in INTEGRITY_EXCLUDE_DIRS)
        for name in sorted(filenames):
            rel = str((Path(dirpath) / name).relative_to(bundle_dir))
            if rel == INTEGRITY_NAME:
                continue
            out[rel] = sha256_file(Path(dirpath) / name)
    return out


def source_asset_files(manifest, source_root):
    outputs = render.collect_verbatim(manifest, source_root)
    return {rel: sha256_bytes(data) for rel, data in outputs.items()}


def compute_integrity(bundle_dir, source_root):
    manifest = render.load_manifest(bundle_dir)
    return {"integrity_version": 1,
            "bundle": bundle_asset_files(bundle_dir),
            "source": source_asset_files(manifest, source_root)}


def _compare_integrity(kind, listed, actual):
    for rel in sorted(set(listed) - set(actual)):
        render.reject(f"{kind} asset missing from bundle (incomplete bundle): {rel}")
    for rel in sorted(set(actual) - set(listed)):
        render.reject(f"unexpected {kind} asset not covered by the integrity manifest: {rel}")
    for rel in sorted(set(listed) & set(actual)):
        if listed[rel] != actual[rel]:
            render.reject(f"{kind} integrity mismatch for {rel}: bundle content was "
                          "tampered with or drifted from the recorded sha256")


def verify_integrity(bundle_dir, source_root, manifest):
    path = Path(bundle_dir) / INTEGRITY_NAME
    if not path.is_file():
        render.reject(f"bundle integrity manifest missing: {path}; regenerate with "
                      "release/make_integrity.py")
    try:
        data = json.loads(path.read_text(encoding="utf-8"))
    except json.JSONDecodeError as exc:
        render.reject(f"bundle integrity manifest is not valid JSON: {exc}")
    if data.get("integrity_version") != 1:
        render.reject(f"unsupported integrity manifest version {data.get('integrity_version')!r}")
    _compare_integrity("bundle", data.get("bundle", {}), bundle_asset_files(bundle_dir))
    _compare_integrity("source", data.get("source", {}), source_asset_files(manifest, source_root))


def managed_outputs(manifest, bundle_dir, source_root, identity, package_id):
    outputs = render.collect_verbatim(manifest, source_root)
    outputs.update(render.render_templates(manifest, bundle_dir, identity, package_id))
    render.validate_state(manifest, outputs["workflow/v3/state.md"], identity,
                          package_id, manifest.get("source", {}).get("repository", ""))
    render.validate_governance(outputs, manifest.get("source", {}).get("repository", ""))
    return outputs


def check_identity(record, identity, package_id):
    expected = {"repository": identity[0], "branch": identity[1], "upstream": identity[2]}
    if record["identity"] != expected:
        render.reject(f"pin record identity {record['identity']!r} does not match the "
                      f"target's current Git identity {expected!r}; wrong target")
    if record["package_id"] != package_id:
        render.reject(f"pin record package {record['package_id']!r} differs from "
                      f"requested package {package_id!r}")


def verify_managed(target, files):
    """Return (missing, modified) lists for a recorded file map."""
    missing, modified = [], []
    for rel, digest in sorted(files.items()):
        path = Path(target) / rel
        if not path.is_file():
            missing.append(rel)
        elif sha256_file(path) != digest:
            modified.append(rel)
    return missing, modified


def stage_and_apply(target, outputs, applied):
    """Write outputs into the target; record every applied path in `applied`."""
    fail_after = os.environ.get("CWAL_INSTALL_TEST_FAIL_AFTER")
    for rel in sorted(outputs):
        dest = Path(target) / rel
        dest.parent.mkdir(parents=True, exist_ok=True)
        data = outputs[rel]
        if isinstance(data, str):
            # Write explicit UTF-8 bytes: text-mode writes would translate \n to
            # the platform line separator (CRLF on native Windows) and break the
            # pinned sha256 recorded for the LF content (V3-P002-M07).
            dest.write_bytes(data.encode("utf-8"))
        else:
            dest.write_bytes(data)
        applied.append(rel)
        if fail_after is not None and len(applied) == int(fail_after):
            raise OSError(f"injected partial failure after {len(applied)} file(s) "
                          "(test hook CWAL_INSTALL_TEST_FAIL_AFTER)")


def restore_backup(target, backup_dir, applied, old_files):
    """Undo applied writes from a backup directory; best effort, never raises."""
    backup = Path(backup_dir)
    for rel in reversed(applied):
        path = Path(target) / rel
        cached = backup / "files" / rel
        try:
            if cached.is_file():
                path.parent.mkdir(parents=True, exist_ok=True)
                shutil.copy2(cached, path)
            elif rel in old_files:
                pass  # recorded file vanished without backup; nothing to restore
            elif path.is_file():
                os.remove(path)
        except OSError:
            pass


def backup_current(target, record, seq):
    backup = Path(target) / ROLLBACK_REL / str(seq)
    files_dir = backup / "files"
    for rel, digest in sorted(record["files"].items()):
        path = Path(target) / rel
        if path.is_file():
            dest = files_dir / rel
            dest.parent.mkdir(parents=True, exist_ok=True)
            shutil.copy2(path, dest)
    backup.mkdir(parents=True, exist_ok=True)
    (backup / "record.json").write_text(
        json.dumps(record, indent=2, sort_keys=True) + "\n", encoding="utf-8")
    return backup


def next_seq(target):
    root = Path(target) / ROLLBACK_REL
    if not root.is_dir():
        return 1
    used = [int(p.name) for p in root.iterdir() if p.is_dir() and p.name.isdigit()]
    return (max(used) + 1) if used else 1


def cmd_install(args):
    bundle_dir, source_root, target = Path(args.bundle_dir), Path(args.source_root), args.target
    manifest = render.load_manifest(bundle_dir)
    render.validate_manifest(manifest, bundle_dir)
    verify_integrity(bundle_dir, source_root, manifest)
    record = read_record(target)
    if record is not None:
        identity = render.resolve_identity(target, manifest, record["package_id"])
        check_identity(record, identity, record["package_id"])
        render.refuse_version_pins(target)
        version = manifest["bundle_version"]
        if record["bundle_version"] != version:
            render.reject(f"target is pinned to bundle version {record['bundle_version']!r}; "
                          f"use update to move to {version!r}")
        missing, modified = verify_managed(target, record["files"])
        if modified:
            render.reject(f"user-modified managed file(s): {modified}; refusing to "
                          "overwrite (resolve the conflict manually)")
        outputs = managed_outputs(manifest, bundle_dir, source_root, identity,
                                  record["package_id"])
        for rel in missing:
            if rel not in outputs:
                render.reject(f"recorded file {rel!r} is no longer produced by bundle "
                              f"version {version!r}; refusing partial repair")
        if missing:
            stage_and_apply(target, {rel: outputs[rel] for rel in missing}, [])
            print(f"REPAIRED {len(missing)} missing managed file(s) at bundle version "
                  f"{version} in {target} (idempotent install)")
        else:
            print(f"ALREADY INSTALLED bundle version {version} in {target} "
                  "(idempotent install; no changes)")
        return
    identity = render.resolve_identity(target, manifest, args.package_id)
    outputs = managed_outputs(manifest, bundle_dir, source_root, identity, args.package_id)
    for rel in sorted(outputs):
        if (Path(target) / rel).exists():
            render.reject(f"target already contains {rel} without a pin record; refusing "
                          "to overwrite (unmanaged or foreign content)")
    if render.git(target, "rev-parse", "--verify", "HEAD").returncode == 0:
        if render.git(target, "cat-file", "-e", "HEAD:workflow/v3/state.md").returncode == 0:
            render.reject("target HEAD already carries committed workflow/v3/state.md; "
                          "refusing to overwrite existing project state")
    render.refuse_version_pins(target)
    applied = []
    stage_and_apply(target, outputs, applied)
    write_record(target, {
        "record_version": RECORD_VERSION,
        "bundle_version": manifest["bundle_version"],
        "package_id": args.package_id,
        "identity": {"repository": identity[0], "branch": identity[1],
                     "upstream": identity[2]},
        "source": manifest.get("source", {}),
        "installed_at": now(),
        "files": {rel: sha256_bytes(outputs[rel].encode("utf-8")
                                    if isinstance(outputs[rel], str) else outputs[rel])
                  for rel in sorted(outputs)},
        "previous": None,
    })
    print(f"INSTALLED bundle version {manifest['bundle_version']} into {target}")
    print(f"  package:    {args.package_id}")
    print(f"  repository: {identity[0]}")
    print(f"  branch:     {identity[1]}")
    print(f"  managed:    {len(outputs)} files pinned in {RECORD_REL}")


def cmd_update(args):
    bundle_dir, source_root, target = Path(args.bundle_dir), Path(args.source_root), args.target
    record = read_record(target)
    if record is None:
        render.reject(f"no pin record at {RECORD_REL}; use install first")
    manifest = render.load_manifest(bundle_dir)
    render.validate_manifest(manifest, bundle_dir)
    verify_integrity(bundle_dir, source_root, manifest)
    identity = render.resolve_identity(target, manifest, record["package_id"])
    check_identity(record, identity, record["package_id"])
    render.refuse_version_pins(target)
    old_version = record["bundle_version"]
    new_version = manifest["bundle_version"]
    if new_version == old_version:
        print(f"ALREADY AT VERSION bundle {old_version} in {target} "
              "(update moves only between pinned versions; no changes)")
        return
    missing, modified = verify_managed(target, record["files"])
    if missing:
        render.reject(f"missing managed file(s): {missing}; cannot create a complete "
                      f"rollback backup. Run install with pinned bundle {old_version} "
                      "to repair before updating")
    if modified:
        render.reject(f"user-modified managed file(s): {modified}; refusing to overwrite "
                      "(resolve the conflict manually)")
    outputs = managed_outputs(manifest, bundle_dir, source_root, identity,
                              record["package_id"])
    for rel in sorted(outputs):
        if (Path(target) / rel).exists() and rel not in record["files"]:
            render.reject(f"unmanaged content at {rel} would be overwritten by the "
                          "update; refusing")
    seq = next_seq(target)
    backup = backup_current(target, record, seq)
    applied = []
    try:
        stage_and_apply(target, outputs, applied)
        for rel in sorted(set(record["files"]) - set(outputs)):
            path = Path(target) / rel
            if path.is_file():
                os.remove(path)
                applied.append(rel)
        write_record(target, {
            "record_version": RECORD_VERSION,
            "bundle_version": new_version,
            "package_id": record["package_id"],
            "identity": record["identity"],
            "source": manifest.get("source", {}),
            "installed_at": record["installed_at"],
            "updated_at": now(),
            "previous_version": old_version,
            "files": {rel: sha256_bytes(outputs[rel].encode("utf-8")
                                        if isinstance(outputs[rel], str) else outputs[rel])
                      for rel in sorted(outputs)},
            "previous": seq,
        })
    except OSError as exc:
        restore_backup(target, backup, applied, record["files"])
        render.reject(f"update failed midway ({exc}); previous pinned state "
                      f"{old_version!r} restored from {backup.relative_to(target)}")
    print(f"UPDATED {target}: bundle version {old_version} -> {new_version}")
    print(f"  backup:     {backup.relative_to(target)} (rollback restores it)")
    print(f"  managed:    {len(outputs)} files pinned in {RECORD_REL}")


def cmd_rollback(args):
    target = args.target
    record = read_record(target)
    if record is None:
        render.reject(f"no pin record at {RECORD_REL}; nothing to roll back")
    seq = record["previous"]
    if not seq:
        render.reject("no previous pinned state; nothing to roll back to")
    backup = Path(target) / ROLLBACK_REL / str(seq)
    record_path = backup / "record.json"
    if not record_path.is_file():
        render.reject(f"rollback backup record missing: {record_path}")
    try:
        prev = json.loads(record_path.read_text(encoding="utf-8"))
    except json.JSONDecodeError as exc:
        render.reject(f"rollback backup record is not valid JSON: {exc}")
    missing, modified = verify_managed(target, record["files"])
    if modified or missing:
        render.reject(f"current managed files do not match the pin record "
                      f"(modified: {modified}, missing: {missing}); refusing to roll "
                      "back over an ambiguous state")
    for rel, digest in sorted(prev["files"].items()):
        cached = backup / "files" / rel
        if not cached.is_file() or sha256_file(cached) != digest:
            render.reject(f"rollback backup integrity failure for {rel}; refusing")
    applied = []
    try:
        stage_and_apply(target, {rel: (backup / "files" / rel).read_bytes()
                                 for rel in prev["files"]}, applied)
        for rel in sorted(set(record["files"]) - set(prev["files"])):
            path = Path(target) / rel
            if path.is_file():
                os.remove(path)
                applied.append(rel)
        write_record(target, prev)
    except OSError as exc:
        render.reject(f"rollback failed midway ({exc}); target left in its current "
                      "pinned state (re-run or resolve manually)")
    print(f"ROLLED BACK {target}: bundle version {record['bundle_version']} -> "
          f"{prev['bundle_version']}")
    print(f"  managed:    {len(prev['files'])} files re-pinned in {RECORD_REL}")


def main():
    parser = argparse.ArgumentParser(description=__doc__,
                                     formatter_class=argparse.RawDescriptionHelpFormatter)
    sub = parser.add_subparsers(dest="command", required=True)
    for name in ("install", "update", "rollback"):
        p = sub.add_parser(name)
        p.add_argument("--bundle-dir", default=str(Path(__file__).resolve().parent),
                       help="directory holding bundle.json and templates/ (default: this script's directory)")
        p.add_argument("--source-root", default=None,
                       help="release checkout root for verbatim assets (default: parent of --bundle-dir)")
        p.add_argument("--target", required=True, help="downstream Git repository")
        if name == "install":
            p.add_argument("--package-id", required=True,
                           help="local package identifier declared by the target")
    args = parser.parse_args()
    if args.source_root is None:
        args.source_root = str(Path(args.bundle_dir).resolve().parent)
    args.bundle_dir = str(Path(args.bundle_dir).resolve())
    args.source_root = str(Path(args.source_root).resolve())
    {"install": cmd_install, "update": cmd_update, "rollback": cmd_rollback}[args.command](args)


if __name__ == "__main__":
    main()

