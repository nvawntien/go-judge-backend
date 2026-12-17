// @vitest-environment jsdom

import { act, createElement, type ReactNode } from 'react';
import { afterEach, beforeEach, expect, it, vi } from 'vitest';
import { AppShell } from '../src/components/AppShell';
import { ApiError } from '../src/lib/api';
import { createNotificationInvalidationAdapter } from '../src/features/notifications/stream';
import type {
  NotificationCredentialSource,
  ScopedNotificationApi,
} from '../src/features/notifications/api';
import type {
  InboxPage,
  Notification,
  NotificationInvalidationAdapter,
  ReadState,
} from '../src/features/notifications/types';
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

type Subscription = Parameters<NotificationInvalidationAdapter['subscribe']>[0];
const notificationId = '11111111-1111-4111-8111-111111111111';
const readAt = '2026-12-10T02:00:00Z';
let scope: object | null;
let listeners: Set<() => void>;
let api: ScopedNotificationApi;
let subscriptions: (Subscription & { close: ReturnType<typeof vi.fn> })[];
let adapter: NotificationInvalidationAdapter;
let view: Awaited<ReturnType<typeof renderReact>> | undefined;

function page(version = '1', unread = 1, read_at: string | null = null): InboxPage {
  const item: Notification = {
    id: notificationId,
    kind: 'moderation_approved',
    created_at: '2026-12-10T01:00:01Z',
    occurred_at: '2026-12-10T01:00:00Z',
    read_at,
    reference: {
      content_kind: 'problem',
      subject: '104',
      review_id: '22222222-2222-4222-8222-222222222222',
      decision_id: '33333333-3333-4333-8333-333333333333',
    },
  };
  return {
    items: [item],
    page: 1,
    limit: 20,
    total: 1,
    total_pages: 1,
    version,
    unread_count: unread,
  };
}

function tree(enabled?: boolean) {
  return createElement(
    AppShell,
    { notificationRuntime: { enabled, api, invalidationAdapter: adapter } },
    createElement('p', null, 'Existing page'),
  );
}

function notificationButton() {
  return [...view!.container.querySelectorAll<HTMLButtonElement>('button')].find((button) =>
    /^Notifications(?: \([0-9]+ unread\))?$/.test(button.getAttribute('aria-label') ?? ''),
  )!;
}

function dialog() {
  return view!.container.querySelector('[role="dialog"][aria-label="Notifications"]');
}

beforeEach(() => {
  vi.stubEnv('NEXT_PUBLIC_NOTIFICATIONS_ENABLED', 'false');
  vi.stubGlobal('IS_REACT_ACT_ENVIRONMENT', true);
  vi.stubGlobal(
    'fetch',
    vi.fn(() => {
      throw new Error('Unexpected network request');
    }),
  );
  vi.stubGlobal(
    'EventSource',
    vi.fn(() => {
      throw new Error('Unexpected EventSource');
    }),
  );
  scope = {};
  listeners = new Set();
  const notificationCredentials: NotificationCredentialSource = {
    capture: () => scope,
    isCurrent: (value) => scope !== null && value === scope,
    subscribe: (listener) => {
      listeners.add(listener);
      return () => {
        listeners.delete(listener);
      };
    },
  };
  auth.useAuth.mockReset().mockReturnValue({
    user: { id: 'fixture-user', username: 'fixture-user', role: 'user', full_name: 'Fixture User' },
    notificationCredentials,
    logout: vi.fn(async () => {}),
  });
  api = {
    listMyNotifications: vi.fn(async () => page()),
    getMyNotificationUnreadCount: vi.fn(async () => ({ version: '1', unread_count: 1 })),
    markMyNotificationRead: vi.fn(async (id) => ({
      id,
      read_at: readAt,
      version: '2',
      unread_count: 0,
    })),
  };
  subscriptions = [];
  adapter = {
    subscribe: vi.fn((options) => {
      const subscription = { ...options, close: vi.fn() };
      subscriptions.push(subscription);
      return subscription;
    }),
  };
});

