'use client';
import { useParams } from 'next/navigation';
import { LearningJourney } from '@/features/learning/LearningJourney';
export default function ReadingPage() {
  const { id, node } = useParams<{ id: string; node: string }>();
  return <LearningJourney id={id} nodeId={node} />;
}
