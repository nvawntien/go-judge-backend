// @vitest-environment jsdom

import { act, createElement, useEffect } from 'react';
import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest';
import {
  NotificationApiError,
  type ScopedNotificationApi,
} from '../src/features/notifications/api';
import {
  useNotificationInbox,
  type NotificationInboxController,
} from '../src/features/notifications/useNotificationInbox';
import type {
  InboxPage,
  Notification,
  NotificationInvalidationAdapter,
  NotificationInvalidationEvent,
  ReadState,
} from '../src/features/notifications/types';
import type { NotificationCredentialSource } from '../src/features/notifications/api';
import { deferred, renderReact } from './helpers/react-dom';

const scopeA = {};
const scopeB = {};
const scopeAAdmin = {};
let currentToken: object | null = null;
let sourceListeners = new Set<() => void>();
const credentialSource: NotificationCredentialSource & { replace(token: object | null): void } = {
  capture: () => currentToken,
  isCurrent: (token) => currentToken === token,
  subscribe(listener) {
    sourceListeners.add(listener);
    return () => sourceListeners.delete(listener);
  },
  replace(token) {
    currentToken = token;
    for (const listener of sourceListeners) listener();
  },
};

function item(id: string, readAt: string | null = null): Notification {
  return {
    id,
    kind: 'moderation_approved',
    reference: {
      content_kind: 'problem',
      subject: '9007199254740993',
      review_id: '22222222-2222-4222-8222-222222222222',
      decision_id: '33333333-3333-4333-8333-333333333333',
    },
    occurred_at: '2026-12-06T02:00:00Z',
    created_at: '2026-12-06T02:00:01Z',
    read_at: readAt,
  };
}

function page(
  version: string,
  items: Notification[] = [],
  options: Partial<InboxPage> = {},
): InboxPage {
  return {
    items,
    page: 1,
    limit: 20,
    total: items.length,
    total_pages: items.length ? 1 : 0,
    version,
    unread_count: items.filter((entry) => entry.read_at === null).length,
    ...options,
  };
}

function readState(id: string, version: string, unreadCount: number): ReadState {
  return { id, read_at: '2026-12-06T03:00:00Z', version, unread_count: unreadCount };
}

let api: ScopedNotificationApi;
let latest: NotificationInboxController;
let view: Awaited<ReturnType<typeof renderReact>> | undefined;

function Probe({
  scope,
  invalidationAdapter,
}: {
  scope: object | null;
  invalidationAdapter?: NotificationInvalidationAdapter;
}) {
  latest = useNotificationInbox({ credentialSource, api, invalidationAdapter });
  useEffect(() => credentialSource.replace(scope), [scope]);
  return null;
}

beforeEach(() => {
  vi.stubGlobal('IS_REACT_ACT_ENVIRONMENT', true);
  currentToken = null;
  sourceListeners = new Set();
  api = {
    listMyNotifications: vi.fn(async () => page('1')),
    getMyNotificationUnreadCount: vi.fn(async () => ({ unread_count: 0, version: '1' })),
    markMyNotificationRead: vi.fn(async (id) => readState(id, '2', 0)),
  };
});

afterEach(async () => {
  await view?.unmount();
  view = undefined;
  vi.restoreAllMocks();
  vi.unstubAllGlobals();
  vi.useRealTimers();
});

async function mount(
  scope: object | null = scopeA,
  invalidationAdapter?: NotificationInvalidationAdapter,
) {
  view = await renderReact(createElement(Probe, { scope, invalidationAdapter }));
}

async function flushEffects() {
  await act(async () => {
    await Promise.resolve();
    await Promise.resolve();
  });
}

async function settle<T>(promise: Promise<T>, value: T) {
  await act(async () =>
    promise.then(
      () => undefined,
      () => undefined,
    ),
  );
  return value;
}

