#!/usr/bin/env python3
"""Reference renderer for the CWAL V3 release bundle (V3-P002-M03).

Renders a clean, unarmed package from versioned templates into a fresh,
unrelated Git repository. Identity resolves exclusively from the target
repository's own Git facts plus the explicit package argument; nothing is
inherited from the source repository. Install/update/rollback is M04.

Fails closed (exit 2, "REJECTED: ..." on stderr, target untouched) on
missing/ambiguous identity, foreign identity, armed authority, unknown
placeholders, excluded/forbidden paths, and overwrites.
"""

import argparse
import json
import os
import re
import shutil
import subprocess
import sys
import tempfile
from pathlib import Path

ARMED_VALUES = {"ARMED_AUTONOMOUS", "OWNER_AUTHORIZED"}
UNARMED_EXECUTION = {"NONE", "READ_ONLY", "UNKNOWN"}
IDENTITY_KEYS = ("Package ID", "Branch", "Target repository", "Trusted upstream")
PLACEHOLDER_RE = re.compile(r"\{\{[A-Z0-9_]+\}\}")
ATTEMPT_RE = re.compile(r"ATTEMPT-\d+")
PACKAGE_ID_RE = re.compile(r"^[A-Za-z0-9][A-Za-z0-9._-]*$")
FORBIDDEN_BASENAMES = {"coverage.out", ".env"}
FORBIDDEN_SUFFIXES = (".pem",)
FORBIDDEN_SUBSTRINGS = ("credential", "id_rsa")
FORBIDDEN_DIRS = {".git", ".cwal"}
GOVERNANCE_TARGETS = ("AGENTS.md", "README.md", "versions/v3/ROUTER.md",
                      "versions/v3/EXECUTE.md", "workflow/v3/state.md")


def reject(message):
    print(f"REJECTED: {message}", file=sys.stderr)
    sys.exit(2)


def git(target, *args):
    return subprocess.run(["git", "-C", str(target), *args],
                          capture_output=True, text=True)


def load_manifest(bundle_dir):
    path = Path(bundle_dir) / "bundle.json"
    if not path.is_file():
        reject(f"bundle manifest not found: {path}")
    try:
        manifest = json.loads(path.read_text(encoding="utf-8"))
    except json.JSONDecodeError as exc:
        reject(f"bundle manifest is not valid JSON: {exc}")
    for key in ("manifest_version", "bundle_version", "governance_version",
                "source", "verbatim", "templates", "excluded", "placeholders"):
        if key not in manifest:
            reject(f"bundle manifest missing required key {key!r}")
    return manifest


def under_excluded_prefix(path, prefixes):
    for prefix in prefixes:
        if path == prefix.rstrip("/") or path.startswith(prefix):
            return prefix
    return None


def is_forbidden(rel):
    parts = Path(rel).parts
    if any(part in FORBIDDEN_DIRS for part in parts):
        return True
    name = parts[-1]
    if name in FORBIDDEN_BASENAMES or name.endswith(FORBIDDEN_SUFFIXES):
        return True
    lowered = name.lower()
    return any(token in lowered for token in FORBIDDEN_SUBSTRINGS)


def validate_manifest(manifest, bundle_dir):
    excluded = manifest["excluded"]
    prefixes = excluded.get("prefixes", [])
    excluded_files = set(excluded.get("files", []))
    known = set(manifest["placeholders"])
    for entry in manifest["verbatim"]:
        path = entry.get("path", "")
        hit = under_excluded_prefix(path, prefixes)
        if hit:
            reject(f"verbatim entry {path!r} is under excluded prefix {hit!r}")
        if path in excluded_files:
            reject(f"verbatim entry {path!r} is an excluded file")
        if entry.get("type") not in ("file", "tree"):
            reject(f"verbatim entry {path!r} has invalid type {entry.get('type')!r}")
    seen = set()
    for tpl in manifest["templates"]:
        target, source = tpl.get("target", ""), tpl.get("source", "")
        if target in seen:
            reject(f"duplicate template target {target!r}")
        seen.add(target)
        # Excluded source files (e.g. the release branch's own AGENTS.md) never
        # ship verbatim; a neutral template for the same target path is the
        # declared, validated replacement and is permitted here.
        if not source.startswith("templates/"):
            reject(f"template source {source!r} must live under templates/")
        src = Path(bundle_dir) / source
        if not src.is_file():
            reject(f"template source missing: {source}")
        unknown = [p for p in PLACEHOLDER_RE.findall(src.read_text(encoding="utf-8"))
                   if p not in known]
        if unknown:
            reject(f"template {source} declares unknown placeholders: {sorted(unknown)}")
    for required in GOVERNANCE_TARGETS:
        if required not in seen:
            reject(f"bundle does not render required governance target {required!r}")


