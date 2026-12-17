"""Prepared four-file operator maintenance; requires a separately approved exact plan.

No caller-chosen target paths, helper execution, epoch/journal edits or DB writes.
The attended operator embeds this with the two existing diagnostic modules.
"""
import argparse
import base64
from datetime import datetime, timezone
import graphlib
import gzip
import hashlib
import json
import os
from pathlib import Path
import pwd
import socket
import stat

from k3s_dependency_probe import DependencyProbe, K3S_HASHES, FIREWALL_HASHES, HELPERS, UNIT_DIR, PROPERTIES, properties


def digest(data):return hashlib.sha256(data).hexdigest()


def protected(path, mode=None):
    info = path.lstat()
    if not stat.S_ISREG(info.st_mode) or info.st_uid != 0 or info.st_gid != 0 or info.st_mode & 0o022 or (mode is not None and stat.S_IMODE(info.st_mode) != mode):
        raise ValueError('unexpected protected file metadata')
    return info


def durable(path, data, mode=0o600):
    fd = os.open(path, os.O_WRONLY | os.O_CREAT | os.O_EXCL | os.O_NOFOLLOW, mode)
    with os.fdopen(fd, 'wb') as f:
        os.fchmod(f.fileno(), mode)
        f.write(data); f.flush(); os.fsync(f.fileno())


def syncdir(path):
    fd = os.open(path, os.O_RDONLY | os.O_DIRECTORY)
    try:os.fsync(fd)
    finally:os.close(fd)


class UnitFiles:
    """Only these two files per node. Directory injection is used only by offline tests."""
    def __init__(self, role, nonce, unit_dir=UNIT_DIR, backup_base=Path('/etc/astracode/operator-maintenance')):
        if role not in K3S_HASHES or len(nonce) != 32 or any(x not in '0123456789abcdef' for x in nonce):raise ValueError('invalid fixed scope')
        self.role = role; self.nonce = nonce; self.units = unit_dir; self.base = backup_base; self.backup = backup_base / nonce
        self.expected = {'astra-k3s.service': K3S_HASHES[role], 'astra-host-firewall.service': FIREWALL_HASHES}

    def verify(self, new=False):
        result = {}
        for name, hashes in self.expected.items():
            p = self.units / name; info = protected(p, 0o644); raw = p.read_bytes()
            if digest(raw) != hashes[int(new)]:raise ValueError('unit bytes changed')
            result[name] = {'sha256': digest(raw), 'uid': info.st_uid, 'gid': info.st_gid, 'mode': stat.S_IMODE(info.st_mode)}
        return result

    def record(self, value):
        target = self.backup / 'state.json'; scratch = self.backup / ('state-' + str(__import__('time').time_ns()) + '.tmp')
        durable(scratch, json.dumps(value, sort_keys=True).encode()); os.replace(scratch, target); syncdir(self.backup)

    def load(self):
        protected(self.backup / 'state.json', 0o600)
        state = json.loads((self.backup / 'state.json').read_text())
        if state.get('nonce') != self.nonce or state.get('node') != self.role:raise ValueError('maintenance binding mismatch')
        return state

    def stage(self, plan_digest):
        before = self.verify()
        self.base.mkdir(mode=0o700, exist_ok=True)
        info = self.base.lstat()
        if not stat.S_ISDIR(info.st_mode) or info.st_uid != 0 or info.st_mode & 0o077:raise ValueError('unprotected backup parent')
        self.backup.mkdir(mode=0o700)  # existing nonce is STOP, never an automatic retry
        state = {'node': self.role, 'nonce': self.nonce, 'plan_digest': plan_digest, 'status': 'staging', 'before': before, 'files': {}}
        self.record(state)
        for name, hashes in self.expected.items():
            raw = (self.units / name).read_bytes()
            if digest(raw) != hashes[0] or raw.count(b'After=cloud-final.service ') != 1:raise ValueError('staging source changed')
            replacement = raw.replace(b'After=cloud-final.service ', b'After=')
            if digest(replacement) != hashes[1]:raise ValueError('unexpected replacement diff')
            durable(self.backup / name, raw)
            staged = self.units / ('.' + name + '.' + self.nonce + '.stage')
            durable(staged, replacement, 0o644)
            if digest(staged.read_bytes()) != hashes[1]:raise ValueError('staging verification failed')
            state['files'][name] = {'old': hashes[0], 'new': hashes[1], 'state': 'staged'}; self.record(state)
        syncdir(self.units); state['status'] = 'staged'; self.record(state)
        return state

    def install(self, plan_digest):
        state = self.load()
        if state['status'] != 'staged' or state['plan_digest'] != plan_digest:raise ValueError('no matching staged transaction')
        self.verify()
        # No pair-wide atomicity is claimed. Durable intent precedes each atomic replacement.
        for name, hashes in self.expected.items():
            staged = self.units / ('.' + name + '.' + self.nonce + '.stage')
            protected(staged, 0o644); protected(self.backup / name, 0o600)
            if digest(staged.read_bytes()) != hashes[1] or digest((self.backup / name).read_bytes()) != hashes[0]:raise ValueError('backup/staged mismatch')
            state['status'] = 'partial'; state['files'][name]['state'] = 'replace-intent'; self.record(state)
            os.replace(staged, self.units / name); syncdir(self.units)
            state['files'][name]['state'] = 'installed'; self.record(state)
        state['after'] = self.verify(new=True); state['status'] = 'installed'; self.record(state)
        return state


