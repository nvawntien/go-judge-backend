'use client';

import Link from 'next/link';
import { useRouter } from 'next/navigation';
import { useCallback, useEffect, useMemo, useRef, useState, type FormEvent } from 'react';
import { TrackFilter } from '@/components/TrackFilter';
import { AdminIcon } from '@/components/admin/AdminIcons';
import {
  AdminApiError,
  AdminLoadingState,
  AdminPageHeader,
  adminCard,
} from '@/components/admin/AdminStates';
import {
  AdminPagination,
  AdminTableShell,
  DateText,
  DifficultyPill,
  adminTd,
  adminTh,
} from '@/components/admin/AdminData';
import {
  ActionMenu,
  CopyableId,
  FilterToolbar,
  Modal,
  SearchInput,
  Select,
  StatusBadge,
  type SelectOption,
} from '@/components/primitives';
import { useToast } from '@/components/ToastProvider';
import { buttonStyles } from '@/components/ui';
import { ApiError, NetworkError, adminProblemApi } from '@/lib/api';
import type { ContentTrack, Difficulty, Problem } from '@/lib/types';

const PAGE_SIZE = 12;

const DIFFICULTY_OPTIONS: readonly SelectOption<Difficulty | ''>[] = [
  { value: '', label: 'All difficulties' },
  { value: 'easy', label: 'Easy' },
  { value: 'medium', label: 'Medium' },
  { value: 'hard', label: 'Hard' },
];

function errorMessage(err: unknown) {
  if (err instanceof NetworkError) return 'Cannot reach the API gateway.';
  if (err instanceof ApiError) return err.message || `Request failed with ${err.httpStatus}.`;
  return 'Request failed.';
}

function canManage(track: ContentTrack) {
  return track === 'dsa' || track === 'beyond-leetcode';
}

