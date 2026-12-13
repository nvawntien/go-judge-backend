'use client';

import { useParams } from 'next/navigation';
import { AppShell, PageHeading } from '@/components/AppShell';
import { ContestResults } from '@/features/contests/ContestResults';
import { ContestRatingResults } from '@/features/contests/ratings/RatingViews';
import styles from '@/features/contests/ratings/RatingViews.module.css';

export default function StandingsPage() {
  const { id } = useParams<{ id: string }>();
  return (
    <AppShell>
      <PageHeading title="Contest standings" subtitle="Solved problems and penalty time" />
      <div className={styles.results}>
        <ContestResults id={id} />
        <ContestRatingResults key={id} id={id} />
      </div>
    </AppShell>
  );
}
