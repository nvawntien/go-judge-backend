"""Validate source exposition separately from an exact, fresh scrape-limit cause.

Prometheus v3.16.0 scrape/target.go defines errSampleLimit with the exact text
below; scrape/scrape.go propagates it to Target.Report/lastError. Offline doubles
exercise this verifier, while real pinned execution remains a separate gate.
"""
import datetime,json,time,math,re
from enum import Enum
from pathlib import Path
from native_sources import source_health
LABELS=dict(job='applications',service='auth-service',instance='auth-service.astracode-app.svc:9400')
SELECTOR='{'+','.join(k+'="'+v+'"' for k,v in LABELS.items())+'}'
URL='http://auth-service.astracode-app.svc:9400/metrics'
SAMPLE_LIMIT_ERROR='sample limit exceeded'
# Pinned e2e28ade scrape.NewTarget initializes health=HealthUnknown and leaves
# lastScrape=time.Time{}. web/api/v1.Target serializes that time directly.
# This is source-derived, not a historical runtime observation.
NEVER_SCRAPED='0001-01-01T00:00:00Z'

class BaselineState(Enum):
    WAITING_FOR_TARGET='WAITING_FOR_TARGET'
    WAITING_FOR_FIRST_SCRAPE='WAITING_FOR_FIRST_SCRAPE'
    WAITING_FOR_QUERY_VISIBILITY='WAITING_FOR_QUERY_VISIBILITY'
    ACCEPTED='ACCEPTED'

def stamp(value):
    assert isinstance(value,str) and re.fullmatch(r'\d{4}-\d{2}-\d{2}T\d{2}:\d{2}:\d{2}(?:\.\d{1,9})?(?:Z|[+-]\d{2}:\d{2})',value),'RFC3339 scrape timestamp required'
    return datetime.datetime.fromisoformat(value.replace('Z','+00:00')).timestamp()

def target(f,*,allow_empty=False,isolated=False):
    value=f.http('prometheus','/api/v1/targets?state=active')
    assert isinstance(value,dict) and value.get('status')=='success','Prometheus target API success required'
    assert isinstance(value.get('data'),dict) and isinstance(value['data'].get('activeTargets'),list),'Valid activeTargets list required'
    rows=value['data']['activeTargets']
    assert all(isinstance(r,dict) and isinstance(r.get('labels'),dict) for r in rows),'Valid target objects required'
    if allow_empty and not rows:return None
    if isolated:assert len(rows)==1,'Exact isolated target inventory required'
    matches=[row for row in rows if row['labels'].get('job')=='applications' and row['labels'].get('service')=='auth-service']
    assert len(matches)==1,'Exact single original Auth target required'
    row=matches[0]
    assert row['labels']==LABELS and row['scrapePool']=='applications' and row['scrapeUrl']==URL,'Wrong Prometheus target identity'
    assert row.get('health') in ('unknown','up','down') and isinstance(row.get('lastError'),str),'Valid target health/error required'
    stamp(row['lastScrape'])
    return row

def source(f,startup,expected):
    row=source_health(f.c,modes=('auth-service',),expected_samples=expected)['auth-service']
    original=startup['modes']['auth-service']
    assert row['uid']==original['pod_uid'] and row['node']==original['node'] and row['container_id']==original['container_id'],'Auth source replaced'
    assert row['image']==original['image']['userSpecifiedImage']==startup['image'] and row['restarts']==original['container']['restartCount']==0,'Auth source image/restart differs'
    probe=row['probe'];assert probe['metrics_service']=='auth-service','Wrong probe identity'
    assert [e['endpoint'] for e in probe['endpoints']]==['health','metrics']
    health,metric=probe['endpoints']
    assert health['http_status']==metric['http_status']==200 and not health.get('error_category') and not metric.get('error_category'),'Source endpoint failed'
    assert metric['valid_exposition'] and metric['required_families'] and metric['identity_verified'],'Valid complete production exposition required'
    assert metric['fixture_sample_count']==metric['unique_slots']==expected,'Exact unique synthetic samples required'
    return row

def control(f,samples):
    value=f.source('auth-service',Samples=samples,Burst=1,FailObservations=False)
    assert value['service']=='auth-service' and value['samples']==samples and value['burst']==1 and value['failed_observations'] is False,'Actual workload control readback required'
    return dict(readback=value,completed_at_utc=time.time(),completed_monotonic=time.monotonic())

def number(value):
    assert not isinstance(value,bool) and isinstance(value,(str,int,float)),'Numeric sample required'
    result=float(value);assert math.isfinite(result),'Finite sample required'
    return result

