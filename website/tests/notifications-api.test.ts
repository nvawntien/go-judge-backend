// @vitest-environment jsdom
import { act, createElement } from 'react';
import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest';
import { AuthProvider, useAuth } from '../src/components/AuthProvider';
import { Inbox } from '../src/features/notifications/Inbox';
import type { NotificationInvalidationEvent } from '../src/features/notifications/types';
import {
  NotificationApiError,
  StaleNotificationScopeError,
  createScopedNotificationApi,
} from '../src/features/notifications/api';
import type { NotificationCredentialSource } from '../src/features/notifications/api';
import { deferred, renderReact } from './helpers/react-dom';

const ITEM_ID = '11111111-1111-4111-8111-111111111111';
const REVIEW_ID = '22222222-2222-4222-8222-222222222222';
const DECISION_ID = '33333333-3333-4333-8333-333333333333';
const CONTEST_ID = '44444444-4444-4444-8444-444444444444';

const SCOPE_A = {};
const SCOPE_A_REPLACEMENT = {};
const SCOPE_B = {};

function makeCredentialSource(
  getToken: () => object | null = () => SCOPE_A,
): NotificationCredentialSource {
  const listeners = new Set<() => void>();
  return {
    capture: getToken,
    isCurrent: (token) => getToken() === token,
    subscribe: (listener) => {
      listeners.add(listener);
      return () => listeners.delete(listener);
    },
  };
}

function makeModerationItem() {
  return {
    id: ITEM_ID,
    kind: 'moderation_rejected',
    reference: {
      content_kind: 'problem',
      subject: '9007199254740993',
      review_id: REVIEW_ID,
      decision_id: DECISION_ID,
    },
    reason_category: 'quality',
    occurred_at: '2026-12-06T02:00:00Z',
    created_at: '2026-12-06T02:00:01Z',
    read_at: null,
  };
}

function makeInboxPayload(overrides: Record<string, unknown> = {}) {
  return {
    status: 'success',
    code: 20000,
    msg: '',
    data: {
      items: [makeModerationItem()],
      page: 1,
      limit: 20,
      total: 1,
      total_pages: 1,
      version: '9223372036854775807',
      unread_count: 1,
      ...overrides,
    },
  };
}

let fetchMock: ReturnType<typeof vi.fn>;
let authView: Awaited<ReturnType<typeof renderReact>> | undefined;
let authCredentials: NotificationCredentialSource | undefined;

function AuthConsumer() {
  authCredentials = useAuth().notificationCredentials;
  return null;
}

beforeEach(() => {
  fetchMock = vi.fn();
  vi.stubGlobal('IS_REACT_ACT_ENVIRONMENT', true);
  vi.spyOn(document, 'visibilityState', 'get').mockReturnValue('visible');
  vi.spyOn(document, 'hasFocus').mockReturnValue(true);
  window.localStorage.clear();
  window.localStorage.setItem(
    'astracode.auth.credential-epoch.v1',
    JSON.stringify({
      nonce: crypto.randomUUID(),
      phase: 'settled',
    }),
  );
  vi.stubGlobal('localStorage', window.localStorage);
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
  vi.stubGlobal('fetch', fetchMock);
});

afterEach(async () => {
  await authView?.unmount();
  authView = undefined;
  authCredentials = undefined;
  vi.restoreAllMocks();
  vi.unstubAllGlobals();
});

