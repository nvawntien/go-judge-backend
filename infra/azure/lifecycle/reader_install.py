#!/usr/bin/env python3
"""Protected offline-prepared reader installer; never starts/stops services or workloads."""
import argparse
import fcntl
import json
import os
import pwd
from pathlib import Path
import stat
import subprocess
import tempfile

from reader_package import (CAP, PENDING, PREFIX, SERVICES, UNITS, GUARD, FORMATS,
                            build, capability, canonical, decode, destinations, protected, safe, sha)



def public_directory(path, *, entries=None):
    """Prepare only public code/unit paths; never relax private configuration."""
    safe(path)
    missing = []
    parent = path
    while not parent.exists():
        missing.append(parent)
        parent = parent.parent
    for item in reversed(missing):
        item.mkdir(mode=0o755)
        os.chmod(item, 0o755, follow_symlinks=False)  # Caller umask may be077.
    info = path.lstat()
    if not stat.S_ISDIR(info.st_mode) or info.st_uid != 0 or info.st_mode & 0o022:
        raise ValueError('root-owned non-writable public reader directory required')
    if stat.S_IMODE(info.st_mode) != 0o755:
        if entries is not None and set(p.name for p in path.iterdir()) - entries:
            raise ValueError('unknown private reader-directory entry')
        os.chmod(path, 0o755, follow_symlinks=False)


def public_installation_paths(root, role, package, files):
    for group in ['node', 'app'] if role == 'app' else ['node']:
        allowed = {name.split('/')[1] for name in files if name.startswith(group + '/')}
        if group == 'node':
            allowed.add('reader-package.json')
        public_directory(root / PREFIX / (group + '-' + package), entries=allowed)
    for service in SERVICES[role]:
        public_directory(root/('etc/systemd/system/'+service+'.service.d'),
                         entries={'20-reader-maintenance.conf'})


def atomic(path, raw, mode=0o644):
    safe(path); path.parent.mkdir(parents=True, exist_ok=True)
    with tempfile.NamedTemporaryFile(dir=path.parent, delete=False) as output:
        os.fchmod(output.fileno(), mode); output.write(raw); output.flush(); os.fsync(output.fileno())
        temporary = Path(output.name)
    os.replace(temporary, path)
    fd = os.open(path.parent, os.O_DIRECTORY)
    try: os.fsync(fd)
    finally: os.close(fd)


def idle_record(path, owner):
    safe(path)
    info = path.stat()
    if (not stat.S_ISREG(info.st_mode) or info.st_uid != owner or info.st_nlink != 1
            or info.st_mode & 0o077 or info.st_size > 1024 * 1024):
        raise ValueError('protected activation record required before reader maintenance')
    value = json.loads(path.read_bytes())
    if 'in_flight' not in value or value['in_flight'] is not None:
        raise ValueError('deployment or migration remains in flight')


def quiescent(role):
    for service in SERVICES[role]:
        raw = subprocess.check_output(['systemctl', 'show', service + '.service', '-p', 'LoadState', '-p', 'ActiveState'], text=True)
        values = dict(line.split('=', 1) for line in raw.splitlines() if '=' in line)
        if values.get('ActiveState') not in {'inactive', 'failed'} or values.get('LoadState') not in {'loaded', 'not-found'}:
            raise ValueError('reader maintenance requires inactive protected services')
    record = Path('/srv/astracode/data/activation/deployment.json')
    if role == 'app' and (record.exists() or record.is_symlink()):
        idle_record(record, pwd.getpwnam('astra-activation').pw_uid)
    # K3s can leave containerd/guards after a service stop. Never install over
    # live owned runtime processes merely because systemd reports inactive.
    for path in Path('/proc').iterdir():
        if not path.name.isdigit(): continue
        try:
            executable = os.readlink(path / 'exe').removesuffix(' (deleted)')
        except FileNotFoundError: continue
        if (Path(executable).name in {'k3s', 'k3s-server', 'k3s-agent', 'astra-launch-guard', 'launch-guard'}
                or executable.startswith('/var/lib/rancher/k3s/')):
            raise ValueError('protected runtime processes must be quiescent before reader installation')


