// @vitest-environment jsdom

import { act, createElement, Fragment, type ReactNode } from 'react';
import { afterEach, beforeEach, expect, it, vi } from 'vitest';
import { AuthProvider, useAuth } from '../src/components/AuthProvider';
import { AppShell } from '../src/components/AppShell';
import type { Me } from '../src/lib/types';
import { TestEventSource } from './helpers/event-source';
import { deferred, renderReact } from './helpers/react-dom';

// AuthProvider, notificationCredentials, runtime, REST and stream clients are real.
// Only unrelated shell dependencies and HTTP/EventSource delivery are doubled.
vi.mock('next/navigation', () => ({
  useRouter: () => ({ push: vi.fn() }),
  usePathname: () => '/problems',
}));
vi.mock('next/link', () => ({
  default: ({ children, ...props }: { children: ReactNode; href: string }) =>
    createElement('a', props, children),
}));
vi.mock('@/components/ThemeProvider', () => ({
  useTheme: () => ({ resolved: 'dark', toggle: vi.fn() }),
}));
vi.mock('@/components/ToastProvider', () => ({ useToast: () => ({ showToast: vi.fn() }) }));

const id = '11111111-1111-4111-8111-111111111111';
const user = {
  id: '44444444-4444-4444-8444-444444444444',
  username: 'fixture-user',
  full_name: 'Fixture User',
  role: 'user',
} as Me;
let currentUser: Me | null;
let auth: ReturnType<typeof useAuth>;
let view: Awaited<ReturnType<typeof renderReact>> | undefined;
let calls: string[];
let items: Record<string, unknown>[];
let version: string;
let status: number;
let tickets: number;
let delayedList: Promise<Response> | null;
let delayedLogin: Promise<Response> | null;

function reply(data: unknown, httpStatus = 200) {
  return Response.json(
    {
      status: httpStatus === 200 ? 'success' : 'error',
      code: httpStatus === 200 ? 20000 : httpStatus * 100,
      msg: 'private-dependency-text',
      data,
    },
    { status: httpStatus },
  );
}

function snapshot() {
  return {
    items,
    page: 1,
    limit: 20,
    total: items.length,
    total_pages: items.length ? 1 : 0,
    version,
    unread_count: items.length,
  };
}

function rejectedNotice() {
  return {
    id,
    kind: 'moderation_rejected',
    occurred_at: '2026-12-10T01:00:00Z',
    created_at: '2026-12-10T01:00:01Z',
    read_at: null,
    reason_category: 'quality',
    reference: {
      content_kind: 'problem',
      subject: '9007199254740993',
      review_id: '22222222-2222-4222-8222-222222222222',
      decision_id: '33333333-3333-4333-8333-333333333333',
    },
    // Deliberately outside the frozen public projection; must never reach the view.
    comment: 'private-historical-comment',
    detail_url: '/api/v1/content-reviews/guessed/decisions/guessed',
  };
}

function ObserveAuth() {
  auth = useAuth();
  return null;
}

async function mount(enabled?: boolean) {
  view = await renderReact(
    createElement(
      AuthProvider,
      null,
      createElement(
        Fragment,
        null,
        createElement(ObserveAuth),
        createElement(
          AppShell,
          { notificationRuntime: { enabled } },
          createElement('p', null, 'Page'),
        ),
      ),
    ),
  );
}

function badge() {
  return [...view!.container.querySelectorAll<HTMLButtonElement>('button')].find((button) =>
    /^Notifications(?: \([0-9]+ unread\))?$/.test(button.getAttribute('aria-label') ?? ''),
  )!;
}

function emit(stream: TestEventSource, nextVersion: string, count?: number) {
  stream.dispatchEvent(
    new MessageEvent(count === undefined ? 'notification.changed' : 'notification.snapshot', {
      data: JSON.stringify(
        count === undefined
          ? { version: nextVersion }
          : { version: nextVersion, unread_count: count },
      ),
      lastEventId: nextVersion,
    }),
  );
}

