"""Authorization closure is observed before destructive backend retirement.

This fixture sequencing tests the production Journal transition with the real
lease/ingress still available. A 404/502 never substitutes for forward-auth 403.
"""
import json, re, time, uuid
from pathlib import Path
from native_deadline import request_with_deadline


def clock_identity(proc=Path('/proc')):
    """Bind the active namespace to its immutable, kernel-reported offset.

    timens_offsets describes time_for_children, so reading it alone cannot
    prove the calling process's clock. Require both namespace links to agree
    before and after the read. No missing-procfs or assumed-zero fallback.
    """
    def namespaces():
        return tuple((proc/'self/ns'/name).readlink().as_posix()
                     for name in ('time', 'time_for_children'))
    before = namespaces()
    assert before[0] == before[1], 'Active and child time namespaces differ'
    offsets = {}
    for line in (proc/'self/timens_offsets').read_text().splitlines():
        fields = line.split()
        assert (len(fields) == 3 and fields[0] in ('monotonic', 'boottime')
                and fields[0] not in offsets
                and re.fullmatch(r'[+-]?\d+', fields[1])
                and re.fullmatch(r'\d+', fields[2])), 'Malformed kernel time offset'
        seconds, nanoseconds = map(int, fields[1:])
        assert 0 <= nanoseconds < 1_000_000_000, 'Invalid kernel time nanoseconds'
        offsets[fields[0]] = dict(seconds=seconds, nanoseconds=nanoseconds)
    assert set(offsets) == {'monotonic', 'boottime'}, 'Missing kernel time offset'
    assert namespaces() == before, 'Time namespace changed while reading offset'
    value = dict(boot_id=(proc/'sys/kernel/random/boot_id').read_text().strip(),
                 time_namespace=before[0], time_namespace_for_children=before[1],
                 source='CLOCK_MONOTONIC', offset_source='/proc/self/timens_offsets',
                 monotonic_offset=offsets['monotonic'])
    comparable_clocks(value, value)
    return value


def comparable_clocks(left, right):
    """Compare raw monotonic timestamps only with equal proven kernel offsets."""
    for value in (left, right):
        assert value['source'] == 'CLOCK_MONOTONIC', 'Unproven monotonic source'
        assert str(uuid.UUID(value['boot_id'])) == value['boot_id'], 'Invalid clock boot identity'
        assert re.fullmatch(r'time:\[\d+\]', value['time_namespace']), 'Invalid time namespace'
        assert value['time_namespace'] == value['time_namespace_for_children'], 'Unbound time offset'
        assert value['offset_source'] == '/proc/self/timens_offsets', 'Unproven kernel time offset'
        offset = value['monotonic_offset']
        assert (type(offset['seconds']) is int and type(offset['nanoseconds']) is int
                and 0 <= offset['nanoseconds'] < 1_000_000_000), 'Invalid monotonic offset'
    assert (left['boot_id'] == right['boot_id']
            and left['monotonic_offset'] == right['monotonic_offset']), 'Unproven monotonic clock domain'


def classify(status, *, lifecycle=None, routing=None):
    if status == '403': return 'authorization-denial-candidate'
    if status == '200': return 'protected-success'
    if status == '502': return 'backend-unavailable'
    # Diagnostic classification only; never satisfies authorization acceptance.
    if (status == '404' and lifecycle and routing
            and lifecycle.get('monitoring') == 'retired'
            and lifecycle.get('operator_present') is False
            and routing.get('router_present') is False
            and routing.get('source') == 'traefik-dynamic-readback'
            and lifecycle.get('operation') and lifecycle.get('operation') == routing.get('operation')):
        return 'verified-route-retirement'
    return 'unverified-response'


