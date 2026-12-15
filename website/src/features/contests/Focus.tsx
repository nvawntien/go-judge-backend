'use client';

import { useEffect, useMemo, useReducer, useState, useSyncExternalStore } from 'react';
import { useAuth } from '@/components/AuthProvider';
import { apiRequest } from '@/lib/api';
import { isContestId } from './api';

function useSession() {
  const { notificationCredentials: source } = useAuth();
  const token = useSyncExternalStore(source.subscribe, source.capture, () => null);
  return { source, token };
}

// Auth intentionally retires its foreground credential on blur. Keep a bounded,
// account-owned queue in the page and submit only after the session is current.
export function useSwitchQueue(id: string, owner: string | undefined, enabled: boolean) {
  const queue = useMemo(
    () => ({ id, owner, events: new Set<string>(), count: 0, failed: false }),
    [id, owner],
  );
  const [revision, changed] = useReducer((n: number) => n + 1, 0);
  useEffect(() => {
    if (!enabled || !owner || !isContestId(id)) return;
    let hidden = document.hidden;
    function observe() {
      if (hidden === document.hidden) return;
      hidden = document.hidden;
      if (hidden && queue.count < 3 && queue.events.size < 3) queue.events.add(crypto.randomUUID());
      if (!hidden) changed();
    }
    document.addEventListener('visibilitychange', observe);
    return () => document.removeEventListener('visibilitychange', observe);
  }, [queue, id, owner, enabled]);
  return { queue, revision };
}

export function SwitchWarnings({ queue, revision }: ReturnType<typeof useSwitchQueue>) {
  const { source, token } = useSession();
  const [, redraw] = useReducer((n: number) => n + 1, 0);
  useEffect(() => {
    if (!token || document.hidden || !queue.events.size) return;
    let active = true;
    const current = () => active && source.isCurrent(token);
    async function flush() {
      for (const event of queue.events) {
        for (let attempt = 0; attempt < 2 && current(); attempt++) {
          try {
            const data = await apiRequest<{ count: number; flagged: boolean }>(
              `/api/v1/contests/${queue.id}/tab-switches`,
              { method: 'POST', body: { event_id: event }, credentialScope: current },
            );
            if (!current()) return;
            if (![1, 2, 3].includes(data.count) || data.flagged !== (data.count === 3))
              throw Error();
            queue.events.delete(event);
            queue.count = Math.max(queue.count, data.count);
            queue.failed = false;
            redraw();
            if (queue.count === 3) {
              queue.events.clear();
              return;
            }
            break;
          } catch {
            if (attempt === 1 && current()) {
              queue.failed = true;
              redraw();
              return;
            }
          }
        }
      }
    }
    void flush();
    return () => {
      active = false;
    };
  }, [source, token, queue, revision]);
  const { count, failed } = queue;
  return (
    <>
      {count > 0 && (
        <p role="alert">
          {count === 3
            ? 'Flagged for moderator review. This contest is unrated for you. You can still finish.'
            : `Tab switch warning ${count} of 2. A third switch makes this result unrated.`}
        </p>
      )}
      {failed && <p role="status">A tab switch could not be confirmed. You can continue.</p>}
    </>
  );
}

export function FlagReview({ id }: { id: string }) {
  const { source, token } = useSession();
  const [result, setResult] = useState<{ owner: object; ids?: string[] }>();
  const [refresh, retry] = useState(0);
  useEffect(() => {
    if (!token || !isContestId(id)) return;
    let active = true;
    const current = () => active && source.isCurrent(token);
    apiRequest<{ user_ids: string[] }>(`/api/v1/moderation/contests/${id}/tab-switches`, {
      credentialScope: current,
    })
      .then(({ user_ids }) => {
        if (!Array.isArray(user_ids) || !user_ids.every(isContestId)) throw Error();
        if (current()) setResult({ owner: token, ids: user_ids });
      })
      .catch(() => {
        if (current()) setResult({ owner: token });
      });
    return () => {
      active = false;
    };
  }, [source, token, id, refresh]);
  if (!token || result?.owner !== token) return <p>Checking flagged participants…</p>;
  return (
    <section aria-label="Tab switch review">
      <h3>Tab switch review</h3>
      {!result.ids ? (
        <button type="button" onClick={() => retry((n) => n + 1)}>
          Retry review list
        </button>
      ) : result.ids.length === 0 ? (
        <p>No participants flagged.</p>
      ) : (
        <ul>
          {result.ids.map((uid) => (
            <li key={uid}>
              <code>{uid}</code> · Three switches, unrated
            </li>
          ))}
        </ul>
      )}
    </section>
  );
}
