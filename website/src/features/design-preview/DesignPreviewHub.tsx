'use client';

import Link from 'next/link';
import { useMemo, useState } from 'react';
import { ActivityCard, type ActivityReport } from '@/app/admin/dashboard/Activity';
import { AppShell, PageHeading } from '@/components/AppShell';
import { useTheme } from '@/components/ThemeProvider';
import {
  AdminUserStatusPill,
  BooleanPill,
  DifficultyPill,
  RolePill,
  StatusPill,
} from '@/components/admin/AdminData';
import { Card, CodePath, Icon } from '@/components/ui';
import { Countdown } from '@/features/contests/Countdown';
import type { Contest } from '@/features/contests/types';
import { PostMarkdown } from '@/features/discussion/Markdown';
import { HeaderStats } from '@/features/learning/JourneyViews';
import { MembershipStatus } from '@/features/membership/components';
import { InboxView } from '@/features/notifications/Inbox';
import type { Notification } from '@/features/notifications/types';
import type { NotificationInboxController } from '@/features/notifications/useNotificationInbox';
import { ResultPanel } from '@/features/problem-workspace/components/ResultPanel';
import { RunSubmitButtons } from '@/features/problem-workspace/components/RunSubmitButtons';
import { QuizPractice } from '@/features/quizzes/QuizPractice';
import type { QuizAnswer, QuizClient } from '@/features/quizzes/api';
import { QuizReviewQueue } from '@/features/quizzes/moderation/QuizReviewQueue';
import type { Submission, SubmissionStatus } from '@/lib/types';
import type { PreviewScenario } from './LearningPreviewLab';
import styles from './PreviewLab.module.css';

type WorkbenchSurface =
  | 'dashboard'
  | 'quiz'
  | 'problems'
  | 'workspace'
  | 'contest'
  | 'leaderboard'
  | 'premium'
  | 'profile'
  | 'discussion'
  | 'notifications'
  | 'admin'
  | 'moderator'
  | 'components';

type ViewportSize = 'desktop' | 'tablet' | 'mobile';

interface PreviewEntry {
  id: string;
  wave: string;
  title: string;
  description: string;
  routeHref: string;
  routeLabel: string;
  workbench?: WorkbenchSurface;
}

