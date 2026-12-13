"""Offline format2 package/capability tests; no installer or protected host mutation."""

import copy
import io
import json
import subprocess
import sys
from pathlib import Path
import tarfile
import tempfile
import unittest
from unittest.mock import patch

import reader_capabilities as readers
import reader_package as package
from node_state import RecoveryRequired

ROOT = Path(__file__).resolve().parents[3]
SOURCE = 'a' * 40
HISTORICAL_PACKAGE = '79cd19a0d54d553c611828967086ac0fec611f8bdfeab2e4e1fd89fba90f585f'
HISTORICAL_SOURCE = '1a8bebcc5e8214e9a048244e06bdd44ccfe9d307'
V3 = 'application/vnd.astracode.release.v3+json'


class V3ReaderPackages(unittest.TestCase):
    def encode(self, format):
        return package.encode(SOURCE, lambda name: (ROOT / name).read_bytes(), format=format)

    def test_actual_archived_format1_package_decodes_without_rewriting_historical_bytes(self):
        raw = (ROOT / 'docs/evidence/m0-14-delivery-recovery/host-readers.tar').read_bytes()
        self.assertEqual(package.sha(raw), HISTORICAL_PACKAGE)
        manifest, files = package.decode(raw, HISTORICAL_PACKAGE, HISTORICAL_SOURCE)
        self.assertEqual(manifest['format'], 1)
        self.assertEqual(manifest['formats'], [
            'application/vnd.astracode.release.v1+json',
            'application/vnd.astracode.release.v2+json'])
        self.assertNotIn(V3, manifest['formats'])
        self.assertEqual(len(files), 50)
        self.assertNotIn('app/notification_smoke.py', files)
        self.assertEqual(package.sha(raw), HISTORICAL_PACKAGE)

    def test_format2_keeps_complete_historical_inventory_and_adds_owning_v3_files(self):
        raw = self.encode(2)
        manifest, files = package.decode(raw, package.sha(raw), SOURCE)
        required = {'app/release_profile.py', 'node/release_profile.py',
                    'app/notification_smoke.py', 'app/notification-bootstrap.sql',
                    'app/notification-catalog.sql'}
        self.assertEqual(set(files), set(package.inventory(1)) | required)
        self.assertEqual(manifest['format'], 2)
        self.assertEqual(manifest['formats'], package.FORMATS + [V3])
        self.assertEqual(raw, self.encode(2))
        for key in ('app/telemetry_runtime.py', 'app/telemetry_retire.py',
                    'app/operator_access.py', 'app/coordinator.py', 'app/policy.py'):
            self.assertIn(key, files)
        self.assertEqual(files['app/release_profile.py'], files['node/release_profile.py'])

    def test_current_source_default_emits_format2_and_explicit_format1_is_rejected(self):
        read = lambda name: (ROOT / name).read_bytes()
        raw = package.encode(SOURCE, read)
        manifest, _ = package.decode(raw, package.sha(raw), SOURCE)
        self.assertEqual(manifest['format'], 2)
        with self.assertRaises(ValueError):
            package.encode(SOURCE, read, format=1)

    def test_actual_default_and_historical_package_modules_import_in_isolated_processes(self):
        current = package.encode(SOURCE, lambda name: (ROOT / name).read_bytes())
        historical = (ROOT / 'docs/evidence/m0-14-delivery-recovery/host-readers.tar').read_bytes()
        self.assertEqual(package.sha(historical), HISTORICAL_PACKAGE)
        for label, raw, source, expected_format in (
            ('current-default', current, SOURCE, 2),
            ('actual-historical', historical, HISTORICAL_SOURCE, 1),
        ):
            manifest, files = package.decode(raw, package.sha(raw), source)
            self.assertEqual(manifest['format'], expected_format)
            with tempfile.TemporaryDirectory() as temporary:
                root = Path(temporary)
                # Only already-validated exact package entries are materialized;
                # no archive extraction or installer/real host path is involved.
                for name, content in files.items():
                    destination = root / name
                    destination.parent.mkdir(parents=True, exist_ok=True)
                    destination.write_bytes(content)
                for role in ('app', 'node'):
                    directory = root / role
                    modules = sorted(path.stem for path in directory.glob('*.py')
                                     if path.stem.isidentifier())
                    script = """
import importlib, json, pathlib, sys
root = pathlib.Path(sys.argv[1]).resolve()
sys.path.insert(0, str(root))
def prohibit_operations(event, args):
    if event in {'subprocess.Popen', 'os.system', 'socket.connect', 'socket.bind'}:
        raise RuntimeError('packaged import must not execute host/resource operations: ' + event)
sys.addaudithook(prohibit_operations)
names = json.loads(sys.argv[2])
for name in names:
    module = importlib.import_module(name)
    if pathlib.Path(module.__file__).resolve().parent != root:
        raise RuntimeError('module escaped isolated package: ' + name)
print(json.dumps(names))
"""
                    with self.subTest(package=label, role=role):
                        result = subprocess.run(
                            [sys.executable, '-I', '-S', '-B', '-c', script,
                             str(directory), json.dumps(modules)],
                            cwd=root, capture_output=True, text=True, timeout=20)
                        self.assertEqual(result.returncode, 0, result.stderr)
                        self.assertEqual(json.loads(result.stdout), modules)
                        self.assertEqual((directory / 'release_profile.py').exists(),
                                         expected_format == 2)

    def test_partial_tampered_or_relabelled_format2_manifest_cannot_decode(self):
        raw = self.encode(2)
        manifest, files = package.decode(raw, package.sha(raw), SOURCE)
        for mutation in ('missing_file', 'extra_file', 'missing_format', 'format1', 'changed_hash'):
            with self.subTest(mutation=mutation):
                changed = copy.deepcopy(manifest)
                if mutation == 'missing_file':
                    changed['files'].pop('node/release_profile.py')
                elif mutation == 'extra_file':
                    changed['files']['node/unapproved.py'] = 'b' * 64
                elif mutation == 'missing_format':
                    changed['formats'].remove(V3)
                elif mutation == 'format1':
                    changed.update(format=1, formats=package.FORMATS)
                else:
                    changed['files']['app/telemetry_retire.py'] = '0' * 64
                contents = dict(files, **{'manifest.json': package.canonical(changed)})
                output = io.BytesIO()
                with tarfile.open(fileobj=output, mode='w', format=tarfile.USTAR_FORMAT) as archive:
                    for name, content in sorted(contents.items()):
                        member = tarfile.TarInfo(name)
                        member.size, member.mode = len(content), 0o644
                        archive.addfile(member, io.BytesIO(content))
                bad = output.getvalue()
                with self.assertRaises(ValueError):
                    package.decode(bad, package.sha(bad), SOURCE)


