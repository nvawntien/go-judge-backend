"""Offline checks of the actual S2 script; no browser or endpoint execution."""
import json
from pathlib import Path
import subprocess
import unittest


class StagingBrowser(unittest.TestCase):
    def test_exact_returned_frame_and_authorization_input_bounds(self):
        root = Path(__file__).resolve().parents[3]
        source = (root / 'tools/observability/staging-browser.mjs').as_uri()
        fixture = root / 'docs/evidence/m0-14-task-1-1/query-result.json'
        program = r'''
import assert from 'node:assert/strict';
import fs from 'node:fs';
const {exactRow, inputs} = await import(process.argv[1]);
const frame = JSON.parse(fs.readFileSync(process.argv[2]));
const meta = {host:'grafana.staging.astracode.app',node_ip:'198.51.100.1',
source:'55d867396df0a3d3a1d5d6f961d7ed1f860d9214',
bundle:'sha256:21ed38e2b8d33414d1edabed2b19f3bc169e4f69ead6fdcae486d436da1bdb6e',
observe_seconds:900,correlation_id:'12345678-1234-4234-8234-123456789abc',
submission_id:1,attempt_id:'22345678-1234-4234-8234-123456789abc',
expected_message:'Synthetic fixture verdict',
grant_expires_utc:'2026-12-09T18:20:00Z',shutdown_utc:'2026-12-09T19:00:00Z'};
const now=Date.parse('2026-12-09T18:00:00Z');inputs(meta,now);
assert.ok(exactRow(frame,meta));
for(const field of ['expected_message','correlation_id','submission_id','attempt_id']) {
 assert.equal(exactRow(frame,{...meta,[field]:'wrong'}),false);
}
assert.equal(exactRow({message:JSON.stringify(frame)},meta),false);
const missing=structuredClone(frame);
const row=Object.values(missing.results)[0].frames[0];
row.data.values[row.schema.fields.findIndex(f=>f.name==='Line')][0]='missing _msg field';
assert.equal(exactRow(missing,meta),false);
for(const change of [{host:'tester.invalid'},{source:'a'.repeat(40)},
 {observe_seconds:65},{grant_expires_utc:'2026-12-09T18:10:00Z'},
 {shutdown_utc:'2026-12-09T18:25:00Z'}])assert.throws(()=>inputs({...meta,...change},now));
console.log(JSON.stringify({status:'PASS',scope:'actual exported frame and input checks; no live/browser execution'}));
'''
        result = subprocess.run(['node', '--input-type=module', '-e', program, source, str(fixture)],
                                capture_output=True, text=True, timeout=10)
        self.assertEqual(result.returncode, 0, result.stderr)
        self.assertEqual(json.loads(result.stdout)['status'], 'PASS')


if __name__ == '__main__':
    unittest.main()
