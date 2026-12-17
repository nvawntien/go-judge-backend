// Read-only S2 browser acceptance. No grants, provisioning, Docker or Azure calls.
import assert from 'node:assert/strict';
import fs from 'node:fs';
import path from 'node:path';
import crypto from 'node:crypto';
import dns from 'node:dns';
import { isIP } from 'node:net';
import { pathToFileURL } from 'node:url';

export function inputs(meta, now = Date.now()) {
  assert.equal(meta.host, 'grafana.staging.astracode.app');
  assert.equal(isIP(meta.node_ip), 4);
  assert.equal(meta.source, '55d867396df0a3d3a1d5d6f961d7ed1f860d9214');
  assert.equal(meta.bundle, 'sha256:21ed38e2b8d33414d1edabed2b19f3bc169e4f69ead6fdcae486d436da1bdb6e');
  assert.equal(meta.observe_seconds, 900);
  assert.match(meta.correlation_id, /^[A-Za-z0-9._:-]{1,128}$/);
  assert.ok(Number.isSafeInteger(meta.submission_id) && meta.submission_id > 0);
  assert.match(meta.attempt_id, /^[a-f0-9-]{36}$/);
  assert.ok(typeof meta.expected_message === 'string' && meta.expected_message.length > 0);
  const expiry = Date.parse(meta.grant_expires_utc), cutoff = Date.parse(meta.shutdown_utc);
  assert.ok(now + (meta.observe_seconds + 60) * 1000 < expiry);
  assert.ok(expiry + 15 * 60 * 1000 <= cutoff, 'Preserve the approved cleanup reserve');
  return { expiry, cutoff };
}

export function exactRow(value, meta) {
  return Object.values(value.results ?? {}).some(result => !result.error &&
    (result.frames ?? []).some(frame => {
      const names = frame.schema?.fields?.map(field => field.name) ?? [];
      const lines = frame.data?.values?.[names.indexOf('Line')] ?? [];
      const labels = frame.data?.values?.[names.indexOf('labels')] ?? [];
      return lines.some((line, index) => {
        const row = labels[index];
        return line === meta.expected_message && row?.correlation_id === meta.correlation_id &&
          String(row.submission_id) === String(meta.submission_id) &&
          row.attempt_id === meta.attempt_id && row.event === 'submission.verdict.persisted';
      });
    }));
}

