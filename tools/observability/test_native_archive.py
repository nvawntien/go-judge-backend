"""Small deterministic archives exercise the actual reusable verifier, no Docker."""
import ast
import gzip
import hashlib
import io
import json
import tarfile
import tempfile
import unittest
from pathlib import Path
from unittest.mock import patch
import native_archive as archive

BINARY = b'small deterministic fixture executable'
BINARY_SHA = hashlib.sha256(BINARY).hexdigest()


def historical_reader(path):
    """Execute the exact failed archive With node, without importing its owner."""
    source = Path(__file__).resolve().parents[2]/'docs/evidence/m0-14-phase-c-attempt/execution-owner.py.txt'
    tree = ast.parse(source.read_text())
    build = next(n for n in ast.walk(tree) if isinstance(n, ast.FunctionDef) and n.name == 'build')
    block = next(n for n in ast.walk(build) if isinstance(n, ast.With) and ast.unparse(n.items[0].context_expr) == 'tarfile.open(archive)')
    environment = dict(archive=path, tarfile=tarfile, json=json, io=io, hashlib=hashlib, found=[])
    exec(compile(ast.fix_missing_locations(ast.Module(body=[block], type_ignores=[])), str(source), 'exec'), environment)
    return environment['found']


class Fixture:
    def __init__(self):
        self.blobs = {}

    def blob(self, media, data):
        ident = archive.digest(data)
        self.blobs[ident] = data
        return dict(mediaType=media, digest=ident, size=len(data))

    def document(self, media, value):
        return self.blob(media, json.dumps(value, sort_keys=True).encode())

    def image(self, *, platform='amd64', mode=0o755, member_type=tarfile.REGTYPE, duplicate=False, extra=False, docker=False, labels=None):
        output = io.BytesIO()
        with tarfile.open(fileobj=output, mode='w') as layer:
            for index in range(2 if duplicate or extra else 1):
                member = tarfile.TarInfo('fixture' if not extra or index == 0 else 'extra')
                member.mode = mode; member.type = member_type
                member.size = len(BINARY) if member_type == tarfile.REGTYPE else 0
                member.linkname = 'elsewhere' if member_type == tarfile.SYMTYPE else ''
                layer.addfile(member, io.BytesIO(BINARY) if member.size else None)
        raw = output.getvalue()
        layer = self.blob(archive.DOCKER+'image.rootfs.diff.tar.gzip' if docker else archive.OCI+'image.layer.v1.tar+gzip', gzip.compress(raw, mtime=0))
        config = self.document(archive.DOCKER+'container.image.v1+json' if docker else archive.OCI+'image.config.v1+json',
                               dict(os='linux', architecture=platform, config=dict(Entrypoint=['/fixture'],Labels=labels or {}), rootfs=dict(type='layers', diff_ids=[archive.digest(raw)])))
        media = archive.DOCKER+'distribution.manifest.v2+json' if docker else archive.OCI+'image.manifest.v1+json'
        manifest = self.document(media, dict(schemaVersion=2, mediaType=media, config=config, layers=[layer]))
        manifest['platform'] = dict(os='linux', architecture=platform)
        return manifest

    def attestation(self, subject):
        config = self.document(archive.EMPTY, {})
        payload = self.document(archive.ATTESTATION, dict(_type='https://in-toto.io/Statement/v0.1', subject=[], predicateType='fixture', predicate={}))
        media = archive.OCI+'image.manifest.v1+json'
        result = self.document(media, dict(schemaVersion=2, mediaType=media, artifactType=archive.ATTESTATION, config=config, layers=[payload], subject=subject))
        result['platform'] = dict(os='unknown', architecture='unknown')
        return result

    def index(self, rows, docker=False):
        media = archive.DOCKER+'distribution.manifest.list.v2+json' if docker else archive.OCI+'image.index.v1+json'
        return self.document(media, dict(schemaVersion=2, mediaType=media, manifests=rows))

    def write(self, path, row, *, duplicate=False, unsafe=False, expected_tag=archive.TAG, aliases=None):
        row = dict(row, annotations={'io.containerd.image.name': expected_tag,'org.opencontainers.image.ref.name':expected_tag.rsplit(':',1)[1]})
        root = dict(schemaVersion=2, mediaType=archive.OCI+'image.index.v1+json', manifests=[row])
        values = {'index.json': json.dumps(root).encode(), 'oci-layout': b'{"imageLayoutVersion":"1.0.0"}'}
        values.update({'blobs/sha256/'+key.split(':')[1]: value for key, value in self.blobs.items()})
        if aliases is not None:
            image=json.loads(self.blobs[row['digest']])
            if 'layers' not in image:image=json.loads(self.blobs[image['manifests'][0]['digest']])
            values['manifest.json']=json.dumps([dict(Config='blobs/sha256/'+image['config']['digest'].split(':')[1],Layers=['blobs/sha256/'+v['digest'].split(':')[1] for v in image['layers']],RepoTags=aliases)]).encode()
        with tarfile.open(path, 'w') as stream:
            for name, data in values.items():
                member = tarfile.TarInfo(name); member.size = len(data); stream.addfile(member, io.BytesIO(data))
            if duplicate or unsafe:
                member = tarfile.TarInfo('index.json' if duplicate else '../outside'); member.size = 0
                stream.addfile(member, io.BytesIO())


