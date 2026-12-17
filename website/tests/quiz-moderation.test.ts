// @vitest-environment jsdom

import { act, createElement } from 'react';
import { beforeEach, expect, it, vi } from 'vitest';
import { ApiError, apiRequest } from '@/lib/api';
import { QuizReviewPanel, type InspectedQuiz } from '@/features/quizzes/moderation/QuizReviewPanel';
import {
  decideQuizReview,
  sendQuizModerationCommand,
} from '@/features/quizzes/moderation/commands';
import { decodeInterviewPage } from '@/features/quizzes/moderation/reads';
import { deferred, renderReact } from './helpers/react-dom';

const auth = vi.hoisted(() => ({
  user: { id: 'moderator-a', role: 'moderator' },
  token: {} as object | null,
  listeners: new Set<() => void>(),
}));
vi.mock('@/components/AuthProvider', () => ({
  useAuth: () => ({
    user: auth.user,
    notificationCredentials: {
      capture: () => auth.token,
      isCurrent: (token: object) => token === auth.token,
      subscribe: (listener: () => void) => {
        auth.listeners.add(listener);
        return () => auth.listeners.delete(listener);
      },
    },
  }),
}));
vi.mock('@/lib/api', async (load) => ({
  ...(await load<typeof import('@/lib/api')>()),
  apiRequest: vi.fn(),
}));

const request = vi.mocked(apiRequest);
const reviewId = '11111111-1111-4111-8111-111111111111';
const revisionId = '22222222-2222-4222-8222-222222222222';
const inspected = (): InspectedQuiz => ({
  reviewId,
  revisionId,
  credential: auth.token!,
  reviewState: 'Pending',
  claimState: 'Unclaimed',
  canClaim: true,
  canDecide: false,
  question: 'Private question',
  options: ['A', 'B', 'C', 'D'],
  correctOption: 2,
  explanation: 'Private explanation',
});
const tree = (review: InspectedQuiz, onCommitted = vi.fn(), onDenied = vi.fn()) =>
  createElement(QuizReviewPanel, { review, onCommitted, onDenied });
const button = (container: HTMLElement, name: string) =>
  [...container.querySelectorAll('button')].find((b) => b.textContent?.trim() === name);

beforeEach(() => {
  request.mockReset();
  auth.token = {};
  auth.user = { id: 'moderator-a', role: 'moderator' };
});

it('shows the exact inspected revision, retries the same claim and waits for authoritative claim state', async () => {
  const review = inspected();
  const committed = vi.fn();
  request
    .mockRejectedValueOnce(new ApiError('Unavailable', 503, 50300))
    .mockResolvedValueOnce({ review_id: reviewId });
  const view = await renderReact(tree(review, committed));
  try {
    expect(view.container.textContent).toContain(revisionId);
    expect(view.container.textContent).toContain('B — Correct answer');
    expect(view.container.querySelector('form')).toBeNull();
    await act(async () => button(view.container, 'Claim review')!.click());
    await act(async () => button(view.container, 'Retry same command')!.click());
    expect(request.mock.calls[0]?.[0]).toBe(`/api/v1/content-reviews/${reviewId}/claim`);
    expect(request.mock.calls[0]?.[1]?.body).toEqual(request.mock.calls[1]?.[1]?.body);
    expect(request.mock.calls[1]?.[1]?.noRetry).toBe(true);
    expect(committed).toHaveBeenCalledExactlyOnceWith('claim');
    expect(view.container.querySelector('form')).toBeNull();
    await view.rerender(
      tree(
        { ...review, claimState: 'Claimed by you', canClaim: false, canDecide: true },
        committed,
      ),
    );
    expect(view.container.querySelector('form')).not.toBeNull();
  } finally {
    await view.unmount();
  }
});

it('hides private answers and rejects a late claim receipt when the account changes', async () => {
  const review = inspected();
  const committed = vi.fn();
  const wait = deferred<unknown>();
  request.mockReturnValueOnce(wait.promise);
  const view = await renderReact(tree(review, committed));
  try {
    await act(async () => button(view.container, 'Claim review')!.click());
    auth.user = { id: 'moderator-b', role: 'moderator' };
    auth.token = {};
    await view.rerender(tree(review, committed));
    expect(view.container.textContent).not.toContain('Private');
    await act(async () => wait.resolve({ review_id: reviewId }));
    expect(committed).not.toHaveBeenCalled();
    auth.user = { id: 'learner', role: 'user' };
    await view.rerender(tree({ ...review, credential: auth.token! }, committed));
    expect(view.container.textContent).not.toContain('Private');
  } finally {
    await view.unmount();
  }
});

