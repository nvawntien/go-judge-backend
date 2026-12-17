"""Offline old-status failure and authorization-first acceptance; no native proof."""
import copy,subprocess,tempfile,unittest
from pathlib import Path
from unittest.mock import patch
from native_retirement import classify,verify_closure
from native_deadline import until_status,request_with_deadline

BOOT='68f4ceaa-c7e0-4875-b607-80d3965dcee1'
HOST_NS='time:[4026531834]'
AUTHORITY_NS='time:[4026533250]'

def domain(namespace=HOST_NS,seconds=0,nanoseconds=0):
 return dict(source='CLOCK_MONOTONIC',boot_id=BOOT,time_namespace=namespace,
  time_namespace_for_children=namespace,offset_source='/proc/self/timens_offsets',
  monotonic_offset=dict(seconds=seconds,nanoseconds=nanoseconds))

class Retirement(unittest.TestCase):
 def scenario(self,kind='revoked',verifier=verify_closure,injected_clock=True):
  now=[10.];rows=[];host=domain();authority=domain(AUTHORITY_NS)
  transition=dict(clock=copy.deepcopy(authority),started_monotonic=10.,committed_monotonic=10.01,
    before=dict(operation='op',monitoring='ready',operator_present=True),after=dict(operation='op',monitoring='retired',operator_present=False))
  if kind in ['no-grant','cached-positive']:transition['before']['operator_present']=False
  if kind=='missing-grant':del transition['before']['operator_present']
  if kind=='ambiguous-grant':transition['before']['operator_present']=1
  if kind=='missing':del transition['after']['monitoring']
  if kind=='inconsistent':transition['after']['operation']='wrong'
  if kind=='wallclock':transition['committed_monotonic']=1796539066.
  if kind=='clock-domain':transition['clock']['boot_id']='95526baa-707d-4e55-bc67-f9c3cfa43fea'
  if kind=='clock-source':transition['clock']['source']='CLOCK_REALTIME'
  if kind=='missing-offset':del transition['clock']['monotonic_offset']
  if kind=='unequal-offset':transition['clock']['monotonic_offset']['nanoseconds']=1
  if kind=='malformed-offset':transition['clock']['monotonic_offset']['seconds']=True
  if kind=='unbound-offset':transition['clock']['time_namespace_for_children']=HOST_NS
  def retire():now[0]=10.02;return transition
  def probe(deadline):
   initial=not rows
   now[0]+=.01
   status='200' if initial or now[0]<11.9 else '403'
   if not initial:
    if kind in ('404','502','late200'):status={'404':'404','502':'502','late200':'200'}[kind]
    if kind=='expired':status='403'
   decision=dict(accepted=status=='200',monotonic=now[0],clock=copy.deepcopy(authority))
   if kind=='audit-missing-clock':del decision['clock']
   if kind=='audit-unequal-offset':decision['clock']['monotonic_offset']['seconds']=1
   if kind=='audit-clock-source':decision['clock']['source']='CLOCK_BOOTTIME'
   if kind=='audit-clock-boot':decision['clock']['boot_id']='95526baa-707d-4e55-bc67-f9c3cfa43fea'
   if kind=='audit-unbound-offset':decision['clock']['time_namespace_for_children']=HOST_NS
   # A later valid denial must not conceal one earlier unproven clock record.
   if kind=='audit-one-invalid' and initial:decision['clock']['monotonic_offset']['nanoseconds']=1
   rows.append(decision)
   if kind=='late' and not initial:now[0]=deadline+.1
   return dict(exit=28 if kind=='transport' and not initial else 0,status=status)
  # Positive request completes before the actual transition interval.
  transition['started_monotonic']=10.01;transition['committed_monotonic']=10.015 if kind!='wallclock' else 1796539066.
  options=dict(clock_id=host) if injected_clock else {}
  return verifier(probe,retire,lambda:kind!='unavailable',lambda:[] if kind=='no-audit' else rows,clock=lambda:now[0],sleep=lambda n:now.__setitem__(0,now[0]+n),**options)
 def test_old_accepts_cached_positive_without_current_grant_new_refuses(self):
  import inspect,native_retirement
  code=inspect.getsource(verify_closure)
  line="    assert transition['before']['operator_present'] is True, 'Current authoritative operator grant required'\n"
  self.assertIn(line,code);namespace=dict(vars(native_retirement));exec(code.replace(line,''),namespace)
  for kind in ['no-grant','missing-grant','cached-positive','ambiguous-grant']:
   with self.subTest(kind=kind):
    self.assertEqual(self.scenario(kind,verifier=namespace['verify_closure'])['status'],'PASS')
    with self.assertRaises((AssertionError,KeyError)):self.scenario(kind)
 def test_active_positive_revoked_and_expired_route_available(self):
  for kind in ('revoked','expired'):
   result=self.scenario(kind);self.assertEqual(result['status'],'PASS');self.assertLessEqual(result['first_denial_monotonic'],result['security_deadline'])
 def test_recorded_namespace_mismatch_old_equality_fails_proven_offsets_pass(self):
  import native_retirement
  # These are the exact namespace IDs/boot/source recorded by the failed run.
  # Offset proof below is test input, not a retrospective claim about that run.
  self.assertEqual(domain()['time_namespace'],HOST_NS)
  self.assertEqual(domain(AUTHORITY_NS)['time_namespace'],AUTHORITY_NS)
  def old_equality(left,right):
   assert left==right,'Unproven monotonic clock domain'
  with patch.object(native_retirement,'comparable_clocks',side_effect=old_equality):
   with self.assertRaisesRegex(AssertionError,'Unproven monotonic clock domain'):self.scenario()
  result=self.scenario()
  self.assertEqual(result['status'],'PASS')
  self.assertEqual(result['clock']['time_namespace'],HOST_NS)
  self.assertEqual(result['transition']['clock']['time_namespace'],AUTHORITY_NS)
  self.assertEqual(result['security_deadline']-result['started_monotonic'],2)
  self.assertEqual(result['observation_deadline']-result['started_monotonic'],3)
 def test_unproven_transition_and_each_audit_clock_fail_closed(self):
  for kind in ('clock-domain','clock-source','missing-offset','unequal-offset','malformed-offset','unbound-offset','audit-missing-clock','audit-unequal-offset','audit-clock-source','audit-clock-boot','audit-unbound-offset','audit-one-invalid'):
   with self.subTest(kind=kind),self.assertRaises((AssertionError,KeyError,ValueError)):self.scenario(kind)
 def test_real_observer_clock_rechecked_but_injected_clock_stays_injected(self):
  with patch('native_retirement.clock_identity',side_effect=AssertionError('Injected domain must not read real procfs')):
   self.assertEqual(self.scenario()['status'],'PASS')
  with patch('native_retirement.clock_identity',side_effect=[domain(),domain()]) as read:
   self.assertEqual(self.scenario(injected_clock=False)['status'],'PASS');self.assertEqual(read.call_count,2)
  with patch('native_retirement.clock_identity',side_effect=[domain(),domain(seconds=1)]),self.assertRaisesRegex(AssertionError,'Observer time namespace changed'):
   self.scenario(injected_clock=False)
 def test_errors_never_satisfy_authorization_and_no_late_success(self):
  for kind in ('404','502','late200','transport','late','unavailable','missing','inconsistent','wallclock','clock-domain','no-audit','no-grant','missing-grant','cached-positive','ambiguous-grant'):
   with self.subTest(kind=kind),self.assertRaises((AssertionError,KeyError)):self.scenario(kind)
 def test_old_integrated_exact403_assertion_fails_same_backend_shutdown_trace(self):
  now=[0.]
  def probe(deadline):
   now[0]+=.05;return dict(exit=0,status='200' if now[0]<.12 else '502' if now[0]<1.75 else '404')
  with self.assertRaises(AssertionError):until_status(probe,403,timeout=3,clock=lambda:now[0],sleep=lambda n:now.__setitem__(0,now[0]+n))
  self.assertEqual(self.scenario()['status'],'PASS')
 def test_404_requires_independent_route_state_and_never_denial(self):
  state=dict(monitoring='retired',operator_present=False,operation='op')
  route=dict(source='traefik-dynamic-readback',router_present=False,operation='op')
  self.assertEqual(classify('404',lifecycle=state,routing=route),'verified-route-retirement')
  for bad in ({},dict(route,operation='wrong'),dict(route,router_present=True),dict(route,source='inferred-from-status')):
   self.assertEqual(classify('404',lifecycle=state,routing=bad),'unverified-response')
  self.assertEqual(classify('502',lifecycle=state,routing=route),'backend-unavailable')
 def test_timeout_keeps_original_transport_provenance(self):
  rows=[];clock=iter([1.,1.51])
  def run(*a,**kw):raise subprocess.TimeoutExpired(a[0],kw['timeout'])
  value=request_with_deadline(['curl'],rows,run,deadline=1.5,clock=lambda:next(clock),utc=lambda:123.)
  self.assertEqual(value['exit'],124);self.assertEqual(rows[0]['started_utc'],123.);self.assertFalse(rows[0]['timely'])

