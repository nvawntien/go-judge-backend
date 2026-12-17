// @vitest-environment jsdom
import { act, createElement, useEffect } from 'react';
import { afterEach, beforeEach, expect, it, vi, type Mock } from 'vitest';
import { AuthProvider, useAuth } from '../src/components/AuthProvider';
import { apiRequest, authApi, ApiError, CredentialScopeInvalidation } from '../src/lib/api';
import type { Me } from '../src/lib/types';
import { deferred, renderReact } from './helpers/react-dom';

const key = 'astracode.auth.credential-epoch.v1';
const a = { id: 'scope-a', username: 'scope-a', role: 'user' } as Me;
const b = { ...a, id: 'scope-b' };
const login = { identifier: 'fixture', password: 'synthetic' };
type Call = ReturnType<typeof deferred<Response>> & {
  path: string;
  method: string;
  credential: string;
  signal?: AbortSignal;
  settled: boolean;
};
let calls: Call[] = [];
let browserCredential = 'original-session';
let auth: ReturnType<typeof useAuth>;
let view: Awaited<ReturnType<typeof renderReact>> | undefined;
let lockTail: Promise<unknown>;
type LockRequest = (
  name: string,
  optionsOrRun: { signal?: AbortSignal } | (() => unknown),
  callback?: () => unknown,
) => Promise<unknown>;
let locks: { request: Mock<LockRequest> };
function Consumer() {
  auth = useAuth();
  return null;
}
const requests = (path: string) => calls.filter((c) => c.path === '/api/v1/' + path);
async function mount() {
  view = await renderReact(createElement(AuthProvider, null, createElement(Consumer)));
}
async function reply(call: Call, body: unknown = null, status = 200) {
  call.settled = true;
  await act(async () => call.resolve(Response.json({ data: body }, { status })));
}
async function start<T>(operation: () => Promise<T>) {
  let done!: Promise<T>;
  await act(async () => {
    done = operation();
    void done.catch(() => {});
  });
  return { done };
}
async function signedIn() {
  await mount();
  await reply(requests('me')[0], a);
  return auth.notificationCredentials;
}
function foreign(phase: 'changing' | 'settled', nonce = crypto.randomUUID(), dispatch = true) {
  const value = JSON.stringify({ nonce, phase });
  window.localStorage.setItem(key, value);
  if (dispatch) window.dispatchEvent(new StorageEvent('storage', { key, newValue: value }));
  return nonce;
}
beforeEach(() => {
  vi.stubGlobal('IS_REACT_ACT_ENVIRONMENT', true);
  vi.useFakeTimers({ toFake: ['setTimeout', 'clearTimeout'] });
  const native = (globalThis as typeof globalThis & { jsdom: { window: Window } }).jsdom.window;
  vi.stubGlobal('localStorage', native.localStorage);
  window.localStorage.clear();
  vi.spyOn(document, 'visibilityState', 'get').mockReturnValue('visible');
  vi.spyOn(document, 'hasFocus').mockReturnValue(true);
  lockTail = Promise.resolve();
  locks = {
    request: vi.fn(
      (
        _name: string,
        optionsOrRun: { signal?: AbortSignal } | (() => unknown),
        callback?: () => unknown,
      ) => {
        const run = typeof optionsOrRun === 'function' ? optionsOrRun : callback!;
        const signal = typeof optionsOrRun === 'function' ? undefined : optionsOrRun.signal;
        let started = false;
        const result = deferred<unknown>();
        const abort = () => {
          if (!started) result.reject(signal!.reason);
        };
        signal?.addEventListener('abort', abort, { once: true });
        if (signal?.aborted) abort();
        const next = lockTail.then(() => {
          started = true;
          signal?.removeEventListener('abort', abort);
          if (signal?.aborted) throw signal.reason;
          return run();
        });
        lockTail = next.catch(() => {});
        void next.then(result.resolve, result.reject);
        return result.promise;
      },
    ),
  };
  vi.stubGlobal('navigator', { locks });
  calls = [];
  browserCredential = 'original-session';
  vi.stubGlobal(
    'fetch',
    vi.fn((url: string, options?: RequestInit) => {
      const call = {
        ...deferred<Response>(),
        path: new URL(url, 'http://localhost').pathname,
        method: options?.method ?? 'GET',
        credential: browserCredential,
        signal: options?.signal ?? undefined,
        settled: false,
      };
      calls.push(call);
      const abort = () => {
        if (!call.settled) {
          call.settled = true;
          call.reject(call.signal!.reason);
        }
      };
      call.signal?.addEventListener('abort', abort, { once: true });
      if (call.signal?.aborted) abort();
      const cleanup = () => call.signal?.removeEventListener('abort', abort);
      void call.promise.then(cleanup, cleanup);
      return call.promise;
    }),
  );
});
afterEach(async () => {
  await view?.unmount();
  view = undefined;
  await act(async () => {
    for (const c of calls)
      if (!c.settled) {
        c.settled = true;
        c.resolve(Response.json({}, { status: 503 }));
      }
  });
  await vi.advanceTimersByTimeAsync(0);
  vi.useRealTimers();
  vi.restoreAllMocks();
  vi.unstubAllGlobals();
});

it('exposes a stable empty opaque object only after reconciled identity; rejects foreign/null tokens', async () => {
  await mount();
  const source = auth.notificationCredentials;
  expect(source.capture()).toBeNull();
  await reply(requests('me')[0], a);
  expect(source.capture()).toBeNull(); // bootstrap render remains retired
  const current = auth.notificationCredentials;
  const scope = current.capture()!;
  expect(scope).not.toBeNull();
  expect(Object.keys(scope)).toEqual([]);
  expect(current.capture()).toBe(scope);
  expect(current.isCurrent(scope)).toBe(true);
  expect(source.isCurrent({})).toBe(false);
  expect(source.isCurrent(null as unknown as object)).toBe(false);
  expect(Object.keys(JSON.parse(window.localStorage.getItem(key)!)).sort()).toEqual([
    'nonce',
    'phase',
  ]);
});