class Archives(unittest.TestCase):
    def verify(self, fixture, row, *, expected=BINARY_SHA, **options):
        with tempfile.TemporaryDirectory() as directory:
            path = Path(directory)/'fixture.tar'; fixture.write(path, row, **options)
            return archive.verify_archive(path, expected)

    def test_direct_manifest_and_docker_equivalent(self):
        for docker in (False, True):
            f = Fixture(); row = f.image(docker=docker)
            result = self.verify(f, f.index([row], docker=True) if docker else row)
            self.assertEqual(result['selected_manifest_digest'], row['digest']); self.assertEqual(result['embedded_executable_sha256'], BINARY_SHA)

    def test_nested_index_and_attestation_in_either_order_old_reader_fails(self):
        for first in (False, True):
            f = Fixture(); image = f.image(); attestation = f.attestation(image)
            row = f.index([attestation, image] if first else [image, attestation])
            with tempfile.TemporaryDirectory() as directory:
                path = Path(directory)/'fixture.tar'; f.write(path, row)
                with self.assertRaisesRegex(KeyError, 'layers'): historical_reader(path)
                value = archive.verify_archive(path, BINARY_SHA)
                self.assertEqual(value['selected_manifest_digest'], image['digest']); self.assertEqual(value['attestation_digests'], [attestation['digest']])

    def test_missing_or_ambiguous_runnable_platform(self):
        for ambiguous in (False, True):
            f = Fixture(); image = f.image(platform='amd64' if ambiguous else 'arm64')
            row = f.index([image, image] if ambiguous else [image])
            with self.assertRaisesRegex(ValueError, 'Exactly one runnable'): self.verify(f, row)

    def test_digest_size_missing_media_and_external_url(self):
        for failure in ('digest', 'size', 'missing', 'media', 'url'):
            with self.subTest(failure=failure):
                f = Fixture(); image = f.image()
                if failure == 'digest': f.blobs[image['digest']] += b'corrupt'
                if failure == 'size': image['size'] += 1
                if failure == 'missing': del f.blobs[image['digest']]
                if failure == 'media': image['mediaType'] = 'unsupported'
                if failure == 'url': image['urls'] = ['https://example.invalid/never-follow']
                with self.assertRaises(ValueError): self.verify(f, image)

    def test_descriptor_syntax_and_json_structure(self):
        f = Fixture(); image = f.image(); image['digest'] = 'sha256:invalid'
        with self.assertRaisesRegex(ValueError, 'digest'): self.verify(f, image)
        f = Fixture(); image = f.document(archive.OCI+'image.manifest.v1+json', {'schemaVersion': 1})
        with self.assertRaisesRegex(ValueError, 'structure'): self.verify(f, image)

    def test_deep_graph_and_descriptor_count(self):
        f = Fixture(); image = f.image()
        for _ in range(archive.MAX_DEPTH+1): image = f.index([image])
        with self.assertRaisesRegex(ValueError, 'depth'): self.verify(f, image)
        f = Fixture(); image = f.image()
        with self.assertRaisesRegex(ValueError, 'count'): self.verify(f, f.index([image]*(archive.MAX_DESCRIPTORS+1)))

    def test_cycle_guard_before_recursive_resolution(self):
        # A SHA256-consistent self-cycle is infeasible to construct. Exercise the
        # active-path guard using a real valid graph and an already active root.
        f = Fixture(); image = f.image()
        with tempfile.TemporaryDirectory() as directory:
            path = Path(directory)/'fixture.tar'; f.write(path, image)
            with tarfile.open(path) as stream:
                graph = archive.Graph(stream); graph.active.add(image['digest'])
                with self.assertRaisesRegex(ValueError, 'cycle'): graph.resolve(image)

    def test_duplicate_and_unsafe_archive_members(self):
        for options in ({'duplicate': True}, {'unsafe': True}):
            f = Fixture(); image = f.image()
            with self.assertRaises(ValueError): self.verify(f, image, **options)

    def test_executable_type_permissions_duplicate_extra_and_hash(self):
        for options in ({'mode': 0o644}, {'member_type': tarfile.SYMTYPE}, {'duplicate': True}, {'extra': True}):
            f = Fixture(); image = f.image(**options)
            with self.assertRaises(ValueError): self.verify(f, image)
        f = Fixture(); image = f.image()
        with self.assertRaisesRegex(ValueError, 'hash differs'): self.verify(f, image, expected='0'*64)

    def test_config_platform_must_match_selected_descriptor(self):
        f = Fixture(); image = f.image(); image['platform']['architecture'] = 'arm64'
        with self.assertRaisesRegex(ValueError, 'platform mismatch'): self.verify(f, image)

    def test_preflight_uses_same_resolver_and_root_identity(self):
        import native_preflight
        f = Fixture(); image = f.index([f.image()])
        with tempfile.TemporaryDirectory() as directory:
            path = Path(directory)/'fixture.tar'; f.write(path, image)
            self.assertEqual(native_preflight.archive_image(path), archive.verify_archive(path)['root_digest'])


if __name__ == '__main__': unittest.main()
