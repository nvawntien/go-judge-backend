import { apiRequest, buildApiUrl, CredentialScopeInvalidation } from '@/lib/api';
import {
  classifyNotificationError,
  NotificationApiError,
  type NotificationCredentialSource,
} from './api';
import type { NotificationInvalidationAdapter, NotificationInvalidationEvent } from './types';
import { isValidNotificationVersion } from './version';

interface TicketRequestOptions {
  signal: AbortSignal;
  credentialScope: () => boolean;
  credentialInvalidation: CredentialScopeInvalidation;
}

export interface NotificationStreamOptions {
  requestTicket?: (options: TicketRequestOptions) => Promise<unknown>;
  createEventSource?: (url: string) => EventSource;
  now?: () => number;
}

// Preserve the service contract's 3000ms minimum retry interval.
const RETRY_DELAYS = [3000, 6000, 12000, 24000] as const;

function malformed(): NotificationApiError {
  return new NotificationApiError({
    kind: 'malformed_response',
    message: 'Invalid notification stream metadata',
    retryable: false,
  });
}

function parseEvent(
  type: 'notification.snapshot' | 'notification.changed',
  message: MessageEvent,
): NotificationInvalidationEvent {
  if (typeof message.data !== 'string' || message.data.length > 4096) throw malformed();
  let value: unknown;
  try {
    value = JSON.parse(message.data);
  } catch {
    throw malformed();
  }
  if (!value || typeof value !== 'object' || Array.isArray(value)) throw malformed();
  const data = value as Record<string, unknown>;
  const allowed = type === 'notification.snapshot' ? ['version', 'unread_count'] : ['version'];
  if (
    Object.keys(data).some((key) => !allowed.includes(key)) ||
    !isValidNotificationVersion(data.version) ||
    message.lastEventId !== data.version
  )
    throw malformed();
  if (type === 'notification.changed') return { type, data: { version: data.version } };
  if (
    typeof data.unread_count !== 'number' ||
    !Number.isSafeInteger(data.unread_count) ||
    data.unread_count < 0
  )
    throw malformed();
  return { type, data: { version: data.version, unread_count: data.unread_count } };
}

/** Each subscription owns one scope and obtains a new single-use ticket for every connection. */
export function createNotificationInvalidationAdapter(
  source: NotificationCredentialSource,
  options: NotificationStreamOptions = {},
): NotificationInvalidationAdapter {
  const requestTicket =
    options.requestTicket ??
    ((request: TicketRequestOptions) =>
      apiRequest<unknown>('/api/v1/notifications/events/ticket', { method: 'POST', ...request }));
  const createEventSource = options.createEventSource ?? ((url: string) => new EventSource(url));
  const now = options.now ?? Date.now;
  return {
    subscribe({ scope, onEvent, onError, onReconnect }) {
      let closed = false;
      let stream: EventSource | null = null;
      let timer: ReturnType<typeof setTimeout> | null = null;
      let retries = 0;
      let opened = false;
      let controller: AbortController | null = null;
      let invalidation: CredentialScopeInvalidation | null = null;
      let unsubscribe = () => {};
      const current = () => !closed && source.isCurrent(scope);
      const closeStream = () => {
        stream?.close();
        stream = null;
      };
      const close = (hard: boolean) => {
        closed = true;
        invalidation?.invalidate();
        // Scope retirement must not abort an admitted cookie refresh through its subscriber.
        if (hard) controller?.abort();
        closeStream();
        if (timer !== null) clearTimeout(timer);
        timer = null;
        unsubscribe();
      };
      const fail = (error: unknown) => {
        if (!current()) {
          close(false);
          return;
        }
        closeStream();
        const classified = classifyNotificationError(error);
        // Never propagate transport bodies, ticket URLs or private dependency error text.
        const detail = { ...classified, message: 'Notification updates are unavailable' };
        const retrying = detail.retryable && retries < RETRY_DELAYS.length;
        onError?.(detail, retrying);
        if (!current()) return;
        if (!retrying) {
          close(false);
          return;
        }
        timer = setTimeout(() => {
          timer = null;
          void connect();
        }, RETRY_DELAYS[retries++]);
      };
      const connect = async () => {
        if (!current()) {
          close(false);
          return;
        }
        const attemptController = new AbortController();
        const attemptInvalidation = new CredentialScopeInvalidation();
        controller = attemptController;
        invalidation = attemptInvalidation;
        try {
          const raw = await requestTicket({
            signal: attemptController.signal,
            credentialScope: current,
            credentialInvalidation: attemptInvalidation,
          });
          if (!current() || attemptController.signal.aborted) return;
          if (!raw || typeof raw !== 'object' || Array.isArray(raw)) throw malformed();
          const ticket = raw as Record<string, unknown>;
          if (
            typeof ticket.ticket !== 'string' ||
            !ticket.ticket ||
            ticket.ticket.length > 16384 ||
            typeof ticket.expires_at !== 'string' ||
            !/^\d{4}-\d{2}-\d{2}T\d{2}:\d{2}:\d{2}(?:\.\d+)?Z$/.test(ticket.expires_at) ||
            !Number.isFinite(Date.parse(ticket.expires_at)) ||
            Date.parse(ticket.expires_at) <= now()
          )
            throw malformed();
          const connection = createEventSource(
            buildApiUrl('/events/notifications', { ticket: ticket.ticket }),
          );
          stream = connection;
          connection.onopen = () => {
            if (!current() || stream !== connection) return;
            if (opened) onReconnect?.();
            opened = true;
          };
          const receive =
            (type: 'notification.snapshot' | 'notification.changed') => (event: Event) => {
              if (!current() || stream !== connection) return;
              try {
                const parsed = parseEvent(type, event as MessageEvent);
                // A valid frame confirms recovery. Bound consecutive failures, not all
                // outages over the lifetime of an otherwise healthy signed-in session.
                retries = 0;
                onEvent(parsed);
              } catch {
                fail(malformed());
              }
            };
          connection.addEventListener('notification.snapshot', receive('notification.snapshot'));
          connection.addEventListener('notification.changed', receive('notification.changed'));
          connection.onerror = () => {
            if (stream !== connection || !current()) return;
            fail(
              new NotificationApiError({
                kind: 'network',
                message: 'Notification updates are unavailable',
                retryable: true,
              }),
            );
          };
        } catch (error) {
          if (current()) fail(error);
        }
      };
      unsubscribe = source.subscribe(() => {
        if (!source.isCurrent(scope)) close(false);
      });
      if (current()) void connect();
      else close(false);
      // The inbox also closes subscriptions during a scope-effect transition.
      // Only a still-current subscription may hard-cancel its ticket transport;
      // a retired scope uses invalidation and Core's original bounded lifetime.
      return { close: () => close(source.isCurrent(scope)) };
    },
  };
}
