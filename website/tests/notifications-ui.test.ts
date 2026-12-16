// @vitest-environment jsdom

import { act, createElement, Fragment } from 'react';
import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest';
import {
  NotificationApiError,
  validateInboxPage,
  type ScopedNotificationApi,
} from '../src/features/notifications/api';
import { Inbox, InboxView } from '../src/features/notifications/Inbox';
import {
  useNotificationInbox,
  type NotificationInboxController,
} from '../src/features/notifications/useNotificationInbox';
import type { InboxPage, Notification, ReadState } from '../src/features/notifications/types';
import type { NotificationCredentialSource } from '../src/features/notifications/api';
import { deferred, renderReact } from './helpers/react-dom';

const token = {};
const credentialSource: NotificationCredentialSource = {
  capture: () => token,
  isCurrent: (captured) => captured === token,
  subscribe: () => () => {},
};

const ids = [
  '11111111-1111-4111-8111-111111111111',
  '22222222-2222-4222-8222-222222222222',
  '33333333-3333-4333-8333-333333333333',
  '44444444-4444-4444-8444-444444444444',
  '55555555-5555-4555-8555-555555555555',
  '66666666-6666-4666-8666-666666666666',
];

function notification(
  kind: Notification['kind'],
  id: string,
  readAt: string | null = null,
): Notification {
  const base = {
    id,
    occurred_at: '2026-12-06T02:00:00Z',
    created_at: '2026-12-06T02:00:01Z',
    read_at: readAt,
  };
  switch (kind) {
    case 'discussion_approved':
    case 'discussion_changes_requested':
    case 'discussion_rejected':
    case 'discussion_published':
    case 'discussion_liked':
    case 'discussion_commented':
    case 'discussion_replied':
    case 'premium_granted':
    case 'premium_expiring':
    case 'premium_expired':
    case 'design_graded':
    case 'user_followed':
      return { ...base, kind, reference: {} };
    case 'moderation_approved':
      return {
        ...base,
        kind,
        reference: {
          content_kind: 'problem',
          subject: '104',
          review_id: ids[1],
          decision_id: ids[2],
        },
      };
    case 'moderation_changes_requested':
      return {
        ...base,
        kind,
        reference: {
          content_kind: 'quiz',
          subject: ids[2],
          review_id: ids[1],
          decision_id: ids[3],
        },
      };
    case 'moderation_rejected':
      return {
        ...base,
        kind,
        reason_category: 'quality',
        reference: {
          content_kind: 'problem',
          subject: '105',
          review_id: ids[1],
          decision_id: ids[2],
        },
      };
    case 'precheck_failed':
      return {
        ...base,
        kind,
        reference: { content_kind: 'quiz', subject: ids[3], review_id: ids[1] },
      };
    case 'moderator_digest':
      return {
        ...base,
        kind,
        reference: { local_date: '2026-12-06', problem_count: 3, quiz_count: 2 },
      };
    case 'contest_starting_soon':
      return {
        ...base,
        kind,
        reference: {
          contest_id: ids[4],
          schedule_revision: '7',
          starts_at: '2026-12-07T05:00:00Z',
        },
      };
  }
}

function page(items: Notification[], options: Partial<InboxPage> = {}): InboxPage {
  return {
    items,
    page: 1,
    limit: 2,
    total: items.length,
    total_pages: 1,
    version: '1',
    unread_count: items.filter((item) => item.read_at === null).length,
    ...options,
  };
}

function readState(id: string, version: string, unread_count: number): ReadState {
  return { id, read_at: '2026-12-06T03:00:00Z', version, unread_count };
}

let api: ScopedNotificationApi;
let view: Awaited<ReturnType<typeof renderReact>> | undefined;

beforeEach(() => {
  vi.stubGlobal('IS_REACT_ACT_ENVIRONMENT', true);
  api = {
    listMyNotifications: vi.fn(async () => page([])),
    getMyNotificationUnreadCount: vi.fn(async () => ({ unread_count: 0, version: '1' })),
    markMyNotificationRead: vi.fn(async (id) => readState(id, '2', 0)),
  };
});

afterEach(async () => {
  await view?.unmount();
  view = undefined;
  vi.useRealTimers();
  vi.restoreAllMocks();
  vi.unstubAllGlobals();
});

async function mount() {
  view = await renderReact(createElement(Inbox, { credentialSource, api }));
}

