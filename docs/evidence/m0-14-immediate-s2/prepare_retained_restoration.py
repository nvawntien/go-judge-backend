#!/usr/bin/env python3
"""Produce an offline, closed A-reference restoration plan; never contacts S2."""
import argparse
import copy
import hashlib
import json
from pathlib import Path
import sys
import tempfile

ROOT = Path(__file__).resolve().parents[3]
sys.path[:0] = [str(ROOT / 'scripts/release'), str(ROOT / 'infra/azure/lifecycle')]
import build
import policy
import yaml
from configuration import ALL_FILES
from kube_rollout import APP, configure_environment, configured_volumes

A = 'a72fb5ba40162e6bdba34276846125b90d73c131'
RECEIPT_SHA256 = '26df7e805e364cd22ff867f54c9873163f280a78833aa5d5ad717ef8e8ce7859'
BUNDLE = 'sha256:7c6b2602128242e68ab15f5e86e3017d5b1cf199090dcc5a5654e876cc612179'
CONTROLLED = set(APP) | {'migrate', 'judge-worker'}


def prepare(receipt):
    raw = receipt.read_bytes()
    if hashlib.sha256(raw).hexdigest() != RECEIPT_SHA256:
        raise ValueError('Exact canonical A receipt required')
    record = json.loads(raw)
    payload = policy.verify_record(record, A)
    assert record['bundle'] == BUNDLE
    with tempfile.TemporaryDirectory(prefix='m014-retained-template-source-') as tmp:
        source = build.source_tree(ROOT, A, Path(tmp))
        rendered = build.render_bound(source, 'staging', 's2', A)
        digest = 'sha256:' + hashlib.sha256(rendered.encode()).hexdigest()
        assert digest == payload['environments']['s2']['render']
        targets = []
        for obj in yaml.safe_load_all(rendered):
            if obj['kind'] != 'PodTemplate':
                continue
            name = obj['metadata']['name'].removeprefix('approved-')
            if name not in CONTROLLED:
                continue
            value = copy.deepcopy(obj)
            spec = value['template']['spec']
            for container in spec['containers']:
                container['image'] = payload['images'][container['name']]
            configs = payload['environments']['s2']['configmaps']
            configure_environment(name, spec['containers'], configs)
            if name in ALL_FILES:
                spec['volumes'] = configured_volumes(name, spec, configs)
            value['metadata'].setdefault('annotations', {})['astracode.io/activation'] = 'closed'
            targets.append(value)
        assert {o['metadata']['name'].removeprefix('approved-') for o in targets} == CONTROLLED
        return dict(source=A, bundle=BUNDLE, canonical_receipt_sha256=RECEIPT_SHA256,
                    canonical_render_digest=digest, targets=targets, execution_authorized=False,
                    required_execution_checks=[
                        'fresh scoped activation identity; no admin credential substitution',
                        'existing reference must match the recorded failed C preparation or exact A binding',
                        'resourceVersion-conditional patch; activation stays closed',
                        'compare retained core Deployment container/spec bindings to exact A',
                        'verify unchanged backing-store references without patching them or broadening RBAC',
                        'server dry-run of all required retirement patches before opening a new delivery window',
                        'preserve failed operation; new-boot recovery remains mandatory'])


if __name__ == '__main__':
    parser = argparse.ArgumentParser(description=__doc__)
    parser.add_argument('receipt', type=Path)
    parser.add_argument('output', type=Path)
    args = parser.parse_args()
    value = prepare(args.receipt)
    with args.output.open('x') as stream:
        json.dump(value, stream, indent=2)
        stream.write('\n')
