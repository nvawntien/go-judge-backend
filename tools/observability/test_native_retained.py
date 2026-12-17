"""Retained history must survive even when fresh logs/health still look good."""
import copy
import datetime
import json
import tempfile
import unittest
from pathlib import Path
from unittest.mock import patch
from urllib.parse import parse_qs, urlparse

from native_samples import LABELS, URL
from native_retained import capture, verify

NOW = 1796553000.0


def date(value):
    return datetime.datetime.fromtimestamp(value, datetime.timezone.utc).isoformat().replace('+00:00', 'Z')


class Backend:
    # This is the real committed Grafana frame shape: Time/Line/labels, not a
    # substring search. Old and fresh data exist independently in this double.
    meta = dict(image='locked-node', prefix='fixture', nodes=dict(app='app', judge='judge'), ids=dict(app='original-app', judge='original-judge'), host_pids=dict(app=1, judge=2), work='private')

    def __init__(self):
        self.fault = None
        self.calls = []
        self.fresh_up = 1
        self.fresh_log_exists = True
        self.sentinel_exists = True
        self.old = dict(Time=(NOW - 2) * 1000, Line='Synthetic fixture verdict', labels=dict(environment='s3', service='submission-service', collector='alloy', event='submission.verdict.persisted', timestamp=date(NOW - 2), submission_id='889', correlation_id='52529cb9-bf22-45af-b6d0-1bedd48fa5db', attempt_id='67f6e1ee-e889-4582-abf1-e54f71a63424', verdict='ACCEPTED'))

    def http(self, service, path, **values):
        self.calls.append((service, path, copy.deepcopy(values)))
        if service == 'grafana':
            assert values['auth'] == 'admin' and values['method'] == 'POST'
            rows = [] if self.fault == 'missing-log' else [copy.deepcopy(self.old)]
            if rows and self.fault == 'fresh-only-log':
                rows[0]['labels']['submission_id'] = '99999'
                rows[0]['Time'] += 120000
                rows[0]['labels']['timestamp'] = date(NOW + 118)
            if rows and self.fault == 'changed-log':
                rows[0]['Line'] = 'different historical message'
            if rows and self.fault == 'changed-correlation':
                rows[0]['labels']['correlation_id'] = '33d92eb3-0f05-44c7-a161-fac76f28506a'
            if rows and self.fault == 'changed-diagnostic-field':
                rows[0]['labels']['verdict'] = 'WRONG_ANSWER'
            if rows and self.fault == 'sensitive':
                rows[0]['labels']['source_code'] = 'M014_CENTRAL_SENSITIVE_SENTINEL'
            return dict(results=dict(A=dict(status=200, frames=[dict(schema=dict(fields=[dict(name=n) for n in ('Time', 'Line', 'labels')]), data=dict(values=[[row[name] for row in rows] for name in ('Time', 'Line', 'labels')]))])))
        if path.startswith('/api/v1/targets'):
            return dict(status='success', data=dict(activeTargets=[dict(labels=LABELS, scrapePool='applications', scrapeUrl=URL, health='up', lastError='', lastScrape=date(NOW - 1))]))
        query = parse_qs(urlparse(path).query)
        at = float(query['time'][0]);expression = query['query'][0]
        labels = dict(LABELS, **({'__name__': 'up'} if expression.startswith('up') else {}))
        value = '1' if expression.startswith('up') else str(NOW - 1)
        if self.fault == 'changed-old-up' and expression.startswith('up'):
            value = '0'
        if self.fault == 'fresh-only-metric' and expression.startswith('timestamp'):
            value = str(NOW + 119)
        if self.fault == 'wrong-metric-identity':
            labels['instance'] = 'different-auth:9400'
        rows = [] if self.fault == 'missing-metric' else [dict(metric=labels, value=[at, value])]
        return dict(status='success', data=dict(resultType='vector', result=rows))


class RetainedHistory(unittest.TestCase):
    def prepare(self, directory):
        f = Backend();before = directory / 'retained-before.json'
        with patch('native_retained.time.time', return_value=NOW):
            self.assertEqual(capture(f, before)['status'], 'PASS')
        return f, before

    def test_same_old_log_and_metric_pass_at_original_fixed_time(self):
        with tempfile.TemporaryDirectory() as directory:
            root = Path(directory);f, before = self.prepare(root);at = len(f.calls)
            with patch('native_retained.time.time', return_value=NOW + 180):
                result = verify(f, before, root / 'retained-after.json')
            self.assertEqual(result['status'], 'PASS')
            self.assertEqual(result['log']['labels']['submission_id'], '889')
            self.assertEqual(result['prometheus']['evaluation_time'], NOW)
            for service, path, values in f.calls[at:]:
                if service == 'prometheus':
                    self.assertEqual(float(parse_qs(urlparse(path).query)['time'][0]), NOW)
                else:
                    self.assertIn('submission_id:"889"', values['data']['queries'][0]['expr'])
                    self.assertEqual(values['data']['from'], str(int((NOW - 2) * 1000) - 1000))
            self.assertEqual(json.loads((root / 'retained-after.json').read_text())['status'], 'PASS')

    def test_fresh_healthy_data_and_sentinel_cannot_replace_old_history(self):
        for fault in ('missing-log', 'fresh-only-log', 'changed-log', 'changed-correlation', 'changed-diagnostic-field', 'missing-metric', 'changed-old-up', 'fresh-only-metric', 'wrong-metric-identity'):
            with self.subTest(fault=fault), tempfile.TemporaryDirectory() as directory:
                root = Path(directory);f, before = self.prepare(root);f.fault = fault
                # The previous sentinel/fresh-only observations still pass.
                self.assertTrue(f.sentinel_exists and f.fresh_log_exists)
                self.assertEqual(f.fresh_up, 1)
                with patch('native_retained.time.time', return_value=NOW + 180), self.assertRaises(AssertionError):
                    verify(f, before, root / 'retained-after.json')
                result = json.loads((root / 'retained-after.json').read_text())
                self.assertEqual(result['status'], 'BLOCKED')
                self.assertTrue(result['observations'])

    def test_wrong_fixture_and_preexisting_receipt_fail_closed(self):
        with tempfile.TemporaryDirectory() as directory:
            root = Path(directory);f, before = self.prepare(root)
            f.meta = copy.deepcopy(f.meta);f.meta['ids']['app'] = 'replaced'
            with patch('native_retained.time.time', return_value=NOW + 180), self.assertRaises(AssertionError):
                verify(f, before, root / 'retained-after.json')
            with self.assertRaises(AssertionError):
                capture(f, before)

    def test_excluded_field_is_not_copied_into_diagnostics(self):
        with tempfile.TemporaryDirectory() as directory:
            root = Path(directory);f = Backend();f.fault = 'sensitive'
            with self.assertRaises(AssertionError):
                capture(f, root / 'retained-before.json')
            self.assertNotIn('M014_CENTRAL_SENSITIVE_SENTINEL', (root / 'retained-before.json').read_text())


if __name__ == '__main__':
    unittest.main()
