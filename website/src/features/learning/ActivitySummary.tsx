'use client';

import { useEffect, useState } from 'react';
import { ProfileSectionError } from '@/components/profile/ProfileViews';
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

  if (failed) return (
    <ProfileSectionError
      title="Could not load learning activity"
      detail="Experience and streaks are unavailable."
      onRetry={() => { setFailed(false); retry((n) => n + 1); }}
    />
  );
  if (!data) return <p role="status">Loading learning activity…</p>;
  const days = (n: number) => `${n} ${n === 1 ? 'day' : 'days'}`;
  return (
    <section aria-label="Learning activity">
      <h2>Level {data.level} · {data.xp} XP</h2>
      <p>Current streak {days(data.current_streak)} · Longest streak {days(data.longest_streak)}</p>
      <small>Active days follow UTC. Earn XP once per problem or quiz.</small>
    </section>
  );
}
