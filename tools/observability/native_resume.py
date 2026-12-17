"""Historical artifact inspection only; reconstructed receipts cannot open a resource gate."""
import hashlib,json,time
from pathlib import Path
from native_evidence import receipt,read_pass

def process_identity(pid):
    root=Path('/proc')/str(pid)
    stat=root.joinpath('stat').read_text().rsplit(')',1)[1].split()
    return dict(pid=pid,start_ticks=stat[19],command_sha256=hashlib.sha256(root.joinpath('cmdline').read_bytes()).hexdigest(),state=stat[0])

def same_process(expected):
    try:actual=process_identity(expected['pid'])
    except FileNotFoundError:return False
    return actual['state']!='Z' and all(actual[k]==expected[k] for k in ['pid','start_ticks','command_sha256'])

def recover_receipts(root,fixture,python):
    # These are explicit result paths from the interrupted run, including the
    # preserved failed attempt and its authorized corrected successor.
    paths={
      'source-startup':('stack/source-startup.json','native_sources.verify_sources'),
      'alloy-update':('alloy-update/result.json','native-alloy-update.py'),
      'retirement-policy':('retirement-policy/result.json','native-retirement-policy.py'),
      'security':('security/result.json','native-security.py'),
      'mapping-submission-service':('submission-service-mapping.json','native-query-fixture.py'),
      'mapping-judge-worker':('judge-worker-mapping.json','native-query-fixture.py'),
      'production-restored':('production-restored.json','production-mounted-config-reader'),
      'operator':('operator/result.json','native-operator-setup.py'),
      'operator-denials':('operator-denials/denials-result.json','native-operator-denials.py'),
      'host-firewall':('host-firewall/result.json','native-host-firewall.py'),
      'admitted':('admitted-attempt-2/result.json','native-admitted.py'),
      'shared-listener':('shared-listener/result.json','native-shared-listener.py'),
      'browser':('browser/browser-result.json','native-operator-browser.mjs'),
      'collector':('collector/result.json','native-collector.py')}
    result={}
    assert json.loads((root/'stack/healthy-cluster.json').read_text())==fixture
    assert read_pass(root/'stack/source-startup.json')['nodes']==fixture['nodes']
    assert json.loads((root/'admitted-failure.json').read_text())['status']=='BLOCKED'
    assert json.loads((root/'admitted-repair.json').read_text())['fixture']==fixture
    for name,(relative,script) in paths.items():
        path=root/relative;read_pass(path)
        command=[script]  # Producer identifier; historical argv was not persisted.
        row=receipt(root,fixture,name,command,[path],time.monotonic())
        row['timing_scope']='receipt revalidation only; original execution observations remain in retained files'
        row['process_exit_code']=None
        row['command_provenance']='producer identifier only; no historical argv reconstruction'
        result[name]=row
    collector=read_pass(root/'collector/result.json')
    lines=(root/'collector-console.txt').read_text().splitlines();assert lines and json.loads(lines[-1])==collector,'Completed collector console/result agreement required'
    return result