async function run(metaPath, modulePath, executablePath, output) {
  const meta = JSON.parse(fs.readFileSync(metaPath, 'utf8'));
  const { expiry } = inputs(meta);
  const cert = name => path.join(meta.cert_directory, name);
  const login = JSON.parse(fs.readFileSync(cert('browser-login.json'), 'utf8'));
  const leaf = new crypto.X509Certificate(fs.readFileSync(cert('server.crt')));
  assert.ok(leaf.checkHost(meta.host));
  assert.ok(Date.parse(leaf.validTo) > expiry);
  const pin = crypto.createHash('sha256').update(leaf.publicKey.export({ type: 'spki', format: 'der' })).digest('base64');
  // Scoped resolver/SPKI pin only. No system hosts or trust-store modification.
  const lookup = dns.lookup, promises = dns.promises.lookup;
  dns.promises.lookup = async (hostname, options) => hostname === meta.host ?
    (options?.all ? [{ address: meta.node_ip, family: 4 }] : { address: meta.node_ip, family: 4 }) : promises(hostname, options);
  dns.lookup = (hostname, options, callback) => {
    if (hostname !== meta.host) return lookup(hostname, options, callback);
    const done = typeof options === 'function' ? options : callback;
    queueMicrotask(() => options?.all ? done(null, [{ address: meta.node_ip, family: 4 }]) : done(null, meta.node_ip, 4));
  };
  process.env.NO_PROXY = process.env.no_proxy = meta.host;
  const { chromium } = await import(modulePath);
  const browser = await chromium.launch({ headless: true, executablePath,
    args: [`--host-resolver-rules=MAP ${meta.host} ${meta.node_ip}`, `--ignore-certificate-errors-spki-list=${pin}`] });
  const origin = `https://${meta.host}`;
  const options = { viewport: { width: 1440, height: 1050 }, clientCertificates: [{ origin,
    certPath: cert('certificate.crt'), keyPath: cert('certificate.key') }] };
  fs.mkdirSync(output, { recursive: true, mode: 0o700 });
  const results = { status: 'FAIL', scope: 'actual S2 browser; resource observations are collected separately', queries: [] };
  const started = new Map();
  let view;
  try {
    const anonymous = await browser.newContext(options);
    const anonymousPage = await anonymous.newPage();
    await anonymousPage.goto(`${origin}/login`);
    const denied = await anonymousPage.evaluate(async () => (await fetch('/api/ds/query', {
      method: 'POST', headers: { 'Content-Type': 'application/json' }, body: JSON.stringify({ queries: [] }) })).status);
    assert.equal(denied, 401, 'Actual query endpoint requires Grafana login');
    results.anonymous_query_denied = true;
    await anonymous.close();
    const context = await browser.newContext(options), page = await context.newPage();
    page.setDefaultTimeout(15000);
    await page.goto(`${origin}/login`);
    await page.getByPlaceholder('email or username').fill(login.username);
    await page.getByPlaceholder('password', { exact: true }).fill(login.password);
    await page.getByRole('button', { name: 'Log in', exact: true }).click();
    await page.waitForURL(url => !url.pathname.endsWith('/login'));
    const user = await page.evaluate(async () => (await fetch('/api/user')).json());
    const orgs = await page.evaluate(async () => (await fetch('/api/user/orgs')).json());
    assert.equal(user.isGrafanaAdmin, false); assert.equal(orgs[0].role, 'Editor');
    page.on('request', request => { if (request.url().includes('/api/ds/query')) started.set(request, { time: Date.now(), view }); });
    page.on('requestfinished', async request => {
      if (!started.has(request)) return;
      const start = started.get(request);
      const row = { view: start.view, started_utc: start.time, elapsed_ms: Date.now() - start.time, valid: false };
      try {
        const response = await request.response(), value = await response.json();
        const all = Object.values(value.results ?? {});
        row.valid = response.status() === 200 && all.length > 0 && all.every(result => !result.error &&
          (!result.status || result.status === 200) && Array.isArray(result.frames));
      } catch { row.valid = false; }
      finally { started.delete(request); results.queries.push(row); }
    });
    page.on('requestfailed', request => {
      if (started.has(request)) { started.delete(request); results.queries.push({ valid: false }); }
    });
    const observationStart = Date.now();
    let cycles = 0;
    do {
      for (const uid of ['system-overview', 'judging-overview']) {
        view = uid;
        const response = page.waitForResponse(async r => r.url().includes('/api/ds/query') && r.status() === 200 &&
          Object.values((await r.json()).results ?? {}).some(v => v.frames?.some(f => f.data?.values?.some(column => column.length))));
        await page.goto(`${origin}/d/${uid}?from=now-15m&to=now`); await response;
        if (!cycles) await page.screenshot({ path: path.join(output, uid + '.png'), fullPage: true });
      }
      const panes = { S2: { datasource: 'victorialogs', queries: [{ refId: 'A',
        datasource: { type: 'victoriametrics-logs-datasource', uid: 'victorialogs' },
        expr: `correlation_id:${JSON.stringify(meta.correlation_id)} _time:1h | limit 100`, queryType: 'instant', editorMode: 'code' }],
        range: { from: 'now-1h', to: 'now' } } };
      view = 'explore';
      const response = page.waitForResponse(async r => r.url().includes('/api/ds/query') && r.status() === 200 && exactRow(await r.json(), meta));
      await page.goto(`${origin}/explore?schemaVersion=1&panes=${encodeURIComponent(JSON.stringify(panes))}&orgId=1`);
      const actual = await response;
      await page.getByText(meta.expected_message, { exact: true }).first().waitFor({ state: 'visible' });
      if (!cycles) {
        fs.writeFileSync(path.join(output, 'query-result.private.json'), JSON.stringify(await actual.json(), null, 2), { mode: 0o600 });
        await page.screenshot({ path: path.join(output, 'explore.png'), fullPage: true });
      }
      cycles++;
      if (Date.now() - observationStart < meta.observe_seconds * 1000) await page.waitForTimeout(10000);
    } while (Date.now() - observationStart < meta.observe_seconds * 1000);
    const settled = Date.now() + 5000;
    while (started.size && Date.now() < settled) await page.waitForTimeout(50);
    assert.equal(started.size, 0, 'Unsettled datasource requests');
    results.observation_seconds = (Date.now() - observationStart) / 1000;
    assert.ok(results.queries.length && results.queries.every(row => row.valid));
    results.views = {};
    for (const name of ['system-overview', 'judging-overview', 'explore']) {
      const times = results.queries.filter(row => row.view === name).map(row => row.elapsed_ms).sort((a, b) => a - b);
      assert.ok(times.length);
      const p95 = times[Math.ceil(times.length * 0.95) - 1];
      results.views[name] = { queries: times.length, p95_ms: p95 };
      assert.ok(p95 <= 5000);
    }
    assert.ok(Date.now() < expiry, 'Grant expired before observations completed');
    await page.waitForTimeout(Math.max(0, expiry + 1500 - Date.now()));
    assert.equal(await page.evaluate(async () => (await fetch('/api/user')).status), 403);
    const denial = page.waitForResponse(r => r.url() === `${origin}/explore` && r.status() === 403);
    try { await page.goto(`${origin}/explore`); } catch (error) {
      if (!String(error).includes('ERR_HTTP_RESPONSE_CODE_FAILURE')) throw error;
    }
    await denial;
    await page.screenshot({ path: path.join(output, 'expiry-denial.png'), fullPage: true });
    results.expired_cookie_and_navigation_denied = true; results.status = 'PASS';
  } finally {
    fs.writeFileSync(path.join(output, 'browser-result.private.json'), JSON.stringify(results, null, 2), { mode: 0o600 });
    await browser.close();
  }
}

if (process.argv[1] && import.meta.url === pathToFileURL(process.argv[1]).href) {
  assert.equal(process.argv.length, 6, 'Arguments: private-meta.json playwright-module browser-executable private-output');
  await run(...process.argv.slice(2));
}
