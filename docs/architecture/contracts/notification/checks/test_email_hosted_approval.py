"""Actual hosted approval guard regressions; files/fake records only, no fixtures."""
import hashlib,json,os,re,tempfile,textwrap,unittest
from pathlib import Path
from unittest.mock import patch
from repository import ROOT

WORKFLOW=ROOT/'.github/workflows/notification-email-sql-campaign.yml'
MARKER='NOTIFICATION_EMAIL_SQL_APPROVED'

class HostedApprovalGuard(unittest.TestCase):
    def invoke(self,*,request=False,wrong_binding=False,wrong_actor=False,directory=False):
        raw=WORKFLOW.read_text()
        blocks=re.findall(r"          python3 - <<'PYCODE'[^\n]*\n(.*?)\n          PYCODE",raw,re.S)
        code=next(textwrap.dedent(block) for block in blocks if 'workflow_hash=' in block)
        with tempfile.TemporaryDirectory() as tmp:
            folder=Path(tmp);ref='https://github.com/nvawntien/astracode/pull/108#issuecomment-123'
            workflow_hash=hashlib.sha256(raw.encode()).hexdigest()
            body=MARKER+'\nsource='+('b'*40 if wrong_binding else 'a'*40)+'\nworkflow_sha256='+workflow_hash+'\ninput_manifest_sha256='+'c'*64
            if request:body='Execution REQUEST only; not approval.\n'+body
            record={'html_url':ref,'user':{'login':'other' if wrong_actor else 'nvawntien'},'author_association':'OWNER','body':body}
            (folder/'email-approval.json').write_text(json.dumps(record))
            (folder/'email-auth-ref').write_text(ref)
            (folder/'email-reviewed-workflow.yml').write_text(raw)
            output=folder/'environment'
            with patch.dict(os.environ,{'RUNNER_TEMP':tmp,'SOURCE_SHA':'a'*40,'INPUT_MANIFEST_SHA256':'c'*64,'GITHUB_ENV':str(output),'SLICE':'auth-directory-candidate' if directory else 'coordination-candidate'},clear=True):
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
