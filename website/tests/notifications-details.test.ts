// @vitest-environment jsdom
import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest';
import { createHistoricalNotificationDetailAdapter } from '../src/features/notifications/details';
import type { NotificationCredentialSource } from '../src/features/notifications/api';
import type { Notification } from '../src/features/notifications/types';
import { act, createElement } from 'react';
import { Inbox } from '../src/features/notifications/Inbox';
import { renderReact, deferred } from './helpers/react-dom';

const reviewId = '22222222-2222-4222-8222-222222222222';
const decisionId = '33333333-3333-4333-8333-333333333333';
const quizId = '44444444-4444-4444-8444-444444444444';
const path = `/api/v1/content-reviews/${reviewId}/decisions/${decisionId}`;
const notice: Notification = {
  id: '11111111-1111-4111-8111-111111111111',
  kind: 'moderation_rejected',
  reason_category: 'quality',
  reference: {
    content_kind: 'problem',
    subject: '9223372036854775807',
    review_id: reviewId,
    decision_id: decisionId,
  },
  occurred_at: '2026-12-06T02:00:00Z',
  created_at: '2026-12-06T02:00:01Z',
  read_at: null,
};
const detail = {
  review_id: reviewId,
  decision_id: decisionId,
  content_kind: 'problem',
  subject: '9223372036854775807',
  decision: 'rejected',
  reason_category: 'quality',
  reason: 'Consider the documented edge case.',
  comment: null,
  decided_at: '2026-12-06T02:00:00Z',
};
function response(data: unknown = detail) {
  return Response.json({ status: 'success', code: 20000, msg: '', data });
}
let fetchMock: ReturnType<typeof vi.fn>;
let current: object | null;
let listeners: Set<() => void>;
const source: NotificationCredentialSource = {
  capture: () => current,
  isCurrent: (scope) => current === scope,
  subscribe(callback) {
    listeners.add(callback);
    return () => {
      listeners.delete(callback);
    };
  },
};
function replaceScope(scope: object | null) {
  current = scope;
  for (const callback of listeners) callback();
}
function enabled() {
  return createHistoricalNotificationDetailAdapter(source, { enabled: true });
}
function signal() {
  return new AbortController().signal;
}

beforeEach(() => {
  current = {};
  listeners = new Set();
  fetchMock = vi.fn();
  vi.stubGlobal('fetch', fetchMock);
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
        options: { signal?: AbortSignal } | (() => unknown),
        callback?: () => unknown,
      ) => {
        if (typeof options !== 'function' && options.signal?.aborted)
          return Promise.reject(options.signal.reason);
        return Promise.resolve(typeof options === 'function' ? options() : callback!());
      },
    },
  });
});
afterEach(() => {
  vi.restoreAllMocks();
  vi.unstubAllGlobals();
});

