"""Offline regressions for independently owned core and Notification delivery."""
import copy
import json
import os
import subprocess
import time
from pathlib import Path
import tempfile
import unittest
from unittest.mock import patch

import yaml

import gitops
from policy import ARTIFACT_V3, envelope, verify_record
from test_notification_release import v3

ROOT = Path(__file__).resolve().parents[2]


def identity(o):
    return (o['kind'], o['metadata'].get('namespace', ''), o['metadata']['name'])


def find(objects, kind, name):
    return next(o for o in objects if o['kind'] == kind and o['metadata']['name'] == name)


class Split(unittest.TestCase):
    @classmethod
    def setUpClass(cls):
        cls.payload = v3(4)
        cls.payload['images']['kafka-init'] = cls.payload['images']['kafka']
        cls.record = envelope(cls.payload, ARTIFACT_V3)
        cls.snapshot = gitops.render(ROOT, gitops.manifests(cls.record, cls.record['source']))
        cls.core_yaml, cls.optional_yaml = gitops.split_snapshot(cls.snapshot)
        cls.core = list(yaml.safe_load_all(cls.core_yaml))
        cls.optional = list(yaml.safe_load_all(cls.optional_yaml))

    def test_absent_notification_backend_retains_only_fail_closed_binding(self):
        binding_name = 'astracode-workloads-migrate-notification'
        # Start from the real canonical Kustomize render. A disabled backend
        # removes feature resources but leaves the guard from base/admission.
        objects = [o for o in yaml.safe_load_all(self.snapshot)
                   if 'notification' not in o['metadata']['name']
                   or o['metadata']['name'] == binding_name]
        core_yaml, optional_yaml = gitops.split_snapshot(yaml.safe_dump_all(objects))
        core = list(yaml.safe_load_all(core_yaml))
        optional = list(yaml.safe_load_all(optional_yaml))
        self.assertEqual(optional, [find(objects, 'ValidatingAdmissionPolicyBinding', binding_name)])
        self.assertEqual(optional[0]['spec']['paramRef']['parameterNotFoundAction'], 'Deny')
        self.assertEqual(optional[0]['spec']['validationActions'], ['Deny'])
        self.assertFalse(any(o['metadata']['name'] == 'approved-migrate-notification'
                             for o in core + optional))
        self.assertEqual(set(map(identity, objects)), set(map(identity, core + optional)))
        job = find(core, 'Job', 'migrate')
        self.assertEqual(job['spec']['template'], find(core, 'PodTemplate', 'approved-migrate')['template'])
        env = job['spec']['template']['spec']['containers'][0]['env']
        self.assertEqual(next(e['value'] for e in env if e['name'] == 'ASTRA_MIGRATION_SCOPE'), 'core')

    def test_no_shared_ownership_or_optional_health_in_core(self):
        core_ids = set(map(identity, self.core))
        optional_ids = set(map(identity, self.optional))
        self.assertFalse(core_ids & optional_ids)
        self.assertFalse(any(o['metadata']['name'] in {'notification-service', 'approved-notification-service', 'migrate-notification'} for o in self.core))
        self.assertEqual({o['metadata']['name'] for o in self.optional if o['kind'] in {'Deployment', 'Job'}}, {'notification-service', 'migrate-notification'})
        original_ids = set(map(identity, yaml.safe_load_all(self.snapshot)))
        self.assertTrue(original_ids <= core_ids | optional_ids)
        self.assertFalse(any(o['kind'] in {'Namespace', 'Secret', 'ClusterRole', 'Application', 'DaemonSet', 'StatefulSet'} for o in self.optional))

    def test_scoped_jobs_and_approved_pods_keep_exact_published_image(self):
        for objects, name, scope in ((self.core, 'migrate', 'core'), (self.optional, 'migrate-notification', 'notification')):
            job = find(objects, 'Job', name)
            template = find(objects, 'PodTemplate', 'approved-' + name)
            self.assertEqual(job['spec']['template'], template['template'])
            pod = template['template']['spec']
            self.assertEqual(pod['serviceAccountName'], name)
            self.assertFalse(pod['automountServiceAccountToken'])
            container = pod['containers'][0]
            self.assertEqual(container['image'], self.payload['images']['migrate'])
            self.assertEqual(next(e['value'] for e in container['env'] if e['name'] == 'ASTRA_MIGRATION_SCOPE'), scope)
            self.assertEqual(job['spec']['backoffLimit'], 0)
            self.assertLessEqual(job['spec']['activeDeadlineSeconds'], 600)
            self.assertEqual(job['metadata']['annotations']['argocd.argoproj.io/hook-delete-policy'], 'BeforeHookCreation')
            control = next(v for v in pod['volumes'] if v['name'] == 'control')
            self.assertEqual(control['secret']['secretName'], 'migrate-control')
            self.assertFalse(any('password' in e['name'].lower() for e in container['env']))
            self.assertEqual(pod['containers'][0]['securityContext']['capabilities']['drop'], ['ALL'])
        self.assertEqual(verify_record(self.record)['versions'], self.payload['versions'])

    def test_narrow_scaling_roles_and_node_reader(self):
        role = find(self.core, 'Role', 'migration-quiesce')
        self.assertEqual(role['metadata']['namespace'], 'astracode-app')
        self.assertEqual(role['rules'][0]['resourceNames'], ['auth-service', 'problem-service', 'submission-service'])
        role = find(self.optional, 'Role', 'migration-notification-quiesce')
        self.assertEqual(role['rules'][0]['resourceNames'], ['notification-service'])
        self.assertEqual(role['rules'][0]['verbs'], ['get', 'patch'])
        self.assertEqual(role['rules'][1]['resources'], ['pods'])
        self.assertEqual(role['rules'][1]['verbs'], ['get', 'list'])
        bindings = [o for o in self.core + self.optional if o['kind'] in {'RoleBinding', 'ClusterRoleBinding'} and any(s.get('name') == 'migrate-notification' for s in o.get('subjects', []))]
        self.assertEqual({o['roleRef']['name'] for o in bindings}, {'migration-notification-quiesce', 'astracode-migration-node-reader'})
        self.assertEqual(len(bindings), 2)
        node = find(self.core, 'ClusterRole', 'astracode-migration-node-reader')
        self.assertEqual(node['rules'], [{'apiGroups': [''], 'resources': ['nodes'], 'verbs': ['get', 'list']}])

    def test_shared_config_is_cloned_and_retained_secret_refs_stay_stable(self):
        core = next(o for o in self.core if o['kind'] == 'ConfigMap' and o['metadata']['name'].startswith('native-release-'))
        optional = find(self.optional, 'ConfigMap', 'notification-' + core['metadata']['name'])
        self.assertEqual(core['data'], optional['data'])
        self.assertTrue(core['immutable'] and optional['immutable'])
        for objects, name, expected in ((self.core, 'migrate', core['metadata']['name']), (self.optional, 'migrate-notification', optional['metadata']['name'])):
            env = find(objects, 'Job', name)['spec']['template']['spec']['containers'][0]['env']
            refs = [e['valueFrom']['configMapKeyRef']['name'] for e in env if 'configMapKeyRef' in e.get('valueFrom', {})]
            self.assertEqual(refs, [expected, expected])
        original = find(list(yaml.safe_load_all(self.snapshot)), 'Deployment', 'notification-service')
        self.assertEqual(original, find(self.optional, 'Deployment', 'notification-service'))
        self.assertIn('inbox,realtime', self.optional_yaml)
        self.assertNotIn('inbox,realtime,email', self.optional_yaml)
        self.assertNotIn('inbox,realtime,reminder', self.optional_yaml)

    def test_staging_allowlist_and_exact_fail_closed_admission_binding(self):
        policy = find(self.core, 'ValidatingAdmissionPolicy', 'astracode-workload-names')
        expressions = [v['expression'] for v in policy['spec']['validations']]
        self.assertIn('"migrate-notification"', expressions[0])
        job_rule = next(e for e in expressions if 'activeDeadlineSeconds' in e)
        for bound in ('object.metadata.name ==', 'parallelism == 1', 'completions == 1', 'backoffLimit', 'activeDeadlineSeconds <= 600'):
            self.assertIn(bound, job_rule)
        self.assertIn('"migrate-notification"', job_rule)
        binding = find(self.optional, 'ValidatingAdmissionPolicyBinding', 'astracode-workloads-migrate-notification')
        self.assertEqual(binding['spec']['paramRef'], {'name': 'approved-migrate-notification', 'namespace': 'astracode-app', 'parameterNotFoundAction': 'Deny'})
        self.assertEqual(binding['spec']['validationActions'], ['Deny'])
        self.assertEqual(binding['spec']['matchResources']['objectSelector']['matchLabels'], {'astracode.io/template': 'migrate-notification'})
        strict = find(self.core, 'ValidatingAdmissionPolicy', 'astracode-workloads')
        self.assertEqual(strict['spec']['failurePolicy'], 'Fail')
        validations = str(strict['spec']['validations'])
        for field in ('containers', 'volumes', 'serviceAccountName', 'affinity', 'securityContext', 'restartPolicy'):
            self.assertIn('variables.approved.' + field, validations)
        # Base authorization also has a Deny binding, even with the optional
        # template absent: no newly allowed label can bypass template checks.
        base = list(yaml.safe_load_all((ROOT / 'infra/kubernetes/base/admission.yaml').read_text()))
        self.assertEqual(find(base, 'ValidatingAdmissionPolicyBinding', binding['metadata']['name'])['spec']['paramRef']['parameterNotFoundAction'], 'Deny')

    def test_optional_crash_or_failed_migration_does_not_change_core_resources(self):
        for name, kind, status in (('notification-service', 'Deployment', {'unavailableReplicas': 1}), ('migrate-notification', 'Job', {'failed': 1})):
            failed = copy.deepcopy(self.optional)
            find(failed, kind, name)['status'] = status
            self.assertFalse(set(map(identity, self.core)) & set(map(identity, failed)))
            self.assertNotIn(name, {o['metadata']['name'] for o in self.core})
        # Both app sources select only their own file, with no app-of-apps wave.
        for filename, include in (('staging.yaml', 'workloads.yaml'), ('staging-notification.yaml', 'notification.yaml')):
            app = yaml.safe_load((ROOT / 'infra/kubernetes/argocd' / filename).read_text())
            self.assertEqual(app['spec']['source']['directory'], {'include': include})
            self.assertEqual(app['spec']['source']['targetRevision'], 'develop')
            policy = app['spec']['syncPolicy']
            self.assertEqual(policy['automated'], {'enabled': True, 'prune': False, 'selfHeal': True})
            self.assertEqual(policy['retry'], {'limit': 2, 'refresh': True})
            self.assertIn('FailOnSharedResource=true', policy['syncOptions'])

    def test_new_revision_overwrites_failed_old_desired_without_cluster_access(self):
        old = self.record['source']
        new = 'b' * 40
        payload = json.loads(json.dumps(self.payload).replace(old, new))
        record = envelope(payload, ARTIFACT_V3)
        snapshot = gitops.render(ROOT, gitops.manifests(record, new))
        core, optional = gitops.split_snapshot(snapshot)
        with tempfile.TemporaryDirectory() as directory:
            root = Path(directory)
            with patch.object(gitops, 'latest_source', return_value=old), patch.object(gitops, 'render', return_value=self.snapshot):
                gitops.select(root, self.record, old)
            version = root / gitops.VERSION_PATH
            (version / 'notification.yaml').write_text('failed older desired fixture')
            with patch.object(gitops, 'latest_source', return_value=new), patch.object(gitops, 'render', return_value=snapshot):
                self.assertTrue(gitops.select(root, record, new))
            self.assertEqual(json.loads((version / 'release.json').read_text())['source'], new)
            self.assertEqual((version / 'workloads.yaml').read_text(), core)
            self.assertEqual((version / 'notification.yaml').read_text(), optional)
            self.assertIn('source: ' + new, core)
            self.assertIn('source: ' + new, optional)

    def test_controller_operation_deadline_is_finite_and_longer_than_job(self):
        k = yaml.safe_load((ROOT / 'infra/kubernetes/argocd/kustomization.yaml').read_text())
        params = next(yaml.safe_load(p['patch']) for p in k['patches'] if 'argocd-cmd-params-cm' in p.get('patch', ''))
        self.assertEqual(params['data']['controller.sync.timeout.seconds'], '900')
        self.assertGreater(900, find(self.core, 'Job', 'migrate')['spec']['activeDeadlineSeconds'])


