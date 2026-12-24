"""Materialize only the next V3-P003 state. No commits, pushes or agent calls."""
from pathlib import Path
import re, subprocess, sys
STATE = Path("workflow/v3/state.md")
UNITS = ["C02","C03","I01"]
def git(*args):
    return subprocess.check_output(["git","--no-optional-locks",*args], text=True).strip()
def check(value):
    if not value:
        raise SystemExit("Correction transition refused")
def main(action):
    check(git("branch","--show-current")=="v3-correction" and git("rev-parse","--abbrev-ref","@{u}")=="origin/v3-correction")
    check(git("remote","get-url","origin")==git("remote","get-url","--push","origin")=="https://github.com/tamzrod/operation_cwal.git")
    old=STATE.read_text()
    check(STATE.resolve()==Path.cwd()/STATE and git("show","HEAD:"+str(STATE))+"\n"==old)
    check("Package ID: V3-P003\n" in old and "Execution: ARMED_AUTONOMOUS\n" in old)
    n=int(re.search(r"^Checkpoint: (\d+)$",old,re.M)[1])
    check(1<=n<=3)
    unit=UNITS[n-1]
    check("Microtask: "+unit+" " in old)
    reg="Attempt: V3-ROAD-004-"+unit+"-ATTEMPT-1 registered at "+git("rev-parse","@{u}")
    if action=="register":
        check(not git("status","--porcelain") and git("rev-parse","HEAD")==git("rev-parse","@{u}") and "Attempt: NONE\n" in old)
        new=old.replace("Attempt: NONE",reg)
    elif action=="finish":
        check(reg+"\n" in old and git("rev-parse","HEAD^")==git("rev-parse","@{u}") and git("diff","--name-only","HEAD^","HEAD")==str(STATE))
        check(Path("workflow/v3/checkpoints/V3-P003-"+unit+".md").is_file())
        new=old.replace("Checkpoint: "+str(n),"Checkpoint: "+str(n+1))
        new=new.split("Microtask: ")[0]
        if n<3:
            title=["","C03 Budget and interrupted recovery","I01 Integration and handback validation"][n]
            new+="Microtask: "+title+"\nAttempt: NONE\nNext action: Execute "+UNITS[n]+" only.\n"
        else:
            new=new.replace("ARMED_AUTONOMOUS","HOLD").replace("TASK_IN_PROGRESS","COMPLETED").replace("IN_PROGRESS","COMPLETED")
            new+="Microtask: I01 Integration and handback validation\n"+reg+" completed\nNext action: STOP for independent review before live adoption.\n"
    else:
        raise SystemExit("Use register or finish")
    STATE.write_text(new)
if __name__=="__main__":
    main(*sys.argv[1:])
