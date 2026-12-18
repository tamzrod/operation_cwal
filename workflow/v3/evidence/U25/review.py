from pathlib import Path
import json,subprocess as sp,tempfile,sys
d=Path('cmd/cwal-runtime').resolve()
tmp=tempfile.TemporaryDirectory()
p=Path(tmp.name)
m={}
for n in ['u03_cd_scope_publication','u20_restart_paired','u21_restart_paired']:
 f=d/(n+'_test.go')
 s=f.read_text()
 if n.startswith('u03'):
  s=s.replace('out, exit := u03RunCLI(t, bin, root)','out, exit := u03RunCLI(t, bin, root)\n observe25(t,root); t.Logf("exit=%d %s",exit,out)')
  s=s.replace('    case "%s" in\n      early', '''    case "%s" in
      second) [ "$n" -eq 2 ] && echo '// SECOND' >> runtime/v3/impl.go ;;
      prev) sed -i s/COMPLETE/IN_PROGRESS/ workflow/v3/tasks/MT14-PREV-TASK.md ;;
      swap) echo 'Exit: 42' > workflow/v3/checkpoints/CP153.md ;;
      early''')
  s=s.replace('    n=$(cat', '''    if [ ! -f "$0.before" ]; then cat workflow/v3/checkpoints/CP153.md workflow/v3/tasks/MT14-PREV-TASK.md runtime/v3/impl.go > "$0.before"; fi
    n=$(cat''')
  s=s.replace('    case "%s" in\n      late', '    case "%s" in\n      second) echo "// STAGE" >> runtime/v3/impl.go ;;\n      late').replace('if [ "$1" = "status" ]', 'echo "$@" >> "$0.calls"\nif [ "$1" = "status" ]')
  s+='''\x20

func TestExtra25(t *testing.T){
 for _,mode:=range []string{"second","prev","swap"}{ t.Run(mode,func(t *testing.T){
 root,_,push,_:=u03SetupFixture(t); parent:=mt14RemoteSHA(t,root)
 dir:=t.TempDir(); u03PrepareEnv(t,dir,root,mode)
 out,x:=u03RunCLI(t,mt11BuildCLI(t),root); b,e:=os.ReadFile(filepath.Join(dir,"git.before"))
 calls,_:=os.ReadFile(filepath.Join(dir,"git.calls"));t.Logf("calls=%q",calls)
 t.Logf("before=%q parent=%s exit=%d %s",b,parent,x,out); observe25(t,root)
 if e!=nil || x!=1 || mt14RemoteSHA(t,root)!=parent || mt14PushCount(t,push)!=0 {t.Error("inspect cut",e)}
 })}}
'''
 else:
  s=s.replace('return u2'+n[2]+'Trace{\n\t\tmarkers:', 'observe25(t,f.root); t.Logf("pushes=%d",mt14PushCount(t,f.pushLog)); return u2'+n[2]+'Trace{\n\t\tmarkers:')
  s=s.replace('out, err := cmd.CombinedOutput()', 'out, err := cmd.CombinedOutput(); t.Logf("pid=%d exit=%d %s",cmd.Process.Pid,cmd.ProcessState.ExitCode(),out)')
 if n.startswith('u21'):
  a=s[s.index('f := u21Setup',s.index('t.Run("line52/after-published')):s.index('// Restart 2 finishes only')]
  s+=Path(__file__).with_name('probe.txt').read_text().replace('CUT25',a)
 q=p/f.name;q.write_text(s);m[str(f)]=str(q)
o=p/'overlay.json';o.write_text(json.dumps({'Replace':m}))
sys.exit(sp.call(['go','test','-overlay',str(o),'-count=1','-timeout','240s','-v','-run',sys.argv[1],'./...']))
