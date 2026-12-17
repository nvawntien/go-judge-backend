'use client';
import { useParams } from 'next/navigation';
import { LearningJourney } from '@/features/learning/LearningJourney';
export default function RoadmapPage() {
  const { id } = useParams<{ id: string }>();
  return <LearningJourney id={id} />;
}
