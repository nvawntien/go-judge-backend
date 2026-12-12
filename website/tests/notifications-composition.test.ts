// @vitest-environment jsdom

import { act, createElement, type ReactNode } from 'react';
import { afterEach, expect, it, vi } from 'vitest';
import { AppShell } from '../src/components/AppShell';
import type { NotificationCredentialSource } from '../src/features/notifications/api';
import type { InboxPage, Notification } from '../src/features/notifications/types';
import { TestEventSource } from './helpers/event-source';
import { deferred, renderReact } from './helpers/react-dom';

const auth = vi.hoisted(() => ({ useAuth: vi.fn() }));
vi.mock('@/components/AuthProvider', () => ({ useAuth: auth.useAuth }));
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

let view: Awaited<ReturnType<typeof renderReact>> | undefined;

afterEach(async () => {
  await view?.unmount();
  view = undefined;
  TestEventSource.instances = [];
  vi.useRealTimers();
  vi.restoreAllMocks();
  vi.unstubAllGlobals();
});

function reply(data: unknown) {
  return Response.json({ status: 'success', code: 20000, msg: '', data });
}

function notice(id: string): Notification {
  return {
    id,
    kind: 'moderation_approved',
    occurred_at: '2026-12-10T01:00:00Z',
    created_at: '2026-12-10T01:00:01Z',
    read_at: null,
    reference: {
      content_kind: 'problem',
      subject: '9007199254740993',
      review_id: '22222222-2222-4222-8222-222222222222',
      decision_id: '33333333-3333-4333-8333-333333333333',
    },
  };
}

function emit(stream: TestEventSource, type: string, version: string, unread_count?: number) {
  stream.dispatchEvent(
    new MessageEvent(type, {
      data: JSON.stringify(unread_count === undefined ? { version } : { version, unread_count }),
      lastEventId: version,
    }),
  );
}

