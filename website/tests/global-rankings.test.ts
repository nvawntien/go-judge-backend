// @vitest-environment jsdom
import { act, createElement } from 'react';
import { expect, it, vi } from 'vitest';
import { apiRequest } from '@/lib/api';
import LeaderboardPage from '@/app/leaderboard/page';
import { deferred, renderReact } from './helpers/react-dom';
const session = vi.hoisted(() => ({
  token: {} as object | null,
  user: { id: 'viewer' } as { id: string } | null,
}));
vi.mock('@/components/AuthProvider', () => {
  const credentials = {
    capture: () => session.token,
    subscribe: () => () => {},
    isCurrent: (t: object) => session.token === t,
  };
  return {
    useAuth: () => ({ user: session.user, loading: false, notificationCredentials: credentials }),
  };
});
vi.mock('@/lib/api', async (load) => ({
  ...(await load<typeof import('@/lib/api')>()),
  apiRequest: vi.fn(),
}));
it('pages, switches metrics and discards late personal ranks after sign out', async () => {
  const row = { rank: 1, username: 'reader', score: 50 };
  const first = {
    items: [row],
    mine: { rank: 21, username: 'viewer', score: 2 },
    page: 1,
    total: 21,
  };
  const slow = deferred<unknown>();
  const request = vi
    .mocked(apiRequest)
    .mockResolvedValueOnce(first)
    .mockReturnValueOnce(slow.promise)
    .mockResolvedValueOnce({ ...first, total: 1 })
    .mockResolvedValueOnce({ items: [], page: 1, total: 0 });
  const view = await renderReact(createElement(LeaderboardPage));
  const click = async (text: string) =>
    act(async () =>
      [...view.container.querySelectorAll('button')].find((b) => b.textContent === text)!.click(),
    );
  try {
    expect(view.container.textContent).toContain('Your rank #21');
    expect(view.container.querySelector('a')?.getAttribute('href')).toBe('/u/reader');
    await click('Next');
    expect(request.mock.calls[1]?.[1]?.query).toEqual({ page: 2 });
    await click('XP');
    expect(request.mock.calls[2]?.[0]).toBe('/api/v1/me/leaderboards/xp');
    expect(request.mock.calls[2]?.[1]?.query).toEqual({ page: 1 });
    session.user = null;
    session.token = null;
    await view.rerender(createElement(LeaderboardPage));
    await act(async () => slow.resolve(first));
    expect(request.mock.calls[3]?.[0]).toBe('/api/v1/leaderboards/xp');
    expect(view.container.textContent).not.toContain('Your rank');
    expect(view.container.textContent).toContain('No ranked profiles');
  } finally {
    await view.unmount();
  }
});
