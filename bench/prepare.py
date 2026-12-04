"""Create isolated arm repos; refuse reuse of existing destination."""
import argparse
import shutil
import subprocess
from pathlib import Path

def git(p,*args):
    return subprocess.run(["git","-C",str(p),*args],check=True,text=True,capture_output=True).stdout.strip()

def main():
    ap=argparse.ArgumentParser()
    ap.add_argument("destination",type=Path)
    dest=ap.parse_args().destination.resolve()
    bench=Path(__file__).resolve().parent
    root=bench.parent
    if dest.exists() or dest.is_relative_to(root):
        ap.error("destination must be new and outside controller repo")
    for ancestor in dest.parents:
        if (ancestor/"AGENTS.md").exists() or (ancestor/".git").exists():
            ap.error("destination has inherited instructions or repository")
    dest.mkdir(parents=True)
    for arm in ("A","B","C"):
        p=dest/arm
        shutil.copytree(bench/"seed",p)
        if arm=="B":
            v=root/"versions/v1"
            for name in ("AGENTS.md","operation cwal.md","BLACK_SHEEP_WALL.md","the gathering.md","there is no cow level.md"):
                shutil.copy2(v/name,p/name)
            shutil.copytree(v/"templates",p/"templates")
            (p/"workflow/active_work").mkdir(parents=True)
            shutil.copy2(v/"templates/active_work/README.md",p/"workflow/active_work/README.md")
            shutil.copy2(v/"templates/handoff.md",p/"handoff.md")
        elif arm=="C":
            shutil.copy2(root/"AGENTS.md",p/"AGENTS.md")
            shutil.copytree(root/"versions",p/"versions")
        if arm!="A":
            # Same starter ICC for both; deliberately unverified until checked.
            shutil.copytree(root/"versions/v1/ICC",p/"ICC")
        git(p,"init")
        git(p,"add",".")
        git(p,"-c","user.name=CWAL Bench","-c","user.email=bench@example.invalid","commit","-m","Identical application seed")
        print(arm,git(p,"rev-parse","HEAD"))
if __name__=="__main__":
    main()
