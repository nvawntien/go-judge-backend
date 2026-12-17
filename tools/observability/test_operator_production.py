"""Regressions against the integrated production operator access boundary."""
import base64
from email.message import Message
import hashlib
from pathlib import Path
import sys
import unittest
from datetime import datetime, timedelta, timezone
from types import SimpleNamespace
from unittest.mock import patch

ROOT = Path(__file__).resolve().parents[2]
sys.path.insert(0, str(ROOT / 'infra/azure/lifecycle'))
import operator_access


class OperatorProduction(unittest.TestCase):
    def test_cache_cannot_extend_grant_after_slow_failed_or_expired_reply(self):
        wall=datetime(2026,12,6,tzinfo=timezone.utc);elapsed=[0.0];calls=[]
        value=dict(observability_operator=True,until=(wall+timedelta(seconds=2)).isoformat(),
                   host='grafana.testing.invalid',peers=['10.42.0.1'],fingerprints=[hashlib.sha256(b'leaf').hexdigest()])
        h=Message()
        for key,item in {'X-Forwarded-Tls-Client-Cert':base64.b64encode(b'leaf').decode(),
                         'X-Forwarded-Host':value['host'],'X-Forwarded-Proto':'https',
                         'X-Forwarded-Method':'GET','X-Forwarded-Uri':'/login'}.items():h[key]=item
        def call(method):
            calls.append(elapsed[0])
            if len(calls)==1:return value
            elapsed[0]+=1
            raise TimeoutError('synthetic authority outage')
        clock=SimpleNamespace(now=lambda tz:wall+timedelta(seconds=elapsed[0]),fromisoformat=datetime.fromisoformat)
        lease=operator_access.OperatorLease(lambda:SimpleNamespace(call=call))
        with patch.object(operator_access,'datetime',clock),patch.object(operator_access.time,'monotonic',lambda:elapsed[0]):
            self.assertTrue(lease.permits(h,'10.42.0.1'))
            elapsed[0]=1.99;self.assertTrue(lease.permits(h,'10.42.0.1'))
            self.assertEqual(calls,[0.0])
            elapsed[0]=2;self.assertFalse(lease.permits(h,'10.42.0.1'))
            self.assertEqual(lease.value,{})
            self.assertEqual(lease.until,0)
            self.assertFalse(lease.permits(h,'10.42.0.1'))
            def expired(method):
                elapsed[0]+=2
                return dict(value,until=(wall+timedelta(seconds=elapsed[0]-1)).isoformat())
            lease.activation=lambda:SimpleNamespace(call=expired)
            self.assertFalse(lease.permits(h,'10.42.0.1'))
            self.assertEqual(lease.value,{})

    def test_leaf_only_chain_and_one_header_bounds(self):
        # These public bytes test framing. TLS validates real certificate chains.
        leaf, issuer, other = b'synthetic public leaf', b'issuer', b'unrostered'
        def header(parts):
            value = Message()
            value['X-Forwarded-Tls-Client-Cert'] = ','.join(base64.b64encode(x).decode() for x in parts)
            return value
        fingerprint = hashlib.sha256(leaf).hexdigest()
        self.assertEqual(operator_access.certificate_fingerprint(header([leaf])), fingerprint)
        self.assertEqual(operator_access.certificate_fingerprint(header([leaf, issuer, other, b'root'])), fingerprint)
        self.assertNotEqual(operator_access.certificate_fingerprint(header([other, leaf])), fingerprint)
        for parts in [[], [leaf, b''], [leaf, leaf], [leaf, issuer, other, b'four', b'five']]:
            self.assertIsNone(operator_access.certificate_fingerprint(header(parts)))
        for name in ['X-Forwarded-Tls-Client-Cert', 'x-forwarded-tls-client-cert']:
            value = header([leaf]); value[name] = value['X-Forwarded-Tls-Client-Cert']
            self.assertIsNone(operator_access.certificate_fingerprint(value))
        for raw in ['', '%%%%', '-----BEGIN CERTIFICATE-----broken', 'x' * 16385]:
            value = Message(); value['X-Forwarded-Tls-Client-Cert'] = raw
            self.assertIsNone(operator_access.certificate_fingerprint(value))

    def test_integrated_route_and_overlay_preserve_full_matcher(self):
        value = (ROOT / 'infra/kubernetes/observability/ingress.yaml').read_text()
        self.assertNotIn('trustForwardHeader:', value)
        self.assertIn('maxResponseBodySize: 4096', value)
        self.assertIn('authRequestHeaders:\n      - X-Forwarded-Tls-Client-Cert\n', value)
        self.assertIn('alpnProtocols: [http/1.1]', value)
        self.assertIn('amount: 8', value)
        self.assertLess(value.index('        - name: observability-operator-concurrency'), value.index('        - name: observability-operator-session'))
        self.assertIn('request_queue_size = 32', (ROOT / 'infra/azure/lifecycle/edge_lease.py').read_text())
        suffix = ' && !PathPrefix(`/api/live`) && !HeaderRegexp(`Upgrade`, `.+`) && !HeaderRegexp(`Connection`, `(?i)upgrade`)'
        self.assertIn('Host(`grafana.inactive.invalid`)' + suffix, value)
        for slot, host in [('testing', 'grafana.testing.invalid'), ('staging', 'grafana.staging.astracode.app')]:
            overlay = (ROOT / 'infra/kubernetes/overlays' / slot / 'kustomization.yaml').read_text()
            self.assertIn('Host(`' + host + '`)' + suffix, overlay)