beforeEach(() => {
  vi.stubGlobal('IS_REACT_ACT_ENVIRONMENT', true);
  vi.useFakeTimers({ toFake: ['setTimeout', 'clearTimeout'] });
  vi.spyOn(document, 'visibilityState', 'get').mockReturnValue('visible');
  vi.spyOn(document, 'hasFocus').mockReturnValue(true);
  window.localStorage.clear();
  window.localStorage.setItem(
    'astracode.auth.credential-epoch.v1',
    JSON.stringify({ nonce: crypto.randomUUID(), phase: 'settled' }),
  );
  vi.stubGlobal('localStorage', window.localStorage);
  // Reuse the accepted Auth credential-source test's synthetic Web Locks boundary.
  vi.stubGlobal('navigator', {
    locks: {
      request: (
        _name: string,
        optionsOrRun: { signal?: AbortSignal } | (() => unknown),
        callback?: () => unknown,
      ) => {
        const run = typeof optionsOrRun === 'function' ? optionsOrRun : callback!;
        if (typeof optionsOrRun !== 'function' && optionsOrRun.signal?.aborted)
          return Promise.reject(optionsOrRun.signal.reason);
        return Promise.resolve(run());
      },
    },
  });
  TestEventSource.instances = [];
  vi.stubGlobal('EventSource', TestEventSource);
  currentUser = user;
  calls = [];
  items = [rejectedNotice()];
  version = '9007199254740993';
  status = 200;
  tickets = 0;
  delayedList = null;
  delayedLogin = null;
  vi.stubGlobal(
    'fetch',
    vi.fn(async (input: string, init: RequestInit) => {
      const path = new URL(input, 'http://localhost').pathname;
      calls.push(path);
      if (path === '/api/v1/me') return currentUser ? reply(currentUser) : reply(null, 401);
      if (path === '/api/v1/auth/refresh-token') return reply(null, 401);
      if (path === '/api/v1/auth/login') {
        expect(init.method).toBe('POST');
        return delayedLogin ?? reply(null);
      }
      if (path === '/api/v1/notifications/events/ticket') {
        if (status !== 200) return reply(null, 403);
        tickets++;
        return reply({
          ticket: `opaque-${tickets}`,
          expires_at: new Date(Date.now() + 60000).toISOString(),
        });
      }
      expect(path).toBe('/api/v1/notifications');
      expect(init.cache).toBe('no-store');
      expect(init.credentials).toBe('include');
      if (status === 401) currentUser = null;
      if (status !== 200) return reply(null, status);
      return delayedList ?? reply(snapshot());
    }),
  );
});

afterEach(async () => {
  await view?.unmount();
  view = undefined;
  await vi.advanceTimersByTimeAsync(0);
  TestEventSource.instances = [];
  vi.useRealTimers();
  vi.restoreAllMocks();
  vi.unstubAllGlobals();
});

it('uses real Auth retirement and same-user login replacement to reject old REST and stream delivery', async () => {
  await mount(true);
  const oldSource = auth.notificationCredentials;
  const oldScope = oldSource.capture();
  expect(oldScope).not.toBeNull();
  expect(badge().getAttribute('aria-label')).toBe('Notifications (1 unread)');
  const first = TestEventSource.instances[0];
  expect(first).toBeDefined();
  await act(async () => first.open());
  await act(async () => badge().click());
  expect(view!.container.textContent).toContain('Contribution not approved');
  const late = deferred<Response>();
  delayedList = late.promise;
  await act(async () => emit(first, '9007199254740994'));
  const login = deferred<Response>();
  delayedLogin = login.promise;
  let replacement!: Promise<Me>;
  await act(async () => {
    replacement = auth.login({ identifier: 'fixture-user', password: 'synthetic-test-password' });
  });
  expect(oldSource.isCurrent(oldScope!)).toBe(false);
  expect(auth.notificationCredentials.capture()).toBeNull();
  expect(first.closed).toBe(true);
  expect(view!.container.textContent).not.toContain('Contribution not approved');
  await act(async () => {
    late.resolve(reply({ ...snapshot(), version: '9223372036854775807' }));
    emit(first, '9223372036854775807', 99);
  });
  expect(badge().getAttribute('aria-label')).toBe('Notifications');
  delayedList = null;
  items = [];
  version = '1';
  await act(async () => {
    login.resolve(reply(null));
    await replacement;
  });
  expect(auth.user?.id).toBe(user.id);
  const freshScope = auth.notificationCredentials.capture();
  expect(freshScope).not.toBeNull();
  expect(freshScope).not.toBe(oldScope);
  expect(badge().getAttribute('aria-label')).toBe('Notifications (0 unread)');
  expect(TestEventSource.instances).toHaveLength(2);
  await act(async () => emit(first, '9223372036854775807', 99));
  expect(badge().getAttribute('aria-label')).toBe('Notifications (0 unread)');
  await view!.unmount();
  expect(TestEventSource.instances.every((stream) => stream.closed)).toBe(true);
});

