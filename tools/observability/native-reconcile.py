#!/usr/bin/env python3
"""Bounded ordinary Deployment diagnostic before monitoring acceptance."""
import argparse
import copy
from datetime import datetime, timezone
import hashlib
import json
import os
from pathlib import Path
import subprocess
import time

from native_cluster import Cluster
from native_readiness import rollout_ready

# An ordinary application handles SIGTERM. `exec sleep` as container PID 1
# ignored it in attempt 2 and consumed the complete default 30-second grace.
# This is a test-only probe, not a production lifecycle or timeout change.
PROBE_COMMAND = 'trap "exit 0" TERM INT; echo "$PHASE" > /tmp/ready; while :; do sleep 1 & wait "$!"; done'


def main():
    parser = argparse.ArgumentParser()
    parser.add_argument('--node-image', required=True)
    parser.add_argument('--test-image', required=True)
    parser.add_argument('--output', type=Path, required=True)
    parser.add_argument('--hold-seconds', type=int, default=0, help='Bounded reuse of a successful cluster; zero cleans immediately')
    args = parser.parse_args()
    if not 0 <= args.hold_seconds <= 7200:
        raise ValueError('Bounded healthy-cluster reuse required')
    if '@sha256:' not in args.test_image or len(args.test_image.rsplit('@sha256:', 1)[1]) != 64:
        raise ValueError('Pinned lightweight test image required')
    args.output.mkdir(parents=True, exist_ok=True)
    args.output.chmod(0o700)
    result = dict(scope='disposable local native control-plane diagnostic; no monitoring acceptance',
                  started=datetime.now(timezone.utc).isoformat(), checks={}, attempts=1)

    def save():
        (args.output / 'result.json').write_text(json.dumps(result, indent=2) + '\n')

    try:
        with Cluster(args.node_image, args.output, judge=True, rotation=('5Mi', 2)) as cluster:
            def capture(name):
                for kind in ['deployment', 'replicasets', 'pods', 'events']:
                    try:
                        value = cluster.kubectl('-n', 'm014-reconcile', 'get', kind, '-o', 'json')
                        (args.output / (name + '-' + kind + '.json')).write_text(value + '\n')
                    except Exception as error:
                        (args.output / (name + '-' + kind + '-error.txt')).write_text(str(error) + '\n')
                for endpoint, path in [('ready', '/readyz?verbose'), ('live', '/livez?verbose'),
                                       ('leases', '/apis/coordination.k8s.io/v1/namespaces/kube-system/leases')]:
                    try:
                        (args.output / (name + '-' + endpoint + '.txt')).write_text(cluster.kubectl('get', '--raw=' + path) + '\n')
                    except Exception as error:
                        (args.output / (name + '-' + endpoint + '-error.txt')).write_text(str(error) + '\n')

            identities = {role: cluster.capture_runtime(role) for role in ['app', 'judge']}
            for namespace in ['cgroup', 'pid', 'mnt', 'net', 'ipc', 'uts']:
                values = [identities[role]['namespaces'][namespace] for role in identities]
                if len(set(values)) != 2 or os.readlink('/proc/self/ns/' + namespace) in values:
                    raise RuntimeError('Node namespace isolation failed: ' + namespace)
            if (identities['app']['cgroup_root_inode'] == identities['judge']['cgroup_root_inode']
                    or any(value['docker']['cgroupns'] != 'private'
                           or value['host_cgroup_root_inode'] != value['cgroup_root_inode']
                           or Path(value['host_cgroup_root']).name != 'docker-' + value['docker']['id'] + '.scope'
                           or not {'cpu', 'memory', 'pids'} <= set(value['cgroup_files']['cgroup.subtree_control'].split())
                           for value in identities.values())
                    or identities['app']['host_cgroup_root'] == identities['judge']['host_cgroup_root']):
                raise RuntimeError('Nodes do not have distinct private workload cgroup roots')
            result['checks']['distinct_private_node_namespaces_and_cgroup_roots'] = 'PASS'
            result['checks']['api_and_both_nodes_ready'] = 'PASS'
            save()
            print('PHASE_A_PRIVATE_ISOLATION_PASS', flush=True)
            cluster.exec('app', '/bin/ctr', '-n', 'k8s.io', 'images', 'pull', '--platform', 'linux/amd64', args.test_image, timeout=120)
            cluster.kubectl('create', 'namespace', 'm014-reconcile')
            deployment = dict(apiVersion='apps/v1', kind='Deployment',
                              metadata=dict(name='ordinary', namespace='m014-reconcile'),
                              spec=dict(replicas=1, strategy=dict(type='Recreate'),
                                        selector=dict(matchLabels=dict(app='ordinary')),
                                        template=dict(metadata=dict(labels=dict(app='ordinary')),
                                                      spec=dict(serviceAccountName='default', automountServiceAccountToken=False,
                                                                terminationGracePeriodSeconds=5,
                                                                nodeSelector={'astracode.io/node-role': 'app'},
                                                                containers=[dict(name='probe', image=args.test_image,
                                                                                 command=['sh', '-ec', PROBE_COMMAND],
                                                                                 env=[dict(name='PHASE', value='first')],
                                                                                 readinessProbe=dict(exec={'command': ['test', '-s', '/tmp/ready']}, periodSeconds=1),
                                                                                 resources=dict(requests=dict(cpu='10m', memory='8Mi'), limits=dict(cpu='100m', memory='32Mi')))]))))
            expected = json.loads(cluster.kubectl('create', '-f', '-', '-o', 'json', content=json.dumps(deployment)))
            initial_started = time.monotonic()

            def snapshot():
                return (json.loads(cluster.kubectl('-n', 'm014-reconcile', 'get', 'deployment/ordinary', '-o', 'json')),
                        json.loads(cluster.kubectl('-n', 'm014-reconcile', 'get', 'replicasets', '-o', 'json'))['items'],
                        json.loads(cluster.kubectl('-n', 'm014-reconcile', 'get', 'pods', '-o', 'json'))['items'])

            try:
                cluster.wait(lambda: rollout_ready(*snapshot(), expected), 'ordinary initial Deployment revision', timeout=90)
                initial = snapshot()
                capture('initial')
                result['checks']['ordinary_initial_rollout'] = 'PASS'
                result['initial'] = dict(generation=expected['metadata']['generation'],
                                         pod_uid=initial[2][0]['metadata']['uid'],
                                         seconds=time.monotonic() - initial_started)
                print('PHASE_B_INITIAL_ROLLOUT_PASS', flush=True)
                changed = copy.deepcopy(deployment)
                changed['spec']['template']['spec']['containers'][0]['env'][0]['value'] = 'second'
                expected = json.loads(cluster.kubectl('apply', '-f', '-', '-o', 'json', content=json.dumps(changed)))
                updated_started = time.monotonic()
                capture('update-submitted')
                cluster.wait(lambda: rollout_ready(*snapshot(), expected), 'ordinary updated Deployment revision', timeout=90)
                updated = snapshot()
                capture('updated')
                if updated[2][0]['metadata']['uid'] == initial[2][0]['metadata']['uid']:
                    raise RuntimeError('Old Pod survived the purported rollout')
                actual = cluster.kubectl('-n', 'm014-reconcile', 'exec', updated[2][0]['metadata']['name'], '--', 'cat', '/tmp/ready')
                if actual != 'second':
                    raise RuntimeError('New Pod did not load the intended configuration')
                result['updated'] = dict(generation=expected['metadata']['generation'],
                                         observed_generation=updated[0]['status']['observedGeneration'],
                                         pod_uid=updated[2][0]['metadata']['uid'],
                                         template_sha256=hashlib.sha256(json.dumps(expected['spec']['template'],sort_keys=True).encode()).hexdigest(),
                                         loaded_value=actual, seconds=time.monotonic()-updated_started)
                result['checks']['ordinary_updated_rollout_and_actual_loaded_configuration'] = 'PASS'
                print('PHASE_B_UPDATED_ROLLOUT_AND_LOADED_CONFIG_PASS', flush=True)
                cluster.kubectl('-n', 'm014-reconcile', 'delete', 'deployment/ordinary', '--wait=true', '--timeout=30s')
                cluster.wait(lambda: not snapshot_remaining(cluster), 'ordinary owned Pod deletion', timeout=30)
                result['checks']['bounded_clean_deletion'] = 'PASS'
                result['status'] = 'PASS'
                cluster.kubectl('delete', 'namespace/m014-reconcile', '--wait=true', '--timeout=30s')
                result['checks']['diagnostic_namespace_removed'] = 'PASS'
                print('PHASE_B_UPDATED_ROLLOUT_AND_DELETE_PASS', flush=True)
                save()
                if args.hold_seconds:
                    # Private metadata for the implementation owner to reuse
                    # these exact nodes; no credentials or additional node run.
                    info = {role:json.loads(cluster.docker('inspect',name))[0] for role,name in cluster.nodes.items()}
                    healthy = dict(nodes=cluster.nodes, work=str(cluster.work), prefix=cluster.prefix,
                                   image=cluster.image, ids={role:value['Id'] for role,value in info.items()},
                                   host_pids={role:value['State']['Pid'] for role,value in info.items()})
                    handoff=args.output/'healthy-cluster.json'
                    handoff.write_text(json.dumps(healthy,indent=2)+'\n');handoff.chmod(0o600)
                    deadline = time.monotonic() + args.hold_seconds
                    print('HEALTHY_CLUSTER_AVAILABLE_FOR_SAME_SESSION_REUSE', flush=True)
                    while not (args.output/'continuation.done').exists() and time.monotonic() < deadline:
                        time.sleep(.5)

            except BaseException:
                capture('failure')
                raise
    except BaseException as error:
        result['status'] = 'BLOCKED'
        result['error'] = type(error).__name__ + ': ' + str(error)
        raise
    finally:
        result['finished'] = datetime.now(timezone.utc).isoformat()
        save()


def snapshot_remaining(cluster):
    return json.loads(cluster.kubectl('-n', 'm014-reconcile', 'get', 'pods', '-o', 'json'))['items']


if __name__ == '__main__':
    main()
