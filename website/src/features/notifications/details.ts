import { apiRequest } from '@/lib/api';
import {
  classifyNotificationError,
  isAbortError,
  runScopedRequest,
  type NotificationCredentialSource,
} from './api';
import type { Notification, NotificationDetailAdapter, NotificationDetailResult } from './types';
import { isValidNotificationSubject, isValidUuidString } from './version';

const UNAVAILABLE: NotificationDetailResult = {
  status: 'unavailable',
  reason: 'Details are temporarily unavailable.',
};
const DENIED: NotificationDetailResult = {
  status: 'denied',
  reason: 'These details are not available to your current account.',
};
const REASONS = new Set(['broken', 'quality', 'duplicate', 'policy', 'other']);
const FIELDS = new Set([
  'review_id',
  'decision_id',
  'content_kind',
  'subject',
  'decision',
  'reason_category',
  'reason',
  'comment',
  'decided_at',
]);

type ModerationNotice = Extract<
  Notification,
  { kind: 'moderation_approved' | 'moderation_changes_requested' | 'moderation_rejected' }
>;

function isModerationNotice(notification: Notification): notification is ModerationNotice {
  return (
    notification.kind === 'moderation_approved' ||
    notification.kind === 'moderation_changes_requested' ||
    notification.kind === 'moderation_rejected'
  );
}

function isUtcTimestamp(value: unknown): boolean {
  if (typeof value !== 'string') return false;
  const match = /^(\d{4}-\d{2}-\d{2})T([01]\d|2[0-3]):[0-5]\d:[0-5]\d(?:\.\d+)?Z(?![\s\S])/.exec(
    value,
  );
  if (!match || match[1].startsWith('0000-')) return false;
  const date = new Date(value);
  return Number.isFinite(date.getTime()) && date.toISOString().slice(0, 10) === match[1];
}

/**
 * Optional dormant client for the Problem-owned contract904572ec. The default preserves safe
 * unavailable behavior. Enable only after the owning endpoint/current-authority acceptance;
 * this factory does not register routes or grant access from notification reference IDs.
 */
export function createHistoricalNotificationDetailAdapter(
  source: NotificationCredentialSource,
  { enabled = false }: { enabled?: boolean } = {},
): NotificationDetailAdapter {
  return {
    async resolveDetail(notification, signal) {
      if (!enabled || !isModerationNotice(notification)) return { ...UNAVAILABLE };
      // Capture primitive bindings once; the caller's mutable notice cannot retarget an in-flight read.
      const { review_id, decision_id, content_kind, subject } = notification.reference;
      const decision = notification.kind.slice('moderation_'.length);
      const rejectionCategory =
        notification.kind === 'moderation_rejected' ? notification.reason_category : undefined;
      if (
        !isValidUuidString(review_id) ||
        !isValidUuidString(decision_id) ||
        (content_kind !== 'problem' && content_kind !== 'quiz') ||
        !isValidNotificationSubject(content_kind, subject) ||
        (decision === 'rejected' && !REASONS.has(rejectionCategory as string))
      )
        return { ...UNAVAILABLE };

      try {
        const summary = await runScopedRequest(
          source,
          signal,
          undefined,
          (linkedSignal, credentialScope, credentialInvalidation) =>
            apiRequest<unknown>(`/api/v1/content-reviews/${review_id}/decisions/${decision_id}`, {
              signal: linkedSignal,
              credentialScope,
              credentialInvalidation,
            }),
          (raw) => {
            if (typeof raw !== 'object' || raw === null || Array.isArray(raw))
              throw new Error('Invalid historical detail');
            const value = raw as Record<string, unknown>;
            if (
              Object.keys(value).some((key) => !FIELDS.has(key)) ||
              value.review_id !== review_id ||
              value.decision_id !== decision_id ||
              value.content_kind !== content_kind ||
              value.subject !== subject ||
              value.decision !== decision ||
              !isUtcTimestamp(value.decided_at) ||
              !(value.reason === null || typeof value.reason === 'string') ||
              !(value.comment === null || typeof value.comment === 'string') ||
              (value.reason_category !== undefined &&
                !REASONS.has(value.reason_category as string)) ||
              (decision === 'rejected' &&
                (value.reason_category !== rejectionCategory ||
                  typeof value.reason !== 'string' ||
                  !value.reason.length)) ||
              (decision === 'changes_requested' &&
                (typeof value.comment !== 'string' || !value.comment.length))
            )
              throw new Error('Invalid historical detail');
            // Plain text only: no HTML interpretation, href, private cache or persisted response.
            return (
              [value.reason, value.comment].filter((text) => text !== null).join('\n') ||
              (decision === 'approved' ? 'Contribution approved.' : 'Review decision available.')
            );
          },
        );
        return { status: 'available', summary };
      } catch (error) {
        signal.throwIfAborted();
        if (isAbortError(error)) throw error; // Hard lifetime/unmount cancellation stays hard.
        const { kind } = classifyNotificationError(error);
        return {
          ...(kind === 'unauthorized' || kind === 'forbidden' || kind === 'not_found'
            ? DENIED
            : UNAVAILABLE),
        };
      }
    },
  };
}
