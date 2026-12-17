"""Shared host transport for one owned disposable native acceptance cluster."""
import json,subprocess,time
from pathlib import Path
from urllib.parse import urlencode
from native_cluster import Cluster

class Fixture:
    def __init__(self,handoff,output):
        self.meta=json.loads(handoff.read_text());self.c=Cluster.reuse(handoff,self.meta['image'],output);self.work=self.c.work
    def http(self,service,path='/',**values):
        response=json.loads(self.c.exec('app','env','M014_NATIVE_STACK=1','python3','-B','/src/tools/observability/native_http.py',content=json.dumps(dict(service=service,path=path,**values)),timeout=15))
        if response['status']!=200:raise AssertionError('Private '+service+' query status '+str(response['status']))
        return response['data']
    def kube(self,*args):return json.loads(self.c.kubectl('-n','astracode-app',*args,'-o','json'))
    def control(self,method,**params):
        code="import sys,json;sys.path.insert(0,'/src/infra/azure/lifecycle');import local_rpc;v=json.load(sys.stdin);print(json.dumps(local_rpc.call('/run/astracode/native-operator-control.sock',v['method'],v['params'],timeout=15)))"
        return json.loads(self.c.exec('app','python3','-B','-c',code,content=json.dumps(dict(method=method,params=params)),timeout=20))
    def source(self,name,**values):return self.http('source','/fixture',source=name,data=values,method='PUT')
    def prom(self,expression):return self.http('prometheus','/api/v1/query?'+urlencode(dict(query=expression)))['data']['result']
    def logs(self,query):return self.http('victorialogs','/select/logsql/query?'+urlencode(dict(query=query)),format='lines')
    def wait(self,check,description,timeout):return self.c.wait(check,description,timeout)
    def ready(self,names):
        rows=self.kube('get','deployments')['items']
        return all(any(row['metadata']['name']==name and row.get('status',{}).get('readyReplicas')==1 and row['status'].get('observedGeneration')==row['metadata']['generation'] and row['status'].get('updatedReplicas')==1 for row in rows) for name in names)
