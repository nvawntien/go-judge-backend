'use client';

import Link from 'next/link';
import { useRouter } from 'next/navigation';
import { useEffect, useMemo, useRef, useState, type FormEvent } from 'react';
import { useAuth } from '@/components/AuthProvider';
import { DifficultyPill } from '@/components/admin/AdminData';
import { AdminIcon } from '@/components/admin/AdminIcons';
import {
  AdminForbiddenState,
  AdminLoadingState,
  AdminPageHeader,
  adminCard,
} from '@/components/admin/AdminStates';
import { StatusBadge } from '@/components/primitives';
import { adminProblemApi } from '@/lib/api';
import type { Me, Problem } from '@/lib/types';
import { contestDate, contestError } from '../presentation';
import { adminContestApi, createContestInput, type CreateContest } from './api';

const WORKFLOW_STEPS = [
  { step: 1, title: 'Contest information', subtitle: 'Title & round identity' },
  { step: 2, title: 'Schedule window', subtitle: 'Local start → UTC lock' },
  { step: 3, title: 'Problem selection', subtitle: '4 distinct DSA problems' },
  { step: 4, title: 'Review & create draft', subtitle: 'Private until scheduled' },
] as const;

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

  const filledProblemCount = useMemo(
    () => new Set(ids.map((v) => v.trim()).filter(Boolean)).size,
    [ids],
  );
  const parsedStartPreview = useMemo(() => {
    if (!/^\d{4}-\d{2}-\d{2}T\d{2}:\d{2}$/.test(starts)) return null;
    const d = new Date(starts);
    if (!Number.isFinite(d.getTime())) return null;
    return contestDate(d.toISOString());
  }, [starts]);

  const stepDone = [
    title.trim().length > 0 && [...title.trim()].length <= 200,
    parsedStartPreview !== null,
    filledProblemCount === 4,
    created,
  ];

  return (
    <>
      <AdminPageHeader
        eyebrow="Contest Authoring"
        title="Create contest"
        description="Draft a private competition round with four distinct DSA problems. Schedule activation is confirmed on the next screen."
        icon={<AdminIcon.Contests size={19} />}
        actions={
          <Link className="ac-button ac-button-secondary" href="/admin/contests">
            ← Manage contests
          </Link>
        }
      />

      <ol
        aria-label="Contest authoring workflow"
        style={{
          listStyle: 'none',
          margin: '0 0 18px',
          padding: 12,
          ...adminCard,
          display: 'grid',
          gridTemplateColumns: 'repeat(auto-fit, minmax(min(100%, 200px), 1fr))',
          gap: 10,
        }}
      >
        {WORKFLOW_STEPS.map((item, idx) => {
          const complete = stepDone[idx];
          return (
            <li
              key={item.step}
              style={{
                display: 'flex',
                alignItems: 'center',
                gap: 10,
                padding: '8px 10px',
                borderRadius: 8,
                background: complete ? 'var(--success-bg)' : 'var(--surface2)',
                border: `1px solid ${complete ? 'rgba(34, 197, 94, 0.28)' : 'var(--border)'}`,
              }}
            >
              <span
                aria-hidden="true"
                style={{
                  width: 24,
                  height: 24,
                  borderRadius: '50%',
                  background: complete ? 'var(--success)' : 'var(--surface3)',
                  color: complete ? '#fff' : 'var(--text2)',
                  fontSize: 11.5,
                  fontWeight: 700,
                  display: 'inline-flex',
                  alignItems: 'center',
                  justifyContent: 'center',
                  flexShrink: 0,
                }}
              >
                {complete ? '✓' : item.step}
              </span>
              <div style={{ minWidth: 0 }}>
                <div style={{ fontSize: 12.5, fontWeight: 680, color: 'var(--text)' }}>{item.title}</div>
                <div style={{ fontSize: 11, color: 'var(--text3)' }}>{item.subtitle}</div>
              </div>
            </li>
          );
        })}
      </ol>

      <form
        onSubmit={(event) => void create(event)}
        style={{ display: 'grid', gap: 16 }}
      >
        <fieldset
          disabled={attempt !== null}
          style={{ border: 0, margin: 0, padding: 0, display: 'grid', gap: 16 }}
        >
          <legend className="sr-only">Round details</legend>

          <div
            style={{
              display: 'grid',
              gridTemplateColumns: 'repeat(auto-fit, minmax(min(100%, 340px), 1fr))',
              gap: 16,
            }}
          >
            {/* Step 1: Contest information */}
            <section style={{ ...adminCard, padding: 20, display: 'grid', gap: 12 }}>
              <div style={{ display: 'flex', alignItems: 'center', justifyContent: 'space-between', gap: 8 }}>
                <div>
                  <span style={{ fontSize: 11, fontWeight: 700, textTransform: 'uppercase', letterSpacing: '0.05em', color: 'var(--accent-fg)' }}>
                    Step 1
                  </span>
                  <h2 style={{ margin: '2px 0 0', fontSize: 15.5, fontWeight: 700 }}>Contest information</h2>
                </div>
                <StatusBadge tone={stepDone[0] ? 'success' : 'neutral'}>
                  {stepDone[0] ? 'Ready' : 'Required'}
                </StatusBadge>
              </div>
              <label style={{ fontSize: 13, fontWeight: 600, color: 'var(--text2)' }}>
                Title
                <input
                  className="ac-input"
                  value={title}
                  placeholder="e.g. Astra Arena Weekly Round 14"
                  onChange={(event) => setTitle(event.target.value)}
                  style={{ display: 'block', width: '100%', marginTop: 6 }}
                />
              </label>
              <p style={{ margin: 0, fontSize: 12, color: 'var(--text3)' }}>
                1–200 characters. You can still rename a draft or upcoming round prior to competition start.
              </p>
            </section>

            {/* Step 2: Schedule */}
            <section style={{ ...adminCard, padding: 20, display: 'grid', gap: 12 }}>
              <div style={{ display: 'flex', alignItems: 'center', justifyContent: 'space-between', gap: 8 }}>
                <div>
                  <span style={{ fontSize: 11, fontWeight: 700, textTransform: 'uppercase', letterSpacing: '0.05em', color: 'var(--accent-fg)' }}>
                    Step 2
                  </span>
                  <h2 style={{ margin: '2px 0 0', fontSize: 15.5, fontWeight: 700 }}>Schedule</h2>
                </div>
                <StatusBadge tone={stepDone[1] ? 'success' : 'neutral'}>
                  {stepDone[1] ? 'Valid' : 'Required'}
                </StatusBadge>
              </div>
              <label style={{ fontSize: 13, fontWeight: 600, color: 'var(--text2)' }}>
                Start time (your local timezone)
                <input
                  type="datetime-local"
                  className="ac-input"
                  value={starts}
                  onChange={(event) => setStarts(event.target.value)}
                  style={{ display: 'block', width: '100%', marginTop: 6 }}
                />
              </label>
              <p style={{ margin: 0, fontSize: 12, color: 'var(--text3)' }}>
                {parsedStartPreview
                  ? `Authoritative start: ${parsedStartPreview} (converted to UTC automatically).`
                  : 'Converted to UTC on submission. The round remains private until you explicitly confirm its schedule.'}
              </p>
            </section>
          </div>

          {/* Step 3: Problem selection */}
          <section style={{ ...adminCard, padding: 20, display: 'grid', gap: 16 }}>
            <div style={{ display: 'flex', flexWrap: 'wrap', alignItems: 'center', justifyContent: 'space-between', gap: 10 }}>
              <div>
                <span style={{ fontSize: 11, fontWeight: 700, textTransform: 'uppercase', letterSpacing: '0.05em', color: 'var(--accent-fg)' }}>
                  Step 3
                </span>
                <h2 style={{ margin: '2px 0 0', fontSize: 15.5, fontWeight: 700 }}>Select four DSA problems</h2>
                <p style={{ margin: '3px 0 0', fontSize: 12.5, color: 'var(--text2)' }}>
                  Search the admin DSA catalog to fill slots automatically, or enter exact positive integer IDs.
                </p>
              </div>
              <StatusBadge tone={filledProblemCount === 4 ? 'success' : 'info'}>
                {filledProblemCount} / 4 distinct problems
              </StatusBadge>
            </div>

            <div style={{ display: 'flex', flexWrap: 'wrap', gap: 10, alignItems: 'flex-end', padding: 14, borderRadius: 10, background: 'var(--surface2)', border: '1px solid var(--border)' }}>
              <label style={{ flex: '1 1 260px', fontSize: 12.5, fontWeight: 600, color: 'var(--text2)' }}>
                Search problems
                <input
                  className="ac-input"
                  value={search}
                  placeholder="Search DSA catalog by title or slug…"
                  onChange={(event) => setSearch(event.target.value)}
                  onKeyDown={(event) => {
                    if (event.key === 'Enter') {
                      event.preventDefault();
                      void findProblems();
                    }
                  }}
                  style={{ display: 'block', width: '100%', marginTop: 6 }}
                />
              </label>
              <button
                type="button"
                className="ac-button ac-button-secondary"
                disabled={searching}
                onClick={() => void findProblems()}
                style={{ minHeight: 38 }}
              >
                Search DSA problems
              </button>
            </div>

            {searching && <p role="status" style={{ margin: 0, fontSize: 13, color: 'var(--text2)' }}>Searching problems…</p>}
            {searchError && <p role="alert" style={{ margin: 0, fontSize: 13, color: 'var(--error)', fontWeight: 600 }}>{searchError}</p>}
            {problems?.length === 0 && (
              <p style={{ margin: 0, fontSize: 13, color: 'var(--text2)' }}>
                No selectable DSA problems found. Try another search or enter exact problem IDs below.
              </p>
            )}
            {problems && problems.length > 0 && (
              <ul
                style={{
                  listStyle: 'none',
                  margin: 0,
                  padding: 0,
                  display: 'grid',
                  gap: 6,
                  maxHeight: 260,
                  overflowY: 'auto',
                }}
              >
                {problems.map((problem) => {
                  const alreadySelected = ids.includes(String(problem.id));
                  const slotsFull = ids.every((id) => id.trim());
                  return (
                    <li
                      key={problem.id}
                      style={{
                        display: 'flex',
                        flexWrap: 'wrap',
                        alignItems: 'center',
                        justifyContent: 'space-between',
                        gap: 10,
                        padding: '8px 12px',
                        borderRadius: 8,
                        background: alreadySelected ? 'var(--accent-soft)' : 'var(--surface2)',
                        border: `1px solid ${alreadySelected ? 'var(--accent-soft2)' : 'var(--border)'}`,
                      }}
                    >
                      <div style={{ display: 'flex', alignItems: 'center', gap: 10, minWidth: 0 }}>
                        <span style={{ fontFamily: 'var(--font-mono)', fontSize: 12, color: 'var(--text3)' }}>
                          #{problem.id}
                        </span>
                        <strong style={{ fontSize: 13.5, fontWeight: 640 }}>{problem.title}</strong>
                        <DifficultyPill value={problem.difficulty} />
                        {problem.is_hidden && <StatusBadge tone="neutral">Hidden</StatusBadge>}
                      </div>
                      <button
                        type="button"
                        className="ac-button ac-button-secondary ac-button-sm"
                        disabled={alreadySelected || slotsFull}
                        onClick={() => select(String(problem.id))}
                      >
                        {alreadySelected ? 'Selected' : `Select ${problem.title}`}
                      </button>
                    </li>
                  );
                })}
              </ul>
            )}

            <div
              style={{
                display: 'grid',
                gridTemplateColumns: 'repeat(auto-fit, minmax(min(100%, 170px), 1fr))',
                gap: 12,
              }}
            >
              {ids.map((id, index) => (
                <div
                  key={index}
                  style={{
                    padding: 12,
                    borderRadius: 9,
                    background: 'var(--surface2)',
                    border: '1px solid var(--border)',
                  }}
                >
                  <div style={{ display: 'flex', alignItems: 'center', justifyContent: 'space-between', marginBottom: 6 }}>
                    <span style={{ fontSize: 11, fontWeight: 700, textTransform: 'uppercase', letterSpacing: '0.04em', color: 'var(--text3)' }}>
                      Slot {String.fromCharCode(65 + index)}
                    </span>
                    {id.trim() && (
                      <button
                        type="button"
                        onClick={() =>
                          setIds((current) =>
                            current.map((val, pos) => (pos === index ? '' : val)),
                          )
                        }
                        style={{
                          border: 0,
                          background: 'transparent',
                          color: 'var(--text3)',
                          fontSize: 11.5,
                          cursor: 'pointer',
                          padding: 0,
                        }}
                      >
                        Clear
                      </button>
                    )}
                  </div>
                  <label style={{ fontSize: 12.5, fontWeight: 600, color: 'var(--text2)', display: 'block' }}>
                    Problem {index + 1} ID
                    <input
                      className="ac-input"
                      inputMode="numeric"
                      placeholder="e.g. 101"
                      value={id}
                      onChange={(event) =>
                        setIds((current) =>
                          current.map((value, position) =>
                            position === index ? event.target.value : value,
                          ),
                        )
                      }
                      style={{ display: 'block', width: '100%', marginTop: 6, fontFamily: 'var(--font-mono)' }}
                    />
                  </label>
                </div>
              ))}
            </div>
          </section>
        </fieldset>

        {/* Step 4: Review and confirmation */}
        <section style={{ ...adminCard, padding: 20, display: 'grid', gap: 14 }}>
          <div style={{ display: 'flex', flexWrap: 'wrap', alignItems: 'center', justifyContent: 'space-between', gap: 10 }}>
            <div>
              <span style={{ fontSize: 11, fontWeight: 700, textTransform: 'uppercase', letterSpacing: '0.05em', color: 'var(--accent-fg)' }}>
                Step 4
              </span>
              <h2 style={{ margin: '2px 0 0', fontSize: 15.5, fontWeight: 700 }}>Review & create private draft</h2>
              <p style={{ margin: '3px 0 0', fontSize: 12.5, color: 'var(--text2)' }}>
                Creating a draft reserves the contest identity without publishing it to learners. You will confirm public scheduling on the management screen.
              </p>
            </div>
            <StatusBadge tone="neutral">Stage: Private Draft</StatusBadge>
          </div>

          {error && (
            <div
              role="alert"
              style={{
                padding: '12px 14px',
                borderRadius: 9,
                background: 'var(--error-bg)',
                border: '1px solid rgba(239, 68, 68, 0.32)',
                color: 'var(--error)',
                fontSize: 13,
                fontWeight: 560,
              }}
            >
              <p style={{ margin: 0 }}>{error}</p>
              {attempt && (
                <p style={{ margin: '6px 0 0', fontWeight: 500 }}>
                  Creation is not confirmed. Retry the same draft or check its saved state before
                  starting another.
                </p>
              )}
            </div>
          )}

          {created && (
            <p role="status" style={{ margin: 0, fontSize: 13.5, fontWeight: 600, color: 'var(--success)' }}>
              Draft created. Open it to review and confirm scheduling.
            </p>
          )}

          <div
            style={{
              display: 'flex',
              flexWrap: 'wrap',
              gap: 12,
              alignItems: 'center',
              paddingTop: 6,
              borderTop: '1px solid var(--border)',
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
              <Link className="ac-button ac-button-secondary" href={`/admin/contests/${attempt.contest_id}`}>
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
        </section>
      </form>
    </>
  );
}
