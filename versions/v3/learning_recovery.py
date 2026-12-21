"""Verify local evidence for exactly one interrupted learning registration."""
from pathlib import Path
import re
import subprocess
import sys

STATE = 'workflow/v3/state.md'
TASK = 'workflow/v3/tasks/V3-P001-RECURSIVE-LEARNING.md'
URL = 'https://github.com/tamzrod/operation_cwal.git'


def require(ok, message):
    if not ok:
        raise ValueError(message)


def raw(*args):
    return subprocess.check_output(['git', '--no-optional-locks', *args], timeout=20)


def git(*args):
    return raw(*args).decode().strip()


def field(text, key):
    rows = re.findall('^' + re.escape(key) + ': (.+)$', text, re.M)
    require(len(rows) == 1, 'ambiguous ' + key)
    return rows[0]


def registration():
    require(git('rev-parse', '--show-toplevel') == str(Path.cwd()) and
            git('branch', '--show-current') == 'v3-preparation' and
            git('rev-parse', '--abbrev-ref', '@{u}') == 'origin/v3-preparation' and
            git('remote', 'get-url', '--all', 'origin') == URL and
            git('remote', 'get-url', '--push', '--all', 'origin') == URL, 'wrong target')
    head, parent = git('rev-parse', 'HEAD', '@{u}').splitlines()
    require(git('rev-list', '--parents', '-1', head) == head+' '+parent and
            git('diff', '--name-only', parent, head) == STATE and
            not git('diff', '--summary', parent, head), 'expected one state-only registration')
    old = raw('show', parent+':'+STATE).decode()
    header, current = old.split('## CURRENT\n')
    current = current.split('\n## ')[0]
    lesson = field(current, 'Microtask').split()[0]
    require(field(header, 'Package ID') == 'V3-P001' and field(header, 'Branch') == 'v3-preparation'
            and field(header, 'Target repository') == 'tamzrod/operation_cwal'
            and field(header, 'Trusted upstream') == 'origin/v3-preparation'
            and field(header, 'Execution') == 'ARMED_AUTONOMOUS'
            and field(header, 'Status') == 'TASK_IN_PROGRESS'
            and field(header, 'Scope').split(';')[0] == 'V3-ROAD-002'
            and field(current, 'Task') == 'V3-P001-RECURSIVE-LEARNING'
            and field(current, 'Task record') == TASK and field(current, 'Status') == 'IN_PROGRESS'
            and field(current, 'Role').startswith('experimental CWAL implementer')
            and re.fullmatch('L[0-9]+', lesson)
            and field(current, 'Next action').startswith('Execute '+lesson+' '), 'inactive learning unit')
    attempt = 'V3-ROAD-002-'+lesson+'-ATTEMPT-1'
    previous = field(old, 'Attempt')
    entry = previous.removesuffix('.')+'; '+attempt+' registered locally at parent '+parent+' before mutation.'
    require(attempt not in previous and previous == field(current, 'Attempt') and
            raw('show', head+':'+STATE) == old.replace('Attempt: '+previous, 'Attempt: '+entry).encode(),
            'unexpected registration')
    for marker in ('MERGE_HEAD','CHERRY_PICK_HEAD','REVERT_HEAD','rebase-merge','rebase-apply',
                   'sequencer','BISECT_START','index.lock','HEAD.lock'):
        require(not Path(git('rev-parse','--git-path',marker)).exists(), 'unfinished Git operation')
    require(not git('diff','--cached','--name-only') and not git('diff','--summary')
            and not re.search(r'(?m)^[a-zS] ',git('ls-files','-v')), 'unsafe index or worktree')
    names = set(git('diff','--name-only','--ignore-submodules=none').splitlines() +
                git('ls-files','--others','--exclude-standard').splitlines())
    cp = 'workflow/v3/checkpoints/CP%d.md' % (int(field(header,'Checkpoint'))+1)
    require(len(names) <= 32, 'oversize change set')
    for name in names:
        path = Path(name)
        require((name in (STATE,TASK,cp) or re.fullmatch(r'runtime/v3/[a-z0-9_]+_test\.go',name))
                and path.resolve() == Path.cwd()/name and path.is_file() and path.stat().st_nlink == 1
                and path.stat().st_size <= 2000000 and not path.stat().st_mode & 0o111,
                'unsupported change '+name)
    if STATE in names:
        # A partially advanced checkpoint may change work fields only.
        committed = raw('show', head+':'+STATE).decode()
        draft = Path(STATE).read_text()
        def protected(text):
            header, current = text.split('## CURRENT\n')
            current, rest = current.split('\n## Queued objectives', 1)
            ledger = rest.split('\n## Failure accounting\n')[1].split('\n## Checkpoint\n')[0]
            return (re.sub(r'(?m)^Checkpoint: [0-9]+$', '', header),
                    [field(current,k) for k in ('Task','Task record','Role','Status','Adoption')],
                    ledger)
        require(protected(committed) == protected(draft), 'authority or counters changed')
    return head, parent, attempt, names


def verify():
    head, parent, attempt, names = registration()
    prefix = 'refs/cwal/learning/'+head+'/'
    refs = git('for-each-ref','--format=%(refname)',prefix).splitlines()
    require(1 <= len(refs) <= 3 and all(r in [prefix+str(i) for i in (1,2,3)] for r in refs),
            'missing or conflicting recovery evidence')
    seal = git('rev-parse', '--verify', refs[-1])
    require(git('rev-list','--parents','-1',seal) == seal+' '+head and
            git('log','-1','--format=%s',seal) == 'Interrupted '+attempt and
            set(git('diff','--name-only',head,seal).splitlines()) == names, 'snapshot mismatch')
    for name in names:
        oid = git('hash-object','--no-filters','--',name)
        require(git('ls-tree',seal,'--',name) == '100644 blob '+oid+'\t'+name,'drift '+name)
    require(git('rev-parse','HEAD','@{u}').splitlines() == [head,parent], 'refs moved')
    return attempt, seal, parent


if __name__ == '__main__':
    try:
        print(*verify())
    except (ValueError,OSError,subprocess.SubprocessError) as exc:
        sys.exit('Recovery blocked: '+str(exc))
