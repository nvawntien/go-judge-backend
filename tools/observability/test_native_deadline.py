import subprocess,unittest
from native_deadline import request_with_deadline,until_status
class Deadlines(unittest.TestCase):
 def test_remaining_budget_reaches_transport_and_timing_is_retained(self):
  times=iter([10,10.4]);timeline=[];calls=[]
  def run(argv,**kw):calls.append((argv,kw));return subprocess.CompletedProcess(argv,0,'403','')
  result=request_with_deadline(['curl','https://fixture'],timeline,run,deadline=10.5,clock=lambda:next(times),utc=lambda:100)
  self.assertEqual(result['status'],'403');self.assertEqual(calls[0][0][-1],'0.5');self.assertEqual(calls[0][1]['timeout'],.75);self.assertTrue(timeline[0]['timely'])
 def test_late_status_or_transport_failure_is_never_timely_success(self):
  for late in [True,False]:
   now=[0.]
   def request(deadline):now[0]=1.1 if late else 1.;return dict(status='403',exit=0 if late else 28)
   with self.assertRaises(AssertionError):until_status(request,403,timeout=1,clock=lambda:now[0],sleep=lambda n:None)
 def test_expired_deadline_never_invokes_transport(self):
  def run(*a,**k):self.fail('expired request executed')
  with self.assertRaises(AssertionError):request_with_deadline([],[],run,deadline=1,clock=lambda:1)
 def test_outer_absolute_deadline_preserves_existing_bound(self):
  now=[10.]
  def request(deadline):self.assertEqual(deadline,10.5);now[0]=10.4;return dict(status='403',exit=0)
  self.assertAlmostEqual(until_status(request,403,2,deadline=10.5,clock=lambda:now[0]),.4)
