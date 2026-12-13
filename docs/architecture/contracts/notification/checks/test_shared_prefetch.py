"""Complete actual shared preparation script with fake curl/Go/Docker; no resources."""
import hashlib
import json
import os
import subprocess
import shutil
import tempfile
import unittest
from pathlib import Path

ROOT = Path(__file__).resolve().parents[5]
SCRIPT = ROOT / 'scripts/notification/prefetch.sh'
PIN = 'cce6e6371670f0654adc0ece407b81a22e53ba51e24e17a80ff7a0e25cda8548'

FAKE = r'''#!/usr/bin/env python3
import json,os,sys,subprocess
from pathlib import Path
name=Path(sys.argv[0]).name;args=sys.argv[1:];case=os.environ['CASE'];root=Path(os.environ['SOURCE_ROOT']);state=Path(os.environ['PREFETCH_STATE_DIR'])
if os.environ.get('PRIVATE_MARKER'):print(os.environ['PRIVATE_MARKER'],file=sys.stderr)
with (state/'commands.jsonl').open('a') as stream:stream.write(json.dumps({'command':name,'args':args,'gowork':os.environ.get('GOWORK'),'proxy':os.environ.get('GOPROXY'),'sumdb':os.environ.get('GOSUMDB'),'modcache':os.environ.get('GOMODCACHE'),'buildcache':os.environ.get('GOCACHE'),'toolchain':os.environ.get('GOTOOLCHAIN')})+'\n')
if name=='curl':
    data=b'bad' if case=='checksum' else b'abc';Path(args[args.index('-o')+1]).write_bytes(data)
    print(('302' if case=='response' else '200')+' '+('2' if case=='size' else '3')+' '+('4' if case=='redirects' else '1'));sys.exit(28 if case=='download' else 0)
if name=='go':
    if args==['env','GOVERSION']:print('go1.26.0' if case=='version' else 'go1.25.8');sys.exit(0)
    expected=os.environ['PREFETCH_WORKSPACE_MODE'];work=os.environ['GOWORK']
    if expected=='module':
        if work!='off':raise SystemExit(50)
    else:
        if work=='off' or Path(work)==root/'go.work':raise SystemExit(51)
        text=Path(work).read_text()
        if any(str(root/path) not in text for path in ['pkg','services/notification','services/auth']):raise SystemExit(52)
    if args==['mod','download']:
        if case=='dependency':sys.exit(17)
        if expected=='workspace':Path(work).with_name('go.work.sum').write_text('cache sums outside original source\n')
        if case=='metadata':(root/'go.work.sum').write_text('unexpected mutation\n')
        if case=='module_metadata':(root/'services/notification/go.sum').write_text('unexpected mutation\n')
        if case=='source':(root/'tracked.txt').write_text('unexpected mutation\n')
        if case=='ignored_source':(root/'ignored/hidden.go').write_text('package changed\n')
        if case=='assume_unchanged':
            subprocess.run(['git','update-index','--assume-unchanged','tracked.txt'],cwd=root,check=True)
            (root/'tracked.txt').write_text('hidden tracked mutation\n')
        if case=='head_changed':
            (root/'tracked.txt').write_text('new committed tree\n')
            subprocess.run(['git','add','.'],cwd=root,check=True)
            subprocess.run(['git','-c','core.hooksPath=/dev/null','-c','user.name=Fixture','-c','user.email=fixture@example.invalid','commit','-qm','unexpected new source'],cwd=root,check=True)
        if case=='created_metadata':(root/'pkg/go.sum').unlink();(root/'pkg/new/go.mod').parent.mkdir();(root/'pkg/new/go.mod').write_text('new\n')
        sys.exit(0)
    if os.environ.get('GOPROXY')!='off' or os.environ.get('GOSUMDB')!='off':raise SystemExit(53)
    if args==['list','-m','all']:sys.exit(18 if case=='modules' else 0)
    if args==['list','-deps','-test','-race','-mod=readonly','./internal/adapter/outbound/persistence/postgres']:sys.exit(19 if case=='packages' else 0)
    raise SystemExit(54)
if name=='docker':
    if args[:2]!=['--context','default']:raise SystemExit(55)
    operation=args[2]
    if operation=='pull':sys.exit(20 if case=='pull' else 0)
    if operation=='tag':sys.exit(21 if case=='tag' else 0)
    if args[2:4]==['image','inspect']:
        observation=json.loads(Path(os.environ['ACTUAL_IMAGE_INSPECT']).read_text()) if os.environ.get('ACTUAL_IMAGE_INSPECT') else {'Id':'observed-index-backed-identity'}
        print(json.dumps([observation]));sys.exit(22 if case=='inspect' else 0)
    raise SystemExit('Forbidden Docker operation')
raise SystemExit('Unexpected fake command')
'''
FINAL_CHECK_GIT = r'''#!/usr/bin/env python3
import os,subprocess,sys
from pathlib import Path
if sys.argv[1:]==['status','--porcelain']:
    counter=Path(os.environ['PREFETCH_STATE_DIR'])/'git-status-count'
    count=int(counter.read_text())+1 if counter.exists() else 1
    counter.write_text(str(count))
    if count==4:
        (Path(os.environ['SOURCE_ROOT'])/'tracked.txt').write_text('mutation visible only at final integrity gate\n')
raise SystemExit(subprocess.run([os.environ['REAL_GIT'],*sys.argv[1:]]).returncode)
'''

