'use client';

import Link from 'next/link';
import { PracticeRelease } from './PracticeRelease';
import { useEffect, useRef, useState } from 'react';
import { useAuth } from '@/components/AuthProvider';
import {
  AdminForbiddenState,
  AdminLoadingState,
  AdminPageHeader,
} from '@/components/admin/AdminStates';
import { ErrorState } from '@/components/ui';
import type { Me } from '@/lib/types';
import { isContestId } from '../api';
import type { Contest } from '../types';
import { contestDate, contestError, contestStateLabel } from '../presentation';
import { adminContestApi, contestTitle, createContestInput } from './api';

export function ContestManage({ id }: { id: string }) {
  const { user, loading } = useAuth();
  if (loading) return <AdminLoadingState />;
  if (user?.role !== 'admin') return <AdminForbiddenState />;
  if (!isContestId(id))
    return <ErrorState title="Invalid contest" detail="Open a valid draft from Manage contests." />;
  return <ManageDraft key={`${user.id}:${id}`} id={id} user={user} />;
}

function ManageDraft({ id, user }: { id: string; user: Me }) {
  const owner = useRef(user);
  owner.current = user;
  const mutation = useRef<AbortController | null>(null);
  const [data, setData] = useState<Contest | null>(null);
  const [start, setStart] = useState('');
  const [title, setTitle] = useState('');
  const [error, setError] = useState<string | null>(null);
  const [actionError, setActionError] = useState<string | null>(null);
  const [pending, setPending] = useState<'rename' | 'schedule' | null>(null);
  const [refresh, setRefresh] = useState(0);

  useEffect(() => {
    const controller = new AbortController();
    const canRetry = () => !controller.signal.aborted && owner.current === user;
    setData(null);
    setError(null);
    setActionError(null);
    setPending(null);
    void adminContestApi.get(id, { signal: controller.signal, canRetry }).then(
      (result) => {
        if (canRetry()) {
          setData(result);
          setTitle(result.title);
          setStart('');
        }
      },
      (cause: unknown) => {
        if (canRetry()) setError(contestError(cause));
      },
    );
    return () => {
      controller.abort();
      mutation.current?.abort();
      mutation.current = null;
    };
  }, [id, refresh, user]);

  const update = async (kind: 'rename' | 'schedule') => {
    if (!data || mutation.current) return;
    let nextTitle = title;
    let startsAt: string | undefined;
    if (kind === 'rename') {
      try {
        nextTitle = contestTitle(title);
        if (start && data.state === 'draft')
          startsAt = createContestInput(id, title, start, data.problem_ids).starts_at;
      } catch (cause) {
        setActionError(cause instanceof Error ? cause.message : 'Check the title.');
        return;
      }
    }
    const controller = new AbortController();
    mutation.current = controller;
    const canRetry = () => !controller.signal.aborted && owner.current === user;
    setPending(kind);
    setActionError(null);
    try {
      const result =
        kind === 'rename'
          ? await adminContestApi.rename(
              id,
              nextTitle,
              data.schedule_revision,
              {
                signal: controller.signal,
                canRetry,
              },
              startsAt,
            )
          : await adminContestApi.schedule(id, data.schedule_revision, {
              signal: controller.signal,
              canRetry,
            });
      if (canRetry()) {
        setData(result);
        setTitle(result.title);
        setStart('');
      }
    } catch (cause) {
      if (canRetry()) setActionError(contestError(cause));
    } finally {
      if (mutation.current === controller) mutation.current = null;
      if (canRetry()) setPending(null);
    }
  };

  const confirmed = data && !['draft', 'scheduling'].includes(data.state);
  const editable = data && ['draft', 'scheduling', 'upcoming'].includes(data.state);
  return (
    <>
      <AdminPageHeader
        title="Contest management"
        description="Review the private draft and request its authoritative schedule."
        actions={
          <Link className="ac-button ac-button-secondary" href="/admin/contests">
            Manage contests
          </Link>
        }
      />
      {error ? (
        <ErrorState
          title="Draft unavailable"
          detail={error}
          onRetry={() => setRefresh((n) => n + 1)}
        />
      ) : !data ? (
        <AdminLoadingState title="Loading contest draft" />
      ) : (
        <section className="ac-panel" style={{ padding: 'clamp(16px, 4vw, 28px)' }}>
          <h2 style={{ overflowWrap: 'anywhere' }}>{data.title}</h2>
          <p role="status">
            {contestStateLabel(data.state)}
            {data.state === 'scheduling' ? ' — confirmation is still pending.' : ''}
          </p>
          <dl
            style={{
              display: 'grid',
              gridTemplateColumns: 'auto minmax(0, 1fr)',
              gap: '12px 20px',
            }}
          >
            <dt>Contest ID</dt>
            <dd style={{ margin: 0, overflowWrap: 'anywhere' }}>{data.contest_id}</dd>
            <dt>Revision</dt>
            <dd style={{ margin: 0 }}>{data.schedule_revision}</dd>
            <dt>Starts</dt>
            <dd style={{ margin: 0 }}>
              <time dateTime={data.starts_at}>{contestDate(data.starts_at)}</time>
            </dd>
            <dt>Ends</dt>
            <dd style={{ margin: 0 }}>
              <time dateTime={data.ends_at}>{contestDate(data.ends_at)}</time>
            </dd>
          </dl>
          <p style={{ overflowWrap: 'anywhere' }}>
            DSA problems: {data.problem_ids.map((id) => `#${id}`).join(', ')}
          </p>
          {editable && (
            <form
              onSubmit={(event) => {
                event.preventDefault();
                void update('rename');
              }}
              style={{
                display: 'flex',
                alignItems: 'end',
                flexWrap: 'wrap',
                gap: 16,
                marginTop: 24,
              }}
            >
              <label style={{ flex: '1 1 260px' }}>
                Title
                <input
                  className="ac-input"
                  value={title}
                  disabled={pending !== null}
                  onChange={(event) => setTitle(event.target.value)}
                  style={{ display: 'block', width: '100%', marginTop: 8 }}
                />
              </label>
              {data.state === 'draft' && (
                <label>
                  New start (local time, optional)
                  <input
                    type="datetime-local"
                    className="ac-input"
                    value={start}
                    disabled={pending !== null}
                    onChange={(event) => setStart(event.target.value)}
                  />
                </label>
              )}
              <button
                type="submit"
                className="ac-button ac-button-secondary"
                disabled={pending !== null}
              >
                {pending === 'rename' ? 'Saving…' : start ? 'Save draft' : 'Save title'}
              </button>
            </form>
          )}
          {data.state === 'finished' && (
            <section>
              <h3>Practice release</h3>
              <p>
                Publishing makes a problem available in the public practice catalog. Review each
                selection before publishing.
              </p>
              {data.problem_ids.map((id) => (
                <PracticeRelease key={id} id={id} />
              ))}
            </section>
          )}
          {actionError && <p role="alert">{actionError}</p>}
          <div
            style={{
              display: 'flex',
              flexWrap: 'wrap',
              alignItems: 'center',
              gap: 16,
              marginTop: 24,
            }}
          >
            {!confirmed && (
              <button
                type="button"
                className="ac-button ac-button-primary"
                disabled={pending !== null || !!start || title !== data.title}
                onClick={() => void update('schedule')}
              >
                {pending === 'schedule' ? 'Confirming…' : 'Confirm schedule'}
              </button>
            )}
            {confirmed && (
              <Link className="ac-button ac-button-primary" href={`/contests/${id}`}>
                View public contest
              </Link>
            )}
            <button
              type="button"
              className="ac-button ac-button-secondary"
              disabled={pending !== null}
              onClick={() => setRefresh((n) => n + 1)}
            >
              Reload draft
            </button>
          </div>
          {!confirmed && (
            <p style={{ color: 'var(--text2)' }}>This draft is not a confirmed public round yet.</p>
          )}
        </section>
      )}
    </>
  );
}
