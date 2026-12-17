'use client';

import Link from 'next/link';
import { useRouter } from 'next/navigation';
import { useEffect, useMemo, useRef, useState, type FormEvent } from 'react';
import { useAuth } from '@/components/AuthProvider';
import { AdminIcon } from '@/components/admin/AdminIcons';
import {
  AdminPagination,
  AdminTableShell,
  adminTd,
  adminTh,
} from '@/components/admin/AdminData';
import {
  AdminForbiddenState,
  AdminLoadingState,
  AdminPageHeader,
  adminCard,
} from '@/components/admin/AdminStates';
import {
  CopyableId,
  FilterToolbar,
  MetricCard,
  SearchInput,
  SegmentedControl,
  StatusBadge,
  type StatusTone,
} from '@/components/primitives';
import { ErrorState, buttonStyles } from '@/components/ui';
import type { Me } from '@/lib/types';
import { isContestId } from '../api';
import { contestDate, contestError, contestStateLabel } from '../presentation';
import type { Contest, ContestPage } from '../types';
import { adminContestApi } from './api';

type ContestStatusFilter = 'all' | 'drafts' | 'upcoming' | 'running' | 'completed';

const STATUS_TABS: readonly { value: ContestStatusFilter; label: string }[] = [
  { value: 'all', label: 'All' },
  { value: 'drafts', label: 'Drafts' },
  { value: 'upcoming', label: 'Upcoming' },
  { value: 'running', label: 'Running' },
  { value: 'completed', label: 'Completed' },
];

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

function matchesStatusFilter(contest: Contest, filter: ContestStatusFilter): boolean {
  if (filter === 'all') return true;
  if (filter === 'drafts') return contest.state === 'draft' || contest.state === 'scheduling';
  if (filter === 'upcoming') return contest.state === 'upcoming';
  if (filter === 'running') return contest.state === 'running' || contest.state === 'reconciling';
  return contest.state === 'finished';
}

function durationLabel(startsAt: string, endsAt: string): string {
  const mins = Math.round((Date.parse(endsAt) - Date.parse(startsAt)) / 60000);
  if (!Number.isFinite(mins) || mins <= 0) return '—';
  if (mins % 60 === 0) return `${mins / 60}h`;
  const h = Math.floor(mins / 60);
  const m = mins % 60;
  return h > 0 ? `${h}h ${m}m` : `${m}m`;
}

export function ContestAdminHome() {
  const { user, loading } = useAuth();
  if (loading) return <AdminLoadingState />;
  if (user?.role !== 'admin') return <AdminForbiddenState />;
  return <ContestWorkspace key={user.id} user={user} />;
}

