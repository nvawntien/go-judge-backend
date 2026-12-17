'use client';

import { useEffect, useState, useSyncExternalStore } from 'react';
import { useAuth } from '@/components/AuthProvider';
import { AdminIcon } from '@/components/admin/AdminIcons';
import {
  AdminForbiddenState,
  AdminLoadingState,
  AdminPageHeader,
} from '@/components/admin/AdminStates';
import { MetricCard, StatusBadge } from '@/components/primitives';
import { apiRequest, CredentialScopeInvalidation } from '@/lib/api';
import { ActivityCard, validateActivity, type ActivityReport } from './Activity';
import styles from './AdminDashboard.module.css';

type Receipts = {
  start: string;
  end_exclusive: string;
  total: number;
  accepted: number;
  dsa: number;
  beyond: number;
  unclassified: number;
};

function TrackDonut({ dsa, beyond, unclassified, total }: { dsa: number; beyond: number; unclassified: number; total: number }) {
  const radius = 42;
  const circumference = 2 * Math.PI * radius;
  const segments = [
    { key: 'dsa', label: 'DSA practice', count: dsa, color: 'var(--accent)' },
    { key: 'beyond', label: 'Beyond LeetCode', count: beyond, color: 'var(--info, #3b82f6)' },
    { key: 'unclassified', label: 'No practice track', count: unclassified, color: 'var(--border2)' },
  ];

  let offset = 0;
  return (
    <div className={styles.visualSplit}>
      <div className={styles.donutWrap}>
        <svg width="112" height="112" viewBox="0 0 112 112" aria-hidden="true">
          <circle
            cx="56"
            cy="56"
            r={radius}
            fill="none"
            stroke="var(--surface3)"
            strokeWidth="12"
          />
          {total > 0 &&
            segments.map((seg) => {
              if (seg.count <= 0) return null;
              const length = (seg.count / total) * circumference;
              const dashOffset = -offset;
              offset += length;
              return (
                <circle
                  key={seg.key}
                  cx="56"
                  cy="56"
                  r={radius}
                  fill="none"
                  stroke={seg.color}
                  strokeWidth="12"
                  strokeDasharray={`${length} ${circumference - length}`}
                  strokeDashoffset={dashOffset}
                  transform="rotate(-90 56 56)"
                />
              );
            })}
        </svg>
        <div className={styles.donutCenter}>
          <span className={styles.donutValue}>{total.toLocaleString()}</span>
          <span className={styles.donutCaption}>Receipts</span>
        </div>
      </div>

      <div className={styles.legendList}>
        {segments.map((seg) => {
          const pct = total > 0 ? ((100 * seg.count) / total).toFixed(1) + '%' : '0.0%';
          return (
            <div key={seg.key} className={styles.legendRow}>
              <span className={styles.legendSwatch} style={{ background: seg.color }} aria-hidden="true" />
              <span className={styles.legendName}>{seg.label}</span>
              <span className={styles.legendCount}>
                {seg.count.toLocaleString()} <span style={{ color: 'var(--text3)', fontWeight: 500 }}>({pct})</span>
              </span>
            </div>
          );
        })}
      </div>
    </div>
  );
}

