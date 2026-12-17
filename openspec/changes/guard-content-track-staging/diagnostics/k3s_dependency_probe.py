"""Prepared S3 read-only observer; no unit/helper execution or service mutation.

The attended operator embeds this after pg_connectivity_probe.py with its main
block removed. Separate node nonces keep these private records apart from PG.
"""
import argparse
import hashlib
import json
import os
from pathlib import Path
import re
import signal
import stat
import time
import uuid

from pg_connectivity_probe import Probe

UNIT_DIR = Path('/etc/systemd/system')
K3S_HASHES = {
    'app': ('6825afe6cca4c65a722887ad77d3569d75f55fe018b3e7dd5b8eb3dc4cfa1a39', '454de739c25da1601125037423d6c71a47e810f1a8e7ca056e9a0fc06da5c96d'),
    'judge': ('722fb0a7166a382970dcfd3a5bcbf1d57a878b8a909c8eb50f85fea498f297a4', 'b381e8e6af2da459b3217b2c98c405f2c5720d4426f067d186e9ad6bfb311920'),
}
FIREWALL_HASHES = ('33869d0113fdfa18d654342af85645ebdfc83db91b208e3f0077b43828d1a193', '37f4c84ea5c94caf198df20ab648794a44d3eedc6e5fca7159fd43fd8e5755af')
HELPERS = {
    '/usr/local/libexec/astra/app-disk': '662863be8e868d6d51a11105ed13612ebf65b483ba538eba344d59dfce1ced71',
    '/usr/local/libexec/astra/host-firewall': 'eca560a9760216b873969b639d85c88254d028d6f5e1a0580b8fdbe1d3339cb3',
    '/usr/local/libexec/astra/k3s-credential': 'cc3569ef821d1c464e2afd1af9b2b445bc1d968f056cacb4caf4f27bc8e38979',
    '/usr/local/libexec/astra/reset-epochs': 'a5743c599b12fc825cf2c56cca8c38d106a8aedeab4fbe2f7b1cbe4e1578ab92',
}
PROPERTIES = 'LoadState,ActiveState,SubState,Result,UnitFileState,ConditionResult,AssertResult,ExecMainCode,ExecMainStatus,MainPID,InvocationID,FragmentPath,DropInPaths,Requires,Wants,After,Before,BindsTo'


def properties(text):
    return dict(line.split('=', 1) for line in text.splitlines() if '=' in line)


def classify(units, assets, role, verify_code, cycle, gates):
    k3s = units.get('astra-k3s.service', {})
    if k3s.get('LoadState') != 'loaded':
        return 'K3S_UNIT_NOT_LOADED'
    if cycle:
        return 'K3S_ORDERING_CYCLE'
    required = {'astra-k3s.service', 'astra-host-firewall.service'} | ({'astra-app-disk.service', 'srv-astracode-data.mount'} if role == 'app' else set())
    if any(x.get('ActiveState') == 'failed' or x.get('Result') in ('dependency', 'exit-code', 'timeout', 'start-limit-hit') for name, x in units.items() if name in required):
        return 'K3S_FAILED_UNIT_OR_DEPENDENCY'
    if verify_code:
        return 'K3S_UNIT_VERIFY_FAILED'
    expected = {'astra-k3s.service': K3S_HASHES[role], 'astra-host-firewall.service': FIREWALL_HASHES}
    if any(assets.get(name) not in hashes for name, hashes in expected.items()):
        return 'K3S_UNREVIEWED_UNIT_BYTES'
    if any(assets.get(path) != digest for path, digest in HELPERS.items() if role == 'app' or not path.endswith('/app-disk')):
        return 'K3S_UNREVIEWED_HELPER_BYTES'
    if any(assets.get(name) == hashes[0] for name, hashes in expected.items()):
        return 'K3S_LEGACY_ORDERING_REQUIRES_REVIEW'
    if any(x.get('DropInPaths') for x in units.values()):
        return 'K3S_DROPIN_REQUIRES_REVIEW'
    if not all(gates.values()):
        return 'K3S_GATE_UNVERIFIED'
    if k3s.get('ActiveState') == 'active':
        return 'K3S_HEALTHY'
    # Terminal inactive/failed states never consume another600s is-active poll.
    return 'K3S_NATURALLY_ACTIVATING' if k3s.get('ActiveState') == 'activating' else 'K3S_INACTIVE'


