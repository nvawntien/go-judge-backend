'use client';

import Link from 'next/link';
import { useEffect, useState, useSyncExternalStore } from 'react';
import { useAuth, type NotificationCredentialSource } from '@/components/AuthProvider';
import { apiRequest, CredentialScopeInvalidation } from '@/lib/api';

const labels = { elo: 'Contest ELO', xp: 'XP', solved: 'Problems solved' } as const;
type Metric = keyof typeof labels;
type Row = { rank: number; username: string; score: number };
type Board = { items: Row[]; mine?: Row; total: number; page: number };

export default function LeaderboardPage() {
  const { user, loading, notificationCredentials: credentials } = useAuth();
  const token = useSyncExternalStore(credentials.subscribe, credentials.capture, () => null);
  const [view, setView] = useState<{ metric: Metric; page: number }>({ metric: 'elo', page: 1 });
  return (
    <main className="ac-profile-page">
      <h1>Leaderboard</h1>
      <div role="group" aria-label="Ranking metric">
        {(Object.keys(labels) as Metric[]).map((metric) => (
          <button
            key={metric}
            aria-pressed={view.metric === metric}
            className={
              view.metric === metric
                ? 'ac-button ac-button-primary'
                : 'ac-button ac-button-secondary'
            }
            onClick={() => setView({ metric, page: 1 })}
          >
            {labels[metric]}
          </button>
        ))}
      </div>
      {loading || (user && !token) ? (
        <p role="status">Loading rankings…</p>
      ) : (
        <Results
          key={JSON.stringify([view.metric, view.page, user?.id])}
          {...view}
          credentials={credentials}
          token={user ? token : null}
          go={(page) => setView({ ...view, page })}
        />
      )}
    </main>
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
    return <p role="status">Loading rankings…</p>;
  if (!result.data)
    return (
      <p role="alert">
        Rankings unavailable. <button onClick={() => retry((n) => n + 1)}>Retry</button>
      </p>
    );
  const { items, mine, total } = result.data;
  return (
    <section className="ac-profile-panel" aria-label={labels[metric]}>
      {token && (
        <p>
          {mine
            ? 'Your rank #' + mine.rank + ' · ' + mine.score + ' ' + labels[metric]
            : 'You are not ranked in this category yet.'}
        </p>
      )}
      {items.length ? (
        <table style={{ width: '100%', textAlign: 'left', overflowWrap: 'anywhere' }}>
          <caption>
            {labels[metric]} · {total} ranked
          </caption>
          <thead>
            <tr>
              <th>Rank</th>
              <th>Profile</th>
              <th>{labels[metric]}</th>
            </tr>
          </thead>
          <tbody>
            {items.map((item) => (
              <tr key={item.username}>
                <td>{item.rank}</td>
                <td>
                  <Link href={'/u/' + encodeURIComponent(item.username)}>{item.username}</Link>
                </td>
                <td>{item.score}</td>
              </tr>
            ))}
          </tbody>
        </table>
      ) : (
        <p>No ranked profiles on this page.</p>
      )}
      <nav aria-label="Leaderboard pages">
        <button
          className="ac-button ac-button-secondary"
          disabled={page <= 1}
          onClick={() => go(page - 1)}
        >
          Previous
        </button>
        <span> Page {page} </span>
        <button
          className="ac-button ac-button-secondary"
          disabled={page * 20 >= total}
          onClick={() => go(page + 1)}
        >
          Next
        </button>
      </nav>
    </section>
  );
}
