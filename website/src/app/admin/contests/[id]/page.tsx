'use client';

import { useParams } from 'next/navigation';
import { ContestManage } from '@/features/contests/admin/ContestManage';

export default function AdminContestDetailPage() {
  const { id } = useParams<{ id: string }>();
  return <ContestManage id={id} />;
}