HELPER = r'''import json,os,sys,subprocess
from pathlib import Path
if os.environ['CASE']=='identity':raise SystemExit(23)
args=sys.argv[1:]
for key in ['--inspect','--index','--manifest','--config']:
    if not Path(args[args.index(key)+1]).is_file():raise SystemExit(24)
image=json.loads(Path(args[args.index('--inspect')+1]).read_text())[0]
Path(args[args.index('--output')+1]).write_text(json.dumps({'observed_id':image['Id']}))
'''

class SharedPrefetch(unittest.TestCase):
    def invoke(self, case='success', *, mode='workspace', target='notification', overrides=None, real_identity=False):
        with tempfile.TemporaryDirectory(prefix='notification-prefetch-offline-') as temp:
            folder=Path(temp);root=folder/'source';root.mkdir();control=folder/'control';control.mkdir()
            state=folder/'state';state.mkdir();evidence=folder/'evidence';evidence.mkdir();binpath=folder/'bin';binpath.mkdir()
            modules=['pkg','services/notification','services/auth']
            for name in modules:
                path=root/name;path.mkdir(parents=True)
                (path/'go.mod').write_text('module example.invalid/'+name+'\n\ngo 1.25.8\n')
                (path/'go.sum').write_text('original module sums\n')
            (root/'go.work').write_text('go 1.25.8\n\nuse (\n'+''.join(' ./'+name+'\n' for name in modules)+')\n')
            (root/'go.work.sum').write_text('original workspace sums\n');(root/'tracked.txt').write_text('original source\n')
            (root/'.gitignore').write_text('ignored/\n')
            (root/'ignored').mkdir();(root/'ignored/hidden.go').write_text('package original\n')
            def git(*args):return subprocess.run(['git','-c','core.hooksPath=/dev/null',*args],cwd=root,capture_output=True,check=True).stdout
            git('init','-q');git('add','.');git('-c','user.name=Fixture','-c','user.email=fixture@example.invalid','commit','-qm','baseline')
            script=control/'prefetch.sh';script.write_text(SCRIPT.read_text().replace(PIN,hashlib.sha256(b'abc').hexdigest()).replace('43765920','3'))
            (control/'image_identity.py').write_text(HELPER)
            refs=control/'testdata/postgres-15.6';refs.mkdir(parents=True)
            for name in ['index','manifest','config']:(refs/(name+'.json')).write_text('{}')
            if real_identity:
                shutil.copyfile(ROOT/'scripts/notification/image_identity.py',control/'image_identity.py')
                for name in ['index','manifest','config']:shutil.copyfile(ROOT/'scripts/notification/testdata/postgres-15.6'/(name+'.json'),refs/(name+'.json'))
            for name in ['go','curl','docker']:
                path=binpath/name;path.write_text(FAKE);path.chmod(0o700)
            if case=='final_integrity':
                path=binpath/'git';path.write_text(FINAL_CHECK_GIT);path.chmod(0o700)
            if case=='initial_dirty':(root/'tracked.txt').write_text('already dirty\n')
            if case=='workspace':(root/'go.work').write_text('unsupported\n');git('add','.');git('-c','user.name=Fixture','-c','user.email=fixture@example.invalid','commit','-qm','unsupported')
            env={**os.environ,'PATH':str(binpath)+os.pathsep+os.environ['PATH'],'PREFETCH_CONTROL_DIR':str(control),'PREFETCH_STATE_DIR':str(state),'PREFETCH_EVIDENCE_DIR':str(evidence),'PREFETCH_WORKSPACE_MODE':mode,'PREFETCH_TARGET_MODULE':target,'GOWORK':str(root/'go.work'),'GITHUB_ENV':str(folder/'environment'),'CASE':case,'SOURCE_ROOT':str(root),
                'PREFETCH_PROFILE': 'directory' if target=='auth' else ('email' if mode=='module' else 'coordination'),
                'PREFETCH_SOURCE_SHA':git('rev-parse','HEAD').decode().strip(),
                'PREFETCH_INPUT_MANIFEST_SHA256':'a'*64,'PREFETCH_CONTROL_MANIFEST_SHA256':'b'*64,
                'GOMODCACHE':str(folder/'cache/modules'),'GOCACHE':str(folder/'cache/build'),'REAL_GIT':shutil.which('git')}
            if real_identity:env['ACTUAL_IMAGE_INSPECT']=str(ROOT/'scripts/notification/testdata/postgres-15.6/index-inspect.json')
            env.update(overrides(folder,root,control,state,evidence) if callable(overrides) else (overrides or {}))
            run=subprocess.run(['bash',str(script)],cwd=root,env=env,capture_output=True,text=True,timeout=10)
            stages=[json.loads(line) for line in (evidence/'prefetch-stages.jsonl').read_text().splitlines()] if (evidence/'prefetch-stages.jsonl').exists() else []
            commands=[json.loads(line) for line in (state/'commands.jsonl').read_text().splitlines()] if (state/'commands.jsonl').exists() else []
            result={'evidence_files':[p.name for p in evidence.iterdir()],'state_files':[p.name for p in state.iterdir()],'stages':stages,'commands':commands,'export':(folder/'environment').read_text() if (folder/'environment').exists() else '', 'clean':not git('status','--porcelain').strip(),'proof':json.loads((evidence/'image-identity.json').read_text()) if (evidence/'image-identity.json').exists() else None,'integrity':json.loads((evidence/'source-after.json').read_text()) if (evidence/'source-after.json').exists() else None,'bindings':json.loads((evidence/'prefetch-bindings.json').read_text()) if (evidence/'prefetch-bindings.json').exists() else None}
            return run,result

    def test_complete_workspace_profiles_and_module_profile(self):
        for mode,target in [('workspace','notification'),('workspace','auth'),('module','notification')]:
            with self.subTest(mode=mode,target=target):
                run,result=self.invoke(mode=mode,target=target)
                self.assertEqual(run.returncode,0,run.stderr);self.assertTrue(result['clean'])
                self.assertTrue(result['integrity']['source_revision_unchanged']);self.assertTrue(result['integrity']['metadata_unchanged']);self.assertTrue(result['integrity']['git_clean'])
                self.assertEqual(result['proof']['observed_id'],'observed-index-backed-identity')
                self.assertTrue(result['integrity']['source_files_unchanged'])
                self.assertEqual(result['bindings']['result'],'passed')
                self.assertEqual(result['bindings']['offline_cache_closure'],{'modules':True,'test_dependencies':True,'race':True})
                self.assertEqual(result['bindings']['input_manifest_sha256'],'a'*64)
                self.assertEqual(result['bindings']['control_manifest_sha256'],'b'*64)
                self.assertEqual(result['bindings']['profile'],'directory' if target=='auth' else ('email' if mode=='module' else 'coordination'))
                self.assertNotIn('image-inspect.json',result['evidence_files']);self.assertNotIn('goose',result['evidence_files'])
                self.assertIn('image-inspect.json',result['state_files']);self.assertIn('goose',result['state_files'])
                self.assertEqual([row['exit_status'] for row in result['stages']],[0]*len(result['stages']))
                self.assertTrue(result['export'].startswith('GOWORK=off\n') if mode=='module' else '/state/workspace/go.work\n' in result['export'])
                go=[row for row in result['commands'] if row['command']=='go']
                self.assertEqual([row['args'] for row in go],[['env','GOVERSION'],['mod','download'],['list','-m','all'],['list','-deps','-test','-race','-mod=readonly','./internal/adapter/outbound/persistence/postgres']])
                self.assertTrue(all(row['proxy']=='off' and row['sumdb']=='off' for row in go[2:]))
                self.assertTrue(all(row['toolchain']=='local' for row in go))
                self.assertTrue(all(row['modcache']==result['bindings']['cache_roots']['GOMODCACHE'] and row['buildcache']==result['bindings']['cache_roots']['GOCACHE'] for row in go))
                self.assertEqual([row['args'][2] for row in result['commands'] if row['command']=='docker'],['pull','tag','image'])

    def test_three_profiles_compose_actual_verifier_and_public_metadata(self):
        for mode,target in [('workspace','notification'),('workspace','auth'),('module','notification')]:
            with self.subTest(mode=mode,target=target):
                run,result=self.invoke(mode=mode,target=target,real_identity=True)
                self.assertEqual(run.returncode,0,run.stderr)
                self.assertEqual(result['proof']['observed_id'],result['proof']['verified_index'])
                self.assertNotEqual(result['proof']['observed_id'],result['proof']['verified_config'])
                self.assertEqual(result['proof']['rootfs_layers'],9)
                self.assertTrue(result['clean'])
                self.assertTrue(result['integrity']['metadata_unchanged'])
                self.assertNotIn('image-inspect.json',result['evidence_files'])

    def test_every_execution_gate_fails_without_export(self):
        gates={'initial_dirty':'source_clean_before','download':'goose_download','response':'goose_response','size':'goose_response','redirects':'goose_response','checksum':'goose_checksum','version':'go_version','workspace':'workspace_prepare','dependency':'dependency_download','modules':'module_closure','packages':'test_dependency_closure','metadata':'source_clean_after','module_metadata':'source_clean_after','created_metadata':'source_clean_after','source':'source_clean_after','ignored_source':'source_clean_after','assume_unchanged':'source_clean_after','head_changed':'source_clean_after','pull':'image_pull','tag':'image_tag','inspect':'image_inspect','identity':'image_identity'}
        for case,stage in gates.items():
            with self.subTest(case=case):
                run,result=self.invoke(case)
                self.assertNotEqual(run.returncode,0);self.assertEqual(result['export'],'')
                self.assertEqual(result['stages'][-1]['stage'],stage)
                self.assertNotEqual(result['stages'][-1]['exit_status'],0)
                if stage not in ['image_pull','image_tag','image_inspect','image_identity']:
                    self.assertFalse(any(row['command']=='docker' for row in result['commands']))
                if case not in ['metadata','module_metadata','source','created_metadata','initial_dirty']:self.assertTrue(result['clean'])

    def test_unsupported_profiles_reject_before_commands(self):
        for changes in [{'PREFETCH_TARGET_MODULE':'problem'},{'PREFETCH_WORKSPACE_MODE':'guessed'}]:
            with self.subTest(changes=changes):
                run,result=self.invoke(overrides=changes)
                self.assertNotEqual(run.returncode,0);self.assertEqual(result['commands'],[]);self.assertEqual(result['export'],'');self.assertTrue(result['clean'])

    def test_profile_source_and_manifest_bindings_are_required_before_tools(self):
        cases=[{'PREFETCH_PROFILE':'foundation'},
               {'PREFETCH_PROFILE':'directory'},
               {'PREFETCH_PROFILE':'coordination','PREFETCH_TARGET_MODULE':'auth'},
               {'PREFETCH_PROFILE':'email','PREFETCH_WORKSPACE_MODE':'workspace'},
               {'PREFETCH_SOURCE_SHA':'f'*40},
               {'PREFETCH_SOURCE_SHA':'not-a-pin'},
               {'PREFETCH_INPUT_MANIFEST_SHA256':'bad'},
               {'PREFETCH_CONTROL_MANIFEST_SHA256':'b'*63},
               {'GOMODCACHE':''}, {'GOCACHE':'relative/cache'}]
        for changes in cases:
            with self.subTest(keys=sorted(changes)):
                run,result=self.invoke(overrides=changes)
                self.assertNotEqual(run.returncode,0)
                self.assertEqual(result['commands'],[])
                self.assertEqual(result['export'],'')
                self.assertTrue(result['clean'])

    def test_source_cache_control_and_export_roots_cannot_overlap(self):
        def choices(folder,root,control,state,evidence):
            return [ {'GOMODCACHE':str(root/'cache')},
                     {'GOCACHE':str(folder)},
                     {'GOCACHE':str(evidence/'build')},
                     {'GOMODCACHE':str(control/'modules')},
                     {'GOCACHE':str(folder/'cache/modules/build')},
                     {'GITHUB_ENV':str(state/'environment')},
                     {'GITHUB_ENV':str(root/'environment')},
                     {'PREFETCH_CONTROL_DIR':str(folder)} ]
        for index in range(8):
            with self.subTest(case=index):
                run,result=self.invoke(overrides=lambda *paths:choices(*paths)[index])
                self.assertNotEqual(run.returncode,0)
                self.assertEqual(result['commands'],[])
                self.assertEqual(result['export'],'')
                self.assertTrue(result['clean'])

    def test_failure_records_exact_profile_bindings_without_false_cache_closure(self):
        for case,modules in [('dependency',False),('modules',False),('packages',True)]:
            with self.subTest(case=case):
                run,result=self.invoke(case)
                self.assertNotEqual(run.returncode,0)
                binding=result['bindings']
                self.assertEqual(binding['result'],'failed')
                self.assertEqual(binding['profile'],'coordination')
                self.assertRegex(binding['source_sha'],r'^[0-9a-f]{40}$')
                self.assertEqual(binding['offline_cache_closure']['modules'],modules)
                self.assertFalse(binding['offline_cache_closure']['test_dependencies'])
                self.assertNotEqual(binding['cache_roots']['GOMODCACHE'],binding['cache_roots']['GOCACHE'])
                self.assertEqual(result['export'],'')

    def test_failed_tools_do_not_leak_stderr_or_retry_or_start_fixture(self):
        marker='private-test-stderr-marker'
        for case in ['download','dependency','packages','pull','inspect']:
            with self.subTest(case=case):
                run,result=self.invoke(case,overrides={'PRIVATE_MARKER':marker})
                self.assertNotEqual(run.returncode,0)
                self.assertNotIn(marker,run.stdout+run.stderr+json.dumps(result))
                commands=result['commands']
                self.assertEqual(sum(row['command']=='curl' for row in commands),1)
                self.assertLessEqual(sum(row['command']=='docker' and row['args'][2]=='pull' for row in commands),1)
                self.assertFalse(any(row['command']=='docker' and row['args'][2] in ['create','start','run','exec'] for row in commands))

    def test_final_integrity_failure_never_exports_workspace(self):
        run,result=self.invoke('final_integrity')
        self.assertNotEqual(run.returncode,0)
        self.assertEqual(result['export'],'')
        self.assertEqual(result['bindings']['result'],'failed')
        self.assertEqual(result['bindings']['stage'],'workspace_export')
        self.assertEqual(result['stages'][-1]['stage'],'workspace_export')
        self.assertNotEqual(result['stages'][-1]['exit_status'],0)
        self.assertFalse(result['integrity']['git_clean'])
        self.assertTrue(result['bindings']['offline_cache_closure']['test_dependencies'])
        self.assertTrue(any(row['command']=='docker' and row['args'][2]=='image' for row in result['commands']))

    def test_pins_redirects_deadlines_and_no_fixture_operations(self):
        script=SCRIPT.read_text()
        for value in ['--location',"--proto '=https'","--proto-redir '=https'",'--max-redirs 3','--connect-timeout 10','--max-time 25','--retry 0','--max-filesize 43765920',PIN]:self.assertIn(value,script)
        for forbidden in ['docker create','docker run','docker start','docker exec','go test','go build','go work sync','git reset','git checkout']:self.assertNotIn(forbidden,script)
        self.assertNotIn('--show-error',script)
        self.assertNotIn('2>&1 | tee',script)

if __name__=='__main__':unittest.main()
