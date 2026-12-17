import assert from 'node:assert/strict';
import test from 'node:test';
import { cpSync, existsSync, mkdirSync, mkdtempSync, readFileSync, readdirSync, renameSync, rmSync, symlinkSync, writeFileSync } from 'node:fs';
import { basename, dirname, join } from 'node:path';
import { tmpdir } from 'node:os';
import { fileURLToPath } from 'node:url';
import { spawnSync } from 'node:child_process';

const checks = dirname(fileURLToPath(import.meta.url));
test('permanent contract suite works before and after isolated synthetic change archive', () => {
  const temp = mkdtempSync(join(tmpdir(),'astracode-contract-archive-'));
  try {
    const copied = join(temp,'docs/architecture/contracts/events');
    cpSync(dirname(checks),copied,{recursive:true,filter:path=>basename(path)!=='node_modules'});
    symlinkSync(join(checks,'node_modules'),join(copied,'checks/node_modules'),'dir');
    const active = join(temp,'openspec/changes/synthetic-contract-change');
    const archived = join(temp,'openspec/changes/archive/2099-01-01-synthetic-contract-change');
    mkdirSync(active,{recursive:true});
    writeFileSync(join(active,'design.md'),readFileSync(join(copied,'catalog.md')));
    const env = { ...process.env }; delete env.NODE_TEST_CONTEXT;
    const suites = readdirSync(join(copied,'checks')).filter(x=>x.endsWith('.test.mjs')&&x!=='archive.test.mjs');
    for (const phase of ['active','archived']) {
      if (phase==='archived') { mkdirSync(dirname(archived),{recursive:true});renameSync(active,archived); }
      const run = spawnSync(process.execPath,['--test','--test-reporter=tap',...suites],{env,cwd:join(copied,'checks'),encoding:'utf8',timeout:30000,maxBuffer:1024*1024});
      assert.equal(run.status,0,phase+' fixture suite failed:\n'+run.stdout+'\n'+run.stderr);
      assert.match(run.stdout,/# fail 0/);
      assert.ok(Number(run.stdout.match(/# tests (\d+)/)?.[1]) >= 185,'must retain all original tests');
    }
    assert.equal(existsSync(active),false);assert.equal(existsSync(join(archived,'design.md')),true);
    for (const file of ['README.md','catalog.md','semantics.md','handoffs.md','approvals.md','analytics.md']) {
      assert.doesNotMatch(readFileSync(join(copied,file),'utf8'),/openspec\/changes\//,file+' must have permanent links');
    }
  } finally { rmSync(temp,{recursive:true,force:true}); }
});
