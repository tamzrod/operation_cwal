"""E21-E27 Isolated product candidate — deterministic offline exporter.

Builds a product-only file tree from an explicit allowlist of
evolution/nightshift offline modules, tests and required baseline
fixtures frozen through E20. Output is staged privately on the
destination filesystem and published as one complete tree with a
single atomic renameat2 RENAME_NOREPLACE; a competing entry is never
overwritten, merged or removed, and unsupported platforms fail
closed. The export is never an actual branch or PR. This exporter
and its tests are excluded from their own output. Live state,
workflow, roadmap, AGENTS, instructions, installed hooks, branch
control and .git are never exported. Since E24 any destination
inside the repository root containing evolution — siblings, hidden
directories, the root itself and normalized aliases — is refused.
Since E26 staging creation, writes and cleanup are directory-relative
operations anchored to the pinned parent and private staging
descriptors; cleanup verifies ownership before deleting, preserves
unrelated replacement entries and reports its own failures instead
of ignoring them. Since E27 the original lexical __file__ path is
validated before SOURCE_ROOT resolution: a linked module file, a
symlinked checkout ancestor or '..' traversal is refused at import
time, before any export write. Since E29 publication is bound
to the owned private staging tree: the rename source identity is
verified at the actual publication boundary against a pinned
directory descriptor, the final target is verified against the
pinned tree before success, and substituted, missing or linked
sources are refused without deleting unverified entries. Since E30
a failed staging acquisition releases every acquired descriptor
and removes the verified owned empty scratch relative to the
pinned parent, preserving replacements and payloads and surfacing
cleanup errors or ownership uncertainty alongside the primary
failure. Since E32 staging acceptance fails closed: the
creation-time anchor must be valid, the opened descriptor and the
current entry must match that anchor and the accepted staging
must be empty, so a replaced or populated entry is refused before
any write and never adopted as owned.
Standard library only; no network is ever used.
"""
import contextvars
import ctypes
import ctypes.util
import errno
import os
import platform
import stat
import sys
from collections import namedtuple
from pathlib import Path


class ExportError(RuntimeError):
    """Raised when the export would violate an isolation rule."""


class PublishError(RuntimeError):
    """Atomic no-replace publication failed at the OS boundary."""

    def __init__(self, code, message):
        super().__init__('renameat2 errno %s: %s' % (code, message))
        self.code = code


def _checked(path):
    """Validate the original lexical components of a path (E22).

    Checks the untouched lexical form before any resolution: a
    '..' component is refused outright, and every ancestor plus the
    path itself must exist as a non-symlink component, so symlinked
    ancestors, the path itself and dangling links are all rejected.
    Returns the path unchanged when clean.
    """
    path = Path(path)
    if '..' in path.parts:
        raise ExportError('traversal refused: %s' % path)
    for ancestor in reversed(list(path.parents)):
        if ancestor.is_symlink():
            raise ExportError('symlinked path refused: %s' % ancestor)
    if path.is_symlink():
        raise ExportError('symlinked path refused: %s' % path)
    return path


def _validated_source_root(file):
    """Validate the untouched lexical module path before resolution
    (E27).

    A '..' component, a symlinked module file or any symlinked
    ancestor — including the checkout root itself — is refused at
    import time, before SOURCE_ROOT is resolved and before any
    export write, including fixture and baseline reads.
    """
    return _checked(Path(file)).resolve().parent


SOURCE_ROOT = _validated_source_root(__file__)
_EVOLUTION = SOURCE_ROOT.parent
CHECKOUT_ROOT = _EVOLUTION.parent  # E24: repo root containing evolution

MODULES = (
    'acceptance_budget.py',
    'acceptance_handoff.py',
    'boundary.py',
    'budget.py',
    'evidence.py',
    'fidelity.py',
    'handoff.py',
    'hooks.py',
    'integration.py',
    'ordinal.py',
    'prepr.py',
    'resume.py',
)
TESTS = (
    'test_acceptance_handoff.py',
    'test_boundary.py',
    'test_budget.py',
    'test_evidence.py',
    'test_fidelity.py',
    'test_handoff.py',
    'test_hooks.py',
    'test_integration.py',
    'test_ordinal.py',
    'test_prepr.py',
    'test_resume.py',
)
BASELINE = (
    'baseline/__init__.py',
    'baseline/lookup.py',
    'baseline/recovery.py',
    'baseline/samples.json',
    'baseline/summary.py',
)
FIXTURES = {
    'tests/fixtures/transition.py': _EVOLUTION / 'transition.py',
}

