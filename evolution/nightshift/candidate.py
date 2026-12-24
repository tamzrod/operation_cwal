"""E21 Isolated product candidate — deterministic offline exporter.

Builds a product-only file tree from an explicit allowlist of
evolution/nightshift offline modules, tests and required baseline
fixtures frozen through E20, into a fresh disposable directory. The
export is never an actual branch or PR. This exporter and its tests
are excluded from their own output. Live state, workflow, roadmap,
AGENTS, instructions, installed hooks, branch control and .git are
never exported. Standard library only; no network is ever used.
"""
from pathlib import Path

SOURCE_ROOT = Path(__file__).resolve().parent
_EVOLUTION = SOURCE_ROOT.parent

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
BOUNDARY_OLD = ("TRANSITION = (Path(__file__).resolve().parents[2]\n"
                "              / 'evolution' / 'transition.py')")
BOUNDARY_NEW = ("TRANSITION = (Path(__file__).resolve().parent\n"
                "              / 'tests' / 'fixtures' / 'transition.py')")
LIMITS = ('offline, standard library only; product-only tree in a fresh '
          'disposable directory; never a branch or PR; exporter and its '
          'tests excluded from their own output; no live state, workflow, '
          'roadmap, AGENTS, instructions, installed hooks, branch control '
          'or .git; transition.py exported strictly as a test fixture '
          'under tests/fixtures')


class ExportError(RuntimeError):
    """Raised when the export would violate an isolation rule."""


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


def export_candidate(destination):
    """Export the allowlisted product tree into a fresh directory.

    Refuses an existing or checkout-internal target, '..'
    traversal, symlinked source or destination paths (including
    ancestors and dangling links), missing sources, duplicate
    export paths and self-inclusion. Returns a report with
    exported paths, counts, exclusions and limits. Never
    touches branches, PRs, state or the network.
    """
    target = _checked(Path(destination))
    if target.exists() or target.is_symlink():
        raise ExportError('existing target refused: %s' % destination)
    if _inside(target, SOURCE_ROOT) or _inside(target, _EVOLUTION):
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
    for rel in sorted(staged):
        out = target / rel
        out.parent.mkdir(parents=True, exist_ok=True)
        out.write_bytes(staged[rel])
    counts = {'modules': len(MODULES), 'tests': len(TESTS),
              'baseline': len(BASELINE), 'fixtures': len(FIXTURES)}
    counts['total'] = sum(counts.values())
    return {'paths': sorted(rels), 'counts': counts,
            'exclusions': sorted(SELF_EXCLUDED) + ['__pycache__'],
            'limits': LIMITS}
