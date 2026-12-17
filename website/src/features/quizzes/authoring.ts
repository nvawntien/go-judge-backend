import { apiRequest } from '@/lib/api';

type RequestScope = Pick<
  NonNullable<Parameters<typeof apiRequest>[1]>,
  'credentialScope' | 'credentialInvalidation'
>;

export function firstQuizDraft(input: {
  track?: 'dsa' | 'beyond-leetcode';
  question: string;
  options: string[];
  correct_option: number;
  explanation: string;
}) {
  if (input.track !== undefined && input.track !== 'dsa' && input.track !== 'beyond-leetcode') {
    throw new Error('Unsupported quiz track');
  }
  return {
    quizId: crypto.randomUUID(),
    body: {
      ...(input.track === 'beyond-leetcode' ? { track: input.track } : {}),
      content_id: crypto.randomUUID(),
      revision_id: crypto.randomUUID(),
      revision_number: '1',
      question: input.question.trim(),
      options: input.options.map((option) => option.trim()),
      correct_option: input.correct_option,
      explanation: input.explanation.trim(),
    },
  };
}

export function newQuizReview(revisionId: string) {
  return {
    command_id: crypto.randomUUID(),
    request_id: crypto.randomUUID(),
    admission_id: crypto.randomUUID(),
    review_id: crypto.randomUUID(),
    revision_id: revisionId,
    precheck_command_id: crypto.randomUUID(),
    precheck_id: crypto.randomUUID(),
    precheck_attempt_id: crypto.randomUUID(),
  };
}

export const quizAuthoringApi = {
  async save(draft: ReturnType<typeof firstQuizDraft>, scope: RequestScope) {
    const data = await apiRequest<{ quiz_id: string; revision_id: string }>(
      `/api/v1/quizzes/${draft.quizId}/draft`,
      { ...scope, method: 'PUT', body: draft.body, noRetry: true },
    );
    if (data?.quiz_id !== draft.quizId || data.revision_id !== draft.body.revision_id) {
      throw new Error('Draft outcome could not be verified');
    }
  },

  async submit(quizId: string, body: ReturnType<typeof newQuizReview>, scope: RequestScope) {
    const data = await apiRequest<{ review_id: string }>(`/api/v1/quizzes/${quizId}/reviews`, {
      ...scope,
      method: 'POST',
      body,
      noRetry: true,
    });
    if (data?.review_id !== body.review_id) throw new Error('Review outcome could not be verified');
    return data.review_id;
  },
};
