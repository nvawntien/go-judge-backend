// @vitest-environment jsdom

import { act, createElement, type ReactNode } from 'react';
import { afterEach, beforeEach, expect, it, vi, type Mock } from 'vitest';
import { AuthProvider, useAuth } from '../src/components/AuthProvider';
import { Header } from '../src/components/Header';
import type { Me } from '../src/lib/types';
import { deferred, renderReact } from './helpers/react-dom';

// AuthProvider, notificationCredentials, Header, membershipApi.me and apiRequest are real.
// Only unrelated shell dependencies and HTTP/Web Locks transport are doubled.
vi.mock('next/navigation', () => ({
  useRouter: () => ({ push: vi.fn(), replace: vi.fn() }),
  usePathname: () => '/library',
}));
vi.mock('next/link', () => ({
  default: ({
    href,
    children,
    ...rest
  }: {
    href: string;
    children: ReactNode;
    [key: string]: unknown;
  }) => createElement('a', { href, ...rest }, children),
}));
vi.mock('@/components/ThemeProvider', () => ({
  useTheme: () => ({ resolved: 'dark', toggle: vi.fn() }),
}));
vi.mock('@/components/ToastProvider', () => ({
  useToast: () => ({ showToast: vi.fn() }),
}));

const CREDENTIAL_KEY = 'astracode.auth.credential-epoch.v1';
const learner: Me = {
  id: '11111111-1111-4111-8111-111111111111',
  full_name: 'Minh Nguyen',
  username: 'minh.dsa',
  email: 'minh@astracode.local',
  role: 'user',
  rating: 1840,
  is_active: true,
  created_at: '2026-12-01T00:00:00Z',
  updated_at: '2026-12-01T00:00:00Z',
};

type Call = ReturnType<typeof deferred<Response>> & {
  path: string;
  method: string;
  signal?: AbortSignal;
  settled: boolean;
};

type LockRequest = (
  name: string,
  optionsOrRun: { signal?: AbortSignal } | (() => unknown),
  callback?: () => unknown,
) => Promise<unknown>;

let calls: Call[] = [];
let auth!: ReturnType<typeof useAuth>;
let view: Awaited<ReturnType<typeof renderReact>> | undefined;
let lockTail: Promise<unknown>;
let locks: { request: Mock<LockRequest> };

function AuthProbe({ showHeader }: { showHeader: boolean }) {
  auth = useAuth();
  return showHeader ? createElement(Header, {}) : null;
}

const requests = (path: string) => calls.filter((c) => c.path === '/api/v1/' + path);

async function reply(call: Call, body: unknown = null, status = 200) {
  call.settled = true;
  await act(async () =>
    call.resolve(
      Response.json(
        {
          status: status >= 200 && status < 300 ? 'success' : 'error',
          code: status * 100,
          data: body,
        },
        { status },
      ),
    ),
  );
}