SELF_EXCLUDED = ('candidate.py', 'test_candidate.py')
BOUNDARY = 'test_boundary.py'
STAGE_PREFIX = '.e23-stage-'
RENAME_NOREPLACE = 1
_SYSCALL_NUMBERS = {'x86_64': 315, 'aarch64': 276}
BOUNDARY_OLD = ("TRANSITION = (Path(__file__).resolve().parents[2]\n"
                "              / 'evolution' / 'transition.py')")
BOUNDARY_NEW = ("TRANSITION = (Path(__file__).resolve().parent\n"
                "              / 'tests' / 'fixtures' / 'transition.py')")
LIMITS = ('offline, standard library only; product-only tree staged '
          'privately and published atomically with no replacement; '
          'never a branch or PR; exporter and its tests excluded '
          'from their own output; no live state, workflow, roadmap, '
          'AGENTS, instructions, installed hooks, branch control '
          'or .git; no destination inside the repository root '
          'containing evolution is ever written; linked or '
          'traversed module source paths are refused before '
          'resolution; transition.py exported strictly as a test '
          'fixture under tests/fixtures')


def _plan():
    """Ordered (relative path, source path) pairs from the allowlist."""
    entries = [(name, SOURCE_ROOT / name)
               for name in MODULES + TESTS + BASELINE]
    entries.extend(sorted(FIXTURES.items()))
    return entries


def _relocate(data):
    """Adjust the exported test_boundary fixture reference only."""
    old = BOUNDARY_OLD.encode()
    if data.count(old) != 1:
        raise ExportError('boundary reference not found exactly once')
    return data.replace(old, BOUNDARY_NEW.encode())


def _inside(path, root):
    try:
        path.resolve().relative_to(root.resolve())
        return True
    except ValueError:
        return False


def _load_renameat2():
    """Resolve a libc renameat2, or None when the platform is
    unsupported. Prefers the glibc symbol, then the raw syscall on
    the two known architectures; everything else fails closed."""
    if sys.platform != 'linux':
        return None
    try:
        libc = ctypes.CDLL(ctypes.util.find_library('c') or 'libc.so.6',
                           use_errno=True)
    except OSError:
        return None
    symbol = getattr(libc, 'renameat2', None)
    if symbol is not None:
        symbol.argtypes = [ctypes.c_int, ctypes.c_char_p, ctypes.c_int,
                           ctypes.c_char_p, ctypes.c_uint]
        symbol.restype = ctypes.c_int
        return symbol
    number = _SYSCALL_NUMBERS.get(platform.machine())
    syscall = getattr(libc, 'syscall', None)
    if number is None or syscall is None:
        return None
    syscall.restype = ctypes.c_long
    syscall.argtypes = ([ctypes.c_long, ctypes.c_int, ctypes.c_char_p,
                         ctypes.c_int, ctypes.c_char_p, ctypes.c_uint])

    def raw(olddirfd, oldpath, newdirfd, newpath, flags):
        return ctypes.c_long(
            syscall(number, olddirfd, oldpath, newdirfd, newpath,
                    flags)).value

    return raw