afterEach(async () => {
  await view?.unmount();
  view = undefined;
  vi.useRealTimers();
  vi.restoreAllMocks();
  vi.unstubAllGlobals();
  vi.unstubAllEnvs();
});

it.each(['false', '1', 'true'])(
  'exposes historical feedback only on exact opt-in %s',
  async (value) => {
    vi.stubEnv('NEXT_PUBLIC_NOTIFICATION_REVIEW_DETAILS', value);
    view = await renderReact(tree(true));
    await act(async () => notificationButton().click());
    expect(dialog()?.textContent?.includes('View review details')).toBe(value === 'true');
    expect(fetch).not.toHaveBeenCalled();
  },
);

it('enables the existing bell and inbox through the build-time flag without per-page wiring', async () => {
  vi.stubEnv('NEXT_PUBLIC_NOTIFICATIONS_ENABLED', 'true');
  view = await renderReact(tree());
  expect(notificationButton().getAttribute('aria-label')).toBe('Notifications (1 unread)');
  await act(async () => notificationButton().click());
  expect(dialog()?.textContent).toContain('Contribution approved');
  expect(api.listMyNotifications).toHaveBeenCalledOnce();
  expect(adapter.subscribe).toHaveBeenCalledOnce();
  await view.rerender(tree(false));
  expect(subscriptions[0].close).toHaveBeenCalledOnce();
  expect(notificationButton().getAttribute('aria-label')).toBe('Notifications');
});

it.each([undefined, '', 'false', '1', 'TRUE'])(
  'keeps notifications disabled for flag %s',
  async (value) => {
    vi.stubEnv('NEXT_PUBLIC_NOTIFICATIONS_ENABLED', value);
    view = await renderReact(tree());
    expect(api.listMyNotifications).not.toHaveBeenCalled();
    expect(adapter.subscribe).not.toHaveBeenCalled();
  },
);

it('keeps the existing shell disabled by default without REST or EventSource activity', async () => {
  view = await renderReact(tree());
  expect(view.container.textContent).toContain('Existing page');
  expect(notificationButton().getAttribute('aria-label')).toBe('Notifications');
  await act(async () => notificationButton().click());
  expect(dialog()?.textContent).toContain('Notifications are unavailable');
  expect(dialog()?.textContent).not.toContain('all caught up');
  expect(view.container.textContent).not.toContain('Contribution approved');
  expect(api.listMyNotifications).not.toHaveBeenCalled();
  expect(api.getMyNotificationUnreadCount).not.toHaveBeenCalled();
  expect(adapter.subscribe).not.toHaveBeenCalled();
  expect(fetch).not.toHaveBeenCalled();
  expect(EventSource).not.toHaveBeenCalled();
});

it('moves focus into the nonmodal inbox, restores it on Escape, and renders the exact accessible count', async () => {
  vi.mocked(api.listMyNotifications).mockResolvedValueOnce(page('1', 104));
  view = await renderReact(tree(true));
  const bell = notificationButton();
  expect(bell.getAttribute('aria-label')).toBe('Notifications (104 unread)');
  expect(bell.querySelector('span[aria-hidden="true"]')?.textContent).toBe('99+');
  await act(async () => bell.click());
  expect(document.activeElement).toBe(dialog());
  expect(bell.getAttribute('aria-controls')).toBe(dialog()?.id);
  await act(async () =>
    document.activeElement?.dispatchEvent(
      new KeyboardEvent('keydown', { key: 'Escape', bubbles: true }),
    ),
  );
  expect(dialog()).toBeNull();
  expect(document.activeElement).toBe(bell);
});

