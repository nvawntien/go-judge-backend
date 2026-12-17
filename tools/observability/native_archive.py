"""Bounded, read-only scratch OCI graph and executable verification.

No extraction, external URL resolution, Docker operation or executable invocation.
The root descriptor identity remains the identity returned by archive_image.
"""
import gzip
import hashlib
import io
import json
import re
import tarfile
from pathlib import Path, PurePosixPath

TAG = 'offline.invalid/astracode/observability-load:fixture'
OCI = 'application/vnd.oci.'
DOCKER = 'application/vnd.docker.'
INDEX = {OCI+'image.index.v1+json', DOCKER+'distribution.manifest.list.v2+json'}
MANIFEST = {OCI+'image.manifest.v1+json', DOCKER+'distribution.manifest.v2+json'}
CONFIG = {OCI+'image.config.v1+json', DOCKER+'container.image.v1+json'}
EMPTY = OCI+'empty.v1+json'
LAYER = {OCI+'image.layer.v1.tar', OCI+'image.layer.v1.tar+gzip',
         DOCKER+'image.rootfs.diff.tar', DOCKER+'image.rootfs.diff.tar.gzip'}
ATTESTATION = 'application/vnd.in-toto+json'
DIGEST = re.compile(r'sha256:[0-9a-f]{64}\Z')
MAX_BYTES = 128*1024*1024
MAX_JSON = 1024*1024
MAX_MEMBERS = 512
MAX_DEPTH = 8
MAX_DESCRIPTORS = 128


def require(condition, message):
    if not condition:
        raise ValueError(message)


def digest(data):
    return 'sha256:'+hashlib.sha256(data).hexdigest()


def unique_pairs(pairs):
    value = {}
    for key, item in pairs:
        require(key not in value, 'Duplicate JSON key')
        value[key] = item
    return value


def document(data):
    require(len(data) <= MAX_JSON, 'JSON byte bound exceeded')
    value = json.loads(data, object_pairs_hook=unique_pairs)
    require(isinstance(value, dict), 'JSON object required')
    return value


def member_path(name):
    require(isinstance(name, str) and name and not name.startswith('/'), 'Unsafe archive path')
    path = PurePosixPath(name)
    require('..' not in path.parts and '\\' not in name and str(path) != '.', 'Unsafe archive path')
    return str(path)