it('initializes missing coordination only while holding the shared writer lock', async () => {
  const gate = deferred<void>();
  locks.request.mockImplementationOnce((_name, options, run) => {
    expect(typeof options).toBe('object');
    expect((options as { signal: AbortSignal }).signal).toBeInstanceOf(AbortSignal);
    return gate.promise.then(run!);
  });
  await mount();
  expect(window.localStorage.getItem(key)).toBeNull();
  expect(requests('me')).toHaveLength(0);
  expect(auth.notificationCredentials.capture()).toBeNull();
  await act(async () => gate.resolve());
  expect(JSON.parse(window.localStorage.getItem(key)!).phase).toBe('settled');
  await reply(requests('me')[0], a);
  expect(auth.notificationCredentials.capture()).not.toBeNull();
});

it('retires synchronously before same-user login and publishes a distinct scope', async () => {
  const source = await signedIn(),
    old = source.capture()!;
  let retired = false;
  const unsubscribe = source.subscribe(() => {
    retired = !source.isCurrent(old);
  });
  const result = await start(() => auth.login(login));
  expect(retired).toBe(true);
  expect(source.isCurrent(old)).toBe(false);
  await reply(requests('auth/login')[0]);
  await reply(requests('me').at(-1)!, a);
  await result.done;
  expect(source.capture()).toBeNull();
  expect(auth.notificationCredentials.capture()).not.toBeNull();
  expect(auth.notificationCredentials.capture()).not.toBe(old);
  unsubscribe();
  unsubscribe();
});

it('A04-AUTH-R01 keeps an admitted refresh alive when the subscriber invalidates retired business work', async () => {
  const source = await signedIn();
  const old = source.capture()!;
  const controller = new AbortController();
  const invalidation = new CredentialScopeInvalidation();
  const unsubscribe = source.subscribe(() => {
    if (!source.isCurrent(old)) invalidation.invalidate();
  });
  try {
    const result = await start(() =>
      apiRequest('/api/v1/notifications', {
        signal: controller.signal,
        credentialInvalidation: invalidation,
        credentialScope: () => source.isCurrent(old),
      }),
    );
    await reply(requests('notifications')[0], null, 401);
    expect(source.isCurrent(old)).toBe(false);
    const refresh = requests('auth/refresh-token')[0];
    expect(refresh).toBeDefined();
    expect(refresh.signal?.aborted).toBe(false);
    expect(refresh.settled).toBe(false);
    await reply(refresh);
    await expect(result.done).rejects.toMatchObject({ name: 'AbortError' });
    expect(requests('notifications')).toHaveLength(1);
    await reply(requests('me').at(-1)!, a);
    const fresh = auth.notificationCredentials;
    expect(fresh.capture()).not.toBeNull();
    expect(fresh.capture()).not.toBe(old);
    const freshToken = fresh.capture()!;
    const next = await start(() =>
      apiRequest('/api/v1/notifications', { credentialScope: () => fresh.isCurrent(freshToken) }),
    );
    await reply(requests('notifications')[1], { version: '1' });
    await expect(next.done).resolves.toEqual({ version: '1' });
  } finally {
    unsubscribe();
  }
});

it('does not replay a Notification request through its own cookie refresh', async () => {
  const source = await signedIn(),
    old = source.capture()!;
  const result = await start(() =>
    apiRequest('/api/v1/notifications', { credentialScope: () => source.isCurrent(old) }),
  );
  await reply(requests('notifications')[0], null, 401);
  expect(source.isCurrent(old)).toBe(false);
  await reply(requests('auth/refresh-token')[0]);
  await expect(result.done).rejects.toBeInstanceOf(ApiError);
  expect(requests('notifications')).toHaveLength(1);
  expect(source.capture()).toBeNull();
  await reply(requests('me').at(-1)!, a);
  expect(source.capture()).toBeNull();
  expect(auth.notificationCredentials.capture()).not.toBeNull();
  expect(auth.notificationCredentials.capture()).not.toBe(old);
});

it('rejects stale success/error guards before React has received an external storage event', async () => {
  const source = await signedIn(),
    old = source.capture()!;
  const result = await start(() =>
    apiRequest('/api/v1/notifications', { canRetry: () => source.isCurrent(old) }),
  );
  const nonce = foreign('changing', undefined, false);
  expect(source.isCurrent(old)).toBe(false);
  expect(source.capture()).toBeNull();
  await reply(requests('notifications')[0], { version: '999' });
  await result.done;
  expect(source.isCurrent(old)).toBe(false); // feature must discard the response
  await act(async () => foreign('settled', nonce));
  await reply(requests('me').at(-1)!, b);
  expect(auth.user?.id).toBe(b.id);
  expect(source.capture()).toBeNull();
  expect(auth.notificationCredentials.capture()).not.toBeNull();
  expect(source.isCurrent(old)).toBe(false);
});

it('keeps logout and failed-login recovery compatible while retiring the old credential', async () => {
  const source = await signedIn(),
    old = source.capture()!;
  const failed = await start(() => auth.login(login));
  await reply(requests('auth/login')[0], null, 401);
  await reply(requests('me').at(-1)!, a);
  await expect(failed.done).rejects.toMatchObject({ httpStatus: 401 });
  expect(source.isCurrent(old)).toBe(false);
  expect(source.capture()).toBeNull();
  const current = auth.notificationCredentials.capture()!;
  const out = await start(auth.logout);
  expect(source.isCurrent(current)).toBe(false);
  await reply(requests('auth/logout')[0]);
  await out.done;
  expect(source.capture()).toBeNull();
  expect(auth.user).toBeNull();
});

