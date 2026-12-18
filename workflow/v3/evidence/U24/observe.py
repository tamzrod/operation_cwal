# Run from the detached candidate's runtime/v3. Overlay only test sources.
import pathlib as p, json, tempfile, subprocess, sys
assert subprocess.check_output(['git','rev-parse','HEAD']).strip()==b'8ca8a010e582000b9eadb393889454e4c7a8ece1'
assert not subprocess.check_output(['git','status','--porcelain'])
with tempfile.TemporaryDirectory() as tmp:
    overlay={}
    for prefix in ('u02','u08','mt11'):
        f,=p.Path('cmd/cwal-runtime').resolve().glob(prefix+'*_test.go')
        s=f.read_text()
        if prefix=='u02':
            s=s.replace('isReady := false','t.Logf("packet a%d exit=%d %s %s",o.idx,o.exit,o.stdout,o.stderr); isReady := false')
            s=s.replace('summary := fmt.Sprintf("exits=', 'snapshot24(t,root); summary := fmt.Sprintf("exits=')
            for w in ('wS','wX'):
                a='args("aS", "'+w+'")...)'
                s=s.replace(a,a+'; t.Logf("serial exit=%d %s",exit,out); snapshot24(t,root)')
            s=s.replace('first := <-firstDone','''first := <-firstDone
            t.Logf("first %s loser %s",first.out,second.out)
            snapshot24(t,root)''')
            s+="""
func snapshot24(t *testing.T,root string){
 paths,err:=filepath.Glob(filepath.Join(root,".cwal","attempts","*.json"))
 if err!=nil {t.Fatal(err)}
 for _,path:= range paths {b,e:=os.ReadFile(path); if e!=nil {t.Fatal(e)}; t.Logf("attempt %s %s",path,b)}
}
"""
        if prefix=='mt11':
            s=s.replace('return stdout.String(), stderr.String(), exit','t.Logf("cwd=%s exit=%d %s %s",dir,exit,stdout.String(),stderr.String()); snapshot24(t,dir); return stdout.String(), stderr.String(), exit')
        if prefix=='u08':
            a='out, exit := u08RunToCompletion(t, bin, root, dir, mt14ArmedArgs(attemptID)...)'
            assert s.count(a)==3
            s=s.replace(a,a+'; t.Logf("exit=%d %s",exit,out); snapshot24(t,root)')
            a='t.Logf("U08 serial'
            assert a in s
            s=s.replace(a,'''t.Logf("winner markers %v",markers)
            replay,rc:=u08RunToCompletion(t, bin, root, dir, mt14ArmedArgs(attemptID)...)
            after,e:=os.ReadFile(filepath.Join(root,"runtime","v3","impl.go"))
            ms,err2:=filepath.Glob(filepath.Join(dir,"worker-*"))
            t.Logf("serial replay exit=%d markers=%v unchanged=%v %s",rc,ms,string(after)==string(impl),replay)
            snapshot24(t,root)
            if e!=nil || err2!=nil || len(ms)!=1 || string(after)!=string(impl) || strings.Contains(replay,"Phase 4: Execute microtask"){t.Error("serial replay")}
            '''+a)
        if prefix=='u02' and '--trace-b' in sys.argv:
            s=s.replace('case "$*" in', 'echo "$PPID $*" >> "$U02B_DIR/adapter"\ncase "$*" in')
            s=s.replace('t.Logf("U02B corrected observation recorded', """trace:=func()string{
                data,e:=os.ReadFile(filepath.Join(dir,"adapter")); if e!=nil{t.Fatal(e)}
                obj,e:=exec.Command("git","-C",root,"rev-parse","HEAD").Output(); if e!=nil{t.Fatal(e)}
                body,e:=exec.Command("git","-C",root,"show","HEAD:runtime/v3/impl.go").Output(); if e!=nil{t.Fatal(e)}
                t.Logf("adapter=%q head=%s committed=%q",data,obj,body)
                if string(body)!=string(impl) {t.Error("committed bytes differ")}
                return string(obj)+string(data)
            }
            before24:=trace()
            _,_,done24:=start()
            r24:=<-done24
            t.Logf("restart exit=%d markers=%v %s",r24.exit,u02CountPrefixed(t,dir,"worker-"),r24.out)
            snapshot24(t,root)
            if trace()!=before24 || strings.Contains(r24.out,"Phase 4: Execute microtask"){t.Error("restart changed execution")}
            t.Logf("U02B corrected observation recorded""")
        dest=p.Path(tmp)/f.name
        dest.write_text(s)
        overlay[str(f)]=str(dest)
    o=p.Path(tmp)/'overlay.json'
    o.write_text(json.dumps({'Replace':overlay}))
    pattern='^Test(MT0[124]|MT06Hydration|MT1[013567]|U0[268]|U07|U12Bound|EligibleTaskSelector|Bootstrap|RunBootstrap|AssembleBootstrapContextPayload|ValidateBootstrapTrustedTarget|AuthorityValidation)'
    if '--trace-b' in sys.argv: pattern='^TestU02BHeldFirstExportDuplicateExecutionRedBaseline$'
    sys.exit(subprocess.call(['go','test','-overlay',str(o),'-count=1','-timeout','180s','-v','-run',pattern,'./...']))