const DIRECTORY: readonly PreviewEntry[] = [
  {
    id: 'landing',
    wave: 'Wave 1',
    title: '1 · Landing Page',
    description:
      'MANGOS one-shot typewriter, pointer-interpolated fluted-glass atmosphere, translucent DSA Hero Journey card, and 5-stage Workspace showcase.',
    routeHref: '/',
    routeLabel: 'Open /',
  },
  {
    id: 'learning-library',
    wave: 'Wave 2',
    title: '2 · Learning Library',
    description:
      'Curated roadmap discovery with DSA 52-skill curriculum progress, track badges, and Beyond LeetCode Premium teaser states.',
    routeHref: '/design-preview/learning?view=library',
    routeLabel: 'Open Library Lab',
  },
  {
    id: 'skill-map',
    wave: 'Wave 2',
    title: '3 · Full DSA Skill Map (52 / 98)',
    description:
      'Complete topological DAG of all 52 skills and 98 real prerequisite edges with zoom, fit, search, locate current, and 12 unit jump.',
    routeHref: '/design-preview/learning?mode=map',
    routeLabel: 'Open 52-Node Map',
  },
  {
    id: 'learning-tree',
    wave: 'Wave 2',
    title: '4 · Guided Learning Tree',
    description:
      'Tactile circular skill nodes across all 7 Codex learner scenarios with Coral active marker, sage completion, and contextual popovers.',
    routeHref: '/design-preview/learning?mode=guided',
    routeLabel: 'Open Guided Tree',
  },
  {
    id: 'reading',
    wave: 'Wave 2',
    title: '5 · Reading & Click-to-Load Video',
    description:
      '740px editorial reading column, section outline chips, classified docs/books, and privacy-safe YouTube click-to-load embeds.',
    routeHref: '/design-preview/learning?view=reading',
    routeLabel: 'Open Reading Lab',
  },
  {
    id: 'system-design',
    wave: 'F-18 · Beyond LeetCode',
    title: '5B · System Design Architecture Studio',
    description:
      'Interactive architecture whiteboard (6 fixture states: empty, populated, pending review, 91/100 XP graded, Premium gate, moderator grading).',
    routeHref: '/design-preview/system-design',
    routeLabel: 'Open System Design Lab',
  },
  {
    id: 'quiz',
    wave: 'Wave 2',
    title: '6 · Quiz Assessment',
    description:
      'Focused single-question assessment with lettered option badges, accessible validation, explanation reveal, and retry flow.',
    routeHref: '/quizzes/11111111-1111-4111-8111-111111111111',
    routeLabel: 'Live route',
    workbench: 'quiz',
  },
  {
    id: 'dashboard',
    wave: 'Wave 3',
    title: '7 · Student Dashboard',
    description:
      '"What should I do next?" hierarchy leading with Continue Learning, XP/Level/Streak header stats, upcoming round, and recent verdicts.',
    routeHref: '/',
    routeLabel: 'Open /',
    workbench: 'dashboard',
  },
  {
    id: 'profile',
    wave: 'Wave 3',
    title: '8 · Developer Profile',
    description:
      'Identity, XP/Level, solved metrics, contest rating history, follow relationships, and retained activity summary.',
    routeHref: '/profile',
    routeLabel: 'Open /profile',
    workbench: 'profile',
  },
  {
    id: 'premium',
    wave: 'Wave 3',
    title: '9 · Premium Membership',
    description:
      'Astra Night inverse banner, Free vs Premium capability matrix, exact UTC expiry status, and idempotent simulated checkout.',
    routeHref: '/membership',
    routeLabel: 'Open /membership',
    workbench: 'premium',
  },
  {
    id: 'problems',
    wave: 'Wave 4',
    title: '10 · Problem Discovery',
    description:
      'High-density filterable problem catalog with completion rings, difficulty badges, topic chips, and resettable filters.',
    routeHref: '/problems',
    routeLabel: 'Open /problems',
    workbench: 'problems',
  },
  {
    id: 'workspace',
    wave: 'Wave 4',
    title: '11 · Coding Workspace & Verdicts',
    description:
      '42% statement / 58% editor split, distinct Run vs Submit actions, and full semantic verdict panel across all judge states.',
    routeHref: '/problems',
    routeLabel: 'Browse problems',
    workbench: 'workspace',
  },
  {
    id: 'contest',
    wave: 'Wave 4',
    title: '12 · Astra Arena — Contest',
    description:
      'Active / Upcoming / Finished catalog sections, non-flashing tabular countdown, F-22 tab-switch notice, and sticky standings table.',
    routeHref: '/contests',
    routeLabel: 'Open /contests',
    workbench: 'contest',
  },
  {
    id: 'leaderboard',
    wave: 'Wave 4',
    title: '13 · Global & Problem Leaderboards',
    description:
      'Contest ELO, XP, and Problems Solved leaderboards plus per-problem language/metric benchmarks with tabular numerals.',
    routeHref: '/leaderboard',
    routeLabel: 'Open /leaderboard',
    workbench: 'leaderboard',
  },
  {
    id: 'discussion',
    wave: 'Wave 5',
    title: '14 · Technical Community & Discussion',
    description:
      'Algorithmic writeups with syntax-highlighted Markdown code blocks, author tags, follow actions, and threaded replies.',
    routeHref: '/discuss',
    routeLabel: 'Open /discuss',
    workbench: 'discussion',
  },
  {
    id: 'notifications',
    wave: 'Wave 5',
    title: '15 · Notification Center',
    description:
      'Unified inbox with unread/read states, semantic category icons, deep links, expandable review details, and mark-as-read.',
    routeHref: '/discuss',
    routeLabel: 'Header Bell / Inbox',
    workbench: 'notifications',
  },
  {
    id: 'admin',
    wave: 'Wave 6',
    title: '16 · Admin Console & KPI',
    description:
      'Dense operational console with UTC monthly retained-record KPIs, acceptance ratio bars, cohort rates, and Learning roadmap authoring.',
    routeHref: '/admin/dashboard',
    routeLabel: 'Open /admin',
    workbench: 'admin',
  },
  {
    id: 'moderator',
    wave: 'Wave 6',
    title: '17 · Moderator Review Queues',
    description:
      'Quiz, coding interview, and discussion moderation queues with revision provenance, claim state, and structured rejection categories.',
    routeHref: '/admin/quiz-reviews',
    routeLabel: 'Open /admin/quiz-reviews',
    workbench: 'moderator',
  },
  {
    id: 'components',
    wave: 'Wave 1 & 7',
    title: '18 · Shared Components & Motion Tokens',
    description:
      'Astra Night & Astra Day semantic tokens, button tactile press (80–120ms), badges, status pills, and code-path motif.',
    routeHref: '/design-system',
    routeLabel: 'Open /design-system',
    workbench: 'components',
  },
];

const PREVIEW_QUIZ_ID = '11111111-1111-4111-8111-111111111111';
const PREVIEW_REVISION_ID = '22222222-2222-4222-8222-222222222222';

const OFFLINE_QUIZ_CLIENT: QuizClient = {
  async read(quizId) {
    return {
      quiz_id: quizId,
      revision_id: PREVIEW_REVISION_ID,
      track: 'dsa',
      question:
        'When maintaining a sliding window over nonnegative integers to find the longest subarray with sum ≤ K, what is the amortized time complexity of advancing both pointers across N elements?',
      options: [
        'O(N²) because the left pointer resets to zero after each expansion',
        'O(N) because both left and right pointers move monotonically forward at most N times',
        'O(N log N) because each shrink step binary-searches the prefix sum',
        'O(K · N) because the inner loop depends on the target sum magnitude',
      ],
    };
  },
  async answer(quizId, payload: QuizAnswer) {
    const correctOption = 2;
    return {
      ...payload,
      quiz_id: quizId,
      correct: payload.selected_option === correctOption,
      correct_option: correctOption,
      explanation:
        'With nonnegative elements, expanding right increases the window sum and advancing left decreases it monotonically. Each index is visited at most once by right and once by left, yielding 2N pointer moves = O(N) time and O(1) auxiliary space.',
    };
  },
};