class ClockProof(unittest.TestCase):
 def proc(self,root,offsets='monotonic -12 345678901\nboottime 27 0\n'):
  proc=Path(root);(proc/'self/ns').mkdir(parents=True);(proc/'sys/kernel/random').mkdir(parents=True)
  (proc/'self/ns/time').symlink_to(AUTHORITY_NS)
  (proc/'self/ns/time_for_children').symlink_to(AUTHORITY_NS)
  (proc/'self/timens_offsets').write_text(offsets);(proc/'sys/kernel/random/boot_id').write_text(BOOT+'\n')
  return proc
 def test_kernel_proof_parses_signed_offsets_with_current_namespace_binding(self):
  from native_retirement import clock_identity,comparable_clocks
  with tempfile.TemporaryDirectory() as root:
   actual=clock_identity(proc=self.proc(root))
   self.assertEqual(actual,domain(AUTHORITY_NS,seconds=-12,nanoseconds=345678901))
   comparable_clocks(actual,domain(seconds=-12,nanoseconds=345678901))
 def test_missing_duplicate_malformed_or_out_of_range_kernel_offsets_refused(self):
  from native_retirement import clock_identity
  for raw in ('','monotonic 0 0\n','boottime 0 0\n','monotonic 0 0\nmonotonic 0 0\nboottime 0 0\n','monotonic 0 1000000000\nboottime 0 0\n','monotonic 0 -1\nboottime 0 0\n','monotonic 1.5 0\nboottime 0 0\n','monotonic true 0\nboottime 0 0\n','monotonic 0 NaN\nboottime 0 0\n','monotonic 0 0\nboottime 0 1000000000\n','monotonic 0 0\nboottime 0 0\nunknown 0 0\n'):
   with self.subTest(raw=raw),tempfile.TemporaryDirectory() as root:
    proc=self.proc(root,raw)
    with self.assertRaises((AssertionError,ValueError)):clock_identity(proc=proc)
  with tempfile.TemporaryDirectory() as root:
   proc=self.proc(root);(proc/'self/timens_offsets').unlink()
   with self.assertRaises(FileNotFoundError):clock_identity(proc=proc)
 def test_child_namespace_mismatch_and_namespace_change_during_read_refused(self):
  from native_retirement import clock_identity
  with tempfile.TemporaryDirectory() as root:
   proc=self.proc(root);child=proc/'self/ns/time_for_children';child.unlink();child.symlink_to(HOST_NS)
   with self.assertRaisesRegex(AssertionError,'Active and child time namespaces differ'):clock_identity(proc=proc)
  with tempfile.TemporaryDirectory() as root:
   proc=self.proc(root);original=Path.readlink;reads=[0]
   def changed(path):
    if path==proc/'self/ns/time':
     reads[0]+=1
     if reads[0]>1:return Path(HOST_NS)
    return original(path)
   with patch.object(Path,'readlink',changed),self.assertRaisesRegex(AssertionError,'Time namespace changed while reading offset'):clock_identity(proc=proc)
 def test_descriptor_requires_complete_typed_clock_proof(self):
  from native_retirement import comparable_clocks
  cases=[]
  for key in domain():
   row=domain();del row[key];cases.append((key,row))
  for field,value in [('source','CLOCK_REALTIME'),('boot_id','invalid'),('time_namespace','not-a-namespace'),('time_namespace_for_children',AUTHORITY_NS),('offset_source','inferred-zero')]:
   row=domain();row[field]=value;cases.append((field,row))
  for field,value in [('seconds',True),('seconds',0.),('nanoseconds',False),('nanoseconds',-1),('nanoseconds',1000000000)]:
   row=domain();row['monotonic_offset'][field]=value;cases.append((field,row))
  for label,row in cases:
   with self.subTest(field=label),self.assertRaises((AssertionError,KeyError,TypeError,ValueError)):comparable_clocks(row,domain())
  for value in [domain(seconds=1),domain(nanoseconds=1),dict(domain(),boot_id='95526baa-707d-4e55-bc67-f9c3cfa43fea')]:
   with self.assertRaises(AssertionError):comparable_clocks(value,domain())

