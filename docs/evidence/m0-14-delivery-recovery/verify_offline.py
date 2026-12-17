#!/usr/bin/env python3
"""Read-only reproduction of the source comparison; never builds or publishes.

Run from the repository root with the accepted kustomize v5.7.1 on PATH.
Receipt arguments are real downloaded canonical envelopes, never synthesized.
"""
import argparse
import base64
import hashlib
import json
from pathlib import Path
import subprocess
import sys
import tempfile

ROOT = Path(__file__).resolve().parents[3]
sys.path[:0] = [str(ROOT / 'scripts/release'), str(ROOT / 'infra/azure/lifecycle')]
import build
import policy
from configuration import FILES, content_digest
import yaml

BRIDGE = '0855e6bb8cf66af1484294952048c0170c427dc7'
V2 = '55d867396df0a3d3a1d5d6f961d7ed1f860d9214'
OLD = 'a72fb5ba40162e6bdba34276846125b90d73c131'


def git(source, path):
    return subprocess.check_output(['git', '-C', str(ROOT), 'show', source + ':' + path])


def verify(old_path, v2_path):
    old_record = json.loads(old_path.read_bytes())
    record = json.loads(v2_path.read_bytes())
    old = policy.verify_record(old_record, OLD)
    v2 = policy.verify_record(record, V2)
    assert old['versions'] == dict(auth=1, problem=1, submission=1)
    assert v2['versions'] == dict(auth=1, problem=2, submission=1)
    assert record['bundle'] == 'sha256:21ed38e2b8d33414d1edabed2b19f3bc169e4f69ead6fdcae486d436da1bdb6e'
    paths = ['infra/postgres/managed/' + name for name in
             ('Dockerfile', 'astra-migrate', 'catalog.sql', 'package-prefixes.sh')]
    migration_inputs = {}
    for path in paths:
        raw = git(BRIDGE, path)
        assert raw == git(V2, path), path
        migration_inputs[path] = hashlib.sha256(raw).hexdigest()
    package = v2['migration_package']
    assert {owner: int(base64.b64decode(package[owner + '.version']))
            for owner in policy.OWNERS} == v2['versions']
    sql = {}
    environments = {}
    with tempfile.TemporaryDirectory(prefix='m014-bridge-source-') as directory:
        root = build.source_tree(ROOT, BRIDGE, Path(directory))
        assert not build.expanded_source(root)
        for owner in sorted(policy.OWNERS):
            migrations = sorted((root / 'services' / owner / 'migrations').glob('*.sql'))
            assert len(migrations) == v2['versions'][owner]
            for path in migrations:
                name = owner + '/' + path.name
                raw = path.read_bytes()
                assert raw == base64.b64decode(package[name]), name
                sql[name] = hashlib.sha256(raw).hexdigest()
        assert sql == v2['migration_files']
        for overlay, slot in (('testing', 's3'), ('staging', 's2')):
            render = build.render_bound(root, overlay, slot, BRIDGE)
            objects = list(yaml.safe_load_all(render))
            configs = {o['metadata']['name']: o for o in objects if o['kind'] == 'ConfigMap'}
            workloads, pins = {}, {}
            for obj in objects:
                if obj['kind'] not in ('Deployment', 'Job'):
                    continue
                spec = obj['spec']['template']['spec']
                for container in spec['containers']:
                    name = container['name']
                    if name not in build.DOCKERFILES:
                        pins[name] = build.qualified(container['image'])
                        assert pins[name] == v2['images'][name], name
                    if name not in policy.APPLICATIONS | {'envoy', 'migrate'}:
                        continue
                    workloads[name] = content_digest({})
                    if name in FILES:
                        selected = next(v['configMap']['name'] for v in spec['volumes'] if v['name'] == 'config')
                        data = configs[selected]['data']
                        assert set(data) == set(FILES[name][1]), name
                        workloads[name] = content_digest({k: hashlib.sha256(v.encode()).hexdigest() for k, v in data.items()})
            assert set(workloads) == policy.APPLICATIONS | {'envoy', 'migrate'}
            environments[slot] = dict(render_sha256=hashlib.sha256(render.encode()).hexdigest(),
                                      configuration_digest=content_digest(workloads),
                                      workloads=workloads, dependency_images=pins)
    executor = policy.reusable_executor(old_record, OLD, git(OLD, 'build/sandbox/Dockerfile'),
                                        git(BRIDGE, 'build/sandbox/Dockerfile'),
                                        'nvawntien/astracode', 'canonical')
    assert executor == v2['images']['go-judge']
    return dict(status='PASS', scope='offline source compatibility only; bridge is not a published receipt',
                bridge_source=BRIDGE, candidate_source=V2, previous_source=OLD,
                versions=v2['versions'], migration_files=sql, identical_migration_build_inputs=migration_inputs,
                catalog_fingerprints={name: hashlib.sha256(base64.b64decode(raw)).hexdigest()
                                      for name, raw in package.items() if name.endswith('.catalog')},
                catalog_status='candidate fingerprints retained; bridge image extraction comparison required after publication',
                executor=executor, environments=environments,
                bridge_bundle=None, bridge_receipt=None, bridge_images=None)


if __name__ == '__main__':
    parser = argparse.ArgumentParser(description=__doc__)
    parser.add_argument('--old-receipt', required=True, type=Path)
    parser.add_argument('--candidate-receipt', required=True, type=Path)
    args = parser.parse_args()
    print(json.dumps(verify(args.old_receipt, args.candidate_receipt), indent=2, sort_keys=True))
