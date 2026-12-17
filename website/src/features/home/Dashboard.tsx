'use client';

import Link from 'next/link';
import { useEffect, useMemo, useState } from 'react';
import { AppShell } from '@/components/AppShell';
import {
  EmptyState,
  ErrorState,
  Icon,
  SkeletonBar,
  StatusBadge,
  formatTrackLabel,
} from '@/components/ui';
import { contestApi } from '@/features/contests/api';
import { contestDate, contestStateLabel } from '@/features/contests/presentation';
import { ratingApi, signedDelta, type RatingHistory } from '@/features/contests/ratings/api';
import type { Contest } from '@/features/contests/types';
import { learningApi, type Roadmap } from '@/features/learning/api';
import { LearnerStats } from '@/features/learning/JourneyViews';
import { ContinueLearning } from '@/features/learning/LearningJourney';
import { submissionApi } from '@/lib/api';
import { greeting, languageLabel, ratingTier, timeAgo, verdictMeta } from '@/lib/format';
import { useProgress } from '@/lib/progress';
import type { Me, MyProfileStats, SubmissionListItem } from '@/lib/types';
import styles from './Dashboard.module.css';

const RECENT_FETCH_LIMIT = 15;
const RECENT_DISPLAY_LIMIT = 6;

/**
 * Signed-in Personal Workspace.
 * Zero navigation duplication: every module surfaces authoritative learner state,
 * active curriculum progress, unfinished coding attempts, judge verdicts, and scheduled rounds.
 */
export function Dashboard({ user }: { user: Me }) {
  const firstName = (user.full_name || user.username).split(' ')[0];
  const today = new Intl.DateTimeFormat(undefined, {
    weekday: 'long',
    day: 'numeric',
    month: 'long',
  }).format(new Date());

  return (
    <AppShell layout="workspace" maxWidth={1280}>
      <header className={styles.head}>
        <div>
          <p className={styles.date}>{today}</p>
          <h1 className={styles.title}>
            {greeting()}, {firstName}
          </h1>
        </div>
        <div className={styles.headStats}>
          <LearnerStats key={user.id} />
        </div>
      </header>

      <section className={styles.primary} aria-labelledby="dash-continue">
        <h2 id="dash-continue" className="ac-visually-hidden">
          Continue learning
        </h2>
        <ContinueLearning />
      </section>

      <div className={styles.grid}>
        <div className={styles.main}>
          <PracticeAndSubmissions userId={user.id} />
        </div>
        <aside className={styles.side} aria-label="Learning progress and competition">
          <RoadmapProgressPanel userId={user.id} />
          <UpcomingContests />
          <CompetitiveStandingPanel user={user} />
        </aside>
      </div>
    </AppShell>
  );
}

function Panel({
  title,
  subtitle,
  action,
  children,
  id,
}: {
  title: string;
  subtitle?: string;
  action?: React.ReactNode;
  children: React.ReactNode;
  id: string;
}) {
  return (
    <section className={styles.panel} aria-labelledby={id}>
      <div className={styles.panelHead}>
        <div>
          <h2 id={id}>{title}</h2>
          {subtitle && <p className={styles.panelSubtitle}>{subtitle}</p>}
        </div>
        {action}
      </div>
      {children}
    </section>
  );
}

