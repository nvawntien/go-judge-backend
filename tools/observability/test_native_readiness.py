"""Regressions for accepting stale or unrelated native rollout evidence."""
import copy
import unittest

from native_readiness import rollout_ready


def running_revision():
    spec = dict(containers=[dict(name='probe', image='fixture.invalid/probe@sha256:' + 'a' * 64)],
                serviceAccountName='default')
    deployment = dict(metadata=dict(uid='deployment', generation=2),
                      spec=dict(replicas=1, selector=dict(matchLabels=dict(app='probe')), template=dict(spec=spec)),
                      status=dict(observedGeneration=2, replicas=1, updatedReplicas=1,
                                  readyReplicas=1, availableReplicas=1))
    owner = lambda kind, uid: [dict(kind=kind, uid=uid, controller=True)]
    rs = dict(metadata=dict(uid='new-rs', ownerReferences=owner('Deployment', 'deployment')),
              spec=dict(replicas=1, template=dict(spec=copy.deepcopy(spec))), status=dict(replicas=1))
    pod = dict(metadata=dict(uid='new-pod', labels=dict(app='probe'), ownerReferences=owner('ReplicaSet', 'new-rs')),
               spec=copy.deepcopy(spec), status=dict(phase='Running', conditions=[dict(type='Ready', status='True')]))
    return deployment, [rs], [pod], copy.deepcopy(deployment)


class NativeReadiness(unittest.TestCase):
    def test_current_owned_revision_is_accepted(self):
        self.assertTrue(rollout_ready(*running_revision()))

    def test_original_blocker_old_ready_replica_is_rejected(self):
        deployment, sets, pods, expected = running_revision()
        deployment['status']['observedGeneration'] = 1
        deployment['status']['updatedReplicas'] = 0
        self.assertFalse(rollout_ready(deployment, sets, pods, expected))

    def test_stale_expected_revision_wrong_configuration_or_unavailable_replica_is_rejected(self):
        for change in ['expected_generation', 'template', 'pod_image', 'available', 'updated', 'replicas']:
            with self.subTest(change=change):
                deployment, sets, pods, expected = running_revision()
                if change == 'expected_generation': expected['metadata']['generation'] = 1
                elif change == 'template': sets[0]['spec']['template']['spec']['containers'][0]['image'] = 'wrong'
                elif change == 'pod_image': pods[0]['spec']['containers'][0]['image'] = 'wrong'
                elif change == 'available': deployment['status']['availableReplicas'] = 0
                elif change == 'updated': deployment['status']['updatedReplicas'] = 0
                else: deployment['status']['replicas'] = 2
                self.assertFalse(rollout_ready(deployment, sets, pods, expected))

    def test_old_terminating_pod_or_foreign_owner_is_rejected(self):
        for change in ['old_pod', 'orphaned_old_pod', 'terminating', 'foreign_owner']:
            with self.subTest(change=change):
                deployment, sets, pods, expected = running_revision()
                if change == 'old_pod': pods.append(copy.deepcopy(pods[0]))
                elif change == 'orphaned_old_pod':
                    orphan = copy.deepcopy(pods[0])
                    orphan['metadata']['ownerReferences'][0]['uid'] = 'deleted-old-rs'
                    pods.append(orphan)
                elif change == 'terminating': pods[0]['metadata']['deletionTimestamp'] = '2026-12-05T00:00:00Z'
                else: pods[0]['metadata']['ownerReferences'][0]['uid'] = 'unrelated'
                self.assertFalse(rollout_ready(deployment, sets, pods, expected))


if __name__ == '__main__':
    unittest.main()