@unittest.skipUnless(os.environ.get('FIXTURE_KUBECONFIG'), 'requires disposable loopback API fixture')
class NativeAdmission(unittest.TestCase):
    def test_optional_job_and_pod_exact_template_denials_and_rbac(self):
        # Never infer an operator context. The fixture supplies an explicit
        # kubeconfig whose single API endpoint is restricted to loopback.
        config = yaml.safe_load(Path(os.environ['FIXTURE_KUBECONFIG']).read_text())
        self.assertEqual(len(config['clusters']), 1)
        self.assertTrue(config['clusters'][0]['cluster']['server'].startswith('https://127.0.0.1:'))
        Split.setUpClass()
        docs = Split.core + Split.optional

        def kube(*args, obj=None):
            return subprocess.run(['kubectl', '--kubeconfig', os.environ['FIXTURE_KUBECONFIG'], *args],
                                  input=json.dumps(obj) if obj else None, text=True, capture_output=True)

        for kind in ('Namespace', 'ServiceAccount', 'PodTemplate', 'ValidatingAdmissionPolicy',
                     'ValidatingAdmissionPolicyBinding', 'Role', 'RoleBinding', 'ClusterRole', 'ClusterRoleBinding'):
            for obj in docs:
                if obj['kind'] == kind:
                    result = kube('create', '-f', '-', obj=obj)
                    self.assertEqual(result.returncode, 0, result.stderr)

        job = find(Split.optional, 'Job', 'migrate-notification')
        invalid = copy.deepcopy(job)
        next(e for e in invalid['spec']['template']['spec']['containers'][0]['env']
             if e['name'] == 'ASTRA_MIGRATION_SCOPE')['value'] = 'all'
        for _ in range(60):
            result = kube('create', '--dry-run=server', '-f', '-', obj=invalid)
            if result.returncode and 'ValidatingAdmissionPolicy' in result.stderr:
                break
            time.sleep(.5)
        else:
            self.fail('native exact-template admission did not begin enforcing')

        pod = {'apiVersion': 'v1', 'kind': 'Pod',
               'metadata': dict(copy.deepcopy(job['spec']['template']['metadata']),
                                name='migrate-notification-fixture', namespace='astracode-app'),
               'spec': copy.deepcopy(job['spec']['template']['spec'])}

        def check(obj, deny=False):
            result = kube('create', '--dry-run=server', '--validate=strict', '-f', '-', obj=obj)
            if deny:
                self.assertNotEqual(result.returncode, 0, str(obj))
                self.assertIn('ValidatingAdmissionPolicy', result.stderr)
            else:
                self.assertEqual(result.returncode, 0, result.stderr)

        check(job)
        check(pod)
        for original in (job, pod):
            for fault in ('scope', 'service_account', 'image', 'host_network', 'secret', 'privilege'):
                changed = copy.deepcopy(original)
                spec = changed['spec'] if changed['kind'] == 'Pod' else changed['spec']['template']['spec']
                if fault == 'scope':
                    next(e for e in spec['containers'][0]['env'] if e['name'] == 'ASTRA_MIGRATION_SCOPE')['value'] = 'core'
                elif fault == 'service_account':
                    spec['serviceAccountName'] = 'migrate'
                elif fault == 'image':
                    spec['containers'][0]['image'] = 'offline.invalid/unauthorized:v1'
                elif fault == 'host_network':
                    spec['hostNetwork'] = True
                elif fault == 'secret':
                    next(v for v in spec['volumes'] if v['name'] == 'control')['secret']['secretName'] = 'unauthorized'
                else:
                    spec['containers'][0]['securityContext']['privileged'] = True
                    spec['containers'][0]['securityContext']['allowPrivilegeEscalation'] = True
                with self.subTest(kind=original['kind'], fault=fault):
                    check(changed, True)
        for fault in ('name', 'deadline', 'parallelism', 'backoff'):
            changed = copy.deepcopy(job)
            if fault == 'name': changed['metadata']['name'] += '-unapproved'
            elif fault == 'deadline': changed['spec']['activeDeadlineSeconds'] = 601
            elif fault == 'parallelism': changed['spec']['parallelism'] = 2
            else: changed['spec']['backoffLimit'] = 1
            with self.subTest(fault=fault):
                check(changed, True)
        deployment = copy.deepcopy(find(Split.optional, 'Deployment', 'notification-service'))
        deployment['metadata']['name'] = 'migrate-notification'
        deployment['metadata']['labels']['astracode.io/template'] = 'migrate-notification'
        deployment['spec']['template'] = copy.deepcopy(job['spec']['template'])
        deployment['spec']['selector']['matchLabels']['app.kubernetes.io/name'] = 'migrate-notification'
        deployment['spec']['template']['spec']['restartPolicy'] = 'Always'
        check(deployment, True)

        for sa, allowed in (('migrate', {'auth-service', 'problem-service', 'submission-service'}),
                            ('migrate-notification', {'notification-service'})):
            for name in ('auth-service', 'problem-service', 'submission-service', 'website', 'envoy', 'notification-service'):
                result = kube('auth', 'can-i', 'patch', 'deployments/' + name, '--subresource=scale',
                              '-n', 'astracode-app', '--as=system:serviceaccount:astracode-app:' + sa)
                self.assertEqual(result.stdout.strip(), 'yes' if name in allowed else 'no', result.stderr)
        for namespace in ('astracode-app', 'astracode-judge'):
            result = kube('auth', 'can-i', 'get', 'secrets/migrate-control', '-n', namespace,
                          '--as=system:serviceaccount:astracode-app:migrate-notification')
            self.assertEqual(result.stdout.strip(), 'no')
        result = kube('auth', 'can-i', 'patch', 'deployments/judge-worker', '--subresource=scale',
                      '-n', 'astracode-judge', '--as=system:serviceaccount:astracode-app:migrate-notification')
        self.assertEqual(result.stdout.strip(), 'no')
        for sa in ('migrate', 'migrate-notification'):
            result = kube('auth', 'can-i', 'list', 'nodes', '--as=system:serviceaccount:astracode-app:' + sa)
            self.assertEqual(result.stdout.strip(), 'yes')


if __name__ == '__main__':
    unittest.main()