function PracticeAndSubmissions({ userId }: { userId: string }) {
  const { progress } = useProgress(userId);
  const [items, setItems] = useState<SubmissionListItem[] | null>(null);
  const [stats, setStats] = useState<MyProfileStats | null>(null);
  const [subFailed, setSubFailed] = useState(false);
  const [statsFailed, setStatsFailed] = useState(false);
  const [attempt, setAttempt] = useState(0);

  useEffect(() => {
    const controller = new AbortController();
    setItems(null);
    setStats(null);
    setSubFailed(false);
    setStatsFailed(false);

    submissionApi
      .listMine({ page: 1, limit: RECENT_FETCH_LIMIT }, controller.signal)
      .then((value) => !controller.signal.aborted && setItems(value.items ?? []))
      .catch(() => !controller.signal.aborted && setSubFailed(true));

    submissionApi
      .getMyProfileStats(controller.signal)
      .then((value) => !controller.signal.aborted && setStats(value))
      .catch(() => !controller.signal.aborted && setStatsFailed(true));

    return () => controller.abort();
  }, [attempt, userId]);

  const unfinished = useMemo(() => {
    if (!items) return [];
    const seen = new Set<number>();
    const list: SubmissionListItem[] = [];
    for (const sub of items) {
      if (seen.has(sub.problem_id)) continue;
      seen.add(sub.problem_id);
      if (sub.status !== 'ACCEPTED' && !progress.solvedIds.has(sub.problem_id)) {
        list.push(sub);
      }
      if (list.length >= 3) break;
    }
    return list;
  }, [items, progress.solvedIds]);

  const recentDisplay = useMemo(
    () => (items ? items.slice(0, RECENT_DISPLAY_LIMIT) : null),
    [items],
  );

  const pct = (v: number) =>
    new Intl.NumberFormat(undefined, { maximumFractionDigits: 1 }).format(v);

  return (
    <>
      <Panel
        id="dash-practice"
        title="Practice summary"
        subtitle="Authoritative judge outcomes across solved and attempted problems"
        action={<Link href="/profile">Full analytics</Link>}
      >
        {statsFailed ? (
          <ErrorState
            title="Could not load your statistics"
            onRetry={() => setAttempt((n) => n + 1)}
          />
        ) : (
          <dl className={styles.figures} aria-busy={!stats || undefined}>
            <div>
              <dt>Solved</dt>
              <dd className="ac-tabular">{stats ? (stats.solved_problems ?? 0).toLocaleString() : '—'}</dd>
            </div>
            <div>
              <dt>Attempted</dt>
              <dd className="ac-tabular">
                {stats ? (stats.attempted_problems ?? 0).toLocaleString() : '—'}
              </dd>
            </div>
            <div>
              <dt>Submissions</dt>
              <dd className="ac-tabular">
                {stats ? (stats.total_submissions ?? 0).toLocaleString() : '—'}
              </dd>
            </div>
            <div>
              <dt>Acceptance</dt>
              <dd className="ac-tabular">{stats ? `${pct(stats.acceptance_rate ?? 0)}%` : '—'}</dd>
            </div>
          </dl>
        )}

        {unfinished.length > 0 && (
          <div className={styles.unfinishedBox}>
            <div className={styles.unfinishedHeader}>
              <span>Unfinished attempts</span>
              <small>Pick up where you left off</small>
            </div>
            <ul className={styles.unfinishedList}>
              {unfinished.map((sub) => {
                const verdict = verdictMeta(sub.status);
                const href = `/submissions/${sub.id}`;
                return (
                  <li key={sub.problem_id}>
                    <Link href={href} className={styles.unfinishedRow}>
                      <span className={styles.unfinishedTitle}>{sub.problem_title}</span>
                      <span
                        className={styles.unfinishedVerdict}
                        style={{ color: verdict.color, background: verdict.bg }}
                      >
                        {verdict.label}
                      </span>
                      <span className={styles.unfinishedResume}>
                        Resume <Icon.ArrowRight size={13} />
                      </span>
                    </Link>
                  </li>
                );
              })}
            </ul>
          </div>
        )}
      </Panel>

      <Panel
        id="dash-recent"
        title="Recent judge verdicts"
        action={<Link href="/submissions">All submissions</Link>}
      >
        {subFailed ? (
          <ErrorState
            title="Could not load recent submissions"
            onRetry={() => setAttempt((n) => n + 1)}
          />
        ) : !recentDisplay ? (
          <div className={styles.loading} aria-busy="true" aria-label="Loading recent submissions">
            {Array.from({ length: 4 }, (_, i) => (
              <SkeletonBar key={i} height={42} radius={6} />
            ))}
          </div>
        ) : recentDisplay.length === 0 ? (
          <EmptyState
            title="No submissions yet"
            description="Submit your first solution in the coding workspace to track execution time, memory, and verdicts."
            action={
              <Link href="/problems" className="ac-button ac-button-primary ac-button-sm">
                Explore problems
              </Link>
            }
          />
        ) : (
          <ul className={styles.list}>
            {recentDisplay.map((s) => {
              const verdict = verdictMeta(s.status);
              return (
                <li key={s.id}>
                  <Link href={`/submissions/${s.id}`} className={styles.subRow}>
                    <span
                      className={styles.verdict}
                      style={{ color: verdict.color, background: verdict.bg }}
                      aria-hidden="true"
                    >
                      {verdict.icon}
                    </span>
                    <span className={styles.subMain}>
                      <strong>{s.problem_title}</strong>
                      <small>
                        <span style={{ color: verdict.color, fontWeight: 600 }}>
                          {verdict.label}
                        </span>{' '}
                        · {languageLabel(s.language)}
                        {s.execution_time_ms !== null && (
                          <span className={styles.monoMetric}> · {s.execution_time_ms} ms</span>
                        )}
                      </small>
                    </span>
                    <time dateTime={s.created_at}>{timeAgo(s.created_at)}</time>
                  </Link>
                </li>
              );
            })}
          </ul>
        )}
      </Panel>
    </>
  );
}

