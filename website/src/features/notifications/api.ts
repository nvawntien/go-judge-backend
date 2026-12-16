import { ApiError, CredentialScopeInvalidation, NetworkError, apiRequest } from '@/lib/api';
import type {
  ContestStartingSoonNotification,
  InboxPage,
  ListNotificationsParams,
  MarkReadRequest,
  ModerationApprovedNotification,
  ModerationChangesRequestedNotification,
  ModerationContentKind,
  ModerationReasonCategory,
  ModerationRejectedNotification,
  ModeratorDigestNotification,
  Notification,
  NotificationError,
  PrecheckFailedNotification,
  ReadState,
  UnreadCount,
} from './types';
import {
  isValidNotificationSubject,
  isValidNotificationVersion,
  isValidScheduleRevision,
  isValidUuidString,
} from './version';

export const DEFAULT_NOTIFICATIONS_PAGE = 1;
export const DEFAULT_NOTIFICATIONS_LIMIT = 20;
export const MAX_NOTIFICATIONS_LIMIT = 100;

/** Structural subset of AuthProvider's opaque notification credential source. */
export interface NotificationCredentialSource {
  capture(): object | null;
  isCurrent(scope: object): boolean;
  subscribe(onChange: () => void): () => void;
}

const REASON_CATEGORIES = new Set<ModerationReasonCategory>([
  'broken',
  'quality',
  'duplicate',
  'policy',
  'other',
]);

const ISO_DATE_PATTERN = /^(\d{4})-(\d{2})-(\d{2})(?![\s\S])/;
const UTC_RFC3339_PATTERN =
  /^(\d{4})-(\d{2})-(\d{2})T([01]\d|2[0-3]):([0-5]\d):([0-5]\d)(?:\.\d+)?Z(?![\s\S])/;

function isValidCalendarDate(year: number, month: number, day: number): boolean {
  if (year < 1 || month < 1 || month > 12 || day < 1) return false;
  const leapYear = year % 4 === 0 && (year % 100 !== 0 || year % 400 === 0);
  const daysInMonth = [31, leapYear ? 29 : 28, 31, 30, 31, 30, 31, 31, 30, 31, 30, 31];
  return day <= daysInMonth[month - 1];
}

export class NotificationApiError extends Error {
  readonly detail: NotificationError;

  constructor(detail: NotificationError) {
    super(detail.message);
    this.name = 'NotificationApiError';
    this.detail = detail;
  }
}

export class StaleNotificationScopeError extends Error {
  readonly expectedScope: object;
  readonly currentScope: object | null;

  constructor(expectedScope: object, currentScope: object | null) {
    super('Notification response discarded because credential scope changed');
    this.name = 'StaleNotificationScopeError';
    this.expectedScope = expectedScope;
    this.currentScope = currentScope;
  }
}

export interface ScopedNotificationApi {
  listMyNotifications: (
    params?: ListNotificationsParams,
    signal?: AbortSignal,
    invalidation?: CredentialScopeInvalidation,
  ) => Promise<InboxPage>;
  getMyNotificationUnreadCount: (
    signal?: AbortSignal,
    invalidation?: CredentialScopeInvalidation,
  ) => Promise<UnreadCount>;
  markMyNotificationRead: (
    notificationId: string,
    signal?: AbortSignal,
    invalidation?: CredentialScopeInvalidation,
  ) => Promise<ReadState>;
}

export function isAbortError(error: unknown): boolean {
  return (
    (typeof DOMException !== 'undefined' &&
      error instanceof DOMException &&
      error.name === 'AbortError') ||
    (error instanceof Error && error.name === 'AbortError')
  );
}

function createAbortError(): Error {
  if (typeof DOMException !== 'undefined') {
    return new DOMException('Notification request aborted', 'AbortError');
  }
  const error = new Error('Notification request aborted');
  error.name = 'AbortError';
  return error;
}

function contractError(message: string): NotificationApiError {
  return new NotificationApiError({
    kind: 'malformed_response',
    message,
    retryable: false,
  });
}

function badRequestError(message: string): NotificationApiError {
  return new NotificationApiError({
    kind: 'bad_request',
    message,
    retryable: false,
  });
}

