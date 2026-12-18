import ast,json,re,hashlib
from pathlib import Path
lines=Path(__file__).with_name('trace.txt').read_text().splitlines()
pool={s[:16]:s[17:] for s in lines if re.match('^[a-f0-9]{16} ',s)}
for h,s in pool.items():assert hashlib.sha256(s.encode()).hexdigest().startswith(h)
def blob(b):
 b=b.encode()
 return hashlib.sha1(b'blob '+str(len(b)).encode()+b'\0'+b).hexdigest()
seen=pub=0
for l in lines:
 if l.startswith('record '):
  raw,r=pool[l.split()[1]].split(' remote=')
  j=json.loads(ast.literal_eval(raw[7:]) or '{}')
 if l.startswith('facts '):
  a=ast.literal_eval(pool[l.split()[1]][6:].split(' err=')[0])
  seen+=1
  if j.get('phase')=='PUBLISHED':
   pub+=1
   assert r==a.splitlines()[0]==j['remote_sha']==j['local_commit_sha']
   for path in ['runtime/v3/impl.go','workflow/v3/checkpoints/CP153.md','workflow/v3/tasks/MT14-PREV-TASK.md','workflow/v3/state.md']:
    h=re.search('^'+path+' (\\w+)$',a,re.M)[1]
    assert '100644 blob '+h+'\t'+path in a and '100644 '+h+' 0\t'+path in a
   assert 'Exit: 0' in a and 'Status: COMPLETE' in a and 'Task: MT14-SUCCESSOR' in a
   assert j.get('consumed_action','next-task:MT14-SUCCESSOR')=='next-task:MT14-SUCCESSOR'
print(seen,pub)
