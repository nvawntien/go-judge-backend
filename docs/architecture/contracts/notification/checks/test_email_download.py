"""Exercise the actual pre-execution download shell with offline curl responses."""
import hashlib
import json
import os
from pathlib import Path
import subprocess
import tempfile
import textwrap
import unittest
from repository import ROOT

WORKFLOW = ROOT / '.github/workflows/notification-email-sql-campaign.yml'
OFFICIAL = 'cce6e6371670f0654adc0ece407b81a22e53ba51e24e17a80ff7a0e25cda8548'
PAYLOAD = b'synthetic-goose-fixture'

class EmailDownload(unittest.TestCase):
    def run_download(self, scenario='redirect', omit_location=False):
        raw = WORKFLOW.read_text()
        start = raw.index('          # Bound redirects')
        end = raw.index('          test "$(go env GOVERSION)"', start)
        script = textwrap.dedent(raw[start:end])
        # Only offline fixture expected bytes/digest are substituted. The real
        # workflow keeps the official size/pin; no release binary is downloaded.
        script = script.replace('43765920', str(len(PAYLOAD))).replace(
            OFFICIAL, hashlib.sha256(PAYLOAD).hexdigest())
        if omit_location:
            script = script.replace('--location ', '')
        with tempfile.TemporaryDirectory() as tmp:
            folder = Path(tmp)
            (folder / 'email-fixture').mkdir()
            shim = folder / 'curl'
            shim.write_text('''#!/usr/bin/env python3
import json,os,sys
from pathlib import Path
args=sys.argv[1:]
folder=Path(os.environ['RUNNER_TEMP'])
(folder/'curl-arguments.json').write_text(json.dumps(args))
body=b'synthetic-goose-fixture'
scenario=os.environ['FAKE_DOWNLOAD']
status,redirects,code=200,1,0
if scenario=='redirect' and '--location' not in args:
    body=b'';status,redirects=302,0
elif scenario=='checksum':body=b'x'*len(body)
elif scenario=='partial':body=body[:4];code=28
elif scenario=='http_error':body=b'';status,code=404,22
elif scenario=='downgrade':body=b'';status,code=302,1
elif scenario=='redirect_limit':body=b'';status,redirects,code=302,3,47
elif scenario=='final_redirect':status=302
Path(args[args.index('--output')+1]).write_bytes(body)
print(str(status)+' '+str(redirects)+' '+str(len(body)))
sys.exit(code)
''')
            shim.chmod(0o700)
            env = dict(os.environ, RUNNER_TEMP=tmp, FAKE_DOWNLOAD=scenario,
                       PATH=tmp + os.pathsep + os.environ['PATH'])
            result = subprocess.run(['bash', '-euo', 'pipefail', '-c', script +
                '\nprintf "admitted" > "$RUNNER_TEMP/admitted"\n'],
                env=env, capture_output=True, text=True, timeout=5)
            metadata = json.loads((folder / 'email-goose-response.json').read_text())
            args = json.loads((folder / 'curl-arguments.json').read_text())
            return result, metadata, args, (folder / 'admitted').exists()

    def test_redirect_reaches_verified_binary_with_bounded_https_policy(self):
        result, meta, args, admitted = self.run_download()
        self.assertEqual(result.returncode, 0, result.stderr)
        self.assertTrue(admitted)
        self.assertEqual(meta['http_status'], 200)
        self.assertEqual(meta['redirect_count'], 1)
        self.assertEqual(meta['sha256'], hashlib.sha256(PAYLOAD).hexdigest())
        for option, value in [('--max-redirs', '3'), ('--proto', '=https'),
                ('--proto-redir', '=https'), ('--connect-timeout', '10'),
                ('--max-time', '25'), ('--retry', '0'),
                ('--max-filesize', str(len(PAYLOAD)))]:
            self.assertEqual(args[args.index(option) + 1], value)
        self.assertIn('--fail', args)
        self.assertIn('--silent', args)
        self.assertEqual(set(meta), {'curl_exit_code', 'http_status', 'redirect_count',
            'downloaded_bytes', 'observed_bytes', 'sha256'})
        self.assertNotIn('https://', json.dumps(meta))
        self.assertNotIn('url_effective', args[args.index('--write-out') + 1])
        self.assertIn(OFFICIAL, WORKFLOW.read_text())

    def test_original_missing_location_defect_is_rejected(self):
        result, meta, _, admitted = self.run_download(omit_location=True)
        self.assertNotEqual(result.returncode, 0)
        self.assertFalse(admitted)
        self.assertEqual(meta['http_status'], 302)
        self.assertEqual(meta['observed_bytes'], 0)

    def test_checksum_mismatch_rejects_before_binary_admission(self):
        result, meta, _, admitted = self.run_download('checksum')
        self.assertNotEqual(result.returncode, 0)
        self.assertFalse(admitted)
        self.assertEqual(meta['http_status'], 200)
        self.assertEqual(meta['observed_bytes'], len(PAYLOAD))
        self.assertNotEqual(meta['sha256'], hashlib.sha256(PAYLOAD).hexdigest())

    def test_partial_failed_or_redirect_response_never_admits_binary(self):
        for scenario in ['partial', 'http_error', 'downgrade', 'redirect_limit', 'final_redirect']:
            with self.subTest(scenario=scenario):
                result, meta, _, admitted = self.run_download(scenario)
                self.assertNotEqual(result.returncode, 0)
                self.assertFalse(admitted)
                self.assertIn('sha256', meta)
                self.assertEqual(len(meta['sha256']), 64)