it('keeps keyboard focus in the inbox when Retry removes the error and restores bell focus on Escape', async () => {
  view = await renderReact(tree(true));
  const bell = notificationButton();
  await act(async () => bell.click());

  vi.mocked(api.listMyNotifications).mockRejectedValueOnce(new ApiError('offline', 503, 1));
  const refresh = dialog()!.querySelector<HTMLButtonElement>(
    '[aria-label="Refresh notifications"]',
  )!;
  await act(async () => refresh.click());

  const retry = [...dialog()!.querySelectorAll('button')].find(
    (button) => button.textContent === 'Retry',
  )!;
  retry.focus();
  await act(async () => retry.click());
  expect(retry.isConnected).toBe(false);
  expect(document.activeElement).toBe(dialog()?.querySelector('h2'));

  await act(async () =>
    document.activeElement?.dispatchEvent(
      new KeyboardEvent('keydown', { key: 'Escape', bubbles: true }),
    ),
  );
  expect(dialog()).toBeNull();
  expect(document.activeElement).toBe(bell);
});

it('announces stream recovery independently of REST and does not discard authorized rows', async () => {
  view = await renderReact(tree(true));
  await act(async () => notificationButton().click());
  const outage = { kind: 'network', message: 'fixture', retryable: true } as const;
  await act(async () => subscriptions[0].onError?.(outage, true));
  expect(dialog()?.textContent).toContain('Reconnecting live updates');
  expect(dialog()?.textContent).toContain('Contribution approved');
  expect(dialog()?.querySelector('[role="alert"]')).toBeNull();
  await act(async () =>
    subscriptions[0].onEvent({
      type: 'notification.snapshot',
      data: { version: '1', unread_count: 1 },
    }),
  );
  expect(dialog()?.textContent).not.toContain('Reconnecting live updates');
  await act(async () => subscriptions[0].onError?.(outage, false));
  expect(dialog()?.textContent).toContain('Live updates are unavailable');
  expect(notificationButton().getAttribute('aria-label')).toBe('Notifications (1 unread)');
});

it.each([401, 403])(
  'handles terminal ticket HTTP %i with an existing Inbox snapshot',
  async (status) => {
    vi.useFakeTimers();
    const ticket = deferred<unknown>();
    const requestTicket = vi.fn(() => new Promise(() => {})).mockReturnValueOnce(ticket.promise);
    const stream = createNotificationInvalidationAdapter(auth.useAuth().notificationCredentials, {
      requestTicket,
    });
    const callbacks: Subscription[] = [];
    adapter = {
      subscribe(options) {
        callbacks.push(options);
        return stream.subscribe(options);
      },
    };
    view = await renderReact(tree(true));
    await act(async () => notificationButton().click());
    expect(dialog()?.textContent).toContain('Contribution approved');

    await act(async () => ticket.reject(new ApiError('private fixture', status, 1)));
    const refresh = dialog()!.querySelector<HTMLButtonElement>(
      '[aria-label="Refresh notifications"]',
    )!;
    if (status === 401) {
      expect(dialog()?.textContent).toContain('Your session expired');
      expect(dialog()?.textContent).not.toContain('Contribution approved');
      expect(notificationButton().getAttribute('aria-label')).toBe('Notifications');
      expect(refresh.disabled).toBe(true);
    } else {
      expect(dialog()?.textContent).toContain('Your account cannot receive live updates');
      vi.mocked(api.listMyNotifications).mockResolvedValueOnce(page('2', 0, readAt));
      await act(async () => refresh.click());
      expect(notificationButton().getAttribute('aria-label')).toBe('Notifications (0 unread)');
      expect(dialog()?.textContent).toContain('Your account cannot receive live updates');
    }
    expect(dialog()?.textContent).not.toContain('Reconnecting live updates');
    expect(dialog()?.textContent).not.toContain('private fixture');
    await act(async () => vi.advanceTimersByTimeAsync(60000));
    expect(requestTicket).toHaveBeenCalledOnce();
    expect(EventSource).not.toHaveBeenCalled();

    const staleCallbacks = callbacks[0];
    const lateCallbacks = async () => {
      staleCallbacks.onEvent({
        type: 'notification.snapshot',
        data: { version: '999', unread_count: 99 },
      });
      staleCallbacks.onReconnect?.();
      staleCallbacks.onError?.({ kind: 'network', message: 'fixture', retryable: true }, true);
    };
    const beforeRetirement = vi.mocked(api.listMyNotifications).mock.calls.length;
    await act(lateCallbacks);
    expect(api.listMyNotifications).toHaveBeenCalledTimes(beforeRetirement);
    expect(dialog()?.textContent).not.toContain('99 unread');
    expect(dialog()?.textContent).toContain(
      status === 401 ? 'Your session expired' : 'Your account cannot receive live updates',
    );

    vi.mocked(api.listMyNotifications).mockResolvedValueOnce({
      ...page('1', 0),
      items: [],
      total: 0,
      total_pages: 0,
    });
    await act(async () => {
      scope = {};
      for (const listener of listeners) listener();
    });
    const afterRetirement = vi.mocked(api.listMyNotifications).mock.calls.length;
    await act(lateCallbacks);
    expect(api.listMyNotifications).toHaveBeenCalledTimes(afterRetirement);
    expect(notificationButton().getAttribute('aria-label')).toBe('Notifications (0 unread)');
    expect(dialog()?.textContent).not.toContain('Contribution approved');
    expect(dialog()?.textContent).toContain('You’re all caught up');
  },
);

