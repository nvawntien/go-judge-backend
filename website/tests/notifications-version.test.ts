import { describe, expect, it } from 'vitest';
import {
  MAX_INT64,
  MAX_INT64_DECIMAL,
  assertNotificationSubject,
  assertNotificationVersion,
  assertScheduleRevision,
  compareNotificationVersions,
  isValidNotificationSubject,
  isValidNotificationVersion,
  isValidScheduleRevision,
  isVersionLower,
  isVersionNewer,
  maxNotificationVersion,
  parseNotificationVersion,
} from '../src/features/notifications/version';

describe('notification version precision and validation', () => {
  it('parses valid decimal version strings including 0, >2^53, and maxint64', () => {
    expect(parseNotificationVersion('0')).toBe(0n);
    expect(parseNotificationVersion('1')).toBe(1n);
    expect(parseNotificationVersion('9007199254740991')).toBe(9007199254740991n);
    expect(parseNotificationVersion('9007199254740992')).toBe(9007199254740992n);
    expect(parseNotificationVersion('9007199254740993')).toBe(9007199254740993n);
    expect(parseNotificationVersion('9223372036854775806')).toBe(9223372036854775806n);
    expect(parseNotificationVersion(MAX_INT64_DECIMAL)).toBe(MAX_INT64);
    expect(isValidNotificationVersion(MAX_INT64_DECIMAL)).toBe(true);
    expect(assertNotificationVersion('9007199254740993')).toBe('9007199254740993');
  });

  it('rejects non-strings, malformed decimals, leading zeros, and values > maxint64', () => {
    const invalid: unknown[] = [
      '',
      ' ',
      ' 1',
      '1 ',
      '00',
      '01',
      '-1',
      '+1',
      '1.0',
      '1e5',
      '0x10',
      '1_000',
      'abc',
      '9223372036854775808',
      '9999999999999999999',
      '10000000000000000000',
      1,
      0,
      1n,
      null,
      undefined,
      {},
    ];

    for (const value of invalid) {
      expect(parseNotificationVersion(value)).toBeNull();
      expect(isValidNotificationVersion(value)).toBe(false);
      expect(() => assertNotificationVersion(value)).toThrow(RangeError);
    }
  });

  it('compares versions with BigInt precision above 2^53 and around maxint64', () => {
    // Both '9007199254740992' and '9007199254740993' round to the same JS Number.
    expect(Number('9007199254740992')).toBe(Number('9007199254740993'));
    expect(compareNotificationVersions('9007199254740992', '9007199254740993')).toBe(-1);
    expect(compareNotificationVersions('9007199254740993', '9007199254740992')).toBe(1);
    expect(compareNotificationVersions('9007199254740993', '9007199254740993')).toBe(0);

    // Near MAX_INT64, JS Number loses the lowest 11 bits.
    expect(compareNotificationVersions('9223372036854775806', MAX_INT64_DECIMAL)).toBe(-1);
    expect(compareNotificationVersions(MAX_INT64_DECIMAL, '9223372036854775806')).toBe(1);
    expect(compareNotificationVersions(MAX_INT64_DECIMAL, MAX_INT64_DECIMAL)).toBe(0);

    expect(isVersionLower('0', '1')).toBe(true);
    expect(isVersionLower('9007199254740992', '9007199254740993')).toBe(true);
    expect(isVersionNewer('9007199254740993', '9007199254740992')).toBe(true);
    expect(isVersionNewer('10', '2')).toBe(true);
    expect(maxNotificationVersion(null, '0')).toBe('0');
    expect(maxNotificationVersion('9007199254740992', '9007199254740993')).toBe('9007199254740993');
    expect(maxNotificationVersion(MAX_INT64_DECIMAL, '9223372036854775806')).toBe(
      MAX_INT64_DECIMAL,
    );
    expect(() => compareNotificationVersions('9223372036854775808', '1')).toThrow(RangeError);
  });
});

describe('notification subject and schedule_revision string preservation', () => {
  it('preserves problem subjects > 2^53 and maxint64 as exact strings', () => {
    const aboveSafeInt = '9007199254740993';
    expect(isValidNotificationSubject('problem', aboveSafeInt)).toBe(true);
    expect(assertNotificationSubject('problem', aboveSafeInt)).toBe(aboveSafeInt);
    expect(typeof assertNotificationSubject('problem', aboveSafeInt)).toBe('string');

    expect(isValidNotificationSubject('problem', MAX_INT64_DECIMAL)).toBe(true);
    expect(assertNotificationSubject('problem', MAX_INT64_DECIMAL)).toBe(MAX_INT64_DECIMAL);

    expect(isValidNotificationSubject('problem', '0')).toBe(false);
    expect(isValidNotificationSubject('problem', '01')).toBe(false);
    expect(isValidNotificationSubject('problem', '9223372036854775808')).toBe(false);
    expect(isValidNotificationSubject('problem', 123)).toBe(false);
  });

  it('validates quiz subjects as UUID strings', () => {
    const quizId = '11111111-1111-4111-8111-111111111111';
    expect(isValidNotificationSubject('quiz', quizId)).toBe(true);
    expect(assertNotificationSubject('quiz', quizId)).toBe(quizId);
    expect(isValidNotificationSubject('quiz', '42')).toBe(false);
    expect(isValidNotificationSubject('quiz', 'not-a-uuid')).toBe(false);
  });

  it('validates schedule_revision as exact positive int64 decimal string', () => {
    expect(isValidScheduleRevision('1')).toBe(true);
    expect(isValidScheduleRevision('9007199254740993')).toBe(true);
    expect(assertScheduleRevision(MAX_INT64_DECIMAL)).toBe(MAX_INT64_DECIMAL);
    expect(typeof assertScheduleRevision(MAX_INT64_DECIMAL)).toBe('string');

    expect(isValidScheduleRevision('0')).toBe(false);
    expect(isValidScheduleRevision('01')).toBe(false);
    expect(isValidScheduleRevision('9223372036854775808')).toBe(false);
    expect(isValidScheduleRevision(1)).toBe(false);
    expect(() => assertScheduleRevision('0')).toThrow(RangeError);
  });
});