describe('optional historical detail client against approved Problem contract904572ec', () => {
  it('defaults to safe unavailable with no request or scope listener', async () => {
    expect(
      await createHistoricalNotificationDetailAdapter(source).resolveDetail(notice, signal()),
    ).toMatchObject({ status: 'unavailable' });
    expect(fetchMock).not.toHaveBeenCalled();
    expect(listeners.size).toBe(0);
  });

  it('reads the approved path with no-store credentials and exact int64 binding', async () => {
    fetchMock.mockResolvedValueOnce(response());
    expect(await enabled().resolveDetail(notice, signal())).toEqual({
      status: 'available',
      summary: detail.reason,
    });
    expect(fetchMock).toHaveBeenCalledOnce();
    const [url, options] = fetchMock.mock.calls[0] as [string, RequestInit];
    expect(url).toBe(path);
    expect(options).toMatchObject({ method: 'GET', credentials: 'include', cache: 'no-store' });
    expect(options.body).toBeUndefined();
    expect(listeners.size).toBe(0);
  });

  it('preserves Quiz UUIDs, changes-requested plain text and no href or HTML interpretation', async () => {
    const changed: Notification = {
      ...notice,
      kind: 'moderation_changes_requested',
      reference: { ...notice.reference, content_kind: 'quiz', subject: quizId },
    };
    fetchMock.mockResolvedValueOnce(
      response({
        ...detail,
        content_kind: 'quiz',
        subject: quizId,
        decision: 'changes_requested',
        reason: null,
        comment: '<img src=x onerror=alert(1)>plain text',
      }),
    );
    expect(await enabled().resolveDetail(changed, signal())).toEqual({
      status: 'available',
      summary: '<img src=x onerror=alert(1)>plain text',
    });
    expect(document.querySelector('img')).toBeNull();
  });

  it('accepts approval without private text and does not cache subsequent authorization', async () => {
    const approved: Notification = { ...notice, kind: 'moderation_approved' };
    fetchMock.mockResolvedValueOnce(
      response({ ...detail, decision: 'approved', reason: null, comment: null }),
    );
    const adapter = enabled();
    expect(await adapter.resolveDetail(approved, signal())).toEqual({
      status: 'available',
      summary: 'Contribution approved.',
    });
    fetchMock.mockResolvedValueOnce(new Response('private denied text', { status: 404 }));
    expect(await adapter.resolveDetail(approved, signal())).toEqual({
      status: 'denied',
      reason: 'These details are not available to your current account.',
    });
    expect(fetchMock).toHaveBeenCalledTimes(2);
  });

  it.each([
    {
      kind: 'precheck_failed',
      reference: { content_kind: 'problem', subject: '1', review_id: reviewId },
    },
    {
      kind: 'moderator_digest',
      reference: { local_date: '2026-12-06', problem_count: 1, quiz_count: 0 },
    },
    {
      kind: 'contest_starting_soon',
      reference: { contest_id: quizId, schedule_revision: '1', starts_at: '2026-12-06T02:00:00Z' },
    },
  ])('does not guess a historical decision for $kind', async (variant) => {
    expect(
      await enabled().resolveDetail({ ...notice, ...variant } as Notification, signal()),
    ).toMatchObject({ status: 'unavailable' });
    expect(fetchMock).not.toHaveBeenCalled();
  });

  it.each([
    { review_id: '../unsafe' },
    { decision_id: '../unsafe' },
    { subject: '9223372036854775808' },
  ])('rejects invalid notification bindings before dispatch: %j', async (reference) => {
    expect(
      await enabled().resolveDetail(
        { ...notice, reference: { ...notice.reference, ...reference } } as Notification,
        signal(),
      ),
    ).toMatchObject({ status: 'unavailable' });
    expect(fetchMock).not.toHaveBeenCalled();
  });

  it.each(['private', undefined])(
    'rejects a malformed public rejection category before dispatch: %s',
    async (reasonCategory) => {
      expect(
        await enabled().resolveDetail(
          { ...notice, reason_category: reasonCategory } as Notification,
          signal(),
        ),
      ).toMatchObject({ status: 'unavailable' });
      expect(fetchMock).not.toHaveBeenCalled();
    },
  );

  it('captures the public rejection category before an asynchronous read', async () => {
    const mutableNotice: Notification = { ...notice };
    const pending = deferred<Response>();
    const dispatched = deferred<void>();
    fetchMock.mockImplementationOnce(() => {
      dispatched.resolve();
      return pending.promise;
    });
    const reading = enabled().resolveDetail(mutableNotice, signal());
    await dispatched.promise;
    mutableNotice.reason_category = 'policy';
    pending.resolve(response({ ...detail, reason_category: 'policy' }));
    expect(await reading).toMatchObject({ status: 'unavailable' });
  });

  it.each([
    { review_id: quizId },
    { decision_id: quizId },
    { subject: '9007199254740993' },
    { subject: 9223372036854775807 },
    { content_kind: 'quiz' },
    { decision: 'approved' },
    { reason: null },
    { comment: undefined },
    { reason_category: undefined },
    { reason_category: 'private' },
    { reason_category: 'policy' },
    { decided_at: '0000-12-06T02:00:00Z' },
    { decided_at: '2026-02-30T02:00:00Z' },
    { decided_at: '2026-12-06T02:00:00Z\n' },
    { arbitrary_url: 'https://invalid.example' },
  ])('does not disclose malformed or mismatched historical data: %j', async (override) => {
    fetchMock.mockResolvedValueOnce(response({ ...detail, ...override }));
    expect(await enabled().resolveDetail(notice, signal())).toEqual({
      status: 'unavailable',
      reason: 'Details are temporarily unavailable.',
    });
  });

  it.each([401, 403, 404, 500, 503])(
    'keeps status %i safe even with non-JSON gateway text',
    async (status) => {
      fetchMock.mockImplementation(async () => new Response('private gateway error', { status }));
      expect(await enabled().resolveDetail(notice, signal())).toEqual(
        status < 500
          ? { status: 'denied', reason: 'These details are not available to your current account.' }
          : { status: 'unavailable', reason: 'Details are temporarily unavailable.' },
      );
      expect(listeners.size).toBe(0);
    },
  );

  it('keeps network failure and malformed JSON safe', async () => {
    fetchMock.mockRejectedValueOnce(new TypeError('private upstream address'));
    expect(await enabled().resolveDetail(notice, signal())).toMatchObject({
      status: 'unavailable',
    });
    fetchMock.mockResolvedValueOnce(new Response('invalid JSON', { status: 200 }));
    expect(await enabled().resolveDetail(notice, signal())).toEqual({
      status: 'unavailable',
      reason: 'Details are temporarily unavailable.',
    });
  });

  it('discards late private data on same-user credential generation change and loads only fresh scope', async () => {
    const pending = deferred<Response>();
    const dispatched = deferred<void>();
    fetchMock.mockImplementationOnce(() => {
      dispatched.resolve();
      return pending.promise;
    });
    const adapter = enabled();
    const oldRead = adapter.resolveDetail(notice, signal());
    await dispatched.promise;
    replaceScope({});
    pending.resolve(response());
    expect(await oldRead).toEqual({
      status: 'unavailable',
      reason: 'Details are temporarily unavailable.',
    });
    fetchMock.mockResolvedValueOnce(response());
    expect(await adapter.resolveDetail(notice, signal())).toMatchObject({ status: 'available' });
    expect(listeners.size).toBe(0);
  });

  it('does not replay a retired scope after a late401 or disclose details while anonymous', async () => {
    const pending = deferred<Response>();
    const dispatched = deferred<void>();
    fetchMock.mockImplementationOnce(() => {
      dispatched.resolve();
      return pending.promise;
    });
    const adapter = enabled();
    const oldRead = adapter.resolveDetail(notice, signal());
    await dispatched.promise;
    replaceScope(null);
    pending.resolve(new Response('private old-session text', { status: 401 }));
    expect(await oldRead).toMatchObject({ status: 'unavailable' });
    expect(fetchMock).toHaveBeenCalledOnce();
    expect(await adapter.resolveDetail(notice, signal())).toMatchObject({ status: 'denied' });
    expect(fetchMock).toHaveBeenCalledOnce();
    expect(listeners.size).toBe(0);
  });

  it('propagates hard cancellation and removes its scope listener', async () => {
    const lifetime = new AbortController();
    const dispatched = deferred<void>();
    fetchMock.mockImplementationOnce(
      (_url: string, options: RequestInit) =>
        new Promise((_resolve, reject) => {
          options.signal!.addEventListener('abort', () => reject(options.signal!.reason), {
            once: true,
          });
          dispatched.resolve();
        }),
    );
    const reading = enabled().resolveDetail(notice, lifetime.signal);
    await dispatched.promise;
    lifetime.abort();
    await expect(reading).rejects.toMatchObject({ name: 'AbortError' });
    expect(listeners.size).toBe(0);
  });
});

