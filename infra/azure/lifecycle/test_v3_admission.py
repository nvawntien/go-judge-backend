"""Offline V3 owner/fallback/recovery regressions; never execute a managed Job."""

import copy
import json
import unittest
from types import SimpleNamespace
from unittest.mock import Mock, patch

from node_state import RecoveryRequired
import test_activation_record as records
from coordinator import GateError, Session

V3 = 'application/vnd.astracode.release.v3+json'
V2 = 'application/vnd.astracode.release.v2+json'
FOUR = dict(auth=1, problem=1, submission=1, notification=2)
THREE = dict(auth=1, problem=1, submission=1)


class V3Admission(unittest.TestCase):
    def setUp(self):
        # Composition avoids re-running inherited LocalJournal tests under a
        # second name. Its synthetic catalog isolates actual Journal admission.
        self.fixture = records.LocalJournal()
        self.fixture.setUp()
        self.addCleanup(self.fixture.doCleanups)
        self.candidate = copy.deepcopy(self.fixture.release)
        self.candidate.update(source=self.fixture.source, contract_version=3,
                              release_format=V3, versions=dict(FOUR), migration_files={})
        self.fallback_digest = 'sha256:' + 'e' * 64
        self.fallback = copy.deepcopy(self.candidate)
        self.fallback['digest'] = self.fallback_digest
        self.bundles = {self.fixture.digest: self.candidate,
                        self.fallback_digest: self.fallback}
        self.fixture.catalog.load = lambda digest, source: self.bundles[digest]
        self.journal = self.fixture.journal
        self.journal.initialize()
        self.fixture.open()

    def submit(self, action='deploy', run='123', recovery=None):
        return self.journal.submit(
            action, self.fixture.source, self.fixture.digest,
            self.fixture.source, self.fallback_digest, run, '1', recovery)['ticket']

    def review_fallback(self):
        self.fixture.settings['reviewed_forward_rollback'] = [self.fallback_digest]

    def retain_verified(self, versions):
        state = self.journal.read()
        prior = 'sha256:' + 'f' * 64
        state['last_verified'] = prior
        state['verified_releases'][prior] = dict(versions=dict(versions))
        self.journal.save(state)

    def test_first_v3_requires_real_separately_reviewed_forward_fallback(self):
        before = self.journal.read()
        with self.assertRaises(RecoveryRequired):
            self.submit()
        self.assertEqual(self.journal.read(), before)
        self.review_fallback()
        ticket = self.submit()
        operation = self.journal.read()['operation']
        self.assertEqual(operation['request']['id'], ticket)
        self.assertEqual(operation['expected']['versions'], FOUR)
        self.assertEqual(operation['migration']['rollback_versions'], FOUR)
        self.assertEqual(operation['expected']['contract_version'], 3)
        self.assertIsNone(self.journal.read()['last_verified'])

    def test_three_owner_fallback_cannot_admit_four_owner_candidate(self):
        self.review_fallback()
        self.fallback.update(release_format=V2, versions=dict(THREE))
        self.fallback.pop('contract_version')
        before = self.journal.read()
        with self.assertRaises(RecoveryRequired):
            self.submit()
        self.assertEqual(self.journal.read(), before)

    def test_equal_requested_legacy_maps_do_not_hide_retained_fourth_owner(self):
        self.review_fallback()
        self.retain_verified(FOUR)
        for release in (self.candidate, self.fallback):
            release.update(release_format=V2, versions=dict(THREE))
            release.pop('contract_version')
        before = self.journal.read()
        with self.assertRaises(RecoveryRequired):
            self.submit()
        self.assertEqual(self.journal.read(), before)
        self.assertEqual(set(before['verified_releases'][before['last_verified']]['versions']),
                         set(FOUR))

    def test_new_same_map_v3_recovery_release_preserves_fourth_owner(self):
        self.review_fallback()
        self.retain_verified(FOUR)
        ticket = self.submit()
        self.assertEqual(self.journal.read()['operation']['request']['id'], ticket)
        self.assertEqual(self.journal.read()['operation']['expected']['versions'], FOUR)

    def test_fallback_schema_or_migration_package_disagreement_rejects(self):
        self.review_fallback()
        self.retain_verified(FOUR)
        original = copy.deepcopy(self.fallback)
        for change in ('owner_version', 'migration_package'):
            with self.subTest(change=change):
                self.fallback.clear()
                self.fallback.update(copy.deepcopy(original))
                if change == 'owner_version':
                    self.fallback['versions']['problem'] = 2
                else:
                    self.fallback['migration_package']['problem/00001_initial.sql'] = 'changed'
                before = self.journal.read()
                with self.assertRaises(RecoveryRequired):
                    self.submit()
                self.assertEqual(self.journal.read(), before)

    def test_partial_notification_history_is_sealed_forward_required_not_verified(self):
        self.review_fallback()
        failed = self.submit()
        self.journal.act('begin', operation=failed, release=self.fixture.digest)
        self.fixture.views['app'] = dict(self.fixture.views['app'], epoch='fresh', boot='fresh')
        self.journal.generation = None
        self.fixture.open()
        partial = dict(FOUR, notification=1)
        recovery = self.submit('recover', '124', dict(operation=failed, versions=partial))
        self.journal.act('begin', operation=recovery, release=self.fixture.digest)
        self.journal.act('sealed-recovery', operation=recovery, versions=partial)
        state = self.journal.read()
        self.assertEqual(state['operation']['phase'], 'forward-required')
        self.assertEqual(state['forward_required']['versions'], partial)
        self.assertFalse(state['tester_open'])
        self.assertIsNone(state['last_verified'])
        self.assertNotIn(self.fixture.digest, state['verified_releases'])
        with self.assertRaises(RecoveryRequired):
            self.journal.act('open', operation=recovery)


