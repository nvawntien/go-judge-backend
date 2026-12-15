'use client';

import Link from 'next/link';
import { useEffect, useState } from 'react';
import { apiRequest } from '@/lib/api';
import { LANGUAGES } from '@/lib/format';
import type { Submission } from '@/lib/types';
import styles from '@/app/leaderboard/Leaderboard.module.css';

type Comparison = { peers: number; runtime_beaten: number; memory_beaten: number };
type Board = {
  items: { rank: number; username?: string; execution_time_ms: number; memory_used_kb: number }[];
  comparison?: Comparison;
};

export function performanceSummary(stats: Comparison) {
  if (!stats.peers) return 'No other measured solutions in this language yet.';
  const percent = (count: number) => ((100 * count) / stats.peers).toFixed(1) + '%';
  return `Faster than ${percent(stats.runtime_beaten)} and lower memory than ${percent(stats.memory_beaten)} of ${stats.peers} other ${stats.peers === 1 ? 'solver' : 'solvers'}.`;
}

function Results({
  problem,
  language,
  submission,
  order = 'runtime',
}: {
  problem: number;
  language: string;
  submission?: number;
  order?: string;
}) {
  const [board, setBoard] = useState<Board>();
  const [failed, setFailed] = useState(false);
  const [attempt, retry] = useState(0);
  useEffect(() => {
    const controller = new AbortController();
    apiRequest<Board>('/api/v1/me/problem-leaderboard', {
      query: {
        problem_id: problem,
        language,
        order: order === 'memory' ? order : undefined,
        submission_id: submission,
      },
      signal: controller.signal,
    }).then(
      (data) => {
        if (!controller.signal.aborted) setBoard(data);
      },
      () => {
        if (!controller.signal.aborted) setFailed(true);
      },
    );
    return () => controller.abort();
  }, [attempt, problem, language, submission, order]);
  if (failed)
    return (
      <p style={{ fontSize: 13, color: 'var(--text2)' }}>
        Performance unavailable.{' '}
        <button
          type="button"
          className="ac-button ac-button-secondary ac-button-sm"
          onClick={() => {
            setFailed(false);
            retry((n) => n + 1);
          }}
        >
          Retry
        </button>
      </p>
    );
  if (!board)
    return (
      <p role="status" style={{ fontSize: 13, color: 'var(--text2)' }}>
        Loading measurements…
      </p>
    );
  if (submission)
    return (
      <p style={{ fontSize: 13, color: 'var(--text2)', fontVariantNumeric: 'tabular-nums' }}>
        {board.comparison ? performanceSummary(board.comparison) : 'No comparison available.'}
      </p>
    );
  if (!board.items.length)
    return (
      <p style={{ fontSize: 13, color: 'var(--text2)' }}>
        No measured accepted solutions in this language yet.
      </p>
    );
  return (
    <div className="ac-data-frame">
      <div className={styles.tableWrap}>
        <table className={styles.table}>
          <caption className={styles.caption}>
            {' '}
            {order === 'memory' ? 'Lowest memory' : 'Fastest'} accepted practice solution per
            learner
          </caption>
          <thead>
            <tr>
              <th scope="col">Rank</th>
              <th scope="col">Solver</th>
              <th scope="col">Runtime</th>
              <th scope="col">Memory</th>
            </tr>
          </thead>
          <tbody>
            {board.items.map((item) => (
              <tr key={item.rank}>
                <td className={styles.rankCell}>
                  <span
                    className={styles.rankBadge}
                    data-top={item.rank <= 3 ? String(item.rank) : undefined}
                  >
                    {item.rank}
                  </span>
                </td>
                <td style={{ overflowWrap: 'anywhere' }}>
                  {item.username ? (
                    <Link
                      href={'/u/' + encodeURIComponent(item.username)}
                      className={styles.profileLink}
                    >
                      {item.username}
                    </Link>
                  ) : (
                    <span style={{ color: 'var(--text3)' }}>Private</span>
                  )}
                </td>
                <td className={styles.scoreCell}>{item.execution_time_ms} ms</td>
                <td className={styles.scoreCell}>{item.memory_used_kb} KB</td>
              </tr>
            ))}
          </tbody>
        </table>
      </div>
    </div>
  );
}

export function PerformanceComparison({ submission }: { submission: Submission }) {
  if (submission.execution_time_ms == null || submission.memory_used_kb == null) {
    return <p style={{ fontSize: 13, color: 'var(--text3)' }}>Judge measurements unavailable.</p>;
  }
  return (
    <section aria-label="Performance comparison" style={{ paddingInline: 12 }}>
      <Results
        key={submission.id}
        problem={submission.problem_id}
        language={submission.language}
        submission={submission.id}
      />
    </section>
  );
}

export function ProblemLeaderboard({ problem }: { problem: number }) {
  const [order, setOrder] = useState('runtime');
  const [language, setLanguage] = useState<string>('CPP');
  return (
    <section aria-label="Leaderboard" className={styles.problemSection}>
      <div className={styles.problemControls}>
        <label className={styles.controlLabel}>
          Language{' '}
          <select
            value={language}
            onChange={(e) => setLanguage(e.target.value)}
            className="ac-input"
            style={{ width: 'auto', minWidth: 132 }}
          >
            {LANGUAGES.map((item) => (
              <option key={item.code} value={item.code}>
                {item.label}
              </option>
            ))}
          </select>
        </label>
        <label className={styles.controlLabel}>
          Rank by{' '}
          <select
            className="ac-input"
            style={{ width: 'auto', minWidth: 132 }}
            value={order}
            onChange={(event) => setOrder(event.target.value)}
          >
            <option value="runtime">Runtime</option>
            <option value="memory">Memory</option>
          </select>
        </label>
      </div>
      <p className={styles.problemHint}>
        Latest measured dataset in this language. Ties use the other metric, then the earlier
        submission ID.
      </p>
      <Results key={language + order} problem={problem} language={language} order={order} />
    </section>
  );
}
