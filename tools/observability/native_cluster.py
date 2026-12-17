"""Disposable local K3s fixture, with native RBAC/admission/CNI and no cloud operation."""
import json
import os
from pathlib import Path
import secrets
import shutil
import subprocess
import tempfile
import time


class Cluster:
    def __init__(self, image, output, *, rotation=None, judge=True):
        if os.environ.get('M014_NATIVE_DIAGNOSTIC') != '1':
            raise RuntimeError('Native acceptance harness is blocked; see docs/evidence/m0-14-task-5-1-incomplete.md. Diagnostic use requires M014_NATIVE_DIAGNOSTIC=1.')
        endpoint = self.docker('context', 'inspect', 'default', '--format', '{{.Endpoints.docker.Host}}')
        if os.environ.get('DOCKER_HOST') or os.environ.get('DOCKER_TLS_VERIFY') or endpoint != 'unix:///var/run/docker.sock':
            raise ValueError('Local default Docker engine required')
        if not image.startswith('sha256:') or len(image) != 71:
            raise ValueError('Exact local native-fixture image configuration required')
        self.image, self.output, self.rotation, self.judge = image, Path(output), rotation, judge
        self.prefix = 'm014-native-' + secrets.token_hex(4)
        self.nodes = {}
        self.delegated = set()
        self.network = False
        self.work = Path(tempfile.mkdtemp(prefix='m014-native-', dir='/var/tmp'))
        self.work.chmod(0o700)
        self.output.mkdir(parents=True, exist_ok=True)
        self.output.chmod(0o700)

    @staticmethod
    def docker(*args, content=None, timeout=120):
        command=['docker','--context','default',*args]
        try:
            result = subprocess.run(command,input=content,text=True,capture_output=True,timeout=timeout)
        except subprocess.TimeoutExpired as error:
            if 'workload-probe' in args:
                from native_probe import WorkloadProbeError,management_failure
                diagnostic=management_failure(command,subprocess.CompletedProcess(command,None,error.stdout or '',error.stderr or ''))
                diagnostic['command_timeout']=True
                raise WorkloadProbeError(diagnostic) from error
            raise
        if result.returncode:
            if 'workload-probe' in args:
                from native_probe import WorkloadProbeError,management_failure
                raise WorkloadProbeError(management_failure(['docker','--context','default',*args],result))
            raise RuntimeError('Local fixture command failed: ' + result.stderr[-3000:])
        return result.stdout.strip()

    def node(self, role):
        name = self.prefix + '-' + role
        args = ['run', '-d', '--user', '0', '--privileged', '--cgroupns=private',
                '--name', name, '--hostname', role, '--network', self.prefix, '--network-alias', role,
                '--memory', '4g' if role == 'app' else '1g', '--cpus', '4' if role == 'app' else '2',
                '--label', 'astracode.fixture=m014-task51', '--log-opt', 'max-size=5m', '--log-opt', 'max-file=2',
                '--tmpfs', '/run', '--tmpfs', '/var/run', '--tmpfs', '/etc/astracode', '--tmpfs', '/srv/astracode',
                '-v', str(self.work) + ':/fixture', '-e', 'PYTHONDONTWRITEBYTECODE=1', '-v', str(Path(__file__).resolve().parents[2]) + ':/src:ro']
        if role == 'judge':
            args += ['-v', str(self.work / 'agent-token') + ':/etc/rancher/k3s/fixture-token:ro']
        args += [self.image, 'server' if role == 'app' else 'agent', '--prefer-bundled-bin',
                 '--node-name', role, '--node-label', 'astracode.io/node-role=' + role]
        if role == 'app':
            args += ['--disable=traefik,servicelb,local-storage,metrics-server', '--secrets-encryption']
        else:
            args += ['--server', 'https://app:6443', '--token-file', '/etc/rancher/k3s/fixture-token']
        if self.rotation:
            args += ['--kubelet-arg=container-log-max-size=' + self.rotation[0],
                     '--kubelet-arg=container-log-max-files=' + str(self.rotation[1])]
        self.nodes[role] = name
        identity = self.docker(*args)
        self.observe_startup(role, identity)
        self.capture_runtime(role)

    def observe_startup(self, role, identity):
        """Separate, constrained host observer; no docker exec inside the node."""
        info = json.loads(self.docker('inspect', self.nodes[role]))[0]
        if (info['Id'] != identity or info['Name'] != '/' + self.nodes[role]
                or info['Image'] != self.image):
            raise ValueError('unexpected newly created Docker fixture identity')
        image = 'sha256:fa2dceb756a96256718666006951505aecde6f05610691619282aa79b9d2efc7'
        observer = self.prefix + '-observe-' + role
        command = ['run', '--rm', '--name', observer, '--user', '0', '--read-only',
                   '--network', 'none', '--pid=host', '--cgroupns=host',
                   '--cap-drop=ALL', '--cap-add=SYS_PTRACE', '--security-opt=no-new-privileges',
                   '--memory=64m', '--cpus=.25', '--label', 'astracode.fixture=m014-task51',
                   '-e', 'PYTHONDONTWRITEBYTECODE=1',
                   '-v', '/proc:/host/proc:ro', '-v', '/sys/fs/cgroup:/host/cgroup:ro',
                   '-v', str(Path(__file__).resolve().parent / 'native_startup.py') + ':/observe.py:ro',
                   '--entrypoint', 'python3', image, '/observe.py', '--info', json.dumps(info)]
        # Save only selected identity; Docker's complete inspect can contain
        # environment credentials and is never published.
        selected = {key: info[key] for key in ('Id','State','HostConfig','Config')}
        selected['Config'] = dict(Labels=info['Config']['Labels'])
        selected['HostConfig'] = dict(CgroupnsMode=info['HostConfig']['CgroupnsMode'])
        command[-1] = json.dumps(selected)
        try:
            result = subprocess.run(['docker','--context','default',*command],text=True,
                                    capture_output=True,timeout=75)
            (self.output / (role + '-outer-startup.jsonl')).write_text(result.stdout)
            (self.output / (role + '-outer-startup-error.txt')).write_text(result.stderr)
            if result.returncode:
                raise RuntimeError('Read-only outer startup unavailable or delegation unready: ' + result.stderr[-2000:])
            rows = [json.loads(line) for line in result.stdout.splitlines()]
            if not rows or rows[-1].get('ready') is not True:
                raise RuntimeError('Outer startup did not provide stable delegation evidence')
            after = json.loads(self.docker('inspect', self.nodes[role]))[0]
            if after['Id'] != identity or after['State']['Pid'] != info['State']['Pid'] or not after['State']['Running']:
                raise RuntimeError('Node identity changed during outer startup observation')
            self.delegated.add(role)
        finally:
            # A timed-out observer must not survive the fixture.
            subprocess.run(['docker','--context','default','rm','-f',observer],capture_output=True,timeout=15)

    def capture_runtime(self, role):
        """Read only the owned node's namespaces and delegated cgroup root."""
        code = '''import json,os,subprocess
from pathlib import Path
root=Path('/sys/fs/cgroup')
def run(*args):
 p=subprocess.run(args,text=True,capture_output=True,timeout=8)
 return dict(exit_code=p.returncode,stdout=p.stdout,stderr=p.stderr)
print(json.dumps(dict(namespaces={name:os.readlink('/proc/1/ns/'+name) for name in ['cgroup','pid','mnt','net','ipc','uts']},membership=Path('/proc/1/cgroup').read_text(),cgroup_root_inode=root.stat().st_ino,cgroup_files={name:(root/name).read_text() for name in ['cgroup.controllers','cgroup.subtree_control','cgroup.type','cgroup.procs'] if (root/name).exists()},cgroup_mount=run('findmnt','--json','-T','/sys/fs/cgroup','-o','TARGET,SOURCE,FSTYPE,FSROOT,OPTIONS'),k3s=run('/bin/k3s','--version'),runc=run('/bin/runc','--version'),containerd=run('/bin/containerd','--version'))))'''
        result = json.loads(self.exec(role, 'python3', '-c', code, timeout=40))
        info = json.loads(self.docker('inspect', self.nodes[role]))[0]
        result['docker'] = dict(id=info['Id'], host_pid=info['State']['Pid'],
                                image=info['Image'], cgroupns=info['HostConfig']['CgroupnsMode'])
        try:
            result['host_cgroup_membership'] = Path('/proc/' + str(info['State']['Pid']) + '/cgroup').read_text()
            # K3s moves PID 1 into /init before delegating its private root.
            # Correlate that relative membership with the actual host subtree,
            # rather than assuming PID 1 stays in the namespace's root cgroup.
            host_root = Path('/sys/fs/cgroup/system.slice') / ('docker-' + info['Id'] + '.scope')
            result['host_cgroup_root'] = str(host_root)
            result['host_cgroup_root_inode'] = host_root.stat().st_ino
        except OSError as error:
            result['host_cgroup_membership_unavailable'] = type(error).__name__
        (self.output / (role + '-runtime.json')).write_text(json.dumps(result, indent=2) + '\n')
        return result

    def exec(self, role, *args, content=None, timeout=30):
        if role not in self.delegated:
            raise RuntimeError('In-node exec prohibited before stable outer delegation')
        return self.docker('exec', '-i', self.nodes[role], *args, content=content, timeout=timeout)

    def kubectl(self, *args, content=None, timeout=30):
        return self.exec('app', '/bin/kubectl', '--request-timeout=10s', *args, content=content, timeout=timeout)

    def wait(self, check, description, timeout=120):
        end = time.monotonic() + timeout
        last = ''
        while time.monotonic() < end:
            for name in self.nodes.values():
                if self.docker('inspect', '--format', '{{.State.Running}}', name) != 'true':
                    raise RuntimeError('Native node exited: ' + name)
            try:
                value = check()
                if value:
                    return value
            except (RuntimeError, ValueError, subprocess.SubprocessError) as error:
                last = str(error)[-1000:]
            time.sleep(.5)
        raise RuntimeError('Native fixture timed out: ' + description + ' (' + last + ')')

    @classmethod
    def reuse(cls, path, image, output):
        """Attach only to exact healthy nodes retained by the diagnostic owner."""
        import re
        info = path.stat()
        if info.st_uid != os.getuid() or info.st_mode & 0o077:
            raise ValueError('private healthy-cluster handoff required')
        meta = json.loads(path.read_text())
        if (meta['image'] != image or not re.fullmatch('m014-native-[a-f0-9]{8}',meta['prefix'])
                or meta['nodes'] != {role:meta['prefix']+'-'+role for role in ['app','judge']}):
            raise ValueError('unexpected healthy-cluster handoff')
        result=cls(image,output,judge=True)
        result.work.rmdir()
        result.prefix=meta['prefix'];result.nodes=meta['nodes'];result.work=Path(meta['work'])
        if result.work.parent != Path('/var/tmp') or result.work.stat().st_uid != os.getuid():
            raise ValueError('owned fixture working directory required')
        for role,name in result.nodes.items():
            actual=json.loads(result.docker('inspect',name))[0]
            if actual['Id']!=meta['ids'][role] or actual['State']['Pid']!=meta['host_pids'][role]:
                raise ValueError('healthy node changed; no new startup authorized')
            result.observe_startup(role,actual['Id'])
        result.attached=True
        return result

    def __enter__(self):
        if getattr(self,'attached',False):return self
        try:
            self.docker('network', 'create', '--label', 'astracode.fixture=m014-task51', self.prefix)
            self.network = True
            self.node('app')
            self.wait(lambda: self.kubectl('get', '--raw=/readyz') == 'ok', 'API readiness')
            self.wait(lambda: any(row.get('status') == 'True' and row['type'] == 'Ready'
                                for row in json.loads(self.kubectl('get', 'node/app', '-o', 'json'))['status']['conditions']), 'App node readiness')
            if self.judge:
                token = self.exec('app', 'cat', '/var/lib/rancher/k3s/server/node-token')
                path = self.work / 'agent-token'
                path.write_text(token); path.chmod(0o600)
                self.node('judge')
                self.wait(lambda: any(row.get('status') == 'True' and row['type'] == 'Ready'
                                    for row in json.loads(self.kubectl('get', 'node/judge', '-o', 'json'))['status']['conditions']), 'Judge node readiness')
            return self
        except BaseException:
            self.__exit__(None, None, None)
            raise

    def __exit__(self, *unused):
        if getattr(self,'attached',False):return  # Original diagnostic owner performs cleanup.
        cleanup=[]
        for role, name in reversed(list(self.nodes.items())):
            try:
                result = subprocess.run(['docker', '--context', 'default', 'logs', '--tail', '200', name], text=True, capture_output=True, timeout=15)
                logs = result.stdout + result.stderr
                # Keep raw guest diagnostics private; never publish node-token
                # join instructions without sanitizing them.
                (self.output / (role + '-node.txt')).write_text(logs + '\n')
            except Exception:
                pass
            for action in [('stop',name),('rm','-v',name)]:
                try:
                    outcome=subprocess.run(['docker','--context','default',*action],capture_output=True,timeout=30)
                    cleanup.append(dict(command=list(action),exit_code=outcome.returncode))
                except subprocess.TimeoutExpired:cleanup.append(dict(command=list(action),error='timeout',exit_code=None))
        if self.network:
            try:
                outcome=subprocess.run(['docker','--context','default','network','rm',self.prefix],capture_output=True,timeout=15)
                cleanup.append(dict(command=['network','rm',self.prefix],exit_code=outcome.returncode))
            except subprocess.TimeoutExpired:cleanup.append(dict(command=['network','rm',self.prefix],error='timeout',exit_code=None))
        successful=all(row['exit_code']==0 for row in cleanup)
        if successful:
            assert self.work.parent==Path('/var/tmp') and self.work.name.startswith('m014-native-'),'Owned private work path required'
            shutil.rmtree(self.work)
        from native_supervisor import atomic
        atomic(self.output/'cleanup-result.json',dict(status='PASS' if successful else 'BLOCKED',commands=cleanup,private_work_removed=successful,scope='original owner node/network removal; loop/cgroup absence requires final read-only inspection'))
        if not successful:raise RuntimeError('Owned native cleanup incomplete; see cleanup-result.json')