def _publish_function():
    """Cached no-replace publisher raising PublishError on failure."""
    global _PUBLISH_FN
    if _PUBLISH_FN is _UNRESOLVED:
        _PUBLISH_FN = _load_renameat2()
    symbol = _PUBLISH_FN
    if symbol is None:
        return None

    def publish(olddirfd, oldpath, newdirfd, newpath, flags):
        bind = _PUBLISH_BIND.get()
        if bind is not None:
            # E29: bind the rename to the pinned private staging
            # tree at the actual publication boundary. A
            # substituted seam, source or flags is refused here,
            # before the syscall; a check only before calling the
            # wrapper is never the sole defence.
            if (olddirfd != bind.parent_fd
                    or newdirfd != bind.parent_fd
                    or oldpath != bind.name
                    or newpath != bind.target
                    or flags != RENAME_NOREPLACE):
                raise ExportError('publish seam substitution refused')
            _verify_source(bind, olddirfd, oldpath)
        ctypes.set_errno(0)
        result = symbol(olddirfd, os.fsencode(oldpath), newdirfd,
                        os.fsencode(newpath), flags)
        if result != 0:
            code = ctypes.get_errno()
            raise PublishError(code, os.strerror(code))
        if bind is not None:
            # E29: verify the published target against the pinned
            # tree before any success is reported.
            _verify_target(bind, newdirfd, newpath)

    return publish


def _pin_parent(parent):
    """Open the destination parent and pin its identity.

    Stat the path, open it with O_DIRECTORY|O_NOFOLLOW and require
    the descriptor to describe the very same directory. Symlinked,
    swapped or missing parents are refused before any staging."""
    try:
        before = os.stat(str(parent))
        descriptor = os.open(str(parent),
                             os.O_RDONLY | os.O_DIRECTORY | os.O_NOFOLLOW)
    except OSError as exc:
        raise ExportError('destination parent unusable: %s' % parent) \
            from exc
    after = os.fstat(descriptor)
    if (before.st_dev, before.st_ino) != (after.st_dev, after.st_ino):
        os.close(descriptor)
        raise ExportError('destination parent identity race refused')
    return descriptor


def _identity(info):
    """(device, inode) identity pair of a stat result or descriptor."""
    return (info.st_dev, info.st_ino)


def _make_staging(parent_fd):
    """Create a private staging directory relative to the pinned
    parent descriptor (E26).

    The name is created with mkdir against dir_fd (O_CREAT is
    invalid with O_DIRECTORY on Linux), never through the
    destination path, and is then reopened with O_NOFOLLOW and
    pinned by identity. Returns
    (name, descriptor, identity); the caller owns the descriptor.
    Since E30 ownership of the created entry is tracked from the
    moment mkdir succeeds: the entry identity is anchored with a
    creation-time stat, and if opening or pinning the descriptor
    fails afterwards, every acquired descriptor is closed and the
    verified owned empty scratch is removed relative to the pinned
    parent, so a failed acquisition never leaks a staging
    directory. Replacements, payloads and cleanup refusals are
    preserved and reported alongside the primary failure.

    Since E32 acceptance fails closed: the creation-time anchor
    must be valid, the opened descriptor's fstat identity and the
    current entry under the name must both match the anchor, and
    the accepted staging must be empty. A missing anchor, a
    mismatched identity or unexpected contents refuse the staging
    before any write; a replacement is never adopted as owned,
    because pinning the replacement's own identity would let a
    later cleanup delete foreign content or a false success
    report an exported tree that is not the private scratch.

    Residual OS race assumptions (E32): between a successful
    mkdir and the first anchor stat an attacker with write access
    to the pinned parent can still replace the entry, so the
    anchor records whatever identity exists at first stat and is
    trusted, not reconstructed. That window is bounded, not
    closed: the descriptor and current entry must match the
    anchor, acceptance requires an empty directory, publication
    stays a single atomic renameat2 RENAME_NOREPLACE against the
    pinned parent, and unverified entries are never removed."""
    for _ in range(64):
        name = STAGE_PREFIX + os.urandom(8).hex()
        try:
            os.mkdir(name, 0o700, dir_fd=parent_fd)
        except FileExistsError:
            continue
        # E30/E32: ownership is tracked from here; the
        # creation-time anchor must exist for the staging to be
        # acceptable, and every failure path must release the
        # acquired descriptors and the verified owned empty
        # scratch before the primary failure surfaces.
        anchor = None
        try:
            anchor = _identity(os.stat(name, dir_fd=parent_fd,
                                       follow_symlinks=False))
        except OSError:
            anchor = None
        descriptor = None
        try:
            if anchor is None:
                raise ExportError(
                    'staging ownership anchor missing: %s' % name)
            descriptor = _open_dir_rel(parent_fd, name)
            if _identity(os.fstat(descriptor)) != anchor:
                raise ExportError(
                    'staging identity mismatch refused: %s' % name)
            entry = os.stat(name, dir_fd=parent_fd,
                            follow_symlinks=False)
            if (not stat.S_ISDIR(entry.st_mode)
                    or _identity(entry) != anchor):
                raise ExportError(
                    'staging entry identity mismatch refused: %s'
                    % name)
            if os.listdir(descriptor):
                raise ExportError(
                    'staging contents unexpected refused: %s' % name)
            return name, descriptor, anchor
        except BaseException as exc:
            _release_partial_staging(parent_fd, name, descriptor,
                                     anchor, exc)
            raise
    raise ExportError('staging slot exhaustion refused')


