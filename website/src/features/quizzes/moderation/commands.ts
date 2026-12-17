import { apiRequest } from '@/lib/api';

type RequestScope = Pick<
  NonNullable<Parameters<typeof apiRequest>[1]>,
  'credentialScope' | 'credentialInvalidation'
>;

export const moderationReasons = {
  broken: 'Broken',
  quality: 'Quality',
  duplicate: 'Duplicate',
  policy: 'Policy',
  other: 'Other',
} as const;

export type ModerationDecision =
  | { decision: 'approved' }
  | { decision: 'changes_requested'; comment: string }
  | { decision: 'rejected'; reason_category: keyof typeof moderationReasons; reason: string };

const uuid = /^[0-9a-f]{8}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{12}$/;
export function isReviewId(value: string) {
  return uuid.test(value) && value !== '00000000-0000-0000-0000-000000000000';
}

export function claimQuizReview(reviewId: string) {
  if (!isReviewId(reviewId)) throw new Error('Invalid review reference');
  return { action: 'claim', reviewId, body: { command_id: crypto.randomUUID() } } as const;
}

export function decideQuizReview(reviewId: string, decision: ModerationDecision) {
  if (!isReviewId(reviewId)) throw new Error('Invalid review reference');
  const ids = { command_id: crypto.randomUUID(), decision_id: crypto.randomUUID() };
  const body =
    decision.decision === 'approved'
      ? { ...ids, decision: decision.decision }
      : decision.decision === 'changes_requested'
        ? { ...ids, decision: decision.decision, comment: decision.comment.trim() }
        : {
            ...ids,
            decision: decision.decision,
            reason_category: decision.reason_category,
            reason: decision.reason.trim(),
          };
  const text = 'comment' in body ? body.comment : 'reason' in body ? body.reason : undefined;
  if (text !== undefined && (!text || text.includes('\0'))) {
    throw new Error('Enter the required feedback.');
  }
  if ('reason_category' in body && !Object.hasOwn(moderationReasons, body.reason_category)) {
    throw new Error('Choose a rejection reason category.');
  }
  if (new TextEncoder().encode(JSON.stringify(body)).length > 16384) {
    throw new Error('Shorten the feedback and try again.');
  }
  return { action: 'decide', reviewId, body } as const;
}

export type QuizModerationCommand =
  ReturnType<typeof claimQuizReview> | ReturnType<typeof decideQuizReview>;

export async function sendQuizModerationCommand(
  command: QuizModerationCommand,
  scope: RequestScope,
) {
  const operation = command.action === 'claim' ? 'claim' : 'decisions';
  const data = await apiRequest<{ review_id: string; decision_id?: string }>(
    `/api/v1/content-reviews/${command.reviewId}/${operation}`,
    { ...scope, method: 'POST', body: command.body, noRetry: true },
  );
  if (
    data?.review_id !== command.reviewId ||
    (command.action === 'decide' && data.decision_id !== command.body.decision_id)
  ) {
    throw new Error('Moderation receipt could not be verified');
  }
}