it('retires role changes until authoritative reconciliation and rejects a retained source on unmount', async () => {
  const source = await signedIn(),
    old = source.capture()!;
  await act(async () => auth.setUser({ ...a, role: 'moderator' }));
  expect(source.isCurrent(old)).toBe(false);
  expect(source.capture()).toBeNull();
  await reply(requests('me').at(-1)!, { ...a, role: 'moderator' });
  const next = auth.notificationCredentials.capture()!;
  expect(next).not.toBeNull();
  await view!.unmount();
  expect(source.isCurrent(next)).toBe(false);
  expect(source.capture()).toBeNull();
});

it('requires fresh identity after blur/focus and page restore even for the same user', async () => {
  const source = await signedIn(),
    old = source.capture()!;
  await act(async () => window.dispatchEvent(new Event('blur')));
  expect(source.isCurrent(old)).toBe(false);
  await act(async () => window.dispatchEvent(new Event('focus')));
  expect(source.capture()).toBeNull();
  await reply(requests('me').at(-1)!, a);
  const afterFocus = auth.notificationCredentials.capture()!;
  expect(afterFocus).not.toBe(old);
  await act(async () => window.dispatchEvent(new Event('pagehide')));
  expect(source.isCurrent(afterFocus)).toBe(false);
  await act(async () => window.dispatchEvent(new Event('pageshow')));
  await reply(requests('me').at(-1)!, a);
  expect(auth.notificationCredentials.capture()).not.toBeNull();
  expect(auth.notificationCredentials.capture()).not.toBe(afterFocus);
});

it('permits read-only reconciliation without Web Locks but blocks credential writers', async () => {
  vi.stubGlobal('navigator', {});
  const source = await signedIn();
  expect(auth.user).toEqual(a);
  expect(source.capture()).toBeNull();
  await expect(authApi.login(login)).rejects.toMatchObject({ name: 'SessionCoordinationError' });
  expect(requests('auth/login')).toHaveLength(0);
});

it('fails closed on malformed or inaccessible coordination and does not replace authority from a hint', async () => {
  const source = await signedIn(),
    old = source.capture()!;
  window.localStorage.setItem(key, '{invalid');
  expect(source.isCurrent(old)).toBe(false);
  expect(source.capture()).toBeNull();
  const spy = vi.spyOn(Storage.prototype, 'getItem').mockImplementation(() => {
    throw new Error('denied');
  });
  expect(source.capture()).toBeNull();
  spy.mockRestore();
});

it('serializes two API realms with one Web Lock and does not overlap cookie writers', async () => {
  const source = await signedIn(),
    old = source.capture()!;
  const first = await start(() => authApi.login(login));
  vi.resetModules();
  const peer = await import('../src/lib/api');
  const second = await start(peer.authApi.logout);
  expect(requests('auth/logout')).toHaveLength(0);
  expect(source.isCurrent(old)).toBe(false);
  await reply(requests('auth/login')[0]);
  await first.done;
  expect(requests('auth/logout')).toHaveLength(1);
  await reply(requests('auth/logout')[0]);
  await second.done;
  expect(locks.request.mock.calls.length).toBeGreaterThanOrEqual(2);
});

it('retires before logout-all and preserves its one refresh/retry outside the writer lock', async () => {
  const source = await signedIn(),
    old = source.capture()!;
  const out = await start(authApi.logoutAll);
  expect(source.isCurrent(old)).toBe(false);
  await reply(requests('auth/logout-all')[0], null, 401);
  await reply(requests('auth/refresh-token')[0]);
  expect(requests('auth/logout-all')).toHaveLength(2);
  await reply(requests('auth/logout-all')[1]);
  await out.done;
  expect(source.isCurrent(old)).toBe(false);
});

it('does not grant a scope from an obsolete /me reply across a foreign writer', async () => {
  await mount();
  const source = auth.notificationCredentials;
  const nonce = foreign('changing', undefined, false);
  await reply(requests('me')[0], a);
  expect(source.capture()).toBeNull();
  await act(async () => foreign('settled', nonce));
  await reply(requests('me').at(-1)!, b);
  expect(source.capture()).toBeNull();
  expect(auth.notificationCredentials.capture()).not.toBeNull();
  expect(auth.user?.id).toBe(b.id);
});

it.each(['login', 'logout'] as const)(
  'reconciles the original identity on blocked %s',
  async (action) => {
    const source = await signedIn();
    const old = source.capture()!;
    vi.spyOn(Storage.prototype, 'setItem').mockImplementation(() => {
      throw new Error('denied');
    });
    const next = await start(async () => (action === 'login' ? auth.login(login) : auth.logout()));
    expect(source.isCurrent(old)).toBe(false);
    expect(requests('auth/' + action)).toHaveLength(0);
    await reply(requests('me')[1], a);
    await expect(next.done).rejects.toMatchObject({ name: 'SessionCoordinationError' });
    expect(auth.user).toEqual(a);
    expect(auth.notificationCredentials.capture()).toBeNull();
  },
);

it('passes cancellation to queued reconciliation and starts no identity request after unmount', async () => {
  foreign('changing');
  const pending = deferred<void>();
  locks.request.mockImplementationOnce(() => pending.promise);
  await mount();
  const signal = (locks.request.mock.calls[0][1] as { signal: AbortSignal }).signal;
  expect(signal.aborted).toBe(false);
  expect(requests('me')).toHaveLength(0);
  const source = auth.notificationCredentials;
  await view!.unmount();
  expect(signal.aborted).toBe(true);
  await act(async () => pending.reject(new DOMException('aborted', 'AbortError')));
  expect(requests('me')).toHaveLength(0);
  expect(source.capture()).toBeNull();
});

