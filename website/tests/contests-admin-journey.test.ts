// @vitest-environment jsdom

import { act, createElement, type ReactNode } from 'react';
import { afterEach, beforeEach, expect, it, vi } from 'vitest';
import Home from '../src/app/admin/contests/page';
import NewContest from '../src/app/admin/contests/new/page';
import Manage from '../src/app/admin/contests/[id]/page';
import { ADMIN_NAV_ITEMS, adminPageTitle } from '../src/components/admin/AdminNavigation';
import type { Me } from '../src/lib/types';
import { deferred, renderReact } from './helpers/react-dom';

const auth = vi.hoisted(() => ({ user: null as Me | null, loading: false }));
const navigation = vi.hoisted(() => ({
  id: '11111111-1111-4111-8111-111111111111',
  push: vi.fn(),
}));
vi.mock('@/components/AuthProvider', () => ({ useAuth: () => auth }));
vi.mock('next/navigation', () => ({ useParams: () => navigation, useRouter: () => navigation }));
vi.mock('next/link', () => ({
  default: ({ children, href, ...props }: { children: ReactNode; href: string }) =>
    createElement('a', { ...props, href }, children),
}));

const id = '11111111-1111-4111-8111-111111111111',
  other = '22222222-2222-4222-8222-222222222222';
const admin = {
  id: '33333333-3333-4333-8333-333333333333',
  username: 'admin-a',
  role: 'admin',
} as Me;
const secondAdmin = { ...admin, id: '44444444-4444-4444-8444-444444444444', username: 'admin-b' };
const draft = {
  contest_id: id,
  title: 'Private round',
  starts_at: '2026-12-12T09:00:00Z',
  ends_at: '2026-12-12T10:30:00Z',
  schedule_revision: '0',
  state: 'draft',
  problem_ids: ['1', '2', '3', '9223372036854775807'],
  capabilities: { registration: false, submission: false, reminders: false },
};
let view: Awaited<ReturnType<typeof renderReact>> | undefined;
let fetchMock: ReturnType<typeof vi.fn<typeof fetch>>;
function response(
  data: unknown,
  status = 200,
  code = status === 201 ? 20100 : status < 400 ? 20003 : status * 100,
) {
  return new Response(
    JSON.stringify({
      status: status < 400 ? 'success' : 'error',
      code,
      data,
      msg: status >= 400 ? 'private backend diagnostic' : '',
    }),
    { status, headers: { 'Content-Type': 'application/json' } },
  );
}
function path(input: RequestInfo | URL) {
  return new URL(String(input), 'http://local.test');
}
function input(label: string) {
  return [...view!.container.querySelectorAll('label')]
    .find((node) => node.textContent?.startsWith(label))!
    .querySelector('input')!;
}
async function fill(label: string, value: string) {
  await act(async () => {
    const node = input(label);
    Object.getOwnPropertyDescriptor(HTMLInputElement.prototype, 'value')!.set!.call(node, value);
    node.dispatchEvent(new Event('input', { bubbles: true }));
    node.dispatchEvent(new Event('change', { bubbles: true }));
  });
}
async function click(label: string) {
  await act(async () =>
    [...view!.container.querySelectorAll<HTMLButtonElement>('button')]
      .find((node) => node.textContent === label)!
      .click(),
  );
}
async function validForm() {
  await fill('Title', 'Private round');
  await fill('Start time', '2026-12-12T09:00');
  for (const [index, value] of ['1', '2', '3', '9223372036854775807'].entries())
    await fill(`Problem ${index + 1} ID`, value);
}

beforeEach(() => {
  vi.stubGlobal('IS_REACT_ACT_ENVIRONMENT', true);
  auth.user = admin;
  auth.loading = false;
  navigation.id = id;
  navigation.push.mockReset();
  vi.spyOn(crypto, 'randomUUID').mockReturnValue(id);
  fetchMock = vi.fn<typeof fetch>(async (target, init) => {
    const url = path(target);
    if (url.pathname === '/api/v1/admin/contests' && (!init?.method || init.method === 'GET')) {
      return response({ items: [draft], total: 1, page: 1, page_size: 20 });
    }
    return response(draft);
  });
  vi.stubGlobal('fetch', fetchMock);
});
afterEach(async () => {
  await view?.unmount();
  view = undefined;
  vi.restoreAllMocks();
  vi.unstubAllGlobals();
});

