"""Actual hosted approval guard regressions; files/fake records only, no fixtures."""
import hashlib,json,os,re,tempfile,textwrap,unittest
from pathlib import Path
from unittest.mock import patch
from repository import ROOT

WORKFLOW=ROOT/'.github/workflows/notification-frozen-sql-campaign.yml'
MARKER='NOTIFICATION_FROZEN_SQL_REPLACEMENT_APPROVED'

class HostedApprovalGuard(unittest.TestCase):
    def invoke(self,*,request=False,wrong_binding=False,wrong_actor=False,directory=False,missing_control=False,wrong_control=False):
        raw=WORKFLOW.read_text()
        blocks=re.findall(r"          python3 - <<'PYCODE'[^\n]*\n(.*?)\n          PYCODE",raw,re.S)
        code=next(textwrap.dedent(block) for block in blocks if 'workflow_hash=' in block)
        with tempfile.TemporaryDirectory() as tmp:
            folder=Path(tmp);ref='https://github.com/nvawntien/astracode/pull/104#issuecomment-123'
            workflow_hash=hashlib.sha256(raw.encode()).hexdigest()
            body=MARKER+'\nsource='+('b'*40 if wrong_binding else 'a'*40)+'\nworkflow_sha256='+workflow_hash+'\ninput_manifest_sha256='+'c'*64+'\ncontrol_manifest_sha256='+'d'*64
            if missing_control:body=body.replace('\ncontrol_manifest_sha256='+'d'*64,'')
            if wrong_control:body=body.replace('control_manifest_sha256='+'d'*64,'control_manifest_sha256='+'e'*64)
            if request:body='Execution REQUEST only; not approval.\n'+body
            record={'html_url':ref,'user':{'login':'other' if wrong_actor else 'nvawntien'},'author_association':'OWNER','body':body}
            (folder/'frozen-approval.json').write_text(json.dumps(record))
            (folder/'frozen-auth-ref').write_text(ref)
            (folder/'frozen-reviewed-workflow.yml').write_text(raw)
            output=folder/'environment'
            with patch.dict(os.environ,{'RUNNER_TEMP':tmp,'SOURCE_SHA':'a'*40,'CONTROL_MANIFEST_SHA256':'d'*64,'INPUT_MANIFEST_SHA256':'c'*64,'GITHUB_ENV':str(output),'SLICE':'auth-directory-candidate' if directory else 'coordination-candidate'},clear=True):
                exec(compile(code,str(WORKFLOW),'exec'),{'__name__':'guard_regression'})
            return output.read_text()

    def test_exact_actual_approval_binds_execution(self):
        self.assertIn('NOTIFICATION_RESOURCE_AUTH_REF=',self.invoke())
    def test_request_with_quoted_bindings_is_not_approval(self):
        with self.assertRaises(SystemExit):self.invoke(request=True)
    def test_wrong_source_is_not_approved(self):
        with self.assertRaises(SystemExit):self.invoke(wrong_binding=True)
    def test_wrong_author_is_not_approved(self):
        with self.assertRaises(SystemExit):self.invoke(wrong_actor=True)
    def test_directory_cannot_precede_actual_coordination_evidence(self):
        with self.assertRaises(SystemExit):self.invoke(directory=True)

    def test_separate_control_manifest_binding_required(self):
        for flags in ({'missing_control':True},{'wrong_control':True}):
            with self.subTest(flags=flags),self.assertRaises(SystemExit):self.invoke(**flags)