class PhysicalShutdown(unittest.TestCase):
 def test_backend_loss_is_only_diagnostic_and_requires_independent_retirement(self):
  import json,tempfile
  from pathlib import Path
  from unittest.mock import patch
  from native_retirement import observe_shutdown
  for defect in [None,'null-endpoints','200','transport','process','state','endpoint','unknown-endpoint']:
   with self.subTest(defect=defect),tempfile.TemporaryDirectory() as tmp:
    root=Path(tmp);public=root/'public.json';public.write_text(json.dumps(dict(cert_directory=tmp,host='fixture.invalid',node_ip='private')))
    class Fixture:
     def control(self,mode):return dict(monitoring='ready' if defect=='state' else 'retired')
     def kube(self,*args):
      if defect=='null-endpoints':return dict(items=[dict(endpoints=None)])
      return dict(items=[dict(endpoints=[dict(conditions=dict(ready=True) if defect=='endpoint' else {})])] if defect in ['endpoint','unknown-endpoint'] else [])
    class Child:
     def poll(self):return 1 if defect=='process' else 0
     def wait(self,timeout):return self.poll()
    def run(command,**kwargs):return subprocess.CompletedProcess(command,28 if defect=='transport' else 0,'200' if defect=='200' else '404','')
    if defect not in [None,'null-endpoints']:
     with self.assertRaises(AssertionError):observe_shutdown(Fixture(),public,Child(),root/'requests.json',run)
    else:
     result=observe_shutdown(Fixture(),public,Child(),root/'requests.json',run)
     self.assertEqual(result['status'],'PASS');self.assertIn('not authorization',result['scope'])
     self.assertNotIn('authorization_decisions',result)
