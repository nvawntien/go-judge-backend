/**
 * Exact nonnegative signed-int64 decimal version string (`0` .. `9223372036854775807`).
 * Kept as a decimal string on the wire and in UI state to avoid JS Number precision loss.
 */
export type NotificationVersion = string;

/**
 * Supported notification kinds in `notification-rest-r3`.
 */
export type NotificationKind =
  | 'discussion_approved'
  | 'discussion_changes_requested'
  | 'discussion_rejected'
  | 'discussion_published'
  | 'discussion_liked'
  | 'discussion_commented'
  | 'discussion_replied'
  | 'premium_granted'
  | 'premium_expiring'
  | 'premium_expired'
  | 'design_graded'
  | 'user_followed'
  | 'moderation_approved'
  | 'moderation_changes_requested'
  | 'moderation_rejected'
  | 'precheck_failed'
  | 'moderator_digest'
  | 'contest_starting_soon';

export type ModerationContentKind = 'problem' | 'quiz';

export type ModerationReasonCategory = 'broken' | 'quality' | 'duplicate' | 'policy' | 'other';

export interface ModerationDecisionReference {
  content_kind: ModerationContentKind;
  /** Positive decimal int64 string for `problem`, UUID string for `quiz`. */
  subject: string;
  review_id: string;
  decision_id: string;
}

export interface PrecheckFailedReference {
  content_kind: ModerationContentKind;
  /** Positive decimal int64 string for `problem`, UUID string for `quiz`. */
  subject: string;
  review_id: string;
  decision_id?: string;
}

export interface ContestStartingSoonReference {
  contest_id: string;
  /** Positive decimal int64 string (`1` .. `9223372036854775807`). */
  schedule_revision: string;
  starts_at: string;
}

export interface ModeratorDigestReference {
  local_date: string;
  problem_count: number;
  quiz_count: number;
}

export type NotificationReference =
  | ModerationDecisionReference
  | PrecheckFailedReference
  | ContestStartingSoonReference
  | ModeratorDigestReference;

interface NotificationBase {
  id: string;
  occurred_at: string;
  created_at: string;
  read_at: string | null;
}

export interface ModerationApprovedNotification extends NotificationBase {
  kind: 'moderation_approved';
  reference: ModerationDecisionReference;
  reason_category?: ModerationReasonCategory;
}

export interface ModerationChangesRequestedNotification extends NotificationBase {
  kind: 'moderation_changes_requested';
  reference: ModerationDecisionReference;
  reason_category?: ModerationReasonCategory;
}

export interface ModerationRejectedNotification extends NotificationBase {
  kind: 'moderation_rejected';
  reference: ModerationDecisionReference;
  reason_category: ModerationReasonCategory;
}

export interface PrecheckFailedNotification extends NotificationBase {
  kind: 'precheck_failed';
  reference: PrecheckFailedReference;
  reason_category?: ModerationReasonCategory;
}

export interface ModeratorDigestNotification extends NotificationBase {
  kind: 'moderator_digest';
  reference: ModeratorDigestReference;
  reason_category?: ModerationReasonCategory;
}

export interface ContestStartingSoonNotification extends NotificationBase {
  kind: 'contest_starting_soon';
  reference: ContestStartingSoonReference;
  reason_category?: ModerationReasonCategory;
}

export type Notification =
  | (NotificationBase & {
      kind:
        | 'premium_granted'
        | 'premium_expiring'
        | 'premium_expired'
        | 'design_graded'
        | 'user_followed'
        | 'discussion_approved'
        | 'discussion_changes_requested'
        | 'discussion_rejected'
        | 'discussion_published'
        | 'discussion_liked'
        | 'discussion_commented'
        | 'discussion_replied';
      reference: Record<string, never>;
      reason_category?: never;
    })
  | ModerationApprovedNotification
  | ModerationChangesRequestedNotification
  | ModerationRejectedNotification
  | PrecheckFailedNotification
  | ModeratorDigestNotification
  | ContestStartingSoonNotification;

export interface ListNotificationsParams {
  page?: number;
  limit?: number;
}

export interface InboxPage {
  items: Notification[];
  page: number;
  limit: number;
  total: number;
  total_pages: number;
  version: NotificationVersion;
  unread_count: number;
}

export interface UnreadCount {
  unread_count: number;
  version: NotificationVersion;
}

export interface MarkReadRequest {
  is_read: true;
}

export interface ReadState {
  id: string;
  read_at: string;
  version: NotificationVersion;
  unread_count: number;
}

export interface StreamTicket {
  ticket: string;
  expires_at: string;
}

export interface NotificationSnapshotEventData {
  version: NotificationVersion;
  unread_count: number;
}

export interface NotificationChangedEventData {
  version: NotificationVersion;
}

export type NotificationInvalidationEvent =
  | { type: 'notification.snapshot'; data: NotificationSnapshotEventData }
  | { type: 'notification.changed'; data: NotificationChangedEventData };

export type NotificationInboxStatus =
  'idle' | 'loading' | 'empty' | 'populated' | 'unavailable' | 'error';

export type NotificationErrorKind =
  | 'unauthorized'
  | 'forbidden'
  | 'not_found'
  | 'bad_request'
  | 'unavailable'
  | 'server'
  | 'malformed_response'
  | 'network'
  | 'version_conflict';

export interface NotificationError {
  kind: NotificationErrorKind;
  message: string;
  httpStatus?: number;
  code?: number;
  retryable: boolean;
}

export interface NotificationInboxState {
  scopeKey: object | null;
  status: NotificationInboxStatus;
  items: readonly Notification[];
  page: number;
  limit: number;
  total: number;
  totalPages: number;
  unreadCount: number | null;
  watermarkVersion: NotificationVersion | null;
  /** Version of the list metadata/items snapshot (distinct from partial invalidation/read watermarks). */
  snapshotVersion: NotificationVersion | null;
  pendingReadIds: Readonly<Record<string, true>>;
  markAllPending?: boolean;
  markAllNotice?: string | null;
  error: NotificationError | null;
  conflictError: NotificationError | null;
  streamStatus?: 'reconnecting' | 'unavailable' | 'unauthorized' | 'forbidden';
}

export interface NotificationInvalidationSubscription {
  close: () => void;
}

export interface NotificationInvalidationAdapter {
  subscribe: (options: {
    scope: object;
    onEvent: (event: NotificationInvalidationEvent) => void;
    onError?: (error: NotificationError, retrying?: boolean) => void;
    onReconnect?: () => void;
  }) => NotificationInvalidationSubscription;
}

export type NotificationDetailResult =
  | {
      status: 'available';
      summary: string;
      href?: string;
    }
  | {
      status: 'unavailable' | 'denied';
      reason: string;
    };

export interface NotificationDetailAdapter {
  resolveDetail: (
    notification: Notification,
    signal: AbortSignal,
  ) => Promise<NotificationDetailResult>;
}
