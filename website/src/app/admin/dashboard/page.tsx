'use client';

import { ActivityCard, validateActivity, type ActivityReport } from './Activity';
import { useEffect, useState, useSyncExternalStore } from 'react';
import { useAuth } from '@/components/AuthProvider';
import {
  AdminForbiddenState,
  AdminLoadingState,
  AdminPageHeader,
} from '@/components/admin/AdminStates';
import { apiRequest, CredentialScopeInvalidation } from '@/lib/api';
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
      <h2 className={styles.cardTitle}>Submission acceptance</h2>
      {data.total > 0 && (
        <div className={styles.barTrack} aria-hidden="true">
          <div className={styles.barFillSuccess} style={{ width: `${acceptPct}%` }} />
        </div>
      )}
      <dl className={styles.metricsList}>
        <div className={styles.metricItem}>
          <dt>Accepted / all submissions</dt>
          <dd>
            {data.accepted} / {data.total} ·{' '}
            {data.total ? acceptPct.toFixed(1) + '%' : 'No submissions'}
          </dd>
        </div>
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
  return (
    <section className={styles.card}>
      <h2 className={styles.cardTitle}>Quizzes and content review</h2>
      <dl className={styles.metricsList}>
        <div className={styles.metricItem}>
          <dt>DSA quiz attempts</dt>
          <dd>{data.dsa}</dd>
        </div>
        <div className={styles.metricItem}>
          <dt>Beyond LeetCode quiz attempts</dt>
          <dd>{data.beyond}</dd>
        </div>
        <div className={styles.metricItem}>
          <dt>Decisions</dt>
          <dd>{data.decisions}</dd>
        </div>
        <div className={styles.metricItem}>
          <dt>Mean time from pending to decision</dt>
          <dd>
            {data.decisions
              ? (data.review_seconds / data.decisions / 60).toFixed(1) + ' min'
              : 'No decisions'}
          </dd>
        </div>
        <div className={styles.metricItem}>
          <dt>Reviews marked broken by staff</dt>
          <dd>{data.broken}</dd>
        </div>
        <div className={styles.metricItem}>
          <dt>Reviews stopped by a failed precheck</dt>
          <dd>{data.failed}</dd>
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
  const maxWeekAccounts = Math.max(
    1,
    ...(data?.observed_verifications?.weeks.map((w) => w.accounts) ?? [1]),
  );

  return (
    <>
      <AdminPageHeader
        title="Business metrics"
        description="Monthly counts from retained records. The current month covers elapsed time only."
      />
      <div className={styles.toolbar}>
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
        <button
          type="button"
          className="ac-button ac-button-secondary ac-button-sm"
          disabled={!valid}
          onClick={() => setAttempt((n) => n + 1)}
        >
          Refresh
        </button>
      </div>
      {!valid ? (
        <p role="alert" className={styles.alert}>
          Select a current or past month.
        </p>
      ) : (
        <div className={styles.grid}>
          {data === undefined ? (
            <AdminLoadingState />
          ) : !data ? (
            <p role="alert" className={styles.alert}>
              Auth metrics are unavailable. Try refreshing.
            </p>
          ) : (
            <section className={styles.card}>
              <h2 className={styles.cardTitle}>Membership and registration</h2>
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
          <SubmissionCard
            data={
              receipts?.token === token &&
              receipts.month === month &&
              receipts.attempt === attempt
                ? receipts.data
                : undefined
            }
          />
          <ReviewCard
            data={
              reviews?.token === token && reviews.month === month && reviews.attempt === attempt
                ? reviews.data
                : undefined
            }
          />
          {process.env.NEXT_PUBLIC_ACTIVITY_REPORT === 'true' && (
            <ActivityCard
              data={
                activity?.token === token &&
                activity.month === month &&
                activity.attempt === attempt
                  ? activity.data
                  : undefined
              }
            />
          )}
        </div>
      )}
    </>
  );
}
