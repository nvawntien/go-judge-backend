'use client';

import Link from 'next/link';
import { useCallback, useState } from 'react';
import { useAuth } from '@/components/AuthProvider';
import { Card, ErrorState } from '@/components/ui';
import { membershipApi } from './api';
import {
  durationDescription,
  MembershipConfirmation,
  MembershipStatus,
  useMembershipRead,
} from './components';

export function MembershipPage() {
  const { user, loading } = useAuth();
  if (loading) return <p role="status">Loading session…</p>;
  if (!user)
    return (
      <Card label="Membership">
        <h1>Membership</h1>
        <p>Sign in to view or renew your membership.</p>
        <Link href="/login">Sign in</Link>
      </Card>
    );
  return <MembershipSession key={`${user.id}:${user.role}`} />;
}

function MembershipSession() {
  const { user, refresh } = useAuth();
  const userId = user!.id;
  const read = useCallback((signal: AbortSignal) => membershipApi.me(signal, userId), [userId]);
  const { membership, setMembership, loading, error, retry } = useMembershipRead(read);
  const [confirming, setConfirming] = useState(false);
  const [sessionWarning, setSessionWarning] = useState(false);
  return (
    <div style={{ maxWidth: 760, margin: '32px auto', padding: 20, display: 'grid', gap: 20 }}>
      <h1>Membership</h1>
      {loading && <p role="status">Loading membership…</p>}
      {error && <ErrorState title="Could not load membership" onRetry={retry} />}
      {membership && <MembershipStatus membership={membership} />}
      <Card label="Mock checkout">
        <h2>Mock checkout</h2>
        <p>
          This is a simulated checkout. No payment is collected and no payment details are needed.
        </p>
        <p>Each confirmed activation or renewal adds {durationDescription}</p>
        {!confirming && (
          <button
            type="button"
            className="ac-button ac-button-primary"
            disabled={loading || error || !membership}
            onClick={() => setConfirming(true)}
          >
            {membership?.active ? 'Renew membership' : 'Activate membership'}
          </button>
        )}
      </Card>
      {confirming && (
        <MembershipConfirmation
          label="Confirm mock checkout"
          description="Confirm this simulated membership activation or renewal. No money will be charged."
          execute={async (id, signal) =>
            (await membershipApi.checkout(id, signal, user!.id)).membership
          }
          onSuccess={async (result, signal) => {
            setMembership(result);
            // Cookies are HttpOnly; credentials must never be stored in browser storage.
            try {
              const session = await refresh();
              if (!signal.aborted && !session) setSessionWarning(true);
            } catch {
              if (!signal.aborted) setSessionWarning(true);
            }
          }}
          onClose={() => setConfirming(false)}
        />
      )}
      {sessionWarning && (
        <p role="alert">
          Membership was updated, but the session could not be refreshed. Sign in again to reconcile
          your session.
        </p>
      )}
    </div>
  );
}
