'use client';

import Link from 'next/link';
import { useEffect, useState, useSyncExternalStore } from 'react';
import { useAuth, type NotificationCredentialSource } from '@/components/AuthProvider';
import { apiRequest, CredentialScopeInvalidation } from '@/lib/api';
import styles from './Leaderboard.module.css';

const labels = { elo: 'Contest ELO', xp: 'XP', solved: 'Problems solved' } as const;
const subtitles: Record<Metric, string> = {
  elo: 'Official contest rating calculated from finalized rated rounds.',
  xp: 'Cumulative learning and practice experience across roadmaps and challenges.',
  solved: 'Distinct accepted coding problems across practice tracks.',
};
type Metric = keyof typeof labels;
type Row = { rank: number; username: string; score: number };
type Board = { items: Row[]; mine?: Row; total: number; page: number };

export default function LeaderboardPage() {
  const { user, loading, notificationCredentials: credentials } = useAuth();
  const token = useSyncExternalStore(credentials.subscribe, credentials.capture, () => null);
  const [view, setView] = useState<{ metric: Metric; page: number }>({ metric: 'elo', page: 1 });
  return (
    <div className={styles.page}>
      <header className={styles.header}>
        <div className={styles.titleGroup}>
          <h1>Leaderboard</h1>
          <p className={styles.subtitle}>{subtitles[view.metric]}</p>
        </div>
        <div role="group" aria-label="Ranking metric" className={styles.metricTabs}>
          {(Object.keys(labels) as Metric[]).map((metric) => (
            <button
              key={metric}
              type="button"
              aria-pressed={view.metric === metric}
              className={
                view.metric === metric
                  ? 'ac-button ac-button-primary ac-button-sm'
                  : `ac-button ac-button-sm ${styles.metricTab}`
              }
              onClick={() => setView({ metric, page: 1 })}
            >
              {labels[metric]}
            </button>
          ))}
        </div>
      </header>
      {loading || (user && !token) ? (
        <section className="ac-data-frame">
          <p role="status" className={styles.statusMessage}>
            Loading rankings…
          </p>
        </section>
      ) : (
        <Results
          key={JSON.stringify([view.metric, view.page, user?.id])}
          {...view}
          credentials={credentials}
          token={user ? token : null}
          go={(page) => setView({ ...view, page })}
        />
      )}
    </div>
  );
}

function Results({
  metric,
  page,
  credentials,
  token,
  go,
}: {
  metric: Metric;
  page: number;
  credentials: NotificationCredentialSource;
  token: object | null;
  go: (page: number) => void;
}) {
  const [attempt, retry] = useState(0);
  const [result, setResult] = useState<{
    token: object | null;
    attempt: number;
    data: Board | null;
  }>();
  useEffect(() => {
    const invalidation = new CredentialScopeInvalidation();
    const current = () => !invalidation.signal.aborted && (!token || credentials.isCurrent(token));
    const scope = token
      ? { credentialScope: current, credentialInvalidation: invalidation }
      : { signal: invalidation.signal, noRetry: true };
    void apiRequest<Board>('/api/v1/' + (token ? 'me/' : '') + 'leaderboards/' + metric, {
      query: { page },
      ...scope,
    }).then(
      (data) => {
        if (current()) setResult({ token, attempt, data });
      },
      () => {
        if (current()) setResult({ token, attempt, data: null });
      },
    );
    return () => invalidation.invalidate();
  }, [metric, page, token, credentials, attempt]);
  if (result?.token !== token || result.attempt !== attempt)
    return (
      <section className="ac-data-frame">
        <p role="status" className={styles.statusMessage}>
          Loading rankings…
        </p>
      </section>
    );
  if (!result.data)
    return (
      <section className="ac-data-frame">
        <p role="alert" className={styles.statusMessage}>
          Rankings unavailable.{' '}
          <button
            type="button"
            className="ac-button ac-button-secondary ac-button-sm"
            onClick={() => retry((n) => n + 1)}
          >
            Retry
          </button>
        </p>
      </section>
    );
  const { items, mine, total } = result.data;
  return (
    <section className="ac-data-frame" aria-label={labels[metric]}>
      {token && (
        <p className={styles.mineBanner}>
          {mine
            ? 'Your rank #' + mine.rank + ' · ' + mine.score + ' ' + labels[metric]
            : 'You are not ranked in this category yet.'}
        </p>
      )}
      {items.length ? (
        <div className={styles.tableWrap}>
          <table className={styles.table}>
            <caption className={styles.caption}>
              {labels[metric]} · {total} ranked
            </caption>
            <thead>
              <tr>
                <th scope="col">Rank</th>
                <th scope="col">Profile</th>
                <th scope="col">{labels[metric]}</th>
              </tr>
            </thead>
            <tbody>
              {items.map((item) => (
                <tr key={item.username}>
                  <td className={styles.rankCell}>
                    <span
                      className={styles.rankBadge}
                      data-top={item.rank <= 3 ? String(item.rank) : undefined}
                    >
                      {item.rank}
                    </span>
                  </td>
                  <td>
                    <Link
                      href={'/u/' + encodeURIComponent(item.username)}
                      className={styles.profileLink}
                    >
                      {item.username}
                    </Link>
                  </td>
                  <td className={styles.scoreCell}>{item.score}</td>
                </tr>
              ))}
            </tbody>
          </table>
        </div>
      ) : (
        <p className={styles.statusMessage}>No ranked profiles on this page.</p>
      )}
      <nav aria-label="Leaderboard pages" className={styles.pagination}>
        <button
          type="button"
          className="ac-button ac-button-secondary ac-button-sm"
          disabled={page <= 1}
          onClick={() => go(page - 1)}
        >
          Previous
        </button>
        <span> Page {page} </span>
        <button
          type="button"
          className="ac-button ac-button-secondary ac-button-sm"
          disabled={page * 20 >= total}
          onClick={() => go(page + 1)}
        >
          Next
        </button>
      </nav>
    </section>
  );
}