export default function AdminProblemsPage() {
  const router = useRouter();
  const { showToast } = useToast();
  const [items, setItems] = useState<Problem[]>([]);
  const [page, setPage] = useState(1);
  const [total, setTotal] = useState(0);
  const [limit, setLimit] = useState(PAGE_SIZE);
  const [search, setSearch] = useState('');
  const [appliedSearch, setAppliedSearch] = useState('');
  const [track, setTrack] = useState<ContentTrack | ''>('');
  const [difficulty, setDifficulty] = useState<Difficulty | ''>('');
  const [loading, setLoading] = useState(true);
  const [error, setError] = useState('');
  const [refreshKey, setRefreshKey] = useState(0);
  const [busyId, setBusyId] = useState<number | null>(null);
  const busyRef = useRef(false);
  const [deleteTarget, setDeleteTarget] = useState<Problem | null>(null);

  const totalPages = useMemo(() => (total > 0 ? Math.ceil(total / limit) : 0), [limit, total]);
  const hasFilters = Boolean(search || appliedSearch || track || difficulty);

  const load = useCallback(
    (signal?: AbortSignal) => {
      setLoading(true);
      setError('');
      adminProblemApi
        .list({ page, limit: PAGE_SIZE, difficulty, track: track || undefined, search: appliedSearch }, signal)
        .then((res) => {
          setItems(res.items ?? []);
          setTotal(res.total ?? 0);
          setLimit(res.limit || PAGE_SIZE);
        })
        .catch((err) => {
          if (signal?.aborted) return;
          setError(errorMessage(err));
        })
        .finally(() => {
          if (!signal?.aborted) setLoading(false);
        });
    },
    [appliedSearch, difficulty, track, page],
  );

  useEffect(() => {
    const controller = new AbortController();
    load(controller.signal);
    return () => controller.abort();
  }, [load, refreshKey]);

  const refresh = () => setRefreshKey((current) => current + 1);

  const applyFilters = (event: FormEvent) => {
    event.preventDefault();
    setPage(1);
    setAppliedSearch(search.trim());
  };

  const resetFilters = () => {
    setSearch('');
    setAppliedSearch('');
    setTrack('');
    setDifficulty('');
    setPage(1);
  };

  const updateVisibility = async (problem: Problem, next: 'publish' | 'hide') => {
    if (!canManage(problem.track) || busyRef.current) return;
    busyRef.current = true;
    setBusyId(problem.id);
    try {
      if (next === 'publish') await adminProblemApi.publish(problem.id);
      else await adminProblemApi.setHidden(problem.id);
      showToast(next === 'publish' ? 'Problem published' : 'Problem hidden', 'success');
      refresh();
    } catch (err) {
      showToast(errorMessage(err), 'error');
    } finally {
      setBusyId(null);
      busyRef.current = false;
    }
  };

  const deleteProblem = async () => {
    if (!deleteTarget || !canManage(deleteTarget.track)) return;
    if (busyRef.current) return;
    busyRef.current = true;
    setBusyId(deleteTarget.id);
    try {
      await adminProblemApi.delete(deleteTarget.id);
      showToast('Problem deleted', 'success');
      setDeleteTarget(null);
      refresh();
    } catch (err) {
      showToast(errorMessage(err), 'error');
    } finally {
      setBusyId(null);
      busyRef.current = false;
    }
  };

  return (
    <>
      <AdminPageHeader
        eyebrow="Catalog & Authoring"
        title="Problems"
        description="Manage coding and Beyond LeetCode catalog entries, publication visibility, and private testcase archives."
        icon={<AdminIcon.Problems size={19} />}
        actions={
          <>
            <button type="button" onClick={refresh} className="ac-hover-surface2" style={buttonStyles.secondary(36)}>
              <AdminIcon.Refresh size={15} /> Refresh
            </button>
            <Link href="/admin/problems/new" className="ac-hover-accent" style={{ ...buttonStyles.primary(36), gap: 7 }}>
              <AdminIcon.Plus size={15} /> New problem
            </Link>
          </>
        }
      />

      <form onSubmit={applyFilters} style={{ marginBottom: 14 }}>
        <FilterToolbar
          trailing={
            <>
              <button type="submit" className="ac-hover-accent" style={buttonStyles.primary(36)}>
                Search
              </button>
              {hasFilters && (
                <button type="button" onClick={resetFilters} className="ac-hover-surface2" style={buttonStyles.secondary(36)}>
                  Reset
                </button>
              )}
            </>
          }
        >
          <SearchInput
            ariaLabel="Search problems"
            value={search}
            onChange={setSearch}
            onClear={() => {
              setSearch('');
              if (appliedSearch) {
                setPage(1);
                setAppliedSearch('');
              }
            }}
            placeholder="Search title or slug…"
            style={{ minWidth: 230, flex: '1 1 250px' }}
          />
          <TrackFilter
            value={track}
            onChange={(value) => {
              setTrack(value);
              setPage(1);
            }}
          />
          <Select
            ariaLabel="Difficulty filter"
            prefix="Difficulty"
            value={difficulty}
            options={DIFFICULTY_OPTIONS}
            minMenuWidth={180}
            onChange={(next) => {
              setPage(1);
              setDifficulty(next);
            }}
          />
        </FilterToolbar>
      </form>

      {loading ? (
        <AdminLoadingState title="Loading problems" />
      ) : error ? (
        <AdminApiError title="Could not load problems" error={error} onRetry={refresh} />
      ) : items.length === 0 ? (
        <div style={{ ...adminCard, padding: '40px 24px', textAlign: 'center' }}>
          <p style={{ margin: '0 0 6px', fontSize: 15, fontWeight: 680 }}>No problems match your filters</p>
          <p style={{ margin: '0 0 18px', color: 'var(--text2)', fontSize: 13.5 }}>
            Clear active search filters or author a new problem in the catalog.
          </p>
          <div style={{ display: 'inline-flex', gap: 8 }}>
            {hasFilters && (
              <button type="button" onClick={resetFilters} className="ac-hover-surface2" style={buttonStyles.secondary(36)}>
                Reset filters
              </button>
            )}
            <Link href="/admin/problems/new" className="ac-hover-accent" style={buttonStyles.primary(36)}>
              New problem
            </Link>
          </div>
        </div>
      ) : (
        <>
          <AdminTableShell>
            <table style={{ width: '100%', minWidth: 880, borderCollapse: 'collapse' }}>
              <thead>
                <tr>
                  <th style={{ ...adminTh, width: 72 }}>ID</th>
                  <th style={adminTh}>Problem</th>
                  <th style={{ ...adminTh, width: 120 }}>Track</th>
                  <th style={{ ...adminTh, width: 110 }}>Difficulty</th>
                  <th style={{ ...adminTh, width: 118 }}>Visibility</th>
                  <th style={{ ...adminTh, width: 148 }}>Author</th>
                  <th style={{ ...adminTh, width: 156 }}>Created</th>
                  <th style={{ ...adminTh, width: 124, textAlign: 'right' }}>Actions</th>
                </tr>
              </thead>
              <tbody>
                {items.map((problem) => {
                  const manageable = canManage(problem.track);
                  return (
                    <tr key={problem.id}>
                      <td style={{ ...adminTd, fontFamily: 'var(--font-mono)', fontSize: 12.5, color: 'var(--text3)' }}>
                        #{problem.id}
                      </td>
                      <td style={adminTd}>
                        <div style={{ display: 'flex', alignItems: 'center', gap: 8, flexWrap: 'wrap' }}>
                          <Link
                            href={`/admin/problems/${problem.id}`}
                            style={{ fontWeight: 650, color: 'var(--text)', textDecoration: 'none' }}
                          >
                            {problem.title}
                          </Link>
                          {problem.track === 'beyond-leetcode' && <StatusBadge tone="premium">Premium</StatusBadge>}
                        </div>
                        <div style={{ color: 'var(--text3)', fontFamily: 'var(--font-mono)', fontSize: 11.5, marginTop: 2 }}>
                          {problem.slug}
                        </div>
                      </td>
                      <td style={adminTd}>
                        <StatusBadge tone={problem.track === 'beyond-leetcode' ? 'info' : 'neutral'}>
                          {problem.track === 'beyond-leetcode' ? 'Beyond' : 'DSA'}
                        </StatusBadge>
                      </td>
                      <td style={adminTd}>
                        <DifficultyPill value={problem.difficulty} />
                      </td>
                      <td style={adminTd}>
                        <StatusBadge tone={!problem.is_hidden ? 'success' : 'neutral'} dot>
                          {!problem.is_hidden ? 'Published' : 'Hidden'}
                        </StatusBadge>
                      </td>
                      <td style={adminTd}>
                        {problem.author_id ? (
                          <CopyableId value={problem.author_id} chars={8} />
                        ) : (
                          <span style={{ color: 'var(--text3)' }}>—</span>
                        )}
                      </td>
                      <td style={adminTd}>
                        <DateText value={problem.created_at} />
                      </td>
                      <td style={{ ...adminTd, textAlign: 'right' }}>
                        <span style={{ display: 'inline-flex', alignItems: 'center', justifyContent: 'flex-end', gap: 6 }}>
                          <Link
                            href={`/admin/problems/${problem.id}`}
                            className="ac-hover-surface2"
                            style={buttonStyles.secondary(32)}
                          >
                            Open
                          </Link>
                          {manageable && (
                            <ActionMenu
                              ariaLabel={`Actions for ${problem.title}`}
                              items={[
                                {
                                  key: 'edit',
                                  label: 'Edit problem & testcases',
                                  onSelect: () => router.push(`/admin/problems/${problem.id}`),
                                },
                                problem.is_hidden
                                  ? {
                                      key: 'publish',
                                      label: 'Publish problem',
                                      disabled: busyId === problem.id,
                                      onSelect: () => updateVisibility(problem, 'publish'),
                                    }
                                  : {
                                      key: 'hide',
                                      label: 'Hide from catalog',
                                      disabled: busyId === problem.id,
                                      onSelect: () => updateVisibility(problem, 'hide'),
                                    },
                                {
                                  key: 'delete',
                                  label: 'Delete problem',
                                  tone: 'danger',
                                  dividerBefore: true,
                                  disabled: busyId === problem.id,
                                  onSelect: () => setDeleteTarget(problem),
                                },
                              ]}
                            />
                          )}
                        </span>
                      </td>
                    </tr>
                  );
                })}
              </tbody>
            </table>
          </AdminTableShell>
          <AdminPagination page={page} totalPages={totalPages} total={total} onPage={setPage} />
        </>
      )}

      <Modal
        open={deleteTarget !== null}
        title={deleteTarget ? `Delete problem #${deleteTarget.id}?` : 'Delete problem?'}
        description={
          deleteTarget
            ? `Permanently delete "${deleteTarget.title}" (${deleteTarget.slug}) via the problem-service admin API.`
            : undefined
        }
        onClose={() => setDeleteTarget(null)}
        footer={
          <>
            <button
              type="button"
              onClick={() => setDeleteTarget(null)}
              className="ac-hover-surface2"
              style={buttonStyles.secondary(36)}
            >
              Cancel
            </button>
            <button
              type="button"
              onClick={deleteProblem}
              disabled={!deleteTarget || busyId === deleteTarget.id}
              className="ac-hover-accent"
              style={{ ...buttonStyles.primary(36), background: 'var(--error)' }}
            >
              {deleteTarget && busyId === deleteTarget.id ? 'Deleting…' : 'Delete problem'}
            </button>
          </>
        }
      >
        <p style={{ margin: 0, color: 'var(--text2)', fontSize: 13.5, lineHeight: 1.55 }}>
          Deleting a catalog entry cannot be undone. If you only want to remove it from learner discovery while preserving submission history, use <strong>Hide from catalog</strong> instead.
        </p>
      </Modal>
    </>
  );
}
