import { afterEach, describe, expect, it, vi } from 'vitest';
import {
  createNotificationInvalidationAdapter,
  type NotificationStreamOptions,
} from '../src/features/notifications/stream';
import { ApiError } from '../src/lib/api';
import type { NotificationCredentialSource } from '../src/features/notifications/api';

function fixture() {
  const scope = {};
  let active = true;
  const listeners = new Set<() => void>();
  const credentials: NotificationCredentialSource = {
    capture: () => (active ? scope : null),
    isCurrent: (value) => active && value === scope,
    subscribe: (listener) => {
      listeners.add(listener);
      return () => {
        listeners.delete(listener);
      };
    },
  };
  const connections: FakeSource[] = [];
  const requestTicket = vi.fn(async () => ({
    ticket: `opaque-${connections.length}`,
    expires_at: '2026-12-10T01:01:00Z',
  }));
  const createEventSource = vi.fn((url: string) => {
    const connection = new FakeSource(url);
    connections.push(connection);
    return connection as unknown as EventSource;
  });
  return {
    scope,
    credentials,
    connections,
    requestTicket,
    createEventSource,
    adapter: createNotificationInvalidationAdapter(credentials, {
      requestTicket,
      createEventSource,
      now: () => Date.parse('2026-12-10T01:00:00Z'),
    }),
    retire() {
      active = false;
      for (const listener of listeners) listener();
    },
  };
}

class FakeSource extends EventTarget {
  onopen: (() => void) | null = null;
  onerror: (() => void) | null = null;
  close = vi.fn();
  constructor(readonly url: string) {
    super();
  }
  emit(type: string, data: string, id: string) {
    this.dispatchEvent(new MessageEvent(type, { data, lastEventId: id }));
  }
}

afterEach(() => {
  vi.useRealTimers();
  vi.restoreAllMocks();
});

