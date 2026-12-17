#!/usr/bin/env python3
"""Integrated production denial/expiry tests through actual private HTTPS and host RPC."""
import argparse,base64,json,os,subprocess,time
from pathlib import Path
from native_deadline import request_with_deadline,until_status as wait_status
p=argparse.ArgumentParser();p.add_argument('--public',type=Path,required=True);p.add_argument('--output',type=Path,required=True);p.add_argument('--audit',type=Path,required=True);a=p.parse_args();a.output.mkdir(parents=True,exist_ok=True)
meta=json.loads(a.public.read_text());directory=Path(meta['cert_directory']);node=meta['node'];origin='https://'+meta['host']
timeline=[]
result=dict(scope='integrated production configuration; real TLS, ingress, source policy, journal/RPC/lease; synthetic credentials and prior core record',checks={})
def control(method,params=None):
 code="import sys,json;sys.path.insert(0,'/src/infra/azure/lifecycle');import local_rpc;print(json.dumps(local_rpc.call('/run/astracode/native-operator-control.sock',"+repr(method)+","+repr(params or {})+")))"
 return json.loads(subprocess.check_output(['docker','--context','default','exec',node,'python3','-c',code],text=True))
def request(path='/login',cert='certificate',headers=None,host=None,data=None,deadline=None):
 hostname=host or meta['host']
 args=['curl','--noproxy','*','--silent','--show-error','--cacert',str(directory/'operator-ca.crt'),'--resolve',hostname+':443:'+meta['node_ip'],'--output','/dev/null','--write-out','%{http_code}']
 if cert:args+=['--cert',str(directory/(cert+'.crt')),'--key',str(directory/(cert+'.key'))]
 for name,value in ((headers or {}).items() if isinstance(headers,dict) else (headers or [])):args+=['--header',name+': '+value]
 if data:args+=['--data-binary','@'+str(data)]
 value=request_with_deadline(args+['https://'+hostname+path],timeline,subprocess.run,deadline=deadline)
 timeline[-1]['path']=path
 return value
def check(name,condition):
 if not condition:raise AssertionError(name)
 result['checks'][name]='PASS'
def until_status(expected,timeout=2,deadline=None):
 return wait_status(request,expected,timeout,deadline=deadline)

