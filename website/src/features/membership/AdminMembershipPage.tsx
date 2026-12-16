'use client';

import Link from 'next/link';
import { useCallback, useState } from 'react';
import { useAuth } from '@/components/AuthProvider';
import { AdminIcon } from '@/components/admin/AdminIcons';
import { AdminPageHeader, adminCard } from '@/components/admin/AdminStates';
import { CopyableId, StatusBadge } from '@/components/primitives';
import { Card, ErrorState, buttonStyles } from '@/components/ui';
import { membershipApi } from './api';
import {
  durationDescription,
  MembershipConfirmation,
  MembershipStatus,
  useMembershipRead,
} from './components';

const uuid = /^[0-9a-f]{8}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{12}$/i;

export function AdminMembershipPage() {
  const { user, loading } = useAuth();
  if (loading) return <p role="status">Loading session…</p>;
  if (user?.role !== 'admin') return <ErrorState title="Administrator access required" />;
  return <AdminSession key={user.id} />;
}

function AdminSession() {
  const [input, setInput] = useState('');
  const [target, setTarget] = useState('');
  const [invalid, setInvalid] = useState(false);

  return (
    <div style={{ display: 'grid', gap: 18 }}>
      <AdminPageHeader
        eyebrow="Entitlement Operations"
        title="Membership administration"
        description="Inspect account subscription status and issue or revoke audited 30-day administrative Premium grants."
        icon={<AdminIcon.Membership size={19} />}
        actions={
          <Link href="/admin/users" className="ac-hover-surface2" style={buttonStyles.secondary(36)}>
            <AdminIcon.Users size={15} /> Browse user UUIDs
          </Link>
        }
      />

      <div style={{ maxWidth: 820, display: 'grid', gap: 18 }}>
        <Card label="Select membership account">
          <form
            onSubmit={(event) => {
              event.preventDefault();
              const value = input.trim().toLowerCase();
              if (!uuid.test(value)) {
                setInvalid(true);
                return;
              }
              setInvalid(false);
              setTarget(value);
            }}
            style={{ display: 'grid', gap: 12 }}
          >
            <div style={{ display: 'grid', gap: 6 }}>
              <label htmlFor="membership-user" style={{ fontSize: 12.5, fontWeight: 650, color: 'var(--text2)' }}>
                Target user UUID
              </label>
              <div style={{ display: 'flex', flexWrap: 'wrap', gap: 10 }}>
                <input
                  id="membership-user"
                  className="ac-input"
                  placeholder="e.g. 12345678-1234-4234-8234-123456789abc"
                  value={input}
                  required
                  spellCheck={false}
                  aria-invalid={invalid}
                  aria-describedby={invalid ? 'membership-invalid' : undefined}
                  onChange={(event) => {
                    setInput(event.target.value);
                    setTarget('');
                    setInvalid(false);
                  }}
                  style={{ flex: '1 1 280px', fontFamily: 'var(--font-mono)', fontSize: 13 }}
                />
                <button type="submit" className="ac-button ac-button-primary" style={{ minHeight: 38 }}>
                  Look up membership
                </button>
              </div>
            </div>
            {invalid && (
              <p
                id="membership-invalid"
                role="alert"
                style={{ margin: 0, fontSize: 12.5, fontWeight: 600, color: 'var(--error)' }}
              >
                Enter a valid user UUID.
              </p>
            )}
            <p style={{ margin: 0, fontSize: 12, color: 'var(--text3)' }}>
              Tip: Copy any user&apos;s UUID directly from the Users console table using the copy chip.
            </p>
          </form>
        </Card>

        {target && <TargetMembership key={target} target={target} />}
      </div>
    </div>
  );
}

function TargetMembership({ target }: { target: string }) {
  const { user } = useAuth();
  const read = useCallback((signal: AbortSignal) => membershipApi.lookup(target, signal), [target]);
  const { membership, setMembership, loading, error, retry } = useMembershipRead(read);
  const [action, setAction] = useState<'grant' | 'revoke' | null>(null);
  return (
    <div style={{ display: 'grid', gap: 14 }}>
      <div
        style={{
          ...adminCard,
          padding: '12px 16px',
          display: 'flex',
          flexWrap: 'wrap',
          alignItems: 'center',
          justifyContent: 'space-between',
          gap: 10,
        }}
      >
        <span style={{ fontSize: 13, color: 'var(--text2)' }}>
          Target UUID: <code style={{ fontFamily: 'var(--font-mono)', color: 'var(--text)' }}>{target}</code>
        </span>
        <div style={{ display: 'flex', alignItems: 'center', gap: 8 }}>
          <CopyableId value={target} chars={8} />
          <StatusBadge tone="info">Audited Scope</StatusBadge>
        </div>
      </div>

      {loading && <p role="status" style={{ margin: 0, fontSize: 13.5, color: 'var(--text2)' }}>Loading membership…</p>}
      {error && <ErrorState title="Could not load this membership" onRetry={retry} />}
      {membership && <MembershipStatus membership={membership} />}
      {membership && !loading && !error && !action && (
        <Card label="Membership actions">
          <div style={{ display: 'grid', gap: 14 }}>
            <p style={{ margin: 0, fontSize: 13.5, color: 'var(--text2)', lineHeight: 1.55 }}>
              Grant adds {durationDescription} Revoke clears membership; existing access ends at the
              next credential refresh, within the current access-token lifetime.
            </p>
            <div style={{ display: 'flex', flexWrap: 'wrap', gap: 10 }}>
              <button
                type="button"
                className="ac-button ac-button-primary"
                onClick={() => setAction('grant')}
              >
                Grant 30 days
              </button>
              <button
                type="button"
                className="ac-button ac-button-danger"
                onClick={() => setAction('revoke')}
              >
                Revoke membership
              </button>
            </div>
          </div>
        </Card>
      )}
      {action && (
        <MembershipConfirmation
          key={action}
          label={action === 'grant' ? 'Confirm grant' : 'Confirm revoke'}
          description={`Confirm ${action} for user ${target}. ${action === 'grant' ? `Add ${durationDescription}` : 'Clear the entitlement. Existing credentials lose premium at their next refresh.'}`}
          execute={(id, signal) => membershipApi.change(target, action, id, signal, user!.id)}
          onSuccess={(result) => setMembership(result)}
          onClose={() => setAction(null)}
        />
      )}
    </div>
  );
}
