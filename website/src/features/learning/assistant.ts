import { apiRequest, ApiError } from '@/lib/api';
import { array, isLearningId, object, string, type LearningRequest } from './api';

export const ASSISTANT_QUESTION_MIN = 3;
export const ASSISTANT_QUESTION_MAX = 500;

export const normalizeQuestion = (raw: string) => raw.replace(/[\s\u0085]+/g, ' ').trim();
export const questionValid = (question: string) => {
  const length = [...question].length;
  return length >= ASSISTANT_QUESTION_MIN && length <= ASSISTANT_QUESTION_MAX;
};

export type AssistantStatus = 'answered' | 'no_match' | 'refused' | 'fallback';
export interface AssistantLink {
  title: string;
  url: string;
}
export interface AssistantAnswer {
  status: AssistantStatus;
  answer: string;
  lessons: AssistantLink[];
  problems: AssistantLink[];
}

const STATUSES: readonly string[] = ['answered', 'no_match', 'refused', 'fallback'];
const LESSON_URL = /^\/library\/([^/]+)\/nodes\/([^/]+)$/;
const PROBLEM_URL = /^\/problems\/[a-z0-9]+(?:-[a-z0-9]+)*$/;

function invalid(): never {
  throw new Error('Invalid assistant response');
}
function link(raw: unknown, allowed: (url: string) => boolean): AssistantLink {
  const v = object(raw);
  const result = { title: string(v.title), url: string(v.url) };
  return result.title.trim() && allowed(result.url) ? result : invalid();
}
const lessonUrl = (url: string) => {
  const match = LESSON_URL.exec(url);
  return !!match && isLearningId(match[1]) && isLearningId(match[2]);
};
const problemUrl = (url: string) => PROBLEM_URL.test(url);

export const assistantApi = {
  async ask(question: string, options: LearningRequest): Promise<AssistantAnswer> {
    const v = object(
      await apiRequest<unknown>('/api/v1/assistant/ask', {
        ...options,
        method: 'POST',
        body: { question },
      }),
    );
    const status = string(v.status);
    if (!STATUSES.includes(status)) return invalid();
    return {
      status: status as AssistantStatus,
      answer: string(v.answer),
      lessons: array(v.lessons, (raw) => link(raw, lessonUrl)),
      problems: array(v.problems, (raw) => link(raw, problemUrl)),
    };
  },
};

export function assistantError(error: unknown): string {
  if (error instanceof ApiError) {
    if (error.httpStatus === 401) return 'Sign in again to ask the learning assistant.';
    if (error.httpStatus === 403)
      return 'Access has changed. Reload to check your current membership.';
    if (error.httpStatus === 400 || error.httpStatus === 422)
      return 'This question could not be accepted. Rephrase it and try again.';
    if (error.httpStatus === 429) return 'Too many questions. Wait a moment, then try again.';
  }
  return 'The learning assistant is unavailable. Please try again.';
}