def scrape(f,row,expected,*,allow_pending=False,now=None):
    # Fixed evaluation time makes up and timestamp(up) views consistent. The
    # legacy native adapter keeps its existing strict interface by default.
    if now is not None:
        query=lambda expression:f.prom_at(expression,now)
    else:
        assert not allow_pending,'Baseline requires fixed query evaluation time'
        query=f.prom
    rows=query('up'+SELECTOR);times=query('timestamp(up'+SELECTOR+')');extra=query('astra_fixture_sample'+SELECTOR)
    assert all(isinstance(v,list) for v in (rows,times,extra)),'Vector query results required'
    assert not extra,'Rejected synthetic samples must not be accepted'
    def sample(values,labels):
        assert len(values)<=1,'Multiple matching query samples refused'
        if not values:return None
        sample=values[0];assert isinstance(sample,dict) and sample.get('metric')==labels,'Exact query target identity required'
        value=sample.get('value');assert isinstance(value,list) and len(value)==2,'Valid query sample required'
        evaluation=number(value[0]);actual=number(value[1])
        if now is not None:assert abs(evaluation-now)<=.001,'Query evaluation time differs'
        return actual
    up=sample(rows,dict(LABELS,__name__='up'));sample_time=sample(times,LABELS)
    if up is not None:assert up in (0,1),'Binary up sample required'
    if sample_time is not None and now is not None:assert 0<=sample_time<=now,'Future/invalid sample timestamp refused'
    if not rows or not times:
        assert allow_pending,'Exact single query samples required'
        return None
    if sample_time+.001<stamp(row['lastScrape']):return None if allow_pending else False
    if up!=expected:
        assert not allow_pending,'Fresh baseline up sample must equal one'
        return False
    return dict(up=rows[0],sample_timestamp=times[0],synthetic_samples=[],evaluation_time=now)

def baseline_observation(f,*,now,isolated=False):
    """Only this explicit startup path permits valid pending observations."""
    row=target(f,allow_empty=True,isolated=isolated)
    if row is None:return dict(state=BaselineState.WAITING_FOR_TARGET.value,target=None)
    now=now() if callable(now) else now
    if row['health']=='unknown':
        assert row['lastScrape']==NEVER_SCRAPED and row['lastError']=='' and number(row.get('lastScrapeDuration'))==0,'Invalid never-scraped target state'
        return dict(state=BaselineState.WAITING_FOR_FIRST_SCRAPE.value,target=row)
    assert row['health']=='up' and row['lastError']=='','Actual baseline scrape failed'
    assert now-70<=stamp(row['lastScrape'])<=now,'Fresh baseline scrape required'
    observed=scrape(f,row,1,allow_pending=True,now=now)
    if observed is None:return dict(state=BaselineState.WAITING_FOR_QUERY_VISIBILITY.value,target=row)
    assert hasattr(f,'baseline_sources'),'Baseline requires original zero-sample source/Prometheus identity proof'
    identities=f.baseline_sources()
    return dict(state=BaselineState.ACCEPTED.value,target=row,query=observed,source_identity=identities)

def verify_sample_limit(f,startup,evidence):
    evidence['source_baseline']=source(f,startup,0)
    baseline=target(f);evidence['target_baseline']=baseline
    baseline_time=stamp(baseline['lastScrape'])
    assert time.time()-70<=baseline_time<=time.time(),'Fresh baseline scrape required'
    assert baseline['health']=='up' and baseline['lastError']=='','Successful baseline scrape required'
    assert scrape(f,baseline,1),'Actual successful baseline up required'
    evidence['oversized_control']=control(f,3100)
    evidence['source_oversized']=source(f,startup,3100)
    after=max(baseline_time,evidence['oversized_control']['completed_at_utc'])
    def rejected():
        row=target(f);evidence['target_rejection_observed']=row
        observed_at=stamp(row['lastScrape'])
        assert observed_at<=time.time(),'Future scrape timestamp refused'
        if observed_at<=after:return False
        if row['health']=='up':return False
        assert row['health']=='down' and row['lastError']==SAMPLE_LIMIT_ERROR,('Wrong scrape failure cause',row['lastError'])
        observed=scrape(f,row,0)
        if not observed:return False
        evidence['rejection']=dict(target=row,query=observed);return True
    f.wait(rejected,'fresh exact 3000-sample limit rejection',70)
    evidence['reset_control']=control(f,0)
    evidence['source_reset']=source(f,startup,0)
    after=max(stamp(evidence['rejection']['target']['lastScrape']),evidence['reset_control']['completed_at_utc'])
    def recovered():
        row=target(f);evidence['target_recovery_observed']=row
        observed_at=stamp(row['lastScrape'])
        assert observed_at<=time.time(),'Future scrape timestamp refused'
        if observed_at<=after:return False
        assert row['health']=='up' and row['lastError']=='','Fresh successful scrape recovery required'
        observed=scrape(f,row,1)
        if not observed:return False
        evidence['recovery']=dict(target=row,query=observed);return True
    f.wait(recovered,'fresh exact scrape recovery',70)
    evidence['source_recovered']=source(f,startup,0)
    evidence['status']='PASS'