it('uses one controller for the Header badge and popup read action without a second inbox request', async () => {
  const read = deferred<ReadState>();
  vi.mocked(api.markMyNotificationRead).mockReturnValueOnce(read.promise);
  view = await renderReact(tree(true));
  expect(notificationButton().getAttribute('aria-label')).toBe('Notifications (1 unread)');
  await act(async () => notificationButton().click());
  expect(dialog()?.textContent).toContain('Contribution approved');
  expect(dialog()?.textContent).toContain('1 unread');
  expect(api.listMyNotifications).toHaveBeenCalledTimes(1);
  expect(adapter.subscribe).toHaveBeenCalledTimes(1);
  expect(api.getMyNotificationUnreadCount).not.toHaveBeenCalled();

  const markRead = dialog()!.querySelector<HTMLButtonElement>(
    '[aria-label="Mark Contribution approved as read"]',
  )!;
  await act(async () => markRead.click());
  expect(markRead.getAttribute('aria-disabled')).toBe('true');
  expect(notificationButton().getAttribute('aria-label')).toBe('Notifications (1 unread)');
  expect(api.markMyNotificationRead).toHaveBeenCalledTimes(1);
  expect(vi.mocked(api.markMyNotificationRead).mock.calls[0][0]).toBe(notificationId);
  await act(async () =>
    read.resolve({ id: notificationId, read_at: readAt, version: '2', unread_count: 0 }),
  );
  expect(notificationButton().getAttribute('aria-label')).toBe('Notifications (0 unread)');
  expect(dialog()?.textContent).toContain('0 unread');
  expect(dialog()?.querySelector('[aria-label="Read"]')).not.toBeNull();
  expect(api.listMyNotifications).toHaveBeenCalledTimes(1);
});

it('shares the SSE watermark while an older REST page is pending and clears both surfaces on retirement', async () => {
  const oldPage = deferred<InboxPage>();
  vi.mocked(api.listMyNotifications)
    .mockResolvedValueOnce(page())
    .mockReturnValueOnce(oldPage.promise)
    .mockResolvedValue(page('5', 0, readAt));
  view = await renderReact(tree(true));
  await act(async () => notificationButton().click());
  await act(async () =>
    subscriptions[0].onEvent({
      type: 'notification.snapshot',
      data: { version: '5', unread_count: 0 },
    }),
  );
  expect(notificationButton().getAttribute('aria-label')).toBe('Notifications (0 unread)');
  expect(dialog()?.textContent).toContain('0 unread');
  expect(api.listMyNotifications).toHaveBeenCalledTimes(2);

  await act(async () => oldPage.resolve(page('4', 1)));
  expect(notificationButton().getAttribute('aria-label')).toBe('Notifications (0 unread)');
  expect(dialog()?.textContent).toContain('0 unread');

  await act(async () => {
    scope = null;
    for (const listener of listeners) listener();
  });
  expect(subscriptions[0].close).toHaveBeenCalledTimes(1);
  expect(notificationButton().getAttribute('aria-label')).toBe('Notifications');
  expect(view.container.textContent).not.toContain('Contribution approved');
  expect(view.container.textContent).not.toContain('0 unread');
  await act(async () =>
    subscriptions[0].onEvent({
      type: 'notification.snapshot',
      data: { version: '999', unread_count: 99 },
    }),
  );
  expect(notificationButton().getAttribute('aria-label')).toBe('Notifications');

  await act(async () => {
    scope = {};
    for (const listener of listeners) listener();
  });
  expect(subscriptions).toHaveLength(2);
  expect(subscriptions[1].scope).toBe(scope);
  expect(notificationButton().getAttribute('aria-label')).toBe('Notifications (0 unread)');
});