def _release_partial_staging(parent_fd, name, descriptor, anchor,
                            primary):
    """Release a partially acquired staging entry (E30).

    Closes every descriptor acquired during the failed
    acquisition. The created entry is then removed only when it
    is verified as this exporter's own empty scratch relative to
    the pinned parent: it must still exist, carry the identity
    anchored at creation and be a directory, and rmdir removes it
    only while empty, so a replaced entry, an injected payload or
    any foreign tree is preserved instead of blindly removed.
    When ownership could not be anchored, or the entry cannot be
    verified, nothing is removed and the uncertainty is attached
    to the primary failure as a note so it surfaces alongside it.
    """
    notes = []
    if descriptor is not None:
        try:
            os.close(descriptor)
        except OSError as exc:
            notes.append('descriptor close failed: %s' % exc)
    try:
        entry = os.stat(name, dir_fd=parent_fd, follow_symlinks=False)
    except FileNotFoundError:
        return  # the entry is already gone; nothing owned remains
    except OSError as exc:
        notes.append('ownership unverifiable, entry preserved: %s' % exc)
    else:
        identity = _identity(entry)
        if anchor is not None and identity != anchor:
            notes.append('entry replaced, preserved: %s' % name)
        elif not stat.S_ISDIR(entry.st_mode):
            notes.append('entry not a directory, preserved: %s' % name)
        elif anchor is None:
            notes.append('ownership uncertain, scratch preserved: %s'
                         % name)
        else:
            try:
                os.rmdir(name, dir_fd=parent_fd)
            except OSError as exc:
                notes.append('removal refused, scratch preserved: %s'
                             % exc)
    if notes:
        primary.add_note('staging acquisition cleanup: %s'
                         % '; '.join(notes))


def _mkdir_rel(parent_fd, name):
    """Idempotent mkdir through a directory descriptor."""
    try:
        os.mkdir(name, dir_fd=parent_fd)
    except FileExistsError:
        pass


def _open_dir_rel(parent_fd, name):
    """Open a child directory relative to a descriptor, no follow."""
    return os.open(name, os.O_RDONLY | os.O_DIRECTORY | os.O_NOFOLLOW,
                   dir_fd=parent_fd)


def _write_rel(parent_fd, name, data):
    """Create-or-refuse and write one blob through a descriptor."""
    descriptor = os.open(
        name, os.O_WRONLY | os.O_CREAT | os.O_EXCL | os.O_NOFOLLOW,
        0o600, dir_fd=parent_fd)
    try:
        view = memoryview(data)
        while view:
            view = view[os.write(descriptor, view):]
    finally:
        os.close(descriptor)


def _write_tree(staging_fd, staged):
    """Write every staged blob relative to the staging descriptor."""
    for rel in sorted(staged):
        parts = Path(rel).parts
        current = staging_fd
        opened = []
        try:
            for part in parts[:-1]:
                _mkdir_rel(current, part)
                child = _open_dir_rel(current, part)
                opened.append(child)
                current = child
            _write_rel(current, parts[-1], staged[rel])
        finally:
            for child in opened:
                os.close(child)


