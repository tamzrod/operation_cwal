"""Fixture-only publication hook upgrade and rollback checks (E05).

E05 candidate, contrasting the outdated CP244-era push guard with the
corrected guard embodied by runtime/v3/publication.py. The older push_check
silently skipped unexpected targets, while the corrected guard rejects
them. Both guards are modelled here as pure per-line decisions over push
protocol lines so matched old and corrected behaviour can be compared on
identical fixtures.

The hook manager installs, upgrades and rolls back synthetic hook files in
a fixture directory only: branch, exact upstream and state identity is
verified from a state fixture, unknown existing files and partial backups
are refused, rollback is byte-exact from a complete receipted snapshot and
reinstallation is idempotent. Rollback additionally persists the expected
post-upgrade digests and refuses any later edit, removal or symlink of a
managed hook before changing any file or backup (E09). Standard library
only; no installed-hook access, no live Git config changes, no network.
Every input is a disposable temporary fixture and nothing outside the
given directory is touched.
"""

from __future__ import annotations

import hashlib
import json
import os
import re
import shlex
from pathlib import Path

STATE_PATH = "workflow/v3/state.md"
MANAGED = ("pre-commit", "pre-push")
BACKUP_DIR = ".v3-publication.bak"
RECEIPT = "receipt.json"
EXPECTED = "expected.json"
ZERO = "0" * 40
MODE = 0o755

__all__ = [
    "HooksError", "WrongTargetError", "StaleBaselineError",
    "identity", "enrolled_ref", "parse_push_line", "old_guard",
    "corrected_guard", "compare", "hook_script", "install", "upgrade",
    "rollback",
]


class HooksError(ValueError):
    """Raised when a fixture fails a strict identity, guard or backup rule."""


class WrongTargetError(HooksError):
    """A push line names a ref other than the enrolled publication ref."""


class StaleBaselineError(HooksError):
    """A push line carries a zero (missing) old or tip baseline."""


def _field(text, name):
    values = re.findall(r"(?m)^[ \t]*" + re.escape(name) +
                        r":[ \t]*([^\n]*)$", text)
    if len(values) != 1 or not values[0].strip():
        raise HooksError("missing or ambiguous " + name)
    return values[0].strip()


def identity(state_text):
    """Return (target_repository, package, branch, scope, task_path).

    Mirrors the identity gates of runtime/v3/publication.py over a state
    fixture: unique CURRENT section, package/task agreement, exact task
    record path, non-degenerate branch and a trusted upstream that is
    exactly 'origin/<branch>'.
    """
    if state_text.count("## CURRENT\n") != 1:
        raise HooksError("ambiguous CURRENT")
    header, current = state_text.split("## CURRENT\n")
    current = current.split("\n## ")[0]
    package = _field(header, "Package ID")
    branch = _field(header, "Branch")
    task = _field(current, "Task")
    path = _field(current, "Task record")
    if not (re.fullmatch(r"[A-Za-z0-9_-]+", package)
            and task.startswith(package + "-")
            and re.fullmatch(r"[A-Za-z0-9_.-]+", task)
            and path == "workflow/v3/tasks/" + task + ".md"):
        raise HooksError("invalid task identity")
    if branch.startswith(("-", "refs/")):
        raise HooksError("invalid branch")
    if _field(header, "Trusted upstream") != "origin/" + branch:
        raise HooksError("invalid upstream")
    scope = _field(header, "Scope").split(";")[0]
    if not re.fullmatch(r"V3-ROAD-[0-9]+", scope):
        raise HooksError("invalid scope")
    return (_field(header, "Target repository"), package, branch,
            scope, path)


def enrolled_ref(state_text):
    """Return the exact publication ref 'refs/heads/<branch>' for state."""
    return "refs/heads/" + identity(state_text)[2]


def parse_push_line(line):
    """Strictly split one pre-push protocol line into four tokens."""
    parts = line.split()
    if len(parts) != 4:
        raise HooksError("malformed push line")
    ref, tip, target, old = parts
    if not (re.fullmatch(r"[0-9a-f]{40}", tip)
            and re.fullmatch(r"[0-9a-f]{40}", old)):
        raise HooksError("malformed push line")
    return ref, tip, target, old


def old_guard(line, enrolled):
    """CP244-era decision: silently skip anything not exactly enrolled.

    Returns 'accept' only for lines naming the enrolled ref; every other
    target (and any zero baseline on it) passes without objection, which
    is the outdated behaviour the upgrade replaces.
    """
    _, tip, target, old = parse_push_line(line)
    if target != enrolled:
        return "skip"
    return "accept"


