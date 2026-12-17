// @vitest-environment jsdom
import { act, createElement, type ReactNode } from 'react';
import { afterEach, beforeEach, expect, it, vi } from 'vitest';
import StandingsPage from '../src/app/contests/[id]/standings/page';
import { ContestRatingResults, ProfileRatings } from '../src/features/contests/ratings/RatingViews';
import { ratingApi, signedDelta } from '../src/features/contests/ratings/api';
import type { Me } from '../src/lib/types';
import { deferred, renderReact } from './helpers/react-dom';
const source = vi.hoisted(() => ({
  token: {} as object | null,
  listeners: new Set<() => void>(),
  capture: () => source.token,
  isCurrent: (t: object) => t === source.token,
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
const nav = vi.hoisted(() => ({ id: '11111111-1111-4111-8111-111111111111' }));
vi.mock('@/components/AuthProvider', () => ({ useAuth: () => auth }));
vi.mock('@/components/Header', () => ({ Header: () => null }));
vi.mock('next/navigation', () => ({ useParams: () => nav }));
vi.mock('next/link', () => ({
  default: ({ children, href, ...props }: { children: ReactNode; href: string }) =>
    createElement('a', { ...props, href }, children),
}));
const contest = '11111111-1111-4111-8111-111111111111',
  other = '22222222-2222-4222-8222-222222222222';
const a = '33333333-3333-4333-8333-333333333333',
  b = '44444444-4444-4444-8444-444444444444',
  c = '55555555-5555-4555-8555-555555555555';
const appliedAt = '2026-12-12T01:02:03.123456789Z';
const changes = [
  {
    user_id: a,
    eligible_rank: 2,
    old_rating: 1500,
    new_rating: 1510,
    delta: 10,
    rating_revision: '9007199254740993',
  },
  {
    user_id: b,
    eligible_rank: 3,
    old_rating: 1500,
    new_rating: 1490,
    delta: -10,
    rating_revision: '9007199254740994',
  },
  {
    user_id: c,
    eligible_rank: 1,
    old_rating: 1600,
    new_rating: 1600,
    delta: 0,
    rating_revision: '9223372036854775807',
  },
];
const app = {
  rating_application_id: other,
  rating_input_id: a,
  standings_revision: '9007199254740993',
  snapshot_id: b,
  algorithm: 'cf-classic-v1',
  applied_at: appliedAt,
  entries: changes,
};
const standings = {
  contest_id: contest,
  schedule_revision: '1',
  standings_revision: '9007199254740993',
  finalized: true,
  rows: [c, a, b].map((user_id, i) => ({
    user_id,
    rank: i + 1,
    solved: 1,
    penalty_minutes: 25,
    problems: [
      {
        problem_id: '9223372036854775807',
        solved: true,
        wrong_attempts: 0,
        pending: false,
        penalty_minutes: 25,
      },
    ],
  })),
};
const current = {
  user_id: a,
  rating: 1510,
  rating_revision: '9007199254740993',
  updated_at: appliedAt,
};
const historyItem = {
  contest_id: contest,
  rating_application_id: other,
  rating_input_id: a,
  standings_revision: '9007199254740993',
  algorithm: 'cf-classic-v1',
  applied_at: appliedAt,
  change: changes[0],
};
let view: Awaited<ReturnType<typeof renderReact>> | undefined;
let fetchMock: ReturnType<typeof vi.fn<typeof fetch>>;
function response(data: unknown, status = 200) {
  return new Response(
    JSON.stringify({
      status: status < 400 ? 'success' : 'error',
      code: status < 400 ? 20003 : status * 100,
      msg: status < 400 ? '' : 'private visibility diagnostics',
      data,
    }),
    { status, headers: { 'Content-Type': 'application/json' } },
  );
}
const url = (p: RequestInfo | URL) => new URL(String(p), 'http://local.test');
async function click(label: string) {
  await act(async () =>
    [...view!.container.querySelectorAll<HTMLButtonElement>('button')]
      .find((b) => b.textContent === label)!
      .click(),
  );
}
beforeEach(() => {
  vi.stubGlobal('IS_REACT_ACT_ENVIRONMENT', true);
  auth.user = null;
  auth.loading = false;
  source.token = {};
  nav.id = contest;
  localStorage.clear();
  localStorage.setItem(
    'astracode.auth.credential-epoch.v1',
    JSON.stringify({ nonce: '66666666-6666-4666-8666-666666666666', phase: 'settled' }),
  );
  Object.defineProperty(navigator, 'locks', {
    configurable: true,
    value: {
      request: vi.fn(async (_n: string, _o: unknown, run: () => Promise<unknown>) => run()),
    },
  });
  fetchMock = vi.fn<typeof fetch>(async (p) => {
    const u = url(p);
    if (u.pathname.endsWith('/ratings'))
      return response({ contest_id: contest, state: 'applied', application: app });
    if (u.pathname.endsWith('/standings')) return response(standings);
    if (u.pathname.endsWith('/history'))
      return response({
        items: [historyItem],
        total: 21,
        page: Number(u.searchParams.get('page')),
        page_size: 20,
      });
    return response(current);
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

it('shows finalized standings with independently pending rating through the actual route', async () => {
  const original = fetchMock.getMockImplementation()!;
  fetchMock.mockImplementation((p, o) =>
    url(p).pathname.endsWith('/ratings')
      ? Promise.resolve(response({ contest_id: contest, state: 'pending', application: null }))
      : original(p, o),
  );
  view = await renderReact(createElement(StandingsPage));
  expect(view.container.textContent).toContain('Final results');
  expect(view.container.textContent).toContain('Rating pending');
  expect(view.container.textContent).not.toContain('Rating applied');
});
it('accepts an applied empty pool without inventing pending/default ratings or requiring standings', async () => {
  fetchMock.mockResolvedValueOnce(
    response({ contest_id: contest, state: 'applied', application: { ...app, entries: [] } }),
  );
  view = await renderReact(createElement(ContestRatingResults, { id: contest }));
  expect(view.container.textContent).toContain('Applied with no rating entries');
  expect(view.container.textContent).not.toContain('Rating pending');
  expect(fetchMock).toHaveBeenCalledOnce();
});
it('joins canonical users in public standing order with positive negative and zero delta and exact revisions', async () => {
  view = await renderReact(createElement(ContestRatingResults, { id: contest }));
  const rows = [...view.container.querySelectorAll('tbody tr')];
  expect(rows.map((r) => r.querySelector('th')?.textContent)).toEqual([c, a, b]);
  expect(rows.map((r) => r.querySelectorAll('td')[2].textContent)).toEqual(['0', '+10', '-10']);
  expect(view.container.textContent).toContain('9007199254740993');
  expect(rows[0].textContent).toContain('1600');
  expect(rows[0].querySelector('a')?.getAttribute('href')).toBe(`/contest-ratings/users/${c}`);
  expect([signedDelta(1), signedDelta(-1), signedDelta(0)]).toEqual(['+1', '-1', '0']);
});
it('does not use eligible rating rank as public rank when a public participant has no rating entry', async () => {
  fetchMock.mockResolvedValueOnce(
    response({
      contest_id: contest,
      state: 'applied',
      application: {
        ...app,
        entries: changes
          .filter((e) => e.user_id !== c)
          .map((e, i) => ({ ...e, eligible_rank: i + 1 })),
      },
    }),
  );
  view = await renderReact(createElement(ContestRatingResults, { id: contest }));
  const rows = [...view.container.querySelectorAll('tbody tr')];
  expect(rows.map((r) => r.querySelectorAll('td')[2].textContent)).toEqual(['—', '+10', '-10']);
  expect(rows.map((r) => r.querySelector('th')?.textContent)).toEqual([c, a, b]);
});

it('rejects a mismatched frozen standings revision instead of joining unrelated results', async () => {
  const original = fetchMock.getMockImplementation()!;
  fetchMock.mockImplementation((p, o) =>
    url(p).pathname.endsWith('/standings')
      ? Promise.resolve(response({ ...standings, standings_revision: '9007199254740992' }))
      : original(p, o),
  );
  view = await renderReact(createElement(ContestRatingResults, { id: contest }));
  expect(view.container.textContent).toContain('Rating unavailable');
  expect(view.container.querySelector('tbody')).toBeNull();
});
it('renders authoritative current rating and paginates immutable history with exact revision strings', async () => {
  view = await renderReact(createElement(ProfileRatings, { userId: a }));
  expect(view.container.querySelector('[aria-label="Current rating"]')?.textContent).toBe('1510');
  expect(view.container.textContent).toContain('9007199254740993');
  await click('Next');
  expect(fetchMock.mock.calls.some(([p]) => url(p).searchParams.get('page') === '2')).toBe(true);
  expect(view.container.textContent).toContain('Page 2');
  await click('Previous');
  expect(view.container.textContent).toContain('Page 1');
  expect(view.container.querySelector(`a[href="/contests/${contest}/standings"]`)).not.toBeNull();
});
it('shows 1500 only when the owning API explicitly returns a visible unranked user', async () => {
  fetchMock.mockImplementation(async (p) =>
    url(p).pathname.endsWith('/history')
      ? response({ items: [], total: 0, page: 1, page_size: 20 })
      : response({ ...current, rating: 1500, rating_revision: '0', updated_at: null }),
  );
  view = await renderReact(createElement(ProfileRatings, { userId: a }));
  expect(view.container.textContent).toContain('No rating applications yet');
  expect(view.container.querySelector('[aria-label="Current rating"]')?.textContent).toBe('1500');
  expect(view.container.textContent).toContain('No rating history');
});
it.each([403, 404, 503])(
  'removes old profile data after %s without a synthetic baseline',
  async (status) => {
    view = await renderReact(createElement(ProfileRatings, { userId: a }));
    fetchMock.mockImplementation(async () => response(null, status));
    await click('Refresh history');
    expect(view.container.textContent).toContain('Rating unavailable');
    expect(view.container.querySelector('[aria-label="Current rating"]')).toBeNull();
    expect(view.container.textContent).not.toContain('1500');
    expect(view.container.textContent).not.toContain('private visibility');
  },
);
it('retires account and credential reads without leaking old profile responses', async () => {
  auth.user = { id: a, username: 'a', role: 'user' } as Me;
  const pending = deferred<Response>();
  const original = fetchMock.getMockImplementation()!;
  fetchMock.mockImplementation((p, o) =>
    url(p).pathname.endsWith('/history') ? original(p, o) : pending.promise,
  );
  view = await renderReact(createElement(ProfileRatings, { userId: a }));
  auth.user = { id: b, username: 'b', role: 'user' } as Me;
  source.token = {};
  fetchMock.mockImplementation(original);
  await view.rerender(createElement(ProfileRatings, { userId: a }));
  await act(async () => pending.resolve(response({ ...current, rating: 9999 })));
  expect(view.container.textContent).not.toContain('9999');
  await act(async () => {
    source.token = null;
    source.listeners.forEach((fn) => fn());
  });
  expect(view.container.querySelector('[aria-label="Current rating"]')).toBeNull();
  expect(view.container.textContent).toContain('Loading rating history');
});
it('rejects old contest replies after route replacement', async () => {
  const old = deferred<Response>();
  fetchMock.mockReturnValueOnce(old.promise);
  view = await renderReact(createElement(ContestRatingResults, { id: contest }));
  fetchMock.mockResolvedValueOnce(
    response({ contest_id: other, state: 'pending', application: null }),
  );
  await view.rerender(createElement(ContestRatingResults, { id: other }));
  await act(async () =>
    old.resolve(response({ contest_id: contest, state: 'applied', application: app })),
  );
  expect(view.container.textContent).toContain('Rating pending');
  expect(view.container.textContent).not.toContain('Rating applied');
});
it('rejects precision loss, wrong identities, malformed applications and duplicate user entries', async () => {
  fetchMock.mockResolvedValueOnce(
    response({
      contest_id: contest,
      state: 'applied',
      application: { ...app, standings_revision: 9007199254740992 },
    }),
  );
  await expect(ratingApi.contest(contest, {})).rejects.toThrow();
  fetchMock.mockResolvedValueOnce(response({ ...current, user_id: b }));
  await expect(ratingApi.current(a, {})).rejects.toThrow();
  fetchMock.mockResolvedValueOnce(
    response({
      contest_id: contest,
      state: 'applied',
      application: { ...app, entries: [changes[0], changes[0]] },
    }),
  );
  await expect(ratingApi.contest(contest, {})).rejects.toThrow();
  fetchMock.mockResolvedValueOnce(
    response({
      items: [{ ...historyItem, change: { ...changes[0], user_id: b } }],
      total: 1,
      page: 1,
      page_size: 20,
    }),
  );
  await expect(ratingApi.history(a, 1, {})).rejects.toThrow();
  fetchMock.mockResolvedValueOnce(
    response({ contest_id: contest, state: 'applied', application: app }),
  );
  const decoded = await ratingApi.contest(contest, {});
  expect(decoded.status === 'applied' && decoded.application.entries[2].rating_revision).toBe(
    '9223372036854775807',
  );
});