def derive_repository(url):
    """Mirror the runtime's parseBootstrapRepositoryName contract: scheme URLs
    carry exactly owner/repository, scp-like and plain paths yield the last two
    segments. Anything else fails closed."""
    raw = url.strip()
    if not raw:
        reject("origin remote URL is empty")
    path = raw
    is_scheme = False
    if "://" in path:
        is_scheme = True
        path = path.split("://", 1)[1]
        path = path.split("/", 1)[1] if "/" in path else ""
    elif ":" in path:
        path = path.split(":", 1)[1]
    path = path.strip("/")
    if path.endswith(".git"):
        path = path[: -len(".git")]
    path = path.strip("/")
    parts = [p for p in path.split("/") if p]
    if is_scheme and len(parts) > 2:
        reject(f"ambiguous remote URL {raw!r}: nested path segments do not "
               "identify a unique owner/repository")
    if len(parts) < 2:
        reject(f"unexpected origin remote URL format {raw!r}: cannot identify "
               "owner/repository")
    owner, name = parts[-2], parts[-1]
    if not owner or not name:
        reject(f"unexpected origin remote URL format {raw!r}")
    return f"{owner}/{name}"


def resolve_identity(target, manifest, package_id):
    if not PACKAGE_ID_RE.match(package_id):
        reject(f"package ID {package_id!r} is not a valid local identifier")
    if git(target, "rev-parse", "--git-dir").returncode != 0:
        reject("target is not a Git repository")
    remote = git(target, "remote", "get-url", "origin")
    if remote.returncode != 0:
        reject("target has no origin remote; identity must be local to the target")
    url = remote.stdout.strip()
    if not url:
        reject("origin remote URL is empty")
    repository = derive_repository(url)
    result = git(target, "symbolic-ref", "--short", "HEAD")
    if result.returncode != 0:
        reject("target has no current branch (unborn or detached)")
    branch = result.stdout.strip()
    upstream = f"origin/{branch}"
    source_repo = manifest.get("source", {}).get("repository", "")
    if source_repo and (repository == source_repo
                        or repository.endswith("/" + source_repo)
                        or source_repo.endswith("/" + repository)):
        reject(f"resolved repository {repository!r} matches source repository "
               f"{source_repo!r}; identity must be local to the target")
    if not repository or not branch:
        reject("resolved identity is empty")
    return repository, branch, upstream


def check_fresh(target, output_paths):
    for rel in output_paths:
        if (Path(target) / rel).exists():
            reject(f"target already contains {rel}; refusing to overwrite "
                   "(update/rollback semantics are M04)")
    if git(target, "rev-parse", "--verify", "HEAD").returncode == 0:
        if git(target, "cat-file", "-e", "HEAD:workflow/v3/state.md").returncode == 0:
            reject("target HEAD already carries committed workflow/v3/state.md; "
                   "refusing to overwrite existing project state")


V2_STATE_REL = "workflow/v2/state.md"
MIG_RECORD_REL = ".cwal/migration.json"
MIG_DIR_REL = ".cwal/migration"
GOVERNANCE_PIN_DIRS = ("versions/v1", "versions/v2")


