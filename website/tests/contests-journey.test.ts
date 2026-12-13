// @vitest-environment jsdom

import { act, createElement, type ReactNode } from 'react';
import { afterEach, beforeEach, expect, it, vi } from 'vitest';
import CatalogPage from '../src/app/contests/page';
import DetailPage from '../src/app/contests/[id]/page';
import StandingsPage from '../src/app/contests/[id]/standings/page';
import type { Me } from '../src/lib/types';
import { deferred, renderReact } from './helpers/react-dom';

const auth = vi.hoisted(() => ({ user: null as Me | null, loading: false }));
const navigation = vi.hoisted(() => ({ id: '11111111-1111-4111-8111-111111111111' }));
vi.mock('@/components/AuthProvider', () => ({ useAuth: () => auth }));
vi.mock('@/components/Header', () => ({ Header: () => null }));
// This suite owns the existing lifecycle/standings journey; ratings have integrated coverage separately.
vi.mock('@/features/contests/ratings/RatingViews', () => ({ ContestRatingResults: () => null }));
vi.mock('next/navigation', () => ({ useParams: () => navigation }));
vi.mock('next/link', () => ({
  default: ({ children, href, ...props }: { children: ReactNode; href: string }) =>
    createElement('a', { ...props, href }, children),
}));

const id = '11111111-1111-4111-8111-111111111111';
const second = '22222222-2222-4222-8222-222222222222';
const registrationId = '33333333-3333-4333-8333-333333333333';
const a = { id: '44444444-4444-4444-8444-444444444444', username: 'runner-a', role: 'user' } as Me;
const b = { ...a, id: '55555555-5555-4555-8555-555555555555', username: 'runner-b' };
const metadata = {
  contest_id: id,
  title: 'December round',
  starts_at: '2026-12-12T09:00:00Z',
  ends_at: '2026-12-12T10:30:00Z',
  schedule_revision: '9007199254740993',
  state: 'upcoming',
  problem_ids: [],
  capabilities: { registration: true, submission: false, reminders: false },
};
const registration = { registered: false, registration_id: null };
const result = {
  contest_id: id,
  schedule_revision: '9007199254740993',
  standings_revision: '0',
  finalized: false,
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
let view: Awaited<ReturnType<typeof renderReact>> | undefined;
let fetchMock: ReturnType<typeof vi.fn<typeof fetch>>;
function response(data: unknown, status = 200) {
  return new Response(
    JSON.stringify({
      status: status < 400 ? 'success' : 'error',
      code: status === 201 ? 20100 : status < 400 ? 20003 : status * 100,
      data,
      msg: status >= 400 ? 'private diagnostic must not display' : '',
    }),
    { status, headers: { 'Content-Type': 'application/json' } },
  );
}
function path(input: RequestInfo | URL) {
  return new URL(String(input), 'http://local.test');
}
function button(label: string) {
  return [...view!.container.querySelectorAll<HTMLButtonElement>('button')].find(
    (node) => node.textContent === label,
  )!;
}
async function click(label: string) {
  await act(async () => button(label).click());
}

beforeEach(() => {
  vi.stubGlobal('IS_REACT_ACT_ENVIRONMENT', true);
  auth.user = null;
  auth.loading = false;
  navigation.id = id;
  fetchMock = vi.fn<typeof fetch>(async (input) => {
    const url = path(input);
    if (url.pathname.endsWith('/registration')) return response(registration);
    if (url.pathname.endsWith('/standings')) return response(result);
    if (url.pathname === '/api/v1/contests')
      return response({ items: [metadata], total: 1, page: 1, page_size: 20 });
    return response(metadata);
  });
  vi.stubGlobal('fetch', fetchMock);
});
afterEach(async () => {
  await view?.unmount();
  view = undefined;
  vi.restoreAllMocks();
  vi.unstubAllGlobals();
});

it('browses a real-client catalog, returns from sign-in, registers once and opens refreshable standings', async () => {
  const post = deferred<Response>();
  let final = false;
  fetchMock.mockImplementation(async (input, init) => {
    const url = path(input);
    if (url.pathname === '/api/v1/contests')
      return response({ items: [metadata], total: 1, page: 1, page_size: 20 });
    if (url.pathname.endsWith('/registration')) return response(registration);
    if (url.pathname.endsWith('/registrations')) return post.promise;
    if (url.pathname.endsWith('/standings'))
      return response({
        ...result,
        finalized: final,
        standings_revision: final ? '9223372036854775807' : '0',
      });
    expect(init?.cache).toBe('no-store');
    return response(metadata);
  });
  view = await renderReact(createElement(CatalogPage));
  expect(view.container.textContent).toContain('December round');
  expect(view.container.querySelector(`a[href="/contests/${id}"]`)).not.toBeNull();
  expect(
    fetchMock.mock.calls.some(([input]) => path(input).pathname.endsWith('/registration')),
  ).toBe(false);
  await view.rerender(createElement(DetailPage));
  expect(
    view.container.querySelector(`a[href="/login?next=${encodeURIComponent(`/contests/${id}`)}"]`)
      ?.textContent,
  ).toBe('Sign in to register');
  auth.user = a;
  await view.rerender(createElement(DetailPage));
  await click('Register for contest');
  expect(button('Registering…').disabled).toBe(true);
  await click('Registering…');
  const posts = fetchMock.mock.calls.filter(([input]) =>
    path(input).pathname.endsWith('/registrations'),
  );
  expect(posts).toHaveLength(1);
  expect(posts[0][1]).toMatchObject({
    method: 'POST',
    body: '{}',
    credentials: 'include',
    cache: 'no-store',
  });
  expect(view.container.textContent).not.toContain('You are registered');
  await act(async () =>
    post.resolve(response({ registered: true, registration_id: registrationId }, 201)),
  );
  expect(view.container.textContent).toContain('You are registered for this contest.');
  expect(view.container.querySelector(`a[href="/contests/${id}/standings"]`)).not.toBeNull();
  await view.rerender(createElement(StandingsPage));
  expect(view.container.textContent).toContain('Results pending');
  expect(view.container.textContent).toContain('9223372036854775807');
  expect(view.container.textContent).toContain('9007199254740993');
  expect(view.container.querySelector('tbody')?.textContent).toContain('25');
  final = true;
  await click('Refresh standings');
  expect(view.container.textContent).toContain('Final results');
  expect(view.container.textContent).toContain('Standings revision 9223372036854775807');
  expect(
    fetchMock.mock.calls.some(([input]) => path(input).pathname.includes('/submissions')),
  ).toBe(false);
});

it('paginates with page_size and renders an honest empty catalog', async () => {
  fetchMock.mockImplementation(async (input) => {
    const url = path(input),
      page = Number(url.searchParams.get('page'));
    expect(url.searchParams.get('page_size')).toBe('20');
    return response({
      items: [
        {
          ...metadata,
          title: page === 1 ? 'First round' : 'Older round',
          contest_id: page === 1 ? id : second,
        },
      ],
      page,
      page_size: 20,
      total: 21,
    });
  });
  view = await renderReact(createElement(CatalogPage));
  expect(button('Previous').disabled).toBe(true);
  await click('Next');
  expect(view.container.textContent).toContain('Older round');
  expect(view.container.textContent).not.toContain('First round');
  expect(view.container.textContent).toContain('Page 2 of 2');
  expect(button('Next').disabled).toBe(true);
  await view.unmount();
  fetchMock.mockResolvedValue(response({ items: [], page: 1, page_size: 20, total: 0 }));
  view = await renderReact(createElement(CatalogPage));
  expect(view.container.textContent).toContain('No contests scheduled');
  fetchMock.mockResolvedValueOnce(
    response({ items: [metadata], page: 1, page_size: 20, total: 1 }),
  );
  await click('Refresh contests');
  expect(view.container.textContent).toContain('December round');
});

it('shows loading then safe gateway failure with a retry and no fabricated rows', async () => {
  const pending = deferred<Response>();
  fetchMock.mockReturnValueOnce(pending.promise);
  view = await renderReact(createElement(CatalogPage));
  expect(view.container.querySelector('[role="status"]')?.textContent).toContain('Loading');
  await act(async () => pending.resolve(response(null, 404)));
  expect(view.container.querySelector('[role="alert"]')?.textContent).toContain('not available');
  expect(view.container.textContent).not.toContain('private diagnostic');
  expect(view.container.textContent).not.toContain('December round');
  await click('Retry');
  expect(view.container.textContent).toContain('December round');
});

it('never reports a failed registration as success and can recheck its authoritative state', async () => {
  auth.user = a;
  fetchMock.mockImplementation(async (input) =>
    path(input).pathname.endsWith('/registrations')
      ? response(null, 409)
      : path(input).pathname.endsWith('/registration')
        ? response(registration)
        : response(metadata),
  );
  view = await renderReact(createElement(DetailPage));
  await click('Register for contest');
  expect(view.container.textContent).toContain('The contest has changed');
  expect(view.container.textContent).not.toContain('You are registered');
  expect(view.container.textContent).not.toContain('private diagnostic');
  await click('Check registration again');
  expect(button('Register for contest').disabled).toBe(false);
});

it('does not reuse a registration response or mutation from the previous account', async () => {
  auth.user = a;
  const oldRead = deferred<Response>(),
    oldWrite = deferred<Response>();
  let delayRead = true;
  fetchMock.mockImplementation(async (input) => {
    const url = path(input);
    if (url.pathname.endsWith('/registration'))
      return delayRead ? oldRead.promise : response(registration);
    if (url.pathname.endsWith('/registrations')) return oldWrite.promise;
    return response(metadata);
  });
  view = await renderReact(createElement(DetailPage));
  expect(view.container.textContent).toContain('Checking registration');
  delayRead = false;
  auth.user = b;
  await view.rerender(createElement(DetailPage));
  await act(async () =>
    oldRead.resolve(response({ registered: true, registration_id: registrationId })),
  );
  expect(view.container.textContent).not.toContain('You are registered');
  await click('Register for contest');
  auth.user = a;
  await view.rerender(createElement(DetailPage));
  await act(async () =>
    oldWrite.resolve(response({ registered: true, registration_id: registrationId }, 201)),
  );
  expect(view.container.textContent).not.toContain('You are registered');
  expect(button('Register for contest').disabled).toBe(false);
});

it('rejects late Contest details after route change and does not request invalid IDs', async () => {
  const old = deferred<Response>();
  fetchMock.mockImplementation(async (input) =>
    path(input).pathname.endsWith(id)
      ? old.promise
      : response({ ...metadata, contest_id: second, title: 'Current round' }),
  );
  view = await renderReact(createElement(DetailPage));
  navigation.id = second;
  await view.rerender(createElement(DetailPage));
  await act(async () => old.resolve(response(metadata)));
  expect(view.container.textContent).toContain('Current round');
  expect(view.container.textContent).not.toContain('December round');
  const calls = fetchMock.mock.calls.length;
  navigation.id = '../private';
  await view.rerender(createElement(DetailPage));
  expect(view.container.textContent).toContain('Invalid contest');
  expect(fetchMock).toHaveBeenCalledTimes(calls);
});

it('respects server registration capability and never offers a practice-submit fallback', async () => {
  auth.user = a;
  fetchMock.mockImplementation(async (input) =>
    path(input).pathname.endsWith('/registration')
      ? response({ registered: true, registration_id: registrationId })
      : response({
          ...metadata,
          state: 'running',
          problem_ids: ['1', '2', '3', '9223372036854775807'],
          capabilities: { registration: false, submission: false, reminders: false },
        }),
  );
  view = await renderReact(createElement(DetailPage));
  expect(view.container.textContent).toContain('Contest submissions are not available yet.');
  expect(view.container.textContent).toContain('#9223372036854775807');
  expect(view.container.querySelector('a[href^="/problems/"]')).toBeNull();
  expect(
    [...view.container.querySelectorAll('button')].some((node) =>
      /Register for|Submit/.test(node.textContent ?? ''),
    ),
  ).toBe(false);
});

it('handles empty and unavailable standings without inventing final results', async () => {
  fetchMock.mockResolvedValueOnce(response({ ...result, rows: [] }));
  view = await renderReact(createElement(StandingsPage));
  expect(view.container.textContent).toContain('No results yet');
  expect(view.container.textContent).not.toContain('Final results');
  fetchMock.mockResolvedValueOnce(response(null, 503));
  await click('Refresh standings');
  expect(view.container.querySelector('[role="alert"]')?.textContent).toContain(
    'Standings unavailable',
  );
});