describe('deterministic Inbox REST and invalidation composition', () => {
  it('loads coherent REST snapshots after SSE-shaped invalidation and marks read via real API', async () => {
    // Transport and event delivery are doubles: this proves client composition, not live SQL/SSE/browser.
    let version = '9007199254740993';
    let unreadCount = 0;
    let readAt: string | null = null;
    let emit!: (event: NotificationInvalidationEvent) => void;
    const close = vi.fn();
    fetchMock.mockImplementation(async (url: string, init: RequestInit) => {
      if (init.method === 'PATCH') {
        expect(url).toBe(`/api/v1/notifications/${ITEM_ID}/read`);
        expect(JSON.parse(init.body as string)).toEqual({ is_read: true });
        version = '9007199254740995';
        unreadCount = 0;
        readAt = '2026-12-06T03:00:00Z';
        return Response.json({
          status: 'success',
          code: 20000,
          msg: '',
          data: { id: ITEM_ID, read_at: readAt, version, unread_count: unreadCount },
        });
      }
      expect(url).toBe('/api/v1/notifications?page=1&limit=20');
      const items =
        version === '9007199254740993' ? [] : [{ ...makeModerationItem(), read_at: readAt }];
      return Response.json(
        makeInboxPayload({
          items,
          total: items.length,
          total_pages: items.length ? 1 : 0,
          version,
          unread_count: unreadCount,
        }),
      );
    });
    const source = makeCredentialSource();
    authView = await renderReact(
      createElement(Inbox, {
        credentialSource: source,
        api: createScopedNotificationApi(source),
        invalidationAdapter: {
          subscribe: ({ onEvent }) => {
            emit = onEvent;
            return { close };
          },
        },
      }),
    );
    expect(authView.container.textContent).toContain('0 unread');
    expect(authView.container.textContent).toContain('all caught up');

    // A durable server change is represented by the new response fixture, independent of live producers.
    version = '9007199254740994';
    unreadCount = 1;
    await act(async () => emit({ type: 'notification.changed', data: { version } }));
    expect(authView.container.textContent).toContain('1 unread');
    const markRead = authView.container.querySelector(
      'button[aria-label="Mark Contribution not approved as read"]',
    );
    expect(markRead).not.toBeNull();
    await act(async () => (markRead as HTMLButtonElement).click());
    expect(authView.container.textContent).toContain('0 unread');
    expect(authView.container.querySelector('li[data-unread="false"]')).not.toBeNull();

    await act(async () =>
      emit({
        type: 'notification.snapshot',
        data: { version: '9007199254740994', unread_count: 1 },
      }),
    );
    expect(authView.container.textContent).toContain('0 unread');
    expect(fetchMock).toHaveBeenCalledTimes(3);
    await authView.unmount();
    authView = undefined;
    expect(close).toHaveBeenCalledOnce();
  });
});

