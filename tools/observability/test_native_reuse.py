"""Accepted workload reuse checks real fixture bytes; Docker inspection is doubled.

No Docker daemon, executable, image load, build or five-mode execution occurs.
"""
import argparse
import contextlib
import hashlib
import json
import runpy
import shutil
import subprocess
import sys
import tempfile
import unittest
from pathlib import Path
from types import SimpleNamespace
from unittest.mock import patch

import native_preflight as pre
from test_native_pair import evidence_fixture
from test_native_phase_c import Boundaries


def sha(path):
    return hashlib.sha256(Path(path).read_bytes()).hexdigest()


class Parsed(Exception):
    pass


class AcceptedReuse(unittest.TestCase):
    @contextlib.contextmanager
    def fixture(self, fault=None):
        with tempfile.TemporaryDirectory() as directory:
            root=Path(directory)
            boundary=Boundaries()
            manifest,original_receipt=evidence_fixture(root,boundary)
            receipt=root/pre.RECONCILIATION
            receipt.parent.mkdir(parents=True)
            shutil.copyfile(original_receipt,receipt)
            approved_receipt_sha=sha(receipt)
            tools=root/'native-tools'
            tools.mkdir()
            archive=tools/'load-fixture.tar'
            shutil.copyfile(manifest['archive'],archive)
            value=json.loads(receipt.read_text())
            images={boundary.image:boundary.image,
                    value['preserved_reference']:boundary.image,
                    pre.TAG:value['restored_root_digest']}
            original_images=dict(images)
            if fault=='archive-mutation':
                archive.write_bytes(archive.read_bytes()+b'unapproved archive change')
            elif fault=='source-change':
                (root/'input.go').write_bytes(b'changed executable source')
            elif fault=='receipt-hash':
                receipt.write_text(receipt.read_text()+'\n')
            elif fault=='preserved-mismatch':
                images[value['preserved_reference']]='sha256:'+'d'*64
            elif fault=='restored-mismatch':
                images[pre.TAG]='sha256:'+'d'*64
            commands=[]
            def inspect(command,**kwargs):
                commands.append(list(command))
                self.assertEqual(command[:5],['docker','--context','default','image','inspect'])
                self.assertEqual(len(command),6)
                self.assertEqual(kwargs['timeout'],3)
                reference=command[-1]
                if reference==boundary.image and fault in ('missing-immutable','unknown-immutable'):
                    error=('Error response from daemon: No such image: '+reference
                           if fault=='missing-immutable' else 'permission denied')
                    return subprocess.CompletedProcess(command,1,'',error)
                self.assertIn(reference,images)
                return subprocess.CompletedProcess(command,0,json.dumps([dict(Id=images[reference])]),'')
            with patch.object(pre,'ROOT',root),patch.object(pre,'RECONCILIATION_SHA256',approved_receipt_sha),patch('subprocess.run',side_effect=inspect):
                yield SimpleNamespace(root=root,archive=archive,manifest=manifest,
                                      commands=commands,images=images,original_images=original_images,
                                      image=boundary.image,receipt_sha=approved_receipt_sha)
            self.assertTrue(all(command[:5]==['docker','--context','default','image','inspect']
                                and len(command)==6 for command in commands),
                            'Accepted reuse must never run a workload or mutate an image')

    def test_accepted_bytes_and_modes_are_reused_without_changing_host_tags(self):
        with self.fixture() as f:
            result=pre.retained_runtime(f.archive)
            self.assertEqual(result['status'],'PASS')
            self.assertEqual(result['image'],f.image)
            self.assertEqual(result['archive_sha256'],sha(f.archive))
            self.assertEqual(result['archive_reference'],pre.TAG)
            self.assertEqual(result['reconciliation_receipt_sha256'],f.receipt_sha)
            self.assertFalse(result['fresh_mode_execution'])
            self.assertFalse(result['image_load_performed'])
            self.assertEqual(result['equivalence']['status'],'EQUIVALENT_FOR_REVIEWED_REUSE')
            self.assertEqual(result['equivalence']['evidence_files_verified'],8)
            self.assertEqual(result['equivalence']['executable_inputs_verified'],1)
            self.assertEqual({row['reference'] for row in result['host_references']},set(f.images))
            self.assertEqual(f.images,f.original_images,'The restored shared tag must remain untouched')
            self.assertEqual(len(f.commands),3)

    def test_changed_archive_source_or_receipt_fails_before_cache_or_runtime(self):
        for fault in ('archive-mutation','source-change','receipt-hash'):
            with self.subTest(fault=fault),self.fixture(fault) as f:
                with self.assertRaises(AssertionError):
                    pre.retained_runtime(f.archive)
                self.assertEqual(f.commands,[])
                self.assertEqual(f.images,f.original_images)

    def test_absent_or_unknown_immutable_image_cannot_trigger_load_or_execution(self):
        for fault in ('missing-immutable','unknown-immutable'):
            with self.subTest(fault=fault),self.fixture(fault) as f:
                with self.assertRaisesRegex(AssertionError,'unavailable or changed'):
                    pre.retained_runtime(f.archive)
                self.assertEqual(len(f.commands),1)
                self.assertEqual(f.images,f.original_images)

    def test_preservation_and_restored_shared_reference_must_both_match(self):
        for fault in ('preserved-mismatch','restored-mismatch'):
            with self.subTest(fault=fault),self.fixture(fault) as f:
                observed_before=dict(f.images)
                with self.assertRaisesRegex(AssertionError,'unavailable or changed'):
                    pre.retained_runtime(f.archive)
                self.assertEqual(f.images,observed_before,'Mismatch must never be repaired by reuse')