it('holds the changed version across a stale reconnect snapshot and replaces an empty inbox', async () => {
  const old = deferred<InboxPage>();
  const fresh = deferred<InboxPage>();
  vi.mocked(api.listMyNotifications)
    .mockResolvedValueOnce({ ...page('1', 0), items: [], total: 0, total_pages: 0 })
    .mockReturnValueOnce(old.promise)
    .mockReturnValueOnce(fresh.promise);
  view = await renderReact(tree(true));
  await act(async () => notificationButton().click());
  expect(dialog()?.textContent).toContain('You’re all caught up');
  const { onEvent } = subscriptions[0];
  const version = '9007199254740993';
  await act(async () => onEvent({ type: 'notification.changed', data: { version } }));
  await act(async () => subscriptions[0].onReconnect?.());
  await act(async () => old.resolve(page('2', 1)));
  await act(async () =>
    onEvent({
      type: 'notification.snapshot',
      data: { version: '9007199254740992', unread_count: 5 },
    }),
  );
  expect(notificationButton().getAttribute('aria-label')).toBe('Notifications (0 unread)');
  await act(async () =>
    onEvent({ type: 'notification.snapshot', data: { version, unread_count: 1 } }),
  );
  await act(async () => onEvent({ type: 'notification.changed', data: { version } }));
  expect(notificationButton().getAttribute('aria-label')).toBe('Notifications (1 unread)');
  expect(dialog()?.textContent).not.toContain('You’re all caught up');
  expect(dialog()?.textContent).toContain('Loading notifications');
  expect(api.listMyNotifications).toHaveBeenCalledTimes(3);
  await act(async () => fresh.resolve(page(version, 1)));
  expect(dialog()?.textContent).toContain('Contribution approved');
  expect(dialog()?.textContent).not.toContain('Loading notifications');
  expect(dialog()?.querySelector('a')?.getAttribute('href')).toBe('/contributions/104');
});

it('stops outstanding replica catch-up after terminal ticket rejection', async () => {
  vi.useFakeTimers();
  view = await renderReact(tree(true));
  await act(async () => notificationButton().click());
  const { onEvent, onError } = subscriptions[0];
  await act(async () => onEvent({ type: 'notification.changed', data: { version: '2' } }));
  expect(api.listMyNotifications).toHaveBeenCalledTimes(2);
  await act(async () =>
    onError?.({ kind: 'unauthorized', message: 'expired', retryable: false }, false),
  );
  expect(dialog()?.textContent).toContain('Your session expired');
  await act(async () => vi.advanceTimersByTimeAsync(60000));
  expect(api.listMyNotifications).toHaveBeenCalledTimes(2);
  expect(notificationButton().getAttribute('aria-label')).toBe('Notifications');
  expect(dialog()?.textContent).not.toContain('Contribution approved');
});

