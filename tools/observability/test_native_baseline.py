"""R06: asynchronous baseline progression is offline, never discovery evidence."""
import copy
import datetime
import json
import subprocess
import unittest
from pathlib import Path
import native_samples as samples
import test_native_phase_c as owner_tests

ROOT=Path(__file__).resolve().parents[2]
HISTORICAL=json.loads(json.loads((ROOT/'docs/evidence/m0-14-phase-c-maintained-attempt/commands/0121-http.json').read_text())['body'])


class Baseline(unittest.TestCase):
    def test_exact_historical_empty_response_old_fails_new_waits(self):
        source=(ROOT/'tools/observability/fixtures/r06-target.py.txt').read_text()
        old=dict(LABELS=samples.LABELS,URL=samples.URL);exec(compile(source,'historical-native-samples.py','exec'),old)
        class Adapter:
            def http(self,*args):return copy.deepcopy(HISTORICAL)
        with self.assertRaisesRegex(AssertionError,'Exact single original Auth target'):old['target'](Adapter())
        result=samples.baseline_observation(Adapter(),now=1800000000,isolated=True)
        self.assertEqual(result['state'],samples.BaselineState.WAITING_FOR_TARGET.value)
        with self.assertRaises(AssertionError):samples.target(Adapter())

    def test_actual_owner_asynchronous_startup_then_strict_rejection_recovery(self):
        code,result,b=owner_tests.Composition().run_owner('async-startup')
        self.assertEqual(code,0,result.get('primary_failure'));self.assertEqual(result['phases_started'],owner_tests.PHASES)
        observations=result['sample_limit']['baseline_observations']
        self.assertEqual([v['state'] for v in observations],['WAITING_FOR_TARGET','WAITING_FOR_TARGET','WAITING_FOR_FIRST_SCRAPE','WAITING_FOR_QUERY_VISIBILITY','WAITING_FOR_QUERY_VISIBILITY','ACCEPTED'])
        self.assertGreater(result['sample_limit']['oversized_control']['completed_monotonic'],observations[-1]['monotonic'])
        self.assertEqual(result['sample_limit']['rejection']['target']['lastError'],'sample limit exceeded')
        self.assertEqual(result['sample_limit']['recovery']['target']['health'],'up')
        self.assertTrue(all('time=' in url for url,_ in b.http_calls if '/query?' in url))

    def test_failures_never_start_oversized_or_later_acceptance(self):
        for fault in ('empty-target','wrong-target','duplicate-target','malformed-api','unexpected-target','first-scrape-failure','wrong-query-identity','missing-query','stale-query','stale-scrape','future-scrape','late-baseline','baseline-source-failure'):
            with self.subTest(fault=fault):
                code,result,_=owner_tests.Composition().run_owner(fault)
                self.assertEqual(code,1);self.assertNotIn('oversized_control',result['sample_limit'])
                self.assertNotIn('valid-oversized-source',result['phases_started']);self.assertNotIn('rejection',result['sample_limit'])
                self.assertGreaterEqual(result['absolute_end_monotonic']-result['cleanup_started_monotonic'],30)

    def test_established_target_disappearance_is_fatal(self):
        code,result,_=owner_tests.Composition().run_owner('target-disappears')
        self.assertEqual(code,1);self.assertIn('baseline',result['sample_limit']);self.assertIn('oversized_control',result['sample_limit'])
        self.assertNotIn('reset_control',result['sample_limit'])

    def test_failed_recovery_is_not_success(self):
        code,result,_=owner_tests.Composition().run_owner('failed-recovery')
        self.assertEqual(code,1);self.assertIn('rejection',result['sample_limit']);self.assertNotIn('recovery',result['sample_limit'])

    def test_malformed_unknown_state_and_query_values_fail_closed(self):
        now=1800000000
        class Adapter:
            row=dict(labels=samples.LABELS,scrapePool='applications',scrapeUrl=samples.URL,health='up',lastError='',lastScrape=datetime.datetime.fromtimestamp(now,datetime.timezone.utc).isoformat())
            fault=None
            def http(self,*args):return dict(status='success',data=dict(activeTargets=[self.row]))
            def prom_at(self,expression,at):
                if expression.startswith('astra_fixture_sample'):return [{}] if self.fault=='synthetic' else []
                metric=dict(samples.LABELS,**({'__name__':'up'} if expression.startswith('up') else {}))
                v=[at,'1' if expression.startswith('up') else str(at)]
                if self.fault=='future-sample' and expression.startswith('timestamp'):v[1]=str(at+1)
                if self.fault=='invalid-up' and expression.startswith('up'):v[1]='NaN'
                if self.fault=='wrong-up-value' and expression.startswith('up'):v[1]='2'
                if self.fault=='malformed-value':v=None
                if self.fault=='wrong-evaluation-time':v[0]=at-1
                rows=[dict(metric=metric,value=v)]
                if self.fault=='multiple-query':rows*=2
                return rows
        for fault in ('future-sample','invalid-up','wrong-up-value','malformed-value','multiple-query','synthetic','wrong-evaluation-time'):
            f=Adapter();f.fault=fault
            with self.subTest(fault=fault),self.assertRaises((AssertionError,ValueError,TypeError)):
                samples.baseline_observation(f,now=now,isolated=True)
        f=Adapter();f.row=dict(f.row,health='unknown',lastError='',lastScrape=samples.NEVER_SCRAPED,lastScrapeDuration=0)
        self.assertEqual(samples.baseline_observation(f,now=now)['state'],'WAITING_FOR_FIRST_SCRAPE')
        for changes in (dict(lastError='failure'),dict(lastScrape='1970-01-01'),dict(lastScrapeDuration=1),dict(lastScrapeDuration=False),dict(health='down')):
            f=Adapter();f.row=dict(health='unknown',labels=samples.LABELS,scrapePool='applications',scrapeUrl=samples.URL,lastError='',lastScrape=samples.NEVER_SCRAPED,lastScrapeDuration=0,**{})
            f.row.update(changes)
            with self.assertRaises((AssertionError,ValueError)):samples.baseline_observation(f,now=now)

    def test_native_multi_target_selection_remains_strict(self):
        row=dict(labels=samples.LABELS,scrapePool='applications',scrapeUrl=samples.URL,health='up',lastError='',lastScrape='2027-01-15T08:00:00+00:00')
        other=dict(row,labels=dict(samples.LABELS,service='problem-service'))
        class Adapter:
            rows=[other,row]
            def http(self,*args):return dict(status='success',data=dict(activeTargets=self.rows))
        self.assertEqual(samples.target(Adapter()),row)
        with self.assertRaises(AssertionError):samples.target(Adapter(),isolated=True)
        f=Adapter();f.rows=[other]
        with self.assertRaises(AssertionError):samples.target(f,allow_empty=True)


if __name__=='__main__':unittest.main()
