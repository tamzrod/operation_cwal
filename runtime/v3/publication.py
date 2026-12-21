#!/usr/bin/env python3
"""V3 publication guard. Run from the checkout root.

Install with python3 runtime/v3/publication.py install. The hooks are scoped
to this worktree and the enrolled branch. No service or network is needed to check
the staged tree or the objects named by Git's pre-push protocol.
"""
import os
from pathlib import Path
import re
import shlex
import shutil
import subprocess
import sys
import tempfile

STATE = 'workflow/v3/state.md'
CP = 'workflow/v3/checkpoints/'
HERE = Path(__file__).resolve().parent


def require(ok, reason):
    if not ok:
        raise ValueError(reason)


def git(*args):
    return subprocess.check_output(['git', *args])


def rev(name):
    return git('rev-parse', '--verify', name).decode().strip()


def blob(tree, path):
    entry = git('ls-tree', tree, '--', path)
    require(entry.startswith(b'100644 blob '), 'missing or unsafe ' + path)
    return git('cat-file', 'blob', tree + ':' + path)


def field(text, name):
    values = re.findall(r'(?m)^[ \t]*' + re.escape(name) + r':[ \t]*([^\n]*)$', text)
    require(len(values) == 1 and values[0].strip(), 'missing or ambiguous ' + name)
    return values[0].strip()


def identity(tree):
    text = blob(tree, STATE).decode()
    require(text.count('## CURRENT\n') == 1, 'ambiguous CURRENT')
    header, current = text.split('## CURRENT\n')
    current = current.split('\n## ')[0]
    package, branch = field(header, 'Package ID'), field(header, 'Branch')
    task, path = field(current, 'Task'), field(current, 'Task record')
    require(re.fullmatch(r'[A-Za-z0-9_-]+', package) and task.startswith(package + '-')
            and re.fullmatch(r'[A-Za-z0-9_.-]+', task)
            and path == 'workflow/v3/tasks/' + task + '.md', 'invalid task identity')
    require(not branch.startswith(('-', 'refs/')) and
            field(header, 'Trusted upstream') == 'origin/' + branch, 'invalid upstream')
    git('check-ref-format', 'refs/heads/' + branch)
    scope = field(header, 'Scope').split(';')[0]
    require(re.fullmatch(r'V3-ROAD-[0-9]+', scope), 'invalid scope')
    return (field(header, 'Target repository'), package, branch, scope, path)


def records(tree):
    paths = git('ls-tree', '-r', '--name-only', tree, '--', CP).decode().splitlines()
    return {int(m[1]): name for name in paths
            if (m := re.fullmatch(CP + r'CP([1-9][0-9]*)\.md', name))}


def registration_for(base):
    """A sealed interruption commit is work evidence, never the registration."""
    trailer = git('show', '-s', '--format=%(trailers:key=Interrupted-registration,valueonly)', base).strip()
    if not trailer:
        return base
    require(len(git('rev-list', '--parents', '-1', base).split()) == 2,
            'ambiguous interruption ancestry')
    registration = rev(base + '^')
    require(trailer == registration.encode(), 'incorrect registration pointer')
    changed = git('diff', '--no-renames', '--name-only', registration, base).decode().splitlines()
    require(changed and all(re.fullmatch(r'runtime/v3/(?:[a-z0-9_]+_test[.]go|(?:test_)?publication[.]py)', path)
                            for path in changed), 'unexpected interruption scope')
    require(git('merge-base', '--is-ancestor', base, 'refs/remotes/origin/' + identity(registration)[2]) == b'',
            'unpublished interruption')
    return registration


