'use client';

import Link from 'next/link';
import { useRouter } from 'next/navigation';
import { useEffect, useState } from 'react';
import { AppShell } from '@/components/AppShell';
import { Connections } from '@/components/profile/Connections';
import { useAuth } from '@/components/AuthProvider';
import { learningApi, type ProfileBreakdown } from '@/features/learning/api';
import { ActivitySummary } from '@/features/learning/ActivitySummary';
import { ProfileRatings } from '@/features/contests/ratings/RatingViews';
import {
  OwnProfileActions,
  ProfileActivity,
  ProfileHero,
  ProfileLanguages,
  ProfileSectionError,
  ProfileCompetitiveOverview,
  ProfileStatsLoading,
} from '@/components/profile/ProfileViews';
import { EmptyState, ErrorState, SkeletonBar } from '@/components/ui';
import { submissionApi } from '@/lib/api';
import { languageLabel, timeAgo, verdictMeta } from '@/lib/format';
import type { MyProfileStats, SubmissionListItem } from '@/lib/types';

const RECENT_SUBMISSION_LIMIT = 8;

export default function ProfilePage() {
  const router = useRouter();
  const { user, loading: authLoading } = useAuth();
  const [breakdown, setBreakdown] = useState<{ owner: string; result?: ProfileBreakdown }>();
  const [reloadActivity, retryActivity] = useState(0);
  const [showAttempts, setShowAttempts] = useState(false);
  const owner = user?.id;
  const activity = breakdown?.owner === owner ? breakdown?.result : undefined;
  const calendar = showAttempts ? undefined : activity;
  useEffect(() => {
    if (!owner) return;
    const controller = new AbortController();
    setBreakdown(undefined);
    learningApi.profileActivity({ signal: controller.signal }).then(
      (result) => { if (!controller.signal.aborted) setBreakdown({ owner, result }); },
      () => { if (!controller.signal.aborted) setBreakdown({ owner }); },
    );
    return () => controller.abort();
  }, [owner, reloadActivity]);
  const [profileStats, setProfileStats] = useState<MyProfileStats | null>(null);
  const [statsLoading, setStatsLoading] = useState(true);
  const [statsError, setStatsError] = useState(false);
  const [statsReload, setStatsReload] = useState(0);
  const [recentSubmissions, setRecentSubmissions] = useState<SubmissionListItem[]>([]);
  const [recentLoading, setRecentLoading] = useState(true);
  const [recentError, setRecentError] = useState(false);
  const [recentReload, setRecentReload] = useState(0);

  useEffect(() => {
    if (!authLoading && !user) router.replace('/login?next=/profile');
  }, [authLoading, user, router]);

  useEffect(() => {
    if (!owner) return;
    const controller = new AbortController();
    setStatsLoading(true);
    setStatsError(false);
    setProfileStats(null);
    void submissionApi.getMyProfileStats(controller.signal)
      .then((stats) => { if (!controller.signal.aborted) setProfileStats(stats); })
      .catch(() => { if (!controller.signal.aborted) setStatsError(true); })
      .finally(() => { if (!controller.signal.aborted) setStatsLoading(false); });
    return () => controller.abort();
  }, [owner, statsReload]);

  useEffect(() => {
    if (!owner) return;
    const controller = new AbortController();
    setRecentLoading(true);
    setRecentError(false);
    setRecentSubmissions([]);
    void submissionApi.listMine({ page: 1, limit: RECENT_SUBMISSION_LIMIT }, controller.signal)
      .then((response) => { if (!controller.signal.aborted) setRecentSubmissions(response.items); })
      .catch(() => { if (!controller.signal.aborted) setRecentError(true); })
      .finally(() => { if (!controller.signal.aborted) setRecentLoading(false); });
    return () => controller.abort();
  }, [owner, recentReload]);

  if (!user) return null;

  return (
    <AppShell maxWidth={1240}>
      <div className="ac-profile-page ac-profile-own">
        <ProfileHero profile={user} actions={<OwnProfileActions />} />
        <Connections username={user.username} />
        <ActivitySummary key={user.id} />
        <ProfileRatings key={`rating-${user.id}`} userId={user.id} />

        {statsLoading ? <ProfileStatsLoading /> : statsError || !profileStats ? (
          <ProfileSectionError
            title="Could not load competitive statistics"
            detail="Your identity and recent submissions are still available."
            onRetry={() => setStatsReload((value) => value + 1)}
          />
        ) : <ProfileCompetitiveOverview stats={profileStats} difficultyProgress={activity && {
          easy: { solved: activity.easy },
          medium: { solved: activity.medium },
          hard: { solved: activity.hard },
        }} />}
        {breakdown?.owner === user.id && !activity && (
          <ProfileSectionError title="Learning breakdown unavailable" detail="Daily counts, difficulty and tags could not be loaded."
            onRetry={() => retryActivity((n) => n + 1)} />
        )}
        {activity && (
          <section className="ac-profile-panel" aria-label="Most-solved tags">
            <div className="ac-profile-panel-heading">
              <h2>Most-solved tags</h2>
              <p>Difficulty reflects first solves. Tags cover problems currently visible to you.</p>
            </div>
            {!activity.tags.length ? (
              <p className="ac-profile-empty-copy">No visible solved tags yet.</p>
            ) : (
              <div style={{ display: 'grid', gap: 8 }}>
                {activity.tags.map((t) => (
                  <div
                    key={t.slug}
                    style={{
                      display: 'grid',
                      gridTemplateColumns: 'minmax(120px, 180px) minmax(0, 1fr) auto',
                      gap: 12,
                      alignItems: 'center',
                      fontSize: 13,
                    }}
                  >
                    <span style={{ fontWeight: 550 }}>{t.name}</span>
                    <meter
                      aria-label={t.name}
                      min={0}
                      max={activity.tags[0].solved}
                      value={t.solved}
                      style={{ width: '100%', height: 10 }}
                    />
                    <strong className="ac-tabular" style={{ fontFamily: 'var(--font-mono)', fontSize: 12 }}>
                      {t.solved}
                    </strong>
                  </div>
                ))}
              </div>
            )}
          </section>
        )}

        {activity && profileStats && !statsError && (
          <div style={{ display: 'flex', justifyContent: 'flex-end' }}>
            <label
              style={{
                display: 'inline-flex',
                alignItems: 'center',
                gap: 8,
                color: 'var(--text2)',
                fontSize: 13,
                fontWeight: 560,
              }}
            >
              Activity calendar{' '}
              <select
                aria-label="Activity calendar"
                className="ac-select"
                style={{ padding: '0 10px' }}
                value={showAttempts ? 'attempts' : 'learning'}
                onChange={(event) => setShowAttempts(event.target.value === 'attempts')}
              >
                <option value="learning">Learning activity</option>
                <option value="attempts">Submission attempts</option>
              </select>
            </label>
          </div>
        )}
        <div className="ac-profile-dashboard-grid">
          <div className="ac-profile-grid-module ac-profile-grid-activity">
            {statsLoading ? <ActivityLoading /> : statsError || !profileStats ? null : <ProfileActivity stats={profileStats} learning={calendar}
              emptyCopy={calendar ? 'No verified learning activity yet.' : undefined} />}
          </div>
          <div className="ac-profile-grid-module ac-profile-grid-languages">
            {statsLoading ? <LanguageLoading /> : statsError || !profileStats ? null : <ProfileLanguages stats={profileStats} />}
          </div>
          <div className="ac-profile-grid-module ac-profile-grid-recent">
            <RecentSubmissions
              submissions={recentSubmissions}
              loading={recentLoading}
              failed={recentError}
              onRetry={() => setRecentReload((value) => value + 1)}
            />
          </div>
          {user.bio && (
            <section className="ac-profile-about ac-profile-grid-about" aria-labelledby="profile-about">
              <h2 id="profile-about">About</h2>
              <p>{user.bio}</p>
            </section>
          )}
        </div>
      </div>
    </AppShell>
  );
}