it('ignores a retained profile setter from the previous owner without changing the new scope', async () => {
  const source = await signedIn();
  const stale = auth.setUser;
  const result = await start(() => auth.login(login));
  await reply(requests('auth/login')[0]);
  await reply(requests('me').at(-1)!, b);
  await result.done;
  expect(source.capture()).toBeNull();
  const currentSource = auth.notificationCredentials;
  const current = currentSource.capture()!;
  await act(async () => stale({ ...a, role: 'moderator' }));
  expect(currentSource.isCurrent(current)).toBe(true);
  expect(source.isCurrent(current)).toBe(false);
  expect(auth.user).toEqual(b);
});

it('does not publish a scope for unsupported or malformed successful identity data', async () => {
  await mount();
  await reply(requests('me')[0], { ...a, role: 'unsupported' });
  expect(auth.notificationCredentials.capture()).toBeNull();
  const next = await start(auth.refresh);
  await reply(requests('me').at(-1)!, {});
  await next.done;
  expect(auth.notificationCredentials.capture()).toBeNull();
});

it('holds a scoped mutation through response headers, then releases before its response body', async () => {
  const source = await signedIn();
  const captured = source.capture()!;
  vi.resetModules();
  const peer = await import('../src/lib/api');
  const request = await start(() =>
    apiRequest('/api/v1/notifications/item/read', {
      method: 'POST',
      credentialScope: () => source.isCurrent(captured),
    }),
  );
  const mutation = requests('notifications/item/read')[0];
  expect(mutation.method).toBe('POST');
  expect(mutation.credential).toBe('original-session');
  const loginResult = await start(() => peer.authApi.login(login));
  expect(requests('auth/login')).toHaveLength(0);

  const body = deferred<string>();
  const response = new Response();
  vi.spyOn(response, 'text').mockReturnValue(body.promise);
  mutation.settled = true;
  await act(async () => mutation.resolve(response));
  expect(requests('auth/login')).toHaveLength(1); // headers released the lock
  browserCredential = 'replacement-session';
  await reply(requests('auth/login')[0]);
  await loginResult.done;
  await act(async () => body.resolve(JSON.stringify({ data: { read: true } })));
  await request.done;
  expect(source.isCurrent(captured)).toBe(false); // stale UI must discard, not undo the mutation
  expect(requests('notifications/item/read')).toHaveLength(1);
});

it('revalidates a queued mutation inside the lock before any credential attachment', async () => {
  const source = await signedIn();
  const captured = source.capture()!;
  vi.resetModules();
  const peer = await import('../src/lib/api');
  const gate = deferred<void>();
  const holder = locks.request('astracode.auth.cookie-writes.v1', () => gate.promise);
  const request = await start(() =>
    apiRequest('/api/v1/notifications/item/read', {
      method: 'POST',
      credentialScope: () => source.isCurrent(captured),
    }),
  );
  const loginResult = await start(() => peer.authApi.login(login));
  expect(requests('notifications/item/read')).toHaveLength(0);
  expect(requests('auth/login')).toHaveLength(0);
  await act(async () => gate.resolve());
  await holder;
  await expect(request.done).rejects.toMatchObject({ name: 'AbortError' });
  expect(requests('notifications/item/read')).toHaveLength(0);
  browserCredential = 'replacement-session';
  await reply(requests('auth/login')[0]);
  await loginResult.done;
  expect(requests('auth/refresh-token')).toHaveLength(0);
});

it('does not refresh a replacement session when scoped 401 admission waits behind another realm', async () => {
  const source = await signedIn();
  const captured = source.capture()!;
  vi.resetModules();
  const peer = await import('../src/lib/api');
  const request = await start(() =>
    apiRequest('/api/v1/notifications', { credentialScope: () => source.isCurrent(captured) }),
  );
  const gate = deferred<void>();
  const holder = locks.request('astracode.auth.cookie-writes.v1', () => gate.promise);
  await reply(requests('notifications')[0], null, 401);
  expect(requests('auth/refresh-token')).toHaveLength(0);
  const loginResult = await start(() => peer.authApi.login(login));
  await act(async () => gate.resolve());
  await holder;
  await expect(request.done).rejects.toMatchObject({ httpStatus: 401 });
  expect(requests('auth/refresh-token')).toHaveLength(0);
  browserCredential = 'replacement-session';
  await reply(requests('auth/login')[0]);
  await loginResult.done;
  expect(requests('notifications')).toHaveLength(1);
});

it('cancels queued scoped admission without dispatch or premature release of an existing holder', async () => {
  const source = await signedIn();
  const captured = source.capture()!;
  vi.resetModules();
  const peer = await import('../src/lib/api');
  const gate = deferred<void>();
  const holder = locks.request('astracode.auth.cookie-writes.v1', () => gate.promise);
  const controller = new AbortController();
  const request = await start(() =>
    apiRequest('/api/v1/notifications/item/read', {
      method: 'POST',
      credentialScope: () => source.isCurrent(captured),
      signal: controller.signal,
    }),
  );
  await act(async () => controller.abort());
  await expect(request.done).rejects.toMatchObject({ name: 'AbortError' });
  const loginResult = await start(() => peer.authApi.login(login));
  expect(requests('auth/login')).toHaveLength(0);
  await act(async () => gate.resolve());
  await holder;
  await reply(requests('auth/login')[0]);
  await loginResult.done;
  expect(requests('notifications/item/read')).toHaveLength(0);
  expect(requests('auth/refresh-token')).toHaveLength(0);
});

