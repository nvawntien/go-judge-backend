// @vitest-environment jsdom

import { act, createElement, type ReactNode } from 'react';
import { afterEach, beforeEach, expect, it, vi } from 'vitest';
import StandingsPage from '../src/app/contests/[id]/standings/page';
import type { Me } from '../src/lib/types';
import type { ContestStandings } from '../src/features/contests/types';
import { deferred, renderReact } from './helpers/react-dom';

const auth = vi.hoisted(() => ({ user: null as Me | null, loading: false }));
const navigation = vi.hoisted(() => ({ id: '11111111-1111-4111-8111-111111111111' }));
vi.mock('@/components/AuthProvider', () => ({ useAuth: () => auth }));
// Polling lifecycle coverage owns the standings controller. The real combined
// route/rating integration remains covered in contest-ratings.test.ts.
vi.mock('@/features/contests/ratings/RatingViews', () => ({ ContestRatingResults: () => null }));
vi.mock('@/components/Header', () => ({ Header: () => null }));
vi.mock('next/navigation', () => ({ useParams: () => navigation }));
vi.mock('next/link', () => ({
  default: ({ children, href, ...props }: { children: ReactNode; href: string }) =>
    createElement('a', { ...props, href }, children),
}));

const id = '11111111-1111-4111-8111-111111111111',
  other = '22222222-2222-4222-8222-222222222222';
const a = { id: '33333333-3333-4333-8333-333333333333', username: 'runner-a', role: 'user' } as Me;
const b = { ...a, id: '44444444-4444-4444-8444-444444444444', username: 'runner-b' };
let view: Awaited<ReturnType<typeof renderReact>> | undefined;
let fetchMock: ReturnType<typeof vi.fn<typeof fetch>>;
let visibility: DocumentVisibilityState;

function standings(
  revision = '9007199254740993',
  finalized = false,
  contestId = id,
): ContestStandings {
  return {
    contest_id: contestId,
    schedule_revision: '9007199254740993',
    standings_revision: revision,
    finalized,
    rows: [
      {
        rank: 1,
        user_id: a.id,
        solved: 1,
        penalty_minutes: 25,
        problems: [
          {
            problem_id: '9223372036854775807',
            solved: true,
            wrong_attempts: 1,
            pending: false,
            penalty_minutes: 25,
          },
        ],
      },
    ],
  };
}
function response(data: unknown, status = 200) {
  return new Response(
    JSON.stringify({
      status: status < 400 ? 'success' : 'error',
      code: status < 400 ? 20003 : status * 100,
      data,
      msg: status >= 400 ? 'private diagnostic' : '',
    }),
    { status, headers: { 'Content-Type': 'application/json' } },
  );
}
async function advance(ms: number) {
  await act(async () => vi.advanceTimersByTimeAsync(ms));
}
async function refresh() {
  await act(async () =>
    [...view!.container.querySelectorAll<HTMLButtonElement>('button')]
      .find((node) => node.textContent === 'Refresh standings')!
      .click(),
  );
}
async function show(next: DocumentVisibilityState) {
  await act(async () => {
    visibility = next;
    document.dispatchEvent(new Event('visibilitychange'));
  });
}

beforeEach(() => {
  vi.useFakeTimers();
  vi.stubGlobal('IS_REACT_ACT_ENVIRONMENT', true);
  visibility = 'visible';
  vi.spyOn(document, 'visibilityState', 'get').mockImplementation(() => visibility);
  auth.user = null;
  auth.loading = false;
  navigation.id = id;
  fetchMock = vi.fn<typeof fetch>(async () => response(standings()));
  vi.stubGlobal('fetch', fetchMock);
});
afterEach(async () => {
  await view?.unmount();
  view = undefined;
  vi.useRealTimers();
  vi.restoreAllMocks();
  vi.unstubAllGlobals();
});

it('shows an authoritative empty final without promising future results or polling', async () => {
  fetchMock.mockResolvedValueOnce(response({ ...standings('9007199254740994', true), rows: [] }));
  view = await renderReact(createElement(StandingsPage));
  expect(view.container.textContent).toContain('Final results');
  expect(view.container.textContent).toContain('No ranked participants');
  expect(view.container.textContent).not.toContain('will appear');
  await advance(20000);
  expect(fetchMock).toHaveBeenCalledOnce();
});

it('updates visible standings through the existing GET with exact revisions and authoritative ranks', async () => {
  fetchMock.mockResolvedValueOnce(response(standings())).mockResolvedValueOnce(
    response({
      ...standings('9007199254740994'),
      rows: [{ ...standings().rows[0], rank: 2, solved: 2, penalty_minutes: 41 }],
    }),
  );
  view = await renderReact(createElement(StandingsPage));
  expect(fetchMock).toHaveBeenCalledOnce();
  await advance(3999);
  expect(fetchMock).toHaveBeenCalledOnce();
  await advance(1);
  expect(fetchMock).toHaveBeenCalledTimes(2);
  expect(view.container.textContent).toContain('Standings revision 9007199254740994');
  expect(view.container.querySelector('tbody')?.textContent).toContain('41');
  expect(view.container.textContent).toContain('refresh automatically');
  expect(fetchMock.mock.calls[0][1]).toMatchObject({
    method: 'GET',
    credentials: 'include',
    cache: 'no-store',
  });
  expect(String(fetchMock.mock.calls[0][0])).toContain(`/api/v1/contests/${id}/standings`);
});

