'use client';

import Link from 'next/link';
import { useRouter, useSearchParams } from 'next/navigation';
import { Suspense, useCallback, useEffect, useMemo, useState } from 'react';
import { AppShell, PageHeading } from '@/components/AppShell';
import { useAuth } from '@/components/AuthProvider';
import { TrackFilter } from '@/components/TrackFilter';
import {
  DifficultyBadge,
  EmptyState,
  ErrorState,
  FilterToolbar,
  Icon,
  Pagination,
  SearchInput,
  Select,
  StatusBadge,
  type SelectOption,
} from '@/components/ui';
import { membershipApi } from '@/features/membership/api';
import { computeCatalogSolvedSummary } from '@/features/problems/solvedSummary';
import { ApiError, NetworkError, problemApi } from '@/lib/api';
import {
  DIFFICULTIES,
  difficultyMeta,
  formatMemoryLimit,
  formatTimeLimit,
} from '@/lib/format';
import { useDebounced, useViewportWidth } from '@/lib/hooks';
import { tagLabel } from '@/lib/interview-tags';
import { useProgress } from '@/lib/progress';
import type { ContentTrack, Difficulty, Problem, Tag } from '@/lib/types';

type StatusFilter = 'all' | 'solved' | 'attempted' | 'unsolved';
type SortOption = 'default' | 'title-asc' | 'difficulty-asc' | 'difficulty-desc' | 'newest';

const PAGE_SIZE = 20;
const DIFFICULTY_RANK: Record<string, number> = { easy: 0, medium: 1, hard: 2 };

const CATALOG_GRID = '38px 62px minmax(210px, 1.15fr) minmax(220px, 1fr) 98px 78px 86px';
const DESKTOP_TAG_LIMIT = 2;
const COMPACT_TAG_LIMIT = 1;

const DIFFICULTY_OPTIONS: readonly SelectOption<Difficulty | ''>[] = [
  { value: '', label: 'All' },
  ...DIFFICULTIES.map((d) => ({ value: d, label: difficultyMeta(d).label })),
];

const STATUS_OPTIONS: readonly SelectOption<StatusFilter>[] = [
  { value: 'all', label: 'All' },
  { value: 'solved', label: 'Solved' },
  { value: 'attempted', label: 'Attempted' },
  { value: 'unsolved', label: 'Unsolved' },
];

const SORT_OPTIONS: readonly SelectOption<SortOption>[] = [
  { value: 'default', label: 'Default' },
  { value: 'title-asc', label: 'Title A–Z' },
  { value: 'difficulty-asc', label: 'Difficulty ↑' },
  { value: 'difficulty-desc', label: 'Difficulty ↓' },
  { value: 'newest', label: 'Newest' },
];

function StatusChip({ status }: { status: StatusFilter }) {
  if (status === 'solved') {
    return (
      <span
        role="img"
        aria-label="Solved"
        title="Solved"
        style={{
          width: 22,
          height: 22,
          borderRadius: '50%',
          background: 'var(--success-bg)',
          color: 'var(--success)',
          display: 'inline-flex',
          alignItems: 'center',
          justifyContent: 'center',
          flexShrink: 0,
        }}
      >
        <Icon.Check size={13} />
      </span>
    );
  }
  if (status === 'attempted') {
    return (
      <span
        role="img"
        aria-label="Attempted"
        title="Attempted"
        style={{
          width: 22,
          height: 22,
          borderRadius: '50%',
          border: '1.5px solid var(--warn)',
          background: 'var(--warn-bg)',
          color: 'var(--warn)',
          display: 'inline-flex',
          alignItems: 'center',
          justifyContent: 'center',
          fontSize: 13,
          fontWeight: 700,
          flexShrink: 0,
        }}
      >
        •
      </span>
    );
  }
  return (
    <span
      role="img"
      aria-label="Not attempted"
      title="Not attempted"
      style={{
        width: 20,
        height: 20,
        borderRadius: '50%',
        border: '1.5px solid var(--border2)',
        display: 'inline-block',
        flexShrink: 0,
      }}
    />
  );
}

