'use client';

import Link from 'next/link';
import { useEffect, useRef, useState } from 'react';
import { useAuth } from '@/components/AuthProvider';
import { EmptyState, ErrorState } from '@/components/ui';
import { contestApi, isContestId } from './api';
import type { ContestStandings } from './types';
import { SwitchWarnings, useSwitchQueue } from './Focus';
import { contestError } from './presentation';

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
    <section className="ac-panel" style={{ padding: 20, minWidth: 0 }}>
      <div
        style={{
          display: 'flex',
          flexWrap: 'wrap',
          justifyContent: 'space-between',
          alignItems: 'center',
          gap: 16,
        }}
      >
        <Link href={`/contests/${id}`}>← Contest details</Link>
        <button
          type="button"
          className="ac-button ac-button-secondary"
          onClick={() => setRetry((n) => n + 1)}
        >
          Refresh standings
        </button>
      </div>
      {participant && <SwitchWarnings {...switches} />}
      {visible?.error && (
        <ErrorState
          title="Standings unavailable"
          detail={visible.error}
          onRetry={() => setRetry((n) => n + 1)}
        />
      )}
      {!data ? (
        !visible?.error && <p role="status">Loading standings…</p>
      ) : (
        <>
          {participant && <SwitchWarnings {...switches} />}
          {visible?.error && (
            <p>
              {data.finalized
                ? 'Showing the last confirmed final results.'
                : 'Showing the last available standings.'}
            </p>
          )}
          <p role="status">
            {data.finalized ? 'Final results' : 'Results pending — standings may change.'}
          </p>
          {!data.finalized && !visible?.error && (
            <p style={{ color: 'var(--text2)' }}>
              Standings refresh automatically while this tab is visible.
            </p>
          )}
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
              style={{ overflowX: 'auto' }}
            >
              <table style={{ width: '100%', borderCollapse: 'collapse', textAlign: 'left' }}>
                <caption style={{ textAlign: 'left', paddingBottom: 12 }}>
                  Schedule revision {data.schedule_revision} · Standings revision{' '}
                  {data.standings_revision}
                </caption>
                <thead>
                  <tr>
                    <th scope="col">Rank</th>
                    <th scope="col">Participant</th>
                    <th scope="col">Solved</th>
                    <th scope="col">Penalty (minutes)</th>
                    <th scope="col">Problems</th>
                  </tr>
                </thead>
                <tbody>
                  {data.rows.map((row) => (
                    <tr
                      key={row.user_id}
                      aria-label={row.user_id === user?.id ? 'Your standing' : undefined}
                      style={{
                        background: row.user_id === user?.id ? 'var(--accent-soft)' : undefined,
                      }}
                    >
                      <td style={{ padding: '12px 8px' }}>{row.rank}</td>
                      <th
                        scope="row"
                        style={{ padding: 8, fontWeight: 400, overflowWrap: 'anywhere' }}
                      >
                        {row.user_id === user?.id ? `${user.username} (you)` : row.user_id}
                      </th>
                      <td style={{ padding: 8 }}>{row.solved}</td>
                      <td style={{ padding: 8 }}>{row.penalty_minutes}</td>
                      <td style={{ padding: 8 }}>
                        {row.problems.map((problem) => (
                          <div key={problem.problem_id}>
                            #{problem.problem_id}:{' '}
                            {problem.solved ? 'Solved' : problem.pending ? 'Judging' : 'Not solved'}{' '}
                            · {problem.wrong_attempts} wrong
                          </div>
                        ))}
                      </td>
                    </tr>
                  ))}
                </tbody>
              </table>
            </div>
          )}
        </>
      )}
    </section>
  );
}
