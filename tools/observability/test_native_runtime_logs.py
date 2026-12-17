"""Offline bounded CRI original-byte preservation; no Docker or Kubernetes."""
import hashlib,json,tempfile,unittest
from pathlib import Path
from unittest.mock import patch
import native_runtime_logs as logs

UID='11111111-2222-3333-4444-555555555555'
def row(ident,attempt=0,component='victorialogs',namespace='astracode-app'):
 return dict(id=ident,metadata=dict(name=component,attempt=attempt),labels={'io.kubernetes.pod.name':'victorialogs-test','io.kubernetes.pod.uid':UID,'io.kubernetes.pod.namespace':namespace},state='CONTAINER_RUNNING')

class RuntimeLogs(unittest.TestCase):
 def test_restarted_attempt_preserved_even_when_original_deleted(self):
  with tempfile.TemporaryDirectory() as tmp:
   root=Path(tmp);src=root/'pods';out=root/'private';directory=src/('astracode-app_victorialogs-test_'+UID)/'victorialogs';directory.mkdir(parents=True)
   first=row('a'*64);second=row('b'*64,1)
   (directory/'0.log').write_bytes(b'original failure\n')
   logs.observe([first],src,out,now=lambda:1)
   (directory/'0.log').unlink();(directory/'1.log').write_bytes(b'restarted\n')
   result=logs.observe([first,second],src,out,now=lambda:2)
   self.assertEqual((out/(first['id']+'.log')).read_bytes(),b'original failure\n')
   self.assertEqual((out/(second['id']+'.log')).read_bytes(),b'restarted\n')
   self.assertEqual(result['containers'][first['id']]['pod_uid'],UID)
   self.assertEqual(result['containers'][second['id']]['attempt'],1)
   self.assertEqual(result['containers'][first['id']]['sha256'],hashlib.sha256(b'original failure\n').hexdigest())
   self.assertTrue(any(e['kind']=='capture-unavailable' and e['container_id']==first['id'] for e in result['errors']))
 def test_restrict_components_namespace_paths_and_memory(self):
  with tempfile.TemporaryDirectory() as tmp:
   root=Path(tmp);src=root/'pods';out=root/'private';directory=src/('astracode-app_victorialogs-test_'+UID)/'victorialogs';directory.mkdir(parents=True)
   (directory/'0.log').write_bytes(b'0123456789');first=row('a'*64)
   with patch.object(logs,'PER_CONTAINER',4),patch.object(logs,'TOTAL',4):
    result=logs.observe([first,row('b'*64,component='auth-service'),row('c'*64,namespace='other')],src,out,now=lambda:1)
   self.assertEqual((out/(first['id']+'.log')).read_bytes(),b'6789')
   self.assertEqual(list(result['containers']),[first['id']]);self.assertTrue(result['containers'][first['id']]['truncated'])
   self.assertEqual(sum(p.stat().st_size for p in out.glob('*.log')),4)
   self.assertEqual((out/'index.json').stat().st_mode & 0o777,0o600)
 def test_outside_symlink_fails_closed(self):
  with tempfile.TemporaryDirectory() as tmp:
   root=Path(tmp);src=root/'pods';out=root/'private';directory=src/('astracode-app_victorialogs-test_'+UID)/'victorialogs';directory.mkdir(parents=True)
   secret=root/'outside';secret.write_text('sentinel');(directory/'0.log').symlink_to(secret)
   value=logs.observe([row('a'*64)],src,out,now=lambda:1)
   self.assertEqual(value['containers'],{});self.assertEqual(value['errors'][0]['kind'],'capture-unavailable')
   self.assertFalse(list(out.glob('*.log')))
 def test_private_handoff_is_scoped_and_repeated_after_atomic_replacement(self):
  with tempfile.TemporaryDirectory() as tmp:
   root=Path(tmp);fixture=root/'fixture';fixture.mkdir();out=fixture/'native-runtime-logs';out.mkdir()
   name='a'*64+'.log';(out/name).write_bytes(b'one');(out/'index.json').write_text('{}');(out/'unrelated').write_text('leave')
   calls=[]
   def chown(path,uid,gid,*,follow_symlinks):calls.append((Path(path),uid,gid,follow_symlinks))
   with patch.object(logs.os,'chown',side_effect=chown):
    logs.handoff_private(fixture,out,(1234,5678))
    (out/'index.next').write_text('{"second":true}');(out/'index.next').replace(out/'index.json')
    logs.handoff_private(fixture,out,(1234,5678))
   self.assertEqual({item[0] for item in calls},{out,out/name,out/'index.json'})
   self.assertTrue(all(item[1:]==(1234,5678,False) for item in calls))
   self.assertEqual((out.stat().st_mode & 0o777),0o700)
   self.assertEqual(((out/name).stat().st_mode & 0o777),0o600)
   self.assertEqual(((out/'index.json').stat().st_mode & 0o777),0o600)
   self.assertNotIn(out/'unrelated',[item[0] for item in calls])
   with self.assertRaises(ValueError):logs.handoff_private(fixture,root/'wrong',(1234,5678))
 def test_private_handoff_rejects_symlink_capture(self):
  with tempfile.TemporaryDirectory() as tmp:
   root=Path(tmp);fixture=root/'fixture';fixture.mkdir();out=fixture/'native-runtime-logs';out.mkdir()
   target=root/'outside';target.write_text('safe');(out/('a'*64+'.log')).symlink_to(target)
   with patch.object(logs.os,'chown'),self.assertRaises(ValueError):logs.handoff_private(fixture,out,(1234,5678))
   self.assertEqual(target.read_text(),'safe')