def ordering_projection(units):
    names = {'astra-k3s.service', 'astra-host-firewall.service', 'cloud-final.service', 'multi-user.target'}
    graph = {name: set() for name in names}
    for name, values in units.items():
        if name not in names:continue
        graph[name].update(x for x in values.get('After', '').split() if x in names)
        for x in values.get('Before', '').split():
            if x in names:graph[x].add(name)
    list(graphlib.TopologicalSorter(graph).static_order())
    return {k: sorted(v) for k, v in graph.items()}


class Maintenance(DependencyProbe):
    def __init__(self, args):
        super().__init__(args.nonce, args.budget, args.node)
        if socket.gethostname() != args.hostname or len(args.plan_digest) != 64:raise ValueError('bound host/plan mismatch')
        end = datetime.fromisoformat(args.not_after.replace('Z', '+00:00'))
        if datetime.now(timezone.utc) >= end:raise ValueError('maintenance authority expired')
        self.args = args; self.files = UnitFiles(args.node, args.nonce)
        self.binding = {'hostname': socket.gethostname(), 'boot_id': Path('/proc/sys/kernel/random/boot_id').read_text().strip(), 'node_role': self.role, 'nonce': args.nonce}
        self.write('node-binding.json', json.dumps(self.binding, sort_keys=True).encode())

    def journal_closed(self):
        if self.role != 'app':return None
        p = Path('/srv/astracode/data/activation/deployment.json'); info = p.lstat()
        if not stat.S_ISREG(info.st_mode) or info.st_uid not in {0, pwd.getpwnam('astra-activation').pw_uid} or info.st_mode & 0o022:raise ValueError('unprotected activation record')
        d = json.loads(p.read_text()); expiry = d.get('expires')
        if d.get('tester_open') is not False or d.get('in_flight') is not None or (expiry and datetime.fromisoformat(expiry.replace('Z', '+00:00')) > datetime.now(timezone.utc)):
            raise ValueError('admission/operation not closed')
        if (self.files.backup / 'state.json').exists():
            prior = self.files.load().get('journal_before')
            if prior and (prior['operation'] != d.get('operation') or not set(prior['run_keys']).issubset(d.get('runs', {}))):
                raise ValueError('retained operation/history changed')
        return {'sha256': digest(p.read_bytes()), 'phase': d.get('phase'), 'operation': d.get('operation'), 'in_flight': d.get('in_flight'), 'tester_open': d.get('tester_open'), 'expires': expiry, 'run_keys': sorted(d.get('runs', {}))}

    def inactive(self):
        for name, expected in HELPERS.items():
            if self.role == 'judge' and name.endswith('/app-disk'):continue
            path = Path(name); protected(path, 0o755)
            if digest(path.read_bytes()) != expected:raise ValueError('initializer helper drift')
        if self.role == 'app' and not os.path.ismount('/srv/astracode/data'):raise ValueError('retained App mount unavailable')
        for name in ('astra-k3s.service', 'astra-host-firewall.service'):
            code, out, _ = self.capture('revalidate-' + name, ['systemctl', 'show', '--no-pager', '--property=' + PROPERTIES, name])
            p = properties(out)
            if code or p.get('LoadState') != 'loaded' or p.get('DropInPaths') or p.get('FragmentPath') != str(UNIT_DIR / name):raise ValueError('unit identity/drop-in mismatch')
            if name == 'astra-k3s.service' and (p.get('ActiveState') != 'inactive' or p.get('UnitFileState') != 'enabled'):raise ValueError('K3s not in approved inactive state')
        self.journal_closed()

    def action(self, name):
        if name == 'validate':
            self.inactive(); before = self.files.verify(); classification = self.observe()
            if classification != 'K3S_LEGACY_ORDERING_REQUIRES_REVIEW':raise ValueError('unexpected installed/gate state')
            states = next(x['unit_states'] for x in self.details if 'unit_states' in x)
            if any(x.get('DropInPaths') for x in states.values()):raise ValueError('unexpected drop-in')
            gates = next(x['gates'] for x in self.details if 'gates' in x)
            if not all(v for k, v in gates.items() if k != 'epoch_shape_protected'):raise ValueError('required pre-resume guard failed')
            if self.role == 'app' and not Path('/var/lib/rancher/k3s/server/db').is_dir():raise ValueError('retained K3s database missing')
            self.write('maintenance.json', json.dumps({'status': 'validated', 'before': before, 'journal': self.journal_closed(), 'plan_digest': self.args.plan_digest}, sort_keys=True).encode())
            return 'VALIDATED_LEGACY_SCOPE'
        if name in ('stage', 'install'):
            self.inactive()
            checked = json.loads((self.root / 'maintenance.json').read_text())
            if checked['plan_digest'] != self.args.plan_digest:raise ValueError('validation tuple changed')
            state = getattr(self.files, name)(self.args.plan_digest)
            if name == 'stage':
                state['journal_before'] = checked.get('journal'); self.files.record(state)
            self.write('maintenance.json', json.dumps(state, sort_keys=True).encode())
            return 'STAGED' if name == 'stage' else 'INSTALLED'
        if name == 'reload':
            self.inactive(); self.files.verify(new=True); state = self.files.load()
            if state['status'] != 'installed' or state['plan_digest'] != self.args.plan_digest:raise ValueError('installation not confirmed')
            code, _, _ = self.capture('daemon-reload', ['systemctl', 'daemon-reload'], 12)
            if code:raise ValueError('daemon reload failed')
            code, _, _ = self.capture('full-target-verify', ['systemd-analyze', 'verify', '--man=no', 'multi-user.target', str(UNIT_DIR / 'astra-k3s.service'), str(UNIT_DIR / 'astra-host-firewall.service')], 12)
            if code:raise ValueError('full target verification failed')
            units = {}
            for unit in ('astra-k3s.service', 'astra-host-firewall.service', 'cloud-final.service', 'multi-user.target'):
                code, out, _ = self.capture('after-reload-' + unit, ['systemctl', 'show', '--no-pager', '--property=' + PROPERTIES, unit])
                if code:raise ValueError('loaded dependency unavailable')
                units[unit] = properties(out)
            if any('cloud-final.service' in units[n].get('After', '').split() for n in ('astra-k3s.service', 'astra-host-firewall.service')):raise ValueError('old edge remains')
            self.details.append({'full_target_projection': ordering_projection(units)})
            if any(v.get('DropInPaths') for v in units.values()):raise ValueError('unexpected loaded dependency drop-in')
            state['status'] = 'reloaded'; self.files.record(state); return 'RELOADED_TARGET_VERIFIED'
        if name == 'resume':
            self.inactive(); self.files.verify(new=True); state = self.files.load()
            if state['status'] != 'reloaded' or state['plan_digest'] != self.args.plan_digest:raise ValueError('reload barrier missing')
            state['status'] = 'resume-intent'; self.files.record(state)
            code, _, _ = self.capture('controlled-start', ['systemctl', 'start', '--no-block', 'astra-k3s.service'], 8)
            if code:raise ValueError('controlled start failed; no retry')
            state['status'] = 'resume-dispatched'; self.files.record(state); return 'START_REQUESTED'
        if name == 'observe':
            classification = self.observe(); self.journal_closed()
            workloads = ('website', 'envoy', 'auth-service', 'problem-service', 'submission-service', 'migrate') if self.role == 'app' else ('judge-worker', 'go-judge')
            if any((Path('/run/astracode/permits') / w / p).exists() for w in workloads for p in ('permit.json', 'binding.json')):raise ValueError('unexpected workload authorization')
            if classification == 'K3S_GATE_UNVERIFIED':
                units = next(x['unit_states'] for x in self.details if 'unit_states' in x)
                gates = next(x['gates'] for x in self.details if 'gates' in x)
                if units['astra-k3s.service'].get('ActiveState') == 'activating' and all(v for k, v in gates.items() if k != 'epoch_shape_protected'):
                    return 'K3S_NATURALLY_ACTIVATING'
            return classification
        if name == 'nodes':
            if self.role != 'app':raise ValueError('fixed App observer required')
            nodes = self.get('nodes')
            if nodes is None:
                if getattr(self, 'last_kube_error', '') == 'API_UNAVAILABLE':return 'K3S_NODE_API_PENDING'
                raise ValueError('existing node API access rejected')
            proof = [{'name': n['metadata']['name'], 'uid': n['metadata']['uid'], 'role': n['metadata'].get('labels', {}).get('astracode.io/node-role'), 'boot_id': n.get('status', {}).get('nodeInfo', {}).get('bootID'), 'ready': any(c.get('type') == 'Ready' and c.get('status') == 'True' for c in n.get('status', {}).get('conditions', []))} for n in nodes.get('items', [])]
            self.write('node-proof.json', json.dumps(proof, sort_keys=True).encode()); self.node_proof = proof
            if len(proof) != 2 or {n['role'] for n in proof} != {'app', 'judge'} or not all(n['ready'] for n in proof):return 'K3S_NODES_NOT_READY'
            for namespace in ('astracode-app', 'astracode-judge'):
                from pg_connectivity_probe import KUBE
                code, out, _ = self.run('active-jobs-' + namespace, [*KUBE, '-n', namespace, 'get', 'jobs', '-o', 'json'])
                jobs = json.loads(out).get('items', []) if not code else []
                self.details.append({'namespace': namespace, 'job_count': len(jobs), 'active_jobs': [j['metadata']['uid'] for j in jobs if j.get('status', {}).get('active', 0)]})
                if code or any(j.get('status', {}).get('active', 0) for j in jobs):raise ValueError('active or unverified migration/judging Job')
            self.journal_closed(); return 'K3S_NODES_READY'
        raise ValueError('unsupported maintenance action')

    def export(self, index):
        if self.files.backup.exists():
            self.write('maintenance.json', json.dumps(self.files.load(), sort_keys=True).encode())
        records = {f.name: base64.b64encode(f.read_bytes()).decode() for f in sorted(self.root.iterdir()) if f.is_file()}
        raw = json.dumps(records, sort_keys=True, separators=(',', ':')).encode()
        if len(raw) > 131072:return {'classification': 'EVIDENCE_SIZE_STOP'}
        encoded = base64.b64encode(gzip.compress(raw, mtime=0)).decode(); chunks = [encoded[i:i+1800] for i in range(0, len(encoded), 1800)]
        if not 0 <= index < len(chunks):return {'classification': 'INVALID_EVIDENCE_CHUNK'}
        return {'classification': 'PRIVATE_EVIDENCE_CHUNK', 'index': index, 'chunks': len(chunks), 'sha256': digest(raw), 'data': chunks[index], 'binding': self.binding}


