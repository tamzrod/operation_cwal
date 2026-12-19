#!/usr/bin/env python3
"""V3 learning publication guard. Run from the checkout root.

Install with python3 runtime/v3/publication.py install. The hooks are scoped
to this worktree and v3-preparation. No service or network is needed to check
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
TASK = 'workflow/v3/tasks/V3-P001-RECURSIVE-LEARNING.md'
CP = 'workflow/v3/checkpoints/'
BRANCH = 'refs/heads/v3-preparation'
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
    require(git('merge-base', '--is-ancestor', base, 'refs/remotes/origin/v3-preparation') == b'',
            'unpublished interruption')
    return registration


def validate(tree, registration, number):
    registration = registration_for(registration)
    parent = rev(registration + '^')
    require(len(git('rev-list','--parents','-1',registration).split()) == 2,
            'ambiguous registration parent')
    require(git('diff','--name-only',parent,registration).decode().splitlines() == [STATE],
            'registration must be state-only')
    require(blob(registration, TASK) != blob(tree, TASK), 'missing task evidence update')
    old = records(registration)
    require(max(old) + 1 == number, 'non-sequential checkpoint')
    path = CP + f'CP{number}.md'
    require(git('diff','--no-renames','--name-status',registration,tree,'--',CP)
            == f'A\t{path}\n'.encode(), 'expected one new immutable checkpoint')
    state = blob(tree, STATE)
    with tempfile.TemporaryDirectory() as tmp:
        for source, name, dest in [(registration,STATE,'registration.md'),
                                   (tree,STATE,'state.md'),(tree,TASK,TASK.removeprefix('workflow/v3/')),
                                   (tree,path,path.removeprefix('workflow/v3/'))]:
            file = Path(tmp, dest)
            file.parent.mkdir(exist_ok=True)
            file.write_bytes(blob(source,name))
        fixed = subprocess.check_output([HERE/'checkpoint-guard', tmp, str(number), registration, parent])
    return state, fixed


def plan(tree, base):
    """Return the exact state and verified replacement, or None for no publication."""
    before, after = records(base), records(tree)
    changes = git('diff','--name-only',base,tree,'--',CP)
    if changes:
        number = max(after)
        require(number == max(before)+1, 'inconsistent checkpoint sequence')
        return validate(tree, base, number)
    state = blob(tree, STATE)
    prior = blob(base, STATE)
    if state == prior and blob(tree,TASK) == blob(base,TASK):
        return None
    # Registration appends one pending attempt. It is not a publication.
    if state.startswith(b'# CWAL V3 State') and blob(tree,TASK)==blob(base,TASK):
        extra = rb'; V3-ROAD-002-L[0-9]+-ATTEMPT-[1-9][0-9]* registered locally at parent '+base.encode()+rb' before mutation\.$'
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
        if target!=BRANCH:
            continue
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
    hooks=Path(git('rev-parse','--git-path','hooks').decode().strip()).resolve()
    dest=hooks/'v3-publication'
    root=Path.cwd().resolve()
    scripts={}
    for name in ('pre-commit','pre-push'):
        path=hooks/name
        scripts[path]=f"""#!/bin/sh
# V3 learning publication
[ "$(pwd -P)" = {shlex.quote(str(root))} ] || exit 0
[ "$(git symbolic-ref -q HEAD)" = {BRANCH} ] || exit 0
exec python3 {shlex.quote(str(dest/'publication.py'))} {name} "$@"
"""
        require(not path.is_symlink() and (not path.exists() or path.read_text()==scripts[path]),
                'existing hook: '+str(path))
    dest.mkdir(parents=True,exist_ok=True)
    subprocess.run(['go','build','-o',dest/'checkpoint-guard','./cmd/checkpoint-guard'],
                   cwd=root/'runtime/v3',check=True)
    shutil.copyfile(__file__,dest/'publication.py')
    for path,text in scripts.items():
        path.write_text(text)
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
