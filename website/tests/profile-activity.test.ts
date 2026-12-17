import { expect, it, vi } from 'vitest';
import { learningApi } from '@/features/learning/api';
import { apiRequest } from '@/lib/api';

vi.mock('@/lib/api', () => ({ apiRequest: vi.fn() }));

it('reads only the current profile and rejects invalid counts', async () => {
  const valid = {
    easy: 1,
    medium: 0,
    hard: 0,
    tags: [{ name: 'Math', slug: 'math', solved: 1 }],
    days: [{ date: '2026-12-15', problems: 1, quizzes: 2, contests: 1 }],
  };
  vi.mocked(apiRequest)
    .mockResolvedValueOnce(valid)
    .mockResolvedValueOnce({ ...valid, hard: -1 });
  expect(await learningApi.profileActivity({})).toEqual(valid);
  expect(apiRequest).toHaveBeenCalledWith('/api/v1/me/learning/profile-activity', {});
  await expect(learningApi.profileActivity({})).rejects.toThrow(/Invalid Learning/);
});