export function classifyNotificationError(error: unknown): NotificationError {
  if (error instanceof NotificationApiError) {
    return error.detail;
  }
  if (error instanceof NetworkError) {
    return {
      kind: 'network',
      message: error.message || 'Network unreachable',
      retryable: true,
    };
  }
  if (error instanceof ApiError) {
    if (error.httpStatus === 401) {
      return {
        kind: 'unauthorized',
        message: error.message,
        httpStatus: error.httpStatus,
        code: error.code,
        retryable: false,
      };
    }
    if (error.httpStatus === 403) {
      return {
        kind: 'forbidden',
        message: error.message,
        httpStatus: error.httpStatus,
        code: error.code,
        retryable: false,
      };
    }
    if (error.httpStatus === 404) {
      return {
        kind: 'not_found',
        message: error.message,
        httpStatus: error.httpStatus,
        code: error.code,
        retryable: false,
      };
    }
    if (error.httpStatus === 503) {
      return {
        kind: 'unavailable',
        message: error.message,
        httpStatus: error.httpStatus,
        code: error.code,
        retryable: true,
      };
    }
    if (error.httpStatus >= 500) {
      return {
        kind: 'server',
        message: error.message,
        httpStatus: error.httpStatus,
        code: error.code,
        retryable: true,
      };
    }
    return {
      kind: 'bad_request',
      message: error.message,
      httpStatus: error.httpStatus,
      code: error.code,
      retryable: false,
    };
  }
  return {
    kind: 'malformed_response',
    message: error instanceof Error ? error.message : 'Unexpected notification error',
    retryable: false,
  };
}

function isPlainObject(value: unknown): value is Record<string, unknown> {
  return typeof value === 'object' && value !== null && !Array.isArray(value);
}

function isNonNegativeSafeInt(value: unknown): value is number {
  return (
    typeof value === 'number' &&
    Number.isInteger(value) &&
    value >= 0 &&
    value <= Number.MAX_SAFE_INTEGER
  );
}

function isPositiveSafeInt(value: unknown): value is number {
  return (
    typeof value === 'number' &&
    Number.isInteger(value) &&
    value >= 1 &&
    value <= Number.MAX_SAFE_INTEGER
  );
}

export function isUtcIsoTimestamp(value: unknown): value is string {
  if (typeof value !== 'string') return false;
  const match = UTC_RFC3339_PATTERN.exec(value);
  if (!match) return false;
  const [, year, month, day] = match;
  return isValidCalendarDate(Number(year), Number(month), Number(day));
}

function isIsoDateString(value: unknown): value is string {
  if (typeof value !== 'string') return false;
  const match = ISO_DATE_PATTERN.exec(value);
  if (!match) return false;
  const [, year, month, day] = match;
  return isValidCalendarDate(Number(year), Number(month), Number(day));
}

function isReasonCategory(value: unknown): value is ModerationReasonCategory {
  return typeof value === 'string' && REASON_CATEGORIES.has(value as ModerationReasonCategory);
}

function isModerationContentKind(value: unknown): value is ModerationContentKind {
  return value === 'problem' || value === 'quiz';
}