class DependencyProbe(Probe):
    def __init__(self, nonce, budget, role):
        if role not in K3S_HASHES or not re.fullmatch('[0-9a-f]{32}', nonce) or not 1 <= budget <= 120:
            raise ValueError('fixed node/nonce/budget required')
        if os.geteuid() != 0 or Path('/etc/astracode/slot').read_text().strip() != 's3' or Path('/etc/astracode/node-role').read_text().strip() != role:
            raise ValueError('existing protected S3 node operator required')
        base = Path('/run/astracode-operator-diagnostics')
        for directory in (base, base / nonce):
            if not directory.exists() and not directory.is_symlink():directory.mkdir(mode=0o700)
            st = directory.lstat()
            if not stat.S_ISDIR(st.st_mode) or st.st_uid != 0 or st.st_mode & 0o077:
                raise ValueError('private protected directory required')
        self.root = base / nonce; self.deadline = time.monotonic() + budget; self.details = []; self.role = role
        def expired(signum, frame):raise TimeoutError('fixed observation deadline')
        signal.signal(signal.SIGALRM, expired); signal.setitimer(signal.ITIMER_REAL, budget)

    def capture(self, label, args, limit=5):
        code, stdout, stderr = self.run(label, args, limit=limit)
        # Bounded journal queries; oversized responses remain explicit STOP, not a silent truncation.
        if len(stdout.encode()) > 12288:raise ValueError('bounded observation too large')
        self.details.append({'observation': label, 'stdout': stdout, 'exit': code})
        return code, stdout, stderr

    def observe(self):
        names = ['astra-k3s.service', 'astra-host-firewall.service', 'network-online.target', 'cloud-final.service']
        if self.role == 'app':names += ['astra-app-disk.service', 'srv-astracode-data.mount']
        units = {}; assets = {}
        # Capture states/dependencies immediately, before any readiness waiting.
        for name in names:
            code, out, _ = self.capture('unit-' + name, ['systemctl', 'show', '--no-pager', '--property=' + PROPERTIES, name])
            units[name] = properties(out) if code == 0 else {}
        code, _, stderr = self.capture('unit-verify', ['systemd-analyze', 'verify', '--man=no', str(UNIT_DIR / 'astra-k3s.service'), str(UNIT_DIR / 'astra-host-firewall.service')], 8)
        cycle = 'ordering cycle' in stderr.lower() or 'cyclic' in stderr.lower()
        self.capture('failed-units', ['systemctl', '--failed', '--no-legend', '--no-pager'])
        _, journal, _ = self.capture('boot-manager', ['journalctl', '--boot=0', '_PID=1', '--no-pager', '--output=short-monotonic', '--lines=24', '--grep=ordering cycle|dependency failed|job.*deleted|failed to start|cloud-final|astra-k3s|astra-host-firewall|srv-astracode-data'])
        cycle = cycle or 'ordering cycle' in journal.lower()
        for name in ('astra-k3s.service', 'astra-host-firewall.service'):
            self.capture('journal-' + name, ['journalctl', '--boot=0', '--unit=' + name, '--no-pager', '--output=short-monotonic', '--lines=12'])
        for name in ('astra-k3s.service', 'astra-host-firewall.service'):
            path = UNIT_DIR / name
            try:
                st = path.lstat()
                if not stat.S_ISREG(st.st_mode) or st.st_uid != 0 or st.st_mode & 0o022:raise ValueError('unprotected unit')
                raw = path.read_bytes(); assets[name] = hashlib.sha256(raw).hexdigest()
                self.details.append({'unit': name, 'sha256': assets[name], 'content': raw.decode(errors='replace')})
            except (OSError, ValueError) as e:self.details.append({'unit': name, 'metadata_error': type(e).__name__})
        for name in HELPERS:
            if self.role == 'judge' and name.endswith('/app-disk'):continue
            path = Path(name)
            try:
                st = path.lstat()
                if not stat.S_ISREG(st.st_mode) or st.st_uid != 0 or st.st_mode & 0o022:raise ValueError('unprotected helper')
                assets[name] = hashlib.sha256(path.read_bytes()).hexdigest()
            except (OSError, ValueError) as e:self.details.append({'helper': name, 'metadata_error': type(e).__name__})
        self.details.append({'asset_hashes': assets})
        gates = {'firewall_active': units.get('astra-host-firewall.service', {}).get('ActiveState') == 'active'}
        ncode, _, _ = self.capture('effective-firewall', ['nft', '--json', 'list', 'table', 'inet', 'astra_host'])
        gates['firewall_readable'] = ncode == 0
        try:
            credential = Path('/etc/rancher/k3s/' + ('app-agent-secret' if self.role == 'app' else 'judge-agent-token'))
            st = credential.lstat()
            protected = stat.S_ISREG(st.st_mode) and st.st_uid == 0 and stat.S_IMODE(st.st_mode) == 0o600
            raw = credential.read_text().removesuffix('\n') if protected else ''
            pattern = '[0-9a-f]{64}' if self.role == 'app' else 'K10[0-9a-f]{64}::node:[0-9a-f]{64}'
            gates['credential_shape_protected'] = protected and re.fullmatch(pattern, raw) is not None
        except (OSError, ValueError) as e:
            gates['credential_shape_protected'] = False
            self.details.append({'gate': 'credential', 'metadata_error': type(e).__name__})
        # Never execute credential/epoch/disk/firewall initialization helpers.
        try:
            epoch = Path('/run/astracode/epoch'); st = epoch.lstat()
            gates['epoch_shape_protected'] = stat.S_ISREG(st.st_mode) and st.st_uid == 0 and not st.st_mode & 0o022 and str(uuid.UUID(epoch.read_text().strip())) == epoch.read_text().strip()
        except (OSError, ValueError) as e:
            gates['epoch_shape_protected'] = False
            self.details.append({'gate': 'epoch', 'metadata_error': type(e).__name__})
        if self.role == 'app':
            mcode, source, _ = self.capture('disk-mount', ['findmnt', '--noheadings', '--output', 'SOURCE', '--mountpoint', '/srv/astracode/data'])
            try:
                expected = str(uuid.UUID(Path('/etc/astracode/app-data-uuid').read_text().strip()))
                devices = {p.resolve(strict=True) for p in (Path('/dev/disk/azure/data/by-lun/0'), Path('/dev/disk/azure/scsi1/lun0')) if p.exists()}
                gates['disk_alias_single'] = len(devices) == 1
                gates['disk_identity_mount'] = False
                if len(devices) == 1:
                    device = devices.pop(); _, disk_uuid, _ = self.capture('disk-uuid', ['blkid', '-p', '-s', 'UUID', '-o', 'value', str(device)])
                    _, fs_type, _ = self.capture('disk-type', ['blkid', '-p', '-s', 'TYPE', '-o', 'value', str(device)])
                    gates['disk_identity_mount'] = device.is_block_device() and disk_uuid.strip() == expected and fs_type.strip() == 'ext4' and (Path('/dev/disk/by-uuid') / expected).resolve(strict=True) == device and mcode == 0 and Path(source.strip()).resolve(strict=True) == device
            except (OSError, ValueError) as e:
                gates['disk_identity_mount'] = False
                self.details.append({'gate': 'disk', 'metadata_error': type(e).__name__})
        self.details.append({'gates': gates, 'node_role': self.role, 'unit_states': units})
        return classify(units, assets, self.role, code, cycle, gates)


def main():
    p = argparse.ArgumentParser(); p.add_argument('--nonce', required=True); p.add_argument('--node', choices=('app', 'judge'), required=True); p.add_argument('--budget', type=int, default=110); p.add_argument('--export', type=int)
    a = p.parse_args(); probe = DependencyProbe(a.nonce, a.budget, a.node)
    if a.export is not None:
        print('M103_PRIVATE=' + json.dumps(probe.export(a.export), separators=(',', ':'))); return
    try:result = probe.finish('readiness', probe.observe())
    except Exception as e:
        probe.details.append({'private_exception_type': type(e).__name__, 'private_exception': str(e)})
        result = probe.finish('readiness', 'K3S_OBSERVATION_UNVERIFIED_' + type(e).__name__.upper())
    # No raw unit/journal/identity/error detail escapes to public output.
    print('M103_K3S=' + json.dumps(result, separators=(',', ':')))


if __name__ == '__main__':main()
