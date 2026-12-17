"""Independent read-only cleanup cannot turn uncertainty into acceptance."""
import json,subprocess,tempfile,unittest
from pathlib import Path
from native_archive import TAG
from native_cleanup import inspect_attempt


class Independent(unittest.TestCase):
    def verify(self,fault=None):
        with tempfile.TemporaryDirectory() as directory:
            p=Path(directory);old='sha256:'+'b'*64;current='sha256:'+'e'*64;reference='offline.invalid/astracode/observability-load:m014-reconcile-'+'f'*12
            (p/'result.json').write_text(json.dumps(dict(owner='a'*12,owner_pid=1234,prerequisites=dict(status='PASS',old_tag_image=old),retained_image_reference=reference,evidence_equivalence=dict(artifact=dict(root_digest=current)))))
            (p/'planned.json').write_text(json.dumps(dict(containers=['m014-focus-'+'a'*12+'-source','m014-focus-'+'a'*12+'-prometheus'],network='m014-focus-'+'a'*12)))
            (p/'returned-ids.json').write_text(json.dumps(dict(source='c'*64,prometheus='d'*64)))
            (p/'network-returned-id.json').write_text(json.dumps(dict(id='e'*64)))
            calls=[]
            def process(command,**kw):
                calls.append(command);args=command[3:];code=0;out='';error=''
                if args[:2]==['container','inspect']:
                    if fault=='timeout':raise subprocess.TimeoutExpired(command,3)
                    code=1;error='permission denied' if fault=='unknown' else 'Error response from daemon: No such container: '+args[2]
                elif args[:2]==['network','inspect']:code=1;error='Error response from daemon: network '+args[2]+' not found'
                elif args[:2]==['image','inspect']:
                    ident=old if args[2]==TAG else current
                    if fault=='reference' and args[2]==TAG:ident=current
                    out=json.dumps([dict(Id=ident)])
                return subprocess.CompletedProcess(command,code,out,error)
            result=inspect_attempt(p,process=process,pid_exists=lambda _:fault=='pid',lock_check=lambda:fault!='lock')
            self.assertFalse(any(c[3:4] in (['rm'],['stop'],['start'],['create'],['run'],['build']) or c[3:5] in (['image','tag'],['image','load'],['image','rm']) for c in calls))
            return result
    def test_resources_and_both_references_independently_verified(self):
        value=self.verify();self.assertEqual(value['status'],'VERIFIED');self.assertTrue(value['references_preserved'])
    def test_unknown_timeout_reference_pid_and_lock_cannot_pass(self):
        for fault in ('unknown','timeout','reference','pid','lock'):
            with self.subTest(fault=fault):self.assertEqual(self.verify(fault)['status'],'UNVERIFIED')


if __name__=='__main__':unittest.main()