function SubmissionCard({ data }: { data: Receipts | null | undefined }) {
  if (data === undefined) return <AdminLoadingState />;
  if (!data)
    return (
      <p role="alert" className={styles.alert}>
        Submission metrics are unavailable.
      </p>
    );
  const acceptPct = data.total ? (100 * data.accepted) / data.total : 0;
  return (
    <section className={styles.card}>
      <div className={styles.cardHeader}>
        <div className={styles.cardTitleGroup}>
          <span className={styles.cardIcon} style={{ background: 'var(--success-bg)', color: 'var(--success)' }}>
            <AdminIcon.Submissions size={17} />
          </span>
          <div>
            <h2 className={styles.cardTitle}>Submission acceptance & track split</h2>
            <p className={styles.cardSubtitle}>Judge verdict ratio and practice track distribution</p>
          </div>
        </div>
        <StatusBadge tone={data.total > 0 ? 'success' : 'neutral'}>
          {data.total ? `${acceptPct.toFixed(1)}% AC` : 'No receipts'}
        </StatusBadge>
      </div>

      <div className={styles.gaugeBlock}>
        <div className={styles.gaugeHeader}>
          <span style={{ color: 'var(--text2)', fontWeight: 600 }}>Accepted / all submissions</span>
          <strong style={{ color: 'var(--text)' }}>
            {data.accepted} / {data.total} · {data.total ? acceptPct.toFixed(1) + '%' : 'No submissions'}
          </strong>
        </div>
        <div className={styles.barTrack} aria-hidden="true">
          <div className={styles.barFillSuccess} style={{ width: `${acceptPct}%` }} />
        </div>
      </div>

      <TrackDonut
        dsa={data.dsa}
        beyond={data.beyond}
        unclassified={data.unclassified}
        total={data.total}
      />

      <dl className={styles.metricsList}>
        <div className={styles.metricItem}>
          <dt>DSA practice</dt>
          <dd>{data.dsa}</dd>
        </div>
        <div className={styles.metricItem}>
          <dt>Beyond LeetCode practice</dt>
          <dd>{data.beyond}</dd>
        </div>
        <div className={styles.metricItem}>
          <dt>Without a recorded practice track</dt>
          <dd>{data.unclassified}</dd>
        </div>
      </dl>
      <p className={styles.note}>
        Each submission counts once by receipt date, including pending work. Rejudging replaces the
        verdict. Track counts exclude receipts without a practice track.
      </p>
      <p className={styles.coverage}>
        Coverage ends immediately before {new Date(data.end_exclusive).toUTCString()}.
      </p>
    </section>
  );
}

type Reviews = {
  start: string;
  end_exclusive: string;
  decisions: number;
  broken: number;
  failed: number;
  review_seconds: number;
  dsa: number;
  beyond: number;
};

function ReviewCard({ data }: { data: Reviews | null | undefined }) {
  if (data === undefined) return <AdminLoadingState />;
  if (!data)
    return (
      <p role="alert" className={styles.alert}>
        Quiz and review metrics are unavailable.
      </p>
    );
  const maxQuiz = Math.max(1, data.dsa, data.beyond);
  const meanMinutes = data.decisions ? (data.review_seconds / data.decisions / 60).toFixed(1) + ' min' : 'No decisions';

  return (
    <section className={styles.card}>
      <div className={styles.cardHeader}>
        <div className={styles.cardTitleGroup}>
          <span className={styles.cardIcon} style={{ background: 'rgba(59, 130, 246, 0.14)', color: 'var(--info, #3b82f6)' }}>
            <AdminIcon.Quizzes size={17} />
          </span>
          <div>
            <h2 className={styles.cardTitle}>Quizzes and content review</h2>
            <p className={styles.cardSubtitle}>Assessment attempts and staff moderation turnaround</p>
          </div>
        </div>
        <StatusBadge tone="info">{data.decisions} decisions</StatusBadge>
      </div>

      <dl className={styles.weekBars}>
        <div className={styles.weekRow}>
          <dt>DSA quiz attempts</dt>
          <div className={styles.barTrack} aria-hidden="true">
            <div className={styles.barFillAccent} style={{ width: `${(100 * data.dsa) / maxQuiz}%` }} />
          </div>
          <dd>{data.dsa}</dd>
        </div>
        <div className={styles.weekRow}>
          <dt>Beyond LeetCode</dt>
          <div className={styles.barTrack} aria-hidden="true">
            <div className={styles.barFillInfo} style={{ width: `${(100 * data.beyond) / maxQuiz}%` }} />
          </div>
          <dd>{data.beyond}</dd>
        </div>
      </dl>

      <dl className={styles.metricsList}>
        <div className={styles.metricItem}>
          <dt>Decisions</dt>
          <dd>{data.decisions}</dd>
        </div>
        <div className={styles.metricItem}>
          <dt>Mean time from pending to decision</dt>
          <dd>{meanMinutes}</dd>
        </div>
        <div className={styles.metricItem}>
          <dt>Reviews marked broken by staff</dt>
          <dd style={{ color: data.broken > 0 ? 'var(--warn)' : undefined }}>{data.broken}</dd>
        </div>
        <div className={styles.metricItem}>
          <dt>Reviews stopped by a failed precheck</dt>
          <dd style={{ color: data.failed > 0 ? 'var(--error)' : undefined }}>{data.failed}</dd>
        </div>
      </dl>
      <p className={styles.note}>
        Each review cycle counts once by decision date. Precheck failures count by failure date and
        exclude infrastructure errors. A failed check alone does not establish broken content.
      </p>
      <p className={styles.coverage}>
        Coverage ends immediately before {new Date(data.end_exclusive).toUTCString()}.
      </p>
    </section>
  );
}

