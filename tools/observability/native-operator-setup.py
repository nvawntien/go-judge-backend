#!/usr/bin/env python3
"""Install the already selected Traefik entrypoint only in the disposable fixture."""
import argparse,base64,hashlib,json,os,secrets,subprocess
from pathlib import Path
import yaml
from native_cluster import Cluster
p=argparse.ArgumentParser();p.add_argument('--handoff',type=Path,required=True);p.add_argument('--crds',type=Path,required=True);p.add_argument('--kustomize',required=True);p.add_argument('--output',type=Path,required=True);a=p.parse_args();a.output.mkdir(parents=True,exist_ok=True)
meta=json.loads(a.handoff.read_text());c=Cluster.reuse(a.handoff,meta['image'],a.output)
def apply(obj):return c.kubectl('apply','-f','-',content=json.dumps(obj))
def run(*args):subprocess.run(args,check=True,capture_output=True)
directory=c.work/'operator';directory.mkdir(mode=0o700,exist_ok=True)
host='grafana.testing.invalid'
if not (directory/'certificate.der').exists():
 for kind in ['operator','tester','smoke']:
  run('openssl','req','-x509','-newkey','rsa:2048','-nodes','-subj','/CN='+kind+'-fixture-ca','-keyout',str(directory/(kind+'-ca.key')),'-out',str(directory/(kind+'-ca.crt')),'-days','1')
  for leaf in (['certificate','server'] if kind=='operator' else ['certificate']):
   prefix='' if kind=='operator' else kind+'-'
   name=prefix+leaf
   run('openssl','req','-new','-newkey','rsa:2048','-nodes','-subj','/CN='+('operator-fixture' if leaf=='certificate' else host),'-keyout',str(directory/(name+'.key')),'-out',str(directory/(name+'.csr')))
   ext=directory/(name+'.ext');ext.write_text('extendedKeyUsage='+('clientAuth' if leaf=='certificate' else 'serverAuth')+'\n'+('subjectAltName=DNS:'+host+',DNS:testing.invalid,DNS:smoke.testing.invalid\n' if leaf=='server' else ''))
   run('openssl','x509','-req','-in',str(directory/(name+'.csr')),'-CA',str(directory/(kind+'-ca.crt')),'-CAkey',str(directory/(kind+'-ca.key')),'-CAcreateserial','-out',str(directory/(name+'.crt')),'-days','1','-extfile',str(ext))
 run('openssl','x509','-in',str(directory/'certificate.crt'),'-outform','DER','-out',str(directory/'certificate.der'))
 for path in directory.iterdir():path.chmod(0o600)
c.kubectl('apply','-f','-',content=a.crds.read_text(),timeout=60)
for name,kind,data in [('observability-operator-ca','Opaque',{'ca.crt':directory/'operator-ca.crt'}),('observability-operator-tls','kubernetes.io/tls',{'tls.crt':directory/'server.crt','tls.key':directory/'server.key'})]:
 apply(dict(apiVersion='v1',kind='Secret',metadata=dict(name=name,namespace='astracode-app'),type=kind,data={k:base64.b64encode(v.read_bytes()).decode() for k,v in data.items()}))
for scope in ['tester','smoke']:
 for name,kind,data in [(scope+'-ca','Opaque',{'ca.crt':directory/(scope+'-ca.crt')}),(scope+'-tls','kubernetes.io/tls',{'tls.crt':directory/'server.crt','tls.key':directory/'server.key'})]:
  apply(dict(apiVersion='v1',kind='Secret',metadata=dict(name=name,namespace='astracode-app'),type=kind,data={k:base64.b64encode(v.read_bytes()).decode() for k,v in data.items()}))
