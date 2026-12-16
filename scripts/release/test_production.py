"""Offline S1 projection tests using the repository's real accepted selection."""
from copy import deepcopy
from datetime import datetime, timedelta, timezone
import json
from pathlib import Path
import subprocess
import unittest

import yaml

from policy import Refused, digest
from production import ACCEPTANCE, FILES, SNAPSHOT, render, validate_evidence, verify_workloads

ROOT = Path(__file__).resolve().parents[2]


class Production(unittest.TestCase):
    @classmethod
    def setUpClass(cls):
        cls.input = {n: (ROOT/SNAPSHOT/'staging'/n).read_bytes() for n in (*FILES, 'release.json')}
        cls.release = json.loads(cls.input['release.json'])
        cls.output = render(cls.input, cls.release)
        cls.docs = [o for raw in cls.output.values() for o in yaml.safe_load_all(raw)]

    def test_runtime_and_boundaries(self):
        self.assertEqual(self.output, render(self.input, self.release))
        self.assertEqual(len(self.release['images']), 22)
        for raw in self.output.values():
            self.assertNotRegex(raw, rb'(?i)\bstaging\b|\bs2\b|10\.72\.|tester-lease|astras2')
        verify_workloads(self.docs, self.release)
        routes = [o for o in self.docs if o['kind'] in ('Ingress', 'IngressRoute')]
        self.assertEqual(len(routes), 1)
        self.assertEqual(routes[0]['spec']['routes'][0]['match'], 'Host(`astracode.app`)')
        self.assertEqual(routes[0]['spec']['tls'], {'secretName': 'production-tls'})
        for key in self.release['images']:
            bad = deepcopy(self.release)
            bad['images'][key] = "invalid:latest"
            with self.assertRaises(Refused):
                verify_workloads(self.docs, bad)

    def test_argo_manual(self):
        folder = ROOT/'infra/kubernetes/argocd-production/applications'
        apps = list(yaml.safe_load_all(subprocess.check_output(['kustomize','build',folder])))
        apps = [o for o in apps if o['kind']=='Application']
        self.assertEqual({o['metadata']['name'] for o in apps},
                         {'astracode-production','astracode-production-notification'})
        for app in apps:
            spec=app['spec']
            self.assertEqual(spec['project'], 'astracode-production')
            self.assertNotIn('automated', spec['syncPolicy'])
            self.assertEqual(spec['source']['targetRevision'], 'main')
            self.assertEqual(spec['source']['path'], str(SNAPSHOT/'production'))
            self.assertEqual(spec['destination']['server'], 'https://kubernetes.default.svc')
        self.assertEqual({a['spec']['source']['directory']['include'] for a in apps}, set(FILES))

    def test_fail_closed(self):
        now = datetime.now(timezone.utc)
        selection, observed = 'a'*40, 'b'*40
        evidence = dict(selection=selection, observed=observed, release=self.release,
            snapshots={k:digest(v) for k,v in self.input.items()}, verified_at=now.isoformat(),
            applications={k:dict(health='Healthy',sync='Synced',revision=observed)
                          for k in ('astracode-staging','astracode-staging-notification')},
            running={k:v for k,v in self.release['images'].items() if k not in ('kafka-init','migrate')},
            hooks={k:self.release['images'][k] for k in ('kafka-init','migrate')},
            checks=dict.fromkeys(ACCEPTANCE,'PASS'), limitations=[], profile='production-compatible')
        def verify(data):
            validate_evidence(data, selection, self.input, observed, now)
        verify(evidence)
        for key,value in [('observed',selection), ('selection',observed), ('running',{}),
                          ('verified_at',(now-timedelta(days=2)).isoformat()),
                          ('verified_at',(now+timedelta(seconds=1)).isoformat()),
                          ('applications',{}), ('hooks',{}), ('limitations',['missing']),
                          ('release',{}), ('snapshots',{}), ('profile','synthetic'),
                          ('checks',dict(evidence['checks'],judge='BLOCKED'))]:
            with self.subTest(key=key), self.assertRaises(Refused):
                verify(dict(evidence, **{key:value}))


if __name__ == '__main__':
    unittest.main()
