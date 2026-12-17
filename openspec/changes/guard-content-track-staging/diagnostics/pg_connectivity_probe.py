"""Proposed root/operator diagnostic: GETs and metadata SELECTs only; no live execution yet."""
import argparse
import base64
import configparser
import gzip
import hashlib
import ipaddress
import json
import os
from pathlib import Path
import re
import socket
import signal
import stat
import subprocess
import time

NS = 'astracode-app'
PROFILE = Path('/etc/astracode/bootstrap-pg-service.conf')
KUBE = ['/usr/local/bin/k3s', 'kubectl', '--kubeconfig', '/etc/rancher/k3s/k3s.yaml', '--request-timeout=4s']
OWNERS = ('auth', 'problem', 'submission')
PROFILES = {'control': 'astra_bootstrap', **{owner: 'astra_bootstrap_' + owner for owner in OWNERS}}


def classify_error(code, stderr, tool='psql'):
    text = stderr.lower()
    states = re.findall(r'\b(?:ERROR|FATAL):\s+([0-9A-Z]{5}):', stderr)
    state = states[0] if states else None
    if code == 124:
        return 'CLIENT_OPERATION_TIMEOUT'
    if tool == 'pg_isready':
        return {0: 'SERVER_ACCEPTING', 1: 'SERVER_NOT_READY', 2: 'SERVER_NO_RESPONSE', 3: 'INVALID_CLIENT_PARAMETERS'}.get(code, 'UNCLASSIFIED_FAILURE')
    if state == '28P01' or 'password authentication failed' in text or 'no password supplied' in text:
        return 'AUTHENTICATION_FAILURE'
    if 'no pg_hba.conf entry' in text:
        return 'HBA_ACCESS_REJECTED'
    if state == '28000' or 'certificate authentication failed' in text:
        return 'AUTHENTICATION_FAILURE'
    if state == '3D000' or re.search(r'database .+ does not exist', text):
        return 'DATABASE_NOT_FOUND'
    if state == '57P03' or any(x in text for x in ('database system is starting up', 'database system is shutting down', 'database system is in recovery')):
        return 'SERVER_NOT_READY'
    if state == '42501':
        return 'SQL_AUTHORIZATION_FAILURE'
    if re.search(r'fatal:\s+permission denied for database', text):
        return 'DATABASE_ACCESS_REJECTED'
    if any(x in text for x in ('could not translate host name', 'name or service not known', 'temporary failure in name resolution')):
        return 'DNS_FAILURE'
    if 'connection refused' in text:
        return 'TCP_REFUSED'
    if 'timeout expired' in text or 'connection timed out' in text:
        return 'CONNECT_TIMEOUT'
    if any(x in text for x in ('ssl error', 'ssl connection', 'certificate verify failed')):
        return 'TLS_OR_PROTOCOL_FAILURE'
    if code == 0:
        return 'QUERY_SUCCEEDED'
    return 'CONNECTION_FAILURE_UNCLASSIFIED' if code == 2 else 'UNCLASSIFIED_FAILURE'


def profile_binding(section, owner, service):
    # libpq hostaddr bypasses DNS/host routing; unknown options must not hide a target.
    allowed = {'host', 'hostaddr', 'port', 'dbname', 'user', 'password', 'passfile', 'connect_timeout', 'sslmode', 'sslrootcert', 'sslcert', 'sslkey', 'sslcrl', 'sslcrldir', 'sslpassword', 'ssl_min_protocol_version', 'ssl_max_protocol_version', 'channel_binding', 'gssencmode', 'application_name', 'fallback_application_name', 'client_encoding', 'keepalives', 'keepalives_idle', 'keepalives_interval', 'keepalives_count', 'tcp_user_timeout'}
    if any(key not in allowed for key in section):
        return 'UNSUPPORTED_LIBPQ_OVERRIDE'
    hostaddr = section.get('hostaddr', '')
    if hostaddr:
        try:
            if ipaddress.ip_address(hostaddr) != ipaddress.ip_address(service.get('spec', {}).get('clusterIP', '')):
                return 'PROFILE_HOSTADDR_MISMATCH'
        except ValueError:
            return 'PROFILE_HOSTADDR_UNVERIFIED'
    expected = 'postgres' if owner == 'control' else owner + '_db'
    if section.get('dbname') != expected:
        return 'PROFILE_DATABASE_MISMATCH'
    if not section.get('user') or not (section.get('password') or section.get('passfile')):
        return 'PROFILE_CREDENTIAL_BINDING_INCOMPLETE'
    host = section.get('host', '')
    try:
        port = int(section.get('port', ''))
    except ValueError:
        return 'PROFILE_TARGET_UNVERIFIED'
    ports = [p for p in service.get('spec', {}).get('ports', []) if p.get('port') == port and p.get('targetPort') == 5432]
    if not ports:
        return 'PROFILE_TARGET_MISMATCH'
    cluster = service.get('spec', {}).get('clusterIP')
    if host == cluster:
        return 'PROFILE_BOUND_SERVICE_IP'
    if host in ('postgres.' + NS + '.svc', 'postgres.' + NS + '.svc.cluster.local'):
        return 'PROFILE_BOUND_SERVICE_DNS'
    # No probing alternate IPs, loopback tunnels, or unreviewed host aliases.
    return 'PROFILE_TARGET_MISMATCH'


