// Integrated production browser proof only; synthetic credentials never enter evidence.
import assert from 'node:assert/strict';
import fs from 'node:fs';
import path from 'node:path';
import crypto from 'node:crypto';
import dns from 'node:dns';
import { execFileSync } from 'node:child_process';
const [modulePath, executablePath, publicPath, output, resourceControl] = process.argv.slice(2);
const { chromium } = await import(modulePath);
const meta = JSON.parse(fs.readFileSync(publicPath, 'utf8'));
const login = JSON.parse(fs.readFileSync(path.join(meta.cert_directory, 'browser-login.json'), 'utf8'));
const origin = `https://${meta.host}`;
process.env.NO_PROXY = `${meta.host},${meta.node_ip},localhost,127.0.0.1`;
process.env.no_proxy = process.env.NO_PROXY;
// Resolve this one disposable hostname inside the certificate proxy process;
// no hosts file, system resolver or global trust configuration is changed.
const lookup = dns.lookup;
const promiseLookup = dns.promises.lookup;
dns.promises.lookup = async (hostname, options) => hostname === meta.host ? (options?.all ? [{address:meta.node_ip,family:4}] : {address:meta.node_ip,family:4}) : promiseLookup(hostname, options);
dns.lookup = (hostname, options, callback) => {
  if (hostname !== meta.host) return lookup(hostname, options, callback);
  const done = typeof options === 'function' ? options : callback;
  queueMicrotask(() => options?.all ? done(null,[{address:meta.node_ip,family:4}]) : done(null,meta.node_ip,4));
};
const certificate = new crypto.X509Certificate(fs.readFileSync(path.join(meta.cert_directory, 'server.crt')));
const pin = crypto.createHash('sha256').update(certificate.publicKey.export({ type: 'spki', format: 'der' })).digest('base64');
let activePage;
const failures=[];
const result = { scope: 'integrated production configuration on private disposable nodes', checks: {} };
fs.mkdirSync(output, { recursive: true });
const browser = await chromium.launch({ headless: true, executablePath,
  args: [ `--host-resolver-rules=MAP ${meta.host} ${meta.node_ip}`, `--ignore-certificate-errors-spki-list=${pin}`] });
