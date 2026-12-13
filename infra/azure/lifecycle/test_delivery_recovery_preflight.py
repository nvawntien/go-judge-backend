"""Offline preparation helpers; no Kubernetes, Azure or registry execution."""
import copy
import importlib.util
from pathlib import Path
import unittest

ROOT = Path(__file__).resolve().parents[3]
spec = importlib.util.spec_from_file_location('poller_rbac',
    ROOT / 'docs/evidence/m0-14-delivery-recovery/poller_observation_rbac.py')
rbac = importlib.util.module_from_spec(spec)
spec.loader.exec_module(rbac)


class PollerObservation(unittest.TestCase):
    def test_sampler_cli_and_frozen_application_metric_names(self):
        import re
        import subprocess
        source = ROOT / 'tools/observability/staging-resource-snapshot.py'
        module_spec = importlib.util.spec_from_file_location('staging_sample', source)
        module = importlib.util.module_from_spec(module_spec)
        module_spec.loader.exec_module(module)
        registry = (ROOT / 'pkg/metrics/registry.go').read_text()
        for key in ('http', 'rpc'):
            metric = re.fullmatch(r'sum\((astra_[a-z_]+_total)\)', module.QUERIES[key])[1]
            self.assertIn('counter("' + metric + '"', registry)
        result = subprocess.run(['python3', '-B', str(source), '--help'],
                                capture_output=True, text=True, timeout=5)
        self.assertEqual(result.returncode, 0, result.stderr)
        self.assertIn('--receipt', result.stdout)
        self.assertEqual(module.positive_observation([{'value': [1796810400, '2']}]),
                         [{'value': [1796810400, '2']}])
        for rows in ([], [{'value': [1796810400, 'NaN']}], [{'value': [1796810400, '0']}],
                     [{'value': ['NaN', '2']}], [{'value': [1796810400, '+Inf']}]):
            with self.assertRaises(ValueError):
                module.positive_observation(rows)

    def test_additive_get_only_patch_preserves_all_existing_rules_and_subjects(self):
        for namespace in ('astracode-app', 'astracode-judge'):
            role = dict(apiVersion='rbac.authorization.k8s.io/v1', kind='Role',
                        metadata=dict(name='release-rollout', namespace=namespace, resourceVersion='42'),
                        rules=[dict(apiGroups=['apps'], resources=['deployments'],
                                    resourceNames=['submission-service'], verbs=['get', 'patch'])])
            before = copy.deepcopy(role)
            operations = rbac.patch(role)
            self.assertEqual(role, before)
            self.assertEqual(operations[:2], [
                dict(op='test', path='/metadata/resourceVersion', value='42'),
                dict(op='test', path='/rules', value=before['rules'])])
            self.assertEqual(operations[2], dict(op='add', path='/rules/-', value=rbac.RULE))
            self.assertEqual(rbac.RULE, dict(apiGroups=[''], resources=['configmaps'],
                                           resourceNames=['node-observation'], verbs=['get']))
            role['rules'].append(operations[2]['value'])
            self.assertEqual(rbac.patch(role), [])

    def test_wrong_or_unversioned_role_fails_before_preparing_patch(self):
        role = dict(apiVersion='rbac.authorization.k8s.io/v1', kind='Role',
                    metadata=dict(name='release-rollout', namespace='astracode-app', resourceVersion='42'), rules=[])
        for change in ({'namespace': 'kube-system'}, {'name': 'astra-admin'}, {'resourceVersion': None}):
            altered = copy.deepcopy(role); altered['metadata'].update(change)
            with self.assertRaises((ValueError, KeyError)):
                rbac.patch(altered)


if __name__ == '__main__':
    unittest.main()
