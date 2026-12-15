import { expect, it, vi } from 'vitest';
import { learningApi } from '@/features/learning/api';
import { apiRequest } from '@/lib/api';

vi.mock('@/lib/api', () => ({ apiRequest: vi.fn() }));

it('requests the signed-in aggregate without a learner identifier', async () => {
  const value = { xp: 0, level: 1, current_streak: 0, longest_streak: 0 };
  vi.mocked(apiRequest).mockResolvedValueOnce(value);
  expect(await learningApi.achievements({})).toEqual(value);
  expect(apiRequest).toHaveBeenCalledWith('/api/v1/me/learning/achievements', {});
});

it('rejects impossible or partial activity instead of filling in defaults', async () => {
  for (const bad of [{}, { xp: -1 }, { xp: 15, level: 1, current_streak: 4, longest_streak: 2 }]) {
    vi.mocked(apiRequest).mockResolvedValueOnce(bad);
    await expect(learningApi.achievements({})).rejects.toThrow();
  }
});
