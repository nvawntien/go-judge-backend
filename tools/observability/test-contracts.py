"""Check frozen Task 1.1 contracts without changing production release readers."""

import base64
import copy
import hashlib
import json
from pathlib import Path
import re
import sys
import unittest

sys.dont_write_bytecode = True
ROOT = Path(__file__).resolve().parent
sys.path.insert(0, str(ROOT.parents[1] / 'scripts' / 'release'))
import policy
from test_policy import fixture

CONTRACT = json.loads((ROOT / 'contract.json').read_text())
LOCK = json.loads((ROOT / 'components.lock.json').read_text())


def candidate_v2(payload):
    """Executable contract model, replaced by production integration in Task 5.1."""
    value = copy.deepcopy(payload)
    extra = set(CONTRACT['release']['v2_additional_images'])
    if set(value['images']) != policy.WORKLOADS | extra:
        raise ValueError('v2 image inventory differs')
    binding = value.pop('observability')
    if binding != {'plugin': LOCK['plugin'], 'grafana_base': LOCK['components']['grafana_base']['image']}:
        raise ValueError('plugin binding differs')
    for reference in value['images'].values():
        if not re.fullmatch(r'[a-z0-9./_-]+@sha256:[a-f0-9]{64}', reference):
            raise ValueError('mutable image reference')
    for name in extra:
        del value['images'][name]
    for config in value['environments'].values():
        if set(config['workloads']) != policy.APPLICATIONS | {'envoy', 'migrate'} | extra:
            raise ValueError('v2 configuration inventory differs')
        if set(config['files']) != {'auth-service', 'problem-service', 'submission-service', 'judge-worker', 'envoy'} | extra:
            raise ValueError('v2 files differ')
        if set(config['configmaps']) != set(config['files']):
            raise ValueError('v2 configmap inventory differs')
        if config['digest'] != policy.digest(policy.canonical(config['workloads'])):
            raise ValueError('v2 configuration digest differs')
        for name in extra:
            expected = policy.digest(policy.canonical({k: policy.digest(v.encode())[7:] for k, v in config['files'][name].items()}))
            if config['workloads'][name] != expected:
                raise ValueError('v2 configuration bytes differ')
            del config['workloads'][name]
            del config['files'][name]
            del config['configmaps'][name]
        config['digest'] = policy.digest(policy.canonical(config['workloads']))
    return policy.validate_payload(value)


def candidate_envelope(payload):
    candidate_v2(payload)
    raw = policy.canonical(payload)
    media_type = CONTRACT['release']['v2_media_type']
    manifest = policy.canonical({
        'schemaVersion': 2, 'mediaType': 'application/vnd.oci.image.manifest.v1+json',
        'artifactType': media_type,
        'config': {'mediaType': 'application/vnd.oci.empty.v1+json', 'digest': policy.digest(b'{}'), 'size': 2},
        'layers': [{'mediaType': media_type, 'digest': policy.digest(raw), 'size': len(raw)}],
    })
    return {'origin': payload['kind'], 'source': payload['source'], 'bundle': policy.digest(manifest),
            'manifest': base64.b64encode(manifest).decode(), 'payload': base64.b64encode(raw).decode()}


def verify_candidate_record(record):
    payload = json.loads(base64.b64decode(record['payload'], validate=True))
    if candidate_envelope(payload) != record:
        raise ValueError('v2 receipt, descriptor or payload differs')
    return payload


def v2_fixture():
    value = copy.deepcopy(fixture())
    value['environments']['s3'] = copy.deepcopy(value['environments']['s2'])
    for name in CONTRACT['release']['v2_additional_images']:
        value['images'][name] = 'ghcr.io/fixture/' + name + '@' + policy.digest(name.encode())
        for config in value['environments'].values():
            files = {'fixture.yaml': name}
            config['files'][name] = files
            config['configmaps'][name] = name + '-fixture'
            config['workloads'][name] = policy.digest(policy.canonical({k: policy.digest(v.encode())[7:] for k, v in files.items()}))
            config['digest'] = policy.digest(policy.canonical(config['workloads']))
    value['observability'] = {'plugin': copy.deepcopy(LOCK['plugin']), 'grafana_base': LOCK['components']['grafana_base']['image']}
    return value


