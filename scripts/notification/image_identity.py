#!/usr/bin/env python3
"""Verify the pinned PostgreSQL graph without assuming Docker's Id representation.

This module is pure/offline. Callers supply raw public reference bytes and an
actual inspect observation; it never pulls images or alters the observation.
"""
import argparse
import hashlib
import json
from pathlib import Path

INDEX = 'sha256:8a8d55343d6fc456cb183453e3094ff140b984157b36b48f817dd581654f2aec'
MANIFEST = 'sha256:96c1413ba7871a0f3480034a41aca641f0ad1f724eb50f5d8ed668a51b9b22ad'
CONFIG = 'sha256:555a3df232f5944f0ba21fe76ed49c731e34fd8510325d0c4cb41d3c965685fe'
INDEX_MEDIA = 'application/vnd.oci.image.index.v1+json'
MANIFEST_MEDIA = 'application/vnd.oci.image.manifest.v1+json'
CONFIG_MEDIA = 'application/vnd.oci.image.config.v1+json'


class IdentityError(ValueError):
    """A fixed, privacy-safe rejection category; never include supplied values."""


def _require(condition, category):
    if not condition:
        raise IdentityError(category)


def _json_bytes(raw, digest, size):
    _require(isinstance(raw, bytes) and len(raw) == size, 'reference_size_mismatch')
    _require('sha256:' + hashlib.sha256(raw).hexdigest() == digest, 'reference_digest_mismatch')
    try:
        result = json.loads(raw)
    except (ValueError, UnicodeError):
        raise IdentityError('reference_json_invalid') from None
    _require(isinstance(result, dict), 'reference_shape_invalid')
    return result


def verify_image(inspect, index_bytes, manifest_bytes, config_bytes):
    """Return verified identities while preserving the daemon's observed Id."""
    index = _json_bytes(index_bytes, INDEX, 9019)
    manifest = _json_bytes(manifest_bytes, MANIFEST, 2674)
    config = _json_bytes(config_bytes, CONFIG, 7759)
    _require(index.get('schemaVersion') == 2 and index.get('mediaType') == INDEX_MEDIA,
             'index_schema_invalid')
    _require(isinstance(index.get('manifests'), list), 'index_descriptors_invalid')
    _require(all(isinstance(item, dict) and isinstance(item.get('platform'), dict)
                 for item in index['manifests']), 'index_descriptor_invalid')
    selected = [item for item in index['manifests'] if isinstance(item, dict)
                and item.get('platform', {}).get('os') == 'linux'
                and item.get('platform', {}).get('architecture') == 'amd64']
    _require(len(selected) == 1, 'platform_selection_not_unique')
    descriptor = selected[0]
    _require(descriptor.get('digest') == MANIFEST and type(descriptor.get('size')) is int and descriptor.get('size') == len(manifest_bytes)
             and descriptor.get('mediaType') == MANIFEST_MEDIA, 'platform_manifest_mismatch')
    _require(manifest.get('schemaVersion') == 2 and manifest.get('mediaType') == MANIFEST_MEDIA,
             'manifest_schema_invalid')
    descriptor = manifest.get('config', {})
    _require(isinstance(descriptor, dict), 'manifest_config_invalid')
    _require(descriptor.get('digest') == CONFIG and type(descriptor.get('size')) is int and descriptor.get('size') == len(config_bytes)
             and descriptor.get('mediaType') == CONFIG_MEDIA, 'manifest_config_mismatch')
    _require(config.get('os') == 'linux' and config.get('architecture') == 'amd64',
             'config_platform_mismatch')
    _require(isinstance(inspect, dict), 'inspect_shape_invalid')
    _require(inspect.get('Os') == 'linux' and inspect.get('Architecture') == 'amd64',
             'observed_platform_mismatch')
    rootfs = config.get('rootfs', {})
    _require(isinstance(rootfs, dict) and isinstance(manifest.get('layers'), list)
             and rootfs.get('type') == 'layers' and isinstance(rootfs.get('diff_ids'), list)
             and len(rootfs['diff_ids']) == len(manifest.get('layers', [])), 'config_rootfs_invalid')
    observed_rootfs = inspect.get('RootFS', {})
    _require(isinstance(observed_rootfs, dict), 'observed_rootfs_invalid')
    _require(observed_rootfs.get('Type') == rootfs['type']
             and observed_rootfs.get('Layers') == rootfs['diff_ids'], 'observed_rootfs_mismatch')
    # Docker may omit null Config keys; meaningful fields must remain identical.
    expected_config = config.get('config')
    observed_config = inspect.get('Config')
    _require(isinstance(expected_config, dict) and isinstance(observed_config, dict),
             'observed_config_missing')
    # Python equality treats True and 1 alike; JSON types are part of image identity.
    # Only null fields declared in the actual config may be omitted by Docker.
    _require(set(observed_config) <= set(expected_config)
             and json.dumps({key: value for key, value in observed_config.items() if value is not None}, sort_keys=True)
             == json.dumps({key: value for key, value in expected_config.items() if value is not None}, sort_keys=True),
             'observed_config_mismatch')
    digests = inspect.get('RepoDigests')
    _require(isinstance(digests, list) and any(value in (
        'postgres@' + INDEX, 'docker.io/library/postgres@' + INDEX) for value in digests),
        'observed_repository_digest_missing')
    observed_id = inspect.get('Id')
    observed_descriptor = inspect.get('Descriptor')
    if observed_id == INDEX:
        _require(isinstance(observed_descriptor, dict)
                 and observed_descriptor.get('digest') == INDEX
                 and observed_descriptor.get('mediaType') == INDEX_MEDIA
                 and type(observed_descriptor.get('size')) is int
                 and observed_descriptor.get('size') == len(index_bytes),
                 'observed_index_descriptor_mismatch')
        representation = 'index_backed'
    elif observed_id == CONFIG:
        _require(observed_descriptor is None or observed_descriptor == {},
                 'unsupported_classic_descriptor')
        representation = 'config_backed'
    else:
        raise IdentityError('unsupported_observed_identity')
    return {'observed_id': observed_id, 'representation': representation,
            'verified_index': INDEX, 'verified_manifest': MANIFEST, 'verified_config': CONFIG,
            'os': 'linux', 'architecture': 'amd64', 'rootfs_layers': len(rootfs['diff_ids'])}


def main():
    parser = argparse.ArgumentParser(description=__doc__)
    for name in ['inspect', 'index', 'manifest', 'config', 'output']:
        parser.add_argument('--' + name, required=True, type=Path)
    args = parser.parse_args()
    try:
        observation = json.loads(args.inspect.read_bytes())
        if isinstance(observation, list):
            _require(len(observation) == 1, 'inspect_count_invalid')
            observation = observation[0]
        proof = verify_image(observation, args.index.read_bytes(),
                             args.manifest.read_bytes(), args.config.read_bytes())
    except (OSError, ValueError, TypeError, KeyError, AttributeError) as error:
        category = str(error) if isinstance(error, IdentityError) else 'image_evidence_invalid'
        args.output.write_text(json.dumps({'result': 'rejected', 'category': category}) + '\n')
        raise SystemExit('Pinned image verification rejected: ' + category) from None
    args.output.write_text(json.dumps(proof, sort_keys=True) + '\n')
    print(json.dumps(proof, sort_keys=True))


if __name__ == '__main__':
    main()
