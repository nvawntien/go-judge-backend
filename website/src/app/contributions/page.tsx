'use client';

import Link from 'next/link';
import { useCallback, useEffect, useMemo, useState, type FormEvent } from 'react';
import { PageHeading } from '@/components/AppShell';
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
  SkeletonBar,
  formatTrackLabel,
  type SelectOption,
} from '@/components/ui';
import { ApiError, NetworkError, contributionProblemApi } from '@/lib/api';
import { difficultyMeta } from '@/lib/format';
import type { ContentTrack, Difficulty, Problem } from '@/lib/types';

const PAGE_SIZE = 12;

const DIFFICULTY_FILTER_OPTIONS: readonly SelectOption<Difficulty | ''>[] = [
  { value: '', label: 'All difficulties' },
  { value: 'easy', label: 'Easy' },
  { value: 'medium', label: 'Medium' },
  { value: 'hard', label: 'Hard' },
];

function errorMessage(error: unknown) {
  if (error instanceof NetworkError) return 'The Problem Service could not be reached.';
  if (error instanceof ApiError) return error.message || `Request failed with ${error.httpStatus}.`;
  return 'Your contributions could not be loaded.';
}

export default function ContributionsPage() {
  const [items, setItems] = useState<Problem[]>([]);
  const [page, setPage] = useState(1);
  const [limit, setLimit] = useState(PAGE_SIZE);
  const [total, setTotal] = useState(0);
  const [search, setSearch] = useState('');
  const [appliedSearch, setAppliedSearch] = useState('');
  const [track, setTrack] = useState<ContentTrack | ''>('');
  const [difficulty, setDifficulty] = useState<Difficulty | ''>('');
  const [loading, setLoading] = useState(true);
  const [error, setError] = useState('');
  const [refreshKey, setRefreshKey] = useState(0);
  const totalPages = useMemo(() => (total > 0 ? Math.ceil(total / limit) : 0), [limit, total]);

  const load = useCallback(
    (signal?: AbortSignal) => {
      setLoading(true);
      setError('');
      contributionProblemApi
        .listOwn(
          { page, limit: PAGE_SIZE, search: appliedSearch, difficulty, track: track || undefined },
          signal,
        )
        .then((response) => {
          setItems(response.items ?? []);
          setLimit(response.limit || PAGE_SIZE);
          setTotal(response.total ?? 0);
        })
        .catch((loadError) => {
          if (!signal?.aborted) setError(errorMessage(loadError));
        })
        .finally(() => {
          if (!signal?.aborted) setLoading(false);
        });
    },
    [appliedSearch, difficulty, page, track],
  );

  useEffect(() => {
    const controller = new AbortController();
    load(controller.signal);
    return () => controller.abort();
  }, [load, refreshKey]);

  const applyFilters = (event: FormEvent) => {
    event.preventDefault();
    setPage(1);
    setAppliedSearch(search.trim());
  };

  const hasActiveFilters = Boolean(appliedSearch || difficulty || track);

  return (
    <>
      <PageHeading
        title="My contributions"
        subtitle="Author coding problem drafts with private testcase packages, or submit DSA quizzes for staff review."
        actions={
          <div style={{ display: 'flex', flexWrap: 'wrap', gap: 8 }}>
            <Link href="/contributions/new" className="ac-button ac-button-primary">
              <Icon.PenSquare size={15} />
              New problem
            </Link>
            <Link href="/contributions/quiz/new" className="ac-button ac-button-secondary">
              New quiz
            </Link>
          </div>
        }
      />

      <div className="ac-data-frame">
        <form onSubmit={applyFilters}>
          <FilterToolbar
            flush
            ariaLabel="Filter contributions"
            trailing={
              <>
                {hasActiveFilters && (
                  <button
                    type="button"
                    onClick={() => {
                      setSearch('');
                      setAppliedSearch('');
                      setDifficulty('');
                      setTrack('');
                      setPage(1);
                    }}
                    className="ac-button ac-button-ghost ac-button-sm"
                  >
                    Reset
                  </button>
                )}
                <span style={{ fontSize: 12.5, color: 'var(--text3)' }} className="ac-tabular">
                  {total} contribution{total === 1 ? '' : 's'}
                </span>
              </>
            }
          >
            <SearchInput
              value={search}
              onChange={(val) => {
                setSearch(val);
                if (!val && appliedSearch) {
                  setAppliedSearch('');
                  setPage(1);
                }
              }}
              placeholder="Search title or slug…"
              ariaLabel="Search my contributions"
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
              options={DIFFICULTY_FILTER_OPTIONS}
              prefix="Difficulty"
              ariaLabel="Difficulty filter"
              onChange={(val) => {
                setDifficulty(val);
                setPage(1);
              }}
              style={{ minWidth: 168 }}
            />
            <button type="submit" className="ac-button ac-button-secondary">
              Apply
            </button>
          </FilterToolbar>
        </form>

        {loading ? (
          <div aria-label="Loading contributed problems" style={{ padding: 18, display: 'grid', gap: 10 }}>
            {[0, 1, 2, 3].map((item) => (
              <SkeletonBar key={item} width="100%" height={48} radius={8} />
            ))}
          </div>
        ) : error ? (
          <ErrorState
            title="Could not load your contributions"
            detail={error}
            onRetry={() => setRefreshKey((key) => key + 1)}
          />
        ) : items.length === 0 ? (
          <EmptyState
            title="No contributions found"
            description={
              hasActiveFilters
                ? 'Adjust your track, difficulty, or search query to view other drafts.'
                : 'Start authoring a coding problem with public examples and a private testcase ZIP.'
            }
            action={
              <Link href="/contributions/new" className="ac-button ac-button-primary">
                New problem
              </Link>
            }
          />
        ) : (
          <>
            <div style={{ overflowX: 'auto' }}>
              <table aria-label="Contributed problems">
                <thead>
                  <tr className="ac-table-head" style={{ borderBottom: '1px solid var(--border)' }}>
                    <th style={{ padding: '10px 16px', textAlign: 'left' }}>Problem</th>
                    <th style={{ padding: '10px 12px', textAlign: 'left' }}>Type & Track</th>
                    <th style={{ padding: '10px 12px', textAlign: 'left' }}>Difficulty</th>
                    <th style={{ padding: '10px 12px', textAlign: 'left' }}>Status</th>
                    <th style={{ padding: '10px 16px', textAlign: 'right' }}>Actions</th>
                  </tr>
                </thead>
                <tbody>
                  {items.map((problem) => {
                    const diff = difficultyMeta(problem.difficulty);
                    return (
                      <tr key={problem.id} className="ac-table-row">
                        <td style={{ padding: '12px 16px', minWidth: 220 }}>
                          <div style={{ display: 'grid', gap: 2 }}>
                            <span style={{ fontWeight: 600, fontSize: 14, color: 'var(--text)' }}>
                              {problem.title}
                            </span>
                            <span
                              style={{
                                fontFamily: 'var(--font-mono)',
                                fontSize: 11.5,
                                color: 'var(--text3)',
                              }}
                            >
                              #{problem.id} · {problem.slug}
                            </span>
                          </div>
                        </td>
                        <td style={{ padding: '12px', fontSize: 12.5, color: 'var(--text2)', whiteSpace: 'nowrap' }}>
                          Coding · {formatTrackLabel(problem.track ?? 'dsa')}
                        </td>
                        <td style={{ padding: '12px', whiteSpace: 'nowrap' }}>
                          <DifficultyBadge label={diff.label} color={diff.color} bg={diff.bg} />
                        </td>
                        <td style={{ padding: '12px', whiteSpace: 'nowrap' }}>
                          <span
                            className={`ac-contribution-state ${
                              problem.is_hidden ? 'is-draft' : 'is-published'
                            }`}
                          >
                            {problem.is_hidden ? 'Draft' : 'Published'}
                          </span>
                        </td>
                        <td style={{ padding: '12px 16px', textAlign: 'right', whiteSpace: 'nowrap' }}>
                          <div style={{ display: 'inline-flex', alignItems: 'center', gap: 8 }}>
                            <Link
                              href={`/contributions/${problem.id}`}
                              className="ac-button ac-button-secondary ac-button-sm"
                            >
                              {problem.is_hidden ? 'Edit draft' : 'Open'}
                            </Link>
                            {!problem.is_hidden && (
                              <Link
                                href={`/problems/${encodeURIComponent(problem.slug)}`}
                                className="ac-button ac-button-ghost ac-button-sm"
                              >
                                View problem
                              </Link>
                            )}
                          </div>
                        </td>
                      </tr>
                    );
                  })}
                </tbody>
              </table>
            </div>
            <Pagination
              page={page}
              totalPages={totalPages}
              totalItems={total}
              pageSize={limit}
              itemLabel="contributions"
              onPageChange={setPage}
            />
          </>
        )}
      </div>
    </>
  );
}
