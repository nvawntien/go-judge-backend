// @vitest-environment jsdom
import { act, createElement, type ReactNode } from 'react';
import { beforeEach, afterEach, expect, it, vi } from 'vitest';
import PublicProfilePage from '../src/app/u/[username]/page';
import { userApi, submissionApi, CredentialScopeInvalidation } from '../src/lib/api';
import type { Me } from '../src/lib/types';
import { deferred, renderReact } from './helpers/react-dom';
const source = vi.hoisted(() => ({
  token: {} as object | null,
  listeners: new Set<() => void>(),
  capture: () => source.token,
  isCurrent: (t: object) => source.token === t,
  subscribe: (fn: () => void) => {
    source.listeners.add(fn);
    return () => {
      source.listeners.delete(fn);
    };
  },
}));
const auth = vi.hoisted(() => ({
  user: null as Me | null,
  loading: false,
  notificationCredentials: source,
}));
const nav = vi.hoisted(() => ({ username: 'public-learner' }));
vi.mock('@/components/AuthProvider', () => ({ useAuth: () => auth }));
vi.mock('@/components/Header', () => ({ Header: () => null }));
vi.mock('@/components/ToastProvider', () => ({ useToast: () => ({ showToast: vi.fn() }) }));
vi.mock('next/navigation', () => ({ useParams: () => nav }));
vi.mock('next/link', () => ({
  default: ({ children, href, ...props }: { children: ReactNode; href: string }) =>
    createElement('a', { ...props, href }, children),
}));
const a = '11111111-1111-4111-8111-111111111111',
  b = '22222222-2222-4222-8222-222222222222',
  actor = '33333333-3333-4333-8333-333333333333';
const profile = (id: unknown = a, username = nav.username) => ({
  id,
  username,
  full_name: 'Public learner',
  rating: 9999,
  created_at: '2026-01-01T00:00:00Z',
});
const stats = {
  total_submissions: 0,
  attempted_problems: 0,
  accepted_submissions: 0,
  solved_problems: 0,
  acceptance_rate: 0,
  verdict_distribution: [],
  language_distribution: [],
  activity: [],
};
const response = (data: unknown, status = 200) =>
  new Response(JSON.stringify({ code: status * 100, msg: '', data }), { status });
const path = (p: RequestInfo | URL) => new URL(String(p), 'http://test.local').pathname;
let fetchMock: ReturnType<typeof vi.fn<typeof fetch>>,
  view: Awaited<ReturnType<typeof renderReact>> | undefined;
const text = () => view!.container.textContent!;
const ratingCalls = () =>
  fetchMock.mock.calls.filter(([p]) => path(p).includes('/contest-ratings/'));
