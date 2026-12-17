"""Offline synthetic diagnostic checks. No Azure, Kubernetes or PostgreSQL fixture."""
import base64
import copy
import gzip
import hashlib
import json
import os
from pathlib import Path
import sys
import tempfile
import time
import unittest
from unittest.mock import patch

from pg_connectivity_probe import Probe, classify_error, profile_binding, topology


class ClassificationTests(unittest.TestCase):
    def test_distinct_errors(self):
        cases = [(2, 'FATAL: 28P01: password authentication failed', 'AUTHENTICATION_FAILURE'), (3, 'ERROR: 42501: permission denied for function pg_control_system', 'SQL_AUTHORIZATION_FAILURE'), (2, 'FATAL: permission denied for database sample', 'DATABASE_ACCESS_REJECTED'), (2, 'could not translate host name example.invalid', 'DNS_FAILURE'), (2, 'Connection refused', 'TCP_REFUSED'), (2, 'timeout expired', 'CONNECT_TIMEOUT'), (2, 'FATAL: 57P03: database system is starting up', 'SERVER_NOT_READY'), (2, 'FATAL: 3D000: database sample does not exist', 'DATABASE_NOT_FOUND'), (2, 'FATAL: no pg_hba.conf entry', 'HBA_ACCESS_REJECTED'), (2, 'SSL error: certificate verify failed', 'TLS_OR_PROTOCOL_FAILURE'), (2, '', 'CONNECTION_FAILURE_UNCLASSIFIED'), (3, 'permission denied reading a client file', 'UNCLASSIFIED_FAILURE'), (124, '', 'CLIENT_OPERATION_TIMEOUT')]
        for code, error, expected in cases:
            with self.subTest(expected=expected):
                self.assertEqual(classify_error(code, error), expected)

    def test_server_readiness_is_not_authentication(self):
        for code, expected in enumerate(('SERVER_ACCEPTING', 'SERVER_NOT_READY', 'SERVER_NO_RESPONSE', 'INVALID_CLIENT_PARAMETERS')):
            self.assertEqual(classify_error(code, '', 'pg_isready'), expected)
        self.assertNotEqual(classify_error(0, '', 'pg_isready'), 'AUTHORITY_OBSERVED_REQUIRES_TASK_1_1_REVIEW')


