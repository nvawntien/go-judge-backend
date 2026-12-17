#!/usr/bin/env python3
"""Native private datasource query checks; credentials never leave this process."""
import argparse,base64,json,subprocess,time,urllib.request,urllib.parse,urllib.error
from datetime import datetime
from pathlib import Path

p=argparse.ArgumentParser();p.add_argument('--service',choices=['auth-service','problem-service','submission-service','judge-worker'],default='submission-service');args=p.parse_args()

def kube(*args):return json.loads(subprocess.check_output(['/bin/kubectl',*args,'-o','json']))
services=kube('get','services','-n','astracode-app')['items'];ips={o['metadata']['name']:o['spec']['clusterIP'] for o in services}
secrets=kube('get','secret/grafana-runtime','-n','astracode-app')['data']
password=base64.b64decode(secrets['GF_SECURITY_ADMIN_PASSWORD']).decode()
user=base64.b64decode(secrets['GF_SECURITY_ADMIN_USER']).decode()
base='http://'+ips['grafana']+':3000'
def request(path,data=None,auth=True):
 headers={'Host':'grafana.testing.invalid'}
 if auth:headers['Authorization']='Basic '+base64.b64encode((user+':'+password).encode()).decode()
 if data is not None:headers['Content-Type']='application/json'
 with urllib.request.urlopen(urllib.request.Request(base+path,json.dumps(data).encode() if data is not None else None,headers),timeout=8) as response:return json.loads(response.read())
query={'from':'now-5m','to':'now','queries':[{'refId':'A','datasource':{'type':'victoriametrics-logs-datasource','uid':'victorialogs'},'expr':'service:"submission-service" collector:"alloy" _time:1m | limit 10','queryType':'instant','maxLines':20,'intervalMs':1000,'maxDataPoints':100}]}
query['queries'][0]['expr']=query['queries'][0]['expr'].replace('submission-service',args.service)
value=request('/api/ds/query',query)
rows=[]
for frame in value.get('results',{}).get('A',{}).get('frames',[]):
 fields=[f['name'] for f in frame['schema']['fields']]
 if 'Line' not in fields:continue
 for row in zip(*frame['data']['values']):rows.append(dict(zip(fields,row)))
assert rows,'No returned Grafana log frame/row'
assert all(row['Line']=='Synthetic fixture verdict' for row in rows),rows
for row in rows:
 labels=row['labels'];assert labels['event']=='submission.verdict.persisted'
 assert labels['correlation_id'] and labels['attempt_id']
 assert int(labels['submission_id'])>0
 observed=datetime.fromisoformat(labels['timestamp'].replace('Z','+00:00')).timestamp()*1000
 assert abs(row['Time']-observed)<1, (row['Time'],observed)
 assert labels['_stream']=='{environment="s3",service="'+args.service+'"}',labels['_stream']
assert 'M014_CENTRAL_SENSITIVE_SENTINEL' not in json.dumps(value)
try:request('/api/ds/query',query,False)
except urllib.error.HTTPError as error:assert error.code==401
else:raise AssertionError('Anonymous actual query accepted')
Path('/fixture/native-query-result.json').write_text(json.dumps(value,indent=2)+'\n')
print(json.dumps(dict(status='PASS',service=args.service,actual_rows=len(rows),line='Synthetic fixture verdict',normalized_stream=True,timestamp_matches_application=True,anonymous_query_denied=True,submission_id_present=all('submission_id' in row['labels'] for row in rows))))