function ProblemTags({ tags = [], limit }: { tags?: Tag[]; limit: number }) {
  const [expanded, setExpanded] = useState(false);
  if (tags.length === 0) return <span className="ac-problem-tags-empty">—</span>;

  const shownTags = expanded ? tags : tags.slice(0, limit);
  const hiddenCount = tags.length - shownTags.length;

  return (
    <span
      className="ac-problem-tags"
      style={expanded ? { flexWrap: 'wrap', whiteSpace: 'normal' } : undefined}
      aria-label={`Tags: ${tags.map(tagLabel).join(', ')}`}
    >
      {shownTags.map((tag) => (
        <span key={tag.id} className="ac-problem-tag" title={tag.description || tagLabel(tag)}>
          {tagLabel(tag)}
        </span>
      ))}
      {hiddenCount > 0 && (
        <button
          type="button"
          className="ac-problem-tag-more"
          aria-expanded={expanded}
          aria-label={`Show ${hiddenCount} more tag${hiddenCount === 1 ? '' : 's'}: ${tags
            .slice(limit)
            .map(tagLabel)
            .join(', ')}`}
          title={tags.slice(limit).map(tagLabel).join(', ')}
          onClick={(event) => {
            event.preventDefault();
            event.stopPropagation();
            setExpanded(true);
          }}
          style={{ cursor: 'pointer' }}
        >
          +{hiddenCount}
        </button>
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
  const [track, setTrack] = useState<ContentTrack | ''>(
    (searchParams.get('track') as ContentTrack) || '',
  );
  const [tagSlug, setTagSlug] = useState(searchParams.get('tag_slug') ?? '');
  const [statusFilter, setStatusFilter] = useState<StatusFilter>('all');
  const [sort, setSort] = useState<SortOption>('default');
  const [page, setPage] = useState(Number(searchParams.get('page')) || 1);

  const viewer = track === 'beyond-leetcode' ? user?.id : undefined;
  const [catalog, setCatalog] = useState<{ viewer?: string; items: Problem[]; total: number }>();
  const problems = useMemo(
    () => (catalog && viewer === catalog.viewer ? catalog.items : []),
    [catalog, viewer],
  );
  const total = catalog && viewer === catalog.viewer ? catalog.total : 0;
  const [tags, setTags] = useState<Tag[]>([]);
  const [loading, setLoading] = useState(true);
  const [error, setError] = useState<string | null>(null);
  const [nonce, setNonce] = useState(0);

  const debouncedSearch = useDebounced(search, 320);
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

  const fullAccess =
    user?.role === 'moderator' ||
    user?.role === 'admin' ||
    (user?.role === 'user' && paidActor === user.id);
  const destination = (problem: Problem) =>
    problem.track === 'beyond-leetcode' && !fullAccess
      ? '/membership'
      : `/problems/${problem.slug}`;

  const { progress } = useProgress(user?.id ?? null);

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
    const controller = new AbortController();
    setLoading(true);
    setError(null);

    problemApi
      .list(
        {
          page,
          limit: PAGE_SIZE,
          difficulty,
          track: track || undefined,
          search: debouncedSearch,
          tag_slug: tagSlug,
        },
        controller.signal,
        Boolean(viewer),
      )
      .then((res) => {
        if (!controller.signal.aborted) {
          setCatalog({ viewer, items: res.items ?? [], total: res.total ?? 0 });
        }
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

  const tagOptions = useMemo<SelectOption<string>[]>(
    () => [
      { value: '', label: 'All topics' },
      ...tags.map((t) => ({ value: t.slug, label: tagLabel(t) })),
    ],
    [tags],
  );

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

  const filtersActive = Boolean(
    search || difficulty || track || tagSlug || statusFilter !== 'all' || sort !== 'default',
  );
  const totalPages = Math.max(1, Math.ceil(total / PAGE_SIZE));

  const resetFilters = () => {
    setSearch('');
    setDifficulty('');
    setTrack('');
    setTagSlug('');
    setStatusFilter('all');
    setSort('default');
    setPage(1);
  };

  const hasServerScopeFilters = Boolean(debouncedSearch || difficulty || track || tagSlug);
  const solvedSummary = useMemo(
    () =>
      computeCatalogSolvedSummary({
        problems,
        total,
        page,
        hasServerScopeFilters,
        solvedIds: progress.solvedIds,
        truncated: progress.truncated,
      }),
    [hasServerScopeFilters, page, problems, progress.solvedIds, progress.truncated, total],
  );

  return (
    <AppShell>
      <PageHeading
        title="Practice Problems"
        subtitle={`Solve ${total} curated engineering problem${total === 1 ? '' : 's'}${
          tags.length ? ` across ${tags.length} algorithmic and systems topics` : ''
        }.`}
        actions={
          user ? (
            <div
              style={{
                display: 'flex',
                alignItems: 'center',
                gap: 12,
                background: 'var(--surface)',
                border: '1px solid var(--border)',
                borderRadius: 10,
                padding: '8px 14px 8px 10px',
              }}
            >
              <svg width="32" height="32" viewBox="0 0 26 26" role="img" aria-label="Solved progress">
                <circle cx="13" cy="13" r="10.5" fill="none" stroke="var(--surface3)" strokeWidth="2.8" />
                <circle
                  cx="13"
                  cy="13"
                  r="10.5"
                  fill="none"
                  stroke="var(--accent)"
                  strokeWidth="2.8"
                  strokeLinecap="round"
                  strokeDasharray={66}
                  strokeDashoffset={66 - 66 * solvedSummary.ringRatio}
                  transform="rotate(-90 13 13)"
                />
              </svg>
              <span style={{ display: 'grid', gap: 1 }}>
                <span className="ac-tabular" style={{ fontSize: 13.5, fontWeight: 600, whiteSpace: 'nowrap' }}>
                  {solvedSummary.primaryLabel}
                </span>
                <span className="ac-tabular" style={{ fontSize: 11.5, color: 'var(--text3)', whiteSpace: 'nowrap' }}>
                  {solvedSummary.secondaryLabel}
                </span>
              </span>
            </div>
          ) : null
        }
      />

      <section aria-label="Problem catalog" className="ac-data-frame">
        <FilterToolbar
          flush
          ariaLabel="Problem catalog filters"
          trailing={
            <>
              {filtersActive && (
                <button
                  type="button"
                  onClick={resetFilters}
                  className="ac-button ac-button-ghost ac-button-sm"
                >
                  <Icon.Reset size={13} />
                  Reset
                </button>
              )}
              <span
                aria-live="polite"
                className="ac-tabular"
                style={{ fontSize: 12, color: 'var(--text3)', whiteSpace: 'nowrap' }}
              >
                {loading ? 'Loading…' : `${rows.length} shown · ${total} total`}
              </span>
            </>
          }
        >
          <SearchInput
            value={search}
            onChange={(val) => {
              setSearch(val);
              setPage(1);
            }}
            placeholder="Search title or slug…"
            ariaLabel="Search problems by title or slug"
            style={{ maxWidth: 260 }}
          />
          <TrackFilter
            value={track}
            onChange={(value) => {
              setTrack(value);
              setPage(1);
            }}
          />
          <Select<Difficulty | ''>
            value={difficulty}
            options={DIFFICULTY_OPTIONS}
            prefix="Difficulty"
            ariaLabel="Filter by difficulty"
            onChange={(val) => {
              setDifficulty(val);
              setPage(1);
            }}
            style={{ minWidth: 142 }}
          />
          <Select<StatusFilter>
            value={statusFilter}
            options={STATUS_OPTIONS}
            prefix="Status"
            ariaLabel="Filter by status"
            disabled={!user}
            onChange={setStatusFilter}
            style={{ minWidth: 136 }}
          />
          <Select<string>
            value={tagSlug}
            options={tagOptions}
            prefix="Topic"
            ariaLabel="Search and filter by tag"
            minMenuWidth={220}
            onChange={(val) => {
              setTagSlug(val);
              setPage(1);
            }}
            style={{ minWidth: 164 }}
          />
          <Select<SortOption>
            value={sort}
            options={SORT_OPTIONS}
            prefix="Sort"
            ariaLabel="Sort problems"
            onChange={setSort}
            style={{ minWidth: 142 }}
          />
        </FilterToolbar>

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
                  borderTop: i > 0 ? '1px solid var(--border)' : undefined,
                }}
              >
                <span className="ac-skeleton" style={{ width: 20, height: 20, borderRadius: '50%' }} />
                <span className="ac-skeleton" style={{ height: 13, borderRadius: 6, width: `${32 + ((i * 9) % 28)}%` }} />
                <span className="ac-skeleton" style={{ height: 13, borderRadius: 6, width: 76, marginLeft: 'auto' }} />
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
            description="Broaden your search query or reset the active filters."
            action={
              <button
                type="button"
                onClick={resetFilters}
                className="ac-button ac-button-primary"
              >
                Reset filters
              </button>
            }
          />
        )}

        {!loading && !error && rows.length > 0 && !isCompact && (
          <div style={{ overflowX: 'auto' }}>
            <div aria-label="Problems" style={{ minWidth: 880 }}>
              <div
                aria-hidden="true"
                className="ac-table-head"
                style={{
                  display: 'grid',
                  gridTemplateColumns: CATALOG_GRID,
                  gap: 10,
                  alignItems: 'center',
                  padding: '9px 18px',
                  background: 'var(--surface-soft)',
                }}
              >
                <span>Status</span>
                <span>ID</span>
                <span>Title</span>
                <span>Topics</span>
                <span>Difficulty</span>
                <span style={{ textAlign: 'center' }}>Time</span>
                <span style={{ textAlign: 'center' }}>Memory</span>
              </div>

              {rows.map((problem) => {
                const status = statusOf(problem);
                const diff = difficultyMeta(problem.difficulty);
                const isBeyondLocked = problem.track === 'beyond-leetcode' && !fullAccess;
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
                      padding: '10px 18px',
                      color: 'var(--text)',
                      textDecoration: 'none',
                    }}
                  >
                    <StatusChip status={status} />
                    <span
                      style={{
                        fontFamily: 'var(--font-mono)',
                        fontSize: 12,
                        color: 'var(--text3)',
                        fontVariantNumeric: 'tabular-nums',
                      }}
                    >
                      #{problem.id}
                    </span>
                    <span
                      style={{
                        display: 'inline-flex',
                        alignItems: 'center',
                        gap: 8,
                        minWidth: 0,
                      }}
                    >
                      <span
                        data-ptitle="1"
                        title={problem.title}
                        style={{
                          fontSize: 13.5,
                          fontWeight: 600,
                          whiteSpace: 'nowrap',
                          overflow: 'hidden',
                          textOverflow: 'ellipsis',
                          transition: 'color .12s',
                        }}
                      >
                        {problem.title}
                      </span>
                      {problem.track === 'beyond-leetcode' && (
                        <StatusBadge
                          label={isBeyondLocked ? 'Premium' : 'Beyond'}
                          tone={isBeyondLocked ? 'premium' : 'info'}
                          icon={isBeyondLocked ? <Icon.Lock size={11} /> : undefined}
                        />
                      )}
                    </span>
                    <ProblemTags tags={problem.tags} limit={DESKTOP_TAG_LIMIT} />
                    <span>
                      <DifficultyBadge label={diff.label} color={diff.color} bg={diff.bg} />
                    </span>
                    <span style={{ color: 'var(--text2)', justifySelf: 'center' }}>
                      <LimitValue
                        value={
                          problem.track === 'beyond-leetcode'
                            ? '—'
                            : formatTimeLimit(problem.time_limit)
                        }
                      />
                    </span>
                    <span style={{ color: 'var(--text3)', justifySelf: 'center' }}>
                      <LimitValue
                        value={
                          problem.track === 'beyond-leetcode'
                            ? '—'
                            : formatMemoryLimit(problem.memory_limit)
                        }
                      />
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
              const isBeyondLocked = problem.track === 'beyond-leetcode' && !fullAccess;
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
                      style={{
                        display: 'flex',
                        alignItems: 'center',
                        gap: 6,
                        minWidth: 0,
                      }}
                    >
                      <span
                        data-ptitle="1"
                        title={problem.title}
                        style={{
                          fontSize: 13.5,
                          fontWeight: 600,
                          overflow: 'hidden',
                          textOverflow: 'ellipsis',
                          whiteSpace: 'nowrap',
                        }}
                      >
                        {problem.title}
                      </span>
                      {problem.track === 'beyond-leetcode' && (
                        <StatusBadge
                          label={isBeyondLocked ? 'Premium' : 'Beyond'}
                          tone={isBeyondLocked ? 'premium' : 'info'}
                        />
                      )}
                    </span>
                    <span
                      style={{
                        display: 'flex',
                        alignItems: 'center',
                        gap: 6,
                        marginTop: 5,
                      }}
                    >
                      <DifficultyBadge label={diff.label} color={diff.color} bg={diff.bg} small />
                      <span
                        style={{
                          fontFamily: 'var(--font-mono)',
                          fontSize: 11,
                          color: 'var(--text3)',
                        }}
                      >
                        #{problem.id} ·{' '}
                        <LimitValue
                          value={
                            problem.track === 'beyond-leetcode'
                              ? '—'
                              : formatTimeLimit(problem.time_limit)
                          }
                        />{' '}
                        ·{' '}
                        <LimitValue
                          value={
                            problem.track === 'beyond-leetcode'
                              ? '—'
                              : formatMemoryLimit(problem.memory_limit)
                          }
                        />
                      </span>
                    </span>
                    <span style={{ display: 'block', marginTop: 6 }}>
                      <ProblemTags tags={problem.tags} limit={COMPACT_TAG_LIMIT} />
                    </span>
                  </span>
                </Link>
              );
            })}
          </div>
        )}

        {!error && (
          <Pagination
            page={page}
            totalPages={totalPages}
            totalItems={total}
            pageSize={PAGE_SIZE}
            itemLabel="problems"
            onPageChange={setPage}
          />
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