class Graph:
    def __init__(self, stream, expected_tag=TAG):
        self.stream = stream
        self.expected_tag = expected_tag
        self.references = set()
        self.members = {}
        total = 0
        for member in stream:
            require(len(self.members) < MAX_MEMBERS, 'Archive member bound exceeded')
            name = member_path(member.name)
            require(name not in self.members, 'Duplicate archive member')
            require(member.isfile() or member.isdir(), 'Unexpected archive member type')
            require(member.isdir() or name in ('index.json','manifest.json','oci-layout') or name.startswith('blobs/sha256/'), 'Unsupported load metadata/member')
            total += member.size
            require(total <= MAX_BYTES, 'Archive byte bound exceeded')
            self.members[name] = member
        self.blobs = {}
        for name, member in self.members.items():
            if name.startswith('blobs/') and member.isfile():
                require(re.fullmatch(r'blobs/sha256/[0-9a-f]{64}', name), 'Invalid blob path')
                data = stream.extractfile(member).read()
                require(digest(data) == 'sha256:'+name.rsplit('/', 1)[1], 'Blob digest mismatch')
                self.blobs[digest(data)] = data
        self.count = 0
        self.verified = {}
        self.manifests = []
        self.attestations = []
        self.active = set()

    def read(self, name):
        require(name in self.members and self.members[name].isfile(), 'Missing archive member: '+name)
        return self.stream.extractfile(self.members[name]).read()

    def descriptor(self, row, allowed):
        require(isinstance(row, dict), 'Descriptor object required')
        self.annotations(row)
        require(not row.get('urls'), 'External descriptor URLs refused')
        media, ident, size = row.get('mediaType'), row.get('digest'), row.get('size')
        require(media in allowed, 'Unsupported descriptor media type')
        require(isinstance(ident, str) and DIGEST.fullmatch(ident), 'Invalid descriptor digest')
        require(type(size) is int and 0 <= size <= MAX_BYTES, 'Invalid descriptor size')
        require(ident in self.blobs, 'Missing referenced blob')
        data = self.blobs[ident]
        require(len(data) == size, 'Descriptor size mismatch')
        require(digest(data) == ident, 'Descriptor digest mismatch')
        signature = (media, size)
        require(ident not in self.verified or self.verified[ident] == signature, 'Ambiguous descriptor identity')
        self.verified[ident] = signature
        self.count += 1
        require(self.count <= MAX_DESCRIPTORS, 'Descriptor count bound exceeded')
        return data

    def annotations(self, value):
        annotations=value.get('annotations',{})
        require(isinstance(annotations,dict),'Annotations object required')
        for key in ('io.containerd.image.name','org.opencontainers.image.ref.name'):
            if key not in annotations:continue
            name=annotations[key]
            require(name==self.expected_tag or key=='org.opencontainers.image.ref.name' and name==self.expected_tag.rsplit(':',1)[1], 'Unexpected archive tag alias')
            self.references.add(self.expected_tag)

    def resolve(self, row, depth=0, *, selectable=True):
        require(depth <= MAX_DEPTH, 'Descriptor depth bound exceeded')
        ident = row.get('digest') if isinstance(row, dict) else None
        require(ident not in self.active, 'Descriptor cycle refused')
        data = self.descriptor(row, INDEX | MANIFEST)
        self.active.add(ident)
        try:
            value = document(data)
            self.annotations(value)
            require(value.get('schemaVersion') == 2 and value.get('mediaType') == row['mediaType'], 'Descriptor JSON structure mismatch')
            if row['mediaType'] in INDEX:
                children = value.get('manifests')
                require(isinstance(children, list) and children, 'Nonempty index required')
                require(len(children) <= MAX_DESCRIPTORS, 'Descriptor count bound exceeded')
                for child in children:
                    self.resolve(child, depth+1, selectable=selectable)
                return
            config_row, layers = value.get('config'), value.get('layers')
            require(isinstance(config_row, dict) and isinstance(layers, list) and layers, 'Manifest config/layers required')
            annotations = row.get('annotations', {})
            require(isinstance(annotations, dict), 'Descriptor annotations object required')
            attestation = (value.get('artifactType') == ATTESTATION or
                           annotations.get('vnd.docker.reference.type') == 'attestation-manifest')
            require(not value.get('artifactType') or attestation, 'Unsupported artifact type')
            config = document(self.descriptor(config_row, {EMPTY} | CONFIG if attestation else CONFIG))
            for layer in layers:
                payload = self.descriptor(layer, {ATTESTATION} if attestation else LAYER)
                if attestation:
                    statement = document(payload)
                    require(isinstance(statement.get('_type'), str) and isinstance(statement.get('subject'), list)
                            and isinstance(statement.get('predicateType'), str) and isinstance(statement.get('predicate'), dict),
                            'Invalid attestation statement')
            if 'subject' in value:
                require(attestation, 'Unexpected runnable subject')
                # A subject is a referenced image, never an additional runnable candidate.
                self.resolve(value['subject'], depth+1, selectable=False)
            if attestation:
                self.attestations.append(ident)
                return
            platform = row.get('platform')
            if platform is not None:
                require(isinstance(platform, dict) and platform.get('os') == config.get('os')
                        and platform.get('architecture') == config.get('architecture'), 'Manifest/config platform mismatch')
            if selectable and config.get('os') == 'linux' and config.get('architecture') == 'amd64':
                self.manifests.append((row, value, config))
        finally:
            self.active.remove(ident)

    def executable(self, manifest, config, expected):
        require(len(manifest['layers']) == 1, 'Scratch image requires exactly one filesystem layer')
        require(config.get('config', {}).get('Entrypoint') == ['/fixture'], 'Scratch entrypoint differs')
        layer = manifest['layers'][0]
        data = self.blobs[layer['digest']]
        if layer['mediaType'].endswith(('+gzip', '.gzip')):
            with gzip.GzipFile(fileobj=io.BytesIO(data)) as compressed:
                data = compressed.read(MAX_BYTES+1)
        require(len(data) <= MAX_BYTES, 'Expanded layer byte bound exceeded')
        require(config.get('rootfs') == {'type': 'layers', 'diff_ids': [digest(data)]}, 'Filesystem diff identity differs')
        with tarfile.open(fileobj=io.BytesIO(data), mode='r:') as content:
            members = []
            for item in content:
                require(len(members) < MAX_MEMBERS, 'Layer member bound exceeded')
                members.append(item)
            require(len(members) == 1 and member_path(members[0].name) == 'fixture', 'Unexpected scratch layer structure')
            item = members[0]
            require(item.isfile() and item.mode & 0o111 and item.size <= MAX_BYTES, 'Regular executable /fixture required')
            actual = hashlib.sha256(content.extractfile(item).read()).hexdigest()
            if expected is not None:
                require(actual == expected, 'Embedded executable hash differs')
            return actual