class HostedPreparationControls(unittest.TestCase):
    def definitions(self):
        text=WORKFLOW.read_text()
        block=text.split("python3 - <<'CONTROL'\n",1)[1].split('\n          CONTROL',1)[0]
        code=textwrap.dedent(block).split('try:\n',1)[0]
        namespace={};exec(compile(code,str(WORKFLOW)+':CONTROL','exec'),namespace)
        return namespace['fetch_controls']

    def inputs(self):
        paths=['scripts/notification/prefetch.sh','scripts/notification/image_identity.py',
               'scripts/notification/testdata/postgres-15.6/index.json',
               'scripts/notification/testdata/postgres-15.6/manifest.json',
               'scripts/notification/testdata/postgres-15.6/config.json']
        payloads={name:('exact public input '+name).encode() for name in paths}
        manifest=''.join(hashlib.sha256(payload).hexdigest()+'  '+name+'\n' for name,payload in payloads.items()).encode()
        return payloads,manifest

    def test_all_five_controls_fetched_at_workflow_revision_and_verified_before_write(self):
        payloads,manifest=self.inputs();observed=[]
        def fetch(name,revision):
            observed.append((name,revision))
            return manifest if name.endswith('/control.sha256') else payloads[name]
        with tempfile.TemporaryDirectory() as temp:
            root=Path(temp)/'external'
            self.definitions()(root,hashlib.sha256(manifest).hexdigest(),'a'*40,fetch)
            self.assertEqual({name for name,_ in observed},set(payloads)|{'scripts/notification/prefetch-inputs/control.sha256'})
            self.assertTrue(all(revision=='a'*40 for _,revision in observed))
            for name,value in payloads.items():self.assertEqual((root/name).read_bytes(),value)
            self.assertEqual((root/'scripts/notification/prefetch-inputs/control.sha256').read_bytes(),manifest)

    def test_digest_mismatch_unknown_missing_duplicate_and_traversal_inputs_reject(self):
        payloads,manifest=self.inputs()
        cases=[manifest.replace(b'prefetch.sh',b'unreviewed.sh'),manifest.splitlines(keepends=True)[0],
               manifest+manifest.splitlines(keepends=True)[0],manifest.replace(b'scripts/notification/prefetch.sh',b'../prefetch.sh')]
        for candidate in cases:
            with self.subTest(candidate=candidate),tempfile.TemporaryDirectory() as temp:
                root=Path(temp)/'external'
                def fetch(name,revision):return candidate if name.endswith('/control.sha256') else payloads[name]
                with self.assertRaises(ValueError):self.definitions()(root,hashlib.sha256(candidate).hexdigest(),'a'*40,fetch)
                self.assertFalse(root.exists())
        for bad_manifest,bad_payload in ((True,False),(False,True)):
            with self.subTest(bad_manifest=bad_manifest),tempfile.TemporaryDirectory() as temp:
                root=Path(temp)/'external'
                def fetch(name,revision):
                    if name.endswith('/control.sha256'):return manifest+b'# changed' if bad_manifest else manifest
                    return payloads[name]+b'changed' if bad_payload else payloads[name]
                with self.assertRaises(ValueError):self.definitions()(root,hashlib.sha256(manifest).hexdigest(),'a'*40,fetch)
                self.assertFalse(root.exists())

    def test_placeholders_and_unknown_workflow_revision_fail_before_fetch(self):
        def forbidden(*args):raise AssertionError('Unbound controls must not fetch')
        for digest,revision in (('CONTROL_MANIFEST_SHA','a'*40),('a'*64,'branch-name')):
            with self.subTest(digest=digest),tempfile.TemporaryDirectory() as temp,self.assertRaises(ValueError):
                self.definitions()(Path(temp),digest,revision,forbidden)

    def test_prefetch_invokes_only_shared_script_and_preserves_fixture_boundary(self):
        text=WORKFLOW.read_text()
        preparation=text.split('      - name: Prefetch pinned artifacts and dependencies without compiling\n',1)[1].split('      - name: Execute exactly once',1)[0]
        self.assertEqual(preparation.count('bash "$PREFETCH_CONTROL_DIR/prefetch.sh"'),1)
        for value in ('timeout --signal=TERM --kill-after=5s 55s',
                      'export PREFETCH_WORKSPACE_MODE=workspace','export PREFETCH_TARGET_MODULE="$TARGET_MODULE"',
                      'export PREFETCH_CONTROL_DIR="$RUNNER_TEMP/notification-control/scripts/notification"',
                      'export PREFETCH_STATE_DIR="$RUNNER_TEMP/frozen-fixture"',
                      'export PREFETCH_EVIDENCE_DIR="$RUNNER_TEMP/notification-prefetch"',
                      'export GOWORK="$PWD/go.work"'):
            self.assertIn(value,preparation)
        for forbidden in ('curl ','docker ','go mod','Supervisor','NOTIFICATION_FIXTURE_ALLOW','make ','git reset','git checkout'):
            self.assertNotIn(forbidden,preparation)
        self.assertIn("'ad1259589eebe443fd6405c6d4d68b44ffafaae5'",text)
        self.assertIn("'aae00850ccc897f1bd4e698d7bfc9d21af62826e'",text)
        self.assertLess(text.index('Five exact preparation code/reference inputs verified'),text.index('name: Prefetch approved Go toolchain'))
        self.assertIn('github.run_attempt == 1',text)
        self.assertIn('github.event.created == true',text)