it('joins fetch cancellation before releasing a scoped mutation to the next cookie writer', async () => {
  const source = await signedIn();
  const captured = source.capture()!;
  vi.resetModules();
  const peer = await import('../src/lib/api');
  const controller = new AbortController();
  const request = await start(() =>
    apiRequest('/api/v1/notifications/item/read', {
      method: 'POST',
      signal: controller.signal,
      credentialScope: () => source.isCurrent(captured),
    }),
  );
  const mutation = requests('notifications/item/read')[0];
  const loginResult = await start(() => peer.authApi.login(login));
  expect(requests('auth/login')).toHaveLength(0);
  await act(async () => controller.abort());
  await expect(request.done).rejects.toMatchObject({ name: 'AbortError' });
  expect(mutation.signal!.aborted).toBe(true);
  expect(mutation.settled).toBe(true);
  expect(requests('auth/login')).toHaveLength(1);
  await reply(requests('auth/login')[0]);
  await loginResult.done;
  expect(requests('notifications/item/read')).toHaveLength(1);
  expect(requests('auth/refresh-token')).toHaveLength(0);
  // Cancellation never claims rollback of an already-dispatched server mutation.
});

it('bounds queued scoped requests to ten seconds and leaves no timeout after completion', async () => {
  const source = await signedIn();
  const captured = source.capture()!;
  const gate = deferred<void>();
  const holder = locks.request('astracode.auth.cookie-writes.v1', () => gate.promise);
  const request = await start(() =>
    apiRequest('/api/v1/notifications', { credentialScope: () => source.isCurrent(captured) }),
  );
  await act(async () => vi.advanceTimersByTimeAsync(10_000));
  await expect(request.done).rejects.toMatchObject({ name: 'AbortError' });
  expect(requests('notifications')).toHaveLength(0);
  expect(vi.getTimerCount()).toBe(0);
  await act(async () => gate.resolve());
  await holder;
});

it('bounds an admitted scoped fetch and releases the writer lock after fetch rejects cancellation', async () => {
  const source = await signedIn();
  const captured = source.capture()!;
  const request = await start(() =>
    apiRequest('/api/v1/notifications', { credentialScope: () => source.isCurrent(captured) }),
  );
  const record = requests('notifications')[0];
  await act(async () => vi.advanceTimersByTimeAsync(10_000));
  await expect(request.done).rejects.toMatchObject({ name: 'AbortError' });
  expect(record.settled).toBe(true);
  expect(record.signal!.aborted).toBe(true);
  await locks.request('astracode.auth.cookie-writes.v1', () => {});
  expect(vi.getTimerCount()).toBe(0);
  expect(requests('auth/refresh-token')).toHaveLength(0);
});

it('cancels delayed scoped refresh admission without refreshing or releasing the previous lock holder', async () => {
  const source = await signedIn();
  const captured = source.capture()!;
  const controller = new AbortController();
  const request = await start(() =>
    apiRequest('/api/v1/notifications', {
      signal: controller.signal,
      credentialScope: () => source.isCurrent(captured),
    }),
  );
  const gate = deferred<void>();
  const holder = locks.request('astracode.auth.cookie-writes.v1', () => gate.promise);
  await reply(requests('notifications')[0], null, 401);
  await act(async () => controller.abort());
  await expect(request.done).rejects.toMatchObject({ name: 'AbortError' });
  expect(requests('auth/refresh-token')).toHaveLength(0);
  let nextAcquired = false;
  const next = locks.request('astracode.auth.cookie-writes.v1', () => {
    nextAcquired = true;
  });
  expect(nextAcquired).toBe(false);
  await act(async () => gate.resolve());
  await holder;
  await next;
  expect(requests('notifications')).toHaveLength(1);
});

it('keeps the originating cancellation linked through an admitted refresh without replay', async () => {
  const source = await signedIn();
  const captured = source.capture()!;
  const controller = new AbortController();
  const request = await start(() =>
    apiRequest('/api/v1/notifications', {
      signal: controller.signal,
      credentialScope: () => source.isCurrent(captured),
    }),
  );
  await reply(requests('notifications')[0], null, 401);
  const refresh = requests('auth/refresh-token')[0];
  expect(source.isCurrent(captured)).toBe(false);
  await act(async () => controller.abort());
  await expect(request.done).rejects.toMatchObject({ name: 'AbortError' });
  expect(refresh.settled).toBe(true);
  expect(refresh.signal!.aborted).toBe(true);
  await locks.request('astracode.auth.cookie-writes.v1', () => {});
  expect(requests('notifications')).toHaveLength(1);
  expect(requests('auth/refresh-token')).toHaveLength(1);
});

it('preserves ordinary 401 refresh/retry deduplication when a pending scoped refresh is cancelled', async () => {
  const source = await signedIn();
  const captured = source.capture()!;
  const controller = new AbortController();
  const scoped = await start(() =>
    apiRequest('/api/v1/notifications', {
      signal: controller.signal,
      credentialScope: () => source.isCurrent(captured),
    }),
  );
  await reply(requests('notifications')[0], null, 401);
  const scopedRefresh = requests('auth/refresh-token')[0];
  expect(scopedRefresh.settled).toBe(false);

  const ordinary = await start(() => apiRequest('/api/v1/problems'));
  const sameWave = await start(() => apiRequest('/api/v1/tags'));
  await reply(requests('problems')[0], null, 401);
  await reply(requests('tags')[0], null, 401);
  expect(requests('auth/refresh-token')).toHaveLength(1); // ordinary writer waits for the lock
  await act(async () => controller.abort());
  await expect(scoped.done).rejects.toMatchObject({ name: 'AbortError' });
  expect(scopedRefresh.signal!.aborted).toBe(true);
  expect(scopedRefresh.settled).toBe(true);

  expect(requests('auth/refresh-token')).toHaveLength(2);
  const ordinaryRefresh = requests('auth/refresh-token')[1];
  expect(ordinaryRefresh.signal).toBeUndefined(); // not owned by the scoped controller
  await reply(ordinaryRefresh);
  expect(requests('problems')).toHaveLength(2);
  expect(requests('tags')).toHaveLength(2);
  await reply(requests('problems')[1], { items: ['ordinary'] });
  await reply(requests('tags')[1], { items: ['same-wave'] });
  await expect(ordinary.done).resolves.toEqual({ items: ['ordinary'] });
  await expect(sameWave.done).resolves.toEqual({ items: ['same-wave'] });
  expect(requests('auth/refresh-token')).toHaveLength(2); // one ordinary wave, not one per caller
  expect(requests('notifications')).toHaveLength(1);
});