const SAMPLE_VERDICTS: readonly SubmissionStatus[] = [
  'ACCEPTED',
  'WRONG_ANSWER',
  'TIME_LIMIT_EXCEEDED',
  'MEMORY_LIMIT_EXCEEDED',
  'RUNTIME_ERROR',
  'COMPILATION_ERROR',
  'JUDGING',
  'PENDING',
];

const SAMPLE_MARKDOWN = `### Monotonic Queue Invariant

Maintain candidate indices in decreasing order of value so the front always holds the window maximum in \`O(1)\`:

\`\`\`cpp
void push_window(std::deque<int>& dq, const std::vector<int>& a, int i) {
  while (!dq.empty() && a[dq.back()] <= a[i]) {
    dq.pop_back();
  }
  dq.push_back(i);
}
\`\`\`

> Every index enters and leaves \`dq\` at most once across the entire scan.`;

const SAMPLE_ACTIVITY_REPORT: ActivityReport = {
  coverage: 'retained_events',
  interval: { start: '2026-12-01T00:00:00Z', end_exclusive: '2026-12-16T00:00:00Z' },
  monthly_active: 148,
  cohorts: {
    as_of: '2026-12-15T23:59:59Z',
    converted: 19,
    d7_eligible: 64,
    returned: 41,
    week_eligible: 64,
    progressed: 48,
  },
  days: [
    { from: '2026-12-13', active: 62, dsa: 145, beyond: 28, registrants: 18 },
    { from: '2026-12-14', active: 79, dsa: 210, beyond: 44, registrants: 31 },
    { from: '2026-12-15', active: 84, dsa: 236, beyond: 51, registrants: 27 },
  ],
  weeks: [
    { from: '2026-12-01', active: 112, dsa: 420, beyond: 88, registrants: 46 },
    { from: '2026-12-08', active: 134, dsa: 590, beyond: 119, registrants: 61 },
  ],
};

const INITIAL_NOTIFICATIONS: Notification[] = [
  {
    id: '11111111-1111-4111-8111-111111111101',
    kind: 'contest_starting_soon',
    occurred_at: '2026-12-15T17:00:00Z',
    created_at: '2026-12-15T17:00:01Z',
    read_at: null,
    reference: {
      contest_id: '11111111-1111-4111-8111-111111111199',
      schedule_revision: '4',
      starts_at: '2026-12-16T13:00:00Z',
    },
  },
  {
    id: '11111111-1111-4111-8111-111111111102',
    kind: 'moderation_approved',
    occurred_at: '2026-12-15T14:20:00Z',
    created_at: '2026-12-15T14:20:02Z',
    read_at: null,
    reference: {
      content_kind: 'problem',
      subject: '104',
      review_id: '22222222-2222-4222-8222-222222222201',
      decision_id: '33333333-3333-4333-8333-333333333301',
    },
  },
  {
    id: '11111111-1111-4111-8111-111111111103',
    kind: 'discussion_commented',
    occurred_at: '2026-12-14T09:15:00Z',
    created_at: '2026-12-14T09:15:01Z',
    read_at: '2026-12-14T10:00:00Z',
    reference: {},
  },
];

const WORKBENCH_TABS: readonly { key: WorkbenchSurface; label: string }[] = [
  { key: 'dashboard', label: 'Dashboard' },
  { key: 'quiz', label: 'Quiz' },
  { key: 'problems', label: 'Problem List' },
  { key: 'workspace', label: 'Workspace & Verdicts' },
  { key: 'contest', label: 'Contest Arena' },
  { key: 'leaderboard', label: 'Leaderboard' },
  { key: 'premium', label: 'Premium' },
  { key: 'profile', label: 'Profile' },
  { key: 'discussion', label: 'Discussion' },
  { key: 'notifications', label: 'Notifications' },
  { key: 'admin', label: 'Admin KPI' },
  { key: 'moderator', label: 'Moderator' },
  { key: 'components', label: 'Components & Motion' },
];