function ContestWorkspace({ user }: { user: Me }) {
  const router = useRouter();
  const owner = useRef(user);
  owner.current = user;

  const [page, setPage] = useState(1);
  const [refreshKey, setRefreshKey] = useState(0);
  const [catalog, setCatalog] = useState<ContestPage | null>(null);
  const [listLoading, setListLoading] = useState(true);
  const [listError, setListError] = useState<string | null>(null);

  const [statusFilter, setStatusFilter] = useState<ContestStatusFilter>('all');
  const [searchQuery, setSearchQuery] = useState('');

  const [id, setId] = useState('');
  const [error, setError] = useState(false);

  useEffect(() => {
    const controller = new AbortController();
    const canRetry = () => !controller.signal.aborted && owner.current === user;
    setListLoading(true);
    setListError(null);
    void adminContestApi
      .list(page, { signal: controller.signal, canRetry })
      .then((res) => {
        if (canRetry()) {
          setCatalog(res);
        }
      })
      .catch((cause) => {
        if (canRetry()) {
          setListError(contestError(cause));
        }
      })
      .finally(() => {
        if (canRetry()) {
          setListLoading(false);
        }
      });
    return () => controller.abort();
  }, [page, refreshKey, user]);

  const items = useMemo(() => catalog?.items ?? [], [catalog?.items]);
  const total = catalog?.total ?? 0;
  const totalPages = total > 0 ? Math.ceil(total / 20) : 0;

  const counts = useMemo(() => {
    let drafts = 0;
    let upcoming = 0;
    let running = 0;
    let completed = 0;
    for (const c of items) {
      if (c.state === 'draft' || c.state === 'scheduling') drafts += 1;
      else if (c.state === 'upcoming') upcoming += 1;
      else if (c.state === 'running' || c.state === 'reconciling') running += 1;
      else if (c.state === 'finished') completed += 1;
    }
    return { drafts, upcoming, running, completed };
  }, [items]);

  const filteredItems = useMemo(() => {
    const q = searchQuery.trim().toLowerCase();
    return items.filter((item) => {
      if (!matchesStatusFilter(item, statusFilter)) return false;
      if (!q) return true;
      return item.title.toLowerCase().includes(q) || item.contest_id.toLowerCase().includes(q);
    });
  }, [items, searchQuery, statusFilter]);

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
        eyebrow="Competition Operations"
        title="Manage contests"
        description="Inspect private drafts, confirm upcoming Astra Arena schedules, and manage 4-problem DSA competition lineups."
        icon={<AdminIcon.Contests size={19} />}
        actions={
          <>
            <Link className="ac-hover-surface2" style={buttonStyles.secondary(36)} href="/contests">
              View public contests
            </Link>
            <button
              type="button"
              onClick={() => setRefreshKey((n) => n + 1)}
              className="ac-hover-surface2"
              style={buttonStyles.secondary(36)}
            >
              <AdminIcon.Refresh size={15} /> Refresh
            </button>
            <Link className="ac-button ac-button-primary" href="/admin/contests/new" style={{ minHeight: 36, gap: 7 }}>
              <AdminIcon.Plus size={15} /> Create contest
            </Link>
          </>
        }
      />

      <div
        style={{
          display: 'grid',
          gridTemplateColumns: 'repeat(auto-fit, minmax(min(100%, 176px), 1fr))',
          gap: 12,
          marginBottom: 16,
        }}
      >
        <MetricCard
          label="Total contests"
          value={listLoading && !catalog ? '—' : total.toLocaleString()}
          sub="Private drafts & public rounds"
          accent="neutral"
          icon={<AdminIcon.Contests size={16} />}
        />
        <MetricCard
          label="Private drafts"
          value={listLoading && !catalog ? '—' : counts.drafts.toLocaleString()}
          sub="Awaiting schedule lock"
          accent="warning"
        />
        <MetricCard
          label="Upcoming"
          value={listLoading && !catalog ? '—' : counts.upcoming.toLocaleString()}
          sub="Confirmed on current page"
          accent="info"
        />
        <MetricCard
          label="Running / Reconciling"
          value={listLoading && !catalog ? '—' : counts.running.toLocaleString()}
          sub="Active competition window"
          accent="brand"
        />
        <MetricCard
          label="Completed"
          value={listLoading && !catalog ? '—' : counts.completed.toLocaleString()}
          sub="Eligible for practice release"
          accent="success"
        />
      </div>

      <div style={{ marginBottom: 14 }}>
        <FilterToolbar
          trailing={
            (statusFilter !== 'all' || searchQuery) && (
              <button
                type="button"
                onClick={() => {
                  setStatusFilter('all');
                  setSearchQuery('');
                }}
                className="ac-hover-surface2"
                style={buttonStyles.secondary(34)}
              >
                Reset view
              </button>
            )
          }
        >
          <SegmentedControl
            ariaLabel="Filter contests by lifecycle state"
            value={statusFilter}
            options={STATUS_TABS}
            onChange={setStatusFilter}
            size="sm"
          />
          <SearchInput
            ariaLabel="Filter contests by title"
            value={searchQuery}
            onChange={setSearchQuery}
            onClear={() => setSearchQuery('')}
            placeholder="Filter loaded contests by title or UUID…"
            style={{ minWidth: 230, flex: '1 1 250px' }}
          />
        </FilterToolbar>
      </div>

      {listLoading && !catalog ? (
        <AdminLoadingState title="Loading contest catalog" />
      ) : listError ? (
        <div style={{ marginBottom: 18 }}>
          <ErrorState
            title="Contest list unavailable"
            detail={listError}
            onRetry={() => setRefreshKey((n) => n + 1)}
          />
        </div>
      ) : filteredItems.length === 0 ? (
        <section style={{ ...adminCard, padding: '36px 24px', textAlign: 'center', marginBottom: 18 }}>
          <h2 style={{ margin: '0 0 6px', fontSize: 16, fontWeight: 680 }}>
            {items.length === 0 ? 'No contests created yet' : 'No contests match this filter'}
          </h2>
          <p style={{ margin: '0 auto 18px', maxWidth: 460, color: 'var(--text2)', fontSize: 13.5 }}>
            {items.length === 0
              ? 'Draft a private 4-problem DSA round first. Drafts stay hidden from learners until you confirm their schedule.'
              : 'Switch lifecycle tabs or clear the search input to view all loaded rounds.'}
          </p>
          {items.length === 0 ? (
            <Link className="ac-button ac-button-primary" href="/admin/contests/new">
              Create first contest draft
            </Link>
          ) : (
            <button
              type="button"
              onClick={() => {
                setStatusFilter('all');
                setSearchQuery('');
              }}
              className="ac-hover-surface2"
              style={buttonStyles.secondary(36)}
            >
              Show all contests
            </button>
          )}
        </section>
      ) : (
        <div style={{ marginBottom: 18 }}>
          <AdminTableShell>
            <table style={{ width: '100%', minWidth: 880, borderCollapse: 'collapse' }}>
              <thead>
                <tr>
                  <th style={adminTh}>Contest</th>
                  <th style={{ ...adminTh, width: 132 }}>State</th>
                  <th style={{ ...adminTh, width: 220 }}>Schedule</th>
                  <th style={{ ...adminTh, width: 196 }}>DSA Lineup</th>
                  <th style={{ ...adminTh, width: 96 }}>Access</th>
                  <th style={{ ...adminTh, width: 164, textAlign: 'right' }}>Actions</th>
                </tr>
              </thead>
              <tbody>
                {filteredItems.map((contest) => {
                  const isPublic = !['draft', 'scheduling'].includes(contest.state);
                  return (
                    <tr key={contest.contest_id}>
                      <td style={adminTd}>
                        <Link
                          href={`/admin/contests/${contest.contest_id}`}
                          style={{ fontWeight: 660, color: 'var(--text)', textDecoration: 'none', display: 'inline-block' }}
                        >
                          {contest.title}
                        </Link>
                        <div style={{ display: 'flex', alignItems: 'center', gap: 8, marginTop: 4 }}>
                          <CopyableId value={contest.contest_id} chars={8} />
                          <span style={{ fontSize: 11.5, color: 'var(--text3)' }}>
                            Rev {contest.schedule_revision}
                          </span>
                        </div>
                      </td>
                      <td style={adminTd}>
                        <StatusBadge
                          tone={stateTone(contest.state)}
                          dot={contest.state === 'running' || contest.state === 'scheduling'}
                        >
                          {contestStateLabel(contest.state)}
                        </StatusBadge>
                      </td>
                      <td style={adminTd}>
                        <div style={{ fontSize: 12.5, fontWeight: 560, color: 'var(--text)' }}>
                          <time dateTime={contest.starts_at}>{contestDate(contest.starts_at)}</time>
                        </div>
                        <div style={{ fontSize: 11.5, color: 'var(--text3)', marginTop: 2 }}>
                          Duration: {durationLabel(contest.starts_at, contest.ends_at)}
                        </div>
                      </td>
                      <td style={adminTd}>
                        <div style={{ display: 'flex', flexWrap: 'wrap', gap: 4 }}>
                          {contest.problem_ids.map((pid) => (
                            <span
                              key={pid}
                              style={{
                                padding: '2px 6px',
                                borderRadius: 5,
                                background: 'var(--surface2)',
                                border: '1px solid var(--border)',
                                fontFamily: 'var(--font-mono)',
                                fontSize: 11.5,
                                color: 'var(--text2)',
                              }}
                            >
                              #{pid}
                            </span>
                          ))}
                        </div>
                      </td>
                      <td style={adminTd}>
                        <span style={{ fontSize: 12, color: isPublic ? 'var(--text2)' : 'var(--text3)', fontWeight: 550 }}>
                          {contest.capabilities.registration
                            ? 'Reg open'
                            : isPublic
                              ? 'Public'
                              : 'Private'}
                        </span>
                      </td>
                      <td style={{ ...adminTd, textAlign: 'right' }}>
                        <span style={{ display: 'inline-flex', alignItems: 'center', justifyContent: 'flex-end', gap: 6 }}>
                          <Link
                            href={`/admin/contests/${contest.contest_id}`}
                            className="ac-hover-surface2"
                            style={buttonStyles.secondary(32)}
                          >
                            {contest.state === 'draft' ? 'Schedule' : 'Manage'}
                          </Link>
                          {isPublic && (
                            <Link
                              href={`/contests/${contest.contest_id}`}
                              className="ac-hover-surface2"
                              style={buttonStyles.secondary(32)}
                              title="Open learner contest page"
                            >
                              <AdminIcon.External size={14} />
                            </Link>
                          )}
                        </span>
                      </td>
                    </tr>
                  );
                })}
              </tbody>
            </table>
          </AdminTableShell>
          {totalPages > 1 && (
            <AdminPagination page={page} totalPages={totalPages} total={total} onPage={setPage} />
          )}
        </div>
      )}

      <section
        style={{
          ...adminCard,
          padding: '14px 18px',
          background: 'var(--surface2)',
          display: 'grid',
          gap: 10,
        }}
      >
        <div style={{ display: 'flex', flexWrap: 'wrap', alignItems: 'center', justifyContent: 'space-between', gap: 8 }}>
          <div>
            <h2 style={{ margin: 0, fontSize: 13.5, fontWeight: 680 }}>Direct UUID lookup</h2>
            <p style={{ margin: '2px 0 0', fontSize: 12, color: 'var(--text2)' }}>
              Secondary technical utility: jump straight to an existing draft or round by exact Contest UUID.
            </p>
          </div>
        </div>
        <form
          onSubmit={open}
          style={{ display: 'flex', flexWrap: 'wrap', gap: 10, alignItems: 'flex-end' }}
        >
          <label style={{ flex: '1 1 280px', fontSize: 12.5, fontWeight: 600, color: 'var(--text2)' }}>
            Contest ID
            <input
              className="ac-input"
              value={id}
              onChange={(event) => {
                setId(event.target.value);
                setError(false);
              }}
              placeholder="e.g. 11111111-1111-4111-8111-111111111111"
              style={{ display: 'block', width: '100%', marginTop: 6, fontFamily: 'var(--font-mono)', fontSize: 12.5 }}
            />
          </label>
          <button type="submit" className="ac-button ac-button-secondary" style={{ minHeight: 38 }}>
            Open contest
          </button>
        </form>
        {error && (
          <p role="alert" style={{ margin: 0, fontSize: 12.5, fontWeight: 600, color: 'var(--error)' }}>
            Enter a valid contest ID.
          </p>
        )}
      </section>
    </>
  );
}
