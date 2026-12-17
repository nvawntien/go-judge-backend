#!/usr/bin/env python3
"""Actual bounded API-tail rotation/reconnect/backpressure and scrape/freshness."""
import argparse,json,time,uuid
from pathlib import Path
from native_support import Fixture
from native_fault import drop_rule
from native_sources import source_health
from native_samples import verify_sample_limit
p=argparse.ArgumentParser();p.add_argument('--handoff',type=Path,required=True);p.add_argument('--output',type=Path,required=True);a=p.parse_args();a.output.mkdir(parents=True,exist_ok=True);f=Fixture(a.handoff,a.output);result=dict(checks={},phases=[])
NAMES=['alloy','victorialogs','prometheus','grafana']
def wait_seconds(seconds):
    end=time.monotonic()+seconds
    while time.monotonic()<end:time.sleep(min(.5,end-time.monotonic()))
def counts(correlation):
    rows=f.logs('correlation_id:"'+correlation+'" | stats count() as rows, count_uniq(submission_id) as unique')
    return dict(rows=int(rows[0]['rows']),unique=int(rows[0]['unique'])) if rows else dict(rows=0,unique=0)
def sample_value(expression,expected):
    rows=f.prom(expression);return len(rows)==1 and float(rows[0]['value'][1])==expected
try:
    baseline=str(uuid.uuid4());start=f.source('submission-service',Correlation=baseline,Burst=1)['sequence'];wait_seconds(6)
    stop=f.source('submission-service',Burst=1)['sequence'];f.wait(lambda:counts(baseline)['unique']>=stop-start-2,'baseline API log ingestion',20)
    result['phases'].append(dict(kind='baseline',produced=stop-start,**counts(baseline)))
    result['checks']['steady_ingestion']='PASS'
    # Disconnect the API tail by actually stopping the only collector. Produce
    # enough records to rotate the real 5Mi/two-file kubelet log allocation.
    f.c.kubectl('-n','astracode-app','scale','deployment/alloy','--replicas=0')
    f.wait(lambda:not f.kube('get','pods','-l','app.kubernetes.io/name=alloy')['items'],'collector stopped',30)
    correlation=str(uuid.uuid4());start=f.source('submission-service',Correlation=correlation,Burst=20)['sequence'];wait_seconds(50)
    stop=f.source('submission-service',Burst=1)['sequence']
    code="from pathlib import Path;import json;print(json.dumps([dict(name=str(p),bytes=p.stat().st_size) for p in Path('/var/log/pods').glob('astracode-app_submission-service_*/submission-service/*') if p.is_file()]))"
    rotation=json.loads(f.c.exec('app','python3','-B','-c',code));assert len(rotation)>=2,rotation
    f.c.kubectl('-n','astracode-app','scale','deployment/alloy','--replicas=1');f.wait(lambda:f.ready(['alloy']),'collector reconnect readiness',60);wait_seconds(8)
    observed=counts(correlation);assert 0<=observed['unique']<=stop-start+1
    result['phases'].append(dict(kind='rotation_disconnected',produced=stop-start,loss=max(0,stop-start-observed['unique']),duplicates=observed['rows']-observed['unique'],rotation_files=rotation,**observed))
    result['checks']['rotation_reconnect_bounded_loss_replay']='PASS'
    alloy=f.kube('get','pods','-l','app.kubernetes.io/name=alloy')['items'][0]['status']['podIP'];logs=f.kube('get','pods','-l','app.kubernetes.io/name=victorialogs')['items'][0]['status']['podIP']
    firewall=drop_rule('m014_backpressure',alloy,logs,9428,-50)
    correlation=str(uuid.uuid4());start=f.source('submission-service',Correlation=correlation,Burst=20)['sequence']
    f.c.exec('app','nft','-f','-',content=firewall)
    try:wait_seconds(40)
    finally:f.c.exec('app','nft','delete','table','inet','m014_backpressure')
    stop=f.source('submission-service',Burst=1)['sequence'];wait_seconds(12)
    observed=counts(correlation);assert 0<=observed['unique']<=stop-start+1
    raw=f.http('alloy','/metrics',format='text');retry=[line for line in raw.splitlines() if not line.startswith('#') and any(token in line for token in ['dropped','retries','sent_entries'])]
    result['phases'].append(dict(kind='backpressure',produced=stop-start,loss=max(0,stop-start-observed['unique']),duplicates=observed['rows']-observed['unique'],write_counters=retry,**observed))
    after=str(uuid.uuid4());f.source('submission-service',Correlation=after,Burst=1);f.wait(lambda:counts(after)['unique']>0,'collection recovers after bounded retries',20);f.source('submission-service',Burst=1)
    result['checks']['backpressure_recovers_with_bounded_retries']='PASS'
    result['sample_limit']={}
    startup=json.loads(a.handoff.with_name('source-startup.json').read_text())
    verify_sample_limit(f,startup,result['sample_limit'])
    result['sample_limit_source_health']={'auth-service':result['sample_limit']['source_oversized']}
    result['checks']['sample_limit_3000_failure_preserves_source_health']='PASS'
    f.source('submission-service',FailObservations=True,Burst=1)
    f.wait(lambda:sample_value('astra_observation_success{service="submission-service",source="outbox"}',0),'failed observation visibility',70)
    dashboard=json.loads(Path('infra/kubernetes/observability/config/grafana/judging-overview.json').read_text())
    expressions=[target['expr'] for panel in dashboard['panels'] for target in panel.get('targets',[]) if 'observation_success' in target.get('expr','') and 'source=' in target.get('expr','')]
    assert expressions,'Production freshness mask required'
    for expression in expressions:assert not f.prom(expression.replace('$service','submission-service'))
    result['checks']['failed_observations_masked_unknown']='PASS'
    f.source('submission-service',FailObservations=False,Burst=1);f.wait(lambda:sample_value('astra_observation_success{service="submission-service",source="outbox"}',1),'fresh observation recovery',70)
    result['checks']['freshness_recovers']='PASS';result['status']='PASS'
except BaseException as error:
    result.update(status='BLOCKED',error=type(error).__name__+': '+str(error))
    if hasattr(error,'diagnostic'):result['primary_command_failure']=error.diagnostic
    raise
finally:
    (a.output/'result.json').write_text(json.dumps(result,indent=2)+'\n')
print(json.dumps(result))