it('composes real REST and stream clients with Header/Inbox read, reconnect and scope retirement', async () => {
  // Only Auth context and delivery are doubled: no actual SQL, SSE socket, producer or browser claim.
  vi.useFakeTimers();
  vi.setSystemTime(new Date('2026-12-10T01:00:00Z'));
  vi.stubGlobal('IS_REACT_ACT_ENVIRONMENT', true);
  // Exercise the real Core admission boundary with the same settled-marker/Web
  // Locks browser fixture as the accepted scoped REST tests. Missing coordination
  // must continue to deny dispatch; the product boundary is not mocked away.
  window.localStorage.clear();
  window.localStorage.setItem(
    'astracode.auth.credential-epoch.v1',
    JSON.stringify({ nonce: crypto.randomUUID(), phase: 'settled' }),
  );
  vi.stubGlobal('localStorage', window.localStorage);
  vi.stubGlobal('navigator', {
    locks: {
      request: (
        _name: string,
        optionsOrRun: { signal?: AbortSignal } | (() => unknown),
        callback?: () => unknown,
      ) => {
        if (typeof optionsOrRun !== 'function' && optionsOrRun.signal?.aborted)
          return Promise.reject(optionsOrRun.signal.reason);
        return Promise.resolve((typeof optionsOrRun === 'function' ? optionsOrRun : callback!)());
      },
    },
  });
  TestEventSource.instances = [];
  vi.stubGlobal('EventSource', TestEventSource);
  let scope: object | null = {};
  const listeners = new Set<() => void>();
  const notificationCredentials: NotificationCredentialSource = {
    capture: () => scope,
    isCurrent: (value) => scope !== null && value === scope,
    subscribe: (listener) => {
      listeners.add(listener);
      return () => listeners.delete(listener);
    },
  };
  auth.useAuth.mockReturnValue({
    user: { id: 'fixture-user', username: 'fixture-user', role: 'user', full_name: 'Fixture User' },
    notificationCredentials,
    logout: vi.fn(async () => {}),
  });
  const id = '11111111-1111-4111-8111-111111111111';
  const readAt = '2026-12-10T01:00:02Z';
  let version = '9007199254740993';
  let unread = 0;
  let items: Notification[] = [];
  let tickets = 0;
  let lists = 0;
  let reads = 0;
  let delayedList: Promise<Response> | null = null;
  const snapshot = (): InboxPage => ({
    items,
    page: 1,
    limit: 20,
    total: items.length,
    total_pages: items.length ? 1 : 0,
    version,
    unread_count: unread,
  });
  const fetchMock = vi.fn(async (input: string, init: RequestInit) => {
    expect(init.credentials).toBe('include');
    expect(init.cache).toBe('no-store');
    const url = new URL(input, 'http://localhost');
    if (url.pathname === '/api/v1/notifications/events/ticket') {
      expect(init.method).toBe('POST');
      tickets++;
      return reply({
        ticket: `opaque-${tickets}`,
        expires_at: new Date(Date.now() + 60000).toISOString(),
      });
    }
    if (url.pathname === `/api/v1/notifications/${id}/read`) {
      expect(init.method).toBe('PATCH');
      expect(JSON.parse(init.body as string)).toEqual({ is_read: true });
      reads++;
      version = '9007199254740995';
      unread = 0;
      items = [{ ...items[0], read_at: readAt }];
      return reply({ id, read_at: readAt, version, unread_count: unread });
    }
    expect(url.pathname).toBe('/api/v1/notifications');
    expect(url.search).toBe('?page=1&limit=20');
    lists++;
    return delayedList ?? reply(snapshot());
  });
  vi.stubGlobal('fetch', fetchMock);
  view = await renderReact(
    createElement(
      AppShell,
      { notificationRuntime: { enabled: true } },
      createElement('p', null, 'Page'),
    ),
  );
  const badge = () =>
    [...view!.container.querySelectorAll<HTMLButtonElement>('button')].find((button) =>
      /^Notifications(?: \([0-9]+ unread\))?$/.test(button.getAttribute('aria-label') ?? ''),
    )!;
  const dialog = () => view!.container.querySelector('[role="dialog"][aria-label="Notifications"]');
  expect(badge().getAttribute('aria-label')).toBe('Notifications (0 unread)');
  expect(tickets).toBe(1);
  expect(lists).toBe(1);
  const first = TestEventSource.instances[0];
  await act(async () => first.open());
  await act(async () => badge().click());
  expect(dialog()?.textContent).toContain('all caught up');
  expect(lists).toBe(1);

  version = '9007199254740994';
  unread = 1;
  items = [notice(id)];
  await act(async () => emit(first, 'notification.changed', version));
  expect(badge().getAttribute('aria-label')).toBe('Notifications (1 unread)');
  expect(dialog()?.querySelectorAll('ul[aria-label="Notification list"] > li')).toHaveLength(1);
  await act(async () =>
    dialog()!
      .querySelector<HTMLButtonElement>('[aria-label="Mark Contribution approved as read"]')!
      .click(),
  );
  expect(reads).toBe(1);
  expect(badge().getAttribute('aria-label')).toBe('Notifications (0 unread)');
  expect(dialog()?.querySelector('[aria-label="Read"]')).not.toBeNull();

  await act(async () => first.fail());
  expect(first.closed).toBe(true);
  version = '9007199254740996';
  unread = 1;
  items = [...items, notice('44444444-4444-4444-8444-444444444444')];
  await act(async () => vi.advanceTimersByTimeAsync(2999));
  expect(tickets).toBe(1);
  await act(async () => vi.advanceTimersByTimeAsync(1));
  expect(tickets).toBe(2);
  const second = TestEventSource.instances[1];
  expect(second.url).toContain('ticket=opaque-2');
  expect(second.url).not.toBe(first.url);
  await act(async () => second.open());
  await act(async () => emit(second, 'notification.snapshot', version, unread));
  expect(badge().getAttribute('aria-label')).toBe('Notifications (1 unread)');
  expect(dialog()?.querySelectorAll('ul[aria-label="Notification list"] > li')).toHaveLength(2);
  await act(async () => emit(first, 'notification.snapshot', '9223372036854775807', 99));
  expect(badge().getAttribute('aria-label')).toBe('Notifications (1 unread)');

  const late = deferred<Response>();
  delayedList = late.promise;
  await act(async () => emit(second, 'notification.changed', '9007199254740997'));
  const priorLists = lists;
  await act(async () => {
    scope = null;
    for (const listener of listeners) listener();
  });
  expect(second.closed).toBe(true);
  expect(badge().getAttribute('aria-label')).toBe('Notifications');
  expect(view.container.textContent).not.toContain('Contribution approved');
  await act(async () => {
    late.resolve(reply({ ...snapshot(), version: '9007199254740997', unread_count: 2 }));
    emit(second, 'notification.snapshot', '9223372036854775807', 99);
    await vi.advanceTimersByTimeAsync(30000);
  });
  expect(badge().getAttribute('aria-label')).toBe('Notifications');
  expect(tickets).toBe(2);
  expect(lists).toBe(priorLists);

  delayedList = null;
  version = '1';
  unread = 0;
  items = [];
  await act(async () => {
    scope = {};
    for (const listener of listeners) listener();
  });
  expect(tickets).toBe(3);
  expect(badge().getAttribute('aria-label')).toBe('Notifications (0 unread)');
  await view.unmount();
  expect(TestEventSource.instances.every((stream) => stream.closed)).toBe(true);
  expect(listeners.size).toBe(0);
});
