'use client';
import { Suspense } from 'react';
import { useSearchParams } from 'next/navigation';
import { AdminLoadingState } from '@/components/admin/AdminStates';
import { StaffLearning } from '@/features/learning/admin/StaffLearning';
function Create() {
  const query = useSearchParams();
  return <StaffLearning mode="new" template={query.get('template') ?? undefined} />;
}
export default function Page() {
  return (
    <Suspense fallback={<AdminLoadingState />}>
      <Create />
    </Suspense>
  );
}