describe('scoped notification API requests and pagination', () => {
  it('sends expected URL, pagination defaults, credentials, and cache mode', async () => {
    fetchMock.mockResolvedValueOnce(Response.json(makeInboxPayload(), { status: 200 }));
    const api = createScopedNotificationApi(makeCredentialSource(() => SCOPE_A));

    const page = await api.listMyNotifications();

    expect(fetchMock).toHaveBeenCalledTimes(1);
    const [url, init] = fetchMock.mock.calls[0] as [string, RequestInit];
    expect(url).toBe('/api/v1/notifications?page=1&limit=20');
    expect(init.method).toBe('GET');
    expect(init.credentials).toBe('include');
    expect(init.cache).toBe('no-store');
    expect(page.version).toBe('9223372036854775807');
    expect(page.items[0].reference).toMatchObject({ subject: '9007199254740993' });
  });

  it('rejects out-of-range pagination before issuing a request', async () => {
    const api = createScopedNotificationApi(makeCredentialSource(() => SCOPE_A));

    await expect(api.listMyNotifications({ page: 0 })).rejects.toMatchObject({
      detail: { kind: 'bad_request', retryable: false },
    });
    await expect(api.listMyNotifications({ limit: 101 })).rejects.toMatchObject({
      detail: { kind: 'bad_request', retryable: false },
    });
    await expect(api.listMyNotifications({ limit: 0 })).rejects.toMatchObject({
      detail: { kind: 'bad_request', retryable: false },
    });
    expect(fetchMock).not.toHaveBeenCalled();
  });

  it.each([
    [{ page: 2 }, {}],
    [{ limit: 10 }, {}],
    [{}, { total: 0, total_pages: 0, unread_count: 0 }],
    [{}, { total_pages: 2 }],
    [{}, { unread_count: 2 }],
    [{}, { items: [] }],
  ])('rejects mismatched or inconsistent results for %j with %j', async (query, response) => {
    fetchMock.mockResolvedValueOnce(Response.json(makeInboxPayload(response)));
    const api = createScopedNotificationApi(makeCredentialSource());
    await expect(api.listMyNotifications(query)).rejects.toMatchObject({
      detail: { kind: 'malformed_response', retryable: false },
    });
  });

  it('accepts empty pages past the end with the owner-wide unread count', async () => {
    fetchMock.mockResolvedValueOnce(Response.json(makeInboxPayload({ page: 2, items: [] })));
    const api = createScopedNotificationApi(makeCredentialSource());
    await expect(api.listMyNotifications({ page: 2 })).resolves.toMatchObject({
      page: 2,
      items: [],
      total: 1,
      total_pages: 1,
      unread_count: 1,
    });
  });

  it('fetches unread-count and sends exact mark-read body', async () => {
    fetchMock
      .mockResolvedValueOnce(
        Response.json(
          { status: 'success', code: 20000, msg: '', data: { unread_count: 2, version: '5' } },
          { status: 200 },
        ),
      )
      .mockResolvedValueOnce(
        Response.json(
          {
            status: 'success',
            code: 20000,
            msg: '',
            data: {
              id: ITEM_ID,
              read_at: '2026-12-06T02:01:00Z',
              version: '6',
              unread_count: 1,
            },
          },
          { status: 200 },
        ),
      );

    const api = createScopedNotificationApi(makeCredentialSource(() => SCOPE_A));
    const count = await api.getMyNotificationUnreadCount();
    const read = await api.markMyNotificationRead(ITEM_ID);

    expect(count).toEqual({ unread_count: 2, version: '5' });
    expect(read).toEqual({
      id: ITEM_ID,
      read_at: '2026-12-06T02:01:00Z',
      version: '6',
      unread_count: 1,
    });

    const [countUrl, countInit] = fetchMock.mock.calls[0] as [string, RequestInit];
    expect(countUrl).toBe('/api/v1/notifications/unread-count');
    expect(countInit.method).toBe('GET');

    const [readUrl, readInit] = fetchMock.mock.calls[1] as [string, RequestInit];
    expect(readUrl).toBe(`/api/v1/notifications/${ITEM_ID}/read`);
    expect(readInit.method).toBe('PATCH');
    expect(JSON.parse(readInit.body as string)).toEqual({ is_read: true });
  });

  it('validates contest_starting_soon and moderator_digest items accurately', async () => {
    fetchMock.mockResolvedValueOnce(
      Response.json(
        makeInboxPayload({
          total: 2,
          items: [
            {
              id: ITEM_ID,
              kind: 'contest_starting_soon',
              reference: {
                contest_id: CONTEST_ID,
                schedule_revision: '9007199254740993',
                starts_at: '2026-12-07T09:00:00Z',
              },
              occurred_at: '2026-12-06T02:00:00Z',
              created_at: '2026-12-06T02:00:01Z',
              read_at: null,
            },
            {
              id: REVIEW_ID,
              kind: 'moderator_digest',
              reference: {
                local_date: '2026-12-06',
                problem_count: 3,
                quiz_count: 1,
              },
              occurred_at: '2026-12-06T09:00:00Z',
              created_at: '2026-12-06T09:00:01Z',
              read_at: '2026-12-06T09:05:00Z',
            },
          ],
        }),
        { status: 200 },
      ),
    );

    const api = createScopedNotificationApi(makeCredentialSource(() => SCOPE_B));
    const page = await api.listMyNotifications();
    expect(page.items).toHaveLength(2);
    expect(page.items[0].kind).toBe('contest_starting_soon');
    expect(page.items[1].kind).toBe('moderator_digest');
  });
});