async function flush() {
  await act(async () => {
    await Promise.resolve();
    await Promise.resolve();
  });
}

describe('Notification Inbox UI', () => {
  it('shares the parent controller and subscription across count display, read, refresh and view remount', async () => {
    const subscribe = vi.fn(() => () => {});
    const source = { ...credentialSource, subscribe };
    const close = vi.fn();
    const invalidationAdapter = { subscribe: vi.fn(() => ({ close })) };
    vi.mocked(api.listMyNotifications).mockResolvedValue(
      page([notification('moderation_approved', ids[0])]),
    );
    function SharedInbox({ visible }: { visible: boolean }) {
      const inbox = useNotificationInbox({ credentialSource: source, api, invalidationAdapter });
      return createElement(
        Fragment,
        null,
        createElement('output', { 'aria-label': 'Shared unread count' }, inbox.state.unreadCount),
        visible ? createElement(InboxView, { inbox }) : null,
      );
    }
    view = await renderReact(createElement(SharedInbox, { visible: true }));
    expect(subscribe).toHaveBeenCalledOnce();
    expect(invalidationAdapter.subscribe).toHaveBeenCalledOnce();
    expect(api.listMyNotifications).toHaveBeenCalledOnce();
    await act(async () =>
      view!.container
        .querySelector<HTMLButtonElement>('[aria-label="Mark Contribution approved as read"]')!
        .click(),
    );
    expect(api.markMyNotificationRead).toHaveBeenCalledExactlyOnceWith(
      ids[0],
      expect.any(AbortSignal),
      expect.anything(),
    );
    expect(view.container.querySelector('output')?.textContent).toBe('0');
    expect(view.container.textContent).toContain('0 unread');
    expect(view.container.querySelector('[aria-label="Read"]')).not.toBeNull();
    await view.rerender(createElement(SharedInbox, { visible: false }));
    await view.rerender(createElement(SharedInbox, { visible: true }));
    expect(view.container.textContent).toContain('0 unread');
    expect(subscribe).toHaveBeenCalledOnce();
    expect(invalidationAdapter.subscribe).toHaveBeenCalledOnce();
    expect(api.listMyNotifications).toHaveBeenCalledOnce();
    expect(close).not.toHaveBeenCalled();
    vi.mocked(api.listMyNotifications).mockResolvedValueOnce(
      page([notification('moderation_approved', ids[0], '2026-12-06T03:00:00Z')], {
        version: '2',
        unread_count: 0,
      }),
    );
    await act(async () =>
      view!.container
        .querySelector<HTMLButtonElement>('[aria-label="Refresh notifications"]')!
        .click(),
    );
    expect(api.listMyNotifications).toHaveBeenCalledTimes(2);
    await view.unmount();
    expect(close).toHaveBeenCalledOnce();
  });

  it('delegates pagination to the supplied controller and keeps only pending presentation state', async () => {
    const pending = deferred<void>();
    const inbox: NotificationInboxController = {
      state: {
        scopeKey: token,
        status: 'populated',
        items: [notification('moderation_approved', ids[0])],
        page: 1,
        limit: 2,
        total: 3,
        totalPages: 2,
        unreadCount: 3,
        watermarkVersion: '9007199254740993',
        snapshotVersion: '9007199254740993',
        pendingReadIds: {},
        error: null,
        conflictError: null,
      },
      loadPage: vi.fn(() => pending.promise),
      refresh: vi.fn(async () => {}),
      markRead: vi.fn(async () => {}),
    };
    view = await renderReact(createElement(InboxView, { inbox }));
    expect(view.container.querySelector('main')).toBeNull();
    expect(view.container.querySelector('section[aria-labelledby]')).not.toBeNull();
    const loadMore = [...view.container.querySelectorAll('button')].find(
      (button) => button.textContent === 'Load more',
    )!;
    await act(async () => loadMore.click());
    expect(loadMore.disabled).toBe(true);
    expect(loadMore.textContent).toBe('Loading more…');
    expect(view.container.textContent).toContain('3 unread');
    await act(async () => loadMore.click());
    expect(inbox.loadPage).toHaveBeenCalledExactlyOnceWith(2, true);
    expect(api.listMyNotifications).not.toHaveBeenCalled();

    // A replacement account must not inherit the retired account's pending UI,
    // and completion of that old request must not unlock the new request.
    const replacementPending = deferred<void>();
    const replacement = {
      ...inbox,
      state: { ...inbox.state, scopeKey: {} },
      loadPage: vi.fn(() => replacementPending.promise),
    };
    await view.rerender(createElement(InboxView, { inbox: replacement }));
    expect(loadMore.disabled).toBe(false);
    await act(async () => loadMore.click());
    expect(replacement.loadPage).toHaveBeenCalledExactlyOnceWith(2, true);
    expect(loadMore.disabled).toBe(true);
    await act(async () => pending.resolve());
    expect(loadMore.disabled).toBe(true);
    await act(async () => replacementPending.resolve());
    expect(loadMore.disabled).toBe(false);
    const next = { ...inbox, state: { ...inbox.state, page: 2, unreadCount: 1 } };
    await view.rerender(createElement(InboxView, { inbox: next }));
    expect(view.container.textContent).toContain('1 unread');
    expect(view.container.textContent).not.toContain('Load more');
    expect(inbox.loadPage).toHaveBeenCalledOnce();
  });

  it('renders controlled content for all six notification kinds', async () => {
    vi.useFakeTimers({ toFake: ['Date'] });
    vi.setSystemTime(new Date('2026-12-07T04:59:59Z'));
    const items = [
      notification('moderation_approved', ids[0]),
      notification('moderation_changes_requested', ids[1]),
      notification('moderation_rejected', ids[2]),
      notification('precheck_failed', ids[3]),
      notification('moderator_digest', ids[4]),
      notification('contest_starting_soon', ids[5]),
    ];
    vi.mocked(api.listMyNotifications).mockResolvedValueOnce(
      page(items, { total: 6, total_pages: 1 }),
    );
    await mount();
    await flush();
    const text = view!.container.textContent ?? '';
    for (const expected of [
      'Contribution approved',
      'Changes requested',
      'Contribution not approved',
      'Automated checks need attention',
      'Moderator activity digest',
      'Contest starting soon',
    ])
      expect(text).toContain(expected);
    expect(
      view!.container.querySelectorAll('ul[aria-label="Notification list"] > li'),
    ).toHaveLength(6);
  });

  it('keeps the scheduled UTC start visible as an open reminder reaches its start', async () => {
    vi.useFakeTimers({ toFake: ['Date', 'setTimeout', 'clearTimeout'] });
    vi.setSystemTime(new Date('2026-12-07T04:59:59Z'));
    const item = notification('contest_starting_soon', ids[0]);
    vi.mocked(api.listMyNotifications).mockResolvedValueOnce(page([item]));
    await mount();
    await flush();
    const row = view!.container.querySelector('li')!;
    const start = new Intl.DateTimeFormat(undefined, {
      dateStyle: 'medium',
      timeStyle: 'long',
      timeZone: 'UTC',
    }).format(new Date('2026-12-07T05:00:00Z'));
    await act(async () => {
      await vi.advanceTimersByTimeAsync(999);
    });
    expect(row.textContent).toContain('Contest starting soon');
    expect(row.textContent).toContain(start);
    await act(async () => {
      await vi.advanceTimersByTimeAsync(1);
    });
    expect(row.textContent).toContain('Contest started');
    expect(row.textContent).not.toContain('starting soon');
    expect(row.textContent).toContain(start);
    expect(row.querySelector('a')?.getAttribute('href')).toBe(`/contests/${ids[4]}`);
    expect(api.listMyNotifications).toHaveBeenCalledOnce();
    expect(api.markMyNotificationRead).not.toHaveBeenCalled();
  });

  it('handles late visibility and invalid calendar dates without claiming an upcoming contest', async () => {
    vi.useFakeTimers({ toFake: ['Date'] });
    vi.setSystemTime(new Date('2026-12-08T05:00:00Z'));
    const late = notification('contest_starting_soon', ids[0]);
    const invalid = notification('contest_starting_soon', ids[1]);
    if (invalid.kind !== 'contest_starting_soon') throw new Error('Expected contest reminder');
    invalid.reference.starts_at = '2027-02-30T05:00:00Z';
    vi.mocked(api.listMyNotifications).mockResolvedValueOnce(page([late, invalid]));
    await mount();
    await flush();
    const rows = Array.from(view!.container.querySelectorAll('li'));
    expect(rows.find((row) => row.textContent?.includes('Contest started'))?.textContent).toContain(
      'Scheduled for',
    );
    expect(
      rows.find((row) => row.textContent?.includes('Contest reminder'))?.textContent,
    ).toContain('Scheduled start unavailable');
    expect(view!.container.textContent).not.toContain('starting soon');
  });

  it('does not round a fractional start down and cancels a pending transition on unmount', async () => {
    vi.useFakeTimers({ toFake: ['Date', 'setTimeout', 'clearTimeout'] });
    vi.setSystemTime(new Date('2026-12-07T05:00:00Z'));
    const item = notification('contest_starting_soon', ids[0]);
    if (item.kind !== 'contest_starting_soon') throw new Error('Expected contest reminder');
    item.reference.starts_at = '2026-12-07T05:00:00.000001Z';
    vi.mocked(api.listMyNotifications).mockResolvedValueOnce(page([item]));
    await mount();
    await flush();
    expect(view!.container.textContent).toContain('Contest starting soon');
    expect(vi.getTimerCount()).toBeGreaterThan(0);
    await view!.unmount();
    view = undefined;
    expect(vi.getTimerCount()).toBe(0);
  });

  it('routes only exact supported Problem IDs and leaves Quiz authors out of staff routes', async () => {
    const safe = notification('moderation_approved', ids[0]);
    const large = notification('moderation_rejected', ids[1]);
    if (large.kind !== 'moderation_rejected') throw new Error('expected rejection');
    large.reference.subject = '9223372036854775807';
    vi.mocked(api.listMyNotifications).mockResolvedValueOnce(
      page([safe, large, notification('moderation_changes_requested', ids[2])]),
    );
    const fetch = vi.fn();
    vi.stubGlobal('fetch', fetch);
    await mount();
    expect(
      [...view!.container.querySelectorAll('a')].map((link) => link.getAttribute('href')),
    ).toEqual(['/contributions/104']);
    expect(view!.container.textContent).toContain('9223372036854775807');
    expect(view!.container.textContent).not.toContain('View review details');
    const notices = view!.container.querySelectorAll('ul[aria-label="Notification list"] > li');
    expect(notices).toHaveLength(3);
    for (const row of notices) expect(row.textContent).toContain('Review details are unavailable.');
    expect(fetch).not.toHaveBeenCalled();
    expect(api.markMyNotificationRead).not.toHaveBeenCalled();
  });

  it('discards rows and stale read replies on a REST denial before refresh', async () => {
    const read = deferred<ReadState>();
    const retry = deferred<InboxPage>();
    vi.mocked(api.markMyNotificationRead).mockReturnValueOnce(read.promise);
    vi.mocked(api.listMyNotifications)
      .mockResolvedValueOnce(page([notification('moderation_approved', ids[0])]))
      .mockRejectedValueOnce(
        new NotificationApiError({ kind: 'forbidden', message: 'private', retryable: false }),
      )
      .mockReturnValueOnce(retry.promise);
    await mount();
    const refresh = view!.container.querySelector<HTMLButtonElement>(
      '[aria-label="Refresh notifications"]',
    )!;
    await act(async () =>
      view!.container
        .querySelector<HTMLButtonElement>('[aria-label="Mark Contribution approved as read"]')!
        .click(),
    );
    await act(async () => refresh.click());
    await act(async () => read.resolve(readState(ids[0], '2', 0)));
    expect(view!.container.textContent).toContain('Your account cannot access notifications.');
    expect(view!.container.textContent).not.toContain('Contribution approved');
    expect(view!.container.textContent).not.toContain('0 unread');
    await act(async () => refresh.click());
    expect(view!.container.textContent).not.toContain('Contribution approved');
    await act(async () => retry.resolve(page([], { version: '3' })));
    expect(view!.container.textContent).toContain('You’re all caught up');
  });

  it('rejects an older page response after mark-read loses access', async () => {
    const pending = deferred<InboxPage>();
    const snapshot = page([notification('moderation_approved', ids[0])]);
    vi.mocked(api.listMyNotifications)
      .mockResolvedValueOnce(snapshot)
      .mockReturnValueOnce(pending.promise);
    vi.mocked(api.markMyNotificationRead).mockRejectedValueOnce(
      new NotificationApiError({ kind: 'forbidden', message: 'private', retryable: false }),
    );
    await mount();
    await act(async () =>
      view!.container
        .querySelector<HTMLButtonElement>('[aria-label="Refresh notifications"]')!
        .click(),
    );
    await act(async () =>
      view!.container
        .querySelector<HTMLButtonElement>('[aria-label="Mark Contribution approved as read"]')!
        .click(),
    );
    await act(async () => pending.resolve(snapshot));
    expect(view!.container.textContent).toContain('Your account cannot access notifications.');
    expect(view!.container.textContent).not.toContain('Contribution approved');
  });

  it('shows accessible loading, empty, unavailable, and error states', async () => {
    const pending = deferred<InboxPage>();
    vi.mocked(api.listMyNotifications).mockReturnValueOnce(pending.promise);
    await mount();
    expect(
      view!.container.querySelector('[role="status"][aria-busy]')?.getAttribute('aria-busy'),
    ).toBe('true');
    await act(async () => pending.resolve(page([])));
    expect(view!.container.textContent).toContain('You’re all caught up');

    vi.mocked(api.listMyNotifications).mockRejectedValueOnce(
      new NotificationApiError({ kind: 'network', message: 'offline', retryable: true }),
    );
    await act(async () =>
      view!.container
        .querySelector<HTMLButtonElement>('[aria-label="Refresh notifications"]')!
        .click(),
    );
    expect(view!.container.textContent).toContain('Could not connect to notifications');

    vi.mocked(api.listMyNotifications).mockRejectedValueOnce(
      new NotificationApiError({
        kind: 'bad_request',
        message: 'internal detail',
        retryable: false,
      }),
    );
    await act(async () => view!.container.querySelector<HTMLButtonElement>('button')!.click());
    expect(view!.container.textContent).toContain('Could not load notifications');
    expect(view!.container.textContent).not.toContain('internal detail');
    expect(view!.container.querySelector('[role="alert"]')).not.toBeNull();
  });

  it('hides cached rows on a session error and offers a sign-in action', async () => {
    vi.mocked(api.listMyNotifications).mockResolvedValueOnce(
      page([notification('moderation_approved', ids[0])], { unread_count: 1 }),
    );
    await mount();
    expect(view!.container.textContent).toContain('Contribution approved');
    vi.mocked(api.listMyNotifications).mockRejectedValueOnce(
      new NotificationApiError({
        kind: 'unauthorized',
        message: 'private fixture',
        retryable: false,
      }),
    );
    await act(async () =>
      view!.container
        .querySelector<HTMLButtonElement>('[aria-label="Refresh notifications"]')!
        .click(),
    );
    expect(view!.container.textContent).toContain('Your session expired');
    expect(view!.container.textContent).not.toContain('Contribution approved');
    expect(view!.container.textContent).not.toContain('1 unread');
    expect(view!.container.querySelector('a[href="/login"]')?.textContent).toBe('Sign in');
  });

  it('renders unread/read and per-notification pending state and marks read authoritatively', async () => {
    const id = ids[0];
    const result = deferred<ReadState>();
    vi.mocked(api.listMyNotifications).mockResolvedValueOnce(
      page(
        [
          notification('moderation_approved', id),
          notification('precheck_failed', ids[1], '2026-12-05T00:00:00Z'),
        ],
        { unread_count: 1 },
      ),
    );
    vi.mocked(api.markMyNotificationRead).mockReturnValueOnce(result.promise);
    await mount();
    await flush();
    const button = view!.container.querySelector<HTMLButtonElement>(
      `button[aria-label="Mark Contribution approved as read"]`,
    )!;
    await act(async () => button.click());
    expect(view!.container.textContent).toContain('Marking…');
    expect(view!.container.textContent).toContain('1 unread');
    expect(button.getAttribute('aria-disabled')).toBe('true');
    await act(async () => result.resolve(readState(id, '2', 0)));
    expect(view!.container.textContent).toContain('0 unread');
    expect(view!.container.querySelector('[aria-label="Read"]')).not.toBeNull();
  });

  it('retries errors, refreshes, and loads the next page', async () => {
    vi.mocked(api.listMyNotifications)
      .mockRejectedValueOnce(
        new NotificationApiError({ kind: 'network', message: 'offline', retryable: true }),
      )
      .mockResolvedValueOnce(
        page([notification('moderation_approved', ids[0])], { total: 3, total_pages: 2 }),
      )
      .mockResolvedValueOnce(
        page([notification('moderation_approved', ids[0])], { total: 3, total_pages: 2 }),
      )
      .mockResolvedValueOnce(
        page([notification('moderator_digest', ids[1])], { page: 2, total: 3, total_pages: 2 }),
      );
    await mount();
    await flush();
    await act(async () => view!.container.querySelector<HTMLButtonElement>('button')!.click());
    expect(view!.container.textContent).toContain('Contribution approved');
    await act(async () =>
      view!.container
        .querySelector<HTMLButtonElement>(`button[aria-label="Refresh notifications"]`)!
        .click(),
    );
    expect(vi.mocked(api.listMyNotifications).mock.calls.at(-1)?.[0]).toEqual({
      page: 1,
      limit: 2,
    });
    const loadMoreButton = [...view!.container.querySelectorAll<HTMLButtonElement>('button')].find(
      (button) => button.textContent === 'Load more',
    );
    expect(loadMoreButton).toBeDefined();
    await act(async () => loadMoreButton!.click());
    expect(vi.mocked(api.listMyNotifications).mock.calls.at(-1)?.[0]).toEqual({
      page: 2,
      limit: 2,
    });
    expect(view!.container.textContent).toContain('Moderator activity digest');
  });

  it('uses only an allowlisted internal contest path and ignores payload URLs/HTML', async () => {
    const raw = {
      items: [
        {
          id: ids[5],
          kind: 'contest_starting_soon',
          occurred_at: '2026-12-06T02:00:00Z',
          created_at: '2026-12-06T02:00:01Z',
          read_at: null,
          reference: {
            contest_id: ids[4],
            schedule_revision: '7',
            starts_at: '2026-12-07T05:00:00Z',
            href: 'https://evil.example/path',
            html: '<img src=x onerror=alert(1)>',
            premium_comment: 'hidden internal text',
          },
        },
      ],
      page: 1,
      limit: 2,
      total: 1,
      total_pages: 1,
      version: '1',
      unread_count: 1,
    };
    vi.mocked(api.listMyNotifications).mockResolvedValueOnce(validateInboxPage(raw));
    await mount();
    await flush();
    const links = [...view!.container.querySelectorAll('a')];
    expect(links.map((link) => link.getAttribute('href'))).toEqual([`/contests/${ids[4]}`]);
    expect(view!.container.querySelector('img')).toBeNull();
    expect(view!.container.textContent).not.toContain('hidden internal text');
    expect(view!.container.innerHTML).not.toContain('evil.example');
  });

  it('uses semantic landmarks, labeled controls, and keyboard-operable native buttons', async () => {
    vi.mocked(api.listMyNotifications).mockResolvedValueOnce(
      page([notification('moderation_approved', ids[0])]),
    );
    await mount();
    await flush();
    expect(view!.container.querySelector('main')).not.toBeNull();
    expect(view!.container.querySelector('h1')?.textContent).toBe('Notifications');
    expect(
      view!.container.querySelector('button[aria-label="Refresh notifications"]'),
    ).not.toBeNull();
    expect(view!.container.querySelector('li[data-unread="true"]')).not.toBeNull();
  });
});

it('allows an identity-free follower notice and rejects unexpected reference data', () => {
  const item = notification('user_followed', ids[0]);
  expect(validateInboxPage(page([item])).items[0]).toEqual(item);
  expect(() =>
    validateInboxPage(
      page([{ ...item, reference: { follower_id: ids[1] } } as unknown as Notification]),
    ),
  ).toThrow();
});

it.each([
  'premium_granted',
  'premium_expiring',
  'premium_expired',
  'design_graded',
  'discussion_approved',
  'discussion_changes_requested',
  'discussion_rejected',
  'discussion_published',
  'discussion_liked',
  'discussion_commented',
  'discussion_replied',
] as const)('accepts only empty references for %s', (kind) => {
  const item = notification(kind, ids[0]);
  expect(validateInboxPage(page([item])).items[0]).toEqual(item);
  for (const extra of [{ reference: { post_id: ids[1] } }, { reason_category: 'quality' }]) {
    expect(() =>
      validateInboxPage(page([{ ...item, ...extra } as unknown as Notification])),
    ).toThrow();
  }
});