class WorkloadSelection(unittest.TestCase):
    def test_existing_default_and_explicit_reference_keep_the_load_path(self):
        scoped='offline.invalid/astracode/observability-load:m014-native-'+'a'*12
        for reference in (None,scoped):
            with self.subTest(reference=reference):
                args=SimpleNamespace(tools=Path('fixture-tools'))
                if reference is not None:args.workload_reference=reference
                expected=object()
                with patch.object(pre,'load_runtime',return_value=expected) as load,patch.object(pre,'retained_runtime',side_effect=AssertionError('Unexpected accepted reuse')):
                    self.assertIs(pre.runtime_evidence(args),expected)
                load.assert_called_once_with(args.tools/'load-fixture.tar',expected_tag=reference or pre.TAG)

    def test_opt_in_selects_read_only_evidence_instead_of_loading(self):
        args=SimpleNamespace(tools=Path('fixture-tools'),reuse_accepted_workload=True)
        expected=object()
        with patch.object(pre,'load_runtime',side_effect=AssertionError('Accepted reuse cannot load')),patch.object(pre,'retained_runtime',return_value=expected) as reuse:
            self.assertIs(pre.runtime_evidence(args),expected)
        reuse.assert_called_once_with(args.tools/'load-fixture.tar',expected_tag=pre.TAG)

    def test_workload_flags_preserve_legacy_defaults(self):
        parser=argparse.ArgumentParser()
        pre.workload_arguments(parser)
        with patch('subprocess.run',side_effect=AssertionError('Parsing must not execute')),patch.object(Path,'mkdir',side_effect=AssertionError('Parsing must not create output')):
            defaults=parser.parse_args([])
            explicit=parser.parse_args(['--workload-reference','scoped-reference','--reuse-accepted-workload'])
        self.assertEqual(defaults.workload_reference,pre.TAG)
        self.assertFalse(defaults.reuse_accepted_workload)
        self.assertEqual(explicit.workload_reference,'scoped-reference')
        self.assertTrue(explicit.reuse_accepted_workload)

    def test_actual_entrypoint_parsers_accept_scoped_reference_and_reuse(self):
        directory=Path(pre.__file__).parent
        scoped='offline.invalid/astracode/observability-load:m014-native-'+'a'*12
        cases={
            'native_preflight.py':['--tools','fixture-tools','--grafana-oci','fixture-grafana','--browser-module','fixture-module','--browser-executable','fixture-browser','--node-image','fixture-node','--output','never-created','--reuse-accepted-workload'],
            'native-acceptance.py':['--tools','fixture-tools','--grafana-oci','fixture-grafana','--browser-module','fixture-module','--browser-executable','fixture-browser','--node-image','fixture-node','--output','never-created','--preflight','fixture-preflight','--reuse-accepted-workload'],
            'native-stack.py':['--tools','fixture-tools','--grafana-oci','fixture-grafana','--node-image','fixture-node','--output','never-created','--kustomize','fixture-kustomize','--prerequisites','fixture-prerequisites'],
        }
        parse=argparse.ArgumentParser.parse_args
        for script,arguments in cases.items():
            def parsed(parser,*args,**kwargs):
                value=parse(parser,*args,**kwargs)
                self.assertEqual(value.workload_reference,scoped)
                if script!='native-stack.py':self.assertTrue(value.reuse_accepted_workload)
                raise Parsed()
            with self.subTest(script=script),patch('sys.argv',[script,*arguments,'--workload-reference',scoped]),patch.object(argparse.ArgumentParser,'parse_args',parsed),patch('subprocess.run',side_effect=AssertionError('No subprocess during parse')),patch.object(Path,'mkdir',side_effect=AssertionError('No output before parsed arguments')),patch('signal.signal'):
                with self.assertRaises(Parsed):
                    runpy.run_path(str(directory/script),run_name='__main__')


if __name__=='__main__':
    unittest.main()