def install(raw, expected, source, role, *, root=Path('/'), observe=quiescent, checkpoint=lambda step: None):
    if os.geteuid() != 0:
        raise ValueError('protected root installer required')
    manifest, files = decode(raw, expected, source)  # Complete validation before any mutation.
    if role not in SERVICES or protected(root / 'etc/astracode/node-role').decode().strip() != role:
        raise ValueError('App/Judge installation role differs')
    safe(root / 'etc/astracode'); safe(root / PREFIX)
    public_directory(root / PREFIX)
    lock_path = safe(root / 'etc/astracode/reader-install.lock')
    with lock_path.open('a+b') as lock:
        os.fchmod(lock.fileno(), 0o600); fcntl.flock(lock, fcntl.LOCK_EX)
        observe(role)
        pending = root / PENDING
        intent = dict(package_sha256=expected, source=source, role=role)
        if pending.exists():
            if json.loads(protected(pending)) != intent:
                raise ValueError('interrupted installation requires the same approved package')
        else:
            if (root / CAP).exists() or (root / CAP).is_symlink():
                current = capability(root, role)
                if current['package_sha256'] == expected:
                    public_installation_paths(root, role, expected, files)
                    return current
            # All startup guards precede the marker and all reader mutations.
            # An interruption before the marker leaves the old readers intact.
            for service in SERVICES[role]:
                public_directory(root / ('etc/systemd/system/' + service + '.service.d'),
                                 entries={'20-reader-maintenance.conf'})
                atomic(root / ('etc/systemd/system/' + service + '.service.d/20-reader-maintenance.conf'), GUARD.encode())
            subprocess_reload = root == Path('/')
            if subprocess_reload:
                subprocess.run(['systemctl', 'daemon-reload'], check=True, timeout=15)
            atomic(pending, canonical(intent), 0o600)
        # Catch a service which started between the initial observation and
        # loading the durable startup guard. No reader bytes changed yet.
        observe(role)
        (root / CAP).unlink(missing_ok=True)
        checkpoint('admission-closed')
        hashes = destinations(manifest, expected, role)
        # Write immutable generations before replacing any selected runtime file.
        for group in ['node', 'app'] if role == 'app' else ['node']:
            generation = root / PREFIX / (group + '-' + expected)
            safe(generation)
            allowed = {name.split('/')[1] for name in files if name.startswith(group + '/')}
            if group == 'node': allowed.add('reader-package.json')
            if generation.exists() and set(p.name for p in generation.iterdir()) - allowed:
                raise ValueError('unexpected retained reader generation entry')
            public_directory(generation, entries=allowed)
            for name, data in files.items():
                if not name.startswith(group + '/'): continue
                path = generation / name.split('/')[1]
                if path.exists():
                    if protected(path) != data: raise ValueError('retained reader generation differs')
                else: atomic(path, data, 0o444)
            if group == 'node':
                record = generation / 'reader-package.json'
                if record.exists() and protected(record) != canonical(manifest):
                    raise ValueError('retained generation manifest differs')
                if not record.exists(): atomic(record, canonical(manifest), 0o444)
        checkpoint('generations-written')
        for name, data in files.items():
            group, leaf = name.split('/')
            if group == 'node': atomic(root / PREFIX / leaf, data)
            elif group == 'units' and role == 'app': atomic(root / ('etc/systemd/system/' + leaf), data)
        checkpoint('node-readers-written')
        if role == 'app':
            selected = root / PREFIX / 'app'
            if selected.exists() and not selected.is_symlink(): raise ValueError('unexpected App selection path')
            temporary = selected.with_name('app.next')
            if temporary.is_symlink() and os.readlink(temporary) == 'app-' + expected:
                temporary.unlink()  # Resume only our exact, already verified generation.
            elif temporary.exists() or temporary.is_symlink():
                raise ValueError('ambiguous App selection state')
            temporary.symlink_to('app-' + expected); os.replace(temporary, selected)
        value = dict(format=manifest['format'], source=source, role=role, package_sha256=expected, formats=manifest['formats'], files=hashes)
        # Verify every selected byte while the durable admission marker remains.
        for name, h in hashes.items():
            if sha(protected(root / name)) != h: raise ValueError('installed reader verification differs')
        atomic(root / CAP, canonical(value))
        checkpoint('capability-written')
        if root == Path('/'):
            subprocess.run(['systemctl', 'daemon-reload'], check=True, timeout=15)
        pending.unlink()
        fd = os.open(pending.parent, os.O_DIRECTORY)
        try: os.fsync(fd)
        finally: os.close(fd)
        return capability(root, role)


def main():
    parser = argparse.ArgumentParser()
    commands = parser.add_subparsers(dest='action', required=True)
    p = commands.add_parser('build'); p.add_argument('--format', type=int, choices=(1,2,3,4,5,6,7,8,9,10,11,12,13), default=2, help='reader package format (default 2, 3 for Contest v4, 4 for Learning v5, 5 for Premium v6, 6 for activity v7, 7 for social v8, 8 for community v9, 9 for reference v10, 10 for templates v11, 11 for notices v12, 12 for Analytics v13)'); p.add_argument('--repo', type=Path, required=True); p.add_argument('--source', required=True); p.add_argument('--output', type=Path, required=True)
    p = commands.add_parser('install'); p.add_argument('--package', type=Path, required=True); p.add_argument('--sha256', required=True); p.add_argument('--source', required=True); p.add_argument('--role', choices=SERVICES, required=True)
    p = commands.add_parser('verify'); p.add_argument('--role', choices=SERVICES, required=True)
    args = parser.parse_args()
    if args.action == 'build':
        raw = build(args.repo, args.source,format=args.format); args.output.write_bytes(raw)
        print(json.dumps(dict(source=args.source, package_sha256=sha(raw), bytes=len(raw))))
    elif args.action == 'install':
        value = install(args.package.read_bytes(), args.sha256, args.source, args.role)
        print(json.dumps({k: value[k] for k in ['role', 'source', 'package_sha256', 'formats']}))
    else:
        value = capability(role=args.role)
        print(json.dumps({k: value[k] for k in ['role', 'source', 'package_sha256', 'formats']}))


if __name__ == '__main__': main()
