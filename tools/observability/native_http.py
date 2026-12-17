"""Private disposable-node HTTP operations; credentials never leave the guest."""
import base64,json,os,subprocess,sys,time,urllib.request,urllib.error,urllib.parse
from pathlib import Path

def execute(value,*,deadline=None):
    if not Path('/.dockerenv').exists() or os.environ.get('M014_NATIVE_STACK')!='1':raise ValueError('disposable node only')
    def budget(limit):
        remaining=limit if deadline is None else min(limit,deadline-time.monotonic())
        assert remaining>0,'Private HTTP observation deadline';return remaining
    def kube(*args):return json.loads(subprocess.check_output(['/bin/kubectl',*args,'-o','json'],timeout=budget(10)))
    service=value.get('service');headers={};body=value.get('data');method=value.get('method')
    if service=='source':
        source=value['source'];namespace='astracode-judge' if source=='judge-worker' else 'astracode-app'
        if source not in ['auth-service','problem-service','submission-service','judge-worker','envoy']:raise ValueError('fixed source required')
        # The Judge source is not reachable from App on 8080 by design. Use
        # the existing management execution boundary, not a network exception.
        if value.get('path')!='/fixture' or method!='PUT':raise ValueError('source control only; health uses workload-probe')
        result=subprocess.run(['/bin/kubectl','--request-timeout=5s','-n',namespace,'exec','-i',source,'--','/fixture','workload-control',source],input=json.dumps(body),text=True,capture_output=True,check=True,timeout=budget(10))
        return dict(status=200,data=json.loads(result.stdout))
    else:
        if service not in ['grafana','prometheus','victorialogs','alloy']:raise ValueError('fixed monitoring service required')
        ip=kube('-n','astracode-app','get','service/'+service)['spec']['clusterIP'];port={'grafana':3000,'prometheus':9090,'victorialogs':9428,'alloy':12345}[service];base='http://'+ip+':'+str(port)
    if service=='grafana':
        headers['Host']='grafana.testing.invalid'
        if value.get('auth')=='admin':
            secret=kube('-n','astracode-app','get','secret/grafana-runtime')['data']
            user=base64.b64decode(secret['GF_SECURITY_ADMIN_USER']).decode();password=base64.b64decode(secret['GF_SECURITY_ADMIN_PASSWORD']).decode()
        elif value.get('auth')=='editor':
            login=json.loads(Path('/fixture/operator/browser-login.json').read_text());user=login['username'];password=login['password']
        else:user=password=None
        if user:headers['Authorization']='Basic '+base64.b64encode((user+':'+password).encode()).decode()
    if body is not None:headers['Content-Type']='application/json';body=json.dumps(body).encode()
    request=urllib.request.Request(base+value.get('path','/'),body,headers,method=method)
    try:
        with urllib.request.urlopen(request,timeout=budget(8)) as response:status=response.status;raw=response.read(16*1024**2)
    except urllib.error.HTTPError as error:status=error.code;raw=error.read(1024**2)
    text=raw.decode()
    if value.get('format')=='lines':data=[json.loads(line) for line in text.splitlines() if line]
    elif value.get('format')=='text':data=text
    else:
        try:data=json.loads(text)
        except ValueError:data=text
    return dict(status=status,data=data)
if __name__=='__main__':print(json.dumps(execute(json.load(sys.stdin))))
