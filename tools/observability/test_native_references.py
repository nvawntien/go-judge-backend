"""R07: no shared-tag overwrite or unapproved load aliases."""
import contextlib,importlib.util,io,json,subprocess,tempfile,unittest
from pathlib import Path
from unittest.mock import patch
import native_archive as archive
import native_preflight as pre
from test_native_archive import Fixture,BINARY_SHA
import test_native_phase_c as owner_tests


class References(unittest.TestCase):
    def test_full_success_preserves_last_shared_reference(self):
        code,result,b=owner_tests.Composition().run_owner()
        self.assertEqual(code,0);self.assertEqual(b.tag,b.old);self.assertTrue(b.old_available)
        self.assertIsNone(b.owned_reference)
        mutations=[c[3:] for c,_,_,_ in b.commands if c[0]=='docker' and (c[3:4]==['build'] or c[3:5] in (['image','load'],['image','rm'],['image','tag']))]
        self.assertTrue(mutations);self.assertFalse(any(archive.TAG in c for c in mutations))
        self.assertFalse(any(c[:2]==['image','tag'] for c in mutations))
    def test_failure_and_partial_creation_preserve_shared_tag(self):
        for fault in ('failed-build','failed-load','uncertain-create','phase:isolated-pair-readiness','unexpected-alias','reference-collision'):
            with self.subTest(fault=fault):
                code,result,b=owner_tests.Composition().run_owner(fault)
                self.assertEqual(code,1);self.assertEqual(b.tag,b.old);self.assertTrue(b.old_available)
                self.assertFalse(any(c[3:5]==['image','tag'] for c,_,_,_ in b.commands))
                if fault=='reference-collision':
                    self.assertFalse(any(c[3:4]==['build'] or c[3:5]==['image','rm'] for c,_,_,_ in b.commands))
                if fault=='unexpected-alias':self.assertFalse(any(c[3:5]==['image','load'] for c,_,_,_ in b.commands))
    def test_unknown_or_mutated_reference_never_passes_cleanup(self):
        for fault in ('unknown-tag','shared-tag-mutation'):
            code,result,_=owner_tests.Composition().run_owner(fault);self.assertEqual(code,1)
            self.assertTrue(any(v['status']=='UNVERIFIED' for v in result['cleanup']))
    def test_all_archive_aliases_must_be_explicitly_allowed(self):
        owned='offline.invalid/astracode/observability-load:m014-phase-c-'+'a'*12
        for aliases in ([owned],[owned,archive.TAG]):
            f=Fixture();row=f.index([f.image()])
            with tempfile.TemporaryDirectory() as directory:
                path=Path(directory)/'fixture.tar';f.write(path,row,expected_tag=owned,aliases=aliases)
                if len(aliases)>1:
                    with self.assertRaisesRegex(ValueError,'tag alias'):archive.verify_archive(path,BINARY_SHA,expected_tag=owned)
                else:
                    self.assertEqual(archive.verify_archive(path,BINARY_SHA,expected_tag=owned)['loadable_references'],[owned])
                    with self.assertRaises(ValueError):archive.verify_archive(path,BINARY_SHA)
    def test_native_load_refuses_different_or_unknown_existing_reference(self):
        for unknown in (False,True):
            commands=[]
            def process(command,**kw):
                commands.append(command)
                return subprocess.CompletedProcess(command,1 if unknown else 0,'' if unknown else json.dumps([dict(Id='sha256:'+'b'*64)]),'daemon error' if unknown else '')
            with patch('native_preflight.archive_image',return_value='sha256:'+'a'*64),patch('subprocess.run',side_effect=process):
                with self.assertRaises(AssertionError):pre.load_runtime(Path('never-loaded.tar'))
            self.assertFalse(any(c[3:5]==['image','load'] for c in commands))
    def test_native_builder_refuses_collision_before_creating_output(self):
        path=Path(__file__).with_name('build-load.py');spec=importlib.util.spec_from_file_location('build_load',path);module=importlib.util.module_from_spec(spec);spec.loader.exec_module(module)
        for unknown in (False,True):
            with tempfile.TemporaryDirectory() as directory:
                output=Path(directory)/'not-created';commands=[]
                def process(command,**kw):
                    commands.append(command);return subprocess.CompletedProcess(command,1 if unknown else 0,'' if unknown else json.dumps([dict(Id='sha256:'+'b'*64)]),'permission denied' if unknown else '')
                with patch('subprocess.run',side_effect=process),self.assertRaises(AssertionError):module.main(['--output',str(output)])
                self.assertFalse(output.exists());self.assertEqual(len(commands),1);self.assertEqual(commands[0][3:5],['image','inspect'])


if __name__=='__main__':unittest.main()