try:
 for name,cert in [('no_certificate',None),('tester_ca','tester-certificate'),('smoke_ca','smoke-certificate')]:
  value=request(cert=cert);check(name+'_denied',value['status']=='000' and ('certificate required' in value['error'] or 'unknown ca' in value['error']))
 control('grant',dict(seconds=60));until_status(200)
 control('revoke');elapsed=until_status(403);result['revoke_seconds']=elapsed
 check('ordinary_tester_grant_does_not_admit_operator',request()['status']=='403')
 control('grant',dict(seconds=60));until_status(200)
 check('grafana_login_separate_from_operator_admission',request('/api/user')['status']=='401')
 forged={'X-WEBAUTH-USER':'fixture-admin','X-Forwarded-User':'fixture-admin','X-User-ID':'1','X-Role':'admin','X-Forwarded-Host':'forged.invalid','X-Forwarded-Proto':'http','X-Forwarded-Method':'CONNECT','X-Forwarded-Uri':'/forged'}
 forged['X-Forwarded-For']='203.0.113.99'
 check('forged_identity_and_request_metadata_do_not_bypass_grafana',request('/api/user?fixture_metadata=1',headers=forged)['status']=='401')
 rows=[json.loads(line) for line in a.audit.read_text().splitlines() if line.startswith('{')]
 metadata=next(row for row in reversed(rows) if row.get('kind')=='authorization' and row.get('uri')=='/api/user?fixture_metadata=1')
 assert {key:metadata[key] for key in ['host','proto','method','uri','client']}==dict(host=meta['host'],proto='https',method='GET',uri='/api/user?fixture_metadata=1',client=meta['allowed_source'].removesuffix('/32')),metadata
 check('actual_regenerated_metadata_at_authorizer',metadata['accepted'] and metadata['peer_matches'])
 result['regenerated_metadata']=metadata
 for path,headers in [('/api/live/ws',{}),('/api/ds/query',{'Connection':'Upgrade','Upgrade':'websocket'})]:check('upgrade_denied_'+path.replace('/','_'),request(path,headers=headers)['status']=='404')
 check('wrong_http_host_denied',request(headers={'Host':'other.invalid'})['status'] in ['404','421'])
 value=request(host='wrong.invalid');check('wrong_sni_host_denied',value['status']=='000' or value['status'] in ['404','421'])
 # Same trusted CA, unrostered leaf, with a forged rostered certificate header.
 leaf=directory/'unrostered'
 for args in [
  ['openssl','req','-new','-newkey','rsa:2048','-nodes','-subj','/CN=unrostered-fixture','-keyout',str(leaf)+'.key','-out',str(leaf)+'.csr'],
  ['openssl','x509','-req','-in',str(leaf)+'.csr','-CA',str(directory/'operator-ca.crt'),'-CAkey',str(directory/'operator-ca.key'),'-CAcreateserial','-out',str(leaf)+'.crt','-days','1','-extfile',str(directory/'certificate.ext')]]:subprocess.run(args,check=True,capture_output=True)
 fake=base64.b64encode((directory/'certificate.der').read_bytes()).decode()
 check('unrostered_leaf_cannot_forge_verified_certificate',request(cert='unrostered',headers={'X-Forwarded-Tls-Client-Cert':fake})['status']=='403')
 duplicates=[('X-Forwarded-Tls-Client-Cert',fake),('x-forwarded-tls-client-cert',fake)]
 check('duplicate_case_variant_browser_headers_stripped',request(headers=duplicates)['status']=='200')
 check('unrostered_duplicate_case_variant_spoof_denied',request(cert='unrostered',headers=duplicates)['status']=='403')
 for raw in ['', '%%%%', fake+','+fake, 'x'*16385]:
  check('browser_bad_evidence_stripped_'+str(len(raw)),request(headers={'X-Forwarded-Tls-Client-Cert':raw})['status']=='200')
 chain=directory/'four-certificate-chain.crt'
 chain.write_bytes(b''.join((directory/name).read_bytes() for name in ['certificate.crt','operator-ca.crt','tester-ca.crt','smoke-ca.crt']))
 (directory/'four-certificate-chain.key').write_bytes((directory/'certificate.key').read_bytes())
 check('actual_tls_four_entry_chain_leaf_identity',request(cert='four-certificate-chain')['status']=='200')
 wrong=directory/'unrostered-rostered-chain.crt';wrong.write_bytes((directory/'unrostered.crt').read_bytes()+(directory/'certificate.crt').read_bytes()+(directory/'operator-ca.crt').read_bytes())
 (directory/'unrostered-rostered-chain.key').write_bytes((directory/'unrostered.key').read_bytes())
 check('actual_tls_rostered_nonleaf_never_identity',request(cert='unrostered-rostered-chain',headers=duplicates)['status']=='403')
 # An alternate Docker-network source presents the real operator certificate.
 network=json.loads(subprocess.check_output(['docker','--context','default','inspect',node],text=True))[0]['NetworkSettings']['Networks']
 network=next(iter(network))
 code="import ssl,socket,http.client;context=ssl.create_default_context(cafile='/cert/operator-ca.crt');context.load_cert_chain('/cert/certificate.crt','/cert/certificate.key');context.set_alpn_protocols(['http/1.1']);connection=http.client.HTTPSConnection("+repr(meta['host'])+",timeout=8,context=context);connection.sock=context.wrap_socket(socket.create_connection(("+repr(meta['node_ip'])+",443),timeout=8),server_hostname="+repr(meta['host'])+");connection.request('GET','/login',headers={'Host':"+repr(meta['host'])+"});print(connection.getresponse().status,end='')"
 args=['docker','--context','default','run','--rm','--read-only','--network',network,'--user',str(os.getuid())+':'+str(os.getgid()),'--cap-drop=ALL','--memory=64m','--label','astracode.fixture=m014-task51','-v',str(directory)+':/cert:ro','--entrypoint','python3','sha256:fa2dceb756a96256718666006951505aecde6f05610691619282aa79b9d2efc7','-c',code]
 value=subprocess.run(args,capture_output=True,text=True,timeout=20);(a.output/'source-probe.json').write_text(json.dumps(dict(exit=value.returncode,stdout=value.stdout,stderr=value.stderr),indent=2)+'\n');check('unauthorized_source_with_valid_mtls_denied',value.returncode==0 and value.stdout=='403')
 control('mutate',dict(kind='release'));result['release_change_seconds']=until_status(403)
 check('stale_release_closes_authorization',True)
 control('mutate',dict(kind='restore'));until_status(200)
 body=directory/'oversized-body';body.write_bytes(b'X'*(1048576+1))
 check('request_body_remains_bounded_1mib',request('/api/ds/query',data=body)['status']=='413');body.unlink()
 # Stop only this fixture's exact root authority process, then restore it.
 code="from pathlib import Path;import os,signal;found=[]\nfor p in Path('/proc').iterdir():\n if not p.name.isdigit():continue\n try:a=(p/'cmdline').read_bytes().split(b'\\0')\n except FileNotFoundError:continue\n if b'/src/tools/observability/native-operator-node.py' in a and b'authority' in a:found.append(int(p.name))\nassert len(found)==1 and found[0]>1,found\nprint(found[0])"
 pid=int(subprocess.check_output(['docker','--context','default','exec',node,'python3','-c',code],text=True))
 def signal(number):subprocess.run(['docker','--context','default','exec',node,'python3','-c','import os;os.kill('+str(pid)+','+str(number)+')'],check=True,capture_output=True)
 signal(19)
 try:
  result['authority_outage_denial_seconds']=until_status(403,timeout=4)
  check('authority_outage_fails_closed',True)
 finally:signal(18)
 until_status(200,timeout=5)
 # Change actual protected native epoch files. Judge's readback is transported
 # into the authority's explicit offline observation input, without booting VMs.
 def fresh_operation():
  control('fixture_operation')
  end=time.monotonic()+8
  while time.monotonic()<end:
   if control('status')['monitoring']=='ready':break
   time.sleep(.1)
  control('grant',dict(seconds=60));until_status(200)
 for role in ['app','judge']:
  target=node.removesuffix('-app')+'-'+role
  code="from pathlib import Path;p=Path('/run/astracode/epoch');p.write_text(p.read_text().strip()+'-changed\\n');print(p.read_text(),end='')"
  actual=subprocess.check_output(['docker','--context','default','exec',target,'python3','-c',code],text=True)
  try:
   if role=='judge':subprocess.run(['docker','--context','default','exec','-e','M014_NATIVE_STACK=1',target,'python3','-B','/src/tools/observability/native-operator-node.py','judge-once'],check=True,capture_output=True)
   observation=control('observe');assert observation['status']['phase']=='draining',observation
   result[role+'_epoch_observation']=observation
   result[role+'_epoch_mutation']=dict(actual=actual.strip(),observation_received_monotonic=time.monotonic(),authorization_cache_bound_seconds=2,http_observation_bound_seconds=3)
   result[role+'_epoch_denial_seconds']=until_status(403,timeout=3,deadline=observation['monotonic']+3)
   audits=[json.loads(line) for line in a.audit.read_text().splitlines() if line.startswith('{')]
   decisions=[row for row in audits if row.get('kind')=='lease-decision' and row['monotonic']>=observation['monotonic'] and row.get('uri')=='/login']
   assert decisions and any(not row['accepted'] for row in decisions),decisions
   assert not any(row['accepted'] and row['monotonic']>observation['monotonic']+2 for row in decisions),decisions
   check('actual_native_'+role+'_epoch_change_closes_authorization',True)
  finally:
   original='synthetic-'+role+'-epoch\n'
   restore="from pathlib import Path;Path('/run/astracode/epoch').write_text("+repr(original)+")"
   subprocess.run(['docker','--context','default','exec',target,'python3','-c',restore],check=True,capture_output=True)
   if role=='judge':subprocess.run(['docker','--context','default','exec','-e','M014_NATIVE_STACK=1',target,'python3','-B','/src/tools/observability/native-operator-node.py','judge-once'],check=True,capture_output=True)
  fresh_operation()
 control('mutate',dict(kind='close'));result['closure_seconds']=until_status(403)
 check('closing_window_denies_operator',True)
 fresh_operation()
 result['status']='PASS'
except BaseException as error:result['status']='BLOCKED';result['error']=str(error);raise
finally:
 (a.output/'request-timeline.json').write_text(json.dumps(timeline,indent=2)+'\n')
 (a.output/'denials-result.json').write_text(json.dumps(result,indent=2)+'\n')
print(json.dumps(result))
