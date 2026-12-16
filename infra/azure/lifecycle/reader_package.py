"""Deterministic, exact-inventory host reader packages. No credentials or executables."""
import ast
import hashlib
import io
import json
from pathlib import Path
import re
import stat
import subprocess
import tarfile

FORMATS = ['application/vnd.astracode.release.v1+json', 'application/vnd.astracode.release.v2+json']
FORMATS_V3 = FORMATS + ['application/vnd.astracode.release.v3+json']
FORMATS_V4 = FORMATS_V3 + ['application/vnd.astracode.release.v4+json']
FORMATS_V5 = FORMATS_V4 + ['application/vnd.astracode.release.v5+json']
FORMATS_V6 = FORMATS_V5 + ['application/vnd.astracode.release.v6+json']
FORMATS_V7 = FORMATS_V6 + ['application/vnd.astracode.release.v7+json']
FORMATS_V8 = FORMATS_V7 + ['application/vnd.astracode.release.v8+json']
FORMATS_V9 = FORMATS_V8 + ['application/vnd.astracode.release.v9+json']
FORMATS_V10 = FORMATS_V9 + ['application/vnd.astracode.release.v10+json']
FORMATS_V11 = FORMATS_V10 + ['application/vnd.astracode.release.v11+json']
FORMATS_V12 = FORMATS_V11 + ['application/vnd.astracode.release.v12+json']
FORMATS_V13 = FORMATS_V12 + ['application/vnd.astracode.release.v13+json']
FORMATS_V14 = FORMATS_V13 + ['application/vnd.astracode.release.v14+json']
PACKAGE_FORMATS = {1: FORMATS, 2: FORMATS_V3, 3: FORMATS_V4, 4: FORMATS_V5, 5: FORMATS_V6, 6: FORMATS_V7, 7: FORMATS_V8, 8: FORMATS_V9, 9: FORMATS_V10, 10: FORMATS_V11, 11: FORMATS_V12, 12: FORMATS_V13, 13: FORMATS_V14}
APP_MODULES = '''activation activation_client activation_record app_rollout attempt_secret authority bootstrap_fixture configuration drain_work edge_lease host_services kube_rollout local_rpc migration_job node_state permits redis_acl release_catalog runtime_secrets smoke reader_capabilities reader_package reader_install telemetry_storage telemetry_runtime telemetry_retire operator_access observer_proxy'''.split()
NODE_MODULES = '''node_agent node_state permits configuration telemetry_storage observer_proxy reader_capabilities reader_package reader_install'''.split()
SQL_FILES = 'bootstrap-host.py bootstrap.sql catalog.sql coordinator.py drain-login.sql fencer-login.sql owner.sql runtime-login.sql'.split()
UNITS = ['astra-telemetry-storage.service', 'astra-telemetry-verifier.service']
PREFIX = Path('usr/local/libexec/astra')
CAP = Path('etc/astracode/reader-capabilities.json')
PENDING = Path('etc/astracode/reader-installation.pending')
SERVICES = {'app': ['astra-k3s', 'astra-node-permits', 'astra-activation', 'astra-poller', 'astra-telemetry-storage', 'astra-telemetry-verifier'],
            'judge': ['astra-k3s', 'astra-node-permits']}
GUARD = '[Unit]\nConditionPathExists=!/etc/astracode/reader-installation.pending\n'


def canonical(value):
    return json.dumps(value, sort_keys=True, separators=(',', ':')).encode()


def sha(raw):
    return hashlib.sha256(raw).hexdigest()


def inventory(format=1):
    if type(format) is not int or format not in PACKAGE_FORMATS:raise ValueError("unsupported reader package format")
    files = {'app/' + n + '.py': 'infra/azure/lifecycle/' + n + '.py' for n in APP_MODULES}
    files.update({'node/' + n + '.py': 'infra/azure/lifecycle/' + n + '.py' for n in NODE_MODULES})
    files.update({'app/' + n: 'infra/postgres/managed/' + n for n in SQL_FILES})
    files.update({'app/' + n + '.py': 'scripts/release/' + n + '.py' for n in ['policy', 'transport']})
    files['app/components.lock.json'] = 'tools/observability/components.lock.json'
    files.update({'units/' + n: 'infra/azure/lifecycle/' + n for n in UNITS})
    if format >= 2:
        files.update({'app/' + n + '.py': 'infra/azure/lifecycle/' + n + '.py' for n in ['release_profile','notification_smoke']})
        files['node/release_profile.py']='infra/azure/lifecycle/release_profile.py'
        files.update({'app/'+n:'infra/postgres/managed/'+n for n in ['notification-bootstrap.sql','notification-catalog.sql']})
    if format >= 3:
        files['app/contest-bootstrap.sql'] = 'infra/postgres/managed/contest-bootstrap.sql'
    if format >= 4:
        files['app/learning-bootstrap.sql'] = 'infra/postgres/managed/learning-bootstrap.sql'
    return files


