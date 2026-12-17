"""Telemetry rollout and permits remain separate from authoritative core readiness/drain."""
from datetime import datetime, timezone
import time
import uuid

from configuration import MONITORING
import release_profile as profiles
from node_state import RecoveryRequired

V2 = 'application/vnd.astracode.release.v2+json'


def mount_current(view, now=None):
    now = time.time() if now is None else now
    try:
        mount = view['telemetry']['mount']
        return (mount['image_bytes'] == 4294967296
                and str(uuid.UUID(mount['uuid'])) == mount['uuid']
                and mount['verified_at'] <= now < mount['expires']
                and 0 < mount['expires'] - mount['verified_at'] <= 5)
    except (ValueError, KeyError, TypeError, AttributeError, OverflowError):
        return False


def bindings(view, release, slot, allowed, now=None):
    if not profiles.monitoring(release.get('release_format')) or not mount_current(view, now):
        return {}
    result = {}
    try:
        for row in view['telemetry']['containers']:
            name = row['workload']
            if name not in MONITORING or name in result:
                return {}
            if name not in allowed:
                continue
            if (row['image'] != release['images'][name]
                    or row['config'] != release['environments'][slot]['workloads'][name]
                    or not row['uid'] or not row['pid_namespace']):
                return {}
            result[name] = dict(uid=row['uid'], image=row['image'],
                                config=release['config_digest'], pid_namespace=row['pid_namespace'])
        return result
    except (ValueError, KeyError, TypeError):
        return {}


def deployment_ready(obj):
    spec, status = obj['spec'], obj.get('status', {})
    return (spec['replicas'] == 1 and status.get('observedGeneration') == obj['metadata']['generation']
            and status.get('updatedReplicas') == 1 and status.get('readyReplicas') == 1
            and status.get('availableReplicas') == 1)


def retire(request, cluster, authority):
    # Bounded best effort; signed telemetry permits expire in at most five
    # seconds. Telemetry flush is never a core drain or power-off prerequisite.
    failures = []
    try:
        authority.retire_monitoring(request)
    except Exception:
        failures.append('permits')
    try:
        authority.close_monitoring(request)
    except Exception:
        failures.append('templates')
    for name in MONITORING:
        try:
            cluster.scale(name, 0)
        except Exception:
            failures.append(name)
    return not failures


def activate(request, release, cluster, authority, check, timeout=120):
    if not profiles.monitoring(release.get('release_format')):
        return 'retired' if retire(request, cluster, authority) else 'retirement-unconfirmed'
    try:
        check()
        if not mount_current(cluster.observation()):
            raise RecoveryRequired('verified telemetry mount unavailable')
        for name in ('victorialogs', 'prometheus', 'alloy', 'grafana'):
            check()
            cluster.install_config(name, release['environments'][request['environment']])
            authority.admit(request, name)
            cluster.replace_images(name, release['images'], release['environments'][request['environment']]['configmaps'])
        deadline = time.monotonic() + timeout
        while time.monotonic() < deadline:
            check()
            authority.refresh_permits(request, 'app')
            if all(deployment_ready(cluster.call('get', 'deployment/' + name)) for name in MONITORING):
                authority.monitoring_evidence(request, release)
                return 'ready'
            time.sleep(1)
        raise RecoveryRequired('monitoring readiness deadline exceeded')
    except Exception:
        retire(request, cluster, authority)
        return 'failed'