function RoadmapProgressPanel({ userId }: { userId: string }) {
  const [roadmaps, setRoadmaps] = useState<Roadmap[] | null>(null);
  const [failed, setFailed] = useState(false);

  useEffect(() => {
    const controller = new AbortController();
    setRoadmaps(null);
    setFailed(false);
    learningApi
      .catalog(true, '', '', { signal: controller.signal })
      .then((res) => {
        if (controller.signal.aborted) return;
        const sorted = [...res.items].sort((a, b) => {
          if (a.followed !== b.followed) return a.followed ? -1 : 1;
          return b.completed - a.completed;
        });
        setRoadmaps(sorted.slice(0, 4));
      })
      .catch(() => {
        if (!controller.signal.aborted) setFailed(true);
      });
    return () => controller.abort();
  }, [userId]);

  return (
    <Panel
      id="dash-roadmaps"
      title="Curriculum progress"
      action={<Link href="/library">Library</Link>}
    >
      {failed ? (
        <p className={styles.quiet}>Curriculum progress is temporarily unavailable.</p>
      ) : !roadmaps ? (
        <div className={styles.loading} aria-busy="true">
          <SkeletonBar height={54} radius={8} />
          <SkeletonBar height={54} radius={8} />
        </div>
      ) : roadmaps.length === 0 ? (
        <p className={styles.quiet}>Published learning roadmaps will appear here.</p>
      ) : (
        <ul className={styles.list}>
          {roadmaps.map((rm) => {
            const pct = rm.total > 0 ? Math.round((rm.completed / rm.total) * 100) : 0;
            return (
              <li key={rm.id}>
                <Link href={`/library/${encodeURIComponent(rm.id)}`} className={styles.roadmapRow}>
                  <div className={styles.roadmapTop}>
                    <strong className={styles.roadmapTitle}>{rm.title}</strong>
                    <span className="ac-tabular" style={{ fontSize: 12, fontWeight: 600, color: 'var(--text2)' }}>
                      {pct}%
                    </span>
                  </div>
                  <div className={styles.progressBar} aria-hidden="true">
                    <span className={styles.progressFill} style={{ width: `${pct}%` }} />
                  </div>
                  <div className={styles.roadmapMeta}>
                    <span>{formatTrackLabel(rm.track)}</span>
                    <span className="ac-tabular">
                      {rm.completed} / {rm.total} skills
                    </span>
                  </div>
                </Link>
              </li>
            );
          })}
        </ul>
      )}
    </Panel>
  );
}

