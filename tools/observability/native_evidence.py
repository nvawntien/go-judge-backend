"""Fixture-bound evidence receipts. Exit zero alone is not acceptance."""
import hashlib,json,time
from pathlib import Path
PHASES=('source-startup','alloy-update','retirement-policy','security','mapping-submission-service','mapping-judge-worker','production-restored','operator','operator-denials','host-firewall','admitted','shared-listener','browser','collector','native-lifecycle-rollback','resource-state')

def digest(path):return hashlib.sha256(Path(path).read_bytes()).hexdigest()
def identity(meta):return {key:meta[key] for key in ('image','prefix','nodes','ids','host_pids','work')}
def read_pass(path):
    value=json.loads(Path(path).read_text())
    assert value.get('status')=='PASS',('Missing actual PASS result',str(path))
    if 'checks' in value:assert value['checks'] and all(v=='PASS' for v in value['checks'].values()),('Incomplete phase checks',str(path))
    return value

def receipt(root,fixture,phase,command,paths,started,execution=None):
    for path in paths:read_pass(path)
    row=dict(status='PASS',fixture=fixture,phase=phase,command=list(map(str,command)),started=started,finished=time.monotonic(),artifacts=[dict(path=str(Path(p).relative_to(root)),sha256=digest(p)) for p in paths])
    if execution is not None:
        from native_supervisor import atomic
        row['execution']=execution
        atomic(Path(root)/'receipts'/(phase+'.json'),row)
    return row

def validate_prerequisites(path,fixture):
    root=Path(path).parent;value=json.loads(Path(path).read_text())
    assert value.get('status')=='PASS' and value.get('fixture')==fixture,'Current fixture prerequisite identity required'
    assert set(value['phases'])==set(PHASES),'All actual phase receipts required'
    from native_supervisor import verify_supervision,verify_execution
    supervision=verify_supervision(root,value)
    for phase,row in value['phases'].items():
        assert json.loads((root/'receipts'/(phase+'.json')).read_text())==row,'Original durable phase receipt required'
        verify_execution(root,row['execution'],supervision)
        for execution in row.get('supporting_executions',[]):verify_execution(root,execution,supervision)
        assert row['status']=='PASS' and row['fixture']==fixture and row['phase']==phase
        assert row['command'] and row['finished']>=row['started'] and row['artifacts']
        for artifact in row['artifacts']:
            p=root/artifact['path'];assert p.resolve().is_relative_to(root.resolve())
            assert digest(p)==artifact['sha256'],'Changed prerequisite evidence'
            read_pass(p)
    return value