it('rejects scoped Auth operations rather than nesting a cookie writer inside its own lock', async () => {
  const source = await signedIn();
  const captured = source.capture()!;
  await expect(
    apiRequest('/api/v1/auth/logout-all', {
      method: 'POST',
      credentialScope: () => source.isCurrent(captured),
    }),
  ).rejects.toBeInstanceOf(TypeError);
  expect(requests('auth/logout-all')).toHaveLength(0);
  expect(source.isCurrent(captured)).toBe(true);
});

it('blocks a peer with asymmetric marker denial before any session mutation', async () => {
  const source = await signedIn();
  const captured = source.capture()!;
  const settledMarker = window.localStorage.getItem(key);
  vi.resetModules();
  const peer = await import('../src/lib/api');
  vi.spyOn(Storage.prototype, 'setItem').mockImplementation(() => {
    throw new Error('writer-only storage denial');
  });
  const change = {
    current_password: 'synthetic',
    new_password: 'synthetic-new',
    confirm_password: 'synthetic-new',
  };
  const writes = [
    () => peer.authApi.login(login),
    peer.authApi.logout,
    peer.authApi.logoutAll,
    () => peer.authApi.changePassword(change),
    () => peer.authApi.resetPassword({ ...change, token: 'synthetic' }),
    () => peer.authApi.mockCheckout('fixture'),
    () => peer.apiRequest('/api/v1/auth/login?source=website', { method: 'POST' }),
    () => peer.apiRequest('/api/v1/auth/refresh-token', { method: 'POST' }),
    () => peer.apiRequest('/api/v1/me/membership/checkout', { method: 'POST' }),
  ];
  for (const write of writes) {
    await expect(write()).rejects.toMatchObject({ name: 'SessionCoordinationError' });
  }
  const ordinary = await start(() => peer.apiRequest('/api/v1/me'));
  await reply(requests('me')[1], null, 401);
  await expect(ordinary.done).rejects.toMatchObject({ httpStatus: 401 });
  expect(calls.map(({ path }) => path)).toEqual(['/api/v1/me', '/api/v1/me']);
  expect(peer.authCredentialLifecycle.snapshot().coordinated).toBe(false);
  expect(window.localStorage.getItem(key)).toBe(settledMarker);
  expect(source.isCurrent(captured)).toBe(true);
  const guarded = await start(() =>
    apiRequest('/api/v1/notifications', { credentialScope: () => source.isCurrent(captured) }),
  );
  expect(requests('notifications')[0].credential).toBe('original-session');
  await reply(requests('notifications')[0]);
  await guarded.done;
});

it.each(['lock', 'denied', 'silent'] as const)(
  'never falls back to dispatch when locked admission fails via %s',
  async (failure) => {
    const source = await signedIn();
    const original = source.capture()!;
    vi.resetModules();
    const peer = await import('../src/lib/api');
    if (failure === 'lock') locks.request.mockRejectedValueOnce(new Error('denied'));
    else {
      const set = Storage.prototype.setItem;
      let writes = 0;
      vi.spyOn(Storage.prototype, 'setItem').mockImplementation(function (
        this: Storage,
        name,
        value,
      ) {
        if (++writes === 1) return set.call(this, name, value);
        if (failure === 'denied') throw new Error('denied');
      });
    }
    const change = await start(() => peer.authApi.login(login));
    expect(requests('auth/login')).toHaveLength(0);
    await expect(change.done).rejects.toMatchObject({ name: 'SessionCoordinationError' });
    expect(source.isCurrent(original)).toBe(false);
  },
);

it('refuses scoped 401 refresh when the writer cannot publish its own changing marker', async () => {
  const source = await signedIn();
  const captured = source.capture()!;
  const call = await start(() =>
    apiRequest('/api/v1/notifications', { credentialScope: () => source.isCurrent(captured) }),
  );
  vi.spyOn(Storage.prototype, 'setItem').mockImplementation(() => {
    throw new Error('denied');
  });
  await reply(requests('notifications')[0], null, 401);
  expect(requests('auth/refresh-token')).toHaveLength(0);
  await expect(call.done).rejects.toMatchObject({ httpStatus: 401 });
  expect(requests('notifications')).toHaveLength(1);
  expect(source.isCurrent(captured)).toBe(false);
});

it('keeps readers retired after failed settlement and recovers via locked reconciliation without replay', async () => {
  const source = await signedIn();
  const old = source.capture()!;
  vi.resetModules();
  const peer = await import('../src/lib/api');
  const result = await start(() => peer.authApi.login(login));
  const denied = vi.spyOn(Storage.prototype, 'setItem').mockImplementation(() => {
    throw new Error('denied');
  });
  browserCredential = 'replacement-session';
  await reply(requests('auth/login')[0]);
  await result.done;
  expect(JSON.parse(window.localStorage.getItem(key)!).phase).toBe('changing');
  expect(source.isCurrent(old)).toBe(false);
  denied.mockRestore();
  const fresh = await start(auth.refresh);
  await reply(requests('me').at(-1)!, b);
  await fresh.done;
  expect(auth.user).toEqual(b);
  expect(auth.notificationCredentials.capture()).not.toBeNull();
  expect(source.isCurrent(old)).toBe(false);
  expect(requests('auth/login')).toHaveLength(1);
});