it('keeps Notification effects disabled by default while normal Auth bootstrap still completes', async () => {
  await mount();
  expect(auth.user?.id).toBe(user.id);
  expect(auth.notificationCredentials.capture()).not.toBeNull();
  expect(calls).toEqual(['/api/v1/me']);
  expect(TestEventSource.instances).toHaveLength(0);
  expect(badge().getAttribute('aria-label')).toBe('Notifications');
});

it('does not issue Notification REST or ticket work for the real anonymous Auth state', async () => {
  currentUser = null;
  await mount(true);
  expect(auth.user).toBeNull();
  expect(auth.notificationCredentials.capture()).toBeNull();
  expect(calls.some((path) => path.startsWith('/api/v1/notifications'))).toBe(false);
  expect(TestEventSource.instances).toHaveLength(0);
  expect(badge().getAttribute('aria-label')).toBe('Notifications');
});

it.each([401, 403])(
  'safely handles Notification HTTP %s through the real authenticated shell',
  async (httpStatus) => {
    status = httpStatus;
    await mount(true);
    await act(async () => badge().click());
    expect(badge().getAttribute('aria-label')).toBe('Notifications');
    expect(view!.container.textContent).not.toContain('Contribution not approved');
    expect(view!.container.textContent).not.toContain('private-dependency-text');
    expect(view!.container.textContent).not.toContain('all caught up');
    expect(TestEventSource.instances.every((stream) => stream.closed)).toBe(true);
    if (httpStatus === 403) {
      expect(auth.user?.id).toBe(user.id);
      expect(view!.container.textContent).toContain('Your account cannot access notifications.');
      expect(calls).not.toContain('/api/v1/auth/refresh-token');
    } else {
      expect(calls).toContain('/api/v1/auth/refresh-token');
      expect(auth.notificationCredentials.capture()).toBeNull();
    }
  },
);

it('retains the public notice when historical detail is unavailable without fetching private detail', async () => {
  await mount(true);
  await act(async () => badge().click());
  expect(badge().getAttribute('aria-label')).toBe('Notifications (1 unread)');
  expect(view!.container.textContent).toContain('Contribution not approved');
  expect(view!.container.querySelector('ul[aria-label="Notification list"] > li')).not.toBeNull();
  expect(view!.container.textContent).not.toContain('private-historical-comment');
  expect(view!.container.innerHTML).not.toContain('content-reviews');
  expect(
    calls.every((path) =>
      ['/api/v1/me', '/api/v1/notifications', '/api/v1/notifications/events/ticket'].includes(path),
    ),
  ).toBe(true);
});

it('retires a visible Inbox and late stream frames when a writer cannot publish its marker', async () => {
  await mount(true);
  const oldSource = auth.notificationCredentials;
  const oldScope = oldSource.capture()!;
  const first = TestEventSource.instances[0];
  await act(async () => first.open());
  await act(async () => badge().click());
  expect(view!.container.textContent).toContain('Contribution not approved');
  const late = deferred<Response>();
  delayedList = late.promise;
  await act(async () => emit(first, '9007199254740994'));
  const denied = vi.spyOn(Storage.prototype, 'setItem').mockImplementation(() => {
    throw new Error('write denied');
  });
  await act(async () => {
    await expect(auth.logout()).rejects.toMatchObject({ name: 'SessionCoordinationError' });
  });
  expect(calls).not.toContain('/api/v1/auth/logout');
  expect(auth.user?.id).toBe(user.id);
  expect(oldSource.isCurrent(oldScope)).toBe(false);
  expect(auth.notificationCredentials.capture()).toBeNull();
  expect(first.closed).toBe(true);
  await act(async () => {
    late.resolve(reply({ ...snapshot(), version: '9223372036854775807' }));
    emit(first, '9223372036854775807', 99);
  });
  expect(badge().getAttribute('aria-label')).toBe('Notifications');
  expect(view!.container.textContent).not.toContain('Contribution not approved');
  denied.mockRestore();
  delayedList = null;
  await act(async () => {
    await auth.refresh();
  });
  expect(auth.notificationCredentials.capture()).not.toBeNull();
  expect(auth.notificationCredentials.capture()).not.toBe(oldScope);
  expect(TestEventSource.instances).toHaveLength(2);
});