def main():
    p = argparse.ArgumentParser(); p.add_argument('--action', required=True, choices=('validate','stage','install','reload','resume','observe','nodes','export')); p.add_argument('--node', required=True, choices=('app','judge')); p.add_argument('--nonce', required=True); p.add_argument('--hostname', required=True); p.add_argument('--plan-digest', required=True); p.add_argument('--not-after', required=True); p.add_argument('--budget', type=int, default=110); p.add_argument('--chunk', type=int, default=0); a = p.parse_args()
    probe = Maintenance(a)
    if a.action == 'export':print('M103_PRIVATE=' + json.dumps(probe.export(a.chunk), separators=(',', ':')));return
    try:result = probe.finish('readiness', probe.action(a.action))
    except Exception as e:
        probe.details.append({'private_exception_type': type(e).__name__, 'private_exception': str(e)})
        result = probe.finish('readiness', 'MAINTENANCE_STOP_' + type(e).__name__.upper())
    if a.action == 'observe':probe.write('post-observe.json', (probe.root / 'readiness.json').read_bytes())
    result['binding'] = probe.binding
    if hasattr(probe, 'node_proof'):result['node_proof'] = probe.node_proof
    print('M103_MAINT=' + json.dumps(result, separators=(',', ':')))


if __name__ == '__main__':main()