it('never overlaps automatic requests and rejects an aborted reply after manual refresh', async () => {
  const first = deferred<Response>(),
    second = deferred<Response>();
  fetchMock
    .mockReturnValueOnce(first.promise)
    .mockReturnValueOnce(second.promise)
    .mockResolvedValue(response(standings('9007199254740995')));
  view = await renderReact(createElement(StandingsPage));
  await advance(20000);
  expect(fetchMock).toHaveBeenCalledOnce();
  await act(async () => first.resolve(response(standings())));
  await advance(4000);
  expect(fetchMock).toHaveBeenCalledTimes(2);
  await advance(20000);
  expect(fetchMock).toHaveBeenCalledTimes(2);
  await refresh();
  expect(fetchMock.mock.calls[1][1]?.signal?.aborted).toBe(true);
  await act(async () => second.resolve(response(standings('9007199254740994'))));
  expect(view.container.textContent).toContain('Standings revision 9007199254740995');
  expect(view.container.textContent).not.toContain('Standings revision 9007199254740994');
});

it('pauses hidden tabs, fetches current state on return and cancels pending hidden work', async () => {
  visibility = 'hidden';
  const old = deferred<Response>();
  fetchMock
    .mockReturnValueOnce(old.promise)
    .mockResolvedValue(response(standings('9007199254740994')));
  view = await renderReact(createElement(StandingsPage));
  await advance(20000);
  expect(fetchMock).not.toHaveBeenCalled();
  await show('visible');
  expect(fetchMock).toHaveBeenCalledOnce();
  await show('hidden');
  expect(fetchMock.mock.calls[0][1]?.signal?.aborted).toBe(true);
  await advance(20000);
  expect(fetchMock).toHaveBeenCalledOnce();
  await show('visible');
  expect(fetchMock).toHaveBeenCalledTimes(2);
  await act(async () => old.resolve(response(standings())));
  expect(view.container.textContent).toContain('Standings revision 9007199254740994');
  await show('hidden');
  await advance(20000);
  expect(fetchMock).toHaveBeenCalledTimes(2);
});

it('retains known rows on an outage, stops the loop and resumes after explicit recovery until final', async () => {
  fetchMock
    .mockResolvedValueOnce(response(standings()))
    .mockResolvedValueOnce(response(null, 503))
    .mockResolvedValueOnce(response(standings('9007199254740994')))
    .mockResolvedValue(response(standings('9007199254740995', true)));
  view = await renderReact(createElement(StandingsPage));
  await advance(4000);
  expect(view.container.querySelector('[role="alert"]')?.textContent).toContain(
    'Standings unavailable',
  );
  expect(view.container.querySelector('tbody')).not.toBeNull();
  expect(view.container.textContent).toContain('Showing the last available standings');
  expect(view.container.textContent).not.toContain('private diagnostic');
  await advance(20000);
  expect(fetchMock).toHaveBeenCalledTimes(2);
  await refresh();
  expect(fetchMock).toHaveBeenCalledTimes(3);
  expect(view.container.querySelector('[role="alert"]')).toBeNull();
  await advance(4000);
  expect(view.container.textContent).toContain('Final results');
  await advance(20000);
  expect(fetchMock).toHaveBeenCalledTimes(4);
  await show('hidden');
  await show('visible');
  expect(fetchMock).toHaveBeenCalledTimes(4);
});

it('does not loop an initially unavailable service or fabricate a result', async () => {
  fetchMock.mockResolvedValue(response(null, 404));
  view = await renderReact(createElement(StandingsPage));
  expect(view.container.querySelector('tbody')).toBeNull();
  expect(view.container.querySelector('[role="alert"]')?.textContent).toContain('not available');
  await advance(60000);
  expect(fetchMock).toHaveBeenCalledOnce();
  expect(view.container.textContent).not.toContain('Final results');
});

it('keeps an immutable known final snapshot through failed or contradictory manual refreshes', async () => {
  fetchMock
    .mockResolvedValueOnce(response(standings('9007199254740995', true)))
    .mockResolvedValueOnce(response(null, 503))
    .mockResolvedValueOnce(response({ ...standings('9007199254740996'), rows: [] }));
  view = await renderReact(createElement(StandingsPage));
  await advance(20000);
  expect(fetchMock).toHaveBeenCalledOnce();
  await refresh();
  expect(view.container.textContent).toContain('Final results');
  expect(view.container.textContent).toContain('Showing the last confirmed final results');
  await refresh();
  expect(view.container.textContent).toContain('Final results could not be verified');
  expect(view.container.textContent).toContain('Standings revision 9007199254740995');
  expect(view.container.querySelector('tbody')).not.toBeNull();
  await advance(20000);
  expect(fetchMock).toHaveBeenCalledTimes(3);
});

