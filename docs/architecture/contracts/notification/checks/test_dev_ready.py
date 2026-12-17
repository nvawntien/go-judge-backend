"""Approved local-only lifecycle policy; synthetic receipts never publish a real baseline."""
import unittest
from test_lifecycle import Fixture
class LocalPolicy(unittest.TestCase):
 def local(self):
  f=Fixture();f.review_rest();f.approve('inbox');c=f.child('inbox');c['implementation_base']='1'*40
  f.m['dev_ready']={'candidate_sha':'1'*40,'approval':f.ev('orchestrator_policy',scope='DEV-READY local only',allowed_children=['inbox','moderation','realtime']),'contract_revision':f.m['rest']['contracts']['notification-rest']['revision'],'rest_sha256':f.m['rest']['contracts']['notification-rest']['sha256']}
  f.start('inbox');return f
 def test_own_gate1_and_apply_enable_local_implementation(self):self.local().check()
 def test_no_approval_no_provisional_apply(self):
  f=self.local();f.m['dev_ready']['approval']=None
  with self.assertRaises(ValueError):f.check()
 def test_wrong_baseline_rejected(self):
  f=self.local();f.child('inbox')['implementation_base']='2'*40
  with self.assertRaises(ValueError):f.check()
 def test_provisional_merge_rejected(self):
  f=self.local();f.complete('inbox');f.merge('inbox')
  with self.assertRaisesRegex(ValueError,'cannot authorize'):f.check()

 def standing(self):
  f=self.local();p={'allowed_tasks':{k:[v+str(i).zfill(2) for i in range(1,n+1)] for k,v,n in [('inbox','A',6),('moderation','B',7),('realtime','C',6)]},'machines':'independent_contributor_machines','shared_host_authorized':False,'fixture_limits':{'containers':1,'cpus':1,'memory_bytes':536870912,'seconds_including_cleanup':300,'storage':'tmpfs_only','network':'local_loopback'},'preserved_gates':['independent_reviews','external_owners','schema_promotion','foundation_lifecycle','merge','staging_archive','deployment_activation'],'automatic_retry':False}
  ref=f.ev('orchestrator_policy',sha='1'*40,scope='DEV-READY standing member local development only',**p)
  f.m['ledger']['governance']['member_standing_authorization']=ref;f.m['dev_ready']['standing_authorization']=ref
  return f,f.m['ledger']['evidence'][ref]
 def test_standing_member_work_keeps_original_gate_and_baseline_checks(self):
  f,_=self.standing();f.task('inbox',4);f.check()
 def test_standing_does_not_authorize_shared_host(self):
  f,p=self.standing();p['shared_host_authorized']=True
  with self.assertRaisesRegex(ValueError,'shared host'):f.check()
 def test_standing_cannot_raise_resource_limits(self):
  f,p=self.standing();p['fixture_limits']['containers']=2
  with self.assertRaisesRegex(ValueError,'budget'):f.check()
 def test_standing_cannot_expand_to_central_children(self):
  f,p=self.standing();p['allowed_tasks']['email']=['D01']
  with self.assertRaisesRegex(ValueError,'assigned'):f.check()
 def test_standing_cannot_waive_external_owner_gates(self):
  f,p=self.standing();p['preserved_gates'].remove('external_owners')
  with self.assertRaisesRegex(ValueError,'waive'):f.check()
 def test_standing_cannot_publish_foundation_or_merge_features(self):
  f,_=self.standing();f.complete('inbox');f.merge('inbox')
  with self.assertRaisesRegex(ValueError,'cannot authorize'):f.check()
