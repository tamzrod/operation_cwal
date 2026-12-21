"""Check a clean registration or local recovery snapshot. No branch, index or worktree writes."""
import argparse
from pathlib import Path
import re
import subprocess
import sys

STATE = 'workflow/v3/state.md'


def require(ok, message):
    if not ok:
        raise ValueError(message)


def git_raw(*args):
    return subprocess.check_output(['git', '--no-optional-locks', *args], timeout=15).decode()


def git(*args):
    return git_raw(*args).strip()


def field(text, key):
    values = re.findall(r'(?m)^' + re.escape(key) + r': (.+)$', text)
    require(len(values) == 1, 'missing or ambiguous ' + key)
    return values[0]


def registration(head, parent):
    require(git('rev-list', '--parents', '-1', head) == head + ' ' + parent and
            git('diff', '--name-only', parent, head) == STATE and
            not git('diff', '--summary', parent, head), 'not a single registration')
    old = git_raw('show', parent + ':' + STATE)
    new = git_raw('show', head + ':' + STATE)
    require(new.count('## CURRENT\n') == 1, 'ambiguous CURRENT')
    header, current = new.split('## CURRENT\n')
    current = current.split('\n## ')[0]
    unit = field(current, 'Task')
    require(field(header, 'Package ID') == 'V3-P002' and
            field(header, 'Scope').split(';')[0] == 'V3-ROAD-003' and
            field(header, 'Target repository') == 'tamzrod/operation_cwal' and
            field(header, 'Branch') == 'v3-release-preparation' and
            field(header, 'Trusted upstream') == 'origin/v3-release-preparation' and
            field(header, 'Execution') == 'ARMED_AUTONOMOUS' and
            field(header, 'Status') == 'TASK_IN_PROGRESS' and
            field(current, 'Status') == 'IN_PROGRESS' and
            re.fullmatch(r'V3-P002-[A-Za-z0-9_.-]+', unit) and
            field(current, 'Task record') == 'workflow/v3/tasks/' + unit + '.md' and
            field(current, 'Next action').startswith('Execute ') and
            field(current, 'Role').startswith('release engineering implementer'),
            'not active release implementation')
    attempt = 'V3-ROAD-003-' + unit.removeprefix('V3-P002-') + '-ATTEMPT-1'
    entry = field(new, 'Attempt')
    before = field(old, 'Attempt')
    require(field(current, 'Attempt') == entry and
            old.count('Status: PENDING_REGISTRATION\n') == 1 and
            field(old.split('## CURRENT\n')[-1].split('\n## ')[0], 'Status') == 'PENDING_REGISTRATION' and
            before.startswith('0 ') and entry.startswith('1 ') and parent in entry and
            re.findall(r'V3-ROAD-[\w.-]+-ATTEMPT-\d+', entry) == [attempt] and
            old.replace('Status: PENDING_REGISTRATION\n', 'Status: IN_PROGRESS\n').replace(
                'Attempt: ' + before, 'Attempt: ' + entry) == new, 'registration mismatch')
    return attempt


def paths():
    require(not git('diff', '--cached', '--name-only') and not git('diff', '--summary'),
            'staged, removed or mode-changed files')
    changed = set(git('diff', '--name-only').splitlines() +
                  git('ls-files', '--others', '--exclude-standard').splitlines())
    require(0 < len(changed) <= 64, 'invalid recovery scope')
    for name in changed:
        path = Path(name)
        require(re.fullmatch(r'(runtime/v3|templates|docs|testdata)/[A-Za-z0-9_./-]+', name)
                and not any(part.startswith('.') for part in path.parts)
                and path.resolve() == Path.cwd() / name and path.is_file()
                and path.stat().st_size <= 2000000 and not path.stat().st_mode & 0o111,
                'unsafe recovery path ' + name)
    return changed


def verify(clean=False):
    require(Path(git('rev-parse', '--show-toplevel')) == Path.cwd() and
            git('branch', '--show-current') == 'v3-release-preparation' and
            git('rev-parse', '--abbrev-ref', '@{u}') == 'origin/v3-release-preparation' and
            git('remote', 'get-url', '--all', 'origin') == git('remote', 'get-url', '--push', '--all', 'origin')
            == 'https://github.com/tamzrod/operation_cwal.git', 'wrong repository')
    head, parent = git('rev-parse', 'HEAD'), git('rev-parse', '@{u}')
    attempt = registration(head, parent)
    ref = 'refs/cwal/recovery/' + head
    if clean:
        for marker in ('MERGE_HEAD', 'CHERRY_PICK_HEAD', 'REVERT_HEAD', 'rebase-merge',
                       'rebase-apply', 'sequencer', 'BISECT_START'):
            require(not Path(git('rev-parse', '--git-path', marker)).exists(),
                    'unfinished Git operation: ' + marker)
        # A snapshot means edits may be missing even when status looks clean.
        require(not git('for-each-ref', '--format=%(refname)', ref),
                'existing recovery snapshot requires review')
        require(not git('status', '--porcelain=v1', '--untracked-files=all',
                        '--ignore-submodules=none'), 'checkout is not clean')
        require(not re.search(r'(?m)^[a-zS] ', git('ls-files', '-v')),
                'hidden index changes cannot be ruled out')
        require(git('rev-parse', 'HEAD', '@{u}').splitlines() == [head, parent],
                'registration moved')
        return attempt, head
    seal = git('rev-parse', '--verify', ref)
    require(git('rev-list', '--parents', '-1', seal) == seal + ' ' + head and
            git('log', '-1', '--format=%s', seal) == 'Interrupted ' + attempt,
            'snapshot lineage mismatch')
    files = paths()
    require(set(git('diff', '--name-only', head, seal).splitlines()) == files,
            'snapshot scope mismatch')
    for name in files:
        oid = git('hash-object', '--no-filters', '--', name)
        require(git('ls-tree', seal, '--', name) == '100644 blob ' + oid + '\t' + name,
                'snapshot mismatch ' + name)
    return attempt, seal


if __name__ == '__main__':
    try:
        parser = argparse.ArgumentParser(allow_abbrev=False)
        parser.add_argument('--clean', action='store_true',
                            help='require a clean registration without a snapshot')
        print(*verify(clean=parser.parse_args().clean))
    except (ValueError, OSError, subprocess.SubprocessError) as error:
        sys.exit('Recovery blocked: ' + str(error))