class V3BootstrapObservation(unittest.TestCase):
    def session(self, answers):
        # Bypass Session.__init__, which would start psql. These tests invoke the
        # real prefix/history/preflight validators with deterministic answers.
        session = Session.__new__(Session)
        session.owner = 'notification'
        values = iter(answers)
        session.query = lambda query: next(values)
        return session

    def test_actual_empty_history_requires_its_verified_prefix_zero_catalog(self):
        pin = 'a' * 64
        session = self.session([json.dumps([]), pin, 't', 't'])
        self.assertEqual(session.inspect({'0': pin, '1': 'b' * 64, '2': 'c' * 64}), 0)
        for history, observed, prefixes in (
            ([], 'changed', {'0': pin}),
            ([[0, True]], pin, {'0': pin}),
            ([], pin, {'2': pin}),
            ([[0, True], [2, True]], pin, {'2': pin}),
        ):
            with self.subTest(history=history, prefixes=prefixes):
                session = self.session([json.dumps(history), observed, 't', 't'])
                with self.assertRaises(GateError):
                    session.inspect(prefixes)

    def test_missing_database_or_control_authority_is_not_prefix_zero(self):
        for database, authorized, acquired in (
            ('auth_db', True, True), ('notification_db', False, True),
            ('notification_db', True, False),
        ):
            session = self.session([json.dumps([database, '10', authorized, acquired, None])])
            with self.subTest(database=database, authorized=authorized, acquired=acquired):
                with self.assertRaises(GateError):
                    session.preflight('10')
        session = self.session([])
        def absent(query):
            raise GateError('database/control state missing')
        session.query = absent
        with self.assertRaises(GateError):
            session.preflight('10')


