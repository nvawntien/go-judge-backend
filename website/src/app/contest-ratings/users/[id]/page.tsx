'use client';
import { useParams } from 'next/navigation';
import { AppShell, PageHeading } from '@/components/AppShell';
import { ProfileRatings } from '@/features/contests/ratings/RatingViews';
export default function Page() {
  const { id } = useParams<{ id: string }>();
  return (
    <AppShell>
      <PageHeading
        title="Contest rating history"
        subtitle="Authoritative applications for this participant"
      />
      <ProfileRatings key={id} userId={id} />
    </AppShell>
  );
}
