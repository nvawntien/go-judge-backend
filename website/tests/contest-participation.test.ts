// @vitest-environment jsdom
import { act, createElement, type ReactNode } from 'react';
import { beforeEach, afterEach, expect, it, vi } from 'vitest';
import { ContestWorkspace } from '../src/features/contests/participation/ContestWorkspace';
import {
  numericId,
  parseParticipationJson,
  serializeOfficialIntent,
  participationApi,
} from '../src/features/contests/participation/api';
import { apiRequest, CredentialScopeInvalidation } from '../src/lib/api';
import { draftKey } from '../src/lib/templates';
import type { Me } from '../src/lib/types';
import { deferred, renderReact } from './helpers/react-dom';
const source = vi.hoisted(() => ({
  token: {} as object | null,
  listeners: new Set<() => void>(),
  capture: () => source.token,
  isCurrent: (t: object) => t === source.token,
  subscribe: (f: () => void) => {
    source.listeners.add(f);
    return () => {
      source.listeners.delete(f);
    };
  },
}));
const auth = vi.hoisted(() => ({
  user: {
    id: '11111111-1111-4111-8111-111111111111',
    role: 'user',
    username: 'learner',
  } as Me | null,
  loading: false,
  notificationCredentials: source,
}));
vi.mock('@/components/AuthProvider', () => ({ useAuth: () => auth }));
vi.mock('next/link', () => ({
  default: ({ children, href, ...props }: { children: ReactNode; href: string }) =>
    createElement('a', { ...props, href }, children),
}));
const cid = '22222222-2222-4222-8222-222222222222',
  pid = '9223372036854775807',
  sid = '9007199254740993';
const attempt = '33333333-3333-4333-8333-333333333333';
const intent = {
  contest_id: cid,
  operation_id: attempt,
  problem_id: pid,
  language: 'GO' as const,
  source_code: '// exact\n"\\"',
};
let view: Awaited<ReturnType<typeof renderReact>> | undefined;
let fetchMock: ReturnType<typeof vi.fn<typeof fetch>>;
let state: 'running' | 'upcoming' | 'finished';
let registered: boolean, capability: boolean, verdictStatus: string;
const path = (p: RequestInfo | URL) => new URL(String(p), 'http://test.local').pathname;
function response(data: unknown, status = 200) {
  return new Response(JSON.stringify({ code: status * 100, msg: '', data }), { status });
}
function wire(data: string, status = 200) {
  return new Response(`{"code":20000,"data":${data}}`, { status });
}
const statement = () =>
  wire(
    `{"id":${pid},"track":"dsa","title":"Private Contest statement","description":"# Solve <script> safely","input_format":"Input","output_format":"Output","time_limit":1.5,"memory_limit":256,"examples":[{"input":"2","expected_output":"4"}],"constraints":["1 <= n"],"hints":[],"author_id":"drop","testcase":"secret"}`,
  );
const receipt = () =>
  wire(`{"id":${sid},"problem_id":${pid},"language":"GO","status":"PENDING"}`, 201);