function ActivityLoading() {
  return (
    <section className="ac-profile-panel" aria-label="Loading activity" aria-busy="true">
      <SkeletonBar width={76} height={16} />
      <SkeletonBar width="100%" height={88} style={{ marginTop: 18 }} />
    </section>
  );
}

function LanguageLoading() {
  return (
    <section className="ac-profile-panel" aria-label="Loading language usage" aria-busy="true">
      <SkeletonBar width={94} height={16} />
      <SkeletonBar width="100%" height={9} style={{ marginTop: 18 }} />
      <SkeletonBar width="72%" height={9} style={{ marginTop: 11 }} />
    </section>
  );
}

function RecentSubmissions({
  submissions,
  loading,
  failed,
  onRetry,
}: {
  submissions: SubmissionListItem[];
  loading: boolean;
  failed: boolean;
  onRetry: () => void;
}) {
  return (
    <section className="ac-profile-panel ac-profile-recent" aria-labelledby="profile-recent-submissions">
      <div className="ac-profile-panel-heading">
        <h2 id="profile-recent-submissions">Recent submissions</h2>
        <div className="ac-profile-panel-actions">
          <Link href="/submissions">View all submissions</Link>
        </div>
      </div>
      {loading ? (
        <div aria-busy="true" aria-label="Loading recent submissions">
          {Array.from({ length: 4 }, (_, index) => <SkeletonSubmission key={index} />)}
        </div>
      ) : failed ? (
        <ErrorState title="Could not load recent submissions" detail="Try again to load your recent submissions." onRetry={onRetry} />
      ) : submissions.length === 0 ? (
        <EmptyState
          title="No submissions yet"
          description="Recent submissions will appear here."
          action={<Link href="/problems" className="ac-profile-action-link">Browse problems</Link>}
        />
      ) : (
        <div className="ac-profile-submission-list">
          <div className="ac-profile-submission-head" aria-hidden="true">
            <span>Problem</span>
            <span className="ac-profile-submission-meta">
              <span>Verdict</span>
              <span>Language</span>
              <span>Submitted</span>
            </span>
          </div>
          {submissions.map((submission) => {
            const verdict = verdictMeta(submission.status);
            return (
              <Link
                key={submission.id}
                href={`/submissions/${submission.id}`}
                prefetch={false}
                className="ac-profile-submission-row"
                aria-label={`Open submission ${submission.id} for ${submission.problem_title}`}
              >
                <span className="ac-profile-submission-problem">
                  <span aria-hidden="true" className="ac-profile-submission-icon" style={{ background: verdict.bg, color: verdict.color }}>{verdict.icon}</span>
                  <span>{submission.problem_title}</span>
                </span>
                <span className="ac-profile-submission-meta">
                  <span className="ac-profile-submission-verdict" style={{ color: verdict.color }}>{verdict.label}</span>
                  <span>{languageLabel(submission.language)}</span>
                  <time dateTime={submission.created_at}>{timeAgo(submission.created_at)}</time>
                </span>
              </Link>
            );
          })}
        </div>
      )}
    </section>
  );
}

function SkeletonSubmission() {
  return <div className="ac-profile-submission-skeleton"><SkeletonBar width="42%" height={12} /><SkeletonBar width="34%" height={10} /></div>;
}
