"""Minimum 30-minute same-fixture resource acceptance; missing data fails closed."""
import json,math,time
from pathlib import Path
from native_sources import source_continuity
LIMITS={'alloy':(.2,256*1024**2),'victorialogs':(.3,384*1024**2),'prometheus':(.5,512*1024**2),'grafana':(1.,768*1024**2)}
INGESTED_ROWS_METRIC='vl_rows_ingested_total'
VIEWS=('system-overview','judging-overview','explore')

def finite(value):
    assert isinstance(value,(int,float)) and not isinstance(value,bool) and math.isfinite(value) and value>=0,'Missing/unparseable numeric observation'
    return value

def memory_snapshot(container,pod):
    # Both scopes are required. A missing Pod summary must not quietly use
    # only the container value and understate the accepted peak.
    container_bytes=finite(container['workingSetBytes']);pod_bytes=finite(pod['workingSetBytes'])
    return dict(working_set=max(container_bytes,pod_bytes),container_working_set=container_bytes,pod_working_set=pod_bytes,rss=finite(container['rssBytes']))

def scalar(raw,name):
    rows=[line for line in raw.splitlines() if line.startswith(name+' ') or line.startswith(name+'{')]
    assert rows,('Required metric absent',name)
    return sum(finite(float(line.split()[-1])) for line in rows)

def evaluate(samples,queries,duration=None,*,source_startup):
    assert len(samples)>=2,'Complete sampled window required'
    elapsed=samples[-1]['monotonic']-samples[0]['monotonic']
    assert elapsed>=1800,'At least 1800 seconds between accepted samples required'
    assert all(0<b['monotonic']-a['monotonic']<=30 for a,b in zip(samples,samples[1:])),'Resource sampling gap'
    result=dict(duration_seconds=elapsed,first_sample_utc=samples[0]['utc'],final_sample_utc=samples[-1]['utc'],samples=len(samples),components={})
    for sample in samples:
        for key in ['monotonic','utc','active_series','head_series','compactions','rows_ingested','samples_appended','k3s_cpu_ticks','ticks_per_second']:finite(sample[key])
        source_continuity(sample['sources'],source_startup)
        assert not sample['evictions'],'Monitoring eviction observed'
        for key in ['image_bytes','used','parent_free','plugin_bytes','wal','head_chunks']:finite(sample['storage'][key])
        assert sample['storage']['uuid']==samples[0]['storage']['uuid'],'Telemetry filesystem replaced'
    for name,(cpu_limit,memory_limit) in LIMITS.items():
        rows=[s['components'][name] for s in samples]
        for r in rows:
            for key in ['working_set','rss','memory_current','restarts','api_connections']:finite(r[key])
            for key in ['usage_usec','throttled_usec']:finite(r['cpu'][key])
            finite(r['memory_events']['oom_kill'])
        assert all(b['cpu']['usage_usec']>=a['cpu']['usage_usec'] for a,b in zip(rows,rows[1:])),'CPU counter reset'
        cpu=(rows[-1]['cpu']['usage_usec']-rows[0]['cpu']['usage_usec'])/1e6
        average=cpu/elapsed;peak=max(r['working_set'] for r in rows)
        assert peak<=.8*memory_limit,(name,'working-set threshold',peak,memory_limit)
        assert average<cpu_limit,(name,'CPU threshold',average)
        assert len({r['uid'] for r in rows})==1 and len({r['image'] for r in rows})==1,(name,'component replacement')
        assert all(r['ready'] is True for r in rows),(name,'readiness lost')
        assert all(r['restarts']==rows[0]['restarts'] for r in rows),(name,'restart')
        assert all(r['memory_events']['oom_kill']==rows[0]['memory_events']['oom_kill'] for r in rows),(name,'OOM')
        result['components'][name]=dict(cpu_core_seconds=cpu,average_cpu=average,peak_working_set=peak,peak_rss=max(r['rss'] for r in rows),peak_memory_current=max(r['memory_current'] for r in rows),cpu_limit=cpu_limit,memory_limit=memory_limit,throttled_seconds=(rows[-1]['cpu']['throttled_usec']-rows[0]['cpu']['throttled_usec'])/1e6,restarts_during_window=0,oom_kills_during_window=0,log_bytes_peak=max(sum(finite(f['bytes']) for f in r['logs']) for r in rows),largest_log_file=max((f['bytes'] for r in rows for f in r['logs']),default=0))
    assert 0<max(s['active_series'] for s in samples)<=6000,'active series budget/availability'
    assert 0<max(s['head_series'] for s in samples)<=6000,'head series budget/availability'
    assert all(s['storage']['image_bytes']==4294967296 for s in samples),'fixed filesystem'
    assert max(s['storage']['used'] for s in samples)<.8*4294967296,'filesystem high water'
    assert min(s['storage']['parent_free'] for s in samples)>=8589934592,'parent reserve'
    assert all(s['storage']['plugin_bytes']==237485520 for s in samples),'complete signed plugin footprint'
    first,last=samples[0]['utc']*1000,samples[-1]['utc']*1000
    relevant=[q for q in queries if q['finished_utc']>=first and q['started_utc']<=last]
    assert relevant and all(q['status']==200 and q['valid'] is True for q in relevant),'Actual successful query evidence required'
    result['views']={}
    for view in VIEWS:
        rows=sorted((q for q in relevant if q['view']==view),key=lambda q:q['started_utc'])
        assert rows and rows[0]['started_utc']<=first+60000 and rows[-1]['finished_utc']>=last-60000,('Incomplete query coverage',view)
        assert all(b['started_utc']-a['finished_utc']<=120000 for a,b in zip(rows,rows[1:])),('Browser query sampling gap',view)
        latencies=[finite(q['elapsed_ms']) for q in rows];ordered=sorted(latencies);p95=ordered[math.ceil(.95*len(ordered))-1]
        assert p95<=5000,(view,'browser query p95 milliseconds',p95)
        result['views'][view]=dict(queries=len(rows),p95_ms=p95,max_ms=max(latencies))
    result.update(status='PASS',active_series_peak=max(s['active_series'] for s in samples),head_series_peak=max(s['head_series'] for s in samples),storage_high_water=max(s['storage']['used'] for s in samples),parent_free_min=min(s['storage']['parent_free'] for s in samples),plugin_bytes=samples[-1]['storage']['plugin_bytes'],wal_peak=max(s['storage']['wal'] for s in samples),head_chunks_peak=max(s['storage']['head_chunks'] for s in samples),compactions=samples[-1]['compactions']-samples[0]['compactions'],ingested_rows_per_second=(samples[-1]['rows_ingested']-samples[0]['rows_ingested'])/elapsed,samples_per_second=(samples[-1]['samples_appended']-samples[0]['samples_appended'])/elapsed,browser_queries=len(relevant),api_tail_connections_peak=max(s['components']['alloy']['api_connections'] for s in samples),k3s_aggregate_average_cpu=(samples[-1]['k3s_cpu_ticks']-samples[0]['k3s_cpu_ticks'])/samples[-1]['ticks_per_second']/elapsed,observation_scope='kubelet cgroup working set/RSS; cgroup CPU including guard/child; K3s aggregate CPU is not isolated causal API-overhead; synthetic core workload')
    return result