function control(method, params = {}) {
  const code = `import sys,json;sys.path.insert(0,'/src/infra/azure/lifecycle');import local_rpc;print(json.dumps(local_rpc.call('/run/astracode/native-operator-control.sock',${JSON.stringify(method)},json.loads(${JSON.stringify(JSON.stringify(params))}))))`;
  return JSON.parse(execFileSync('docker', ['--context','default','exec',meta.node,'python3','-c',code], { encoding:'utf8' }));
}
async function context() {
  const context = await browser.newContext({ viewport: { width: 1440, height: 1050 }, clientCertificates: [{ origin,
    certPath: path.join(meta.cert_directory,'certificate.crt'), keyPath: path.join(meta.cert_directory,'certificate.key') }] });
  context.on('page',page=>{ activePage=page;page.on('response',response=>{if(response.status()>=400)failures.push({status:response.status(),path:new URL(response.url()).pathname});});page.on('pageerror',error=>failures.push({pageError:String(error)})); });
  return context;
}
async function signIn(page) {
  await page.goto(`${origin}/login`);
  await page.getByPlaceholder('email or username').fill(login.username);
  await page.getByPlaceholder('password', { exact:true }).fill(login.password);
  await page.getByRole('button', { name:'Log in', exact:true }).click();
  await page.waitForURL(url => !url.pathname.endsWith('/login'));
}
function setRole(role) {
  const promote = `import base64,json,subprocess,urllib.request;from pathlib import Path;s=json.loads(subprocess.check_output(['/bin/kubectl','-n','astracode-app','get','secret/grafana-runtime','-o','json']))['data'];u=base64.b64decode(s['GF_SECURITY_ADMIN_USER']).decode();p=base64.b64decode(s['GF_SECURITY_ADMIN_PASSWORD']).decode();ip=json.loads(subprocess.check_output(['/bin/kubectl','-n','astracode-app','get','service/grafana','-o','json']))['spec']['clusterIP'];ident=Path('/fixture/operator/account-id').read_text();r=urllib.request.Request('http://'+ip+':3000/api/org/users/'+ident,json.dumps(dict(role=${JSON.stringify(role)})).encode(),{'Host':'grafana.testing.invalid','Content-Type':'application/json','Authorization':'Basic '+base64.b64encode((u+':'+p).encode()).decode()},method='PATCH');urllib.request.urlopen(r,timeout=8).read()`;
  execFileSync('docker',['--context','default','exec',meta.node,'python3','-c',promote]);
}
async function resourceWindow() {
  control('grant',{seconds:3600});setRole('Editor');
  const ctx=await context();const page=await ctx.newPage();await signIn(page);
  const user=await page.evaluate(async()=>(await fetch('/api/user')).json());
  const orgs=await page.evaluate(async()=>(await fetch('/api/user/orgs')).json());
  assert.equal(user.isGrafanaAdmin,false);assert.equal(orgs[0].role,'Editor');
  const meta=JSON.parse(fs.readFileSync(path.join(resourceControl,'healthy-cluster.json'),'utf8'));
  const fixture=Object.fromEntries(['image','prefix','nodes','ids','host_pids','work'].map(k=>[k,meta[k]]));
  const queries=[];const starts=new Map();const active=new Set();let view='initialization';
  function save(row) {queries.push(row);fs.appendFileSync(path.join(output,'queries.jsonl'),JSON.stringify(row)+'\n');}
  page.on('request',request=>{if(request.url().includes('/api/ds/query')){starts.set(request,{started_utc:Date.now(),view});active.add(request);}});
  page.on('requestfinished',async request=>{
    if(!starts.has(request))return;
    let valid=false,data=false,status=0;
    try {
      const response=await request.response();status=response.status();const value=await response.json();const rows=Object.values(value.results??{});
      valid=status===200&&rows.length>0&&rows.every(v=>!v.error&&(!v.status||v.status===200)&&Array.isArray(v.frames));
      data=rows.some(v=>v.frames?.some(f=>f.data?.values?.some(column=>column.length>0)));
    } catch {} finally {const finished=Date.now();save({...starts.get(request),finished_utc:finished,elapsed_ms:finished-starts.get(request).started_utc,status,valid,data});active.delete(request);}
  });
  page.on('requestfailed',request=>{if(starts.has(request)){const finished=Date.now();save({...starts.get(request),finished_utc:finished,elapsed_ms:finished-starts.get(request).started_utc,status:0,valid:false,data:false});active.delete(request);}});
  const start=path.join(resourceControl,'resource-start.json'),end=path.join(resourceControl,'resource-end.json');
  const aborted=()=>fs.existsSync(path.join(resourceControl,'abort-validation'));
  let cycle=0;
  async function visitViews(stopAtEnd=false) {
    const service=cycle%2===0?'submission-service':'judge-worker';
    for(const uid of ['system-overview','judging-overview','explore']) {
      if(stopAtEnd&&fs.existsSync(end))return;
      view=uid;const before=queries.length;const deadline=Date.now()+15000;
      if(uid==='explore') {
        const panes={resource:{datasource:'victorialogs',queries:[{refId:'A',datasource:{type:'victoriametrics-logs-datasource',uid:'victorialogs'},expr:`service:"${service}" _time:5m | limit 5`,queryType:'instant',editorMode:'code'}],range:{from:'now-5m',to:'now'}}};
        await page.goto(`${origin}/explore?schemaVersion=1&panes=${encodeURIComponent(JSON.stringify(panes))}&orgId=1`,{timeout:15000});
      } else await page.goto(`${origin}/d/${uid}?from=${cycle%2===0?'now-5m':'now-15m'}&to=now&var-service=${service}`,{timeout:15000});
      while(active.size||!queries.slice(before).some(q=>q.valid&&q.data)) {
        assert.ok(Date.now()<deadline,`No settled actual query data for ${uid}`);
        await page.waitForTimeout(100);
      }
      assert.ok(queries.slice(before).every(q=>q.valid),`Failed datasource query for ${uid}`);
    }
    cycle++;
  }
  await visitViews();
  fs.writeFileSync(path.join(resourceControl,'resource-browser-ready.json'),JSON.stringify({status:'PASS',fixture,role:'Editor',isGrafanaAdmin:false,utc:Date.now()/1000,views:Object.fromEntries(['system-overview','judging-overview','explore'].map(v=>[v,'PASS']))})+'\n');
  const readyDeadline=Date.now()+30000;
  while(!fs.existsSync(start)) {assert.ok(!aborted()&&Date.now()<readyDeadline,'Measurement gate did not open');await page.waitForTimeout(100);}
  while(!fs.existsSync(end)) {
    assert.ok(!aborted(),'Resource window aborted');await visitViews(true);
    for(let i=0;i<100&&!fs.existsSync(end);i++)await page.waitForTimeout(100);
  }
  assert.ok(queries.length>0&&queries.every(v=>v.valid),'Failed resource-window datasource query');
  await page.screenshot({path:path.join(output,'resource-final.png'),fullPage:true,timeout:5000});
  const value={status:'PASS',fixture,cycles:cycle,queries,scope:'actual authenticated non-admin Editor browser through integrated mTLS/session ingress; alternating time/service filters, both dashboards and Explore'};
  fs.writeFileSync(path.join(resourceControl,'resource-browser.json'),JSON.stringify(value,null,2)+'\n');
  await ctx.close();result.status='PASS';result.checks.resource_window_browser='PASS';
}
try {
 if(resourceControl) { await resourceWindow(); } else {
  control('grant',{seconds:300});
  setRole('Viewer');
  let ctx = await context(); let page = await ctx.newPage();
  await signIn(page);
  let identity = await page.evaluate(async () => (await fetch('/api/user')).json());
  assert.equal(identity.isGrafanaAdmin,false);
  const permissions = await page.evaluate(async () => (await fetch('/api/access-control/user/permissions')).json());
  result.viewer = { isGrafanaAdmin:false, explorePermission: Object.hasOwn(permissions,'datasources:explore') };
  assert.equal(result.viewer.explorePermission,false);
  await page.goto(`${origin}/explore`);
  await page.waitForURL(url => url.pathname !== '/explore',{timeout:15000});
  result.viewer.exploreRedirect=new URL(page.url()).pathname;
  await page.screenshot({ path:path.join(output,'viewer-explore-denied.png'), fullPage:false });
  result.checks.viewer_explore_denied='PASS';
  await ctx.close();
  // Provision the minimum ordinary OSS role which the pinned UI requires.
  setRole('Editor');
  ctx = await context(); page = await ctx.newPage(); await signIn(page);
  identity = await page.evaluate(async () => (await fetch('/api/user')).json());
  const orgs = await page.evaluate(async () => (await fetch('/api/user/orgs')).json());
  assert.equal(identity.isGrafanaAdmin,false);assert.equal(orgs[0].role,'Editor');
  result.editor = { isGrafanaAdmin:false,role:'Editor' };
  for (const [uid,title] of [['system-overview','System Overview'],['judging-overview','Judging Overview']]) {
    const queries=[];
    const capture=async response => {
      if (response.url().includes('/api/ds/query') && response.ok()) {
        try { const value=await response.json();queries.push(value); } catch {}
      }
    };
    page.on('response',capture);
    await page.goto(`${origin}/d/${uid}?from=now-5m&to=now&var-service=All`);
    await page.getByText(title,{exact:true}).first().waitFor();
    await page.waitForFunction(() => !document.body.innerText.includes('Loading dashboard'));
    const deadline=Date.now()+30000;
    while (!queries.some(v=>Object.values(v.results??{}).some(r=>(r.frames??[]).some(f=>(f.data?.values??[]).some(a=>a.length>0))))) {
      if (Date.now()>deadline) throw new Error(`No actual panel query data for ${uid}`);
      await page.waitForTimeout(100);
    }
    await page.screenshot({path:path.join(output,`${uid}.png`),fullPage:true});
    result.checks[uid]='PASS';page.off('response',capture);
  }
  const panes={native:{datasource:'victorialogs',queries:[{refId:'A',datasource:{type:'victoriametrics-logs-datasource',uid:'victorialogs'},expr:'service:"submission-service" _time:5m | limit 10',queryType:'instant',editorMode:'code'}],range:{from:'now-5m',to:'now'}}};
  const response=page.waitForResponse(async response=> {
    if (!response.url().includes('/api/ds/query')||!response.ok()) return false;
    const value=await response.json();
    return (value.results?.A?.frames??[]).some(frame=> {
      const names=frame.schema.fields.map(x=>x.name);const index=names.indexOf('Line');
      return index>=0 && frame.data.values[index].includes('Synthetic fixture verdict');
    });
  },{timeout:30000});
  await page.goto(`${origin}/explore?schemaVersion=1&panes=${encodeURIComponent(JSON.stringify(panes))}&orgId=1`);
  await response;
  const message=page.getByText('Synthetic fixture verdict',{exact:true}).first();await message.waitFor();await message.scrollIntoViewIfNeeded();
  assert.ok(await message.isVisible());await page.screenshot({path:path.join(output,'explore.png'),fullPage:true});
  result.checks.authenticated_editor_explore_actual_message='PASS';
  control('revoke');
  const end=Date.now()+2500;
  while(Date.now()<end) {
    const status=await page.evaluate(async()=> (await fetch('/api/user')).status);
    if(status===403) break;
    await page.waitForTimeout(50);
  }
  assert.equal(await page.evaluate(async()=>(await fetch('/api/user')).status),403);
  result.checks.valid_cookie_denied_after_revocation='PASS';
  control('grant',{seconds:2});
  const expire=Date.now()+2500;
  while(Date.now()<expire) await page.waitForTimeout(100);
  assert.equal(await page.evaluate(async()=>(await fetch('/api/user')).status),403);
  result.checks.valid_cookie_denied_after_expiry='PASS';
  const denial=page.waitForResponse(response=>response.url()===`${origin}/explore`&&response.status()===403);
  try { await page.goto(`${origin}/explore`); } catch(error) { if(!String(error).includes('ERR_HTTP_RESPONSE_CODE_FAILURE'))throw error; }
  assert.equal((await denial).status(),403);
  result.checks.browser_navigation_denied_after_expiry='PASS';
  await page.screenshot({path:path.join(output,'expired-denial.png'),fullPage:true});
  await ctx.close();result.status='PASS';
 }
} catch(error) { result.status='BLOCKED';result.error=String(error);result.failures=failures;if(activePage){fs.writeFileSync(path.join(output,'failure-body.txt'),await activePage.locator('body').innerText());await activePage.screenshot({path:path.join(output,'failure.png'),fullPage:true});}throw error; }
finally { fs.writeFileSync(path.join(output,'browser-result.json'),JSON.stringify(result,null,2)+'\n');await browser.close(); }
