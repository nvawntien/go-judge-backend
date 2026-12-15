'use client';

import { useEffect, useState } from 'react';
import type { Contest } from './types';
import styles from './Contests.module.css';

export function Countdown({ contest, onBoundary }: { contest: Contest; onBoundary?: () => void }) {
  const [now, setNow] = useState<number>();
  const upcoming = contest.state === 'upcoming';
  const active = upcoming || contest.state === 'running';
  const target = Date.parse(upcoming ? contest.starts_at : contest.ends_at);
  useEffect(() => {
    if (!active) return;
    const tick = () => setNow(Date.now());
    tick();
    const timer = window.setInterval(tick, 1000);
    return () => window.clearInterval(timer);
  }, [active, target]);
  const due = active && now !== undefined && now >= target;
  useEffect(() => {
    if (!due || !onBoundary) return;
    const check = window.setTimeout(onBoundary, 1500);
    return () => window.clearTimeout(check);
  }, [due, onBoundary]);
  if (!active || now === undefined) return null;
  const seconds = Math.max(0, Math.ceil((target - now) / 1000));
  const display = [Math.floor(seconds / 3600), Math.floor(seconds / 60) % 60, seconds % 60]
    .map((n) => String(n).padStart(2, '0'))
    .join(':');
  return (
    <p role="timer" className={styles.countdown}>
      {upcoming ? 'Starts in' : 'Time remaining'} · {display}
    </p>
  );
}