def browser_ready(output,fixture):
    from native_evidence import read_pass
    value=read_pass(output/'resource-browser-ready.json')
    assert value['fixture']==fixture and value['role']=='Editor' and value['isGrafanaAdmin'] is False
    assert set(value['views'])==set(VIEWS) and all(v=='PASS' for v in value['views'].values())
    assert 0<=time.time()-value['utc']<30,'Stale browser ready marker'
    return value

def measure(cluster,output,duration):
    from native_evidence import identity,validate_prerequisites,digest
    assert duration>=1800
    for name in ['resource-start.json','resource-end.json','resource-result.json','resource-browser.json','abort-validation']:
        assert not (output/name).exists(),('Stale resource marker',name)
    fixture=identity(json.loads((output/'healthy-cluster.json').read_text()))
    manifest=validate_prerequisites(output.parent/'prerequisites.json',fixture)
    from native_evidence import read_pass
    startup=read_pass(output/'source-startup.json');assert startup['nodes']==fixture['nodes']
    ready=browser_ready(output,fixture)
    assert digest(output/'resource-browser-ready.json')==manifest['browser_ready_sha256']
    samples=[];result={}
    try:
        with (output/'resource-samples.jsonl').open('x') as stream:
            while True:
                validate_prerequisites(output.parent/'prerequisites.json',fixture)
                if (output/'abort-validation').exists():raise RuntimeError('Acceptance owner requested stop; incomplete window')
                next_sample=time.monotonic()+10
                value=json.loads(cluster.exec('app','env','M014_NATIVE_STACK=1','python3','-B','/src/tools/observability/native-resource-node.py',timeout=30))
                source_continuity(value['sources'],startup)
                if samples:assert 0<value['monotonic']-samples[-1]['monotonic']<=30,'Resource sampling gap'
                samples.append(value);stream.write(json.dumps(value)+'\n');stream.flush()
                if len(samples)==1:
                    (output/'resource-start.json').write_text(json.dumps(dict(utc=value['utc'],monotonic=value['monotonic'],fixture=fixture)))
                    print('RESOURCE_WINDOW_STARTED',flush=True)
                elapsed=value['monotonic']-samples[0]['monotonic']
                if len(samples)%6==0:print('RESOURCE_SECONDS',round(elapsed),flush=True)
                if elapsed>=duration:break
                time.sleep(max(0,next_sample-time.monotonic()))
        (output/'resource-end.json').write_text(json.dumps(dict(utc=samples[-1]['utc'],monotonic=samples[-1]['monotonic'],fixture=fixture)))
        deadline=time.monotonic()+30
        while not (output/'resource-browser.json').exists():
            if time.monotonic()>=deadline:raise AssertionError('Resource browser result unavailable')
            time.sleep(.25)
        browser=json.loads((output/'resource-browser.json').read_text());assert browser['status']=='PASS' and browser['fixture']==fixture
        result=evaluate(samples,browser['queries'],source_startup=startup)
    except BaseException as error:result=dict(status='BLOCKED',error=type(error).__name__+': '+str(error));raise
    finally:(output/'resource-result.json').write_text(json.dumps(result,indent=2)+'\n')
