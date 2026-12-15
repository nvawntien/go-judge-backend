'use client';

import { findTag, tagLabel } from '@/lib/interview-tags';

import Link from 'next/link';
import { TrackFilter } from '@/components/TrackFilter';
import type { ContentTrack } from '@/lib/types';
import { useRouter, useSearchParams } from 'next/navigation';
import { Suspense, useCallback, useEffect, useMemo, useState } from 'react';
import { AppShell, PageHeading } from '@/components/AppShell';
import { membershipApi } from '@/features/membership/api';
import { useAuth } from '@/components/AuthProvider';
import { EmptyState, ErrorState, Icon } from '@/components/ui';
import { ApiError, NetworkError, problemApi } from '@/lib/api';
import {
  DIFFICULTIES,
  difficultyMeta,
  formatMemoryLimit,
  formatTimeLimit,
} from '@/lib/format';
import { useDebounced, useViewportWidth } from '@/lib/hooks';
import { useProgress } from '@/lib/progress';
import type { Difficulty, Problem, Tag } from '@/lib/types';

type StatusFilter = 'all' | 'solved' | 'attempted' | 'unsolved';
type SortOption = 'default' | 'title-asc' | 'difficulty-asc' | 'difficulty-desc' | 'newest';

const PAGE_SIZE = 20;
const DIFFICULTY_RANK: Record<string, number> = { easy: 0, medium: 1, hard: 2 };

const CATALOG_GRID = '40px 54px minmax(190px, .9fr) minmax(240px, 1.1fr) 104px 74px 88px';
const DESKTOP_TAG_LIMIT = 2;
const COMPACT_TAG_LIMIT = 1;

function selectStyle(extra?: React.CSSProperties): React.CSSProperties {
  return {
    height: 34,
    borderRadius: 8,
    border: '1px solid var(--border)',
    background: 'var(--surface2)',
    padding: '0 8px',
    fontSize: 12.5,
    color: 'var(--text)',
    cursor: 'pointer',
    ...extra,
  };
}

/** Round status chip: ✓ solved, • attempted, empty ring otherwise. */
function StatusChip({ status }: { status: StatusFilter }) {
  const meta =
    status === 'solved'
      ? { color: 'var(--success)', icon: '✓', label: 'Solved', size: '11px' }
      : status === 'attempted'
        ? { color: 'var(--warn)', icon: '•', label: 'Attempted', size: '14px' }
        : { color: 'var(--border2)', icon: '', label: 'Not attempted', size: '11px' };

  return (
    <span
      role="img"
      aria-label={meta.label}
      title={meta.label}
      style={{
        width: 22,
        height: 22,
        borderRadius: '50%',
        border: `1.5px solid ${meta.color}`,
        color: meta.color,
        display: 'flex',
        alignItems: 'center',
        justifyContent: 'center',
        fontSize: meta.size,
        fontWeight: 700,
        flexShrink: 0,
      }}
    >
      {meta.icon}
    </span>
  );
}

function ProblemTags({ tags = [], limit }: { tags?: Tag[]; limit: number }) {
  const shownTags = tags.slice(0, limit);
  const hiddenTags = tags.slice(limit);

  if (shownTags.length === 0) return <span className="ac-problem-tags-empty">—</span>;

  return (
    <span className="ac-problem-tags" aria-label={`Tags: ${tags.map(tagLabel).join(', ')}`}>
      {shownTags.map((tag) => (
        <span key={tag.id} className="ac-problem-tag" title={tag.description || tagLabel(tag)}>
          {tagLabel(tag)}
        </span>
      ))}
      {hiddenTags.length > 0 && (
        <span className="ac-problem-tag-more" title={hiddenTags.map(tagLabel).join(', ')}>
          +{hiddenTags.length}
        </span>
      )}
    </span>
  );
}

function LimitValue({ value }: { value: string }) {
  const [amount, unit] = value.split(/\s+/, 2);
  if (!unit) return <span className="ac-problem-limit">{value}</span>;

  return (
    <span className="ac-problem-limit">
      <span>{amount}</span>
      <span>{unit}</span>
    </span>
  );
}