def verify_closure(probe, retire, available, audit, *, clock=time.monotonic,
                   sleep=time.sleep, clock_id=None):
    """No wall-clock deadlines or accepted transport errors. Record original times.

    The security deadline starts BEFORE the authoritative call, conservatively
    including RPC latency. Keep observing until the three-second window ends.
    """
    actual_clock = clock_id is None
    clock_id = clock_identity() if actual_clock else clock_id
    positive = probe(deadline=clock()+3)
    assert positive['exit'] == 0 and positive['status'] == '200', 'HTTP 200 positive control required'
    assert available(), 'Protected route and backend must be available'
    started = clock(); transition = retire(); acknowledged = clock()
    comparable_clocks(transition['clock'], clock_id)
    assert started <= transition['started_monotonic'] <= transition['committed_monotonic'] <= acknowledged
    assert transition['before']['monitoring'] == 'ready'
    assert transition['before']['operator_present'] is True, 'Current authoritative operator grant required'
    after = transition['after']
    assert after['monitoring'] == 'retired' and after['operator_present'] is False
    assert after['operation'] == transition['before']['operation'] and after['operation']
    security = started+2; observation = started+3; first_denial = None; rows=[]
    assert acknowledged < security, 'Authoritative transition exhausted security budget'
    while clock() < observation:
        # Do not launch a transport with a vanishing final budget. This is
        # scheduling headroom, never a larger observation/security deadline.
        if observation-clock()<.1:
            sleep(observation-clock());break
        value = probe(deadline=observation); finished=clock()
        rows.append(dict(finished_monotonic=finished, **value))
        assert finished <= observation, 'Late transport result'
        assert value['exit'] == 0, 'Transport failure is not authorization denial'
        status=value['status']
        assert status in ('200','403'), 'Route/backend unavailable before authorization proof: '+status
        if status == '200':
            assert finished <= security and first_denial is None, 'Protected success beyond closure deadline'
        else:
            if first_denial is None:
                first_denial=finished
                assert first_denial <= security, 'Revocation exceeded two seconds'
        if clock() < observation: sleep(min(.025, observation-clock()))
    assert first_denial is not None and available(), 'Denial through available protected route required'
    decisions = audit()
    for decision in decisions:
        comparable_clocks(decision['clock'], clock_id)
    if actual_clock:
        assert clock_identity() == clock_id, 'Observer time namespace changed'
    assert any(r.get('accepted') is False and first_denial-.25 <= r['monotonic'] <= observation
               for r in decisions), 'Correlated forward-auth denial evidence required'
    assert not any(r.get('accepted') is True and r['monotonic'] > security for r in decisions), 'Late authorization success'
    return dict(status='PASS', started_monotonic=started, acknowledged_monotonic=acknowledged,
                security_deadline=security, observation_deadline=observation, clock=clock_id,
                transition=transition, first_denial_monotonic=first_denial, requests=rows,
                authorization_decisions=decisions, scope='authorization-first fixture sequencing; physical retirement follows')


def login_probe(public, run, timeline, uri):
    meta=json.loads(Path(public).read_text());directory=Path(meta['cert_directory'])
    command=['curl','--noproxy','*','-sS','--cacert',str(directory/'operator-ca.crt'),
             '--cert',str(directory/'certificate.crt'),'--key',str(directory/'certificate.key'),
             '--resolve',meta['host']+':443:'+meta['node_ip'],'--output','/dev/null',
             '--write-out','%{http_code}','https://'+meta['host']+uri]
    return lambda deadline:request_with_deadline(command,timeline,run,deadline=deadline)


def authorize_retirement(fixture, public, audit_path, output, run):
    timeline=[];uri='/login?m014_retirement='+uuid.uuid4().hex
    probe=login_probe(public,run,timeline,uri)
    def available():
        return fixture.ready(['alloy','victorialogs','prometheus','grafana']) and bool(
            fixture.kube('get','ingressroute/observability-operator')['spec']['routes'])
    def audit():
        return [r for line in Path(audit_path).read_text().splitlines() if line
                for r in [json.loads(line)] if r.get('kind')=='lease-decision' and r.get('uri')==uri]
    fixture.control('grant',seconds=60)
    try:
        proof=verify_closure(probe,lambda:fixture.control('retire'),available,audit)
        Path(output).write_text(json.dumps(proof,indent=2)+'\n')
        return proof
    finally:
        Path(str(output)+'.requests.json').write_text(json.dumps(timeline,indent=2)+'\n')


def observe_shutdown(fixture, public, child, output, run):
    """Supplement actual quiescence/unmount proof, never replace auth proof.

    Backend/routing failures are diagnostic observations only. They cannot
    create a PASS authorization receipt. Any protected success fails the run.
    """
    timeline=[];probe=login_probe(public,run,timeline,'/login?m014_shutdown='+uuid.uuid4().hex)
    deadline=time.monotonic()+90
    try:
        while True:
            assert time.monotonic()<deadline,'Physical retirement deadline'
            value=probe(deadline=min(deadline,time.monotonic()+3))
            assert value['exit']==0 and len(value['status'])==3 and value['status'].isdigit(),'Physical closure observation unavailable'
            assert value['status']!='200','Telemetry disclosed during physical retirement'
            if child.poll() is not None:break
            time.sleep(.025)
        assert child.wait(timeout=5)==0,'Physical retirement failed'
        state=fixture.control('status');assert state['monitoring']=='retired'
        routing=fixture.kube('get','endpointslices','-l','kubernetes.io/service-name=grafana')
        assert not any(e.get('conditions',{}).get('ready') is not False for row in routing['items'] for e in (row.get('endpoints') or [])),'Grafana endpoint remains ready'
        return dict(status='PASS',scope='no protected success plus authoritative retirement and no ready Grafana endpoints; HTTP 404/502 are not authorization or verified route-removal proof',lifecycle=state,routing=routing,requests=timeline)
    finally:
        Path(output).write_text(json.dumps(dict(requests=timeline),indent=2)+'\n')