it('A04-AUTH-R01 retires all subscribers during simultaneous401s without cancelling the admitted refresh', async () => {
  const source = await signedIn(),
    old = source.capture()!;
  const boundaries = [new CredentialScopeInvalidation(), new CredentialScopeInvalidation()];
  const cleared = [false, false];
  const off = boundaries.map((boundary, i) =>
    source.subscribe(() => {
      if (!source.isCurrent(old)) {
        cleared[i] = true;
        boundary.invalidate();
      }
    }),
  );
  try {
    const first = await start(() =>
      apiRequest('/api/v1/notifications', {
        credentialScope: () => source.isCurrent(old),
        credentialInvalidation: boundaries[0],
      }),
    );
    const second = await start(() =>
      apiRequest('/api/v1/notifications/unread-count', {
        credentialScope: () => source.isCurrent(old),
        credentialInvalidation: boundaries[1],
      }),
    );
    await reply(requests('notifications')[0], null, 401);
    await reply(requests('notifications/unread-count')[0], null, 401);
    expect(cleared).toEqual([true, true]);
    expect(requests('auth/refresh-token')).toHaveLength(1);
    const refresh = requests('auth/refresh-token')[0];
    expect(refresh.signal!.aborted).toBe(false);
    expect(refresh.settled).toBe(false);
    await reply(refresh);
    await expect(first.done).rejects.toMatchObject({ name: 'AbortError' });
    await expect(second.done).rejects.toMatchObject({ name: 'AbortError' });
    expect(requests('notifications')).toHaveLength(1);
    expect(requests('notifications/unread-count')).toHaveLength(1);
    await reply(requests('me').at(-1)!, a);
    expect(auth.notificationCredentials.capture()).not.toBeNull();
    expect(auth.notificationCredentials.capture()).not.toBe(old);
  } finally {
    off.forEach((unsubscribe) => unsubscribe());
  }
});

it.each(['account-switch', 'role-change', 'logout'] as const)(
  'A04-AUTH-R01 serializes concurrent %s after admitted refresh without stale replay',
  async (change) => {
    const source = await signedIn(),
      old = source.capture()!;
    const invalidation = new CredentialScopeInvalidation();
    const off = source.subscribe(() => {
      if (!source.isCurrent(old)) invalidation.invalidate();
    });
    try {
      const scoped = await start(() =>
        apiRequest('/api/v1/notifications', {
          credentialScope: () => source.isCurrent(old),
          credentialInvalidation: invalidation,
        }),
      );
      await reply(requests('notifications')[0], null, 401);
      const refresh = requests('auth/refresh-token')[0];
      const changing = await start<unknown>(() =>
        change === 'logout' ? auth.logout() : auth.login(login),
      );
      expect(requests('auth/login')).toHaveLength(0);
      expect(requests('auth/logout')).toHaveLength(0);
      expect(source.isCurrent(old)).toBe(false);
      expect(refresh.signal!.aborted).toBe(false);
      await reply(refresh);
      await expect(scoped.done).rejects.toMatchObject({ name: 'AbortError' });
      if (change === 'logout') {
        await reply(requests('auth/logout')[0]);
        await changing.done;
        expect(auth.user).toBeNull();
        expect(auth.notificationCredentials.capture()).toBeNull();
      } else {
        const nextUser = change === 'role-change' ? { ...a, role: 'moderator' } : b;
        browserCredential = 'replacement-session';
        await reply(requests('auth/login')[0]);
        expect(auth.notificationCredentials.capture()).toBeNull();
        await reply(requests('me').at(-1)!, nextUser);
        await changing.done;
        expect(auth.user).toEqual(nextUser);
        expect(auth.notificationCredentials.capture()).not.toBeNull();
        expect(auth.notificationCredentials.capture()).not.toBe(old);
      }
      expect(requests('notifications')).toHaveLength(1);
      expect(requests('auth/refresh-token')).toHaveLength(1);
    } finally {
      off();
    }
  },
);

it('A04-AUTH-R01 coordinates a foreign realm writer with the typed invalidation boundary', async () => {
  const source = await signedIn(),
    old = source.capture()!;
  const invalidation = new CredentialScopeInvalidation();
  const off = source.subscribe(() => {
    if (!source.isCurrent(old)) invalidation.invalidate();
  });
  vi.resetModules();
  const peer = await import('../src/lib/api');
  try {
    const scoped = await start(() =>
      apiRequest('/api/v1/notifications', {
        credentialScope: () => source.isCurrent(old),
        credentialInvalidation: invalidation,
      }),
    );
    await reply(requests('notifications')[0], null, 401);
    const refresh = requests('auth/refresh-token')[0];
    const transition = await start(() => peer.authApi.login(login));
    expect(requests('auth/login')).toHaveLength(0);
    expect(source.isCurrent(old)).toBe(false);
    expect(refresh.signal!.aborted).toBe(false);
    await reply(refresh);
    await expect(scoped.done).rejects.toMatchObject({ name: 'AbortError' });
    browserCredential = 'foreign-session';
    await reply(requests('auth/login')[0]);
    await transition.done;
    expect(source.isCurrent(old)).toBe(false);
    // A lifecycle reconciliation must observe the authoritative replacement identity.
    await act(async () => window.dispatchEvent(new Event('focus')));
    await reply(requests('me').at(-1)!, b);
    expect(auth.user).toEqual(b);
    expect(auth.notificationCredentials.capture()).not.toBe(old);
    expect(requests('notifications')).toHaveLength(1);
  } finally {
    off();
  }
});

