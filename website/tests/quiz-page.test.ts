// @vitest-environment jsdom

import { act, createElement } from 'react';
import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest';
import QuizPage from '../src/app/quizzes/[id]/page';
import { renderReact } from './helpers/react-dom';

const state = vi.hoisted(() => ({
  id: '11111111-1111-4111-8111-111111111111',
  user: { id: 'account-a' } as { id: string } | null,
}));
vi.mock('next/navigation', () => ({ useParams: () => ({ id: state.id }) }));
vi.mock('@/components/AuthProvider', () => ({
  useAuth: () => ({ user: state.user, loading: false }),
}));
vi.mock('@/components/Header', () => ({ Header: () => null }));

const revisionID = '22222222-2222-4222-8222-222222222222';
const detail = {
  quiz_id: state.id,
  revision_id: revisionID,
  track: 'dsa',
  question: 'Which traversal uses a queue?',
  options: ['Breadth first search', 'Depth first search', 'Quicksort', 'Binary search'],
};
const envelope = (data: unknown, status = 200) =>
  new Response(
    JSON.stringify({
      code: status === 200 ? 20000 : 50300,
      status: status === 200 ? 'success' : 'error',
      data,
      message: status === 200 ? 'Success' : 'quiz unavailable',
    }),
    { status, headers: { 'Content-Type': 'application/json' } },
  );
let view: Awaited<ReturnType<typeof renderReact>> | undefined;

beforeEach(() => {
  state.user = { id: 'account-a' };
});
afterEach(async () => {
  await view?.unmount();
  view = undefined;
  vi.restoreAllMocks();
  vi.unstubAllGlobals();
});

describe('Quiz page through the shared API client', () => {
  it('reads safe detail and submits revision-bound answers before showing committed feedback', async () => {
    const fetcher = vi.fn();
    fetcher.mockImplementation(async (url: string, init: RequestInit) => {
      expect(url).toBe(
        init.method === 'POST'
          ? `/api/v1/quizzes/${state.id}/answers`
          : `/api/v1/me/quizzes/${state.id}`,
      );
      expect(init.credentials).toBe('include');
      if (init.method !== 'POST') return envelope(detail);
      const answer = JSON.parse(init.body as string);
      expect(answer).toEqual({
        quiz_attempt_id: expect.any(String),
        revision_id: revisionID,
        selected_option: 1,
      });
      expect(answer.quiz_attempt_id).toMatch(/^[0-9a-f-]{36}$/);
      return envelope({
        ...answer,
        quiz_id: state.id,
        correct: true,
        correct_option: 1,
        explanation: 'A queue visits nodes in breadth first order.',
      });
    });
    vi.stubGlobal('fetch', fetcher);
    view = await renderReact(createElement(QuizPage));
    expect(document.querySelector('main h1')?.textContent).toBe('Quiz');
    expect(document.body.textContent).toContain(detail.question);
    expect(document.querySelectorAll('input[type="radio"]')).toHaveLength(4);
    expect(document.body.textContent).not.toContain('A queue visits');
    await act(async () => document.querySelector<HTMLInputElement>('input[type="radio"]')!.click());
    await act(async () => document.querySelector<HTMLButtonElement>('button')!.click());
    expect(fetcher).toHaveBeenCalledTimes(2);
    expect(document.body.textContent).toContain('Correct answer: Breadth first search');
    expect(document.body.textContent).toContain('A queue visits nodes in breadth first order.');
  });

  it('lets guests read and sign in with a return link without answering', async () => {
    state.user = null;
    const fetcher = vi.fn().mockResolvedValue(envelope(detail));
    vi.stubGlobal('fetch', fetcher);
    view = await renderReact(createElement(QuizPage));
    expect(document.querySelector('fieldset')?.disabled).toBe(true);
    expect(document.querySelector('a')?.getAttribute('href')).toBe(
      `/login?next=${encodeURIComponent(`/quizzes/${state.id}`)}`,
    );
    await act(async () => document.querySelector<HTMLButtonElement>('button')!.click());
    expect(fetcher).toHaveBeenCalledTimes(1);
    expect(document.body.textContent).not.toContain('Correct answer:');
  });

  it('shows unavailable API honestly without questions, options or feedback', async () => {
    vi.stubGlobal('fetch', vi.fn().mockResolvedValue(envelope(null, 503)));
    view = await renderReact(createElement(QuizPage));
    expect(document.querySelector('[role="alert"]')?.textContent).toContain('could not be loaded');
    expect(document.querySelector('fieldset')).toBeNull();
    expect(document.querySelector('[aria-label="Answer result"]')).toBeNull();
  });
});
