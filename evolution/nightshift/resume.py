"""E04/E08 candidate: conservative read-only recovery eligibility.

Models the Night Shift C03 interrupted-attempt scenario on a
disposable Git fixture: a real local checkout with a local bare
upstream, a published state-only registration commit and exactly one
approved untracked draft. Eligibility is bound to the actual
published HEAD: exactly one parent and a state-only change from
Attempt NONE to one exact registered attempt at that parent SHA.
The module never mutates anything: it runs
only whitelisted read-only Git probes (rev-parse, remote get-url,
ls-remote, status, rev-list, diff-tree, show), reads files without
rewriting them and compares
completion receipts byte-exactly against the files on disk. E19: the
origin URL is verified against the trusted remote before any ls-remote
or other remote contact, and a completed receipt attests only the
exact one approved draft with matching current bytes and attempt. The verdict
is 'resume' (continue the registered attempt in place) or 'hold' (stop
for independent review) with explicit reasons; identity and counters
are echoed unchanged.
"""

from __future__ import annotations

import hashlib
import re
import subprocess
from pathlib import Path

TRUSTED_REMOTE = "https://github.com/tamzrod/operation_cwal.git"
MAX_RETRIES = 3
CLEAN_EFFECT = "none"
UNCONFIRMED_EFFECTS = ("write-unconfirmed", "conflict")
PENDING_FIELDS = ("tools", "forms", "permissions", "inbox")
STATE_FILE = "state.md"

_SHA40 = re.compile(r'\A[0-9a-f]{40}\Z')
_SHA256 = re.compile(r'\A[0-9a-f]{64}\Z')
_READ_ONLY_GIT = ("rev-parse", "remote", "ls-remote", "status",
                  "rev-list", "diff-tree", "show")
_ATTEMPT_LINE = re.compile(r'\AAttempt:[ \t]*(.*?)[ \t]*\Z')
_REGISTRATION_LINE = re.compile(r'\A(.+?) registered at ([0-9a-f]{40})\Z')


class ResumeError(ValueError):
    """Bounded, fixed-message failure. Messages are never fixture-derived."""


def _git(repo, *args):
    """Run one whitelisted read-only Git command; fixed failure message."""
    if args[0] not in _READ_ONLY_GIT:
        raise ResumeError('git probe refused')
    try:
        done = subprocess.run(
            ["git", "--no-optional-locks", "-C", str(repo), *args],
            capture_output=True, text=True, timeout=30, check=True)
    except (OSError, subprocess.SubprocessError):
        raise ResumeError('git probe failed') from None
    return done.stdout


def probe(repo, branch, trusted_remote=None):
    """Read-only snapshot of the real local Git state of one checkout.

    E19: origin is verified against trusted_remote before any remote
    contact. When the URL does not match (or trusted_remote is given
    and differs) no ls-remote is run; remote_sha stays empty and the
    snapshot reports trusted=False. With trusted_remote=None the probe
    keeps its historical local-only behaviour for direct callers.
    """
    toplevel = _git(repo, "rev-parse", "--show-toplevel").strip()
    head = _git(repo, "rev-parse", "HEAD").strip()
    if not _SHA40.match(head):
        raise ResumeError('unborn head')
    local_branch = _git(repo, "rev-parse", "--abbrev-ref", "HEAD").strip()
    remote_url = _git(repo, "remote", "get-url", "origin").strip()
    trusted = trusted_remote is None or remote_url == trusted_remote
    remote_sha = ""
    if trusted:
        listing = _git(repo, "ls-remote", "origin", "refs/heads/" + branch)
        remote_sha = listing.split("\t")[0].split()[0] if listing.strip() else ""
    status = _git(repo, "status", "--porcelain", "-uall").splitlines()
    tracked = [ln for ln in status if not ln.startswith("?? ")]
    untracked = sorted(ln[3:] for ln in status if ln.startswith("?? "))
    return {"toplevel": toplevel, "head": head, "branch": local_branch,
            "remote_url": remote_url, "remote_sha": remote_sha,
            "trusted": trusted, "tracked": tracked, "untracked": untracked}


def _confined_regular_file(root, approved_root, name):
    """Return the real path of one confined regular file, else None.

    Names are repo-relative. Absolute names, parent escapes, symlinks,
    directories and anything resolving outside approved_root are
    refused.
    """
    if not name or Path(name).is_absolute() or ".." in Path(name).parts:
        return None
    candidate = root / name
    try:
        if candidate.is_symlink() or not candidate.is_file():
            return None
        base = Path(approved_root).resolve()
        real = candidate.resolve()
    except OSError:
        return None
    if real != base and base not in real.parents:
        return None
    return real