def topology(deployment, pvc, pods, slices, service):
    if deployment.get('spec', {}).get('replicas', 1) == 0:
        return 'BACKING_INTENTIONALLY_QUIESCENT'
    if pvc.get('status', {}).get('phase') != 'Bound':
        return 'STORAGE_NOT_READY'
    ready = {p['metadata']['uid']: p for p in pods.get('items', []) if p.get('status', {}).get('phase') == 'Running' and any(c.get('type') == 'Ready' and c.get('status') == 'True' for c in p.get('status', {}).get('conditions', []))}
    if not ready:
        return 'POSTGRES_POD_NOT_READY'
    service_uid = service.get('metadata', {}).get('uid')
    endpoints = []
    for s in slices.get('items', []):
        if not any(o.get('kind') == 'Service' and o.get('uid') == service_uid for o in s.get('metadata', {}).get('ownerReferences', [])):
            return 'ENDPOINT_SERVICE_IDENTITY_MISMATCH'
        endpoints.extend(e for e in s.get('endpoints', []) if e.get('conditions', {}).get('ready') is True)
    if not endpoints:
        return 'NO_READY_ENDPOINTS'
    for e in endpoints:
        pod = ready.get(e.get('targetRef', {}).get('uid'))
        if not pod or pod.get('status', {}).get('podIP') not in e.get('addresses', []):
            return 'ENDPOINT_POD_IDENTITY_MISMATCH'
    return 'TOPOLOGY_READY'


