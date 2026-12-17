// @vitest-environment jsdom

import { act, createElement, type ReactNode } from 'react';
import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest';
import { ApiError, apiRequest } from '@/lib/api';
import { ContestCatalog } from '../src/features/contests/ContestCatalog';
import QuizReviewQueuePage from '../src/app/admin/quiz-reviews/page';
import type { Me } from '../src/lib/types';
import { deferred, renderReact } from './helpers/react-dom';

const auth = vi.hoisted(() => ({
  user: null as Me | null,
  loading: false,
  token: null as object | null,
  listeners: new Set<() => void>(),
}));

vi.mock('@/components/AuthProvider', () => ({
  useAuth: () => ({
    user: auth.user,
    loading: auth.loading,
    notificationCredentials: {
      capture: () => auth.token,
      isCurrent: (token: object) => auth.token !== null && token === auth.token,
      subscribe: (listener: () => void) => {
        auth.listeners.add(listener);
        return () => auth.listeners.delete(listener);
      },
    },
  }),
}));

vi.mock('@/components/admin/AdminNavigation', () => ({
  AdminShell: ({ children }: { children: ReactNode }) => createElement('div', null, children),
}));

vi.mock('next/link', () => ({
  default: ({ children, href, ...props }: { children: ReactNode; href: string }) =>
    createElement('a', { ...props, href }, children),
}));

vi.mock('@/lib/api', async (load) => ({
  ...(await load<typeof import('@/lib/api')>()),
  apiRequest: vi.fn(),
}));

const mockedApiRequest = vi.mocked(apiRequest);

let view: Awaited<ReturnType<typeof renderReact>> | undefined;

function setSession(user: Me | null, token: object | null) {
  auth.user = user;
  auth.token = token;
  for (const listener of auth.listeners) listener();
}

beforeEach(() => {
  vi.stubGlobal('IS_REACT_ACT_ENVIRONMENT', true);
  mockedApiRequest.mockReset();
  auth.user = null;
  auth.loading = false;
  auth.token = null;
  auth.listeners = new Set();
});

afterEach(async () => {
  await view?.unmount();
  view = undefined;
  vi.restoreAllMocks();
  vi.unstubAllGlobals();
});