it('opens an owner-checked Quiz decision on demand and clears it on collapse, denial or a new credential', async () => {
  vi.stubGlobal('IS_REACT_ACT_ENVIRONMENT', true);
  const quiz: Notification = {
    ...notice,
    kind: 'moderation_changes_requested',
    reference: {
      content_kind: 'quiz',
      subject: quizId,
      review_id: reviewId,
      decision_id: decisionId,
    },
  };
  const api = {
    listMyNotifications: vi.fn(async () => ({
      items: [quiz],
      page: 1,
      total: 1,
      total_pages: 1,
      version: '1',
      limit: 20,
      unread_count: 1,
    })),
    getMyNotificationUnreadCount: vi.fn(),
    markMyNotificationRead: vi.fn(),
  };
  const view = await renderReact(
    createElement(Inbox, { credentialSource: source, api, reviewDetailsEnabled: true }),
  );
  try {
    const text = '<strong>Check the example</strong>';
    const data = {
      ...quiz.reference,
      decision: 'changes_requested',
      comment: text,
      reason: null,
      decided_at: detail.decided_at,
    };
    fetchMock
      .mockResolvedValueOnce(response(data))
      .mockResolvedValueOnce(new Response('private error', { status: 403 }));
    expect(fetchMock).not.toHaveBeenCalled();
    const button = view.container.querySelector<HTMLButtonElement>('button[aria-expanded]')!;
    expect(button.textContent).toBe('View review details');
    await act(async () => button.click());
    expect(String(fetchMock.mock.calls[0][0])).toContain(path);
    expect(view.container.textContent).toContain(text);
    expect(view.container.querySelector('strong')).toBeNull();
    await act(async () => button.click());
    expect(view.container.textContent).not.toContain(text);
    await act(async () => button.click());
    expect(view.container.textContent).toContain(
      'These details are not available to your current account.',
    );
    expect(view.container.textContent).not.toContain('private error');
    await act(async () => button.click());
    const pending = deferred<Response>();
    fetchMock.mockReturnValueOnce(pending.promise);
    await act(async () => button.click());
    expect(view.container.textContent).toContain('Loading review details…');
    await act(async () => replaceScope({}));
    await act(async () => pending.resolve(response(data)));
    expect(view.container.textContent).not.toContain(text);
    expect(
      view.container.querySelector('button[aria-expanded]')?.getAttribute('aria-expanded'),
    ).toBe('false');
    expect(api.markMyNotificationRead).not.toHaveBeenCalled();
  } finally {
    await view.unmount();
  }
  expect(listeners.size).toBe(0);
});
