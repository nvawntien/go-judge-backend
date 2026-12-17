'use client';

import { AppShell } from '@/components/AppShell';
import { ContestCatalog } from '@/features/contests/ContestCatalog';

export default function ContestsPage() {
  return (
    <AppShell>
      <ContestCatalog />
    </AppShell>
  );
}
