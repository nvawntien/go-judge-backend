"""Root CRI observation of the one pinned local Traefik peer, separate from core health."""
import ipaddress
import json
from pathlib import Path
import threading
import time

from node_state import cri
from permits import atomic

TRAEFIK_DIGEST = 'sha256:10cc4f33663c9d71049b71775d0b2ac67c18f7ade489ce9d826acc292d7eb82a'
RECORD = Path('/run/astracode/operator-proxy.json')


def observe(inspect=cri):
    peers = []
    containers = inspect('ps', '-o', 'json')['containers']
    for container in containers:
        if (container['metadata']['name'] != 'traefik'
                or container.get('labels', {}).get('io.kubernetes.pod.namespace') != 'kube-system'
                or container['state'] != 'CONTAINER_RUNNING'):
            continue
        image = inspect('inspecti', '-o', 'json', container['imageRef'])['status']
        if not any(reference.partition('@')[2] == TRAEFIK_DIGEST for reference in image.get('repoDigests', [])):
            raise ValueError('unexpected operator proxy image')
        sandbox = inspect('inspectp', '-o', 'json', container['podSandboxId'])['status']
        peer = ipaddress.IPv4Address(sandbox['network']['ip'])
        if not peer.is_private or peer.is_loopback or peer.is_unspecified:
            raise ValueError('private local operator proxy required')
        peers.append(peer.compressed)
    return dict(peers=peers if len(peers) == 1 else [], reported_at=time.time(), image=TRAEFIK_DIGEST)


def current(now=None):
    value = json.loads(RECORD.read_text())
    now = time.time() if now is None else now
    if (value.get('image') != TRAEFIK_DIGEST or not 0 <= now - value['reported_at'] < 5
            or len(value['peers']) != 1):
        raise ValueError('current pinned operator proxy observation required')
    return value


def run():
    while True:
        try:
            value = observe()
        except Exception:
            value = dict(peers=[], reported_at=time.time(), image=TRAEFIK_DIGEST)
        atomic(RECORD, json.dumps(value).encode())
        time.sleep(0.5)


def start():
    threading.Thread(target=run, daemon=True).start()