def corrected_guard(line, enrolled):
    """Corrected decision mirroring runtime/v3/publication.py push_check.

    Rejects a wrong publication ref and a missing published baseline
    (zero old or tip); accepts only fully specified lines for the exact
    enrolled ref. Object-level ancestry checks need live Git objects and
    are out of fixture scope.
    """
    _, tip, target, old = parse_push_line(line)
    if target != enrolled:
        raise WrongTargetError("wrong publication ref: " + target)
    if old == ZERO:
        raise StaleBaselineError("missing published baseline")
    if tip == ZERO:
        raise StaleBaselineError("missing publication tip")
    return "accept"


def compare(lines, enrolled):
    """Return per-line (line, old_verdict, corrected_verdict) rows.

    corrected_verdict is 'accept' or 'reject:<ExceptionName>'; the rows
    expose exactly where the outdated silent skip diverges from the
    corrected rejection on identical input.
    """
    rows = []
    for line in lines:
        old = old_guard(line, enrolled)
        try:
            fixed = corrected_guard(line, enrolled)
        except HooksError as exc:
            fixed = "reject:" + type(exc).__name__
        rows.append((line, old, fixed))
    return rows


def hook_script(root, branch, name, dest):
    """Return the exact synthetic hook wrapper bytes for one name."""
    return (
        "#!/bin/sh\n"
        "# V3 learning publication\n"
        "[ \"$(pwd -P)\" = " + shlex.quote(str(root)) + " ] || exit 0\n"
        "[ \"$(git symbolic-ref -q HEAD)\" = "
        + shlex.quote("refs/heads/" + branch) + " ] || exit 0\n"
        "if command -v python3 >/dev/null 2>&1; then\n"
        "    exec python3 " + shlex.quote(str(dest / "publication.py"))
        + " " + name + " \"$@\"\n"
        "fi\n"
        "exec python " + shlex.quote(str(dest / "publication.py"))
        + " " + name + " \"$@\"\n"
    ).encode()


def _regular(path):
    if path.is_symlink():
        raise HooksError("symlink hook: " + str(path))
    if path.exists() and not path.is_file():
        raise HooksError("not a regular file: " + str(path))


def _check_dir(hooks_dir):
    hooks_dir = Path(hooks_dir)
    if not hooks_dir.is_dir():
        raise HooksError("missing fixture hooks directory")
    for entry in sorted(hooks_dir.iterdir()):
        if entry.name == BACKUP_DIR:
            if entry.is_symlink() or not entry.is_dir():
                raise HooksError("invalid backup directory: " + entry.name)
            continue
        if entry.name not in MANAGED:
            raise HooksError("unknown existing file: " + entry.name)
        _regular(entry)
    return hooks_dir


def _write(path, data):
    with open(path, "wb") as handle:
        handle.write(data)
    os.chmod(path, MODE)


def _scripts(hooks_dir, root, branch):
    return {name: hook_script(root, branch, name, Path(hooks_dir).resolve())
            for name in MANAGED}


def install(hooks_dir, root, branch):
    """Idempotently (re)install the corrected managed hooks.

    Refuses unknown existing files and any managed hook whose current
    bytes differ from the requested template (an unknown hook is never
    overwritten in place). Returns the names actually created; an
    identical reinstall creates nothing and changes no bytes.
    """
    hooks_dir = _check_dir(hooks_dir)
    scripts = _scripts(hooks_dir, root, branch)
    created = []
    for name in MANAGED:
        path = hooks_dir / name
        _regular(path)
        if path.exists():
            if path.read_bytes() != scripts[name]:
                raise HooksError("existing hook with unknown content: " + name)
            continue
        _write(path, scripts[name])
        created.append(name)
    return created


def _snapshot(hooks_dir, current):
    """Refuse a stale backup, then write a complete receipted snapshot."""
    backup = hooks_dir / BACKUP_DIR
    if backup.exists():
        raise HooksError("stale or partial backup already present")
    receipt = {name: {"sha256": hashlib.sha256(current[name]).hexdigest(),
                      "size": len(current[name])}
               for name in MANAGED}
    for name in MANAGED:
        if (hooks_dir / name).read_bytes() != current[name]:
            raise HooksError("hook changed during backup: " + name)
    backup.mkdir()
    for name in MANAGED:
        (backup / name).write_bytes(current[name])
    (backup / RECEIPT).write_text(json.dumps(receipt, sort_keys=True))
    return receipt


