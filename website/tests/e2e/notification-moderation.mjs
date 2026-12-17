// Run with node --test tests/e2e/notification-moderation.mjs. Live execution writes one
// non-publishing Quiz review. Only use approved dedicated accounts on a send-disabled, same-origin stack.
// Set NOTIFICATION_QUIZ_RUN=1, PLAYWRIGHT_MODULE=/absolute/path/to/playwright/index.mjs,
// and NOTIFICATION_QUIZ_INPUT to a private 0600 JSON file outside the checkout with
// {origin, contributor, moderator}. Each account needs {id, identifier, password}.
// Without opt-in only the offline checks run. Never capture traces or print API responses.
import assert from 'node:assert/strict';
import { EventEmitter } from 'node:events';
import { constants, openSync, fstatSync, readFileSync, closeSync } from 'node:fs';
import { isAbsolute } from 'node:path';
import { test } from 'node:test';
import { pathToFileURL } from 'node:url';

const inbox = '/api/v1/notifications';
const queue = '/admin/quiz-reviews';
const authoring = '/contributions/quiz/new';
const uuid = /^[0-9a-f]{8}(?:-[0-9a-f]{4}){3}-[0-9a-f]{12}$/;

function validateInput({ origin, contributor, moderator }) {
  assert.ok(['https://staging.astracode.app', 'https://localhost:3000'].includes(origin));
  for (const account of [contributor, moderator]) {
    for (const key of ['id', 'identifier', 'password']) {
      assert.ok(typeof account[key] === 'string' && account[key].trim().length);
    }
  }
  assert.notEqual(contributor.id, moderator.id);
  assert.notEqual(contributor.identifier, moderator.identifier);
}

function privateInput(file) {
  assert.ok(isAbsolute(file));
  const fd = openSync(file, constants.O_RDONLY | constants.O_NOFOLLOW | constants.O_NONBLOCK);
  try {
    const stat = fstatSync(fd);
    assert.ok(stat.isFile() && stat.size < 16384 && stat.uid === process.getuid());
    assert.equal(stat.mode & 0o077, 0);
    const input = JSON.parse(readFileSync(fd, 'utf8'));
    validateInput(input);
    return input;
  } finally {
    closeSync(fd);
  }
}

function uniqueNotice(list, reference, feedback) {
  const matches = list.items.filter((item) => item.reference.review_id === reference.review_id);
  assert.equal(matches.length, 1);
  const [notice] = matches;
  assert.equal(notice.kind, 'moderation_changes_requested');
  assert.deepEqual(notice.reference, reference);
  assert.ok(uuid.test(notice.id) && !JSON.stringify(notice).includes(feedback));
  return notice;
}

const button = (view, name) => view.getByRole('button', { name, exact: true });
const badge = (view, count) => button(view, `Notifications (${count} unread)`);
const pathOf = (response) => new URL(response.url()).pathname;

async function data(response) {
  assert.ok(response.ok());
  const body = await response.json();
  return body.data ?? body;
}

async function signIn(page, account, role, next) {
  await page.goto('/login?next=' + encodeURIComponent(next));
  await page.getByLabel('Email or username').fill(account.identifier);
  await page.locator('input[autocomplete="current-password"]').fill(account.password);
  await button(page.locator('form'), 'Sign in').click();
  await page.waitForURL((url) => url.pathname === next);
  const me = await data(await page.request.get('/api/v1/me'));
  assert.ok(me.role === role && me.id === account.id && me.is_active);
}

// Observe the native EventSource passively. A refresh, direct read or SSE handshake alone
// cannot substitute for a version-matched change event and the UI's automatic list refresh.
async function observeStream(page) {
  const session = await page.context().newCDPSession(page);
  const tracker = trackStreams(session);
  await session.send('Network.enable');
  return tracker;
}

function trackStreams(session) {
  const changes = new Set();
  const active = new Set();
  let opened = 0;
  let latest;
  session.on('Network.responseReceived', ({ requestId, response }) => {
    if (response.status === 200 && new URL(response.url).pathname === '/events/notifications') {
      latest = requestId;
      active.add(requestId);
      opened++;
    }
  });
  for (const name of ['Network.loadingFinished', 'Network.loadingFailed']) {
    session.on(name, ({ requestId }) => active.delete(requestId));
  }
  session.on('Network.eventSourceMessageReceived', ({ requestId, eventName, eventId, data }) => {
    if (requestId !== latest || !active.has(requestId) || eventName !== 'notification.changed')
      return;
    try {
      const event = JSON.parse(data);
      if (Object.keys(event).length === 1 && event.version === eventId) changes.add(eventId);
    } catch {
      // Malformed frames cannot establish delivery.
    }
  });
  return {
    changes,
    beforeLogout() {
      assert.equal(active.size, 1);
      assert.ok(active.has(latest));
      const generation = opened;
      return () => {
        assert.equal(opened, generation, 'stream reopened during logout');
        return active.size === 0;
      };
    },
  };
}