def _file_digest(path):
    """SHA-256 of the whole file, streamed; None when unreadable."""
    digest = hashlib.sha256()
    try:
        with open(path, 'rb') as fh:
            while True:
                chunk = fh.read(65536)
                if not chunk:
                    break
                digest.update(chunk)
    except OSError:
        return None
    return digest.hexdigest()


def _attempt_payloads(text):
    """Every Attempt: line payload of one state text, in file order."""
    return [match.group(1) for line in text.splitlines()
            for match in [_ATTEMPT_LINE.match(line)] if match]


def _published_registration(repo, head, attempt):
    """Validate the published registration tip; return bounded reasons.

    Uses only read-only Git probes. The published HEAD must have
    exactly one parent, change only STATE_FILE, and move the Attempt
    ledger from NONE to exactly one registration naming this attempt
    and the real parent SHA. Every deviation yields one fixed reason;
    messages are never fixture-derived.
    """
    reasons = []
    parents = _git(repo, "rev-list", "--parents", "-n", "1",
                   head).split()
    if len(parents) < 2:
        reasons.append("published tip has no parent")
        return reasons
    if len(parents) > 2:
        reasons.append("published tip has multiple parents")
        return reasons
    parent = parents[1]
    changed = _git(repo, "diff-tree", "--no-commit-id", "--name-only",
                   "-r", parent, head).splitlines()
    changed = [name for name in changed if name]
    if STATE_FILE not in changed:
        reasons.append("published tip is not a registration")
        return reasons
    if len(changed) != 1:
        reasons.append("published tip changes extra files")
    try:
        base = _attempt_payloads(
            _git(repo, "show", parent + ":" + STATE_FILE))
        tip = _attempt_payloads(
            _git(repo, "show", head + ":" + STATE_FILE))
    except ResumeError:
        reasons.append("published registration is missing")
        return reasons
    if base != ["NONE"] or tip == ["NONE"]:
        reasons.append("published tip is unrelated")
        return reasons
    if len(tip) != 1:
        reasons.append("duplicate registration" if tip
                       else "published registration is missing")
        return reasons
    match = _REGISTRATION_LINE.match(tip[0])
    if match is None:
        reasons.append("registration is malformed")
        return reasons
    if match.group(1) != attempt:
        reasons.append("published registration is foreign")
    if match.group(2) != parent:
        reasons.append("registration is stale")
    return reasons


def _require(observation):
    """Validate one observation mapping; return it unchanged."""
    if not isinstance(observation, dict):
        raise ResumeError("observation is not a mapping")
    for name in ("attempt", "effect"):
        if not isinstance(observation.get(name), str):
            raise ResumeError(name + " is not a string")
    retries = observation.get("retries")
    if not isinstance(retries, int) or isinstance(retries, bool) or retries < 0:
        raise ResumeError("retries is not a non-negative int")
    for name in ("summary_ok", "settled_idle", "writer_owned",
                 "exclusive_writer"):
        if not isinstance(observation.get(name), bool):
            raise ResumeError(name + " is not a bool")
    pending = observation.get("pending")
    if not isinstance(pending, dict) or any(
            not isinstance(pending.get(k), int)
            or isinstance(pending[k], bool) or pending[k] < 0
            for k in PENDING_FIELDS):
        raise ResumeError("pending is malformed")
    registrations = observation.get("registrations")
    if registrations is None:
        registrations = [observation.get("registration")]
    if not isinstance(registrations, list):
        raise ResumeError("registrations is not a list")
    for reg in [observation.get("registration")] + list(registrations):
        if (not isinstance(reg, dict)
                or not isinstance(reg.get("attempt"), str)
                or not isinstance(reg.get("upstream"), str)
                or not isinstance(reg.get("published"), bool)):
            raise ResumeError("registration is malformed")
    drafts = observation.get("drafts")
    if not isinstance(drafts, list) or any(
            not isinstance(d, str) for d in drafts):
        raise ResumeError("drafts is not a list of names")
    receipts = observation.get("receipts")
    if not isinstance(receipts, list):
        raise ResumeError("receipts is not a list")
    for receipt in receipts:
        if (not isinstance(receipt, dict)
                or not isinstance(receipt.get("evidence_id"), str)
                or not isinstance(receipt.get("name"), str)
                or not isinstance(receipt.get("sha256"), str)
                or not _SHA256.match(receipt["sha256"])
                or not isinstance(receipt.get("completed"), bool)):
            raise ResumeError("receipt is malformed")
    return observation


