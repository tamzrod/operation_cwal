"""Materialize only the next V3-P004 state. No commits, pushes or agent calls."""
from pathlib import Path
import re, subprocess, sys
STATE = Path("workflow/v3/state.md")
UNITS = ["E01","E02","E03","E04","E05","E06","E07"]
TITLES = ["E01 Budget split and phase safety","E02 Compaction fidelity and usage accounting","E03 Bounded evidence retrieval","E04 Interrupted published registration recovery","E05 Publication hook upgrade and rollback","E06 Malformed ordinal and registration boundaries","E07 Integrated candidate and handback report"]
def git(*args):
    return subprocess.check_output(["git","--no-optional-locks",*args], text=True).strip()
def check(value):
    if not value:
        raise SystemExit("Evolution transition refused")
def main(action):
    check(git("branch","--show-current")=="v3-evolution-01" and git("rev-parse","--abbrev-ref","@{u}")=="origin/v3-evolution-01")
    check(git("remote","get-url","origin")==git("remote","get-url","--push","origin")=="https://github.com/tamzrod/operation_cwal.git")
    old=STATE.read_text()
    check(STATE.resolve()==Path.cwd()/STATE and git("show","HEAD:"+str(STATE))+"\n"==old)
    check("Package ID: V3-P004\n" in old and "Execution: ARMED_AUTONOMOUS\n" in old)
    n=int(re.search(r"^Checkpoint: (\d+)$",old,re.M)[1])
    check(0<=n<len(UNITS))
    unit=UNITS[n]
    check("Microtask: "+unit+" " in old)
    reg="Attempt: V3-ROAD-005-"+unit+"-ATTEMPT-1 registered at "+git("rev-parse","@{u}")
    if action=="register":
        check(not git("status","--porcelain") and git("rev-parse","HEAD")==git("rev-parse","@{u}") and "Attempt: NONE\n" in old)
        new=old.replace("Attempt: NONE",reg)
    elif action=="finish":
        check(reg+"\n" in old and git("rev-parse","HEAD^")==git("rev-parse","@{u}") and git("diff","--name-only","HEAD^","HEAD")==str(STATE))
        check(Path("workflow/v3/checkpoints/V3-P004-"+unit+".md").is_file())
        new=old.replace("Checkpoint: "+str(n),"Checkpoint: "+str(n+1))
        new=new.split("Microtask: ")[0]
        if n+1<len(UNITS):
            title=TITLES[n+1]
            new+="Microtask: "+title+"\nAttempt: NONE\nNext action: Execute "+UNITS[n+1]+" only.\n"
        else:
            new=new.replace("ARMED_AUTONOMOUS","HOLD").replace("TASK_IN_PROGRESS","COMPLETED").replace("IN_PROGRESS","COMPLETED")
            new+="Microtask: E07 Integrated candidate and handback report\n"+reg+" completed\nNext action: STOP for independent review and owner acceptance before merge.\n"
    else:
        raise SystemExit("Use register or finish")
    STATE.write_text(new)
if __name__=="__main__":
    main(*sys.argv[1:])