class FrozenContracts(unittest.TestCase):
    def test_additive_producer_schema(self):
        path = ROOT.parents[1] / 'openspec/changes/observability-baseline/contracts/correlation-extension.schema.json'
        schema = json.loads(path.read_text())
        field = schema['properties']['correlation_id']
        self.assertEqual(field['type'], 'string')
        self.assertEqual(field['minLength'], 36)
        self.assertEqual(field['maxLength'], 36)
        self.assertTrue(schema['additionalProperties'])
        self.assertNotIn('correlation_id', schema.get('required', []))
        self.assertRegex('12345678-1234-4234-8234-123456789abc', field['pattern'])
        self.assertIsNone(re.fullmatch(field['pattern'], 'unsafe value'))

    def test_resources_and_storage(self):
        resources = CONTRACT['resources'].values()
        self.assertEqual(sum(v['cpu_request_m'] for v in resources), 350)
        self.assertEqual(sum(v['memory_request_mib'] for v in resources), 576)
        self.assertEqual(sum(v['cpu_limit_m'] for v in resources), 2000)
        self.assertEqual(sum(v['memory_limit_mib'] for v in resources), 1920)
        self.assertEqual(CONTRACT['storage']['image_bytes'], 4 * 1024**3)
        self.assertFalse(CONTRACT['storage']['fallback'])
        self.assertFalse(CONTRACT['storage']['reformat_existing'])
        self.assertEqual(CONTRACT['storage']['minimum_parent_free_after_bytes'], 8 * 1024**3)

    def test_bounded_metric_and_record_contract(self):
        forbidden = set(CONTRACT['metrics']['forbidden_labels'])
        for labels in CONTRACT['metrics']['families'].values():
            self.assertFalse(set(labels) & forbidden)
        self.assertNotIn('outcome', CONTRACT['metrics']['families']['astra_http_request_duration_seconds'])
        self.assertEqual(CONTRACT['log']['max_record_bytes'], 16384)
        self.assertEqual(CONTRACT['log']['managed_min_level'], 'info')
        self.assertIn('MarkPublished', CONTRACT['events']['outbox.message.published'])
        self.assertIn('commit', CONTRACT['events']['submission.verdict.persisted'])

    def test_pins_and_plugin(self):
        for component in LOCK['components'].values():
            self.assertRegex(component['image'], r'@sha256:[a-f0-9]{64}$')
            self.assertEqual(component['platform'], 'linux/amd64')
        self.assertEqual(LOCK['plugin']['version'], '0.35.0')
        self.assertRegex(LOCK['plugin']['sha256'], r'^[a-f0-9]{64}$')
        self.assertTrue(LOCK['plugin']['signature_required'])

    def test_legacy_wire_sources_frozen(self):
        source = json.loads((ROOT / 'fixtures' / 'source.json').read_text())
        for name, expected in source['sha256'].items():
            data = (ROOT / 'fixtures' / Path(name).name).read_bytes().replace(b'package fixtures', b'package judge', 1)
            self.assertEqual(hashlib.sha256(data).hexdigest(), expected)

    def test_strict_v1_roundtrip_and_v2_refusal(self):
        self.assertEqual(set(CONTRACT['release']['v1_exact_image_names']), policy.WORKLOADS)
        self.assertEqual(set(CONTRACT['release']['v1_exact_workload_configuration_names']), policy.APPLICATIONS | {'envoy', 'migrate'})
        original = fixture()
        record = policy.envelope(original)
        self.assertEqual(policy.verify_record(record), original)
        with self.assertRaises(policy.Refused):
            policy.envelope(v2_fixture())
        changed = copy.deepcopy(original)
        changed['images']['unexpected'] = next(iter(changed['images'].values()))
        with self.assertRaises(policy.Refused):
            policy.envelope(changed)

    def test_candidate_v2_and_v1_rollback(self):
        candidate_v2(v2_fixture())
        policy.verify_record(policy.envelope(fixture()))
        self.assertNotEqual(CONTRACT['release']['v1_media_type'], CONTRACT['release']['v2_media_type'])

    def test_v2_envelope_binding_and_mutation(self):
        value = v2_fixture()
        record = candidate_envelope(value)
        self.assertEqual(verify_candidate_record(record), value)
        self.assertEqual(candidate_envelope(value), record)
        with self.assertRaises(policy.Refused):
            policy.verify_record(record)
        for field in ['bundle', 'payload', 'manifest']:
            with self.subTest(field=field):
                changed = copy.deepcopy(record)
                if field == 'bundle':
                    changed[field] = 'sha256:' + '0' * 64
                else:
                    raw = json.loads(base64.b64decode(changed[field]))
                    if field == 'manifest':
                        raw['layers'][0]['mediaType'] = CONTRACT['release']['v1_media_type']
                    else:
                        raw['images']['grafana'] = 'ghcr.io/fixture/grafana@sha256:' + '0' * 64
                    changed[field] = base64.b64encode(policy.canonical(raw)).decode()
                with self.assertRaises(ValueError):
                    verify_candidate_record(changed)

    def test_candidate_v2_tampering(self):
        for change in ['missing_image', 'extra_image', 'plugin', 'config_bytes', 'config_digest', 'mutable_image']:
            with self.subTest(change=change):
                value = v2_fixture()
                if change == 'missing_image':
                    del value['images']['grafana']
                if change == 'extra_image':
                    value['images']['unknown'] = value['images']['grafana']
                if change == 'plugin':
                    value['observability']['plugin']['sha256'] = '0' * 64
                if change == 'config_bytes':
                    value['environments']['s2']['files']['grafana']['fixture.yaml'] = 'changed'
                if change == 'config_digest':
                    value['environments']['s2']['digest'] = 'sha256:' + '0' * 64
                if change == 'mutable_image':
                    value['images']['grafana'] = 'grafana/grafana:latest'
                with self.assertRaises((ValueError, policy.Refused)):
                    candidate_v2(value)


if __name__ == '__main__':
    unittest.main(verbosity=2)