it('cancels old-route replies and all timers/listeners on unmount', async () => {
  const old = deferred<Response>();
  fetchMock
    .mockReturnValueOnce(old.promise)
    .mockResolvedValue(response(standings('9007199254740994', false, other)));
  view = await renderReact(createElement(StandingsPage));
  navigation.id = other;
  await view.rerender(createElement(StandingsPage));
  expect(fetchMock.mock.calls[0][1]?.signal?.aborted).toBe(true);
  await act(async () => old.resolve(response(standings())));
  expect(view.container.textContent).toContain('Standings revision 9007199254740994');
  expect(view.container.textContent).not.toContain('Standings revision 9007199254740993');
  await view.unmount();
  const calls = fetchMock.mock.calls.length;
  await advance(20000);
  await show('hidden');
  await show('visible');
  expect(fetchMock).toHaveBeenCalledTimes(calls);
});

it('highlights only the current Auth identity without fetching or fabricating other names', async () => {
  auth.user = a;
  fetchMock.mockImplementation(async () =>
    response({
      ...standings(),
      rows: [standings().rows[0], { ...standings().rows[0], rank: 2, user_id: b.id }],
    }),
  );
  view = await renderReact(createElement(StandingsPage));
  expect(view.container.querySelector('[aria-label="Your standing"]')?.textContent).toContain(
    'runner-a (you)',
  );
  expect(view.container.textContent).not.toContain('runner-b');
  auth.user = b;
  await view.rerender(createElement(StandingsPage));
  expect(view.container.querySelector('[aria-label="Your standing"]')?.textContent).toContain(
    'runner-b (you)',
  );
  expect(view.container.textContent).not.toContain('runner-a');
  expect(fetchMock).toHaveBeenCalledTimes(2);
  auth.user = null;
  await view.rerender(createElement(StandingsPage));
  expect(view.container.querySelector('[aria-label="Your standing"]')).toBeNull();
  expect(view.container.textContent).not.toContain('(you)');
});

it('rejects older schedule/counter replies but accepts current-epoch equal-counter roster changes', async () => {
  const initial = standings('9007199254740995');
  fetchMock
    .mockResolvedValueOnce(response(initial))
    .mockResolvedValueOnce(
      response({ ...standings('9007199254740994'), schedule_revision: '9007199254740994' }),
    )
    .mockResolvedValueOnce(
      response({ ...standings('9223372036854775807'), schedule_revision: '9007199254740992' }),
    )
    .mockResolvedValueOnce(
      response({
        ...initial,
        rows: [...initial.rows, { ...initial.rows[0], rank: 2, user_id: b.id }],
      }),
    )
    .mockResolvedValueOnce(
      response({ ...standings('9007199254740996'), schedule_revision: '9007199254740994' }),
    );
  view = await renderReact(createElement(StandingsPage));
  await advance(4000);
  expect(view.container.textContent).toContain('Schedule revision 9007199254740993');
  expect(view.container.textContent).toContain('Standings revision 9007199254740995');
  await advance(4000);
  expect(view.container.textContent).not.toContain('Standings revision 9223372036854775807');
  await advance(4000);
  expect(view.container.querySelectorAll('tbody tr')).toHaveLength(2);
  expect(view.container.querySelector('[role="alert"]')).toBeNull();
  await advance(4000);
  expect(view.container.textContent).toContain('Schedule revision 9007199254740994');
  expect(view.container.textContent).toContain('Standings revision 9007199254740996');
});

it('requires a strictly newer final watermark even when final rows are unchanged', async () => {
  fetchMock
    .mockResolvedValueOnce(response(standings('9007199254740995')))
    .mockResolvedValueOnce(response(standings('9007199254740995', true)))
    .mockResolvedValueOnce(response(standings('9007199254740996', true)));
  view = await renderReact(createElement(StandingsPage));
  await advance(4000);
  expect(view.container.querySelector('[role="alert"]')?.textContent).toContain(
    'could not be verified',
  );
  expect(view.container.querySelector('[role="status"]')?.textContent).toContain('Results pending');
  await refresh();
  expect(view.container.querySelector('[role="status"]')?.textContent).toBe('Final results');
  expect(view.container.textContent).toContain('Standings revision 9007199254740996');
  await advance(20000);
  expect(fetchMock).toHaveBeenCalledTimes(3);
});

it('rejects a retired account reply even when its counter matches the replacement roster', async () => {
  auth.user = a;
  const old = deferred<Response>();
  fetchMock
    .mockReturnValueOnce(old.promise)
    .mockResolvedValueOnce(
      response({ ...standings(), rows: [{ ...standings().rows[0], user_id: b.id }] }),
    );
  view = await renderReact(createElement(StandingsPage));
  auth.user = b;
  await view.rerender(createElement(StandingsPage));
  await act(async () => old.resolve(response(standings())));
  expect(fetchMock.mock.calls[0][1]?.signal?.aborted).toBe(true);
  expect(view.container.querySelector('[aria-label="Your standing"]')?.textContent).toContain(
    'runner-b (you)',
  );
  expect(view.container.textContent).not.toContain(a.id);
  expect(view.container.textContent).not.toContain('runner-a');
});
