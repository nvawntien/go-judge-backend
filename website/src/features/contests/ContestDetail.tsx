'use client';

import Link from 'next/link';
import { useCallback, useEffect, useRef, useState } from 'react';
import { useAuth } from '@/components/AuthProvider';
import { ErrorState } from '@/components/ui';
import { contestApi, isContestId } from './api';
import type { Contest, ContestRegistration } from './types';
import { roleAtLeast } from '@/components/admin/roles';
import { SwitchWarnings, FlagReview, useSwitchQueue } from './Focus';
import { Countdown } from './Countdown';
import { contestDate, contestError, contestStateLabel } from './presentation';

export function ContestDetail({ id }: { id: string }) {
  const { user, loading: authLoading } = useAuth();
  const [revision, setRevision] = useState(0);
  const [result, setResult] = useState<{
    id: string;
    owner: typeof user;
    data?: Contest;
    error?: string;
  } | null>(null);
  const [registration, setRegistration] = useState<{
    id: string;
    owner: typeof user;
    data?: ContestRegistration;
    pending: boolean;
    error?: string;
  } | null>(null);
  const [registrationRetry, setRegistrationRetry] = useState(0);
  const current = useRef({ id, user });
  const mutation = useRef<AbortController | null>(null);
  current.current = { id, user };

  useEffect(() => {
    setResult(null);
    if (!isContestId(id) || authLoading) return;
    const controller = new AbortController();
    void contestApi.detail(id, controller.signal).then(
      (data) => {
        if (
          !controller.signal.aborted &&
          current.current.id === id &&
          current.current.user === user
        )
          setResult({ id, owner: user, data });
      },
      (error: unknown) => {
        if (
          !controller.signal.aborted &&
          current.current.id === id &&
          current.current.user === user
        )
          setResult({ id, owner: user, error: contestError(error) });
      },
    );
    return () => controller.abort();
  }, [authLoading, id, revision, user]);

  useEffect(() => {
    setRegistration(null);
    mutation.current?.abort();
    mutation.current = null;
    if (!isContestId(id) || !user || authLoading) return;
    const controller = new AbortController();
    const isCurrent = () =>
      !controller.signal.aborted && current.current.id === id && current.current.user === user;
    void contestApi.registration(id, controller.signal, isCurrent).then(
      (data) => {
        if (isCurrent()) setRegistration({ id, owner: user, data, pending: false });
      },
      (error: unknown) => {
        if (isCurrent())
          setRegistration({ id, owner: user, pending: false, error: contestError(error) });
      },
    );
    return () => {
      controller.abort();
      mutation.current?.abort();
      mutation.current = null;
    };
  }, [authLoading, id, registrationRetry, user]);

  const refresh = useCallback(() => setRevision((n) => n + 1), []);

  const visible = result?.id === id && result.owner === user ? result : null;
  const action = registration?.id === id && registration.owner === user ? registration : null;
  const contest = visible?.data;
  const switches = useSwitchQueue(
    id,
    user?.id,
    Boolean(contest?.tab_switch_rule && contest.state === 'running' && action?.data?.registered),
  );
  if (!isContestId(id))
    return <ErrorState title="Invalid contest" detail="Choose a contest from the catalog." />;

  const register = async () => {
    if (
      !user ||
      !contest?.capabilities.registration ||
      action?.data?.registered !== false ||
      mutation.current
    )
      return;
    const controller = new AbortController();
    mutation.current = controller;
    const isCurrent = () =>
      !controller.signal.aborted && current.current.id === id && current.current.user === user;
    setRegistration({ id, owner: user, data: action.data, pending: true });
    try {
      const confirmed = await contestApi.register(id, controller.signal, isCurrent);
      if (isCurrent()) {
        setRegistration({ id, owner: user, data: confirmed, pending: false });
      }
    } catch (error) {
      if (isCurrent())
        setRegistration({
          id,
          owner: user,
          data: action.data,
          pending: false,
          error: contestError(error),
        });
    } finally {
      if (mutation.current === controller) mutation.current = null;
    }
  };

  if (visible?.error)
    return <ErrorState title="Contest unavailable" detail={visible.error} onRetry={refresh} />;
  if (!contest) return <p role="status">Loading contest…</p>;
  const openForRegistration = contest.capabilities.registration;
  const registered = action?.data?.registered === true;

  return (
    <section className="ac-panel" style={{ padding: 'clamp(16px, 4vw, 32px)' }}>
      <p style={{ color: 'var(--accent-fg)' }}>{contestStateLabel(contest.state)}</p>
      <h2 style={{ overflowWrap: 'anywhere' }}>{contest.title}</h2>
      <dl style={{ display: 'grid', gridTemplateColumns: 'auto minmax(0, 1fr)', gap: '12px 20px' }}>
        <dt>Starts</dt>
        <dd style={{ margin: 0 }}>
          <time dateTime={contest.starts_at}>{contestDate(contest.starts_at)}</time>
        </dd>
        <dt>Ends</dt>
        <dd style={{ margin: 0 }}>
          <time dateTime={contest.ends_at}>{contestDate(contest.ends_at)}</time>
        </dd>
        <dt>Format</dt>
        <dd style={{ margin: 0 }}>
          Four problems · {(Date.parse(contest.ends_at) - Date.parse(contest.starts_at)) / 60000}{' '}
          minutes
        </dd>
      </dl>
      {contest.tab_switch_rule && (
        <>
          <p>
            Leaving this contest tab, including minimizing it, may count as a switch. The first two
            switches give warnings. The third flags your participation for moderator review and
            excludes this result from rating. You can still finish. This deterrent can miss switches
            or flag innocent ones.
          </p>
          {registered && contest.state === 'running' && user && <SwitchWarnings {...switches} />}
          {contest.state === 'finished' && user && roleAtLeast(user.role, 'moderator') && (
            <FlagReview key={id + user.id} id={id} />
          )}
        </>
      )}
      <Countdown contest={contest} onBoundary={refresh} />
      {authLoading ? (
        <p role="status">Checking your account…</p>
      ) : registered ? (
        <p role="status">You are registered for this contest.</p>
      ) : !openForRegistration ? (
        <p>Registration is closed for this contest.</p>
      ) : !user ? (
        <Link
          className="ac-button ac-button-primary"
          href={`/login?next=${encodeURIComponent(`/contests/${id}`)}`}
        >
          Sign in to register
        </Link>
      ) : action?.data ? (
        <button
          className="ac-button ac-button-primary"
          type="button"
          disabled={action.pending}
          aria-busy={action.pending}
          onClick={() => void register()}
        >
          {action.pending ? 'Registering…' : 'Register for contest'}
        </button>
      ) : !action?.error ? (
        <p role="status">Checking registration…</p>
      ) : null}
      {action?.error && (
        <div role="alert">
          <p>{action.error}</p>
          <button
            type="button"
            className="ac-button ac-button-secondary"
            onClick={() => setRegistrationRetry((n) => n + 1)}
          >
            Check registration again
          </button>
        </div>
      )}
      {contest.problem_ids.length > 0 && (
        <section aria-label="Contest problems">
          <h3>Contest problems</h3>
          <ul>
            {contest.problem_ids.map((problem, i) => (
              <li key={problem}>
                <Link href={`/contests/${id}/problems/${problem}`}>
                  Problem {i + 1} · #{problem}
                </Link>
              </li>
            ))}
          </ul>
        </section>
      )}
      {contest.state === 'running' && registered && !contest.capabilities.submission && (
        <p>Contest submissions are not available yet.</p>
      )}
      <div style={{ display: 'flex', gap: 16, flexWrap: 'wrap', marginTop: 24 }}>
        <Link href={`/contests/${id}/standings`}>View standings</Link>
        {user?.role === 'admin' && <Link href={`/admin/contests/${id}`}>Manage this contest</Link>}
        <Link href="/contests">All contests</Link>
        <button className="ac-button ac-button-secondary" type="button" onClick={refresh}>
          Refresh contest
        </button>
      </div>
    </section>
  );
}