describe('runtime validation and error classification', () => {
  it('rejects empty, non-JSON, and malformed JSON 200 responses as malformed_response', async () => {
    const api = createScopedNotificationApi(makeCredentialSource(() => SCOPE_A));

    fetchMock.mockResolvedValueOnce(new Response('', { status: 200 }));
    await expect(api.getMyNotificationUnreadCount()).rejects.toMatchObject({
      detail: { kind: 'malformed_response', retryable: false },
    });

    fetchMock.mockResolvedValueOnce(new Response('<html>gateway</html>', { status: 200 }));
    await expect(api.getMyNotificationUnreadCount()).rejects.toMatchObject({
      detail: { kind: 'malformed_response', retryable: false },
    });

    fetchMock.mockResolvedValueOnce(new Response('{invalid', { status: 200 }));
    await expect(api.getMyNotificationUnreadCount()).rejects.toMatchObject({
      detail: { kind: 'malformed_response', retryable: false },
    });
  });

  it('rejects invalid content_kind, invalid version, and invalid kind', async () => {
    const api = createScopedNotificationApi(makeCredentialSource(() => SCOPE_A));

    const badContentKind = makeModerationItem();
    badContentKind.reference.content_kind = 'article';
    fetchMock.mockResolvedValueOnce(
      Response.json(makeInboxPayload({ items: [badContentKind] }), { status: 200 }),
    );
    await expect(api.listMyNotifications()).rejects.toMatchObject({
      detail: { kind: 'malformed_response', retryable: false },
    });

    fetchMock.mockResolvedValueOnce(
      Response.json(makeInboxPayload({ version: '01' }), { status: 200 }),
    );
    await expect(api.listMyNotifications()).rejects.toMatchObject({
      detail: { kind: 'malformed_response', retryable: false },
    });

    fetchMock.mockResolvedValueOnce(
      Response.json(makeInboxPayload({ version: '9223372036854775808' }), { status: 200 }),
    );
    await expect(api.listMyNotifications()).rejects.toMatchObject({
      detail: { kind: 'malformed_response', retryable: false },
    });

    fetchMock.mockResolvedValueOnce(
      Response.json(
        makeInboxPayload({ items: [{ ...makeModerationItem(), kind: 'unknown_kind' }] }),
        { status: 200 },
      ),
    );
    await expect(api.listMyNotifications()).rejects.toMatchObject({
      detail: { kind: 'malformed_response', retryable: false },
    });
  });

  it('validates real calendar dates, leap years, and strict UTC RFC3339 timestamps', async () => {
    const api = createScopedNotificationApi(makeCredentialSource(() => SCOPE_A));

    fetchMock.mockResolvedValueOnce(
      Response.json(
        makeInboxPayload({
          items: [
            {
              id: ITEM_ID,
              kind: 'moderator_digest',
              reference: { local_date: '2024-02-29', problem_count: 0, quiz_count: 0 },
              occurred_at: '2024-02-29T23:59:59.123Z',
              created_at: '2024-02-29T00:00:00Z',
              read_at: null,
            },
          ],
        }),
        { status: 200 },
      ),
    );
    const leapDay = await api.listMyNotifications();
    expect(leapDay.items[0].kind).toBe('moderator_digest');

    const invalidResponses = [
      makeInboxPayload({
        items: [{ ...makeModerationItem(), occurred_at: '2026-02-30T02:00:00Z' }],
      }),
      makeInboxPayload({
        items: [{ ...makeModerationItem(), occurred_at: '2026-12-06 02:00:00Z' }],
      }),
      makeInboxPayload({ items: [{ ...makeModerationItem(), occurred_at: '2026-12-06T02:00Z' }] }),
      makeInboxPayload({
        items: [{ ...makeModerationItem(), occurred_at: '2026-12-06T24:00:00Z' }],
      }),
      makeInboxPayload({
        items: [{ ...makeModerationItem(), occurred_at: '2026-12-06T02:00:00Z\n' }],
      }),
      makeInboxPayload({
        items: [
          {
            id: ITEM_ID,
            kind: 'moderator_digest',
            reference: { local_date: '2023-02-29', problem_count: 0, quiz_count: 0 },
            occurred_at: '2026-12-06T02:00:00Z',
            created_at: '2026-12-06T02:00:01Z',
            read_at: null,
          },
        ],
      }),
      makeInboxPayload({
        items: [
          {
            id: ITEM_ID,
            kind: 'moderator_digest',
            reference: { local_date: '2024-02-29\n', problem_count: 0, quiz_count: 0 },
            occurred_at: '2026-12-06T02:00:00Z',
            created_at: '2026-12-06T02:00:01Z',
            read_at: null,
          },
        ],
      }),
      makeInboxPayload({
        items: [
          {
            id: ITEM_ID,
            kind: 'moderator_digest',
            reference: { local_date: '2026-04-31', problem_count: 0, quiz_count: 0 },
            occurred_at: '2026-12-06T02:00:00Z',
            created_at: '2026-12-06T02:00:01Z',
            read_at: null,
          },
        ],
      }),
    ];

    for (const payload of invalidResponses) {
      fetchMock.mockResolvedValueOnce(Response.json(payload, { status: 200 }));
      await expect(api.listMyNotifications()).rejects.toMatchObject({
        detail: { kind: 'malformed_response', retryable: false },
      });
    }
  });

  it('rejects a mark-read response for a different notification id', async () => {
    fetchMock.mockResolvedValueOnce(
      Response.json(
        {
          status: 'success',
          code: 20000,
          msg: '',
          data: {
            id: REVIEW_ID,
            read_at: '2026-12-06T02:01:00Z',
            version: '6',
            unread_count: 1,
          },
        },
        { status: 200 },
      ),
    );
    const api = createScopedNotificationApi(makeCredentialSource(() => SCOPE_A));

    await expect(api.markMyNotificationRead(ITEM_ID)).rejects.toMatchObject({
      detail: { kind: 'malformed_response', retryable: false },
    });
  });

  it('classifies ApiError (including non-JSON gateway errors) and NetworkError properly', async () => {
    const api = createScopedNotificationApi(makeCredentialSource(() => SCOPE_A));

    // 503 non-JSON gateway error -> retryable unavailable
    fetchMock.mockResolvedValueOnce(
      new Response('upstream unavailable', { status: 503, statusText: 'Service Unavailable' }),
    );
    await expect(api.getMyNotificationUnreadCount()).rejects.toMatchObject({
      detail: { kind: 'unavailable', httpStatus: 503, retryable: true },
    });

    // 404 JSON -> non-retryable not_found
    fetchMock.mockResolvedValueOnce(
      Response.json(
        { status: 'error', code: 40400, msg: 'notification not found' },
        { status: 404 },
      ),
    );
    await expect(api.markMyNotificationRead(ITEM_ID)).rejects.toMatchObject({
      detail: { kind: 'not_found', httpStatus: 404, code: 40400, retryable: false },
    });

    // NetworkError -> retryable network
    fetchMock.mockRejectedValueOnce(new TypeError('Failed to fetch'));
    await expect(api.getMyNotificationUnreadCount()).rejects.toBeInstanceOf(NotificationApiError);
  });
});