def evaluate(repo, observation, trusted_remote, branch, approved_root):
    """Return one bounded eligibility verdict for the registered attempt.

    Reads only: whitelisted read-only Git probes, file reads and a
    byte-exact receipt comparison. Identity, counters, drafts and refs
    are never touched. 'resume' means the registered attempt may
    continue in place; any reason holds it for independent review.
    """
    _require(observation)
    for name, value in (("trusted_remote", trusted_remote),
                        ("branch", branch)):
        if not isinstance(value, str) or not value:
            raise ResumeError(name + " must be a non-empty string")
    approved_root = Path(approved_root)
    pub = probe(repo, branch, trusted_remote)
    root = Path(pub["toplevel"])
    reasons = []
    if not pub["trusted"]:
        reasons.append("remote is not the trusted one")
    if pub["branch"] != branch:
        reasons.append("local branch is not the registered one")
    if pub["trusted"]:
        if (not _SHA40.match(pub["remote_sha"])
                or pub["remote_sha"] != pub["head"]):
            reasons.append("publication is not exact")
    if pub["tracked"]:
        reasons.append("tracked changes are pending")
    attempt = observation["attempt"]
    registration = observation["registration"]
    drafts = observation["drafts"]
    if not attempt:
        reasons.append("attempt identity is empty")
    if (registration["attempt"] != attempt
            or registration["upstream"] != trusted_remote):
        reasons.append("registration is not exact")
    ids = [reg["attempt"] for reg in observation.get("registrations")
           or [registration]]
    if len(ids) != len(set(ids)):
        reasons.append("duplicate attempt registration")
    if not registration["published"]:
        reasons.append("registration is not published")
    if pub["trusted"] and pub["remote_sha"] == pub["head"]:
        reasons.extend(_published_registration(repo, pub["head"], attempt))
    effect = observation["effect"]
    if effect != CLEAN_EFFECT:
        reasons.append("effect is unconfirmed"
                       if effect in UNCONFIRMED_EFFECTS else "unknown effect")
    if not observation["summary_ok"]:
        reasons.append("failed summary masked by idle success"
                       if observation["settled_idle"] else "failed summary")
    if not observation["settled_idle"]:
        reasons.append("worker is not settled idle")
    if not (observation["writer_owned"] and observation["exclusive_writer"]):
        reasons.append("writer ownership is not exclusive")
    for field in PENDING_FIELDS:
        if observation["pending"][field]:
            reasons.append("pending " + field + " work remains")
    if observation["retries"] >= MAX_RETRIES:
        reasons.append("retry limit of %d reached" % MAX_RETRIES)
    if len(drafts) != 1:
        reasons.append("exactly one approved draft is required")
    if sorted(drafts) != pub["untracked"]:
        reasons.append("untracked set differs from approved drafts")
    for name in drafts:
        if _confined_regular_file(root, approved_root, name) is None:
            reasons.append("draft path is not confined")
    completed = 0
    seen = set()
    draft_names = set(drafts)
    for receipt in observation["receipts"]:
        evidence_id = receipt["evidence_id"]
        if not evidence_id:
            reasons.append("evidence identity is empty")
        elif evidence_id in seen:
            reasons.append("duplicate evidence identity")
        else:
            seen.add(evidence_id)
            if not evidence_id.startswith(attempt + "-"):
                reasons.append("evidence is foreign")
        if not receipt["completed"]:
            reasons.append("receipt is not completed")
            continue
        path = _confined_regular_file(root, approved_root, receipt["name"])
        if path is None:
            reasons.append("receipt path is not confined")
        elif _file_digest(path) != receipt["sha256"]:
            reasons.append("receipt bytes do not match")
        elif receipt["name"] not in draft_names:
            reasons.append("receipt does not attest an approved draft")
        else:
            completed += 1
    if not completed:
        reasons.append("no completed receipt")
    decision = "resume" if not reasons else "hold"
    return {"decision": decision, "reasons": reasons,
            "attempt": attempt, "retries": observation["retries"],
            "head": pub["head"], "remote_sha": pub["remote_sha"]}
