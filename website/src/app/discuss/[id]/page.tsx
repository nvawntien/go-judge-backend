'use client';
import { useParams } from 'next/navigation';
import { Discussion } from '@/features/discussion/Discussion';
export default function PostPage() {
  const { id } = useParams<{ id: string }>();
  return <Discussion id={id} />;
}
