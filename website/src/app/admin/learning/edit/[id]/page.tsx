'use client';
import { useParams } from 'next/navigation';
import { StaffLearning } from '@/features/learning/admin/StaffLearning';
export default function Page() {
  const { id } = useParams<{ id: string }>();
  return <StaffLearning mode="edit" id={id} />;
}
