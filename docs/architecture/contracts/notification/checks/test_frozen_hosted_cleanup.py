"""Execute the shared hosted cleanup verifier with fake /proc/Docker only; no resources."""
import contextlib,io,json,os,sys,tempfile,types,unittest
from pathlib import Path
from unittest.mock import patch
from repository import ROOT

WORKFLOW=ROOT/'.github/workflows/notification-frozen-sql-campaign.yml'
SHARED_PREFETCH=ROOT/'scripts/notification/prefetch.sh'
CLEANUP=ROOT/'scripts/notification/verify_hosted_cleanup.py'
TOKEN='123-1-coordination-candidate'
MARKER=b'NOTIFICATION_FROZEN_INVOCATION='+TOKEN.encode()

class HostedCleanupGuard(unittest.TestCase):
    def invoke(self,processes=(),*,denied=False,exited=False,zombie=False,reused=False,containers='',expired=False,replacement=False,two_generations=False,replacement_zombie=False,all_containers=False,profile=False,stage='postflight',token=TOKEN,overrides=None,symlink_destination=False):
        code=CLEANUP.read_text()
        with tempfile.TemporaryDirectory() as tmp:
            folder=Path(tmp);proc=folder/'proc';proc.mkdir();evidence=folder/'evidence';evidence.mkdir()
            destination=evidence/'coordination' if profile else evidence
            if profile:
                if symlink_destination:
                    (folder/'other').mkdir();destination.symlink_to(folder/'other',target_is_directory=True)
                else:destination.mkdir()
            enrollment={'RUNNER_TEMP':str(evidence),'SOURCE_SHA':'a'*40}
            if all_containers:enrollment['CLEANUP_ALL_CONTAINERS']='1'
            if profile:enrollment['CLEANUP_EVIDENCE_DIR']=str(destination)
            enrollment.update(overrides or {})
            for number,comm,state,environment in processes:
                entry=proc/str(number);entry.mkdir()
                (entry/'stat').write_text(f'{number} ({comm}) {state} '+' '.join(['0']*18+['123']))
                (entry/'environ').write_bytes(environment)
            original_open=type(proc).open;original_read=type(proc).read_text;reads={}
            def fake_open(path,*args,**kwargs):
                if path.name=='environ' and args and args[0]=='rb' and denied:raise PermissionError('synthetic')
                if path.name=='environ' and args and args[0]=='rb' and (exited or replacement):
                    if replacement:
                        child=proc/'99';child.mkdir()
                        (child/'stat').write_text('99 (detached child) '+('Z' if replacement_zombie else 'S')+' '+' '.join(['0']*18+['456']))
                        (child/'environ').write_bytes(MARKER+b'\0')
                    path.unlink();(path.parent/'stat').unlink();path.parent.rmdir();raise FileNotFoundError('synthetic')
                if path.name=='environ' and args and args[0]=='rb' and zombie:
                    state=path.parent/'stat';state.write_text(state.read_text().replace(') S ',') Z '));raise PermissionError('synthetic')
                return original_open(path,*args,**kwargs)
            def fake_read(path,*args,**kwargs):
                if path.name=='stat' and path.parent.name=='99' and two_generations and path.exists():
                    grandchild=proc/'100';grandchild.mkdir()
                    (grandchild/'stat').write_text('100 (detached grandchild) S '+' '.join(['0']*18+['789']))
                    (grandchild/'environ').write_bytes(MARKER+b'\0')
                    path.unlink();(path.parent/'environ').unlink();path.parent.rmdir()
                    raise FileNotFoundError('synthetic final child exit')
                value=original_read(path,*args,**kwargs)
                if path.name=='stat' and reused:
                    reads[str(path)]=reads.get(str(path),0)+1
                    if reads[str(path)]>1:value=value[:-3]+'456'
                return value
            def fixture_path(*parts):
                return proc if parts==('/proc',) else Path(*parts)
            fake_pathlib=types.SimpleNamespace(Path=fixture_path)
            captured=io.StringIO();error=None
            with patch.dict(os.environ,enrollment,clear=True),patch.object(sys,'argv',['cleanup',stage,token]),patch.dict(sys.modules,{'pathlib':fake_pathlib}),patch('subprocess.check_output',return_value=containers) as docker,patch.object(type(proc),'open',fake_open),patch.object(type(proc),'read_text',fake_read),patch('time.monotonic',side_effect=[0,4] if expired else lambda:0),contextlib.redirect_stdout(captured):
                try:exec(compile(code,str(CLEANUP),'exec'),{})
                except SystemExit as exc:error=exc
            self.docker_calls=docker.call_args_list
            status=destination/('frozen-'+stage+'-cleanup.json')
            if profile:self.assertFalse((evidence/('frozen-'+stage+'-cleanup.json')).exists())
            return error,json.loads(status.read_text()) if status.exists() else None,captured.getvalue()

    def test_clean_and_unrelated_processes_pass_without_environment_disclosure(self):
        error,status,output=self.invoke([(12,'unrelated','S',b'SECRET=private\0NOTIFICATION_FROZEN_INVOCATION=other\0')])
        self.assertIsNone(error);self.assertEqual(status['fixture_processes'],0);self.assertNotIn('private',output)
    def test_every_compiler_and_detached_child_fails(self):
        for comm in ['go','compile','asm','link','detached child (arbitrary)']:
            with self.subTest(comm=comm):
                error,status,output=self.invoke([(12,comm,'S',MARKER+b'\0')])
                self.assertIsNotNone(error);self.assertEqual(status['fixture_processes'],1);self.assertNotIn(TOKEN,output)
    def test_marker_requires_exact_environment_entry(self):
        error,status,_=self.invoke([(12,'compile','S',b'PREFIX_'+MARKER+b'\0'+MARKER+b'-other\0')])
        self.assertIsNone(error);self.assertEqual(status['fixture_processes'],0)
    def test_same_uid_permission_uncertainty_fails_closed(self):
        error,status,_=self.invoke([(12,'compile','S',b'')],denied=True)
        self.assertIsNotNone(error);self.assertEqual(status['process_inspection_uncertain'],1)
    def test_confirmed_exit_race_is_harmless(self):
        error,status,_=self.invoke([(12,'compile','S',MARKER)],exited=True)
        self.assertIsNone(error);self.assertEqual(status['process_inspection_uncertain'],0)
    def test_zombies_before_and_during_inspection_are_harmless(self):
        for state,transition in [('Z',False),('S',True)]:
            error,status,_=self.invoke([(12,'compile',state,MARKER)],zombie=transition)
            self.assertIsNone(error);self.assertEqual(status['fixture_processes'],0)
    def test_pid_reuse_fails_closed(self):
        error,status,_=self.invoke([(12,'link','S',MARKER)],reused=True)
        self.assertIsNotNone(error);self.assertEqual(status['process_inspection_uncertain'],1)
    def test_environment_bound_fails_closed(self):
        error,status,_=self.invoke([(12,'link','S',b'x'*2097153)])
        self.assertIsNotNone(error);self.assertEqual(status['process_inspection_uncertain'],1)
    def test_scan_deadline_fails_closed(self):
        error,_,_=self.invoke([(12,'link','S',MARKER)],expired=True)
        self.assertIsNotNone(error)
    def test_remaining_container_fails(self):
        error,status,_=self.invoke(containers='container\n')
        self.assertIsNotNone(error);self.assertEqual(status['containers'],1)
    def test_default_container_scope_retains_exact_frozen_source_filter(self):
        error,status,_=self.invoke()
        self.assertIsNone(error);self.assertEqual(status['containers'],0)
        args=self.docker_calls[0].args[0]
        self.assertEqual(args,['docker','--context','default','ps','--all','--quiet','--filter','label=astracode.notification.fixture='+'a'*40])
    def test_all_container_preparation_scope_does_not_hide_unlabelled_containers(self):
        error,status,output=self.invoke(all_containers=True,containers='unlabelled\nforeign-label\n')
        self.assertIsNotNone(error);self.assertEqual(status['containers'],2)
        self.assertEqual(self.docker_calls[0].args[0],['docker','--context','default','ps','--all','--quiet'])
        self.assertNotIn('unlabelled',output);self.assertNotIn('foreign-label',output)
    def test_profile_evidence_is_written_only_to_the_selected_private_folder(self):
        error,status,output=self.invoke(profile=True,stage='prefetch-postflight',all_containers=True)
        self.assertIsNone(error);self.assertEqual(status['stage'],'prefetch-postflight')
        self.assertEqual(status['fixture_processes'],0);self.assertNotIn(TOKEN,output)
    def test_profile_evidence_cannot_follow_a_symlink(self):
        error,status,output=self.invoke(profile=True,symlink_destination=True)
        self.assertIsNotNone(error);self.assertIsNone(status);self.assertEqual(output,'');self.assertEqual(self.docker_calls,[])
    def test_unsafe_stage_token_source_mode_or_destination_reject_before_inspection(self):
        cases=[{'stage':'../postflight'},{'stage':'postflight\nsecret'},{'token':'bad\nmarker'},
               {'token':'x'*129},{'overrides':{'SOURCE_SHA':'branch-name'}},
               {'overrides':{'CLEANUP_ALL_CONTAINERS':'true'}},
               {'overrides':{'CLEANUP_EVIDENCE_DIR':'relative'}},
               {'overrides':{'CLEANUP_EVIDENCE_DIR':'/line\nbreak'}},
               {'overrides':{'CLEANUP_EVIDENCE_DIR':'/outside-runner-temp'}}]
        for case in cases:
            with self.subTest(case=case):
                error,status,output=self.invoke(**case)
                self.assertIsNotNone(error);self.assertIsNone(status);self.assertEqual(output,'')
                self.assertEqual(self.docker_calls,[])
    def test_marker_only_applies_to_timed_invocation(self):
        text=WORKFLOW.read_text()
        self.assertEqual(text.count('env NOTIFICATION_FROZEN_INVOCATION="$invocation_marker"'),1)
        self.assertNotIn('export NOTIFICATION_FROZEN_INVOCATION',text)
        self.assertNotIn('NOTIFICATION_FROZEN_INVOCATION:',text)

    def test_new_detached_child_after_census_parent_exit_fails_closed(self):
        error,status,_=self.invoke([(12,'compile','S',MARKER)],replacement=True)
        self.assertIsNotNone(error);self.assertEqual(status['fixture_processes'],0)
        self.assertEqual(status['new_live_identities'],1)
    def test_shared_prefetch_evidence_is_uploaded_without_raw_inspection(self):
        text=WORKFLOW.read_text()
        self.assertIn('${{ runner.temp }}/notification-prefetch/',text)
        self.assertIn('${{ runner.temp }}/notification-control/scripts/notification/prefetch-inputs/control.sha256',text)
        self.assertNotIn('${{ runner.temp }}/frozen-image.json',text)
        self.assertNotIn('${{ runner.temp }}/frozen-goose-download.',text)
        self.assertNotIn('${{ runner.temp }}/frozen-fixture/goose',text)

    def test_final_census_child_exit_hiding_unlisted_grandchild_fails_closed(self):
        error,status,_=self.invoke([(12,'compile','S',MARKER)],replacement=True,two_generations=True)
        self.assertIsNotNone(error);self.assertEqual(status['fixture_processes'],0)
        self.assertEqual(status['new_live_identities'],0)
        self.assertEqual(status['process_inspection_uncertain'],1)
    def test_new_final_census_zombie_is_unstable(self):
        error,status,_=self.invoke([(12,'compile','S',MARKER)],replacement=True,replacement_zombie=True)
        self.assertIsNotNone(error);self.assertEqual(status['new_live_identities'],1)


