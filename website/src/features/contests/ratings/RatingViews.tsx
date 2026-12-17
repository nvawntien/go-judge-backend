'use client';
import Link from 'next/link';
import { useCallback, useEffect, useMemo, useRef, useState, useSyncExternalStore } from 'react';
import { useAuth } from '@/components/AuthProvider';
import { ErrorState, EmptyState } from '@/components/ui';
import { CredentialScopeInvalidation } from '@/lib/api';
import { contestApi } from '../api';
import { ratingApi, ratingError, signedDelta, type RatingRequest } from './api';
import styles from './RatingViews.module.css';

function useRatingRead<T>(load: (options: RatingRequest) => Promise<T>) {
  const { user, loading, notificationCredentials: credentials } = useAuth();
  const token = useSyncExternalStore(credentials.subscribe, credentials.capture, () => null);
  const [retry, setRetry] = useState(0);
  const scope = useMemo(
    () => ({ user, token, loading, load, retry }),
    [user, token, loading, load, retry],
  );
  const current = useRef(scope);
  current.current = scope;
  const [state, setState] = useState<{ scope: object; data?: T; error?: string } | null>(null);
  useEffect(() => {
    if (loading || (user && !token)) return;
    let active = true;
    const controller = new AbortController(),
      invalidation = new CredentialScopeInvalidation();
    const isCurrent = () =>
      active && current.current === scope && (!user || (!!token && credentials.isCurrent(token)));
    const options = user
      ? { credentialScope: isCurrent, credentialInvalidation: invalidation }
      : { signal: controller.signal };
    void load(options).then(
      (data) => {
        if (isCurrent()) setState({ scope, data });
      },
      (e) => {
        if (isCurrent()) setState({ scope, error: ratingError(e) });
      },
    );
    return () => {
      active = false;
      invalidation.invalidate();
      controller.abort();
    };
  }, [scope, loading, user, token, credentials, load]);
  const visible = state?.scope === scope ? state : null;
  return { data: visible?.data, error: visible?.error, refresh: () => setRetry((v) => v + 1) };
}
function Delta({ value }: { value: number }) {
  return (
    <span className={value > 0 ? styles.positive : value < 0 ? styles.negative : undefined}>
      {signedDelta(value)}
    </span>
  );
}
export const ratingUserHref = (id: string) => `/contest-ratings/users/${id}`;
export function ContestRatingResults({ id }: { id: string }) {
  const { user } = useAuth();
  const load = useCallback(
    async (options: RatingRequest) => {
      const rating = await ratingApi.contest(id, options);
      if (rating.status === 'pending' || rating.application.entries.length === 0)
        return { rating, rows: [] };
      if (options.credentialScope?.() === false) throw new Error('Retired rating view');
      // Public snapshot: canonical user join, matching frozen revision, unchanged row order.
      const standings = await contestApi.standings(
        id,
        options.signal ?? options.credentialInvalidation!.signal,
      );
      if (standings.standings_revision !== rating.application.standings_revision)
        throw new Error('Rating snapshot mismatch');
      const byUser = new Map(rating.application.entries.map((e) => [e.user_id, e]));
      return {
        rating,
        rows: standings.rows.map((row) => ({
          rank: row.rank,
          user_id: row.user_id,
          change: byUser.get(row.user_id),
        })),
      };
    },
    [id],
  );
  const { data, error, refresh } = useRatingRead(load);
  return (
    <section className={`ac-panel ${styles.panel}`} aria-label="Contest rating changes">
      <div className={styles.heading}>
        <h2>Rating changes</h2>
        <button type="button" className="ac-button ac-button-secondary" onClick={refresh}>
          Refresh rating
        </button>
      </div>
      {error ? (
        <ErrorState title="Rating unavailable" detail={error} onRetry={refresh} />
      ) : !data ? (
        <p role="status">Loading rating…</p>
      ) : data.rating.status === 'pending' ? (
        <p role="status">
          Rating pending. Final standings do not imply that rating has been applied.
        </p>
      ) : (
        <>
          <p role="status">Rating applied · {data.rating.application.algorithm}</p>
          {data.rating.application.entries.length === 0 ? (
            <EmptyState
              title="Applied with no rating entries"
              description="The server completed this rating application with an empty pool."
            />
          ) : (
            <div
              className={styles.scroll}
              role="region"
              aria-label="Rating changes table"
              tabIndex={0}
            >
              <p className={styles.scrollHint}>Scroll horizontally to see every column.</p>
              <table className={styles.table}>
                <caption>
                  Standings revision {data.rating.application.standings_revision} · Public standings
                  order
                </caption>
                <thead>
                  <tr>
                    <th scope="col">Rank</th>
                    <th scope="col">Participant</th>
                    <th scope="col" className={styles.number}>
                      Old
                    </th>
                    <th scope="col" className={styles.number}>
                      Change
                    </th>
                    <th scope="col" className={styles.number}>
                      New
                    </th>
                  </tr>
                </thead>
                <tbody>
                  {data.rows.map((row) => (
                    <tr
                      key={row.user_id}
                      aria-label={row.user_id === user?.id ? 'Your rating change' : undefined}
                    >
                      <td>{row.rank}</td>
                      <th scope="row" className={styles.identity}>
                        <Link href={ratingUserHref(row.user_id)}>
                          {row.user_id === user?.id ? `${user.username} (you)` : row.user_id}
                        </Link>
                      </th>
                      <td className={styles.number}>{row.change?.old_rating ?? '—'}</td>
                      <td className={styles.number}>
                        {row.change ? <Delta value={row.change.delta} /> : '—'}
                      </td>
                      <td className={styles.number}>{row.change?.new_rating ?? '—'}</td>
                    </tr>
                  ))}
                </tbody>
              </table>
            </div>
          )}
          <p className={styles.muted}>
            A dash means this participant has no entry in this rating application.
          </p>
        </>
      )}
    </section>
  );
}
export function ProfileRatings({ userId }: { userId: string }) {
  const [page, setPage] = useState(1);
  const load = useCallback(
    async (options: RatingRequest) => {
      const [rating, history] = await Promise.all([
        ratingApi.current(userId, options),
        ratingApi.history(userId, page, options),
      ]);
      return { rating, history };
    },
    [userId, page],
  );
  const { data, error, refresh } = useRatingRead(load);
  return (
    <section className={`ac-panel ${styles.panel}`} aria-label="Contest rating history">
      <div className={styles.heading}>
        <h2>Contest rating</h2>
        <button type="button" className="ac-button ac-button-secondary" onClick={refresh}>
          Refresh history
        </button>
      </div>
      {error ? (
        <ErrorState title="Rating unavailable" detail={error} onRetry={refresh} />
      ) : !data ? (
        <p role="status">Loading rating history…</p>
      ) : (
        <>
          <div className={styles.current}>
            <strong aria-label="Current rating">{data.rating.rating}</strong>
            <span className={styles.muted}>
              Revision {data.rating.rating_revision}
              {data.rating.updated_at
                ? ` · Updated ${new Date(data.rating.updated_at).toLocaleString()}`
                : ' · No rating applications yet'}
            </span>
          </div>
          {data.history.items.length === 0 ? (
            <EmptyState
              title="No rating history"
              description="Server-confirmed rating applications will appear here."
            />
          ) : (
            <div
              className={styles.scroll}
              role="region"
              aria-label="Rating history table"
              tabIndex={0}
            >
              <p className={styles.scrollHint}>Scroll horizontally to see every column.</p>
              <table className={styles.table}>
                <caption>Immutable applications · Newest rating revision first</caption>
                <thead>
                  <tr>
                    <th scope="col">Contest</th>
                    <th scope="col">Applied</th>
                    <th scope="col" className={styles.number}>
                      Old
                    </th>
                    <th scope="col" className={styles.number}>
                      Change
                    </th>
                    <th scope="col" className={styles.number}>
                      New
                    </th>
                    <th scope="col">Revision</th>
                  </tr>
                </thead>
                <tbody>
                  {data.history.items.map((item) => (
                    <tr key={item.rating_application_id}>
                      <th scope="row" className={styles.identity}>
                        <Link href={`/contests/${item.contest_id}/standings`}>
                          {item.contest_id}
                        </Link>
                      </th>
                      <td>{new Date(item.applied_at).toLocaleString()}</td>
                      <td className={styles.number}>{item.change.old_rating}</td>
                      <td className={styles.number}>
                        <Delta value={item.change.delta} />
                      </td>
                      <td className={styles.number}>{item.change.new_rating}</td>
                      <td>{item.change.rating_revision}</td>
                    </tr>
                  ))}
                </tbody>
              </table>
            </div>
          )}
          <nav className={styles.actions} aria-label="Rating history pages">
            <button
              type="button"
              className="ac-button ac-button-secondary"
              disabled={page === 1}
              onClick={() => setPage((v) => v - 1)}
            >
              Previous
            </button>
            <span>Page {page}</span>
            <button
              type="button"
              className="ac-button ac-button-secondary"
              disabled={page * data.history.page_size >= data.history.total}
              onClick={() => setPage((v) => v + 1)}
            >
              Next
            </button>
          </nav>
        </>
      )}
    </section>
  );
}
