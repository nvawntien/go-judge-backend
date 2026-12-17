import { expect, it, vi } from 'vitest';
import { performanceSummary } from '@/components/workspace/ProblemLeaderboard';

vi.mock('@/lib/api', () => ({ apiRequest: vi.fn() }));

it('does not invent a percentile for an empty cohort', () => {
  expect(performanceSummary({ peers: 0, runtime_beaten: 0, memory_beaten: 0 })).toBe(
    'No other measured solutions in this language yet.',
  );
});

it('uses separate strict counts and includes peers beyond the visible rows', () => {
  expect(performanceSummary({ peers: 30, runtime_beaten: 10, memory_beaten: 0 })).toBe(
    'Faster than 33.3% and lower memory than 0.0% of 30 other solvers.',
  );
});