it('does not replace the unread count with a delayed mark-read response below the announced version', async () => {
  const read = deferred<ReadState>();
  const fresh = deferred<InboxPage>();
  vi.mocked(api.markMyNotificationRead).mockReturnValueOnce(read.promise);
  vi.mocked(api.listMyNotifications)
    .mockResolvedValueOnce(page())
    .mockReturnValueOnce(fresh.promise);
  view = await renderReact(tree(true));
  await act(async () => notificationButton().click());
  await act(async () =>
    dialog()!
      .querySelector<HTMLButtonElement>('[aria-label="Mark Contribution approved as read"]')!
      .click(),
  );
  await act(async () =>
    subscriptions[0].onEvent({ type: 'notification.changed', data: { version: '3' } }),
  );
  await act(async () =>
    read.resolve({ id: notificationId, read_at: readAt, version: '2', unread_count: 0 }),
  );
  expect(notificationButton().getAttribute('aria-label')).toBe('Notifications (1 unread)');
  const updated = page('3', 1, readAt);
  updated.items.push({ ...page().items[0], id: '44444444-4444-4444-8444-444444444444' });
  await act(async () => fresh.resolve({ ...updated, total: 2 }));
  expect(dialog()?.querySelector('[aria-label="Read"]')).not.toBeNull();
  expect(notificationButton().getAttribute('aria-label')).toBe('Notifications (1 unread)');
});

it('renders /notifications inside AppShell NotificationRuntimeProvider across enabled, disabled, and guest states', async () => {
  const { default: NotificationsPage } = await import('../src/app/notifications/page');
  const { TestEventSource } = await import('./helpers/event-source');

  // 1. Authenticated + notifications enabled: consumes AppShell runtime and displays inbox items
  vi.stubEnv('NEXT_PUBLIC_NOTIFICATIONS_ENABLED', 'true');
  const store = new Map<string, string>([
    [
      'astracode.auth.credential-epoch.v1',
      JSON.stringify({ nonce: crypto.randomUUID(), phase: 'settled' }),
    ],
  ]);
  vi.stubGlobal('localStorage', {
    getItem: (k: string) => store.get(k) ?? null,
    setItem: (k: string, v: string) => store.set(k, String(v)),
    removeItem: (k: string) => store.delete(k),
    clear: () => store.clear(),
  });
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
  vi.stubGlobal(
    'fetch',
    vi.fn(async (input: RequestInfo | URL) => {
      const url = String(input);
      if (url.includes('/api/v1/notifications/stream-ticket')) {
        return Response.json({
          status: 'success',
          code: 20000,
          msg: '',
          data: { ticket: 'ticket-1', expires_at: '2026-12-17T00:00:00Z' },
        });
      }
      if (url.includes('/api/v1/notifications')) {
        return Response.json({
          status: 'success',
          code: 20000,
          msg: '',
          data: page('1', 1, null),
        });
      }
      return Response.json({ status: 'success', code: 20000, msg: '', data: {} });
    }),
  );

  view = await renderReact(createElement(NotificationsPage));
  await act(async () => {
    await new Promise((resolve) => setTimeout(resolve, 25));
  });
  expect(view.container.textContent).toContain('Notification Center');
  expect(view.container.textContent).toContain('Contribution approved');
  expect(view.container.textContent).not.toContain('Notifications are currently disabled');
  await view.unmount();
  view = undefined;

  // 2. Authenticated + notifications disabled: displays explicit disabled empty state
  vi.stubEnv('NEXT_PUBLIC_NOTIFICATIONS_ENABLED', 'false');
  view = await renderReact(createElement(NotificationsPage));
  expect(view.container.textContent).toContain('Notifications are currently disabled');
  await view.unmount();
  view = undefined;

  // 3. Guest user: prompts sign-in without false disabled state
  auth.useAuth.mockReturnValue({
    user: null,
    loading: false,
    notificationCredentials: {
      capture: () => null,
      isCurrent: () => false,
      subscribe: () => () => {},
    },
    logout: vi.fn(async () => {}),
  });
  view = await renderReact(createElement(NotificationsPage));
  expect(view.container.textContent).toContain('Sign in to view your notifications');
});
