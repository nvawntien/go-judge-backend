#!/usr/bin/env python3
"""Tester/smoke requests concurrent with operator browser on the shared listener."""
import argparse,concurrent.futures,json,subprocess,time
from pathlib import Path
from native_support import Fixture
p=argparse.ArgumentParser();p.add_argument('--handoff',type=Path,required=True);p.add_argument('--public',type=Path,required=True);p.add_argument('--output',type=Path,required=True);p.add_argument('--browser-done',type=Path,required=True);p.add_argument('--operator-audit',type=Path,required=True);a=p.parse_args();a.output.mkdir(parents=True,exist_ok=True);f=Fixture(a.handoff,a.output);meta=json.loads(a.public.read_text());directory=Path(meta['cert_directory']);result=dict(checks={},requests=[],backlog_scope='32 queued sockets; not an active-thread limit')
def request(scope):
 host='testing.invalid' if scope=='tester' else 'smoke.testing.invalid';start=time.monotonic()
 command=['curl','--noproxy','*','-sS','--max-time','5','--cacert',str(directory/'operator-ca.crt'),'--cert',str(directory/(scope+'-certificate.crt')),'--key',str(directory/(scope+'-certificate.key')),'--resolve',host+':443:'+meta['node_ip'],'--output','/dev/null','--write-out','%{http_code}','https://'+host+'/health']
 value=subprocess.run(command,text=True,capture_output=True);row=dict(scope=scope,start=start,end=time.monotonic(),exit=value.returncode,status=value.stdout);result['requests'].append(row)
 assert value.returncode==0,row
 return int(value.stdout)
try:
 for tester,smoke in [(True,False),(False,True),(False,False),(True,True)]:
  f.control('ordinary',tester=tester,smoke=smoke)
  expected={'tester':200 if tester else 403,'smoke':200 if smoke else 403}
  deadline=time.monotonic()+2.5
  while True:
   observed={scope:request(scope) for scope in expected}
   if observed==expected:break
   assert time.monotonic()<deadline,(expected,observed)
  with concurrent.futures.ThreadPoolExecutor(max_workers=8) as pool:
   futures=[(scope,pool.submit(request,scope)) for _ in range(4) for scope in expected]
   for scope,future in futures:assert future.result()==expected[scope]
  result['checks']['tester_'+str(tester)+'_smoke_'+str(smoke)]='PASS'
 audits=[json.loads(line) for line in a.operator_audit.read_text().splitlines() if line.startswith('{')]
 assert any(row.get('kind')=='authorization' and row.get('accepted') and min(r['start'] for r in result['requests'])<=row['monotonic']<=max(r['end'] for r in result['requests']) and row.get('uri','').startswith(('/api/','/public/','/d/','/explore')) for row in audits),'Actual operator browser HTTP overlap required'
 result['checks']['concurrent_operator_browser']='PASS'
 f.control('ordinary',tester=True,smoke=False)
 result['status']='PASS'
except BaseException as error:result.update(status='BLOCKED',error=str(error));raise
finally:(a.output/'result.json').write_text(json.dumps(result,indent=2)+'\n')