class V3ReaderCapability(unittest.TestCase):
    def setUp(self):
        self.tmp = tempfile.TemporaryDirectory()
        self.addCleanup(self.tmp.cleanup)
        self.root = Path(self.tmp.name)

    def installation(self, format):
        # This read double isolates exact installed-byte validation from native
        # root ownership/permissions, which remain covered by their owning suite.
        if format == 1:
            # Use genuine historical source; current modules require format2.
            raw = (ROOT / 'docs/evidence/m0-14-delivery-recovery/host-readers.tar').read_bytes()
            source = HISTORICAL_SOURCE
            self.assertEqual(package.sha(raw), HISTORICAL_PACKAGE)
        else:
            raw = package.encode(SOURCE, lambda name: (ROOT / name).read_bytes(), format=format)
            source = SOURCE
        pin = package.sha(raw)
        manifest, files = package.decode(raw, pin, source)
        contents = {'etc/astracode/node-role': b'judge\n'}
        for name, content in files.items():
            if name.startswith('node/'):
                leaf = name.split('/')[1]
                contents[str(package.PREFIX / ('node-' + pin) / leaf)] = content
                contents[str(package.PREFIX / leaf)] = content
        contents[str(package.PREFIX / ('node-' + pin) / 'reader-package.json')] = package.canonical(manifest)
        for service in package.SERVICES['judge']:
            contents['etc/systemd/system/' + service + '.service.d/20-reader-maintenance.conf'] = package.GUARD.encode()
        value = dict(format=format, source=source, role='judge', package_sha256=pin,
                     formats=manifest['formats'], files=package.destinations(manifest, pin, 'judge'))
        contents[str(package.CAP)] = package.canonical(value)
        def read(path):
            return contents[str(path.relative_to(self.root))]
        return value, contents, read

    def test_complete_v3_capability_requires_format2_and_exact_current_files(self):
        expected, contents, read = self.installation(2)
        with patch('reader_package.protected', side_effect=read):
            self.assertEqual(readers.require_v3(root=self.root, role='judge'), expected)
            self.assertEqual(readers.require_v2(root=self.root, role='judge'), expected)
        expected, contents, read = self.installation(1)
        with patch('reader_package.protected', side_effect=read):
            self.assertEqual(readers.require_v2(root=self.root, role='judge'), expected)
            with self.assertRaises(RecoveryRequired):
                readers.require_v3(root=self.root, role='judge')

    def test_changed_capability_source_role_format_or_installed_bytes_rejects(self):
        for mutation in ('source', 'role', 'formats', 'package_sha256', 'file'):
            with self.subTest(mutation=mutation):
                value, contents, read = self.installation(2)
                if mutation == 'source':
                    value['source'] = 'b' * 40
                elif mutation == 'role':
                    value['role'] = 'app'
                elif mutation == 'formats':
                    value['formats'] = package.FORMATS
                elif mutation == 'package_sha256':
                    value['package_sha256'] = '0' * 64
                else:
                    contents[str(package.PREFIX / 'release_profile.py')] = b'changed after installation'
                contents[str(package.CAP)] = package.canonical(value)
                # A missing selected generation is a filesystem failure, not
                # authorization to fall back to a previously checked package.
                def checked_read(path):
                    try:
                        return read(path)
                    except KeyError as error:
                        raise FileNotFoundError(str(path)) from error
                with patch('reader_package.protected', side_effect=checked_read):
                    with self.assertRaises(RecoveryRequired):
                        readers.require_v3(root=self.root, role='judge')

    def test_pending_upgrade_denies_previously_valid_v3_capability(self):
        _, contents, read = self.installation(2)
        with patch('reader_package.protected', side_effect=read):
            readers.require_v3(root=self.root, role='judge')
            pending = self.root / package.PENDING
            pending.parent.mkdir(parents=True)
            pending.write_text('synthetic interrupted installation')
            with self.assertRaises(RecoveryRequired):
                readers.require_v3(root=self.root, role='judge')


if __name__ == '__main__':
    unittest.main()