describe('scope isolation, canRetry, and AbortSignal handling', () => {
  it('keeps Core refresh alive through A04 invalidation, discards retired work, then loads on a fresh scope', async () => {
    const user = {
      id: 'aaaaaaaa-aaaa-4aaa-8aaa-aaaaaaaaaaaa',
      full_name: 'A04 fixture',
      username: 'a04-fixture',
      email: 'a04@example.test',
      role: 'user',
      rating: 0,
      is_active: true,
      created_at: '2026-01-01T00:00:00Z',
      updated_at: '2026-01-01T00:00:00Z',
    };
    const requests: Array<{
      path: string;
      signal?: AbortSignal;
      response: ReturnType<typeof deferred<Response>>;
    }> = [];
    fetchMock.mockImplementation((url: string, init: RequestInit = {}) => {
      const request = {
        path: new URL(url, 'http://localhost').pathname,
        signal: init.signal ?? undefined,
        response: deferred<Response>(),
      };
      requests.push(request);
      request.signal?.addEventListener(
        'abort',
        () => {
          request.response.reject(
            request.signal?.reason ?? new DOMException('Aborted', 'AbortError'),
          );
        },
        { once: true },
      );
      return request.response.promise;
    });

    authView = await renderReact(createElement(AuthProvider, null, createElement(AuthConsumer)));
    const firstMe = requests.find((request) => request.path === '/api/v1/me');
    expect(firstMe).toBeDefined();
    await act(async () => {
      firstMe!.response.resolve(Response.json({ data: user }));
      await Promise.resolve();
      await Promise.resolve();
    });
    const source = authCredentials!;
    const retiredToken = source.capture();
    expect(retiredToken).not.toBeNull();
    const api = createScopedNotificationApi(source);
    const obsolete = api.listMyNotifications().then(
      (value) => ({ value }),
      (error: unknown) => ({ error }),
    );
    const originalNotification = requests.find(
      (request) => request.path === '/api/v1/notifications',
    );
    expect(originalNotification).toBeDefined();
    await act(async () =>
      originalNotification!.response.resolve(new Response('', { status: 401 })),
    );
    const refreshRequest = requests.find(
      (request) => request.path === '/api/v1/auth/refresh-token',
    );
    expect(refreshRequest).toBeDefined();
    expect(refreshRequest!.signal?.aborted).toBe(false);
    expect(source.isCurrent(retiredToken!)).toBe(false);

    await act(async () => {
      refreshRequest!.response.resolve(Response.json({ data: null }));
      await Promise.resolve();
      await Promise.resolve();
    });
    const obsoleteResult = await obsolete;
    if (!('error' in obsoleteResult))
      throw new Error('Retired notification request unexpectedly succeeded');
    expect(obsoleteResult.error).toBeInstanceOf(StaleNotificationScopeError);
    const reconcile = [...requests].reverse().find((request) => request.path === '/api/v1/me');
    expect(reconcile).toBeDefined();
    await act(async () => {
      reconcile!.response.resolve(Response.json({ data: user }));
      await Promise.resolve();
      await Promise.resolve();
    });

    const freshSource = authCredentials!;
    const freshToken = freshSource.capture();
    expect(freshToken).not.toBeNull();
    expect(freshToken).not.toBe(retiredToken);
    const freshApi = createScopedNotificationApi(freshSource);
    const freshLoad = freshApi.listMyNotifications();
    const freshNotification = [...requests]
      .reverse()
      .find((request) => request.path === '/api/v1/notifications');
    expect(freshNotification).toBeDefined();
    await act(async () =>
      freshNotification!.response.resolve(
        Response.json({
          data: {
            items: [],
            page: 1,
            limit: 20,
            total: 0,
            total_pages: 0,
            version: '1',
            unread_count: 0,
          },
        }),
      ),
    );
    await expect(freshLoad).resolves.toMatchObject({ version: '1', items: [] });
    expect(requests.filter((request) => request.path === '/api/v1/notifications')).toHaveLength(2);
    expect(refreshRequest!.signal?.aborted).toBe(false);
  });

  it('rejects a null credential token without issuing a request', async () => {
    const api = createScopedNotificationApi(makeCredentialSource(() => null));
    await expect(api.getMyNotificationUnreadCount()).rejects.toMatchObject({
      detail: { kind: 'unauthorized', retryable: false },
    });
    expect(fetchMock).not.toHaveBeenCalled();
  });

  it('retires a scoped business request on source notification and admits the fresh opaque scope', async () => {
    let current: object | null = SCOPE_A;
    const listeners = new Set<() => void>();
    const source: NotificationCredentialSource = {
      capture: () => current,
      isCurrent: (token) => current === token,
      subscribe: (listener) => {
        listeners.add(listener);
        return () => {
          listeners.delete(listener);
        };
      },
    };
    const api = createScopedNotificationApi(source);
    const oldResponse = deferred<Response>();
    fetchMock.mockImplementationOnce((_url: string, init: RequestInit) => {
      init.signal?.addEventListener('abort', () => {
        oldResponse.reject(init.signal?.reason ?? new DOMException('Aborted', 'AbortError'));
      });
      return oldResponse.promise;
    });

    const oldRequest = api.getMyNotificationUnreadCount();
    await vi.waitFor(() => expect(fetchMock).toHaveBeenCalledTimes(1));
    const businessSignal = fetchMock.mock.calls[0][1]?.signal;
    current = SCOPE_A_REPLACEMENT;
    for (const listener of listeners) listener();
    expect(businessSignal?.aborted).toBe(true);
    await expect(oldRequest).rejects.toBeInstanceOf(StaleNotificationScopeError);

    fetchMock.mockResolvedValueOnce(Response.json({ data: { unread_count: 0, version: '1' } }));
    await expect(api.getMyNotificationUnreadCount()).resolves.toEqual({
      unread_count: 0,
      version: '1',
    });
    expect(fetchMock).toHaveBeenCalledTimes(2);
  });

  it('propagates AbortSignal from caller and boundary without wrapping as NotificationApiError', async () => {
    const boundaryController = new AbortController();
    const api = createScopedNotificationApi(makeCredentialSource(() => SCOPE_A));

    const pending = deferred<Response>();
    fetchMock.mockImplementationOnce((_url: string, init: RequestInit) => {
      init.signal?.addEventListener('abort', () => {
        pending.reject(new DOMException('Aborted', 'AbortError'));
      });
      return pending.promise;
    });

    const promise = api.getMyNotificationUnreadCount(boundaryController.signal);
    boundaryController.abort();

    await expect(promise).rejects.toMatchObject({ name: 'AbortError' });
  });

  it('discards an old-scope response arriving after scope changes to a new user or credential generation', async () => {
    let activeScope: object | null = SCOPE_A;
    const api = createScopedNotificationApi(makeCredentialSource(() => activeScope));

    const pending = deferred<Response>();
    fetchMock.mockReturnValueOnce(pending.promise);

    const requestPromise = api.getMyNotificationUnreadCount();

    // Scope switches to a new credential generation for the same user (or to SCOPE_B)
    activeScope = SCOPE_A_REPLACEMENT;
    pending.resolve(
      Response.json(
        { status: 'success', code: 20000, msg: '', data: { unread_count: 9, version: '999' } },
        { status: 200 },
      ),
    );

    await expect(requestPromise).rejects.toBeInstanceOf(StaleNotificationScopeError);
  });

  it('prevents 401 refresh-retry across scopes via canRetry', async () => {
    let activeScope: object | null = SCOPE_A;
    const api = createScopedNotificationApi(makeCredentialSource(() => activeScope));

    const unauthorized = deferred<Response>();
    fetchMock.mockReturnValueOnce(unauthorized.promise);

    const requestPromise = api.getMyNotificationUnreadCount();

    // Scope switches before 401 arrives: apiRequest must NOT call /api/v1/auth/refresh-token
    activeScope = SCOPE_B;
    unauthorized.resolve(
      Response.json(
        { status: 'error', code: 40100, msg: 'authentication required' },
        { status: 401 },
      ),
    );

    await expect(requestPromise).rejects.toBeInstanceOf(StaleNotificationScopeError);
    expect(fetchMock).toHaveBeenCalledTimes(1);
  });
});
