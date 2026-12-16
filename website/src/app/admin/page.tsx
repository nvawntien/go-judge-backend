'use client';

import Link from 'next/link';
import type { ReactNode } from 'react';
import { useAuth } from '@/components/AuthProvider';
import { AdminIcon } from '@/components/admin/AdminIcons';
import { AdminPageHeader, adminCard } from '@/components/admin/AdminStates';
import { roleAtLeast, roleLabel } from '@/components/admin/roles';
import { StatusBadge } from '@/components/primitives';
import { buttonStyles } from '@/components/ui';
import type { Role } from '@/lib/types';

type DomainEntry = {
  title: string;
  href: string;
  section: 'Authoring & Review' | 'Platform Operations';
  detail: string;
  capabilities: string[];
  icon: ReactNode;
  accentBg: string;
  accentFg: string;
  minRole: Role;
  cta: string;
};

const DOMAINS: DomainEntry[] = [
  {
    title: 'Problem Authoring & Catalog',
    href: '/admin/problems',
    section: 'Authoring & Review',
    detail: 'Create, review, publish, hide, and manage private ZIP testcases across DSA and Beyond LeetCode tracks.',
    capabilities: ['DSA & Beyond tracks', 'Private ZIP testcases', 'Publication guardrails'],
    icon: <AdminIcon.Problems size={18} />,
    accentBg: 'var(--accent-soft)',
    accentFg: 'var(--accent-fg)',
    minRole: 'moderator',
    cta: 'Open catalog',
  },
  {
    title: 'Contest Administration',
    href: '/admin/contests',
    section: 'Authoring & Review',
    detail: 'Manage Astra Arena drafts, upcoming schedules, 4-problem DSA lineups, and live competition timelines.',
    capabilities: ['Draft & live status', '4-problem lineup', 'Schedule lock'],
    icon: <AdminIcon.Contests size={18} />,
    accentBg: 'rgba(245, 158, 11, 0.14)',
    accentFg: 'var(--warn)',
    minRole: 'admin',
    cta: 'Manage contests',
  },
  {
    title: 'Quiz Review Workbench',
    href: '/admin/quiz-reviews',
    section: 'Authoring & Review',
    detail: 'Inspect pending multiple-choice quiz revisions, claim reviews, verify explanations, and record moderation verdicts.',
    capabilities: ['Split-pane inspection', 'Independent claim', 'Structured feedback'],
    icon: <AdminIcon.Quizzes size={18} />,
    accentBg: 'rgba(59, 130, 246, 0.14)',
    accentFg: 'var(--info, #3b82f6)',
    minRole: 'moderator',
    cta: 'Review queue',
  },
  ...(process.env.NEXT_PUBLIC_CODING_REFERENCE === 'true'
    ? [
        {
          title: 'Interview & System Design Reviews',
          href: '/admin/interview-reviews',
          section: 'Authoring & Review',
          detail: 'Evaluate contributor proposals and learner System Design architecture diagrams with rubric-backed grading.',
          capabilities: ['Architecture canvas', 'Rubric scoring', 'Author separation'],
          icon: <AdminIcon.Interview size={18} />,
          accentBg: 'rgba(20, 184, 166, 0.14)',
          accentFg: '#0d9488',
          minRole: 'moderator',
          cta: 'Open reviews',
        } satisfies DomainEntry,
      ]
    : []),
  {
    title: 'Learning Roadmaps',
    href: '/admin/learning',
    section: 'Authoring & Review',
    detail: 'Author skill graphs, prerequisite edges, rich reading modules, and resource attachments for Astra Journey.',
    capabilities: ['DAG validation', 'Draft & publish', 'Rich lessons'],
    icon: <AdminIcon.Learning size={18} />,
    accentBg: 'var(--success-bg)',
    accentFg: 'var(--success)',
    minRole: 'moderator',
    cta: 'Manage roadmaps',
  },
  {
    title: 'Topic & Company Tags',
    href: '/admin/tags',
    section: 'Authoring & Review',
    detail: 'Maintain canonical topic and company taxonomy slugs attached to coding problems and community filters.',
    capabilities: ['Topic & company kinds', 'Slug integrity'],
    icon: <AdminIcon.Tags size={18} />,
    accentBg: 'var(--surface2)',
    accentFg: 'var(--text)',
    minRole: 'moderator',
    cta: 'Edit taxonomy',
  },
  {
    title: 'Judge Submissions & Rejudge',
    href: '/admin/submissions',
    section: 'Platform Operations',
    detail: 'Inspect submission source code, attempt-correlated verdicts, per-testcase execution telemetry, and trigger rejudges.',
    capabilities: ['Attempt provenance', 'Execution metrics', 'Safe rejudge'],
    icon: <AdminIcon.Submissions size={18} />,
    accentBg: 'var(--accent-soft)',
    accentFg: 'var(--accent-fg)',
    minRole: 'moderator',
    cta: 'Inspect submissions',
  },
  {
    title: 'Community Discussion Moderation',
    href: '/admin/discussion',
    section: 'Platform Operations',
    detail: 'Triage user-reported articles and comments, inspect thread context, hide violating content, or dismiss reports.',
    capabilities: ['Report queue', 'Hide / restore', 'Audit reason'],
    icon: <AdminIcon.Discussion size={18} />,
    accentBg: 'rgba(59, 130, 246, 0.14)',
    accentFg: 'var(--info, #3b82f6)',
    minRole: 'moderator',
    cta: 'Moderate feed',
  },
  {
    title: 'User Accounts & Roles',
    href: '/admin/users',
    section: 'Platform Operations',
    detail: 'Search registered accounts, verify status, assign moderator/admin roles, and enforce account suspension.',
    capabilities: ['RBAC controls', 'Session suspension', 'Account lookup'],
    icon: <AdminIcon.Users size={18} />,
    accentBg: 'var(--success-bg)',
    accentFg: 'var(--success)',
    minRole: 'admin',
    cta: 'Manage users',
  },
  {
    title: 'Premium Membership Grants',
    href: '/admin/membership',
    section: 'Platform Operations',
    detail: 'Inspect subscription entitlements and issue or revoke audited administrative Premium grants by user UUID.',
    capabilities: ['Entitlement lookup', 'Audited grant / revoke'],
    icon: <AdminIcon.Membership size={18} />,
    accentBg: 'rgba(245, 158, 11, 0.14)',
    accentFg: 'var(--warn)',
    minRole: 'admin',
    cta: 'Manage entitlements',
  },
];