def _rmtree_fd(descriptor, failures, where):
    """Delete a directory tree through descriptors only, never
    following links; every OSError is collected in failures."""
    try:
        names = os.listdir(descriptor)
    except OSError as exc:
        failures.append('%s: %s' % (where, exc))
        return
    for name in sorted(names):
        try:
            info = os.stat(name, dir_fd=descriptor,
                           follow_symlinks=False)
            if stat.S_ISDIR(info.st_mode):
                child = _open_dir_rel(descriptor, name)
                try:
                    _rmtree_fd(child, failures, name)
                finally:
                    os.close(child)
                os.rmdir(name, dir_fd=descriptor)
            else:
                os.unlink(name, dir_fd=descriptor)
        except OSError as exc:
            failures.append('%s/%s: %s' % (where, name, exc))


def _cleanup_scratch(parent_fd, staging, failures):
    """Remove this exporter's staging tree relative to the pinned
    parent descriptor (E26).

    Ownership is verified before any deletion: the entry under the
    staging name must still carry the identity pinned at creation.
    A replacement entry is preserved untouched. The parent may have
    been renamed mid-publication; the pinned descriptor follows it.
    Failures are reported in `failures`, never silently ignored."""
    if staging is None:
        return
    name, descriptor, identity = staging
    try:
        entry = os.stat(name, dir_fd=parent_fd, follow_symlinks=False)
    except FileNotFoundError:
        return
    except OSError as exc:
        failures.append('%s: %s' % (name, exc))
        return
    if _identity(entry) != identity:
        return  # replaced by someone else: preserve it
    _rmtree_fd(descriptor, failures, name)
    try:
        again = os.stat(name, dir_fd=parent_fd, follow_symlinks=False)
    except FileNotFoundError:
        return
    except OSError as exc:
        failures.append('%s: %s' % (name, exc))
        return
    if _identity(again) != identity:
        return  # raced replacement: preserve it
    try:
        os.rmdir(name, dir_fd=parent_fd)
    except OSError as exc:
        failures.append('%s: %s' % (name, exc))


_UNRESOLVED = object()
_PUBLISH_FN = _UNRESOLVED

# E29 publication binding. A scoped context variable carries the
# pinned identity of the owned private staging tree to the real
# publisher for the duration of one export; export_candidate
# resets it in a finally clause. The publisher reads it at the
# actual publication boundary, so wrapping _publish_function and
# swapping the staged tree cannot turn a foreign directory into
# a reported 29-file success.
#
# Concurrency assumptions: publication runs in one process
# against a parent directory pinned by descriptor (O_NOFOLLOW,
# identity-checked). renameat2 RENAME_NOREPLACE is the single
# atomic boundary: a competing destination entry can never be
# overwritten, merged or removed. Source and target identities
# are (device, inode) pairs compared with stat against the
# descriptor-pinned staging identity. Residual races: between a
# successful verification and a later caller read, an attacker
# with write access to the parent can still rename entries; the
# checks bind the exporter's success claim to the tree observed
# at verification time, never to a name alone, and unverified
# entries are never deleted.
_Bind = namedtuple('_Bind', 'parent_fd name identity target')
_PUBLISH_BIND = contextvars.ContextVar('cwal_publish_bind', default=None)


def _verify_source(bind, dirfd, name):
    """Refuse a missing, linked or substituted staging source."""
    try:
        entry = os.stat(name, dir_fd=dirfd, follow_symlinks=False)
    except OSError as exc:
        raise ExportError('publish source unusable: %s: %s'
                          % (name, exc))
    if not stat.S_ISDIR(entry.st_mode):
        raise ExportError('publish source not a directory: %s' % name)
    if _identity(entry) != bind.identity:
        raise ExportError('publish source identity refused: %s' % name)


def _verify_target(bind, dirfd, name):
    """Verify the published target is the pinned staged tree."""
    try:
        entry = os.stat(name, dir_fd=dirfd, follow_symlinks=False)
    except OSError as exc:
        raise ExportError('published target unusable: %s: %s'
                          % (name, exc))
    if not stat.S_ISDIR(entry.st_mode):
        raise ExportError('published target not a directory: %s' % name)
    if _identity(entry) != bind.identity:
        raise ExportError('published target identity refused: %s' % name)


