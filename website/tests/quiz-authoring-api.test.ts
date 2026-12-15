import { beforeEach, describe, expect, it, vi } from 'vitest';
import { apiRequest } from '@/lib/api';
import { firstQuizDraft, newQuizReview, quizAuthoringApi } from '@/features/quizzes/authoring';

vi.mock('@/lib/api', () => ({ apiRequest: vi.fn() }));
const request = vi.mocked(apiRequest);
const scope = { credentialScope: () => true };
const initial = () =>
  firstQuizDraft({
    question: ' What is the complexity? ',
    options: [' A ', 'B', 'C', 'D'],
    correct_option: 2,
    explanation: ' Explain B. ',
  });

beforeEach(() => request.mockReset());

describe('Quiz authoring contract', () => {
  it('reuses the exact original draft on an explicit uncertain-outcome retry', async () => {
    const draft = initial();
    request.mockRejectedValueOnce(new Error('offline')).mockResolvedValueOnce({
      quiz_id: draft.quizId,
      revision_id: draft.body.revision_id,
    });
    await expect(quizAuthoringApi.save(draft, scope)).rejects.toThrow('offline');
    await quizAuthoringApi.save(draft, scope);
    expect(request.mock.calls[0]).toEqual(request.mock.calls[1]);
    expect(request).toHaveBeenCalledWith(`/api/v1/quizzes/${draft.quizId}/draft`, {
      ...scope,
      method: 'PUT',
      noRetry: true,
      body: {
        content_id: draft.body.content_id,
        revision_id: draft.body.revision_id,
        revision_number: '1',
        question: 'What is the complexity?',
        options: ['A', 'B', 'C', 'D'],
        correct_option: 2,
        explanation: 'Explain B.',
      },
    });
  });

  it('sends distinct bound review identifiers and rejects an unmatched receipt', async () => {
    const draft = initial();
    const review = newQuizReview(draft.body.revision_id);
    expect(new Set(Object.values(review)).size).toBe(8);
    request
      .mockResolvedValueOnce({ review_id: crypto.randomUUID() })
      .mockResolvedValueOnce({ review_id: review.review_id });
    await expect(quizAuthoringApi.submit(draft.quizId, review, scope)).rejects.toThrow('outcome');
    await expect(quizAuthoringApi.submit(draft.quizId, review, scope)).resolves.toBe(
      review.review_id,
    );
    expect(request.mock.calls[0]).toEqual(request.mock.calls[1]);
    expect(request).toHaveBeenCalledWith(`/api/v1/quizzes/${draft.quizId}/reviews`, {
      ...scope,
      method: 'POST',
      noRetry: true,
      body: review,
    });
  });
});

it('binds the selected Premium track to the immutable draft only', () => {
  const draft = firstQuizDraft({ ...initial().body, track: 'beyond-leetcode' });
  expect(draft.body.track).toBe('beyond-leetcode');
  expect(newQuizReview(draft.body.revision_id)).not.toHaveProperty('track');
});

it('never downgrades an invalid explicit classification to DSA', () => {
  for (const track of [null, '', 'premium', 'DSA']) {
    // @ts-expect-error Exercise invalid input at the JavaScript boundary.
    expect(() => firstQuizDraft({ ...initial().body, track })).toThrow('Unsupported quiz track');
  }
});
