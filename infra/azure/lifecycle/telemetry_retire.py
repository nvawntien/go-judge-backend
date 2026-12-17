"""Separate root maintenance action: close telemetry, quiesce, retain and detach.

Never called by core startup, clean drain or emergency shutdown. Uncertainty
leaves the retirement marker set and requires explicit reconciliation.
"""
import argparse
import json
import os
from pathlib import Path
import time

from configuration import MONITORING
from kube_rollout import Cluster
import local_rpc
from node_state import cri
import telemetry_storage as storage


def quiet(cluster, containers=cri):
    for name in MONITORING:
        value = cluster.call('get', 'deployment/' + name)
        if value['spec']['replicas'] != 0:
            return False
        if cluster.call('get', 'podtemplate/approved-' + name)['metadata'].get('annotations', {}).get('astracode.io/activation') != 'closed':
            return False
    pods = cluster.call('get', 'pods')['items']
    if any(p.get('metadata', {}).get('labels', {}).get('app.kubernetes.io/name') in MONITORING for p in pods):
        return False  # Even a terminating Pod can retain a mount.
    for item in containers('ps', '-a', '-o', 'json')['containers']:
        labels = item['labels']
        if (labels.get('io.kubernetes.pod.namespace') == 'astracode-app'
                and item['state'] != 'CONTAINER_EXITED'):
            # Include the Grafana init container, not just the four main names.
            detail = containers('inspectp', '-o', 'json', item['podSandboxId'])['status']
            if detail['labels'].get('app.kubernetes.io/name') in MONITORING:
                return False
    return True


def detach(operation, cluster, close, *, is_quiet=quiet, timeout=60):
    if os.geteuid() != 0:
        raise ValueError('protected root maintenance required')
    # The same host lock serializes setup, attestation and detachment.
    with storage.locked():
        value = storage.image_identity()
        intent = dict(operation=operation, uuid=value['uuid'], inode=storage.IMAGE.stat().st_ino)
        if storage.RETIRING.exists():
            if storage.private_file(storage.RETIRING) != intent:
                raise ValueError('different telemetry retirement requires reconciliation')
        else:
            storage.write_new(storage.RETIRING, intent)
            storage.sync_directory(storage.RETIRING.parent)
        storage.ATTESTATION.unlink(missing_ok=True)
        # Protected durable authority stops renewal and operator access first.
        close(operation)
        cluster.close_monitoring_templates()
        cluster.revoke_monitoring()
        for name in MONITORING:
            cluster.scale(name, 0)
        start = time.monotonic()
        while True:
            # Five seconds is the maximum signed telemetry permit lifetime.
            if is_quiet(cluster) and time.monotonic() - start >= 5:
                break
            if time.monotonic() - start >= timeout:
                raise ValueError('telemetry Pod/CRI quiescence or permit expiry unconfirmed')
            time.sleep(.25)
        if storage.mounted(storage.MOUNT) is not None:
            storage.verify_mount(require_reserve=False)
            storage.command('umount', str(storage.MOUNT))  # No force/lazy unmount.
        if storage.mounted(storage.MOUNT) is not None or list(storage.MOUNT.iterdir()):
            raise ValueError('telemetry detach unconfirmed')
        loops = json.loads(storage.command('losetup', '--json', '--list', '--output', 'NAME,BACK-FILE'))['loopdevices']
        if any(item['back-file'] == str(storage.IMAGE) for item in loops):
            raise ValueError('telemetry loop remains attached; reconciliation required')
        # Retain image, UUID record and every filesystem byte. Only ephemeral
        # mount state is cleared, including an interrupted post-umount resume.
        storage.image_identity()
        storage.STATE.unlink(missing_ok=True)
        storage.RETIRING.unlink()
        storage.sync_directory(storage.RETIRING.parent)
        return dict(status='retired-unmounted', uuid=value['uuid'])


def main():
    parser = argparse.ArgumentParser()
    parser.add_argument('--operation', required=True)
    args = parser.parse_args()
    if storage.private_file(Path('/etc/astracode/observability-storage.json'))['image'] != str(storage.IMAGE):
        raise ValueError('fixed storage required')
    close = lambda operation: local_rpc.call('/run/astra-activation/delivery.sock', 'retire-telemetry', dict(operation=operation), timeout=8)
    print(json.dumps(detach(args.operation, Cluster('app', Path('/etc/astracode/activation.kubeconfig')), close)))


if __name__ == '__main__': main()
