"""Acceptance requires the intended revision, not an old available replica."""
from pathlib import Path
import sys

sys.path.insert(0, str(Path(__file__).resolve().parents[2] / 'infra/azure/lifecycle'))
from telemetry_runtime import deployment_ready


def owned_by(obj, kind, uid):
    return any(row.get('controller') is True and row.get('kind') == kind
               and row.get('uid') == uid for row in obj['metadata'].get('ownerReferences', []))


def rollout_ready(deployment, replicasets, pods, expected):
    """Compare the API-defaulted intended template and actual owned RS/Pods."""
    try:
        if (not deployment_ready(deployment)
                or deployment['metadata']['uid'] != expected['metadata']['uid']
                or deployment['metadata']['generation'] != expected['metadata']['generation']
                or deployment['spec']['template'] != expected['spec']['template']
                or deployment['status'].get('replicas') != 1
                or deployment['status'].get('terminatingReplicas', 0) != 0):
            return False
        sets = [row for row in replicasets if owned_by(row, 'Deployment', deployment['metadata']['uid'])]
        active = [row for row in sets if row['spec'].get('replicas', 0) or row.get('status', {}).get('replicas', 0)]
        if (len(active) != 1 or active[0]['spec'].get('replicas') != 1
                or active[0]['spec']['template']['spec'] != expected['spec']['template']['spec']):
            return False
        selected = active[0]
        selector = deployment['spec'].get('selector', {}).get('matchLabels', {})
        actual = [row for row in pods if any(owned_by(row, 'ReplicaSet', rs['metadata']['uid']) for rs in sets)
                  or (selector and all(row['metadata'].get('labels', {}).get(key) == value
                                       for key, value in selector.items()))]
        if len(actual) != 1:
            return False
        pod = actual[0]
        if (not owned_by(pod, 'ReplicaSet', selected['metadata']['uid'])
                or pod['metadata'].get('deletionTimestamp') or pod['status']['phase'] != 'Running'
                or not any(row['type'] == 'Ready' and row['status'] == 'True' for row in pod['status'].get('conditions', []))):
            return False
        for key in ['containers', 'initContainers', 'volumes', 'serviceAccountName']:
            if pod['spec'].get(key) != expected['spec']['template']['spec'].get(key):
                return False
        return True
    except (KeyError, TypeError, ValueError):
        return False
