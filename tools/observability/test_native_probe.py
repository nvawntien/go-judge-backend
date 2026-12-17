import json,unittest
from subprocess import CompletedProcess
from native_probe import classify

class ProbeEvidence(unittest.TestCase):
    def result(self,kind='network_denial',status=0,reason='timeout',exit=0):
        return CompletedProcess([],exit,json.dumps(dict(kind=kind,status=status,reason=reason,elapsed_ms=3)),'')
    def test_distinct_network_and_http_denials(self):
        for reason in ['timeout','refused','reset','unreachable']:
            value=self.result(reason=reason)
            self.assertEqual(classify(value,'network')['kind'],'network_denial')
            self.assertEqual(classify(value,'operator-denial')['kind'],'network_denial')
        value=self.result('http',403,'response')
        self.assertEqual(classify(value,'operator-denial')['status'],403)
        with self.assertRaises(AssertionError):classify(value,'network')
        with self.assertRaises(AssertionError):classify(self.result('http',200,'response'),'operator-denial')
    def test_execution_failure_or_unrelated_output_never_passes(self):
        for value in [self.result(exit=1),self.result(exit=2),CompletedProcess([],0,'denied or unreachable',''),
                      CompletedProcess([],0,'Error from server (Forbidden)',''),self.result('execution_error',0,'transport'),
                      self.result(reason='unknown')]:
            with self.subTest(value=value),self.assertRaises((RuntimeError,ValueError,AssertionError)):
                classify(value,'operator-denial')