it('keeps rejection reason and feedback with the original decision identity on an explicit retry', async () => {
  const command = decideQuizReview(reviewId, {
    decision: 'rejected',
    reason_category: 'quality',
    reason: ' Clarify the options. ',
  });
  const scope = { credentialScope: () => true };
  request
    .mockResolvedValueOnce({ review_id: reviewId, decision_id: 'mismatched' })
    .mockResolvedValueOnce({ review_id: reviewId, decision_id: command.body.decision_id });
  await expect(sendQuizModerationCommand(command, scope)).rejects.toThrow('receipt');
  await sendQuizModerationCommand(command, scope);
  expect(request.mock.calls[0]).toEqual(request.mock.calls[1]);
  expect(command.body).toMatchObject({
    decision: 'rejected',
    reason_category: 'quality',
    reason: 'Clarify the options.',
  });
  expect(decideQuizReview(reviewId, { decision: 'approved' }).body).not.toHaveProperty('reason');
  expect(
    decideQuizReview(reviewId, { decision: 'changes_requested', comment: ' Add a case. ' }).body,
  ).toMatchObject({ comment: 'Add a case.' });
  expect(() =>
    decideQuizReview(reviewId, { decision: 'changes_requested', comment: ' ' }),
  ).toThrow();
});

it('rejects a mismatched submitted revision and private content in terminal receipts', async () => {
  const { decodeReviewDetail, decodeReviewPage } =
    await import('@/features/quizzes/moderation/reads');
  const row = {
    review_id: reviewId,
    revision_id: revisionId,
    content_id: '33333333-3333-4333-8333-333333333333',
    quiz_id: '44444444-4444-4444-8444-444444444444',
    kind: 'quiz',
    state: 'claimed',
    claim_status: 'mine',
    pending_at: '2026-12-12T15:00:00.123456789Z',
    can_claim: false,
    can_decide: true,
  };
  const { items } = decodeReviewPage({ items: [row], next_cursor: null });
  const quiz = {
    question: 'Private?',
    options: ['A', 'B', 'C', 'D'],
    correct_option: 2,
    explanation: 'Private.',
  };
  const credential = {};
  expect(
    decodeReviewDetail({ review: row, quiz, decision_id: null }, items[0], credential),
  ).toMatchObject({
    state: 'review',
    inspected: { revisionId, correctOption: 2, credential, canDecide: true },
  });
  expect(() =>
    decodeReviewDetail(
      { review: { ...row, revision_id: row.content_id }, quiz, decision_id: null },
      items[0],
      credential,
    ),
  ).toThrow('revision changed');
  const decided = { ...row, state: 'decided', can_decide: false };
  expect(() =>
    decodeReviewDetail({ review: decided, quiz, decision_id: row.quiz_id }, items[0], credential),
  ).toThrow('private content');
  expect(
    decodeReviewDetail(
      { review: decided, quiz: null, decision_id: row.quiz_id },
      items[0],
      credential,
    ),
  ).toEqual({
    state: 'decided',
    decisionId: row.quiz_id,
  });
});

it('binds a verified interview revision to a staff credential and its exact retry', async () => {
  const row = {
    review_id: reviewId,
    revision_id: revisionId,
    title: 'Interview task',
    statement: 'Private <img src=x>',
    input_format: 'n',
    output_format: 'n + 1',
    track: 'dsa',
    difficulty: 'easy',
    companies: ['Example'],
    time_limit: 1,
    memory_limit: 128,
    can_claim: true,
    can_decide: false,
    source: 'secret reference',
  };
  const decode = (items: unknown[], next = '') => decodeInterviewPage({ items, next }, auth.token!);
  expect(() => decode([row, row])).toThrow();
  expect(() => decode([{ ...row, can_decide: true }])).toThrow();
  expect(() => decode([row], revisionId)).toThrow();
  const review = decode([row]).items[0]!;
  expect(review).not.toHaveProperty('source');
  const onCommitted = vi.fn();
  const element = () => createElement(QuizReviewPanel, { review, onCommitted, onDenied: vi.fn() });
  request
    .mockRejectedValueOnce(new ApiError('Unknown', 503, 50300))
    .mockResolvedValueOnce({ review_id: reviewId });
  const view = await renderReact(element());
  try {
    expect(view.container.textContent).toContain('Private <img src=x>');
    expect(view.container.querySelector('img')).toBeNull();
    expect(view.container.textContent).not.toContain('secret reference');
    await act(async () => button(view.container, 'Claim review')!.click());
    await act(async () => button(view.container, 'Retry same command')!.click());
    expect(request.mock.calls[0]?.[1]?.body).toEqual(request.mock.calls[1]?.[1]?.body);
    expect(onCommitted).toHaveBeenCalledExactlyOnceWith('claim');
    auth.token = {};
    await view.rerender(element());
    expect(view.container.textContent).not.toContain('Private');
  } finally {
    await view.unmount();
  }
});
