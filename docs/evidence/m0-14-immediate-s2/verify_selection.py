#!/usr/bin/env python3
"""Verify the focused preparation correction against the actual C partition."""
import copy
import hashlib
import json
from pathlib import Path
import sys
import unittest

from select_infrastructure import select, MONITORING, MUTABLE_STATE

RAW = Path(sys.argv.pop(1)).read_bytes()
ORIGINAL = json.loads(RAW)


class RetainedPreparation(unittest.TestCase):
    def test_actual_old_partition_replaces_retained_core_references(self):
        old = [o for o in ORIGINAL['items'] if o['kind'] == 'PodTemplate'
               and o['metadata']['name'] == 'approved-judge-worker']
        self.assertEqual(len(old), 1)
        self.assertTrue(any('offline.invalid/' in c['image']
                            for c in old[0]['template']['spec']['containers']))
        self.assertEqual([o for o in select(RAW)['items'] if o['kind'] == 'PodTemplate'
                          and o['metadata']['name'] == 'approved-judge-worker'], [])

    def test_retained_references_and_controller_state_are_untouched(self):
        # Replay an apply's replacement semantics: retained values must survive.
        retained = {('PodTemplate', 'approved-judge-worker'): {'retained_A_binding': True},
                    ('Deployment', 'judge-worker'): {'retained_A_binding': True},
                    ('ConfigMap', 'node-permits'): {'existing_grants': True},
                    ('ConfigMap', 'node-observation'): {'original_reported_at': 1}}
        before = copy.deepcopy(retained)
        for obj in select(RAW)['items']:
            retained[obj['kind'], obj['metadata']['name']] = obj
        for key in before:
            self.assertEqual(retained[key], before[key])

    def test_all_four_new_monitoring_controllers_remain_closed(self):
        items = select(RAW)['items']
        controllers = [o for o in items if o['kind'] == 'Deployment']
        self.assertEqual({o['metadata']['name'] for o in controllers}, MONITORING)
        self.assertTrue(all(o['spec']['replicas'] == 0 for o in controllers))
        self.assertEqual({o['metadata']['name'] for o in items if o['kind'] == 'PodTemplate'},
                         {'approved-' + n for n in MONITORING})
        self.assertTrue(all(o['metadata']['annotations']['astracode.io/activation'] == 'closed'
                            for o in items if o['kind'] == 'PodTemplate'))

    def test_runtime_secrets_jobs_and_observation_state_are_excluded(self):
        items = select(RAW)['items']
        self.assertFalse(any(o['kind'] in {'Secret', 'Job'} for o in items))
        self.assertFalse(any(o['kind'] == 'ConfigMap' and o['metadata']['name'] in MUTABLE_STATE
                             for o in items))

    def test_unapproved_input_mutation_is_rejected(self):
        self.assertNotEqual(hashlib.sha256(RAW).digest(), hashlib.sha256(RAW + b' ').digest())
        with self.assertRaisesRegex(ValueError, 'bytes differ'):
            select(RAW + b' ')


if __name__ == '__main__':
    unittest.main()
