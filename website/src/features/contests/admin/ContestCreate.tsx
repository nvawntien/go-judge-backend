'use client';

import Link from 'next/link';
import { useRouter } from 'next/navigation';
import { useEffect, useRef, useState, type FormEvent } from 'react';
import { useAuth } from '@/components/AuthProvider';
import {
  AdminForbiddenState,
  AdminLoadingState,
  AdminPageHeader,
} from '@/components/admin/AdminStates';
import { adminProblemApi } from '@/lib/api';
import type { Me, Problem } from '@/lib/types';
import { contestError } from '../presentation';
import { adminContestApi, createContestInput, type CreateContest } from './api';

export function ContestCreate() {
  const { user, loading } = useAuth();
  if (loading) return <AdminLoadingState />;
  if (user?.role !== 'admin') return <AdminForbiddenState />;
  return <CreateForm key={user.id} user={user} />;
}

function CreateForm({ user }: { user: Me }) {
  const router = useRouter();
  const owner = useRef(user);
  owner.current = user;
  const searchController = useRef<AbortController | null>(null);
  const mutation = useRef<AbortController | null>(null);
  const request = useRef<CreateContest | null>(null);
  const [title, setTitle] = useState('');
  const [starts, setStarts] = useState('');
  const [ids, setIds] = useState(['', '', '', '']);
  const [search, setSearch] = useState('');
  const [problems, setProblems] = useState<Problem[] | null>(null);
  const [searching, setSearching] = useState(false);
  const [searchError, setSearchError] = useState<string | null>(null);
  const [attempt, setAttempt] = useState<CreateContest | null>(null);
  const [pending, setPending] = useState(false);
  const [error, setError] = useState<string | null>(null);
  const [created, setCreated] = useState(false);

  useEffect(() => {
    setPending(false);
    setSearching(false);
    if (request.current)
      setError('Your account state changed. Check the draft or retry the same request.');
    return () => {
      searchController.current?.abort();
      searchController.current = null;
      mutation.current?.abort();
      mutation.current = null;
    };
  }, [user]);

  const findProblems = async () => {
    searchController.current?.abort();
    const controller = new AbortController();
    searchController.current = controller;
    setSearching(true);
    setSearchError(null);
    setProblems(null);
    try {
      const data = await adminProblemApi.list(
        { search: search.trim(), track: 'dsa', page: 1, limit: 20 },
        controller.signal,
      );
      if (!controller.signal.aborted && owner.current === user) {
        setProblems(
          data.items.filter(
            (problem) =>
              problem.track === 'dsa' && Number.isSafeInteger(problem.id) && problem.id > 0,
          ),
        );
      }
    } catch (cause) {
      if (!controller.signal.aborted && owner.current === user) setSearchError(contestError(cause));
    } finally {
      if (!controller.signal.aborted && owner.current === user) setSearching(false);
    }
  };

  const create = async (event: FormEvent) => {
    event.preventDefault();
    if (mutation.current || created) return;
    if (!request.current) {
      try {
        request.current = createContestInput(crypto.randomUUID(), title, starts, ids);
      } catch (cause) {
        setError(cause instanceof Error ? cause.message : 'Check the draft fields.');
        return;
      }
    }
    const body = request.current;
    const controller = new AbortController();
    mutation.current = controller;
    const canRetry = () => !controller.signal.aborted && owner.current === user;
    setAttempt(body);
    setPending(true);
    setError(null);
    try {
      const data = await adminContestApi.create(body, { signal: controller.signal, canRetry });
      if (canRetry()) {
        request.current = null;
        setCreated(true);
        router.push(`/admin/contests/${data.contest_id}`);
      }
    } catch (cause) {
      if (canRetry()) setError(contestError(cause));
    } finally {
      if (mutation.current === controller) mutation.current = null;
      if (canRetry()) setPending(false);
    }
  };

  const select = (id: string) =>
    setIds((current) => {
      if (current.includes(id)) return current;
      const slot = current.findIndex((value) => !value.trim());
      return slot < 0 ? current : current.map((value, index) => (index === slot ? id : value));
    });

  return (
    <>
      <AdminPageHeader
        title="Create contest"
        description="Draft a 90-minute round with four distinct DSA problems. Scheduling is confirmed separately."
        actions={
          <Link className="ac-button ac-button-secondary" href="/admin/contests">
            Manage contests
          </Link>
        }
      />
      <form
        onSubmit={(event) => void create(event)}
        className="ac-panel"
        style={{ padding: 'clamp(16px, 4vw, 28px)' }}
      >
        <fieldset
          disabled={attempt !== null}
          style={{ border: 0, margin: 0, padding: 0, display: 'grid', gap: 20 }}
        >
          <legend style={{ marginBottom: 16, fontWeight: 600 }}>Round details</legend>
          <label>
            Title
            <input
              className="ac-input"
              value={title}
              onChange={(event) => setTitle(event.target.value)}
              style={{ display: 'block', width: '100%', marginTop: 8 }}
            />
          </label>
          <label>
            Start time (your local timezone)
            <input
              type="datetime-local"
              className="ac-input"
              value={starts}
              onChange={(event) => setStarts(event.target.value)}
              style={{ display: 'block', maxWidth: '100%', marginTop: 8 }}
            />
          </label>
          <div>
            <h2 style={{ fontSize: 17 }}>Select four DSA problems</h2>
            <div style={{ display: 'flex', flexWrap: 'wrap', gap: 12, alignItems: 'end' }}>
              <label style={{ flex: '1 1 240px' }}>
                Search problems
                <input
                  className="ac-input"
                  value={search}
                  onChange={(event) => setSearch(event.target.value)}
                  onKeyDown={(event) => {
                    if (event.key === 'Enter') {
                      event.preventDefault();
                      void findProblems();
                    }
                  }}
                  style={{ display: 'block', width: '100%', marginTop: 8 }}
                />
              </label>
              <button
                type="button"
                className="ac-button ac-button-secondary"
                disabled={searching}
                onClick={() => void findProblems()}
              >
                Search DSA problems
              </button>
            </div>
            {searching && <p role="status">Searching problems…</p>}
            {searchError && <p role="alert">{searchError}</p>}
            {problems?.length === 0 && (
              <p>
                No selectable DSA problems found. Try another search or enter exact problem IDs
                below.
              </p>
            )}
            {problems && problems.length > 0 && (
              <ul style={{ paddingLeft: 20 }}>
                {problems.map((problem) => (
                  <li key={problem.id} style={{ padding: '8px 0' }}>
                    #{problem.id} {problem.title}{' '}
                    <button
                      type="button"
                      className="ac-button ac-button-secondary"
                      disabled={ids.includes(String(problem.id)) || ids.every((id) => id.trim())}
                      onClick={() => select(String(problem.id))}
                    >
                      {ids.includes(String(problem.id)) ? 'Selected' : `Select ${problem.title}`}
                    </button>
                  </li>
                ))}
              </ul>
            )}
          </div>
          <div
            style={{
              display: 'grid',
              gridTemplateColumns: 'repeat(auto-fit, minmax(min(100%, 180px), 1fr))',
              gap: 16,
            }}
          >
            {ids.map((id, index) => (
              <label key={index}>
                Problem {index + 1} ID
                <input
                  className="ac-input"
                  inputMode="numeric"
                  value={id}
                  onChange={(event) =>
                    setIds((current) =>
                      current.map((value, position) =>
                        position === index ? event.target.value : value,
                      ),
                    )
                  }
                  style={{ display: 'block', width: '100%', marginTop: 8 }}
                />
              </label>
            ))}
          </div>
        </fieldset>
        {error && (
          <div role="alert">
            <p>{error}</p>
            {attempt && (
              <p>
                Creation is not confirmed. Retry the same draft or check its saved state before
                starting another.
              </p>
            )}
          </div>
        )}
        {created && <p role="status">Draft created. Open it to review and confirm scheduling.</p>}
        <div
          style={{
            display: 'flex',
            flexWrap: 'wrap',
            gap: 16,
            marginTop: 24,
            alignItems: 'center',
          }}
        >
          {!created && (
            <button
              type="submit"
              className="ac-button ac-button-primary"
              disabled={pending}
              aria-busy={pending}
            >
              {pending ? 'Creating…' : attempt ? 'Retry create draft' : 'Create draft'}
            </button>
          )}
          {attempt && (
            <Link href={`/admin/contests/${attempt.contest_id}`}>
              Open draft {attempt.contest_id}
            </Link>
          )}
          {attempt && !pending && (
            <button
              type="button"
              className="ac-button ac-button-secondary"
              onClick={() => {
                request.current = null;
                setAttempt(null);
                setError(null);
                setCreated(false);
              }}
            >
              Start another draft
            </button>
          )}
        </div>
      </form>
    </>
  );
}
