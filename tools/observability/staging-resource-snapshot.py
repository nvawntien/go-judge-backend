#!/usr/bin/env python3
"""One bounded, read-only S2 App sample for the already approved acceptance plan.

Run only through the authorized management path during the future S2 window.
No provisioning, process control, identity changes, writes or native fixtures.
"""
import argparse
import json
import math
import os
from pathlib import Path
import subprocess
import sys
import time
import urllib.parse
import urllib.request

NAMES = ('alloy', 'victorialogs', 'prometheus', 'grafana')
QUERIES = {
    'series': 'count({__name__=~".+"})',
    'http': 'sum(astra_http_requests_total)',
    'rpc': 'sum(astra_grpc_requests_total)',
    'samples': 'sum(prometheus_tsdb_head_samples_appended_total)',
}


def positive_observation(rows):
    """The fixed aggregate queries must return an actual finite positive value."""
    if len(rows) != 1:
        raise ValueError('one aggregate metric observation required')
    timestamp, value = map(float, rows[0]['value'])
    if not math.isfinite(timestamp) or not math.isfinite(value) or timestamp <= 0 or value <= 0:
        raise ValueError('finite positive metric observation required')
    return rows


def snapshot(receipt):
    if os.geteuid() != 0 or Path('/etc/astracode/node-role').read_text().strip() != 'app':
        raise ValueError('authorized App root management observation required')
    sys.path.insert(0, '/usr/local/libexec/astra/app')
    import telemetry_storage as storage
    from policy import verify_record
    payload = verify_record(receipt, '55d867396df0a3d3a1d5d6f961d7ed1f860d9214')
    if receipt['bundle'] != 'sha256:21ed38e2b8d33414d1edabed2b19f3bc169e4f69ead6fdcae486d436da1bdb6e':
        raise ValueError('exact accepted canonical release required')
    deadline = time.monotonic() + 25

    def run(*args):
        remaining = deadline - time.monotonic()
        if remaining <= 0:
            raise TimeoutError('sample deadline')
        return subprocess.check_output(args, text=True, stderr=subprocess.PIPE, timeout=min(6, remaining))

    def kube(*args):
        return json.loads(run('/usr/local/bin/k3s', 'kubectl', '--request-timeout=5s', *args))

    def http(base, path):
        remaining = deadline - time.monotonic()
        if remaining <= 0:
            raise TimeoutError('sample deadline')
        # Direct private services only; never inherit a remote HTTP proxy.
        opener = urllib.request.build_opener(urllib.request.ProxyHandler({}))
        with opener.open(base + path, timeout=min(5, remaining)) as response:
            raw = response.read(4 * 1024 * 1024 + 1)
            if response.status != 200 or len(raw) > 4 * 1024 * 1024:
                raise ValueError('bounded private metrics query failed')
            return raw.decode()

    pods = kube('-n', 'astracode-app', 'get', 'pods', '-o', 'json')['items']
    selected = {}
    for name in NAMES:
        matches = [p for p in pods if p['metadata']['labels'].get('app.kubernetes.io/name') == name
                   and not p['metadata'].get('deletionTimestamp')]
        if len(matches) != 1:
            raise ValueError('ambiguous monitoring Pod: ' + name)
        selected[name] = matches[0]
    nodes = {pod['spec']['nodeName'] for pod in selected.values()}
    if len(nodes) != 1:
        raise ValueError('monitoring must remain on App')
    node = nodes.pop()
    summary = kube('get', '--raw=/api/v1/nodes/' + node + '/proxy/stats/summary')
    statistics = {p['podRef']['uid']: p for p in summary['pods']}
    rows = json.loads(run('/usr/local/bin/k3s', 'crictl', 'ps', '-o', 'json'))['containers']
    components = {}
    for name, pod in selected.items():
        uid = pod['metadata']['uid']
        row = next(r for r in rows if r['metadata']['name'] == name and r['labels'].get('io.kubernetes.pod.uid') == uid)
        detail = json.loads(run('/usr/local/bin/k3s', 'crictl', 'inspect', '-o', 'json', row['id']))
        pid = detail['info']['pid']
        if type(pid) is not int or pid <= 0:
            raise ValueError('current container PID required')
        group = Path('/sys/fs/cgroup' + Path(f'/proc/{pid}/cgroup').read_text().split('0::')[1].strip())
        status = next(c for c in pod['status']['containerStatuses'] if c['name'] == name)
        stats = statistics[uid]
        memory = next(c['memory'] for c in stats['containers'] if c['name'] == name)
        def counters(file):
            return {line.split()[0]: int(line.split()[1]) for line in (group / file).read_text().splitlines()}
        image = row['image']['userSpecifiedImage']
        if image != payload['images'][name]:
            raise ValueError('monitoring image differs from canonical receipt')
        components[name] = dict(uid=uid, container=row['id'], image=image,
            ready=status['ready'] and any(c['type'] == 'Ready' and c['status'] == 'True' for c in pod['status']['conditions']),
            restarts=status['restartCount'], last_state=status.get('lastState', {}), cpu=counters('cpu.stat'),
            working_set=max(memory['workingSetBytes'], stats['memory']['workingSetBytes']), rss=memory['rssBytes'],
            memory_current=int((group / 'memory.current').read_text()), memory_events=counters('memory.events'))
    services = kube('-n', 'astracode-app', 'get', 'services', '-o', 'json')['items']
    addresses = {s['metadata']['name']: s['spec']['clusterIP'] for s in services}
    prometheus = 'http://' + addresses['prometheus'] + ':9090'
    def query(expression):
        value = json.loads(http(prometheus, '/api/v1/query?' + urllib.parse.urlencode({'query': expression})))
        if value.get('status') != 'success' or not value['data']['result']:
            raise ValueError('required real Prometheus observation absent: ' + expression)
        return positive_observation(value['data']['result'])
    queries = {name: query(expression) for name, expression in QUERIES.items()}
    ingestion = http('http://' + addresses['victorialogs'] + ':9428', '/metrics')
    rows_ingested = sum(float(line.split()[-1]) for line in ingestion.splitlines()
                        if line.startswith('vl_rows_ingested_total{') or line.startswith('vl_rows_ingested_total '))
    if not math.isfinite(rows_ingested) or rows_ingested <= 0:
        raise ValueError('actual central log ingestion required')
    identity = storage.verify_mount()
    filesystem = os.statvfs(storage.MOUNT)
    result = dict(utc=time.time(), monotonic=time.monotonic(), components=components,
                  queries=queries, rows_ingested=rows_ingested,
                  storage=dict(uuid=identity['uuid'], image_bytes=storage.IMAGE.stat().st_size,
                               used=storage.SIZE - filesystem.f_bfree * filesystem.f_frsize,
                               parent_free=storage.free_bytes()))
    if time.monotonic() > deadline:
        raise TimeoutError('sample deadline')
    return result


if __name__ == '__main__':
    parser = argparse.ArgumentParser(description=__doc__)
    parser.add_argument('--receipt', required=True, type=Path)
    args = parser.parse_args()
    print(json.dumps(snapshot(json.loads(args.receipt.read_text())), separators=(',', ':')))
