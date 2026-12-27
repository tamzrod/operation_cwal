"""Materialize only the next V3-P004 state. No commits, pushes or agent calls."""
from pathlib import Path
import re, subprocess, sys
STATE = Path("workflow/v3/state.md")
UNITS=['E13', 'E14', 'E15', 'E16', 'E17', 'E18', 'E19', 'E20', 'E21', 'E22', 'E23', 'E24', 'E25', 'E26', 'E27', 'E28', 'E29', 'E30', 'E31', 'E32', 'E33', 'E34', 'E35', 'E36', 'E37', 'E38', 'E39', 'E40', 'E41', 'E42', 'E43', 'E44', 'E45', 'E46', 'E47', 'E48', 'E49', 'E50', 'E51', 'E52', 'E53']
TITLES=['E13 One registration per invocation', 'E14 Independent handoff regression', 'E15 Exact successor and identity checks', 'E16 Independent handoff acceptance', 'E17 Protect verified HOLD and validate types', 'E18 Bind completion to registered identity', 'E19 Bind receipt to draft and verify origin first', 'E20 Integrated pre-PR regression', 'E21 Isolated product candidate', 'E22 Reject symlinked export paths', 'E23 Publish exports atomically without replacement', 'E24 Exclude the entire checkout', 'E25 Integrated exporter regression', 'E26 Pin staging and cleanup to owned directories', 'E27 Reject linked source roots before resolution', 'E28 Combined exporter failure regression', 'E29 Bind publication to the owned export tree', 'E30 Clean up failed staging acquisition', 'E31 Combined publication and cleanup regression', 'E32 Verify staging ownership before writes', 'E33 Regression for early staging swaps and cleanup', 'E34 Freeze champion execution for Mini Job Queue', 'E35 Wire E33 planning and evidence into contender execution', 'E36 Verify matched runners and challenge readiness', 'E37 Kestrel contract-based tests', 'E38 Kestrel assumption checks', 'E39 Kestrel cross-session lessons', 'E40 Kestrel regression attribution', 'E41 Kestrel adaptive planning', 'E42 Kestrel verification policy', 'E43 Kestrel runner and matched benchmark', 'E44 Arena referee deadlines', 'E45 Arena failure attribution', 'E46 Arena matched experiments', 'E47 Arena pause and recovery', 'E48 Arena dashboard resilience', 'E49 Arena post-race analysis', 'E50 Night Shift loop recovery', 'E51 Kestrel project evidence', 'E52 Historical record validation', 'E53 Integrated correction replay']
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
    n=int(re.search(r"^Checkpoint: (\d+)$",old,re.M)[1])-12
    check(0<=n<len(UNITS))
    unit=UNITS[n]
    check(old.count("Execution: ")==old.count("Checkpoint: ")==old.count("Microtask: ")==old.count("Attempt: ")==1)
    check("Microtask: "+TITLES[n]+"\n" in old and old.endswith("Next action: Execute "+unit+" only.\n"))
    reg="Attempt: V3-ROAD-005-"+unit+("-ATTEMPT-3 registered at " if unit=="E49" else "-ATTEMPT-2 registered at " if unit in ("E43","E52") else "-ATTEMPT-1 registered at ")+git("rev-parse","@{u}")
    if action=="register":
        check(not git("status","--porcelain") and git("rev-parse","HEAD")==git("rev-parse","@{u}") and "Attempt: NONE\n" in old)
        new=old.replace("Attempt: NONE",reg)
    elif action=="finish":
        check(reg+"\n" in old and git("rev-parse","HEAD^")==git("rev-parse","@{u}") and git("diff","--name-only","HEAD^","HEAD")==str(STATE))
        check(Path("workflow/v3/checkpoints/V3-P004-"+unit+".md").is_file())
        new=old.replace("Checkpoint: "+str(n+12),"Checkpoint: "+str(n+13))
        new=new.split("Microtask: ")[0]
        new=new.replace("ARMED_AUTONOMOUS","HOLD")
        if unit in ("E14","E16","E21","E25","E28","E31","E33","E36","E43","E53"):
            new=new.replace("TASK_IN_PROGRESS","COMPLETED").replace("IN_PROGRESS","COMPLETED")
        new+="Microtask: "+TITLES[n]+"\n"+reg+" completed\nNext action: STOP for independent review."
    else:
        raise SystemExit("Use register or finish")
    STATE.write_text(new)
if __name__=="__main__":
    main(*sys.argv[1:])
