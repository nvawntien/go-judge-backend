#!/usr/bin/env python3
"""One-time authorized App bootstrap; no formatting, reset, or legacy activation."""
import base64
import json
import os
from pathlib import Path
import secrets
import subprocess
import sys


def prepare():
    if os.geteuid() != 0 or Path('/etc/astracode/node-role').read_text().strip() != 'app':
        raise ValueError('authorized App root management required')
    sys.path.insert(0, '/usr/local/libexec/astra/app')
    import telemetry_storage as storage
    # Preserve the existing retained identity, allocated 4GiB image, parent
    # reserve and mount checks. Never initialize or format from this operation.
    with storage.locked():
        identity = storage.verify_mount()
        fs = os.statvfs(storage.MOUNT)
        for name in ('alloy', 'victorialogs', 'prometheus', 'grafana'):
            actual = os.statvfs(storage.MOUNT / name)
            if (actual.f_fsid, actual.f_blocks, actual.f_frsize) != (fs.f_fsid, fs.f_blocks, fs.f_frsize):
                raise ValueError('telemetry component filesystem differs')
    kube = ['/usr/local/bin/k3s', 'kubectl', '-n', 'astracode-app']

    def apply(name, values):
        manifest = {'apiVersion': 'v1', 'kind': 'Secret', 'metadata': {'name': name, 'namespace': 'astracode-app'},
                    'type': 'Opaque', 'data': {k: base64.b64encode(v.encode()).decode() for k, v in values.items()}}
        subprocess.run(kube + ['apply', '--server-side', '--field-manager=astracode-private-bootstrap', '-f', '-'],
                       input=json.dumps(manifest), text=True, check=True, stdout=subprocess.DEVNULL)

    apply('telemetry-storage-identity', {'uuid': identity['uuid'], 'fsid': str(fs.f_fsid),
                                       'filesystem-bytes': str(fs.f_blocks * fs.f_frsize)})
    current = json.loads(subprocess.check_output(kube + ['get', 'secret', 'grafana-runtime', '-o', 'json']))
    required = {'GF_SECURITY_ADMIN_USER', 'GF_SECURITY_ADMIN_PASSWORD'}
    if not required <= current.get('data', {}).keys():
        if current.get('data') or (storage.MOUNT / 'grafana/grafana.db').exists():
            raise ValueError('retain existing Grafana database/credentials; recover their authenticated binding first')
        path = Path('/etc/astracode/gitops-grafana-credentials.json')
        values = {'GF_SECURITY_ADMIN_USER': 'platform-admin', 'GF_SECURITY_ADMIN_PASSWORD': secrets.token_urlsafe(36)}
        fd = os.open(path, os.O_WRONLY | os.O_CREAT | os.O_EXCL | os.O_NOFOLLOW, 0o600)
        with os.fdopen(fd, 'w') as out:
            json.dump(values, out)
        apply('grafana-runtime', values)
    print('Retained telemetry identity verified; storage binding and protected Grafana credentials prepared.')


if __name__ == '__main__':
    prepare()