type Report = {
  interval: { start: string; end_exclusive: string };
  coverage: string;
  accounts_created: number;
  first_qualifying_mock_checkouts: number;
  observed_verifications?: { weeks: { week_start: string; accounts: number }[] };
};

export default function Dashboard() {
  const { user, loading, notificationCredentials: credentials } = useAuth();
  const token = useSyncExternalStore(credentials.subscribe, credentials.capture, () => null);
  const current = new Date().toISOString().slice(0, 7);
  const [month, setMonth] = useState(current);
  const [attempt, setAttempt] = useState(0);
  const [result, setResult] = useState<{
    token: object;
    month: string;
    attempt: number;
    report: Report | null;
  }>();
  const [receipts, setReceipts] = useState<{
    token: object;
    month: string;
    attempt: number;
    data: Receipts | null;
  }>();
  const [activity, setActivity] = useState<{
    token: object;
    month: string;
    attempt: number;
    data: ActivityReport | null;
  }>();
  const [reviews, setReviews] = useState<{
    token: object;
    month: string;
    attempt: number;
    data: Reviews | null;
  }>();
  const allowed = user?.role === 'admin' && process.env.NEXT_PUBLIC_ADMIN_DASHBOARD === 'true';
  const valid = /^\d{4}-(0[1-9]|1[012])$/.test(month) && month <= current;

  useEffect(() => {
    if (!allowed || !token || !valid) return;
    const scope = new CredentialScopeInvalidation();
    const active = () => !scope.signal.aborted && credentials.isCurrent(token);
    void apiRequest<Report>('/api/v1/admin/kpi/auth?month=' + month, {
      credentialScope: active,
      credentialInvalidation: scope,
    })
      .then((report) => {
        if (
          report?.coverage !== 'observed_retained_records' ||
          report.interval?.start !== month + '-01T00:00:00Z' ||
          !Number.isFinite(Date.parse(report.interval.end_exclusive)) ||
          ![report.accounts_created, report.first_qualifying_mock_checkouts].every(
            (n) => Number.isSafeInteger(n) && n >= 0,
          )
        ) {
          throw new Error('Invalid source response');
        }
        const observed = report.observed_verifications;
        if (
          observed !== undefined &&
          (!Array.isArray(observed?.weeks) ||
            observed.weeks.length > 6 ||
            observed.weeks.some(
              (w) =>
                !/^\d{4}-\d{2}-\d{2}$/.test(w.week_start) ||
                new Date(w.week_start).getUTCDay() !== 1 ||
                !Number.isSafeInteger(w.accounts) ||
                w.accounts < 1,
            ))
        ) {
          throw new Error('Invalid verification aggregates');
        }
        if (active()) setResult({ token, month, attempt, report });
      })
      .catch(() => {
        if (active()) setResult({ token, month, attempt, report: null });
      });
    if (process.env.NEXT_PUBLIC_ACTIVITY_REPORT === 'true') {
      void apiRequest<ActivityReport>('/api/v1/admin/kpi/activity?month=' + month, {
        credentialScope: active,
        credentialInvalidation: scope,
      })
        .then((data) => {
          validateActivity(data, month);
          if (active()) setActivity({ token, month, attempt, data });
        })
        .catch(() => {
          if (active()) setActivity({ token, month, attempt, data: null });
        });
    }
    void apiRequest<Receipts>('/api/v1/admin/kpi/submission?month=' + month, {
      credentialScope: active,
      credentialInvalidation: scope,
    })
      .then((data) => {
        if (
          data?.start !== month + '-01T00:00:00Z' ||
          !Number.isFinite(Date.parse(data.end_exclusive)) ||
          ![data.total, data.accepted, data.dsa, data.beyond, data.unclassified].every(
            (n) => Number.isSafeInteger(n) && n >= 0,
          ) ||
          data.accepted > data.total ||
          data.dsa + data.beyond + data.unclassified !== data.total
        ) {
          throw new Error('Invalid submission metrics');
        }
        if (active()) setReceipts({ token, month, attempt, data });
      })
      .catch(() => {
        if (active()) setReceipts({ token, month, attempt, data: null });
      });
    void apiRequest<Reviews>('/api/v1/admin/kpi/problem?month=' + month, {
      credentialScope: active,
      credentialInvalidation: scope,
    })
      .then((data) => {
        if (
          data?.start !== month + '-01T00:00:00Z' ||
          !Number.isFinite(Date.parse(data.end_exclusive)) ||
          ![data.decisions, data.broken, data.failed, data.dsa, data.beyond].every(
            (n) => Number.isSafeInteger(n) && n >= 0,
          ) ||
          data.broken > data.decisions ||
          !Number.isFinite(data.review_seconds) ||
          data.review_seconds < 0
        ) {
          throw new Error('Invalid review metrics');
        }
        if (active()) setReviews({ token, month, attempt, data });
      })
      .catch(() => {
        if (active()) setReviews({ token, month, attempt, data: null });
      });
    return () => scope.invalidate();
  }, [allowed, valid, token, credentials, month, attempt]);

  if (loading) return <AdminLoadingState />;
  if (!allowed || !token) return <AdminForbiddenState />;
  const data =
    result?.token === token && result.month === month && result.attempt === attempt
      ? result.report
      : undefined;
  const receiptsData =
    receipts?.token === token && receipts.month === month && receipts.attempt === attempt
      ? receipts.data
      : undefined;
  const reviewsData =
    reviews?.token === token && reviews.month === month && reviews.attempt === attempt
      ? reviews.data
      : undefined;
  const activityData =
    activity?.token === token && activity.month === month && activity.attempt === attempt
      ? activity.data
      : undefined;

  const maxWeekAccounts = Math.max(
    1,
    ...(data?.observed_verifications?.weeks.map((w) => w.accounts) ?? [1]),
  );

  return (
    <>
      <AdminPageHeader
        eyebrow="Platform Analytics"
        title="Business metrics"
        description="Monthly counts from retained records. The current month covers elapsed time only."
        icon={<AdminIcon.Metrics size={19} />}
      />
      <div className={styles.toolbar}>
        <div className={styles.toolbarMeta}>
          <label className={styles.monthLabel}>
            UTC month{' '}
            <input
              type="month"
              className={`ac-input ${styles.monthInput}`}
              value={month}
              max={current}
              onChange={(event) => setMonth(event.target.value)}
            />
          </label>
          {valid && (
            <StatusBadge tone="neutral">
              {month === current ? 'Current UTC interval (elapsed)' : `Closed UTC month · ${month}`}
            </StatusBadge>
          )}
        </div>
        <button
          type="button"
          className="ac-button ac-button-secondary ac-button-sm"
          disabled={!valid}
          onClick={() => setAttempt((n) => n + 1)}
        >
          <AdminIcon.Refresh size={14} /> Refresh
        </button>
      </div>

      {!valid ? (
        <p role="alert" className={styles.alert}>
          Select a current or past month.
        </p>
      ) : (
        <>
          <div className={styles.summaryStrip}>
            <MetricCard
              label="Accounts created"
              value={data ? data.accounts_created.toLocaleString() : '—'}
              sub="Observed in UTC interval"
              accent="info"
              icon={<AdminIcon.Users size={16} />}
            />
            <MetricCard
              label="First Premium purchases"
              value={data ? data.first_qualifying_mock_checkouts.toLocaleString() : '—'}
              sub="Simulated checkout conversions"
              accent="warning"
              icon={<AdminIcon.Membership size={16} />}
            />
            <MetricCard
              label="Total submissions"
              value={receiptsData ? receiptsData.total.toLocaleString() : '—'}
              sub={receiptsData ? `${receiptsData.dsa} DSA · ${receiptsData.beyond} Beyond` : 'Judge receipts'}
              accent="brand"
              icon={<AdminIcon.Problems size={16} />}
            />
            <MetricCard
              label="Acceptance rate"
              value={
                receiptsData
                  ? receiptsData.total
                    ? `${((100 * receiptsData.accepted) / receiptsData.total).toFixed(1)}%`
                    : '0.0%'
                  : '—'
              }
              sub={receiptsData ? `${receiptsData.accepted.toLocaleString()} accepted verdicts` : 'Accepted / total'}
              accent="success"
              icon={<AdminIcon.Submissions size={16} />}
            />
            <MetricCard
              label="Review decisions"
              value={reviewsData ? reviewsData.decisions.toLocaleString() : '—'}
              sub={
                reviewsData && reviewsData.decisions > 0
                  ? `Mean ${(reviewsData.review_seconds / reviewsData.decisions / 60).toFixed(1)} min turnaround`
                  : 'Moderation cycles closed'
              }
              accent="neutral"
              icon={<AdminIcon.Quizzes size={16} />}
            />
            {process.env.NEXT_PUBLIC_ACTIVITY_REPORT === 'true' && (
              <MetricCard
                label="Monthly active users"
                value={activityData ? activityData.monthly_active.toLocaleString() : '—'}
                sub="Retained practice & learning events"
                accent="info"
                icon={<AdminIcon.Metrics size={16} />}
              />
            )}
          </div>

          <div className={styles.grid}>
            {data === undefined ? (
              <AdminLoadingState />
            ) : !data ? (
              <p role="alert" className={styles.alert}>
                Auth metrics are unavailable. Try refreshing.
              </p>
            ) : (
              <section className={styles.card}>
                <div className={styles.cardHeader}>
                  <div className={styles.cardTitleGroup}>
                    <span className={styles.cardIcon} style={{ background: 'rgba(245, 158, 11, 0.14)', color: 'var(--warn)' }}>
                      <AdminIcon.Users size={17} />
                    </span>
                    <div>
                      <h2 className={styles.cardTitle}>Membership and registration</h2>
                      <p className={styles.cardSubtitle}>New accounts, Premium checkouts, and weekly email verifications</p>
                    </div>
                  </div>
                  <StatusBadge tone="warning">{data.first_qualifying_mock_checkouts} Premium</StatusBadge>
                </div>

                <dl className={styles.metricsList}>
                  <div className={styles.metricItem}>
                    <dt>Accounts created</dt>
                    <dd>{data.accounts_created}</dd>
                  </div>
                  <div className={styles.metricItem}>
                    <dt>First simulated Premium purchases</dt>
                    <dd>{data.first_qualifying_mock_checkouts}</dd>
                  </div>
                </dl>

                <h3 className={styles.subHeading}>First recorded email verifications</h3>
                {data.observed_verifications?.weeks.length ? (
                  <>
                    <p className={styles.note}>
                      Weeks start on Monday UTC. Counts include only days in the selected interval and
                      exclude unrecorded history.
                    </p>
                    <dl className={styles.weekBars}>
                      {data.observed_verifications.weeks.map((w) => (
                        <div key={w.week_start} className={styles.weekRow}>
                          <dt>Week of {w.week_start}</dt>
                          <div className={styles.barTrack} aria-hidden="true">
                            <div
                              className={styles.barFillAccent}
                              style={{ width: `${(100 * w.accounts) / maxWeekAccounts}%` }}
                            />
                          </div>
                          <dd>{w.accounts}</dd>
                        </div>
                      ))}
                    </dl>
                  </>
                ) : (
                  <p className={styles.note}>No verification evidence for this interval.</p>
                )}
                <p className={styles.note}>
                  Each purchaser counts once. Renewals, grants and revocations are excluded. Buyers
                  may have registered before this month.
                </p>
                <p className={styles.coverage}>
                  Coverage ends immediately before {new Date(data.interval.end_exclusive).toUTCString()}.
                </p>
              </section>
            )}
            <SubmissionCard data={receiptsData} />
            <ReviewCard data={reviewsData} />
            {process.env.NEXT_PUBLIC_ACTIVITY_REPORT === 'true' && (
              <ActivityCard data={activityData} />
            )}
          </div>
        </>
      )}
    </>
  );
}
