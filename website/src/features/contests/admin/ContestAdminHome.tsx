'use client';

import Link from 'next/link';
import { useRouter } from 'next/navigation';
import { useState, type FormEvent } from 'react';
import { useAuth } from '@/components/AuthProvider';
import {
  AdminForbiddenState,
  AdminLoadingState,
  AdminPageHeader,
} from '@/components/admin/AdminStates';
import { isContestId } from '../api';

export function ContestAdminHome() {
  const { user, loading } = useAuth();
  if (loading) return <AdminLoadingState />;
  if (user?.role !== 'admin') return <AdminForbiddenState />;
  return <OpenContestForm key={user.id} />;
}

function OpenContestForm() {
  const router = useRouter();
  const [id, setId] = useState('');
  const [error, setError] = useState(false);
  const open = (event: FormEvent) => {
    event.preventDefault();
    if (!isContestId(id.trim())) {
      setError(true);
      return;
    }
    router.push(`/admin/contests/${id.trim()}`);
  };
  return (
    <>
      <AdminPageHeader
        title="Manage contests"
        description="Create a draft, select four DSA problems and confirm its schedule."
        actions={
          <Link className="ac-button ac-button-primary" href="/admin/contests/new">
            Create contest
          </Link>
        }
      />
      <section className="ac-panel" style={{ padding: 24 }}>
        <h2 style={{ marginTop: 0 }}>Open an existing contest</h2>
        <form
          onSubmit={open}
          style={{ display: 'flex', flexWrap: 'wrap', gap: 12, alignItems: 'end' }}
        >
          <label style={{ flex: '1 1 280px' }}>
            Contest ID
            <input
              className="ac-input"
              value={id}
              onChange={(event) => {
                setId(event.target.value);
                setError(false);
              }}
              placeholder="Contest UUID"
              style={{ display: 'block', width: '100%', marginTop: 8 }}
            />
          </label>
          <button type="submit" className="ac-button ac-button-secondary">
            Open contest
          </button>
        </form>
        {error && <p role="alert">Enter a valid contest ID.</p>}
        <p style={{ color: 'var(--text2)' }}>
          The draft ID is shown after creation. Drafts remain private until their schedule is
          confirmed.
        </p>
        <Link href="/contests">View public contests</Link>
      </section>
    </>
  );
}
