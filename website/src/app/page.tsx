'use client';

import { AppShell } from '@/components/AppShell';
import { useAuth } from '@/components/AuthProvider';
import { SkeletonBar } from '@/components/ui';
import { Dashboard } from '@/features/home/Dashboard';
import { Landing } from '@/features/home/Landing';

export default function HomePage() {
  const { user, loading } = useAuth();
  if (!loading && !user) return <Landing />;
  if (!user) return <HomeLoading />;
  return <Dashboard user={user} />;
}

function HomeLoading() {
  return (
    <AppShell layout="workspace" maxWidth={1280}>
      <div aria-busy="true" aria-label="Loading overview" style={{ display: 'grid', gap: 16 }}>
        <SkeletonBar width={260} height={32} />
        <SkeletonBar height={180} radius={12} />
        <SkeletonBar height={260} radius={12} />
      </div>
    </AppShell>
  );
}
