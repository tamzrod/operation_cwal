"""E21-E24 Isolated product candidate — deterministic offline exporter.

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
Standard library only; no network is ever used.
"""
import ctypes
import ctypes.util
import errno
import os
import platform
import shutil
import sys
import tempfile
from pathlib import Path

SOURCE_ROOT = Path(__file__).resolve().parent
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
          'containing evolution is ever written; transition.py '
          'exported strictly as a test fixture under tests/fixtures')


class ExportError(RuntimeError):
    """Raised when the export would violate an isolation rule."""


class PublishError(RuntimeError):
    """Atomic no-replace publication failed at the OS boundary."""

    def __init__(self, code, message):
        super().__init__('renameat2 errno %s: %s' % (code, message))
        self.code = code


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
        ctypes.set_errno(0)
        result = symbol(olddirfd, os.fsencode(oldpath), newdirfd,
                        os.fsencode(newpath), flags)
        if result != 0:
            code = ctypes.get_errno()
            raise PublishError(code, os.strerror(code))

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


_UNRESOLVED = object()
_PUBLISH_FN = _UNRESOLVED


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
    left untouched; only this exporter's own scratch is cleaned on
    errors. Returns a report with exported paths, counts,
    exclusions and limits. Never touches branches, PRs, state or
    the network.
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
        staging = Path(tempfile.mkdtemp(prefix=STAGE_PREFIX,
                                        dir=str(parent)))
        for rel in sorted(staged):
            out = staging / rel
            out.parent.mkdir(parents=True, exist_ok=True)
            out.write_bytes(staged[rel])
        publish(parent_fd, staging.name, parent_fd, target.name,
                RENAME_NOREPLACE)
    except PublishError as exc:
        if staging is not None:
            shutil.rmtree(staging, ignore_errors=True)
        if exc.code == errno.EEXIST:
            raise ExportError('raced target refused: %s' % destination) \
                from exc
        raise ExportError('publication failed: %s' % exc) from exc
    except BaseException:
        if staging is not None:
            shutil.rmtree(staging, ignore_errors=True)
        raise
    finally:
        os.close(parent_fd)
    counts = {'modules': len(MODULES), 'tests': len(TESTS),
              'baseline': len(BASELINE), 'fixtures': len(FIXTURES)}
    counts['total'] = sum(counts.values())
    return {'paths': sorted(rels), 'counts': counts,
            'exclusions': sorted(SELF_EXCLUDED) + ['__pycache__'],
            'limits': LIMITS}