def manifest_check(value):
    if (set(value) != {'format', 'source', 'formats', 'files'} or type(value['format']) is not int
            or value['format'] not in PACKAGE_FORMATS or not re.fullmatch('[a-f0-9]{40}', value['source'])
            or value['formats'] != PACKAGE_FORMATS[value['format']] or set(value['files']) != set(inventory(value['format']))
            or any(not isinstance(h, str) or not re.fullmatch('[a-f0-9]{64}', h) for h in value['files'].values())):
        raise ValueError('exact compatible reader package inventory required')
    return value


def encode(source, read, format=2):
    """Emit current format2 by default; explicit format1 accepts only compatible source.

    Historical format1 artifacts keep their exact inventory and decode path. New
    source that imports V3-only package modules cannot declare that older format.
    read(relative) is Git object access in the CLI; filesystem access in fixtures.
    """
    files = {name: read(relative) for name, relative in inventory(format).items()}
    if format >= 3:
        # An older source cannot acquire v4 capability by relabelling its manifest.
        for name in ('app/reader_capabilities.py', 'node/reader_capabilities.py'):
            tree = ast.parse(files[name])
            if not any(isinstance(n, ast.FunctionDef) and n.name == 'require_v4' for n in tree.body):
                raise ValueError('v4 readers missing from package source')
            if format >= 4 and not any(isinstance(n, ast.FunctionDef) and n.name == 'require_v5' for n in tree.body):
                raise ValueError('v5 readers missing from package source')
            if format >= 5 and not any(isinstance(n, ast.FunctionDef) and n.name == 'require_v6' for n in tree.body):
                raise ValueError('v6 readers missing from package source')
            if format >= 6 and not any(isinstance(n, ast.FunctionDef) and n.name == 'require_v7' for n in tree.body):
                raise ValueError('v7 readers missing from package source')
            if format >= 7 and not any(isinstance(n, ast.FunctionDef) and n.name == 'require_v8' for n in tree.body):
                raise ValueError('v8 readers missing from package source')
            if format >= 8 and not any(isinstance(n, ast.FunctionDef) and n.name == 'require_v9' for n in tree.body):
                raise ValueError('v9 readers missing from package source')
            if format >= 9 and not any(isinstance(n, ast.FunctionDef) and n.name == 'require_v10' for n in tree.body):
                raise ValueError('v10 readers missing from package source')
            if format >= 13 and not any(isinstance(n, ast.FunctionDef) and n.name == 'require_v14' for n in tree.body):
                raise ValueError('v14 readers missing from package source')
            if format >= 12 and not any(isinstance(n, ast.FunctionDef) and n.name == 'require_v13' for n in tree.body):
                raise ValueError('v13 readers missing from package source')
            if format >= 11 and not any(isinstance(n, ast.FunctionDef) and n.name == 'require_v12' for n in tree.body):
                raise ValueError('v12 readers missing from package source')
            if format >= 10 and not any(isinstance(n, ast.FunctionDef) and n.name == 'require_v11' for n in tree.body):
                raise ValueError('v11 readers missing from package source')
    if format == 1:
        for group in ('app','node'):
            unavailable = {Path(name).stem for name in inventory(2)
                           if name.startswith(group+'/') and name.endswith('.py')
                           and name not in inventory(1)}
            for name, raw in files.items():
                if not name.startswith(group+'/') or not name.endswith('.py'):
                    continue
                tree=ast.parse(raw,filename=name)
                for node in ast.walk(tree):
                    modules = ([alias.name for alias in node.names] if isinstance(node,ast.Import)
                               else [node.module or ''] if isinstance(node,ast.ImportFrom) else [])
                    if any(module.split('.')[0] in unavailable for module in modules):
                        raise ValueError('format1 reader source requires format2 dependencies')
    manifest = manifest_check(dict(format=format, source=source, formats=PACKAGE_FORMATS[format],
                                   files={name: sha(raw) for name, raw in files.items()}))
    files['manifest.json'] = canonical(manifest)
    output = io.BytesIO()
    with tarfile.open(fileobj=output, mode='w', format=tarfile.USTAR_FORMAT) as archive:
        for name, raw in sorted(files.items()):
            if len(raw) > 1024 * 1024:
                raise ValueError('oversized host reader file')
            member = tarfile.TarInfo(name); member.size = len(raw); member.mode = 0o644
            archive.addfile(member, io.BytesIO(raw))
    return output.getvalue()


