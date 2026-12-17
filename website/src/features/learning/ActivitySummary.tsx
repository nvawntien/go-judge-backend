'use client';

import { useEffect, useState } from 'react';
import { ProfileSectionError } from '@/components/profile/ProfileViews';
import { Icon, SkeletonBar } from '@/components/ui';
import { learningApi, type Achievements } from './api';

export function ActivitySummary() {
  const [data, setData] = useState<Achievements>();
  const [failed, setFailed] = useState(false);
  const [attempt, retry] = useState(0);

  useEffect(() => {
    const controller = new AbortController();
    learningApi.achievements({ signal: controller.signal }).then(
      (result) => {
        if (!controller.signal.aborted) setData(result);
      },
      () => {
        if (!controller.signal.aborted) setFailed(true);
      },
    );
    return () => controller.abort();
  }, [attempt]);

  if (failed)
    return (
      <ProfileSectionError
        title="Could not load learning activity"
        detail="Experience and streaks are unavailable."
        onRetry={() => {
          setFailed(false);
          retry((n) => n + 1);
        }}
      />
    );

  if (!data)
    return (
      <section className="ac-profile-panel" role="status" aria-label="Loading learning activity">
        <SkeletonBar width={160} height={14} />
        <SkeletonBar width="100%" height={52} style={{ marginTop: 12 }} />
      </section>
    );

  const days = (n: number) => `${n} ${n === 1 ? 'day' : 'days'}`;
  return (
    <section className="ac-profile-panel" aria-label="Learning activity">
      <div className="ac-profile-panel-heading">
        <div>
          <span className="ac-eyebrow">Astra Journey Momentum</span>
          <h2 className="ac-tabular">
            Level {data.level} · {data.xp.toLocaleString()} XP
          </h2>
        </div>
        <p>Active days follow UTC. Earn XP once per problem or quiz.</p>
      </div>
      <div
        style={{
          display: 'grid',
          gridTemplateColumns: 'repeat(auto-fit, minmax(140px, 1fr))',
          gap: 12,
        }}
      >
        <div
          style={{
            padding: '10px 14px',
            borderRadius: 'var(--radius-md)',
            border: '1px solid var(--border)',
            background: 'var(--surface-soft)',
          }}
        >
          <div style={{ display: 'flex', alignItems: 'center', gap: 6, color: 'var(--text2)', fontSize: 12 }}>
            <Icon.Route size={14} /> Level
          </div>
          <strong className="ac-tabular" style={{ fontSize: 20, fontFamily: 'var(--font-mono)' }}>
            {data.level}
          </strong>
        </div>
        <div
          style={{
            padding: '10px 14px',
            borderRadius: 'var(--radius-md)',
            border: '1px solid var(--border)',
            background: 'var(--surface-soft)',
          }}
        >
          <div style={{ display: 'flex', alignItems: 'center', gap: 6, color: 'var(--accent-fg)', fontSize: 12 }}>
            <Icon.Zap size={14} /> Experience
          </div>
          <strong className="ac-tabular" style={{ fontSize: 20, fontFamily: 'var(--font-mono)' }}>
            {data.xp.toLocaleString()} XP
          </strong>
        </div>
        <div
          style={{
            padding: '10px 14px',
            borderRadius: 'var(--radius-md)',
            border: '1px solid var(--border)',
            background: 'var(--surface-soft)',
          }}
        >
          <div style={{ display: 'flex', alignItems: 'center', gap: 6, color: 'var(--milestone)', fontSize: 12 }}>
            <Icon.Flame size={14} /> Current streak
          </div>
          <strong className="ac-tabular" style={{ fontSize: 18 }}>
            {days(data.current_streak)}
          </strong>
        </div>
        <div
          style={{
            padding: '10px 14px',
            borderRadius: 'var(--radius-md)',
            border: '1px solid var(--border)',
            background: 'var(--surface-soft)',
          }}
        >
          <div style={{ display: 'flex', alignItems: 'center', gap: 6, color: 'var(--text2)', fontSize: 12 }}>
            <Icon.Trophy size={14} /> Longest streak
          </div>
          <strong className="ac-tabular" style={{ fontSize: 18 }}>
            {days(data.longest_streak)}
          </strong>
        </div>
      </div>
    </section>
  );
}
