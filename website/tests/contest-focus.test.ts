// @vitest-environment jsdom
import { act, createElement } from 'react';
import { afterEach, expect, it, vi } from 'vitest';
import { renderReact, deferred } from './helpers/react-dom';
import { SwitchWarnings, FlagReview, useSwitchQueue } from '../src/features/contests/Focus';
const mocks = vi.hoisted(() => {
  const token = {};
  return {
    request: vi.fn(),
    source: { capture: () => token, isCurrent: vi.fn(() => true), subscribe: () => () => {} },
  };
});
vi.mock('@/components/AuthProvider', () => ({
  useAuth: () => ({ notificationCredentials: mocks.source }),
}));
vi.mock('@/lib/api', () => ({ apiRequest: mocks.request }));
const id = '10000000-0000-4000-8000-000000000010';
function Witness() {
  return createElement(SwitchWarnings, useSwitchQueue(id, 'synthetic', true));
}
async function hidden(value: boolean) {
  await act(async () => {
    Object.defineProperty(document, 'hidden', { configurable: true, value });
    document.dispatchEvent(new Event('visibilitychange'));
  });
}
afterEach(() => {
  Reflect.deleteProperty(document, 'hidden');
  mocks.request.mockReset();
  mocks.source.isCurrent.mockReturnValue(true);
});
it('reports hidden transitions once, retries the same ID and stops at the flag threshold', async () => {
  await hidden(false);
  mocks.request
    .mockRejectedValueOnce(Error())
    .mockResolvedValueOnce({ count: 1, flagged: false })
    .mockResolvedValueOnce({ count: 2, flagged: false })
    .mockResolvedValueOnce({ count: 3, flagged: true });
  const v = await renderReact(createElement(Witness));
  try {
    await hidden(true);
    await hidden(true);
    expect(mocks.request).not.toHaveBeenCalled();
    await hidden(false);
    expect(mocks.request).toHaveBeenCalledTimes(2);
    expect(mocks.request.mock.calls[0][1].body.event_id).toBeTruthy();
    expect(mocks.request.mock.calls[0][1].body).toEqual(mocks.request.mock.calls[1][1].body);
    expect(v.container.textContent).toContain('warning 1');
    await hidden(false);
    await hidden(true);
    await hidden(false);
    expect(v.container.textContent).toContain('warning 2');
    await hidden(false);
    await hidden(true);
    await hidden(false);
    expect(v.container.textContent).toContain('still finish');
    await hidden(false);
    await hidden(true);
    await hidden(false);
    expect(mocks.request).toHaveBeenCalledTimes(4);
  } finally {
    await v.unmount();
  }
});
it('ignores a delayed review response after credentials change', async () => {
  const slow = deferred<unknown>();
  mocks.request.mockReturnValue(slow.promise);
  const v = await renderReact(createElement(FlagReview, { id }));
  try {
    mocks.source.isCurrent.mockReturnValue(false);
    await act(async () => slow.resolve({ user_ids: [id] }));
    expect(v.container.textContent).not.toContain(id);
  } finally {
    await v.unmount();
  }
});