describe('notification invalidation transport', () => {
  it('starts a fresh outage budget only after a valid recovery frame', async () => {
    vi.useFakeTimers();
    const f = fixture();
    const onEvent = vi.fn();
    const subscription = f.adapter.subscribe({ scope: f.scope, onEvent });
    await Promise.resolve();
    for (const delay of [3000, 6000, 12000, 24000]) {
      f.connections.at(-1)!.onerror?.();
      await vi.advanceTimersByTimeAsync(delay);
    }
    expect(f.requestTicket).toHaveBeenCalledTimes(5);
    f.connections.at(-1)!.emit('notification.snapshot', '{"version":"2","unread_count":0}', '2');
    expect(onEvent).toHaveBeenCalledOnce();
    f.connections.at(-1)!.onerror?.();
    await vi.advanceTimersByTimeAsync(2999);
    expect(f.requestTicket).toHaveBeenCalledTimes(5);
    await vi.advanceTimersByTimeAsync(1);
    expect(f.requestTicket).toHaveBeenCalledTimes(6);
    expect(f.connections.at(-1)!.url).toContain('ticket=opaque-5');
    subscription.close();
    await vi.advanceTimersByTimeAsync(60000);
    expect(f.requestTicket).toHaveBeenCalledTimes(6);
  });

  it('does no work before subscription and reconnects using a fresh ticket with bounded backoff', async () => {
    vi.useFakeTimers();
    const f = fixture();
    expect(f.requestTicket).not.toHaveBeenCalled();
    const onEvent = vi.fn();
    const onReconnect = vi.fn();
    const subscription = f.adapter.subscribe({ scope: f.scope, onEvent, onReconnect });
    await Promise.resolve();
    f.connections[0].onopen?.();
    f.connections[0].emit(
      'notification.snapshot',
      '{"version":"9007199254740993","unread_count":2}',
      '9007199254740993',
    );
    expect(onEvent).toHaveBeenCalledWith({
      type: 'notification.snapshot',
      data: { version: '9007199254740993', unread_count: 2 },
    });
    f.connections[0].onerror?.();
    expect(f.connections[0].close).toHaveBeenCalledOnce();
    await vi.advanceTimersByTimeAsync(2999);
    expect(f.requestTicket).toHaveBeenCalledTimes(1);
    await vi.advanceTimersByTimeAsync(1);
    expect(f.requestTicket).toHaveBeenCalledTimes(2);
    expect(f.connections[1].url).toContain('ticket=opaque-1');
    f.connections[1].onopen?.();
    expect(onReconnect).toHaveBeenCalledOnce();
    for (const delay of [6000, 12000, 24000]) {
      f.connections.at(-1)?.onerror?.();
      await vi.advanceTimersByTimeAsync(delay);
    }
    f.connections.at(-1)?.onerror?.();
    await vi.advanceTimersByTimeAsync(60000);
    expect(f.requestTicket).toHaveBeenCalledTimes(5);
    subscription.close();
  });

  it('retires stream and rejects stale callbacks without reconnecting', async () => {
    vi.useFakeTimers();
    const f = fixture();
    const onEvent = vi.fn();
    f.adapter.subscribe({ scope: f.scope, onEvent });
    await Promise.resolve();
    f.retire();
    expect(f.connections[0].close).toHaveBeenCalledOnce();
    f.connections[0].emit('notification.changed', '{"version":"4"}', '4');
    f.connections[0].onerror?.();
    await vi.advanceTimersByTimeAsync(60000);
    expect(onEvent).not.toHaveBeenCalled();
    expect(f.requestTicket).toHaveBeenCalledOnce();
  });

  it('preserves admitted refresh during retirement and hard-cancels current-scope unmount', async () => {
    const f = fixture();
    let request: Parameters<NonNullable<NotificationStreamOptions['requestTicket']>>[0] | undefined;
    const adapter = createNotificationInvalidationAdapter(f.credentials, {
      requestTicket: (options) => {
        request = options;
        return new Promise(() => {});
      },
    });
    const subscription = adapter.subscribe({ scope: f.scope, onEvent: vi.fn() });
    expect(request?.credentialScope()).toBe(true);
    f.retire();
    expect(request?.credentialScope()).toBe(false);
    expect(request?.credentialInvalidation.signal.aborted).toBe(true);
    expect(request?.signal.aborted).toBe(false);
    subscription.close();
    expect(request?.signal.aborted).toBe(false);
    const g = fixture();
    const current = createNotificationInvalidationAdapter(g.credentials, {
      requestTicket: (options) => {
        request = options;
        return new Promise(() => {});
      },
    }).subscribe({ scope: g.scope, onEvent: vi.fn() });
    current.close();
    expect(request?.signal.aborted).toBe(true);
  });

  it.each([
    ['notification.changed', '{"version":2}', '2'],
    ['notification.changed', '{"version":"02"}', '02'],
    ['notification.changed', '{"version":"9223372036854775808"}', '9223372036854775808'],
    ['notification.changed', '{"version":"2"}', '3'],
    ['notification.snapshot', '{"version":"2","unread_count":-1}', '2'],
    ['notification.snapshot', 'not-json', '2'],
  ])('closes malformed %s metadata without emitting or retrying', async (type, data, id) => {
    vi.useFakeTimers();
    const f = fixture();
    const onEvent = vi.fn();
    const onError = vi.fn();
    f.adapter.subscribe({ scope: f.scope, onEvent, onError });
    await Promise.resolve();
    f.connections[0].emit(type, data, id);
    expect(onEvent).not.toHaveBeenCalled();
    expect(onError).toHaveBeenCalledWith(
      expect.objectContaining({ kind: 'malformed_response' }),
      false,
    );
    expect(f.connections[0].close).toHaveBeenCalledOnce();
    await vi.advanceTimersByTimeAsync(60000);
    expect(f.requestTicket).toHaveBeenCalledOnce();
  });

  it('refuses expired tickets and stale ticket responses before opening EventSource', async () => {
    const f = fixture();
    f.requestTicket.mockResolvedValueOnce({
      ticket: 'expired',
      expires_at: '2026-12-10T01:00:00Z',
    });
    f.adapter.subscribe({ scope: f.scope, onEvent: vi.fn() });
    await Promise.resolve();
    expect(f.createEventSource).not.toHaveBeenCalled();
    const g = fixture();
    g.adapter.subscribe({ scope: g.scope, onEvent: vi.fn() });
    g.retire();
    await Promise.resolve();
    expect(g.createEventSource).not.toHaveBeenCalled();
  });

  it('does not retry unauthorized ticket issuance', async () => {
    vi.useFakeTimers();
    const f = fixture();
    f.requestTicket.mockRejectedValueOnce(new ApiError('Unauthorized', 401, 40100));
    f.adapter.subscribe({ scope: f.scope, onEvent: vi.fn() });
    await vi.advanceTimersByTimeAsync(60000);
    expect(f.requestTicket).toHaveBeenCalledOnce();
    expect(f.createEventSource).not.toHaveBeenCalled();
  });
});
