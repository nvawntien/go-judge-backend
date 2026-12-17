"""Read-only outer observation. Never enters or creates a process in a node."""
import argparse
import json
import os
from pathlib import Path
import re
import time

REQUIRED = {'cpu', 'cpuset', 'hugetlb', 'memory', 'pids'}
NAMESPACES = ['cgroup', 'pid', 'mnt', 'net', 'ipc', 'uts']


def snapshot(info, *, proc=Path('/host/proc'), cgroups=Path('/host/cgroup')):
    identity = info['Id']
    pid = info['State']['Pid']
    if (not re.fullmatch('[a-f0-9]{64}', identity) or type(pid) is not int or pid <= 0
            or info['State']['Running'] is not True
            or info['HostConfig']['CgroupnsMode'] != 'private'
            or info['Config']['Labels'].get('astracode.fixture') != 'm014-task51'):
        raise ValueError('unexpected owned Docker node identity')
    process = proc / str(pid)
    def start():return process.joinpath('stat').read_text().rsplit(')',1)[1].split()[19]
    def membership():return process.joinpath('cgroup').read_text().strip()
    before = (start(), membership())
    expected = '/system.slice/docker-' + identity + '.scope'
    # Derive the root from Docker identity, never by combining independently
    # sampled guest and host membership strings during a migration.
    root = cgroups / expected.lstrip('/')
    namespaces = {name: os.readlink(process/'ns'/name) for name in NAMESPACES}
    host = {name: os.readlink(proc/'1/ns'/name) for name in NAMESPACES}
    private_inode = (process/'root/sys/fs/cgroup').stat().st_ino
    inode = root.stat().st_ino
    files = {name:(root/name).read_text().strip() for name in
             ['cgroup.controllers','cgroup.subtree_control','cgroup.type','cgroup.procs']}
    after = (start(), membership())
    if before != after:
        return dict(ready=False,reason='process membership/identity is migrating',before=before,after=after)
    if before[1] not in {'0::'+expected, '0::'+expected+'/init'}:
        raise ValueError('node PID is outside its exact owned private Docker scope')
    if private_inode != inode or any(namespaces[name] == host[name] for name in NAMESPACES):
        raise ValueError('node private namespace/root identity differs')
    if not REQUIRED <= set(files['cgroup.controllers'].split()):
        raise ValueError('required native controllers unavailable')
    valid = (REQUIRED <= set(files['cgroup.subtree_control'].split())
             and files['cgroup.type'] == 'domain' and not files['cgroup.procs']
             and before[1] == '0::'+expected+'/init')
    return dict(ready=valid,reason='delegation ready' if valid else 'delegation/root-process transition incomplete',
                id=identity,pid=pid,start_time=before[0],membership=before[1],
                root=expected,root_inode=inode,private_root_inode=private_inode,
                namespaces=namespaces,files=files)


def wait_stable(observe, *, timeout=60, stable_seconds=2, interval=.25,
                clock=time.monotonic, pause=time.sleep, emit=lambda value: None):
    deadline = clock() + timeout
    previous = None
    since = None
    count = 0
    last = None
    while clock() < deadline:
        last = observe()
        emit(last)
        if last['ready']:
            if last != previous:
                since = clock();count = 1
            else:count += 1
            if count >= 3 and clock() - since >= stable_seconds:
                return last
            previous = last
        else:
            previous = None;since = None;count = 0
        pause(interval)
    raise TimeoutError('outer delegation readiness timed out: ' + json.dumps(last))


def main():
    parser=argparse.ArgumentParser();parser.add_argument('--info',required=True)
    args=parser.parse_args();info=json.loads(args.info)
    def emit(value):print(json.dumps(value,sort_keys=True),flush=True)
    # Permission failures are explicit prerequisites, never skipped.
    wait_stable(lambda:snapshot(info),emit=emit)


if __name__=='__main__':main()