beforeEach(() => {
  vi.stubGlobal('IS_REACT_ACT_ENVIRONMENT', true);
  vi.useFakeTimers({ toFake: ['setTimeout', 'clearTimeout'] });
  const native = (globalThis as typeof globalThis & { jsdom: { window: Window } }).jsdom.window;
  vi.stubGlobal('localStorage', native.localStorage);
  window.localStorage.clear();
  vi.spyOn(document, 'visibilityState', 'get').mockReturnValue('visible');
  vi.spyOn(document, 'hasFocus').mockReturnValue(true);
  Object.defineProperty(window, 'innerWidth', { value: 1440, configurable: true });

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
  vi.stubGlobal(
    'fetch',
    vi.fn((url: string, options?: RequestInit) => {
      const call: Call = {
        ...deferred<Response>(),
        path: new URL(url, 'http://localhost').pathname,
        method: options?.method ?? 'GET',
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
    for (const c of calls) {
      if (!c.settled) {
        c.settled = true;
        c.resolve(Response.json({}, { status: 503 }));
      }
    }
  });
  await vi.advanceTimersByTimeAsync(0);
  vi.useRealTimers();
  vi.restoreAllMocks();
  vi.unstubAllGlobals();
});

function profileButton() {
  return [...view!.container.querySelectorAll<HTMLButtonElement>('button')].find((btn) =>
    (btn.getAttribute('aria-label') ?? '').startsWith('Account menu for '),
  );
}

it('preserves an admitted refresh when Header membership returns 401 and reloads cleanly under the refreshed scope (A04-AUTH-R01)', async () => {
  view = await renderReact(
    createElement(AuthProvider, null, createElement(AuthProbe, { showHeader: true })),
  );

  // Reconcile initial signed-in session.
  await reply(requests('me')[0], learner);
  const oldToken = auth.notificationCredentials.capture();
  expect(oldToken).not.toBeNull();

  // Header starts one scoped /api/v1/me/membership request.
  expect(requests('me/membership')).toHaveLength(1);

  // Return 401 from /api/v1/me/membership -> enters scoped cookie refresh and retires oldToken.
  await reply(requests('me/membership')[0], null, 401);
  expect(auth.notificationCredentials.isCurrent(oldToken!)).toBe(false);

  // Admitted /api/v1/auth/refresh-token MUST NOT be aborted by Header's scope-retirement cleanup.
  const refresh = requests('auth/refresh-token')[0];
  expect(refresh).toBeDefined();
  expect(refresh.signal?.aborted).toBe(false);
  expect(refresh.settled).toBe(false);

  // Complete refresh; old membership read must not replay under the retired scope.
  await reply(refresh, null, 200);
  expect(requests('me/membership')).toHaveLength(1);

  // AuthProvider reconciles /api/v1/me and establishes a fresh credential scope.
  await reply(requests('me').at(-1)!, learner);
  const freshToken = auth.notificationCredentials.capture();
  expect(freshToken).not.toBeNull();
  expect(freshToken).not.toBe(oldToken);

  // Header issues a fresh membership read under freshToken and renders the Premium badge.
  expect(requests('me/membership')).toHaveLength(2);
  const future = new Date(Date.now() + 86_400_000).toISOString();
  await reply(requests('me/membership')[1], {
    user_id: learner.id,
    active: true,
    premium_until: future,
  });
  expect(profileButton()?.textContent).toContain('Premium');
});

it('reuses WeakMap-cached membership across full Header unmount/remount within the same scope, suppresses on retirement, and aborts in-flight read on genuine unmount', async () => {
  view = await renderReact(
    createElement(AuthProvider, null, createElement(AuthProbe, { showHeader: true })),
  );
  await reply(requests('me')[0], learner);
  expect(requests('me/membership')).toHaveLength(1);

  const future = new Date(Date.now() + 86_400_000).toISOString();
  await reply(requests('me/membership')[0], {
    user_id: learner.id,
    active: true,
    premium_until: future,
  });
  expect(profileButton()?.textContent).toContain('Premium');

  // Fully unmount Header while keeping AuthProvider & credential scope alive.
  await view.rerender(
    createElement(AuthProvider, null, createElement(AuthProbe, { showHeader: false })),
  );
  expect(profileButton()).toBeUndefined();

  // Remount a fresh Header instance under the same active credential scope:
  // WeakMap retrieval renders Premium immediately without issuing a second network request.
  await view.rerender(
    createElement(AuthProvider, null, createElement(AuthProbe, { showHeader: true })),
  );
  expect(profileButton()?.textContent).toContain('Premium');
  expect(requests('me/membership')).toHaveLength(1);

  // Foreign storage retirement suppresses the badge immediately.
  const changing = JSON.stringify({ nonce: 'foreign-epoch', phase: 'changing' });
  await act(async () => {
    window.localStorage.setItem(CREDENTIAL_KEY, changing);
    window.dispatchEvent(new StorageEvent('storage', { key: CREDENTIAL_KEY, newValue: changing }));
  });
  expect(profileButton()?.textContent).not.toContain('Premium');

  // Settle a new credential epoch and refresh session -> Header starts a new membership read;
  // unmounting Header while that read is in flight aborts its caller signal.
  const settled = JSON.stringify({ nonce: 'foreign-epoch', phase: 'settled' });
  await act(async () => {
    window.localStorage.setItem(CREDENTIAL_KEY, settled);
    window.dispatchEvent(new StorageEvent('storage', { key: CREDENTIAL_KEY, newValue: settled }));
    void auth.refresh();
  });
  await reply(requests('me').at(-1)!, learner);
  expect(requests('me/membership')).toHaveLength(2);
  const inFlight = requests('me/membership')[1];
  expect(inFlight.signal?.aborted).toBe(false);

  await view.rerender(
    createElement(AuthProvider, null, createElement(AuthProbe, { showHeader: false })),
  );
  expect(inFlight.signal?.aborted).toBe(true);
});