export default function AdminOverviewPage() {
  const { user } = useAuth();
  const visible = DOMAINS.filter((item) => roleAtLeast(user?.role, item.minRole));
  const authoring = visible.filter((item) => item.section === 'Authoring & Review');
  const operations = visible.filter((item) => item.section === 'Platform Operations');
  const showBusinessMetrics = user?.role === 'admin' && process.env.NEXT_PUBLIC_ADMIN_DASHBOARD === 'true';

  return (
    <>
      <AdminPageHeader
        eyebrow="Operations Command Center"
        title="Admin Console"
        description="Authoritative management workspace for content authoring, moderation queues, judge telemetry, and account administration."
        icon={<AdminIcon.Dashboard size={19} />}
        actions={
          <>
            {showBusinessMetrics && (
              <Link href="/admin/dashboard" className="ac-hover-surface2" style={buttonStyles.secondary(36)}>
                <AdminIcon.Metrics size={15} />
                Business metrics
              </Link>
            )}
            <Link href="/admin/problems/new" className="ac-hover-accent" style={buttonStyles.primary(36)}>
              <AdminIcon.Plus size={15} />
              New problem
            </Link>
          </>
        }
      />

      <section
        style={{
          ...adminCard,
          padding: '16px 20px',
          marginBottom: 24,
          display: 'flex',
          flexWrap: 'wrap',
          alignItems: 'center',
          justifyContent: 'space-between',
          gap: 16,
          background: 'linear-gradient(135deg, var(--surface) 0%, var(--surface2) 100%)',
        }}
      >
        <div style={{ display: 'flex', alignItems: 'center', gap: 14, minWidth: 240, flex: 1 }}>
          <span
            style={{
              width: 42,
              height: 42,
              borderRadius: 10,
              background: 'var(--accent-soft)',
              color: 'var(--accent-fg)',
              display: 'flex',
              alignItems: 'center',
              justifyContent: 'center',
              flexShrink: 0,
            }}
          >
            <AdminIcon.Metrics size={20} />
          </span>
          <div>
            <div style={{ display: 'flex', alignItems: 'center', gap: 8, flexWrap: 'wrap' }}>
              <h2 style={{ margin: 0, fontSize: 15, fontWeight: 700 }}>Signed in as {roleLabel(user?.role ?? 'moderator')}</h2>
              <StatusBadge tone="success" dot>
                {visible.length} active modules
              </StatusBadge>
            </div>
            <p style={{ margin: '4px 0 0', color: 'var(--text2)', fontSize: 13, lineHeight: 1.5 }}>
              Every module below executes against owning microservice admin contracts without synthetic placeholders.
              {showBusinessMetrics ? ' Open Business metrics for retained monthly KPI aggregates.' : ''}
            </p>
          </div>
        </div>
        <div style={{ display: 'flex', flexWrap: 'wrap', gap: 8 }}>
          <Link href="/admin/quiz-reviews" className="ac-hover-surface2" style={buttonStyles.secondary(36)}>
            <AdminIcon.Quizzes size={15} />
            Quiz queue
          </Link>
          {roleAtLeast(user?.role, 'admin') && (
            <Link href="/admin/contests" className="ac-hover-surface2" style={buttonStyles.secondary(36)}>
              <AdminIcon.Contests size={15} />
              Contests
            </Link>
          )}
        </div>
      </section>

      {[
        { heading: 'Authoring & Moderation', subtitle: 'Curriculum, problem statements, contest schedules, and independent review queues.', items: authoring },
        { heading: 'Platform Operations', subtitle: 'Judge telemetry, community safety, user RBAC, and subscription entitlements.', items: operations },
      ].map((group) => (
        <section key={group.heading} style={{ marginBottom: 28 }}>
          <div style={{ marginBottom: 12 }}>
            <h2 style={{ margin: 0, fontSize: 15.5, fontWeight: 700, letterSpacing: '-0.01em' }}>{group.heading}</h2>
            <p style={{ margin: '2px 0 0', fontSize: 12.5, color: 'var(--text2)' }}>{group.subtitle}</p>
          </div>

          <div style={{ display: 'grid', gridTemplateColumns: 'repeat(auto-fit, minmax(min(100%, 310px), 1fr))', gap: 14 }}>
            {group.items.map((item) => (
              <Link
                key={item.href}
                href={item.href}
                className="ac-hover-card"
                style={{
                  ...adminCard,
                  padding: '16px 18px',
                  color: 'var(--text)',
                  textDecoration: 'none',
                  display: 'flex',
                  flexDirection: 'column',
                  gap: 12,
                }}
              >
                <div style={{ display: 'flex', alignItems: 'center', gap: 11 }}>
                  <span
                    style={{
                      width: 36,
                      height: 36,
                      borderRadius: 9,
                      background: item.accentBg,
                      color: item.accentFg,
                      display: 'inline-flex',
                      alignItems: 'center',
                      justifyContent: 'center',
                      flexShrink: 0,
                    }}
                  >
                    {item.icon}
                  </span>
                  <div style={{ minWidth: 0, flex: 1 }}>
                    <strong style={{ display: 'block', fontSize: 14.5, fontWeight: 680, lineHeight: 1.25 }}>
                      {item.title}
                    </strong>
                    <span style={{ fontSize: 11.5, color: 'var(--text3)' }}>
                      Min role: {roleLabel(item.minRole)}
                    </span>
                  </div>
                  <StatusBadge tone="success">Live</StatusBadge>
                </div>

                <p style={{ margin: 0, fontSize: 13, color: 'var(--text2)', lineHeight: 1.55, flex: 1 }}>
                  {item.detail}
                </p>

                <div style={{ display: 'flex', alignItems: 'center', justifyContent: 'space-between', gap: 8, paddingTop: 10, borderTop: '1px solid var(--border)' }}>
                  <div style={{ display: 'flex', flexWrap: 'wrap', gap: 5 }}>
                    {item.capabilities.slice(0, 2).map((cap) => (
                      <span
                        key={cap}
                        style={{
                          padding: '2px 7px',
                          borderRadius: 5,
                          background: 'var(--surface2)',
                          color: 'var(--text2)',
                          fontSize: 11,
                          fontWeight: 550,
                        }}
                      >
                        {cap}
                      </span>
                    ))}
                  </div>
                  <span style={{ fontSize: 12, fontWeight: 650, color: 'var(--accent-fg)', whiteSpace: 'nowrap' }}>
                    {item.cta} →
                  </span>
                </div>
              </Link>
            ))}
          </div>
        </section>
      ))}
    </>
  );
}
