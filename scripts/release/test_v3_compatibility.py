"""Source-only V3 regression cases; synthetic records, no resource execution."""

import base64
import copy
import json
from types import SimpleNamespace
import unittest
from unittest.mock import patch

import importlib.util
from pathlib import Path
import policy

# Bind fixtures to the release suite even when lifecycle discovery has cached
# its own test_observability module in this process.
_observability_spec = importlib.util.spec_from_file_location(
    'v3_release_observability_fixture', Path(__file__).with_name('test_observability.py'))
_observability_fixture = importlib.util.module_from_spec(_observability_spec)
_observability_spec.loader.exec_module(_observability_fixture)
expanded = _observability_fixture.expanded
old_module = _observability_fixture.old_module
from test_policy import fixture
from release_catalog import Catalog
from node_state import RecoveryRequired


def combined(notification_version=2):
    """Add the fourth owner to the real monitoring V2 fixture, never relabel it."""
    payload = copy.deepcopy(expanded())
    payload['contract_version'] = 3
    payload['ci']['contract_version'] = 3
    payload['ci']['checks']['notification-contracts'] = 'success'
    payload['images']['notification-service'] = (
        'ghcr.io/fixture/notification-service@' + policy.digest(b'notification'))
    payload['versions']['notification'] = notification_version
    # expanded() retains the historical fixture's S2/S3 alias. Add only the
    # S2 workload while preserving the genuine monitoring-only S3 inventory.
    payload['environments']['s2'] = copy.deepcopy(payload['environments']['s2'])
    environment = payload['environments']['s2']
    environment['workloads']['notification-service'] = policy.digest(policy.canonical({}))
    environment['digest'] = policy.digest(policy.canonical(environment['workloads']))
    for number in range(1, notification_version + 1):
        name = f'notification/{number:05d}_fixture.sql'
        payload['migration_files'][name] = policy.digest(b'SELECT 1;')[7:]
        payload['migration_package'][name] = base64.b64encode(b'SELECT 1;').decode()
    payload['migration_package']['notification.version'] = base64.b64encode(f'{notification_version}\n'.encode()).decode()
    for number in range(notification_version + 1):
        payload['migration_package'][f'notification.{number}.catalog'] = (
            base64.b64encode(('a' * 64 + '\n').encode()).decode())
    return payload