function validateNotification(raw: unknown): Notification {
  if (!isPlainObject(raw)) {
    throw contractError('Notification item must be an object');
  }
  if (!isValidUuidString(raw.id)) {
    throw contractError('Notification id must be a valid UUID');
  }
  if (!isUtcIsoTimestamp(raw.occurred_at) || !isUtcIsoTimestamp(raw.created_at)) {
    throw contractError('Notification timestamps must be UTC ISO-8601 strings');
  }
  if (raw.read_at !== null && !isUtcIsoTimestamp(raw.read_at)) {
    throw contractError('Notification read_at must be null or a UTC ISO-8601 string');
  }
  if (raw.reason_category !== undefined && !isReasonCategory(raw.reason_category)) {
    throw contractError('Notification reason_category is invalid');
  }
  if (!isPlainObject(raw.reference)) {
    throw contractError('Notification reference must be an object');
  }

  const base = {
    id: raw.id,
    occurred_at: raw.occurred_at,
    created_at: raw.created_at,
    read_at: raw.read_at,
  };
  const reasonCategory = raw.reason_category;
  const ref = raw.reference;

  switch (raw.kind) {
    case 'discussion_approved':
    case 'discussion_changes_requested':
    case 'discussion_rejected':
    case 'discussion_published':
    case 'discussion_liked':
    case 'discussion_commented':
    case 'discussion_replied':
    case 'premium_granted':
    case 'premium_expiring':
    case 'premium_expired':
    case 'design_graded':
    case 'user_followed':
      if (Object.keys(ref).length || reasonCategory !== undefined)
        throw contractError('Unexpected social details');
      return { ...base, kind: raw.kind, reference: {} };
    case 'moderation_approved':
    case 'moderation_changes_requested':
    case 'moderation_rejected': {
      if (!isModerationContentKind(ref.content_kind)) {
        throw contractError('Moderation reference content_kind must be problem or quiz');
      }
      if (!isValidNotificationSubject(ref.content_kind, ref.subject)) {
        throw contractError('Moderation reference subject is invalid');
      }
      if (!isValidUuidString(ref.review_id) || !isValidUuidString(ref.decision_id)) {
        throw contractError('Moderation reference review_id and decision_id must be UUIDs');
      }
      if (raw.kind === 'moderation_rejected' && reasonCategory === undefined) {
        throw contractError('moderation_rejected notification requires reason_category');
      }
      const reference = {
        content_kind: ref.content_kind,
        subject: ref.subject,
        review_id: ref.review_id,
        decision_id: ref.decision_id,
      };
      if (raw.kind === 'moderation_rejected') {
        return {
          ...base,
          kind: 'moderation_rejected',
          reference,
          reason_category: reasonCategory as ModerationReasonCategory,
        } satisfies ModerationRejectedNotification;
      }
      if (raw.kind === 'moderation_approved') {
        return {
          ...base,
          kind: 'moderation_approved',
          reference,
          ...(reasonCategory !== undefined ? { reason_category: reasonCategory } : {}),
        } satisfies ModerationApprovedNotification;
      }
      return {
        ...base,
        kind: 'moderation_changes_requested',
        reference,
        ...(reasonCategory !== undefined ? { reason_category: reasonCategory } : {}),
      } satisfies ModerationChangesRequestedNotification;
    }

    case 'precheck_failed': {
      if (!isModerationContentKind(ref.content_kind)) {
        throw contractError('Precheck reference content_kind must be problem or quiz');
      }
      if (!isValidNotificationSubject(ref.content_kind, ref.subject)) {
        throw contractError('Precheck reference subject is invalid');
      }
      if (!isValidUuidString(ref.review_id)) {
        throw contractError('Precheck reference review_id must be a UUID');
      }
      if (ref.decision_id !== undefined && !isValidUuidString(ref.decision_id)) {
        throw contractError('Precheck reference decision_id must be a UUID');
      }
      return {
        ...base,
        kind: 'precheck_failed',
        reference: {
          content_kind: ref.content_kind,
          subject: ref.subject,
          review_id: ref.review_id,
          ...(ref.decision_id !== undefined ? { decision_id: ref.decision_id } : {}),
        },
        ...(reasonCategory !== undefined ? { reason_category: reasonCategory } : {}),
      } satisfies PrecheckFailedNotification;
    }

    case 'contest_starting_soon': {
      if (!isValidUuidString(ref.contest_id)) {
        throw contractError('Contest reference contest_id must be a UUID');
      }
      if (!isValidScheduleRevision(ref.schedule_revision)) {
        throw contractError('Contest reference schedule_revision is invalid');
      }
      if (!isUtcIsoTimestamp(ref.starts_at)) {
        throw contractError('Contest reference starts_at must be a UTC ISO-8601 string');
      }
      return {
        ...base,
        kind: 'contest_starting_soon',
        reference: {
          contest_id: ref.contest_id,
          schedule_revision: ref.schedule_revision,
          starts_at: ref.starts_at,
        },
        ...(reasonCategory !== undefined ? { reason_category: reasonCategory } : {}),
      } satisfies ContestStartingSoonNotification;
    }

    case 'moderator_digest': {
      if (!isIsoDateString(ref.local_date)) {
        throw contractError('Digest reference local_date must be YYYY-MM-DD');
      }
      if (!isNonNegativeSafeInt(ref.problem_count) || !isNonNegativeSafeInt(ref.quiz_count)) {
        throw contractError('Digest counts must be nonnegative integers');
      }
      return {
        ...base,
        kind: 'moderator_digest',
        reference: {
          local_date: ref.local_date,
          problem_count: ref.problem_count,
          quiz_count: ref.quiz_count,
        },
        ...(reasonCategory !== undefined ? { reason_category: reasonCategory } : {}),
      } satisfies ModeratorDigestNotification;
    }

    default:
      throw contractError('Unsupported notification kind');
  }
}