// CDP and Playwright responses are delivered on independent sessions.
async function waitForObservation(check) {
  const deadline = performance.now() + 2000;
  while (!check()) {
    if (performance.now() >= deadline) throw new Error('missing stream observation');
    await new Promise((resolve) => setTimeout(resolve, 20));
  }
}

async function submit(page, question) {
  await page.getByLabel('Question', { exact: true }).fill(question);
  for (const [index, option] of ['Stack', 'Queue', 'Set', 'Heap'].entries()) {
    await page.getByLabel('Answer ' + (index + 1), { exact: true }).fill(option);
  }
  await page.getByLabel('Correct answer').selectOption('2');
  await page.getByLabel('Explanation').fill('A queue removes the earliest inserted item first.');
  const [saved] = await Promise.all([
    page.waitForResponse((r) => /^\/api\/v1\/quizzes\/[^/]+\/draft$/.test(pathOf(r))),
    button(page, 'Save draft').click(),
  ]);
  const draft = await data(saved);
  await button(page, 'Submit for review').click();
  const review = await page
    .getByRole('status')
    .filter({ hasText: 'Review submitted.' })
    .locator('code')
    .innerText();
  assert.ok(uuid.test(review) && uuid.test(draft.quiz_id) && uuid.test(draft.revision_id));
  return { ...draft, review_id: review };
}

async function inspectAndClaim(page, draft, question) {
  const load = async (control) => {
    await Promise.all([
      page.waitForResponse((r) => pathOf(r) === '/api/v1/content-reviews' && r.ok()),
      control.click(),
    ]);
  };
  await load(button(page, 'Refresh reviews'));
  const results = page.getByRole('region', { name: 'Quiz review queue' });
  await results.waitFor();
  const row = results.getByRole('listitem').filter({ hasText: draft.review_id });
  for (let i = 0; i < 10 && !(await row.count()); i++) {
    await load(button(results, 'Next page'));
    await results.waitFor();
  }
  await row.getByText(draft.revision_id, { exact: true }).waitFor();
  await button(row, 'Inspect Quiz').click();
  const panel = page.getByRole('region', { name: 'Submitted Quiz' });
  await panel.getByText(draft.revision_id, { exact: true }).waitFor();
  await panel.getByText(question, { exact: true }).waitFor();
  await panel.getByText('Queue — Correct answer', { exact: true }).waitFor();
  await button(panel, 'Claim review').click();
  await panel.getByLabel('Request changes').check();
}

