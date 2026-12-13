#!/usr/bin/env python3
"""Prepare an additive JSON patch from an actual retained Role; never applies it."""
import argparse
import copy
import json
from pathlib import Path

RULE = {'apiGroups': [''], 'resources': ['configmaps'],
        'resourceNames': ['node-observation'], 'verbs': ['get']}


def patch(role):
    if (role.get('apiVersion') != 'rbac.authorization.k8s.io/v1' or role.get('kind') != 'Role'
            or role.get('metadata', {}).get('name') != 'release-rollout'
            or role['metadata'].get('namespace') not in ('astracode-app', 'astracode-judge')
            or not isinstance(role.get('rules'), list)):
        raise ValueError('exact retained namespace-scoped release-rollout Role required')
    if role['rules'].count(RULE) > 1:
        raise ValueError('ambiguous duplicate observation rule')
    if RULE in role['rules']:
        return []
    # Test the exact read resource version and rules before appending; a raced
    # change must fail rather than overwrite another actor's permissions.
    version = role['metadata']['resourceVersion']
    if not isinstance(version, str) or not version.isdigit():
        raise ValueError('observed Kubernetes resourceVersion required')
    return [{'op': 'test', 'path': '/metadata/resourceVersion', 'value': version},
            {'op': 'test', 'path': '/rules', 'value': copy.deepcopy(role['rules'])},
            {'op': 'add', 'path': '/rules/-', 'value': copy.deepcopy(RULE)}]


if __name__ == '__main__':
    parser = argparse.ArgumentParser(description=__doc__)
    parser.add_argument('--input', required=True, type=Path)
    parser.add_argument('--output', required=True, type=Path)
    args = parser.parse_args()
    args.output.write_text(json.dumps(patch(json.loads(args.input.read_text())), indent=2) + '\n')