export function DesignPreviewHub({
  sampleScenario,
  initialSurface,
}: {
  sampleScenario: PreviewScenario;
  initialSurface?: string;
}) {
  const { resolved, toggle } = useTheme();
  const validInitial = WORKBENCH_TABS.some((t) => t.key === initialSurface)
    ? (initialSurface as WorkbenchSurface)
    : 'workspace';
  const [workbench, setWorkbench] = useState<WorkbenchSurface>(validInitial);
  const [viewport, setViewport] = useState<ViewportSize>('desktop');
  const [verdictStatus, setVerdictStatus] = useState<SubmissionStatus>('ACCEPTED');
  const [notifs, setNotifs] = useState<Notification[]>(INITIAL_NOTIFICATIONS);
  const [selectedReviewId, setSelectedReviewId] = useState('44444444-4444-4444-8444-444444444401');

  const sampleSubmission = useMemo<Submission>(
    () => ({
      id: 4092,
      problem_id: 101,
      problem_title: 'FIFO Queue Component',
      problem_slug: 'fifo-queue-component',
      user_id: '00000000-0000-4000-8000-000000000001',
      username: 'astra_learner',
      language: 'CPP',
      source_code: 'class FIFOQueue { /* ... */ };',
      status: verdictStatus,
      execution_time_ms:
        verdictStatus === 'PENDING' || verdictStatus === 'JUDGING' || verdictStatus === 'COMPILATION_ERROR'
          ? null
          : verdictStatus === 'TIME_LIMIT_EXCEEDED'
            ? 2000
            : 14,
      memory_used_kb:
        verdictStatus === 'PENDING' || verdictStatus === 'JUDGING' || verdictStatus === 'COMPILATION_ERROR'
          ? null
          : 4320,
      passed_testcases:
        verdictStatus === 'ACCEPTED'
          ? 24
          : verdictStatus === 'PENDING' || verdictStatus === 'JUDGING'
            ? 0
            : 17,
      total_testcases: 24,
      compile_output:
        verdictStatus === 'COMPILATION_ERROR'
          ? "solution.cpp:14:9: error: no matching member function for call to 'push_back'"
          : null,
      error_message:
        verdictStatus === 'RUNTIME_ERROR'
          ? 'AddressSanitizer: heap-buffer-overflow on address 0x602000000014'
          : null,
      created_at: '2026-12-15T18:00:00Z',
      updated_at: '2026-12-15T18:00:03Z',
    }),
    [verdictStatus],
  );

  const sampleContest = useMemo<Contest>(() => {
    const start = new Date(Date.now() - 25 * 60_000).toISOString();
    const end = new Date(Date.now() + 65 * 60_000).toISOString();
    return {
      contest_id: '11111111-1111-4111-8111-111111111199',
      title: 'Astra Arena Weekly Round 14',
      starts_at: start,
      ends_at: end,
      schedule_revision: '4',
      state: 'running',
      tab_switch_rule: true,
      problem_ids: ['101', '102', '103', '104'],
      capabilities: { registration: false, submission: true, reminders: false },
    };
  }, []);

  const inboxController = useMemo<NotificationInboxController>(() => {
    const unreadCount = notifs.filter((n) => n.read_at === null).length;
    return {
      state: {
        scopeKey: sampleScenario,
        status: notifs.length ? 'populated' : 'empty',
        items: notifs,
        page: 1,
        limit: 20,
        total: notifs.length,
        totalPages: 1,
        unreadCount,
        watermarkVersion: '12',
        snapshotVersion: '12',
        pendingReadIds: {},
        error: null,
        conflictError: null,
      },
      loadPage: async () => {},
      refresh: async () => setNotifs(INITIAL_NOTIFICATIONS),
      markRead: async (id: string) => {
        setNotifs((prev) =>
          prev.map((item) =>
            item.id === id ? { ...item, read_at: new Date().toISOString() } : item,
          ),
        );
      },
      resolveDetail: async () => ({
        status: 'available',
        summary: 'Approved by moderator after reference verification passed all 24 testcases.',
      }),
    };
  }, [notifs, sampleScenario]);

  const frameMaxWidth =
    viewport === 'mobile' ? '390px' : viewport === 'tablet' ? '1024px' : '100%';

  return (
    <AppShell layout="workspace" maxWidth={1340}>
      <div className={styles.labBanner} role="region" aria-label="Development preview controls">
        <div className={styles.labIdentity}>
          <span className={styles.devChip}>DEV FIXTURE</span>
          <span className={styles.labNote}>
            <strong>AstraCode M11 Live Design Lab</strong> · Production-isolated (
            <code>NODE_ENV !== &apos;production&apos;</code>) · Zero backend mutations
          </span>
        </div>
        <div className={styles.labActions}>
          <Link
            href="/design-preview/system-design"
            className="ac-button ac-button-primary ac-button-sm"
          >
            System Design Studio Lab
          </Link>
          <Link
            href="/design-preview/learning"
            className="ac-button ac-button-secondary ac-button-sm"
          >
            52-Node DSA Learning Lab
          </Link>
          <button
            type="button"
            className="ac-button ac-button-secondary ac-button-sm"
            onClick={toggle}
          >
            {resolved === 'dark' ? <Icon.Sun size={14} /> : <Icon.Moon size={14} />}
            {resolved === 'dark' ? 'Switch to Astra Day (Light)' : 'Switch to Astra Night (Dark)'}
          </button>
        </div>
      </div>

      <PageHeading
        title="M11 Live Design Lab"
        subtitle="Inspect all 18 redesigned product experiences across Astra Night (#14213D) and Astra Day (#FBF7F2) using real production presentation components."
      />

      <section aria-label="Product surface directory">
        <div className={styles.indexGrid}>
          {DIRECTORY.map((entry) => (
            <article key={entry.id} className={styles.indexCard}>
              <div>
                <div className={styles.indexMeta}>
                  <span>{entry.wave}</span>
                  <span>{entry.workbench ? 'Offline fixture + route' : 'Direct preview'}</span>
                </div>
                <h3>{entry.title}</h3>
                <p>{entry.description}</p>
              </div>
              <div className={styles.indexActions}>
                {entry.workbench && (
                  <button
                    type="button"
                    className={
                      workbench === entry.workbench
                        ? 'ac-button ac-button-primary ac-button-sm'
                        : 'ac-button ac-button-secondary ac-button-sm'
                    }
                    onClick={() => {
                      setWorkbench(entry.workbench!);
                      document
                        .getElementById('m11-live-workbench')
                        ?.scrollIntoView({ behavior: 'smooth', block: 'start' });
                    }}
                  >
                    Preview fixture
                  </button>
                )}
                <Link
                  href={entry.routeHref}
                  className={
                    entry.workbench
                      ? 'ac-button ac-button-ghost ac-button-sm'
                      : 'ac-button ac-button-primary ac-button-sm'
                  }
                >
                  {entry.routeLabel}
                </Link>
              </div>
            </article>
          ))}
        </div>
      </section>

      <section
        id="m11-live-workbench"
        className={styles.workbench}
        aria-label="Interactive offline component workbench"
      >
        <header className={styles.workbenchHeader}>
          <div className={styles.labIdentity}>
            <span className={styles.devChip}>OFFLINE WORKBENCH</span>
            <strong style={{ fontSize: 14 }}>
              Representative screens mounted from actual production components
            </strong>
          </div>
          <div className={styles.labActions} role="group" aria-label="Preview viewport width">
            {(
              [
                ['desktop', 'Desktop (Full)'],
                ['tablet', 'Tablet (1024px)'],
                ['mobile', 'Mobile (390px)'],
              ] as const
            ).map(([size, label]) => (
              <button
                key={size}
                type="button"
                aria-pressed={viewport === size}
                className={`ac-button ac-button-sm ${viewport === size ? 'ac-button-primary' : 'ac-button-secondary'}`}
                onClick={() => setViewport(size)}
              >
                {label}
              </button>
            ))}
          </div>
        </header>

        <div className={styles.workbenchTabs} role="tablist" aria-label="Workbench surface">
          {WORKBENCH_TABS.map((tab) => (
            <button
              key={tab.key}
              type="button"
              role="tab"
              aria-selected={workbench === tab.key}
              className={`ac-button ac-button-sm ${workbench === tab.key ? 'ac-button-primary' : 'ac-button-secondary'}`}
              onClick={() => setWorkbench(tab.key)}
            >
              {tab.label}
            </button>
          ))}
        </div>

        <div className={styles.viewportStage}>
          <div className={styles.viewportFrame} style={{ maxWidth: frameMaxWidth }}>
            {workbench === 'dashboard' && (
              <div style={{ display: 'grid', gap: 16 }}>
                <Card label="Student Dashboard · Resume Learning First">
                  <div
                    style={{
                      display: 'flex',
                      flexWrap: 'wrap',
                      justifyContent: 'space-between',
                      alignItems: 'center',
                      gap: 16,
                    }}
                  >
                    <div>
                      <p
                        style={{
                          margin: '0 0 4px',
                          fontFamily: 'var(--font-mono)',
                          fontSize: 11.5,
                          color: 'var(--text3)',
                        }}
                      >
                        CONTINUE LEARNING · {sampleScenario.roadmap.completed} /{' '}
                        {sampleScenario.roadmap.total} SKILLS
                      </p>
                      <h3 style={{ margin: '0 0 6px', fontSize: 20 }}>
                        {sampleScenario.roadmap.next?.title ?? 'Queues and FIFO invariants'}
                      </h3>
                      <p style={{ margin: 0, fontSize: 13.5, color: 'var(--text2)' }}>
                        {sampleScenario.roadmap.title}
                      </p>
                    </div>
                    <div style={{ display: 'flex', flexWrap: 'wrap', alignItems: 'center', gap: 12 }}>
                      <HeaderStats
                        userId="00000000-0000-4000-8000-000000000001"
                        data={sampleScenario.achievements}
                      />
                      <Link
                        href="/design-preview/learning?state=partial"
                        className="ac-button ac-button-primary"
                      >
                        Continue Learning
                      </Link>
                    </div>
                  </div>
                </Card>
              </div>
            )}

            {workbench === 'quiz' && (
              <QuizPractice quizId={PREVIEW_QUIZ_ID} client={OFFLINE_QUIZ_CLIENT} />
            )}

            {workbench === 'problems' && (
              <div className="ac-data-frame" style={{ overflowX: 'auto' }}>
                <table
                  style={{
                    width: '100%',
                    borderCollapse: 'collapse',
                    textAlign: 'left',
                    fontVariantNumeric: 'tabular-nums',
                  }}
                >
                  <thead>
                    <tr className="ac-table-head">
                      <th style={{ padding: '11px 16px' }}>State</th>
                      <th style={{ padding: '11px 16px' }}>#</th>
                      <th style={{ padding: '11px 16px' }}>Problem</th>
                      <th style={{ padding: '11px 16px' }}>Track</th>
                      <th style={{ padding: '11px 16px' }}>Difficulty</th>
                      <th style={{ padding: '11px 16px', textAlign: 'right' }}>Limits</th>
                    </tr>
                  </thead>
                  <tbody>
                    {[
                      {
                        id: 101,
                        title: 'FIFO Queue Component',
                        track: 'DSA',
                        diff: 'easy',
                        status: 'ACCEPTED',
                        limits: '1.0 s · 256 MB',
                      },
                      {
                        id: 204,
                        title: 'Subarray Sum Equals Target',
                        track: 'DSA',
                        diff: 'medium',
                        status: 'WRONG_ANSWER',
                        limits: '1.5 s · 256 MB',
                      },
                      {
                        id: 318,
                        title: 'Deterministic Raft Log Compaction',
                        track: 'Beyond LeetCode · Premium',
                        diff: 'hard',
                        status: 'PENDING',
                        limits: '2.0 s · 512 MB',
                      },
                    ].map((row) => (
                      <tr
                        key={row.id}
                        style={{ borderTop: '1px solid var(--border)', fontSize: 13.5 }}
                      >
                        <td style={{ padding: '12px 16px' }}>
                          <StatusPill status={row.status} />
                        </td>
                        <td
                          style={{
                            padding: '12px 16px',
                            fontFamily: 'var(--font-mono)',
                            color: 'var(--text3)',
                          }}
                        >
                          {row.id}
                        </td>
                        <td style={{ padding: '12px 16px', fontWeight: 650 }}>{row.title}</td>
                        <td style={{ padding: '12px 16px', color: 'var(--text2)', fontSize: 12.5 }}>
                          {row.track}
                        </td>
                        <td style={{ padding: '12px 16px' }}>
                          <DifficultyPill value={row.diff} />
                        </td>
                        <td
                          style={{
                            padding: '12px 16px',
                            textAlign: 'right',
                            fontFamily: 'var(--font-mono)',
                            fontSize: 12,
                            color: 'var(--text2)',
                          }}
                        >
                          {row.limits}
                        </td>
                      </tr>
                    ))}
                  </tbody>
                </table>
              </div>
            )}

            {workbench === 'workspace' && (
              <div style={{ display: 'grid', gap: 14 }}>
                <Card label="42% Statement / 58% Editor Split & Semantic Verdict Matrix">
                  <div
                    style={{
                      display: 'flex',
                      flexWrap: 'wrap',
                      alignItems: 'center',
                      justifyContent: 'space-between',
                      gap: 12,
                      marginBottom: 14,
                    }}
                  >
                    <div style={{ display: 'flex', flexWrap: 'wrap', gap: 6 }}>
                      {SAMPLE_VERDICTS.map((st) => (
                        <button
                          key={st}
                          type="button"
                          className={`ac-button ac-button-sm ${verdictStatus === st ? 'ac-button-primary' : 'ac-button-secondary'}`}
                          onClick={() => setVerdictStatus(st)}
                        >
                          {st}
                        </button>
                      ))}
                    </div>
                    <div style={{ display: 'flex', alignItems: 'center', gap: 8 }}>
                      <RunSubmitButtons
                        variant="desktop"
                        busy={verdictStatus === 'PENDING' || verdictStatus === 'JUDGING'}
                        online={true}
                        running={false}
                        submitting={verdictStatus === 'PENDING' || verdictStatus === 'JUDGING'}
                        onRun={() => {}}
                        onSubmit={() => {}}
                      />
                    </div>
                  </div>
                  <div
                    style={{
                      padding: 16,
                      borderRadius: 10,
                      background: 'var(--surface2)',
                      border: '1px solid var(--border)',
                    }}
                  >
                    <ResultPanel
                      source="submission"
                      submitting={verdictStatus === 'PENDING' || verdictStatus === 'JUDGING'}
                      checkingResult={false}
                      submission={sampleSubmission}
                      streamState={
                        verdictStatus === 'PENDING' || verdictStatus === 'JUDGING'
                          ? 'open'
                          : 'idle'
                      }
                      liveUpdateError=""
                      detailFetchError=""
                      runResult={null}
                      running={false}
                      diagnostics={[]}
                      onReconnectStream={() => {}}
                      onCheckResult={() => {}}
                      onSelectDiagnostic={() => {}}
                      onOpenSubmissions={() => {}}
                    />
                  </div>
                </Card>
              </div>
            )}

            {workbench === 'contest' && (
              <Card label="Astra Arena · Live Contest Header & Standings Preview">
                <div
                  style={{
                    display: 'flex',
                    flexWrap: 'wrap',
                    justifyContent: 'space-between',
                    alignItems: 'center',
                    gap: 16,
                    marginBottom: 16,
                  }}
                >
                  <div>
                    <h3 style={{ margin: '0 0 4px', fontSize: 19 }}>{sampleContest.title}</h3>
                    <p style={{ margin: 0, fontSize: 13, color: 'var(--text2)' }}>
                      Four problems · 90 minutes · Tabular countdown without flashing urgency
                    </p>
                  </div>
                  <Countdown contest={sampleContest} />
                </div>
                <div className="ac-data-frame" style={{ overflowX: 'auto' }}>
                  <table
                    style={{
                      width: '100%',
                      borderCollapse: 'collapse',
                      textAlign: 'left',
                      fontVariantNumeric: 'tabular-nums',
                    }}
                  >
                    <thead>
                      <tr className="ac-table-head">
                        <th style={{ padding: '10px 14px' }}>Rank</th>
                        <th style={{ padding: '10px 14px' }}>Participant</th>
                        <th style={{ padding: '10px 14px' }}>Solved</th>
                        <th style={{ padding: '10px 14px' }}>Penalty</th>
                        <th style={{ padding: '10px 14px' }}>Rating Δ</th>
                      </tr>
                    </thead>
                    <tbody>
                      {[
                        { rank: 1, user: 'minh_tran', solved: 4, penalty: 68, delta: '+42' },
                        {
                          rank: 2,
                          user: 'astra_learner (you)',
                          solved: 3,
                          penalty: 54,
                          delta: '+27',
                          mine: true,
                        },
                        { rank: 3, user: 'linh_ng', solved: 3, penalty: 81, delta: '+11' },
                      ].map((row) => (
                        <tr
                          key={row.rank}
                          style={{
                            borderTop: '1px solid var(--border)',
                            background: row.mine ? 'var(--accent-soft)' : undefined,
                            fontSize: 13.5,
                          }}
                        >
                          <td style={{ padding: '11px 14px', fontFamily: 'var(--font-mono)', fontWeight: 700 }}>
                            #{row.rank}
                          </td>
                          <td style={{ padding: '11px 14px', fontWeight: 650 }}>{row.user}</td>
                          <td style={{ padding: '11px 14px', fontFamily: 'var(--font-mono)' }}>
                            {row.solved}
                          </td>
                          <td style={{ padding: '11px 14px', fontFamily: 'var(--font-mono)' }}>
                            {row.penalty} min
                          </td>
                          <td
                            style={{
                              padding: '11px 14px',
                              fontFamily: 'var(--font-mono)',
                              fontWeight: 700,
                              color: 'var(--success)',
                            }}
                          >
                            {row.delta}
                          </td>
                        </tr>
                      ))}
                    </tbody>
                  </table>
                </div>
              </Card>
            )}

            {workbench === 'leaderboard' && (
              <div className="ac-data-frame" style={{ overflowX: 'auto' }}>
                <div
                  style={{
                    padding: '12px 18px',
                    background: 'var(--accent-soft)',
                    borderBottom: '1px solid var(--border)',
                    fontSize: 13.5,
                    fontWeight: 650,
                    fontVariantNumeric: 'tabular-nums',
                  }}
                >
                  Your rank #14 · 1,742 Contest ELO
                </div>
                <table
                  style={{
                    width: '100%',
                    borderCollapse: 'collapse',
                    textAlign: 'left',
                    fontVariantNumeric: 'tabular-nums',
                  }}
                >
                  <thead>
                    <tr className="ac-table-head">
                      <th style={{ padding: '10px 18px' }}>Rank</th>
                      <th style={{ padding: '10px 18px' }}>Profile</th>
                      <th style={{ padding: '10px 18px', textAlign: 'right' }}>Contest ELO</th>
                    </tr>
                  </thead>
                  <tbody>
                    {[
                      { rank: 1, username: 'khang_vo', score: 2145 },
                      { rank: 2, username: 'hieu_le', score: 2088 },
                      { rank: 3, username: 'thao_pham', score: 2014 },
                      { rank: 4, username: 'quang_do', score: 1962 },
                    ].map((item) => (
                      <tr key={item.rank} style={{ borderTop: '1px solid var(--border)', fontSize: 13.5 }}>
                        <td style={{ padding: '12px 18px', fontFamily: 'var(--font-mono)', fontWeight: 700 }}>
                          #{item.rank}
                        </td>
                        <td style={{ padding: '12px 18px', fontWeight: 650 }}>{item.username}</td>
                        <td
                          style={{
                            padding: '12px 18px',
                            textAlign: 'right',
                            fontFamily: 'var(--font-mono)',
                            fontWeight: 700,
                          }}
                        >
                          {item.score}
                        </td>
                      </tr>
                    ))}
                  </tbody>
                </table>
              </div>
            )}

            {workbench === 'premium' && (
              <div style={{ display: 'grid', gap: 16 }}>
                <MembershipStatus
                  membership={{
                    user_id: '00000000-0000-4000-8000-000000000001',
                    active: true,
                    premium_until: new Date(Date.now() + 24 * 86_400_000).toISOString(),
                  }}
                />
              </div>
            )}

            {workbench === 'profile' && (
              <div style={{ display: 'grid', gap: 16 }}>
                <Card label="Developer Profile · XP, Level & Retained Activity">
                  <div style={{ display: 'grid', gap: 14 }}>
                    <HeaderStats
                      userId="00000000-0000-4000-8000-000000000001"
                      data={sampleScenario.achievements}
                    />
                    <div
                      style={{
                        display: 'grid',
                        gridTemplateColumns: 'repeat(auto-fit, minmax(160px, 1fr))',
                        gap: 10,
                      }}
                    >
                      {[
                        ['Username', '@astra_learner'],
                        ['Contest Rating', '1,540 ELO'],
                        ['Completed Skills', `${sampleScenario.roadmap.completed} / 52`],
                        ['Longest Streak', `${sampleScenario.achievements.longest_streak} days`],
                      ].map(([label, value]) => (
                        <div
                          key={label}
                          style={{
                            padding: '10px 12px',
                            borderRadius: 9,
                            background: 'var(--surface2)',
                            border: '1px solid var(--border)',
                          }}
                        >
                          <div style={{ fontSize: 11.5, color: 'var(--text2)', marginBottom: 4 }}>
                            {label}
                          </div>
                          <div
                            style={{
                              fontFamily: 'var(--font-mono)',
                              fontSize: 15,
                              fontWeight: 700,
                              fontVariantNumeric: 'tabular-nums',
                            }}
                          >
                            {value}
                          </div>
                        </div>
                      ))}
                    </div>
                  </div>
                </Card>
              </div>
            )}

            {workbench === 'discussion' && (
              <Card label="Technical Community Post · Sanitized Lowlight Markdown">
                <PostMarkdown body={SAMPLE_MARKDOWN} />
              </Card>
            )}

            {workbench === 'notifications' && (
              <div
                style={{
                  maxWidth: 520,
                  border: '1px solid var(--border)',
                  borderRadius: 14,
                  background: 'var(--surface)',
                  overflow: 'hidden',
                }}
              >
                <InboxView inbox={inboxController} />
              </div>
            )}

            {workbench === 'admin' && <ActivityCard data={SAMPLE_ACTIVITY_REPORT} />}

            {workbench === 'moderator' && (
              <QuizReviewQueue
                state="ready"
                selectedId={selectedReviewId}
                rows={[
                  {
                    id: '44444444-4444-4444-8444-444444444401',
                    revisionId: '55555555-5555-4555-8555-555555555501',
                    status: 'Pending',
                    claim: 'Claimed by you',
                  },
                  {
                    id: '44444444-4444-4444-8444-444444444402',
                    revisionId: '55555555-5555-4555-8555-555555555502',
                    status: 'Pending',
                    claim: 'Unclaimed',
                  },
                ]}
                onSelect={setSelectedReviewId}
                onRetry={() => {}}
              />
            )}

            {workbench === 'components' && (
              <Card label="Shared Design System Primitives & Semantic Statuses">
                <div style={{ display: 'grid', gap: 16 }}>
                  <div style={{ display: 'flex', flexWrap: 'wrap', gap: 10 }}>
                    <button type="button" className="ac-button ac-button-primary">
                      Primary Action (80–120ms tactile press)
                    </button>
                    <button type="button" className="ac-button ac-button-secondary">
                      Secondary Action
                    </button>
                    <button type="button" className="ac-button ac-button-ghost">
                      Ghost Action
                    </button>
                    <button type="button" className="ac-button ac-button-danger">
                      Destructive Action
                    </button>
                  </div>
                  <div style={{ display: 'flex', flexWrap: 'wrap', alignItems: 'center', gap: 8 }}>
                    <DifficultyPill value="easy" />
                    <DifficultyPill value="medium" />
                    <DifficultyPill value="hard" />
                    <StatusPill status="ACCEPTED" />
                    <StatusPill status="WRONG_ANSWER" />
                    <StatusPill status="TIME_LIMIT_EXCEEDED" />
                    <RolePill role="admin" />
                    <RolePill role="moderator" />
                    <BooleanPill value={true} trueLabel="Published" falseLabel="Draft" />
                    <AdminUserStatusPill user={{ is_active: true, is_suspended: false }} />
                  </div>
                  <CodePath total={6} done={4} width={240} height={28} />
                </div>
              </Card>
            )}
          </div>
        </div>
      </section>
    </AppShell>
  );
}
