import { notFound } from 'next/navigation';
import type { PreviewScenario, ScenarioKey } from '@/features/design-preview/LearningPreviewLab';

export const dynamic = 'force-dynamic';

interface PreviewFixtureFile {
  preview_only: boolean;
  states: Record<ScenarioKey, PreviewScenario>;
}

export default async function DesignPreviewLearningPage({
  searchParams,
}: {
  searchParams: Promise<{ state?: string; view?: string; mode?: string }>;
}) {
  if (process.env.NODE_ENV === 'production') {
    notFound();
  }

  const [{ readFileSync }, { join }, { LearningPreviewLab }] = await Promise.all([
    import('node:fs'),
    import('node:path'),
    import('@/features/design-preview/LearningPreviewLab'),
  ]);
  const filePath = join(process.cwd(), '..', 'scripts', 'dsa', 'preview.json');
  const fixture = JSON.parse(readFileSync(filePath, 'utf8')) as PreviewFixtureFile;
  const params = await searchParams;
  const validStates: ScenarioKey[] = [
    'new',
    'partial',
    'completed-branch',
    'multiple-branches',
    'locked-merge',
    'advanced',
    'complete',
  ];
  const initialScenario = validStates.includes(params.state as ScenarioKey)
    ? (params.state as ScenarioKey)
    : 'partial';
  const initialSurface =
    params.view === 'library' || params.view === 'reading' ? params.view : 'journey';
  const initialMode =
    params.mode === 'map' || params.mode === 'units' ? params.mode : 'guided';

  return (
    <LearningPreviewLab
      states={fixture.states}
      initialScenario={initialScenario}
      initialSurface={initialSurface}
      initialMode={initialMode}
    />
  );
}