describe('notification inbox state and request lifecycle', () => {
  it('moves from initial loading to empty or populated', async () => {
    const first = deferred<InboxPage>();
    vi.mocked(api.listMyNotifications).mockReturnValueOnce(first.promise);
    await mount();
    expect(latest.state.status).toBe('loading');
    await act(async () => first.resolve(page('1')));
    expect(latest.state.status).toBe('empty');

    vi.mocked(api.listMyNotifications).mockResolvedValueOnce(
      page('2', [item('11111111-1111-4111-8111-111111111111')]),
    );
    await act(async () => latest.refresh());
    expect(latest.state.status).toBe('populated');
  });

  it('clears data on scope change and logout, then loads the new scope', async () => {
    const oldRequest = deferred<InboxPage>();
    vi.mocked(api.listMyNotifications).mockReturnValueOnce(oldRequest.promise);
    await mount();
    await view!.rerender(createElement(Probe, { scope: scopeB }));
    expect(latest.state.scopeKey).toBe(scopeB);
    expect(latest.state.items).toEqual([]);
    expect(vi.mocked(api.listMyNotifications).mock.calls).toHaveLength(2);
    await view!.rerender(createElement(Probe, { scope: null }));
    expect(latest.state.status).toBe('idle');
    expect(latest.state.items).toEqual([]);
    expect(vi.mocked(api.listMyNotifications).mock.calls).toHaveLength(2);
  });

  it('isolates an opaque credential token replacement without decoding user or role', async () => {
    const nextGeneration = {};
    const oldRequest = deferred<InboxPage>();
    vi.mocked(api.listMyNotifications)
      .mockReturnValueOnce(oldRequest.promise)
      .mockResolvedValueOnce(page('1', [item('bbbbbbbb-bbbb-4bbb-8bbb-bbbbbbbbbbbb')]));
    await mount(scopeA);
    await view!.rerender(createElement(Probe, { scope: nextGeneration }));
    expect(latest.state.items[0]?.id).toBe('bbbbbbbb-bbbb-4bbb-8bbb-bbbbbbbbbbbb');
    expect(latest.state.scopeKey).toBe(nextGeneration);
    await act(async () =>
      oldRequest.resolve(page('99', [item('aaaaaaaa-aaaa-4aaa-8aaa-aaaaaaaaaaaa')])),
    );
    expect(latest.state.items[0]?.id).toBe('bbbbbbbb-bbbb-4bbb-8bbb-bbbbbbbbbbbb');
  });

  it('isolates an opaque token replacement after a source-side role change', async () => {
    const oldRequest = deferred<InboxPage>();
    vi.mocked(api.listMyNotifications)
      .mockReturnValueOnce(oldRequest.promise)
      .mockResolvedValueOnce(page('1', [item('bbbbbbbb-bbbb-4bbb-8bbb-bbbbbbbbbbbb')]));
    await mount(scopeA);
    await view!.rerender(createElement(Probe, { scope: scopeAAdmin }));
    expect(latest.state.scopeKey).toBe(scopeAAdmin);
    expect(latest.state.items[0]?.id).toBe('bbbbbbbb-bbbb-4bbb-8bbb-bbbbbbbbbbbb');
    await act(async () =>
      oldRequest.resolve(page('99', [item('aaaaaaaa-aaaa-4aaa-8aaa-aaaaaaaaaaaa')])),
    );
    expect(latest.state.items[0]?.id).toBe('bbbbbbbb-bbbb-4bbb-8bbb-bbbbbbbbbbbb');
  });

  it('invalidates old scoped work without hard-aborting refresh transport when scope changes', async () => {
    const oldRequest = deferred<InboxPage>();
    vi.mocked(api.listMyNotifications).mockImplementationOnce((_params, signal) => {
      signal?.addEventListener('abort', () =>
        oldRequest.reject(new DOMException('aborted', 'AbortError')),
      );
      return oldRequest.promise;
    });
    await mount();
    const oldSignal = vi.mocked(api.listMyNotifications).mock.calls[0][1];
    const oldInvalidation = vi.mocked(api.listMyNotifications).mock.calls[0][2];
    await view!.rerender(createElement(Probe, { scope: scopeB }));
    expect(oldSignal?.aborted).toBe(false);
    expect(oldInvalidation?.signal.aborted).toBe(true);
  });

  it('uses request generations to discard an older page response in the same scope', async () => {
    await mount();
    const oldRequest = deferred<InboxPage>();
    const currentRequest = deferred<InboxPage>();
    vi.mocked(api.listMyNotifications)
      .mockReturnValueOnce(oldRequest.promise)
      .mockReturnValueOnce(currentRequest.promise);
    let oldLoad!: Promise<void>;
    let currentLoad!: Promise<void>;
    await act(async () => {
      oldLoad = latest.loadPage(2);
    });
    const oldSignal = vi.mocked(api.listMyNotifications).mock.calls.at(-1)?.[1];
    const oldInvalidation = vi.mocked(api.listMyNotifications).mock.calls.at(-1)?.[2];
    await act(async () => {
      currentLoad = latest.loadPage(1);
    });
    expect(oldSignal?.aborted).toBe(false);
    expect(oldInvalidation?.signal.aborted).toBe(true);
    await act(async () => {
      currentRequest.resolve(
        page('2', [item('bbbbbbbb-bbbb-4bbb-8bbb-bbbbbbbbbbbb')], { page: 1 }),
      );
      await currentLoad;
    });
    await act(async () =>
      oldRequest.resolve(page('99', [item('aaaaaaaa-aaaa-4aaa-8aaa-aaaaaaaaaaaa')], { page: 2 })),
    );
    await settle(oldLoad, undefined);
    expect(latest.state.watermarkVersion).toBe('2');
    expect(latest.state.items[0].id).toBe('bbbbbbbb-bbbb-4bbb-8bbb-bbbbbbbbbbbb');
  });

  it('ignores stale success and stale error responses from an old scope', async () => {
    const oldSuccess = deferred<InboxPage>();
    const oldError = deferred<InboxPage>();
    vi.mocked(api.listMyNotifications)
      .mockReturnValueOnce(oldSuccess.promise)
      .mockReturnValueOnce(oldError.promise)
      .mockResolvedValueOnce(page('5', [item('bbbbbbbb-bbbb-4bbb-8bbb-bbbbbbbbbbbb')]));
    await mount();
    const pendingRefresh = latest.refresh();
    await view!.rerender(createElement(Probe, { scope: scopeB }));
    await act(async () =>
      oldSuccess.resolve(page('99', [item('aaaaaaaa-aaaa-4aaa-8aaa-aaaaaaaaaaaa')])),
    );
    await act(async () => oldError.reject(new Error('stale failure')));
    await settle(pendingRefresh, undefined);
    await act(async () => Promise.resolve());
    expect(latest.state.watermarkVersion).toBe('5');
    expect(latest.state.items[0].id).toBe('bbbbbbbb-bbbb-4bbb-8bbb-bbbbbbbbbbbb');
    expect(latest.state.error).toBeNull();
  });

  it('ignores lower versions, accepts equal consistent versions, and accepts higher versions', async () => {
    await mount();
    expect(latest.state.watermarkVersion).toBe('1');
    vi.mocked(api.listMyNotifications).mockResolvedValueOnce(
      page('0', [item('00000000-0000-4000-8000-000000000000')]),
    );
    await act(async () => latest.refresh());
    expect(latest.state.watermarkVersion).toBe('1');

    vi.mocked(api.listMyNotifications).mockResolvedValueOnce(page('1'));
    await act(async () => latest.refresh());
    expect(latest.state.watermarkVersion).toBe('1');

    vi.mocked(api.listMyNotifications).mockResolvedValueOnce(page('2'));
    await act(async () => latest.refresh());
    expect(latest.state.watermarkVersion).toBe('2');
  });

  it('records equal-version conflicts and refetches without replacing the snapshot', async () => {
    await mount();
    const originalItems = latest.state.items;
    const conflict = deferred<InboxPage>();
    const retry = deferred<InboxPage>();
    vi.mocked(api.listMyNotifications)
      .mockReturnValueOnce(conflict.promise)
      .mockReturnValueOnce(retry.promise);
    let refresh!: Promise<void>;
    await act(async () => {
      refresh = latest.refresh();
    });
    await act(async () => {
      conflict.resolve(page('1', [], { unread_count: 7 }));
      await refresh;
    });
    expect(latest.state.conflictError?.kind).toBe('version_conflict');
    expect(latest.state.items).toBe(originalItems);
    expect(api.listMyNotifications).toHaveBeenCalledTimes(3);
    await act(async () => retry.resolve(page('1')));
    await settle(refresh, undefined);
    expect(latest.state.conflictError).toBeNull();
  });

  it('rejects a list count contradicting an equal-version mark-read watermark', async () => {
    const id = '11111111-1111-4111-8111-111111111111';
    vi.mocked(api.listMyNotifications).mockResolvedValueOnce(page('1', [item(id)]));
    await mount();
    await act(async () => latest.markRead(id));
    const retry = deferred<InboxPage>();
    vi.mocked(api.listMyNotifications)
      .mockResolvedValueOnce(page('2', [item(id)], { unread_count: 1 }))
      .mockReturnValueOnce(retry.promise);
    await act(async () => latest.refresh());
    expect(latest.state.conflictError?.kind).toBe('version_conflict');
    expect(latest.state.unreadCount).toBe(0);
    expect(latest.state.watermarkVersion).toBe('2');
    expect(latest.state.snapshotVersion).toBe('1');
    expect(latest.state.items[0].read_at).toBe('2026-12-06T03:00:00Z');
    await act(async () =>
      retry.resolve(page('2', [item(id, '2026-12-06T03:00:00Z')], { unread_count: 0 })),
    );
    expect(latest.state.conflictError).toBeNull();
    expect(latest.state.snapshotVersion).toBe('2');
  });

  it('keeps a confirmed first read time when a list has matching version and count but regresses read state', async () => {
    const id = '11111111-1111-4111-8111-111111111111';
    vi.mocked(api.listMyNotifications).mockResolvedValueOnce(page('1', [item(id)]));
    await mount();
    await act(async () => latest.markRead(id));
    const retry = deferred<InboxPage>();
    vi.mocked(api.listMyNotifications)
      .mockResolvedValueOnce(page('2', [item(id)], { unread_count: 0 }))
      .mockReturnValueOnce(retry.promise);
    await act(async () => latest.refresh());
    expect(latest.state.conflictError?.kind).toBe('version_conflict');
    expect(latest.state.unreadCount).toBe(0);
    expect(latest.state.items[0].read_at).toBe('2026-12-06T03:00:00Z');
    await act(async () =>
      retry.resolve(page('2', [item(id, '2026-12-06T03:00:00Z')], { unread_count: 0 })),
    );
    expect(latest.state.conflictError).toBeNull();
  });

  it('rejects a list count contradicting an equal-version SSE watermark', async () => {
    const id = '11111111-1111-4111-8111-111111111111';
    let emit!: (event: NotificationInvalidationEvent) => void;
    const invalidationAdapter: NotificationInvalidationAdapter = {
      subscribe: ({ onEvent }) => {
        emit = onEvent;
        return { close: vi.fn() };
      },
    };
    vi.mocked(api.listMyNotifications).mockResolvedValueOnce(page('1', [item(id)]));
    await mount(scopeA, invalidationAdapter);
    const retry = deferred<InboxPage>();
    vi.mocked(api.listMyNotifications)
      .mockResolvedValueOnce(page('2', [item(id)], { unread_count: 1 }))
      .mockReturnValueOnce(retry.promise);
    await act(async () =>
      emit({ type: 'notification.snapshot', data: { version: '2', unread_count: 2 } }),
    );
    expect(latest.state.conflictError?.kind).toBe('version_conflict');
    expect(latest.state.unreadCount).toBe(2);
    expect(latest.state.watermarkVersion).toBe('2');
    expect(latest.state.snapshotVersion).toBe('1');
    await act(async () => retry.resolve(page('2', [item(id)], { unread_count: 2 })));
    expect(latest.state.conflictError).toBeNull();
    expect(latest.state.snapshotVersion).toBe('2');
  });

  it('uses authoritative mark-read response and suppresses duplicate pending requests', async () => {
    const id = '11111111-1111-4111-8111-111111111111';
    vi.mocked(api.listMyNotifications).mockResolvedValueOnce(page('1', [item(id)]));
    const pendingRead = deferred<ReadState>();
    vi.mocked(api.markMyNotificationRead).mockReturnValueOnce(pendingRead.promise);
    await mount();
    let first!: Promise<void>;
    await act(async () => {
      first = latest.markRead(id);
    });
    await act(async () => latest.markRead(id));
    expect(api.markMyNotificationRead).toHaveBeenCalledTimes(1);
    expect(latest.state.pendingReadIds[id]).toBe(true);
    expect(latest.state.unreadCount).toBe(1);
    await act(async () => pendingRead.resolve(readState(id, '2', 0)));
    await settle(first, undefined);
    expect(latest.state.pendingReadIds[id]).toBeUndefined();
    expect(latest.state.unreadCount).toBe(0);
    expect(latest.state.watermarkVersion).toBe('2');
    expect(latest.state.items[0].read_at).toBe('2026-12-06T03:00:00Z');
  });

  it('preserves the first read_at across repeated mark-read responses', async () => {
    const id = '11111111-1111-4111-8111-111111111111';
    const firstReadAt = '2026-12-06T03:00:00Z';
    vi.mocked(api.listMyNotifications).mockResolvedValueOnce(
      page('1', [item(id, firstReadAt)], { unread_count: 0 }),
    );
    vi.mocked(api.markMyNotificationRead)
      .mockResolvedValueOnce({ ...readState(id, '2', 0), read_at: '2026-12-06T03:05:00Z' })
      .mockResolvedValueOnce({ ...readState(id, '3', 0), read_at: '2026-12-06T03:10:00Z' });
    await mount();
    await act(async () => latest.markRead(id));
    await act(async () => latest.markRead(id));
    expect(latest.state.items[0].read_at).toBe(firstReadAt);
    expect(latest.state.unreadCount).toBe(0);
  });

  it('clears pending state after mark-read failure without decrementing count', async () => {
    const id = '11111111-1111-4111-8111-111111111111';
    vi.mocked(api.listMyNotifications).mockResolvedValueOnce(page('1', [item(id)]));
    vi.mocked(api.markMyNotificationRead).mockRejectedValueOnce(new Error('failed'));
    await mount();
    await act(async () => latest.markRead(id));
    expect(latest.state.pendingReadIds[id]).toBeUndefined();
    expect(latest.state.unreadCount).toBe(1);
    expect(latest.state.items[0].read_at).toBeNull();
    expect(latest.state.error).not.toBeNull();
  });

  it('loads further pages and deduplicates repeated UUIDs', async () => {
    const a = item('11111111-1111-4111-8111-111111111111');
    const b = {
      ...item('22222222-2222-4222-8222-222222222222'),
      created_at: '2026-12-06T02:00:00Z',
    };
    vi.mocked(api.listMyNotifications)
      .mockResolvedValueOnce(page('1', [a], { total: 2, total_pages: 2 }))
      .mockResolvedValueOnce(
        page('1', [a, b], { page: 2, total: 2, total_pages: 2, unread_count: 1 }),
      );
    await mount();
    await act(async () => latest.loadPage(2, true));
    expect(latest.state.items.map((entry) => entry.id)).toEqual([a.id, b.id]);
    expect(latest.state.page).toBe(2);
  });

  it('orders equal timestamps by descending UUID and compares fractional precision exactly', async () => {
    const equalA = {
      ...item('11111111-1111-4111-8111-111111111111'),
      created_at: '2026-12-06T02:00:01.123Z',
    };
    const equalB = {
      ...item('22222222-2222-4222-8222-222222222222'),
      created_at: '2026-12-06T02:00:01.123Z',
    };
    const equalC = {
      ...item('33333333-3333-4333-8333-333333333333'),
      created_at: '2026-12-06T02:00:01.123Z',
    };
    const morePrecise = {
      ...item('44444444-4444-4444-8444-444444444444'),
      created_at: '2026-12-06T02:00:01.1234Z',
    };
    vi.mocked(api.listMyNotifications).mockResolvedValueOnce(
      page('1', [equalA, equalB, equalC, morePrecise]),
    );
    await mount();
    expect(latest.state.items.map((entry) => entry.id)).toEqual([
      morePrecise.id,
      equalC.id,
      equalB.id,
      equalA.id,
    ]);
  });

  it('drops a shifted append from a different version and refetches page one', async () => {
    const oldPageOne = item('11111111-1111-4111-8111-111111111111');
    const oldPageTwo = item('22222222-2222-4222-8222-222222222222');
    const newFirst = item('33333333-3333-4333-8333-333333333333');
    vi.mocked(api.listMyNotifications)
      .mockResolvedValueOnce(page('1', [oldPageOne], { total: 2, total_pages: 2 }))
      // A new item shifts the page boundary; page two belongs to version 2.
      .mockResolvedValueOnce(
        page('2', [oldPageOne, oldPageTwo], { page: 2, total: 3, total_pages: 2, unread_count: 3 }),
      )
      .mockResolvedValueOnce(
        page('2', [newFirst, oldPageOne], { total: 3, total_pages: 2, unread_count: 3 }),
      );
    await mount();
    await act(async () => latest.loadPage(2, true));
    await flushEffects();
    expect(api.listMyNotifications).toHaveBeenCalledTimes(3);
    expect(vi.mocked(api.listMyNotifications).mock.calls[2][0]).toEqual({ page: 1, limit: 20 });
    expect(latest.state.page).toBe(1);
    expect(latest.state.snapshotVersion).toBe('2');
    expect(latest.state.items.map((entry) => entry.id)).toEqual([newFirst.id, oldPageOne.id]);
    expect(latest.state.items).not.toContainEqual(oldPageTwo);
  });

  it('resets to page one after refreshing a three-page accumulated inbox', async () => {
    const first = item('11111111-1111-4111-8111-111111111111');
    const second = item('22222222-2222-4222-8222-222222222222');
    const third = item('33333333-3333-4333-8333-333333333333');
    vi.mocked(api.listMyNotifications)
      .mockResolvedValueOnce(page('1', [first], { total: 3, total_pages: 3 }))
      .mockResolvedValueOnce(page('1', [second], { page: 2, total: 3, total_pages: 3 }))
      .mockResolvedValueOnce(page('1', [third], { page: 3, total: 3, total_pages: 3 }))
      .mockResolvedValueOnce(page('2', [first, second], { total: 3, total_pages: 3 }));
    await mount();
    await act(async () => latest.loadPage(2, true));
    await act(async () => latest.loadPage(3, true));
    expect(latest.state.items).toHaveLength(3);
    await act(async () => latest.refresh());
    expect(latest.state.page).toBe(1);
    expect(latest.state.items.map((entry) => entry.id)).toEqual([second.id, first.id]);
  });

  it('resets conflict refetch to page one after three pages were appended', async () => {
    const first = item('11111111-1111-4111-8111-111111111111');
    const second = item('22222222-2222-4222-8222-222222222222');
    const third = item('33333333-3333-4333-8333-333333333333');
    vi.mocked(api.listMyNotifications)
      .mockResolvedValueOnce(page('1', [first], { total: 3, total_pages: 3 }))
      .mockResolvedValueOnce(page('1', [second], { page: 2, total: 3, total_pages: 3 }))
      .mockResolvedValueOnce(page('1', [third], { page: 3, total: 3, total_pages: 3 }))
      .mockResolvedValueOnce(
        page('1', [first], { page: 1, total: 3, total_pages: 3, unread_count: 9 }),
      )
      .mockResolvedValueOnce(page('1', [first], { page: 1, total: 3, total_pages: 3 }));
    await mount();
    await act(async () => latest.loadPage(2, true));
    await act(async () => latest.loadPage(3, true));
    await act(async () => latest.loadPage(1));
    await flushEffects();
    expect(api.listMyNotifications).toHaveBeenCalledTimes(5);
    expect(vi.mocked(api.listMyNotifications).mock.calls[4][0]).toEqual({ page: 1, limit: 20 });
    expect(latest.state.page).toBe(1);
    expect(latest.state.items.map((entry) => entry.id)).toEqual([first.id]);
    expect(latest.state.conflictError).toBeNull();
  });

  it('uses page one for lower-version refetch after pagination', async () => {
    const first = item('11111111-1111-4111-8111-111111111111');
    const second = item('22222222-2222-4222-8222-222222222222');
    vi.mocked(api.listMyNotifications)
      .mockResolvedValueOnce(page('2', [first], { total: 2, total_pages: 2 }))
      .mockResolvedValueOnce(page('2', [second], { page: 2, total: 2, total_pages: 2 }))
      .mockResolvedValueOnce(page('1', [second], { page: 2, total: 2, total_pages: 2 }))
      .mockResolvedValueOnce(page('2', [first], { total: 2, total_pages: 2 }));
    await mount();
    await act(async () => latest.loadPage(2, true));
    await act(async () => latest.loadPage(2));
    await flushEffects();
    expect(api.listMyNotifications).toHaveBeenCalledTimes(4);
    expect(vi.mocked(api.listMyNotifications).mock.calls[3][0]).toEqual({ page: 1, limit: 20 });
    expect(latest.state.page).toBe(1);
    expect(latest.state.items.map((entry) => entry.id)).toEqual([first.id]);
  });

  it('waits for notification.changed version, retains current snapshot, and closes subscription', async () => {
    vi.useFakeTimers();
    const original = item('11111111-1111-4111-8111-111111111111');
    const updated = item('22222222-2222-4222-8222-222222222222');
    let emit!: (event: NotificationInvalidationEvent) => void;
    const close = vi.fn();
    const invalidationAdapter: NotificationInvalidationAdapter = {
      subscribe: vi.fn(({ onEvent }) => {
        emit = onEvent;
        return { close };
      }),
    };
    vi.mocked(api.listMyNotifications).mockResolvedValueOnce(page('1', [original]));
    await mount(scopeA, invalidationAdapter);
    const staleReplica = deferred<InboxPage>();
    const currentReplica = deferred<InboxPage>();
    vi.mocked(api.listMyNotifications)
      .mockReturnValueOnce(staleReplica.promise)
      .mockReturnValueOnce(currentReplica.promise);

    await act(async () => emit({ type: 'notification.changed', data: { version: '3' } }));
    expect(latest.state.watermarkVersion).toBe('1');
    expect(latest.state.items).toEqual([original]);
    await act(async () => staleReplica.resolve(page('2', [updated])));
    await flushEffects();
    expect(latest.state.watermarkVersion).toBe('1');
    expect(latest.state.items).toEqual([original]);

    await act(async () => {
      await vi.advanceTimersByTimeAsync(100);
    });
    expect(api.listMyNotifications).toHaveBeenCalledTimes(3);
    await act(async () => currentReplica.resolve(page('3', [updated])));
    expect(latest.state.watermarkVersion).toBe('3');
    expect(latest.state.snapshotVersion).toBe('3');
    expect(latest.state.items).toEqual([updated]);

    const callbackAfterClose = emit;
    await view!.unmount();
    expect(close).toHaveBeenCalledOnce();
    callbackAfterClose({ type: 'notification.changed', data: { version: '4' } });
    expect(api.listMyNotifications).toHaveBeenCalledTimes(3);
  });

  it('bounds retries when a replica never reaches the invalidation version', async () => {
    vi.useFakeTimers();
    const original = item('11111111-1111-4111-8111-111111111111');
    let emit!: (event: NotificationInvalidationEvent) => void;
    const invalidationAdapter: NotificationInvalidationAdapter = {
      subscribe: ({ onEvent }) => {
        emit = onEvent;
        return { close: vi.fn() };
      },
    };
    vi.mocked(api.listMyNotifications).mockResolvedValueOnce(page('1', [original]));
    await mount(scopeA, invalidationAdapter);
    vi.mocked(api.listMyNotifications).mockImplementation(async () => page('1', [original]));
    await act(async () => emit({ type: 'notification.changed', data: { version: '4' } }));
    await flushEffects();
    for (const delay of [100, 250, 500, 1000]) {
      await act(async () => {
        await vi.advanceTimersByTimeAsync(delay);
      });
      await flushEffects();
    }
    expect(api.listMyNotifications).toHaveBeenCalledTimes(6);
    expect(latest.state.items).toEqual([original]);
    expect(latest.state.watermarkVersion).toBe('1');
    expect(latest.state.status).toBe('populated');
    expect(latest.state.error?.kind).toBe('unavailable');
    expect(vi.getTimerCount()).toBe(0);
  });

  it('keeps a valid snapshot when refresh fails', async () => {
    const original = item('11111111-1111-4111-8111-111111111111');
    vi.mocked(api.listMyNotifications)
      .mockResolvedValueOnce(page('1', [original]))
      .mockRejectedValueOnce(new Error('temporary failure'));
    await mount();
    await act(async () => latest.refresh());
    expect(latest.state.status).toBe('populated');
    expect(latest.state.items).toEqual([original]);
    expect(latest.state.watermarkVersion).toBe('1');
    expect(latest.state.error).not.toBeNull();
  });

  it('distinguishes initial unavailable and non-retryable error states', async () => {
    vi.mocked(api.listMyNotifications).mockRejectedValueOnce(
      new NotificationApiError({
        kind: 'unavailable',
        message: 'offline',
        retryable: true,
      }),
    );
    await mount();
    await flushEffects();
    expect(latest.state.status).toBe('unavailable');

    await view!.unmount();
    view = undefined;
    vi.mocked(api.listMyNotifications).mockRejectedValueOnce(
      new NotificationApiError({
        kind: 'malformed_response',
        message: 'bad payload',
        retryable: false,
      }),
    );
    await mount(scopeB);
    await flushEffects();
    expect(latest.state.status).toBe('error');
  });

  it('aborts pending requests on unmount and ignores their late completion', async () => {
    const pending = deferred<InboxPage>();
    vi.mocked(api.listMyNotifications).mockReturnValueOnce(pending.promise);
    await mount();
    const signal = vi.mocked(api.listMyNotifications).mock.calls[0][1];
    await view!.unmount();
    expect(signal?.aborted).toBe(true);
    await act(async () =>
      pending.resolve(page('99', [item('11111111-1111-4111-8111-111111111111')])),
    );
  });

  it('aborts pending mark-read on unmount', async () => {
    const id = '11111111-1111-4111-8111-111111111111';
    vi.mocked(api.listMyNotifications).mockResolvedValueOnce(page('1', [item(id)]));
    const pendingRead = deferred<ReadState>();
    vi.mocked(api.markMyNotificationRead).mockImplementationOnce((_id, signal) => {
      signal?.addEventListener('abort', () =>
        pendingRead.reject(new DOMException('aborted', 'AbortError')),
      );
      return pendingRead.promise;
    });
    await mount();
    let read!: Promise<void>;
    await act(async () => {
      read = latest.markRead(id);
    });
    const readSignal = vi.mocked(api.markMyNotificationRead).mock.calls[0][1];
    await view!.unmount();
    expect(readSignal?.aborted).toBe(true);
    await settle(read, undefined);
  });

  it('marks unread items with bounded concurrency (<= 4) and respects deterministic (created_at, id) snapshot boundary', async () => {
    const mk = (id: string, createdAt: string, readAt: string | null = null): Notification => ({
      ...item(id, readAt),
      created_at: createdAt,
    });
    const boundaryItem = mk('44444444-4444-4444-8444-444444444444', '2026-12-10T10:00:00.500Z');
    const olderUnread = Array.from({ length: 5 }, (_, idx) =>
      mk(`11111111-1111-4111-8111-11111111111${idx}`, `2026-12-10T09:59:0${idx}.000Z`),
    );
    // Arrives during page 2 pagination: one has a newer timestamp, one has the exact same timestamp
    // as boundaryItem but a lexicographically greater UUID — both are strictly ahead of the snapshot
    // in ORDER BY created_at DESC, id DESC and MUST NOT be marked read.
    const newerByTimestamp = mk('00000000-0000-4000-8000-000000000001', '2026-12-10T10:00:01.000Z');
    const newerByIdTieBreaker = mk(
      '99999999-9999-4999-8999-999999999999',
      '2026-12-10T10:00:00.500Z',
    );
    const page2Older = mk('22222222-2222-4222-8222-222222222222', '2026-12-10T09:50:00.000Z');

    vi.mocked(api.listMyNotifications).mockImplementation(async (params) => {
      const p = params?.page ?? 1;
      if (p === 1) {
        return page('10', [boundaryItem, ...olderUnread.slice(0, 3)], {
          page: 1,
          total: 40,
          total_pages: 2,
          unread_count: 7,
        });
      }
      return page(
        '11',
        [newerByTimestamp, newerByIdTieBreaker, ...olderUnread.slice(3), page2Older],
        {
          page: 2,
          total: 40,
          total_pages: 2,
          unread_count: 9,
        },
      );
    });

    let activeWorkers = 0;
    let maxObservedConcurrency = 0;
    let remainingServerUnread = 9;
    let nextVersion = 12;
    const markedIds: string[] = [];

    vi.mocked(api.markMyNotificationRead).mockImplementation(async (id) => {
      activeWorkers += 1;
      maxObservedConcurrency = Math.max(maxObservedConcurrency, activeWorkers);
      await Promise.resolve();
      await Promise.resolve();
      activeWorkers -= 1;
      markedIds.push(id);
      remainingServerUnread -= 1;
      const ver = String(nextVersion++);
      return readState(id, ver, remainingServerUnread);
    });

    await mount();
    await flushEffects();
    expect(latest.state.unreadCount).toBe(7);

    // Final refresh after markAllRead returns authoritative remaining unread (the 2 newer items)
    vi.mocked(api.listMyNotifications)
      .mockResolvedValueOnce(
        page('10', [boundaryItem, ...olderUnread.slice(0, 3)], {
          page: 1,
          total: 40,
          total_pages: 2,
          unread_count: 7,
        }),
      )
      .mockResolvedValueOnce(
        page('11', [newerByTimestamp, newerByIdTieBreaker, ...olderUnread.slice(3), page2Older], {
          page: 2,
          total: 40,
          total_pages: 2,
          unread_count: 9,
        }),
      )
      .mockResolvedValueOnce(
        page('20', [newerByTimestamp, newerByIdTieBreaker], {
          page: 1,
          total: 40,
          total_pages: 2,
          unread_count: 2,
        }),
      );

    await act(async () => {
      await latest.markAllRead!();
    });

    expect(maxObservedConcurrency).toBeLessThanOrEqual(4);
    expect(maxObservedConcurrency).toBeGreaterThan(1);
    expect(markedIds).toHaveLength(7);
    expect(markedIds).not.toContain(newerByTimestamp.id);
    expect(markedIds).not.toContain(newerByIdTieBreaker.id);
    expect(latest.state.unreadCount).toBe(2);
    expect(latest.state.markAllPending).toBe(false);
  });

  it('continues past page 20 on repeated markAllRead invocations and reports incomplete coverage honestly', async () => {
    const oldestUnreadId = '77777777-7777-4777-8777-777777777777';
    let oldestReadAt: string | null = null;

    vi.mocked(api.listMyNotifications).mockImplementation(async (params) => {
      const p = params?.page ?? 1;
      const unread = oldestReadAt === null ? 1 : 0;
      if (p <= 20) {
        const readId = `${String(p).padStart(8, '0')}-1111-4111-8111-111111111111`;
        return page(oldestReadAt ? '3' : '1', [item(readId, '2026-12-06T02:30:00Z')], {
          page: p,
          limit: 20,
          total: 401,
          total_pages: 21,
          unread_count: unread,
        });
      }
      return page(
        oldestReadAt ? '3' : '1',
        [
          {
            ...item(oldestUnreadId, oldestReadAt),
            created_at: '2026-12-01T00:00:00Z',
          },
        ],
        {
          page: 21,
          limit: 20,
          total: 401,
          total_pages: 21,
          unread_count: unread,
        },
      );
    });

    vi.mocked(api.markMyNotificationRead).mockImplementation(async (id) => {
      oldestReadAt = '2026-12-06T03:00:00Z';
      return readState(id, '3', 0);
    });

    await mount();
    await flushEffects();
    expect(latest.state.unreadCount).toBe(1);

    // Invocation 1: scans pages 1..20 (all read), hits 20-page cap, sets continuation cursor & notice
    await act(async () => {
      await latest.markAllRead!();
    });
    expect(api.markMyNotificationRead).not.toHaveBeenCalled();
    expect(latest.state.unreadCount).toBe(1);
    expect(latest.state.markAllNotice).toContain('Scanned through page 20 of 21');

    // Invocation 2: resumes at page 21, discovers oldestUnreadId, marks it read, and reaches 0 unread
    await act(async () => {
      await latest.markAllRead!();
    });
    expect(api.markMyNotificationRead).toHaveBeenCalledTimes(1);
    expect(vi.mocked(api.markMyNotificationRead).mock.calls[0]?.[0]).toBe(oldestUnreadId);
    expect(latest.state.unreadCount).toBe(0);
    expect(latest.state.markAllNotice).toBeNull();
  });

  it('surfaces partial failures without optimistic zeroing and aborts on credential rotation', async () => {
    const id1 = '11111111-1111-4111-8111-111111111111';
    const id2 = '22222222-2222-4222-8222-222222222222';
    vi.mocked(api.listMyNotifications).mockResolvedValue(
      page('1', [item(id1), item(id2)], { unread_count: 2 }),
    );
    vi.mocked(api.markMyNotificationRead)
      .mockResolvedValueOnce(readState(id1, '2', 1))
      .mockRejectedValueOnce(
        new NotificationApiError({ kind: 'unavailable', message: 'timeout', retryable: true }),
      );

    await mount();
    await flushEffects();
    vi.mocked(api.listMyNotifications)
      .mockResolvedValueOnce(page('1', [item(id1), item(id2)], { unread_count: 2 }))
      .mockResolvedValueOnce(
        page('2', [item(id1, '2026-12-06T03:00:00Z'), item(id2)], { unread_count: 1 }),
      );

    await act(async () => {
      await latest.markAllRead!();
    });
    expect(latest.state.unreadCount).toBe(1);
    expect(latest.state.markAllNotice).toContain('1 notification could not be marked as read');

    // Credential rotation while markAllRead is in flight aborts active workers and leaves scopeB clean
    const gate = deferred<ReadState>();
    vi.mocked(api.listMyNotifications).mockResolvedValue(
      page('5', [item(id2)], { unread_count: 1 }),
    );
    vi.mocked(api.markMyNotificationRead).mockImplementationOnce((_id, signal, invalidation) => {
      const abort = () => gate.reject(new DOMException('aborted', 'AbortError'));
      signal?.addEventListener('abort', abort);
      invalidation?.signal.addEventListener('abort', abort);
      return gate.promise;
    });

    let inflight!: Promise<void>;
    await act(async () => {
      inflight = latest.markAllRead!();
    });
    await act(async () => {
      credentialSource.replace(scopeB);
    });
    await settle(inflight, undefined);
    expect(latest.state.scopeKey).toBe(scopeB);
    expect(latest.state.markAllPending).toBe(false);
    expect(latest.state.markAllNotice).toBeNull();
  });
});
