import { adminCard } from '@/components/admin/AdminStates';

type Period = {
  from: string;
  active: number;
  dsa: number;
  beyond: number;
  registrants: number;
};

export type ActivityReport = {
  coverage: string;
  interval: { start: string; end_exclusive: string };
  monthly_active: number;
  cohorts: {
    as_of: string;
    converted: number;
    d7_eligible: number;
    returned: number;
    week_eligible: number;
    progressed: number;
  };
  days: Period[];
  weeks: Period[];
};

const count = (n: number) => Number.isSafeInteger(n) && n >= 0;

export function validateActivity(report: ActivityReport, month: string) {
  const valid = (p: Period) => /^\d{4}-\d{2}-\d{2}$/.test(p.from) &&
    [p.active, p.dsa, p.beyond, p.registrants].every(count) &&
    p.active > 0 && p.active <= report.monthly_active && p.registrants <= p.active;
  const c = report?.cohorts;
  if (!c || !Number.isFinite(Date.parse(c.as_of)) ||
      ![c.converted, c.d7_eligible, c.returned, c.week_eligible, c.progressed].every(count) ||
      c.converted > report.monthly_active || c.returned > c.d7_eligible || c.progressed > c.week_eligible ||
      report?.coverage !== 'retained_events' || report.interval?.start !== month + '-01T00:00:00Z' ||
      !Number.isFinite(Date.parse(report.interval.end_exclusive)) || !count(report.monthly_active) ||
      !Array.isArray(report.days) || report.days.length > 31 || !report.days.every(valid) ||
      !Array.isArray(report.weeks) || report.weeks.length > 6 || !report.weeks.every(valid) ||
      (report.days.length === 0) !== (report.monthly_active === 0) ||
      (report.weeks.length === 0) !== (report.monthly_active === 0)) {
    throw new Error('Invalid activity aggregates');
  }
}

function rate(n: number, total: number) {
  return total ? n + ' / ' + total + ' · ' + (100 * n / total).toFixed(1) + '%' : 'Unavailable · no eligible accounts observed';
}

function Cohorts({ report }: { report: ActivityReport }) {
  const c = report.cohorts;
  return <>
    <h3>Observed conversion and signup cohorts</h3>
    <dl>
      <dt>First retained Premium grant among monthly active users</dt>
      <dd>{rate(c.converted, report.monthly_active)}</dd>
      <dt>Signups active on UTC day seven</dt>
      <dd>{rate(c.returned, c.d7_eligible)}</dd>
      <dt>Signups completing a Learning node in the first 168 hours</dt>
      <dd>{rate(c.progressed, c.week_eligible)}</dd>
    </dl>
    <p>Includes simulated purchases and admin grants. Renewals are excluded.
      Only completed observation windows for this month’s signups count.
      Retained events may omit earlier history. Observed through {c.as_of}.</p>
  </>;
}

export function ActivityCard({ data }: { data?: ActivityReport | null }) {
  return <section style={{ ...adminCard, padding: 16 }}>
    <h2>Observed activity</h2>
    {data && <Cohorts report={data} />}
    {data === undefined ? <p>Loading activity…</p> : !data ? <p>Activity unavailable.</p> :
      !data.monthly_active ? <p>No retained activity for this interval.</p> : <>
        <p>Monthly active users · {data.monthly_active}</p>
        <p>Counts use retained events for judged submissions, quiz attempts, node completions and contest registrations.
          Missing periods have no evidence. Rejudges count on the original submission date.</p>
        <div style={{ overflowX: 'auto' }}>
          <table>
            <caption>Practice attempts per daily active user, excluding Contest submissions</caption>
            <thead><tr><th>UTC day</th><th>Active users</th><th>DSA</th><th>Beyond LeetCode</th></tr></thead>
            <tbody>{data.days.map(p => <tr key={p.from}>
              <th scope="row">{p.from}</th><td>{p.active}</td>
              <td>{p.dsa} / {p.active} = {(p.dsa / p.active).toFixed(2)}</td>
              <td>{p.beyond} / {p.active} = {(p.beyond / p.active).toFixed(2)}</td>
            </tr>)}</tbody>
          </table>
          <table>
            <caption>Weekly Contest participation within this month</caption>
            <thead><tr><th>Monday UTC</th><th>Registrants / weekly active users</th></tr></thead>
            <tbody>{data.weeks.map(w => <tr key={w.from}>
              <th scope="row">{w.from}</th><td>{w.registrants} / {w.active} · {(100 * w.registrants / w.active).toFixed(1)}%</td>
            </tr>)}</tbody>
          </table>
        </div>
      </>}
  </section>;
}
