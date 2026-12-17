#!/usr/bin/env python3
"""Offline selection only. Never applies manifests or authorizes execution.

Preserve retained core references until the normal release authority binds them.
Input is the exact previously verified C public partition, not arbitrary YAML.
"""
import argparse
import hashlib
import json
from pathlib import Path

INPUT_SHA256 = 'a53166748f3e945d23e821a7e50f1ae24b998acabdffd3a71d94877f8190ac2f'
MONITORING = {'alloy', 'victorialogs', 'prometheus', 'grafana'}
MUTABLE_STATE = {'node-permits', 'node-observation'}


def select(raw):
    if hashlib.sha256(raw).hexdigest() != INPUT_SHA256:
        raise ValueError('Canonical public partition bytes differ')
    value = json.loads(raw)
    kept = []
    for obj in value['items']:
        kind, name = obj['kind'], obj['metadata']['name']
        if kind in {'Secret', 'Job'}:
            raise ValueError('Runtime secrets/jobs cannot enter preparation')
        if kind == 'PodTemplate' and name not in {'approved-' + n for n in MONITORING}:
            continue
        if kind == 'PodTemplate' and obj['metadata'].get('annotations', {}).get('astracode.io/activation') != 'closed':
            raise ValueError('Monitoring preparation must not grant activation')
        if kind == 'Deployment':
            if name not in MONITORING:
                continue
            if obj['spec']['replicas'] != 0:
                raise ValueError('Monitoring preparation must remain closed')
        if kind == 'ConfigMap' and name in MUTABLE_STATE:
            continue
        kept.append(obj)
    return dict(value, items=kept)


if __name__ == '__main__':
    parser = argparse.ArgumentParser(description=__doc__)
    parser.add_argument('input', type=Path)
    parser.add_argument('output', type=Path)
    args = parser.parse_args()
    # Exclusive creation prevents silently replacing an execution input.
    selected = select(args.input.read_bytes())
    with args.output.open('x') as stream:
        json.dump(selected, stream, indent=2)
        stream.write('\n')
