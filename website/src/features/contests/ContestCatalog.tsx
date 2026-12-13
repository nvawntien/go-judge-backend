'use client';

import Link from 'next/link';
import { useEffect, useState } from 'react';
import { EmptyState, ErrorState } from '@/components/ui';
import { contestApi } from './api';
import type { ContestPage } from './types';
import { contestDate, contestError, contestStateLabel } from './presentation';

export function ContestCatalog() {
  const [page, setPage] = useState(1);
  const [retry, setRetry] = useState(0);
  const [result, setResult] = useState<{
    page: number;
    data?: ContestPage;
    error?: string;
  } | null>(null);

  useEffect(() => {
    const controller = new AbortController();
    setResult(null);
    void contestApi.list(page, controller.signal).then(
      (data) => {
        if (!controller.signal.aborted) setResult({ page, data });
      },
      (error: unknown) => {
        if (!controller.signal.aborted) setResult({ page, error: contestError(error) });
      },
    );
    return () => controller.abort();
  }, [page, retry]);

  const current = result?.page === page ? result : null;
  const data = current?.data;
  const totalPages = data ? Math.ceil(data.total / data.page_size) : 0;
  if (current?.error)
    return (
      <ErrorState
        title="Contests are unavailable"
        detail={current.error}
        onRetry={() => setRetry((n) => n + 1)}
      />
    );
  if (!data)
    return (
      <p role="status" aria-live="polite">
        Loading contests…
      </p>
    );

  return (
    <>
      <div
        style={{
          display: 'flex',
          justifyContent: 'space-between',
          alignItems: 'center',
          gap: 16,
          marginBottom: 16,
        }}
      >
        <span>
          {data.total} {data.total === 1 ? 'contest' : 'contests'}
        </span>
        <button
          type="button"
          className="ac-button ac-button-secondary"
          onClick={() => setRetry((n) => n + 1)}
        >
          Refresh contests
        </button>
      </div>
      {data.items.length === 0 ? (
        <EmptyState
          title="No contests scheduled"
          description="Upcoming contests and past rounds will appear here."
        />
      ) : (
        <div
          style={{
            display: 'grid',
            gridTemplateColumns: 'repeat(auto-fit, minmax(min(100%, 280px), 1fr))',
            gap: 16,
          }}
        >
          {data.items.map((contest) => (
            <article
              className="ac-panel"
              key={contest.contest_id}
              style={{ padding: 20, minWidth: 0 }}
            >
              <p style={{ color: 'var(--accent-fg)', margin: '0 0 8px' }}>
                {contestStateLabel(contest.state)}
              </p>
              <h2 style={{ margin: '0 0 12px', overflowWrap: 'anywhere', fontSize: 20 }}>
                <Link href={`/contests/${contest.contest_id}`}>{contest.title}</Link>
              </h2>
              <p>
                <time dateTime={contest.starts_at}>{contestDate(contest.starts_at)}</time>
              </p>
              <p style={{ color: 'var(--text2)' }}>Four problems · {(Date.parse(contest.ends_at) - Date.parse(contest.starts_at)) / 60000} minutes</p>
              <div style={{ display: 'flex', gap: 16, flexWrap: 'wrap' }}>
                <Link href={`/contests/${contest.contest_id}`}>View contest</Link>
                <Link href={`/contests/${contest.contest_id}/standings`}>Standings</Link>
              </div>
            </article>
          ))}
        </div>
      )}
      <nav
        aria-label="Contest pages"
        style={{
          display: 'flex',
          alignItems: 'center',
          justifyContent: 'center',
          gap: 16,
          marginTop: 24,
        }}
      >
        <button
          type="button"
          className="ac-button ac-button-secondary"
          disabled={page <= 1}
          onClick={() => setPage((n) => n - 1)}
        >
          Previous
        </button>
        <span>
          Page {data.page}
          {totalPages > 0 ? ` of ${totalPages}` : ''}
        </span>
        <button
          type="button"
          className="ac-button ac-button-secondary"
          disabled={page >= totalPages}
          onClick={() => setPage((n) => n + 1)}
        >
          Next
        </button>
      </nav>
    </>
  );
}
