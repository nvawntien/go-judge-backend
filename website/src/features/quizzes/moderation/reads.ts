import { apiRequest } from '@/lib/api';
import { isReviewId } from './commands';
import type { InspectedQuiz } from './QuizReviewPanel';

type Scope = Pick<
  NonNullable<Parameters<typeof apiRequest>[1]>,
  'credentialScope' | 'credentialInvalidation'
>;

function record(value: unknown): Record<string, unknown> {
  if (!value || typeof value !== 'object' || Array.isArray(value))
    throw new Error('Invalid review response');
  return value as Record<string, unknown>;
}

function id(value: unknown) {
  if (typeof value !== 'string' || !isReviewId(value)) throw new Error('Invalid review identity');
  return value;
}

function summary(raw: unknown) {
  const row = record(raw);
  const state = row.state;
  const claimStatus = row.claim_status;
  if (
    row.kind !== 'quiz' ||
    (state !== 'pending' && state !== 'claimed' && state !== 'decided') ||
    (claimStatus !== 'unclaimed' && claimStatus !== 'mine' && claimStatus !== 'other') ||
    typeof row.can_claim !== 'boolean' ||
    typeof row.can_decide !== 'boolean' ||
    typeof row.pending_at !== 'string' ||
    !/^\d{4}-\d{2}-\d{2}T\d{2}:\d{2}:\d{2}(?:\.\d{1,9})?Z$/.test(row.pending_at) ||
    (state === 'pending' && claimStatus !== 'unclaimed') ||
    (state === 'claimed' && claimStatus === 'unclaimed') ||
    (row.can_claim && state !== 'pending') ||
    (row.can_decide && (state !== 'claimed' || claimStatus !== 'mine'))
  )
    throw new Error('Invalid review state');
  return {
    id: id(row.review_id),
    revisionId: id(row.revision_id),
    contentId: id(row.content_id),
    quizId: id(row.quiz_id),
    state,
    claimStatus,
    canClaim: row.can_claim,
    canDecide: row.can_decide,
    pendingAt: row.pending_at,
  } as const;
}

export type ReviewSummary = ReturnType<typeof summary>;
const label = { pending: 'Pending', claimed: 'Claimed', decided: 'Decided' };
const claim = {
  unclaimed: 'Unclaimed',
  mine: 'Claimed by you',
  other: 'Claimed by another moderator',
};
export const queueRow = (r: ReviewSummary) => ({
  id: r.id,
  revisionId: r.revisionId,
  status: label[r.state],
  claim: claim[r.claimStatus],
  claimStatus: r.claimStatus,
  pendingAt: r.pendingAt,
});

export function decodeReviewPage(raw: unknown) {
  const data = record(raw);
  if (
    !Array.isArray(data.items) ||
    data.items.length > 20 ||
    (data.next_cursor !== null && (typeof data.next_cursor !== 'string' || !data.next_cursor))
  ) {
    throw new Error('Invalid review page');
  }
  const items = data.items.map(summary);
  if (
    items.some((r) => r.state === 'decided') ||
    new Set(items.map((r) => r.id)).size !== items.length
  ) {
    throw new Error('Invalid review queue');
  }
  return { items, nextCursor: data.next_cursor };
}

export function decodeReviewDetail(raw: unknown, expected: ReviewSummary, credential: object) {
  const data = record(raw);
  const review = summary(data.review);
  if (
    review.id !== expected.id ||
    review.revisionId !== expected.revisionId ||
    review.quizId !== expected.quizId ||
    review.contentId !== expected.contentId
  ) {
    throw new Error('Review revision changed. Refresh the queue.');
  }
  if (review.state === 'decided') {
    if (data.quiz !== null) throw new Error('Unexpected private content on the decision receipt');
    return { state: 'decided' as const, decisionId: id(data.decision_id) };
  }
  if (data.decision_id !== null) throw new Error('Unexpected decision receipt');
  const quiz = record(data.quiz);
  const options = quiz.options;
  const correct = quiz.correct_option;
  if (
    typeof quiz.question !== 'string' ||
    !quiz.question.trim() ||
    typeof quiz.explanation !== 'string' ||
    !quiz.explanation.trim() ||
    !Array.isArray(options) ||
    options.length !== 4 ||
    !options.every((option) => typeof option === 'string' && option.trim()) ||
    (correct !== 1 && correct !== 2 && correct !== 3 && correct !== 4)
  ) {
    throw new Error('Invalid submitted Quiz content');
  }
  const inspected: InspectedQuiz = {
    reviewId: review.id,
    revisionId: review.revisionId,
    credential,
    reviewState: label[review.state],
    claimState: claim[review.claimStatus],
    canClaim: review.canClaim,
    canDecide: review.canDecide,
    question: quiz.question,
    options: [options[0], options[1], options[2], options[3]],
    correctOption: correct,
    explanation: quiz.explanation,
  };
  return { state: 'review' as const, inspected };
}

export const quizModerationReads = {
  async queue(cursor: string | null, scope: Scope) {
    const query = new URLSearchParams({ limit: '20' });
    if (cursor !== null) query.set('cursor', cursor);
    return decodeReviewPage(await apiRequest<unknown>(`/api/v1/content-reviews?${query}`, scope));
  },
  async detail(review: ReviewSummary, credential: object, scope: Scope) {
    const path = `/api/v1/content-reviews/${id(review.id)}`;
    return decodeReviewDetail(await apiRequest<unknown>(path, scope), review, credential);
  },
};

export function decodeInterviewPage(raw: unknown, credential: object) {
  const data = record(raw);
  if (!Array.isArray(data.items) || data.items.length > 10) throw new Error('Invalid review page');
  const seen = new Set<string>();
  const items = data.items.map((item) => {
    const row = record(item);
    const reviewId = id(row.review_id);
    if (
      seen.has(reviewId) ||
      typeof row.title !== 'string' ||
      !row.title ||
      typeof row.statement !== 'string' ||
      !row.statement ||
      typeof row.input_format !== 'string' ||
      typeof row.output_format !== 'string' ||
      typeof row.track !== 'string' ||
      typeof row.difficulty !== 'string' ||
      !Array.isArray(row.companies) ||
      !row.companies.every((v) => typeof v === 'string') ||
      typeof row.time_limit !== 'number' ||
      row.time_limit <= 0 ||
      typeof row.memory_limit !== 'number' ||
      row.memory_limit <= 0 ||
      typeof row.can_claim !== 'boolean' ||
      typeof row.can_decide !== 'boolean' ||
      (row.can_claim && row.can_decide)
    )
      throw new Error('Invalid interview revision');
    seen.add(reviewId);
    return {
      reviewId,
      revisionId: id(row.revision_id),
      credential,
      title: row.title,
      statement: row.statement,
      input_format: row.input_format,
      output_format: row.output_format,
      track: row.track,
      difficulty: row.difficulty,
      companies: row.companies as string[],
      time_limit: row.time_limit,
      memory_limit: row.memory_limit,
      canClaim: row.can_claim,
      canDecide: row.can_decide,
    };
  });
  const next = data.next === '' ? '' : id(data.next);
  if (next && (items.length !== 10 || next !== items.at(-1)?.reviewId))
    throw new Error('Invalid interview cursor');
  return { items, next };
}
