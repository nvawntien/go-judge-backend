import { afterEach, beforeEach, describe, expect, it, vi, type MockInstance } from 'vitest';
import * as shared from '../src/lib/api';
import { contestApi } from '../src/features/contests/api';

const id = '11111111-1111-4111-8111-111111111111';
const other = '22222222-2222-4222-8222-222222222222';
const max = '9223372036854775807';
const metadata = {
  contest_id: id,
  title: 'Astra round',
  starts_at: '2026-12-12T09:00:00.123456789Z',
  ends_at: '2026-12-12T10:30:00.123456789Z',
  schedule_revision: max,
  state: 'upcoming',
  problem_ids: [],
  capabilities: { registration: true, submission: false, reminders: false },
};
let request: MockInstance<typeof shared.apiRequest>;
const signal = new AbortController().signal;

beforeEach(() => {
  request = vi.spyOn(shared, 'apiRequest');
});
afterEach(() => vi.restoreAllMocks());

describe('Contest owner wire contract', () => {
  it('uses page_size and preserves exact int64 revisions without personalized public fields', async () => {
    request.mockResolvedValue({ items: [metadata], page: 2, page_size: 20, total: 21 });
    const result = await contestApi.list(2, signal);
    expect(request).toHaveBeenCalledExactlyOnceWith('/api/v1/contests', {
      query: { page: 2, page_size: 20 },
      signal,
    });
    expect(result.items[0].schedule_revision).toBe(max);
    expect(result.items[0]).not.toHaveProperty('registered');
  });

  it('uses a separate current-user registration read and an empty idempotent POST body', async () => {
    const canRetry = vi.fn(() => true);
    request
      .mockResolvedValueOnce({ registered: false, registration_id: null })
      .mockResolvedValueOnce({ registered: true, registration_id: other });
    expect(await contestApi.registration(id, signal, canRetry)).toEqual({
      registered: false,
      registration_id: null,
    });
    expect(await contestApi.register(id, signal, canRetry)).toEqual({
      registered: true,
      registration_id: other,
    });
    expect(request).toHaveBeenNthCalledWith(1, `/api/v1/contests/${id}/registration`, {
      signal,
      canRetry,
    });
    expect(request).toHaveBeenNthCalledWith(2, `/api/v1/contests/${id}/registrations`, {
      method: 'POST',
      body: {},
      signal,
      canRetry,
    });
  });

  it('keeps public problem IDs and standings revisions exact with explicit finalization', async () => {
    const row = {
      rank: 1,
      user_id: other,
      solved: 1,
      penalty_minutes: 10,
      problems: [
        { problem_id: max, solved: true, wrong_attempts: 0, pending: false, penalty_minutes: 10 },
      ],
    };
    request.mockResolvedValue({
      contest_id: id,
      schedule_revision: max,
      standings_revision: '0',
      finalized: false,
      rows: [row],
    });
    const result = await contestApi.standings(id, signal);
    expect(result.rows[0].problems[0].problem_id).toBe(max);
    expect(result.standings_revision).toBe('0');
    for (const count of [0, 1, 2]) {
      request.mockResolvedValue({
        ...result,
        rows: [{ ...row, problems: [{ ...row.problems[0], pending: count }] }],
      });
      expect((await contestApi.standings(id, signal)).rows[0].problems[0].pending).toBe(count > 0);
    }
    request.mockResolvedValue({ ...result, finalized: true });
    await expect(contestApi.standings(id, signal)).rejects.toThrow('Invalid contest response');
  });

  it.each([
    { contest_id: other },
    { state: 'draft' },
    { state: 'scheduling' },
    { schedule_revision: 9007199254740992 },
    { schedule_revision: '01' },
    { schedule_revision: '9223372036854775808' },
    { problem_ids: ['1', '2', '3', max] },
    { starts_at: '2026-02-30T09:00:00Z' },
    { ends_at: '2026-01-01T00:00:00Z' },
    { capabilities: { registration: true, submission: false, reminders: true } },
  ])('rejects a mismatched, private or malformed Contest: %j', async (patch) => {
    request.mockResolvedValue({ ...metadata, ...patch });
    await expect(contestApi.detail(id, signal)).rejects.toThrow('Invalid contest response');
  });

  it.each([0, -1, 1.5, Number.MAX_SAFE_INTEGER + 1])(
    'rejects invalid page %s before dispatch',
    async (page) => {
      await expect(contestApi.list(page, signal)).rejects.toThrow();
      expect(request).not.toHaveBeenCalled();
    },
  );

  it.each(['', 'not-a-uuid', '00000000-0000-0000-0000-000000000000', `${id}/read`])(
    'rejects invalid route ID %s before dispatch',
    async (value) => {
      await expect(contestApi.detail(value, signal)).rejects.toThrow();
      expect(request).not.toHaveBeenCalled();
    },
  );

  it('rejects inconsistent pagination and registration false success', async () => {
    request.mockResolvedValue({ items: [metadata], page: 1, page_size: 20, total: 0 });
    await expect(contestApi.list(1, signal)).rejects.toThrow();
    request.mockResolvedValue({ registered: false, registration_id: null });
    await expect(contestApi.register(id, signal, () => true)).rejects.toThrow();
    request.mockResolvedValue({ registered: true, registration_id: null });
    await expect(contestApi.registration(id, signal, () => true)).rejects.toThrow();
  });
});