def build(repo, source, format=2):
    if not re.fullmatch('[a-f0-9]{40}', source):
        raise ValueError('exact reviewed source SHA required')
    kind = subprocess.check_output(['git', '-C', str(repo), 'cat-file', '-t', source], text=True).strip()
    if kind != 'commit':
        raise ValueError('reader source is not a commit')
    return encode(source, lambda name: subprocess.check_output(['git', '-C', str(repo), 'show', source + ':' + name]), format=format)


def decode(raw, expected, source):
    if len(raw) > 4 * 1024 * 1024 or sha(raw) != expected:
        raise ValueError('host package hash differs from approved identity')
    files = {}
    with tarfile.open(fileobj=io.BytesIO(raw), mode='r:') as archive:
        for member in archive:
            if (member.name not in set(inventory(max(PACKAGE_FORMATS))) | {'manifest.json'} or member.name in files
                    or not member.isfile() or member.linkname or member.pax_headers
                    or member.mode != 0o644 or member.uid or member.gid or member.size > 1024 * 1024):
                raise ValueError('unsafe or unknown reader archive entry')
            files[member.name] = archive.extractfile(member).read()
    if 'manifest.json' not in files:raise ValueError('missing host package manifest')
    manifest = manifest_check(json.loads(files.pop('manifest.json')))
    if set(files) != set(inventory(manifest['format'])):raise ValueError('incomplete host package')
    if manifest['source'] != source or any(sha(files[name]) != h for name, h in manifest['files'].items()):
        raise ValueError('host package source or file bytes differ')
    return manifest, files


def safe(path):
    if any(p.is_symlink() for p in (path, *path.parents)):
        raise ValueError('reader path contains an unexpected symlink')
    return path


def protected(path):
    safe(path)
    info = path.stat()
    if (not stat.S_ISREG(info.st_mode) or info.st_uid != 0 or info.st_mode & 0o022
            or info.st_nlink != 1 or info.st_size > 1024 * 1024):
        raise ValueError('protected root-owned reader file required')
    return path.read_bytes()


def destinations(manifest, package, role):
    result = {}
    for name, h in manifest['files'].items():
        group, leaf = name.split('/')
        if group == 'node':
            result[str(PREFIX / ('node-' + package) / leaf)] = h
            result[str(PREFIX / leaf)] = h
        elif group == 'app' and role == 'app':
            result[str(PREFIX / ('app-' + package) / leaf)] = h
        elif group == 'units' and role == 'app':
            result['etc/systemd/system/' + leaf] = h
    result[str(PREFIX / ('node-' + package) / 'reader-package.json')] = sha(canonical(manifest))
    for service in SERVICES[role]:
        result['etc/systemd/system/' + service + '.service.d/20-reader-maintenance.conf'] = sha(GUARD.encode())
    return result


def capability(root=Path('/'), role=None):
    if (root / PENDING).exists() or (root / PENDING).is_symlink():
        raise ValueError('reader installation is incomplete; admission remains closed')
    actual_role = protected(root / 'etc/astracode/node-role').decode().strip()
    if actual_role not in SERVICES or (role is not None and role != actual_role):
        raise ValueError('host reader role differs')
    role = actual_role
    value = json.loads(protected(root / CAP))
    if (set(value) != {'format', 'source', 'role', 'package_sha256', 'formats', 'files'}
            or type(value['format']) is not int or value['format'] not in PACKAGE_FORMATS or value['role'] != role
            or value['formats'] != PACKAGE_FORMATS[value['format']] or not re.fullmatch('[a-f0-9]{64}', value['package_sha256'])):
        raise ValueError('compatible host reader capability required')
    package = value['package_sha256']
    manifest = manifest_check(json.loads(protected(root / PREFIX / ('node-' + package) / 'reader-package.json')))
    expected = destinations(manifest, package, role)
    if value['format'] != manifest['format'] or value['formats'] != manifest['formats'] or value['source'] != manifest['source'] or value['files'] != expected:
        raise ValueError('installed reader capability inventory differs')
    for name, h in expected.items():
        if sha(protected(root / name)) != h:
            raise ValueError('installed reader file hash differs')
    if role == 'app':
        selected = root / PREFIX / 'app'
        if not selected.is_symlink() or selected.resolve(strict=True) != root / PREFIX / ('app-' + package):
            raise ValueError('selected App package differs')
    return value
