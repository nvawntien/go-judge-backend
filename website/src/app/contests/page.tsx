'use client';

import { AppShell, PageHeading } from '@/components/AppShell';
import { ContestCatalog } from '@/features/contests/ContestCatalog';

export default function ContestsPage() {
  return (
    <AppShell>
      <PageHeading title="Contests" subtitle="Upcoming rounds and contest history" />
      <ContestCatalog />
    </AppShell>
  );
}