it('makes administration discoverable only to admins, lists private drafts, and opens an existing draft by exact ID', async () => {
  const entry = ADMIN_NAV_ITEMS.find((item) => item.href === '/admin/contests');
  expect(entry?.minRole).toBe('admin');
  expect(adminPageTitle('/admin/contests/new')).toBe('New contest');
  expect(adminPageTitle(`/admin/contests/${id}`)).toBe('Contest management');
  view = await renderReact(createElement(Home));
  expect(view.container.querySelector('a[href="/admin/contests/new"]')).not.toBeNull();
  expect(view.container.textContent).toContain('Private round');
  expect(view.container.querySelector(`a[href="/admin/contests/${id}"]`)).not.toBeNull();
  await fill('Contest ID', '../private');
  await click('Open contest');
  expect(view.container.textContent).toContain('Enter a valid contest ID');
  expect(navigation.push).not.toHaveBeenCalled();
  await fill('Contest ID', id);
  auth.user = secondAdmin;
  await view.rerender(createElement(Home));
  expect(input('Contest ID').value).toBe('');
  await fill('Contest ID', id);
  await click('Open contest');
  expect(navigation.push).toHaveBeenCalledExactlyOnceWith(`/admin/contests/${id}`);
  expect(
    fetchMock.mock.calls.every(([target]) => path(target).pathname === '/api/v1/admin/contests'),
  ).toBe(true);
});

it.each([null, { ...admin, role: 'user' }, { ...admin, role: 'moderator' }])(
  'does no private work for a non-admin actor',
  async (user) => {
    auth.user = user as Me | null;
    view = await renderReact(createElement(Home));
    expect(view.container.textContent).toContain('403 Forbidden');
    await view.rerender(createElement(NewContest));
    expect(view.container.textContent).toContain('403 Forbidden');
    await view.rerender(createElement(Manage));
    expect(view.container.textContent).toContain('403 Forbidden');
    expect(fetchMock).not.toHaveBeenCalled();
  },
);

it('creates through DSA selection, edits a private draft and confirms only authoritative scheduling', async () => {
  const post = deferred<Response>();
  let schedules = 0;
  fetchMock.mockImplementation(async (target, init) => {
    const url = path(target);
    if (url.pathname === '/api/v1/admin/problems') {
      expect(url.searchParams.get('track')).toBe('dsa');
      return response({
        items: [
          { id: 1, title: 'Alpha', track: 'dsa' },
          { id: 2, title: 'Beta', track: 'dsa' },
          { id: 3, title: 'Gamma', track: 'dsa' },
          { id: 4, title: 'Delta', track: 'dsa' },
          { id: 5, title: 'Premium title', track: 'beyond-leetcode' },
          { id: 9007199254740992, title: 'Unsafe ID', track: 'dsa' },
        ],
        total: 6,
        page: 1,
        limit: 20,
      });
    }
    if (url.pathname === '/api/v1/admin/contests') return post.promise;
    if (init?.method === 'PATCH') {
      expect(JSON.parse(String(init.body))).toEqual({
        title: 'Renamed round',
        expected_revision: '0',
      });
      return response({ ...draft, title: 'Renamed round', schedule_revision: '1' }, 200, 20001);
    }
    if (url.pathname.endsWith('/schedule')) {
      schedules++;
      expect(JSON.parse(String(init?.body))).toEqual({
        expected_revision: schedules < 3 ? '1' : '2',
      });
      if (schedules === 1) return response(null, 503);
      return response(
        {
          ...draft,
          title: 'Renamed round',
          schedule_revision: schedules === 2 ? '2' : '3',
          state: schedules === 2 ? 'scheduling' : 'upcoming',
        },
        200,
        20001,
      );
    }
    return response(draft);
  });
  view = await renderReact(createElement(NewContest));
  await fill('Title', 'Private round');
  await fill('Start time', '2026-12-12T09:00');
  await fill('Search problems', 'round');
  await click('Search DSA problems');
  expect(view.container.textContent).not.toContain('Premium title');
  expect(view.container.textContent).not.toContain('Unsafe ID');
  for (const title of ['Alpha', 'Beta', 'Gamma', 'Delta']) await click(`Select ${title}`);
  await fill('Problem 4 ID', '9223372036854775807');
  await click('Create draft');
  await click('Creating…');
  const creates = fetchMock.mock.calls.filter(
    ([target]) => path(target).pathname === '/api/v1/admin/contests',
  );
  expect(creates).toHaveLength(1);
  expect(JSON.parse(String(creates[0][1]?.body))).toMatchObject({
    contest_id: id,
    title: 'Private round',
    problem_ids: draft.problem_ids,
  });
  expect(creates[0][1]).toMatchObject({
    credentials: 'include',
    cache: 'no-store',
    method: 'POST',
  });
  await act(async () => post.resolve(response(draft, 201)));
  expect(navigation.push).toHaveBeenCalledExactlyOnceWith(`/admin/contests/${id}`);
  await view.rerender(createElement(Manage));
  expect(view.container.querySelector(`a[href="/contests/${id}"]`)).toBeNull();
  await fill('Title', 'Renamed round');
  await click('Save title');
  await click('Confirm schedule');
  expect(view.container.textContent).toContain('temporarily unavailable');
  expect(view.container.textContent).not.toContain('private backend diagnostic');
  expect(view.container.querySelector(`a[href="/contests/${id}"]`)).toBeNull();
  await click('Confirm schedule');
  expect(view.container.textContent).toContain('confirmation is still pending');
  expect(view.container.querySelector(`a[href="/contests/${id}"]`)).toBeNull();
  await click('Confirm schedule');
  expect(view.container.querySelector(`a[href="/contests/${id}"]`)?.textContent).toBe(
    'View public contest',
  );
  expect(view.container.textContent).toContain('Upcoming');
});