def validate(tree, registration, number):
    registration = registration_for(registration)
    parent = rev(registration + '^')
    enrolled = identity(parent)
    require(enrolled == identity(registration) and enrolled[:4] == identity(tree)[:4],
            'changed publication identity')
    task = enrolled[-1]
    require(len(git('rev-list','--parents','-1',registration).split()) == 2,
            'ambiguous registration parent')
    require(git('diff','--name-only',parent,registration).decode().splitlines() == [STATE],
            'registration must be state-only')
    require(blob(registration, task) != blob(tree, task), 'missing task evidence update')
    old = records(registration)
    require(max(old) + 1 == number, 'non-sequential checkpoint')
    path = CP + f'CP{number}.md'
    require(git('diff','--no-renames','--name-status',registration,tree,'--',CP)
            == f'A\t{path}\n'.encode(), 'expected one new immutable checkpoint')
    state = blob(tree, STATE)
    if not task.endswith('-RECURSIVE-LEARNING.md'):
        # Release units may promote a different CURRENT. Never infer or
        # repair their metadata using the historical learning ledger.
        plan(registration, parent)
        text = state.decode()
        record = blob(tree, path).decode()
        attempt = field(blob(registration, STATE).decode(), 'Attempt')
        ids = re.findall(r'V3-ROAD-[\w.-]+-ATTEMPT-\d+', attempt)
        require(len(ids) == 1 and ids[0] in record and ids[0] in blob(tree, task).decode(),
                'missing registered attempt evidence')
        require(field(text, 'Checkpoint') == str(number) and
                field(text, 'Checkpoint record') == path and
                field(record, 'Checkpoint') == str(number) and
                field(record, 'Package') == enrolled[1], 'invalid release checkpoint')
        require(blob(tree, identity(tree)[-1]).strip(), 'missing successor record')
        return state, state
    with tempfile.TemporaryDirectory() as tmp:
        for source, name, dest in [(registration,STATE,'registration.md'),
                                   (tree,STATE,'state.md'),(tree,task,task.removeprefix('workflow/v3/')),
                                   (tree,path,path.removeprefix('workflow/v3/'))]:
            file = Path(tmp, dest)
            file.parent.mkdir(exist_ok=True)
            file.write_bytes(blob(source,name))
        fixed = subprocess.check_output([HERE/'checkpoint-guard', tmp, str(number), registration, parent])
    return state, fixed


def plan(tree, base):
    """Return the exact state and verified replacement, or None for no publication."""
    enrolled = identity(base)
    require(enrolled[:4] == identity(tree)[:4], 'changed publication identity')
    task = enrolled[-1]
    before, after = records(base), records(tree)
    changes = git('diff','--name-only',base,tree,'--',CP)
    if changes:
        number = max(after)
        require(number == max(before)+1, 'inconsistent checkpoint sequence')
        return validate(tree, base, number)
    state = blob(tree, STATE)
    prior = blob(base, STATE)
    if state == prior and blob(tree,task) == blob(base,task):
        require(task.endswith('-RECURSIVE-LEARNING.md') or tree == base or
                not git('diff', '--name-only', base, tree), 'uncheckpointed release edits')
        return None
    if not task.endswith('-RECURSIVE-LEARNING.md') and git(
            'diff', '--name-only', base, tree).decode().splitlines() == [STATE]:
        previous, updated = prior.decode(), state.decode()
        unit = Path(task).stem[len(enrolled[1])+1:]
        attempt = field(updated, 'Attempt')
        require(identity(tree) == enrolled and field(previous, 'Attempt').startswith('0 ')
                and base in attempt and attempt.startswith('1 ')
                and re.findall(r'V3-ROAD-[\w.-]+-ATTEMPT-\d+', attempt) ==
                    [enrolled[3] + '-' + unit + '-ATTEMPT-1']
                and previous.replace('Status: PENDING_REGISTRATION\n', 'Status: IN_PROGRESS\n').replace(
                    'Attempt: ' + field(previous, 'Attempt'), 'Attempt: ' + attempt) == updated,
                'unexpected registration')
        return None
    require(task.endswith('-RECURSIVE-LEARNING.md'), 'missing release checkpoint')
    # Registration appends one pending attempt. It is not a publication.
    if state.startswith(b'# CWAL V3 State') and blob(tree,task)==blob(base,task):
        extra = rb'; ' + re.escape(enrolled[3].encode()) + rb'-L[0-9]+-ATTEMPT-[1-9][0-9]* registered locally at parent '+base.encode()+rb' before mutation\.$'
        if re.sub(extra,b'.',state,flags=re.M)==prior:
            return None
    # State-only follow-up: the original record and its Git lineage must still agree.
    number=max(after)
    publication=git('log','-1','--format=%H','--diff-filter=A',base,'--',after[number]).decode().strip()
    require(publication, 'missing publication')
    return validate(tree,rev(publication+'^'),number)