export function validateInboxPage(raw: unknown): InboxPage {
  if (!isPlainObject(raw)) {
    throw contractError('Inbox response must be a JSON object');
  }
  if (!Array.isArray(raw.items)) {
    throw contractError('Inbox items must be an array');
  }
  if (!isPositiveSafeInt(raw.page)) {
    throw contractError('Inbox page must be a positive integer');
  }
  if (!isPositiveSafeInt(raw.limit) || raw.limit > MAX_NOTIFICATIONS_LIMIT) {
    throw contractError('Inbox limit must be between 1 and 100');
  }
  if (!isNonNegativeSafeInt(raw.total) || !isNonNegativeSafeInt(raw.total_pages)) {
    throw contractError('Inbox totals must be nonnegative integers');
  }
  if (!isValidNotificationVersion(raw.version)) {
    throw contractError('Inbox version must be a valid int64 decimal string');
  }
  if (!isNonNegativeSafeInt(raw.unread_count)) {
    throw contractError('Inbox unread_count must be a nonnegative integer');
  }
  // Totals describe the full eligible inbox, including requests past the last page.
  const remaining = raw.total - (raw.page - 1) * raw.limit;
  if (
    raw.items.length !== Math.max(0, Math.min(raw.limit, remaining)) ||
    raw.total_pages !== Math.ceil(raw.total / raw.limit) ||
    raw.unread_count > raw.total
  ) {
    throw contractError('Inconsistent inbox pagination');
  }
  return {
    items: raw.items.map(validateNotification),
    page: raw.page,
    limit: raw.limit,
    total: raw.total,
    total_pages: raw.total_pages,
    version: raw.version,
    unread_count: raw.unread_count,
  };
}

export function validateUnreadCount(raw: unknown): UnreadCount {
  if (!isPlainObject(raw)) {
    throw contractError('Unread count response must be a JSON object');
  }
  if (!isNonNegativeSafeInt(raw.unread_count)) {
    throw contractError('Unread count must be a nonnegative integer');
  }
  if (!isValidNotificationVersion(raw.version)) {
    throw contractError('Unread count version must be a valid int64 decimal string');
  }
  return {
    unread_count: raw.unread_count,
    version: raw.version,
  };
}

export function validateReadState(raw: unknown): ReadState {
  if (!isPlainObject(raw)) {
    throw contractError('Read state response must be a JSON object');
  }
  if (!isValidUuidString(raw.id)) {
    throw contractError('Read state id must be a valid UUID');
  }
  if (!isUtcIsoTimestamp(raw.read_at)) {
    throw contractError('Read state read_at must be a UTC ISO-8601 string');
  }
  if (!isValidNotificationVersion(raw.version)) {
    throw contractError('Read state version must be a valid int64 decimal string');
  }
  if (!isNonNegativeSafeInt(raw.unread_count)) {
    throw contractError('Read state unread_count must be a nonnegative integer');
  }
  return {
    id: raw.id,
    read_at: raw.read_at,
    version: raw.version,
    unread_count: raw.unread_count,
  };
}

export function normalizeListNotificationsParams(params: ListNotificationsParams = {}): {
  page: number;
  limit: number;
} {
  const page = params.page ?? DEFAULT_NOTIFICATIONS_PAGE;
  const limit = params.limit ?? DEFAULT_NOTIFICATIONS_LIMIT;
  if (!isPositiveSafeInt(page)) {
    throw badRequestError('Notification page must be a positive integer');
  }
  if (!isPositiveSafeInt(limit) || limit > MAX_NOTIFICATIONS_LIMIT) {
    throw badRequestError('Notification limit must be an integer between 1 and 100');
  }
  return { page, limit };
}