function ProblemsScreen() {
  const router = useRouter();
  const searchParams = useSearchParams();
  const { user } = useAuth();
  const width = useViewportWidth();
  const isCompact = width < 900;

  const [search, setSearch] = useState(searchParams.get('search') ?? '');
  const [difficulty, setDifficulty] = useState<Difficulty | ''>(
    (searchParams.get('difficulty') as Difficulty) || '',
  );
  const [track, setTrack] = useState<ContentTrack | ''>((searchParams.get('track') as ContentTrack) || '');
  const [tagSlug, setTagSlug] = useState(searchParams.get('tag_slug') ?? '');
  const [tagQuery, setTagQuery] = useState(searchParams.get('tag_slug') ?? '');
  const [statusFilter, setStatusFilter] = useState<StatusFilter>('all');
  const [sort, setSort] = useState<SortOption>('default');
  const [page, setPage] = useState(Number(searchParams.get('page')) || 1);

  const viewer = track === 'beyond-leetcode' ? user?.id : undefined;
  const [catalog, setCatalog] = useState<{ viewer?: string; items: Problem[]; total: number }>();
  const problems = useMemo(() => catalog && viewer === catalog.viewer ? catalog.items : [], [catalog, viewer]);
  const total = catalog && viewer === catalog.viewer ? catalog.total : 0;
  const [tags, setTags] = useState<Tag[]>([]);
  const [loading, setLoading] = useState(true);
  const [error, setError] = useState<string | null>(null);
  const [nonce, setNonce] = useState(0);

  const debouncedSearch = useDebounced(search, 350);
  const [paidActor, setPaidActor] = useState<string | null>(null);
  useEffect(() => {
    if (track !== 'beyond-leetcode' || user?.role !== 'user') return;
    const controller = new AbortController();
    void membershipApi.me(controller.signal, user.id).then(
      (term) => {
        if (!controller.signal.aborted) setPaidActor(term.active ? term.user_id : null);
      },
      () => {
        if (!controller.signal.aborted) setPaidActor(null);
      },
    );
    return () => controller.abort();
  }, [track, user?.id, user?.role]);

  const fullAccess = user?.role === 'moderator' || user?.role === 'admin' ||
    (user?.role === 'user' && paidActor === user.id);
  const destination = (problem: Problem) =>
    problem.track === 'beyond-leetcode' && !fullAccess
      ? '/membership'
      : `/problems/${problem.slug}`;

  const { progress } = useProgress(user?.id ?? null);

  // Keep the URL shareable without re-triggering the fetch effect.
  useEffect(() => {
    const params = new URLSearchParams();
    if (debouncedSearch) params.set('search', debouncedSearch);
    if (difficulty) params.set('difficulty', difficulty);
    if (track) params.set('track', track);
    if (tagSlug) params.set('tag_slug', tagSlug);
    if (page > 1) params.set('page', String(page));
    const qs = params.toString();
    router.replace(qs ? `/problems?${qs}` : '/problems', { scroll: false });
  }, [debouncedSearch, difficulty, track, tagSlug, page, router]);

  useEffect(() => {
    const controller = new AbortController();
    problemApi
      .tags(controller.signal)
      .then((res) => setTags(res.items ?? []))
      .catch(() => setTags([]));
    return () => controller.abort();
  }, []);

  useEffect(() => {
    if (!tagSlug || tags.length === 0) return;
    const selected = tags.find((tag) => tag.slug === tagSlug);
    if (selected) setTagQuery(tagLabel(selected));
  }, [tagSlug, tags]);

  useEffect(() => {
    const controller = new AbortController();
    setLoading(true);
    setError(null);

    problemApi
      .list(
        { page, limit: PAGE_SIZE, difficulty, track: track || undefined, search: debouncedSearch, tag_slug: tagSlug },
        controller.signal,
        Boolean(viewer),
      )
      .then((res) => {
        if (!controller.signal.aborted) setCatalog({ viewer, items: res.items ?? [], total: res.total ?? 0 });
      })
      .catch((err) => {
        if (controller.signal.aborted) return;
        if (err instanceof NetworkError) {
          setError('AstraCode is temporarily unreachable. Check your connection and try again.');
        } else if (err instanceof ApiError) {
          setError(err.message || 'Could not load the problem catalog.');
        } else {
          setError('Could not load the problem catalog.');
        }
        setCatalog(undefined);
      })
      .finally(() => {
        if (!controller.signal.aborted) setLoading(false);
      });

    return () => controller.abort();
  }, [page, difficulty, track, debouncedSearch, tagSlug, nonce, viewer]);

  const statusOf = useCallback(
    (problem: Problem): StatusFilter => {
      if (progress.solvedIds.has(problem.id)) return 'solved';
      if (progress.attemptedIds.has(problem.id)) return 'attempted';
      return 'unsolved';
    },
    [progress],
  );

  // Status and sort are client-side: the list endpoint offers neither.
  const rows = useMemo(() => {
    let list = problems;
    if (statusFilter !== 'all') list = list.filter((p) => statusOf(p) === statusFilter);

    const sorted = [...list];
    switch (sort) {
      case 'title-asc':
        sorted.sort((a, b) => a.title.localeCompare(b.title));
        break;
      case 'difficulty-asc':
        sorted.sort((a, b) => DIFFICULTY_RANK[a.difficulty] - DIFFICULTY_RANK[b.difficulty]);
        break;
      case 'difficulty-desc':
        sorted.sort((a, b) => DIFFICULTY_RANK[b.difficulty] - DIFFICULTY_RANK[a.difficulty]);
        break;
      case 'newest':
        sorted.sort((a, b) => +new Date(b.created_at) - +new Date(a.created_at));
        break;
      default:
        break;
    }
    return sorted;
  }, [problems, statusFilter, statusOf, sort]);

  const filtersActive = Boolean(search || difficulty || track || tagSlug || statusFilter !== 'all' || sort !== 'default');
  const totalPages = Math.max(1, Math.ceil(total / PAGE_SIZE));
  const solvedHere = problems.filter((p) => progress.solvedIds.has(p.id)).length;

  const resetFilters = () => {
    setSearch('');
    setDifficulty('');
    setTrack('');
    setTagSlug('');
    setTagQuery('');
    setStatusFilter('all');
    setSort('default');
    setPage(1);
  };

  return (
    <AppShell>
      <PageHeading
        title="Problems"
        subtitle={`Browse ${total} problem${total === 1 ? '' : 's'}${tags.length ? ` across ${tags.length} topics` : ''}`}
        actions={
          user ? (
            <div
              style={{
                display: 'flex',
                alignItems: 'center',
                gap: 11,
                background: 'var(--surface)',
                border: '1px solid var(--border)',
                borderRadius: 12,
                padding: '8px 16px 8px 10px',
              }}
            >
              <svg width="30" height="30" viewBox="0 0 26 26" role="img" aria-label="Solved progress">
                <circle cx="13" cy="13" r="11" fill="none" stroke="var(--surface3)" strokeWidth="3" />
                <circle
                  cx="13"
                  cy="13"
                  r="11"
                  fill="none"
                  stroke="var(--accent)"
                  strokeWidth="3"
                  strokeLinecap="round"
                  strokeDasharray={69}
                  strokeDashoffset={
                    69 - (69 * (total ? progress.solvedIds.size / total : 0))
                  }
                  transform="rotate(-90 13 13)"
                />
              </svg>
              <span style={{ display: 'flex', flexDirection: 'column', flexShrink: 0 }}>
                <span style={{ fontSize: 13, fontWeight: 650, whiteSpace: 'nowrap' }}>
                  <span style={{ fontFamily: 'var(--font-mono)' }}>{progress.solvedIds.size}</span> of{' '}
                  <span style={{ fontFamily: 'var(--font-mono)' }}>{total}</span> solved
                </span>
                <span style={{ fontSize: 11.5, color: 'var(--text3)', whiteSpace: 'nowrap' }}>
                  {total ? Math.round((progress.solvedIds.size / total) * 100) : 0}% complete
                </span>
              </span>
            </div>
          ) : null
        }
      />

      <section
        aria-label="Problem catalog"
        className="ac-data-frame"
      >
        <div
          className="ac-toolbar ac-problem-toolbar"
          style={{
            gap: 10,
          }}
        >
          <div
            style={{
              position: 'relative',
              display: 'flex',
              alignItems: 'center',
              flex: 1,
              minWidth: 180,
              maxWidth: 300,
            }}
          >
            <span style={{ position: 'absolute', left: 10, display: 'flex' }}>
              <Icon.Search size={14} color="var(--text3)" />
            </span>
            <input
              type="search"
              value={search}
              onChange={(event) => {
                setSearch(event.target.value);
                setPage(1);
              }}
              placeholder="Search by title or slug…"
              aria-label="Search problems by title or slug"
              className="ac-input"
              style={{
                height: 34,
                width: '100%',
                boxSizing: 'border-box',
                borderRadius: 8,
                border: '1px solid var(--border)',
                background: 'var(--surface2)',
                padding: '0 10px 0 31px',
                fontSize: 13,
                color: 'var(--text)',
              }}
            />
          </div>

          <div
            role="group"
            aria-label="Filters"
            style={{ display: 'flex', flexWrap: 'wrap', alignItems: 'center', gap: 8 }}
          >
            <TrackFilter value={track} onChange={(value) => { setTrack(value); setPage(1); }} />
            <select
              value={difficulty}
              onChange={(event) => {
                setDifficulty(event.target.value as Difficulty | '');
                setPage(1);
              }}
              aria-label="Filter by difficulty"
              className="ac-select"
              style={selectStyle()}
            >
              <option value="">Difficulty: All</option>
              {DIFFICULTIES.map((d) => (
                <option key={d} value={d}>
                  {difficultyMeta(d).label}
                </option>
              ))}
            </select>

            <select
              value={statusFilter}
              onChange={(event) => setStatusFilter(event.target.value as StatusFilter)}
              aria-label="Filter by status"
              disabled={!user}
              title={user ? undefined : 'Sign in to filter by your progress'}
              className="ac-select"
              style={selectStyle({ opacity: user ? 1 : 0.55 })}
            >
              <option value="all">Status: All</option>
              <option value="solved">Solved</option>
              <option value="attempted">Attempted</option>
              <option value="unsolved">Unsolved</option>
            </select>

            <div className="ac-problem-tag-filter">
              <input
                type="search"
                list="ac-problem-tag-options"
                value={tagQuery}
                onChange={(event) => {
                  const value = event.target.value;
                  const selected = findTag(tags, value);
                  setTagQuery(value);
                  setTagSlug(selected?.slug ?? '');
                  setPage(1);
                }}
                onBlur={() => {
                  const selected = tags.find((tag) => tag.slug === tagSlug);
                  if (selected) setTagQuery(tagLabel(selected));
                  else if (tagQuery.trim()) setTagQuery('');
                }}
                placeholder="Topic or company"
                aria-label="Search and filter by tag"
                className="ac-input"
              />
              <datalist id="ac-problem-tag-options">
                {tags.map((tag) => <option key={tag.id} value={tagLabel(tag)}>{tag.slug}</option>)}
              </datalist>
            </div>

            <select
              value={sort}
              onChange={(event) => setSort(event.target.value as SortOption)}
              aria-label="Sort problems"
              className="ac-select"
              style={selectStyle()}
            >
              <option value="default">Sort: Default</option>
              <option value="title-asc">Title A–Z</option>
              <option value="difficulty-asc">Difficulty ↑</option>
              <option value="difficulty-desc">Difficulty ↓</option>
              <option value="newest">Newest</option>
            </select>

            {filtersActive && (
              <button
                type="button"
                onClick={resetFilters}
                className="ac-hover-accent-soft2"
                style={{
                  height: 34,
                  padding: '0 12px',
                  border: 'none',
                  borderRadius: 8,
                  background: 'var(--accent-soft)',
                  color: 'var(--accent-fg)',
                  fontSize: 12.5,
                  fontWeight: 600,
                  cursor: 'pointer',
                }}
              >
                Clear filters
              </button>
            )}
          </div>

          <span
            aria-live="polite"
            style={{
              marginLeft: 'auto',
              fontSize: 11.5,
              color: 'var(--text3)',
              fontFamily: 'var(--font-mono)',
            }}
          >
            {loading ? 'loading…' : `${rows.length} shown · ${total} total`}
          </span>
        </div>

        {loading && (
          <div role="status" aria-label="Loading problems" style={{ padding: '4px 0' }}>
            {Array.from({ length: 8 }, (_, i) => (
              <div
                key={i}
                style={{
                  display: 'flex',
                  alignItems: 'center',
                  gap: 14,
                  padding: '13px 18px',
                  borderTop: '1px solid var(--border)',
                }}
              >
                <span
                  className="ac-skeleton"
                  style={{ width: 18, height: 18, borderRadius: '50%' }}
                />
                <span
                  className="ac-skeleton"
                  style={{ height: 12, borderRadius: 6, width: `${34 + ((i * 7) % 30)}%` }}
                />
                <span
                  className="ac-skeleton"
                  style={{ height: 12, borderRadius: 6, width: 70, marginLeft: 'auto' }}
                />
              </div>
            ))}
          </div>
        )}

        {!loading && error && (
          <ErrorState
            title="Couldn't load problems"
            detail={error}
            onRetry={() => setNonce((n) => n + 1)}
          />
        )}

        {!loading && !error && rows.length === 0 && (
          <EmptyState
            title="No problems match these filters"
            description="Try a broader search or clear the filters."
            action={
              <button
                type="button"
                onClick={resetFilters}
                className="ac-hover-accent"
                style={{
                  height: 36,
                  padding: '0 16px',
                  border: 'none',
                  borderRadius: 8,
                  background: 'var(--accent)',
                  color: 'var(--accent-ink)',
                  fontSize: 13,
                  fontWeight: 600,
                  cursor: 'pointer',
                }}
              >
                Reset filters
              </button>
            }
          />
        )}

        {!loading && !error && rows.length > 0 && !isCompact && (
          <div style={{ overflowX: 'auto' }}>
            <div aria-label="Problems" style={{ minWidth: 900, animation: 'acFadeUp .25s ease' }}>
              <div
                aria-hidden="true"
                className="ac-table-head"
                style={{
                  display: 'grid',
                  gridTemplateColumns: CATALOG_GRID,
                  gap: 10,
                  alignItems: 'center',
                  padding: '9px 18px',
                }}
              >
                <span />
                <span>ID</span>
                <span>Title</span>
                <span>Tags</span>
                <span>Difficulty</span>
                <span style={{ textAlign: 'center' }}>
                  Time limit
                </span>
                <span style={{ textAlign: 'center' }}>
                  Memory
                </span>
              </div>

              {rows.map((problem) => {
                const status = statusOf(problem);
                const diff = difficultyMeta(problem.difficulty);
                return (
                  <Link
                    key={problem.id}
                    href={destination(problem)}
                    data-prow="1"
                    data-interactive="true"
                    className="ac-table-row"
                    style={{
                      display: 'grid',
                      gridTemplateColumns: CATALOG_GRID,
                      gap: 10,
                      alignItems: 'center',
                      width: '100%',
                      boxSizing: 'border-box',
                      padding: 'var(--rowpad) 18px',
                      background: status === 'solved' ? 'var(--surface2)' : 'transparent',
                      textAlign: 'left',
                      color: 'var(--text)',
                      textDecoration: 'none',
                      transition: 'background .12s',
                    }}
                  >
                    <StatusChip status={status} />
                    <span
                      style={{ fontFamily: 'var(--font-mono)', fontSize: 11.5, color: 'var(--text3)' }}
                    >
                      #{problem.id}
                    </span>
                    <span
                      data-ptitle="1"
                      title={problem.title}
                      style={{
                        minWidth: 0,
                        fontSize: 13.5,
                        fontWeight: 550,
                        whiteSpace: 'nowrap',
                        overflow: 'hidden',
                        textOverflow: 'ellipsis',
                        transition: 'color .12s',
                      }}
                    >
                      {problem.track === 'beyond-leetcode' && !fullAccess ? 'Premium · ' : ''}{problem.title}
                    </span>
                    <ProblemTags tags={problem.tags} limit={DESKTOP_TAG_LIMIT} />
                    <span
                      style={{
                        minWidth: 0,
                        fontSize: 11.5,
                        fontWeight: 600,
                        color: diff.color,
                        background: diff.bg,
                        borderRadius: 6,
                        padding: '2px 8px',
                        justifySelf: 'start',
                        whiteSpace: 'nowrap',
                      }}
                    >
                      {diff.label}
                    </span>
                    <span
                      style={{
                        color: 'var(--text2)',
                        justifySelf: 'center',
                      }}
                    >
                      <LimitValue value={problem.track === 'beyond-leetcode' ? '—' : formatTimeLimit(problem.time_limit)} />
                    </span>
                    <span
                      style={{
                        color: 'var(--text3)',
                        justifySelf: 'center',
                      }}
                    >
                      <LimitValue value={problem.track === 'beyond-leetcode' ? '—' : formatMemoryLimit(problem.memory_limit)} />
                    </span>
                  </Link>
                );
              })}
            </div>
          </div>
        )}

        {!loading && !error && rows.length > 0 && isCompact && (
          <div aria-label="Problems" style={{ display: 'flex', flexDirection: 'column' }}>
            {rows.map((problem) => {
              const diff = difficultyMeta(problem.difficulty);
              return (
                <Link
                  key={problem.id}
                  href={destination(problem)}
                  data-prow="1"
                  data-interactive="true"
                  className="ac-table-row"
                  style={{
                    display: 'flex',
                    gap: 12,
                    alignItems: 'flex-start',
                    minHeight: 44,
                    padding: '12px 16px',
                    color: 'var(--text)',
                    textDecoration: 'none',
                  }}
                >
                  <span style={{ marginTop: 2 }}>
                    <StatusChip status={statusOf(problem)} />
                  </span>
                  <span style={{ flex: 1, minWidth: 0 }}>
                    <span
                      data-ptitle="1"
                      title={problem.title}
                      style={{ display: 'block', fontSize: 13.5, fontWeight: 550, overflow: 'hidden', textOverflow: 'ellipsis', whiteSpace: 'nowrap' }}
                    >
                      {problem.track === 'beyond-leetcode' && !fullAccess ? 'Premium · ' : ''}{problem.title}
                    </span>
                    <span
                      style={{
                        display: 'flex',
                        alignItems: 'center',
                        gap: 6,
                        marginTop: 5,
                      }}
                    >
                      <span
                        style={{
                          fontSize: 11,
                          fontWeight: 600,
                          color: diff.color,
                          background: diff.bg,
                          borderRadius: 5,
                          padding: '1px 7px',
                        }}
                      >
                        {diff.label}
                      </span>
                      <span
                        style={{ fontFamily: 'var(--font-mono)', fontSize: 11, color: 'var(--text3)' }}
                      >
                        #{problem.id} · <LimitValue value={problem.track === 'beyond-leetcode' ? '—' : formatTimeLimit(problem.time_limit)} /> · <LimitValue value={problem.track === 'beyond-leetcode' ? '—' : formatMemoryLimit(problem.memory_limit)} />
                      </span>
                    </span>
                    <span style={{ display: 'block', marginTop: 5 }}>
                      <ProblemTags tags={problem.tags} limit={COMPACT_TAG_LIMIT} />
                    </span>
                  </span>
                </Link>
              );
            })}
          </div>
        )}

        {!error && (
          <div
            className="ac-pagination"
          >
            <span className="ac-pagination-meta">
              Page {page} of {totalPages}
              {user && problems.length > 0 ? ` · ${solvedHere} solved on this page` : ''}
            </span>
            <div className="ac-pagination-actions">
              <button
                type="button"
                onClick={() => setPage((p) => Math.max(1, p - 1))}
                disabled={page <= 1}
                aria-label="Previous page"
                className="ac-hover-surface2"
                style={{
                  height: 32,
                  padding: '0 12px',
                  border: '1px solid var(--border)',
                  borderRadius: 8,
                  background: 'var(--surface)',
                  color: 'var(--text2)',
                  fontSize: 12.5,
                  fontWeight: 600,
                  cursor: page <= 1 ? 'not-allowed' : 'pointer',
                  opacity: page <= 1 ? 0.45 : 1,
                }}
              >
                ← Prev
              </button>
              <button
                type="button"
                onClick={() => setPage((p) => Math.min(totalPages, p + 1))}
                disabled={page >= totalPages}
                aria-label="Next page"
                className="ac-hover-surface2"
                style={{
                  height: 32,
                  padding: '0 12px',
                  border: '1px solid var(--border)',
                  borderRadius: 8,
                  background: 'var(--surface)',
                  color: 'var(--text2)',
                  fontSize: 12.5,
                  fontWeight: 600,
                  cursor: page >= totalPages ? 'not-allowed' : 'pointer',
                  opacity: page >= totalPages ? 0.45 : 1,
                }}
              >
                Next →
              </button>
            </div>
          </div>
        )}
      </section>
    </AppShell>
  );
}

export default function ProblemsPage() {
  return (
    <Suspense fallback={null}>
      <ProblemsScreen />
    </Suspense>
  );
}