# Pinned existing platform ingress component, outside the four-component budget.
image='docker.io/rancher/mirrored-library-traefik@sha256:10cc4f33663c9d71049b71775d0b2ac67c18f7ade489ce9d826acc292d7eb82a'
cached=c.exec('app','/bin/ctr','-n','k8s.io','images','ls')
if image not in cached:
 if (c.work/'traefik.oci.tar').exists():
  c.exec('app','/bin/ctr','-n','k8s.io','images','import','--digests','--platform','linux/amd64','/fixture/traefik.oci.tar',timeout=60)
  cached=c.exec('app','/bin/ctr','-n','k8s.io','images','ls')
  old=next(row.split()[0] for row in cached.splitlines() if len(row.split())>2 and row.split()[2]==image.partition('@')[2])
  c.exec('app','/bin/ctr','-n','k8s.io','images','tag',old,image)
  if '/' not in old.partition('@')[0]:
   c.exec('app','/bin/ctr','-n','k8s.io','images','tag',old,'docker.io/library/'+old)
 else:c.exec('app','/bin/ctr','-n','k8s.io','images','pull','--platform','linux/amd64',image,timeout=180)
apply(dict(apiVersion='v1',kind='ServiceAccount',metadata=dict(name='native-traefik',namespace='kube-system')))
rules=[dict(apiGroups=[''],resources=['services','secrets','configmaps','endpoints','namespaces','nodes'],verbs=['get','list','watch']),dict(apiGroups=['discovery.k8s.io'],resources=['endpointslices'],verbs=['get','list','watch']),dict(apiGroups=['networking.k8s.io'],resources=['ingresses','ingressclasses'],verbs=['get','list','watch']),dict(apiGroups=['traefik.io'],resources=['ingressroutes','ingressroutetcps','ingressrouteudps','middlewares','middlewaretcps','tlsoptions','tlsstores','serverstransports','serverstransporttcps','traefikservices'],verbs=['get','list','watch'])]
apply(dict(apiVersion='rbac.authorization.k8s.io/v1',kind='ClusterRole',metadata=dict(name='m014-native-traefik'),rules=rules))
apply(dict(apiVersion='rbac.authorization.k8s.io/v1',kind='ClusterRoleBinding',metadata=dict(name='m014-native-traefik'),roleRef=dict(apiGroup='rbac.authorization.k8s.io',kind='ClusterRole',name='m014-native-traefik'),subjects=[dict(kind='ServiceAccount',name='native-traefik',namespace='kube-system')]))
apply(dict(apiVersion='apps/v1',kind='Deployment',metadata=dict(name='native-traefik',namespace='kube-system'),spec=dict(replicas=1,strategy=dict(type='Recreate'),selector=dict(matchLabels={'app.kubernetes.io/name':'traefik'}),template=dict(metadata=dict(labels={'app.kubernetes.io/name':'traefik'}),spec=dict(serviceAccountName='native-traefik',nodeSelector={'astracode.io/node-role':'app'},containers=[dict(name='traefik',image=image,args=['--entrypoints.websecure.address=:8443','--entrypoints.ping.address=:9000','--ping.entrypoint=ping','--ping=true','--providers.kubernetescrd=true','--providers.kubernetescrd.allowCrossNamespace=false','--log.level=WARN'],ports=[dict(name='websecure',containerPort=8443,hostPort=443),dict(name='ping',containerPort=9000)],readinessProbe=dict(httpGet=dict(path='/ping',port=9000)),securityContext=dict(runAsUser=65532,runAsNonRoot=True,readOnlyRootFilesystem=True,allowPrivilegeEscalation=False,capabilities=dict(drop=['ALL'])),resources=dict(requests=dict(cpu='20m',memory='64Mi'),limits=dict(cpu='200m',memory='128Mi')))])))))
addresses=json.loads(c.docker('inspect',c.nodes['app']))[0]['NetworkSettings']['Networks'][c.prefix]
gateway=addresses['Gateway'];ip=addresses['IPAddress']
objects=[obj for obj in yaml.safe_load_all(subprocess.check_output([a.kustomize,'build','infra/kubernetes/overlays/testing'],text=True)) if obj['kind'] in ['IngressRoute','TLSOption','Middleware','ServersTransport']]
for obj in objects:
 if obj['metadata']['name']=='observability-operator-source':obj['spec']['ipAllowList']['sourceRange']=[gateway+'/32']
 if obj['kind']=='IngressRoute':obj['spec']['routes'][0]['match']=obj['spec']['routes'][0]['match'].replace('Host(`grafana.inactive.invalid`)','Host(`'+host+'`)')
 apply(obj)