def refuse_version_pins(target):
    """Fail closed on explicit V1/V2 or unfinished version pins (V3-P002-M06).

    A target carrying an explicit V1/V2 governance pin (a V2 package state,
    a V1/V2 governance bundle tree) or a migration pin is preserved untouched:
    the operation refuses and points at the explicit migration path. Pins are
    never auto-migrated and active state is never overwritten by a
    V3-default install.
    """
    found = []
    if (Path(target) / V2_STATE_REL).exists():
        found.append(f"{V2_STATE_REL} (explicit V2 package pin)")
    for rel in GOVERNANCE_PIN_DIRS:
        if (Path(target) / rel).is_dir():
            found.append(f"{rel}/ (explicit V1/V2 governance bundle pin)")
    if (Path(target) / MIG_RECORD_REL).exists():
        found.append(f"{MIG_RECORD_REL} (migration record)")
    mig = Path(target) / MIG_DIR_REL
    if mig.is_dir() and any(p.is_dir() for p in mig.iterdir()):
        found.append(f"{MIG_DIR_REL}/ (unresolved migration backups)")
    if git(target, "rev-parse", "--verify", "HEAD").returncode == 0:
        if git(target, "cat-file", "-e", f"HEAD:{V2_STATE_REL}").returncode == 0:
            found.append(f"HEAD:{V2_STATE_REL} (committed V2 package pin)")
    if found:
        reject("target carries an explicit V1/V2 or unfinished version pin: "
               + "; ".join(found) + "; refusing to install the V3 default over it "
               "(pins are preserved and never auto-migrated; an authorized "
               "V2-to-V3 migration via release/migrate.py is the only path)")


def collect_verbatim(manifest, source_root):
    outputs = {}
    for entry in manifest["verbatim"]:
        rel_entry = entry["path"]
        root = Path(source_root) / rel_entry
        excludes = set(entry.get("exclude", []))
        if entry.get("type") == "file":
            if not root.is_file():
                reject(f"verbatim source missing in release checkout: {rel_entry}")
            if is_forbidden(rel_entry):
                reject(f"forbidden file in bundle: {rel_entry}")
            outputs[rel_entry] = root.read_bytes()
            continue
        if not root.is_dir():
            reject(f"verbatim source missing in release checkout: {rel_entry}")
        for dirpath, dirnames, filenames in os.walk(root):
            dirnames[:] = sorted(d for d in dirnames if d not in FORBIDDEN_DIRS)
            for name in sorted(filenames):
                full = Path(dirpath) / name
                rel = str(full.relative_to(source_root))
                if name in excludes or rel in excludes:
                    continue
                if is_forbidden(rel):
                    reject(f"forbidden file inside allowed tree: {rel}")
                outputs[rel] = full.read_bytes()
    return outputs


def render_templates(manifest, bundle_dir, identity, package_id):
    repository, branch, upstream = identity
    values = {
        "{{PACKAGE_ID}}": package_id,
        "{{REPOSITORY}}": repository,
        "{{BRANCH}}": branch,
        "{{UPSTREAM}}": upstream,
        "{{BUNDLE_VERSION}}": manifest["bundle_version"],
        "{{GOVERNANCE_VERSION}}": manifest["governance_version"],
    }
    outputs = {}
    for tpl in manifest["templates"]:
        raw = (Path(bundle_dir) / tpl["source"]).read_text(encoding="utf-8")
        for token, value in values.items():
            raw = raw.replace(token, value)
        left = PLACEHOLDER_RE.findall(raw)
        if left:
            reject(f"rendered {tpl['target']} has unresolved placeholders: {left}")
        outputs[tpl["target"]] = raw.encode("utf-8")
    return outputs


def field_matches(text, key):
    return re.findall(r"(?m)^" + re.escape(key) + r":[ \t]*(.*)$", text)


