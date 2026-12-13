'use client';

import { useParams } from 'next/navigation';
import { AppShell, PageHeading } from '@/components/AppShell';
import { ContestDetail } from '@/features/contests/ContestDetail';

export default function ContestPage() {
  const { id } = useParams<{ id: string }>();
  return (
    <AppShell maxWidth={1000}>
      <PageHeading title="Contest" subtitle="Schedule, registration and results" />
      <ContestDetail id={id} />
    </AppShell>
  );
}