class V3Monitoring(unittest.TestCase):
    def setUp(self):
        # Reuse only setup/doubles, never inherit and duplicate accepted suites.
        from test_observability import OperatorContracts
        self.operator = OperatorContracts()
        self.operator.setUp()
        self.addCleanup(self.operator.doCleanups)
        self.fixture = self.operator.fixture
        self.journal = self.fixture.journal
        # This is an isolated already-verified Journal state, not an OCI receipt
        # or staging attestation. Exercise V3 dispatch on the same real methods.
        state = self.journal.read()
        state['operation']['expected'].update(release_format=V3, contract_version=3)
        self.journal.save(state)
        self.fixture.release.update(release_format=V3, contract_version=3)
        self.fixture.release['config_digest'] = 'synthetic-config-digest'
        # activate() installs each monitoring workload using its owning ConfigMap.
        from configuration import MONITORING
        self.fixture.release['environments']['s3']['configmaps'] = {
            name: name + '-config-synthetic' for name in MONITORING}

    def test_v3_bindings_preserve_exact_monitoring_and_expiring_mount(self):
        from configuration import MONITORING
        from telemetry_runtime import bindings
        release = self.fixture.release
        view = self.fixture.views['app']
        now = self.fixture.now.timestamp()
        bound = bindings(view, release, 's3', set(MONITORING), now)
        self.assertEqual(set(bound), set(MONITORING))
        self.assertTrue(all(row['config'] == release['config_digest'] for row in bound.values()))
        self.assertEqual(bindings(view, release, 's3', set(MONITORING), now + 5), {})
        changed = copy.deepcopy(view)
        changed['telemetry']['containers'][0]['image'] = 'different-image'
        self.assertEqual(bindings(changed, release, 's3', set(MONITORING), now), {})

    def test_v3_monitoring_failure_keeps_verified_core_and_closes_operator(self):
        self.operator.grant()
        self.assertTrue(self.journal.act('operator')['observability_operator'])
        before = self.journal.read()
        self.journal.act('monitoring', operation=self.operator.ticket, status='failed')
        after = self.journal.read()
        for key in ('last_verified', 'in_flight', 'phase', 'clean_drain'):
            self.assertEqual(after[key], before[key])
        self.assertEqual(after['operation']['phase'], 'verified')
        self.assertFalse(self.journal.act('operator')['observability_operator'])
        self.assertNotIn('operator', after)

    def test_old_operator_session_cannot_follow_new_v3_operation(self):
        self.operator.grant()
        self.assertTrue(self.journal.act('operator')['observability_operator'])
        state = self.journal.read()
        old_grant = copy.deepcopy(state['operator'])
        # Model the next verified operation using a distinct immutable release
        # and ticket. Keeping all old operator credentials cannot transfer scope.
        release = 'sha256:' + '9' * 64
        import uuid
        state['last_verified'] = release
        state['verified_releases'][release] = copy.deepcopy(
            state['verified_releases'][self.fixture.digest])
        state['operation']['request'].update(id=str(uuid.uuid4()), release=release)
        self.journal.save(state)
        self.assertEqual(self.journal.read()['operator'], old_grant)
        self.assertFalse(self.journal.act('operator')['observability_operator'])

    def test_logical_v3_retirement_does_not_attest_or_perform_physical_detach(self):
        self.operator.grant()
        before = self.journal.read()
        # A real fresh mount and running telemetry containers remain observed.
        # Journal retirement revokes authority, not those physical resources.
        observed = copy.deepcopy(self.fixture.views['app']['telemetry'])
        with patch('telemetry_retire.detach', side_effect=AssertionError('separate root maintenance')):
            result = self.journal.act('monitoring', operation=self.operator.ticket, status='retired')
        self.assertEqual(result, {'monitoring': 'retired'})
        self.assertEqual(self.fixture.views['app']['telemetry'], observed)
        after = self.journal.read()
        for key in ('last_verified', 'in_flight', 'phase', 'clean_drain'):
            self.assertEqual(after[key], before[key])
        self.assertFalse(self.journal.act('operator')['observability_operator'])
        with self.assertRaises(RecoveryRequired):
            self.journal.act('monitoring', operation=self.operator.ticket, status='ready')

    def test_v3_activation_uses_monitoring_path_and_never_legacy_retirement(self):
        from telemetry_runtime import activate
        cluster, authority = Mock(), Mock()
        cluster.observation.return_value = self.fixture.views['app']
        cluster.call.return_value = dict(metadata=dict(generation=1), spec=dict(replicas=1),
                                        status=dict(observedGeneration=1, updatedReplicas=1,
                                                    readyReplicas=1, availableReplicas=1))
        with patch('telemetry_runtime.time.time', return_value=self.fixture.now.timestamp()):
            result = activate(dict(environment='s3'), self.fixture.release, cluster, authority, lambda: None)
        self.assertEqual(result, 'ready')
        self.assertEqual(cluster.replace_images.call_count, 4)
        authority.monitoring_evidence.assert_called_once()
        authority.retire_monitoring.assert_not_called()
        cluster.scale.assert_not_called()


if __name__ == '__main__':
    unittest.main()