describe('Final polish regressions (B3, B5, B7)', () => {
  it('B3 & B5: suppresses stale account mine standing on credential switch and renders reconciling contests with accurate counts', async () => {
    const tokenA = { name: 'token-a' };
    const tokenB = { name: 'token-b' };
    const userA = {
      id: '44444444-4444-4444-8444-444444444444',
      username: 'runner-a',
      role: 'user',
    } as Me;
    const userB = {
      id: '55555555-5555-4555-8555-555555555555',
      username: 'runner-b',
      role: 'user',
    } as Me;

    const delayedUserBElo = deferred<{
      items: { rank: number; username: string; score: number }[];
      mine?: { rank: number; username: string; score: number };
      total: number;
      page: number;
    }>();

    let eloCallCount = 0;
    mockedApiRequest.mockImplementation(async (path: string) => {
      const parsed = new URL(path, 'http://local.test');
      if (parsed.pathname === '/api/v1/contests') {
        return {
          items: [
            {
              contest_id: '11111111-1111-4111-8111-111111111111',
              title: 'Astra Weekly Reconciling Round',
              starts_at: '2026-12-16T08:00:00Z',
              ends_at: '2026-12-16T09:30:00Z',
              schedule_revision: '1',
              state: 'reconciling',
              problem_ids: ['101', '102', '103', '104'],
              capabilities: { registration: false, submission: false, reminders: false },
            },
            {
              contest_id: '22222222-2222-4222-8222-222222222222',
              title: 'Astra Finished Archive Round',
              starts_at: '2026-12-09T08:00:00Z',
              ends_at: '2026-12-09T09:30:00Z',
              schedule_revision: '1',
              state: 'finished',
              problem_ids: ['105', '106', '107', '108'],
              capabilities: { registration: false, submission: false, reminders: false },
            },
          ],
          total: 42,
          page: 1,
          page_size: 20,
        } as never;
      }
      if (parsed.pathname === '/api/v1/me/leaderboards/elo') {
        eloCallCount += 1;
        if (eloCallCount === 1) {
          return {
            items: [{ rank: 1, username: 'runner-a', score: 1920 }],
            mine: { rank: 1, username: 'runner-a', score: 1920 },
            total: 1,
            page: 1,
          } as never;
        }
        return delayedUserBElo.promise as never;
      }
      throw new Error(`Unexpected apiRequest: ${path}`);
    });

    setSession(userA, tokenA);
    view = await renderReact(createElement(ContestCatalog));
    await act(async () => {
      await new Promise((resolve) => setTimeout(resolve, 20));
    });

    // B5: Reconciling contest is explicitly displayed and 42 total is labeled as confirmed rounds, NOT completed rounds
    expect(view.container.textContent).toContain('Astra Weekly Reconciling Round');
    expect(view.container.textContent).toContain('Finalizing official standings');
    expect(view.container.textContent).toContain('42 confirmed rounds');
    expect(view.container.textContent).not.toContain('42 completed rounds');

    // User A's personalized standing is visible
    expect(view.container.textContent).toContain('Your global standing: #1 · 1920 ELO');

    // B3: Switch to User B while User B's leaderboard response is still pending
    await act(async () => {
      setSession(userB, tokenB);
    });
    await view.rerender(createElement(ContestCatalog));
    expect(view.container.textContent).not.toContain('Your global standing: #1 · 1920 ELO');

    // Resolve User B's leaderboard response
    await act(async () => {
      delayedUserBElo.resolve({
        items: [{ rank: 1, username: 'runner-a', score: 1920 }],
        mine: { rank: 8, username: 'runner-b', score: 1540 },
        total: 8,
        page: 1,
      });
      await Promise.resolve();
    });
    expect(view.container.textContent).toContain('Your global standing: #8 · 1540 ELO');
  });

  it('B7: clears pending state on decided quiz previews, evicts cache across cursor pages, and denies on 403 prefetch', async () => {
    const staffToken = { staff: true };
    const moderator = {
      id: '99999999-9999-4999-8999-999999999999',
      username: 'mod-staff',
      role: 'moderator',
    } as Me;

    const r1 = {
      review_id: '11111111-1111-4111-8111-111111111111',
      revision_id: 'aaaaaaaa-1111-4111-8111-111111111111',
      content_id: 'cccccccc-1111-4111-8111-111111111111',
      quiz_id: 'dddddddd-1111-4111-8111-111111111111',
      kind: 'quiz',
      state: 'pending',
      claim_status: 'unclaimed',
      pending_at: '2026-12-16T10:00:00Z',
      can_claim: true,
      can_decide: false,
    };
    const r2Decided = {
      review_id: '22222222-2222-4222-8222-222222222222',
      revision_id: 'bbbbbbbb-2222-4222-8222-222222222222',
      content_id: 'cccccccc-2222-4222-8222-222222222222',
      quiz_id: 'dddddddd-2222-4222-8222-222222222222',
      kind: 'quiz',
      state: 'pending',
      claim_status: 'unclaimed',
      pending_at: '2026-12-16T09:59:00Z',
      can_claim: true,
      can_decide: false,
    };
    const r3Page2 = {
      review_id: '33333333-3333-4333-8333-333333333333',
      revision_id: 'eeeeeeee-3333-4333-8333-333333333333',
      content_id: 'cccccccc-3333-4333-8333-333333333333',
      quiz_id: 'dddddddd-3333-4333-8333-333333333333',
      kind: 'quiz',
      state: 'pending',
      claim_status: 'unclaimed',
      pending_at: '2026-12-16T09:58:00Z',
      can_claim: true,
      can_decide: false,
    };

    let throw403OnPage2 = false;
    mockedApiRequest.mockImplementation(async (path: string) => {
      const parsed = new URL(path, 'http://local.test');
      if (parsed.pathname === '/api/v1/content-reviews') {
        const cursor = parsed.searchParams.get('cursor');
        if (!cursor) {
          return { items: [r1, r2Decided], next_cursor: 'cursor-page-2' } as never;
        }
        return { items: [r3Page2], next_cursor: null } as never;
      }
      if (parsed.pathname === `/api/v1/content-reviews/${r1.review_id}`) {
        return {
          review: r1,
          quiz: {
            question: 'What is amortized complexity of dynamic array push?',
            options: ['O(1)', 'O(log n)', 'O(n)', 'O(n log n)'],
            correct_option: 1,
            explanation: 'Doubling capacity bounds total copies linearly.',
          },
          decision_id: null,
        } as never;
      }
      if (parsed.pathname === `/api/v1/content-reviews/${r2Decided.review_id}`) {
        // Terminal decided reconciliation response (no quiz payload)
        return {
          review: { ...r2Decided, state: 'decided', can_claim: false, can_decide: false },
          quiz: null,
          decision_id: 'ffffffff-2222-4222-8222-222222222222',
        } as never;
      }
      if (parsed.pathname === `/api/v1/content-reviews/${r3Page2.review_id}`) {
        if (throw403OnPage2) {
          throw new ApiError('Forbidden', 403, 40300);
        }
        return {
          review: r3Page2,
          quiz: {
            question: 'Page 2 prefetched quiz question?',
            options: ['A', 'B', 'C', 'D'],
            correct_option: 2,
            explanation: 'Explanation.',
          },
          decision_id: null,
        } as never;
      }
      throw new Error(`Unexpected path: ${path}`);
    });

    setSession(moderator, staffToken);
    view = await renderReact(createElement(QuizReviewQueuePage));
    await act(async () => {
      await Promise.resolve();
      await Promise.resolve();
      await Promise.resolve();
    });

    // r1 preview loaded, and r2Decided cleared its "Loading question preview…" pending state!
    expect(view.container.textContent).toContain(
      'What is amortized complexity of dynamic array push?',
    );
    expect(view.container.textContent).not.toContain('Loading question preview…');

    // Navigate to Next page with 403 during prefetch -> transitions cleanly to denied state
    throw403OnPage2 = true;
    const nextBtn = [...view.container.querySelectorAll('button')].find(
      (b) => b.textContent?.trim() === 'Next page',
    )!;
    await act(async () => {
      nextBtn.click();
    });
    await act(async () => {
      await Promise.resolve();
      await Promise.resolve();
      await Promise.resolve();
    });

    expect(view.container.textContent).toContain('403 Forbidden');
    expect(view.container.textContent).not.toContain(
      'What is amortized complexity of dynamic array push?',
    );
  });
});
