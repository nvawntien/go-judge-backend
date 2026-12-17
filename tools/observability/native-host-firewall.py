#!/usr/bin/env python3
"""Exercise the production host firewall inside the two disposable node netns."""
import argparse,base64,json,subprocess,time
from pathlib import Path
from native_cluster import Cluster
from native_probe import classify
p=argparse.ArgumentParser();p.add_argument('--handoff',type=Path,required=True);p.add_argument('--output',type=Path,required=True);a=p.parse_args();a.output.mkdir(parents=True,exist_ok=True)
meta=json.loads(a.handoff.read_text());c=Cluster.reuse(a.handoff,meta['image'],a.output)
active=json.loads((a.handoff.parent/'active-fixture.json').read_text())
addresses={r:json.loads(c.docker('inspect',n))[0]['NetworkSettings']['Networks'][c.prefix]['IPAddress'] for r,n in c.nodes.items()}
result=dict(scope='actual private node nft and post-DNAT paths; synthetic probe Pods; no Azure traffic',checks={})
servers=[]
def apply(value):c.kubectl('apply','-f','-',content=json.dumps(value))
certificate=base64.b64encode((c.work/'operator/certificate.der').read_bytes()).decode()
def probe(role,url,expected):
 command=['docker','--context','default','exec',c.nodes['app'],'/bin/kubectl','--request-timeout=5s','-n','m014-firewall','exec','source-'+role,'--','/fixture','network-probe-tls' if url.startswith('https:') else 'network-probe',url]
 if expected=='operator-denial':command[-2]='network-probe-spoof';command.append(certificate)
 value=subprocess.run(command,capture_output=True,text=True,timeout=8)
 return classify(value,expected)

try:
 apply(dict(apiVersion='v1',kind='Namespace',metadata=dict(name='m014-firewall')))
 for role in ['app','judge']:
  # These listeners give closed-port tests a real positive control. The active
  # kubelet/API listeners are never replaced or reconfigured.
  code="from http.server import HTTPServer,BaseHTTPRequestHandler;import threading,time\nclass H(BaseHTTPRequestHandler):\n def do_GET(self):self.send_response(200);self.end_headers()\n def log_message(self,*args):pass\nfor port in [22,2379,2380]:threading.Thread(target=HTTPServer(('0.0.0.0',port),H).serve_forever,daemon=True).start()\ntime.sleep(180)"
  servers.append(subprocess.Popen(['docker','--context','default','exec',c.nodes[role],'python3','-B','-c',code],stdout=subprocess.DEVNULL,stderr=subprocess.DEVNULL))
  for port in [22,2379,2380]:
   # Listener startup is awaited, never interpreted as a firewall denial.
   c.wait(lambda: c.exec(role,'python3','-c',"import urllib.request;print(urllib.request.urlopen('http://127.0.0.1:"+str(port)+"',timeout=1).status)")=='200','positive fixture listener',timeout=5)
  apply(dict(apiVersion='v1',kind='Pod',metadata=dict(name='source-'+role,namespace='m014-firewall'),spec=dict(nodeSelector={'astracode.io/node-role':role},automountServiceAccountToken=False,containers=[dict(name='probe',image=active['fixture_image'],imagePullPolicy='Never',args=['firewall-probe'],resources=dict(limits=dict(cpu='100m',memory='64Mi')))])))
  c.wait(lambda:json.loads(c.kubectl('-n','m014-firewall','get','pod/source-'+role,'-o','json')).get('status',{}).get('phase')=='Running','unrestricted firewall probe '+role,timeout=30)
 # Different original Service address DNATs to the same real App API port.
 apply(dict(apiVersion='v1',kind='Service',metadata=dict(name='wrong-original-api',namespace='m014-firewall'),spec=dict(ports=[dict(name='https',port=443,targetPort=6443)])))
 apply(dict(apiVersion='discovery.k8s.io/v1',kind='EndpointSlice',metadata=dict(name='wrong-original-api',namespace='m014-firewall',labels={'kubernetes.io/service-name':'wrong-original-api'}),addressType='IPv4',ports=[dict(name='https',protocol='TCP',port=6443)],endpoints=[dict(addresses=[addresses['app']],conditions=dict(ready=True))]))
 wrong=json.loads(c.kubectl('-n','m014-firewall','get','service/wrong-original-api','-o','json'))['spec']['clusterIP']
 for role in ['app','judge']:
  for target in ['app','judge']:
   for port in [22,2379,2380,10250]:
    url=('https' if port==10250 else 'http')+'://'+addresses[target]+':'+str(port)
    result['checks'][role+'_to_'+target+'_'+str(port)]=probe(role,url,'network')
  result['checks'][role+'_direct_app_api']=probe(role,'https://'+addresses['app']+':6443/readyz','network')
  result['checks'][role+'_wrong_original_service']=probe(role,'https://'+wrong+'/readyz','network')
  positive=probe(role,'https://10.43.0.1/readyz','http')
  assert positive['status'] in [200,401,403],positive
  result['checks'][role+'_exact_api_service_post_dnat']=positive
  # Direct unrelated peers can never authenticate as the observed Traefik peer.
  value=probe(role,'http://'+addresses['app']+':18080/observability-operator','operator-denial')
  result['checks'][role+'_direct_operator_denied']=value
 for namespace,pod in [('astracode-app','auth-service'),('astracode-judge','judge-worker')]:
  command=['docker','--context','default','exec',c.nodes['app'],'/bin/kubectl','--request-timeout=5s','-n',namespace,'exec',pod,'--','/fixture','network-probe-spoof','http://'+addresses['app']+':18080/observability-operator',certificate]
  value=subprocess.run(command,capture_output=True,text=True,timeout=8)
  result['checks'][pod+'_forged_rostered_evidence_denied']=classify(value,'operator-denial')
 for role in ['app','judge']:
  (a.output/(role+'-nft.json')).write_text(c.exec(role,'nft','-j','list','table','inet','astra_host')+'\n')
 # Keep structured measurements separate from the common phase PASS map.
 result['observations']=result['checks'];result['checks']={name:'PASS' for name in result['observations']}
 result['status']='PASS'
except BaseException as error:result.update(status='BLOCKED',error=str(error));raise
finally:
 (a.output/'result.json').write_text(json.dumps(result,indent=2)+'\n')
 c.kubectl('delete','namespace/m014-firewall','--wait=true','--timeout=30s',timeout=40)
 for server in servers:server.terminate()
print(json.dumps(result))