function linkSignals(requestSignal?: AbortSignal): { signal: AbortSignal; cleanup: () => void } {
  const controller = new AbortController();
  const abort = () => controller.abort();

  if (requestSignal?.aborted) {
    controller.abort();
    return { signal: controller.signal, cleanup: () => {} };
  }

  requestSignal?.addEventListener('abort', abort, { once: true });

  return {
    signal: controller.signal,
    cleanup: () => {
      requestSignal?.removeEventListener('abort', abort);
    },
  };
}

export async function runScopedRequest<T>(
  source: NotificationCredentialSource,
  requestSignal: AbortSignal | undefined,
  invalidation: CredentialScopeInvalidation | undefined,
  execute: (
    signal: AbortSignal,
    credentialScope: () => boolean,
    credentialInvalidation: CredentialScopeInvalidation,
  ) => Promise<unknown>,
  validate: (raw: unknown) => T,
): Promise<T> {
  const requestInvalidation = invalidation ?? new CredentialScopeInvalidation();
  let capturedScope: object | null = null;
  const unsubscribe = source.subscribe(() => {
    if (capturedScope && !source.isCurrent(capturedScope)) requestInvalidation.invalidate();
  });
  const captured = source.capture();
  capturedScope = captured;
  if (captured === null || !source.isCurrent(captured)) {
    unsubscribe();
    throw new NotificationApiError({
      kind: 'unauthorized',
      message: 'Authentication scope is required',
      retryable: false,
    });
  }

  const { signal, cleanup } = linkSignals(requestSignal);
  if (signal.aborted) {
    cleanup();
    unsubscribe();
    throw createAbortError();
  }

  const isCurrent = () => source.isCurrent(captured);
  const staleScopeError = () => new StaleNotificationScopeError(captured, source.capture());

  try {
    const raw = await execute(signal, isCurrent, requestInvalidation);
    if (signal.aborted) {
      throw createAbortError();
    }
    if (!isCurrent()) {
      throw staleScopeError();
    }
    return validate(raw);
  } catch (error) {
    if (!isCurrent()) {
      throw staleScopeError();
    }
    if (isAbortError(error)) {
      throw error;
    }
    throw new NotificationApiError(classifyNotificationError(error));
  } finally {
    cleanup();
    unsubscribe();
  }
}

export function createScopedNotificationApi(
  source: NotificationCredentialSource,
): ScopedNotificationApi {
  return {
    async listMyNotifications(params = {}, signal, invalidation) {
      const { page, limit } = normalizeListNotificationsParams(params);
      return runScopedRequest(
        source,
        signal,
        invalidation,
        (linkedSignal, credentialScope, credentialInvalidation) =>
          apiRequest<unknown>('/api/v1/notifications', {
            query: { page, limit },
            signal: linkedSignal,
            credentialScope,
            credentialInvalidation,
          }),
        (raw) => {
          const result = validateInboxPage(raw);
          if (result.page !== page || result.limit !== limit) {
            throw contractError('Inbox page does not match the requested pagination');
          }
          return result;
        },
      );
    },

    getMyNotificationUnreadCount(signal, invalidation) {
      return runScopedRequest(
        source,
        signal,
        invalidation,
        (linkedSignal, credentialScope, credentialInvalidation) =>
          apiRequest<unknown>('/api/v1/notifications/unread-count', {
            signal: linkedSignal,
            credentialScope,
            credentialInvalidation,
          }),
        validateUnreadCount,
      );
    },

    markMyNotificationRead(notificationId, signal, invalidation) {
      if (!isValidUuidString(notificationId)) {
        return Promise.reject(badRequestError('notification_id must be a valid UUID'));
      }
      const body: MarkReadRequest = { is_read: true };
      return runScopedRequest(
        source,
        signal,
        invalidation,
        (linkedSignal, credentialScope, credentialInvalidation) =>
          apiRequest<unknown>(`/api/v1/notifications/${notificationId}/read`, {
            method: 'PATCH',
            body,
            signal: linkedSignal,
            credentialScope,
            credentialInvalidation,
          }),
        (raw) => {
          const readState = validateReadState(raw);
          if (readState.id !== notificationId) {
            throw contractError('Read state id does not match requested notification');
          }
          return readState;
        },
      );
    },
  };
}
