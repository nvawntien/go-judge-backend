'use client';

import Link from 'next/link';
import { useEffect, useRef, useState } from 'react';
import { useAuth } from '@/components/AuthProvider';
import { AdminIcon } from '@/components/admin/AdminIcons';
import {
  AdminForbiddenState,
  AdminLoadingState,
  AdminPageHeader,
  adminCard,
} from '@/components/admin/AdminStates';
import { CopyableId, StatusBadge, type StatusTone } from '@/components/primitives';
import { ErrorState } from '@/components/ui';
import type { Me } from '@/lib/types';
import { isContestId } from '../api';
import type { Contest } from '../types';
import { contestDate, contestError, contestStateLabel } from '../presentation';
import { adminContestApi, contestTitle, createContestInput } from './api';
import { PracticeRelease } from './PracticeRelease';

function stateTone(state: Contest['state']): StatusTone {
  switch (state) {
    case 'draft':
      return 'neutral';
    case 'scheduling':
      return 'warning';
    case 'upcoming':
      return 'info';
    case 'running':
    case 'reconciling':
      return 'brand';
    case 'finished':
      return 'success';
  }
}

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
        eyebrow="Competition Operations"
        title="Contest management"
        description="Inspect round metadata, update draft scheduling, and promote confirmed rounds to Astra Arena."
        icon={<AdminIcon.Contests size={19} />}
        actions={
          <Link className="ac-button ac-button-secondary" href="/admin/contests">
            ← Manage contests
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
        <div style={{ display: 'grid', gap: 16 }}>
          <section style={{ ...adminCard, padding: 22, display: 'grid', gap: 18 }}>
            <div style={{ display: 'flex', flexWrap: 'wrap', alignItems: 'flex-start', justifyContent: 'space-between', gap: 12, paddingBottom: 14, borderBottom: '1px solid var(--border)' }}>
              <div style={{ minWidth: 0 }}>
                <div style={{ display: 'flex', alignItems: 'center', gap: 10, flexWrap: 'wrap' }}>
                  <h2 style={{ margin: 0, fontSize: 20, fontWeight: 720, overflowWrap: 'anywhere' }}>
                    {data.title}
                  </h2>
                  <StatusBadge tone={stateTone(data.state)} dot>
                    {contestStateLabel(data.state)}
                  </StatusBadge>
                </div>
                <p role="status" style={{ margin: '6px 0 0', fontSize: 13, color: 'var(--text2)' }}>
                  {contestStateLabel(data.state)}
                  {data.state === 'scheduling' ? ' — confirmation is still pending.' : ''}
                  {!confirmed && data.state !== 'scheduling'
                    ? ' — This draft is not a confirmed public round yet.'
                    : ''}
                </p>
              </div>
              <CopyableId value={data.contest_id} prefix="UUID" chars={8} />
            </div>

            <dl
              style={{
                margin: 0,
                display: 'grid',
                gridTemplateColumns: 'repeat(auto-fit, minmax(min(100%, 210px), 1fr))',
                gap: 12,
              }}
            >
              <div style={{ padding: '10px 12px', borderRadius: 8, background: 'var(--surface2)', border: '1px solid var(--border)' }}>
                <dt style={{ fontSize: 11.5, fontWeight: 600, color: 'var(--text3)', marginBottom: 4 }}>Contest ID</dt>
                <dd style={{ margin: 0, fontFamily: 'var(--font-mono)', fontSize: 12, overflowWrap: 'anywhere' }}>
                  {data.contest_id}
                </dd>
              </div>
              <div style={{ padding: '10px 12px', borderRadius: 8, background: 'var(--surface2)', border: '1px solid var(--border)' }}>
                <dt style={{ fontSize: 11.5, fontWeight: 600, color: 'var(--text3)', marginBottom: 4 }}>Schedule revision</dt>
                <dd style={{ margin: 0, fontSize: 15, fontWeight: 700, fontVariantNumeric: 'tabular-nums' }}>
                  {data.schedule_revision}
                </dd>
              </div>
              <div style={{ padding: '10px 12px', borderRadius: 8, background: 'var(--surface2)', border: '1px solid var(--border)' }}>
                <dt style={{ fontSize: 11.5, fontWeight: 600, color: 'var(--text3)', marginBottom: 4 }}>Starts</dt>
                <dd style={{ margin: 0, fontSize: 13.5, fontWeight: 640 }}>
                  <time dateTime={data.starts_at}>{contestDate(data.starts_at)}</time>
                </dd>
              </div>
              <div style={{ padding: '10px 12px', borderRadius: 8, background: 'var(--surface2)', border: '1px solid var(--border)' }}>
                <dt style={{ fontSize: 11.5, fontWeight: 600, color: 'var(--text3)', marginBottom: 4 }}>Ends</dt>
                <dd style={{ margin: 0, fontSize: 13.5, fontWeight: 640 }}>
                  <time dateTime={data.ends_at}>{contestDate(data.ends_at)}</time>
                </dd>
              </div>
            </dl>

            <div>
              <div style={{ fontSize: 12, fontWeight: 700, textTransform: 'uppercase', letterSpacing: '0.04em', color: 'var(--text3)', marginBottom: 8 }}>
                DSA problems ({data.problem_ids.length})
              </div>
              <div style={{ display: 'flex', flexWrap: 'wrap', gap: 8 }}>
                {data.problem_ids.map((pid, idx) => (
                  <Link
                    key={pid}
                    href={`/admin/problems/${pid}`}
                    className="ac-hover-surface2"
                    style={{
                      display: 'inline-flex',
                      alignItems: 'center',
                      gap: 6,
                      padding: '6px 10px',
                      borderRadius: 7,
                      background: 'var(--surface2)',
                      border: '1px solid var(--border)',
                      color: 'var(--text)',
                      textDecoration: 'none',
                      fontSize: 12.5,
                      fontWeight: 600,
                    }}
                  >
                    <span style={{ color: 'var(--accent-fg)', fontWeight: 700 }}>
                      {String.fromCharCode(65 + idx)}
                    </span>
                    <span style={{ fontFamily: 'var(--font-mono)' }}>#{pid}</span>
                  </Link>
                ))}
              </div>
            </div>

            {editable && (
              <form
                onSubmit={(event) => {
                  event.preventDefault();
                  void update('rename');
                }}
                style={{
                  display: 'flex',
                  alignItems: 'flex-end',
                  flexWrap: 'wrap',
                  gap: 12,
                  padding: 14,
                  borderRadius: 10,
                  background: 'var(--surface2)',
                  border: '1px solid var(--border)',
                }}
              >
                <label style={{ flex: '1 1 260px', fontSize: 12.5, fontWeight: 600, color: 'var(--text2)' }}>
                  Title
                  <input
                    className="ac-input"
                    value={title}
                    disabled={pending !== null}
                    onChange={(event) => setTitle(event.target.value)}
                    style={{ display: 'block', width: '100%', marginTop: 6 }}
                  />
                </label>
                {data.state === 'draft' && (
                  <label style={{ fontSize: 12.5, fontWeight: 600, color: 'var(--text2)' }}>
                    New start (local time, optional)
                    <input
                      type="datetime-local"
                      className="ac-input"
                      value={start}
                      disabled={pending !== null}
                      onChange={(event) => setStart(event.target.value)}
                      style={{ display: 'block', marginTop: 6 }}
                    />
                  </label>
                )}
                <button
                  type="submit"
                  className="ac-button ac-button-secondary"
                  disabled={pending !== null}
                  style={{ minHeight: 38 }}
                >
                  {pending === 'rename' ? 'Saving…' : start ? 'Save draft' : 'Save title'}
                </button>
              </form>
            )}

            {actionError && (
              <p
                role="alert"
                style={{
                  margin: 0,
                  padding: '10px 14px',
                  borderRadius: 8,
                  background: 'var(--error-bg)',
                  border: '1px solid rgba(239, 68, 68, 0.32)',
                  color: 'var(--error)',
                  fontSize: 13,
                  fontWeight: 600,
                }}
              >
                {actionError}
              </p>
            )}

            <div
              style={{
                display: 'flex',
                flexWrap: 'wrap',
                alignItems: 'center',
                gap: 12,
                paddingTop: 12,
                borderTop: '1px solid var(--border)',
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
          </section>

          {data.state === 'finished' && (
            <section style={{ ...adminCard, padding: 22, display: 'grid', gap: 12 }}>
              <div>
                <h3 style={{ margin: 0, fontSize: 16, fontWeight: 700 }}>Practice release</h3>
                <p style={{ margin: '4px 0 0', fontSize: 13, color: 'var(--text2)' }}>
                  Publishing makes a contest problem available in the public practice catalog. Review each selection before publishing.
                </p>
              </div>
              <div style={{ display: 'grid', gap: 10 }}>
                {data.problem_ids.map((pid) => (
                  <PracticeRelease key={pid} id={pid} />
                ))}
              </div>
            </section>
          )}
        </div>
      )}
    </>
  );
}
