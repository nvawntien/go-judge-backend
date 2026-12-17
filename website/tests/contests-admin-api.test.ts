import { afterEach, beforeEach, describe, expect, it, vi, type MockInstance } from 'vitest';
import * as shared from '../src/lib/api';
import { contestApi } from '../src/features/contests/api';
import { adminContestApi, createContestInput } from '../src/features/contests/admin/api';

const id = '11111111-1111-4111-8111-111111111111';
const max = '9223372036854775807';
const draft = {
  contest_id: id,
  title: 'Private round',
  starts_at: '2026-12-12T02:00:00Z',
  ends_at: '2026-12-12T03:30:00Z',
  schedule_revision: '0',
  state: 'draft',
  problem_ids: ['1', '2', '3', max],
  capabilities: { registration: false, submission: false, reminders: false },
};
const options = { signal: new AbortController().signal, canRetry: () => true };
let request: MockInstance<typeof shared.apiRequest>;
beforeEach(() => {
  request = vi.spyOn(shared, 'apiRequest').mockResolvedValue(draft);
});
afterEach(() => {
  vi.restoreAllMocks();
  vi.unstubAllEnvs();
});

describe('Contest administrator contract', () => {
  it('converts local configuration time to UTC and preserves exact problem IDs', () => {
    vi.stubEnv('TZ', 'Asia/Ho_Chi_Minh');
    const body = createContestInput(id, '  December round  ', '2026-12-12T09:00', [
      '1',
      '2',
      '3',
      max,
    ]);
    expect(body).toEqual({
      contest_id: id,
      title: 'December round',
      starts_at: '2026-12-12T02:00:00.000Z',
      problem_ids: ['1', '2', '3', max],
    });
  });

  it.each(['0', '-1', '01', '1.2', '9223372036854775808', '１２'])(
    'rejects invalid problem ID %s',
    (bad) => {
      expect(() =>
        createContestInput(id, 'Round', '2026-12-12T09:00', ['1', '2', '3', bad]),
      ).toThrow();
    },
  );
  it.each(['', '2026-02-30T09:00', '2026-12-12T25:00', '0000-01-01T09:00'])(
    'rejects invalid start %s',
    (bad) => {
      expect(() => createContestInput(id, 'Round', bad, ['1', '2', '3', '4'])).toThrow();
    },
  );

  it('rejects duplicate selections, wrong cardinality and invalid Unicode title lengths', () => {
    expect(() => createContestInput(id, 'Round', '2026-12-12T09:00', ['1', '2', '3', '3'])).toThrow(
      'different',
    );
    expect(() => createContestInput(id, 'Round', '2026-12-12T09:00', ['1', '2', '3'])).toThrow(
      'exactly four',
    );
    expect(() => createContestInput(id, ' ', '2026-12-12T09:00', ['1', '2', '3', '4'])).toThrow(
      'title',
    );
    expect(
      createContestInput(id, '🛰'.repeat(200), '2026-12-12T09:00', ['1', '2', '3', '4']).title,
    ).toBe('🛰'.repeat(200));
    expect(() =>
      createContestInput(id, '🛰'.repeat(201), '2026-12-12T09:00', ['1', '2', '3', '4']),
    ).toThrow('title');
  });

  it('uses only the confirmed private operations and exact expected revisions', async () => {
    const body = createContestInput(id, 'Round', '2026-12-12T09:00', ['1', '2', '3', max]);
    expect((await adminContestApi.create(body, options)).state).toBe('draft');
    await adminContestApi.get(id, options);
    await adminContestApi.rename(id, '  Renamed  ', max, options);
    await adminContestApi.schedule(id, '0', options);
    expect(request).toHaveBeenNthCalledWith(1, '/api/v1/admin/contests', {
      method: 'POST',
      body,
      ...options,
    });
    expect(request).toHaveBeenNthCalledWith(2, `/api/v1/admin/contests/${id}`, options);
    expect(request).toHaveBeenNthCalledWith(3, `/api/v1/admin/contests/${id}`, {
      method: 'PATCH',
      body: { title: 'Renamed', expected_revision: max },
      ...options,
    });
    expect(request).toHaveBeenNthCalledWith(4, `/api/v1/admin/contests/${id}/schedule`, {
      method: 'POST',
      body: { expected_revision: '0' },
      ...options,
    });
  });

  it('allows selected future IDs only through private decoding, retaining public containment', async () => {
    expect((await adminContestApi.get(id, options)).problem_ids[3]).toBe(max);
    await expect(contestApi.detail(id, options.signal)).rejects.toThrow();
    request.mockResolvedValue({ ...draft, state: 'upcoming', schedule_revision: '1' });
    expect((await adminContestApi.get(id, options)).problem_ids).toHaveLength(4);
    await expect(contestApi.detail(id, options.signal)).rejects.toThrow();
  });

  it('lists private drafts and confirmed rounds through the admin contest list contract', async () => {
    request.mockResolvedValueOnce({
      items: [draft],
      total: 1,
      page: 1,
      page_size: 20,
    });
    const listed = await adminContestApi.list(1, options);
    expect(listed.items).toHaveLength(1);
    expect(listed.items[0].state).toBe('draft');
    expect(listed.items[0].problem_ids[3]).toBe(max);
    expect(request).toHaveBeenCalledWith('/api/v1/admin/contests', {
      query: { page: 1, page_size: 20 },
      ...options,
    });
  });

  it('rejects mismatched private identities and invalid revisions before unsafe dispatch', async () => {
    request.mockResolvedValue({ ...draft, contest_id: '22222222-2222-4222-8222-222222222222' });
    await expect(adminContestApi.get(id, options)).rejects.toThrow();
    request.mockClear();
    await expect(adminContestApi.schedule(id, '01', options)).rejects.toThrow();
    await expect(adminContestApi.get('../private', options)).rejects.toThrow();
    expect(request).not.toHaveBeenCalled();
  });
});