def _record_expected(hooks_dir, scripts):
    """Persist the expected post-upgrade digests beside the snapshot."""
    digest = {name: {"sha256": hashlib.sha256(data).hexdigest(),
                     "size": len(data)}
              for name, data in scripts.items()}
    (hooks_dir / BACKUP_DIR / EXPECTED).write_text(
        json.dumps(digest, sort_keys=True))


def upgrade(hooks_dir, root, branch):
    """Snapshot the current install, then install the corrected hooks.

    The directory must already hold a complete managed install; unknown
    files, symlinks and missing hooks are refused. Returns
    (backed_up, written) tuples of managed hook names. The expected
    post-upgrade digests are persisted in the backup so a later rollback
    can prove the live hooks were not edited after the upgrade.
    """
    hooks_dir = _check_dir(hooks_dir)
    for name in MANAGED:
        _regular(hooks_dir / name)
        if not (hooks_dir / name).exists():
            raise HooksError("incomplete install, missing hook: " + name)
    current = {name: (hooks_dir / name).read_bytes() for name in MANAGED}
    _snapshot(hooks_dir, current)
    scripts = _scripts(hooks_dir, root, branch)
    written = []
    for name in MANAGED:
        _write(hooks_dir / name, scripts[name])
        written.append(name)
    _record_expected(hooks_dir, scripts)
    return tuple(MANAGED), tuple(written)


def _verify_backup(backup):
    """Load the receipt and require a complete, untampered snapshot."""
    if not backup.is_dir():
        raise HooksError("missing backup")
    entries = sorted(p.name for p in backup.iterdir())
    if entries != sorted([*MANAGED, RECEIPT, EXPECTED]):
        raise HooksError("partial or unknown backup contents")
    for name in MANAGED:
        _regular(backup / name)
    try:
        receipt = json.loads((backup / RECEIPT).read_text())
    except (OSError, ValueError) as exc:
        raise HooksError("unreadable backup receipt") from exc
    if not isinstance(receipt, dict) or set(receipt) != set(MANAGED):
        raise HooksError("invalid backup receipt")
    for name in MANAGED:
        data = (backup / name).read_bytes()
        entry = receipt[name]
        if (entry.get("sha256") != hashlib.sha256(data).hexdigest()
                or entry.get("size") != len(data)):
            raise HooksError("backup receipt mismatch: " + name)


def _load_expected(backup):
    """Load and validate the persisted expected post-upgrade digests."""
    path = backup / EXPECTED
    if not path.exists():
        raise HooksError("missing expected post-upgrade digests")
    _regular(path)
    try:
        digest = json.loads(path.read_text())
    except (OSError, ValueError) as exc:
        raise HooksError("unreadable expected digest record") from exc
    if not isinstance(digest, dict) or set(digest) != set(MANAGED):
        raise HooksError("invalid expected digest record")
    for name in MANAGED:
        entry = digest[name]
        if (not isinstance(entry, dict)
                or not re.fullmatch(r"[0-9a-f]{64}",
                                    str(entry.get("sha256", "")))
                or not isinstance(entry.get("size"), int)):
            raise HooksError("invalid expected digest entry: " + name)
    return digest


def _verify_live_matches_upgrade(hooks_dir, digest):
    """Require every live hook to still match its post-upgrade digest.

    An edit, a missing file or a symlink after the upgrade means the
    install is no longer the one the snapshot describes; rollback must
    refuse before changing any file or backup.
    """
    for name in MANAGED:
        path = hooks_dir / name
        if not path.exists():
            raise HooksError("missing managed hook after upgrade: " + name)
        _regular(path)
        data = path.read_bytes()
        entry = digest[name]
        if (entry["sha256"] != hashlib.sha256(data).hexdigest()
                or entry["size"] != len(data)):
            raise HooksError("hook edited after upgrade: " + name)


def rollback(hooks_dir):
    """Restore the snapshot byte-exactly, then remove it.

    Refuses a missing backup, partial or unknown backup contents, any
    receipt/digest mismatch and any live hook that was edited, removed
    or symlinked after the upgrade; on refusal no file and no backup is
    changed. On success the live hooks first provably still match the
    persisted expected post-upgrade digests, the restored bytes equal the
    snapshot bytes exactly and the backup directory is gone.
    """
    hooks_dir = _check_dir(hooks_dir)
    backup = hooks_dir / BACKUP_DIR
    _verify_backup(backup)
    digest = _load_expected(backup)
    _verify_live_matches_upgrade(hooks_dir, digest)
    for name in MANAGED:
        data = (backup / name).read_bytes()
        _write(hooks_dir / name, data)
    for name in (*MANAGED, RECEIPT, EXPECTED):
        (backup / name).unlink()
    backup.rmdir()