class BindingAndTopologyTests(unittest.TestCase):
    def setUp(self):
        self.service = {'metadata': {'uid': 'service-fixture'}, 'spec': {'clusterIP': '192.0.2.10', 'ports': [{'port': 5432, 'targetPort': 5432}]}}
        self.section = {'host': '192.0.2.10', 'port': '5432', 'dbname': 'problem_db', 'user': 'fixture_bootstrap', 'password': 'synthetic-not-a-credential'}
        self.deployment = {'spec': {'replicas': 1}}
        self.pvc = {'status': {'phase': 'Bound'}}
        self.pods = {'items': [{'metadata': {'uid': 'pod-fixture'}, 'status': {'phase': 'Running', 'podIP': '192.0.2.11', 'conditions': [{'type': 'Ready', 'status': 'True'}]}}]}
        self.slices = {'items': [{'metadata': {'ownerReferences': [{'kind': 'Service', 'uid': 'service-fixture'}]}, 'endpoints': [{'conditions': {'ready': True}, 'targetRef': {'uid': 'pod-fixture'}, 'addresses': ['192.0.2.11']}]}]}

    def test_exact_owning_profile(self):
        self.assertEqual(profile_binding(self.section, 'problem', self.service), 'PROFILE_BOUND_SERVICE_IP')
        self.assertEqual(profile_binding(self.section, 'auth', self.service), 'PROFILE_DATABASE_MISMATCH')

    def test_unknown_target_and_missing_credentials_fail_closed(self):
        for field, value, expected in [('host', '127.0.0.1', 'PROFILE_TARGET_MISMATCH'), ('host', '192.0.2.99', 'PROFILE_TARGET_MISMATCH'), ('port', 'bad', 'PROFILE_TARGET_UNVERIFIED'), ('password', '', 'PROFILE_CREDENTIAL_BINDING_INCOMPLETE')]:
            section = dict(self.section);section[field] = value
            self.assertEqual(profile_binding(section, 'problem', self.service), expected)

    def test_libpq_target_overrides_fail_closed(self):
        self.assertEqual(profile_binding(dict(self.section, hostaddr='192.0.2.99'), 'problem', self.service), 'PROFILE_HOSTADDR_MISMATCH')
        self.assertEqual(profile_binding(dict(self.section, hostaddr='192.0.2.10'), 'problem', self.service), 'PROFILE_BOUND_SERVICE_IP')
        self.assertEqual(profile_binding(dict(self.section, hostaddr='192.0.2.10,192.0.2.99'), 'problem', self.service), 'PROFILE_HOSTADDR_UNVERIFIED')
        for key, value in [('service', 'other'), ('options', '-c default_transaction_read_only=off'), ('load_balance_hosts', 'random'), ('target_session_attrs', 'read-write')]:
            self.assertEqual(profile_binding(dict(self.section, **{key: value}), 'problem', self.service), 'UNSUPPORTED_LIBPQ_OVERRIDE')

    def test_service_dns_only(self):
        section = dict(self.section, host='postgres.astracode-app.svc.cluster.local')
        self.assertEqual(profile_binding(section, 'problem', self.service), 'PROFILE_BOUND_SERVICE_DNS')

    def test_complete_topology(self):
        self.assertEqual(topology(self.deployment, self.pvc, self.pods, self.slices, self.service), 'TOPOLOGY_READY')

    def test_intentional_zero_stops_without_readiness_wait(self):
        self.assertEqual(topology({'spec': {'replicas': 0}}, {}, {}, {}, {}), 'BACKING_INTENTIONALLY_QUIESCENT')

    def test_not_ready_pod_storage_and_endpoints_are_separate(self):
        self.assertEqual(topology(self.deployment, {'status': {'phase': 'Pending'}}, self.pods, self.slices, self.service), 'STORAGE_NOT_READY')
        self.assertEqual(topology(self.deployment, self.pvc, {'items': []}, self.slices, self.service), 'POSTGRES_POD_NOT_READY')
        self.assertEqual(topology(self.deployment, self.pvc, self.pods, {'items': []}, self.service), 'NO_READY_ENDPOINTS')

    def test_mismatched_service_or_pod_never_ready(self):
        slices = copy.deepcopy(self.slices);slices['items'][0]['metadata']['ownerReferences'][0]['uid'] = 'different'
        self.assertEqual(topology(self.deployment, self.pvc, self.pods, slices, self.service), 'ENDPOINT_SERVICE_IDENTITY_MISMATCH')
        slices = copy.deepcopy(self.slices);slices['items'][0]['endpoints'][0]['targetRef']['uid'] = 'different'
        self.assertEqual(topology(self.deployment, self.pvc, self.pods, slices, self.service), 'ENDPOINT_POD_IDENTITY_MISMATCH')


class PrivateEvidenceTests(unittest.TestCase):
    def test_detailed_stderr_private_summary_and_export_integrity(self):
        with tempfile.TemporaryDirectory() as temp:
            probe = object.__new__(Probe);probe.root = Path(temp);probe.deadline = time.monotonic() + 10;probe.details = []
            error = 'ERROR: 42501: synthetic permission denial\nDETAIL: synthetic diagnostic detail\n'
            code, out, err = probe.run('synthetic', [sys.executable, '-c', 'import sys;sys.stderr.write('+repr(error)+');sys.exit(3)'])
            self.assertEqual(err, error);self.assertEqual(code, 3)
            summary = probe.finish('authority', classify_error(code, err))
            self.assertNotIn('DETAIL', json.dumps(summary));self.assertNotIn('stderr', json.dumps(summary))
            first = probe.export(0);encoded = ''.join(probe.export(i)['data'] for i in range(first['chunks']))
            raw = gzip.decompress(base64.b64decode(encoded));self.assertEqual(hashlib.sha256(raw).hexdigest(), first['sha256'])
            files = json.loads(raw)
            self.assertTrue(any(base64.b64decode(value).decode() == error for key, value in files.items() if key.startswith('stderr-')))
            self.assertTrue(all(p.stat().st_mode & 0o077 == 0 for p in Path(temp).iterdir()))
            self.assertEqual(probe.export(-1)['classification'], 'INVALID_EVIDENCE_CHUNK')

    def test_nonroot_and_invalid_nonce_rejected_before_guest_access(self):
        with patch('pg_connectivity_probe.os.geteuid', return_value=1000):
            with self.assertRaises(ValueError):Probe('0' * 32, 40)
        with self.assertRaises(ValueError):Probe('../wrong', 40)
        with self.assertRaises(ValueError):Probe('0' * 32, 601)

    def test_uncaptured_evidence_is_not_a_valid_receipt(self):
        with tempfile.TemporaryDirectory() as temp:
            probe = object.__new__(Probe);probe.root = Path(temp)
            self.assertEqual(probe.export(0)['classification'], 'EVIDENCE_NOT_CAPTURED')


if __name__ == '__main__':
    unittest.main()
