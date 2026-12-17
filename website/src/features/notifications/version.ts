import type { ModerationContentKind, NotificationVersion } from './types';

export const MAX_INT64 = 9223372036854775807n;
export const MAX_INT64_DECIMAL = '9223372036854775807';

/** Nonnegative signed-int64 decimal string without leading zeros (except `'0'`). */
export const VERSION_PATTERN = /^(0|[1-9][0-9]{0,18})$/;

/** Positive signed-int64 decimal string (`1` .. `9223372036854775807`). */
export const POSITIVE_INT64_PATTERN = /^[1-9][0-9]{0,18}$/;

const UUID_PATTERN = /^[0-9a-f]{8}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{12}$/i;

function parseBoundedInt64(value: unknown, pattern: RegExp): bigint | null {
  if (typeof value !== 'string' || !pattern.test(value)) return null;
  const parsed = BigInt(value);
  return parsed <= MAX_INT64 ? parsed : null;
}

/**
 * Parse a Notification version decimal string into a `bigint`, enforcing
 * `^(0|[1-9][0-9]{0,18})$` and `<= 9223372036854775807n`.
 */
export function parseNotificationVersion(value: unknown): bigint | null {
  return parseBoundedInt64(value, VERSION_PATTERN);
}

export function isValidNotificationVersion(value: unknown): value is NotificationVersion {
  return parseNotificationVersion(value) !== null;
}

export function assertNotificationVersion(value: unknown): NotificationVersion {
  if (!isValidNotificationVersion(value)) {
    throw new RangeError('Invalid notification version');
  }
  return value;
}

/**
 * Compare two decimal `Version` strings using `BigInt` precision.
 * Never coerces to JavaScript `Number`.
 */
export function compareNotificationVersions(
  left: NotificationVersion,
  right: NotificationVersion,
): -1 | 0 | 1 {
  const a = parseNotificationVersion(left);
  const b = parseNotificationVersion(right);
  if (a === null || b === null) {
    throw new RangeError('Cannot compare invalid notification version');
  }
  if (a < b) return -1;
  if (a > b) return 1;
  return 0;
}

export function isVersionLower(
  candidate: NotificationVersion,
  watermark: NotificationVersion,
): boolean {
  return compareNotificationVersions(candidate, watermark) < 0;
}

export function isVersionNewer(
  candidate: NotificationVersion,
  watermark: NotificationVersion,
): boolean {
  return compareNotificationVersions(candidate, watermark) > 0;
}

export function maxNotificationVersion(
  current: NotificationVersion | null,
  candidate: NotificationVersion,
): NotificationVersion {
  assertNotificationVersion(candidate);
  if (current === null) return candidate;
  return compareNotificationVersions(candidate, current) >= 0 ? candidate : current;
}

export function isValidPositiveInt64String(value: unknown): value is string {
  return parseBoundedInt64(value, POSITIVE_INT64_PATTERN) !== null;
}

export function isValidUuidString(value: unknown): value is string {
  return typeof value === 'string' && UUID_PATTERN.test(value);
}

/**
 * Validate `reference.subject` while keeping it an exact string (`> 2^53` safe).
 */
export function isValidNotificationSubject(
  contentKind: ModerationContentKind,
  value: unknown,
): value is string {
  return contentKind === 'problem' ? isValidPositiveInt64String(value) : isValidUuidString(value);
}

export function assertNotificationSubject(
  contentKind: ModerationContentKind,
  value: unknown,
): string {
  if (!isValidNotificationSubject(contentKind, value)) {
    throw new RangeError(`Invalid notification subject for ${contentKind}`);
  }
  return value;
}

/**
 * Validate `reference.schedule_revision` while keeping it an exact decimal string.
 */
export function isValidScheduleRevision(value: unknown): value is string {
  return isValidPositiveInt64String(value);
}

export function assertScheduleRevision(value: unknown): string {
  if (!isValidScheduleRevision(value)) {
    throw new RangeError('Invalid contest schedule_revision');
  }
  return value;
}