def replace_state(original, fixed):
    path=Path(STATE)
    require(not path.is_symlink() and path.read_bytes()==original,
            'unstaged or changed state; refusing automatic correction')
    with tempfile.NamedTemporaryFile(dir=path.parent, delete=False) as tmp:
        tmp.write(fixed)
        os.fchmod(tmp.fileno(),path.stat().st_mode & 0o777)
    os.replace(tmp.name,path)
    git('add','--',STATE)


def commit_check():
    base=rev('HEAD')
    tree=git('write-tree').decode().strip()
    result=plan(tree,base)
    if result and result[0]!=result[1]:
        replace_state(*result)
        updated=git('write-tree').decode().strip()
        require(git('diff','--name-only',tree,updated).decode().splitlines()==[STATE],
                'index changed during correction')
        require(plan(updated,base)==(result[1],result[1]),'revalidation failed')
        print('Checkpoint metadata corrected and revalidated',file=sys.stderr)


def push_check():
    for line in sys.stdin:
        _,tip,target,old=line.split()
        require(target == 'refs/heads/' + identity('HEAD')[2], 'wrong publication ref')
        require(old!='0'*40 and tip!='0'*40,'missing published baseline')
        git('merge-base','--is-ancestor',old,tip)
        for sha in git('rev-list','--reverse',old+'..'+tip).decode().splitlines():
            require(len(git('rev-list','--parents','-1',sha).split())==2,'ambiguous publication ancestry')
            result=plan(sha,rev(sha+'^'))
            require(not result or result[0]==result[1], 'invalid committed metadata; refusing push')


def recovery(head, base, apply):
    require(rev('HEAD')==head and not git('status','--porcelain','-uall'),'changed or dirty HEAD')
    git('merge-base','--is-ancestor',base,head)
    if not git('diff','--name-only',base,head,'--',CP):
        print('none')
        return
    require(len(git('rev-list','--parents','-1',head).split())==2,'ambiguous publication parent')
    reg=rev(head+'^')
    require(base in (reg,rev(reg+'^')), 'unexpected commits since launch')
    state,fixed=validate(head,reg,max(records(head)))
    if state==fixed:
        print('valid')
        return
    if apply:
        require(not git('status','--porcelain','-uall') and rev('HEAD')==head,'checkout changed')
        replace_state(state,fixed)
        commit_check()
        require(git('diff','--cached','--name-only')==STATE.encode()+b'\n','unexpected staged files')
    print('repair')


def install():
    branch = 'refs/heads/' + identity('HEAD')[2]
    require(git('symbolic-ref','HEAD').decode().strip() == branch, 'wrong checkout branch')
    hooks=Path(git('rev-parse','--git-path','hooks').decode().strip()).resolve()
    dest=hooks/'v3-publication'
    root=Path.cwd().resolve()
    scripts={}
    for name in ('pre-commit','pre-push'):
        path=hooks/name
        scripts[path]=f"""#!/bin/sh
# V3 learning publication
[ "$(pwd -P)" = {shlex.quote(str(root))} ] || exit 0
[ "$(git symbolic-ref -q HEAD)" = {shlex.quote(branch)} ] || exit 0
if command -v python3 >/dev/null 2>&1; then
    exec python3 {shlex.quote(str(dest/'publication.py'))} {name} "$@"
fi
exec python {shlex.quote(str(dest/'publication.py'))} {name} "$@"
"""
        require(not path.is_symlink() and (not path.exists() or path.read_text()==scripts[path]),
                'existing hook: '+str(path))
    dest.mkdir(parents=True,exist_ok=True)
    subprocess.run(['go','build','-o',dest/'checkpoint-guard','./cmd/checkpoint-guard'],
                   cwd=root/'runtime/v3',check=True)
    shutil.copyfile(__file__,dest/'publication.py')
    for path,text in scripts.items():
        # newline="\n" keeps the hook shebang LF-only on native Windows, where
        # text-mode writes would translate to CRLF and break execution.
        path.write_text(text,newline="\n")
        path.chmod(0o755)


if __name__=='__main__':
    try:
        mode=sys.argv[1]
        if mode=='install': install()
        elif mode=='pre-commit': commit_check()
        elif mode=='pre-push': push_check()
        elif mode in ('probe','stage'): recovery(sys.argv[2],sys.argv[3],mode=='stage')
        else: raise ValueError('unknown operation')
    except (ValueError,OSError,subprocess.CalledProcessError) as e:
        sys.exit('Checkpoint publication blocked: '+str(e))
