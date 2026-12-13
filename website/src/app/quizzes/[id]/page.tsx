'use client';

import { useParams } from 'next/navigation';
import { AppShell, PageHeading } from '@/components/AppShell';
import { QuizPractice } from '@/features/quizzes/QuizPractice';

export default function QuizPage() {
  const { id } = useParams<{ id: string }>();
  return (
    <AppShell maxWidth={900}>
      <PageHeading title="Quiz" subtitle="Choose an answer to check your understanding" />
      <QuizPractice quizId={id} />
    </AppShell>
  );
}
