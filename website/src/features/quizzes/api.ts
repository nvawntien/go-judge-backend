import { ApiError, apiRequest } from '@/lib/api';

export type QuizDetail = {
  quiz_id: string;
  revision_id: string;
  track: 'dsa' | 'beyond-leetcode';
  question: string;
  options: [string, string, string, string];
};

export type QuizAnswer = {
  quiz_attempt_id: string;
  revision_id: string;
  selected_option: number;
};

export type QuizResult = QuizAnswer & {
  quiz_id: string;
  correct: boolean;
  correct_option: number;
  explanation: string;
};

const uuid = /^[0-9a-f]{8}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{12}$/;
const validID = (value: unknown): value is string =>
  typeof value === 'string' && uuid.test(value) && value !== '00000000-0000-0000-0000-000000000000';
const record = (value: unknown): Record<string, unknown> =>
  typeof value === 'object' && value !== null && !Array.isArray(value)
    ? (value as Record<string, unknown>)
    : {};
const option = (value: unknown): value is number =>
  typeof value === 'number' && Number.isInteger(value) && value >= 1 && value <= 4;
const unavailable = () => new ApiError('Quiz is temporarily unavailable.', 503, 50300);

export const quizApi = {
  async read(quizID: string, signal?: AbortSignal, personal = false): Promise<QuizDetail> {
    if (!validID(quizID)) throw new ApiError('Invalid quiz.', 400, 40001);
    const prefix = personal ? '/api/v1/me' : '/api/v1';
    const data = record(await apiRequest<unknown>(`${prefix}/quizzes/${quizID}`, { signal }));
    if (
      data.quiz_id !== quizID ||
      !validID(data.revision_id) ||
      (data.track !== 'dsa' && (!personal || data.track !== 'beyond-leetcode')) ||
      typeof data.question !== 'string' ||
      !data.question.trim() ||
      !Array.isArray(data.options) ||
      data.options.length !== 4 ||
      !data.options.every((value) => typeof value === 'string' && value.trim())
    ) {
      throw unavailable();
    }
    // Explicit projection prevents an accidental server answer key/explanation
    // from entering the pre-answer client model.
    return {
      quiz_id: quizID,
      revision_id: data.revision_id,
      track: data.track,
      question: data.question,
      options: [...data.options] as QuizDetail['options'],
    };
  },

  async answer(quizID: string, answer: QuizAnswer, signal?: AbortSignal): Promise<QuizResult> {
    if (
      !validID(quizID) ||
      !validID(answer.quiz_attempt_id) ||
      !validID(answer.revision_id) ||
      !option(answer.selected_option)
    ) {
      throw new ApiError('Invalid quiz answer.', 400, 40001);
    }
    const data = record(
      await apiRequest<unknown>(`/api/v1/quizzes/${quizID}/answers`, {
        method: 'POST',
        body: {
          quiz_attempt_id: answer.quiz_attempt_id,
          revision_id: answer.revision_id,
          selected_option: answer.selected_option,
        },
        signal,
      }),
    );
    if (
      data.quiz_id !== quizID ||
      data.quiz_attempt_id !== answer.quiz_attempt_id ||
      data.revision_id !== answer.revision_id ||
      data.selected_option !== answer.selected_option ||
      !option(data.correct_option) ||
      typeof data.correct !== 'boolean' ||
      data.correct !== (answer.selected_option === data.correct_option) ||
      typeof data.explanation !== 'string' ||
      !data.explanation.trim()
    ) {
      throw unavailable();
    }
    return {
      quiz_attempt_id: answer.quiz_attempt_id,
      revision_id: answer.revision_id,
      selected_option: answer.selected_option,
      quiz_id: quizID,
      correct: data.correct,
      correct_option: data.correct_option,
      explanation: data.explanation,
    };
  },
};

export type QuizClient = typeof quizApi;