function UpcomingContests() {
  const [items, setItems] = useState<Contest[] | null>(null);
  const [failed, setFailed] = useState(false);
  const [attempt, setAttempt] = useState(0);

  useEffect(() => {
    const controller = new AbortController();
    setItems(null);
    setFailed(false);
    contestApi
      .list(1, controller.signal)
      .then((page) => {
        if (controller.signal.aborted) return;
        setItems(
          page.items
            .filter((c) => c.state === 'running' || c.state === 'upcoming')
            .sort((a, b) => Date.parse(a.starts_at) - Date.parse(b.starts_at))
            .slice(0, 3),
        );
      })
      .catch(() => !controller.signal.aborted && setFailed(true));
    return () => controller.abort();
  }, [attempt]);

  return (
    <Panel
      id="dash-contests"
      title="Astra Arena schedule"
      action={<Link href="/contests">Arena</Link>}
    >
      {failed ? (
        <ErrorState title="Could not load contests" onRetry={() => setAttempt((n) => n + 1)} />
      ) : !items ? (
        <div className={styles.loading} aria-busy="true" aria-label="Loading contests">
          <SkeletonBar height={52} radius={8} />
        </div>
      ) : items.length === 0 ? (
        <div className={styles.quietBlock}>
          <p className={styles.quiet}>No active or upcoming rounds scheduled right now.</p>
          <Link href="/contests" className="ac-button ac-button-secondary ac-button-sm">
            Review past rounds & rankings
          </Link>
        </div>
      ) : (
        <ul className={styles.list}>
          {items.map((c) => (
            <li key={c.contest_id}>
              <Link href={`/contests/${encodeURIComponent(c.contest_id)}`} className={styles.contest}>
                <span className={styles.contestState} data-state={c.state}>
                  {c.state === 'running' ? <Icon.Zap size={12} /> : <Icon.Calendar size={12} />}
                  {contestStateLabel(c.state)}
                </span>
                <strong>{c.title}</strong>
                <small className="ac-tabular">
                  <Icon.Clock size={12} />{' '}
                  {contestDate(c.state === 'running' ? c.ends_at : c.starts_at)}
                  {c.state === 'running' ? ' (ends)' : ''}
                </small>
              </Link>
            </li>
          ))}
        </ul>
      )}
    </Panel>
  );
}

function CompetitiveStandingPanel({ user }: { user: Me }) {
  const [history, setHistory] = useState<RatingHistory | null>(null);

  useEffect(() => {
    const controller = new AbortController();
    ratingApi
      .history(user.id, 1, { signal: controller.signal })
      .then((res) => {
        if (!controller.signal.aborted) setHistory(res);
      })
      .catch(() => {
        if (!controller.signal.aborted) setHistory(null);
      });
    return () => controller.abort();
  }, [user.id]);

  const latest = history?.items?.[0];
  const displayRating = latest ? latest.change.new_rating : user.rating;
  const rated = displayRating > 0 || (history?.total ?? 0) > 0;

  return (
    <Panel
      id="dash-rating"
      title="Contest rating"
      action={<Link href={`/contest-ratings/users/${encodeURIComponent(user.id)}`}>History</Link>}
    >
      <div className={styles.ratingBox}>
        <div className={styles.ratingPrimary}>
          <div>
            <span className={styles.ratingValue}>{rated ? displayRating : 'Unrated'}</span>
            {rated && (
              <span className={styles.ratingTierLabel}>{ratingTier(displayRating)}</span>
            )}
          </div>
          {latest && (
            <StatusBadge
              label={`${signedDelta(latest.change.delta)} (Rank #${latest.change.eligible_rank})`}
              tone={latest.change.delta >= 0 ? 'success' : 'danger'}
            />
          )}
        </div>
        <p className={styles.ratingFootnote}>
          {history && history.total > 0
            ? `${history.total} finalized rated contest${history.total === 1 ? '' : 's'} on record.`
            : 'Participate in a rated Astra Arena round to establish your official ELO rating.'}
        </p>
      </div>
    </Panel>
  );
}
