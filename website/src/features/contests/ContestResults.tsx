'use client';

import Link from 'next/link';
import { useEffect, useState } from 'react';
import { EmptyState, ErrorState } from '@/components/ui';
import { contestApi, isContestId } from './api';
import type { ContestStandings } from './types';
import { contestError } from './presentation';

export function ContestResults({ id }: { id: string }) {
  const [retry, setRetry] = useState(0);
  const [result, setResult] = useState<{
    id: string;
    data?: ContestStandings;
    error?: string;
  } | null>(null);
  useEffect(() => {
    setResult(null);
    if (!isContestId(id)) return;
    const controller = new AbortController();
    void contestApi.standings(id, controller.signal).then(
      (data) => {
        if (!controller.signal.aborted) setResult({ id, data });
      },
      (error: unknown) => {
        if (!controller.signal.aborted) setResult({ id, error: contestError(error) });
      },
    );
    return () => controller.abort();
  }, [id, retry]);

  if (!isContestId(id))
    return <ErrorState title="Invalid contest" detail="Choose a contest from the catalog." />;
  const visible = result?.id === id ? result : null;
  const data = visible?.data;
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
      {visible?.error ? (
        <ErrorState
          title="Standings unavailable"
          detail={visible.error}
          onRetry={() => setRetry((n) => n + 1)}
        />
      ) : !data ? (
        <p role="status">Loading standings…</p>
      ) : (
        <>
          <p role="status">
            {data.finalized ? 'Final results' : 'Results pending — standings may change.'}
          </p>
          {data.rows.length === 0 ? (
            <EmptyState
              title="No results yet"
              description="Standings will appear after contest submissions are judged."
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
                    <tr key={row.user_id}>
                      <td style={{ padding: '12px 8px' }}>{row.rank}</td>
                      <th
                        scope="row"
                        style={{ padding: 8, fontWeight: 400, overflowWrap: 'anywhere' }}
                      >
                        {row.user_id}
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
