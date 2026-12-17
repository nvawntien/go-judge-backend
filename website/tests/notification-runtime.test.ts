// @vitest-environment jsdom

import { act, createElement } from 'react';
import { afterEach, beforeEach, expect, it, vi } from 'vitest';
import type {
  NotificationCredentialSource,
  ScopedNotificationApi,
} from '../src/features/notifications/api';
import {
  NotificationRuntimeProvider,
  useNotificationRuntime,
} from '../src/features/notifications/runtime';
import type {
  InboxPage,
  NotificationInvalidationAdapter,
} from '../src/features/notifications/types';
import { deferred, renderReact } from './helpers/react-dom';

const auth = vi.hoisted(() => ({ useAuth: vi.fn() }));
vi.mock('@/components/AuthProvider', () => ({ useAuth: auth.useAuth }));

type Subscription = Parameters<NotificationInvalidationAdapter['subscribe']>[0];
let scope: object | null;
let listeners: Set<() => void>;
let credentialSource: NotificationCredentialSource;
let api: ScopedNotificationApi;
let subscriptions: (Subscription & { close: ReturnType<typeof vi.fn> })[];
let adapter: NotificationInvalidationAdapter;
let view: Awaited<ReturnType<typeof renderReact>> | undefined;
let observed: ReturnType<typeof useNotificationRuntime>[];

function page(version = '1', unread_count = 0): InboxPage {
  return { items: [], page: 1, limit: 20, total: 0, total_pages: 0, version, unread_count };
}

function Observe({ index }: { index: number }) {
  const inbox = useNotificationRuntime();
  observed[index] = inbox;
  return createElement(
    'output',
    { 'data-consumer': index },
    inbox
      ? `${inbox.state.watermarkVersion ?? 'unknown'}:${inbox.state.unreadCount ?? 'unknown'}`
      : 'disabled',
  );
}

function tree(enabled?: boolean) {
  return createElement(
    NotificationRuntimeProvider,
    { enabled, api, invalidationAdapter: adapter },
    createElement(
      'div',
      null,
      createElement(Observe, { index: 0 }),
      createElement(Observe, { index: 1 }),
    ),
  );
}

async function changeScope(next: object | null) {
  await act(async () => {
    scope = next;
    for (const listener of listeners) listener();
  });
}

beforeEach(() => {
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
  credentialSource = {
    capture: () => scope,
    isCurrent: (value) => scope !== null && value === scope,
    subscribe: (listener) => {
      listeners.add(listener);
      return () => {
        listeners.delete(listener);
      };
    },
  };
  auth.useAuth.mockReset().mockReturnValue({ notificationCredentials: credentialSource });
  observed = [];
  api = {
    listMyNotifications: vi.fn(async () => page()),
    getMyNotificationUnreadCount: vi.fn(async () => ({ version: '1', unread_count: 0 })),
    markMyNotificationRead: vi.fn(async (id) => ({
      id,
      read_at: '2026-12-10T02:00:00Z',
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
  vi.restoreAllMocks();
  vi.unstubAllGlobals();
});

it('is disabled by default without consulting Auth or opening REST or stream work', async () => {
  view = await renderReact(tree());
  expect(observed).toEqual([null, null]);
  expect(view.container.textContent).toBe('disableddisabled');
  expect(auth.useAuth).not.toHaveBeenCalled();
  expect(api.listMyNotifications).not.toHaveBeenCalled();
  expect(api.getMyNotificationUnreadCount).not.toHaveBeenCalled();
  expect(adapter.subscribe).not.toHaveBeenCalled();
  expect(fetch).not.toHaveBeenCalled();
  expect(EventSource).not.toHaveBeenCalled();
});

it('shares one authoritative controller and subscription between consumers and stops them when disabled', async () => {
  vi.mocked(api.listMyNotifications).mockResolvedValue(page('7', 3));
  view = await renderReact(tree(true));
  expect(observed[0]).toBe(observed[1]);
  expect(view.container.textContent).toBe('7:37:3');
  expect(api.listMyNotifications).toHaveBeenCalledTimes(1);
  expect(api.getMyNotificationUnreadCount).not.toHaveBeenCalled();
  expect(adapter.subscribe).toHaveBeenCalledTimes(1);
  expect(subscriptions[0].scope).toBe(scope);

  await view.rerender(tree(false));
  expect(subscriptions[0].close).toHaveBeenCalledTimes(1);
  expect(observed).toEqual([null, null]);
  expect(listeners.size).toBe(0);
  expect(api.listMyNotifications).toHaveBeenCalledTimes(1);
});

it('retires both views and rejects in-flight REST and old stream events before admitting a new scope', async () => {
  const oldReply = deferred<InboxPage>();
  vi.mocked(api.listMyNotifications)
    .mockReturnValueOnce(oldReply.promise)
    .mockResolvedValue(page('2', 0));
  view = await renderReact(tree(true));
  const oldScope = scope;
  expect(subscriptions).toHaveLength(1);
  await changeScope(null);
  expect(subscriptions[0].close).toHaveBeenCalledTimes(1);
  expect(view.container.textContent).toBe('unknown:unknownunknown:unknown');

  await act(async () => {
    oldReply.resolve(page('999', 99));
    subscriptions[0].onEvent({
      type: 'notification.snapshot',
      data: { version: '1000', unread_count: 100 },
    });
  });
  expect(observed[0]?.state.scopeKey).toBeNull();
  expect(observed[0]?.state.unreadCount).toBeNull();
  expect(observed[1]?.state.items).toEqual([]);

  await changeScope({});
  expect(scope).not.toBe(oldScope);
  expect(subscriptions).toHaveLength(2);
  expect(subscriptions[1].scope).toBe(scope);
  expect(api.listMyNotifications).toHaveBeenCalledTimes(2);
  expect(view.container.textContent).toBe('2:02:0');
  await act(async () =>
    subscriptions[0].onEvent({
      type: 'notification.snapshot',
      data: { version: '1001', unread_count: 101 },
    }),
  );
  expect(view.container.textContent).toBe('2:02:0');
});

it('does not subscribe or request data while the enabled Auth credential source is unsettled', async () => {
  scope = null;
  view = await renderReact(tree(true));
  expect(observed[0]?.state.scopeKey).toBeNull();
  expect(api.listMyNotifications).not.toHaveBeenCalled();
  expect(adapter.subscribe).not.toHaveBeenCalled();
  await changeScope({});
  expect(api.listMyNotifications).toHaveBeenCalledTimes(1);
  expect(adapter.subscribe).toHaveBeenCalledTimes(1);
});