class Probe:
    def __init__(self, nonce, budget):
        if not re.fullmatch('[0-9a-f]{32}', nonce) or not 1 <= budget <= 600:
            raise ValueError('fixed approved diagnostic nonce/budget required')
        if os.geteuid() != 0 or Path('/etc/astracode/slot').read_text().strip() != 's3' or Path('/etc/astracode/node-role').read_text().strip() != 'app':
            raise ValueError('existing protected S3 App operator required')
        base = Path('/run/astracode-operator-diagnostics')
        for directory in (base, base / nonce):
            if not directory.exists() and not directory.is_symlink():
                directory.mkdir(mode=0o700)
            st = directory.lstat()
            if not stat.S_ISDIR(st.st_mode) or st.st_uid != 0 or st.st_mode & 0o077:
                raise ValueError('private root-owned diagnostic directory required')
        self.root = base / nonce
        self.deadline = time.monotonic() + budget
        self.details = []
        def expired(signum, frame):
            raise TimeoutError('fixed diagnostic invocation deadline')
        signal.signal(signal.SIGALRM, expired)
        signal.setitimer(signal.ITIMER_REAL, budget)

    def write(self, name, data):
        path = self.root / name
        path.write_bytes(data)
        path.chmod(0o600)

    def run(self, label, args, *, sql=None, env=None, limit=6):
        remaining = min(limit, self.deadline - time.monotonic())
        if remaining <= 0:
            raise TimeoutError('diagnostic phase budget exhausted')
        try:
            p = subprocess.run(args, input=sql, env=env, text=True, capture_output=True, timeout=remaining)
            code, stdout, stderr = p.returncode, p.stdout, p.stderr
        except subprocess.TimeoutExpired as e:
            code = 124
            stdout = e.stdout.decode(errors='replace') if isinstance(e.stdout, bytes) else e.stdout or ''
            stderr = e.stderr.decode(errors='replace') if isinstance(e.stderr, bytes) else e.stderr or ''
        # Full stderr is private, never a public summary or a password/profile dump.
        raw = stderr.encode();digest = hashlib.sha256(raw).hexdigest()
        self.write('stderr-' + digest + '.txt', raw)
        self.details.append({'label': label, 'exit': code, 'stderr_file': 'stderr-' + digest + '.txt'})
        return code, stdout, stderr

    def get(self, resource, *extra):
        code, out, err = self.run('kube-' + resource.split('/')[0], [*KUBE, '-n', NS, 'get', resource, *extra, '-o', 'json'])
        if code:
            self.last_kube_error = ('RESOURCE_MISSING' if '(NotFound)' in err else 'ACCESS_REJECTED' if '(Forbidden)' in err or '(Unauthorized)' in err else 'API_UNAVAILABLE')
            return None
        return json.loads(out)

    def profiles(self, service):
        if not PROFILE.exists():
            return None, 'PROFILE_MISSING'
        st = PROFILE.lstat()
        if not stat.S_ISREG(st.st_mode) or st.st_uid != 0 or st.st_mode & 0o077:
            return None, 'PROFILE_NOT_PROTECTED'
        raw_profile = PROFILE.read_text()
        # Reject syntax whose ConfigParser interpretation can differ from libpq.
        if any(line[:1].isspace() and line.strip() and not line.lstrip().startswith(('#', ';')) for line in raw_profile.splitlines()):
            return None, 'PROFILE_CONTINUATION_SYNTAX_UNVERIFIED'
        cp = configparser.ConfigParser(interpolation=None)
        cp.read_string(raw_profile)
        if cp.defaults():
            return None, 'PROFILE_DEFAULT_INHERITANCE_UNVERIFIED'
        self.profile_hash = hashlib.sha256(PROFILE.read_bytes()).hexdigest()
        sections = {}
        for owner, name in PROFILES.items():
            if not cp.has_section(name):
                return None, 'CONTROL_PROFILE_MISSING' if owner == 'control' else 'OWNING_PROFILE_MISSING'
            binding = profile_binding(cp[name], owner, service)
            if binding not in ('PROFILE_BOUND_SERVICE_IP', 'PROFILE_BOUND_SERVICE_DNS'):
                return None, binding
            sections[owner] = cp[name]
        binding = {'sha256': self.profile_hash, 'profiles': {owner: {key: section.get(key) for key in ('host', 'port', 'dbname', 'user')} for owner, section in sections.items()}}
        previous = self.root / 'profile-binding.json'
        if previous.exists() and json.loads(previous.read_text()) != binding:
            return None, 'PROFILE_CHANGED_DURING_DIAGNOSIS'
        self.write('profile-binding.json', json.dumps(binding, sort_keys=True).encode())
        return sections, 'PROFILES_BOUND'

    def readiness(self):
        code, _, _ = self.run('k3s-service', ['systemctl', 'is-active', '--quiet', 'astra-k3s.service'])
        if code:
            return 'K3S_NOT_ACTIVE'
        deployment = self.get('deployment/postgres')
        if deployment is None:
            return {'RESOURCE_MISSING': 'BACKING_DEPLOYMENT_MISSING', 'ACCESS_REJECTED': 'EXISTING_OPERATOR_KUBE_ACCESS_REJECTED'}.get(getattr(self, 'last_kube_error', ''), 'K3S_API_UNAVAILABLE')
        self.details.append({'deployment': {'uid': deployment['metadata']['uid'], 'desired': deployment.get('spec', {}).get('replicas'), 'status': deployment.get('status')}})
        if deployment.get('spec', {}).get('replicas', 1) == 0:
            return 'BACKING_INTENTIONALLY_QUIESCENT'
        nodes = self.get('nodes', '-l', 'astracode.io/node-role=app')
        if nodes is None:
            return 'APP_NODE_UNVERIFIED'
        self.details.append({'app_nodes': [{'uid': n['metadata']['uid'], 'conditions': n.get('status', {}).get('conditions', [])} for n in nodes.get('items', [])]})
        if len(nodes.get('items', [])) != 1 or not any(c.get('type') == 'Ready' and c.get('status') == 'True' for c in nodes['items'][0].get('status', {}).get('conditions', [])):
            return 'APP_NODE_NOT_READY'
        service = self.get('service/postgres');pvc = self.get('pvc/postgres-data')
        pods = self.get('pods', '-l', 'app.kubernetes.io/name=postgres')
        slices = self.get('endpointslices.discovery.k8s.io', '-l', 'kubernetes.io/service-name=postgres')
        if any(x is None for x in (service, pvc, pods, slices)):
            return 'KUBERNETES_TOPOLOGY_UNVERIFIED'
        self.details.append({'deployment': {'uid': deployment['metadata']['uid'], 'desired': deployment['spec'].get('replicas'), 'status': deployment.get('status')}, 'pvc_phase': pvc.get('status', {}).get('phase'), 'service': {'uid': service['metadata']['uid'], 'clusterIP': service['spec'].get('clusterIP'), 'ports': service['spec'].get('ports')}, 'pods': [{'uid': p['metadata']['uid'], 'status': {k: p.get('status', {}).get(k) for k in ('phase', 'podIP', 'conditions', 'containerStatuses')}} for p in pods.get('items', [])], 'endpoint_status': [{'uid': s['metadata']['uid'], 'endpoints': s.get('endpoints')} for s in slices.get('items', [])]})
        state = topology(deployment, pvc, pods, slices, service)
        if state != 'TOPOLOGY_READY':
            return state
        profiles, state = self.profiles(service)
        if profiles is None:
            return state
        for owner, section in profiles.items():
            host = section['host'];port = int(section['port'])
            try:
                answers = socket.getaddrinfo(host, port, type=socket.SOCK_STREAM)
            except socket.gaierror as error:
                self.details.append({'private_dns_error': str(error)})
                return 'DNS_FAILURE'
            if not any(a[4][0] == service['spec']['clusterIP'] for a in answers):
                return 'RESOLVED_TARGET_MISMATCH'
            try:
                with socket.create_connection((host, port), timeout=min(2, max(.01, self.deadline - time.monotonic()))):
                    pass
            except ConnectionRefusedError as error:
                self.details.append({'private_socket_error': str(error)})
                return 'TCP_REFUSED'
            except (TimeoutError, socket.timeout) as error:
                self.details.append({'private_socket_error': str(error)})
                return 'CONNECT_TIMEOUT'
            except OSError as error:
                self.details.append({'private_socket_error': str(error)})
                return 'NETWORK_FAILURE'
            env = self.pg_env()
            code, _, err = self.run('pg-isready-' + owner, ['pg_isready', '-d', 'service=' + PROFILES[owner], '-t', '2'], env=env)
            state = classify_error(code, err, 'pg_isready')
            if state != 'SERVER_ACCEPTING':
                return state
        return 'BACKING_READY'

    def pg_env(self):
        env = {k: v for k, v in os.environ.items() if not k.startswith('PG')}
        env.update(LC_ALL='C', PGSERVICEFILE=str(PROFILE), PGCONNECT_TIMEOUT='4', PGOPTIONS='-c default_transaction_read_only=on -c statement_timeout=5000 -c lock_timeout=1000')
        return env

    def authority(self):
        state = self.readiness()
        if state != 'BACKING_READY':
            return state
        config = Path('/etc/astracode/activation.json')
        st = config.lstat()
        if not stat.S_ISREG(st.st_mode) or st.st_uid != 0 or st.st_mode & 0o022:
            return 'EXPECTED_TARGET_NOT_PROTECTED'
        expected = str(json.loads(config.read_text()).get('migration', {}).get('system_id', ''))
        if not expected.isdecimal():
            return 'EXPECTED_CLUSTER_UNBOUND'
        for owner, profile in PROFILES.items():
            sql = "SELECT json_build_object('database',current_database(),'role',current_user,'read_only',current_setting('transaction_read_only'));"
            code, out, err = self.run('identity-' + owner, ['psql', '-XqAt', '-w', '-v', 'ON_ERROR_STOP=1', 'service=' + profile], sql='\\set VERBOSITY verbose\n' + sql, env=self.pg_env(), limit=8)
            if code:
                return classify_error(code, err)
            identity = json.loads(out)
            self.details.append({'owner': owner, 'identity': identity})
            if identity['database'] != ('postgres' if owner == 'control' else owner + '_db'):
                return 'WRONG_DATABASE_IDENTITY'
            if identity['read_only'] != 'on':
                return 'READ_ONLY_NOT_ENFORCED'
            sql = "SELECT json_build_object('system_id',(SELECT system_identifier::text FROM pg_control_system()),'superuser',(SELECT rolsuper FROM pg_roles WHERE rolname=current_user),'history_present',to_regclass('public.goose_db_version') IS NOT NULL,'tables_readable',NOT EXISTS(SELECT FROM pg_class WHERE relnamespace='public'::regnamespace AND relkind='r' AND NOT has_table_privilege(current_user,oid,'SELECT')));"
            code, out, err = self.run('authority-' + owner, ['psql', '-XqAt', '-w', '-v', 'ON_ERROR_STOP=1', 'service=' + profile], sql='\\set VERBOSITY verbose\n' + sql, env=self.pg_env(), limit=8)
            if code:
                return classify_error(code, err)
            facts = json.loads(out);self.details.append({'owner': owner, 'identity': identity, 'authority': facts})
            if facts['system_id'] != expected:
                return 'WRONG_CLUSTER_IDENTITY'
            if facts['superuser'] is not True:
                return 'INSUFFICIENT_EXISTING_OPERATOR_AUTHORITY'
            if owner != 'control' and (facts['history_present'] is not True or facts['tables_readable'] is not True):
                return 'OWNING_METADATA_UNVERIFIED'
        return 'AUTHORITY_OBSERVED_REQUIRES_TASK_1_1_REVIEW'

    def finish(self, mode, classification):
        payload = json.dumps({'classification': classification, 'details': self.details}, sort_keys=True).encode()
        if not (self.root / ('first-' + mode + '.json')).exists():
            self.write('first-' + mode + '.json', payload)
        self.write(mode + '.json', payload)
        return {'mode': mode, 'classification': classification, 'authority_pass': classification == 'AUTHORITY_OBSERVED_REQUIRES_TASK_1_1_REVIEW'}

    def export(self, index):
        if not any((self.root / name).exists() for name in ('readiness.json', 'authority.json')):
            return {'classification': 'EVIDENCE_NOT_CAPTURED'}
        records = {f.name: base64.b64encode(f.read_bytes()).decode() for f in sorted(self.root.iterdir()) if f.is_file()}
        raw = json.dumps(records, sort_keys=True, separators=(',', ':')).encode()
        if len(raw) > 65536:
            return {'classification': 'EVIDENCE_SIZE_STOP'}
        packed = gzip.compress(raw, mtime=0);encoded = base64.b64encode(packed).decode();chunks = [encoded[i:i + 1800] for i in range(0, len(encoded), 1800)]
        if not 0 <= index < len(chunks):
            return {'classification': 'INVALID_EVIDENCE_CHUNK'}
        return {'classification': 'PRIVATE_EVIDENCE_CHUNK', 'index': index, 'chunks': len(chunks), 'sha256': hashlib.sha256(raw).hexdigest(), 'data': chunks[index]}


def main():
    parser = argparse.ArgumentParser();parser.add_argument('--mode', choices=('readiness', 'authority', 'export'), required=True);parser.add_argument('--nonce', required=True);parser.add_argument('--budget', type=int, default=40);parser.add_argument('--chunk', type=int, default=0);args = parser.parse_args()
    probe = Probe(args.nonce, args.budget)
    if args.mode == 'export':
        print('M103_PRIVATE=' + json.dumps(probe.export(args.chunk), separators=(',', ':')));return
    try:
        result = probe.finish(args.mode, getattr(probe, args.mode)())
    except Exception as e:
        probe.details.append({'private_exception_type': type(e).__name__, 'private_exception': str(e)})
        result = probe.finish(args.mode, 'DIAGNOSTIC_UNVERIFIED_' + type(e).__name__.upper())
    print('M103_DIAG=' + json.dumps(result, separators=(',', ':')))


if __name__ == '__main__':
    main()