class V3Compatibility(unittest.TestCase):
    def test_historical_v1_encoder_and_v2_missing_version_semantics(self):
        old = old_module('v3_regression_historical_v1', 'policy.py')
        self.assertEqual(old.envelope(fixture()), policy.envelope(fixture()))
        payload = expanded()
        self.assertNotIn('contract_version', payload)
        self.assertNotIn('contract_version', payload['ci'])
        record = policy.envelope(payload, policy.ARTIFACT_V2)
        self.assertEqual(policy.verify_record(record), payload)
        self.assertEqual(len(payload['images']), 17)
        self.assertEqual(set(payload['versions']), {'auth', 'problem', 'submission'})

    def test_v3_exact_inventory_roundtrip_and_environment_boundary(self):
        for kind in ('canonical', 'rehearsal'):
            with self.subTest(kind=kind):
                payload = combined()
                payload['kind'] = kind
                record = policy.envelope(payload, policy.ARTIFACT_V3)
                self.assertEqual(policy.verify_record(record), payload)
                manifest = json.loads(base64.b64decode(record['manifest']))
                self.assertEqual(manifest['schemaVersion'], 2)
                self.assertEqual(manifest['artifactType'], policy.ARTIFACT_V3)
                self.assertEqual(manifest['layers'][0]['mediaType'], policy.ARTIFACT_V3)
                self.assertEqual(len(payload['images']), 18)
                self.assertEqual(set(payload['versions']),
                                 {'auth', 'problem', 'submission', 'notification'})
                self.assertEqual(payload['versions']['notification'], 2)
                self.assertIn('notification-service', payload['environments']['s2']['workloads'])
                self.assertNotIn('notification-service', payload['environments']['s3']['workloads'])
                self.assertTrue(policy.OBSERVABILITY <= set(payload['images']))

    def test_schema5_preserves_exact_source_binding(self):
        mutations = {
            'ci_source': lambda p: p['ci'].update(source='b' * 40),
            'configuration_source': lambda p: p.update(configuration_revision='b' * 40),
            'merge_source': lambda p: p['merge'].update(source='b' * 40),
        }
        for name, mutate in mutations.items():
            payload = combined(5)
            mutate(payload)
            with self.subTest(name=name), self.assertRaises(ValueError):
                policy.envelope(payload, policy.ARTIFACT_V3)

    def test_v3_versions_are_explicit_exact_integers_in_both_locations(self):
        for location in ('payload', 'ci'):
            for number in (None, True, '3', 1, 2, 4):
                with self.subTest(location=location, number=number):
                    payload = combined()
                    target = payload if location == 'payload' else payload['ci']
                    if number is None:
                        target.pop('contract_version')
                    else:
                        target['contract_version'] = number
                    with self.assertRaises(ValueError):
                        policy.envelope(payload, policy.ARTIFACT_V3)

    def test_v3_missing_extra_and_changed_inventory_rejects(self):
        mutations = {
            'notification_image': lambda p: p['images'].pop('notification-service'),
            'monitoring_image': lambda p: p['images'].pop('prometheus'),
            'extra_image': lambda p: p['images'].update(extra=p['images']['website']),
            'fourth_owner': lambda p: p['versions'].pop('notification'),
            'extra_owner': lambda p: p['versions'].update(extra=1),
            'notification_schema': lambda p: p['versions'].update(notification=1),
            'contract_check': lambda p: p['ci']['checks'].pop('notification-contracts'),
            'failed_check': lambda p: p['ci']['checks'].update(go='failure'),
            'staging_workload': lambda p: p['environments']['s2']['workloads'].pop('notification-service'),
            'testing_workload': lambda p: p['environments']['s3']['workloads'].update(
                {'notification-service': policy.digest(policy.canonical({}))}),
            'migration_sql': lambda p: p['migration_files'].pop('notification/00002_fixture.sql'),
            'migration_prefix': lambda p: p['migration_package'].pop('notification.0.catalog'),
            'monitoring_lock': lambda p: p['observability']['plugin'].update(sha256='0' * 64),
        }
        for name, mutate in mutations.items():
            with self.subTest(name=name):
                payload = combined()
                mutate(payload)
                with self.assertRaises(ValueError):
                    policy.envelope(payload, policy.ARTIFACT_V3)

    def test_provisional_notification_only_v2_and_v3_downgrade_reject(self):
        for media in (policy.ARTIFACT, policy.ARTIFACT_V2):
            with self.subTest(media=media), self.assertRaises(ValueError):
                policy.envelope(combined(), media)
        payload = combined()
        for name in policy.OBSERVABILITY:
            payload['images'].pop(name)
        with self.assertRaises(ValueError):
            policy.envelope(payload, policy.ARTIFACT_V2)

    def test_descriptor_layer_disagreement_cannot_downgrade_v3(self):
        record = policy.envelope(combined(), policy.ARTIFACT_V3)
        for field in ('artifactType', 'layer'):
            candidate = copy.deepcopy(record)
            manifest = json.loads(base64.b64decode(candidate['manifest']))
            if field == 'artifactType':
                manifest['artifactType'] = policy.ARTIFACT_V2
            else:
                manifest['layers'][0]['mediaType'] = policy.ARTIFACT_V2
            raw = policy.canonical(manifest)
            candidate['manifest'] = base64.b64encode(raw).decode()
            candidate['bundle'] = policy.digest(raw)
            with self.subTest(field=field), self.assertRaises(ValueError):
                policy.verify_record(candidate)

    def test_executor_authority_is_not_granted_by_v3_or_reader_installation(self):
        payload = combined()
        record = policy.envelope(payload, policy.ARTIFACT_V3)
        control = SimpleNamespace(operation='synthetic', call=lambda *a, **kw: record)
        wrong_executor = policy.digest(b'not the approved privileged executor')
        # Even a mocked successful reader-capability lookup cannot change the
        # independently configured approved privileged executor identity.
        with patch('reader_capabilities.require_v3', return_value={}):
            catalog = Catalog(control, wrong_executor)
            with self.assertRaises(RecoveryRequired):
                catalog.verified_bundle(record['bundle'], 's2')
            self.assertEqual(catalog.cache, {})
            executor = payload['images']['go-judge'].partition('@')[2]
            accepted = Catalog(control, executor).verified_bundle(record['bundle'], 's2')
            self.assertEqual(accepted['versions'], payload['versions'])

    def test_v3_requires_current_capability_even_after_cached_selection(self):
        payload = combined()
        record = policy.envelope(payload, policy.ARTIFACT_V3)
        control = SimpleNamespace(operation='synthetic', call=lambda *a, **kw: record)
        catalog = Catalog(control, payload['images']['go-judge'].partition('@')[2])
        with patch('reader_capabilities.require_v3', side_effect=RecoveryRequired('not installed')):
            with self.assertRaises(RecoveryRequired):
                catalog.verified_bundle(record['bundle'], 's2')
        self.assertEqual(catalog.cache, {})
        with patch('reader_capabilities.require_v3', return_value={}):
            catalog.verified_bundle(record['bundle'], 's2')
        with patch('reader_capabilities.require_v3', side_effect=RecoveryRequired('interrupted install')):
            with self.assertRaises(RecoveryRequired):
                catalog.verified_bundle(record['bundle'], 's2')


if __name__ == '__main__':
    unittest.main()