def validate_state(manifest, state_bytes, identity, package_id, source_repo):
    text = state_bytes.decode("utf-8")
    body = text.split("## CURRENT", 1)[0]
    expected = {"Package ID": package_id, "Branch": identity[1],
                "Target repository": identity[0], "Trusted upstream": identity[2]}
    for key in IDENTITY_KEYS:
        matches = field_matches(body, key)
        if len(matches) != 1:
            reject(f"state declares {key!r} {len(matches)} times (must be exactly 1)")
        if not matches[0].strip():
            reject(f"state declares an empty {key!r}")
        if matches[0].strip() != expected[key]:
            reject(f"state {key!r} is {matches[0].strip()!r}, expected local "
                   f"{expected[key]!r}")
    execution = field_matches(text, "Execution")
    if len(execution) != 1:
        reject("state must declare exactly one Execution field")
    value = execution[0].strip().upper()
    if value in ARMED_VALUES:
        reject("rendered state carries armed authority; a fresh bundle must be unarmed")
    if value not in UNARMED_EXECUTION:
        reject(f"state Execution {execution[0].strip()!r} is not a recognized unarmed value")
    checkpoint = field_matches(text, "Checkpoint")
    if len(checkpoint) != 1 or checkpoint[0].strip() != "0":
        reject("unarmed state must declare exactly Checkpoint: 0")
    current = text.split("## CURRENT", 1)
    if len(current) != 2:
        reject("state has no ## CURRENT section")
    task = field_matches(current[1], "Task")
    if not task or task[0].strip():
        reject("unarmed state must declare an empty CURRENT Task")
    if ATTEMPT_RE.search(text):
        reject("state carries attempt identifiers; history leakage")
    if source_repo and source_repo in text:
        reject(f"state references source repository {source_repo!r}")


def validate_governance(outputs, source_repo):
    for target in GOVERNANCE_TARGETS:
        data = outputs.get(target)
        if data is None:
            reject(f"bundle rendered without required governance target {target!r}")
        text = data.decode("utf-8")
        if source_repo and source_repo in text:
            reject(f"{target} references source repository {source_repo!r}")
        if PLACEHOLDER_RE.search(text):
            reject(f"{target} has unresolved placeholders")
        if target != "versions/v3/ROUTER.md":
            for match in re.finditer(r"(?m)^(Execution|Authority)[ \t]*:[ \t]*(.*)$", text):
                if match.group(2).strip().upper() in ARMED_VALUES:
                    reject(f"{target} declares armed authority "
                           f"({match.group(1)}: {match.group(2).strip()})")


def main():
    parser = argparse.ArgumentParser(description=__doc__)
    parser.add_argument("--bundle-dir", default=str(Path(__file__).resolve().parent),
                        help="directory holding bundle.json and templates/ (default: this script's directory)")
    parser.add_argument("--source-root", default=None,
                        help="release checkout root for verbatim assets (default: parent of --bundle-dir)")
    parser.add_argument("--target", required=True, help="fresh downstream Git repository")
    parser.add_argument("--package-id", required=True, help="local package identifier declared by the target")
    args = parser.parse_args()

    bundle_dir = Path(args.bundle_dir).resolve()
    manifest = load_manifest(bundle_dir)
    validate_manifest(manifest, bundle_dir)
    source_repo = manifest.get("source", {}).get("repository", "")
    source_root = Path(args.source_root).resolve() if args.source_root else bundle_dir.parent
    identity = resolve_identity(args.target, manifest, args.package_id)
    outputs = collect_verbatim(manifest, source_root)
    outputs.update(render_templates(manifest, bundle_dir, identity, args.package_id))
    check_fresh(args.target, outputs)
    refuse_version_pins(args.target)
    validate_state(manifest, outputs["workflow/v3/state.md"], identity, args.package_id, source_repo)
    validate_governance(outputs, source_repo)

    staging = Path(tempfile.mkdtemp(prefix="cwal-bundle-"))
    try:
        for rel, data in outputs.items():
            dest = staging / rel
            dest.parent.mkdir(parents=True, exist_ok=True)
            if isinstance(data, bytes):
                dest.write_bytes(data)
            else:
                dest.write_text(data, encoding="utf-8")
        for rel in outputs:
            dest = Path(args.target) / rel
            dest.parent.mkdir(parents=True, exist_ok=True)
            shutil.copy2(staging / rel, dest)
    finally:
        shutil.rmtree(staging, ignore_errors=True)
    print(f"RENDERED {len(outputs)} files into {args.target}")
    print(f"  package:    {args.package_id}")
    print(f"  repository: {identity[0]}")
    print(f"  branch:     {identity[1]}")
    print(f"  upstream:   {identity[2]}")
    print("  state:      unarmed (Execution: NONE, Checkpoint: 0, no CURRENT task)")


if __name__ == "__main__":
    main()