it('retries uncertain creation with one frozen UUID/payload and offers private recovery', async () => {
  let attempts = 0;
  fetchMock.mockImplementation(async () =>
    ++attempts === 1 ? response(null, 503) : response(draft, 201),
  );
  view = await renderReact(createElement(NewContest));
  await validForm();
  await click('Create draft');
  expect(view.container.textContent).toContain('Creation is not confirmed');
  expect(view.container.querySelector('fieldset')?.disabled).toBe(true);
  expect(view.container.querySelector(`a[href="/admin/contests/${id}"]`)).not.toBeNull();
  await click('Retry create draft');
  expect(crypto.randomUUID).toHaveBeenCalledOnce();
  expect(fetchMock.mock.calls).toHaveLength(2);
  expect(fetchMock.mock.calls[0][1]?.body).toBe(fetchMock.mock.calls[1][1]?.body);
  expect(navigation.push).toHaveBeenCalledExactlyOnceWith(`/admin/contests/${id}`);
});

it('recovers the same draft after a current-account refresh without applying the retired response', async () => {
  const first = deferred<Response>();
  fetchMock.mockReturnValueOnce(first.promise).mockResolvedValue(response(draft, 201));
  view = await renderReact(createElement(NewContest));
  await validForm();
  await click('Create draft');
  auth.user = { ...admin, full_name: 'Updated synthetic name' };
  await view.rerender(createElement(NewContest));
  expect(view.container.textContent).toContain('account state changed');
  await click('Retry create draft');
  await act(async () => first.resolve(response(draft, 201)));
  expect(fetchMock.mock.calls[0][1]?.body).toBe(fetchMock.mock.calls[1][1]?.body);
  expect(crypto.randomUUID).toHaveBeenCalledOnce();
  expect(navigation.push).toHaveBeenCalledOnce();
});

it('retires old private creation and problem-search results on account replacement', async () => {
  const post = deferred<Response>(),
    search = deferred<Response>();
  fetchMock.mockImplementation(async (target) =>
    path(target).pathname.includes('/problems') ? search.promise : post.promise,
  );
  view = await renderReact(createElement(NewContest));
  await validForm();
  await click('Search DSA problems');
  await click('Create draft');
  auth.user = secondAdmin;
  await view.rerender(createElement(NewContest));
  await act(async () => {
    search.resolve(response({ items: [{ id: 1, title: 'Private old search', track: 'dsa' }] }));
    post.resolve(response(draft, 201));
  });
  expect(input('Title').value).toBe('');
  expect(view.container.textContent).not.toContain('Private old search');
  expect(view.container.textContent).not.toContain('Open draft');
  expect(navigation.push).not.toHaveBeenCalled();
});

it('keeps stale revisions visible for recovery and suppresses old-route private replies', async () => {
  const old = deferred<Response>();
  fetchMock.mockImplementation(async (target, init) => {
    if (init?.method === 'PATCH') return response(null, 409);
    return path(target).pathname.endsWith(other)
      ? response({ ...draft, contest_id: other, title: 'Current private draft' })
      : old.promise;
  });
  view = await renderReact(createElement(Manage));
  navigation.id = other;
  await view.rerender(createElement(Manage));
  await act(async () => old.resolve(response(draft)));
  expect(view.container.textContent).toContain('Current private draft');
  expect(view.container.textContent).not.toContain('Private round');
  await fill('Title', 'Changed');
  await click('Save title');
  expect(view.container.textContent).toContain('The contest has changed');
  expect(view.container.textContent).not.toContain('private backend diagnostic');
  expect(view.container.querySelector(`a[href="/contests/${other}"]`)).toBeNull();
});

it('validates input before sending a creation request', async () => {
  view = await renderReact(createElement(NewContest));
  await click('Create draft');
  expect(view.container.querySelector('[role="alert"]')).not.toBeNull();
  expect(fetchMock).not.toHaveBeenCalled();
});
