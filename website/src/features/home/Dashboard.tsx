'use client';

import Link from 'next/link';
import { useEffect, useState } from 'react';
import { AppShell } from '@/components/AppShell';
import { EmptyState, ErrorState, Icon, SkeletonBar } from '@/components/ui';
import { ContinueLearning } from '@/features/learning/LearningJourney';
import { LearnerStats } from '@/features/learning/JourneyViews';
import { contestApi } from '@/features/contests/api';
import { contestDate, contestStateLabel } from '@/features/contests/presentation';
import type { Contest } from '@/features/contests/types';
import { submissionApi } from '@/lib/api';
import { greeting, languageLabel, timeAgo, verdictMeta } from '@/lib/format';
import type { Me, MyProfileStats, SubmissionListItem } from '@/lib/types';
import styles from './Dashboard.module.css';

const RECENT_LIMIT = 5;

/**
 * Signed-in Overview. Answers "what should I do next?": the learning continuation leads,
 * contests and recent judge activity follow, statistics stay supporting. Every value is read
 * from existing contracts; nothing is computed or simulated here.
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
          <RecentSubmissions userId={user.id} />
          <PracticeSummary userId={user.id} />
        </div>
        <aside className={styles.side} aria-label="Opportunities">
          <UpcomingContests />
          <nav className={styles.shortcuts} aria-label="Shortcuts">
            <Shortcut href="/system-design" icon={<Icon.Gem size={16} />} title="System Design Studio" />
            <Shortcut href="/problems" icon={<Icon.Code size={16} />} title="Practice problems" />
            <Shortcut href="/leaderboard" icon={<Icon.BarChart size={16} />} title="Leaderboard" />
            <Shortcut href="/discuss" icon={<Icon.Messages size={16} />} title="Community" />
            <Shortcut href="/profile" icon={<Icon.Route size={16} />} title="Your profile" />
          </nav>
        </aside>
      </div>
    </AppShell>
  );
}

function Shortcut({ href, icon, title }: { href: string; icon: React.ReactNode; title: string }) {
  return (
    <Link href={href} className={styles.shortcut}>
      <span className={styles.shortcutIcon} aria-hidden="true">
        {icon}
      </span>
      {title}
      <Icon.ChevronRight size={16} />
    </Link>
  );
}

function Panel({
  title,
  action,
  children,
  id,
}: {
  title: string;
  action?: React.ReactNode;
  children: React.ReactNode;
  id: string;
}) {
  return (
    <section className={styles.panel} aria-labelledby={id}>
      <div className={styles.panelHead}>
        <h2 id={id}>{title}</h2>
        {action}
      </div>
      {children}
    </section>
  );
}

function RecentSubmissions({ userId }: { userId: string }) {
  const [items, setItems] = useState<SubmissionListItem[] | null>(null);
  const [failed, setFailed] = useState(false);
  const [attempt, setAttempt] = useState(0);
  useEffect(() => {
    const controller = new AbortController();
    setItems(null);
    setFailed(false);
    submissionApi
      .listMine({ page: 1, limit: RECENT_LIMIT }, controller.signal)
      .then((value) => !controller.signal.aborted && setItems(value.items))
      .catch(() => !controller.signal.aborted && setFailed(true));
    return () => controller.abort();
  }, [attempt, userId]);
  return (
    <Panel id="dash-recent" title="Recent submissions" action={<Link href="/submissions">View all</Link>}>
      {failed ? (
        <ErrorState title="Could not load recent submissions" onRetry={() => setAttempt((n) => n + 1)} />
      ) : !items ? (
        <div className={styles.loading} aria-busy="true" aria-label="Loading recent submissions">
          {Array.from({ length: 4 }, (_, i) => (
            <SkeletonBar key={i} height={40} radius={6} />
          ))}
        </div>
      ) : items.length === 0 ? (
        <EmptyState
          title="No submissions yet"
          description="Your judge verdicts will appear here after your first submission."
          action={
            <Link href="/problems" className="ac-button ac-button-secondary">
              Browse problems
            </Link>
          }
        />
      ) : (
        <ul className={styles.list}>
          {items.map((s) => {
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
                      <span style={{ color: verdict.color }}>{verdict.label}</span> ·{' '}
                      {languageLabel(s.language)}
                      {s.execution_time_ms !== null && (
                        <span className="ac-tabular"> · {s.execution_time_ms} ms</span>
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
  );
}

function PracticeSummary({ userId }: { userId: string }) {
  const [stats, setStats] = useState<MyProfileStats | null>(null);
  const [failed, setFailed] = useState(false);
  const [attempt, setAttempt] = useState(0);
  useEffect(() => {
    const controller = new AbortController();
    setStats(null);
    setFailed(false);
    submissionApi
      .getMyProfileStats(controller.signal)
      .then((value) => !controller.signal.aborted && setStats(value))
      .catch(() => !controller.signal.aborted && setFailed(true));
    return () => controller.abort();
  }, [attempt, userId]);
  const pct = (v: number) => new Intl.NumberFormat(undefined, { maximumFractionDigits: 1 }).format(v);
  return (
    <Panel id="dash-practice" title="Practice" action={<Link href="/profile">Open profile</Link>}>
      {failed ? (
        <ErrorState title="Could not load your statistics" onRetry={() => setAttempt((n) => n + 1)} />
      ) : (
        <dl className={styles.figures} aria-busy={!stats || undefined}>
          <div>
            <dt>Solved</dt>
            <dd className="ac-tabular">{stats ? stats.solved_problems.toLocaleString() : '—'}</dd>
          </div>
          <div>
            <dt>Attempted</dt>
            <dd className="ac-tabular">{stats ? stats.attempted_problems.toLocaleString() : '—'}</dd>
          </div>
          <div>
            <dt>Submissions</dt>
            <dd className="ac-tabular">{stats ? stats.total_submissions.toLocaleString() : '—'}</dd>
          </div>
          <div>
            <dt>Acceptance</dt>
            <dd className="ac-tabular">{stats ? `${pct(stats.acceptance_rate)}%` : '—'}</dd>
          </div>
        </dl>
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
    <Panel id="dash-contests" title="Contests" action={<Link href="/contests">All contests</Link>}>
      {failed ? (
        <ErrorState title="Could not load contests" onRetry={() => setAttempt((n) => n + 1)} />
      ) : !items ? (
        <div className={styles.loading} aria-busy="true" aria-label="Loading contests">
          <SkeletonBar height={52} radius={8} />
          <SkeletonBar height={52} radius={8} />
        </div>
      ) : items.length === 0 ? (
        <p className={styles.quiet}>No upcoming or running contests right now.</p>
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
                  <Icon.Clock size={12} /> {contestDate(c.state === 'running' ? c.ends_at : c.starts_at)}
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