class HostedDownloadGuard(unittest.TestCase):
    def invoke_download(self, scenario):
        import hashlib, subprocess
        raw = SHARED_PREFETCH.read_text()
        start = raw.index('download_result=0\n')
        end = raw.index('begin_stage go_version', start)
        block = raw[start:end]
        # Substitute only immutable fixture bindings, exercising the actual shell gates
        # with a three-byte artifact and the real sha256sum implementation, no network.
        pin = 'cce6e6371670f0654adc0ece407b81a22e53ba51e24e17a80ff7a0e25cda8548'
        self.assertIn(pin, block)
        block = block.replace(pin, hashlib.sha256(b'abc').hexdigest()).replace('43765920', '3')
        fake = r'''
curl() {
  local output='' followed=0
  while test "$#" -gt 0; do
    case "$1" in
      --location) followed=1; shift ;;
      -o) output=$2; shift 2 ;;
      *) shift ;;
    esac
  done
  if test "$followed" -eq 0; then
    : > "$output"; printf '302 0 0\n'; return 0
  fi
  if test "$CASE" = digest; then printf bad > "$output"; else printf abc > "$output"; fi
  case "$CASE" in
    status) printf '302 3 1\n' ;;
    size) printf '200 2 1\n' ;;
    *) printf '200 3 1\n' ;;
  esac
  if test "$CASE" = transfer; then return 28; fi
  return 0
}
chmod() { printf 'executed\n' > "$RUNNER_TEMP/executed"; }
begin_stage() { :; }
'''
        with tempfile.TemporaryDirectory() as temporary:
            folder = Path(temporary)
            (folder / 'frozen-fixture').mkdir()
            (folder / 'evidence').mkdir()
            result = subprocess.run(
                ['bash', '-euo', 'pipefail', '-c', fake + '\n' + block],
                env={**os.environ, 'RUNNER_TEMP': temporary, 'PREFETCH_STATE_DIR':str(folder/'frozen-fixture'), 'PREFETCH_EVIDENCE_DIR':str(folder/'evidence'), 'CASE': scenario},
                capture_output=True, text=True, timeout=5,
            )
            return result.returncode, (folder / 'executed').exists(), {
                suffix: (folder / 'evidence' / ('goose-' + suffix + '.txt')).read_text()
                for suffix in ['response', 'bytes', 'sha256']
            }

    def test_https_redirect_success_reaches_checksum_before_execution(self):
        code, executed, metadata = self.invoke_download('success')
        self.assertEqual(code, 0)
        self.assertTrue(executed)
        self.assertEqual(metadata['response'], '200 3 1\n')
        self.assertEqual(metadata['bytes'].strip(), '3')
        self.assertNotIn('https:', ''.join(metadata.values()))

    def test_transfer_status_size_and_checksum_fail_before_execution(self):
        for scenario in ['transfer', 'status', 'size', 'digest']:
            with self.subTest(scenario=scenario):
                code, executed, metadata = self.invoke_download(scenario)
                self.assertNotEqual(code, 0)
                self.assertFalse(executed)
                self.assertTrue(metadata['sha256'])
                self.assertTrue(metadata['response'])

    def test_redirect_limits_protocol_and_sanitized_metadata_are_pinned(self):
        import shlex
        raw = SHARED_PREFETCH.read_text()
        command = shlex.split(raw[raw.index('curl --location'):raw.index('printf',raw.index('curl --location'))].replace('\\\n',' '))
        for flag, value in [('--proto', '=https'), ('--proto-redir', '=https'), ('--max-redirs', '3'),
                            ('--max-filesize', '43765920'), ('--retry', '0'), ('--max-time', '25')]:
            self.assertEqual(command[command.index(flag) + 1], value)
        self.assertIn('--location', command)
        self.assertEqual(command[command.index('--write-out') + 1], '%{http_code} %{size_download} %{num_redirects}\\n')
        self.assertNotIn('%{url_effective}', raw)
        self.assertIn('$PREFETCH_EVIDENCE_DIR/goose-response.txt', raw)
        self.assertNotIn('--show-error',raw)