it('A04-AUTH-R01 rejects a retired queued401 before refresh admission', async () => {
  const source = await signedIn(),
    old = source.capture()!;
  const invalidation = new CredentialScopeInvalidation();
  const off = source.subscribe(() => {
    if (!source.isCurrent(old)) invalidation.invalidate();
  });
  try {
    const scoped = await start(() =>
      apiRequest('/api/v1/notifications', {
        credentialScope: () => source.isCurrent(old),
        credentialInvalidation: invalidation,
      }),
    );
    const gate = deferred<void>();
    const holder = locks.request('astracode.auth.cookie-writes.v1', () => gate.promise);
    await reply(requests('notifications')[0], null, 401);
    await act(async () => foreign('changing'));
    await expect(scoped.done).rejects.toMatchObject({ name: 'AbortError' });
    expect(requests('auth/refresh-token')).toHaveLength(0);
    await act(async () => gate.resolve());
    await holder;
    expect(requests('auth/refresh-token')).toHaveLength(0);
  } finally {
    off();
  }
});

it.each(['explicit caller', 'deadline'] as const)(
  'A04-AUTH-R01 preserves %s cancellation after own scope retirement',
  async (cancellation) => {
    const source = await signedIn(),
      old = source.capture()!;
    const invalidation = new CredentialScopeInvalidation();
    const controller = new AbortController();
    const scheduled = vi.spyOn(globalThis, 'setTimeout');
    const cleared = vi.spyOn(globalThis, 'clearTimeout');
    const remove = vi.spyOn(invalidation.signal, 'removeEventListener');
    const off = source.subscribe(() => {
      if (!source.isCurrent(old)) invalidation.invalidate();
    });
    try {
      const scoped = await start(() =>
        apiRequest('/api/v1/notifications', {
          signal: controller.signal,
          credentialScope: () => source.isCurrent(old),
          credentialInvalidation: invalidation,
        }),
      );
      await reply(requests('notifications')[0], null, 401);
      const refresh = requests('auth/refresh-token')[0];
      const deadlineAt = scheduled.mock.calls.findIndex(([, delay]) => delay === 10_000);
      expect(deadlineAt).toBeGreaterThanOrEqual(0);
      const deadlineHandle = scheduled.mock.results[deadlineAt].value;
      expect(invalidation.signal.aborted).toBe(true);
      expect(refresh.signal!.aborted).toBe(false);
      if (cancellation === 'deadline') await act(async () => vi.advanceTimersByTimeAsync(10_000));
      else await act(async () => controller.abort());
      await expect(scoped.done).rejects.toMatchObject({ name: 'AbortError' });
      expect(refresh.signal!.aborted).toBe(true);
      expect(refresh.settled).toBe(true);
      await locks.request('astracode.auth.cookie-writes.v1', () => {});
      expect(remove).toHaveBeenCalledWith('abort', expect.any(Function));
      expect(cleared).toHaveBeenCalledWith(deadlineHandle);
      // Flush React's zero-delay work scheduled within the deadline callback.
      await act(async () => vi.advanceTimersByTimeAsync(1));
      expect(vi.getTimerCount()).toBe(0);
      expect(requests('notifications')).toHaveLength(1);
    } finally {
      off();
    }
  },
);

it('A04-AUTH-R01 preserves hard effect-unmount cancellation after retirement', async () => {
  const controller = new AbortController();
  function WithCleanup() {
    auth = useAuth();
    useEffect(() => () => controller.abort(), []);
    return null;
  }
  view = await renderReact(createElement(AuthProvider, null, createElement(WithCleanup)));
  await reply(requests('me')[0], a);
  const source = auth.notificationCredentials,
    old = source.capture()!;
  const invalidation = new CredentialScopeInvalidation();
  const off = source.subscribe(() => {
    if (!source.isCurrent(old)) invalidation.invalidate();
  });
  const scoped = await start(() =>
    apiRequest('/api/v1/notifications', {
      signal: controller.signal,
      credentialScope: () => source.isCurrent(old),
      credentialInvalidation: invalidation,
    }),
  );
  await reply(requests('notifications')[0], null, 401);
  const refresh = requests('auth/refresh-token')[0];
  expect(refresh.signal!.aborted).toBe(false);
  await view!.unmount();
  await expect(scoped.done).rejects.toMatchObject({ name: 'AbortError' });
  expect(controller.signal.aborted).toBe(true);
  expect(refresh.signal!.aborted).toBe(true);
  expect(source.capture()).toBeNull();
  await act(async () => vi.advanceTimersByTimeAsync(0));
  expect(vi.getTimerCount()).toBe(0);
  off();
});

it('A04-AUTH-R01 failed refresh never restores old scope or replays business work', async () => {
  const source = await signedIn(),
    old = source.capture()!;
  const invalidation = new CredentialScopeInvalidation();
  const off = source.subscribe(() => {
    if (!source.isCurrent(old)) invalidation.invalidate();
  });
  try {
    const scoped = await start(() =>
      apiRequest('/api/v1/notifications', {
        credentialScope: () => source.isCurrent(old),
        credentialInvalidation: invalidation,
      }),
    );
    await reply(requests('notifications')[0], null, 401);
    await reply(requests('auth/refresh-token')[0], null, 500);
    await expect(scoped.done).rejects.toMatchObject({ name: 'AbortError' });
    expect(source.capture()).toBeNull();
    await reply(requests('me').at(-1)!, null, 503);
    expect(auth.user).toBeNull();
    expect(auth.notificationCredentials.capture()).toBeNull();
    expect(requests('notifications')).toHaveLength(1);
    expect(requests('auth/refresh-token')).toHaveLength(1);
  } finally {
    off();
  }
});

it('A04-AUTH-R01 invalidation cannot be used to bypass the scoped admission contract', async () => {
  await expect(
    apiRequest('/api/v1/auth/refresh-token', {
      credentialInvalidation: new CredentialScopeInvalidation(),
    }),
  ).rejects.toBeInstanceOf(TypeError);
  expect(calls).toHaveLength(0);
});
