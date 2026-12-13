// @vitest-environment jsdom
import { stubCookieLock } from './helpers/cookie-lock';
import { beforeEach, afterEach, expect, it, vi } from 'vitest';
import { authApi } from '../src/lib/api';
import { deferred } from './helpers/react-dom';

beforeEach(stubCookieLock);
afterEach(() => vi.unstubAllGlobals());

it('rejects cancellation before admission without a cookie-write intent', async () => {
  const fetch = vi.fn();
  vi.stubGlobal('fetch', fetch);
  const controller = new AbortController();
  controller.abort();
  await expect(authApi.mockCheckout('request', controller.signal)).rejects.toMatchObject({
    name: 'AbortError',
  });
  expect(fetch).not.toHaveBeenCalled();
});

it('finishes an admitted cookie write after the old UI retires and binds the expected actor', async () => {
  const pending = deferred<Response>();
  const fetch = vi.fn((_path: string, init: RequestInit) => {
    expect(init.signal).toBeUndefined();
    expect(JSON.parse(init.body as string).expected_actor_id).toBe('captured-actor');
    return pending.promise;
  });
  vi.stubGlobal('fetch', fetch);
  const controller = new AbortController();
  const result = authApi.mockCheckout<{ active: boolean }>(
    'request',
    controller.signal,
    'captured-actor',
  );
  controller.abort();
  pending.resolve(Response.json({ data: { active: true } }));
  await expect(result).resolves.toEqual({ active: true });
  expect(fetch).toHaveBeenCalledTimes(1);
});

it('finishes checkout cookie writes before dispatching a newer logout and login', async () => {
  const calls: { path: string; response: ReturnType<typeof deferred<Response>> }[] = [];
  vi.stubGlobal(
    'fetch',
    vi.fn((path: string) => {
      const response = deferred<Response>();
      calls.push({ path, response });
      return response.promise;
    }),
  );
  const checkout = authApi.mockCheckout<{ membership: unknown }>(
    '12345678-1234-4234-8234-123456789abc',
  );
  const logout = authApi.logout();
  const login = authApi.login({
    identifier: 'synthetic-user',
    password: 'synthetic-test-password',
  });
  expect(calls.map((c) => c.path)).toEqual(['/api/v1/me/membership/checkout']);
  calls[0].response.resolve(Response.json({ data: { membership: null } }));
  await checkout;
  await vi.waitFor(() => expect(calls).toHaveLength(2));
  expect(calls[1].path).toBe('/api/v1/auth/logout');
  calls[1].response.resolve(Response.json({ data: null }));
  await logout;
  await vi.waitFor(() => expect(calls).toHaveLength(3));
  expect(calls[2].path).toBe('/api/v1/auth/login');
  calls[2].response.resolve(Response.json({ data: null }));
  await login;
});
