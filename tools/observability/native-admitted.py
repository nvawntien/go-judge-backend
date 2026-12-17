#!/usr/bin/env python3
"""Expiry/closure of real Grafana requests admitted before a transition."""
import argparse,base64,json,subprocess,time
from pathlib import Path
from native_support import Fixture
from native_fault import drop_rule
p=argparse.ArgumentParser();p.add_argument('--handoff',type=Path,required=True);p.add_argument('--public',type=Path,required=True);p.add_argument('--audit',type=Path,required=True);p.add_argument('--output',type=Path,required=True);a=p.parse_args();a.output.mkdir(parents=True,exist_ok=True);f=Fixture(a.handoff,a.output);meta=json.loads(a.public.read_text());directory=Path(meta['cert_directory']);login=json.loads((directory/'browser-login.json').read_text());result=dict(cases=[],checks={})
query=dict(from_='now-5m',to='now',queries=[dict(refId='A',datasource=dict(type='victoriametrics-logs-datasource',uid='victorialogs'),expr='service:"submission-service" _time:5m | limit 5',queryType='instant',maxLines=5,intervalMs=1000,maxDataPoints=10)]);query['from']=query.pop('from_');body=directory/'admitted-query.json';body.write_text(json.dumps(query))
def curl(path,query=False):
 command=['curl','--noproxy','*','-sS','--max-time','8','--cacert',str(directory/'operator-ca.crt'),'--cert',str(directory/'certificate.crt'),'--key',str(directory/'certificate.key'),'--resolve',meta['host']+':443:'+meta['node_ip'],'--output','/dev/null','--write-out','%{http_code}']
 if query:
  command[command.index('/dev/null')]=str(directory/'admitted-response.json')
  command+=['--user',login['username']+':'+login['password'],'--header','Content-Type: application/json','--data-binary','@'+str(body)]
 return command+['https://'+meta['host']+path]
def fresh():
 f.control('fixture_operation');f.wait(lambda:f.control('status')['monitoring']=='ready','new synthetic operation observation',8)
try:
 # Separate authenticated baseline proves this exact query/route works before
 # the controlled backend blackhole. No credentials enter committed evidence.
 f.control('grant',seconds=60);time.sleep(2)
 baseline=subprocess.run(curl('/api/ds/query',True),capture_output=True,text=True);assert baseline.returncode==0 and baseline.stdout=='200',baseline.returncode
 for mode in ['expiry','closing']:
  grant=f.control('grant',seconds=2 if mode=='expiry' else 30);time.sleep(.05)
  graf=f.kube('get','pods','-l','app.kubernetes.io/name=grafana')['items'][0]['status']['podIP'];logs=f.kube('get','pods','-l','app.kubernetes.io/name=victorialogs')['items'][0]['status']['podIP']
  rule=drop_rule('m014_admitted',graf,logs,9428,-51)
  f.c.exec('app','nft','-f','-',content=rule);start=time.monotonic();offset=len(a.audit.read_text().splitlines());process=subprocess.Popen(curl('/api/ds/query',True),stdout=subprocess.PIPE,stderr=subprocess.PIPE,text=True)
  try:
   def admitted():
    rows=[json.loads(line) for line in a.audit.read_text().splitlines()[offset:] if line.startswith('{')]
    return any(r.get('kind')=='lease-decision' and r.get('uri')=='/api/ds/query' and r.get('accepted') for r in rows)
   f.wait(admitted,'query admitted before boundary',2)
   assert process.poll() is None,'Controlled query must still be in progress'
   if mode=='closing':f.control('mutate',kind='close')
   else:time.sleep(2.1)
   deadline=time.monotonic()+2
   while True:
    denied=subprocess.run(curl('/login'),capture_output=True,text=True)
    if denied.returncode==0 and denied.stdout=='403':break
    assert time.monotonic()<deadline,denied.stdout
   stdout,stderr=process.communicate(timeout=6);elapsed=time.monotonic()-start
   assert process.returncode==0 and stdout in ['200','502','504'],(process.returncode,stdout)
   if stdout=='200':
    response=json.loads((directory/'admitted-response.json').read_text());assert any(v.get('error') for v in response.get('results',{}).values()),response
   assert elapsed<6,elapsed
   result['cases'].append(dict(mode=mode,grant_expires=grant['expires'],elapsed_seconds=elapsed,pending_request_status=int(stdout),new_request_status=403))
   result['checks'][mode+'_admitted_request_bounded_and_new_request_denied']='PASS'
  finally:
   if process.poll() is None:process.kill();process.communicate()
   f.c.exec('app','nft','delete','table','inet','m014_admitted')
  if mode=='closing':fresh()
 f.control('grant',seconds=60);result['status']='PASS'
except BaseException as error:result.update(status='BLOCKED',error=str(error));raise
finally:(a.output/'result.json').write_text(json.dumps(result,indent=2)+'\n');body.unlink(missing_ok=True)
