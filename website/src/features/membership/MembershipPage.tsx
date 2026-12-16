'use client';

import Link from 'next/link';
import { useCallback, useState } from 'react';
import { useAuth } from '@/components/AuthProvider';
import { Card, ErrorState, Icon } from '@/components/ui';
import { ReceiptHistory, SimulatedCheckout } from './SimulatedCheckout';
import { membershipApi } from './api';
import {
  durationDescription,
  MembershipConfirmation,
  MembershipStatus,
  useMembershipRead,
} from './components';
import styles from './Membership.module.css';

function MembershipBanner() {
  return (
    <section className={`${styles.banner} ac-inverse`} aria-labelledby="membership-hero-title">
      <div className={styles.bannerGlow} aria-hidden="true" />
      <div>
        <span className="ac-eyebrow">
          <Icon.Gem size={13} /> Astra Membership
        </span>
        <h1 id="membership-hero-title" className={styles.bannerTitle}>
          Unlock Beyond LeetCode roadmaps and Premium practice.
        </h1>
        <p className={styles.bannerSub}>
          Core DSA roadmaps, public problem solving, and contests remain open to every learner.
          Premium extends your workspace into Beyond LeetCode tracks and member-only problem sets.
        </p>
      </div>
      <div className={styles.tierCompare} aria-label="Included with Premium">
        <div className={styles.tierRow}>
          <Icon.Check size={16} />
          <span>Full reading and practice access on Beyond LeetCode and System Design roadmaps</span>
        </div>
        <div className={styles.tierRow}>
          <Icon.Check size={16} />
          <span>
            System Design Studio architecture whiteboard with independent human rubric reviews
          </span>
        </div>
        <div className={styles.tierRow}>
          <Icon.Check size={16} />
          <span>Server-verified access to Premium practice tracks and problems</span>
        </div>
        <div className={styles.tierRow}>
          <Icon.Clock size={16} />
          <span>30-day (720-hour) term per activation or renewal, stacked onto active expiry</span>
        </div>
      </div>
    </section>
  );
}

export function MembershipPage() {
  const { user, loading } = useAuth();
  if (loading)
    return (
      <div className={styles.page}>
        <p role="status">Loading session…</p>
      </div>
    );
  if (!user)
    return (
      <div className={styles.page}>
        <MembershipBanner />
        <Card label="Membership">
          <div style={{ display: 'grid', gap: 12, justifyItems: 'start' }}>
            <h2 style={{ margin: 0, fontSize: 18, fontWeight: 620 }}>Sign in to manage membership</h2>
            <p className={styles.checkoutCopy}>
              Sign in to view your current entitlement, activate simulated access, or review past
              receipts.
            </p>
            <Link href="/login?next=%2Fmembership" className="ac-button ac-button-primary">
              Sign in
            </Link>
          </div>
        </Card>
      </div>
    );
  return <MembershipSession key={`${user.id}:${user.role}`} />;
}

function MembershipSession() {
  const { user, refresh } = useAuth();
  const userId = user!.id;
  const read = useCallback((signal: AbortSignal) => membershipApi.me(signal, userId), [userId]);
  const { membership, setMembership, loading, error, retry } = useMembershipRead(read);
  const [cardIndex, setCardIndex] = useState(0);
  const [confirming, setConfirming] = useState(false);
  const [sessionWarning, setSessionWarning] = useState(false);
  return (
    <div className={styles.page}>
      <MembershipBanner />
      {loading && <p role="status">Loading membership…</p>}
      {error && <ErrorState title="Could not load membership" onRetry={retry} />}
      <div className={styles.grid}>
        <div style={{ display: 'grid', gap: 20 }}>
          <Card label="Mock checkout">
            <div className={styles.checkoutBox}>
              <h2 className={styles.checkoutTitle}>Mock checkout</h2>
              <p className={styles.checkoutCopy}>
                This is a simulated checkout. No payment is collected and no payment details are
                needed.
              </p>
              <p className={styles.checkoutCopy}>
                Each confirmed activation or renewal adds {durationDescription}
              </p>
              {!confirming && <SimulatedCheckout cardIndex={cardIndex} onSelect={setCardIndex} />}
              {!confirming && (
                <div>
                  <button
                    type="button"
                    className="ac-button ac-button-primary"
                    disabled={loading || error || !membership}
                    onClick={() => setConfirming(true)}
                  >
                    {membership?.active ? 'Renew membership' : 'Activate membership'}
                  </button>
                </div>
              )}
            </div>
          </Card>
          {confirming && (
            <MembershipConfirmation
              label="Confirm mock checkout"
              description="Confirm this simulated membership activation or renewal. No money will be charged."
              execute={async (id, signal) => {
                const { membership: current, receipt } = await membershipApi.checkout(
                  id,
                  signal,
                  userId,
                );
                const previous = membership?.receipts ?? [];
                return {
                  ...current,
                  receipts: receipt
                    ? [receipt, ...previous.filter((r) => r.id !== receipt.id)].slice(0, 50)
                    : previous,
                };
              }}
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
        </div>

        <div style={{ display: 'grid', gap: 20 }}>
          {membership && <MembershipStatus membership={membership} />}
          {membership && <ReceiptHistory receipts={membership.receipts ?? []} />}
        </div>
      </div>

      {sessionWarning && (
        <p role="alert" className="ac-inline-message ac-inline-message-error">
          Membership was updated, but the session could not be refreshed. Sign in again to reconcile
          your session.
        </p>
      )}
    </div>
  );
}