def verify_archive(archive, expected_binary_sha=None, *, expected_tag=TAG):
    """Return separate archive/graph/executable identities; never execute or load."""
    if expected_binary_sha is not None:
        require(re.fullmatch(r'[0-9a-f]{64}', expected_binary_sha), 'Invalid expected binary hash')
    archive = Path(archive)
    require(isinstance(expected_tag,str) and re.fullmatch(r'offline\.invalid/astracode/observability-load:[a-z0-9][a-z0-9-]{0,100}',expected_tag),'Scoped fixture reference required')
    require(archive.stat().st_size <= MAX_BYTES, 'Archive byte bound exceeded')
    with tarfile.open(archive) as stream:
        graph = Graph(stream,expected_tag)
        require(document(graph.read('oci-layout')).get('imageLayoutVersion') == '1.0.0', 'Unsupported OCI layout')
        root = document(graph.read('index.json'))
        graph.annotations(root)
        require(root.get('schemaVersion') == 2 and root.get('mediaType') in INDEX, 'Top-level index required')
        rows = root.get('manifests')
        require(isinstance(rows, list) and len(rows) == 1, 'Exactly one root image descriptor required')
        require(rows[0].get('annotations', {}).get('io.containerd.image.name') == expected_tag, 'Expected fixture tag required')
        graph.resolve(rows[0])
        require(len(graph.manifests) == 1, 'Exactly one runnable linux/amd64 manifest required')
        row, manifest, config = graph.manifests[0]
        if 'manifest.json' in graph.members:
            legacy_bytes=graph.read('manifest.json');require(len(legacy_bytes)<=MAX_JSON,'JSON byte bound exceeded')
            legacy=json.loads(legacy_bytes,object_pairs_hook=unique_pairs)
            require(isinstance(legacy,list) and len(legacy)==1 and isinstance(legacy[0],dict),'One Docker load manifest required')
            legacy=legacy[0];aliases=legacy.get('RepoTags',[])
            require(isinstance(aliases,list) and all(tag==expected_tag for tag in aliases),'Unexpected archive tag alias')
            require(legacy.get('Config')=='blobs/sha256/'+manifest['config']['digest'].split(':')[1] and legacy.get('Layers')==['blobs/sha256/'+v['digest'].split(':')[1] for v in manifest['layers']],'Docker load manifest identity differs')
            graph.references.update(aliases)
        embedded = graph.executable(manifest, config, expected_binary_sha)
        return dict(archive_sha256=hashlib.sha256(archive.read_bytes()).hexdigest(),
                    root_digest=rows[0]['digest'], selected_manifest_digest=row['digest'],
                    config_digest=manifest['config']['digest'], layer_digests=[v['digest'] for v in manifest['layers']],
                    attestation_digests=sorted(set(graph.attestations)), embedded_executable_sha256=embedded,
                    loadable_references=sorted(graph.references),expected_reference=expected_tag,
                    platform={'os': 'linux', 'architecture': 'amd64'},
                    verified_blobs=[dict(digest=k, media_type=v[0], bytes=v[1]) for k, v in sorted(graph.verified.items())],
                    docker_image_identity=None, docker_identity_status='NOT LOADED; separately authorized runtime required')
