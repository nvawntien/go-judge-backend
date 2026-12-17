'use client';

import { useEffect, useLayoutEffect, useRef, useState } from 'react';
import { Card, ErrorState, Icon } from '@/components/ui';
import type { Membership } from './api';
import styles from './Membership.module.css';

export const durationDescription =
  '30 days (720 hours), added from the later of now or the existing expiry.';

export function MembershipStatus({ membership }: { membership: Membership }) {
  const expiry = membership.premium_until ? Date.parse(membership.premium_until) : NaN;
  const [now, setNow] = useState(Date.now);
  const active = membership.active && Number.isFinite(expiry) && expiry > Math.max(now, Date.now());
  useEffect(() => {
    if (!membership.active || !Number.isFinite(expiry)) return;
    let timer: ReturnType<typeof setTimeout> | undefined;
    function update() {
      const current = Date.now();
      setNow(current);
      // Bound long waits to avoid timer overflow and reconcile clock changes.
      if (expiry > current) timer = setTimeout(update, Math.min(expiry - current, 60_000));
    }
    update();
    return () => clearTimeout(timer);
  }, [expiry, membership.active]);
  return (
    <Card label="Membership status">
      <div style={{ display: 'flex', alignItems: 'center', justifyContent: 'space-between', gap: 12 }}>
        <span className={styles.statusBadge} data-active={active}>
          {active ? <Icon.Check size={14} /> : <Icon.Gem size={14} />}
          <strong>{active ? 'Premium active' : 'Premium inactive'}</strong>
        </span>
      </div>
      <p className={styles.statusExpiry}>
        Exact expiry (UTC):{' '}
        {membership.premium_until ? (
          <time dateTime={membership.premium_until}>{membership.premium_until}</time>
        ) : (
          'No expiry — no membership granted'
        )}
      </p>
    </Card>
  );
}

export function useMembershipRead(read: (signal: AbortSignal) => Promise<Membership>) {
  const [membership, setMembership] = useState<Membership | null>(null);
  const [error, setError] = useState(false);
  const [loading, setLoading] = useState(true);
  const [revision, setRevision] = useState(0);
  useEffect(() => {
    const controller = new AbortController();
    setLoading(true);
    setError(false);
    void read(controller.signal)
      .then(
        (result) => {
          if (!controller.signal.aborted) setMembership(result);
        },
        () => {
          if (!controller.signal.aborted) setError(true);
        },
      )
      .finally(() => {
        if (!controller.signal.aborted) setLoading(false);
      });
    return () => controller.abort();
  }, [read, revision]);
  return { membership, setMembership, loading, error, retry: () => setRevision((n) => n + 1) };
}

/** One mounted confirmation owns one idempotency key, including ambiguous failures. */
export function MembershipConfirmation({
  label,
  description,
  execute,
  onSuccess,
  onClose,
}: {
  label: string;
  description: string;
  execute: (requestId: string, signal: AbortSignal) => Promise<Membership>;
  onSuccess: (membership: Membership, signal: AbortSignal) => void | Promise<void>;
  onClose: () => void;
}) {
  const operation = useRef<{
    id: string;
    controller: AbortController;
    busy: boolean;
    done: boolean;
  } | null>(null);
  const [state, setState] = useState<'ready' | 'pending' | 'error' | 'done'>('ready');
  useLayoutEffect(() => {
    // StrictMode can reconnect effects while retaining an interrupted action.
    if (operation.current?.controller.signal.aborted && !operation.current.done) {
      setState('error');
    }
    return () => {
      operation.current?.controller.abort();
    };
  }, []);
  async function confirm() {
    const previous = operation.current;
    if (previous?.done || (previous?.busy && !previous.controller.signal.aborted)) return;
    const current =
      previous && !previous.controller.signal.aborted
        ? previous
        : {
            // An interrupted response may have committed; only the attempt is new.
            id: previous?.id ?? crypto.randomUUID(),
            controller: new AbortController(),
            busy: false,
            done: false,
          };
    operation.current = current;
    current.busy = true;
    setState('pending');
    try {
      const result = await execute(current.id, current.controller.signal);
      if (current.controller.signal.aborted) return;
      current.done = true;
      setState('done');
      await onSuccess(result, current.controller.signal);
    } catch {
      if (!current.controller.signal.aborted && !current.done) setState('error');
    } finally {
      current.busy = false;
    }
  }
  return (
    <Card label="Confirm membership action">
      <div style={{ display: 'grid', gap: 14 }}>
        <p className={styles.checkoutCopy}>{description}</p>
        {state === 'error' && (
          <ErrorState
            title="Action not confirmed"
            detail="The result may be unknown. Retry this same action safely; its request ID is preserved. If your session expired, sign in again."
          />
        )}
        {state === 'done' ? (
          <p role="status" className="ac-inline-message ac-inline-message-success" style={{ margin: 0 }}>
            Membership updated.
          </p>
        ) : (
          <div style={{ display: 'flex', flexWrap: 'wrap', gap: 8 }}>
            <button
              type="button"
              className="ac-button ac-button-primary"
              disabled={state === 'pending'}
              onClick={() => void confirm()}
            >
              {state === 'pending'
                ? 'Updating…'
                : state === 'error'
                  ? `Retry ${label.toLowerCase()}`
                  : label}
            </button>
            {state === 'ready' && (
              <button type="button" className="ac-button ac-button-secondary" onClick={onClose}>
                Cancel
              </button>
            )}
          </div>
        )}
        {state === 'done' && (
          <div>
            <button type="button" className="ac-button ac-button-secondary" onClick={onClose}>
              Start another membership action
            </button>
          </div>
        )}
      </div>
    </Card>
  );
}