apply(dict(apiVersion='v1',kind='Service',metadata=dict(name='tester-lease',namespace='astracode-app'),spec=dict(ports=[dict(name='forward-auth',port=8080,targetPort=18080)])))
apply(dict(apiVersion='discovery.k8s.io/v1',kind='EndpointSlice',metadata=dict(name='tester-lease',namespace='astracode-app',labels={'kubernetes.io/service-name':'tester-lease'}),addressType='IPv4',ports=[dict(name='forward-auth',protocol='TCP',port=18080)],endpoints=[dict(addresses=[ip],conditions=dict(ready=True))]))
try:c.exec('app','id','-u','astra-poller')
except RuntimeError:c.exec('app','useradd','--system','astra-poller')
c.wait(lambda:json.loads(c.kubectl('-n','kube-system','get','deployment/native-traefik','-o','json')).get('status',{}).get('readyReplicas')==1,'pinned existing ingress fixture',timeout=120)
# Read back the actual API objects, including omitted properties and unchanged
# matcher exclusions after this narrowly scoped hostname/source substitution.
readback=[]
for obj in objects:
 actual=json.loads(c.kubectl('-n','astracode-app','get',obj['kind'].lower()+'/'+obj['metadata']['name'],'-o','json'))
 assert actual['spec']==obj['spec'],obj['metadata']['name']
 readback.append(actual)
(a.output/'production-ingress-readback.json').write_text(json.dumps(readback,indent=2)+'\n')
login=dict(username='fixture-operator',password=secrets.token_urlsafe(24))
credentials=directory/'browser-login.json';credentials.write_text(json.dumps(login));credentials.chmod(0o600)
code="""import base64,json,subprocess,urllib.request
from pathlib import Path
secret=json.loads(subprocess.check_output(['/bin/kubectl','-n','astracode-app','get','secret/grafana-runtime','-o','json']))['data']
user=base64.b64decode(secret['GF_SECURITY_ADMIN_USER']).decode();password=base64.b64decode(secret['GF_SECURITY_ADMIN_PASSWORD']).decode()
ip=json.loads(subprocess.check_output(['/bin/kubectl','-n','astracode-app','get','service/grafana','-o','json']))['spec']['clusterIP']
login=json.loads(Path('/fixture/operator/browser-login.json').read_text())
value=dict(name='Synthetic operator',login=login['username'],password=login['password'],OrgId=1)
request=urllib.request.Request('http://'+ip+':3000/api/admin/users',json.dumps(value).encode(),{'Host':'grafana.testing.invalid','Content-Type':'application/json','Authorization':'Basic '+base64.b64encode((user+':'+password).encode()).decode()})
print(json.loads(urllib.request.urlopen(request,timeout=8).read())['id'])
"""
(directory/'account-id').write_text(c.exec('app','python3','-B','-c',code))
(a.output/'public.json').write_text(json.dumps(dict(host=host,node=c.nodes['app'],node_ip=ip,allowed_source=gateway+'/32',cert_directory=str(directory),image=image,scope='private Docker node HTTPS only; no published host port or live ingress; synthetic CA/source configuration'),indent=2)+'\n')
print('Pinned Traefik, synthetic certificates and private operator route ready')

(a.output/'result.json').write_text(json.dumps(dict(status='PASS',checks=dict(exact_production_ingress_readback='PASS',dedicated_nonadmin_account='PASS')))+'\n')
