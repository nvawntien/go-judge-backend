'use client';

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
    <div style={{ maxWidth: 760, padding: 20, display: 'grid', gap: 20 }}>
      <h1>Membership administration</h1>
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
        >
          <label htmlFor="membership-user">Target user UUID</label>
          <input
            id="membership-user"
            className="ac-input"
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
          />
          {invalid && (
            <p id="membership-invalid" role="alert">
              Enter a valid user UUID.
            </p>
          )}
          <button type="submit" className="ac-button ac-button-primary">
            Look up membership
          </button>
        </form>
      </Card>
      {target && <TargetMembership key={target} target={target} />}
    </div>
  );
}

function TargetMembership({ target }: { target: string }) {
  const { user } = useAuth();
  const read = useCallback((signal: AbortSignal) => membershipApi.lookup(target, signal), [target]);
  const { membership, setMembership, loading, error, retry } = useMembershipRead(read);
  const [action, setAction] = useState<'grant' | 'revoke' | null>(null);
  return (
    <>
      <p>
        Target UUID: <code>{target}</code>
      </p>
      {loading && <p role="status">Loading membership…</p>}
      {error && <ErrorState title="Could not load this membership" onRetry={retry} />}
      {membership && <MembershipStatus membership={membership} />}
      {membership && !loading && !error && !action && (
        <Card label="Membership actions">
          <p>
            Grant adds {durationDescription} Revoke clears membership; existing access ends at the
            next credential refresh, within the current access-token lifetime.
          </p>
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
    </>
  );
}
