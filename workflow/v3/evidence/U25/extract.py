import re,sys,hashlib
pool={}
for name in ['run','diag']:
 print('##',name)
 for line in open(name):
  s=line.strip()
  if any(k in s for k in ['facts=','record=','before="#','calls=']) and 'test.go:' in s:
   s=s.split('.go:',1)[1].split(' ',1)[1]
   h=hashlib.sha256(s.encode()).hexdigest()[:16]
   assert pool.setdefault(h,s)==s
   print(s.split('=')[0],h)
  elif re.search(r'^=== RUN   Test(U03|Extra25|Claim25|U2[01]Restart)|^--- (PASS|SKIP|FAIL)|^--- FAIL|pid=|pushes=|Runtime failed:|invocation ownership: BLOCKED|exit=\d|inspect cut|claim [01] |^FAIL\s',s):
   print(s)
print('## content by SHA256 prefix of literal line excluding ID and newline')
for h,s in pool.items():print(h,s)