async function journey(browser, config, step) {
  const contexts = [];
  async function isolatedPage() {
    const context = await browser.newContext({ baseURL: config.origin, serviceWorkers: 'block' });
    contexts.push(context);
    context.setDefaultTimeout(15000);
    await context.route('**/*', (route) =>
      new URL(route.request().url()).origin === config.origin ? route.continue() : route.abort(),
    );
    return context.newPage();
  }

  try {
    step('verify dedicated identities, queue and live Inbox before writing');
    const contributor = await isolatedPage();
    const moderator = await isolatedPage();
    const streams = await observeStream(contributor);
    const { changes } = streams;
    await signIn(moderator, config.moderator, 'moderator', queue);
    await moderator.getByRole('region', { name: 'Quiz review queue' }).waitFor();
    const [initial] = await Promise.all([
      contributor.waitForResponse((r) => pathOf(r) === '/events/notifications' && r.ok()),
      signIn(contributor, config.contributor, 'user', authoring),
    ]);
    assert.ok(initial.headers()['content-type'].startsWith('text/event-stream'));
    const baseline = await data(await contributor.request.get(inbox));
    const count = baseline.unread_count;
    await badge(contributor, count).waitFor();

    step('save and submit the Quiz');
    const question = 'Which collection follows first-in, first-out ordering?';
    const feedback = 'Please add a short example of enqueue and dequeue operations.';
    const draft = await submit(contributor, question);

    step('inspect and claim the exact revision');
    await inspectAndClaim(moderator, draft, question);
    await moderator.getByLabel('Changes the author needs to make').fill(feedback);
    changes.clear();
    step('request changes and receive the matching realtime update');
    const [response] = await Promise.all([
      contributor.waitForResponse(
        async (r) => {
          if (pathOf(r) !== inbox || !r.ok()) return false;
          const list = await data(r);
          return list.items.some((item) => item.reference.review_id === draft.review_id);
        },
        { timeout: 60000 },
      ),
      button(moderator, 'Confirm decision').click(),
    ]);
    const decision = await moderator
      .getByRole('status')
      .filter({ hasText: 'Decision recorded.' })
      .locator('code')
      .innerText();
    assert.ok(uuid.test(decision));
    const reference = {
      content_kind: 'quiz',
      review_id: draft.review_id,
      subject: draft.quiz_id,
      decision_id: decision,
    };
    const delivered = await data(response);
    assert.ok(BigInt(delivered.version) > BigInt(baseline.version));
    await waitForObservation(() => changes.has(delivered.version));
    assert.equal(delivered.unread_count, count + 1);
    const notice = uniqueNotice(delivered, reference, feedback);
    assert.equal(notice.read_at, null);
    await badge(contributor, count + 1).click();
    const dialog = contributor.getByRole('dialog', { name: 'Notifications' });
    const row = dialog.getByRole('listitem').filter({ hasText: draft.quiz_id });
    await row.getByText('Changes requested', { exact: true }).waitFor();
    assert.ok(!(await row.innerText()).includes(feedback));

    step('reject cross-account access');
    const path = inbox + '/' + notice.id + '/read';
    const other = await data(await moderator.request.get(inbox));
    assert.ok(
      !other.items.some(
        (item) => item.id === notice.id || item.reference.review_id === draft.review_id,
      ),
    );
    const denied = await moderator.request.patch(path, { data: { is_read: true } });
    assert.equal(denied.status(), 404);
    assert.equal(
      uniqueNotice(await data(await contributor.request.get(inbox)), reference, feedback).read_at,
      null,
    );

    step('mark read and verify the same persisted row after reload');
    const [patch] = await Promise.all([
      contributor.waitForResponse((r) => pathOf(r) === path && r.request().method() === 'PATCH'),
      button(row, 'Mark Changes requested as read').click(),
    ]);
    const read = await data(patch);
    assert.ok(read.id === notice.id && Number.isFinite(Date.parse(read.read_at)));
    assert.equal(read.unread_count, count);
    await badge(contributor, count).waitFor();
    // Prepare the writer before reload so switching tabs cannot itself retire
    // the credential scope whose private details we test below.
    const writer = await contributor.context().newPage();
    await writer.goto(authoring);
    const account = writer.getByRole('button', { name: /^Account menu for / });
    await account.waitFor();
    await contributor.bringToFront();
    const [, refreshed] = await Promise.all([
      contributor.waitForResponse((r) => pathOf(r) === '/events/notifications' && r.ok()),
      contributor.waitForResponse((r) => pathOf(r) === inbox && r.ok()),
      contributor.reload({ waitUntil: 'domcontentloaded' }),
    ]);
    const persisted = uniqueNotice(await data(refreshed), reference, feedback);
    assert.equal(persisted.id, notice.id);
    assert.equal(persisted.read_at, read.read_at);
    await badge(contributor, count).click();
    await row.getByText('Read', { exact: true }).filter({ visible: true }).waitFor();

    step('open authorized historical feedback from the persisted notification');
    const detailPath = '/api/v1/content-reviews/' + draft.review_id + '/decisions/' + decision;
    const [detail] = await Promise.all([
      contributor.waitForResponse((r) => pathOf(r) === detailPath && r.ok()),
      button(row, 'View review details').click(),
    ]);
    assert.ok(detail.headers()['cache-control']?.includes('no-store'));
    await row.getByText(feedback, { exact: true }).waitFor();

    step('retire the visible Inbox and close its stream on logout from another tab');
    const closed = streams.beforeLogout();
    // Use the app's actual controls without focusing the writer. A focus change
    // would independently clear the original tab even if logout were broken.
    await contributor.evaluate(() => {
      if (!document.hasFocus() || document.hidden) throw new Error('inactive reader');
      window.readerBlurred = false;
      window.addEventListener(
        'blur',
        () => {
          window.readerBlurred = true;
        },
        { once: true },
      );
    });
    await account.evaluate((element) => element.click());
    const [logout] = await Promise.all([
      writer.waitForResponse(
        (r) => pathOf(r) === '/api/v1/auth/logout' && r.request().method() === 'POST',
      ),
      writer
        .getByRole('menuitem', { name: 'Sign out', exact: true })
        .evaluate((element) => element.click()),
    ]);
    assert.ok(logout.ok());
    await contributor.getByText(feedback, { exact: true }).waitFor({ state: 'detached' });
    await contributor
      .getByRole('button', { name: /^Notifications \(/ })
      .waitFor({ state: 'detached' });
    assert.equal((await contributor.request.get(inbox)).status(), 401);
    assert.ok(
      await contributor.evaluate(() => window.readerBlurred === false && document.hasFocus()),
    );
    await waitForObservation(closed);
  } finally {
    const results = await Promise.allSettled(
      contexts.map(async (context) => {
        try {
          const logout = await context.request.post('/api/v1/auth/logout');
          assert.ok(logout.ok() || logout.status() === 401);
        } finally {
          await context.close();
        }
      }),
    );
    if (results.some((result) => result.status === 'rejected')) {
      step('session cleanup failed');
      throw new Error('logout failed');
    }
  }
}

test('logout requires closure of the live Notification stream without a replacement', () => {
  const session = new EventEmitter();
  const streams = trackStreams(session);
  const open = (requestId) =>
    session.emit('Network.responseReceived', {
      requestId,
      response: { status: 200, url: 'https://example.invalid/events/notifications' },
    });
  assert.throws(() => streams.beforeLogout());
  open('original');
  const closed = streams.beforeLogout();
  session.emit('Network.loadingFinished', { requestId: 'other' });
  assert.equal(closed(), false);
  session.emit('Network.loadingFailed', { requestId: 'original' });
  assert.equal(closed(), true);
  open('replacement');
  session.emit('Network.loadingFinished', { requestId: 'replacement' });
  assert.throws(closed);
});

test('ignore messages from superseded or closed streams', () => {
  const session = new EventEmitter();
  const { changes } = trackStreams(session);
  for (const requestId of ['old', 'current'])
    session.emit('Network.responseReceived', {
      requestId,
      response: { status: 200, url: 'https://example.invalid/events/notifications' },
    });
  const changed = (requestId, eventId) =>
    session.emit('Network.eventSourceMessageReceived', {
      requestId,
      eventName: 'notification.changed',
      eventId,
      data: JSON.stringify({ version: eventId }),
    });
  changed('old', '4');
  changed('current', '5');
  session.emit('Network.loadingFinished', { requestId: 'current' });
  changed('current', '6');
  assert.deepEqual([...changes], ['5']);
});

test('reject production targets and reused identities', () => {
  const contributor = { id: '1', identifier: 'first', password: 'fixture' };
  const moderator = { id: '2', identifier: 'second', password: 'fixture' };
  const origin = 'https://localhost:3000';
  validateInput({ origin, contributor, moderator });
  assert.throws(() => validateInput({ origin: 'http://localhost:3000', contributor, moderator }));
  assert.throws(() => validateInput({ origin: 'https://astracode.app', contributor, moderator }));
  assert.throws(() => validateInput({ origin, contributor, moderator: contributor }));
});

test('reject duplicate, mismatched and private Inbox projections', () => {
  const reference = {
    review_id: 'review',
    decision_id: 'decision',
    subject: 'quiz',
    content_kind: 'quiz',
  };
  const item = {
    id: 'a4975b33-32a9-4ec1-ac1d-8c8ec99f585f',
    kind: 'moderation_changes_requested',
    reference,
  };
  const check = (...items) => uniqueNotice({ items }, reference, 'private feedback');
  assert.equal(check(item), item);
  assert.throws(() => check(item, item));
  assert.throws(() => check({ ...item, reference: { ...reference, decision_id: 'other' } }));
  assert.throws(() => check({ ...item, comment: 'private feedback' }));
});

test(
  'Quiz review reaches only the contributor via realtime and survives reload',
  { skip: process.env.NOTIFICATION_QUIZ_RUN !== '1' },
  async (t) => {
    let phase = 'protected inputs';
    try {
      assert.ok(!process.env.DEBUG && !process.env.PWDEBUG);
      const config = privateInput(process.env.NOTIFICATION_QUIZ_INPUT);
      assert.ok(isAbsolute(process.env.PLAYWRIGHT_MODULE));
      const { chromium } = await import(pathToFileURL(process.env.PLAYWRIGHT_MODULE).href);
      const browser = await chromium.launch({ headless: true });
      try {
        await journey(browser, config, (name) => {
          phase = name;
          t.diagnostic(name);
        });
      } finally {
        await browser.close();
      }
    } catch {
      // Playwright errors can include credentials, tickets, page contents or API responses.
      throw new Error('Quiz journey failed during ' + phase);
    }
  },
);
