import pathlib,json,tempfile,subprocess
with tempfile.TemporaryDirectory() as tmp:
 m={}
 for name,needle,log in [
 ('mt11_bare_command','return stdout.String(), stderr.String(), exit','t.Logf("restart pid=%d exit=%d packet=%s stderr=%q",cmd.Process.Pid,exit,stdout.String(),stderr.String())'),
 ('mt21_process','out, err := cmd.CombinedOutput()', '''t.Logf("armed pid=%d result=%v out=%q",cmd.Process.Pid,cmd.ProcessState,out)'''),
 ('mt21_process','switch mode {','''t.Logf("parent=%s head=%s remote=%s identity=%+v",parent,head(),mt14RemoteSHA(t,root),read())'''),
 ('mt21_process','first := mt14ReadRecord(t, root)','''t.Logf("proof=%s paths=%s",first,mt11RunGit(t,root,"show","--pretty=","--name-status","HEAD"))''')]:
  src=pathlib.Path('cmd/cwal-runtime',name+'_test.go').resolve()
  dst=pathlib.Path(tmp,src.name)
  s=(dst if dst.exists() else src).read_text()
  assert s.count(needle)==1
  dst.write_text(s.replace(needle,log+'\n'+needle if needle.startswith(('return','switch')) else needle+'\n'+log))
  m[str(src)]=str(dst)
 p=pathlib.Path(tmp,'overlay.json')
 p.write_text(json.dumps({'Replace':m}))
 raise SystemExit(subprocess.call(['go','test','-overlay',str(p),'-count=1','-v','-run','^Test(MT21Process|MT13NegativeControlDetectsDeliberateFakeInvocation)$','./cmd/cwal-runtime']))