async function mount() {
  view = await renderReact(createElement(PublicProfilePage));
}
async function lease(token: object | null) {
  await act(async () => {
    source.token = token;
    source.listeners.forEach((fn) => fn());
  });
}
async function click(label: string) {
  await act(async () => {
    [...view!.container.querySelectorAll<HTMLButtonElement>('button')]
      .find((n) => n.textContent === label)!
      .click();
  });
}
beforeEach(() => {
  vi.stubGlobal('IS_REACT_ACT_ENVIRONMENT', true);
  auth.user = null;
  auth.loading = false;
  source.token = {};
  nav.username = 'public-learner';
  localStorage.clear();
  localStorage.setItem(
    'astracode.auth.credential-epoch.v1',
    JSON.stringify({ nonce: actor, phase: 'settled' }),
  );
  Object.defineProperty(navigator, 'locks', {
    configurable: true,
    value: {
      request: vi.fn(async (_n: string, _o: unknown, run: () => Promise<unknown>) => run()),
    },
  });
  fetchMock = vi.fn<typeof fetch>(async (p) => {
    const url = path(p),
      user = url.includes(`/users/${b}`) ? b : a;
    if (url.endsWith('/profile-stats')) return response(stats);
    if (url.endsWith('/profile')) return response(profile());
    if (url.endsWith('/history')) return response({ items: [], total: 0, page: 1, page_size: 20 });
    if (url.includes('/contest-ratings/users/'))
      return response({
        user_id: user,
        rating: user === a ? 1525 : 2075,
        rating_revision: '9223372036854775807',
        updated_at: '2026-12-12T01:00:00.123456789Z',
      });
    throw Error('Unexpected request');
  });
  vi.stubGlobal('fetch', fetchMock);
});
afterEach(async () => {
  await view?.unmount();
  view = undefined;
  vi.restoreAllMocks();
  vi.unstubAllGlobals();
  delete (navigator as unknown as { locks?: unknown }).locks;
  localStorage.clear();
});
it('uses only successful profile.id for existing authoritative rating/history with exact revisions', async () => {
  await mount();
  expect(view!.container.querySelector('[aria-label="Current rating"]')?.textContent).toBe('1525');
  expect(text()).toContain('9223372036854775807');
  expect(text()).not.toContain('9999');
  expect(ratingCalls().map(([p]) => path(p))).toEqual([
    `/api/v1/contest-ratings/users/${a}`,
    `/api/v1/contest-ratings/users/${a}/history`,
  ]);
  expect(fetchMock.mock.calls.some(([p]) => path(p).includes('/users/search'))).toBe(false);
});
it.each([
  undefined,
  'not-a-uuid',
  '00000000-0000-0000-0000-000000000000',
  '11111111-1111-4111-8111-11111111111A',
])(
  'shows missing/invalid identity %s as unavailable without guessing or legacy fallback',
  async (id) => {
    const original = fetchMock.getMockImplementation()!;
    fetchMock.mockImplementation((p, o) =>
      path(p).endsWith('/profile')
        ? Promise.resolve(response({ ...profile(), id }))
        : original(p, o),
    );
    await mount();
    expect(text()).toContain('Rating unavailable');
    expect(ratingCalls()).toHaveLength(0);
    expect(text()).not.toContain('9999');
    expect(view!.container.querySelector('[aria-label="Current rating"]')).toBeNull();
  },
);
it('keeps rating unavailable when the service fails instead of using legacy rating or1500', async () => {
  const original = fetchMock.getMockImplementation()!;
  fetchMock.mockImplementation((p, o) =>
    path(p).includes('/contest-ratings/') ? Promise.resolve(response(null, 503)) : original(p, o),
  );
  await mount();
  expect(text()).toContain('Public learner');
  expect(text()).toContain('Rating unavailable');
  expect(text()).not.toContain('9999');
  expect(text()).not.toContain('1500');
});
it('shows1500 only when the owning visible unrated response explicitly supplies it', async () => {
  const original = fetchMock.getMockImplementation()!;
  fetchMock.mockImplementation((p, o) =>
    path(p) === `/api/v1/contest-ratings/users/${a}`
      ? Promise.resolve(
          response({ user_id: a, rating: 1500, rating_revision: '0', updated_at: null }),
        )
      : original(p, o),
  );
  await mount();
  expect(view!.container.querySelector('[aria-label="Current rating"]')?.textContent).toBe('1500');
  expect(text()).toContain('No rating applications yet');
  expect(text()).not.toContain('9999');
});
it('does not fetch rating for an unavailable or hidden profile', async () => {
  const original = fetchMock.getMockImplementation()!;
  fetchMock.mockImplementation((p, o) =>
    path(p).endsWith('/profile') ? Promise.resolve(response(null, 404)) : original(p, o),
  );
  await mount();
  expect(text()).toContain('User not found');
  expect(ratingCalls()).toHaveLength(0);
});
it('hides previous profile/rating immediately and rejects old route reads', async () => {
  const original = fetchMock.getMockImplementation()!,
    old = deferred<Response>(),
    next = deferred<Response>();
  fetchMock.mockImplementation((p, o) =>
    path(p).endsWith('/profile')
      ? path(p).includes('/first/')
        ? old.promise
        : next.promise
      : original(p, o),
  );
  nav.username = 'first';
  await mount();
  nav.username = 'second';
  await view!.rerender(createElement(PublicProfilePage));
  await act(async () => old.resolve(response(profile(a, 'first'))));
  expect(text()).not.toContain('Public learner');
  expect(ratingCalls()).toHaveLength(0);
  await act(async () => next.resolve(response(profile(b, 'second'))));
  expect(view!.container.querySelector('[aria-label="Current rating"]')?.textContent).toBe('2075');
  expect(ratingCalls().every(([p]) => path(p).includes(b))).toBe(true);
});
it('hides old rating during credential retirement and requires a new eligible profile before rating reads', async () => {
  auth.user = { id: actor, username: 'viewer', role: 'user' } as Me;
  await mount();
  expect(text()).toContain('1525');
  await lease(null);
  expect(view!.container.querySelector('[aria-label="Current rating"]')).toBeNull();
  const original = fetchMock.getMockImplementation()!,
    pending = deferred<Response>();
  fetchMock.mockImplementation((p, o) =>
    path(p).endsWith('/profile') ? pending.promise : original(p, o),
  );
  const count = ratingCalls().length;
  await lease({});
  expect(text()).not.toContain('1525');
  expect(ratingCalls()).toHaveLength(count);
  await act(async () => pending.resolve(response(null, 404)));
  expect(text()).toContain('User not found');
  expect(ratingCalls()).toHaveLength(count);
});
it('retires account-bound profile and pending rating responses instead of showing them to another viewer', async () => {
  auth.user = { id: actor, username: 'viewer', role: 'user' } as Me;
  await mount();
  expect(text()).toContain('1525');
  const original = fetchMock.getMockImplementation()!,
    pending = deferred<Response>();
  fetchMock.mockImplementation((p, o) =>
    path(p).endsWith('/profile') ? pending.promise : original(p, o),
  );
  auth.user = { ...auth.user, id: '44444444-4444-4444-8444-444444444444' };
  source.token = {};
  await view!.rerender(createElement(PublicProfilePage));
  expect(text()).not.toContain('1525');
  await act(async () => pending.resolve(response(null, 404)));
  expect(text()).toContain('User not found');
  expect(text()).not.toContain('1525');
});
it('preserves independent current rating visibility even after successful profile lookup', async () => {
  const original = fetchMock.getMockImplementation()!;
  fetchMock.mockImplementation((p, o) =>
    path(p).includes('/contest-ratings/') ? Promise.resolve(response(null, 404)) : original(p, o),
  );
  await mount();
  expect(text()).toContain('Public learner');
  expect(text()).toContain('Rating unavailable');
  expect(view!.container.querySelector('[aria-label="Current rating"]')).toBeNull();
});
it('fences both existing readonly clients before dispatch when the supplied authority is retired', async () => {
  const options = {
    credentialScope: () => false,
    credentialInvalidation: new CredentialScopeInvalidation(),
  };
  await expect(userApi.profile('public-learner', undefined, options)).rejects.toThrow();
  await expect(
    submissionApi.getPublicProfileStats('public-learner', undefined, options),
  ).rejects.toThrow();
  expect(fetchMock).not.toHaveBeenCalled();
});
it('paginates the existing history view using the exact profile UUID', async () => {
  const original = fetchMock.getMockImplementation()!;
  const uid = (n: number) => `55555555-5555-4555-8555-${String(n).padStart(12, '0')}`;
  const items = Array.from({ length: 21 }, (_, offset) => {
    const i = 20 - offset;
    return {
      contest_id: uid(i + 1),
      rating_application_id: uid(i + 101),
      rating_input_id: uid(i + 201),
      standings_revision: String(i + 1),
      algorithm: 'cf-classic-v1',
      applied_at: '2026-12-12T01:00:00Z',
      change: {
        user_id: a,
        eligible_rank: 1,
        old_rating: 1500 + i * 25,
        new_rating: 1525 + i * 25,
        delta: 25,
        rating_revision: String(9007199254740993n + BigInt(i)),
      },
    };
  });
  fetchMock.mockImplementation((p, o) => {
    const url = new URL(String(p), 'http://test.local');
    if (url.pathname.endsWith('/history')) {
      const page = Number(url.searchParams.get('page'));
      return Promise.resolve(
        response({
          items: items.slice((page - 1) * 20, page * 20),
          total: 21,
          page,
          page_size: 20,
        }),
      );
    }
    if (url.pathname === `/api/v1/contest-ratings/users/${a}`)
      return Promise.resolve(
        response({
          user_id: a,
          rating: 2025,
          rating_revision: '9007199254741013',
          updated_at: '2026-12-12T01:00:00Z',
        }),
      );
    return original(p, o);
  });
  await mount();
  expect(
    view!.container.querySelectorAll('[aria-label="Rating history table"] tbody tr'),
  ).toHaveLength(20);
  await click('Next');
  expect(text()).toContain('Page 2');
  expect(
    view!.container.querySelectorAll('[aria-label="Rating history table"] tbody tr'),
  ).toHaveLength(1);
  expect(
    ratingCalls().some(([p]) => String(p).includes(`/users/${a}/history?page=2&page_size=20`)),
  ).toBe(true);
  await click('Previous');
  expect(text()).toContain('Page 1');
  expect(
    view!.container.querySelectorAll('[aria-label="Rating history table"] tbody tr'),
  ).toHaveLength(20);
});
it('rejects an old pending rating response after a different account obtains profile denial', async () => {
  auth.user = { id: actor, username: 'viewer', role: 'user' } as Me;
  await mount();
  const original = fetchMock.getMockImplementation()!,
    pending = deferred<Response>();
  fetchMock.mockImplementation((p, o) =>
    path(p) === `/api/v1/contest-ratings/users/${a}` ? pending.promise : original(p, o),
  );
  await click('Refresh history');
  expect(view!.container.querySelector('[aria-label="Current rating"]')).toBeNull();
  fetchMock.mockImplementation((p, o) =>
    path(p).endsWith('/profile') ? Promise.resolve(response(null, 404)) : original(p, o),
  );
  auth.user = { ...auth.user, id: '44444444-4444-4444-8444-444444444444' };
  source.token = {};
  await view!.rerender(createElement(PublicProfilePage));
  await act(async () =>
    pending.resolve(
      response({
        user_id: a,
        rating: 8888,
        rating_revision: '9223372036854775807',
        updated_at: '2026-12-12T01:00:00Z',
      }),
    ),
  );
  expect(text()).toContain('User not found');
  expect(text()).not.toContain('8888');
  expect(view!.container.querySelector('[aria-label="Current rating"]')).toBeNull();
});
it('recovers a profile service outage through explicit retry before requesting rating', async () => {
  const original = fetchMock.getMockImplementation()!;
  fetchMock.mockImplementation((p, o) =>
    path(p).endsWith('/profile') ? Promise.resolve(response(null, 503)) : original(p, o),
  );
  await mount();
  expect(text()).toContain("Couldn't load this profile");
  expect(ratingCalls()).toHaveLength(0);
  fetchMock.mockImplementation(original);
  await click('Retry');
  expect(view!.container.querySelector('[aria-label="Current rating"]')?.textContent).toBe('1525');
});