const text = () => view!.container.textContent!;
const posts = () => fetchMock.mock.calls.filter(([, o]) => o?.method === 'POST');
async function click(label: string) {
  await act(async () =>
    [...view!.container.querySelectorAll<HTMLButtonElement>('button')]
      .find((b) => b.textContent === label)!
      .click(),
  );
}
async function mount() {
  view = await renderReact(createElement(ContestWorkspace, { contestId: cid, problemId: pid }));
}
async function lease(token: object | null) {
  await act(async () => {
    source.token = token;
    source.listeners.forEach((f) => f());
  });
}
beforeEach(() => {
  vi.stubGlobal('IS_REACT_ACT_ENVIRONMENT', true);
  source.token = {};
  auth.user = {
    id: '11111111-1111-4111-8111-111111111111',
    role: 'user',
    username: 'learner',
  } as Me;
  auth.loading = false;
  registered = true;
  capability = true;
  state = 'running';
  verdictStatus = 'ACCEPTED';
  localStorage.clear();
  localStorage.setItem(
    'astracode.auth.credential-epoch.v1',
    JSON.stringify({ nonce: attempt, phase: 'settled' }),
  );
  Object.defineProperty(navigator, 'locks', {
    configurable: true,
    value: {
      request: vi.fn(async (_n: string, _o: unknown, run: () => Promise<unknown>) => run()),
    },
  });
  Object.defineProperty(window, 'matchMedia', {
    configurable: true,
    value: vi.fn(() => ({ matches: false, addEventListener() {}, removeEventListener() {} })),
  });
  fetchMock = vi.fn<typeof fetch>(async (p, o) => {
    const url = path(p);
    if (url.endsWith('/statement')) return statement();
    if (url.endsWith('/registration'))
      return response({ registered, registration_id: registered ? attempt : null });
    if (o?.method === 'POST') return receipt();
    if (url === `/api/v1/submissions/${sid}`) {
      const body = parseParticipationJson(String(posts()[0]?.[1]?.body)) as typeof intent;
      return wire(
        `{"id":${sid},"problem_id":${pid},"language":"GO","status":"${verdictStatus}","user_id":"${auth.user!.id}","attempt_id":"${attempt}","source_code":${JSON.stringify(body.source_code)},"execution_time_ms":12,"memory_used_kb":2048,"passed_testcases":3,"total_testcases":3}`,
      );
    }
    return response({
      contest_id: cid,
      title: 'Round One',
      starts_at: '2026-12-12T00:00:00Z',
      ends_at: '2026-12-12T01:30:00Z',
      schedule_revision: '9007199254740993',
      state,
      problem_ids: state === 'upcoming' ? [] : [pid, '2', '3', '4'],
      capabilities: { registration: true, submission: capability, reminders: false },
    });
  });
  vi.stubGlobal('fetch', fetchMock);
});
afterEach(async () => {
  await view?.unmount();
  view = undefined;
  vi.useRealTimers();
  vi.restoreAllMocks();
  vi.unstubAllGlobals();
  delete (navigator as unknown as { locks?: unknown }).locks;
  localStorage.clear();
});
it('preserves exact integer tokens without touching JSON strings or floating limits', () => {
  expect(
    parseParticipationJson(
      '{"id":9223372036854775807,"safe":42,"limit":1.5,"text":"id 9223372036854775807 \\\"quoted\\\""}',
    ),
  ).toEqual({ id: pid, safe: 42, limit: 1.5, text: 'id 9223372036854775807 "quoted"' });
  expect(() => parseParticipationJson('{"id":01}')).toThrow();
  for (const raw of [
    '{9223372036854775807:1}',
    '{"a":1,9223372036854775807:2}',
    '[09223372036854775807]',
    '[1 9223372036854775807]',
  ])
    expect(() => parseParticipationJson(raw)).toThrow();
  expect(() => numericId(Number(pid))).toThrow();
  expect(() => numericId('9223372036854775808')).toThrow();
});
it('serializes exact numeric IDs unquoted with only paired approved fields', () => {
  const wire = serializeOfficialIntent({ ...intent, priority: 'contest', user_id: 'injected' });
  expect(wire).toContain(`"problem_id":${pid},`);
  expect(wire).not.toContain('priority');
  expect(wire).not.toContain('user_id');
  expect(parseParticipationJson(wire)).toEqual(intent);
  expect(() => serializeOfficialIntent({ ...intent, operation_id: null })).toThrow();
});
it('keeps ordinary API parse/body defaults unchanged and cookie/no-store behavior intact', async () => {
  fetchMock.mockResolvedValueOnce(response({ normal: 42 }));
  expect(await apiRequest('/ordinary', { method: 'POST', body: { normal: 42 } })).toEqual({
    normal: 42,
  });
  expect(fetchMock.mock.calls[0][1]).toMatchObject({
    body: '{"normal":42}',
    credentials: 'include',
    cache: 'no-store',
  });
});
it('refuses dispatch under retired coordinator scope even with wire codecs', async () => {
  await expect(
    participationApi.submit(intent, {
      credentialScope: () => false,
      credentialInvalidation: new CredentialScopeInvalidation(),
    }),
  ).rejects.toThrow();
  expect(fetchMock).not.toHaveBeenCalled();
});
it('loads only the owning safe statement and reuses code/language controls', async () => {
  await mount();
  expect(text()).toContain('Private Contest statement');
  expect(view!.container.querySelector('script')).toBeNull();
  expect(text()).not.toContain('secret');
  expect(view!.container.querySelector('[aria-label="Programming language"]')).not.toBeNull();
  expect(view!.container.querySelector('textarea')?.getAttribute('aria-label')).toContain(
    'Code editor',
  );
  expect(fetchMock.mock.calls.some(([p]) => path(p).startsWith('/api/v1/problems'))).toBe(false);
});
it.each(['upcoming', 'unregistered'] as const)(
  'does not fetch a statement for %s context',
  async (condition) => {
    if (condition === 'upcoming') state = 'upcoming';
    else registered = false;
    await mount();
    expect(text()).not.toContain('Private Contest statement');
    expect(fetchMock.mock.calls.some(([p]) => path(p).endsWith('/statement'))).toBe(false);
  },
);
it('keeps retained post-end statement readable while disabling new submissions', async () => {
  state = 'finished';
  await mount();
  expect(text()).toContain('Private Contest statement');
  expect(
    [...view!.container.querySelectorAll<HTMLButtonElement>('button')].find(
      (b) => b.textContent === 'Submit to Contest',
    )!.disabled,
  ).toBe(true);
  expect(posts()).toHaveLength(0);
});
it('submits paired UUIDs/exact body once and displays server verdict without private cases', async () => {
  await mount();
  await click('Submit to Contest');
  expect(posts()).toHaveLength(1);
  expect(String(posts()[0][1]?.body)).toContain(`"problem_id":${pid}`);
  const sent = parseParticipationJson(String(posts()[0][1]?.body)) as typeof intent;
  expect(sent.contest_id).toBe(cid);
  expect(sent.operation_id).toMatch(/^[a-f0-9-]{36}$/);
  expect(text()).toContain(`Official submission received: ${sid}`);
  expect(text()).toContain('Accepted');
  expect(text()).toContain('Passed 3 / 3');
  expect(fetchMock.mock.calls.some(([p]) => path(p) === `/api/v1/submissions/${sid}`)).toBe(true);
  await click('Edit a new attempt');
  expect(text()).toContain('Submit to Contest');
});
it('freezes uncertain payload and operation across explicit retry after end; no auto replay', async () => {
  const original = fetchMock.getMockImplementation()!;
  let calls = 0;
  fetchMock.mockImplementation(async (p, o) =>
    o?.method === 'POST' && ++calls === 1 ? response(null, 503) : original(p, o),
  );
  await mount();
  await click('Submit to Contest');
  expect(posts()).toHaveLength(1);
  expect(text()).toContain('unconfirmed');
  expect(view!.container.querySelector('textarea')?.readOnly).toBe(true);
  state = 'finished';
  await click('Refresh access');
  await click('Retry original submission');
  expect(posts()).toHaveLength(2);
  expect(posts()[1][1]?.body).toBe(posts()[0][1]?.body);
  expect(text()).toContain('Accepted');
});
it('disables duplicate original retry while transport is pending', async () => {
  const original = fetchMock.getMockImplementation()!,
    pending = deferred<Response>();
  fetchMock.mockImplementation((p, o) => (o?.method === 'POST' ? pending.promise : original(p, o)));
  await mount();
  await click('Submit to Contest');
  expect(posts()).toHaveLength(1);
  expect(
    [...view!.container.querySelectorAll<HTMLButtonElement>('button')].find(
      (b) => b.textContent === 'Retry original submission',
    )!.disabled,
  ).toBe(true);
  await act(async () => pending.resolve(receipt()));
  expect(posts()).toHaveLength(1);
});
it('hides statement during lease renewal and reauthorizes without replaying uncertain writes', async () => {
  const original = fetchMock.getMockImplementation()!;
  fetchMock.mockImplementation((p, o) =>
    o?.method === 'POST' ? Promise.resolve(response(null, 503)) : original(p, o),
  );
  await mount();
  await click('Submit to Contest');
  await lease(null);
  expect(text()).not.toContain('Private Contest statement');
  await lease({});
  expect(text()).toContain('Private Contest statement');
  expect(posts()).toHaveLength(1);
  expect(text()).toContain('unconfirmed');
});
it('removes privileged content on owning authorization denial and never falls back', async () => {
  const original = fetchMock.getMockImplementation()!;
  fetchMock.mockImplementation((p, o) =>
    path(p).endsWith('/statement') ? Promise.resolve(response(null, 403)) : original(p, o),
  );
  await mount();
  expect(text()).toContain('Contest access denied');
  expect(view!.container.querySelector('textarea')).toBeNull();
  expect(fetchMock.mock.calls.some(([p]) => path(p).startsWith('/api/v1/problems'))).toBe(false);
});
it('rejects old account statement response and keeps draft keys isolated from practice and other contests', async () => {
  const original = fetchMock.getMockImplementation()!,
    pending = deferred<Response>();
  fetchMock.mockImplementation((p, o) =>
    path(p).endsWith('/statement') ? pending.promise : original(p, o),
  );
  await mount();
  auth.user = { ...auth.user!, id: '44444444-4444-4444-8444-444444444444' };
  registered = false;
  await view!.rerender(createElement(ContestWorkspace, { contestId: cid, problemId: pid }));
  await act(async () => pending.resolve(statement()));
  expect(text()).not.toContain('Private Contest statement');
  expect(draftKey('a', 1, 'GO')).toBe('astra-draft:v2:["a",1,"GO"]');
  expect(draftKey('a', `contest:${cid}:${pid}`, 'GO')).not.toBe(
    draftKey('b', `contest:${cid}:${pid}`, 'GO'),
  );
});
it('does not show another actor or mismatched problem verdict', async () => {
  const original = fetchMock.getMockImplementation()!;
  fetchMock.mockImplementation((p, o) =>
    path(p) === `/api/v1/submissions/${sid}`
      ? Promise.resolve(wire(`{"id":${sid},"problem_id":2,"language":"GO","status":"ACCEPTED"}`))
      : original(p, o),
  );
  await mount();
  await click('Submit to Contest');
  expect(text()).not.toContain('Accepted');
  expect(text()).toContain('temporarily unavailable');
});
it('keeps statement readable but disables new submit when runtime capability is false', async () => {
  capability = false;
  await mount();
  expect(text()).toContain('Private Contest statement');
  expect(
    [...view!.container.querySelectorAll<HTMLButtonElement>('button')].find(
      (b) => b.textContent === 'Submit to Contest',
    )!.disabled,
  ).toBe(true);
  expect(posts()).toHaveLength(0);
});
it('releases definitely rejected validation for editing without retrying the mutation', async () => {
  const original = fetchMock.getMockImplementation()!;
  fetchMock.mockImplementation((p, o) =>
    o?.method === 'POST' ? Promise.resolve(response(null, 400)) : original(p, o),
  );
  await mount();
  await click('Submit to Contest');
  expect(posts()).toHaveLength(1);
  expect(text()).toContain('Submission rejected');
  expect(view!.container.querySelector('textarea')?.readOnly).toBe(false);
});
it('keeps conflict binding frozen rather than inventing another operation UUID', async () => {
  const original = fetchMock.getMockImplementation()!;
  fetchMock.mockImplementation((p, o) =>
    o?.method === 'POST' ? Promise.resolve(response(null, 409)) : original(p, o),
  );
  await mount();
  await click('Submit to Contest');
  await click('Retry original submission');
  expect(posts()).toHaveLength(2);
  expect(posts()[1][1]?.body).toBe(posts()[0][1]?.body);
  expect(text()).toContain('conflicts with its server binding');
});
it('polls serial authoritative pending verdicts and stops at terminal status', async () => {
  verdictStatus = 'JUDGING';
  await mount();
  await click('Submit to Contest');
  expect(text()).toContain('Judging');
  vi.useFakeTimers();
  // Start a fresh timer under fake time rather than depending on wall-clock delays.
  await click('Refresh verdict');
  verdictStatus = 'ACCEPTED';
  await act(async () => {
    await vi.advanceTimersByTimeAsync(4000);
  });
  expect(text()).toContain('Accepted');
  const count = fetchMock.mock.calls.filter(
    ([p]) => path(p) === `/api/v1/submissions/${sid}`,
  ).length;
  await act(async () => {
    await vi.advanceTimersByTimeAsync(16000);
  });
  expect(
    fetchMock.mock.calls.filter(([p]) => path(p) === `/api/v1/submissions/${sid}`),
  ).toHaveLength(count);
});
it('rejects an old contest verdict response after route change', async () => {
  const original = fetchMock.getMockImplementation()!,
    pending = deferred<Response>();
  fetchMock.mockImplementation((p, o) =>
    path(p) === `/api/v1/submissions/${sid}` ? pending.promise : original(p, o),
  );
  await mount();
  await click('Submit to Contest');
  await view!.rerender(createElement(ContestWorkspace, { contestId: cid, problemId: '2' }));
  await act(async () =>
    pending.resolve(
      wire(
        `{"id":${sid},"problem_id":${pid},"language":"GO","status":"ACCEPTED","user_id":"${auth.user!.id}","attempt_id":"${attempt}","source_code":""}`,
      ),
    ),
  );
  expect(text()).not.toContain('Accepted');
  expect(text()).not.toContain(`Official submission received: ${sid}`);
});
it('shows honest unavailability and retry when statement API is missing', async () => {
  const original = fetchMock.getMockImplementation()!;
  fetchMock.mockImplementation((p, o) =>
    path(p).endsWith('/statement') ? Promise.resolve(response(null, 503)) : original(p, o),
  );
  await mount();
  expect(text()).toContain('Contest workspace unavailable');
  expect(view!.container.querySelector('textarea')).toBeNull();
  expect(posts()).toHaveLength(0);
});
it('keeps same-actor draft source through foreground retirement without exposing it while unbound', async () => {
  await mount();
  const field = view!.container.querySelector('textarea')!;
  await act(async () => {
    Object.getOwnPropertyDescriptor(HTMLTextAreaElement.prototype, 'value')!.set!.call(
      field,
      '// unsaved own code',
    );
    field.dispatchEvent(new Event('input', { bubbles: true }));
  });
  await lease(null);
  expect(view!.container.querySelector('textarea')).toBeNull();
  await lease({});
  expect(view!.container.querySelector('textarea')?.value).toBe('// unsaved own code');
});
it('warns before reload while an original operation is unresolved and explains its mounted lifetime', async () => {
  const original = fetchMock.getMockImplementation()!;
  fetchMock.mockImplementation((p, o) =>
    o?.method === 'POST' ? Promise.resolve(response(null, 503)) : original(p, o),
  );
  await mount();
  await click('Submit to Contest');
  expect(text()).toContain('Leaving or reloading loses this workspace');
  const event = new Event('beforeunload', { cancelable: true });
  window.dispatchEvent(event);
  expect(event.defaultPrevented).toBe(true);
  expect(posts()).toHaveLength(1);
});
it('cancels ordinary link navigation without replacing or replaying the original operation', async () => {
  const original = fetchMock.getMockImplementation()!;
  fetchMock.mockImplementation((p, o) =>
    o?.method === 'POST' ? Promise.resolve(response(null, 503)) : original(p, o),
  );
  const confirm = vi.spyOn(window, 'confirm').mockReturnValue(false);
  await mount();
  await click('Submit to Contest');
  const link = view!.container.querySelector('a')!,
    downstream = vi.fn();
  link.addEventListener('click', downstream);
  const event = new MouseEvent('click', { bubbles: true, cancelable: true, button: 0 });
  await act(async () => {
    link.dispatchEvent(event);
  });
  expect(confirm).toHaveBeenCalledOnce();
  expect(event.defaultPrevented).toBe(true);
  expect(downstream).not.toHaveBeenCalled();
  const body = posts()[0][1]?.body;
  await click('Retry original submission');
  expect(posts()[1][1]?.body).toBe(body);
});
it('lets explicitly confirmed navigation proceed without an automatic mutation', async () => {
  const original = fetchMock.getMockImplementation()!;
  fetchMock.mockImplementation((p, o) =>
    o?.method === 'POST' ? Promise.resolve(response(null, 503)) : original(p, o),
  );
  const confirm = vi.spyOn(window, 'confirm').mockReturnValue(true);
  await mount();
  await click('Submit to Contest');
  const link = view!.container.querySelector('a')!,
    downstream = vi.fn((e: Event) => e.preventDefault());
  link.addEventListener('click', downstream);
  await act(async () => {
    link.dispatchEvent(new MouseEvent('click', { bubbles: true, cancelable: true, button: 0 }));
  });
  expect(confirm).toHaveBeenCalledOnce();
  expect(downstream).toHaveBeenCalledOnce();
  expect(posts()).toHaveLength(1);
});
it('keeps new-tab, modifier, download and hash-only links free of leave prompts', async () => {
  const original = fetchMock.getMockImplementation()!;
  fetchMock.mockImplementation((p, o) =>
    o?.method === 'POST' ? Promise.resolve(response(null, 503)) : original(p, o),
  );
  const confirm = vi.spyOn(window, 'confirm').mockReturnValue(false);
  await mount();
  await click('Submit to Contest');
  for (const type of ['blank', 'modifier', 'download', 'hash']) {
    const link = document.createElement('a');
    link.href = type === 'hash' ? '#reading' : '/contests';
    if (type === 'blank') link.target = '_blank';
    if (type === 'download') link.download = 'source';
    document.body.append(link);
    link.addEventListener('click', (e) => e.preventDefault());
    await act(async () => {
      link.dispatchEvent(
        new MouseEvent('click', {
          bubbles: true,
          cancelable: true,
          button: 0,
          ctrlKey: type === 'modifier',
        }),
      );
    });
    link.remove();
  }
  expect(confirm).not.toHaveBeenCalled();
  expect(posts()).toHaveLength(1);
});
it('removes reload warnings after a receipt and after account retirement', async () => {
  const original = fetchMock.getMockImplementation()!;
  let uncertain = true;
  fetchMock.mockImplementation((p, o) =>
    o?.method === 'POST' && uncertain ? Promise.resolve(response(null, 503)) : original(p, o),
  );
  await mount();
  await click('Submit to Contest');
  let event = new Event('beforeunload', { cancelable: true });
  window.dispatchEvent(event);
  expect(event.defaultPrevented).toBe(true);
  uncertain = false;
  await click('Retry original submission');
  event = new Event('beforeunload', { cancelable: true });
  window.dispatchEvent(event);
  expect(event.defaultPrevented).toBe(false);
  await click('Edit a new attempt');
  uncertain = true;
  await click('Submit to Contest');
  auth.user = { ...auth.user!, id: '44444444-4444-4444-8444-444444444444' };
  await view!.rerender(createElement(ContestWorkspace, { contestId: cid, problemId: pid }));
  event = new Event('beforeunload', { cancelable: true });
  window.dispatchEvent(event);
  expect(event.defaultPrevented).toBe(false);
});
it('does not recreate or replay an unresolved operation after the workspace remounts', async () => {
  const original = fetchMock.getMockImplementation()!;
  fetchMock.mockImplementation((p, o) =>
    o?.method === 'POST' ? Promise.resolve(response(null, 503)) : original(p, o),
  );
  await mount();
  await click('Submit to Contest');
  await view!.unmount();
  view = undefined;
  await mount();
  expect(posts()).toHaveLength(1);
  expect(text()).not.toContain('Original operation is unconfirmed');
  expect(text()).toContain('Submit to Contest');
  const event = new Event('beforeunload', { cancelable: true });
  window.dispatchEvent(event);
  expect(event.defaultPrevented).toBe(false);
});
