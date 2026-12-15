'use client';

import Link from 'next/link';
import { useEffect, useMemo, useState } from 'react';
import { EmptyState, ErrorState } from '@/components/ui';
import { contestApi } from './api';
import type { Contest, ContestPage, ContestState } from './types';
import { contestDate, contestError, contestStateLabel } from './presentation';
import styles from './Contests.module.css';

const SECTION_ORDER: readonly { state: ContestState; heading: string }[] = [
  { state: 'running', heading: 'Active rounds' },
  { state: 'upcoming', heading: 'Upcoming schedule' },
  { state: 'finished', heading: 'Finished archive' },
];

function ContestCard({ contest }: { contest: Contest }) {
  const durationMinutes = Math.round(
    (Date.parse(contest.ends_at) - Date.parse(contest.starts_at)) / 60000,
  );
  return (
    <article
      className={`ac-panel ${styles.card} ${contest.state === 'running' ? styles.cardRunning : ''}`}
    >
      <div className={styles.cardTop}>
        <p className={styles.stateBadge} data-state={contest.state}>
          <span className={styles.stateDot} aria-hidden="true" />
          {contestStateLabel(contest.state)}
        </p>
        <h2 className={styles.cardTitle}>
          <Link href={`/contests/${contest.contest_id}`}>{contest.title}</Link>
        </h2>
        <p className={styles.metaRow}>
          <time dateTime={contest.starts_at}>{contestDate(contest.starts_at)}</time>
        </p>
        <p className={styles.metaMuted}>Four problems · {durationMinutes} minutes</p>
      </div>
      <div className={styles.cardActions}>
        <Link
          href={`/contests/${contest.contest_id}`}
          className={
            contest.state === 'running'
              ? 'ac-button ac-button-primary ac-button-sm'
              : 'ac-button ac-button-secondary ac-button-sm'
          }
        >
          View contest
        </Link>
        <Link
          href={`/contests/${contest.contest_id}/standings`}
          className="ac-button ac-button-ghost ac-button-sm"
        >
          Standings
        </Link>
      </div>
    </article>
  );
}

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

  const grouped = useMemo(() => {
    if (!data) return [];
    return SECTION_ORDER.map((section) => ({
      ...section,
      items: data.items.filter((item) => item.state === section.state),
    })).filter((section) => section.items.length > 0);
  }, [data]);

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
      <div className={styles.toolbar}>
        <div className={styles.toolbarSummary}>
          <span className={styles.countPill}>
            {data.total} {data.total === 1 ? 'contest' : 'contests'}
          </span>
          {grouped.map((section) => (
            <span key={section.state}>
              {section.items.length} {section.state}
            </span>
          ))}
        </div>
        <button
          type="button"
          className="ac-button ac-button-secondary ac-button-sm"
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
      ) : grouped.length <= 1 ? (
        <div className={styles.grid}>
          {data.items.map((contest) => (
            <ContestCard key={contest.contest_id} contest={contest} />
          ))}
        </div>
      ) : (
        <div className={styles.sections}>
          {grouped.map((section) => (
            <section key={section.state} className={styles.sectionBlock}>
              <div className={styles.sectionHeader}>
                <h3 className={styles.sectionTitle}>{section.heading}</h3>
                <span className={styles.metaMuted}>{section.items.length}</span>
              </div>
              <div className={styles.grid}>
                {section.items.map((contest) => (
                  <ContestCard key={contest.contest_id} contest={contest} />
                ))}
              </div>
            </section>
          ))}
        </div>
      )}
      <nav aria-label="Contest pages" className={styles.pagination}>
        <button
          type="button"
          className="ac-button ac-button-secondary ac-button-sm"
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
          className="ac-button ac-button-secondary ac-button-sm"
          disabled={page >= totalPages}
          onClick={() => setPage((n) => n + 1)}
        >
          Next
        </button>
      </nav>
    </>
  );
}
