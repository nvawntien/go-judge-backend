'use client';

import Link from 'next/link';
import { useEffect, useRef, useState } from 'react';
import { useAuth } from '@/components/AuthProvider';
import { EmptyState, ErrorState } from '@/components/ui';
import { contestApi, isContestId } from './api';
import type { ContestStandings } from './types';
import { SwitchWarnings, useSwitchQueue } from './Focus';
import { contestError } from './presentation';
import styles from './Contests.module.css';

export function ContestResults({ id }: { id: string }) {
  const { user } = useAuth();
  const [retry, setRetry] = useState(0);
  const snapshot = useRef<ContestStandings | null>(null);
  const [result, setResult] = useState<{
    id: string;
    data?: ContestStandings;
    error?: string;
  } | null>(null);
  useEffect(() => {
    if (snapshot.current?.contest_id !== id) snapshot.current = null;
    if (!snapshot.current) setResult(null);
    if (!isContestId(id)) return;
    let active = true;
    let timer: ReturnType<typeof setTimeout> | null = null;
    let request: AbortController | null = null;
    const isVisible = () => document.visibilityState !== 'hidden';
    const stop = () => {
      if (timer !== null) clearTimeout(timer);
      timer = null;
      request?.abort();
      request = null;
    };
    const load = async () => {
      stop();
      if (!active || !isVisible()) return;
      const controller = new AbortController();
      request = controller;
      try {
        let data = await contestApi.standings(id, controller.signal);
        if (!active || controller.signal.aborted || request !== controller) return;
        const known = snapshot.current;
        if (known?.finalized && JSON.stringify(known) !== JSON.stringify(data)) {
          setResult({
            id,
            data: known,
            error: 'Final results could not be verified. The last confirmed results are shown.',
          });
          return;
        }
        if (known && !known.finalized) {
          const revision = BigInt(data.standings_revision);
          const previous = BigInt(known.standings_revision);
          if (
            BigInt(data.schedule_revision) < BigInt(known.schedule_revision) ||
            revision < previous
          ) {
            data = known;
          } else if (data.finalized && revision === previous) {
            setResult({
              id,
              data: known,
              error:
                'The results update could not be verified. Showing the last available standings.',
            });
            return;
          }
          // Equal nonfinal counters may legitimately carry roster/visibility changes.
        }
        snapshot.current = data;
        setResult({ id, data });
        if (!data.finalized && isVisible()) {
          // Reuse the existing Submissions pending-state refresh cadence.
          timer = setTimeout(() => void load(), 4000);
        }
      } catch (error) {
        if (active && !controller.signal.aborted && request === controller)
          setResult({ id, data: snapshot.current ?? undefined, error: contestError(error) });
      } finally {
        if (request === controller) request = null;
      }
    };
    const visibilityChanged = () => {
      stop();
      if (isVisible() && !snapshot.current?.finalized) void load();
    };
    document.addEventListener('visibilitychange', visibilityChanged);
    void load();
    return () => {
      active = false;
      stop();
      document.removeEventListener('visibilitychange', visibilityChanged);
    };
  }, [id, retry, user]);

  const visible = result?.id === id ? result : null;
  const data = visible?.data;
  const participant = !!(
    user &&
    data?.tab_switch_rule &&
    !data.finalized &&
    data.rows.some((row) => row.user_id === user.id)
  );
  const switches = useSwitchQueue(id, user?.id, participant);
  if (!isContestId(id))
    return <ErrorState title="Invalid contest" detail="Choose a contest from the catalog." />;
  return (
    <section className={`ac-panel ${styles.standingsPanel}`}>
      <div className={styles.standingsTop}>
        <Link href={`/contests/${id}`} className={styles.backLink}>
          ← Contest details
        </Link>
        <button
          type="button"
          className="ac-button ac-button-secondary ac-button-sm"
          onClick={() => setRetry((n) => n + 1)}
        >
          Refresh standings
        </button>
      </div>
      {participant && (
        <div style={{ paddingInline: 20 }}>
          <SwitchWarnings {...switches} />
        </div>
      )}
      {visible?.error && (
        <div style={{ padding: 16 }}>
          <ErrorState
            title="Standings unavailable"
            detail={visible.error}
            onRetry={() => setRetry((n) => n + 1)}
          />
        </div>
      )}
      {!data ? (
        !visible?.error && (
          <p role="status" style={{ padding: 20, margin: 0, color: 'var(--text2)' }}>
            Loading standings…
          </p>
        )
      ) : (
        <>
          {visible?.error && (
            <p className={styles.standingsNote} style={{ padding: '10px 20px 0' }}>
              {data.finalized
                ? 'Showing the last confirmed final results.'
                : 'Showing the last available standings.'}
            </p>
          )}
          <div className={styles.standingsStatusRow}>
            <p role="status" className={styles.statusPill} data-final={String(data.finalized)}>
              {data.finalized ? 'Final results' : 'Results pending — standings may change.'}
            </p>
            {!data.finalized && !visible?.error && (
              <p className={styles.standingsNote}>
                Standings refresh automatically while this tab is visible.
              </p>
            )}
          </div>
          {data.rows.length === 0 ? (
            <EmptyState
              title={data.finalized ? 'No ranked participants' : 'No results yet'}
              description={
                data.finalized
                  ? 'This contest is finished. There are no ranked participants to display.'
                  : 'Standings will appear after contest submissions are judged.'
              }
            />
          ) : (
            <div
              role="region"
              aria-label="Contest standings"
              tabIndex={0}
              className={styles.standingsScroll}
            >
              <table className={styles.standingsTable}>
                <caption className={styles.standingsCaption}>
                  Schedule revision {data.schedule_revision} · Standings revision{' '}
                  {data.standings_revision}
                </caption>
                <thead>
                  <tr>
                    <th scope="col" className={styles.stickyRank}>
                      Rank
                    </th>
                    <th scope="col">Participant</th>
                    <th scope="col">Solved</th>
                    <th scope="col">Penalty (minutes)</th>
                    <th scope="col">Problems</th>
                  </tr>
                </thead>
                <tbody>
                  {data.rows.map((row) => {
                    const isMine = row.user_id === user?.id;
                    return (
                      <tr
                        key={row.user_id}
                        aria-label={isMine ? 'Your standing' : undefined}
                        className={isMine ? styles.mineRow : undefined}
                      >
                        <td className={styles.stickyRank}>#{row.rank}</td>
                        <th scope="row" className={styles.participantCell}>
                          {isMine ? `${user.username} (you)` : row.user_id}
                        </th>
                        <td className={styles.numericCell}>{row.solved}</td>
                        <td className={styles.numericCell}>{row.penalty_minutes}</td>
                        <td>
                          <div className={styles.problemResults}>
                            {row.problems.map((problem) => {
                              const statusKey = problem.solved
                                ? 'solved'
                                : problem.pending
                                  ? 'pending'
                                  : 'unsolved';
                              return (
                                <div
                                  key={problem.problem_id}
                                  className={styles.problemChip}
                                  data-status={statusKey}
                                >
                                  #{problem.problem_id}:{' '}
                                  {problem.solved
                                    ? 'Solved'
                                    : problem.pending
                                      ? 'Judging'
                                      : 'Not solved'}{' '}
                                  · {problem.wrong_attempts} wrong
                                </div>
                              );
                            })}
                          </div>
                        </td>
                      </tr>
                    );
                  })}
                </tbody>
              </table>
            </div>
          )}
        </>
      )}
    </section>
  );
}