def export_candidate(destination):
    """Export the allowlisted product tree into a fresh directory.

    Refuses an existing target, any destination inside the
    repository root containing evolution (E24), '..' traversal,
    symlinked source or destination paths (including ancestors
    and dangling links), missing sources, duplicate export paths
    and self-inclusion, and any platform without
    atomic no-replace publication. All sources are validated and
    read before any write; output is staged privately on the
    destination filesystem and published as one complete tree with
    a single renameat2 RENAME_NOREPLACE against a pinned parent
    directory descriptor. A raced-in target of any kind — empty
    directory, populated directory, file or link — is refused and
    left untouched; on errors only this exporter's own scratch is
    cleaned, through descriptors anchored to the pinned parent,
    with ownership verified before deletion, replacement entries
    preserved and cleanup failures reported (E26). A linked module
    file, a symlinked checkout ancestor or traversal in the module
    path itself is refused at import before any resolution or write
    (E27). Since E29 the rename source is bound to the owned
    private staging tree by a pinned directory identity verified
    at the actual publication boundary, the final target is
    verified against that pinned tree before success, and a
    substituted, missing or linked source is refused without
    returning a false success or deleting unverified entries.
    Returns a report with exported paths, counts, exclusions
    and limits.
    Never touches branches, PRs, state or the network.
    """
    target = _checked(Path(destination))
    if target.exists() or target.is_symlink():
        raise ExportError('existing target refused: %s' % destination)
    if (_inside(target, SOURCE_ROOT) or _inside(target, _EVOLUTION)
            or _inside(target, CHECKOUT_ROOT)):
        raise ExportError('checkout target refused: %s' % destination)
    plan = _plan()
    rels = [rel for rel, _ in plan]
    if len(set(rels)) != len(rels):
        raise ExportError('collision refused: duplicate export paths')
    for rel in rels:
        parts = Path(rel).parts
        if rel in SELF_EXCLUDED or '__pycache__' in parts:
            raise ExportError('self-exclusion refused: %s' % rel)
    staged = {}
    for rel, src in plan:
        _checked(src)
        if not src.is_file():
            raise ExportError('missing source refused: %s' % rel)
        data = src.read_bytes()
        if rel == BOUNDARY:
            data = _relocate(data)
        staged[rel] = data
    publish = _publish_function()
    if publish is None:
        raise ExportError('atomic publication unsupported on this '
                          'platform: %s' % destination)
    parent = target.parent
    parent.mkdir(parents=True, exist_ok=True)
    parent_fd = _pin_parent(parent)
    staging = None
    try:
        staging = _make_staging(parent_fd)
        _write_tree(staging[1], staged)
        bind = _Bind(parent_fd, staging[0], staging[2], target.name)
        token = _PUBLISH_BIND.set(bind)
        try:
            publish(parent_fd, staging[0], parent_fd, target.name,
                    RENAME_NOREPLACE)
            # E29: the final target is verified against the pinned
            # tree before success, even when the publisher wrapper
            # itself published something else.
            _verify_target(bind, parent_fd, target.name)
        finally:
            _PUBLISH_BIND.reset(token)
    except PublishError as exc:
        failures = []
        _cleanup_scratch(parent_fd, staging, failures)
        if exc.code == errno.EEXIST:
            message = 'raced target refused: %s' % destination
        else:
            message = 'publication failed: %s' % exc
        if failures:
            message += '; cleanup failures: %s' % '; '.join(failures)
        raise ExportError(message) from exc
    except BaseException as exc:
        failures = []
        _cleanup_scratch(parent_fd, staging, failures)
        if failures:
            exc.add_note('cleanup failures: %s' % '; '.join(failures))
        raise
    finally:
        if staging is not None:
            os.close(staging[1])
        os.close(parent_fd)
    counts = {'modules': len(MODULES), 'tests': len(TESTS),
              'baseline': len(BASELINE), 'fixtures': len(FIXTURES)}
    counts['total'] = sum(counts.values())
    return {'paths': sorted(rels), 'counts': counts,
            'exclusions': sorted(SELF_EXCLUDED) + ['__pycache__'],
            'limits': LIMITS}
